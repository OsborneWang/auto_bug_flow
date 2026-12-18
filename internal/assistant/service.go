// Package assistant implements platform AI setup and diagnostic chat sessions.
package assistant

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"bugflow/internal/agent"
	"bugflow/internal/config"
	"bugflow/internal/events"
	"bugflow/internal/notify"
	"bugflow/internal/settings"
	"bugflow/internal/store"
)

// Service runs AI assistant sessions using the configured default analyst
// read-only Pi profile.
type Service struct {
	st       *store.Store
	cfg      *config.Config
	sm       *settings.Manager
	profiles *agent.Service
	bus      *events.Bus
	logger   *slog.Logger

	mu     sync.Mutex
	active map[int64]context.CancelFunc
}

func New(st *store.Store, cfg *config.Config, sm *settings.Manager, bus *events.Bus, profiles *agent.Service, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	s := &Service{st: st, cfg: cfg, sm: sm, profiles: profiles, bus: bus, logger: logger, active: map[int64]context.CancelFunc{}}
	// Reconcile sessions interrupted by a process restart.
	sessions, _ := st.ListAssistantSessions(0, 100)
	for _, sess := range sessions {
		if sess.Status == "running" {
			sess.Status = "failed"
			sess.Error = "助手进程被服务重启中断，请重新发送"
			_ = st.UpdateAssistantSession(sess)
		}
	}
	return s
}

func (s *Service) projectRoot() string {
	root := strings.TrimSpace(s.sm.Get().ProjectRoot)
	if root == "" {
		root = "."
	}
	return root
}

// CreateSession creates a new assistant conversation (optionally starting with a message).
func (s *Service) CreateSession(projectID, ticketID int64, kind, title, contextJSON string, initialMessage string, actor string) (*store.AssistantSession, error) {
	if projectID <= 0 {
		if p, _ := s.st.GetDefaultProject(); p != nil {
			projectID = p.ID
		} else {
			projectID = 1
		}
	}
	if kind == "" {
		if ticketID > 0 {
			kind = "ticket_diag"
		} else {
			kind = "project_setup"
		}
	}
	if title == "" {
		if ticketID > 0 {
			if t, _ := s.st.GetTicket(ticketID); t != nil {
				title = fmt.Sprintf("工单 #%d 排查：%s", t.ZentaoBugID, truncate(t.Title, 40))
			} else {
				title = "工单排查"
			}
		} else if kind == "project_setup" {
			title = "项目接入配置助手"
		} else {
			title = "AI 助手"
		}
	}
	ctx := contextJSON
	if ctx == "" || ctx == "{}" {
		if kind == "ticket_diag" && ticketID > 0 {
			ctx = s.ticketContext(ticketID)
		} else {
			ctx = s.projectContext()
		}
	}
	sess := &store.AssistantSession{
		ProjectID:   projectID,
		TicketID:    ticketID,
		Kind:        kind,
		Title:       title,
		PiSessionID: fmt.Sprintf("bf-assist-%d-%s", time.Now().UnixNano(), randomToken(4)),
		Status:      "idle",
		ContextJSON: ctx,
	}
	created, err := s.st.CreateAssistantSession(sess)
	if err != nil {
		return nil, err
	}
	s.publishSession(created)
	if strings.TrimSpace(initialMessage) != "" {
		if _, err := s.SendMessage(created.ID, initialMessage, actor); err != nil {
			return created, err
		}
	}
	return created, nil
}

func (s *Service) SendMessage(sessionID int64, content, actor string) (*store.AssistantMessage, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, errors.New("消息内容不能为空")
	}
	sess, err := s.st.GetAssistantSession(sessionID)
	if err != nil {
		return nil, err
	}
	if sess == nil {
		return nil, store.ErrNotFound
	}
	if len([]rune(content)) > 20000 {
		return nil, errors.New("消息内容过长（最多 20000 字）")
	}
	s.mu.Lock()
	if _, running := s.active[sessionID]; running || sess.Status == "running" {
		s.mu.Unlock()
		return nil, errors.New("助手正在思考/回复中，请稍候")
	}
	s.mu.Unlock()
	// Refresh ticket context before asking diagnostic questions if needed.
	if sess.Kind == "ticket_diag" && sess.TicketID > 0 {
		sess.ContextJSON = s.ticketContext(sess.TicketID)
	}
	sess.Error = ""
	sess.Status = "running"
	_ = s.st.UpdateAssistantSession(sess)
	hm, err := s.st.AddAssistantMessage(sessionID, "human", content, "{}")
	if err != nil {
		return nil, err
	}
	s.publishMessage(sessionID, hm)
	s.publishSession(sess)
	go s.run(sess, content, actor)
	return hm, nil
}

func (s *Service) publishSession(sess *store.AssistantSession) {
	if s.bus != nil && sess != nil {
		s.bus.Publish("assistant.updated", map[string]any{"session": sess})
	}
}

func (s *Service) publishMessage(sessionID int64, m *store.AssistantMessage) {
	if s.bus != nil && m != nil {
		s.bus.Publish("assistant.message", map[string]any{"session_id": sessionID, "message": m})
	}
}

func (s *Service) projectContext() string {
	cfg := s.sm.Get()
	b, _ := json.Marshal(map[string]any{
		"project_root":                     cfg.ProjectRoot,
		"project_repos":                    cfg.ProjectRepos,
		"worktree_template":                cfg.WorktreeDirTemplate,
		"base_branch":                      cfg.BaseBranch,
		"remote_name":                      cfg.RemoteName,
		"branch_prefix":                    cfg.WorktreeBranchPrefix,
		"build_backend":                    cfg.BuildBackendCommand,
		"build_frontend":                   cfg.BuildFrontendCommand,
		"runtime_mode":                     cfg.RuntimeMode,
		"container_image":                  cfg.ContainerImage,
		"container_jar_path":               cfg.ContainerJarPath,
		"container_dist_path":              cfg.ContainerDistPath,
		"container_internal_frontend_port": cfg.ContainerInternalFrontend,
		"container_internal_backend_port":  cfg.ContainerInternalBackend,
		"database_name_template":           cfg.DatabaseNameTemplate,
		"redis_key_prefix_template":        cfg.RedisKeyPrefixTemplate,
		"execution_slots":                  cfg.Slots,
		"preview_slots":                    cfg.PreviewSlots,
		"worker_max_concurrency":           cfg.WorkerMaxConcurrency,
		"preview_max_concurrency":          cfg.PreviewMaxConcurrency,
	})
	return string(b)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func (s *Service) ticketContext(ticketID int64) string {
	t, _ := s.st.GetTicket(ticketID)
	if t == nil {
		return "{}"
	}
	runs, _ := s.st.ListRunsByTicket(ticketID, 8)
	runList := []map[string]any{}
	for _, r := range runs {
		runList = append(runList, map[string]any{
			"id": r.ID, "role": r.Role, "kind": r.Kind, "status": r.Status,
			"error": truncate(r.Error, 800), "verification_ok": r.VerificationOK,
			"verification": truncate(r.VerificationJSON, 1200),
			"result_json":  truncate(r.ResultJSON, 800),
			"final_text":   truncate(r.FinalText, 800),
		})
	}
	events, _ := s.st.ListTicketEvents(ticketID, 20)
	evList := []map[string]any{}
	for _, e := range events {
		evList = append(evList, map[string]any{"type": e.Type, "message": truncate(e.Message, 300), "actor": e.Actor, "created_at": e.CreatedAt})
	}
	ctxObj := map[string]any{
		"ticket": map[string]any{
			"id": t.ID, "bug_id": t.ZentaoBugID, "title": t.Title, "status": t.Status,
			"failed_from_status": t.FailedFromStatus, "last_failure_stage": t.LastFailureStage,
			"last_error": t.LastError, "clarity": t.Clarity, "priority": t.Priority,
			"severity": t.Severity, "slug": t.Slug, "branch": t.Branch, "worktree": t.Worktree,
			"db_name": t.DBName, "slot": t.Slot, "preview_url": t.PreviewURL,
			"zentao_gone": t.ZentaoGone, "zentao_flag": t.ZentaoFlag,
			"cleanup_status": t.CleanupStatus, "cleanup_error": t.CleanupError,
		},
		"recent_runs":    runList,
		"recent_events":  evList,
		"project_config": json.RawMessage(s.projectContext()),
	}
	b, _ := json.Marshal(ctxObj)
	return string(b)
}

var (
	projectConfigBlockRe = regexp.MustCompile("(?s)```(?:bugflow-project-config|json)[ \\t]*\\r?\\n(.*?)```")
)

func extractProjectDraft(text string) string {
	// Prefer an explicit bugflow-project-config fence, then any last fenced JSON object.
	explicit := regexp.MustCompile("(?s)```bugflow-project-config[ \\t]*\\r?\\n(.*?)```")
	if m := explicit.FindAllStringSubmatch(text, -1); len(m) > 0 {
		candidate := strings.TrimSpace(m[len(m)-1][1])
		if json.Valid([]byte(candidate)) {
			return candidate
		}
	}
	all := regexp.MustCompile("(?s)```(?:json)?[ \\t]*\\r?\\n(.*?)```").FindAllStringSubmatch(text, -1)
	for i := len(all) - 1; i >= 0; i-- {
		candidate := strings.TrimSpace(all[i][1])
		if json.Valid([]byte(candidate)) && strings.Contains(candidate, "{") {
			return candidate
		}
	}
	return ""
}

func assistantSystemPrompt() string {
	return `你是 BugFlow 平台的 AI 接入与诊断助手。你只能只读查看项目目录与平台上下文，绝不能修改文件、执行命令或泄露密钥/Cookie/密码。

【项目接入模式】
- 阅读项目目录结构、构建配置（pom.xml/package.json）、已有启动产物路径等，帮助用户完成平台内的「项目适配配置」。
- 遇到不确定项（构建命令、基线分支、产物路径、数据库/缓存、端口等）先向用户提问，不要臆测。
- 当你要给出完整/更新的项目配置建议时，在回复最后附一个固定代码块：
` + "```bugflow-project-config" + `
{"project_repos":["frontend","backend"],"base_branch":"main","worktree_dir_template":"{root}/.worktrees/{slug}","worktree_branch_prefix":"feat/","remote_name":"origin","database_name_template":"app_{slug_underscored}","redis_key_prefix_template":"app:ticket:{slug}:","commit_message_template":"fix: {bugID} {bugTitle}","evidence_dir_template":"{root}/.workflow/changes/{slug}","runtime_mode":"container","container_image":"...","container_jar_path":"backend/target/app.jar","container_dist_path":"frontend/dist","build_backend_command":["mvn","package"],"build_frontend_command":["pnpm","build"],"command_templates":{"worktree_create":["git","-C","{root}/{repo}","worktree","add","{worktree}/{repo}","-b","{branch}"],"worktree_stop":[],"db_delete":[],"worktree_cleanup":[],"cleanup_merged":[],"legacy_destroy":[],"branch_delete":["git","-C","{root}/{repo}","branch","-D","{branch}"]}}
` + "```" + `
- 只输出需要变更或完整字段；应用前必须由用户点击确认。

【故障诊断模式】
- 结合平台提供的工单/错误/最近运行/事件上下文分析原因，给出可操作建议；需要人工确认时提出具体问题。
- 如果建议修改平台配置，也按上面的 bugflow-project-config 代码块输出建议。

用中文简洁回复。`
}

func (s *Service) readOnlyProfile() (*store.Profile, error) {
	p, err := s.st.GetDefaultProfile("analyst")
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, errors.New("未配置默认分析师 Profile，无法启动 AI 助手")
	}
	if avail := s.profiles.Availability(p); avail == nil || !avail.Available {
		reason := "runtime 不可用"
		if avail != nil && avail.Reason != "" {
			reason = avail.Reason
		}
		return nil, fmt.Errorf("分析师 Profile 不可用: %s", reason)
	}
	return p, nil
}

func (s *Service) run(sess *store.AssistantSession, userContent, actor string) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	s.mu.Lock()
	s.active[sess.ID] = cancel
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.active, sess.ID)
		s.mu.Unlock()
	}()
	fail := func(msg string) {
		sess.Status = "failed"
		sess.Error = msg
		_ = s.st.UpdateAssistantSession(sess)
		s.publishSession(sess)
		m, _ := s.st.AddAssistantMessage(sess.ID, "system", "助手运行失败："+msg, "{}")
		s.publishMessage(sess.ID, m)
	}
	profile, err := s.readOnlyProfile()
	if err != nil {
		fail(err.Error())
		return
	}
	cfg := s.sm.Get()
	cwd := strings.TrimSpace(cfg.ProjectRoot)
	if sess.Kind == "ticket_diag" && sess.TicketID > 0 {
		if t, _ := s.st.GetTicket(sess.TicketID); t != nil && t.Worktree != "" {
			if st, err := os.Stat(t.Worktree); err == nil && st.IsDir() {
				cwd = t.Worktree
			}
		}
	}
	if st, err := os.Stat(cwd); err != nil || !st.IsDir() {
		fail("项目目录不存在或不可访问: " + cwd)
		return
	}
	ctxText := sess.ContextJSON
	// Redact accidental secret keys from context before sending to the model.
	ctxText = redactSecrets(ctxText)
	prompt := fmt.Sprintf("## 平台上下文（JSON）\n%s\n\n## 用户消息\n%s\n", truncate(ctxText, 24000), truncate(userContent, 12000))
	// Ensure profile tools remain read-only for the assistant.
	savedTools := profile.Tools
	profile.Tools = readOnlyTools(profile.Tools)
	exe, args, env, err := s.profiles.BuildCommand(profile, agent.BuildOptions{
		SessionID:    sess.PiSessionID,
		SessionDir:   filepath.Join(s.cfg.DataDir, "assistant_sessions"),
		Prompt:       prompt,
		GlobalPrompt: assistantSystemPrompt(),
		Env:          []string{"BUGFLOW_ASSISTANT_SESSION_ID=" + fmt.Sprintf("%d", sess.ID)},
	})
	profile.Tools = savedTools
	if err != nil {
		fail("构建助手运行时命令失败: " + err.Error())
		return
	}
	parser := agent.NewStreamParser(agent.StreamCallbacks{})
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = cwd
	cmd.Env = env
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		fail(err.Error())
		return
	}
	stderrBuf := &strings.Builder{}
	cmd.Stderr = &limitedWriter{buf: stderrBuf, max: 32 * 1024}
	if err := cmd.Start(); err != nil {
		fail("启动 Pi 助手进程失败: " + err.Error())
		return
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		br := bufio.NewReaderSize(stdout, 64*1024)
		for {
			line, rerr := br.ReadString('\n')
			if len(line) > 0 {
				trimmed := strings.TrimRight(line, "\r\n")
				parser.HandleLine(trimmed)
				// Stream compact updates over SSE.
				if s.bus != nil {
					switch {
					case strings.Contains(line, `"type":"message_update"`) || strings.Contains(line, `"type": "message_update"`):
						s.bus.Publish("assistant.output", map[string]any{"session_id": sess.ID, "stream": "event", "line": truncate(trimmed, 4000)})
					}
				}
			}
			if rerr != nil {
				break
			}
		}
	}()
	wg.Wait()
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		fail("助手运行超时或已取消")
		return
	}
	if waitErr != nil {
		msg := "Pi 助手进程退出失败: " + waitErr.Error()
		if tail := strings.TrimSpace(stderrBuf.String()); tail != "" {
			msg += "：" + tailTail(tail, 500)
		}
		fail(msg)
		return
	}
	// Check verification if session file exists; assistant uses same fail-closed model verification.
	finalText := strings.TrimSpace(parser.FinalText)
	if finalText == "" {
		// Some final responses arrive only in session file; try parser assistant messages last.
		if len(parser.Assistant) > 0 {
			finalText = strings.TrimSpace(parser.FinalText)
		}
	}
	if finalText == "" {
		fail("助手未返回文本内容")
		return
	}
	if draft := extractProjectDraft(finalText); draft != "" {
		sess.DraftConfig = draft
	}
	am, err := s.st.AddAssistantMessage(sess.ID, "assistant", finalText, "{}")
	if err == nil {
		s.publishMessage(sess.ID, am)
	}
	sess.Status = "idle"
	sess.Error = ""
	_ = s.st.UpdateAssistantSession(sess)
	s.publishSession(sess)
	// Notify human that assistant has a reply / possibly needs an answer.
	body := truncate(finalText, 300)
	if strings.Contains(finalText, "?") || strings.Contains(finalText, "？") {
		body = "AI 助手提出了问题，等待你的回复：" + body
	}
	notify.Create(s.st, s.bus, "assistant_reply", "AI 助手回复："+sess.Title, body, sess.TicketID)
	_ = actor
}

func readOnlyTools(tools string) string {
	// Intersect with known read-only tools; if profile has no tools, use default read-only set.
	allowed := map[string]bool{"read": true, "grep": true, "find": true, "ls": true}
	if strings.TrimSpace(tools) == "" {
		return "read,grep,find,ls"
	}
	var out []string
	for _, t := range strings.Split(tools, ",") {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if allowed[t] {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return "read,grep,find,ls"
	}
	return strings.Join(out, ",")
}

func redactSecrets(s string) string {
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return s
	}
	redactValue(v)
	b, _ := json.Marshal(v)
	return string(b)
}

func redactValue(v any) {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			lk := strings.ToLower(k)
			if strings.Contains(lk, "password") || strings.Contains(lk, "secret") || strings.Contains(lk, "cookie") || strings.Contains(lk, "token") {
				x[k] = "***REDACTED***"
				continue
			}
			redactValue(val)
		}
	case []any:
		for _, item := range x {
			redactValue(item)
		}
	}
}

func tailTail(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[len(r)-n:])
}

type limitedWriter struct {
	buf *strings.Builder
	max int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.buf.Len() < l.max {
		remain := l.max - l.buf.Len()
		if len(p) > remain {
			l.buf.Write(p[:remain])
		} else {
			l.buf.Write(p)
		}
	}
	return len(p), nil
}

func randomToken(n int) string {
	const chars = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	if f, err := os.Open("/dev/urandom"); err == nil {
		_, _ = f.Read(b)
		_ = f.Close()
		for i := range b {
			b[i] = chars[int(b[i])%len(chars)]
		}
		return string(b)
	}
	return fmt.Sprintf("%x", time.Now().UnixNano())
}
