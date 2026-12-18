// Package agent manages runtime profiles and the Pi/OMP runtime adapters,
// including strict post-run model/thinking verification and result parsing.
package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"bugflow/internal/config"
	"bugflow/internal/events"
	"bugflow/internal/store"
)

var (
	validRoles    = map[string]bool{"analyst": true, "worker": true}
	validRuntimes = map[string]bool{"pi": true, "omp": true}
	validThinking = map[string]bool{"off": true, "minimal": true, "low": true, "medium": true, "high": true, "xhigh": true, "max": true}
	toolsRe       = regexp.MustCompile(`^[A-Za-z0-9_*,.-]*$`)
	modelRe       = regexp.MustCompile(`^[A-Za-z0-9_.:-]+/[A-Za-z0-9_.:/-]+$`)
)

// Service handles profile CRUD, defaults, and environment validation.
type Service struct {
	st       *store.Store
	cfg      *config.Config
	bus      *events.Bus
	mu       sync.Mutex
	verCache map[string]runtimeVersion
}

type runtimeVersion struct {
	Version string
	OK      bool
	Reason  string
	Checked time.Time
}

// NewService creates a profile service.
func NewService(st *store.Store, cfg *config.Config, bus *events.Bus) *Service {
	return &Service{st: st, cfg: cfg, bus: bus, verCache: map[string]runtimeVersion{}}
}

// DefaultProfiles returns the shipped preset profiles.
func DefaultProfiles() []*store.Profile {
	return []*store.Profile{
		{
			Name:         "分析师（Pi）",
			Role:         "analyst",
			Runtime:      "pi",
			Model:        "openai/gpt-4.1-mini",
			Thinking:     "max",
			Tools:        "read,grep,find,ls",
			Enabled:      true,
			IsDefault:    true,
			SystemPrompt: "你是 BugFlow 的只读需求分析师（Pi）。你只阅读禅道 Bug 描述、讨论记录与项目源码，帮助人工澄清需求并编写清晰、可验证的修复计划。你绝不修改任何文件、绝不执行写操作或会改变系统状态的命令。用中文回复。",
			AppendPrompt: "",
			ExtraArgs:    []string{},
		},
		{
			Name:         "Worker（Pi）",
			Role:         "worker",
			Runtime:      "pi",
			Model:        "openai/gpt-4.1-mini",
			Thinking:     "max",
			Tools:        "read,bash,edit,write,grep,find,ls",
			Enabled:      true,
			IsDefault:    true,
			SystemPrompt: "你是 BugFlow 的 Bug 修复工程师（Pi）。你在分配给你的隔离 worktree 内实现修复、运行测试并启动预览服务，遵守项目约定与提交信息模板，不触碰主工作区、主库或其它槽位资源。用中文回复，并在最后输出固定格式的 bugflow-result JSON 代码块。",
			AppendPrompt: "",
			ExtraArgs:    []string{},
		},
		{
			Name:         "OMP（Worker）",
			Role:         "worker",
			Runtime:      "omp",
			Executable:   "",
			Model:        "openai/gpt-4.1-mini",
			Thinking:     "max",
			Tools:        "read,bash,edit,write,grep,find,ls",
			Enabled:      true,
			IsDefault:    false,
			SystemPrompt: "你是 BugFlow 的 Bug 修复工程师（OMP）。你在隔离 worktree 内完成修复、测试与预览启动，遵守项目约定、提交模板和最终 bugflow-result JSON 协议，不修改主工作区或主库。用中文回复。",
			AppendPrompt: "",
			ExtraArgs:    []string{},
		},
	}
}

// SeedDefaults inserts default profiles when the table is empty.
func (s *Service) SeedDefaults() error {
	existing, err := s.st.ListProfiles()
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return nil
	}
	for _, p := range DefaultProfiles() {
		if err := s.st.CreateProfile(p, "system"); err != nil {
			return err
		}
	}
	return nil
}

// ResolveExecutable returns the executable path for a profile.
func (s *Service) ResolveExecutable(p *store.Profile) string {
	exe := strings.TrimSpace(p.Executable)
	if exe == "" {
		if p.Runtime == "omp" {
			exe = s.cfg.OmpBin
		} else {
			exe = s.cfg.PiBin
		}
	}
	if strings.HasPrefix(exe, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			exe = filepath.Join(home, exe[2:])
		}
	}
	return exe
}

// ValidateProfileFields validates user-editable profile fields.
func ValidateProfileFields(p *store.Profile) error {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || len(p.Name) > 80 {
		return errors.New("Profile 名称不能为空且不超过 80 个字符")
	}
	if !validRoles[p.Role] {
		return errors.New("角色只能是 analyst 或 worker")
	}
	if !validRuntimes[p.Runtime] {
		return errors.New("runtime 只能是 pi 或 omp")
	}
	if !modelRe.MatchString(p.Model) {
		return errors.New("模型 ID 必须为 provider/model 格式（例如 openai/gpt-4.1-mini）")
	}
	if !validThinking[p.Thinking] {
		return errors.New("思考等级必须是 off/minimal/low/medium/high/xhigh/max 之一")
	}
	p.Tools = strings.TrimSpace(p.Tools)
	if p.Tools != "" && !toolsRe.MatchString(p.Tools) {
		return errors.New("工具白名单只能包含逗号分隔的工具名（字母数字、_、*、.、-）")
	}
	for _, a := range p.ExtraArgs {
		if strings.ContainsRune(a, 0) || strings.ContainsAny(a, "\n\r") {
			return errors.New("额外启动参数不能包含换行或 NUL 字符")
		}
	}
	if p.Executable != "" && strings.ContainsAny(p.Executable, "\n\r\t") {
		return errors.New("可执行文件路径非法")
	}
	return nil
}

// Availability returns runtime binary availability for a profile.
func (s *Service) Availability(p *store.Profile) *store.RuntimeAvailability {
	exe := s.ResolveExecutable(p)
	st, err := os.Stat(exe)
	if err != nil {
		return &store.RuntimeAvailability{Available: false, Reason: "找不到可执行文件: " + exe, Path: exe}
	}
	if st.IsDir() || st.Mode().Perm()&0o111 == 0 {
		return &store.RuntimeAvailability{Available: false, Reason: "路径不可执行: " + exe, Path: exe}
	}
	v := s.probeVersion(p.Runtime, exe)
	if !v.OK {
		return &store.RuntimeAvailability{Available: false, Reason: v.Reason, Path: exe}
	}
	return &store.RuntimeAvailability{Available: true, Path: exe, Version: v.Version}
}

func (s *Service) probeVersion(runtime, exe string) runtimeVersion {
	s.mu.Lock()
	if v, ok := s.verCache[exe]; ok && time.Since(v.Checked) < 30*time.Second {
		s.mu.Unlock()
		return v
	}
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--version")
	out, err := cmd.CombinedOutput()
	v := runtimeVersion{Checked: time.Now()}
	if err != nil {
		v.OK = false
		v.Reason = fmt.Sprintf("执行 --version 失败: %v", err)
	} else {
		v.OK = true
		v.Version = strings.TrimSpace(strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0])
	}
	s.mu.Lock()
	s.verCache[exe] = v
	s.mu.Unlock()
	return v
}

// List returns all profiles with runtime availability attached.
func (s *Service) List() ([]*store.Profile, error) {
	list, err := s.st.ListProfiles()
	if err != nil {
		return nil, err
	}
	for _, p := range list {
		p.Availability = s.Availability(p)
	}
	return list, nil
}

// Create validates and inserts a profile.
func (s *Service) Create(p *store.Profile, actor string) (*store.Profile, error) {
	if p.ExtraArgs == nil {
		p.ExtraArgs = []string{}
	}
	if err := ValidateProfileFields(p); err != nil {
		return nil, err
	}
	exists, err := s.st.ProfileNameExists(p.Name, 0)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrConflict("已存在同名 Profile")
	}
	if err := s.st.CreateProfile(p, actor); err != nil {
		return nil, err
	}
	p.Availability = s.Availability(p)
	if s.bus != nil {
		s.bus.Publish("profile.updated", map[string]any{"profile": p})
	}
	return p, nil
}

// Update validates and updates a profile (version bump + snapshot).
func (s *Service) Update(id int64, in *store.Profile, actor string) (*store.Profile, error) {
	cur, err := s.st.GetProfile(id)
	if err != nil {
		return nil, err
	}
	if cur == nil {
		return nil, store.ErrNotFound
	}
	in.ID = id
	if in.ExtraArgs == nil {
		in.ExtraArgs = []string{}
	}
	if err := ValidateProfileFields(in); err != nil {
		return nil, err
	}
	exists, err := s.st.ProfileNameExists(in.Name, id)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrConflict("已存在同名 Profile")
	}
	// The only default profile of a role cannot be disabled or switched away
	// from its role unless another default is set afterwards; we allow changing
	// role only when not default.
	if cur.IsDefault && in.Role != cur.Role {
		return nil, ErrConflict("默认 Profile 不能修改角色；请先为原角色设置新的默认 Profile")
	}
	if cur.IsDefault && !in.Enabled {
		return nil, ErrConflict("默认 Profile 不能停用；请先将其他 Profile 设为默认")
	}
	if err := s.st.UpdateProfile(in, actor); err != nil {
		return nil, err
	}
	in.Availability = s.Availability(in)
	if s.bus != nil {
		s.bus.Publish("profile.updated", map[string]any{"profile": in})
	}
	return in, nil
}

// Duplicate copies a profile with a unique name.
func (s *Service) Duplicate(id int64, actor string) (*store.Profile, error) {
	cur, err := s.st.GetProfile(id)
	if err != nil {
		return nil, err
	}
	if cur == nil {
		return nil, store.ErrNotFound
	}
	cp := *cur
	cp.ID = 0
	cp.IsDefault = false
	cp.Name = cur.Name + " 副本"
	for i := 2; i < 100; i++ {
		exists, _ := s.st.ProfileNameExists(cp.Name, 0)
		if !exists {
			break
		}
		cp.Name = fmt.Sprintf("%s 副本 %d", cur.Name, i)
	}
	if err := s.st.CreateProfile(&cp, actor); err != nil {
		return nil, err
	}
	cp.Availability = s.Availability(&cp)
	return &cp, nil
}

// Delete removes a profile unless it is default or referenced by runs.
func (s *Service) Delete(id int64) error {
	cur, err := s.st.GetProfile(id)
	if err != nil {
		return err
	}
	if cur == nil {
		return store.ErrNotFound
	}
	if cur.IsDefault {
		return ErrConflict("不能删除默认 Profile；请先将其他 Profile 设为默认")
	}
	n, err := s.st.CountProfileRuns(id)
	if err != nil {
		return err
	}
	if n > 0 {
		return ErrConflict(fmt.Sprintf("该 Profile 已被 %d 个运行记录引用，不能删除；可以停用", n))
	}
	if err := s.st.DeleteProfile(id); err != nil {
		return err
	}
	if s.bus != nil {
		s.bus.Publish("profile.updated", map[string]any{"deleted_id": id})
	}
	return nil
}

// SetDefault marks a profile as the default for its role.
func (s *Service) SetDefault(id int64, actor string) (*store.Profile, error) {
	cur, err := s.st.GetProfile(id)
	if err != nil {
		return nil, err
	}
	if cur == nil {
		return nil, store.ErrNotFound
	}
	if !cur.Enabled {
		return nil, ErrConflict("停用的 Profile 不能设为默认")
	}
	if err := s.st.SetDefaultProfile(id); err != nil {
		return nil, err
	}
	cur.IsDefault = true
	cur.UpdatedAt = store.Now()
	if s.bus != nil {
		s.bus.Publish("profile.updated", map[string]any{"profile": cur})
	}
	return cur, nil
}

// SetEnabled toggles a profile; the default profile cannot be disabled.
func (s *Service) SetEnabled(id int64, enabled bool, actor string) (*store.Profile, error) {
	cur, err := s.st.GetProfile(id)
	if err != nil {
		return nil, err
	}
	if cur == nil {
		return nil, store.ErrNotFound
	}
	if cur.IsDefault && !enabled {
		return nil, ErrConflict("默认 Profile 不能停用；请先将其他 Profile 设为默认")
	}
	if err := s.st.SetProfileEnabled(id, enabled); err != nil {
		return nil, err
	}
	cur.Enabled = enabled
	cur.UpdatedAt = store.Now()
	if s.bus != nil {
		s.bus.Publish("profile.updated", map[string]any{"profile": cur})
	}
	return cur, nil
}

// ValidationResult is returned by the "validate model/environment" action.
type ValidationResult struct {
	OK         bool    `json:"ok"`
	Runtime    string  `json:"runtime"`
	Executable string  `json:"executable"`
	Version    string  `json:"version"`
	Model      string  `json:"model"`
	Thinking   string  `json:"thinking"`
	ModelFound bool    `json:"model_found"`
	Checks     []Check `json:"checks"`
	Message    string  `json:"message"`
}

// ValidateEnvironment checks the executable, version, and model availability.
func (s *Service) ValidateEnvironment(ctx context.Context, p *store.Profile) *ValidationResult {
	res := &ValidationResult{Runtime: p.Runtime, Model: p.Model, Thinking: p.Thinking}
	exe := s.ResolveExecutable(p)
	res.Executable = exe
	add := func(name string, ok bool, detail string) {
		res.Checks = append(res.Checks, Check{Name: name, OK: ok, Detail: detail})
		if !ok {
			res.OK = false
			if res.Message == "" {
				res.Message = detail
			}
		}
	}
	st, err := os.Stat(exe)
	if err != nil {
		add("executable", false, "找不到可执行文件: "+exe)
		res.OK = false
		return res
	}
	if st.IsDir() || st.Mode().Perm()&0o111 == 0 {
		add("executable", false, "可执行文件没有执行权限: "+exe)
		res.OK = false
		return res
	}
	add("executable", true, exe)
	ctxv, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctxv, exe, "--version").CombinedOutput()
	if err != nil {
		add("version", false, fmt.Sprintf("执行 --version 失败: %v", err))
		res.OK = false
		return res
	}
	res.Version = strings.TrimSpace(strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0])
	add("version", true, res.Version)
	if !validThinking[p.Thinking] {
		add("thinking", false, "不支持的思考等级: "+p.Thinking)
		res.OK = false
		return res
	}
	add("thinking", true, p.Thinking)
	// Model existence check.
	if p.Runtime == "pi" {
		ctxm, cancel2 := context.WithTimeout(ctx, 20*time.Second)
		defer cancel2()
		cmd := exec.CommandContext(ctxm, exe, "--list-models")
		cmd.Env = append(os.Environ(), "PI_SKIP_VERSION_CHECK=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			add("model", false, fmt.Sprintf("执行 --list-models 失败: %v", err))
			res.OK = false
			return res
		}
		found := modelInList(string(out), p.Model)
		res.ModelFound = found
		if found {
			add("model", true, "模型在 Pi 模型列表中: "+p.Model)
		} else {
			add("model", false, "模型不在可用模型列表中: "+p.Model)
			res.OK = false
			return res
		}
	} else {
		// OMP has no stable non-interactive model list command. The model is
		// verified strictly after every run from the event stream; here we only
		// check binary compatibility and mark the list check informational.
		res.ModelFound = true
		add("model", true, "OMP 无稳定 --list-models 接口；模型与思考等级将在每次运行后严格核验（fail closed）")
	}
	res.OK = true
	if res.Message == "" {
		res.Message = "环境与模型校验通过"
	}
	return res
}

// modelInList checks a line of `pi --list-models` output (provider, model columns).
func modelInList(output, modelID string) bool {
	parts := strings.SplitN(modelID, "/", 2)
	if len(parts) != 2 {
		return strings.Contains(output, modelID)
	}
	provider, model := parts[0], parts[1]
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == provider && fields[1] == model {
			return true
		}
		if strings.Contains(line, provider) && strings.Contains(line, model) {
			return true
		}
	}
	return false
}

// ErrConflict represents a 409 conflict.
type ErrConflict string

func (e ErrConflict) Error() string { return string(e) }

// BuildOptions carries per-run values used to assemble the runtime argv.
type BuildOptions struct {
	SessionID    string
	SessionDir   string
	Prompt       string
	GlobalPrompt string
	Env          []string
	// ImagePaths are local image files attached to the current prompt. Pi
	// receives them as @file arguments so they are sent as multimodal input.
	ImagePaths []string
}

// BuildCommand builds the executable and argv for a profile invocation.
func (s *Service) BuildCommand(p *store.Profile, opts BuildOptions) (string, []string, []string, error) {
	exe := s.ResolveExecutable(p)
	if exe == "" {
		return "", nil, nil, errors.New("runtime 可执行文件路径为空")
	}
	st, err := os.Stat(exe)
	if err != nil {
		return "", nil, nil, fmt.Errorf("runtime 可执行文件不可用: %s", exe)
	}
	if st.IsDir() || st.Mode().Perm()&0o111 == 0 {
		return "", nil, nil, fmt.Errorf("runtime 可执行文件不可执行: %s", exe)
	}
	systemPrompt := strings.TrimSpace(p.SystemPrompt)
	if gp := strings.TrimSpace(opts.GlobalPrompt); gp != "" {
		if systemPrompt != "" {
			systemPrompt += "\n\n" + gp
		} else {
			systemPrompt = gp
		}
	}
	args := []string{}
	switch p.Runtime {
	case "pi":
		args = append(args, "--mode", "json")
		if opts.SessionID != "" {
			args = append(args, "--session-id", opts.SessionID)
		}
		if opts.SessionDir != "" {
			args = append(args, "--session-dir", opts.SessionDir)
		}
		args = append(args, "--model", p.Model, "--thinking", p.Thinking)
		if strings.TrimSpace(p.Tools) != "" {
			args = append(args, "--tools", p.Tools)
		}
		if systemPrompt != "" {
			args = append(args, "--system-prompt", systemPrompt)
		}
		if strings.TrimSpace(p.AppendPrompt) != "" {
			args = append(args, "--append-system-prompt", p.AppendPrompt)
		}
		// Deterministic runs: no discovered extensions/skills/templates/context/MCP.
		args = append(args, "--no-extensions", "--no-skills", "--no-prompt-templates", "--no-context-files", "--no-mcp")
		args = append(args, p.ExtraArgs...)
		args = append(args, "--")
		for _, img := range opts.ImagePaths {
			img = strings.TrimSpace(img)
			if img != "" {
				args = append(args, "@"+img)
			}
		}
		args = append(args, opts.Prompt)
	case "omp":
		args = append(args, "--mode", "json")
		if opts.SessionID != "" {
			args = append(args, "--session-id", opts.SessionID)
		}
		if opts.SessionDir != "" {
			args = append(args, "--session-dir", opts.SessionDir)
		}
		args = append(args, "--model", p.Model, "--thinking", p.Thinking)
		if strings.TrimSpace(p.Tools) != "" {
			args = append(args, "--tools", p.Tools)
		}
		if systemPrompt != "" {
			args = append(args, "--system-prompt", systemPrompt)
		}
		if strings.TrimSpace(p.AppendPrompt) != "" {
			args = append(args, "--append-system-prompt", p.AppendPrompt)
		}
		args = append(args, "--no-extensions", "--no-skills", "--no-context-files", "--no-lsp", "--offline")
		args = append(args, p.ExtraArgs...)
		args = append(args, "-p", "--", opts.Prompt)
	default:
		return "", nil, nil, fmt.Errorf("不支持的 runtime: %s", p.Runtime)
	}
	env := append(os.Environ(), "PI_SKIP_VERSION_CHECK=1")
	// Pass ticket context to child runtimes in a safe, structured way.
	env = append(env, opts.Env...)
	return exe, args, env, nil
}
