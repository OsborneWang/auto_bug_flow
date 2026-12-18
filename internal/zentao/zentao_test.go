package zentao

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseRealListFixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/list.html")
	if err != nil {
		t.Fatal(err)
	}
	bugs := ParseBugList(string(raw), "http://zentao.example.com")
	if len(bugs) != 16 {
		t.Fatalf("expected 16 bugs, got %d", len(bugs))
	}
	found := false
	for _, b := range bugs {
		if b.ID == 10001 {
			found = true
			if b.Title != "测试 Bug 10001" {
				t.Errorf("unexpected title: %q", b.Title)
			}
			if b.Priority != 2 || b.Severity != 2 {
				t.Errorf("unexpected priority/severity: %d/%d", b.Priority, b.Severity)
			}
			if b.Status != "active" {
				t.Errorf("unexpected status: %q", b.Status)
			}
			if b.OpenedBy != "张三" {
				t.Errorf("unexpected openedBy: %q", b.OpenedBy)
			}
			if !strings.Contains(b.URL, "bugID=10001") {
				t.Errorf("unexpected url: %q", b.URL)
			}
		}
	}
	if !found {
		t.Fatal("bug 10001 not parsed")
	}
	// Verify pager extraction on real page.
	total, per := parsePager(string(raw))
	if total != 16 || per != 20 {
		t.Errorf("pager = %d/%d, want 16/20", total, per)
	}
}

func TestParseRealDetailFixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/detail.html")
	if err != nil {
		t.Fatal(err)
	}
	d, err := ParseBugDetail(string(raw), "http://zentao.example.com", 10001)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "测试 Bug 10001" {
		t.Errorf("title = %q", d.Title)
	}
	if d.Priority != 2 || d.Severity != 2 {
		t.Errorf("pri/sev = %d/%d", d.Priority, d.Severity)
	}
	if d.Status != "active" {
		t.Errorf("status = %q", d.Status)
	}
	if !strings.Contains(d.AssignedTo, "测试用户") {
		t.Errorf("assigned = %q", d.AssignedTo)
	}
	if !strings.Contains(d.Description, "[步骤]") || !strings.Contains(d.Description, "示例期望") {
		t.Errorf("description missing expected text: %q", d.Description)
	}
	if d.BasicInfo["所属模块"] != "示例模块" {
		t.Errorf("basic info module = %q", d.BasicInfo["所属模块"])
	}
	if len(d.History) == 0 {
		t.Error("expected history entries")
	}
	if d.RawText == "" || len(d.ContentHash) != 64 {
		t.Errorf("raw/hash invalid: raw=%d hash=%q", len(d.RawText), d.ContentHash)
	}
}

func TestParseTolerantEmptyPage(t *testing.T) {
	d, err := ParseBugDetail("<html><body>unexpected</body></html>", "http://x", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Warnings) == 0 {
		t.Error("expected warnings for unparseable detail")
	}
	if d.Priority != 3 || d.Severity != 3 {
		t.Errorf("defaults not applied: %d/%d", d.Priority, d.Severity)
	}
}

func TestCredentialsPlaceholderRejected(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "cred")
	if err := os.WriteFile(p, []byte("账号\n密码\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCredentials(p); err == nil || !strings.Contains(err.Error(), "模板占位") {
		t.Fatalf("expected placeholder error, got %v", err)
	}
	if err := os.WriteFile(p, []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCredentials(p); err == nil {
		t.Fatal("expected empty credential error")
	}
	if err := os.WriteFile(p, []byte("user\npass\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCredentials(p); err == nil || !strings.Contains(err.Error(), "权限过宽") {
		t.Fatalf("expected permission error, got %v", err)
	}
	if err := os.Chmod(p, 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := LoadCredentials(p)
	if err != nil || c.Account != "user" || c.Password != "pass" {
		t.Fatalf("load creds: %+v %v", c, err)
	}
}

const listRow = `<tr data-id='%d'>
<td class='c-severity'><span class='label-severity' data-severity='2' title='2'></span></td>
<td class='c-pri'><span class='label-pri label-pri-2' title='2'>2</span></td>
<td class='c-confirmed text-center'><span class='confirm0'>否</span></td>
<td class='c-title text-left' title='测试 Bug %d'><a href='/index.php?m=bug&f=view&bugID=%d'>测试 Bug %d</a></td>
<td class='c-status bug-active'><span class='status-bug status-active'>激活</span></td>
<td class='c-openedBy'>张三</td>
<td class='c-openedDate'>12-10 15:04</td>
<td class='c-assignedTo'><span title='测试用户'>测试用户</span></td>
<td class='c-deadline'>0000-00-00</td>
</tr>`

func TestClientLoginPaginationAndRelogin(t *testing.T) {
	password := "s3cret-pass"
	var logins int32
	var expire atomic.Bool
	sessionOK := atomic.Bool{}
	detailHTML, err := os.ReadFile("testdata/detail.html")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case r.Method == http.MethodGet && q.Get("m") == "user" && q.Get("f") == "login":
			fmt.Fprint(w, `<form><input type="hidden" name='verifyRand' value='123456'></form>`)
		case r.Method == http.MethodPost && q.Get("m") == "user" && q.Get("f") == "login":
			if err := r.ParseForm(); err != nil {
				http.Error(w, "bad", 400)
				return
			}
			h1 := md5.Sum([]byte(password))
			want := md5.Sum([]byte(hex.EncodeToString(h1[:]) + r.FormValue("verifyRand")))
			if r.FormValue("account") == "tester" && r.FormValue("password") == hex.EncodeToString(want[:]) && r.FormValue("keepLogin[]") == "on" {
				atomic.AddInt32(&logins, 1)
				sessionOK.Store(true)
				expire.Store(false)
				http.SetCookie(w, &http.Cookie{Name: "zentaosid", Value: "ok", Path: "/"})
				fmt.Fprint(w, `<script>self.location='/';</script>`)
				return
			}
			fmt.Fprint(w, `<script>alert('登录失败');</script>`)
		case q.Get("m") == "bug" && q.Get("f") == "browse":
			c, err := r.Cookie("zentaosid")
			if expire.Load() || err != nil || c.Value != "ok" || !sessionOK.Load() {
				fmt.Fprint(w, `<form action="/index.php?m=user&f=login"><input name='verifyRand' value='123456'></form>`)
				return
			}
			fmt.Fprint(w, `<div>recTotal=2&recPerPage=1</div>`)
			if q.Get("pageID") == "2" {
				fmt.Fprintf(w, listRow, 102, 102, 102, 102)
			} else {
				fmt.Fprintf(w, listRow, 101, 101, 101, 101)
			}
		case q.Get("m") == "bug" && q.Get("f") == "view":
			c, err := r.Cookie("zentaosid")
			if expire.Load() || err != nil || c.Value != "ok" || !sessionOK.Load() {
				fmt.Fprint(w, `<form action="/index.php?m=user&f=login"><input name='verifyRand' value='123456'></form>`)
				return
			}
			_, _ = w.Write(detailHTML)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second)
	if tr, ok := client.http.Transport.(*http.Transport); !ok || tr.Proxy != nil {
		t.Fatal("HTTP transport must explicitly disable proxy (Proxy=nil)")
	}
	cred := &Credentials{Account: "tester", Password: password}
	if err := client.Login(cred); err != nil {
		t.Fatal(err)
	}
	bugs, err := client.FetchAssignedBugs(cred, 18, "tester")
	if err != nil {
		t.Fatal(err)
	}
	if len(bugs) != 2 || bugs[0].ID != 101 || bugs[1].ID != 102 {
		t.Fatalf("unexpected bugs: %+v", bugs)
	}
	// Simulate session expiry: list page redirects to login and client re-logins once.
	expire.Store(true)
	sessionOK.Store(false)
	bugs2, err := client.FetchAssignedBugs(cred, 18, "tester")
	if err != nil {
		t.Fatalf("expected auto re-login to recover: %v", err)
	}
	if len(bugs2) != 2 {
		t.Errorf("expected 2 bugs after relogin, got %d", len(bugs2))
	}
	if atomic.LoadInt32(&logins) < 2 {
		t.Errorf("expected re-login, logins=%d", logins)
	}
	client2 := NewClient(srv.URL, 5*time.Second)
	d, err := client2.FetchBugDetail(cred, 101)
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != 101 || !strings.Contains(d.Description, "[步骤]") {
		t.Errorf("detail mismatch: id=%d desc=%q", d.ID, d.Description)
	}
	// Wrong password should fail with login error.
	if err := client2.Login(&Credentials{Account: "tester", Password: "wrong"}); err == nil {
		t.Fatal("expected login failure")
	}
}

func TestHashFieldsChanges(t *testing.T) {
	a := HashFields("t", 2, 3, "active", "u", "desc")
	b := HashFields("t", 2, 3, "active", "u", "desc2")
	if a == b || len(a) != 64 {
		t.Fatal("hash should change with fields")
	}
}
