package store

import "database/sql"

// PreviewSlot is a dedicated on-demand preview runtime slot.
type PreviewSlot struct {
	ID            int    `json:"id"`
	FrontendPort  int    `json:"frontend_port"`
	BackendPort   int    `json:"backend_port"`
	Enabled       bool   `json:"enabled"`
	Status        string `json:"status"`
	TicketID      int64  `json:"ticket_id"`
	ContainerName string `json:"container_name"`
	PreviewURL    string `json:"preview_url"`
	PID           int    `json:"pid"`
	Error         string `json:"error"`
	UpdatedAt     string `json:"updated_at"`
	CreatedAt     string `json:"created_at"`
}

const previewSlotCols = `id, frontend_port, backend_port, enabled, status, ticket_id, container_name, preview_url, pid, error, updated_at, created_at`

func scanPreviewSlot(sc interface{ Scan(...any) error }) (*PreviewSlot, error) {
	sl := &PreviewSlot{}
	var enabled int
	if err := sc.Scan(&sl.ID, &sl.FrontendPort, &sl.BackendPort, &enabled, &sl.Status, &sl.TicketID, &sl.ContainerName, &sl.PreviewURL, &sl.PID, &sl.Error, &sl.UpdatedAt, &sl.CreatedAt); err != nil {
		return nil, err
	}
	sl.Enabled = enabled != 0
	return sl, nil
}

type PreviewSlotSeed struct {
	ID           int
	FrontendPort int
	BackendPort  int
	Enabled      bool
}

func (s *Store) SyncPreviewSlots(defs []PreviewSlotSeed) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := Now()
	want := map[int]bool{}
	for _, d := range defs {
		want[d.ID] = true
		var cur string
		err := tx.QueryRow(`SELECT status FROM preview_slots WHERE id=?`, d.ID).Scan(&cur)
		if err == sql.ErrNoRows {
			if _, err := tx.Exec(`INSERT INTO preview_slots(id, frontend_port, backend_port, enabled, status, updated_at, created_at) VALUES(?,?,?,?,?,?,?)`,
				d.ID, d.FrontendPort, d.BackendPort, boolInt(d.Enabled), "free", now, now); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if cur == "free" {
			if _, err := tx.Exec(`UPDATE preview_slots SET frontend_port=?, backend_port=?, enabled=?, updated_at=? WHERE id=?`, d.FrontendPort, d.BackendPort, boolInt(d.Enabled), now, d.ID); err != nil {
				return err
			}
		} else if _, err := tx.Exec(`UPDATE preview_slots SET enabled=?, updated_at=? WHERE id=?`, boolInt(d.Enabled), now, d.ID); err != nil {
			return err
		}
	}
	rows, err := tx.Query(`SELECT id FROM preview_slots`)
	if err != nil {
		return err
	}
	var existing []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		existing = append(existing, id)
	}
	rows.Close()
	for _, id := range existing {
		if want[id] {
			continue
		}
		if _, err := tx.Exec(`DELETE FROM preview_slots WHERE id=? AND status='free'`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ListPreviewSlots() ([]*PreviewSlot, error) {
	rows, err := s.db.Query(`SELECT ` + previewSlotCols + ` FROM preview_slots ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*PreviewSlot{}
	for rows.Next() {
		sl, err := scanPreviewSlot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sl)
	}
	return out, rows.Err()
}

func (s *Store) GetPreviewSlot(id int) (*PreviewSlot, error) {
	sl, err := scanPreviewSlot(s.db.QueryRow(`SELECT `+previewSlotCols+` FROM preview_slots WHERE id=?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return sl, err
}

func (s *Store) GetPreviewSlotByTicket(ticketID int64) (*PreviewSlot, error) {
	sl, err := scanPreviewSlot(s.db.QueryRow(`SELECT `+previewSlotCols+` FROM preview_slots WHERE ticket_id=? AND status IN ('leased','starting') ORDER BY id LIMIT 1`, ticketID))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return sl, err
}

func (s *Store) ClaimPreviewSlot(id int, ticketID int64, containerName, previewURL string) (*PreviewSlot, error) {
	now := Now()
	res, err := s.db.Exec(`UPDATE preview_slots SET status='leased', ticket_id=?, container_name=?, preview_url=?, error='', updated_at=? WHERE id=? AND status='free' AND enabled=1`,
		ticketID, containerName, previewURL, now, id)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, nil
	}
	return s.GetPreviewSlot(id)
}

func (s *Store) UpdatePreviewSlot(sl *PreviewSlot) error {
	sl.UpdatedAt = Now()
	_, err := s.db.Exec(`UPDATE preview_slots SET frontend_port=?, backend_port=?, enabled=?, status=?, ticket_id=?, container_name=?, preview_url=?, pid=?, error=?, updated_at=? WHERE id=?`,
		sl.FrontendPort, sl.BackendPort, boolInt(sl.Enabled), sl.Status, sl.TicketID, sl.ContainerName, sl.PreviewURL, sl.PID, sl.Error, sl.UpdatedAt, sl.ID)
	return err
}

func (s *Store) ReleasePreviewSlot(id int) error {
	now := Now()
	_, err := s.db.Exec(`UPDATE preview_slots SET status='free', ticket_id=0, container_name='', preview_url='', pid=0, error='', updated_at=? WHERE id=?`, now, id)
	return err
}
