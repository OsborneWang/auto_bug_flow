package store

import (
	"database/sql"
	"strings"
)

const runCols = `id, ticket_id, role, kind, profile_id, profile_name, profile_snapshot, session_id, session_file, pid, pgid, status, exit_code, error,
verification, verification_ok, result_json, result_raw, result_parse_error, final_text, preview_url, ports, worktree, branch, slot, prompt,
events_file, log_file, orphan, COALESCE(started_at,''), COALESCE(ended_at,''), COALESCE(heartbeat_at,''), created_at, updated_at`

func scanRun(sc interface{ Scan(...any) error }) (*Run, error) {
	r := &Run{}
	var vok, orphan int
	err := sc.Scan(&r.ID, &r.TicketID, &r.Role, &r.Kind, &r.ProfileID, &r.ProfileName, &r.ProfileSnapshot, &r.SessionID, &r.SessionFile, &r.PID, &r.PGID, &r.Status, &r.ExitCode, &r.Error,
		&r.VerificationJSON, &vok, &r.ResultJSON, &r.ResultRaw, &r.ResultParseError, &r.FinalText, &r.PreviewURL, &r.PortsJSON, &r.Worktree, &r.Branch, &r.Slot, &r.Prompt,
		&r.EventsFile, &r.LogFile, &orphan, &r.StartedAt, &r.EndedAt, &r.HeartbeatAt, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return nil, err
	}
	r.VerificationOK = vok != 0
	r.Orphan = orphan != 0
	return r, nil
}

func (s *Store) CreateRun(r *Run) (int64, error) {
	now := Now()
	if r.Status == "" {
		r.Status = "queued"
	}
	if r.ProfileSnapshot == "" {
		r.ProfileSnapshot = "{}"
	}
	if r.VerificationJSON == "" {
		r.VerificationJSON = "{}"
	}
	if r.PortsJSON == "" {
		r.PortsJSON = "[]"
	}
	if r.ExitCode == 0 {
		r.ExitCode = -999
	}
	r.CreatedAt = now
	r.UpdatedAt = now
	res, err := s.db.Exec(`INSERT INTO runs(ticket_id, role, kind, profile_id, profile_name, profile_snapshot, session_id, session_file, pid, pgid, status, exit_code, error,
verification, verification_ok, result_json, result_raw, result_parse_error, final_text, preview_url, ports, worktree, branch, slot, prompt,
events_file, log_file, orphan, started_at, ended_at, heartbeat_at, created_at, updated_at)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.TicketID, r.Role, r.Kind, r.ProfileID, r.ProfileName, r.ProfileSnapshot, r.SessionID, r.SessionFile, r.PID, r.PGID, r.Status, r.ExitCode, r.Error,
		r.VerificationJSON, boolInt(r.VerificationOK), r.ResultJSON, r.ResultRaw, r.ResultParseError, r.FinalText, r.PreviewURL, r.PortsJSON, r.Worktree, r.Branch, r.Slot, r.Prompt,
		r.EventsFile, r.LogFile, boolInt(r.Orphan), nullable(r.StartedAt), nullable(r.EndedAt), nullable(r.HeartbeatAt), r.CreatedAt, r.UpdatedAt)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	r.ID = id
	return id, nil
}

func (s *Store) UpdateRun(r *Run) error {
	r.UpdatedAt = Now()
	if r.VerificationJSON == "" {
		r.VerificationJSON = "{}"
	}
	if r.PortsJSON == "" {
		r.PortsJSON = "[]"
	}
	_, err := s.db.Exec(`UPDATE runs SET status=?, exit_code=?, error=?, verification=?, verification_ok=?, result_json=?, result_raw=?, result_parse_error=?, final_text=?,
preview_url=?, ports=?, worktree=?, branch=?, slot=?, session_file=?, pid=?, pgid=?, orphan=?, started_at=?, ended_at=?, heartbeat_at=?, profile_snapshot=?, events_file=?, log_file=?, updated_at=? WHERE id=?`,
		r.Status, r.ExitCode, r.Error, r.VerificationJSON, boolInt(r.VerificationOK), r.ResultJSON, r.ResultRaw, r.ResultParseError, r.FinalText,
		r.PreviewURL, r.PortsJSON, r.Worktree, r.Branch, r.Slot, r.SessionFile, r.PID, r.PGID, boolInt(r.Orphan), nullable(r.StartedAt), nullable(r.EndedAt), nullable(r.HeartbeatAt), r.ProfileSnapshot, r.EventsFile, r.LogFile, r.UpdatedAt, r.ID)
	return err
}

func (s *Store) GetRun(id int64) (*Run, error) {
	r, err := scanRun(s.db.QueryRow(`SELECT `+runCols+` FROM runs WHERE id=?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return r, err
}

func (s *Store) ListRunsByTicket(ticketID int64, limit int) ([]*Run, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.Query(`SELECT `+runCols+` FROM runs WHERE ticket_id=? ORDER BY id DESC LIMIT ?`, ticketID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Run{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListRunsByRoleStatus lists runs for a role filtered by statuses, oldest first.
func (s *Store) ListRunsByRoleStatus(role string, statuses []string) ([]*Run, error) {
	if len(statuses) == 0 {
		return []*Run{}, nil
	}
	ph := make([]string, len(statuses))
	args := []any{role}
	for i, st := range statuses {
		ph[i] = "?"
		args = append(args, st)
	}
	q := `SELECT ` + runCols + ` FROM runs WHERE role=? AND status IN (` + strings.Join(ph, ",") + `) ORDER BY id ASC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Run{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListRunsByStatus lists runs filtered by statuses across roles, newest first.
func (s *Store) ListRunsByStatus(statuses []string) ([]*Run, error) {
	if len(statuses) == 0 {
		return []*Run{}, nil
	}
	ph := make([]string, len(statuses))
	args := make([]any, 0, len(statuses))
	for i, st := range statuses {
		ph[i] = "?"
		args = append(args, st)
	}
	q := `SELECT ` + runCols + ` FROM runs WHERE status IN (` + strings.Join(ph, ",") + `) ORDER BY id DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Run{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) CountActiveRuns(role string) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM runs WHERE role=? AND status IN ('starting','running')`, role).Scan(&n)
	return n, err
}

func (s *Store) NextQueuedRun(role string) (*Run, error) {
	r, err := scanRun(s.db.QueryRow(`SELECT `+runCols+` FROM runs WHERE role=? AND status='queued' ORDER BY id ASC LIMIT 1`, role))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return r, err
}

func (s *Store) ListOrphanRuns() ([]*Run, error) {
	rows, err := s.db.Query(`SELECT ` + runCols + ` FROM runs WHERE orphan=1 ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Run{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UpdateRunHeartbeat updates only the heartbeat timestamp.
func (s *Store) UpdateRunHeartbeat(id int64) error {
	now := Now()
	_, err := s.db.Exec(`UPDATE runs SET heartbeat_at=?, updated_at=? WHERE id=?`, now, now, id)
	return err
}

// UpdateRunOrphan toggles the orphan flag.
func (s *Store) UpdateRunOrphan(id int64, orphan bool) error {
	_, err := s.db.Exec(`UPDATE runs SET orphan=?, updated_at=? WHERE id=?`, boolInt(orphan), Now(), id)
	return err
}

// TouchSlotHeartbeat updates a slot's live heartbeat.
func (s *Store) TouchSlotHeartbeat(slot int) error {
	now := Now()
	_, err := s.db.Exec(`UPDATE slots SET heartbeat_at=?, updated_at=? WHERE slot=?`, now, now, slot)
	return err
}

func (s *Store) HasActiveRunForTicket(ticketID int64, role string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM runs WHERE ticket_id=? AND role=? AND status IN ('queued','starting','running')`, ticketID, role).Scan(&n)
	return n > 0, err
}
