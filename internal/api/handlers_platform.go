package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"bugflow/internal/settings"
	"bugflow/internal/store"
	"bugflow/internal/ticket"
	"bugflow/internal/zentao"
)

var projectConfigKeys = []string{
	"project_repos", "worktree_dir_template", "worktree_branch_prefix", "base_branch", "remote_name",
	"database_name_template", "commit_message_template", "evidence_dir_template", "command_templates",
	"preview_host", "preview_interface", "runtime_mode", "container_image",
	"container_internal_frontend_port", "container_internal_backend_port", "container_jar_path",
	"container_dist_path", "container_java_opts", "container_memory_mb", "container_db_host",
	"container_db_port", "container_db_user", "container_db_password", "container_redis_host",
	"container_redis_port", "redis_key_prefix_template", "build_backend_command", "build_frontend_command",
	"worker_system_prompt", "analyst_system_prompt",
}

func projectConfigFromSettings(cfg settings.BusinessSettings) map[string]any {
	b, _ := json.Marshal(cfg)
	var all map[string]any
	_ = json.Unmarshal(b, &all)
	out := map[string]any{}
	for _, k := range projectConfigKeys {
		if v, ok := all[k]; ok {
			out[k] = v
		}
	}
	return out
}

func projectToMap(p *store.Project, cfg settings.BusinessSettings) map[string]any {
	conf := p.ConfigMap
	if conf == nil {
		conf = map[string]any{}
	}
	if p.IsDefault && len(conf) == 0 {
		conf = projectConfigFromSettings(cfg)
	}
	return map[string]any{
		"id":          p.ID,
		"name":        p.Name,
		"project_key": p.Key,
		"root_path":   p.RootPath,
		"config":      conf,
		"is_default":  p.IsDefault,
		"enabled":     p.Enabled,
		"created_at":  p.CreatedAt,
		"updated_at":  p.UpdatedAt,
	}
}

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.ListProjects()
	if err != nil {
		s.mapError(w, err)
		return
	}
	cfg := s.sm.Get()
	items := make([]map[string]any, 0, len(list))
	defaultID := int64(0)
	for _, p := range list {
		items = append(items, projectToMap(p, cfg))
		if p.IsDefault {
			defaultID = p.ID
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"projects":   items,
		"default_id": defaultID,
		"platform": map[string]any{
			"slots":                   cfg.Slots,
			"preview_slots":           cfg.PreviewSlots,
			"worker_max_concurrency":  cfg.WorkerMaxConcurrency,
			"preview_max_concurrency": cfg.PreviewMaxConcurrency,
		},
	})
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	p, err := s.st.GetProject(id)
	if err != nil {
		s.mapError(w, err)
		return
	}
	if p == nil {
		writeErr(w, http.StatusNotFound, "not_found", "项目不存在")
		return
	}
	cfg := s.sm.Get()
	vers, _ := s.st.ListProjectConfigVersions(id, 30)
	writeJSON(w, http.StatusOK, map[string]any{
		"project":  projectToMap(p, cfg),
		"versions": vers,
	})
}

func (s *Server) handleUpdateProject(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	cur, err := s.st.GetProject(id)
	if err != nil {
		s.mapError(w, err)
		return
	}
	if cur == nil {
		writeErr(w, http.StatusNotFound, "not_found", "项目不存在")
		return
	}
	var body struct {
		Name     string          `json:"name"`
		RootPath string          `json:"root_path"`
		Config   json.RawMessage `json:"config"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	if strings.TrimSpace(body.Name) != "" {
		cur.Name = strings.TrimSpace(body.Name)
	}
	if strings.TrimSpace(body.RootPath) != "" {
		if !strings.HasPrefix(body.RootPath, "/") {
			writeErr(w, http.StatusBadRequest, "validation_error", "项目根目录必须是绝对路径")
			return
		}
		cur.RootPath = strings.TrimSpace(body.RootPath)
	}
	cfgMap := cur.ConfigMap
	if cfgMap == nil {
		cfgMap = map[string]any{}
	}
	if len(body.Config) > 0 && string(body.Config) != "null" {
		var incoming map[string]any
		if err := json.Unmarshal(body.Config, &incoming); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid_body", "项目配置 JSON 格式错误")
			return
		}
		for k, v := range incoming {
			cfgMap[k] = v
		}
	}
	if cur.IsDefault {
		newCfg := s.sm.Get()
		newCfg.ProjectRoot = cur.RootPath
		for _, k := range projectConfigKeys {
			if v, ok := cfgMap[k]; ok {
				one, _ := json.Marshal(map[string]any{k: v})
				_ = json.Unmarshal(one, &newCfg)
			}
		}
		oldCfg := s.sm.Get()
		if err := s.checkActiveSlotChanges(oldCfg, newCfg); err != nil {
			s.mapError(w, err)
			return
		}
		updatedCfg, _, err := s.sm.Update(newCfg, actorFrom(r))
		if err != nil {
			writeErr(w, http.StatusBadRequest, "validation_error", err.Error())
			return
		}
		// Persist normalized project config from settings.
		cfgMap = projectConfigFromSettings(updatedCfg)
		_ = s.leases.SyncSlotsFromSettings()
		_ = s.leases.SyncPreviewSlotsFromSettings()
		s.leases.RefreshSlotHealth()
		s.runner.Wake()
	}
	rawCfg, _ := json.Marshal(cfgMap)
	cur.Config = string(rawCfg)
	cur.ConfigMap = cfgMap
	updated, err := s.st.UpdateProject(cur, actorFrom(r))
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"project": projectToMap(updated, s.sm.Get())})
}

// ---- ZenTao cookie configuration ----

func (s *Server) handleSaveZentaoCookie(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Cookie string `json:"cookie"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	if err := zentao.SaveCookie(s.cfg.DataDir, body.Cookie); err != nil {
		writeErr(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	_ = s.st.AddAudit(actorFrom(r), "zentao_cookie_update", "zentao", "Cookie updated", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "zentao_cookie_configured": true})
}

func (s *Server) handleClearZentaoCookie(w http.ResponseWriter, r *http.Request) {
	var body struct{}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	if err := zentao.ClearCookie(s.cfg.DataDir); err != nil {
		s.mapError(w, err)
		return
	}
	_ = s.st.AddAudit(actorFrom(r), "zentao_cookie_clear", "zentao", "Cookie cleared", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "zentao_cookie_configured": false})
}

func (s *Server) handleTestZentao(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Cookie string `json:"cookie"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	cfg := s.sm.Get()
	cookie, err := zentao.LoadCookie(s.cfg.DataDir)
	if strings.TrimSpace(body.Cookie) != "" {
		cookie = body.Cookie
		err = nil
	}
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{"ok": false, "message": err.Error()}})
		return
	}
	client := zentao.NewClient(cfg.ZentaoBaseURL, 15*time.Second)
	client.SetCookieHeader(cookie)
	bugs, ferr := client.FetchAssignedBugs(nil, cfg.ZentaoProductID, cfg.ZentaoAssignedTo)
	if ferr != nil {
		writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{"ok": false, "message": ferr.Error()}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{
		"ok": true, "count": len(bugs), "base_url": cfg.ZentaoBaseURL,
		"message": "连接成功，Cookie 可用，读取到指派 Bug 列表",
	}})
}

// Helper to ensure unused ticket import when routes change later.
var _ = ticket.StatusPendingTriage
