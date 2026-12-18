package store

import "database/sql"

const slotCols = `slot, kind, preview_port, backend_port, enabled, status, ticket_id, run_id, slug, worktree, branch, preview_url, db_name, pid, COALESCE(heartbeat_at,''), error, updated_at, created_at`

func scanSlot(sc interface{ Scan(...any) error }) (*Slot, error) {
	sl := &Slot{}
	var enabled int
	err := sc.Scan(&sl.Slot, &sl.Kind, &sl.PreviewPort, &sl.BackendPort, &enabled, &sl.Status, &sl.TicketID, &sl.RunID, &sl.Slug, &sl.Worktree, &sl.Branch, &sl.PreviewURL, &sl.DBName, &sl.PID, &sl.HeartbeatAt, &sl.Error, &sl.UpdatedAt, &sl.CreatedAt)
	if err != nil {
		return nil, err
	}
	sl.Enabled = enabled != 0
	return sl, nil
}

type SlotSeed struct {
	Slot        int
	PreviewPort int
	BackendPort int
	Enabled     bool
}

// SyncSlots creates missing slots and updates port/enabled for existing free slots.
func (s *Store) SyncSlots(defs []SlotSeed) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := Now()
	want := map[int]bool{}
	for _, d := range defs {
		want[d.Slot] = true
		var cur string
		err := tx.QueryRow(`SELECT status FROM slots WHERE slot=?`, d.Slot).Scan(&cur)
		if err == sql.ErrNoRows {
			if _, err := tx.Exec(`INSERT INTO slots(slot, preview_port, backend_port, enabled, status, updated_at, created_at) VALUES(?,?,?,?,?,?,?)`,
				d.Slot, d.PreviewPort, d.BackendPort, boolInt(d.Enabled), "free", now, now); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if cur == "free" {
			if _, err := tx.Exec(`UPDATE slots SET preview_port=?, backend_port=?, enabled=?, updated_at=? WHERE slot=?`, d.PreviewPort, d.BackendPort, boolInt(d.Enabled), now, d.Slot); err != nil {
				return err
			}
		} else {
			// Never touch ports of an active lease; only update enabled flag.
			if _, err := tx.Exec(`UPDATE slots SET enabled=?, updated_at=? WHERE slot=?`, boolInt(d.Enabled), now, d.Slot); err != nil {
				return err
			}
		}
	}
	// Remove free slots that are no longer defined.
	rows, err := tx.Query(`SELECT slot FROM slots`)
	if err != nil {
		return err
	}
	var existing []int
	for rows.Next() {
		var n int
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return err
		}
		existing = append(existing, n)
	}
	rows.Close()
	for _, n := range existing {
		if want[n] {
			continue
		}
		if _, err := tx.Exec(`DELETE FROM slots WHERE slot=? AND status='free'`, n); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ListSlots() ([]*Slot, error) {
	rows, err := s.db.Query(`SELECT ` + slotCols + ` FROM slots ORDER BY slot ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Slot{}
	for rows.Next() {
		sl, err := scanSlot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sl)
	}
	return out, rows.Err()
}

func (s *Store) GetSlot(slot int) (*Slot, error) {
	sl, err := scanSlot(s.db.QueryRow(`SELECT `+slotCols+` FROM slots WHERE slot=?`, slot))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return sl, err
}

func (s *Store) GetSlotByTicket(ticketID int64) (*Slot, error) {
	sl, err := scanSlot(s.db.QueryRow(`SELECT `+slotCols+` FROM slots WHERE ticket_id=? AND status='leased' ORDER BY slot LIMIT 1`, ticketID))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return sl, err
}

// ClaimSlot atomically claims a specific free enabled slot.
func (s *Store) ClaimSlot(slot int, ticketID int64, slug, worktree, branch, previewURL, dbName string) (*Slot, error) {
	now := Now()
	res, err := s.db.Exec(`UPDATE slots SET status='leased', ticket_id=?, slug=?, worktree=?, branch=?, preview_url=?, db_name=?, error='', updated_at=?, heartbeat_at=? WHERE slot=? AND status='free' AND enabled=1`,
		ticketID, slug, worktree, branch, previewURL, dbName, now, now, slot)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, nil
	}
	return s.GetSlot(slot)
}

func (s *Store) UpdateSlot(sl *Slot) error {
	sl.UpdatedAt = Now()
	_, err := s.db.Exec(`UPDATE slots SET preview_port=?, backend_port=?, enabled=?, status=?, ticket_id=?, run_id=?, slug=?, worktree=?, branch=?, preview_url=?, db_name=?, pid=?, heartbeat_at=?, error=?, updated_at=? WHERE slot=?`,
		sl.PreviewPort, sl.BackendPort, boolInt(sl.Enabled), sl.Status, sl.TicketID, sl.RunID, sl.Slug, sl.Worktree, sl.Branch, sl.PreviewURL, sl.DBName, sl.PID, nullable(sl.HeartbeatAt), sl.Error, sl.UpdatedAt, sl.Slot)
	return err
}

func (s *Store) SetSlotStatus(slot int, status, errMsg string) error {
	_, err := s.db.Exec(`UPDATE slots SET status=?, error=?, updated_at=? WHERE slot=?`, status, errMsg, Now(), slot)
	return err
}

// ReleaseSlot resets a slot to free and clears its lease fields.
func (s *Store) ReleaseSlot(slot int) error {
	now := Now()
	_, err := s.db.Exec(`UPDATE slots SET status='free', ticket_id=0, run_id=0, slug='', worktree='', branch='', preview_url='', db_name='', pid=0, error='', heartbeat_at=NULL, updated_at=? WHERE slot=?`, now, slot)
	return err
}

func (s *Store) AddLeaseHistory(h *LeaseHistory) error {
	now := Now()
	if h.CreatedAt == "" {
		h.CreatedAt = now
	}
	res, err := s.db.Exec(`INSERT INTO lease_history(slot, ticket_id, run_id, slug, worktree, branch, preview_port, backend_port, db_name, action, detail, created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		h.Slot, h.TicketID, h.RunID, h.Slug, h.Worktree, h.Branch, h.PreviewPort, h.BackendPort, h.DBName, h.Action, h.Detail, h.CreatedAt)
	if err != nil {
		return err
	}
	h.ID, _ = res.LastInsertId()
	return nil
}

func (s *Store) ListLeaseHistory(slot int, limit int) ([]LeaseHistory, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := `SELECT id, slot, ticket_id, run_id, slug, worktree, branch, preview_port, backend_port, db_name, action, detail, created_at FROM lease_history`
	args := []any{}
	if slot > 0 {
		q += ` WHERE slot=?`
		args = append(args, slot)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LeaseHistory{}
	for rows.Next() {
		var h LeaseHistory
		if err := rows.Scan(&h.ID, &h.Slot, &h.TicketID, &h.RunID, &h.Slug, &h.Worktree, &h.Branch, &h.PreviewPort, &h.BackendPort, &h.DBName, &h.Action, &h.Detail, &h.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// TicketUsesSlot checks whether a ticket currently holds a lease.
func (s *Store) TicketUsesSlot(ticketID int64) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM slots WHERE ticket_id=? AND status IN ('leased','cleaning')`, ticketID).Scan(&n)
	return n > 0, err
}

// ListSlotsByKind lists slots filtered by kind ("exec" or "preview").
func (s *Store) ListSlotsByKind(kind string) ([]*Slot, error) {
	rows, err := s.db.Query(`SELECT `+slotCols+` FROM slots WHERE kind=? ORDER BY slot ASC`, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Slot{}
	for rows.Next() {
		sl, err := scanSlot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sl)
	}
	return out, rows.Err()
}
