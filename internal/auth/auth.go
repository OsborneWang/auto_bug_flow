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

	ok := username == s.cfg.Admin.Username && bcrypt.CompareHashAndPassword([]byte(s.cfg.ResolvedPass), []byte(password)) == nil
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
