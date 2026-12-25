package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"bugflow/internal/agent"
	"bugflow/internal/gitops"
	"bugflow/internal/store"
	"bugflow/internal/ticket"
)

func ticketToMap(t *store.Ticket, includeRaw bool) map[string]any {
	b, _ := json.Marshal(t)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	var ports []int
	if err := json.Unmarshal([]byte(t.PortsJSON), &ports); err != nil || ports == nil {
		ports = []int{}
	}
	m["ports"] = ports
	var ms any
	if err := json.Unmarshal([]byte(t.MergeStateJSON), &ms); err != nil || ms == nil {
		ms = map[string]any{}
	}
	m["merge_state"] = ms
	if includeRaw {
		m["raw_snapshot"] = t.RawSnapshot
	}
	return m
}

func runToMap(r *store.Run, full bool) map[string]any {
	b, _ := json.Marshal(r)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	var ver any
	if r.VerificationJSON != "" && r.VerificationJSON != "{}" {
		_ = json.Unmarshal([]byte(r.VerificationJSON), &ver)
	}
	m["verification"] = ver
	var res any
	if r.ResultJSON != "" {
		if err := json.Unmarshal([]byte(r.ResultJSON), &res); err != nil {
			res = nil
		}
	}
	m["result"] = res
	var ports []int
	if err := json.Unmarshal([]byte(r.PortsJSON), &ports); err != nil || ports == nil {
		ports = []int{}
	}
	m["ports"] = ports
	if r.ExitCode == -999 {
		m["exit_code"] = nil
	}
	if r.VerificationJSON != "" && r.VerificationJSON != "{}" {
		var v struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal([]byte(r.VerificationJSON), &v)
		m["verification_error"] = v.Error
	}
	if !full {
		delete(m, "prompt")
		delete(m, "profile_snapshot")
	}
	return m
}

func (s *Server) freshTicket(id int64) (map[string]any, error) {
	t, err := s.st.GetTicket(id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, store.ErrNotFound
	}
	return ticketToMap(t, true), nil
}

func (s *Server) handleListTickets(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.TicketFilter{
		Status:   q.Get("status"),
		Search:   q.Get("q"),
		Clarity:  q.Get("clarity"),
		Assignee: q.Get("assignee"),
		Sort:     q.Get("sort"),
	}
	if q.Get("history") == "1" || q.Get("scope") == "history" {
		f.History = true
	} else {
		f.IncludeClosed = q.Get("include_closed") == "1"
		f.IncludeCancelled = q.Get("include_cancelled") == "1"
	}
	if v := q.Get("project_id"); v != "" {
		f.ProjectID, _ = strconv.ParseInt(v, 10, 64)
	}
	if v := q.Get("priority"); v != "" {
		f.Priority, _ = strconv.Atoi(v)
	}
	if v := q.Get("severity"); v != "" {
		f.Severity, _ = strconv.Atoi(v)
	}
	if v := q.Get("page"); v != "" {
		f.Page, _ = strconv.Atoi(v)
	}
	if v := q.Get("page_size"); v != "" {
		f.PageSize, _ = strconv.Atoi(v)
	}
	res, err := s.st.ListTickets(f)
	if err != nil {
		s.mapError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(res.Items))
	for _, t := range res.Items {
		items = append(items, ticketToMap(t, false))
	}
	closableCount, _ := s.st.CountClosableTickets()
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "total": res.Total, "page": res.Page, "page_size": res.PageSize,
		"counts": res.Counts, "column_counts": res.ColumnCounts, "total_all": res.TotalAll,
		"closable_count": closableCount,
	})
}

func (s *Server) handleGetTicket(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	t, err := s.st.GetTicket(id)
	if err != nil {
		s.mapError(w, err)
		return
	}
	if t == nil {
		writeErr(w, http.StatusNotFound, "not_found", "工单不存在")
		return
	}
	msgs, _ := s.st.ListMessages(id)
	plans, _ := s.st.ListPlans(id)
	runs, _ := s.st.ListRunsByTicket(id, 60)
	evts, _ := s.st.ListTicketEvents(id, 300)
	runMaps := make([]map[string]any, 0, len(runs))
	for _, rn := range runs {
		runMaps = append(runMaps, runToMap(rn, false))
	}
	var slot any
	if sl, _ := s.st.GetSlotByTicket(id); sl != nil {
		slot = slotToMap(sl)
	} else if t.Slot > 0 {
		if sl, _ := s.st.GetSlot(t.Slot); sl != nil && sl.TicketID == id {
			slot = slotToMap(sl)
		}
	}
	var previewSlot any
	if psl, _ := s.st.GetPreviewSlotByTicket(id); psl != nil {
		previewSlot = map[string]any{
			"id": psl.ID, "frontend_port": psl.FrontendPort, "backend_port": psl.BackendPort,
			"status": psl.Status, "ticket_id": psl.TicketID, "container_name": psl.ContainerName,
			"preview_url": psl.PreviewURL, "error": psl.Error, "updated_at": psl.UpdatedAt,
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ticket":       ticketToMap(t, true),
		"messages":     msgs,
		"plans":        plans,
		"runs":         runMaps,
		"events":       evts,
		"slot":         slot,
		"preview_slot": previewSlot,
	})
}

func removePathUnderBase(base, target string) {
	if strings.TrimSpace(target) == "" {
		return
	}
	absBase, err := filepath.Abs(base)
	if err != nil {
		return
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return
	}
	_ = os.RemoveAll(absTarget)
}

func (s *Server) handleBulkCloseTickets(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Note string `json:"note"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	ids, err := s.tickets.CloseClosableTickets(actorFrom(r), body.Note)
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"closed_count": len(ids), "ticket_ids": ids})
}

func (s *Server) handleDeleteTicket(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	var body struct {
		Confirm bool `json:"confirm"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	if !body.Confirm {
		writeErr(w, http.StatusBadRequest, "validation_error", "删除工单是危险操作，需要 confirm=true 确认")
		return
	}
	runs, _ := s.st.ListRunsByTicket(id, 200)
	actor := actorFrom(r)
	_ = s.preview.StopTicketPreview(id)
	_ = s.preview.StopExecution(id)
	t, err := s.tickets.DeleteGoneTicket(id, actor)
	if err != nil {
		s.mapError(w, err)
		return
	}
	dataDir, derr := filepath.Abs(s.cfg.DataDir)
	if derr != nil {
		dataDir = s.cfg.DataDir
	}
	// Remove uploaded images for the ticket.
	removePathUnderBase(filepath.Join(dataDir, attachmentsDirName), filepath.Join(dataDir, attachmentsDirName, strconv.FormatInt(id, 10)))
	// Remove per-run log/event dirs and per-ticket session JSONL files.
	for _, rn := range runs {
		if rn.EventsFile != "" {
			removePathUnderBase(filepath.Join(dataDir, "runs"), filepath.Dir(rn.EventsFile))
		}
		if rn.LogFile != "" {
			removePathUnderBase(filepath.Join(dataDir, "runs"), filepath.Dir(rn.LogFile))
		}
		if rn.SessionFile != "" {
			removePathUnderBase(filepath.Join(dataDir, "sessions"), rn.SessionFile)
		}
	}
	_ = s.st.AddAudit(actor, "ticket_delete", fmt.Sprintf("bug#%d", t.ZentaoBugID), fmt.Sprintf("ticket_id=%d title=%s zentao_flag=%s status=%s", t.ID, t.Title, t.ZentaoFlag, t.Status), "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted_id": t.ID, "zentao_bug_id": t.ZentaoBugID})
}

func (s *Server) handlePreviewStart(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	var body struct{}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	slot, err := s.preview.StartPreview(id)
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"preview_slot": slot, "preview_url": slot.PreviewURL})
}

func (s *Server) handlePreviewStop(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	var body struct{}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	if err := s.preview.StopTicketPreview(id); err != nil {
		writeErr(w, http.StatusConflict, "conflict", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleGitInfo(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	t, err := s.st.GetTicket(id)
	if err != nil {
		s.mapError(w, err)
		return
	}
	if t == nil {
		writeErr(w, http.StatusNotFound, "not_found", "工单不存在")
		return
	}
	var ports []int
	_ = json.Unmarshal([]byte(t.PortsJSON), &ports)
	if ports == nil {
		ports = []int{}
	}
	previewURL := t.PreviewURL
	previewPorts := ports
	leasedPreview := false
	if t.Status == ticket.StatusAwaitingAcceptance && s.sm.Get().RuntimeMode == "container" {
		if psl, _ := s.st.GetPreviewSlotByTicket(t.ID); psl != nil {
			leasedPreview = psl.Status == "leased"
			previewURL = psl.PreviewURL
			previewPorts = []int{psl.FrontendPort, psl.BackendPort}
		} else {
			// No preview container for this ticket: never report the stale
			// execution-slot preview URL as an active acceptance preview.
			previewURL = ""
			previewPorts = []int{}
		}
	}
	resp := map[string]any{
		"repos": []gitops.RepoInfo{}, "slug": t.Slug, "branch": t.Branch, "worktree": t.Worktree,
		"db_name": t.DBName, "preview_url": previewURL, "ports": previewPorts, "error": "",
	}
	// Probe listening ports even when the worktree metadata is not (yet) available
	// so the UI can distinguish "worker still developing" from "preview ready".
	portBusy := map[string]bool{}
	if len(previewPorts) >= 1 {
		portBusy["preview"] = gitops.PortInUse(previewPorts[0])
	}
	if len(previewPorts) >= 2 {
		portBusy["backend"] = gitops.PortInUse(previewPorts[1])
	}
	if len(portBusy) > 0 {
		resp["port_busy"] = portBusy
	}
	previewReady := t.Status == ticket.StatusAwaitingAcceptance &&
		strings.TrimSpace(previewURL) != "" && gitops.ValidatePreviewURL(previewURL) == nil &&
		len(previewPorts) >= 1 && portBusy["preview"] && (len(previewPorts) < 2 || portBusy["backend"])
	if t.Status == ticket.StatusAwaitingAcceptance && s.sm.Get().RuntimeMode == "container" {
		previewReady = previewReady && leasedPreview
	}
	resp["preview_ready"] = previewReady
	if t.Worktree == "" || t.Branch == "" {
		var ms any
		_ = json.Unmarshal([]byte(t.MergeStateJSON), &ms)
		resp["merge_state"] = ms
		writeJSON(w, http.StatusOK, resp)
		return
	}
	cfg := s.sm.Get()
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	infos, gerr := gitops.CollectRepoInfos(ctx, cfg, t.Worktree, t.Branch)
	if gerr != nil {
		resp["error"] = gerr.Error()
	} else {
		resp["repos"] = infos
	}
	var ms any
	_ = json.Unmarshal([]byte(t.MergeStateJSON), &ms)
	resp["merge_state"] = ms
	writeJSON(w, http.StatusOK, resp)
}

type actionBody struct {
	Note           string  `json:"note"`
	TriggerAnalyst *bool   `json:"trigger_analyst"`
	Instruction    string  `json:"instruction"`
	UpdatePlan     bool    `json:"update_plan"`
	PlanID         int64   `json:"plan_id"`
	Feedback       string  `json:"feedback"`
	Mode           string  `json:"mode"`
	Content        string  `json:"content"`
	AttachmentIDs  []int64 `json:"attachment_ids"`
}

func (s *Server) handleTicketAction(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	action := chi.URLParam(r, "action")
	actor := actorFrom(r)
	var body actionBody
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	t, err := s.st.GetTicket(id)
	if err != nil {
		s.mapError(w, err)
		return
	}
	if t == nil {
		writeErr(w, http.StatusNotFound, "not_found", "工单不存在")
		return
	}
	resp := map[string]any{}
	var opErr error
	switch action {
	case "confirm-clear":
		_, opErr = s.tickets.ConfirmClear(id, actor, body.Note, body.AttachmentIDs...)
		s.runner.Wake()
	case "needs-clarification":
		_, opErr = s.tickets.MarkNeedsClarification(id, actor, body.Note, body.AttachmentIDs...)
		if opErr == nil && body.TriggerAnalyst != nil && *body.TriggerAnalyst {
			run, terr := s.runner.TriggerAnalyst(id, actor, body.Note, false)
			if terr != nil {
				resp["warning"] = "分析师触发失败：" + terr.Error()
			} else {
				resp["analyst_run"] = runToMap(run, false)
			}
		}
	case "trigger-analyst":
		instruction := body.Instruction
		if strings.TrimSpace(instruction) != "" || len(body.AttachmentIDs) > 0 {
			if _, _, merr := s.tickets.AddHumanMessage(id, actor, instruction, "note", body.AttachmentIDs...); merr != nil {
				opErr = merr
				break
			}
			// The note (with any images) is now part of the discussion messages
			// loaded into the analyst prompt; avoid duplicating it as instruction.
			instruction = ""
		}
		run, terr := s.runner.TriggerAnalyst(id, actor, instruction, body.UpdatePlan)
		opErr = terr
		if terr == nil {
			resp["run"] = runToMap(run, false)
		}
	case "return-to-discussion":
		_, opErr = s.tickets.ReturnToDiscussion(id, actor, body.Note, body.AttachmentIDs...)
		if opErr == nil && body.TriggerAnalyst != nil && *body.TriggerAnalyst {
			run, terr := s.runner.TriggerAnalyst(id, actor, body.Note, false)
			if terr != nil {
				resp["warning"] = "分析师触发失败：" + terr.Error()
			} else {
				resp["analyst_run"] = runToMap(run, false)
			}
		}
	case "approve-plan":
		planID := body.PlanID
		if planID == 0 {
			plans, _ := s.st.ListPlans(id)
			for _, p := range plans {
				if p.Status == "draft" {
					planID = p.ID
					break
				}
			}
		}
		if planID == 0 {
			writeErr(w, http.StatusConflict, "conflict", "没有可批准的计划草稿")
			return
		}
		plan, _, aerr := s.tickets.ApprovePlan(id, planID, actor, body.Note, body.AttachmentIDs...)
		opErr = aerr
		if aerr == nil {
			resp["plan"] = plan
			s.runner.Wake()
		}
	case "accept":
		_ = s.preview.StopTicketPreview(id)
		_, opErr = s.runner.AcceptTicket(id, actor, body.Note)
	case "reject":
		fb := body.Feedback
		if strings.TrimSpace(fb) == "" {
			fb = body.Note
		}
		_ = s.preview.StopTicketPreview(id)
		_, opErr = s.runner.RejectTicket(id, actor, fb, body.AttachmentIDs...)
	case "terminate":
		_, opErr = s.runner.TerminateWorker(id, actor)
		_ = s.preview.StopExecution(id)
	case "retry":
		_, opErr = s.runner.RetryTicket(id, actor, body.Mode)
	case "cancel":
		_ = s.preview.StopTicketPreview(id)
		_ = s.preview.StopExecution(id)
		_, opErr = s.runner.CancelTicket(id, actor)
	case "close":
		_, opErr = s.tickets.CloseTicket(id, actor, body.Note)
	case "restore":
		_, opErr = s.tickets.RestoreTicket(id, actor)
	case "reply-needs-input":
		content := body.Content
		if strings.TrimSpace(content) == "" {
			content = body.Note
		}
		if strings.TrimSpace(content) == "" && len(body.AttachmentIDs) == 0 {
			writeErr(w, http.StatusBadRequest, "validation_error", "回复内容或图片不能为空")
			return
		}
		if _, _, merr := s.tickets.AddHumanMessage(id, actor, content, "discussion", body.AttachmentIDs...); merr != nil {
			opErr = merr
		} else {
			_, opErr = s.runner.ReplyNeedsInput(id, actor, content)
		}
	default:
		writeErr(w, http.StatusNotFound, "unknown_action", "未知操作: "+action)
		return
	}
	if opErr != nil {
		s.mapError(w, opErr)
		return
	}
	tm, ferr := s.freshTicket(id)
	if ferr != nil {
		s.mapError(w, ferr)
		return
	}
	resp["ticket"] = tm
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleAddMessage(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	actor := actorFrom(r)
	var body struct {
		Content        string  `json:"content"`
		TriggerAnalyst bool    `json:"trigger_analyst"`
		AttachmentIDs  []int64 `json:"attachment_ids"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	msg, t, err := s.tickets.AddHumanMessage(id, actor, body.Content, "discussion", body.AttachmentIDs...)
	if err != nil {
		s.mapError(w, err)
		return
	}
	resp := map[string]any{"message": msg}
	switch t.Status {
	case ticket.StatusNeedsInput:
		cur, rerr := s.runner.ReplyNeedsInput(id, actor, body.Content)
		if rerr != nil {
			resp["warning"] = "继续 Worker 失败：" + rerr.Error()
		} else if cur != nil {
			resp["ticket_status"] = cur.Status
		}
	case ticket.StatusNeedsClarification:
		if body.TriggerAnalyst {
			run, terr := s.runner.TriggerAnalyst(id, actor, "", false)
			if terr != nil {
				resp["warning"] = "触发分析师失败：" + terr.Error()
			} else {
				resp["analyst_run"] = runToMap(run, false)
			}
		}
	}
	if tm, ferr := s.freshTicket(id); ferr == nil {
		resp["ticket"] = tm
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSavePlan(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	var body struct {
		ContentMD string `json:"content_md"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	plan, _, err := s.tickets.SavePlanDraft(id, actorFrom(r), body.ContentMD)
	if err != nil {
		s.mapError(w, err)
		return
	}
	tm, _ := s.freshTicket(id)
	writeJSON(w, http.StatusOK, map[string]any{"plan": plan, "ticket": tm})
}

func (s *Server) handleUpdatePlan(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	planID, err := parseID(r, "planID")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	var body struct {
		ContentMD string `json:"content_md"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	plan, _, err := s.tickets.UpdatePlanDraft(id, planID, actorFrom(r), body.ContentMD)
	if err != nil {
		s.mapError(w, err)
		return
	}
	tm, _ := s.freshTicket(id)
	writeJSON(w, http.StatusOK, map[string]any{"plan": plan, "ticket": tm})
}

func (s *Server) handleApprovePlan(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	planID, err := parseID(r, "planID")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	var body struct {
		Note          string  `json:"note"`
		AttachmentIDs []int64 `json:"attachment_ids"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	plan, _, err := s.tickets.ApprovePlan(id, planID, actorFrom(r), body.Note, body.AttachmentIDs...)
	if err != nil {
		s.mapError(w, err)
		return
	}
	s.runner.Wake()
	tm, _ := s.freshTicket(id)
	writeJSON(w, http.StatusOK, map[string]any{"plan": plan, "ticket": tm})
}

// ---- runs ----

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	run, err := s.st.GetRun(id)
	if err != nil {
		s.mapError(w, err)
		return
	}
	if run == nil {
		writeErr(w, http.StatusNotFound, "not_found", "运行记录不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": runToMap(run, true)})
}

func (s *Server) handleRunLogs(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	run, err := s.st.GetRun(id)
	if err != nil {
		s.mapError(w, err)
		return
	}
	if run == nil {
		writeErr(w, http.StatusNotFound, "not_found", "运行记录不存在")
		return
	}
	parser := agent.NewStreamParser(agent.StreamCallbacks{})
	eventCount := 0
	if run.EventsFile != "" {
		if f, ferr := os.Open(run.EventsFile); ferr == nil {
			sc := bufio.NewScanner(f)
			sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
			for sc.Scan() {
				parser.HandleLine(sc.Text())
				eventCount++
			}
			f.Close()
		}
	}
	stderrText := ""
	if run.LogFile != "" {
		if raw, rerr := os.ReadFile(run.LogFile); rerr == nil {
			stderrText = string(raw)
			if len(stderrText) > 30000 {
				stderrText = stderrText[len(stderrText)-30000:]
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"run":                runToMap(run, true),
		"event_count":        eventCount,
		"tool_actions":       parser.ToolActions,
		"assistant_messages": parser.Assistant,
		"final_text":         parser.FinalText,
		"stderr":             stderrText,
		"verification":       jsonOrNil(run.VerificationJSON),
		"result":             jsonOrNil(run.ResultJSON),
	})
}

func jsonOrNil(raw string) any {
	if strings.TrimSpace(raw) == "" || raw == "{}" {
		return nil
	}
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return nil
	}
	return v
}

func (s *Server) handleRunSession(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	run, err := s.st.GetRun(id)
	if err != nil {
		s.mapError(w, err)
		return
	}
	if run == nil {
		writeErr(w, http.StatusNotFound, "not_found", "运行记录不存在")
		return
	}
	if run.SessionFile == "" {
		writeErr(w, http.StatusNotFound, "session_not_found", "该运行没有会话文件")
		return
	}
	raw, rerr := os.ReadFile(run.SessionFile)
	if rerr != nil {
		writeErr(w, http.StatusNotFound, "session_not_found", "会话文件不存在或无法读取")
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", `attachment; filename="session-`+strconv.FormatInt(run.ID, 10)+`.jsonl"`)
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}
