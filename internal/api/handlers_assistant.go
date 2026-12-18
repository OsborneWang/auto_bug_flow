package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"bugflow/internal/store"
)

func assistantSessionToMap(a *store.AssistantSession, draft any) map[string]any {
	return map[string]any{
		"id":            a.ID,
		"project_id":    a.ProjectID,
		"ticket_id":     a.TicketID,
		"kind":          a.Kind,
		"title":         a.Title,
		"pi_session_id": a.PiSessionID,
		"status":        a.Status,
		"context_json":  a.ContextJSON,
		"draft_config":  a.DraftConfig,
		"draft_parsed":  draft,
		"error":         a.Error,
		"created_at":    a.CreatedAt,
		"updated_at":    a.UpdatedAt,
	}
}

func (s *Server) handleListAssistantSessions(w http.ResponseWriter, r *http.Request) {
	projectID, _ := strconv.ParseInt(r.URL.Query().Get("project_id"), 10, 64)
	ticketID, _ := strconv.ParseInt(r.URL.Query().Get("ticket_id"), 10, 64)
	list, err := s.st.ListAssistantSessions(projectID, 100)
	if err != nil {
		s.mapError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, a := range list {
		if ticketID > 0 && a.TicketID != ticketID {
			continue
		}
		var draft any
		if a.DraftConfig != "" {
			var v any
			if jsonErr := json.Unmarshal([]byte(a.DraftConfig), &v); jsonErr == nil {
				draft = v
			}
		}
		items = append(items, assistantSessionToMap(a, draft))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateAssistantSession(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ProjectID      int64  `json:"project_id"`
		TicketID       int64  `json:"ticket_id"`
		Kind           string `json:"kind"`
		Title          string `json:"title"`
		Context        string `json:"context_json"`
		InitialMessage string `json:"initial_message"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	sess, err := s.assistant.CreateSession(body.ProjectID, body.TicketID, body.Kind, body.Title, body.Context, body.InitialMessage, actorFrom(r))
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"session": assistantSessionToMap(sess, nil)})
}

func (s *Server) handleGetAssistantSession(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	sess, err := s.st.GetAssistantSession(id)
	if err != nil {
		s.mapError(w, err)
		return
	}
	if sess == nil {
		writeErr(w, http.StatusNotFound, "not_found", "助手会话不存在")
		return
	}
	msgs, _ := s.st.ListAssistantMessages(id, 300)
	var draft any
	if sess.DraftConfig != "" {
		var v any
		if jsonErr := json.Unmarshal([]byte(sess.DraftConfig), &v); jsonErr == nil {
			draft = v
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"session": assistantSessionToMap(sess, draft), "messages": msgs})
}

func (s *Server) handleAssistantMessage(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	var body struct {
		Content string `json:"content"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.mapError(w, err)
		return
	}
	msg, err := s.assistant.SendMessage(id, body.Content, actorFrom(r))
	if err != nil {
		if err == store.ErrNotFound {
			writeErr(w, http.StatusNotFound, "not_found", "助手会话不存在")
			return
		}
		writeErr(w, http.StatusConflict, "conflict", err.Error())
		return
	}
	sess, _ := s.st.GetAssistantSession(id)
	writeJSON(w, http.StatusOK, map[string]any{"message": msg, "session": sess})
}

func (s *Server) handleDeleteAssistantSession(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	if err := s.st.DeleteAssistantSession(id); err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
