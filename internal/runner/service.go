package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"bugflow/internal/agent"
	"bugflow/internal/config"
	"bugflow/internal/container"
	"bugflow/internal/events"
	"bugflow/internal/gitops"
	"bugflow/internal/lease"
	"bugflow/internal/settings"
	"bugflow/internal/store"
	"bugflow/internal/ticket"
)

// Service runs analyst and worker agent processes, schedules queued work,
// orchestrates acceptance merges, and reconciles processes after restarts.
type Service struct {
	st         *store.Store
	cfg        *config.Config
	sm         *settings.Manager
	bus        *events.Bus
	profiles   *agent.Service
	tickets    *ticket.Service
	leases     *lease.Service
	containers *container.Service
	logger     *slog.Logger

	ctx    context.Context
	cancel context.CancelFunc
	wake   chan struct{}

	mu                 sync.Mutex
	active             map[int64]*activeRun
	dispatchingTickets map[int64]bool
	dispatchingCount   int
	wg                 sync.WaitGroup
}

// New creates a runner service.
func New(st *store.Store, cfg *config.Config, sm *settings.Manager, bus *events.Bus, profiles *agent.Service, tickets *ticket.Service, leases *lease.Service, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		st: st, cfg: cfg, sm: sm, bus: bus, profiles: profiles, tickets: tickets, leases: leases, logger: logger,
		wake: make(chan struct{}, 1), active: map[int64]*activeRun{}, dispatchingTickets: map[int64]bool{},
	}
}

// SetContainer wires optional container runtime (used in container mode).
func (s *Service) SetContainer(c *container.Service) { s.containers = c }

// Start reconciles persisted runs and launches scheduling/reconciliation loops.
func (s *Service) Start(parent context.Context) {
	s.ctx, s.cancel = context.WithCancel(parent)
	s.reconcileOnStartup()
	s.wg.Add(3)
	go func() { defer s.wg.Done(); s.schedulerLoop() }()
	go func() { defer s.wg.Done(); s.heartbeatLoop() }()
	go func() { defer s.wg.Done(); s.orphanLoop() }()
	s.Wake()
}

// Stop cancels loops and waits for them (active runtime processes are left for
// next startup reconciliation, or killed by the caller via Cancel).
func (s *Service) Stop() {
	if s.cancel != nil {
		s.cancel()
	}
	s.wg.Wait()
}

// Wake triggers the scheduler loop.
func (s *Service) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) reconcileOnStartup() {
	runs, err := s.st.ListRunsByStatus([]string{"starting", "running", "queued"})
	if err != nil {
		return
	}
	for _, r := range runs {
		if r.Status == "queued" {
			if r.Role == "worker" {
				// Worker runs are only created right before process start; a queued
				// worker run after restart cannot be resumed safely.
				r.Status = "failed"
				r.Error = "服务重启：未启动的 Worker 运行已中断"
				r.EndedAt = store.Now()
				_ = s.st.UpdateRun(r)
			}
			continue
		}
		if r.PID > 0 && lease.ProcessAlive(r.PID) {
			// Orphan process from previous service instance: record visibility,
			// never allocate its slot again.
			r.Orphan = true
			_ = s.st.UpdateRun(r)
			_ = s.st.UpdateRunOrphan(r.ID, true)
			if t, _ := s.st.GetTicket(r.TicketID); t != nil {
				s.tickets.Event(t, "orphan_detected", fmt.Sprintf("检测到重启前遗留的孤儿%s进程（PID %d），请在资源页关注或回收", roleLabel(r.Role), r.PID), "system", map[string]any{"run_id": r.ID, "pid": r.PID})
				s.tickets.PublishTicket(t)
			}
			continue
		}
		// Process gone: mark interrupted.
		errMsg := "服务重启：运行进程已不存在（运行中断）"
		r.Status = "failed"
		r.Error = errMsg
		r.Orphan = false
		r.EndedAt = store.Now()
		_ = s.st.UpdateRun(r)
		if t, _ := s.st.GetTicket(r.TicketID); t != nil {
			if r.Role == "worker" && t.Status == ticket.StatusRunning {
				_, _ = s.tickets.MarkFailed(t.ID, "system", "worker", errMsg, "run_interrupted", "服务重启，Worker 运行中断")
			} else if r.Role == "analyst" {
				s.tickets.Event(t, "analyst_failed", "服务重启，分析师运行中断，可重新触发", "system", map[string]any{"run_id": r.ID})
				s.tickets.PublishTicket(t)
			}
		}
	}
}

func (s *Service) schedulerLoop() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-s.wake:
			s.schedule()
		case <-ticker.C:
			s.schedule()
		}
	}
}

func (s *Service) schedule() {
	cfg := s.sm.Get()
	// Analyst runs (independent concurrency cap, do not consume worker slots).
	for {
		active, err := s.st.CountActiveRuns("analyst")
		if err != nil || active >= cfg.AnalystMaxConcurrency {
			break
		}
		run, err := s.st.NextQueuedRun("analyst")
		if err != nil || run == nil {
			break
		}
		if err := s.startAnalystRun(run); err != nil {
			s.logger.Warn("start analyst run failed", "run_id", run.ID, "error", err)
		}
	}

	// Queued worker tickets (FIFO).
	queued, err := s.st.QueuedTickets()
	if err != nil {
		return
	}
	for _, t := range queued {
		s.mu.Lock()
		if s.dispatchingTickets[t.ID] {
			s.mu.Unlock()
			continue
		}
		s.mu.Unlock()
		activeWorkers, _ := s.st.CountActiveRuns("worker")
		s.mu.Lock()
		total := activeWorkers + s.dispatchingCount
		if total >= cfg.WorkerMaxConcurrency {
			s.mu.Unlock()
			break
		}
		if !s.leases.CanAllocate(t.ID) {
			s.mu.Unlock()
			continue
		}
		s.dispatchingTickets[t.ID] = true
		s.dispatchingCount++
		s.mu.Unlock()
		ticketID := t.ID
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			defer func() {
				s.mu.Lock()
				delete(s.dispatchingTickets, ticketID)
				s.dispatchingCount--
				s.mu.Unlock()
				s.Wake()
			}()
			s.dispatchWorker(ticketID)
		}()
	}
}

func (s *Service) dispatchWorker(ticketID int64) {
	t, err := s.st.GetTicket(ticketID)
	if err != nil || t == nil || t.Status != ticket.StatusQueued {
		return
	}
	// Resolve default worker profile before claiming a slot so an unavailable
	// runtime fails cleanly without holding resources.
	profile, perr := s.st.GetDefaultProfile("worker")
	if perr != nil || profile == nil {
		s.failDispatchWithoutRun(t, "未配置启用的默认 Worker Profile")
		return
	}
	if avail := s.profiles.Availability(profile); avail == nil || !avail.Available {
		reason := "runtime 不可用"
		if avail != nil {
			reason = avail.Reason
		}
		s.failDispatchWithoutRun(t, "Worker Profile 不可用: "+reason)
		return
	}
	// Determine whether this is a retry on an existing worktree.
	prevRuns, _ := s.st.ListRunsByTicket(t.ID, 50)
	hadWorker := false
	for _, r := range prevRuns {
		if r.Role == "worker" {
			hadWorker = true
			break
		}
	}
	alloc, err := s.leases.AllocateAndPrepare(context.Background(), t)
	if err != nil {
		if errors.Is(err, lease.ErrNoCapacity) {
			return // stay queued, scheduler will retry
		}
		// Workspace preparation failed and slot was rolled back.
		_, _ = s.tickets.MarkFailed(t.ID, "scheduler", "worktree", err.Error(), "dispatch_failed", "准备隔离工作区失败："+err.Error())
		return
	}
	// queued -> running
	t2, err := s.tickets.Transition(t.ID, ticket.StatusRunning, "scheduler", "dispatch_started",
		fmt.Sprintf("已分配槽位 %d（slug: %s），开始执行 Worker", alloc.Slot, alloc.Slug),
		map[string]any{"slot": alloc.Slot, "slug": alloc.Slug, "worktree": alloc.Worktree, "branch": alloc.Branch, "db_name": alloc.DBName, "preview_url": alloc.PreviewURL})
	if err != nil {
		// Ticket changed state concurrently; ensure cleanup happens.
		if cur, _ := s.st.GetTicket(t.ID); cur != nil && ticket.Terminal(cur.Status) {
			s.leases.TriggerCleanup(t.ID, "")
		}
		return
	}
	kind := "worker_dispatch"
	if hadWorker {
		kind = "worker_retry"
	}
	if _, lerr := s.launchWorker(t2, alloc, kind, "", "scheduler"); lerr != nil {
		s.logger.Warn("launch worker failed", "ticket_id", t.ID, "error", lerr)
	}
}

func (s *Service) failDispatchWithoutRun(t *store.Ticket, msg string) {
	_, _ = s.tickets.MarkFailed(t.ID, "scheduler", "profile", msg, "dispatch_failed", "派发失败："+msg)
}

func (s *Service) heartbeatLoop() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.mu.Lock()
			runs := make([]*activeRun, 0, len(s.active))
			for _, ar := range s.active {
				runs = append(runs, ar)
			}
			s.mu.Unlock()
			for _, ar := range runs {
				_ = s.st.UpdateRunHeartbeat(ar.run.ID)
				if ar.alloc != nil && ar.alloc.Slot > 0 {
					_ = s.st.TouchSlotHeartbeat(ar.alloc.Slot)
				}
			}
		}
	}
}

func (s *Service) orphanLoop() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			orphans, err := s.st.ListOrphanRuns()
			if err != nil {
				continue
			}
			for _, r := range orphans {
				if lease.ProcessAlive(r.PID) {
					continue
				}
				errMsg := "孤儿进程已退出（中断）"
				r.Status = "failed"
				r.Error = errMsg
				r.Orphan = false
				r.EndedAt = store.Now()
				_ = s.st.UpdateRun(r)
				if t, _ := s.st.GetTicket(r.TicketID); t != nil {
					if r.Role == "worker" && t.Status == ticket.StatusRunning {
						_, _ = s.tickets.MarkFailed(t.ID, "system", "worker", errMsg, "orphan_exited", "孤儿 Worker 进程已退出，任务失败可重试")
					} else {
						s.tickets.Event(t, "orphan_exited", fmt.Sprintf("孤儿%s进程已退出（PID %d）", roleLabel(r.Role), r.PID), "system", map[string]any{"run_id": r.ID})
						s.tickets.PublishTicket(t)
					}
				}
			}
			// Reconcile slots whose ticket is terminal but lease remains.
			s.leases.RefreshSlotHealth()
		}
	}
}

// ---- analyst runs ----

// TriggerAnalyst enqueues an analyst run for discussion or plan update.
func (s *Service) TriggerAnalyst(ticketID int64, actor, instruction string, updatePlan bool) (*store.Run, error) {
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, store.ErrNotFound
	}
	if t.Status != ticket.StatusNeedsClarification && t.Status != ticket.StatusPlanReview && t.Status != ticket.StatusPendingTriage {
		return nil, ticket.Conflict("当前状态（%s）不能触发分析师", ticketStatusLabel(t.Status))
	}
	active, err := s.st.HasActiveRunForTicket(ticketID, "analyst")
	if err != nil {
		return nil, err
	}
	if active {
		return nil, ticket.Conflict("该工单已有进行中的分析师任务，请等待完成或稍后重试")
	}
	profile, err := s.requireDefaultProfile("analyst")
	if err != nil {
		return nil, ticket.ValidationError{Msg: err.Error()}
	}
	cfg := s.sm.Get()
	sessionID := t.AnalystSessionID
	if sessionID == "" {
		sessionID = fmt.Sprintf("bf-t%d-a-%s", t.ID, randomToken(4))
		if err := s.st.UpdateTicketSessionID(t.ID, "analyst", sessionID); err != nil {
			return nil, err
		}
		t.AnalystSessionID = sessionID
	}
	plans, _ := s.st.ListPlans(ticketID)
	var plan *store.Plan
	for i := range plans {
		if plans[i].Status == "draft" || plans[i].Status == "approved" {
			plan = &plans[i]
			break // newest first
		}
	}
	msgs, _ := s.st.ListMessages(ticketID)
	kind := "analyst_discuss"
	if updatePlan {
		kind = "analyst_plan_update"
	}
	prompt := buildAnalystPrompt(t, cfg, plan, msgs, instruction, updatePlan)
	run := &store.Run{
		TicketID:        ticketID,
		Role:            "analyst",
		Kind:            kind,
		ProfileID:       profile.ID,
		ProfileName:     profile.Name,
		ProfileSnapshot: profile.SnapshotJSON(),
		SessionID:       sessionID,
		Status:          "queued",
		Worktree:        cfg.ProjectRoot,
		Prompt:          prompt,
	}
	if _, err := s.st.CreateRun(run); err != nil {
		return nil, err
	}
	s.tickets.Event(t, "analyst_queued", fmt.Sprintf("分析师任务已入队（%s）", kind), actor, map[string]any{"run_id": run.ID, "kind": kind})
	s.publishRunUpdated(run)
	s.tickets.PublishTicket(t)
	s.Wake()
	return run, nil
}

func (s *Service) requireDefaultProfile(role string) (*store.Profile, error) {
	p, err := s.st.GetDefaultProfile(role)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, fmt.Errorf("未配置启用的默认 %s Profile", roleLabel(role))
	}
	if avail := s.profiles.Availability(p); avail == nil || !avail.Available {
		reason := "runtime 不可用"
		if avail != nil && avail.Reason != "" {
			reason = avail.Reason
		}
		return nil, fmt.Errorf("%s Profile（%s）不可用: %s", roleLabel(role), p.Name, reason)
	}
	return p, nil
}

// startAnalystRun launches the already-frozen queued analyst run.
func (s *Service) startAnalystRun(run *store.Run) error {
	t, err := s.st.GetTicket(run.TicketID)
	if err != nil || t == nil {
		return s.failQueuedRun(run, "工单不存在")
	}
	profile := &store.Profile{}
	if err := json.Unmarshal([]byte(run.ProfileSnapshot), profile); err != nil || profile.Model == "" {
		// Fall back to current default profile if snapshot is corrupt.
		p, perr := s.st.GetDefaultProfile("analyst")
		if perr != nil || p == nil {
			return s.failQueuedRun(run, "无法解析冻结的 Profile 快照")
		}
		profile = p
		run.ProfileID = p.ID
		run.ProfileName = p.Name
		run.ProfileSnapshot = p.SnapshotJSON()
	}
	cfg := s.sm.Get()
	sessionDir := s.cfg.DataDir + "/sessions"
	evidenceDir := gitops.RenderTemplate(cfg.EvidenceDirTemplate, gitops.Context{Root: cfg.ProjectRoot, Slug: t.Slug, BugID: t.ZentaoBugID, BugTitle: t.Title})
	envList := envForRun("analyst", run.Kind, cfg, t, nil, "", evidenceDir)
	msgs, _ := s.st.ListMessages(t.ID)
	exe, args, env, err := s.profiles.BuildCommand(profile, agent.BuildOptions{
		SessionID:    run.SessionID,
		SessionDir:   sessionDir,
		Prompt:       run.Prompt,
		GlobalPrompt: cfg.AnalystSystemPrompt,
		Env:          envList,
		ImagePaths:   recentImagePaths(msgs, 4, 8),
	})
	if err != nil {
		return s.failQueuedRun(run, "构建分析师命令失败: "+err.Error())
	}
	runDir := fmt.Sprintf("%s/runs/%d", s.cfg.DataDir, run.ID)
	run.EventsFile = runDir + "/events.jsonl"
	run.LogFile = runDir + "/stderr.log"
	run.Status = "starting"
	_ = s.st.UpdateRun(run)
	ar := s.newActiveRun(run, t, profile, nil)
	if err := s.startProcess(ar, exe, args, cfg.ProjectRoot, env); err != nil {
		return s.failQueuedRun(run, "启动分析师进程失败: "+err.Error())
	}
	return nil
}

func (s *Service) failQueuedRun(run *store.Run, msg string) error {
	run.Status = "failed"
	run.Error = msg
	run.EndedAt = store.Now()
	_ = s.st.UpdateRun(run)
	if t, _ := s.st.GetTicket(run.TicketID); t != nil {
		_, _ = s.st.AddTicketEvent(t.ID, "analyst_failed", "分析师任务启动失败："+msg, "{}", "system")
		s.tickets.PublishTicket(t)
	}
	s.publishRunUpdated(run)
	return errors.New(msg)
}

func randomToken(n int) string {
	const chars = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	f, err := os.Open("/dev/urandom")
	if err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	defer f.Close()
	_, _ = f.Read(b)
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)]
	}
	return string(b)
}

// ---- cancel / terminate ----

// ReplyNeedsInput resumes a worker after a human reply to a needs_input ticket.
func (s *Service) ReplyNeedsInput(ticketID int64, actor, content string) (*store.Ticket, error) {
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, store.ErrNotFound
	}
	if t.Status != ticket.StatusNeedsInput {
		return nil, ticket.Conflict("只有待补充状态可以回复并继续 Worker")
	}
	sl, err := s.st.GetSlotByTicket(ticketID)
	if err != nil || sl == nil {
		_, _ = s.tickets.MarkFailed(ticketID, actor, "runner", "工单缺少有效槽位租约，无法继续 Worker", "resume_failed", "继续 Worker 失败")
		cur, _ := s.st.GetTicket(ticketID)
		return cur, nil
	}
	t2, err := s.tickets.Transition(ticketID, ticket.StatusRunning, actor, "worker_resumed", "人工回复补充信息，继续 Worker 执行", map[string]any{"note": truncateRunes(content, 300)})
	if err != nil {
		return nil, err
	}
	alloc := &lease.Allocation{Slot: sl.Slot, Slug: sl.Slug, Branch: sl.Branch, Worktree: sl.Worktree, DBName: sl.DBName, PreviewURL: sl.PreviewURL, PreviewPort: sl.PreviewPort, BackendPort: sl.BackendPort, WorkerSession: t2.WorkerSessionID}
	if _, err := s.launchWorker(t2, alloc, "worker_resume", content, actor); err != nil {
		cur, _ := s.st.GetTicket(ticketID)
		return cur, nil
	}
	cur, _ := s.st.GetTicket(ticketID)
	return cur, nil
}

// RejectTicket sends awaiting_acceptance back to worker with feedback.
func (s *Service) RejectTicket(ticketID int64, actor, feedback string, attachmentIDs ...int64) (*store.Ticket, error) {
	if strings.TrimSpace(feedback) == "" && len(attachmentIDs) == 0 {
		return nil, ticket.ValidationError{Msg: "退回修改必须填写意见或附上图片"}
	}
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, store.ErrNotFound
	}
	if t.Status != ticket.StatusAwaitingAcceptance {
		return nil, ticket.Conflict("只有待验收状态可以退回修改")
	}
	var alloc *lease.Allocation
	sl, err := s.st.GetSlotByTicket(ticketID)
	if err == nil && sl != nil {
		alloc = &lease.Allocation{Slot: sl.Slot, Slug: sl.Slug, Branch: sl.Branch, Worktree: sl.Worktree, DBName: sl.DBName, PreviewURL: sl.PreviewURL, PreviewPort: sl.PreviewPort, BackendPort: sl.BackendPort, WorkerSession: t.WorkerSessionID}
	} else if s.sm.Get().RuntimeMode == "container" {
		alloc, err = s.leases.AllocateExisting(t)
		if err != nil {
			if errors.Is(err, lease.ErrNoCapacity) {
				return nil, ticket.Conflict("当前没有空闲执行槽位，请等待执行任务结束后再退回修改")
			}
			return nil, err
		}
	} else {
		return nil, ticket.Conflict("工单缺少有效槽位租约，无法退回修改")
	}
	if _, _, err := s.tickets.AddHumanMessage(ticketID, actor, feedback, "feedback", attachmentIDs...); err != nil {
		return nil, err
	}
	t2, err := s.tickets.Transition(ticketID, ticket.StatusRunning, actor, "rejected", "人工退回修改，继续 Worker 修复", map[string]any{"feedback": truncateRunes(feedback, 300)})
	if err != nil {
		return nil, err
	}
	alloc.WorkerSession = t2.WorkerSessionID
	if _, err := s.launchWorker(t2, alloc, "worker_fix", feedback, actor); err != nil {
		cur, _ := s.st.GetTicket(ticketID)
		return cur, nil
	}
	cur, _ := s.st.GetTicket(ticketID)
	return cur, nil
}

// TerminateWorker kills the active worker process group, leaving the ticket
// failed (retryable or cancellable).
func (s *Service) TerminateWorker(ticketID int64, actor string) (*store.Ticket, error) {
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, store.ErrNotFound
	}
	if t.Status != ticket.StatusRunning {
		return nil, ticket.Conflict("只有执行中的工单可以终止 Worker")
	}
	active := s.activeRunsForTicket(ticketID, "worker")
	if len(active) == 0 {
		// Could be orphan run tracked in DB.
		runs, _ := s.st.ListRunsByTicket(ticketID, 20)
		hasRunning := false
		for _, r := range runs {
			if r.Role == "worker" && (r.Status == "running" || r.Status == "starting") {
				hasRunning = true
			}
		}
		if !hasRunning {
			return nil, ticket.Conflict("当前没有运行中的 Worker 进程")
		}
	}
	for _, ar := range active {
		ar.setCancelReason("terminated")
	}
	_, terr := s.tickets.MarkFailed(ticketID, actor, "worker", "用户终止 Worker", "worker_terminated", "人工终止 Worker 进程（可重试或取消）")
	// Kill active processes and any DB-tracked orphan runs.
	for _, ar := range active {
		ar.kill()
	}
	s.killOrphanRunsForTicket(ticketID, "terminated", actor)
	cur, _ := s.st.GetTicket(ticketID)
	if terr != nil && cur != nil && cur.Status == t.Status {
		return cur, terr
	}
	return cur, nil
}

// CancelTicket cancels any non-terminal ticket, terminates processes, and
// triggers asynchronous resource cleanup.
func (s *Service) CancelTicket(ticketID int64, actor string) (*store.Ticket, error) {
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, store.ErrNotFound
	}
	if ticket.Terminal(t.Status) {
		return nil, ticket.Conflict("工单已处于终态（%s），不能取消", ticketStatusLabel(t.Status))
	}
	s.killAllForTicket(ticketID, "cancelled")
	t2, err := s.tickets.Transition(ticketID, ticket.StatusCancelled, actor, "cancel", "人工取消工单", map[string]any{"previous_status": t.Status})
	if err != nil {
		return nil, err
	}
	s.leases.TriggerCleanup(ticketID, "")
	return t2, nil
}

type activeRun struct {
	svc      *Service
	run      *store.Run
	ticket   *store.Ticket
	profile  *store.Profile
	alloc    *lease.Allocation
	parser   *agent.StreamParser
	cmd      *exec.Cmd
	eventsF  *os.File
	logF     *os.File
	timer    *time.Timer
	stderrMu sync.Mutex
	stderr   strings.Builder
	mu       sync.Mutex
	reason   string
	timedOut bool
}

func (s *Service) activeRunsForTicket(ticketID int64, role string) []*activeRun {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*activeRun
	for _, ar := range s.active {
		if ar.run.TicketID == ticketID && (role == "" || ar.run.Role == role) {
			out = append(out, ar)
		}
	}
	return out
}

func (s *Service) killOrphanRunsForTicket(ticketID int64, reason, actor string) {
	runs, _ := s.st.ListRunsByTicket(ticketID, 20)
	for _, r := range runs {
		if r.Status != "running" && r.Status != "starting" {
			continue
		}
		s.mu.Lock()
		_, managed := s.active[r.ID]
		s.mu.Unlock()
		if managed {
			continue
		}
		if r.PID > 0 {
			lease.KillProcessGroup(r.PID)
		}
		r.Status = "killed"
		r.Error = "人工终止（" + reason + "）"
		r.Orphan = false
		r.EndedAt = store.Now()
		_ = s.st.UpdateRun(r)
		s.publishRunUpdated(r)
	}
}

func (s *Service) killAllForTicket(ticketID int64, reason string) {
	active := s.activeRunsForTicket(ticketID, "")
	for _, ar := range active {
		ar.setCancelReason(reason)
	}
	for _, ar := range active {
		ar.kill()
	}
	s.killOrphanRunsForTicket(ticketID, reason, "system")
	// Queued runs for this ticket (e.g. analyst) are marked killed.
	runs, _ := s.st.ListRunsByTicket(ticketID, 50)
	for _, r := range runs {
		if r.Status == "queued" {
			r.Status = "killed"
			r.Error = "工单已取消"
			r.EndedAt = store.Now()
			_ = s.st.UpdateRun(r)
			s.publishRunUpdated(r)
		}
	}
}

// publishRunUpdated broadcasts compact run state over SSE.
func (s *Service) publishRunUpdated(r *store.Run) {
	if s.bus == nil || r == nil {
		return
	}
	var ver any
	if r.VerificationJSON != "" && r.VerificationJSON != "{}" {
		_ = json.Unmarshal([]byte(r.VerificationJSON), &ver)
	}
	s.bus.Publish("run.updated", map[string]any{
		"id": r.ID, "ticket_id": r.TicketID, "role": r.Role, "kind": r.Kind, "status": r.Status,
		"exit_code": r.ExitCode, "error": r.Error, "verification_ok": r.VerificationOK, "verification": ver,
		"preview_url": r.PreviewURL, "result_json": r.ResultJSON, "result_raw": r.ResultRaw,
		"result_parse_error": r.ResultParseError, "final_text": r.FinalText, "session_file": r.SessionFile,
		"started_at": r.StartedAt, "ended_at": r.EndedAt,
	})
}

func (s *Service) emitOutput(ar *activeRun, payload map[string]any) {
	if s.bus == nil || ar == nil || ar.run == nil {
		return
	}
	payload["run_id"] = ar.run.ID
	payload["ticket_id"] = ar.run.TicketID
	payload["role"] = ar.run.Role
	payload["kind"] = ar.run.Kind
	s.bus.Publish("run.output", payload)
}
