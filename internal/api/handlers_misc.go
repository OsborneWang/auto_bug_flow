package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"bugflow/internal/auth"
	"bugflow/internal/gitops"
	"bugflow/internal/lease"
	"bugflow/internal/settings"
	"bugflow/internal/store"
	"bugflow/internal/ticket"
	"bugflow/internal/zentao"
)

func slotToMap(sl *store.Slot) map[string]any {
	b, _ := json.Marshal(sl)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

// ---- auth ----

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	if strings.TrimSpace(body.Username) == "" || body.Password == "" {
		writeErr(w, http.StatusBadRequest, "validation_error", "账号和密码不能为空")
		return
	}
	ip := auth.ClientIP(r)
	token, sess, err := s.auth.Login(body.Username, body.Password, ip, r.UserAgent())
	if err != nil {
		s.mapError(w, err)
		return
	}
	s.auth.SetSessionCookie(w, token)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":       map[string]any{"username": sess.Username},
		"expires_at": sess.ExpiresAt,
	})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	sess := sessionFrom(r)
	if sess == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user":       map[string]any{"username": sess.Username},
		"expires_at": sess.ExpiresAt,
		"created_at": sess.CreatedAt,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	var body struct{}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	s.auth.Logout(auth.TokenFromRequest(r), auth.ClientIP(r))
	auth.ClearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	if strings.TrimSpace(body.CurrentPassword) == "" || body.NewPassword == "" {
		writeErr(w, http.StatusBadRequest, "validation_error", "当前密码和新密码不能为空")
		return
	}
	sess := sessionFrom(r)
	if sess == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录")
		return
	}
	info, err := s.auth.ChangePassword(sess.Username, body.CurrentPassword, body.NewPassword, auth.TokenFromRequest(r), auth.ClientIP(r))
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"password": info,
		"startup":  s.startupView(),
	})
}

// ---- profiles ----

type profileBody struct {
	Name         string   `json:"name"`
	Role         string   `json:"role"`
	Runtime      string   `json:"runtime"`
	Executable   string   `json:"executable"`
	Model        string   `json:"model"`
	Thinking     string   `json:"thinking"`
	Tools        string   `json:"tools"`
	SystemPrompt string   `json:"system_prompt"`
	AppendPrompt string   `json:"append_prompt"`
	ExtraArgs    []string `json:"extra_args"`
	Enabled      *bool    `json:"enabled"`
	IsDefault    bool     `json:"is_default"`
}

func (b profileBody) applyTo(p *store.Profile) {
	p.Name = b.Name
	p.Role = b.Role
	p.Runtime = b.Runtime
	p.Executable = b.Executable
	p.Model = b.Model
	p.Thinking = b.Thinking
	p.Tools = b.Tools
	p.SystemPrompt = b.SystemPrompt
	p.AppendPrompt = b.AppendPrompt
	p.ExtraArgs = b.ExtraArgs
	if b.Enabled != nil {
		p.Enabled = *b.Enabled
	}
}

func (s *Server) handleListProfiles(w http.ResponseWriter, r *http.Request) {
	list, err := s.profiles.List()
	if err != nil {
		s.mapError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, p := range list {
		b, _ := json.Marshal(p)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		if p.Availability != nil {
			m["availability"] = p.Availability
		}
		items = append(items, m)
	}
	piAvail := s.profiles.Availability(&store.Profile{Runtime: "pi"})
	ompAvail := s.profiles.Availability(&store.Profile{Runtime: "omp"})
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"runtimes": []map[string]any{
			{"name": "pi", "executable": s.cfg.PiBin, "availability": piAvail},
			{"name": "omp", "executable": s.cfg.OmpBin, "availability": ompAvail},
		},
	})
}

func (s *Server) handleGetProfile(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	p, err := s.st.GetProfile(id)
	if err != nil {
		s.mapError(w, err)
		return
	}
	if p == nil {
		writeErr(w, http.StatusNotFound, "not_found", "Profile 不存在")
		return
	}
	p.Availability = s.profiles.Availability(p)
	writeJSON(w, http.StatusOK, map[string]any{"profile": p})
}

func (s *Server) handleCreateProfile(w http.ResponseWriter, r *http.Request) {
	var body profileBody
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	p := &store.Profile{Enabled: true, Thinking: "medium", ExtraArgs: []string{}}
	body.applyTo(p)
	if body.Enabled == nil {
		p.Enabled = true
	}
	p.IsDefault = body.IsDefault
	if body.ExtraArgs == nil {
		p.ExtraArgs = []string{}
	}
	created, err := s.profiles.Create(p, actorFrom(r))
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"profile": created})
}

func (s *Server) handleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	cur, err := s.st.GetProfile(id)
	if err != nil {
		s.mapError(w, err)
		return
	}
	if cur == nil {
		writeErr(w, http.StatusNotFound, "not_found", "Profile 不存在")
		return
	}
	var body profileBody
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	p := *cur
	body.applyTo(&p)
	if body.ExtraArgs == nil {
		p.ExtraArgs = cur.ExtraArgs
	}
	p.IsDefault = cur.IsDefault || body.IsDefault
	updated, err := s.profiles.Update(id, &p, actorFrom(r))
	if err != nil {
		s.mapError(w, err)
		return
	}
	if body.IsDefault && !cur.IsDefault {
		if d, derr := s.profiles.SetDefault(id, actorFrom(r)); derr == nil {
			updated = d
		}
	}
	updated.Availability = s.profiles.Availability(updated)
	writeJSON(w, http.StatusOK, map[string]any{"profile": updated})
}

func (s *Server) handleDeleteProfile(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	if err := s.profiles.Delete(id); err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDuplicateProfile(w http.ResponseWriter, r *http.Request) {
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
	p, err := s.profiles.Duplicate(id, actorFrom(r))
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"profile": p})
}

func (s *Server) handleSetDefaultProfile(w http.ResponseWriter, r *http.Request) {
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
	p, err := s.profiles.SetDefault(id, actorFrom(r))
	if err != nil {
		s.mapError(w, err)
		return
	}
	p.Availability = s.profiles.Availability(p)
	writeJSON(w, http.StatusOK, map[string]any{"profile": p})
}

func (s *Server) handleSetProfileEnabled(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	if body.Enabled == nil {
		writeErr(w, http.StatusBadRequest, "validation_error", "缺少 enabled 字段")
		return
	}
	p, err := s.profiles.SetEnabled(id, *body.Enabled, actorFrom(r))
	if err != nil {
		s.mapError(w, err)
		return
	}
	p.Availability = s.profiles.Availability(p)
	writeJSON(w, http.StatusOK, map[string]any{"profile": p})
}

func (s *Server) handleProfileVersions(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	vers, err := s.st.ListProfileVersions(id)
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": vers})
}

func (s *Server) handleValidateProfile(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	var body struct {
		// Optional unsaved profile fields to test before saving.
		Runtime    string `json:"runtime"`
		Executable string `json:"executable"`
		Model      string `json:"model"`
		Thinking   string `json:"thinking"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	p, err := s.st.GetProfile(id)
	if err != nil {
		s.mapError(w, err)
		return
	}
	if p == nil {
		writeErr(w, http.StatusNotFound, "not_found", "Profile 不存在")
		return
	}
	if body.Runtime != "" {
		p.Runtime = body.Runtime
	}
	if body.Executable != "" {
		p.Executable = body.Executable
	}
	if body.Model != "" {
		p.Model = body.Model
	}
	if body.Thinking != "" {
		p.Thinking = body.Thinking
	}
	res := s.profiles.ValidateEnvironment(r.Context(), p)
	writeJSON(w, http.StatusOK, map[string]any{"result": res})
}

// ---- settings ----

func (s *Server) startupView() map[string]any {
	view := s.cfg.PublicView()
	if info, err := s.auth.PasswordInfo(); err == nil {
		view["admin_password_source"] = info.Source
		view["admin_password_updated_at"] = info.UpdatedAt
		view["admin_password_updated_by"] = info.UpdatedBy
	}
	return view
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	audit, _ := s.st.ListSettingsAudit(100)
	runs, _ := s.st.ListSyncRuns(50)
	writeJSON(w, http.StatusOK, map[string]any{
		"settings":                 s.sm.Get(),
		"defaults":                 settings.Default(),
		"startup":                  s.startupView(),
		"audit":                    audit,
		"sync_runs":                runs,
		"sync_status":              s.syncer.Status(),
		"zentao_cookie_configured": zentao.CookieConfigured(s.cfg.DataDir),
		"meta":                     map[string]any{"version": Version, "placeholders": []string{"{root}", "{slug}", "{slot}", "{ports}", "{preview_port}", "{backend_port}", "{db}", "{bug_id}", "{bugTitle}", "{branch}", "{worktree}", "{repo}", "{acceptedBy}", "{evidence}", "{slug_underscored}", "{redis_prefix}", "{container_name}"}},
	})
}

func decodeBusinessSettings(w http.ResponseWriter, r *http.Request) (settings.BusinessSettings, error) {
	var raw json.RawMessage
	if err := decodeJSON(w, r, &raw); err != nil {
		return settings.BusinessSettings{}, err
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return settings.BusinessSettings{}, errBadBody
	}
	body := raw
	if inner, ok := probe["settings"]; ok && len(probe) <= 2 {
		body = inner
	}
	var out settings.BusinessSettings
	if err := json.Unmarshal(body, &out); err != nil {
		return out, errBadBody
	}
	return out, nil
}

func (s *Server) checkActiveSlotChanges(oldCfg, newCfg settings.BusinessSettings) error {
	slots, err := s.st.ListSlots()
	if err != nil {
		return err
	}
	newBySlot := map[int]settings.SlotDef{}
	for _, sl := range newCfg.Slots {
		newBySlot[sl.Slot] = sl
	}
	for _, sl := range slots {
		if sl.Status != "leased" && sl.Status != "cleaning" {
			continue
		}
		ns, ok := newBySlot[sl.Slot]
		if !ok {
			return ticket.Conflict("槽位 %d 正在使用（%s），不能从配置中移除", sl.Slot, sl.Status)
		}
		if ns.PreviewPort != sl.PreviewPort || ns.BackendPort != sl.BackendPort {
			return ticket.Conflict("槽位 %d 正在使用（%s），不能修改其端口", sl.Slot, sl.Status)
		}
	}
	return nil
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	newCfg, err := decodeBusinessSettings(w, r)
	if err != nil {
		s.mapError(w, err)
		return
	}
	oldCfg := s.sm.Get()
	if err := s.checkActiveSlotChanges(oldCfg, newCfg); err != nil {
		s.mapError(w, err)
		return
	}
	updated, changed, err := s.sm.Update(newCfg, actorFrom(r))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	_ = s.leases.SyncSlotsFromSettings()
	_ = s.leases.SyncPreviewSlotsFromSettings()
	s.leases.RefreshSlotHealth()
	s.runner.Wake()
	writeJSON(w, http.StatusOK, map[string]any{"settings": updated, "changed": changed, "startup": s.startupView()})
}

func (s *Server) handleResetSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Confirm bool `json:"confirm"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	if !body.Confirm {
		writeErr(w, http.StatusBadRequest, "validation_error", "恢复默认是危险操作，需要 confirm=true 确认")
		return
	}
	updated, changed, err := s.sm.Reset(actorFrom(r))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	_ = s.leases.SyncSlotsFromSettings()
	_ = s.leases.SyncPreviewSlotsFromSettings()
	s.leases.RefreshSlotHealth()
	s.runner.Wake()
	writeJSON(w, http.StatusOK, map[string]any{"settings": updated, "changed": changed})
}

func (s *Server) handleSettingsAudit(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if v := r.URL.Query().Get("limit"); v != "" {
		limit, _ = strconv.Atoi(v)
	}
	items, err := s.st.ListSettingsAudit(limit)
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// ---- slots ----

func (s *Server) handleListSlots(w http.ResponseWriter, r *http.Request) {
	s.leases.RefreshSlotHealth()
	slots, err := s.st.ListSlots()
	if err != nil {
		s.mapError(w, err)
		return
	}
	registry := s.leases.RegistrySnapshot()
	out := make([]map[string]any, 0, len(slots))
	for _, sl := range slots {
		m := slotToMap(sl)
		previewBusy := gitops.PortInUse(sl.PreviewPort)
		backendBusy := gitops.PortInUse(sl.BackendPort)
		m["preview_busy"] = previewBusy
		m["backend_busy"] = backendBusy
		m["blocked_by_port"] = previewBusy || backendBusy
		m["project_registered"] = false
		m["external_owner"] = ""
		m["external_source"] = ""
		m["external_module_file"] = ""
		var bound *store.Ticket
		if sl.TicketID != 0 {
			bound, _ = s.st.GetTicket(sl.TicketID)
			if bound != nil {
				m["ticket"] = map[string]any{"id": bound.ID, "zentao_bug_id": bound.ZentaoBugID, "title": bound.Title, "status": bound.Status, "cleanup_status": bound.CleanupStatus}
			}
		}
		m["preview_ready"] = sl.PreviewURL != "" && previewBusy && backendBusy && bound != nil && bound.Status == ticket.StatusAwaitingAcceptance
		if reg, ok := registry.ForSlot(sl.Slot); ok {
			m["project_registered"] = true
			ownReg := sl.TicketID != 0 && (reg.Slug == sl.Slug || (bound != nil && bound.Slug != "" && bound.Slug == reg.Slug))
			if !ownReg {
				m["external_owner"] = reg.Slug
				m["external_source"] = "module.yaml"
				m["external_module_file"] = reg.ModuleFile
				if reg.PreviewPort > 0 {
					m["external_preview_port"] = reg.PreviewPort
				}
				if reg.BackendPort > 0 {
					m["external_backend_port"] = reg.BackendPort
				}
				if reg.DBName != "" {
					m["external_db_name"] = reg.DBName
				}
			}
		}
		out = append(out, m)
	}
	orphans, _ := s.st.ListOrphanRuns()
	om := make([]map[string]any, 0, len(orphans))
	for _, o := range orphans {
		m := runToMap(o, false)
		m["alive"] = lease.ProcessAlive(o.PID)
		om = append(om, m)
	}
	history, _ := s.st.ListLeaseHistory(0, 100)
	previewSlots, _ := s.st.ListPreviewSlots()
	psOut := make([]map[string]any, 0, len(previewSlots))
	for _, psl := range previewSlots {
		m := map[string]any{
			"id": psl.ID, "frontend_port": psl.FrontendPort, "backend_port": psl.BackendPort,
			"enabled": psl.Enabled, "status": psl.Status, "ticket_id": psl.TicketID,
			"container_name": psl.ContainerName, "preview_url": psl.PreviewURL,
			"error": psl.Error, "updated_at": psl.UpdatedAt,
		}
		if psl.TicketID > 0 {
			if bt, _ := s.st.GetTicket(psl.TicketID); bt != nil {
				m["ticket"] = map[string]any{"id": bt.ID, "zentao_bug_id": bt.ZentaoBugID, "title": bt.Title, "status": bt.Status}
			}
		}
		psOut = append(psOut, m)
	}
	cfg := s.sm.Get()
	writeJSON(w, http.StatusOK, map[string]any{
		"slots":             out,
		"preview_slots":     psOut,
		"orphans":           om,
		"history":           history,
		"limits":            map[string]any{"worker_max_concurrency": cfg.WorkerMaxConcurrency, "preview_max_concurrency": cfg.PreviewMaxConcurrency, "max_slots": len(cfg.Slots)},
		"preview_host":      cfg.PreviewHost,
		"registry_warnings": registry.Warnings,
	})
}

func (s *Server) handleSlotHistory(w http.ResponseWriter, r *http.Request) {
	slot := 0
	if v := r.URL.Query().Get("slot"); v != "" {
		slot, _ = strconv.Atoi(v)
	}
	limit := 100
	if v := r.URL.Query().Get("limit"); v != "" {
		limit, _ = strconv.Atoi(v)
	}
	items, err := s.st.ListLeaseHistory(slot, limit)
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleSlotCleanup(w http.ResponseWriter, r *http.Request) {
	slot, err := strconv.Atoi(chi.URLParam(r, "slot"))
	if err != nil || slot < 1 || slot > 5 {
		writeErr(w, http.StatusBadRequest, "invalid_slot", "槽位必须为 1–5")
		return
	}
	var body struct {
		Confirm bool `json:"confirm"`
		Force   bool `json:"force"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	if !body.Confirm {
		writeErr(w, http.StatusBadRequest, "validation_error", "清理槽位是危险操作，需要 confirm=true 确认")
		return
	}
	if err := s.leases.ForceCleanupSlot(slot, actorFrom(r), body.Force); err != nil {
		s.mapError(w, err)
		return
	}
	resp := map[string]any{}
	if sl, _ := s.st.GetSlot(slot); sl != nil {
		m := slotToMap(sl)
		m["preview_busy"] = gitops.PortInUse(sl.PreviewPort)
		m["backend_busy"] = gitops.PortInUse(sl.BackendPort)
		resp["slot"] = m
		if sl.TicketID != 0 {
			if tm, err := s.freshTicket(sl.TicketID); err == nil {
				resp["ticket"] = tm
			}
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleReclaimOrphans(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Confirm bool  `json:"confirm"`
		RunID   int64 `json:"run_id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	if !body.Confirm {
		writeErr(w, http.StatusBadRequest, "validation_error", "孤儿回收是危险操作，需要 confirm=true 确认")
		return
	}
	reclaimed := []int64{}
	errs := []string{}
	if body.RunID > 0 {
		if err := s.leases.ReclaimOrphan(body.RunID, actorFrom(r)); err != nil {
			s.mapError(w, err)
			return
		}
		reclaimed = append(reclaimed, body.RunID)
	} else {
		orphans, _ := s.st.ListOrphanRuns()
		for _, o := range orphans {
			if err := s.leases.ReclaimOrphan(o.ID, actorFrom(r)); err != nil {
				errs = append(errs, strconv.FormatInt(o.ID, 10)+": "+err.Error())
			} else {
				reclaimed = append(reclaimed, o.ID)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"reclaimed": reclaimed, "errors": errs})
}

// ---- sync ----

func (s *Server) handleSyncStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.syncer.Status())
}

func (s *Server) handleSyncRun(w http.ResponseWriter, r *http.Request) {
	var body struct{}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	run, err := s.syncer.TriggerManual()
	if err != nil {
		var conflict *ticket.ConflictError
		if ok := asConflict(err, &conflict); ok {
			s.mapError(w, err)
			return
		}
		if run != nil {
			writeJSON(w, http.StatusOK, map[string]any{"run": run, "status": s.syncer.Status(), "error": err.Error()})
			return
		}
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": run, "status": s.syncer.Status()})
}

func asConflict(err error, target **ticket.ConflictError) bool {
	if c, ok := err.(*ticket.ConflictError); ok {
		*target = c
		return true
	}
	return false
}

func (s *Server) handleSyncRuns(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		limit, _ = strconv.Atoi(v)
	}
	items, err := s.st.ListSyncRuns(limit)
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// ---- notifications ----

func (s *Server) handleListNotifications(w http.ResponseWriter, r *http.Request) {
	unreadOnly := r.URL.Query().Get("unread") == "1" || r.URL.Query().Get("unread") == "true"
	limit := 100
	if v := r.URL.Query().Get("limit"); v != "" {
		limit, _ = strconv.Atoi(v)
	}
	items, err := s.st.ListNotifications(unreadOnly, limit)
	if err != nil {
		s.mapError(w, err)
		return
	}
	unread, _ := s.st.UnreadNotificationCount()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "unread": unread})
}

func (s *Server) handleUnreadCount(w http.ResponseWriter, r *http.Request) {
	unread, err := s.st.UnreadNotificationCount()
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"unread": unread})
}

func (s *Server) handleReadNotification(w http.ResponseWriter, r *http.Request) {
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
	if err := s.st.MarkNotificationRead(id); err != nil {
		s.mapError(w, err)
		return
	}
	unread, _ := s.st.UnreadNotificationCount()
	writeJSON(w, http.StatusOK, map[string]any{"unread": unread})
}

func (s *Server) handleReadAllNotifications(w http.ResponseWriter, r *http.Request) {
	var body struct{}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	if err := s.st.MarkAllNotificationsRead(); err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"unread": 0})
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if v := r.URL.Query().Get("limit"); v != "" {
		limit, _ = strconv.Atoi(v)
	}
	items, err := s.st.ListAudit(limit)
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
