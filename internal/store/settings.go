package store

import (
	"database/sql"
	"time"
)

// GetSetting returns the raw JSON value for key.
func (s *Store) GetSetting(key string) (string, bool, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	return v, err == nil, err
}

// GetAllSettings returns all raw setting values.
func (s *Store) GetAllSettings() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// SaveSettings writes changed setting values and matching audit rows atomically.
func (s *Store) SaveSettings(changes map[string]SettingChange, actor, action string) error {
	if len(changes) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := Now()
	for k, c := range changes {
		if _, err := tx.Exec(`INSERT INTO settings(key, value, updated_at) VALUES(?,?,?)
			ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`, k, c.New, now); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO settings_audit(key, old_value, new_value, action, actor, created_at) VALUES(?,?,?,?,?,?)`,
			k, c.Old, c.New, action, actor, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type SettingChange struct {
	Old string
	New string
}

// ListSettingsAudit lists setting changes newest first.
func (s *Store) ListSettingsAudit(limit int) ([]SettingsAudit, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.Query(`SELECT id, key, COALESCE(old_value,''), new_value, action, actor, created_at FROM settings_audit ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SettingsAudit{}
	for rows.Next() {
		var a SettingsAudit
		if err := rows.Scan(&a.ID, &a.Key, &a.OldValue, &a.NewValue, &a.Action, &a.Actor, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) AddAudit(actor, action, target, detail, ip string) error {
	_, err := s.db.Exec(`INSERT INTO audit_log(actor, action, target, detail, ip, created_at) VALUES(?,?,?,?,?,?)`,
		actor, action, target, detail, ip, Now())
	return err
}

func (s *Store) ListAudit(limit int) ([]AuditLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.Query(`SELECT id, actor, action, target, detail, ip, created_at FROM audit_log ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditLog{}
	for rows.Next() {
		var a AuditLog
		if err := rows.Scan(&a.ID, &a.Actor, &a.Action, &a.Target, &a.Detail, &a.IP, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Login sessions

func (s *Store) CreateLoginSession(id, username, expiresAt, ip, ua string) error {
	now := Now()
	_, err := s.db.Exec(`INSERT INTO sessions(id, username, created_at, expires_at, ip, user_agent) VALUES(?,?,?,?,?,?)`,
		id, username, now, expiresAt, ip, ua)
	return err
}

func (s *Store) GetLoginSession(id string) (*LoginSession, error) {
	var ls LoginSession
	var revoked sql.NullString
	err := s.db.QueryRow(`SELECT id, username, created_at, expires_at, revoked_at, COALESCE(last_seen_at,''), ip, user_agent FROM sessions WHERE id=?`, id).
		Scan(&ls.ID, &ls.Username, &ls.CreatedAt, &ls.ExpiresAt, &revoked, &ls.LastSeenAt, &ls.IP, &ls.UserAgent)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ls.RevokedAt = nullStr(revoked)
	return &ls, nil
}

func (s *Store) TouchLoginSession(id string) error {
	_, err := s.db.Exec(`UPDATE sessions SET last_seen_at=? WHERE id=?`, Now(), id)
	return err
}

func (s *Store) RevokeLoginSession(id string) error {
	_, err := s.db.Exec(`UPDATE sessions SET revoked_at=? WHERE id=? AND revoked_at IS NULL`, Now(), id)
	return err
}

func (s *Store) CleanupExpiredSessions() error {
	cutoff := time.Now().UTC().Add(-24 * time.Hour).Format(TimeLayout)
	_, err := s.db.Exec(`DELETE FROM sessions WHERE expires_at < ? OR (revoked_at IS NOT NULL AND revoked_at < ?)`, cutoff, cutoff)
	return err
}
