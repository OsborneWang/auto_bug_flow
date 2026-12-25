// Package container manages lightweight per-ticket runtime containers.
package container

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"bugflow/internal/config"
	"bugflow/internal/events"
	"bugflow/internal/gitops"
	"bugflow/internal/settings"
	"bugflow/internal/store"
	"bugflow/internal/ticket"
)

type Service struct {
	st     *store.Store
	cfg    *config.Config
	sm     *settings.Manager
	bus    *events.Bus
	logger *slog.Logger
	docker string
}

func New(st *store.Store, cfg *config.Config, sm *settings.Manager, bus *events.Bus, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	bin := resolveDockerBin()
	if strings.Contains(bin, string(filepath.Separator)) {
		logger.Debug("docker cli resolved", "path", bin)
	}
	return &Service{st: st, cfg: cfg, sm: sm, bus: bus, logger: logger, docker: bin}
}

// resolveDockerBin locates the Docker CLI even when BugFlow runs under systemd
// with a minimal PATH that omits ~/.local/bin (rootless Docker default).
func resolveDockerBin() string {
	if bin := strings.TrimSpace(os.Getenv("BUGFLOW_DOCKER_BIN")); bin != "" {
		return bin
	}
	if p, err := exec.LookPath("docker"); err == nil {
		return p
	}
	candidates := []string{}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidates = append(candidates, filepath.Join(home, ".local", "bin", "docker"))
	}
	candidates = append(candidates, "/usr/local/bin/docker", "/usr/bin/docker")
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return p
		}
	}
	return "docker"
}

// SetDockerBin overrides the docker binary path (used by tests).
func (s *Service) SetDockerBin(bin string) { s.docker = bin }

// StopTicketContainers stops both preview and execution containers for a ticket.
// Preview failures and execution failures are both returned to the caller.
func (s *Service) StopTicketContainers(ticketID int64) error {
	pvErr := s.StopTicketPreview(ticketID)
	execErr := s.StopExecution(ticketID)
	return errors.Join(pvErr, execErr)
}

// containerNoProxy builds NO_PROXY for containers so internal DB/Redis/preview
// hosts never go through an HTTP proxy. Host values come from settings; common
// private network ranges are included as defaults.
func containerNoProxy(cfg settings.BusinessSettings) string {
	items := []string{
		strings.TrimSpace(cfg.ContainerDBHost),
		strings.TrimSpace(cfg.ContainerRedisHost),
		strings.TrimSpace(cfg.PreviewHost),
		"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "127.0.0.1", "localhost",
	}
	seen := map[string]bool{}
	out := []string{}
	for _, item := range items {
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return strings.Join(out, ",")
}

func (s *Service) publishSlots() {
	if s.bus != nil {
		s.bus.Publish("slot.updated", map[string]any{"reason": "preview"})
	}
}

func (s *Service) dockerRun(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, s.docker, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		tail := strings.TrimSpace(string(out))
		if len(tail) > 1200 {
			tail = tail[len(tail)-1200:]
		}
		return tail, fmt.Errorf("docker %s: %w (%s)", strings.Join(args[:min(2, len(args))], " "), err, tail)
	}
	return strings.TrimSpace(string(out)), nil
}

func (s *Service) containerName(ticketID int64, slotID int) string {
	return fmt.Sprintf("bugflow-preview-t%d-p%d", ticketID, slotID)
}

func replacePlaceholders(tpl string, t *store.Ticket) string {
	r := strings.NewReplacer(
		"{root}", "",
		"{slug}", t.Slug,
		"{bugID}", fmt.Sprintf("%d", t.ZentaoBugID),
		"{bug_id}", fmt.Sprintf("%d", t.ZentaoBugID),
		"{db}", t.DBName,
		"{branch}", t.Branch,
		"{worktree}", t.Worktree,
	)
	out := r.Replace(tpl)
	return strings.TrimSpace(out)
}

func (s *Service) resolveHost(cfg settings.BusinessSettings) (string, error) {
	host, err := gitops.ResolvePreviewHost(cfg)
	if err != nil {
		return "", err
	}
	return host, nil
}

func (s *Service) ensureFrontendDist(ctx context.Context, cfg settings.BusinessSettings, t *store.Ticket) (string, error) {
	dist := filepath.Join(t.Worktree, cfg.ContainerDistPath)
	if st, err := os.Stat(dist); err == nil && st.IsDir() {
		if _, err := os.Stat(filepath.Join(dist, "index.html")); err == nil {
			return dist, nil
		}
	}
	if len(cfg.BuildFrontendCommand) == 0 {
		return "", fmt.Errorf("前端构建产物不存在：%s，且未配置前端构建命令", dist)
	}
	// Derive repo directory from the first path segment of the dist path (e.g. frontend/dist).
	clean := filepath.Clean(cfg.ContainerDistPath)
	parts := strings.Split(clean, string(filepath.Separator))
	if len(parts) == 0 || parts[0] == "." || parts[0] == ".." {
		return "", fmt.Errorf("无法推导前端构建目录：%s", cfg.ContainerDistPath)
	}
	repoDir := filepath.Join(t.Worktree, parts[0])
	if st, err := os.Stat(repoDir); err != nil || !st.IsDir() {
		return "", fmt.Errorf("前端仓库目录不存在：%s", repoDir)
	}
	buildCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(buildCtx, cfg.BuildFrontendCommand[0], cfg.BuildFrontendCommand[1:]...)
	cmd.Dir = repoDir
	// Use the frontend build's prod/local env as configured by command args (default pnpm build = prod).
	out, err := cmd.CombinedOutput()
	if err != nil {
		tail := strings.TrimSpace(string(out))
		if len(tail) > 1000 {
			tail = tail[len(tail)-1000:]
		}
		return "", fmt.Errorf("前端构建失败：%v（%s）", err, tail)
	}
	if _, err := os.Stat(filepath.Join(dist, "index.html")); err != nil {
		return "", fmt.Errorf("前端构建完成但未找到 %s/index.html", dist)
	}
	return dist, nil
}

func (s *Service) execContainerName(ticketID int64) string {
	return fmt.Sprintf("bugflow-exec-t%d", ticketID)
}

// StartExecution starts/restarts the execution runtime container for a ticket,
// mapping its current execution slot ports to fixed internal container ports.
func (s *Service) StartExecution(ticketID int64) error {
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return err
	}
	if t == nil {
		return store.ErrNotFound
	}
	sl, err := s.st.GetSlotByTicket(ticketID)
	if err != nil {
		return err
	}
	if sl == nil {
		return ticket.Conflict("工单没有有效的执行槽位租约，无法启动执行容器")
	}
	if t.Worktree == "" {
		return ticket.Conflict("工单没有 worktree，无法启动执行容器")
	}
	if st, err := os.Stat(t.Worktree); err != nil || !st.IsDir() {
		return ticket.Conflict("工单 worktree 不存在：" + t.Worktree)
	}
	cfg := s.sm.Get()
	jarPath := filepath.Join(t.Worktree, cfg.ContainerJarPath)
	if st, err := os.Stat(jarPath); err != nil || st.IsDir() {
		return ticket.Conflict("后端构建产物不存在：" + jarPath + "（请先构建后端）")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	if _, err := s.dockerRun(ctx, "image", "inspect", cfg.ContainerImage); err != nil {
		return ticket.Conflict("容器镜像不存在：" + cfg.ContainerImage)
	}
	if _, err := s.ensureFrontendDist(ctx, cfg, t); err != nil {
		return ticket.ValidationError{Msg: err.Error()}
	}
	name := s.execContainerName(ticketID)
	_, _ = s.dockerRun(ctx, "rm", "-f", name)
	redisPrefix := replacePlaceholders(cfg.RedisKeyPrefixTemplate, t)
	worktreeAbs, _ := filepath.Abs(t.Worktree)
	args := []string{
		"run", "-d", "--name", name,
		"--label", "bugflow.role=exec",
		"--label", fmt.Sprintf("bugflow.ticket=%d", ticketID),
		"--memory", fmt.Sprintf("%dm", cfg.ContainerMemoryMB),
		"--publish", fmt.Sprintf("0.0.0.0:%d:%d", sl.PreviewPort, cfg.ContainerInternalFrontend),
		"--publish", fmt.Sprintf("0.0.0.0:%d:%d", sl.BackendPort, cfg.ContainerInternalBackend),
		"--volume", worktreeAbs + ":/workspace:ro",
		"--env", fmt.Sprintf("BUGFLOW_FRONTEND_PORT=%d", cfg.ContainerInternalFrontend),
		"--env", fmt.Sprintf("BUGFLOW_BACKEND_PORT=%d", cfg.ContainerInternalBackend),
		"--env", fmt.Sprintf("BUGFLOW_JAR_PATH=/workspace/%s", filepath.ToSlash(cfg.ContainerJarPath)),
		"--env", fmt.Sprintf("BUGFLOW_DIST_PATH=/workspace/%s", filepath.ToSlash(cfg.ContainerDistPath)),
		"--env", "BUGFLOW_JAVA_OPTS=" + cfg.ContainerJavaOpts,
		"--env", "BUGFLOW_DB_HOST=" + cfg.ContainerDBHost,
		"--env", fmt.Sprintf("BUGFLOW_DB_PORT=%d", cfg.ContainerDBPort),
		"--env", "BUGFLOW_DB_NAME=" + t.DBName,
		"--env", "BUGFLOW_DB_USER=" + cfg.ContainerDBUser,
		"--env", "BUGFLOW_DB_PASSWORD=" + cfg.ContainerDBPassword,
		"--env", "BUGFLOW_REDIS_HOST=" + cfg.ContainerRedisHost,
		"--env", fmt.Sprintf("BUGFLOW_REDIS_PORT=%d", cfg.ContainerRedisPort),
		"--env", "BUGFLOW_REDIS_PREFIX=" + redisPrefix,
		"--env", "NO_PROXY=" + containerNoProxy(cfg),
		cfg.ContainerImage,
	}
	if out, rerr := s.dockerRun(ctx, args...); rerr != nil {
		_, _ = s.dockerRun(context.Background(), "rm", "-f", name)
		return errors.New("启动执行容器失败：" + out)
	}
	deadline := time.Now().Add(90 * time.Second)
	for {
		if gitops.PortInUse(sl.PreviewPort) && gitops.PortInUse(sl.BackendPort) {
			break
		}
		if time.Now().After(deadline) {
			_, _ = s.dockerRun(context.Background(), "rm", "-f", name)
			return errors.New("执行容器启动超时：端口未监听")
		}
		select {
		case <-ctx.Done():
			return errors.New("执行容器启动超时/取消")
		case <-time.After(800 * time.Millisecond):
		}
	}
	return nil
}

// StopExecution stops the execution runtime container and waits for its ports
// to be released.
func (s *Service) StopExecution(ticketID int64) error {
	name := s.execContainerName(ticketID)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// Inspect published ports BEFORE removing the container so we can verify
	// port release even when the execution slot lease was already released.
	var hostPorts []int
	if out, err := s.dockerRun(ctx, "inspect", "-f", "{{range $p, $conf := .HostConfig.PortBindings}}{{range $conf}}{{.HostPort}} {{end}}{{end}}", name); err == nil {
		for _, f := range strings.Fields(out) {
			var p int
			if _, err := fmt.Sscanf(f, "%d", &p); err == nil && p > 0 {
				hostPorts = append(hostPorts, p)
			}
		}
	}
	out, err := s.dockerRun(ctx, "rm", "-f", name)
	if err != nil {
		if strings.Contains(out, "No such container") || strings.Contains(out, "No such object") {
			return nil
		}
		return fmt.Errorf("停止执行容器 %s 失败：%w", name, err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		busy := false
		for _, p := range hostPorts {
			if gitops.PortInUse(p) {
				busy = true
				break
			}
		}
		if !busy {
			break
		}
		if time.Now().After(deadline) {
			return errors.New("执行容器已停止但端口仍未释放")
		}
		time.Sleep(250 * time.Millisecond)
	}
	s.publishSlots()
	return nil
}

// StartPreview starts (or returns existing) on-demand preview container for an
// awaiting_acceptance ticket, claiming a dedicated preview slot.
func (s *Service) StartPreview(ticketID int64) (*store.PreviewSlot, error) {
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, store.ErrNotFound
	}
	if t.Status != ticket.StatusAwaitingAcceptance {
		return nil, ticket.Conflict("只有待验收状态的工单可以启动预览（当前：%s）", ticket.StatusLabels[t.Status])
	}
	if existing, err := s.st.GetPreviewSlotByTicket(ticketID); err == nil && existing != nil {
		return existing, nil
	}
	cfg := s.sm.Get()
	slots, err := s.st.ListPreviewSlots()
	if err != nil {
		return nil, err
	}
	active := 0
	var chosen *store.PreviewSlot
	for _, sl := range slots {
		if sl.Status == "leased" || sl.Status == "starting" || sl.Status == "cleaning" {
			active++
		}
	}
	if active >= cfg.PreviewMaxConcurrency {
		return nil, ticket.Conflict("预览槽位已满（最多同时 %d 个预览），请先停止一个预览", cfg.PreviewMaxConcurrency)
	}
	for _, sl := range slots {
		if !sl.Enabled || sl.Status != "free" {
			continue
		}
		if gitops.PortInUse(sl.FrontendPort) || gitops.PortInUse(sl.BackendPort) {
			continue
		}
		chosen = sl
		break
	}
	if chosen == nil {
		return nil, ticket.Conflict("没有可用的空闲预览槽位")
	}
	if t.Worktree == "" {
		return nil, ticket.Conflict("工单没有 worktree，无法启动预览")
	}
	if st, err := os.Stat(t.Worktree); err != nil || !st.IsDir() {
		return nil, ticket.Conflict("工单 worktree 不存在：" + t.Worktree)
	}
	host, err := s.resolveHost(cfg)
	if err != nil {
		return nil, ticket.ValidationError{Msg: err.Error()}
	}
	jarPath := filepath.Join(t.Worktree, cfg.ContainerJarPath)
	if st, err := os.Stat(jarPath); err != nil || st.IsDir() {
		return nil, ticket.Conflict("后端构建产物不存在：" + jarPath + "（请先由 Worker 构建后端）")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	if _, err := s.dockerRun(ctx, "image", "inspect", cfg.ContainerImage); err != nil {
		return nil, ticket.Conflict("容器镜像不存在：" + cfg.ContainerImage + "；请先构建运行时镜像")
	}
	if _, err := s.ensureFrontendDist(ctx, cfg, t); err != nil {
		return nil, ticket.ValidationError{Msg: err.Error()}
	}
	name := s.containerName(ticketID, chosen.ID)
	previewURL := fmt.Sprintf("http://%s:%d", host, chosen.FrontendPort)
	claimed, err := s.st.ClaimPreviewSlot(chosen.ID, ticketID, name, previewURL)
	if err != nil {
		return nil, err
	}
	if claimed == nil {
		return nil, ticket.Conflict("预览槽位已被占用")
	}
	_ = s.st.UpdatePreviewSlot(&store.PreviewSlot{
		ID: claimed.ID, FrontendPort: claimed.FrontendPort, BackendPort: claimed.BackendPort, Enabled: claimed.Enabled,
		Status: "starting", TicketID: ticketID, ContainerName: name, PreviewURL: previewURL, UpdatedAt: store.Now(),
	})
	s.publishSlots()
	// Remove stale container with same name if any.
	_, _ = s.dockerRun(ctx, "rm", "-f", name)
	redisPrefix := replacePlaceholders(cfg.RedisKeyPrefixTemplate, t)
	worktreeAbs, _ := filepath.Abs(t.Worktree)
	args := []string{
		"run", "-d", "--name", name,
		"--label", "bugflow.role=preview",
		"--label", fmt.Sprintf("bugflow.ticket=%d", ticketID),
		"--memory", fmt.Sprintf("%dm", cfg.ContainerMemoryMB),
		"--publish", fmt.Sprintf("0.0.0.0:%d:%d", claimed.FrontendPort, cfg.ContainerInternalFrontend),
		"--publish", fmt.Sprintf("0.0.0.0:%d:%d", claimed.BackendPort, cfg.ContainerInternalBackend),
		"--volume", worktreeAbs + ":/workspace:ro",
		"--env", fmt.Sprintf("BUGFLOW_FRONTEND_PORT=%d", cfg.ContainerInternalFrontend),
		"--env", fmt.Sprintf("BUGFLOW_BACKEND_PORT=%d", cfg.ContainerInternalBackend),
		"--env", fmt.Sprintf("BUGFLOW_JAR_PATH=/workspace/%s", filepath.ToSlash(cfg.ContainerJarPath)),
		"--env", fmt.Sprintf("BUGFLOW_DIST_PATH=/workspace/%s", filepath.ToSlash(cfg.ContainerDistPath)),
		"--env", "BUGFLOW_JAVA_OPTS=" + cfg.ContainerJavaOpts,
		"--env", "BUGFLOW_DB_HOST=" + cfg.ContainerDBHost,
		"--env", fmt.Sprintf("BUGFLOW_DB_PORT=%d", cfg.ContainerDBPort),
		"--env", "BUGFLOW_DB_NAME=" + t.DBName,
		"--env", "BUGFLOW_DB_USER=" + cfg.ContainerDBUser,
		"--env", "BUGFLOW_DB_PASSWORD=" + cfg.ContainerDBPassword,
		"--env", "BUGFLOW_REDIS_HOST=" + cfg.ContainerRedisHost,
		"--env", fmt.Sprintf("BUGFLOW_REDIS_PORT=%d", cfg.ContainerRedisPort),
		"--env", "BUGFLOW_REDIS_PREFIX=" + redisPrefix,
		"--env", "NO_PROXY=" + containerNoProxy(cfg),
		cfg.ContainerImage,
	}
	fail := func(msg string) (*store.PreviewSlot, error) {
		_, _ = s.dockerRun(context.Background(), "rm", "-f", name)
		sl, _ := s.st.GetPreviewSlot(claimed.ID)
		if sl != nil {
			sl.Status = "free"
			sl.TicketID = 0
			sl.ContainerName = ""
			sl.PreviewURL = ""
			sl.Error = ""
			_ = s.st.UpdatePreviewSlot(sl)
		} else {
			_ = s.st.ReleasePreviewSlot(claimed.ID)
		}
		s.publishSlots()
		return nil, errors.New(msg)
	}
	if out, rerr := s.dockerRun(ctx, args...); rerr != nil {
		return fail("启动预览容器失败：" + out)
	}
	// Wait until backend port is listening (front proxy starts earlier).
	deadline := time.Now().Add(90 * time.Second)
	for {
		if gitops.PortInUse(claimed.FrontendPort) && gitops.PortInUse(claimed.BackendPort) {
			break
		}
		if time.Now().After(deadline) {
			_, _ = s.dockerRun(context.Background(), "logs", "--tail", "40", name)
			return fail("预览容器启动超时：端口未监听（" + fmt.Sprintf("%d/%d", claimed.FrontendPort, claimed.BackendPort) + "）")
		}
		select {
		case <-ctx.Done():
			return fail("预览容器启动超时/取消")
		case <-time.After(800 * time.Millisecond):
		}
	}
	sl, _ := s.st.GetPreviewSlot(claimed.ID)
	if sl != nil {
		sl.Status = "leased"
		sl.PreviewURL = previewURL
		sl.ContainerName = name
		sl.Error = ""
		_ = s.st.UpdatePreviewSlot(sl)
		claimed = sl
	}
	portsJSON := fmt.Sprintf("[%d,%d]", claimed.FrontendPort, claimed.BackendPort)
	_ = s.st.UpdateTicketPreview(ticketID, previewURL, portsJSON)
	_, _ = s.st.AddTicketEvent(ticketID, "preview_started", fmt.Sprintf("按需预览容器已启动：%s（预览槽位 P%d）", previewURL, claimed.ID), "{}", "system")
	if t2, _ := s.st.GetTicket(ticketID); t2 != nil {
		if s.bus != nil {
			s.bus.Publish("ticket.updated", map[string]any{"id": t2.ID, "zentao_bug_id": t2.ZentaoBugID, "title": t2.Title, "status": t2.Status, "preview_url": t2.PreviewURL, "updated_at": t2.UpdatedAt})
		}
	}
	s.publishSlots()
	return claimed, nil
}

// StopTicketPreview stops the preview container for a ticket and releases the
// preview slot after verifying ports are free.
func (s *Service) StopTicketPreview(ticketID int64) error {
	sl, err := s.st.GetPreviewSlotByTicket(ticketID)
	if err != nil {
		return err
	}
	if sl == nil {
		return nil
	}
	return s.stopSlot(sl, "人工停止预览")
}

func (s *Service) stopSlot(sl *store.PreviewSlot, reason string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	name := sl.ContainerName
	if name == "" {
		name = s.containerName(sl.TicketID, sl.ID)
	}
	if out, err := s.dockerRun(ctx, "rm", "-f", name); err != nil {
		if !strings.Contains(out, "No such container") && !strings.Contains(out, "No such object") {
			sl.Status = "cleaning"
			sl.Error = "停止预览容器失败：" + err.Error()
			_ = s.st.UpdatePreviewSlot(sl)
			s.publishSlots()
			return errors.New(sl.Error)
		}
	}
	// Wait for published ports to be released.
	deadline := time.Now().Add(10 * time.Second)
	for gitops.PortInUse(sl.FrontendPort) || gitops.PortInUse(sl.BackendPort) {
		if time.Now().After(deadline) {
			sl.Status = "cleaning"
			sl.Error = "预览容器已移除但端口仍被占用，请重试清理"
			_ = s.st.UpdatePreviewSlot(sl)
			s.publishSlots()
			return errors.New(sl.Error)
		}
		time.Sleep(250 * time.Millisecond)
	}
	ticketID := sl.TicketID
	_ = s.st.ReleasePreviewSlot(sl.ID)
	if ticketID > 0 && s.sm.Get().RuntimeMode == "container" {
		// Avoid leaving stale execution-slot URLs/ports on the ticket after
		// on-demand preview stops.
		_ = s.st.UpdateTicketPreview(ticketID, "", "[]")
	}
	if ticketID > 0 {
		_, _ = s.st.AddTicketEvent(ticketID, "preview_stopped", "按需预览已停止，预览槽位 P"+fmt.Sprintf("%d", sl.ID)+" 已释放（"+reason+"）", "{}", "system")
		if s.bus != nil {
			if t, _ := s.st.GetTicket(ticketID); t != nil {
				s.bus.Publish("ticket.updated", map[string]any{"id": t.ID, "zentao_bug_id": t.ZentaoBugID, "title": t.Title, "status": t.Status, "preview_url": t.PreviewURL, "updated_at": t.UpdatedAt})
			}
		}
	}
	s.publishSlots()
	return nil
}

// ReconcileOnStartup removes stale preview containers/leases from a previous
// process and cleans up orphaned execution containers whose ticket is terminal,
// missing, or already released from its execution slot.
func (s *Service) ReconcileOnStartup() {
	if slots, err := s.st.ListPreviewSlots(); err == nil {
		for _, sl := range slots {
			if sl.Status == "leased" || sl.Status == "starting" || sl.Status == "cleaning" {
				_ = s.stopSlot(sl, "服务重启对账")
			}
		}
	}
	s.ReconcileExecutionContainers()
}

// ReconcileExecutionContainers removes execution containers labeled
// bugflow.role=exec that no longer own a matching active slot lease.
func (s *Service) ReconcileExecutionContainers() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := s.dockerRun(ctx, "ps", "-a", "--filter", "label=bugflow.role=exec", "--format", "{{.Names}}")
	if err != nil {
		s.logger.Warn("对账执行容器列表失败", "error", err)
		return
	}
	for _, name := range strings.Fields(out) {
		if !strings.HasPrefix(name, "bugflow-exec-t") {
			continue
		}
		var tid int64
		if _, err := fmt.Sscanf(strings.TrimPrefix(name, "bugflow-exec-t"), "%d", &tid); err != nil || tid <= 0 {
			continue
		}
		t, err := s.st.GetTicket(tid)
		if err != nil {
			continue
		}
		keep := false
		if t != nil && !ticket.Terminal(t.Status) {
			if sl, _ := s.st.GetSlotByTicket(tid); sl != nil {
				keep = true
			}
		}
		if keep {
			continue
		}
		if err := s.StopExecution(tid); err != nil {
			s.logger.Warn("清理孤儿执行容器失败", "container", name, "error", err)
		} else {
			s.logger.Info("已清理无租约的孤儿执行容器", "container", name)
		}
	}
}
