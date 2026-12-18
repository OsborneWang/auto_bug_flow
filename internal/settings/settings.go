// Package settings manages the hot-reloadable business configuration stored in SQLite.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"

	"bugflow/internal/events"
	"bugflow/internal/store"
)

const storageKey = "business"

// SlotDef defines one worker slot and its port pair.
type SlotDef struct {
	Slot        int  `json:"slot"`
	PreviewPort int  `json:"preview_port"`
	BackendPort int  `json:"backend_port"`
	Enabled     bool `json:"enabled"`
}

// CommandTemplates configures external project adapter commands. Each command
// is an argv array (never executed through a shell). Placeholders:
// {root} {slug} {slot} {ports} {preview_port} {backend_port} {db} {bug_id}
// {bugTitle} {branch} {worktree} {repo} {acceptedBy} {evidence}.
type CommandTemplates struct {
	WorktreeCreate  []string `json:"worktree_create"`
	WorktreeStop    []string `json:"worktree_stop"`
	DBDelete        []string `json:"db_delete"`
	WorktreeCleanup []string `json:"worktree_cleanup"`
	CleanupMerged   []string `json:"cleanup_merged"`
	BranchDelete    []string `json:"branch_delete"`
}

// BusinessSettings is the hot-reloadable configuration edited in the UI.
type BusinessSettings struct {
	ZentaoSyncEnabled          bool             `json:"zentao_sync_enabled"`
	ZentaoSyncIntervalMin      int              `json:"zentao_sync_interval_minutes"`
	ZentaoProductID            int              `json:"zentao_product_id"`
	ZentaoAssignedTo           string           `json:"zentao_assigned_to"`
	ZentaoBaseURL              string           `json:"zentao_base_url"`
	ZentaoScheme               string           `json:"zentao_scheme"`
	ZentaoHost                 string           `json:"zentao_host"`
	ZentaoPort                 int              `json:"zentao_port"`
	WorkerMaxConcurrency       int              `json:"worker_max_concurrency"`
	AnalystMaxConcurrency      int              `json:"analyst_max_concurrency"`
	WorkerTimeoutMinutes       int              `json:"worker_timeout_minutes"`
	AnalystTimeoutMinutes      int              `json:"analyst_timeout_minutes"`
	Slots                      []SlotDef        `json:"slots"`
	PreviewSlots               []SlotDef        `json:"preview_slots"`
	PreviewMaxConcurrency      int              `json:"preview_max_concurrency"`
	RuntimeMode                string           `json:"runtime_mode"`
	ContainerImage             string           `json:"container_image"`
	ContainerInternalFrontend  int              `json:"container_internal_frontend_port"`
	ContainerInternalBackend   int              `json:"container_internal_backend_port"`
	ContainerJarPath           string           `json:"container_jar_path"`
	ContainerDistPath          string           `json:"container_dist_path"`
	ContainerJavaOpts          string           `json:"container_java_opts"`
	ContainerMemoryMB          int              `json:"container_memory_mb"`
	ContainerDBHost            string           `json:"container_db_host"`
	ContainerDBPort            int              `json:"container_db_port"`
	ContainerDBUser            string           `json:"container_db_user"`
	ContainerDBPassword        string           `json:"container_db_password"`
	ContainerRedisHost         string           `json:"container_redis_host"`
	ContainerRedisPort         int              `json:"container_redis_port"`
	RedisKeyPrefixTemplate     string           `json:"redis_key_prefix_template"`
	BuildBackendCommand        []string         `json:"build_backend_command"`
	BuildFrontendCommand       []string         `json:"build_frontend_command"`
	ProjectRoot                string           `json:"project_root"`
	ProjectRepos               []string         `json:"project_repos"`
	WorktreeDirTemplate        string           `json:"worktree_dir_template"`
	WorktreeBranchPrefix       string           `json:"worktree_branch_prefix"`
	BaseBranch                 string           `json:"base_branch"`
	RemoteName                 string           `json:"remote_name"`
	DatabaseNameTemplate       string           `json:"database_name_template"`
	CommitMessageTemplate      string           `json:"commit_message_template"`
	PreviewHost                string           `json:"preview_host"`
	PreviewInterface           string           `json:"preview_interface"`
	CommandTemplates           CommandTemplates `json:"command_templates"`
	WorkerSystemPrompt         string           `json:"worker_system_prompt"`
	AnalystSystemPrompt        string           `json:"analyst_system_prompt"`
	EvidenceDirTemplate        string           `json:"evidence_dir_template"`
	BrowserNotificationDefault bool             `json:"browser_notification_default"`
}

// Default returns the shipped default business configuration.
func Default() BusinessSettings {
	return BusinessSettings{
		ZentaoSyncEnabled:     true,
		ZentaoSyncIntervalMin: 10,
		ZentaoProductID:       1,
		ZentaoAssignedTo:      "demo",
		ZentaoBaseURL:         "http://zentao.example.com",
		ZentaoScheme:          "http",
		ZentaoHost:            "zentao.example.com",
		ZentaoPort:            0,
		WorkerMaxConcurrency:  5,
		AnalystMaxConcurrency: 2,
		WorkerTimeoutMinutes:  120,
		AnalystTimeoutMinutes: 20,
		Slots: []SlotDef{
			{Slot: 1, PreviewPort: 8010, BackendPort: 8011, Enabled: true},
			{Slot: 2, PreviewPort: 8020, BackendPort: 8021, Enabled: true},
			{Slot: 3, PreviewPort: 8030, BackendPort: 8031, Enabled: true},
			{Slot: 4, PreviewPort: 8040, BackendPort: 8041, Enabled: true},
			{Slot: 5, PreviewPort: 8050, BackendPort: 8051, Enabled: true},
		},
		PreviewSlots: []SlotDef{
			{Slot: 1, PreviewPort: 8060, BackendPort: 8061, Enabled: true},
			{Slot: 2, PreviewPort: 8070, BackendPort: 8071, Enabled: true},
		},
		PreviewMaxConcurrency:     2,
		RuntimeMode:               "container",
		ContainerImage:            "bugflow/runtime:local",
		ContainerInternalFrontend: 8000,
		ContainerInternalBackend:  8001,
		ContainerJarPath:          "backend/target/app.jar",
		ContainerDistPath:         "frontend/dist",
		ContainerJavaOpts:         "-Xms128m -Xmx512m -Xss512k -XX:MaxMetaspaceSize=256m -XX:+UseSerialGC -XX:ActiveProcessorCount=2",
		ContainerMemoryMB:         768,
		ContainerDBHost:           "host.docker.internal",
		ContainerDBPort:           3306,
		ContainerDBUser:           "root",
		ContainerDBPassword:       "",
		ContainerRedisHost:        "host.docker.internal",
		ContainerRedisPort:        6379,
		RedisKeyPrefixTemplate:    "bugflow:ticket:{slug}:",
		BuildBackendCommand:       []string{"mvn", "-DskipTests", "package"},
		BuildFrontendCommand:      []string{"pnpm", "build"},
		ProjectRoot:               "/path/to/project",
		ProjectRepos:              []string{"backend", "frontend"},
		WorktreeDirTemplate:       "{root}/.worktrees/{slug}",
		WorktreeBranchPrefix:      "feat/",
		BaseBranch:                "master",
		RemoteName:                "origin",
		DatabaseNameTemplate:      "bugflow_{slug_underscored}",
		CommitMessageTemplate:     "fix：{bugID} {bugTitle}",
		PreviewHost:               "",
		PreviewInterface:          "",
		EvidenceDirTemplate:       "{root}/.workflow/changes/{slug}",
		CommandTemplates: CommandTemplates{
			WorktreeCreate:  []string{},
			WorktreeStop:    []string{},
			DBDelete:        []string{},
			WorktreeCleanup: []string{},
			CleanupMerged:   []string{},
			BranchDelete:    []string{},
		},
		WorkerSystemPrompt:  defaultWorkerPrompt,
		AnalystSystemPrompt: defaultAnalystPrompt,
	}
}

const defaultWorkerPrompt = `你是一名严谨的 Bug 修复工程师，在 BugFlow 分配的隔离工作区内完成修复与自测。

必须遵守：
1. 只在当前分配的工作区（worktree）内修改文件，绝不修改主工作区、主库或共享数据库，不操作其他槽位/其他 Worker 的资源。
2. 只能使用分配给你的预览端口与后端端口，以及专属隔离数据库；预览服务必须监听 0.0.0.0，验收链接使用局域网 IP（http://<LAN-IP>:<预览端口>），禁止 localhost/127.0.0.1。
3. 开始实现前遵循仓库内已有的开发约定（如果存在 AGENTS.md 则阅读，不存在则直接按源码与 Bug 描述实现）；实现后执行必要的静态检查、测试与冒烟验证，保留测试证据。
4. 在隔离工作区的每个改动仓库中提交代码，提交信息必须严格遵循提交模板（如：fix：<bugID> <Bug标题>），不要留下未提交改动。
5. 修复完成后启动预览服务并保持运行；把验收材料写入平台分配的验收材料目录（环境变量 BUGFLOW_EVIDENCE_DIR，如 qa/result.md），不要删除该目录。
6. 如果确实缺少关键信息，不要猜测，在最终报告的 questions 中提出具体问题并返回 needs_input。

最终回复的最后一块必须是如下固定 JSON 代码块（不要省略字段）：
` + "```bugflow-result" + `
{"status":"ready_for_acceptance|needs_input|failed","summary":"本次修复摘要","preview_url":"http://<LAN-IP>:<port>","ports":[8020,8021],"db_name":"...","tests":["执行的测试与结果"],"questions":["需要人工补充的问题"]}
` + "```" + `
`

const defaultAnalystPrompt = `你是一名只读的需求分析师，帮助人工澄清禅道 Bug 并产出可执行的修复计划。

必须遵守：
1. 你只有只读工具（read/grep/find/ls），禁止修改任何文件，禁止执行会改变系统状态的命令。
2. 可以阅读项目根目录下源码以核对现状，但不要假设未读到的实现细节。
3. 逐轮提出最关键的缺失信息或假设，给出明确、可验证、范围受控的修复计划（涉及的文件、步骤、测试与验收点）。
4. 当需要输出正式计划草稿时，把完整 Markdown 计划放在 ` + "```bugflow-plan" + ` 代码块中；其余讨论内容正常输出。
`

// Get clones the current settings.
func (m *Manager) clone(s BusinessSettings) BusinessSettings {
	var out BusinessSettings
	b, _ := json.Marshal(s)
	_ = json.Unmarshal(b, &out)
	if out.Slots == nil {
		out.Slots = []SlotDef{}
	}
	if out.ProjectRepos == nil {
		out.ProjectRepos = []string{}
	}
	if out.PreviewSlots == nil {
		out.PreviewSlots = []SlotDef{}
	}
	if out.BuildBackendCommand == nil {
		out.BuildBackendCommand = []string{}
	}
	if out.BuildFrontendCommand == nil {
		out.BuildFrontendCommand = []string{}
	}
	return out
}

// Manager holds the hot-reloadable settings in memory.
type Manager struct {
	mu      sync.RWMutex
	st      *store.Store
	bus     *events.Bus
	current BusinessSettings
}

// New loads business settings from the store, bootstrapping defaults on first run.
func New(st *store.Store, bus *events.Bus) (*Manager, error) {
	m := &Manager{st: st, bus: bus, current: Default()}
	raw, ok, err := st.GetSetting(storageKey)
	if err != nil {
		return nil, err
	}
	if !ok {
		// Also bootstrap per-key rows so the settings table and audit trail are populated.
		if err := m.persist(Default(), "system", "bootstrap"); err != nil {
			return nil, err
		}
		return m, nil
	}
	var stored map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return nil, fmt.Errorf("decode business settings: %w", err)
	}
	merged, err := mergeSettings(Default(), stored)
	if err != nil {
		return nil, err
	}
	merged = normalize(merged)
	m.current = merged
	return m, nil
}

func (m *Manager) persist(s BusinessSettings, actor, action string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	km := toKeyMap(s)
	b, _ := json.Marshal(s)
	changes := map[string]store.SettingChange{}
	for k, v := range km {
		changes[k] = store.SettingChange{New: string(v)}
	}
	changes[storageKey] = store.SettingChange{New: string(b)}
	return m.st.SaveSettings(changes, actor, action)
}

func mergeSettings(base BusinessSettings, stored map[string]json.RawMessage) (BusinessSettings, error) {
	b, _ := json.Marshal(base)
	var cur map[string]json.RawMessage
	_ = json.Unmarshal(b, &cur)
	for k, v := range stored {
		if k == storageKey {
			continue
		}
		if _, exists := cur[k]; exists {
			cur[k] = v
		}
	}
	joined, _ := json.Marshal(cur)
	var out BusinessSettings
	if err := json.Unmarshal(joined, &out); err != nil {
		return out, err
	}
	return out, nil
}

func toKeyMap(s BusinessSettings) map[string]json.RawMessage {
	b, _ := json.Marshal(s)
	var out map[string]json.RawMessage
	_ = json.Unmarshal(b, &out)
	return out
}

func normalize(s BusinessSettings) BusinessSettings {
	s.ZentaoAssignedTo = strings.TrimSpace(s.ZentaoAssignedTo)
	s.ZentaoBaseURL = strings.TrimRight(strings.TrimSpace(s.ZentaoBaseURL), "/")
	s.ProjectRoot = strings.TrimSpace(s.ProjectRoot)
	s.PreviewHost = strings.TrimSpace(s.PreviewHost)
	s.PreviewInterface = strings.TrimSpace(s.PreviewInterface)
	s.RuntimeMode = strings.TrimSpace(s.RuntimeMode)
	if s.RuntimeMode == "" {
		s.RuntimeMode = "container"
	}
	s.ZentaoScheme = strings.ToLower(strings.TrimSpace(s.ZentaoScheme))
	s.ZentaoHost = strings.TrimSpace(s.ZentaoHost)
	if s.ZentaoScheme == "" {
		s.ZentaoScheme = "http"
	}
	if s.ZentaoHost != "" {
		if s.ZentaoPort > 0 {
			s.ZentaoBaseURL = fmt.Sprintf("%s://%s:%d", s.ZentaoScheme, s.ZentaoHost, s.ZentaoPort)
		} else {
			s.ZentaoBaseURL = fmt.Sprintf("%s://%s", s.ZentaoScheme, s.ZentaoHost)
		}
	} else if s.ZentaoBaseURL != "" {
		if u, err := url.Parse(s.ZentaoBaseURL); err == nil && u.Hostname() != "" {
			s.ZentaoScheme = u.Scheme
			s.ZentaoHost = u.Hostname()
			if p := u.Port(); p != "" {
				fmt.Sscanf(p, "%d", &s.ZentaoPort)
			}
			s.ZentaoBaseURL = strings.TrimRight(s.ZentaoBaseURL, "/")
		}
	}
	if s.RedisKeyPrefixTemplate == "" {
		s.RedisKeyPrefixTemplate = "bugflow:ticket:{slug}:"
	}
	if s.PreviewMaxConcurrency <= 0 {
		s.PreviewMaxConcurrency = 2
	}
	if s.ContainerInternalFrontend <= 0 {
		s.ContainerInternalFrontend = 8000
	}
	if s.ContainerInternalBackend <= 0 {
		s.ContainerInternalBackend = 8001
	}
	if s.ContainerMemoryMB <= 0 {
		s.ContainerMemoryMB = 768
	}
	sort.Slice(s.Slots, func(i, j int) bool { return s.Slots[i].Slot < s.Slots[j].Slot })
	sort.Slice(s.PreviewSlots, func(i, j int) bool { return s.PreviewSlots[i].Slot < s.PreviewSlots[j].Slot })
	return s
}

// Get returns a copy of current business settings.
func (m *Manager) Get() BusinessSettings {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.clone(m.current)
}

// Update validates and persists new settings, recording a settings audit entry
// per changed key, then hot-swaps the in-memory copy.
func (m *Manager) Update(in BusinessSettings, actor string) (BusinessSettings, []string, error) {
	in = normalize(in)
	if err := Validate(in); err != nil {
		return m.Get(), nil, err
	}
	return m.apply(in, actor, "update")
}

// Reset restores shipped defaults (hot).
func (m *Manager) Reset(actor string) (BusinessSettings, []string, error) {
	def := Default()
	if err := Validate(def); err != nil {
		return m.Get(), nil, err
	}
	return m.apply(def, actor, "reset")
}

func (m *Manager) apply(in BusinessSettings, actor, action string) (BusinessSettings, []string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	old := m.current
	oldMap := toKeyMap(old)
	newMap := toKeyMap(in)
	changed := []string{}
	for k, nv := range newMap {
		ov := oldMap[k]
		if string(ov) != string(nv) {
			changed = append(changed, k)
		}
	}
	sort.Strings(changed)
	if len(changed) == 0 {
		m.current = m.clone(in)
		return m.clone(m.current), nil, nil
	}
	// Persist one settings row per changed key, plus an aggregated snapshot row.
	updates := map[string]store.SettingChange{}
	for _, k := range changed {
		updates[k] = store.SettingChange{Old: string(oldMap[k]), New: string(newMap[k])}
	}
	fullOld, _ := json.Marshal(old)
	fullNew, _ := json.Marshal(in)
	updates[storageKey] = store.SettingChange{Old: string(fullOld), New: string(fullNew)}
	if err := m.st.SaveSettings(updates, actor, action); err != nil {
		return m.clone(old), nil, err
	}
	m.current = m.clone(in)
	if m.bus != nil {
		m.bus.Publish("settings.updated", map[string]any{"changed": changed, "actor": actor, "action": action})
	}
	return m.clone(m.current), changed, nil
}

// Validate enforces strict bounds on all hot settings.
func Validate(s BusinessSettings) error {
	if s.ZentaoSyncIntervalMin < 1 || s.ZentaoSyncIntervalMin > 1440 {
		return errors.New("禅道同步间隔必须在 1–1440 分钟之间")
	}
	if s.ZentaoProductID <= 0 {
		return errors.New("禅道产品 ID 必须为正整数")
	}
	if s.ZentaoAssignedTo == "" {
		return errors.New("禅道指派人不能为空")
	}
	if s.ZentaoScheme != "http" && s.ZentaoScheme != "https" {
		return errors.New("禅道协议只能是 http 或 https")
	}
	if strings.TrimSpace(s.ZentaoHost) == "" {
		return errors.New("禅道主机不能为空")
	}
	if strings.ContainsAny(s.ZentaoHost, " /\\") {
		return errors.New("禅道主机格式非法")
	}
	if s.ZentaoPort < 0 || s.ZentaoPort > 65535 {
		return errors.New("禅道端口必须在 0–65535 之间（0 表示默认端口）")
	}
	if !(strings.HasPrefix(s.ZentaoBaseURL, "http://") || strings.HasPrefix(s.ZentaoBaseURL, "https://")) {
		return errors.New("禅道基址必须以 http:// 或 https:// 开头")
	}
	if s.WorkerMaxConcurrency < 1 || s.WorkerMaxConcurrency > 64 {
		return errors.New("Worker 最大并发必须在 1–64 之间")
	}
	if s.AnalystMaxConcurrency < 1 || s.AnalystMaxConcurrency > 10 {
		return errors.New("分析师并发上限必须在 1–10 之间")
	}
	if s.WorkerTimeoutMinutes < 1 || s.WorkerTimeoutMinutes > 1440 {
		return errors.New("Worker 超时必须在 1–1440 分钟之间")
	}
	if s.AnalystTimeoutMinutes < 1 || s.AnalystTimeoutMinutes > 1440 {
		return errors.New("分析师超时必须在 1–1440 分钟之间")
	}
	if len(s.Slots) < 1 || len(s.Slots) > 32 {
		return errors.New("执行槽位数量必须在 1–32 之间")
	}
	seenSlot := map[int]bool{}
	seenPort := map[int]bool{}
	enabledCount := 0
	for _, sl := range s.Slots {
		if sl.Slot < 1 || sl.Slot > 999 {
			return fmt.Errorf("槽位编号 %d 非法（必须在 1–999 之间）", sl.Slot)
		}
		if seenSlot[sl.Slot] {
			return fmt.Errorf("槽位 %d 重复定义", sl.Slot)
		}
		seenSlot[sl.Slot] = true
		if sl.PreviewPort < 1024 || sl.PreviewPort > 65535 || sl.BackendPort < 1024 || sl.BackendPort > 65535 {
			return fmt.Errorf("槽位 %d 的端口必须在 1024–65535 之间", sl.Slot)
		}
		if sl.PreviewPort == sl.BackendPort {
			return fmt.Errorf("槽位 %d 的预览端口与后端端口不能相同", sl.Slot)
		}
		if seenPort[sl.PreviewPort] || seenPort[sl.BackendPort] {
			return fmt.Errorf("槽位 %d 的端口与其它槽位冲突", sl.Slot)
		}
		seenPort[sl.PreviewPort] = true
		seenPort[sl.BackendPort] = true
		if sl.Enabled {
			enabledCount++
		}
	}
	if enabledCount == 0 {
		return errors.New("至少需要启用一个槽位")
	}
	if s.WorkerMaxConcurrency > enabledCount {
		return fmt.Errorf("Worker 最大并发（%d）不能超过已启用执行槽位数（%d）", s.WorkerMaxConcurrency, enabledCount)
	}
	if len(s.PreviewSlots) < 1 || len(s.PreviewSlots) > 16 {
		return errors.New("预览槽位数量必须在 1–16 之间")
	}
	seenPreviewSlot := map[int]bool{}
	previewEnabled := 0
	for _, sl := range s.PreviewSlots {
		if sl.Slot < 1 || sl.Slot > 99 {
			return fmt.Errorf("预览槽位编号 %d 非法（必须在 1–99 之间）", sl.Slot)
		}
		if seenPreviewSlot[sl.Slot] {
			return fmt.Errorf("预览槽位 %d 重复定义", sl.Slot)
		}
		seenPreviewSlot[sl.Slot] = true
		if sl.PreviewPort < 1024 || sl.PreviewPort > 65535 || sl.BackendPort < 1024 || sl.BackendPort > 65535 {
			return fmt.Errorf("预览槽位 %d 的端口必须在 1024–65535 之间", sl.Slot)
		}
		if sl.PreviewPort == sl.BackendPort {
			return fmt.Errorf("预览槽位 %d 的前端端口与后端端口不能相同", sl.Slot)
		}
		if seenPort[sl.PreviewPort] || seenPort[sl.BackendPort] {
			return fmt.Errorf("预览槽位 %d 的端口与其它槽位冲突", sl.Slot)
		}
		seenPort[sl.PreviewPort] = true
		seenPort[sl.BackendPort] = true
		if sl.Enabled {
			previewEnabled++
		}
	}
	if previewEnabled == 0 {
		return errors.New("至少需要启用一个预览槽位")
	}
	if s.PreviewMaxConcurrency < 1 || s.PreviewMaxConcurrency > previewEnabled {
		return fmt.Errorf("预览并发上限必须在 1–%d 之间（已启用预览槽位数）", previewEnabled)
	}
	if s.RuntimeMode != "legacy" && s.RuntimeMode != "container" {
		return errors.New("运行模式只能是 legacy 或 container")
	}
	if s.ContainerInternalFrontend == s.ContainerInternalBackend || s.ContainerInternalFrontend < 1 || s.ContainerInternalFrontend > 65535 || s.ContainerInternalBackend < 1 || s.ContainerInternalBackend > 65535 {
		return errors.New("容器内部端口配置非法")
	}
	if s.ContainerMemoryMB < 128 || s.ContainerMemoryMB > 16384 {
		return errors.New("容器内存限制必须在 128–16384 MB 之间")
	}
	if strings.TrimSpace(s.ContainerImage) == "" {
		return errors.New("容器镜像不能为空")
	}
	if len(s.BuildBackendCommand) == 0 || len(s.BuildFrontendCommand) == 0 {
		return errors.New("前后端构建命令不能为空")
	}
	for _, cmd := range [][]string{s.BuildBackendCommand, s.BuildFrontendCommand} {
		if err := validateArgs("构建命令", cmd); err != nil {
			return err
		}
	}
	if strings.TrimSpace(s.ProjectRoot) == "" || !strings.HasPrefix(s.ProjectRoot, "/") {
		return errors.New("项目根目录必须是绝对路径")
	}
	if len(s.ProjectRepos) == 0 {
		return errors.New("项目子仓库列表不能为空")
	}
	repoRe := regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	for _, r := range s.ProjectRepos {
		if !repoRe.MatchString(r) {
			return fmt.Errorf("子仓库名 %q 非法", r)
		}
	}
	if strings.TrimSpace(s.WorktreeDirTemplate) == "" {
		return errors.New("worktree 目录模板不能为空")
	}
	if strings.TrimSpace(s.DatabaseNameTemplate) == "" {
		return errors.New("数据库名模板不能为空")
	}
	branchRe := regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)
	if !branchRe.MatchString(s.WorktreeBranchPrefix) {
		return errors.New("分支前缀包含非法字符")
	}
	if !branchRe.MatchString(s.BaseBranch) {
		return errors.New("基线分支名非法")
	}
	if s.RemoteName == "" || strings.ContainsAny(s.RemoteName, " \t\n") {
		return errors.New("远端名非法")
	}
	if !strings.Contains(s.CommitMessageTemplate, "{bugID}") {
		return errors.New("提交信息模板必须包含 {bugID} 占位符")
	}
	if s.PreviewHost != "" {
		if s.PreviewHost == "localhost" || s.PreviewHost == "127.0.0.1" || s.PreviewHost == "::1" {
			return errors.New("预览主机禁止使用 localhost / 127.0.0.1，必须使用局域网 IP 或主机名")
		}
		if strings.ContainsAny(s.PreviewHost, " /\\") {
			return errors.New("预览主机格式非法")
		}
	}
	// 空命令模板表示使用平台内置通用适配器（git worktree + MySQL 建库/删库 + 分支清理），
	// 适配仅有前后端代码、没有 scripts/slug 或 AGENTS.md 的干净项目目录。
	if err := validateArgs("工作区创建命令", s.CommandTemplates.WorktreeCreate); err != nil {
		return err
	}
	if err := validateArgs("资源清理命令", s.CommandTemplates.WorktreeCleanup); err != nil {
		return err
	}
	if err := validateArgs("停止服务命令", s.CommandTemplates.WorktreeStop); err != nil {
		return err
	}
	if err := validateArgs("数据库清理命令", s.CommandTemplates.DBDelete); err != nil {
		return err
	}
	if err := validateArgs("已验收清理命令", s.CommandTemplates.CleanupMerged); err != nil {
		return err
	}
	if err := validateArgs("分支删除命令", s.CommandTemplates.BranchDelete); err != nil {
		return err
	}
	if strings.TrimSpace(s.EvidenceDirTemplate) == "" {
		return errors.New("验收材料目录模板不能为空")
	}
	if strings.TrimSpace(s.WorkerSystemPrompt) == "" || strings.TrimSpace(s.AnalystSystemPrompt) == "" {
		return errors.New("Worker / 分析师系统提示不能为空")
	}
	return nil
}

func validateArgs(name string, args []string) error {
	for i, a := range args {
		if strings.ContainsRune(a, 0) {
			return fmt.Errorf("%s 第 %d 个参数包含 NUL 字符", name, i+1)
		}
	}
	return nil
}

// DefaultJSON returns the default settings encoded as JSON.
func DefaultJSON() string {
	b, _ := json.Marshal(Default())
	return string(b)
}

// ValidatePreviewHost ensures a host is not loopback.
func ValidatePreviewHost(host string) error {
	if host == "" {
		return errors.New("empty host")
	}
	if host == "localhost" {
		return errors.New("禁止 localhost")
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return errors.New("禁止回环地址")
	}
	return nil
}
