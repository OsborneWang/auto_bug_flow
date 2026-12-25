package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"bugflow/internal/agent"
	"bugflow/internal/api"
	"bugflow/internal/auth"
	"bugflow/internal/config"
	"bugflow/internal/events"
	"bugflow/internal/lease"
	"bugflow/internal/runner"
	"bugflow/internal/settings"
	"bugflow/internal/store"
	"bugflow/internal/syncer"
	"bugflow/internal/ticket"
)

func newAPIServer(t *testing.T) (*httptest.Server, *store.Store, *config.Config) {
	t.Helper()
	dir := t.TempDir()
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct-horse-battery"), bcrypt.MinCost)
	cfg := config.Default()
	cfg.DataDir = dir
	cfg.DatabasePath = filepath.Join(dir, "bugflow.db")
	cfg.Admin.Username = "admin"
	cfg.Admin.PasswordHash = string(hash)
	cfg.ResolvedPass = string(hash)
	cfg.SessionSecret = "unit-test-secret-0123456789abcdef0123456789abcdef"
	cfg.SessionTTLHours = 24
	st, err := store.Open(cfg.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	bus := events.New()
	sm, _ := settings.New(st, bus)
	tk := ticket.New(st, bus)
	profiles := agent.NewService(st, cfg, bus)
	if err := profiles.SeedDefaults(); err != nil {
		t.Fatal(err)
	}
	ls := lease.New(st, sm, bus, tk, nil)
	if err := ls.SyncSlotsFromSettings(); err != nil {
		t.Fatal(err)
	}
	au := auth.New(st, cfg)
	sy := syncer.New(st, cfg, sm, bus, tk, nil)
	rn := runner.New(st, cfg, sm, bus, profiles, tk, ls, nil)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	rn.Start(ctx)
	srv := api.NewServer(st, cfg, sm, bus, au, tk, rn, profiles, ls, sy, nil)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, st, cfg
}

func doJSON(t *testing.T, client *http.Client, method, url string, body any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	req, err := http.NewRequest(method, url, bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func TestAuthSessionRateLimitAndErrors(t *testing.T) {
	ts, _, _ := newAPIServer(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}

	// Protected endpoint without auth.
	code, out := doJSON(t, client, "GET", ts.URL+"/api/v1/tickets", map[string]any{})
	if code != 401 {
		t.Fatalf("expected 401, got %d", code)
	}
	errObj, ok := out["error"].(map[string]any)
	if !ok || errObj["code"] != "unauthorized" || errObj["message"] == "" {
		t.Fatalf("unexpected error shape: %v", out)
	}
	// Health public.
	code, out = doJSON(t, client, "GET", ts.URL+"/api/health", map[string]any{})
	if code != 200 || out["status"] != "ok" {
		t.Fatalf("health: %d %v", code, out)
	}
	// Login wrong credentials (one failure) then success.
	code, _ = doJSON(t, client, "POST", ts.URL+"/api/v1/auth/login", map[string]string{"username": "admin", "password": "nope"})
	if code != 401 {
		t.Fatalf("wrong password should 401, got %d", code)
	}
	code, out = doJSON(t, client, "POST", ts.URL+"/api/v1/auth/login", map[string]string{"username": "admin", "password": "correct-horse-battery"})
	if code != 200 {
		t.Fatalf("login failed: %d %v", code, out)
	}
	// Cookie flags: HttpOnly + SameSite=Lax.
	req, _ := http.NewRequest("POST", ts.URL+"/api/v1/auth/login", strings.NewReader(`{"username":"admin","password":"correct-horse-battery"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	foundCookie := false
	for _, c := range resp.Cookies() {
		if c.Name == auth.CookieName {
			foundCookie = true
			if !c.HttpOnly {
				t.Error("session cookie must be HttpOnly")
			}
			if c.SameSite != http.SameSiteLaxMode {
				t.Error("session cookie must be SameSite=Lax")
			}
		}
	}
	if !foundCookie {
		t.Error("session cookie not set")
	}
	// Authenticated call via cookie + GET with JSON content type not required.
	code, _ = doJSON(t, client, "GET", ts.URL+"/api/v1/auth/me", map[string]any{})
	if code != 200 {
		t.Fatalf("me failed: %d", code)
	}
	// Validation errors: invalid settings -> 400 with error shape.
	code, out = doJSON(t, client, "PUT", ts.URL+"/api/v1/settings", map[string]any{"worker_max_concurrency": 99})
	if code != 400 {
		t.Fatalf("expected 400 validation error, got %d %v", code, out)
	}
	if out["error"].(map[string]any)["code"] != "validation_error" {
		t.Fatalf("unexpected validation error: %v", out)
	}
	// Unknown ticket -> 404.
	code, out = doJSON(t, client, "GET", ts.URL+"/api/v1/tickets/9999", map[string]any{})
	if code != 404 {
		t.Fatalf("expected 404, got %d %v", code, out)
	}
	// Invalid action body -> 400.
	code, out = doJSON(t, client, "POST", ts.URL+"/api/v1/tickets/1/actions/confirm-clear", "not-an-object")
	if code != 400 {
		t.Fatalf("expected 400 for invalid body, got %d %v", code, out)
	}
	// Missing JSON content type -> 415.
	req2, _ := http.NewRequest("POST", ts.URL+"/api/v1/auth/logout", strings.NewReader(""))
	resp2, _ := client.Do(req2)
	if resp2.StatusCode != 415 {
		t.Fatalf("expected 415 without JSON content-type, got %d", resp2.StatusCode)
	}
	resp2.Body.Close()
	// Logout revokes session.
	code, _ = doJSON(t, client, "POST", ts.URL+"/api/v1/auth/logout", map[string]any{})
	if code != 200 {
		t.Fatalf("logout: %d", code)
	}
	code, _ = doJSON(t, client, "GET", ts.URL+"/api/v1/auth/me", map[string]any{})
	if code != 401 {
		t.Fatalf("expected 401 after logout, got %d", code)
	}
	// Rate limiting after repeated failures (use fresh client/IP same).
	for i := 0; i < 5; i++ {
		doJSON(t, client, "POST", ts.URL+"/api/v1/auth/login", map[string]string{"username": "admin", "password": "bad"})
	}
	code, out = doJSON(t, client, "POST", ts.URL+"/api/v1/auth/login", map[string]string{"username": "admin", "password": "bad"})
	if code != 429 {
		t.Fatalf("expected 429 rate limit, got %d %v", code, out)
	}
}

func TestCustomPasswordChangeAndRecovery(t *testing.T) {
	ts, st, cfg := newAPIServer(t)
	newClient := func() *http.Client {
		jar, _ := cookiejar.New(nil)
		return &http.Client{Jar: jar, Timeout: 10 * time.Second}
	}
	login := func(client *http.Client, password string) int {
		code, _ := doJSON(t, client, "POST", ts.URL+"/api/v1/auth/login", map[string]string{"username": "admin", "password": password})
		return code
	}

	clientA := newClient()
	clientB := newClient()
	if code := login(clientA, "correct-horse-battery"); code != 200 {
		t.Fatalf("initial login A failed: %d", code)
	}
	if code := login(clientB, "correct-horse-battery"); code != 200 {
		t.Fatalf("initial login B failed: %d", code)
	}

	// Default source is startup config.
	code, out := doJSON(t, clientA, "GET", ts.URL+"/api/v1/settings", map[string]any{})
	if code != 200 {
		t.Fatalf("get settings: %d %v", code, out)
	}
	if out["startup"].(map[string]any)["admin_password_source"] != "config" {
		t.Fatalf("expected config password source, got %v", out["startup"])
	}

	// Wrong current password is rejected as validation error and does not log out session.
	code, out = doJSON(t, clientA, "PUT", ts.URL+"/api/v1/auth/password", map[string]string{
		"current_password": "wrong-password", "new_password": "new-secret-123",
	})
	if code != 400 {
		t.Fatalf("wrong current password should be 400, got %d %v", code, out)
	}
	if code, _ = doJSON(t, clientA, "GET", ts.URL+"/api/v1/auth/me", map[string]any{}); code != 200 {
		t.Fatalf("current session should stay valid after failed password change, got %d", code)
	}

	// Too-short password rejected.
	code, out = doJSON(t, clientA, "PUT", ts.URL+"/api/v1/auth/password", map[string]string{
		"current_password": "correct-horse-battery", "new_password": "short",
	})
	if code != 400 {
		t.Fatalf("short password should be 400, got %d %v", code, out)
	}

	// Change password successfully.
	code, out = doJSON(t, clientA, "PUT", ts.URL+"/api/v1/auth/password", map[string]string{
		"current_password": "correct-horse-battery", "new_password": "new-secret-123",
	})
	if code != 200 {
		t.Fatalf("change password failed: %d %v", code, out)
	}
	pwd := out["password"].(map[string]any)
	if pwd["source"] != "custom" || pwd["updated_at"] == "" {
		t.Fatalf("unexpected password info: %v", pwd)
	}
	// Current session remains valid, other sessions revoked.
	if code, _ = doJSON(t, clientA, "GET", ts.URL+"/api/v1/auth/me", map[string]any{}); code != 200 {
		t.Fatalf("current session should remain after password change, got %d", code)
	}
	if code, _ = doJSON(t, clientB, "GET", ts.URL+"/api/v1/auth/me", map[string]any{}); code != 401 {
		t.Fatalf("other session should be revoked, got %d", code)
	}

	// New password works, old startup password no longer works.
	clientC := newClient()
	if code := login(clientA, "correct-horse-battery"); code != 401 {
		t.Fatalf("old password should fail after custom change, got %d", code)
	}
	if code := login(clientC, "new-secret-123"); code != 200 {
		t.Fatalf("new custom password login failed: %d", code)
	}
	code, out = doJSON(t, clientC, "GET", ts.URL+"/api/v1/settings", map[string]any{})
	if code != 200 {
		t.Fatalf("get settings after change: %d %v", code, out)
	}
	startup := out["startup"].(map[string]any)
	if startup["admin_password_source"] != "custom" || startup["admin_password_updated_at"] == "" {
		t.Fatalf("expected custom source in startup view: %v", startup)
	}
	if strings.Contains(fmt.Sprint(out), "$2a$") || strings.Contains(fmt.Sprint(out), "$2b$") {
		t.Fatalf("password hash must not be exposed in settings response")
	}

	// A fresh auth service (simulating restart) also uses the persisted custom hash.
	au := auth.New(st, cfg)
	if _, _, err := au.Login("admin", "new-secret-123", "127.0.0.1", "test"); err != nil {
		t.Fatalf("new auth service should accept custom password: %v", err)
	}
	if _, _, err := au.Login("admin", "correct-horse-battery", "127.0.0.1", "test"); err == nil {
		t.Fatalf("new auth service should reject old default password")
	}

	// Recovery: clearing the custom override restores startup password and revokes sessions.
	deleted, err := au.ResetCustomPassword("admin", "test")
	if err != nil || !deleted {
		t.Fatalf("reset custom password: deleted=%v err=%v", deleted, err)
	}
	if code, _ = doJSON(t, clientC, "GET", ts.URL+"/api/v1/auth/me", map[string]any{}); code != 401 {
		t.Fatalf("sessions should be revoked after reset, got %d", code)
	}
	clientD := newClient()
	if code := login(clientD, "correct-horse-battery"); code != 200 {
		t.Fatalf("default password should work again after reset, got %d", code)
	}
	if code := login(newClient(), "new-secret-123"); code != 401 {
		t.Fatalf("old custom password should fail after reset, got %d", code)
	}
}

func TestSettingsResetRequiresConfirm(t *testing.T) {
	ts, _, _ := newAPIServer(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	doJSON(t, client, "POST", ts.URL+"/api/v1/auth/login", map[string]string{"username": "admin", "password": "correct-horse-battery"})
	code, _ := doJSON(t, client, "POST", ts.URL+"/api/v1/settings/reset", map[string]any{})
	if code != 400 {
		t.Fatalf("reset without confirm should be 400, got %d", code)
	}
	code, out := doJSON(t, client, "POST", ts.URL+"/api/v1/settings/reset", map[string]any{"confirm": true})
	if code != 200 {
		t.Fatalf("reset with confirm failed: %d %v", code, out)
	}
	// Missing slot cleanup confirm -> 400.
	code, _ = doJSON(t, client, "POST", ts.URL+"/api/v1/slots/1/cleanup", map[string]any{})
	if code != 400 {
		t.Fatalf("cleanup without confirm should be 400, got %d", code)
	}
}

func TestAttachmentUploadContentAndMessageBinding(t *testing.T) {
	ts, st, _ := newAPIServer(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	doJSON(t, client, "POST", ts.URL+"/api/v1/auth/login", map[string]string{"username": "admin", "password": "correct-horse-battery"})

	tk := &store.Ticket{ZentaoBugID: 7777, Title: "附件测试", Priority: 3, Severity: 3, Status: ticket.StatusPendingTriage, Clarity: "unreviewed"}
	if _, err := st.InsertTicket(tk); err != nil {
		t.Fatal(err)
	}
	// 1x1 PNG
	const pngB64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="
	code, out := doJSON(t, client, "POST", fmt.Sprintf("%s/api/v1/tickets/%d/attachments", ts.URL, tk.ID), map[string]any{
		"filename": "截图.png", "mime_type": "image/png", "data_base64": pngB64,
	})
	if code != 200 {
		t.Fatalf("upload failed: %d %v", code, out)
	}
	att := out["attachment"].(map[string]any)
	attID := int64(att["id"].(float64))
	if att["url"] != fmt.Sprintf("/api/v1/attachments/%d/content", attID) || att["mime_type"] != "image/png" || att["filename"] != "截图.png" {
		t.Fatalf("unexpected attachment: %v", att)
	}
	// Serve content behind auth.
	resp, err := client.Get(ts.URL + att["url"].(string))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("attachment content failed: %v %v", err, resp)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "image/png" {
		t.Fatalf("content type = %q", ct)
	}
	resp.Body.Close()
	// Unauthenticated content is rejected.
	if r2, err := (&http.Client{Timeout: 5 * time.Second}).Get(ts.URL + att["url"].(string)); err != nil || r2.StatusCode != 401 {
		t.Fatalf("attachment content should require auth, got %v %v", err, r2)
	} else {
		r2.Body.Close()
	}
	// Image-only message links attachment.
	code, out = doJSON(t, client, "POST", fmt.Sprintf("%s/api/v1/tickets/%d/messages", ts.URL, tk.ID), map[string]any{
		"content": "", "attachment_ids": []int64{attID},
	})
	if code != 200 {
		t.Fatalf("image-only message failed: %d %v", code, out)
	}
	msg := out["message"].(map[string]any)
	atts, _ := msg["attachments"].([]any)
	if len(atts) != 1 || int(atts[0].(map[string]any)["id"].(float64)) != int(attID) {
		t.Fatalf("message attachments not returned: %v", msg)
	}
	// Reusing an already-linked attachment is rejected.
	code, out = doJSON(t, client, "POST", fmt.Sprintf("%s/api/v1/tickets/%d/messages", ts.URL, tk.ID), map[string]any{
		"content": "reuse", "attachment_ids": []int64{attID},
	})
	if code != 400 {
		t.Fatalf("reusing attachment should 400, got %d %v", code, out)
	}
	// Non-image upload is rejected.
	code, _ = doJSON(t, client, "POST", fmt.Sprintf("%s/api/v1/tickets/%d/attachments", ts.URL, tk.ID), map[string]any{
		"filename": "evil.txt", "data_base64": "aGVsbG8gd29ybGQ=",
	})
	if code != 400 {
		t.Fatalf("non-image upload should 400, got %d", code)
	}
	// Detail returns linked attachments on messages.
	code, out = doJSON(t, client, "GET", fmt.Sprintf("%s/api/v1/tickets/%d", ts.URL, tk.ID), map[string]any{})
	if code != 200 {
		t.Fatalf("ticket detail failed: %d", code)
	}
	msgs := out["messages"].([]any)
	if len(msgs) != 1 || len(msgs[0].(map[string]any)["attachments"].([]any)) != 1 {
		t.Fatalf("detail messages missing attachments: %v", msgs)
	}
}

func TestDeleteGoneTicketSafetyAndCleanup(t *testing.T) {
	ts, st, cfg := newAPIServer(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	doJSON(t, client, "POST", ts.URL+"/api/v1/auth/login", map[string]string{"username": "admin", "password": "correct-horse-battery"})

	// Normal assigned ticket cannot be deleted.
	normal := &store.Ticket{ZentaoBugID: 8801, Title: "仍指派给我的工单", Priority: 3, Severity: 3, Status: ticket.StatusPendingTriage, Clarity: "unreviewed"}
	if _, err := st.InsertTicket(normal); err != nil {
		t.Fatal(err)
	}
	code, _ := doJSON(t, client, "DELETE", fmt.Sprintf("%s/api/v1/tickets/%d", ts.URL, normal.ID), map[string]any{"confirm": true})
	if code != 409 {
		t.Fatalf("assigned ticket delete should 409, got %d", code)
	}

	// Gone ticket requires confirm=true.
	gone := &store.Ticket{ZentaoBugID: 8802, Title: "已不再指派给我的工单", Priority: 3, Severity: 3, Status: ticket.StatusPendingTriage, Clarity: "unreviewed", ZentaoGone: true, ZentaoFlag: "closed_or_reassigned"}
	if _, err := st.InsertTicket(gone); err != nil {
		t.Fatal(err)
	}
	code, _ = doJSON(t, client, "DELETE", fmt.Sprintf("%s/api/v1/tickets/%d", ts.URL, gone.ID), map[string]any{})
	if code != 400 {
		t.Fatalf("delete without confirm should 400, got %d", code)
	}

	// Gone ticket still running in workflow cannot be deleted.
	runningGone := &store.Ticket{ZentaoBugID: 8803, Title: "执行中但已转派", Priority: 3, Severity: 3, Status: ticket.StatusRunning, Clarity: "clear", ZentaoGone: true, ZentaoFlag: "reassigned"}
	if _, err := st.InsertTicket(runningGone); err != nil {
		t.Fatal(err)
	}
	code, _ = doJSON(t, client, "DELETE", fmt.Sprintf("%s/api/v1/tickets/%d", ts.URL, runningGone.ID), map[string]any{"confirm": true})
	if code != 409 {
		t.Fatalf("active gone ticket delete should 409, got %d", code)
	}

	// Upload attachment + notification, then delete the gone ticket and verify cleanup.
	const pngB64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="
	code, out := doJSON(t, client, "POST", fmt.Sprintf("%s/api/v1/tickets/%d/attachments", ts.URL, gone.ID), map[string]any{
		"filename": "x.png", "mime_type": "image/png", "data_base64": pngB64,
	})
	if code != 200 {
		t.Fatalf("upload failed: %d %v", code, out)
	}
	attID := int(out["attachment"].(map[string]any)["id"].(float64))
	if _, err := st.AddNotification("new_bug", "test", "body", gone.ID); err != nil {
		t.Fatal(err)
	}
	code, out = doJSON(t, client, "DELETE", fmt.Sprintf("%s/api/v1/tickets/%d", ts.URL, gone.ID), map[string]any{"confirm": true})
	if code != 200 || out["deleted_id"] == nil {
		t.Fatalf("delete gone ticket failed: %d %v", code, out)
	}
	if tk, _ := st.GetTicket(gone.ID); tk != nil {
		t.Fatal("ticket still present after delete")
	}
	if att, _ := st.GetAttachment(int64(attID)); att != nil {
		t.Fatal("attachment row still present after cascade delete")
	}
	if _, err := os.Stat(filepath.Join(cfg.DataDir, "attachments", fmt.Sprintf("%d", gone.ID))); !os.IsNotExist(err) {
		t.Fatalf("attachment directory not removed: %v", err)
	}
	notifs, _ := st.ListNotifications(false, 50)
	for _, n := range notifs {
		if n.TicketID == gone.ID {
			t.Fatalf("notification for deleted ticket still present: %+v", n)
		}
	}
}

func TestTicketCloseRestoreHistoryAndProjectConfig(t *testing.T) {
	ts, st, cfg := newAPIServer(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	doJSON(t, client, "POST", ts.URL+"/api/v1/auth/login", map[string]string{"username": "admin", "password": "correct-horse-battery"})

	// Create a merged ticket then close -> hidden from default board, visible in history.
	tk := &store.Ticket{ZentaoBugID: 9901, Title: "关闭恢复测试", Priority: 3, Severity: 3, Status: ticket.StatusMerged, Clarity: "clear", CleanupStatus: "cleaned", ZentaoGone: true, ZentaoFlag: "closed_or_reassigned"}
	if _, err := st.InsertTicket(tk); err != nil {
		t.Fatal(err)
	}
	code, out := doJSON(t, client, "POST", fmt.Sprintf("%s/api/v1/tickets/%d/actions/close", ts.URL, tk.ID), map[string]any{})
	if code != 200 || out["ticket"].(map[string]any)["closed_at"] == "" {
		t.Fatalf("close failed: %d %v", code, out)
	}
	code, out = doJSON(t, client, "GET", ts.URL+"/api/v1/tickets?page_size=50", map[string]any{})
	if code != 200 {
		t.Fatalf("list failed: %d", code)
	}
	if int(out["total"].(float64)) != 0 {
		t.Fatalf("closed ticket should be hidden from default board: %v", out["items"])
	}
	code, out = doJSON(t, client, "GET", ts.URL+"/api/v1/tickets?history=1&page_size=50", map[string]any{})
	if code != 200 || int(out["total"].(float64)) != 1 {
		t.Fatalf("history should include closed ticket: %d %v", code, out)
	}
	code, out = doJSON(t, client, "POST", fmt.Sprintf("%s/api/v1/tickets/%d/actions/restore", ts.URL, tk.ID), map[string]any{})
	if code != 200 || out["ticket"].(map[string]any)["closed_at"] != "" {
		t.Fatalf("restore failed: %d %v", code, out)
	}
	code, out = doJSON(t, client, "GET", ts.URL+"/api/v1/tickets?page_size=50", map[string]any{})
	if code != 200 || int(out["total"].(float64)) != 1 {
		t.Fatalf("restored ticket should reappear: %v", out)
	}

	// Project config API: default project can update root_path and adapter fields.
	code, out = doJSON(t, client, "GET", ts.URL+"/api/v1/projects", map[string]any{})
	if code != 200 || len(out["projects"].([]any)) != 1 {
		t.Fatalf("project list failed: %d %v", code, out)
	}
	pid := int64(out["projects"].([]any)[0].(map[string]any)["id"].(float64))
	code, out = doJSON(t, client, "PUT", fmt.Sprintf("%s/api/v1/projects/%d", ts.URL, pid), map[string]any{
		"root_path": "/tmp/new-project",
		"config":    map[string]any{"project_repos": []string{"frontend", "backend"}, "base_branch": "main"},
	})
	if code != 200 {
		t.Fatalf("project update failed: %d %v", code, out)
	}
	code, out = doJSON(t, client, "GET", ts.URL+"/api/v1/settings", map[string]any{})
	if code != 200 {
		t.Fatalf("settings get failed: %d", code)
	}
	setmap := out["settings"].(map[string]any)
	if setmap["project_root"] != "/tmp/new-project" || setmap["base_branch"] != "main" {
		t.Fatalf("project config not applied to active settings: %v", setmap)
	}

	// ZenTao cookie save clears and never returns the cookie value.
	code, out = doJSON(t, client, "POST", ts.URL+"/api/v1/settings/zentao-cookie", map[string]any{"cookie": "Cookie: zentaosid=secret-value; other=x"})
	if code != 200 {
		t.Fatalf("cookie save failed: %d %v", code, out)
	}
	raw, err := os.ReadFile(filepath.Join(cfg.DataDir, "zentao_cookie"))
	if err != nil || !strings.Contains(string(raw), "zentaosid=secret-value") {
		t.Fatalf("cookie file not saved: %v %s", err, string(raw))
	}
	code, out = doJSON(t, client, "GET", ts.URL+"/api/v1/settings", map[string]any{})
	if code != 200 || out["zentao_cookie_configured"] != true {
		t.Fatalf("cookie configured flag missing: %v", out["zentao_cookie_configured"])
	}
	if strings.Contains(fmt.Sprint(out), "secret-value") {
		t.Fatal("cookie value leaked in settings response")
	}
	code, _ = doJSON(t, client, "DELETE", ts.URL+"/api/v1/settings/zentao-cookie", map[string]any{})
	if code != 200 {
		t.Fatalf("cookie clear failed: %d", code)
	}

	// Assistant session creation and listing (no model run triggered).
	code, out = doJSON(t, client, "POST", ts.URL+"/api/v1/assistant/sessions", map[string]any{"kind": "general", "title": "测试助手"})
	if code != 201 {
		t.Fatalf("assistant session create failed: %d %v", code, out)
	}
	sid := int64(out["session"].(map[string]any)["id"].(float64))
	code, out = doJSON(t, client, "GET", ts.URL+"/api/v1/assistant/sessions", map[string]any{})
	if code != 200 || len(out["items"].([]any)) != 1 {
		t.Fatalf("assistant sessions list failed: %d %v", code, out)
	}
	code, _ = doJSON(t, client, "DELETE", fmt.Sprintf("%s/api/v1/assistant/sessions/%d", ts.URL, sid), map[string]any{})
	if code != 200 {
		t.Fatalf("assistant session delete failed: %d", code)
	}
}

func TestBulkCloseEligibleTickets(t *testing.T) {
	ts, st, _ := newAPIServer(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	doJSON(t, client, "POST", ts.URL+"/api/v1/auth/login", map[string]string{"username": "admin", "password": "correct-horse-battery"})

	mk := func(bug int, status, cleanup string) int64 {
		tk := &store.Ticket{ZentaoBugID: bug, Title: "批量关闭测试", Priority: 3, Severity: 3, Status: status, Clarity: "unreviewed", CleanupStatus: cleanup, ZentaoGone: true, ZentaoFlag: "closed_or_reassigned"}
		if _, err := st.InsertTicket(tk); err != nil {
			t.Fatal(err)
		}
		return tk.ID
	}
	eligible1 := mk(7701, ticket.StatusPendingTriage, "")
	eligible2 := mk(7702, ticket.StatusMerged, "cleaned")
	running := mk(7703, ticket.StatusRunning, "")
	notGone := &store.Ticket{ZentaoBugID: 7704, Title: "仍指派给我", Priority: 3, Severity: 3, Status: ticket.StatusPendingTriage, Clarity: "unreviewed", ZentaoGone: false}
	if _, err := st.InsertTicket(notGone); err != nil {
		t.Fatal(err)
	}

	code, out := doJSON(t, client, "GET", ts.URL+"/api/v1/tickets?page_size=50", map[string]any{})
	if code != 200 || int(out["closable_count"].(float64)) != 2 {
		t.Fatalf("closable_count expected 2: %d %v", code, out["closable_count"])
	}
	code, out = doJSON(t, client, "POST", ts.URL+"/api/v1/tickets/bulk-close", map[string]any{})
	if code != 200 || int(out["closed_count"].(float64)) != 2 {
		t.Fatalf("bulk close failed: %d %v", code, out)
	}
	if tk, _ := st.GetTicket(eligible1); tk == nil || tk.ClosedAt == "" {
		t.Fatalf("eligible1 should be closed: %+v", tk)
	}
	if tk, _ := st.GetTicket(eligible2); tk == nil || tk.ClosedAt == "" {
		t.Fatalf("eligible2 should be closed: %+v", tk)
	}
	if tk, _ := st.GetTicket(running); tk == nil || tk.ClosedAt != "" {
		t.Fatalf("running ticket must not be closed: %+v", tk)
	}
	if tk, _ := st.GetTicket(notGone.ID); tk == nil || tk.ClosedAt != "" {
		t.Fatalf("ticket still assigned must not be closed: %+v", tk)
	}
	// Second bulk close should close nothing.
	code, out = doJSON(t, client, "POST", ts.URL+"/api/v1/tickets/bulk-close", map[string]any{})
	if code != 200 || int(out["closed_count"].(float64)) != 0 {
		t.Fatalf("second bulk close should be 0: %d %v", code, out)
	}
}
