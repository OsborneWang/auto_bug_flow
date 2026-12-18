package store

import "database/sql"

// AssistantSession stores a platform AI assistant conversation.
type AssistantSession struct {
	ID          int64  `json:"id"`
	ProjectID   int64  `json:"project_id"`
	TicketID    int64  `json:"ticket_id"`
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	PiSessionID string `json:"pi_session_id"`
	Status      string `json:"status"`
	ContextJSON string `json:"context_json"`
	DraftConfig string `json:"draft_config"`
	Error       string `json:"error"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// AssistantMessage stores one message in an assistant session.
type AssistantMessage struct {
	ID        int64  `json:"id"`
	SessionID int64  `json:"session_id"`
	Role      string `json:"role"`
	Content   string `json:"content"`
	Meta      string `json:"meta"`
	CreatedAt string `json:"created_at"`
}

const assistantSessionCols = `id, project_id, ticket_id, kind, title, pi_session_id, status, context_json, draft_config, error, created_at, updated_at`

func scanAssistantSession(sc interface{ Scan(...any) error }) (*AssistantSession, error) {
	a := &AssistantSession{}
	if err := sc.Scan(&a.ID, &a.ProjectID, &a.TicketID, &a.Kind, &a.Title, &a.PiSessionID, &a.Status, &a.ContextJSON, &a.DraftConfig, &a.Error, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return nil, err
	}
	return a, nil
}

func (s *Store) CreateAssistantSession(a *AssistantSession) (*AssistantSession, error) {
	now := Now()
	if a.Kind == "" {
		a.Kind = "general"
	}
	if a.Status == "" {
		a.Status = "idle"
	}
	if a.ContextJSON == "" {
		a.ContextJSON = "{}"
	}
	res, err := s.db.Exec(`INSERT INTO assistant_sessions(project_id, ticket_id, kind, title, pi_session_id, status, context_json, draft_config, error, created_at, updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		a.ProjectID, a.TicketID, a.Kind, a.Title, a.PiSessionID, a.Status, a.ContextJSON, a.DraftConfig, a.Error, now, now)
	if err != nil {
		return nil, err
	}
	a.ID, _ = res.LastInsertId()
	a.CreatedAt, a.UpdatedAt = now, now
	return a, nil
}

func (s *Store) GetAssistantSession(id int64) (*AssistantSession, error) {
	a, err := scanAssistantSession(s.db.QueryRow(`SELECT `+assistantSessionCols+` FROM assistant_sessions WHERE id=?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return a, err
}

func (s *Store) ListAssistantSessions(projectID int64, limit int) ([]*AssistantSession, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	q := `SELECT ` + assistantSessionCols + ` FROM assistant_sessions`
	args := []any{}
	if projectID > 0 {
		q += ` WHERE project_id=?`
		args = append(args, projectID)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*AssistantSession{}
	for rows.Next() {
		a, err := scanAssistantSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) UpdateAssistantSession(a *AssistantSession) error {
	a.UpdatedAt = Now()
	_, err := s.db.Exec(`UPDATE assistant_sessions SET ticket_id=?, kind=?, title=?, pi_session_id=?, status=?, context_json=?, draft_config=?, error=?, updated_at=? WHERE id=?`,
		a.TicketID, a.Kind, a.Title, a.PiSessionID, a.Status, a.ContextJSON, a.DraftConfig, a.Error, a.UpdatedAt, a.ID)
	return err
}

func (s *Store) DeleteAssistantSession(id int64) error {
	_, err := s.db.Exec(`DELETE FROM assistant_sessions WHERE id=?`, id)
	return err
}

func (s *Store) AddAssistantMessage(sessionID int64, role, content, meta string) (*AssistantMessage, error) {
	if meta == "" {
		meta = "{}"
	}
	now := Now()
	res, err := s.db.Exec(`INSERT INTO assistant_messages(session_id, role, content, meta, created_at) VALUES(?,?,?,?,?)`,
		sessionID, role, content, meta, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &AssistantMessage{ID: id, SessionID: sessionID, Role: role, Content: content, Meta: meta, CreatedAt: now}, nil
}

func (s *Store) ListAssistantMessages(sessionID int64, limit int) ([]AssistantMessage, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.db.Query(`SELECT id, session_id, role, content, meta, created_at FROM assistant_messages WHERE session_id=? ORDER BY id ASC LIMIT ?`, sessionID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AssistantMessage{}
	for rows.Next() {
		var m AssistantMessage
		if err := rows.Scan(&m.ID, &m.SessionID, &m.Role, &m.Content, &m.Meta, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
