package store

import (
	"database/sql"
	"strings"
)

const ticketCols = `id, zentao_bug_id, title, priority, severity, status, clarity, zentao_status, zentao_gone, zentao_flag,
assigned_to, opened_by, opened_date, deadline, source_url, description_md, raw_snapshot, content_hash, COALESCE(last_synced_at,''),
COALESCE(queued_at,''), plan_approved_id, analyst_session_id, worker_session_id, slug, branch, worktree, db_name, slot, preview_url, ports,
last_failure_stage, last_error, merge_state, cleanup_status, cleanup_error, COALESCE(cleanup_at,''), COALESCE(merged_at,''),
accepted_by, COALESCE(accepted_at,''), project_id, COALESCE(closed_at,''), closed_by, closed_note, failed_from_status, created_at, updated_at`

func scanTicket(sc interface{ Scan(...any) error }) (*Ticket, error) {
	t := &Ticket{}
	var gone int
	err := sc.Scan(&t.ID, &t.ZentaoBugID, &t.Title, &t.Priority, &t.Severity, &t.Status, &t.Clarity, &t.ZentaoStatus, &gone, &t.ZentaoFlag,
		&t.AssignedTo, &t.OpenedBy, &t.OpenedDate, &t.Deadline, &t.SourceURL, &t.DescriptionMD, &t.RawSnapshot, &t.ContentHash, &t.LastSyncedAt,
		&t.QueuedAt, &t.PlanApprovedID, &t.AnalystSessionID, &t.WorkerSessionID, &t.Slug, &t.Branch, &t.Worktree, &t.DBName, &t.Slot, &t.PreviewURL, &t.PortsJSON,
		&t.LastFailureStage, &t.LastError, &t.MergeStateJSON, &t.CleanupStatus, &t.CleanupError, &t.CleanupAt, &t.MergedAt,
		&t.AcceptedBy, &t.AcceptedAt, &t.ProjectID, &t.ClosedAt, &t.ClosedBy, &t.ClosedNote, &t.FailedFromStatus, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	t.ZentaoGone = gone != 0
	return t, nil
}

func (s *Store) GetTicket(id int64) (*Ticket, error) {
	t, err := scanTicket(s.db.QueryRow(`SELECT `+ticketCols+` FROM tickets WHERE id=?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return t, err
}

func (s *Store) GetTicketByBugID(bugID int) (*Ticket, error) {
	t, err := scanTicket(s.db.QueryRow(`SELECT `+ticketCols+` FROM tickets WHERE zentao_bug_id=?`, bugID))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return t, err
}

func (s *Store) InsertTicket(t *Ticket) (int64, error) {
	now := Now()
	if t.CreatedAt == "" {
		t.CreatedAt = now
	}
	t.UpdatedAt = now
	if t.PortsJSON == "" {
		t.PortsJSON = "[]"
	}
	if t.MergeStateJSON == "" {
		t.MergeStateJSON = "{}"
	}
	if t.ProjectID == 0 {
		t.ProjectID = 1
	}
	res, err := s.db.Exec(`INSERT INTO tickets(zentao_bug_id, title, priority, severity, status, clarity, zentao_status, zentao_gone, zentao_flag,
assigned_to, opened_by, opened_date, deadline, source_url, description_md, raw_snapshot, content_hash, last_synced_at,
queued_at, plan_approved_id, analyst_session_id, worker_session_id, slug, branch, worktree, db_name, slot, preview_url, ports,
last_failure_stage, last_error, merge_state, cleanup_status, cleanup_error, cleanup_at, merged_at, accepted_by, accepted_at,
project_id, closed_at, closed_by, closed_note, failed_from_status, created_at, updated_at)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		t.ZentaoBugID, t.Title, t.Priority, t.Severity, t.Status, t.Clarity, t.ZentaoStatus, boolInt(t.ZentaoGone), t.ZentaoFlag,
		t.AssignedTo, t.OpenedBy, t.OpenedDate, t.Deadline, t.SourceURL, t.DescriptionMD, t.RawSnapshot, t.ContentHash, nullable(t.LastSyncedAt),
		nullable(t.QueuedAt), t.PlanApprovedID, t.AnalystSessionID, t.WorkerSessionID, t.Slug, t.Branch, t.Worktree, t.DBName, t.Slot, t.PreviewURL, t.PortsJSON,
		t.LastFailureStage, t.LastError, t.MergeStateJSON, t.CleanupStatus, t.CleanupError, nullable(t.CleanupAt), nullable(t.MergedAt),
		t.AcceptedBy, nullable(t.AcceptedAt), t.ProjectID, nullable(t.ClosedAt), t.ClosedBy, t.ClosedNote, t.FailedFromStatus, t.CreatedAt, t.UpdatedAt)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	t.ID = id
	return id, nil
}

// UpdateTicket persists all mutable ticket columns.
func (s *Store) UpdateTicket(t *Ticket) error {
	t.UpdatedAt = Now()
	if t.PortsJSON == "" {
		t.PortsJSON = "[]"
	}
	if t.MergeStateJSON == "" {
		t.MergeStateJSON = "{}"
	}
	if t.ProjectID == 0 {
		t.ProjectID = 1
	}
	_, err := s.db.Exec(`UPDATE tickets SET title=?, priority=?, severity=?, status=?, clarity=?, zentao_status=?, zentao_gone=?, zentao_flag=?,
assigned_to=?, opened_by=?, opened_date=?, deadline=?, source_url=?, description_md=?, raw_snapshot=?, content_hash=?, last_synced_at=?,
queued_at=?, plan_approved_id=?, analyst_session_id=?, worker_session_id=?, slug=?, branch=?, worktree=?, db_name=?, slot=?, preview_url=?, ports=?,
last_failure_stage=?, last_error=?, merge_state=?, cleanup_status=?, cleanup_error=?, cleanup_at=?, merged_at=?, accepted_by=?, accepted_at=?,
project_id=?, closed_at=?, closed_by=?, closed_note=?, failed_from_status=?, updated_at=?
WHERE id=?`,
		t.Title, t.Priority, t.Severity, t.Status, t.Clarity, t.ZentaoStatus, boolInt(t.ZentaoGone), t.ZentaoFlag,
		t.AssignedTo, t.OpenedBy, t.OpenedDate, t.Deadline, t.SourceURL, t.DescriptionMD, t.RawSnapshot, t.ContentHash, nullable(t.LastSyncedAt),
		nullable(t.QueuedAt), t.PlanApprovedID, t.AnalystSessionID, t.WorkerSessionID, t.Slug, t.Branch, t.Worktree, t.DBName, t.Slot, t.PreviewURL, t.PortsJSON,
		t.LastFailureStage, t.LastError, t.MergeStateJSON, t.CleanupStatus, t.CleanupError, nullable(t.CleanupAt), nullable(t.MergedAt),
		t.AcceptedBy, nullable(t.AcceptedAt), t.ProjectID, nullable(t.ClosedAt), t.ClosedBy, t.ClosedNote, t.FailedFromStatus, t.UpdatedAt, t.ID)
	return err
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// UpdateTicketCleanup updates only cleanup fields (safe after terminal states).
func (s *Store) UpdateTicketCleanup(ticketID int64, status, errMsg, at string) error {
	_, err := s.db.Exec(`UPDATE tickets SET cleanup_status=?, cleanup_error=?, cleanup_at=?, updated_at=? WHERE id=?`, status, errMsg, nullable(at), Now(), ticketID)
	return err
}

// UpdateTicketLease updates workspace lease fields on a ticket.
func (s *Store) UpdateTicketLease(ticketID int64, slug, branch, worktree, dbName string, slot int, previewURL, portsJSON, workerSessionID string) error {
	if portsJSON == "" {
		portsJSON = "[]"
	}
	_, err := s.db.Exec(`UPDATE tickets SET slug=?, branch=?, worktree=?, db_name=?, slot=?, preview_url=?, ports=?, worker_session_id=?, updated_at=? WHERE id=?`,
		slug, branch, worktree, dbName, slot, previewURL, portsJSON, workerSessionID, Now(), ticketID)
	return err
}

// UpdateTicketPreview updates preview URL and ports on a ticket.
func (s *Store) UpdateTicketPreview(ticketID int64, previewURL, portsJSON string) error {
	if portsJSON == "" {
		portsJSON = "[]"
	}
	_, err := s.db.Exec(`UPDATE tickets SET preview_url=?, ports=?, updated_at=? WHERE id=?`, previewURL, portsJSON, Now(), ticketID)
	return err
}

// UpdateTicketMergeState persists merge progress JSON.
func (s *Store) UpdateTicketMergeState(ticketID int64, mergeStateJSON string) error {
	if mergeStateJSON == "" {
		mergeStateJSON = "{}"
	}
	_, err := s.db.Exec(`UPDATE tickets SET merge_state=?, updated_at=? WHERE id=?`, mergeStateJSON, Now(), ticketID)
	return err
}

// UpdateTicketFailure updates failure metadata only.
func (s *Store) UpdateTicketFailure(ticketID int64, stage, errMsg string) error {
	_, err := s.db.Exec(`UPDATE tickets SET last_failure_stage=?, last_error=?, updated_at=? WHERE id=?`, stage, errMsg, Now(), ticketID)
	return err
}

// UpdateTicketSessionID stores a role session id on the ticket.
func (s *Store) UpdateTicketSessionID(ticketID int64, role, sessionID string) error {
	col := "analyst_session_id"
	if role == "worker" {
		col = "worker_session_id"
	}
	_, err := s.db.Exec(`UPDATE tickets SET `+col+`=?, updated_at=? WHERE id=?`, sessionID, Now(), ticketID)
	return err
}

// SlugInUse checks active slot leases for a slug.
func (s *Store) SlugInUse(slug string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM slots WHERE slug=? AND status IN ('leased','cleaning')`, slug).Scan(&n)
	if err != nil {
		return false, err
	}
	if n > 0 {
		return true, nil
	}
	err = s.db.QueryRow(`SELECT COUNT(*) FROM tickets WHERE slug=? AND status NOT IN ('merged','cancelled') AND slot<>0`).Scan(&n)
	return n > 0, err
}

type TicketFilter struct {
	Status           string
	Search           string
	Priority         int
	Severity         int
	Clarity          string
	Assignee         string
	Sort             string
	Page             int
	PageSize         int
	ProjectID        int64
	IncludeClosed    bool
	IncludeCancelled bool
	History          bool
}

type TicketListResult struct {
	Items        []*Ticket      `json:"items"`
	Total        int            `json:"total"`
	Page         int            `json:"page"`
	PageSize     int            `json:"page_size"`
	Counts       map[string]int `json:"counts"`
	ColumnCounts map[string]int `json:"column_counts"`
	TotalAll     int            `json:"total_all"`
}

func (s *Store) ListTickets(f TicketFilter) (*TicketListResult, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 || f.PageSize > 200 {
		f.PageSize = 50
	}
	where := []string{"1=1"}
	args := []any{}
	if f.ProjectID > 0 {
		where = append(where, "project_id=?")
		args = append(args, f.ProjectID)
	}
	if !f.History {
		if !f.IncludeClosed {
			where = append(where, "COALESCE(closed_at,'')=''")
		}
		if !f.IncludeCancelled {
			where = append(where, "status<>'cancelled'")
		}
	}
	if f.Status != "" && f.Status != "all" {
		statuses := make([]string, 0, 4)
		for _, st := range strings.Split(f.Status, ",") {
			st = strings.TrimSpace(st)
			if st != "" {
				statuses = append(statuses, st)
			}
		}
		if len(statuses) == 1 {
			where = append(where, "status=?")
			args = append(args, statuses[0])
		} else if len(statuses) > 1 {
			ph := make([]string, len(statuses))
			for i, st := range statuses {
				ph[i] = "?"
				args = append(args, st)
			}
			where = append(where, "status IN ("+strings.Join(ph, ",")+")")
		}
	}
	if f.Search != "" {
		where = append(where, "(title LIKE ? OR CAST(zentao_bug_id AS TEXT) LIKE ? OR slug LIKE ? OR description_md LIKE ?)")
		q := "%" + f.Search + "%"
		args = append(args, q, q, q, q)
	}
	if f.Priority > 0 {
		where = append(where, "priority=?")
		args = append(args, f.Priority)
	}
	if f.Severity > 0 {
		where = append(where, "severity=?")
		args = append(args, f.Severity)
	}
	if f.Clarity != "" && f.Clarity != "all" {
		where = append(where, "clarity=?")
		args = append(args, f.Clarity)
	}
	if f.Assignee != "" {
		where = append(where, "assigned_to=?")
		args = append(args, f.Assignee)
	}
	cond := strings.Join(where, " AND ")
	order := "updated_at DESC, id DESC"
	switch f.Sort {
	case "created_asc":
		order = "created_at ASC, id ASC"
	case "created_desc":
		order = "created_at DESC, id DESC"
	case "priority":
		order = "priority ASC, severity ASC, updated_at DESC"
	case "bug_asc":
		order = "zentao_bug_id ASC"
	case "bug_desc":
		order = "zentao_bug_id DESC"
	case "updated_asc":
		order = "updated_at ASC, id ASC"
	}
	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM tickets WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, err
	}
	offset := (f.Page - 1) * f.PageSize
	q := `SELECT ` + ticketCols + ` FROM tickets WHERE ` + cond + ` ORDER BY ` + order + ` LIMIT ? OFFSET ?`
	qargs := append(append([]any{}, args...), f.PageSize, offset)
	rows, err := s.db.Query(q, qargs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []*Ticket{}
	for rows.Next() {
		t, err := scanTicket(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// status counts use the non-status filters so sidebar badges remain meaningful.
	countWhere := []string{"1=1"}
	countArgs := []any{}
	if f.ProjectID > 0 {
		countWhere = append(countWhere, "project_id=?")
		countArgs = append(countArgs, f.ProjectID)
	}
	if !f.History {
		if !f.IncludeClosed {
			countWhere = append(countWhere, "COALESCE(closed_at,'')=''")
		}
		if !f.IncludeCancelled {
			countWhere = append(countWhere, "status<>'cancelled'")
		}
	}
	if f.Search != "" {
		countWhere = append(countWhere, "(title LIKE ? OR CAST(zentao_bug_id AS TEXT) LIKE ? OR slug LIKE ? OR description_md LIKE ?)")
		qy := "%" + f.Search + "%"
		countArgs = append(countArgs, qy, qy, qy, qy)
	}
	if f.Priority > 0 {
		countWhere = append(countWhere, "priority=?")
		countArgs = append(countArgs, f.Priority)
	}
	if f.Severity > 0 {
		countWhere = append(countWhere, "severity=?")
		countArgs = append(countArgs, f.Severity)
	}
	if f.Clarity != "" && f.Clarity != "all" {
		countWhere = append(countWhere, "clarity=?")
		countArgs = append(countArgs, f.Clarity)
	}
	if f.Assignee != "" {
		countWhere = append(countWhere, "assigned_to=?")
		countArgs = append(countArgs, f.Assignee)
	}
	counts := map[string]int{}
	crows, err := s.db.Query(`SELECT status, COUNT(*) FROM tickets WHERE `+strings.Join(countWhere, " AND ")+` GROUP BY status`, countArgs...)
	if err != nil {
		return nil, err
	}
	for crows.Next() {
		var st string
		var n int
		if err := crows.Scan(&st, &n); err != nil {
			crows.Close()
			return nil, err
		}
		counts[st] = n
	}
	crows.Close()
	columnCounts := map[string]int{}
	colExpr := `CASE
		WHEN status='failed' THEN CASE
			WHEN failed_from_status IN ('pending_triage','needs_clarification','plan_review') THEN 'pending'
			WHEN failed_from_status='queued' THEN 'queued'
			WHEN failed_from_status IN ('awaiting_acceptance','merging') THEN 'acceptance'
			WHEN failed_from_status='merged' THEN 'completed'
			WHEN last_failure_stage='merge' THEN 'acceptance'
			WHEN last_failure_stage IN ('worktree','profile','scheduler') THEN 'queued'
			ELSE 'executing' END
		WHEN status IN ('pending_triage','needs_clarification','plan_review') THEN 'pending'
		WHEN status='queued' THEN 'queued'
		WHEN status IN ('running','needs_input') THEN 'executing'
		WHEN status IN ('awaiting_acceptance','merging') THEN 'acceptance'
		WHEN status='merged' THEN 'completed'
		ELSE 'other' END`
	ccrows, err := s.db.Query(`SELECT `+colExpr+` AS col, COUNT(*) FROM tickets WHERE `+strings.Join(countWhere, " AND ")+` GROUP BY col`, countArgs...)
	if err == nil {
		for ccrows.Next() {
			var col string
			var n int
			if ccrows.Scan(&col, &n) == nil {
				columnCounts[col] = n
			}
		}
		ccrows.Close()
	}
	var totalAll int
	if f.History {
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM tickets`).Scan(&totalAll)
	} else {
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM tickets WHERE COALESCE(closed_at,'')='' AND status<>'cancelled'`).Scan(&totalAll)
	}
	return &TicketListResult{Items: items, Total: total, Page: f.Page, PageSize: f.PageSize, Counts: counts, ColumnCounts: columnCounts, TotalAll: totalAll}, nil
}

// QueuedTickets returns queued tickets in FIFO order.
func (s *Store) QueuedTickets() ([]*Ticket, error) {
	rows, err := s.db.Query(`SELECT ` + ticketCols + ` FROM tickets WHERE status='queued' ORDER BY queued_at ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Ticket{}
	for rows.Next() {
		t, err := scanTicket(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TicketsByStatus lists tickets in a given status.
func (s *Store) TicketsByStatus(status string) ([]*Ticket, error) {
	rows, err := s.db.Query(`SELECT `+ticketCols+` FROM tickets WHERE status=? ORDER BY updated_at DESC`, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Ticket{}
	for rows.Next() {
		t, err := scanTicket(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) CountTicketsByStatus() (map[string]int, int, error) {
	rows, err := s.db.Query(`SELECT status, COUNT(*) FROM tickets GROUP BY status`)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	counts := map[string]int{}
	total := 0
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, 0, err
		}
		counts[st] = n
		total += n
	}
	return counts, total, rows.Err()
}

// DeleteTicket removes a local ticket row and its dependent rows (messages,
// plans, runs, attachments, events, notifications) in one transaction.
// Files on disk are cleaned up by the API layer after this succeeds.
func (s *Store) DeleteTicket(ticketID int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM notifications WHERE ticket_id=?`, ticketID); err != nil {
		return err
	}
	res, err := tx.Exec(`DELETE FROM tickets WHERE id=?`, ticketID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// closableTicketCondition selects tickets allowed to be soft-closed: pending
// start or completed, not already closed, no unfinished cleanup, no active
// runs, and no slot/preview lease bound to the ticket.
const closableTicketCondition = `COALESCE(closed_at,'')='' AND zentao_gone=1
AND status IN ('pending_triage','needs_clarification','plan_review','merged')
AND (cleanup_status='' OR cleanup_status='cleaned')
AND NOT EXISTS (SELECT 1 FROM slots WHERE slots.ticket_id=tickets.id AND slots.status IN ('leased','cleaning'))
AND NOT EXISTS (SELECT 1 FROM preview_slots WHERE preview_slots.ticket_id=tickets.id AND preview_slots.status IN ('leased','starting','cleaning'))
AND NOT EXISTS (SELECT 1 FROM runs WHERE runs.ticket_id=tickets.id AND runs.status IN ('queued','starting','running'))`

// ListClosableTickets returns all tickets currently eligible for bulk close.
func (s *Store) ListClosableTickets() ([]*Ticket, error) {
	rows, err := s.db.Query(`SELECT ` + ticketCols + ` FROM tickets WHERE ` + closableTicketCondition + ` ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Ticket{}
	for rows.Next() {
		t, err := scanTicket(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CountClosableTickets returns the number of tickets eligible for bulk close.
func (s *Store) CountClosableTickets() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM tickets WHERE ` + closableTicketCondition).Scan(&n)
	return n, err
}
