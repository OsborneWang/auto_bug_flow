// Package syncer implements periodic and manual read-only ZenTao synchronization.
package syncer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"bugflow/internal/config"
	"bugflow/internal/events"
	"bugflow/internal/notify"
	"bugflow/internal/settings"
	"bugflow/internal/store"
	"bugflow/internal/ticket"
	"bugflow/internal/zentao"
)

// Service owns the ZenTao sync loop and manual trigger.
type Service struct {
	st      *store.Store
	cfg     *config.Config
	sm      *settings.Manager
	bus     *events.Bus
	tickets *ticket.Service
	logger  *slog.Logger

	mu      sync.Mutex
	running bool
	stopCh  chan struct{}
	wg      sync.WaitGroup
	lastTry time.Time
	lastErr string
}

// New creates a sync service.
func New(st *store.Store, cfg *config.Config, sm *settings.Manager, bus *events.Bus, tickets *ticket.Service, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{st: st, cfg: cfg, sm: sm, bus: bus, tickets: tickets, logger: logger, stopCh: make(chan struct{})}
}

// Start launches the background sync loop (hot-reloads interval and enabled flag).
func (s *Service) Start(ctx context.Context) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		first := time.Now().Add(2 * time.Second)
		for {
			select {
			case <-ctx.Done():
				return
			case <-s.stopCh:
				return
			case <-ticker.C:
				cfg := s.sm.Get()
				if !cfg.ZentaoSyncEnabled {
					continue
				}
				if time.Now().Before(first) {
					continue
				}
				s.mu.Lock()
				last := s.lastTry
				s.mu.Unlock()
				if last.IsZero() || time.Since(last) >= time.Duration(cfg.ZentaoSyncIntervalMin)*time.Minute {
					s.mu.Lock()
					s.lastTry = time.Now()
					s.mu.Unlock()
					if _, err := s.triggerInternal("auto", true); err != nil {
						s.logger.Warn("zentao auto sync failed", "error", err)
					}
				}
			}
		}
	}()
}

// Stop stops the background loop.
func (s *Service) Stop() {
	select {
	case <-s.stopCh:
	default:
		close(s.stopCh)
	}
	s.wg.Wait()
}

// Status returns sync runtime status for the UI.
func (s *Service) Status() map[string]any {
	cfg := s.sm.Get()
	s.mu.Lock()
	running := s.running
	s.mu.Unlock()
	last, _ := s.st.LatestSyncRun()
	return map[string]any{
		"enabled":          cfg.ZentaoSyncEnabled,
		"interval_minutes": cfg.ZentaoSyncIntervalMin,
		"running":          running,
		"last_run":         last,
	}
}

// TriggerManual runs a manual sync synchronously.
func (s *Service) TriggerManual() (*store.SyncRun, error) {
	return s.triggerInternal("manual", false)
}

func (s *Service) triggerInternal(trigger string, auto bool) (*store.SyncRun, error) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		if auto {
			return nil, nil
		}
		return nil, ticket.Conflict("禅道同步正在进行中，请稍候")
	}
	s.running = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	}()

	run, err := s.st.CreateSyncRun(trigger)
	if err != nil {
		return nil, err
	}
	s.publishStatus("running", run)
	detail := map[string]any{}
	warnings := []string{}
	added := 0
	updated := 0
	fail := func(err error) (*store.SyncRun, error) {
		msg := err.Error()
		detail["warnings"] = warnings
		b, _ := json.Marshal(detail)
		_ = s.st.FinishSyncRun(run.ID, "failed", added, updated, msg, string(b))
		prevFailed := false
		if prev, _ := s.st.LatestSyncRun(); prev != nil && prev.ID == run.ID {
			// ignore; check previous by listing
		}
		runs, _ := s.st.ListSyncRuns(2)
		if len(runs) >= 2 && runs[1].Status == "failed" && runs[1].Errors == msg {
			prevFailed = true
		}
		if !prevFailed {
			notify.Create(s.st, s.bus, "sync_failed", "禅道同步失败", truncate(msg, 300), 0)
		}
		s.lastErr = msg
		full, _ := s.st.LatestSyncRun()
		s.publishStatus("failed", full)
		return full, err
	}

	cfg := s.sm.Get()
	cookie, err := zentao.LoadCookie(s.cfg.DataDir)
	if err != nil {
		return fail(err)
	}
	client := zentao.NewClient(cfg.ZentaoBaseURL, 25*time.Second)
	client.SetCookieHeader(cookie)
	summaries, err := client.FetchAssignedBugs(nil, cfg.ZentaoProductID, cfg.ZentaoAssignedTo)
	if err != nil {
		return fail(fmt.Errorf("抓取禅道 Bug 列表失败: %w", err))
	}
	detail["listed"] = len(summaries)
	addedIDs := []int{}
	updatedIDs := []int{}
	seen := map[int]bool{}
	now := store.Now()

	for _, sum := range summaries {
		seen[sum.ID] = true
		existing, err := s.st.GetTicketByBugID(sum.ID)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("Bug #%d 查询本地记录失败: %v", sum.ID, err))
			continue
		}
		var det *zentao.BugDetail
		det, derr := client.FetchBugDetail(nil, sum.ID)
		if derr != nil {
			warnings = append(warnings, fmt.Sprintf("Bug #%d 详情抓取/解析失败: %v", sum.ID, derr))
		}
		if existing == nil {
			t := &store.Ticket{
				ZentaoBugID:    sum.ID,
				Title:          sum.Title,
				Priority:       sum.Priority,
				Severity:       sum.Severity,
				Status:         ticket.StatusPendingTriage,
				Clarity:        "unreviewed",
				ZentaoStatus:   sum.Status,
				AssignedTo:     sum.AssignedTo,
				OpenedBy:       sum.OpenedBy,
				OpenedDate:     sum.OpenedDate,
				Deadline:       sum.Deadline,
				SourceURL:      sum.URL,
				LastSyncedAt:   now,
				PortsJSON:      "[]",
				MergeStateJSON: "{}",
			}
			if det != nil {
				applyDetail(t, det)
			}
			if t.Title == "" {
				t.Title = fmt.Sprintf("禅道 Bug #%d", sum.ID)
			}
			if t.SourceURL == "" {
				t.SourceURL = fmt.Sprintf("%s/index.php?m=bug&f=view&bugID=%d", cfg.ZentaoBaseURL, sum.ID)
			}
			t.ContentHash = computeHash(t)
			if _, err := s.st.InsertTicket(t); err != nil {
				warnings = append(warnings, fmt.Sprintf("Bug #%d 写入失败: %v", sum.ID, err))
				continue
			}
			added++
			addedIDs = append(addedIDs, sum.ID)
			evMsg := fmt.Sprintf("从禅道同步新 Bug #%d：%s", t.ZentaoBugID, t.Title)
			if _, err := s.st.AddTicketEvent(t.ID, "sync_created", evMsg, "{}", "syncer"); err != nil {
				warnings = append(warnings, fmt.Sprintf("Bug #%d 写事件失败: %v", sum.ID, err))
			}
			notify.Create(s.st, s.bus, "new_bug", fmt.Sprintf("新 Bug #%d：%s", t.ZentaoBugID, truncate(t.Title, 60)), t.Title, t.ID)
			s.tickets.PublishTicket(t)
			continue
		}
		// Existing ticket: detect changes.
		changed := []string{}
		oldFields := map[string]any{"title": existing.Title, "status": existing.ZentaoStatus, "priority": existing.Priority, "severity": existing.Severity, "assigned_to": existing.AssignedTo, "description": existing.DescriptionMD}
		new := *existing
		new.LastSyncedAt = now
		// Apply list summary updates only when detail is unavailable.
		new.ZentaoStatus = sum.Status
		if det != nil {
			applyDetail(&new, det)
		} else {
			if sum.Title != "" && sum.Title != new.Title {
				changed = append(changed, "title")
				new.Title = sum.Title
			}
			if sum.Priority != new.Priority {
				changed = append(changed, "priority")
				new.Priority = sum.Priority
			}
			if sum.Severity != new.Severity {
				changed = append(changed, "severity")
				new.Severity = sum.Severity
			}
			if sum.AssignedTo != "" && sum.AssignedTo != new.AssignedTo {
				changed = append(changed, "assigned_to")
				new.AssignedTo = sum.AssignedTo
			}
		}
		if det != nil {
			if new.Title != existing.Title {
				changed = append(changed, "title")
			}
			if new.Priority != existing.Priority {
				changed = append(changed, "priority")
			}
			if new.Severity != existing.Severity {
				changed = append(changed, "severity")
			}
			if new.ZentaoStatus != existing.ZentaoStatus {
				changed = append(changed, "zentao_status")
			}
			if new.AssignedTo != existing.AssignedTo {
				changed = append(changed, "assigned_to")
			}
			if new.DescriptionMD != existing.DescriptionMD {
				changed = append(changed, "description")
			}
		}
		if existing.Title != new.Title && !contains(changed, "title") {
			changed = append(changed, "title")
		}
		if existing.Priority != new.Priority && !contains(changed, "priority") {
			changed = append(changed, "priority")
		}
		if existing.Severity != new.Severity && !contains(changed, "severity") {
			changed = append(changed, "severity")
		}
		if existing.AssignedTo != new.AssignedTo && !contains(changed, "assigned_to") {
			changed = append(changed, "assigned_to")
		}
		if new.Deadline == "0000-00-00" {
			new.Deadline = ""
		}
		// Gone detection: closed status or reassigned away from the current assignee.
		// The list is browseType=assigntome; compare the detail page assignee with
		// the list row assignee (display names may differ from the login account).
		gone := false
		flag := ""
		if strings.EqualFold(sum.Status, "closed") || (det != nil && strings.EqualFold(det.Status, "closed")) {
			gone = true
			flag = "closed"
		}
		if det != nil && det.AssignedTo != "" && sum.AssignedTo != "" {
			if !strings.Contains(det.AssignedTo, sum.AssignedTo) && !strings.Contains(sum.AssignedTo, det.AssignedTo) {
				gone = true
				flag = "reassigned"
			}
		}
		wasGone := existing.ZentaoGone
		oldFlag := existing.ZentaoFlag
		new.ZentaoGone = gone
		new.ZentaoFlag = flag
		new.ContentHash = computeHash(&new)
		if len(changed) > 0 || new.ContentHash != existing.ContentHash {
			// raw snapshot/hash refresh even if fields unchanged
			if err := s.st.UpdateTicket(&new); err != nil {
				warnings = append(warnings, fmt.Sprintf("Bug #%d 更新失败: %v", sum.ID, err))
				continue
			}
			if len(changed) > 0 {
				updated++
				updatedIDs = append(updatedIDs, sum.ID)
				detailData, _ := json.Marshal(map[string]any{"changed": changed, "old": oldFields, "new": map[string]any{"title": new.Title, "status": new.ZentaoStatus, "priority": new.Priority, "severity": new.Severity, "assigned_to": new.AssignedTo}})
				_, _ = s.st.AddTicketEvent(new.ID, "sync_updated", fmt.Sprintf("禅道内容变化（%s）", strings.Join(changed, "、")), string(detailData), "syncer")
			}
		} else {
			// still persist last_synced_at/hash
			_ = s.st.UpdateTicket(&new)
		}
		if gone != wasGone || (gone && flag != oldFlag) {
			if !gone && wasGone {
				_, _ = s.st.AddTicketEvent(new.ID, "zentao_restored", "禅道侧 Bug 重新指派/激活，已取消醒目标记", "{}", "syncer")
			} else {
				msg := "禅道侧 Bug 已关闭或已转派他人，保留工单但需人工关注"
				if flag == "closed" {
					msg = "禅道侧 Bug 已关闭，工单已保留并标记"
				} else if flag == "reassigned" {
					msg = "禅道侧 Bug 已转派给他人，工单已保留并标记"
				}
				_, _ = s.st.AddTicketEvent(new.ID, "zentao_gone", msg, "{}", "syncer")
				if gone {
					notify.Create(s.st, s.bus, "zentao_gone", fmt.Sprintf("禅道 Bug #%d 已关闭/转派", new.ZentaoBugID), new.Title, new.ID)
				}
			}
		}
		s.tickets.PublishTicket(&new)
	}

	// Existing tickets no longer in the assigned list: mark gone, never delete.
	all, err := s.st.ListTickets(store.TicketFilter{Page: 1, PageSize: 200, History: true})
	if err == nil {
		for _, t := range all.Items {
			if seen[t.ZentaoBugID] {
				continue
			}
			if t.ZentaoGone && t.ZentaoFlag == "closed_or_reassigned" {
				continue
			}
			oldStatus := t.ZentaoStatus
			t.ZentaoGone = true
			t.ZentaoFlag = "closed_or_reassigned"
			t.ZentaoStatus = "not_assigned"
			t.LastSyncedAt = now
			if err := s.st.UpdateTicket(t); err != nil {
				continue
			}
			updated++
			updatedIDs = append(updatedIDs, t.ZentaoBugID)
			detailData, _ := json.Marshal(map[string]any{"old_status": oldStatus, "new_status": "not_assigned"})
			_, _ = s.st.AddTicketEvent(t.ID, "zentao_gone", "禅道侧已不再指派给当前账号（已关闭或已转派），工单保留并标记", string(detailData), "syncer")
			s.tickets.PublishTicket(t)
		}
	}

	detail["added_ids"] = addedIDs
	detail["updated_ids"] = updatedIDs
	detail["warnings"] = warnings
	b, _ := json.Marshal(detail)
	status := "success"
	if len(warnings) > 0 {
		status = "warning"
	}
	errMsg := strings.Join(warnings, "; ")
	if err := s.st.FinishSyncRun(run.ID, status, added, updated, errMsg, string(b)); err != nil {
		return nil, err
	}
	full, _ := s.st.LatestSyncRun()
	s.lastErr = errMsg
	s.publishStatus(status, full)
	return full, nil
}

func applyDetail(t *store.Ticket, d *zentao.BugDetail) {
	if d.Title != "" {
		t.Title = d.Title
	}
	if d.Priority > 0 {
		t.Priority = d.Priority
	}
	if d.Severity > 0 {
		t.Severity = d.Severity
	}
	if d.Status != "" {
		t.ZentaoStatus = d.Status
	}
	if d.AssignedTo != "" {
		t.AssignedTo = d.AssignedTo
	}
	if d.OpenedBy != "" {
		t.OpenedBy = d.OpenedBy
	}
	if d.OpenedDate != "" {
		t.OpenedDate = d.OpenedDate
	}
	if d.Deadline != "" {
		t.Deadline = d.Deadline
	}
	if d.Description != "" {
		t.DescriptionMD = d.Description
	}
	if d.RawText != "" {
		t.RawSnapshot = d.RawText
	}
}

func computeHash(t *store.Ticket) string {
	return zentao.HashFields(t.Title, t.Priority, t.Severity, t.ZentaoStatus, t.AssignedTo, t.DescriptionMD)
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func (s *Service) publishStatus(status string, run *store.SyncRun) {
	if s.bus != nil {
		s.bus.Publish("sync.status", map[string]any{"status": status, "run": run})
	}
}
