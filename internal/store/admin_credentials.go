package store

import "database/sql"

// AdminCredential is a custom password override for an administrator account.
// PasswordHash is never serialized to API responses.
type AdminCredential struct {
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
	UpdatedAt    string `json:"updated_at"`
	UpdatedBy    string `json:"updated_by"`
}

// GetAdminCredential returns the custom credential override, or nil if the
// startup-configured password should be used.
func (s *Store) GetAdminCredential(username string) (*AdminCredential, error) {
	var c AdminCredential
	err := s.db.QueryRow(`SELECT username, password_hash, updated_at, COALESCE(updated_by,'') FROM admin_credentials WHERE username=?`, username).
		Scan(&c.Username, &c.PasswordHash, &c.UpdatedAt, &c.UpdatedBy)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// SetAdminCredential stores (or replaces) a custom bcrypt password hash.
func (s *Store) SetAdminCredential(username, passwordHash, actor string) error {
	_, err := s.db.Exec(`INSERT INTO admin_credentials(username, password_hash, updated_at, updated_by) VALUES(?,?,?,?)
		ON CONFLICT(username) DO UPDATE SET password_hash=excluded.password_hash, updated_at=excluded.updated_at, updated_by=excluded.updated_by`,
		username, passwordHash, Now(), actor)
	return err
}

// DeleteAdminCredential removes the custom override so login falls back to the
// startup-configured password.
func (s *Store) DeleteAdminCredential(username string) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM admin_credentials WHERE username=?`, username)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// RevokeOtherLoginSessions revokes all active sessions for username except the
// one identified by keepID.
func (s *Store) RevokeOtherLoginSessions(username, keepID string) (int64, error) {
	var (
		res sql.Result
		err error
	)
	if keepID == "" {
		res, err = s.db.Exec(`UPDATE sessions SET revoked_at=? WHERE username=? AND revoked_at IS NULL`, Now(), username)
	} else {
		res, err = s.db.Exec(`UPDATE sessions SET revoked_at=? WHERE username=? AND revoked_at IS NULL AND id != ?`, Now(), username, keepID)
	}
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// RevokeAllLoginSessions revokes every active session for username.
func (s *Store) RevokeAllLoginSessions(username string) (int64, error) {
	return s.RevokeOtherLoginSessions(username, "")
}
