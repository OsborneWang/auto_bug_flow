package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

const profileCols = `id, name, role, runtime, executable, model, thinking, tools, system_prompt, append_prompt, extra_args, enabled, is_default, current_version, created_at, updated_at`

func scanProfile(sc interface{ Scan(...any) error }) (*Profile, error) {
	p := &Profile{}
	var extra string
	var enabled, isDefault int
	err := sc.Scan(&p.ID, &p.Name, &p.Role, &p.Runtime, &p.Executable, &p.Model, &p.Thinking, &p.Tools,
		&p.SystemPrompt, &p.AppendPrompt, &extra, &enabled, &isDefault, &p.CurrentVersion, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	p.ExtraArgs = []string{}
	_ = json.Unmarshal([]byte(extra), &p.ExtraArgs)
	if p.ExtraArgs == nil {
		p.ExtraArgs = []string{}
	}
	p.Enabled = enabled != 0
	p.IsDefault = isDefault != 0
	return p, nil
}

func (p *Profile) SnapshotJSON() string {
	return jsonString(p)
}

func (s *Store) ListProfiles() ([]*Profile, error) {
	rows, err := s.db.Query(`SELECT ` + profileCols + ` FROM agent_profiles ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Profile{}
	for rows.Next() {
		p, err := scanProfile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) GetProfile(id int64) (*Profile, error) {
	p, err := scanProfile(s.db.QueryRow(`SELECT `+profileCols+` FROM agent_profiles WHERE id=?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return p, err
}

func (s *Store) GetDefaultProfile(role string) (*Profile, error) {
	p, err := scanProfile(s.db.QueryRow(`SELECT `+profileCols+` FROM agent_profiles WHERE role=? AND is_default=1 AND enabled=1 ORDER BY id LIMIT 1`, role))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return p, err
}

func (s *Store) ProfileNameExists(name string, exceptID int64) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM agent_profiles WHERE name=? AND id<>?`, name, exceptID).Scan(&n)
	return n > 0, err
}

// CreateProfile inserts a profile and its initial version snapshot.
func (s *Store) CreateProfile(p *Profile, actor string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := Now()
	extra, _ := json.Marshal(nonNilStrings(p.ExtraArgs))
	res, err := tx.Exec(`INSERT INTO agent_profiles(name, role, runtime, executable, model, thinking, tools, system_prompt, append_prompt, extra_args, enabled, is_default, current_version, created_at, updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		p.Name, p.Role, p.Runtime, p.Executable, p.Model, p.Thinking, p.Tools, p.SystemPrompt, p.AppendPrompt, string(extra),
		boolInt(p.Enabled), boolInt(p.IsDefault), 1, now, now)
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	p.ID = id
	p.CurrentVersion = 1
	p.CreatedAt = now
	p.UpdatedAt = now
	if p.IsDefault {
		if _, err := tx.Exec(`UPDATE agent_profiles SET is_default=0 WHERE role=? AND id<>?`, p.Role, id); err != nil {
			return err
		}
	}
	if err := insertProfileVersion(tx, p, 1, actor, now); err != nil {
		return err
	}
	return tx.Commit()
}

// UpdateProfile updates a profile, bumps its version, and records a snapshot.
func (s *Store) UpdateProfile(p *Profile, actor string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := Now()
	var cur int
	if err := tx.QueryRow(`SELECT current_version FROM agent_profiles WHERE id=?`, p.ID).Scan(&cur); err != nil {
		return err
	}
	next := cur + 1
	extra, _ := json.Marshal(nonNilStrings(p.ExtraArgs))
	_, err = tx.Exec(`UPDATE agent_profiles SET name=?, role=?, runtime=?, executable=?, model=?, thinking=?, tools=?, system_prompt=?, append_prompt=?, extra_args=?, enabled=?, is_default=?, current_version=?, updated_at=? WHERE id=?`,
		p.Name, p.Role, p.Runtime, p.Executable, p.Model, p.Thinking, p.Tools, p.SystemPrompt, p.AppendPrompt, string(extra),
		boolInt(p.Enabled), boolInt(p.IsDefault), next, now, p.ID)
	if err != nil {
		return err
	}
	p.CurrentVersion = next
	p.UpdatedAt = now
	if p.IsDefault {
		if _, err := tx.Exec(`UPDATE agent_profiles SET is_default=0 WHERE role=? AND id<>?`, p.Role, p.ID); err != nil {
			return err
		}
	}
	if err := insertProfileVersion(tx, p, next, actor, now); err != nil {
		return err
	}
	return tx.Commit()
}

func insertProfileVersion(tx *sql.Tx, p *Profile, version int, actor, now string) error {
	snap := p.SnapshotJSON()
	_, err := tx.Exec(`INSERT INTO profile_versions(profile_id, version, snapshot, created_by, created_at) VALUES(?,?,?,?,?)`,
		p.ID, version, snap, actor, now)
	return err
}

func (s *Store) SetDefaultProfile(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var role string
	if err := tx.QueryRow(`SELECT role FROM agent_profiles WHERE id=?`, id).Scan(&role); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE agent_profiles SET is_default=0 WHERE role=?`, role); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE agent_profiles SET is_default=1, updated_at=? WHERE id=?`, Now(), id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SetProfileEnabled(id int64, enabled bool) error {
	_, err := s.db.Exec(`UPDATE agent_profiles SET enabled=?, updated_at=? WHERE id=?`, boolInt(enabled), Now(), id)
	return err
}

func (s *Store) CountProfileRuns(id int64) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM runs WHERE profile_id=?`, id).Scan(&n)
	return n, err
}

func (s *Store) DeleteProfile(id int64) error {
	res, err := s.db.Exec(`DELETE FROM agent_profiles WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) ListProfileVersions(profileID int64) ([]ProfileVersion, error) {
	rows, err := s.db.Query(`SELECT id, profile_id, version, snapshot, created_by, created_at FROM profile_versions WHERE profile_id=? ORDER BY version DESC`, profileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProfileVersion{}
	for rows.Next() {
		var v ProfileVersion
		if err := rows.Scan(&v.ID, &v.ProfileID, &v.Version, &v.Snapshot, &v.CreatedBy, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

// ErrNotFound is returned by helpers when a row does not exist.
var ErrNotFound = errors.New("not found")

func wrapNotFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return fmt.Errorf("store: %w", err)
}
