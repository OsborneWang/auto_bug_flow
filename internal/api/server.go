// Package api implements the BugFlow REST API, SSE stream and embedded SPA.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"bugflow/internal/agent"
	"bugflow/internal/assistant"
	"bugflow/internal/auth"
	"bugflow/internal/config"
	"bugflow/internal/container"
	"bugflow/internal/events"
	"bugflow/internal/lease"
	"bugflow/internal/runner"
	"bugflow/internal/settings"
	"bugflow/internal/store"
	"bugflow/internal/syncer"
	"bugflow/internal/ticket"
	"bugflow/web"
)

const Version = "1.0.0"

// Server wires all HTTP handlers.
type Server struct {
	st        *store.Store
	cfg       *config.Config
	sm        *settings.Manager
	bus       *events.Bus
	auth      *auth.Service
	tickets   *ticket.Service
	runner    *runner.Service
	profiles  *agent.Service
	leases    *lease.Service
	syncer    *syncer.Service
	assistant *assistant.Service
	preview   *container.Service
	logger    *slog.Logger
	router    chi.Router
}

// NewServer constructs the API server.
func NewServer(st *store.Store, cfg *config.Config, sm *settings.Manager, bus *events.Bus, au *auth.Service, tickets *ticket.Service, rn *runner.Service, profiles *agent.Service, leases *lease.Service, sy *syncer.Service, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	s := &Server{st: st, cfg: cfg, sm: sm, bus: bus, auth: au, tickets: tickets, runner: rn, profiles: profiles, leases: leases, syncer: sy, logger: logger}
	s.assistant = assistant.New(st, cfg, sm, bus, profiles, logger)
	s.preview = container.New(st, cfg, sm, bus, logger)
	leases.SetContainerStopper(s.preview.StopTicketContainers)
	s.preview.ReconcileOnStartup()
	s.router = s.buildRouter()
	return s
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler { return s.router }

func (s *Server) buildRouter() chi.Router {
	r := chi.NewRouter()
	r.Use(s.recoverMiddleware)
	r.Route("/api", func(r chi.Router) {
		r.Get("/health", s.handleHealth)
		r.Route("/v1", func(r chi.Router) {
			r.Use(s.requireJSON)
			r.Post("/auth/login", s.handleLogin)
			r.Group(func(r chi.Router) {
				r.Use(s.requireAuth)
				r.Get("/auth/me", s.handleMe)
				r.Post("/auth/logout", s.handleLogout)
				r.Put("/auth/password", s.handleChangePassword)
				r.Get("/meta", s.handleMeta)

				r.Get("/projects", s.handleListProjects)
				r.Get("/projects/{id}", s.handleGetProject)
				r.Put("/projects/{id}", s.handleUpdateProject)
				r.Get("/assistant/sessions", s.handleListAssistantSessions)
				r.Post("/assistant/sessions", s.handleCreateAssistantSession)
				r.Get("/assistant/sessions/{id}", s.handleGetAssistantSession)
				r.Post("/assistant/sessions/{id}/messages", s.handleAssistantMessage)
				r.Delete("/assistant/sessions/{id}", s.handleDeleteAssistantSession)
				r.Post("/settings/zentao-cookie", s.handleSaveZentaoCookie)
				r.Delete("/settings/zentao-cookie", s.handleClearZentaoCookie)
				r.Post("/zentao/test", s.handleTestZentao)

				r.Get("/tickets", s.handleListTickets)
				r.Post("/tickets/bulk-close", s.handleBulkCloseTickets)
				r.Get("/tickets/{id}", s.handleGetTicket)
				r.Delete("/tickets/{id}", s.handleDeleteTicket)
				r.Get("/tickets/{id}/git-info", s.handleGitInfo)
				r.Post("/tickets/{id}/preview/start", s.handlePreviewStart)
				r.Post("/tickets/{id}/preview/stop", s.handlePreviewStop)
				r.Post("/tickets/{id}/actions/{action}", s.handleTicketAction)
				r.Post("/tickets/{id}/messages", s.handleAddMessage)
				r.Post("/tickets/{id}/attachments", s.handleUploadAttachment)
				r.Get("/attachments/{id}/content", s.handleGetAttachmentContent)
				r.Post("/tickets/{id}/plans", s.handleSavePlan)
				r.Put("/tickets/{id}/plans/{planID}", s.handleUpdatePlan)
				r.Post("/tickets/{id}/plans/{planID}/approve", s.handleApprovePlan)

				r.Get("/runs/{id}", s.handleGetRun)
				r.Get("/runs/{id}/logs", s.handleRunLogs)
				r.Get("/runs/{id}/session", s.handleRunSession)

				r.Get("/slots", s.handleListSlots)
				r.Get("/slots/history", s.handleSlotHistory)
				r.Post("/slots/{slot}/cleanup", s.handleSlotCleanup)
				r.Post("/slots/reclaim-orphans", s.handleReclaimOrphans)

				r.Get("/profiles", s.handleListProfiles)
				r.Post("/profiles", s.handleCreateProfile)
				r.Get("/profiles/{id}", s.handleGetProfile)
				r.Put("/profiles/{id}", s.handleUpdateProfile)
				r.Delete("/profiles/{id}", s.handleDeleteProfile)
				r.Post("/profiles/{id}/duplicate", s.handleDuplicateProfile)
				r.Post("/profiles/{id}/default", s.handleSetDefaultProfile)
				r.Post("/profiles/{id}/enabled", s.handleSetProfileEnabled)
				r.Get("/profiles/{id}/versions", s.handleProfileVersions)
				r.Post("/profiles/{id}/validate", s.handleValidateProfile)

				r.Get("/settings", s.handleGetSettings)
				r.Put("/settings", s.handleUpdateSettings)
				r.Post("/settings/reset", s.handleResetSettings)
				r.Get("/settings/audit", s.handleSettingsAudit)

				r.Get("/sync/status", s.handleSyncStatus)
				r.Post("/sync/run", s.handleSyncRun)
				r.Get("/sync/runs", s.handleSyncRuns)

				r.Get("/notifications", s.handleListNotifications)
				r.Get("/notifications/unread-count", s.handleUnreadCount)
				r.Post("/notifications/read-all", s.handleReadAllNotifications)
				r.Post("/notifications/{id}/read", s.handleReadNotification)

				r.Get("/audit", s.handleAudit)

				r.Get("/events", s.handleSSE)
			})
		})
	})
	r.NotFound(s.handleStatic)
	return r
}

// ---- middleware ----

type ctxKey int

const sessionKey ctxKey = 1

func (s *Server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.logger.Error("http panic", "path", r.URL.Path, "panic", fmt.Sprint(rec))
				writeErr(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
			}
		}()
		start := time.Now()
		next.ServeHTTP(w, r)
		_ = start
	})
}

func (s *Server) requireJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			ct := r.Header.Get("Content-Type")
			if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(ct)), "application/json") {
				writeErr(w, http.StatusUnsupportedMediaType, "invalid_content_type", "写操作必须使用 Content-Type: application/json 的 JSON 请求体")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := auth.TokenFromRequest(r)
		sess, err := s.auth.Authenticate(token)
		if err != nil {
			s.logger.Error("auth lookup error", "error", err)
			writeErr(w, http.StatusInternalServerError, "internal_error", "认证检查失败")
			return
		}
		if sess == nil {
			writeErr(w, http.StatusUnauthorized, "unauthorized", "未登录或会话已过期")
			return
		}
		ctx := context.WithValue(r.Context(), sessionKey, sess)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func sessionFrom(r *http.Request) *store.LoginSession {
	if v, ok := r.Context().Value(sessionKey).(*store.LoginSession); ok {
		return v
	}
	return nil
}

func actorFrom(r *http.Request) string {
	if sess := sessionFrom(r); sess != nil {
		return sess.Username
	}
	return "system"
}

// ---- response helpers ----

type apiError struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	var body apiError
	body.Error.Code = code
	body.Error.Message = msg
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// mapError converts domain errors to HTTP errors.
func (s *Server) mapError(w http.ResponseWriter, err error) {
	var conflict *ticket.ConflictError
	if errors.As(err, &conflict) {
		writeErr(w, http.StatusConflict, "conflict", conflict.Msg)
		return
	}
	var verr ticket.ValidationError
	if errors.As(err, &verr) {
		writeErr(w, http.StatusBadRequest, "validation_error", verr.Msg)
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not_found", "记录不存在")
		return
	}
	var agentConflict agent.ErrConflict
	if errors.As(err, &agentConflict) {
		writeErr(w, http.StatusConflict, "conflict", agentConflict.Error())
		return
	}
	var rl *auth.RateLimitError
	if errors.As(err, &rl) {
		w.Header().Set("Retry-After", strconv.Itoa(int(rl.RetryAfter.Seconds())+1))
		writeErr(w, http.StatusTooManyRequests, "rate_limited", rl.Error())
		return
	}
	if errors.Is(err, auth.CredentialsError) {
		writeErr(w, http.StatusUnauthorized, "invalid_credentials", "账号或密码错误")
		return
	}
	var pwdErr *auth.PasswordError
	if errors.As(err, &pwdErr) {
		writeErr(w, http.StatusBadRequest, "validation_error", pwdErr.Msg)
		return
	}
	if errors.Is(err, auth.ErrInvalidCurrentPassword) {
		writeErr(w, http.StatusBadRequest, "validation_error", "当前密码不正确")
		return
	}
	if errors.Is(err, errBadBody) {
		writeErr(w, http.StatusBadRequest, "invalid_body", "请求 JSON 格式错误："+err.Error())
		return
	}
	s.logger.Error("api error", "error", err)
	writeErr(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
}

var errBadBody = errors.New("invalid json body")

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	body := http.MaxBytesReader(w, r.Body, 4<<20)
	raw, err := io.ReadAll(body)
	if err != nil {
		return fmt.Errorf("%w: 读取请求体失败", errBadBody)
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return fmt.Errorf("%w: 请求体不能为空", errBadBody)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("%w: %v", errBadBody, err)
	}
	return nil
}

func parseID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("无效的 ID")
	}
	return id, nil
}

// ---- health / meta ----

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.st.DB().Ping(); err != nil {
		writeErr(w, http.StatusServiceUnavailable, "unhealthy", "数据库不可用")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "version": Version, "time": store.Now()})
}

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	statuses := make([]map[string]string, 0, len(ticket.StatusOrder))
	for _, st := range ticket.StatusOrder {
		statuses = append(statuses, map[string]string{"key": st, "label": ticket.StatusLabels[st]})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"statuses": statuses,
		"clarity": []map[string]string{
			{"key": "unreviewed", "label": "未评估"},
			{"key": "clear", "label": "清晰"},
			{"key": "needs_clarification", "label": "需澄清"},
		},
		"thinking_levels": []string{"off", "minimal", "low", "medium", "high", "xhigh", "max"},
		"roles":           []string{"analyst", "worker"},
		"runtimes":        []string{"pi", "omp"},
		"version":         Version,
	})
}

// ---- SSE ----

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "sse_unsupported", "当前连接不支持 SSE")
		return
	}
	ch, cancel := s.bus.Subscribe()
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, ": connected\n\n")
	flusher.Flush()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			b, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
				return
			}
			flusher.Flush()
		case <-heartbeat.C:
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

// ---- static SPA ----

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api" {
		writeErr(w, http.StatusNotFound, "not_found", "接口不存在")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "不支持的请求方法")
		return
	}
	dist := web.Dist()
	clean := path.Clean("/" + r.URL.Path)
	rel := strings.TrimPrefix(clean, "/")
	if rel == "" {
		rel = "index.html"
	}
	serve := func(name string, cache string) bool {
		f, err := dist.Open(name)
		if err != nil {
			return false
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil || st.IsDir() {
			return false
		}
		raw, err := fs.ReadFile(dist, name)
		if err != nil {
			return false
		}
		ct := mime.TypeByExtension(path.Ext(name))
		if ct == "" {
			ct = http.DetectContentType(raw)
		}
		w.Header().Set("Content-Type", ct)
		if cache != "" {
			w.Header().Set("Cache-Control", cache)
		}
		http.ServeContent(w, r, name, st.ModTime(), bytes.NewReader(raw))
		return true
	}
	if strings.HasPrefix(rel, "assets/") {
		if serve(rel, "public, max-age=31536000, immutable") {
			return
		}
	}
	if rel != "index.html" && serve(rel, "public, max-age=3600") {
		return
	}
	if serve("index.html", "no-cache") {
		return
	}
	writeErr(w, http.StatusNotFound, "not_found", "前端资源未构建")
}
