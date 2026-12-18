package store

import (
	"database/sql"
)

// ---- messages ----

func (s *Store) AddMessage(ticketID int64, role, content string, runID int64, kind, meta string) (*TicketMessage, error) {
	if kind == "" {
		kind = "discussion"
	}
	if meta == "" {
		meta = "{}"
	}
	now := Now()
	res, err := s.db.Exec(`INSERT INTO ticket_messages(ticket_id, role, content, run_id, kind, meta, created_at) VALUES(?,?,?,?,?,?,?)`,
		ticketID, role, content, runID, kind, meta, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &TicketMessage{ID: id, TicketID: ticketID, Role: role, Content: content, RunID: runID, Kind: kind, Meta: meta, CreatedAt: now}, nil
}

func (s *Store) ListMessages(ticketID int64) ([]TicketMessage, error) {
	rows, err := s.db.Query(`SELECT id, ticket_id, role, content, run_id, kind, meta, created_at FROM ticket_messages WHERE ticket_id=? ORDER BY id ASC`, ticketID)
	if err != nil {
		return nil, err
	}
	out := []TicketMessage{}
	for rows.Next() {
		var m TicketMessage
		if err := rows.Scan(&m.ID, &m.TicketID, &m.Role, &m.Content, &m.RunID, &m.Kind, &m.Meta, &m.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if len(out) == 0 {
		return out, nil
	}
	attRows, err := s.db.Query(`SELECT id, ticket_id, message_id, filename, mime_type, size_bytes, file_path, created_at FROM attachments WHERE ticket_id=? AND message_id>0 ORDER BY id ASC`, ticketID)
	if err != nil {
		return out, nil
	}
	defer attRows.Close()
	byMsg := map[int64][]Attachment{}
	for attRows.Next() {
		a, err := scanAttachment(attRows)
		if err != nil {
			return nil, err
		}
		byMsg[a.MessageID] = append(byMsg[a.MessageID], *a)
	}
	if err := attRows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if atts := byMsg[out[i].ID]; len(atts) > 0 {
			out[i].Attachments = atts
		}
	}
	return out, nil
}

// ---- plans ----

func (s *Store) ListPlans(ticketID int64) ([]Plan, error) {
	rows, err := s.db.Query(`SELECT id, ticket_id, version, content_md, status, created_by, approved_by, COALESCE(approved_at,''), created_at, updated_at FROM plans WHERE ticket_id=? ORDER BY version DESC`, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Plan{}
	for rows.Next() {
		var p Plan
		if err := rows.Scan(&p.ID, &p.TicketID, &p.Version, &p.ContentMD, &p.Status, &p.CreatedBy, &p.ApprovedBy, &p.ApprovedAt, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) GetPlan(ticketID, planID int64) (*Plan, error) {
	var p Plan
	err := s.db.QueryRow(`SELECT id, ticket_id, version, content_md, status, created_by, approved_by, COALESCE(approved_at,''), created_at, updated_at FROM plans WHERE id=? AND ticket_id=?`, planID, ticketID).
		Scan(&p.ID, &p.TicketID, &p.Version, &p.ContentMD, &p.Status, &p.CreatedBy, &p.ApprovedBy, &p.ApprovedAt, &p.CreatedAt, &p.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// CreatePlan supersedes existing draft plans and creates a new draft version.
func (s *Store) CreatePlan(ticketID int64, content, createdBy string) (*Plan, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var maxVer int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(version),0) FROM plans WHERE ticket_id=?`, ticketID).Scan(&maxVer); err != nil {
		return nil, err
	}
	now := Now()
	if _, err := tx.Exec(`UPDATE plans SET status='superseded', updated_at=? WHERE ticket_id=? AND status='draft'`, now, ticketID); err != nil {
		return nil, err
	}
	ver := maxVer + 1
	res, err := tx.Exec(`INSERT INTO plans(ticket_id, version, content_md, status, created_by, created_at, updated_at) VALUES(?,?,?,'draft',?,?,?)`,
		ticketID, ver, content, createdBy, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &Plan{ID: id, TicketID: ticketID, Version: ver, ContentMD: content, Status: "draft", CreatedBy: createdBy, CreatedAt: now, UpdatedAt: now}, nil
}

// UpdatePlanContent edits a draft plan in place.
func (s *Store) UpdatePlanContent(ticketID, planID int64, content string) (*Plan, error) {
	p, err := s.GetPlan(ticketID, planID)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, ErrNotFound
	}
	if p.Status != "draft" {
		return nil, ErrPlanNotDraft
	}
	now := Now()
	if _, err := s.db.Exec(`UPDATE plans SET content_md=?, updated_at=? WHERE id=? AND ticket_id=?`, content, now, planID, ticketID); err != nil {
		return nil, err
	}
	p.ContentMD = content
	p.UpdatedAt = now
	return p, nil
}

// ApprovePlan marks the plan approved (superseding other drafts) and returns it.
func (s *Store) ApprovePlan(ticketID, planID int64, approver string) (*Plan, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var p Plan
	err = tx.QueryRow(`SELECT id, ticket_id, version, content_md, status, created_by, approved_by, COALESCE(approved_at,''), created_at, updated_at FROM plans WHERE id=? AND ticket_id=?`, planID, ticketID).
		Scan(&p.ID, &p.TicketID, &p.Version, &p.ContentMD, &p.Status, &p.CreatedBy, &p.ApprovedBy, &p.ApprovedAt, &p.CreatedAt, &p.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	now := Now()
	if _, err := tx.Exec(`UPDATE plans SET status='superseded', updated_at=? WHERE ticket_id=? AND id<>? AND status IN ('draft','approved')`, now, ticketID, planID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`UPDATE plans SET status='approved', approved_by=?, approved_at=?, updated_at=? WHERE id=?`, approver, now, now, planID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	p.Status = "approved"
	p.ApprovedBy = approver
	p.ApprovedAt = now
	p.UpdatedAt = now
	return &p, nil
}

var ErrPlanNotDraft = errString("plan is not a draft")

type errString string

func (e errString) Error() string { return string(e) }

// GetApprovedPlan returns the currently approved plan for a ticket, if any.
func (s *Store) GetApprovedPlan(ticketID int64) (*Plan, error) {
	var p Plan
	err := s.db.QueryRow(`SELECT id, ticket_id, version, content_md, status, created_by, approved_by, COALESCE(approved_at,''), created_at, updated_at FROM plans WHERE ticket_id=? AND status='approved' ORDER BY version DESC LIMIT 1`, ticketID).
		Scan(&p.ID, &p.TicketID, &p.Version, &p.ContentMD, &p.Status, &p.CreatedBy, &p.ApprovedBy, &p.ApprovedAt, &p.CreatedAt, &p.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// ---- ticket events ----

func (s *Store) AddTicketEvent(ticketID int64, typ, message, data, actor string) (*TicketEvent, error) {
	if data == "" {
		data = "{}"
	}
	if actor == "" {
		actor = "system"
	}
	now := Now()
	res, err := s.db.Exec(`INSERT INTO ticket_events(ticket_id, type, message, data, actor, created_at) VALUES(?,?,?,?,?,?)`,
		ticketID, typ, message, data, actor, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &TicketEvent{ID: id, TicketID: ticketID, Type: typ, Message: message, Data: data, Actor: actor, CreatedAt: now}, nil
}

func (s *Store) ListTicketEvents(ticketID int64, limit int) ([]TicketEvent, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.db.Query(`SELECT id, ticket_id, type, message, data, actor, created_at FROM ticket_events WHERE ticket_id=? ORDER BY id DESC LIMIT ?`, ticketID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tmp := []TicketEvent{}
	for rows.Next() {
		var e TicketEvent
		if err := rows.Scan(&e.ID, &e.TicketID, &e.Type, &e.Message, &e.Data, &e.Actor, &e.CreatedAt); err != nil {
			return nil, err
		}
		tmp = append(tmp, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// return chronological order (oldest first) for timeline rendering
	for i, j := 0, len(tmp)-1; i < j; i, j = i+1, j-1 {
		tmp[i], tmp[j] = tmp[j], tmp[i]
	}
	return tmp, nil
}

// ---- notifications ----

func (s *Store) AddNotification(typ, title, body string, ticketID int64) (*Notification, error) {
	now := Now()
	res, err := s.db.Exec(`INSERT INTO notifications(type, title, body, ticket_id, created_at) VALUES(?,?,?,?,?)`, typ, title, body, ticketID, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &Notification{ID: id, Type: typ, Title: title, Body: body, TicketID: ticketID, CreatedAt: now}, nil
}

func (s *Store) ListNotifications(unreadOnly bool, limit int) ([]Notification, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := `SELECT id, type, title, body, ticket_id, COALESCE(read_at,''), created_at FROM notifications`
	if unreadOnly {
		q += ` WHERE read_at IS NULL`
	}
	q += ` ORDER BY id DESC LIMIT ?`
	rows, err := s.db.Query(q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Notification{}
	for rows.Next() {
		var n Notification
		if err := rows.Scan(&n.ID, &n.Type, &n.Title, &n.Body, &n.TicketID, &n.ReadAt, &n.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) UnreadNotificationCount() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM notifications WHERE read_at IS NULL`).Scan(&n)
	return n, err
}

func (s *Store) MarkNotificationRead(id int64) error {
	_, err := s.db.Exec(`UPDATE notifications SET read_at=? WHERE id=? AND read_at IS NULL`, Now(), id)
	return err
}

func (s *Store) MarkAllNotificationsRead() error {
	_, err := s.db.Exec(`UPDATE notifications SET read_at=? WHERE read_at IS NULL`, Now())
	return err
}

// ---- sync runs ----

func (s *Store) CreateSyncRun(trigger string) (*SyncRun, error) {
	now := Now()
	res, err := s.db.Exec(`INSERT INTO sync_runs(trigger, started_at, status) VALUES(?,?,?)`, trigger, now, "running")
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &SyncRun{ID: id, Trigger: trigger, StartedAt: now, Status: "running"}, nil
}

func (s *Store) FinishSyncRun(id int64, status string, added, updated int, errs, detail string) error {
	if detail == "" {
		detail = "{}"
	}
	_, err := s.db.Exec(`UPDATE sync_runs SET finished_at=?, status=?, added=?, updated=?, errors=?, detail=? WHERE id=?`,
		Now(), status, added, updated, errs, detail, id)
	return err
}

func (s *Store) ListSyncRuns(limit int) ([]SyncRun, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.Query(`SELECT id, trigger, started_at, COALESCE(finished_at,''), status, added, updated, errors, detail FROM sync_runs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SyncRun{}
	for rows.Next() {
		var r SyncRun
		if err := rows.Scan(&r.ID, &r.Trigger, &r.StartedAt, &r.FinishedAt, &r.Status, &r.Added, &r.Updated, &r.Errors, &r.Detail); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) LatestSyncRun() (*SyncRun, error) {
	var r SyncRun
	err := s.db.QueryRow(`SELECT id, trigger, started_at, COALESCE(finished_at,''), status, added, updated, errors, detail FROM sync_runs ORDER BY id DESC LIMIT 1`).
		Scan(&r.ID, &r.Trigger, &r.StartedAt, &r.FinishedAt, &r.Status, &r.Added, &r.Updated, &r.Errors, &r.Detail)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}
