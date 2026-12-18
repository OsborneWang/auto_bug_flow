// Package ticket implements the ticket state machine, plans, messages and timeline events.
package ticket

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"bugflow/internal/events"
	"bugflow/internal/notify"
	"bugflow/internal/store"
)

// Statuses
const (
	StatusPendingTriage      = "pending_triage"
	StatusNeedsClarification = "needs_clarification"
	StatusPlanReview         = "plan_review"
	StatusQueued             = "queued"
	StatusRunning            = "running"
	StatusNeedsInput         = "needs_input"
	StatusAwaitingAcceptance = "awaiting_acceptance"
	StatusMerging            = "merging"
	StatusMerged             = "merged"
	StatusFailed             = "failed"
	StatusCancelled          = "cancelled"
)

// StatusOrder is the canonical display order.
var StatusOrder = []string{
	StatusPendingTriage, StatusNeedsClarification, StatusPlanReview, StatusQueued,
	StatusRunning, StatusNeedsInput, StatusAwaitingAcceptance, StatusMerging,
	StatusMerged, StatusFailed, StatusCancelled,
}

// StatusLabels maps machine status to Chinese display names.
var StatusLabels = map[string]string{
	StatusPendingTriage:      "待评估",
	StatusNeedsClarification: "待澄清",
	StatusPlanReview:         "计划待批准",
	StatusQueued:             "排队中",
	StatusRunning:            "执行中",
	StatusNeedsInput:         "待补充",
	StatusAwaitingAcceptance: "待验收",
	StatusMerging:            "合并推送中",
	StatusMerged:             "已验收上线",
	StatusFailed:             "失败/需处理",
	StatusCancelled:          "已取消",
}

var allowed = map[string]map[string]bool{
	StatusPendingTriage:      {StatusNeedsClarification: true, StatusQueued: true, StatusCancelled: true},
	StatusNeedsClarification: {StatusPlanReview: true, StatusQueued: true, StatusCancelled: true},
	StatusPlanReview:         {StatusQueued: true, StatusNeedsClarification: true, StatusCancelled: true},
	StatusQueued:             {StatusRunning: true, StatusFailed: true, StatusCancelled: true},
	StatusRunning:            {StatusNeedsInput: true, StatusAwaitingAcceptance: true, StatusFailed: true, StatusCancelled: true},
	StatusNeedsInput:         {StatusRunning: true, StatusFailed: true, StatusCancelled: true},
	StatusAwaitingAcceptance: {StatusMerging: true, StatusRunning: true, StatusFailed: true, StatusCancelled: true},
	StatusMerging:            {StatusMerged: true, StatusFailed: true, StatusCancelled: true},
	StatusFailed:             {StatusQueued: true, StatusMerging: true, StatusCancelled: true},
	StatusMerged:             {},
	StatusCancelled:          {},
}

// Terminal reports whether a status is terminal.
func Terminal(status string) bool { return status == StatusMerged || status == StatusCancelled }

// CanTransition checks whether from -> to is legal.
func CanTransition(from, to string) bool {
	m, ok := allowed[from]
	if !ok {
		return false
	}
	return m[to]
}

// ConflictError maps to HTTP 409.
type ConflictError struct{ Msg string }

func (e *ConflictError) Error() string { return e.Msg }

// Conflict constructs a ConflictError.
func Conflict(format string, args ...any) error {
	return &ConflictError{Msg: fmt.Sprintf(format, args...)}
}

// ValidationError maps to HTTP 400.
type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }

func Invalid(format string, args ...any) error {
	return ValidationError{Msg: fmt.Sprintf(format, args...)}
}

// Service coordinates ticket mutations.
type Service struct {
	st  *store.Store
	bus *events.Bus
	mu  sync.Mutex
}

// New creates a ticket service.
func New(st *store.Store, bus *events.Bus) *Service {
	return &Service{st: st, bus: bus}
}

// PublishTicket pushes a compact ticket.updated event over SSE.
func (s *Service) PublishTicket(t *store.Ticket) {
	if s.bus == nil || t == nil {
		return
	}
	s.bus.Publish("ticket.updated", map[string]any{
		"id":                 t.ID,
		"zentao_bug_id":      t.ZentaoBugID,
		"title":              t.Title,
		"status":             t.Status,
		"clarity":            t.Clarity,
		"priority":           t.Priority,
		"severity":           t.Severity,
		"updated_at":         t.UpdatedAt,
		"preview_url":        t.PreviewURL,
		"last_error":         t.LastError,
		"cleanup_status":     t.CleanupStatus,
		"closed_at":          t.ClosedAt,
		"failed_from_status": t.FailedFromStatus,
		"last_failure_stage": t.LastFailureStage,
	})
}

// DeleteGoneTicket removes a local ticket that ZenTao no longer assigns to the
// current account (closed/reassigned/not in assigned list), provided it has no
// active runs, unfinished cleanup, or bound slot resources.
func (s *Service) DeleteGoneTicket(ticketID int64, actor string) (*store.Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, store.ErrNotFound
	}
	if !t.ZentaoGone {
		return nil, Conflict("只能删除禅道侧已关闭、已转派或已不再指派给当前账号的工单")
	}
	switch t.Status {
	case StatusQueued, StatusRunning, StatusNeedsInput, StatusAwaitingAcceptance, StatusMerging:
		return nil, Conflict("工单仍处于排队/执行/验收流程中，请先取消并完成资源清理")
	}
	if t.CleanupStatus != "" && t.CleanupStatus != "cleaned" {
		return nil, Conflict("工单资源清理尚未完成（%s），请先在资源页完成清理", t.CleanupStatus)
	}
	usesSlot, err := s.st.TicketUsesSlot(ticketID)
	if err != nil {
		return nil, err
	}
	if usesSlot {
		return nil, Conflict("工单仍绑定槽位租约，请先取消并完成资源清理")
	}
	runs, err := s.st.ListRunsByTicket(ticketID, 200)
	if err != nil {
		return nil, err
	}
	for _, r := range runs {
		if r.Status == "queued" || r.Status == "starting" || r.Status == "running" {
			return nil, Conflict("工单仍有运行或排队中的任务，请先终止或取消")
		}
	}
	if err := s.st.DeleteTicket(ticketID); err != nil {
		return nil, err
	}
	if s.bus != nil {
		s.bus.Publish("ticket.deleted", map[string]any{
			"id":            t.ID,
			"zentao_bug_id": t.ZentaoBugID,
			"title":         t.Title,
			"actor":         actor,
		})
	}
	return t, nil
}

// Event adds a timeline event and publishes it.
func (s *Service) Event(t *store.Ticket, typ, message, actor string, data map[string]any) {
	if t == nil {
		return
	}
	dataStr := ""
	if data != nil {
		dataStr = mustJSON(data)
	}
	ev, err := s.st.AddTicketEvent(t.ID, typ, message, dataStr, actor)
	if err == nil && s.bus != nil {
		s.bus.Publish("ticket.event", map[string]any{"ticket_id": t.ID, "event": ev})
	}
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// Transition performs a validated state transition and writes an event.
func (s *Service) Transition(ticketID int64, to, actor, eventType, message string, data map[string]any) (*store.Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.transitionLocked(ticketID, to, actor, eventType, message, data)
}

func (s *Service) transitionLocked(ticketID int64, to, actor, eventType, message string, data map[string]any) (*store.Ticket, error) {
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, store.ErrNotFound
	}
	if !CanTransition(t.Status, to) {
		return nil, Conflict("非法状态迁移：%s（%s）→ %s（%s）", t.Status, StatusLabels[t.Status], to, StatusLabels[to])
	}
	from := t.Status
	if to == StatusFailed {
		if t.FailedFromStatus == "" {
			t.FailedFromStatus = from
		}
	} else {
		t.FailedFromStatus = ""
	}
	t.Status = to
	now := store.Now()
	switch to {
	case StatusQueued:
		t.QueuedAt = now
		t.LastError = ""
		t.LastFailureStage = ""
	case StatusRunning:
		t.LastError = ""
	case StatusMerged:
		t.MergedAt = now
	case StatusCancelled:
		// cleanup handled by runner/lease
	}
	if err := s.st.UpdateTicket(t); err != nil {
		return nil, err
	}
	if eventType == "" {
		eventType = "status_changed"
	}
	if message == "" {
		message = fmt.Sprintf("状态变更：%s → %s", StatusLabels[from], StatusLabels[to])
	}
	if data == nil {
		data = map[string]any{}
	}
	data["from"] = from
	data["to"] = to
	ev, eerr := s.st.AddTicketEvent(t.ID, eventType, message, mustJSON(data), actor)
	if eerr == nil && s.bus != nil {
		s.bus.Publish("ticket.event", map[string]any{"ticket_id": t.ID, "event": ev})
	}
	s.notifyForStatus(t, from)
	s.PublishTicket(t)
	return t, nil
}

func (s *Service) notifyForStatus(t *store.Ticket, from string) {
	label := fmt.Sprintf("禅道 Bug #%d", t.ZentaoBugID)
	switch t.Status {
	case StatusPlanReview:
		if from != StatusPlanReview {
			notify.Create(s.st, s.bus, "plan_review", "计划待批准："+label, t.Title, t.ID)
		}
	case StatusAwaitingAcceptance:
		notify.Create(s.st, s.bus, "awaiting_acceptance", "待验收："+label, t.Title, t.ID)
	case StatusNeedsInput:
		notify.Create(s.st, s.bus, "needs_input", "需要补充信息："+label, t.Title, t.ID)
	case StatusFailed:
		body := t.Title
		if t.LastError != "" {
			body += " — " + t.LastError
		}
		notify.Create(s.st, s.bus, "failed", "任务失败："+label, body, t.ID)
	}
}

// ---- action helpers ----

// MaxAttachmentsPerMessage caps pasted images per human input.
const MaxAttachmentsPerMessage = 6

func normalizeAttachmentIDs(ids []int64) ([]int64, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	seen := map[int64]bool{}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, Invalid("图片附件 ID 非法")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
		if len(out) > MaxAttachmentsPerMessage {
			return nil, Invalid("每条消息最多添加 %d 张图片", MaxAttachmentsPerMessage)
		}
	}
	return out, nil
}

// ConfirmClear marks a ticket clear and queues it.
func (s *Service) ConfirmClear(ticketID int64, actor, note string, attachmentIDs ...int64) (*store.Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, store.ErrNotFound
	}
	if t.Status != StatusPendingTriage && t.Status != StatusNeedsClarification {
		return nil, Conflict("当前状态（%s）不能确认清晰并派单", StatusLabels[t.Status])
	}
	t.Clarity = "clear"
	if err := s.st.UpdateTicket(t); err != nil {
		return nil, err
	}
	if strings.TrimSpace(note) != "" || len(attachmentIDs) > 0 {
		if _, err := s.addMessageLocked(t, "human", strings.TrimSpace(note), 0, "note", actor, attachmentIDs...); err != nil {
			return nil, err
		}
	}
	t, err = s.transitionLocked(ticketID, StatusQueued, actor, "clear_confirmed", "人工确认需求清晰并批准派单", map[string]any{"note": note})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// MarkNeedsClarification moves pending_triage -> needs_clarification.
func (s *Service) MarkNeedsClarification(ticketID int64, actor, note string, attachmentIDs ...int64) (*store.Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, store.ErrNotFound
	}
	if t.Status != StatusPendingTriage {
		return nil, Conflict("当前状态（%s）不能标记为需要澄清", StatusLabels[t.Status])
	}
	t.Clarity = "needs_clarification"
	if err := s.st.UpdateTicket(t); err != nil {
		return nil, err
	}
	if strings.TrimSpace(note) != "" || len(attachmentIDs) > 0 {
		if _, err := s.addMessageLocked(t, "human", strings.TrimSpace(note), 0, "note", actor, attachmentIDs...); err != nil {
			return nil, err
		}
	}
	return s.transitionLocked(ticketID, StatusNeedsClarification, actor, "needs_clarification", "人工判定需求需要澄清", map[string]any{"note": note})
}

func (s *Service) addMessageLocked(t *store.Ticket, role, content string, runID int64, kind, actor string, attachmentIDs ...int64) (*store.TicketMessage, error) {
	ids, err := normalizeAttachmentIDs(attachmentIDs)
	if err != nil {
		return nil, err
	}
	m, err := s.st.AddMessageWithAttachments(t.ID, role, content, runID, kind, "{}", ids)
	if err != nil {
		if errors.Is(err, store.ErrAttachmentInvalid) {
			return nil, Invalid("%s", err.Error())
		}
		return nil, err
	}
	if s.bus != nil {
		s.bus.Publish("ticket.message", map[string]any{"ticket_id": t.ID, "message": m})
	}
	return m, nil
}

// AddHumanMessage appends a human discussion message.
func (s *Service) AddHumanMessage(ticketID int64, actor, content, kind string, attachmentIDs ...int64) (*store.TicketMessage, *store.Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids, err := normalizeAttachmentIDs(attachmentIDs)
	if err != nil {
		return nil, nil, err
	}
	if strings.TrimSpace(content) == "" && len(ids) == 0 {
		return nil, nil, Invalid("消息内容或图片不能为空")
	}
	if len([]rune(content)) > 20000 {
		return nil, nil, Invalid("消息内容过长（最多 20000 字）")
	}
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return nil, nil, err
	}
	if t == nil {
		return nil, nil, store.ErrNotFound
	}
	if Terminal(t.Status) {
		return nil, nil, Conflict("终态工单不能再回复")
	}
	m, err := s.addMessageLocked(t, "human", content, 0, kind, actor, ids...)
	if err != nil {
		return nil, nil, err
	}
	s.Event(t, "message", "人工在讨论线程发言", actor, map[string]any{"message_id": m.ID})
	s.PublishTicket(t)
	return m, t, nil
}

// AddRoleMessage appends an analyst/worker/system message (used by runner).
func (s *Service) AddRoleMessage(ticketID int64, role, content string, runID int64, kind string) (*store.TicketMessage, error) {
	m, err := s.st.AddMessage(ticketID, role, content, runID, kind, "{}")
	if err != nil {
		return nil, err
	}
	if s.bus != nil {
		s.bus.Publish("ticket.message", map[string]any{"ticket_id": ticketID, "message": m})
	}
	return m, nil
}

// SavePlanDraft creates a new draft plan version and moves to plan_review.
func (s *Service) SavePlanDraft(ticketID int64, actor, content string) (*store.Plan, *store.Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(content) == "" {
		return nil, nil, Invalid("计划内容不能为空")
	}
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return nil, nil, err
	}
	if t == nil {
		return nil, nil, store.ErrNotFound
	}
	if t.Status != StatusNeedsClarification && t.Status != StatusPlanReview {
		return nil, nil, Conflict("当前状态（%s）不能保存计划草稿", StatusLabels[t.Status])
	}
	plan, err := s.st.CreatePlan(ticketID, content, actor)
	if err != nil {
		return nil, nil, err
	}
	s.Event(t, "plan_saved", fmt.Sprintf("保存计划草稿 v%d", plan.Version), actor, map[string]any{"plan_id": plan.ID, "version": plan.Version})
	if t.Status == StatusNeedsClarification {
		t, err = s.transitionLocked(ticketID, StatusPlanReview, actor, "plan_review", fmt.Sprintf("计划草稿 v%d 已生成，等待人工批准", plan.Version), map[string]any{"plan_id": plan.ID})
		if err != nil {
			return nil, nil, err
		}
	} else {
		s.PublishTicket(t)
	}
	return plan, t, nil
}

// UpdatePlanDraft edits a draft plan in place.
func (s *Service) UpdatePlanDraft(ticketID, planID int64, actor, content string) (*store.Plan, *store.Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(content) == "" {
		return nil, nil, Invalid("计划内容不能为空")
	}
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return nil, nil, err
	}
	if t == nil {
		return nil, nil, store.ErrNotFound
	}
	if t.Status != StatusNeedsClarification && t.Status != StatusPlanReview {
		return nil, nil, Conflict("当前状态（%s）不能编辑计划草稿", StatusLabels[t.Status])
	}
	plan, err := s.st.UpdatePlanContent(ticketID, planID, content)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil, store.ErrNotFound
		}
		if errors.Is(err, store.ErrPlanNotDraft) {
			return nil, nil, Conflict("只能编辑草稿状态的计划")
		}
		return nil, nil, err
	}
	s.Event(t, "plan_updated", fmt.Sprintf("人工修改计划草稿 v%d", plan.Version), actor, map[string]any{"plan_id": plan.ID, "version": plan.Version})
	s.PublishTicket(t)
	return plan, t, nil
}

// ApprovePlan approves a draft plan and queues the ticket.
func (s *Service) ApprovePlan(ticketID, planID int64, actor, note string, attachmentIDs ...int64) (*store.Plan, *store.Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return nil, nil, err
	}
	if t == nil {
		return nil, nil, store.ErrNotFound
	}
	if t.Status != StatusPlanReview {
		return nil, nil, Conflict("只有计划待批准状态可以批准计划")
	}
	plan, err := s.st.GetPlan(ticketID, planID)
	if err != nil {
		return nil, nil, err
	}
	if plan == nil {
		return nil, nil, store.ErrNotFound
	}
	if plan.Status != "draft" {
		return nil, nil, Conflict("只能批准草稿状态的计划（当前：%s）", plan.Status)
	}
	approved, err := s.st.ApprovePlan(ticketID, planID, actor)
	if err != nil {
		return nil, nil, err
	}
	t.PlanApprovedID = approved.ID
	if err := s.st.UpdateTicket(t); err != nil {
		return nil, nil, err
	}
	if strings.TrimSpace(note) != "" || len(attachmentIDs) > 0 {
		if _, err := s.addMessageLocked(t, "human", strings.TrimSpace(note), 0, "note", actor, attachmentIDs...); err != nil {
			return nil, nil, err
		}
	}
	s.Event(t, "plan_approved", fmt.Sprintf("批准计划 v%d", approved.Version), actor, map[string]any{"plan_id": approved.ID, "version": approved.Version, "approved_at": approved.ApprovedAt})
	t, err = s.transitionLocked(ticketID, StatusQueued, actor, "plan_approved", fmt.Sprintf("计划 v%d 已批准，进入派单队列", approved.Version), map[string]any{"plan_id": approved.ID, "version": approved.Version})
	if err != nil {
		return nil, nil, err
	}
	return approved, t, nil
}

// ReturnToDiscussion sends plan_review back to needs_clarification.
func (s *Service) ReturnToDiscussion(ticketID int64, actor, note string, attachmentIDs ...int64) (*store.Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, store.ErrNotFound
	}
	if t.Status != StatusPlanReview {
		return nil, Conflict("只有计划待批准状态可以退回讨论")
	}
	if strings.TrimSpace(note) != "" || len(attachmentIDs) > 0 {
		if _, err := s.addMessageLocked(t, "human", strings.TrimSpace(note), 0, "note", actor, attachmentIDs...); err != nil {
			return nil, err
		}
	}
	return s.transitionLocked(ticketID, StatusNeedsClarification, actor, "plan_returned", "人工退回计划，继续讨论澄清", map[string]any{"note": note})
}

// SetAccepted records acceptance metadata on the ticket (used before merge).
func (s *Service) SetAccepted(ticket *store.Ticket, actor, note string) error {
	ticket.AcceptedBy = actor
	ticket.AcceptedAt = store.Now()
	ticket.CleanupStatus = ""
	ticket.CleanupError = ""
	ticket.CleanupAt = ""
	return s.st.UpdateTicket(ticket)
}

// BeginMerge handles awaiting_acceptance -> merging.
func (s *Service) BeginMerge(ticketID int64, actor, note string) (*store.Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, store.ErrNotFound
	}
	if t.Status != StatusAwaitingAcceptance {
		return nil, Conflict("只有待验收状态可以验收通过")
	}
	t.AcceptedBy = actor
	t.AcceptedAt = store.Now()
	t.CleanupStatus = ""
	t.CleanupError = ""
	t.CleanupAt = ""
	if err := s.st.UpdateTicket(t); err != nil {
		return nil, err
	}
	if strings.TrimSpace(note) != "" {
		if _, err := s.addMessageLocked(t, "human", strings.TrimSpace(note), 0, "note", actor); err != nil {
			return nil, err
		}
	}
	return s.transitionLocked(ticketID, StatusMerging, actor, "accept", "人工验收通过，开始合并推送", map[string]any{"accepted_by": actor})
}

// MarkFailed sets failure metadata and transitions to failed.
func (s *Service) MarkFailed(ticketID int64, actor, stage, errMsg, eventType, eventMsg string) (*store.Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, store.ErrNotFound
	}
	t.LastFailureStage = stage
	t.LastError = errMsg
	if err := s.st.UpdateTicket(t); err != nil {
		return nil, err
	}
	if !CanTransition(t.Status, StatusFailed) {
		// Still record event/notify if already failed.
		if t.Status == StatusFailed {
			s.Event(t, eventType, eventMsg, actor, map[string]any{"error": errMsg, "stage": stage})
			s.PublishTicket(t)
			return t, nil
		}
		return t, Conflict("当前状态（%s）不能转为失败", StatusLabels[t.Status])
	}
	return s.transitionLocked(ticketID, StatusFailed, actor, eventType, eventMsg, map[string]any{"error": errMsg, "stage": stage})
}

// CloseClosableTickets soft-closes every ticket currently eligible for close
// (待启动 / 已完成, no active runs or bound resources) in one batch.
func (s *Service) CloseClosableTickets(actor, note string) ([]int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.st.ListClosableTickets()
	if err != nil {
		return nil, err
	}
	note = strings.TrimSpace(note)
	closedIDs := make([]int64, 0, len(list))
	now := store.Now()
	for _, t := range list {
		t.ClosedAt = now
		t.ClosedBy = actor
		t.ClosedNote = note
		if err := s.st.UpdateTicket(t); err != nil {
			return closedIDs, err
		}
		s.Event(t, "closed", "一键批量关闭工单（不再显示于看板，可在历史任务中恢复）", actor, map[string]any{"note": note, "bulk": true})
		s.PublishTicket(t)
		closedIDs = append(closedIDs, t.ID)
	}
	return closedIDs, nil
}

// CloseTicket soft-closes a ticket in 待启动 or 已完成 columns. Closed tickets
// are hidden from the board but remain recoverable from history.
func (s *Service) CloseTicket(ticketID int64, actor, note string) (*store.Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, store.ErrNotFound
	}
	if t.ClosedAt != "" {
		return nil, Conflict("工单已关闭")
	}
	if !t.ZentaoGone {
		return nil, Conflict("只有禅道侧已关闭、已转派或已不再指派给当前账号的工单才允许关闭")
	}
	allowed := map[string]bool{
		StatusPendingTriage: true, StatusNeedsClarification: true, StatusPlanReview: true, StatusMerged: true,
	}
	if !allowed[t.Status] {
		return nil, Conflict("只有「待启动」或「已完成」列的工单允许关闭（当前：%s）", StatusLabels[t.Status])
	}
	if t.CleanupStatus != "" && t.CleanupStatus != "cleaned" {
		return nil, Conflict("工单资源尚未清理完成，不能关闭")
	}
	if active, _ := s.st.HasActiveRunForTicket(ticketID, "worker"); active {
		return nil, Conflict("工单仍有运行中的 Worker 任务，不能关闭")
	}
	if active, _ := s.st.HasActiveRunForTicket(ticketID, "analyst"); active {
		return nil, Conflict("工单仍有运行中的分析师任务，不能关闭")
	}
	if uses, _ := s.st.TicketUsesSlot(ticketID); uses {
		return nil, Conflict("工单仍绑定槽位资源，不能关闭")
	}
	t.ClosedAt = store.Now()
	t.ClosedBy = actor
	t.ClosedNote = strings.TrimSpace(note)
	if err := s.st.UpdateTicket(t); err != nil {
		return nil, err
	}
	s.Event(t, "closed", "人工关闭工单（不再显示于看板，可在历史任务中恢复）", actor, map[string]any{"note": t.ClosedNote})
	s.PublishTicket(t)
	return t, nil
}

// RestoreTicket reopens a soft-closed ticket so it appears on the board again.
func (s *Service) RestoreTicket(ticketID int64, actor string) (*store.Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, store.ErrNotFound
	}
	if t.ClosedAt == "" {
		return nil, Conflict("工单未关闭，无需恢复")
	}
	t.ClosedAt = ""
	t.ClosedBy = ""
	t.ClosedNote = ""
	if err := s.st.UpdateTicket(t); err != nil {
		return nil, err
	}
	s.Event(t, "restored", "人工恢复已关闭工单到看板", actor, nil)
	s.PublishTicket(t)
	return t, nil
}

// RefreshLastError updates last_error without changing status.
func (s *Service) RefreshLastError(ticketID int64, stage, errMsg string) {
	if t, err := s.st.GetTicket(ticketID); err == nil && t != nil {
		t.LastFailureStage = stage
		t.LastError = errMsg
		_ = s.st.UpdateTicket(t)
		s.PublishTicket(t)
	}
}
