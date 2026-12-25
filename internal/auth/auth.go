// Package auth implements admin authentication, bcrypt verification, server-side
// revocable sessions (HttpOnly SameSite=Lax cookie), and login rate limiting.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"bugflow/internal/config"
	"bugflow/internal/store"
)

const CookieName = "bugflow_session"

// Service manages authentication.
type Service struct {
	st  *store.Store
	cfg *config.Config

	mu       sync.Mutex
	attempts map[string]*attemptState
}

type attemptState struct {
	failures int
	first    time.Time
	last     time.Time
	blocked  time.Time
}

// New creates an auth service.
func New(st *store.Store, cfg *config.Config) *Service {
	return &Service{st: st, cfg: cfg, attempts: map[string]*attemptState{}}
}

// RateLimitError is returned when login attempts are throttled.
type RateLimitError struct {
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("登录失败次数过多，请 %d 秒后重试", int(e.RetryAfter.Seconds())+1)
}

// CredentialsError indicates invalid username or password.
var CredentialsError = errors.New("账号或密码错误")

// ErrInvalidCurrentPassword indicates the supplied current password is wrong.
var ErrInvalidCurrentPassword = errors.New("当前密码不正确")

// PasswordError is a validation error for a new password.
type PasswordError struct {
	Msg string
}

func (e *PasswordError) Error() string { return e.Msg }

// PasswordInfo describes the active administrator password source.
type PasswordInfo struct {
	Source    string `json:"source"`
	UpdatedAt string `json:"updated_at,omitempty"`
	UpdatedBy string `json:"updated_by,omitempty"`
}

func hashToken(secret, token string) string {
	h := sha256.Sum256([]byte(secret + ":" + token))
	return hex.EncodeToString(h[:])
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (s *Service) configPasswordSource() string {
	if s.cfg.Admin.PasswordHash != "" {
		return "config"
	}
	if s.cfg.Admin.PasswordFile != "" {
		return "password_file"
	}
	return ""
}

// effectivePasswordHash returns the custom DB password hash when set,
// otherwise the startup-configured password hash.
func (s *Service) effectivePasswordHash() (string, string, *store.AdminCredential, error) {
	cred, err := s.st.GetAdminCredential(s.cfg.Admin.Username)
	if err != nil {
		return "", "", nil, err
	}
	if cred != nil && cred.PasswordHash != "" {
		return cred.PasswordHash, "custom", cred, nil
	}
	return s.cfg.ResolvedPass, s.configPasswordSource(), nil, nil
}

// PasswordInfo returns non-sensitive metadata about the active password source.
func (s *Service) PasswordInfo() (PasswordInfo, error) {
	_, source, cred, err := s.effectivePasswordHash()
	if err != nil {
		return PasswordInfo{}, err
	}
	info := PasswordInfo{Source: source}
	if cred != nil {
		info.UpdatedAt = cred.UpdatedAt
		info.UpdatedBy = cred.UpdatedBy
	}
	return info, nil
}

// ChangePassword verifies the current password, stores a new custom bcrypt
// hash in SQLite (overriding the startup config) and revokes all other
// sessions for the account while keeping the current session valid.
func (s *Service) ChangePassword(username, currentPassword, newPassword, currentToken, ip string) (PasswordInfo, error) {
	if username == "" {
		username = s.cfg.Admin.Username
	}
	if currentPassword == "" {
		return PasswordInfo{}, &PasswordError{Msg: "请输入当前密码"}
	}
	if utf8.RuneCountInString(newPassword) < 8 {
		return PasswordInfo{}, &PasswordError{Msg: "新密码长度至少 8 位"}
	}
	if len(newPassword) > 72 {
		return PasswordInfo{}, &PasswordError{Msg: "新密码长度不能超过 72 字节"}
	}
	if strings.TrimSpace(newPassword) == "" {
		return PasswordInfo{}, &PasswordError{Msg: "新密码不能全为空白字符"}
	}
	if newPassword == currentPassword {
		return PasswordInfo{}, &PasswordError{Msg: "新密码不能与当前密码相同"}
	}
	hash, _, _, err := s.effectivePasswordHash()
	if err != nil {
		return PasswordInfo{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(currentPassword)) != nil {
		_ = s.st.AddAudit(username, "password_change_failed", "auth", "当前密码校验失败", ip)
		return PasswordInfo{}, ErrInvalidCurrentPassword
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return PasswordInfo{}, err
	}
	if err := s.st.SetAdminCredential(username, string(newHash), username); err != nil {
		return PasswordInfo{}, err
	}
	keepID := ""
	if currentToken != "" {
		keepID = hashToken(s.cfg.SessionSecret, currentToken)
	}
	if _, err := s.st.RevokeOtherLoginSessions(username, keepID); err != nil {
		_ = s.st.AddAudit(username, "password_changed", "auth", "自定义管理员密码已更新（旧会话吊销失败）", ip)
		return PasswordInfo{}, err
	}
	_ = s.st.AddAudit(username, "password_changed", "auth", "自定义管理员密码已更新，其他会话已失效", ip)
	return s.PasswordInfo()
}

// ResetCustomPassword removes the custom password override (CLI recovery).
// After this, login falls back to the startup-configured password and all
// existing sessions are revoked.
func (s *Service) ResetCustomPassword(username, ip string) (bool, error) {
	if username == "" {
		username = s.cfg.Admin.Username
	}
	deleted, err := s.st.DeleteAdminCredential(username)
	if err != nil {
		return false, err
	}
	if _, err := s.st.RevokeAllLoginSessions(username); err != nil {
		return deleted, err
	}
	if deleted {
		_ = s.st.AddAudit(username, "password_reset", "auth", "已清除自定义管理员密码，回退使用启动配置密码", ip)
	}
	return deleted, nil
}

// Login verifies credentials, enforces rate limits and creates a session.
// Returns the raw token (never persisted in plaintext).
func (s *Service) Login(username, password, ip, userAgent string) (string, *store.LoginSession, error) {
	username = strings.TrimSpace(username)
	key := ip + "|" + username
	s.mu.Lock()
	st := s.attempts[key]
	now := time.Now()
	if st != nil {
		if now.Sub(st.first) > 15*time.Minute {
			delete(s.attempts, key)
			st = nil
		} else if now.Before(st.blocked) {
			wait := st.blocked.Sub(now)
			s.mu.Unlock()
			return "", nil, &RateLimitError{RetryAfter: wait}
		}
	}
	s.mu.Unlock()

	hash, _, _, err := s.effectivePasswordHash()
	if err != nil {
		return "", nil, err
	}
	ok := username == s.cfg.Admin.Username && bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
	if !ok {
		s.mu.Lock()
		a := s.attempts[key]
		if a == nil {
			a = &attemptState{first: now}
			s.attempts[key] = a
		}
		a.failures++
		a.last = now
		if a.failures >= 5 {
			// Exponential backoff capped at 10 minutes.
			blockSec := 120 * (1 << minInt(a.failures-5, 3))
			if blockSec > 600 {
				blockSec = 600
			}
			a.blocked = now.Add(time.Duration(blockSec) * time.Second)
			a.first = now
		}
		s.mu.Unlock()
		_ = s.st.AddAudit(username, "login_failed", "auth", fmt.Sprintf("failures=%d", a.failures), ip)
		return "", nil, CredentialsError
	}
	// Success: clear attempts.
	s.mu.Lock()
	delete(s.attempts, key)
	s.mu.Unlock()
	token, err := randomToken()
	if err != nil {
		return "", nil, err
	}
	id := hashToken(s.cfg.SessionSecret, token)
	expires := time.Now().UTC().Add(time.Duration(s.cfg.SessionTTLHours) * time.Hour).Format(store.TimeLayout)
	if err := s.st.CreateLoginSession(id, username, expires, ip, trimUA(userAgent)); err != nil {
		return "", nil, err
	}
	_ = s.st.AddAudit(username, "login", "auth", "登录成功", ip)
	ls := &store.LoginSession{ID: id, Username: username, ExpiresAt: expires, IP: ip, UserAgent: trimUA(userAgent), CreatedAt: store.Now()}
	return token, ls, nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func trimUA(s string) string {
	if len(s) > 200 {
		return s[:200]
	}
	return s
}

// Authenticate validates a raw session token.
func (s *Service) Authenticate(token string) (*store.LoginSession, error) {
	if token == "" {
		return nil, nil
	}
	id := hashToken(s.cfg.SessionSecret, token)
	ls, err := s.st.GetLoginSession(id)
	if err != nil || ls == nil {
		return nil, err
	}
	if ls.RevokedAt != "" {
		return nil, nil
	}
	if ls.ExpiresAt <= store.Now() {
		return nil, nil
	}
	if ls.LastSeenAt == "" || ls.LastSeenAt < store.Now()[0:16] {
		_ = s.st.TouchLoginSession(id)
	}
	return ls, nil
}

// Logout revokes the session token.
func (s *Service) Logout(token, ip string) {
	if token == "" {
		return
	}
	id := hashToken(s.cfg.SessionSecret, token)
	_ = s.st.RevokeLoginSession(id)
	_ = s.st.AddAudit("", "logout", "auth", "退出登录", ip)
}

// TokenFromRequest extracts a session token from cookie or Authorization header.
func TokenFromRequest(r *http.Request) string {
	if c, err := r.Cookie(CookieName); err == nil && c.Value != "" {
		return c.Value
	}
	authz := r.Header.Get("Authorization")
	if strings.HasPrefix(authz, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(authz, "Bearer "))
	}
	return ""
}

// SetSessionCookie writes the HttpOnly SameSite=Lax session cookie.
func (s *Service) SetSessionCookie(w http.ResponseWriter, token string) {
	ttl := int((time.Duration(s.cfg.SessionTTLHours) * time.Hour).Seconds())
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   ttl,
		Expires:  time.Now().Add(time.Duration(s.cfg.SessionTTLHours) * time.Hour),
	})
}

// ClearSessionCookie removes the session cookie.
func ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}

// ClientIP extracts the remote IP address.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	if r.RemoteAddr != "" {
		return r.RemoteAddr
	}
	return "unknown"
}
