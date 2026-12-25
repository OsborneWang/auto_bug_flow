// Package lease manages worker slots, port pairs, worktree leases, cleanup,
// and process-group termination.
package lease

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"bugflow/internal/events"
	"bugflow/internal/gitops"
	"bugflow/internal/notify"
	"bugflow/internal/settings"
	"bugflow/internal/store"
	"bugflow/internal/ticket"
)

// ErrNoCapacity means no free slot with available ports is currently available.
var ErrNoCapacity = errors.New("没有空闲槽位或端口被占用")

// Service manages slot leases.
type Service struct {
	st      *store.Store
	sm      *settings.Manager
	bus     *events.Bus
	tickets *ticket.Service
	logger  *slog.Logger
	// stopContainers, when set (container runtime mode), stops preview and
	// execution containers for a ticket before slot release / workspace cleanup.
	stopContainers func(ticketID int64) error

	mu             sync.Mutex
	cleaning       map[int]bool
	warnedRegistry map[string]bool
	wg             sync.WaitGroup
}

// New creates a lease service.
func New(st *store.Store, sm *settings.Manager, bus *events.Bus, tickets *ticket.Service, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{st: st, sm: sm, bus: bus, tickets: tickets, logger: logger, cleaning: map[int]bool{}, warnedRegistry: map[string]bool{}}
}

// SetContainerStopper wires container teardown into slot/workspace cleanup so
// execution containers can never outlive their slot lease unnoticed.
func (s *Service) SetContainerStopper(fn func(ticketID int64) error) {
	s.stopContainers = fn
}

// Allocation is the result of preparing a workspace lease.
type Allocation struct {
	Slot          int
	Slug          string
	Branch        string
	Worktree      string
	DBName        string
	PreviewURL    string
	PreviewPort   int
	BackendPort   int
	WorkerSession string
}

// SyncSlotsFromSettings reconciles execution slots with hot settings.
func (s *Service) SyncSlotsFromSettings() error {
	cfg := s.sm.Get()
	seeds := make([]store.SlotSeed, 0, len(cfg.Slots))
	for _, sl := range cfg.Slots {
		seeds = append(seeds, store.SlotSeed{Slot: sl.Slot, PreviewPort: sl.PreviewPort, BackendPort: sl.BackendPort, Enabled: sl.Enabled})
	}
	return s.st.SyncSlots(seeds)
}

// SyncPreviewSlotsFromSettings reconciles dedicated preview slots with hot settings.
func (s *Service) SyncPreviewSlotsFromSettings() error {
	cfg := s.sm.Get()
	seeds := make([]store.PreviewSlotSeed, 0, len(cfg.PreviewSlots))
	for _, sl := range cfg.PreviewSlots {
		seeds = append(seeds, store.PreviewSlotSeed{ID: sl.Slot, FrontendPort: sl.PreviewPort, BackendPort: sl.BackendPort, Enabled: sl.Enabled})
	}
	return s.st.SyncPreviewSlots(seeds)
}

// RefreshSlotHealth performs live port and project-registry checks and marks
// free slots as blocked when either port is occupied or the slot is registered
// by an external project worktree. Locking serializes it with allocation.
func (s *Service) RefreshSlotHealth() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshHealthNoLock()
}

// RegistrySnapshot returns the current project .worktrees/*/module.yaml slot
// registrations for API/UI observability.
func (s *Service) RegistrySnapshot() gitops.RegistrySnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readRegistryLocked(s.sm.Get())
}

func (s *Service) readRegistryLocked(cfg settings.BusinessSettings) gitops.RegistrySnapshot {
	snap := gitops.ReadProjectRegistry(cfg)
	if s.warnedRegistry == nil {
		s.warnedRegistry = map[string]bool{}
	}
	for _, w := range snap.Warnings {
		if s.warnedRegistry[w] {
			continue
		}
		s.warnedRegistry[w] = true
		s.logger.Warn("忽略项目槽位登记文件", "warning", w)
	}
	return snap
}

func (s *Service) registryOwnedBySlot(sl *store.Slot, reg gitops.RegisteredSlot) bool {
	if sl.TicketID == 0 || sl.Slug == "" {
		return false
	}
	if reg.Slug == sl.Slug {
		return true
	}
	if t, _ := s.st.GetTicket(sl.TicketID); t != nil && t.Slug != "" && t.Slug == reg.Slug {
		return true
	}
	return false
}

// slotHealth computes whether a slot is externally blocked and a clear,
// combined reason string. selfCheck reports whether a registry entry actually
// belongs to the slot's current lease and must be ignored.
func (s *Service) slotHealth(sl *store.Slot, reg gitops.RegistrySnapshot, selfCheck func(gitops.RegisteredSlot) bool, ignoreRegistry bool) (bool, string) {
	busyPreview := gitops.PortInUse(sl.PreviewPort)
	busyBackend := gitops.PortInUse(sl.BackendPort)
	reasons := []string{}
	if !ignoreRegistry {
		if r, ok := reg.ForSlot(sl.Slot); ok && (selfCheck == nil || !selfCheck(r)) {
			reasons = append(reasons, fmt.Sprintf("项目槽位已被 %s 占用（来源: %s）", r.Slug, r.ModuleFile))
		}
	}
	if busyPreview || busyBackend {
		var ports []string
		if busyPreview {
			ports = append(ports, fmt.Sprintf("%d", sl.PreviewPort))
		}
		if busyBackend {
			ports = append(ports, fmt.Sprintf("%d", sl.BackendPort))
		}
		reasons = append(reasons, "端口被外部进程占用: "+strings.Join(ports, ", "))
	}
	return len(reasons) > 0, strings.Join(reasons, "；")
}

func (s *Service) refreshHealthNoLock() {
	slots, err := s.st.ListSlots()
	if err != nil {
		return
	}
	cfg := s.sm.Get()
	reg := s.readRegistryLocked(cfg)
	changed := false
	for _, sl := range slots {
		// Never touch active leases or in-progress cleanup; in particular a
		// ticket's own .worktrees/<slug>/module.yaml must not block reuse.
		if sl.Status != "free" && sl.Status != "blocked" {
			continue
		}
		blocked, errMsg := s.slotHealth(sl, reg, func(r gitops.RegisteredSlot) bool {
			return s.registryOwnedBySlot(sl, r)
		}, cfg.RuntimeMode == "container")
		if blocked {
			if sl.Status != "blocked" || sl.Error != errMsg {
				sl.Status = "blocked"
				sl.Error = errMsg
				sl.UpdatedAt = store.Now()
				_ = s.st.UpdateSlot(sl)
				changed = true
			}
		} else if sl.Status == "blocked" || sl.Error != "" {
			sl.Status = "free"
			sl.Error = ""
			sl.UpdatedAt = store.Now()
			_ = s.st.UpdateSlot(sl)
			changed = true
		}
	}
	if changed && s.bus != nil {
		s.bus.Publish("slot.updated", map[string]any{"reason": "health"})
	}
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano()%999999)
	}
	return hex.EncodeToString(b)
}

func (s *Service) slugAvailable(cfg settings.BusinessSettings, bugID int, t *store.Ticket, slug string) bool {
	if gitops.ValidateBugSlug(slug) != nil {
		return false
	}
	ctx := gitops.Context{Root: cfg.ProjectRoot, Slug: slug, BugID: bugID, BugTitle: t.Title}
	wt := gitops.RenderTemplate(cfg.WorktreeDirTemplate, ctx)
	if _, err := os.Stat(wt); err == nil {
		return false
	}
	if inUse, _ := s.st.SlugInUse(slug); inUse {
		return false
	}
	return true
}

func (s *Service) chooseSlug(cfg settings.BusinessSettings, bugID int, t *store.Ticket) string {
	name := gitops.SlugNameFromTitle(t.Title, 24)
	base := fmt.Sprintf("bug-%d-%s", bugID, name)
	for i := 1; i <= 100; i++ {
		slug := base
		if i > 1 {
			slug = fmt.Sprintf("%s-%d", base, i)
		}
		if s.slugAvailable(cfg, bugID, t, slug) {
			return slug
		}
	}
	for i := 0; i < 100; i++ {
		slug := fmt.Sprintf("%s-%s", base, randomHex(2))
		if s.slugAvailable(cfg, bugID, t, slug) {
			return slug
		}
	}
	return fmt.Sprintf("bug-%d-fix-%d", bugID, time.Now().UnixNano()%999999)
}

// AllocateAndPrepare claims a free slot, creates the isolated workspace via the
// project adapter command, and rolls back completely on failure.
func (s *Service) AllocateAndPrepare(ctx context.Context, t *store.Ticket) (*Allocation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Reuse an existing lease bound to this ticket (retry/reject flows). Its own
	// .worktrees/<slug>/module.yaml registration belongs to this lease and must
	// never block reuse.
	if existing, err := s.st.GetSlotByTicket(t.ID); err == nil && existing != nil {
		return s.allocationFromSlot(t, existing), nil
	}
	cfg := s.sm.Get()
	if strings.TrimSpace(t.Slug) != "" && strings.TrimSpace(t.Worktree) != "" {
		if st, err := os.Stat(t.Worktree); err == nil && st.IsDir() {
			return s.allocateExistingLocked(cfg, t)
		}
	}
	s.refreshHealthNoLock()
	slots, err := s.st.ListSlots()
	if err != nil {
		return nil, err
	}
	reg := s.readRegistryLocked(cfg)
	host, herr := gitops.ResolvePreviewHost(cfg)
	if herr != nil {
		return nil, fmt.Errorf("无法确定预览主机: %w", herr)
	}
	var chosen *store.Slot
	for _, sl := range slots {
		if !sl.Enabled {
			continue
		}
		if sl.Status != "free" {
			continue
		}
		// Re-check live ports and project registration under the allocation lock.
		if blocked, errMsg := s.slotHealth(sl, reg, nil, cfg.RuntimeMode == "container"); blocked {
			sl.Status = "blocked"
			sl.Error = errMsg
			_ = s.st.UpdateSlot(sl)
			continue
		}
		chosen = sl
		break
	}
	if chosen == nil {
		return nil, ErrNoCapacity
	}
	slug := s.chooseSlug(cfg, t.ZentaoBugID, t)
	branch := cfg.WorktreeBranchPrefix + slug
	createSlot := chosen.Slot
	createFe, createBe := chosen.PreviewPort, chosen.BackendPort
	if cfg.RuntimeMode == "container" {
		// In container mode the module.yaml worktree identity uses a stable
		// logical slot derived from ticket ID so execution slots can be reused
		// independently of the worktree registration.
		createSlot = 1000 + int(t.ID%4000)
		createFe = 8010 + (createSlot-1)*10
		createBe = createFe + 1
	}
	ctxObj := gitops.Context{
		Root: cfg.ProjectRoot, Slug: slug, Branch: branch, BugID: t.ZentaoBugID, BugTitle: t.Title,
		Slot: createSlot, PreviewPort: createFe, BackendPort: createBe,
	}
	ctxObj.Worktree = gitops.RenderTemplate(cfg.WorktreeDirTemplate, ctxObj)
	ctxObj.DBName = gitops.RenderTemplate(cfg.DatabaseNameTemplate, ctxObj)
	previewURL, err := gitops.PreviewURL(host, chosen.PreviewPort)
	if err != nil {
		return nil, err
	}
	claimed, err := s.st.ClaimSlot(chosen.Slot, t.ID, slug, ctxObj.Worktree, branch, previewURL, ctxObj.DBName)
	if err != nil {
		return nil, err
	}
	if claimed == nil {
		return nil, ErrNoCapacity
	}
	_ = s.st.AddLeaseHistory(&store.LeaseHistory{
		Slot: claimed.Slot, TicketID: t.ID, Slug: slug, Worktree: ctxObj.Worktree, Branch: branch,
		PreviewPort: claimed.PreviewPort, BackendPort: claimed.BackendPort, DBName: ctxObj.DBName,
		Action: "leased", Detail: fmt.Sprintf("为 Bug #%d 分配槽位", t.ZentaoBugID),
	})
	workerSession := t.WorkerSessionID
	if workerSession == "" {
		workerSession = fmt.Sprintf("bf-t%d-%s", t.ID, randomHex(4))
	}
	portsJSON, _ := json.Marshal([]int{claimed.PreviewPort, claimed.BackendPort})
	_ = s.st.UpdateTicketLease(t.ID, slug, branch, ctxObj.Worktree, ctxObj.DBName, claimed.Slot, previewURL, string(portsJSON), workerSession)
	t.Slug, t.Branch, t.Worktree, t.DBName, t.Slot, t.PreviewURL, t.PortsJSON, t.WorkerSessionID = slug, branch, ctxObj.Worktree, ctxObj.DBName, claimed.Slot, previewURL, string(portsJSON), workerSession

	res := gitops.CreateWorkspace(ctx, cfg, ctxObj)
	if res.ExitCode != 0 {
		msg := fmt.Sprintf("创建工作区失败（退出码 %d）: %s %s", res.ExitCode, truncate(res.Output, 700), res.Err)
		return nil, s.abortAllocationLocked(cfg, t, claimed, ctxObj, slug, branch, workerSession, msg)
	}
	if verr := s.verifyPreparedManifest(ctxObj); verr != nil {
		return nil, s.abortAllocationLocked(cfg, t, claimed, ctxObj, slug, branch, workerSession, verr.Error())
	}
	_ = s.st.AddLeaseHistory(&store.LeaseHistory{
		Slot: claimed.Slot, TicketID: t.ID, Slug: slug, Worktree: ctxObj.Worktree, Branch: branch,
		PreviewPort: claimed.PreviewPort, BackendPort: claimed.BackendPort, DBName: ctxObj.DBName,
		Action: "prepared", Detail: "工作区与预览租约准备完成",
	})
	s.publishSlots()
	return &Allocation{
		Slot: claimed.Slot, Slug: slug, Branch: branch, Worktree: ctxObj.Worktree, DBName: ctxObj.DBName,
		PreviewURL: previewURL, PreviewPort: claimed.PreviewPort, BackendPort: claimed.BackendPort,
		WorkerSession: workerSession,
	}, nil
}

// allocateExistingLocked claims a fresh execution slot for an existing
// worktree whose previous lease was released on awaiting_acceptance.
func (s *Service) allocateExistingLocked(cfg settings.BusinessSettings, t *store.Ticket) (*Allocation, error) {
	s.refreshHealthNoLock()
	slots, err := s.st.ListSlots()
	if err != nil {
		return nil, err
	}
	reg := s.readRegistryLocked(cfg)
	host, herr := gitops.ResolvePreviewHost(cfg)
	if herr != nil {
		return nil, fmt.Errorf("无法确定预览主机: %w", herr)
	}
	var chosen *store.Slot
	for _, sl := range slots {
		if !sl.Enabled || sl.Status != "free" {
			continue
		}
		if blocked, errMsg := s.slotHealth(sl, reg, nil, cfg.RuntimeMode == "container"); blocked {
			sl.Status = "blocked"
			sl.Error = errMsg
			_ = s.st.UpdateSlot(sl)
			continue
		}
		chosen = sl
		break
	}
	if chosen == nil {
		return nil, ErrNoCapacity
	}
	previewURL, err := gitops.PreviewURL(host, chosen.PreviewPort)
	if err != nil {
		return nil, err
	}
	claimed, err := s.st.ClaimSlot(chosen.Slot, t.ID, t.Slug, t.Worktree, t.Branch, previewURL, t.DBName)
	if err != nil {
		return nil, err
	}
	if claimed == nil {
		return nil, ErrNoCapacity
	}
	_ = s.st.AddLeaseHistory(&store.LeaseHistory{
		Slot: claimed.Slot, TicketID: t.ID, Slug: t.Slug, Worktree: t.Worktree, Branch: t.Branch,
		PreviewPort: claimed.PreviewPort, BackendPort: claimed.BackendPort, DBName: t.DBName,
		Action: "leased", Detail: fmt.Sprintf("为已有 worktree 的 Bug #%d 重新分配执行槽位", t.ZentaoBugID),
	})
	workerSession := t.WorkerSessionID
	if workerSession == "" {
		workerSession = fmt.Sprintf("bf-t%d-%s", t.ID, randomHex(4))
	}
	portsJSON, _ := json.Marshal([]int{claimed.PreviewPort, claimed.BackendPort})
	_ = s.st.UpdateTicketLease(t.ID, t.Slug, t.Branch, t.Worktree, t.DBName, claimed.Slot, previewURL, string(portsJSON), workerSession)
	t.Slot, t.PreviewURL, t.PortsJSON, t.WorkerSessionID = claimed.Slot, previewURL, string(portsJSON), workerSession
	s.publishSlots()
	return &Allocation{
		Slot: claimed.Slot, Slug: t.Slug, Branch: t.Branch, Worktree: t.Worktree, DBName: t.DBName,
		PreviewURL: previewURL, PreviewPort: claimed.PreviewPort, BackendPort: claimed.BackendPort,
		WorkerSession: workerSession,
	}, nil
}

// AllocateExisting claims a free execution slot for an existing worktree.
func (s *Service) AllocateExisting(t *store.Ticket) (*Allocation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, err := s.st.GetSlotByTicket(t.ID); err == nil && existing != nil {
		return s.allocationFromSlot(t, existing), nil
	}
	cfg := s.sm.Get()
	return s.allocateExistingLocked(cfg, t)
}

func pathExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

// verifyPreparedManifest checks the generated module.yaml against the claimed
// lease when the adapter supports it. Missing or unparsable files are tolerated
// (some adapters do not emit module.yaml); clear field mismatches fail closed.
func (s *Service) verifyPreparedManifest(ctxObj gitops.Context) error {
	mf := filepath.Join(ctxObj.Worktree, "module.yaml")
	info, err := os.Stat(mf)
	if err != nil {
		if !os.IsNotExist(err) {
			s.logger.Warn("无法检查创建后的 module.yaml", "path", mf, "error", err)
		}
		return nil
	}
	if info.IsDir() {
		return fmt.Errorf("创建后校验失败：%s 不是文件", mf)
	}
	m, err := gitops.ParseModuleManifest(mf)
	if err != nil {
		s.logger.Warn("解析创建后的 module.yaml 失败，跳过一致性校验", "path", mf, "error", err)
		return nil
	}
	mismatches := []string{}
	if m.Slug != "" && m.Slug != ctxObj.Slug {
		mismatches = append(mismatches, fmt.Sprintf("slug=%q（期望 %q）", m.Slug, ctxObj.Slug))
	}
	if m.Slot != 0 && m.Slot != ctxObj.Slot {
		mismatches = append(mismatches, fmt.Sprintf("slot=%d（期望 %d）", m.Slot, ctxObj.Slot))
	}
	if m.Ports.Frontend != 0 && m.Ports.Frontend != ctxObj.PreviewPort {
		mismatches = append(mismatches, fmt.Sprintf("ports.frontend=%d（期望 %d）", m.Ports.Frontend, ctxObj.PreviewPort))
	}
	if m.Ports.Backend != 0 && m.Ports.Backend != ctxObj.BackendPort {
		mismatches = append(mismatches, fmt.Sprintf("ports.backend=%d（期望 %d）", m.Ports.Backend, ctxObj.BackendPort))
	}
	if m.Database != "" && m.Database != ctxObj.DBName {
		mismatches = append(mismatches, fmt.Sprintf("database=%q（期望 %q）", m.Database, ctxObj.DBName))
	}
	if len(mismatches) > 0 {
		return fmt.Errorf("创建后校验 module.yaml 不一致：%s", strings.Join(mismatches, "，"))
	}
	return nil
}

// abortAllocationLocked releases the BugFlow lease and rolls back only the
// resources that were actually created. Early script rejection with no
// worktree/module.yaml must not run db_delete or destructive cleanup.
func (s *Service) abortAllocationLocked(cfg settings.BusinessSettings, t *store.Ticket, claimed *store.Slot, ctxObj gitops.Context, slug, branch, workerSession, msg string) error {
	mfPath := filepath.Join(ctxObj.Worktree, "module.yaml")
	wtExists := pathExists(ctxObj.Worktree)
	modExists := pathExists(mfPath)
	detail := msg + "；无需回滚（未创建任何资源）"
	if wtExists || modExists {
		cleanCtxObj := ctxObj
		if !modExists {
			// No module.yaml means the isolated DB may not exist yet; skip
			// db_delete and only clean any partially created worktree/branches.
			cleanCtxObj.DBName = ""
		}
		cleanCtx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		cr := gitops.CleanupWorkspace(cleanCtx, cfg, cleanCtxObj, false)
		cancel()
		detail = msg + "；" + cleanupSummary(cr)
	}
	_ = s.st.AddLeaseHistory(&store.LeaseHistory{
		Slot: claimed.Slot, TicketID: t.ID, Slug: slug, Worktree: ctxObj.Worktree, Branch: branch,
		PreviewPort: claimed.PreviewPort, BackendPort: claimed.BackendPort, DBName: ctxObj.DBName,
		Action: "prepare_failed", Detail: detail,
	})
	_ = s.st.ReleaseSlot(claimed.Slot)
	_ = s.st.UpdateTicketLease(t.ID, "", "", "", "", 0, "", "[]", workerSession)
	t.Slug, t.Branch, t.Worktree, t.DBName, t.Slot, t.PreviewURL, t.PortsJSON = "", "", "", "", 0, "", "[]"
	s.refreshHealthNoLock()
	s.publishSlots()
	return errors.New(detail)
}

func (s *Service) allocationFromSlot(t *store.Ticket, sl *store.Slot) *Allocation {
	sess := t.WorkerSessionID
	if sess == "" {
		sess = fmt.Sprintf("bf-t%d-%s", t.ID, randomHex(4))
		_ = s.st.UpdateTicketSessionID(t.ID, "worker", sess)
		t.WorkerSessionID = sess
	}
	return &Allocation{
		Slot: sl.Slot, Slug: sl.Slug, Branch: sl.Branch, Worktree: sl.Worktree, DBName: sl.DBName,
		PreviewURL: sl.PreviewURL, PreviewPort: sl.PreviewPort, BackendPort: sl.BackendPort, WorkerSession: sess,
	}
}

func cleanupSummary(cr gitops.CleanupResult) string {
	if cr.OK {
		return "已回滚清理"
	}
	if cr.Error != "" {
		return "回滚未完全成功: " + cr.Error
	}
	return "回滚完成"
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// AttachRun records the active run and process group on the slot.
func (s *Service) AttachRun(slot int, runID int64, pid int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sl, err := s.st.GetSlot(slot)
	if err != nil || sl == nil {
		return
	}
	sl.RunID = runID
	sl.PID = pid
	sl.HeartbeatAt = store.Now()
	_ = s.st.UpdateSlot(sl)
	s.publishSlots()
}

// Heartbeat updates the slot heartbeat timestamp.
func (s *Service) Heartbeat(slot int) {
	if slot <= 0 {
		return
	}
	sl, err := s.st.GetSlot(slot)
	if err != nil || sl == nil || sl.Status != "leased" {
		return
	}
	sl.HeartbeatAt = store.Now()
	_ = s.st.UpdateSlot(sl)
}

func (s *Service) publishSlots() {
	if s.bus != nil {
		s.bus.Publish("slot.updated", map[string]any{})
	}
}

// TriggerCleanup schedules asynchronous cleanup for a ticket. If it still
// holds an execution slot lease, cleanup releases that slot; in container mode
// the slot may already be free/reused, so cleanup runs against ticket fields.
func (s *Service) TriggerCleanup(ticketID int64, evidence string) {
	t, err := s.st.GetTicket(ticketID)
	if err != nil || t == nil {
		return
	}
	sl, _ := s.st.GetSlotByTicket(ticketID)
	if sl != nil {
		merged := t.Status == ticket.StatusMerged
		s.startCleanup(int64(sl.Slot), ticketID, merged, t.AcceptedBy, evidence)
		return
	}
	if strings.TrimSpace(t.Worktree) == "" && strings.TrimSpace(t.Slug) == "" {
		if s.stopContainers != nil && ticketID > 0 {
			_ = s.stopContainers(ticketID)
		}
		_ = s.st.UpdateTicketCleanup(ticketID, "cleaned", "", store.Now())
		if t2, _ := s.st.GetTicket(ticketID); t2 != nil {
			s.tickets.PublishTicket(t2)
		}
		return
	}
	merged := t.Status == ticket.StatusMerged
	s.startTicketCleanup(ticketID, merged, t.AcceptedBy, evidence)
}

func (s *Service) startTicketCleanup(ticketID int64, merged bool, acceptedBy, evidence string) {
	key := -int(ticketID)
	s.mu.Lock()
	if s.cleaning[key] {
		s.mu.Unlock()
		return
	}
	s.cleaning[key] = true
	s.mu.Unlock()
	_ = s.st.UpdateTicketCleanup(ticketID, "cleaning", "", "")
	if t, _ := s.st.GetTicket(ticketID); t != nil && t.Slug != "" {
		_ = s.st.AddLeaseHistory(&store.LeaseHistory{Slot: 0, TicketID: ticketID, Slug: t.Slug, Worktree: t.Worktree, Branch: t.Branch, DBName: t.DBName, Action: "cleaning_started", Detail: "开始按工单资源清理（执行槽位已释放）"})
	}
	if t, _ := s.st.GetTicket(ticketID); t != nil {
		s.tickets.PublishTicket(t)
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			s.mu.Lock()
			delete(s.cleaning, key)
			s.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
		defer cancel()
		s.cleanupSlotSync(ctx, 0, ticketID, merged, acceptedBy, evidence)
	}()
}

func (s *Service) startCleanup(slot, ticketID int64, merged bool, acceptedBy, evidence string) {
	s.mu.Lock()
	if s.cleaning[int(slot)] {
		s.mu.Unlock()
		return
	}
	s.cleaning[int(slot)] = true
	s.mu.Unlock()

	_ = s.st.SetSlotStatus(int(slot), "cleaning", "")
	_ = s.st.UpdateTicketCleanup(ticketID, "cleaning", "", "")
	_ = s.st.AddLeaseHistory(&store.LeaseHistory{Slot: int(slot), TicketID: ticketID, Action: "cleaning_started", Detail: "开始清理并复查端口/worktree/分支"})
	s.publishSlots()
	if t, _ := s.st.GetTicket(ticketID); t != nil {
		s.tickets.PublishTicket(t)
	}

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			s.mu.Lock()
			delete(s.cleaning, int(slot))
			s.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
		defer cancel()
		s.cleanupSlotSync(ctx, int(slot), ticketID, merged, acceptedBy, evidence)
	}()
}

// Wait blocks until all background cleanup goroutines finish (used in tests/shutdown).
func (s *Service) Wait() { s.wg.Wait() }

// CanAllocate reports whether the ticket can be dispatched now: it either
// already holds a lease, or at least one enabled free slot has both ports free.
func (s *Service) CanAllocate(ticketID int64) bool {
	if sl, err := s.st.GetSlotByTicket(ticketID); err == nil && sl != nil {
		return true
	}
	slots, err := s.st.ListSlots()
	if err != nil {
		return false
	}
	cfg := s.sm.Get()
	reg := gitops.ReadProjectRegistry(cfg)
	for _, sl := range slots {
		if !sl.Enabled {
			continue
		}
		if sl.Status != "free" && sl.Status != "blocked" {
			continue
		}
		if cfg.RuntimeMode != "container" {
			if _, ok := reg.ForSlot(sl.Slot); ok {
				continue
			}
		}
		if gitops.PortInUse(sl.PreviewPort) || gitops.PortInUse(sl.BackendPort) {
			continue
		}
		return true
	}
	return false
}

// cleanupSlotSync performs resource cleanup. slot == 0 means the execution
// slot was already released (container mode) and cleanup is keyed by ticket.
func (s *Service) cleanupSlotSync(ctx context.Context, slot int, ticketID int64, merged bool, acceptedBy, evidence string) {
	var sl *store.Slot
	if slot > 0 {
		sl, _ = s.st.GetSlot(slot)
	}
	t, _ := s.st.GetTicket(ticketID)
	if slot > 0 && sl == nil && t == nil {
		return
	}
	cfg := s.sm.Get()
	if s.stopContainers != nil && ticketID > 0 {
		if err := s.stopContainers(ticketID); err != nil {
			msg := "清理容器失败：" + err.Error()
			s.logger.Warn("资源清理前停止容器失败", "ticket_id", ticketID, "error", err)
			if slot > 0 {
				_ = s.st.SetSlotStatus(slot, "cleaning", msg)
			}
			_ = s.st.UpdateTicketCleanup(ticketID, "failed", msg, store.Now())
			_ = s.st.AddLeaseHistory(&store.LeaseHistory{
				Slot: slot, TicketID: ticketID,
				Action: "cleanup_failed", Detail: msg,
			})
			if t != nil {
				_, _ = s.st.AddTicketEvent(t.ID, "cleanup_failed", "停止残留容器失败，已暂停槽位释放："+err.Error(), "{}", "system")
				s.tickets.PublishTicket(t)
			}
			s.publishSlots()
			return
		}
	}
	evidenceDirTpl := cfg.EvidenceDirTemplate
	ctxObj := gitops.Context{
		Root: cfg.ProjectRoot, Slot: slot, AcceptedBy: acceptedBy,
	}
	runID := int64(0)
	previewPort, backendPort := 0, 0
	slugName, worktree, branch, dbName := "", "", "", ""
	if sl != nil {
		runID = sl.RunID
		slugName, worktree, branch, dbName = sl.Slug, sl.Worktree, sl.Branch, sl.DBName
		previewPort, backendPort = sl.PreviewPort, sl.BackendPort
	}
	if t != nil {
		ctxObj.BugID = t.ZentaoBugID
		ctxObj.BugTitle = t.Title
		ctxObj.AcceptedAt = t.AcceptedAt
		if t.Slug != "" {
			slugName = t.Slug
		}
		if t.Branch != "" {
			branch = t.Branch
		}
		if t.Worktree != "" {
			worktree = t.Worktree
		}
		if t.DBName != "" {
			dbName = t.DBName
		}
		if acceptedBy == "" {
			ctxObj.AcceptedBy = t.AcceptedBy
			acceptedBy = t.AcceptedBy
		}
	}
	ctxObj.Slug, ctxObj.Branch, ctxObj.Worktree, ctxObj.DBName = slugName, branch, worktree, dbName
	ctxObj.PreviewPort, ctxObj.BackendPort = previewPort, backendPort
	if merged && ctxObj.Slug != "" {
		evidenceDir := gitops.RenderTemplate(evidenceDirTpl, ctxObj)
		evPath := filepath.Join(evidenceDir, "acceptance.md")
		content := evidence
		writeEvidence := true
		if strings.TrimSpace(content) == "" {
			if st, serr := os.Stat(evPath); serr == nil && !st.IsDir() && st.Size() > 0 {
				writeEvidence = false
			} else {
				content = fmt.Sprintf("# Bug #%d 验收记录\n\n- slug: %s\n- branch: %s\n- accepted_by: %s\n- accepted_at: %s\n",
					ctxObj.BugID, ctxObj.Slug, ctxObj.Branch, acceptedBy, store.Now())
			}
		}
		if err := os.MkdirAll(evidenceDir, 0o750); err == nil {
			if writeEvidence {
				if werr := os.WriteFile(evPath, []byte(content), 0o640); werr == nil {
					ctxObj.Evidence = evPath
				}
			} else {
				ctxObj.Evidence = evPath
			}
		}
	}
	res := gitops.CleanupWorkspace(ctx, cfg, ctxObj, merged)
	if !res.OK {
		msg := res.Error
		if msg == "" {
			msg = "资源清理失败"
		}
		if slot > 0 {
			_ = s.st.SetSlotStatus(slot, "cleaning", msg)
		}
		_ = s.st.UpdateTicketCleanup(ticketID, "failed", msg, store.Now())
		_ = s.st.AddLeaseHistory(&store.LeaseHistory{
			Slot: slot, TicketID: ticketID, RunID: runID, Slug: slugName, Worktree: worktree, Branch: branch,
			PreviewPort: previewPort, BackendPort: backendPort, DBName: dbName,
			Action: "cleanup_failed", Detail: msg,
		})
		if t != nil {
			_, _ = s.st.AddTicketEvent(t.ID, "cleanup_failed", "资源清理失败："+msg, "{}", "system")
			notify.Create(s.st, s.bus, "failed", fmt.Sprintf("资源清理失败：槽位 %d / Bug #%d", slot, t.ZentaoBugID), msg, t.ID)
			s.tickets.PublishTicket(t)
		}
		s.publishSlots()
		return
	}
	if slot > 0 {
		_ = s.st.ReleaseSlot(slot)
	}
	_ = s.st.UpdateTicketCleanup(ticketID, "cleaned", "", store.Now())
	_ = s.st.AddLeaseHistory(&store.LeaseHistory{
		Slot: slot, TicketID: ticketID, RunID: runID, Slug: slugName, Worktree: worktree, Branch: branch,
		PreviewPort: previewPort, BackendPort: backendPort, DBName: dbName,
		Action: "released", Detail: "清理完成：端口已释放、worktree/分支已清理",
	})
	if t != nil {
		_, _ = s.st.AddTicketEvent(t.ID, "cleanup_succeeded", "资源清理完成，槽位与端口已释放", "{}", "system")
		s.tickets.PublishTicket(t)
	}
	s.publishSlots()
}

// ForceCleanupSlot is the dangerous manual cleanup/reclaim endpoint.
func (s *Service) ForceCleanupSlot(slot int, actor string, force bool) error {
	sl, err := s.st.GetSlot(slot)
	if err != nil {
		return err
	}
	if sl == nil {
		return store.ErrNotFound
	}
	if sl.Status == "free" {
		return nil
	}
	if sl.TicketID != 0 {
		t, _ := s.st.GetTicket(sl.TicketID)
		if t != nil && !ticket.Terminal(t.Status) {
			if !force {
				return ticket.Conflict("槽位仍绑定非终态工单（%s），请先取消工单或使用强制清理", ticket.StatusLabels[t.Status])
			}
			// Kill active runs for this ticket.
			if runs, err := s.st.ListRunsByTicket(t.ID, 20); err == nil {
				for _, r := range runs {
					if r.Status == "running" || r.Status == "starting" {
						if r.PID > 0 {
							KillProcessGroup(r.PID)
						}
						r.Status = "killed"
						r.Error = "人工强制清理槽位"
						r.Orphan = false
						r.EndedAt = store.Now()
						_ = s.st.UpdateRun(r)
					}
				}
			}
			if _, err := s.tickets.Transition(t.ID, ticket.StatusCancelled, actor, "force_cleanup", "人工强制清理槽位并取消工单", map[string]any{"slot": slot}); err != nil {
				// If transition not allowed because status changed, re-read.
				if t2, _ := s.st.GetTicket(t.ID); t2 != nil && !ticket.Terminal(t2.Status) {
					if _, err2 := s.tickets.MarkFailed(t.ID, actor, "cancelled", "人工强制清理槽位", "force_cleanup", "人工强制清理槽位"); err2 != nil {
						return err
					}
					_, _ = s.tickets.Transition(t.ID, ticket.StatusCancelled, actor, "force_cleanup", "人工强制清理槽位", map[string]any{"slot": slot})
				}
			}
		}
	}
	tid := sl.TicketID
	merged := false
	if tid != 0 {
		if t, _ := s.st.GetTicket(tid); t != nil && t.Status == ticket.StatusMerged {
			merged = true
		}
	}
	s.startCleanup(int64(slot), tid, merged, "", "")
	return nil
}

// ReclaimOrphan kills an orphan run's process group, cancels its ticket and
// cleans up the associated slot.
func (s *Service) ReclaimOrphan(runID int64, actor string) error {
	r, err := s.st.GetRun(runID)
	if err != nil {
		return err
	}
	if r == nil {
		return store.ErrNotFound
	}
	if r.PID > 0 && processAlive(r.PID) {
		KillProcessGroup(r.PID)
	}
	r.Status = "failed"
	r.Error = "孤儿进程已由人工回收"
	r.Orphan = false
	r.EndedAt = store.Now()
	_ = s.st.UpdateRun(r)
	if r.Role == "worker" {
		if t, _ := s.st.GetTicket(r.TicketID); t != nil {
			if !ticket.Terminal(t.Status) {
				if _, err := s.tickets.Transition(t.ID, ticket.StatusCancelled, actor, "orphan_reclaimed", "人工回收孤儿进程并取消工单", map[string]any{"run_id": runID}); err != nil {
					_, _ = s.tickets.MarkFailed(t.ID, actor, "orphan", "孤儿进程已回收", "orphan_reclaimed", "人工回收孤儿进程")
					_, _ = s.tickets.Transition(t.ID, ticket.StatusCancelled, actor, "orphan_reclaimed", "人工回收孤儿进程并取消工单", map[string]any{"run_id": runID})
				}
			}
			s.TriggerCleanup(t.ID, "")
		}
	} else {
		if t, _ := s.st.GetTicket(r.TicketID); t != nil {
			_, _ = s.st.AddTicketEvent(t.ID, "orphan_reclaimed", "人工回收分析师孤儿进程", "{}", actor)
			s.tickets.PublishTicket(t)
		}
	}
	return nil
}

// ReconcileOnStartup ensures slot health is accurate and triggers cleanup for
// terminal tickets that still hold a slot from before a restart.
func (s *Service) ReconcileOnStartup(ctx context.Context) {
	s.RefreshSlotHealth()
	_ = s.SyncSlotsFromSettings()
	slots, err := s.st.ListSlots()
	if err != nil {
		return
	}
	for _, sl := range slots {
		if sl.TicketID == 0 {
			continue
		}
		t, _ := s.st.GetTicket(sl.TicketID)
		if t == nil {
			continue
		}
		if ticket.Terminal(t.Status) && t.CleanupStatus != "cleaned" {
			merged := t.Status == ticket.StatusMerged
			s.startCleanup(int64(sl.Slot), t.ID, merged, t.AcceptedBy, "")
		}
	}
}

// PeriodicHealthLoop periodically refreshes slot/port health.
func (s *Service) PeriodicHealthLoop(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.RefreshSlotHealth()
		}
	}
}

// KillProcessGroup sends SIGTERM then SIGKILL to an entire process group.
func KillProcessGroup(pid int) {
	if pid <= 1 || pid == os.Getpid() {
		return
	}
	// Ensure the pid actually exists before signalling.
	if !processAlive(pid) {
		return
	}
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	_ = syscall.Kill(pid, syscall.SIGTERM)
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if !processAlive(pid) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	_ = syscall.Kill(pid, syscall.SIGKILL)
}

func processAlive(pid int) bool {
	if pid <= 1 {
		return false
	}
	err := syscall.Kill(pid, 0)
	if err == syscall.ESRCH {
		return false
	}
	if err == syscall.EPERM {
		return true
	}
	// Treat zombies as dead.
	if raw, rerr := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid)); rerr == nil {
		s := string(raw)
		if i := strings.LastIndex(s, ")"); i > 0 && i+2 < len(s) {
			state := strings.Fields(s[i+1:])
			if len(state) > 0 && state[0] == "Z" {
				return false
			}
		}
	}
	return err == nil
}

// ProcessAlive is exported for runner/reconcile.
func ProcessAlive(pid int) bool { return processAlive(pid) }
