package e2e_test

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	neturl "net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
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

type testEnv struct {
	t        *testing.T
	dir      string
	root     string
	baseURL  string
	client   *http.Client
	st       *store.Store
	sm       *settings.Manager
	runner   *runner.Service
	leases   *lease.Service
	profiles *agent.Service
	cancel   context.CancelFunc
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(args[0], args[1:]...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("command %v failed: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func freePorts(t *testing.T, n int) []int {
	t.Helper()
	used := map[int]bool{}
	ports := []int{}
	for len(ports) < n {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		p := ln.Addr().(*net.TCPAddr).Port
		ln.Close()
		if used[p] {
			continue
		}
		used[p] = true
		ports = append(ports, p)
	}
	return ports
}

func (e *testEnv) api(method, path string, body any) (int, map[string]any) {
	e.t.Helper()
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	} else {
		rdr = bytes.NewReader([]byte("{}"))
	}
	req, err := http.NewRequest(method, e.baseURL+path, rdr)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out); err != nil {
			e.t.Fatalf("%s %s: non-json response (%d): %s", method, path, resp.StatusCode, string(raw))
		}
	}
	return resp.StatusCode, out
}

func (e *testEnv) mustAPI(method, path string, body any, want int) map[string]any {
	e.t.Helper()
	code, out := e.api(method, path, body)
	if code != want {
		e.t.Fatalf("%s %s: status %d, want %d, body=%v", method, path, code, want, out)
	}
	return out
}

func (e *testEnv) ticketDetail(id string) map[string]any {
	e.t.Helper()
	out := e.mustAPI("GET", "/api/v1/tickets/"+id, nil, 200)
	return out["ticket"].(map[string]any)
}

func (e *testEnv) waitTicketStatus(id, want string, timeout time.Duration) map[string]any {
	e.t.Helper()
	deadline := time.Now().Add(timeout)
	lastStatus := ""
	for time.Now().Before(deadline) {
		out := e.mustAPI("GET", "/api/v1/tickets/"+id, nil, 200)
		tk := out["ticket"].(map[string]any)
		lastStatus, _ = tk["status"].(string)
		if lastStatus == want {
			return out
		}
		time.Sleep(150 * time.Millisecond)
	}
	e.t.Fatalf("ticket %s did not reach status %q within %v (last=%q)", id, want, timeout, lastStatus)
	return nil
}

func (e *testEnv) findTicketByBug(bugID int) string {
	e.t.Helper()
	out := e.mustAPI("GET", "/api/v1/tickets?page_size=100", nil, 200)
	for _, it := range out["items"].([]any) {
		m := it.(map[string]any)
		if int(m["zentao_bug_id"].(float64)) == bugID {
			return fmt.Sprintf("%.0f", m["id"].(float64))
		}
	}
	e.t.Fatalf("ticket for bug %d not found", bugID)
	return ""
}

func (e *testEnv) slotForTicket(ticketID string) map[string]any {
	e.t.Helper()
	out := e.mustAPI("GET", "/api/v1/slots", nil, 200)
	for _, it := range out["slots"].([]any) {
		m := it.(map[string]any)
		if tkm, ok := m["ticket"].(map[string]any); ok {
			if fmt.Sprintf("%.0f", tkm["id"].(float64)) == ticketID {
				return m
			}
		}
	}
	return nil
}

func (e *testEnv) slotStatus(slotNum int) string {
	e.t.Helper()
	out := e.mustAPI("GET", "/api/v1/slots", nil, 200)
	for _, it := range out["slots"].([]any) {
		m := it.(map[string]any)
		if int(m["slot"].(float64)) == slotNum {
			s, _ := m["status"].(string)
			return s
		}
	}
	return ""
}

func (e *testEnv) waitSlotFree(slotNum int, timeout time.Duration) {
	e.t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if e.slotStatus(slotNum) == "free" {
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
	out := e.mustAPI("GET", "/api/v1/slots", nil, 200)
	e.t.Fatalf("slot %d not free within %v: %v", slotNum, timeout, out["slots"])
}

const mockPITemplate = `#!/usr/bin/env python3
import sys, os, json, time, subprocess, socket, glob

args = sys.argv[1:]
if '--version' in args:
    print('mock-pi 1.0.0')
    sys.exit(0)
if '--list-models' in args:
    print('provider        model                   context  max-out  thinking  images')
    print('openai  gpt-4.1-mini  1M       128K     yes       yes')
    sys.exit(0)

def val(flag, default=None):
    if flag in args:
        i = args.index(flag)
        if i + 1 < len(args):
            return args[i+1]
    return default

sid = val('--session-id', 'mock-session')
sdir = val('--session-dir', '/tmp')
model = val('--model', 'openai/gpt-4.1-mini')
thinking = val('--thinking', 'medium')
prompt = args[-1] if args else ''
provider, _, mid = model.partition('/')
role = os.environ.get('BUGFLOW_RUN_ROLE', 'worker')
root = os.environ.get('BUGFLOW_PROJECT_ROOT', '')
control = {}
try:
    with open(os.path.join(root, 'mock-control.json')) as f:
        control = json.load(f)
except Exception:
    pass
os.makedirs(sdir, exist_ok=True)

text = ''
if role == 'analyst':
    mode = control.get('analyst_mode', 'plan')
    if mode == 'questions':
        text = "需要确认以下问题：\n1. 权限限制是否仅针对项目成员？\n2. 管理员是否需要例外？\n请人工补充后再制定计划。"
    else:
        text = "根据现有信息更新计划如下：\n\n{BT}bugflow-plan\n# 修复计划（正式版）\n1. 修改 repo_backend/app.txt 内容为 fixed\n2. 运行测试并启动预览服务\n{BT}"
else:
    mode = control.get('worker_mode', 'ready')
    if mode == 'sleep':
        time.sleep(20)
    wt = os.environ.get('BUGFLOW_WORKTREE', '')
    commit_msg = os.environ.get('BUGFLOW_COMMIT_MSG', 'fix：0 test')
    preview_port = int(os.environ.get('BUGFLOW_PREVIEW_PORT', '0') or 0)
    backend_port = int(os.environ.get('BUGFLOW_BACKEND_PORT', '0') or 0)
    preview_url = os.environ.get('BUGFLOW_PREVIEW_URL', '')
    db = os.environ.get('BUGFLOW_DB', '')
    repo = os.path.join(wt, 'repo_backend')
    with open(os.path.join(repo, 'app.txt'), 'w') as f:
        f.write('fixed by worker at %s\n' % time.time())
    subprocess.run(['git', '-C', repo, 'add', '.'], check=True, stdout=subprocess.DEVNULL)
    subprocess.run(['git', '-C', repo, '-c', 'user.name=Worker', '-c', 'user.email=worker@example.com', 'commit', '--allow-empty', '-m', commit_msg], check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    pidfile = os.path.join(wt, '.preview.pid')
    running = False
    try:
        pid = int(open(pidfile).read().strip())
        os.kill(pid, 0)
        running = True
    except Exception:
        pass
    if not running and preview_port > 0:
        script = os.path.join(root, 'scripts', 'preview.py')
        p = subprocess.Popen([sys.executable, script, str(preview_port)], start_new_session=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        with open(pidfile, 'w') as f:
            f.write(str(p.pid))
        for _ in range(60):
            try:
                s = socket.create_connection(('127.0.0.1', preview_port), 0.2)
                s.close()
                break
            except Exception:
                time.sleep(0.1)
    evdir = os.environ.get('BUGFLOW_EVIDENCE_DIR', '')
    if evdir:
        os.makedirs(os.path.join(evdir, 'qa'), exist_ok=True)
        with open(os.path.join(evdir, 'qa', 'result.md'), 'w') as f:
            f.write('# 验收材料\n\n- bug: ' + os.environ.get('BUGFLOW_BUG_ID', '') + '\n- tests: fixture smoke ok\n')
    if mode == 'needs_input_once':
        result = {'status': 'needs_input', 'summary': '需要确认默认行为', 'preview_url': preview_url, 'ports': [preview_port, backend_port], 'db_name': db, 'tests': [], 'questions': ['是否所有项目成员都受限？']}
        control['worker_mode'] = 'ready'
        try:
            with open(os.path.join(root, 'mock-control.json'), 'w') as f:
                json.dump(control, f)
        except Exception:
            pass
    else:
        result = {'status': 'ready_for_acceptance', 'summary': '修复完成并验证', 'preview_url': preview_url, 'ports': [preview_port, backend_port], 'db_name': db, 'tests': ['fixture smoke ok'], 'questions': []}
    text = "已完成修改并提交。\n\n{BT}bugflow-result\n" + json.dumps(result, ensure_ascii=False) + "\n{BT}"

now = time.strftime('%Y-%m-%dT%H:%M:%S.000Z', time.gmtime())
path = os.path.join(sdir, 'mock-%d-%s.jsonl' % (int(time.time() * 1000), sid))
with open(path, 'w') as f:
    f.write(json.dumps({'type': 'session', 'version': 3, 'id': sid, 'timestamp': now, 'cwd': os.getcwd()}) + '\n')
    f.write(json.dumps({'type': 'model_change', 'id': 'm1', 'parentId': None, 'timestamp': now, 'provider': provider, 'modelId': mid}) + '\n')
    f.write(json.dumps({'type': 'thinking_level_change', 'id': 't1', 'parentId': 'm1', 'timestamp': now, 'thinkingLevel': thinking}) + '\n')
    f.write(json.dumps({'type': 'message', 'id': 'a1', 'parentId': 't1', 'timestamp': now, 'message': {'role': 'assistant', 'provider': provider, 'model': mid, 'responseModel': mid, 'thinkingLevel': thinking, 'stopReason': 'stop', 'content': [{'type': 'text', 'text': text}]}}, ensure_ascii=False) + '\n')

def emit(o):
    print(json.dumps(o, ensure_ascii=False), flush=True)

emit({'type': 'session', 'version': 3, 'id': sid, 'timestamp': now, 'cwd': os.getcwd()})
emit({'type': 'agent_start'})
emit({'type': 'turn_start'})
emit({'type': 'message_update', 'assistantMessageEvent': {'type': 'text_delta', 'contentIndex': 0, 'delta': text[:20]}})
emit({'type': 'message_end', 'message': {'role': 'assistant', 'provider': provider, 'model': mid, 'responseModel': mid, 'thinkingLevel': thinking, 'stopReason': 'stop', 'content': [{'type': 'text', 'text': text}]}})
emit({'type': 'agent_end', 'messages': []})
emit({'type': 'agent_settled', 'aborted': False})
`

func TestSandboxEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not available")
	}
	dir := t.TempDir()
	root := filepath.Join(dir, "project")
	scripts := filepath.Join(root, "scripts")
	dataDir := filepath.Join(dir, "data")
	mockScript := filepath.Join(dir, "bin", "mock-pi")

	// --- fixture repositories with bare origins ---
	repos := []string{"repo_backend", "repo_frontend"}
	for _, repo := range repos {
		remote := filepath.Join(dir, "origins", repo+".git")
		run(t, dir, "git", "init", "--bare", remote)
		local := filepath.Join(root, repo)
		run(t, dir, "git", "init", "-b", "master", local)
		run(t, local, "git", "config", "user.email", "fixture@example.com")
		run(t, local, "git", "config", "user.name", "Fixture")
		writeFile(t, filepath.Join(local, "app.txt"), "initial\n", 0o644)
		run(t, local, "git", "add", ".")
		run(t, local, "git", "commit", "-m", "init")
		run(t, local, "git", "remote", "add", "origin", remote)
		run(t, local, "git", "push", "-u", "origin", "master")
	}

	// --- fixture adapter scripts ---
	writeFile(t, mockScript, strings.ReplaceAll(mockPITemplate, "{BT}", "```"), 0o755)
	writeFile(t, filepath.Join(scripts, "preview.py"), `import sys, http.server, socketserver
port = int(sys.argv[1])
class H(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.send_header('Content-Type', 'text/html; charset=utf-8')
        self.end_headers()
        self.wfile.write(b'<h1>BugFlow fixture preview ok</h1>')
    def log_message(self, *a):
        pass
socketserver.TCPServer.allow_reuse_address = True
with socketserver.TCPServer(('0.0.0.0', port), H) as s:
    s.serve_forever()
`, 0o644)
	writeFile(t, filepath.Join(scripts, "fixture-create.sh"), `#!/usr/bin/env bash
set -euo pipefail
slug="$1"; slot="$2"; db="$3"; branch="$4"; worktree="$5"; root="$6"; title="${7:-}"
mkdir -p "$worktree"
for repo in repo_backend repo_frontend; do
  git -C "$root/$repo" worktree add -b "$branch" "$worktree/$repo" master >/dev/null 2>&1
done
printf '{"slug":"%s","slot":%s,"db":"%s","branch":"%s","title":"%s"}\n' "$slug" "$slot" "$db" "$branch" "$title" > "$worktree/.fixture-meta.json"
echo "created $slug on slot $slot"
`, 0o755)
	writeFile(t, filepath.Join(scripts, "fixture-stop.sh"), `#!/usr/bin/env bash
set -uo pipefail
wt="${1:-}"
[ -f "$wt/.preview.pid" ] || exit 0
pid=$(cat "$wt/.preview.pid" 2>/dev/null || true)
if [ -n "${pid:-}" ]; then
  kill "$pid" 2>/dev/null || true
  sleep 0.3
  kill -9 "$pid" 2>/dev/null || true
fi
rm -f "$wt/.preview.pid"
exit 0
`, 0o755)
	writeFile(t, filepath.Join(scripts, "fixture-db.sh"), `#!/usr/bin/env bash
set -euo pipefail
db="$1"; log="$2"
echo "dropped:$db" >> "$log"
`, 0o755)
	writeFile(t, filepath.Join(scripts, "fixture-cleanup.sh"), `#!/usr/bin/env bash
set -uo pipefail
wt="$1"; root="$2"; branch="$3"; slug="$4"
for repo in repo_backend repo_frontend; do
  git -C "$root/$repo" worktree remove --force "$wt/$repo" >/dev/null 2>&1 || true
done
rm -rf "$wt"
exit 0
`, 0o755)
	writeFile(t, filepath.Join(root, "mock-control.json"), `{"analyst_mode":"questions","worker_mode":"ready"}`, 0o644)

	// --- fake ZenTao server ---
	ztPassword := "s3cret-pass"
	ztBugs := []struct {
		ID    int
		Title string
	}{
		{9001, "测试 Bug 9001 资料权限"},
		{9002, "测试 Bug 9002 模糊需求"},
		{9003, "测试 Bug 9003 待补充流程"},
		{9004, "测试 Bug 9004 终止重试"},
	}
	ztSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case r.Method == http.MethodGet && q.Get("m") == "user" && q.Get("f") == "login":
			fmt.Fprint(w, `<form><input type="hidden" name='verifyRand' value='424242'></form>`)
		case r.Method == http.MethodPost && q.Get("m") == "user" && q.Get("f") == "login":
			_ = r.ParseForm()
			h1 := md5.Sum([]byte(ztPassword))
			want := md5.Sum([]byte(hex.EncodeToString(h1[:]) + r.FormValue("verifyRand")))
			if r.FormValue("account") == "tester" && r.FormValue("password") == hex.EncodeToString(want[:]) {
				http.SetCookie(w, &http.Cookie{Name: "zentaosid", Value: "ok", Path: "/"})
				fmt.Fprint(w, `<script>self.location='/';</script>`)
				return
			}
			fmt.Fprint(w, `<script>alert('登录失败');</script>`)
		case q.Get("m") == "bug" && q.Get("f") == "browse":
			c, err := r.Cookie("zentaosid")
			if err != nil || c.Value != "ok" {
				fmt.Fprint(w, `<form action="/index.php?m=user&f=login"><input name='verifyRand' value='424242'></form>`)
				return
			}
			fmt.Fprint(w, `<div>recTotal=4&recPerPage=20</div><table>`)
			for _, b := range ztBugs {
				fmt.Fprintf(w, `<tr data-id='%d'>
<td class='c-severity'><span class='label-severity' data-severity='2' title='2'></span></td>
<td class='c-pri'><span class='label-pri label-pri-2' title='2'>2</span></td>
<td class='c-confirmed text-center'><span class='confirm0'>否</span></td>
<td class='c-title text-left' title='%s'><a href='/index.php?m=bug&f=view&bugID=%d'>%s</a></td>
<td class='c-status bug-active'><span class='status-bug status-active'>激活</span></td>
<td class='c-openedBy'>张三</td>
<td class='c-openedDate'>12-10 15:04</td>
<td class='c-assignedTo'><span title='测试用户'>测试用户</span></td>
<td class='c-deadline'>0000-00-00</td>
</tr>`, b.ID, b.Title, b.ID, b.Title)
			}
			fmt.Fprint(w, `</table>`)
		case q.Get("m") == "bug" && q.Get("f") == "view":
			c, err := r.Cookie("zentaosid")
			if err != nil || c.Value != "ok" {
				fmt.Fprint(w, `<form action="/index.php?m=user&f=login"><input name='verifyRand' value='424242'></form>`)
				return
			}
			id := q.Get("bugID")
			title := "测试 Bug " + id
			for _, b := range ztBugs {
				if fmt.Sprintf("%d", b.ID) == id {
					title = b.Title
				}
			}
			fmt.Fprintf(w, `<html><body>
<div class="page-title"><span class="label label-id">%s</span><span class="text" title="%s">%s</span></div>
<div class="detail"><div class="detail-title">重现步骤</div><div class="detail-content article-content">
<p class="stepTitle">[步骤]</p><p>打开页面后项目资料全部可见</p>
<p class="stepTitle">[结果]</p><p>未配置权限的成员看到所有资料</p>
<p class="stepTitle">[期望]</p><p>未配置权限时项目成员不可查看所有资料</p>
</div></div>
<div class="tab-pane active" id="legendBasicInfo"><table class="table table-data"><tbody>
<tr><th>所属产品</th><td>项目管理系统</td></tr>
<tr><th>所属模块</th><td>项目资料管理</td></tr>
<tr><th>严重程度</th><td><span class='label-severity' data-severity='2' title='2'></span></td></tr>
<tr><th>优先级</th><td><span class='label-pri label-pri-2' title='2'>2</span></td></tr>
<tr><th>Bug状态</th><td><span class='status-bug status-active'>激活</span></td></tr>
<tr><th>当前指派</th><td>测试用户 于 2026-12-10 15:04:45</td></tr>
<tr><th>截止日期</th><td>0000-00-00</td></tr>
</tbody></table></div>
<ol class='histories-list'><li>2026-12-10 15:04:45, 由 <strong>张三</strong> 创建。</li></ol>
</body></html>`, id, title, title)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ztSrv.Close()

	// --- credentials & config ---
	credPath := filepath.Join(dir, "zentao-cred")
	writeFile(t, credPath, "tester\n"+ztPassword+"\n", 0o600)
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dataDir, "zentao_cookie"), "zentaosid=ok\n", 0o600)
	adminPass := "admin-e2e-Pass!23"
	hash, err := bcrypt.GenerateFromPassword([]byte(adminPass), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dir, "config.yaml")
	cfgYAML := fmt.Sprintf(`server:
  listen: "127.0.0.1:0"
data_dir: %q
zentao_cred_file: %q
pi_bin: %q
omp_bin: %q
admin:
  username: admin
  password_hash: %q
session_secret: "e2e-session-secret-0123456789abcdef0123456789abcdef"
session_ttl_hours: 24
log_level: error
`, dataDir, credPath, mockScript, mockScript, string(hash))
	writeFile(t, cfgPath, cfgYAML, 0o600)
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(cfg.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	bus := events.New()
	sm, err := settings.New(st, bus)
	if err != nil {
		t.Fatal(err)
	}
	tk := ticket.New(st, bus)
	profiles := agent.NewService(st, cfg, bus)
	if err := profiles.SeedDefaults(); err != nil {
		t.Fatal(err)
	}
	plist, _ := st.ListProfiles()
	for _, p := range plist {
		p.Executable = mockScript
		if _, err := profiles.Update(p.ID, p, "test"); err != nil {
			t.Fatalf("update profile executable: %v", err)
		}
	}
	ls := lease.New(st, sm, bus, tk, nil)
	if err := ls.SyncSlotsFromSettings(); err != nil {
		t.Fatal(err)
	}
	au := auth.New(st, cfg)
	sy := syncer.New(st, cfg, sm, bus, tk, nil)
	rn := runner.New(st, cfg, sm, bus, profiles, tk, ls, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rn.Start(ctx)
	srv := api.NewServer(st, cfg, sm, bus, au, tk, rn, profiles, ls, sy, nil)
	httpSrv := httptest.NewServer(srv.Handler())
	defer httpSrv.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 20 * time.Second}
	env := &testEnv{t: t, dir: dir, root: root, baseURL: httpSrv.URL, client: client, st: st, sm: sm, runner: rn, leases: ls, profiles: profiles, cancel: cancel}

	// Unauthenticated API must be rejected; health is public.
	code, _ := env.api("GET", "/api/v1/tickets", nil)
	if code != 401 {
		t.Fatalf("expected 401 before login, got %d", code)
	}
	code, _ = env.api("GET", "/api/health", nil)
	if code != 200 {
		t.Fatalf("health should be public, got %d", code)
	}
	// Wrong login then correct login.
	code, _ = env.api("POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": "wrong"})
	if code != 401 {
		t.Fatalf("expected 401 for wrong password, got %d", code)
	}
	env.mustAPI("POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": adminPass}, 200)
	env.mustAPI("GET", "/api/v1/auth/me", nil, 200)

	// --- hot settings update via API ---
	ports := freePorts(t, 4)
	getSet := env.mustAPI("GET", "/api/v1/settings", nil, 200)
	rawSettings, _ := json.Marshal(getSet["settings"])
	var cfgSet settings.BusinessSettings
	if err := json.Unmarshal(rawSettings, &cfgSet); err != nil {
		t.Fatal(err)
	}
	ztURL, _ := neturl.Parse(ztSrv.URL)
	cfgSet.ZentaoScheme = ztURL.Scheme
	cfgSet.ZentaoHost = ztURL.Hostname()
	cfgSet.ZentaoPort = func() int { n, _ := strconv.Atoi(ztURL.Port()); return n }()
	cfgSet.ZentaoBaseURL = ztSrv.URL
	cfgSet.ZentaoSyncEnabled = false
	cfgSet.RuntimeMode = "legacy"
	cfgSet.ProjectRoot = root
	cfgSet.ProjectRepos = []string{"repo_backend", "repo_frontend"}
	cfgSet.DatabaseNameTemplate = "bugflow_{slug_underscored}"
	cfgSet.Slots = []settings.SlotDef{
		{Slot: 1, PreviewPort: ports[0], BackendPort: ports[1], Enabled: true},
		{Slot: 2, PreviewPort: ports[2], BackendPort: ports[3], Enabled: true},
	}
	cfgSet.WorkerMaxConcurrency = 2
	cfgSet.AnalystMaxConcurrency = 1
	cfgSet.WorkerTimeoutMinutes = 5
	cfgSet.AnalystTimeoutMinutes = 5
	cfgSet.PreviewHost = ""
	cfgSet.CommandTemplates = settings.CommandTemplates{
		WorktreeCreate:  []string{"{root}/scripts/fixture-create.sh", "{slug}", "{slot}", "{db}", "{branch}", "{worktree}", "{root}", "{bugTitle}"},
		WorktreeStop:    []string{"{root}/scripts/fixture-stop.sh", "{worktree}"},
		DBDelete:        []string{"{root}/scripts/fixture-db.sh", "{db}", "{root}/db-drops.log"},
		WorktreeCleanup: []string{"{root}/scripts/fixture-cleanup.sh", "{worktree}", "{root}", "{branch}", "{slug}"},
		CleanupMerged:   []string{},
		BranchDelete:    []string{"git", "-C", "{root}/{repo}", "branch", "-D", "{branch}"},
	}
	upd := env.mustAPI("PUT", "/api/v1/settings", cfgSet, 200)
	if len(upd["changed"].([]any)) == 0 {
		t.Fatal("expected settings change audit keys")
	}
	// Validation error returns structured JSON error.
	badSet := cfgSet
	badSet.WorkerMaxConcurrency = 5
	code, errBody := env.api("PUT", "/api/v1/settings", badSet)
	if code != 400 {
		t.Fatalf("expected 400 for invalid settings, got %d %v", code, errBody)
	}
	if _, ok := errBody["error"].(map[string]any); !ok {
		t.Fatal("error response must be {error:{code,message}}")
	}
	// Write API requires JSON content type.
	req, _ := http.NewRequest("POST", httpSrv.URL+"/api/v1/tickets/1/actions/cancel", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "text/plain")
	resp, _ := client.Do(req)
	if resp.StatusCode != 415 {
		t.Fatalf("expected 415 for non-JSON write, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// --- manual ZenTao sync ---
	syncOut := env.mustAPI("POST", "/api/v1/sync/run", map[string]any{}, 200)
	runObj := syncOut["run"].(map[string]any)
	if runObj["status"] != "success" || int(runObj["added"].(float64)) != 4 {
		t.Fatalf("unexpected sync result: %v", runObj)
	}
	listOut := env.mustAPI("GET", "/api/v1/tickets?page_size=100", nil, 200)
	if int(listOut["total"].(float64)) != 4 {
		t.Fatalf("expected 4 tickets, got %v", listOut["total"])
	}
	// Second sync is idempotent (no duplicates, no spurious updates).
	syncOut2 := env.mustAPI("POST", "/api/v1/sync/run", map[string]any{}, 200)
	runObj2 := syncOut2["run"].(map[string]any)
	if int(runObj2["added"].(float64)) != 0 || int(runObj2["updated"].(float64)) != 0 {
		t.Fatalf("second sync should be idempotent: %v", runObj2)
	}
	notifOut := env.mustAPI("GET", "/api/v1/notifications?unread=1", nil, 200)
	if int(notifOut["unread"].(float64)) < 4 {
		t.Fatalf("expected new bug notifications, got %v", notifOut["unread"])
	}
	env.mustAPI("POST", "/api/v1/notifications/read-all", map[string]any{}, 200)

	// ============ Flow A: clear -> direct dispatch -> accept -> merge -> cleanup ============
	ta := env.findTicketByBug(9001)
	detail := env.mustAPI("GET", "/api/v1/tickets/"+ta, nil, 200)
	desc := detail["ticket"].(map[string]any)["description_md"].(string)
	if !strings.Contains(desc, "[期望]") || !strings.Contains(desc, "不可查看所有资料") {
		t.Fatalf("description not extracted: %q", desc)
	}
	env.mustAPI("POST", "/api/v1/tickets/"+ta+"/actions/confirm-clear", map[string]any{"note": "需求清晰"}, 200)
	// Wait for worker to finish and reach awaiting_acceptance.
	outA := env.waitTicketStatus(ta, "awaiting_acceptance", 30*time.Second)
	tkA := outA["ticket"].(map[string]any)
	if tkA["preview_url"] == "" || strings.Contains(tkA["preview_url"].(string), "localhost") || strings.Contains(tkA["preview_url"].(string), "127.0.0.1") {
		t.Fatalf("invalid preview url: %v", tkA["preview_url"])
	}
	// Preview must really be reachable via LAN URL.
	noProxy := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 5 * time.Second}
	prevResp, err := noProxy.Get(tkA["preview_url"].(string))
	if err != nil {
		t.Fatalf("preview url not reachable %s: %v", tkA["preview_url"], err)
	}
	prevBody, _ := io.ReadAll(prevResp.Body)
	prevResp.Body.Close()
	if prevResp.StatusCode != 200 || !strings.Contains(string(prevBody), "BugFlow fixture preview ok") {
		t.Fatalf("preview response unexpected: %d %s", prevResp.StatusCode, string(prevBody))
	}
	// Verify run, verification details, and session file.
	runsA := outA["runs"].([]any)
	var workerRun map[string]any
	for _, r := range runsA {
		m := r.(map[string]any)
		if m["role"] == "worker" {
			workerRun = m
			break
		}
	}
	if workerRun == nil || workerRun["status"] != "completed" {
		t.Fatalf("worker run not completed: %v", workerRun)
	}
	if workerRun["verification_ok"] != true {
		t.Fatalf("verification not ok: %v", workerRun)
	}
	ver := workerRun["verification"].(map[string]any)
	if ver["ok"] != true || ver["resolved_model_is_fallback"] != false || ver["observed_model"] != "gpt-4.1-mini" || ver["observed_thinking"] != "max" {
		t.Fatalf("unexpected verification: %v", ver)
	}
	if workerRun["session_file"] == "" {
		t.Fatal("session file not recorded")
	}
	sessionResp, err := client.Get(fmt.Sprintf("%s/api/v1/runs/%.0f/session", httpSrv.URL, workerRun["id"].(float64)))
	if err != nil || sessionResp.StatusCode != 200 {
		t.Fatalf("session endpoint failed: %v", err)
	}
	sessionResp.Body.Close()
	logsOut := env.mustAPI("GET", fmt.Sprintf("/api/v1/runs/%.0f/logs", workerRun["id"].(float64)), nil, 200)
	if logsOut["final_text"] == "" {
		t.Fatal("run logs missing final text")
	}
	slotA := env.slotForTicket(ta)
	if slotA == nil {
		t.Fatal("slot not leased to ticket A")
	}
	slotAID := int(slotA["slot"].(float64))
	// Git info: commit exists with proper message.
	gitInfo := env.mustAPI("GET", "/api/v1/tickets/"+ta+"/git-info", nil, 200)
	reposInfo := gitInfo["repos"].([]any)
	commitsOK := false
	for _, ri := range reposInfo {
		m := ri.(map[string]any)
		if m["repo"] == "repo_backend" && int(m["ahead"].(float64)) >= 1 {
			commits := m["commits"].([]any)
			subj := commits[0].(map[string]any)["subject"].(string)
			if strings.HasPrefix(subj, "fix：9001 ") {
				commitsOK = true
			}
		}
	}
	if !commitsOK {
		t.Fatalf("commit info unexpected: %v", reposInfo)
	}
	// Accept -> merge + push -> merged -> cleanup frees slot.
	env.mustAPI("POST", "/api/v1/tickets/"+ta+"/actions/accept", map[string]any{"note": "验收通过"}, 200)
	outMerged := env.waitTicketStatus(ta, "merged", 30*time.Second)
	tkMerged := outMerged["ticket"].(map[string]any)
	deadline := time.Now().Add(20 * time.Second)
	for {
		cur := env.ticketDetail(ta)
		if cur["cleanup_status"] == "cleaned" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("cleanup did not complete: %v", cur["cleanup_status"])
		}
		time.Sleep(150 * time.Millisecond)
	}
	env.waitSlotFree(slotAID, 10*time.Second)
	// Ports are really free after cleanup.
	for _, p := range []int{ports[0], ports[1]} {
		ln, err := net.Listen("tcp", fmt.Sprintf(":%d", p))
		if err != nil {
			t.Fatalf("port %d still in use after cleanup: %v", p, err)
		}
		ln.Close()
	}
	// Worktree removed, branch deleted, remote has commit, evidence preserved.
	slugA, _ := tkMerged["slug"].(string)
	if !regexp.MustCompile(`^bug-[0-9]+-[a-z0-9-]+$`).MatchString(slugA) || len(slugA) > 80 {
		t.Fatalf("generated slug must satisfy accepted-bug cleanup contract: %q", slugA)
	}
	expectedDB := "bugflow_" + strings.ReplaceAll(slugA, "-", "_")
	worktreeA, _ := tkMerged["worktree"].(string)
	if _, err := os.Stat(worktreeA); err == nil {
		t.Fatalf("worktree still exists: %s", worktreeA)
	}
	for _, repo := range repos {
		out, _ := exec.Command("git", "-C", filepath.Join(root, repo), "branch", "--list", "feat/"+slugA).CombinedOutput()
		if strings.TrimSpace(string(out)) != "" {
			t.Fatalf("branch feat/%s still exists in %s", slugA, repo)
		}
	}
	remoteLog := run(t, dir, "git", "-C", filepath.Join(dir, "origins", "repo_backend.git"), "log", "--oneline", "master")
	if !strings.Contains(remoteLog, "fix：9001 ") {
		t.Fatalf("remote master missing fix commit: %s", remoteLog)
	}
	evidencePath := filepath.Join(root, ".workflow", "changes", slugA, "qa", "result.md")
	if _, err := os.Stat(evidencePath); err != nil {
		t.Fatalf("evidence material not preserved: %v", err)
	}
	acceptancePath := filepath.Join(root, ".workflow", "changes", slugA, "acceptance.md")
	if _, err := os.Stat(acceptancePath); err != nil {
		t.Fatalf("acceptance.md not preserved: %v", err)
	}
	dbLog, _ := os.ReadFile(filepath.Join(root, "db-drops.log"))
	if !strings.Contains(string(dbLog), "dropped:"+expectedDB) {
		t.Fatalf("db cleanup not executed for %s: %q", expectedDB, string(dbLog))
	}
	if tkMerged["branch"] != "feat/"+slugA || tkMerged["db_name"] != expectedDB {
		t.Fatalf("slug/branch/db naming mismatch: %v", tkMerged)
	}
	ms := tkMerged["merge_state"].(map[string]any)
	repoStates := ms["repos"].(map[string]any)
	beState := repoStates["repo_backend"].(map[string]any)
	if beState["pushed"] != true || beState["merged"] != true || beState["before_sha"] == beState["after_sha"] {
		t.Fatalf("merge state unexpected: %v", beState)
	}

	// ============ Flow B: clarification -> analyst -> plan versions -> approve -> reject -> cancel ============
	tb := env.findTicketByBug(9002)
	writeFile(t, filepath.Join(root, "mock-control.json"), `{"analyst_mode":"questions","worker_mode":"ready"}`, 0o644)
	outB := env.mustAPI("POST", "/api/v1/tickets/"+tb+"/actions/needs-clarification", map[string]any{"note": "描述含糊", "trigger_analyst": true}, 200)
	if outB["ticket"].(map[string]any)["status"] != "needs_clarification" {
		t.Fatalf("expected needs_clarification: %v", outB)
	}
	// Wait for analyst run to finish with questions.
	deadline = time.Now().Add(20 * time.Second)
	analystOK := false
	for time.Now().Before(deadline) {
		det := env.mustAPI("GET", "/api/v1/tickets/"+tb, nil, 200)
		msgs, _ := det["messages"].([]any)
		for _, m := range msgs {
			mm := m.(map[string]any)
			if mm["role"] == "analyst" && strings.Contains(mm["content"].(string), "需要确认以下问题") {
				analystOK = true
			}
		}
		if analystOK {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if !analystOK {
		t.Fatal("analyst questions not received")
	}
	// Human reply in discussion (without triggering analyst).
	env.mustAPI("POST", "/api/v1/tickets/"+tb+"/messages", map[string]any{"content": "仅针对项目成员，管理员例外", "trigger_analyst": false}, 200)
	// Save plan draft v1, edit it, then ask analyst to update plan -> v2.
	planOut := env.mustAPI("POST", "/api/v1/tickets/"+tb+"/plans", map[string]any{"content_md": "# 人工计划 v1\n- 修复权限过滤"}, 200)
	plan1 := planOut["plan"].(map[string]any)
	plan1ID := fmt.Sprintf("%.0f", plan1["id"].(float64))
	if int(plan1["version"].(float64)) != 1 {
		t.Fatalf("expected plan v1: %v", plan1)
	}
	if planOut["ticket"].(map[string]any)["status"] != "plan_review" {
		t.Fatalf("plan save should move to plan_review: %v", planOut["ticket"])
	}
	env.mustAPI("PUT", "/api/v1/tickets/"+tb+"/plans/"+plan1ID, map[string]any{"content_md": "# 人工计划 v1 修订\n- 增加管理员例外"}, 200)
	writeFile(t, filepath.Join(root, "mock-control.json"), `{"analyst_mode":"plan","worker_mode":"ready"}`, 0o644)
	env.mustAPI("POST", "/api/v1/tickets/"+tb+"/actions/trigger-analyst", map[string]any{"instruction": "请更新计划", "update_plan": true}, 200)
	deadline = time.Now().Add(20 * time.Second)
	var plan2 map[string]any
	for time.Now().Before(deadline) {
		det := env.mustAPI("GET", "/api/v1/tickets/"+tb, nil, 200)
		plans := det["plans"].([]any)
		if len(plans) >= 2 {
			for _, p := range plans {
				pm := p.(map[string]any)
				if int(pm["version"].(float64)) == 2 && pm["status"] == "draft" {
					plan2 = pm
				}
			}
		}
		if plan2 != nil {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if plan2 == nil {
		t.Fatal("analyst did not produce plan draft v2")
	}
	plan2ID := fmt.Sprintf("%.0f", plan2["id"].(float64))
	env.mustAPI("POST", "/api/v1/tickets/"+tb+"/plans/"+plan2ID+"/approve", map[string]any{"note": "批准计划"}, 200)
	env.waitTicketStatus(tb, "awaiting_acceptance", 30*time.Second)
	outBRuns := env.mustAPI("GET", "/api/v1/tickets/"+tb, nil, 200)
	// Reject -> same slot/worktree/session reused -> awaiting_acceptance again.
	slotB := env.slotForTicket(tb)
	if slotB == nil {
		t.Fatal("slot not leased to ticket B")
	}
	slotBID := int(slotB["slot"].(float64))
	env.mustAPI("POST", "/api/v1/tickets/"+tb+"/actions/reject", map[string]any{"feedback": "请补充测试说明"}, 200)
	env.waitTicketStatus(tb, "awaiting_acceptance", 30*time.Second)
	detB := env.mustAPI("GET", "/api/v1/tickets/"+tb, nil, 200)
	runsB := detB["runs"].([]any)
	workerKinds := []string{}
	for _, r := range runsB {
		m := r.(map[string]any)
		if m["role"] == "worker" {
			workerKinds = append(workerKinds, m["kind"].(string))
		}
	}
	hasFix := false
	for _, k := range workerKinds {
		if k == "worker_fix" {
			hasFix = true
		}
	}
	if !hasFix {
		t.Fatalf("expected worker_fix run, got %v", workerKinds)
	}
	slotB2 := env.slotForTicket(tb)
	if slotB2 == nil || int(slotB2["slot"].(float64)) != slotBID {
		t.Fatalf("reject should reuse same slot: before=%d after=%v", slotBID, slotB2)
	}
	_ = outBRuns
	// Cancel cleaned ticket.
	env.mustAPI("POST", "/api/v1/tickets/"+tb+"/actions/cancel", map[string]any{}, 200)
	env.waitTicketStatus(tb, "cancelled", 10*time.Second)
	env.waitSlotFree(slotBID, 15*time.Second)

	// ============ Flow C: needs_input -> human reply -> resume -> acceptance ============
	tc := env.findTicketByBug(9003)
	writeFile(t, filepath.Join(root, "mock-control.json"), `{"analyst_mode":"plan","worker_mode":"needs_input_once"}`, 0o644)
	env.mustAPI("POST", "/api/v1/tickets/"+tc+"/actions/confirm-clear", map[string]any{}, 200)
	env.waitTicketStatus(tc, "needs_input", 30*time.Second)
	detC := env.mustAPI("GET", "/api/v1/tickets/"+tc, nil, 200)
	foundQuestion := false
	for _, r := range detC["runs"].([]any) {
		m := r.(map[string]any)
		if m["role"] == "worker" && m["result"] != nil {
			res := m["result"].(map[string]any)
			if res["status"] == "needs_input" && len(res["questions"].([]any)) > 0 {
				foundQuestion = true
			}
		}
	}
	if !foundQuestion {
		t.Fatal("needs_input result questions not persisted")
	}
	// Human reply in thread automatically resumes worker.
	env.mustAPI("POST", "/api/v1/tickets/"+tc+"/messages", map[string]any{"content": "默认仅项目成员受限，管理员例外"}, 200)
	env.waitTicketStatus(tc, "awaiting_acceptance", 30*time.Second)
	// Cancel cleans up.
	slotC := env.slotForTicket(tc)
	if slotC == nil {
		t.Fatal("slot not leased to ticket C")
	}
	slotCID := int(slotC["slot"].(float64))
	env.mustAPI("POST", "/api/v1/tickets/"+tc+"/actions/cancel", map[string]any{}, 200)
	env.waitSlotFree(slotCID, 15*time.Second)

	// ============ Flow D: terminate running worker -> failed -> retry reuses lease ============
	td := env.findTicketByBug(9004)
	writeFile(t, filepath.Join(root, "mock-control.json"), `{"analyst_mode":"plan","worker_mode":"sleep"}`, 0o644)
	env.mustAPI("POST", "/api/v1/tickets/"+td+"/actions/confirm-clear", map[string]any{}, 200)
	env.waitTicketStatus(td, "running", 15*time.Second)
	slotD := env.slotForTicket(td)
	if slotD == nil {
		t.Fatal("slot not leased to ticket D")
	}
	slotDID := int(slotD["slot"].(float64))
	// Terminate Worker (process group kill).
	env.mustAPI("POST", "/api/v1/tickets/"+td+"/actions/terminate", map[string]any{}, 200)
	env.waitTicketStatus(td, "failed", 10*time.Second)
	detD := env.mustAPI("GET", "/api/v1/tickets/"+td, nil, 200)
	killed := false
	for _, r := range detD["runs"].([]any) {
		m := r.(map[string]any)
		if m["role"] == "worker" && m["status"] == "killed" {
			killed = true
		}
	}
	deadline = time.Now().Add(8 * time.Second)
	for !killed && time.Now().Before(deadline) {
		time.Sleep(150 * time.Millisecond)
		detD = env.mustAPI("GET", "/api/v1/tickets/"+td, nil, 200)
		for _, r := range detD["runs"].([]any) {
			m := r.(map[string]any)
			if m["role"] == "worker" && m["status"] == "killed" {
				killed = true
			}
		}
	}
	if !killed {
		t.Fatal("terminated worker run not marked killed")
	}
	// Retry reuses existing lease/slot and succeeds.
	writeFile(t, filepath.Join(root, "mock-control.json"), `{"analyst_mode":"plan","worker_mode":"ready"}`, 0o644)
	env.mustAPI("POST", "/api/v1/tickets/"+td+"/actions/retry", map[string]any{"mode": "worker"}, 200)
	env.waitTicketStatus(td, "awaiting_acceptance", 30*time.Second)
	slotD2 := env.slotForTicket(td)
	if slotD2 == nil || int(slotD2["slot"].(float64)) != slotDID {
		t.Fatalf("retry should reuse same slot: before=%d after=%v", slotDID, slotD2)
	}
	env.mustAPI("POST", "/api/v1/tickets/"+td+"/actions/cancel", map[string]any{}, 200)
	env.waitSlotFree(slotDID, 15*time.Second)

	// ============ Flow E: project registry alignment, no-capacity queue, recovery ============
	// External project worktree registers slot 1 without any listening port.
	writeFile(t, filepath.Join(root, ".worktrees", "registered-one", "module.yaml"), "slug: registered-one\nslot: 1\n", 0o644)
	slotRegOut := env.mustAPI("GET", "/api/v1/slots", nil, 200)
	var regSlot1, regSlot2 map[string]any
	for _, it := range slotRegOut["slots"].([]any) {
		m := it.(map[string]any)
		switch int(m["slot"].(float64)) {
		case 1:
			regSlot1 = m
		case 2:
			regSlot2 = m
		}
	}
	if regSlot1 == nil || regSlot1["status"] != "blocked" || regSlot1["external_owner"] != "registered-one" || !strings.Contains(fmt.Sprint(regSlot1["error"]), "registered-one") {
		t.Fatalf("slot 1 should be blocked by project registry: %v", regSlot1)
	}
	if regSlot2 == nil || regSlot2["status"] != "free" {
		t.Fatalf("slot 2 should be free: %v", regSlot2)
	}
	// Queued ticket must skip registered slot 1 and allocate slot 2.
	tk5 := &store.Ticket{ZentaoBugID: 9005, Title: "测试 Bug 9005 槽位登记对齐", Priority: 3, Severity: 3, Status: ticket.StatusQueued, Clarity: "clear", QueuedAt: store.Now()}
	if _, err := env.st.InsertTicket(tk5); err != nil {
		t.Fatal(err)
	}
	t5ID := fmt.Sprintf("%d", tk5.ID)
	out5 := env.waitTicketStatus(t5ID, "awaiting_acceptance", 30*time.Second)
	tk5Detail := out5["ticket"].(map[string]any)
	if int(tk5Detail["slot"].(float64)) != 2 || tk5Detail["last_error"] != "" {
		t.Fatalf("ticket 9005 should allocate slot 2 without failure: %v", tk5Detail)
	}
	env.mustAPI("POST", "/api/v1/tickets/"+t5ID+"/actions/cancel", map[string]any{}, 200)
	env.waitSlotFree(2, 15*time.Second)

	// Register slot 2 too: no free unregistered slot -> ticket stays queued, not failed.
	writeFile(t, filepath.Join(root, ".worktrees", "registered-two", "module.yaml"), "slug: registered-two\nslot: 2\n", 0o644)
	tk6 := &store.Ticket{ZentaoBugID: 9006, Title: "测试 Bug 9006 无容量排队", Priority: 3, Severity: 3, Status: ticket.StatusQueued, Clarity: "clear", QueuedAt: store.Now()}
	if _, err := env.st.InsertTicket(tk6); err != nil {
		t.Fatal(err)
	}
	t6ID := fmt.Sprintf("%d", tk6.ID)
	time.Sleep(1500 * time.Millisecond)
	det6 := env.ticketDetail(t6ID)
	if det6["status"] != "queued" || det6["slot"].(float64) != 0 || det6["last_error"] != "" {
		t.Fatalf("ticket 9006 should remain queued with no capacity: %v", det6)
	}
	// Removing external registration restores capacity; scheduler dispatches automatically.
	if err := os.RemoveAll(filepath.Join(root, ".worktrees", "registered-two")); err != nil {
		t.Fatal(err)
	}
	out6 := env.waitTicketStatus(t6ID, "awaiting_acceptance", 30*time.Second)
	tk6Detail := out6["ticket"].(map[string]any)
	if int(tk6Detail["slot"].(float64)) != 2 {
		t.Fatalf("ticket 9006 should recover on slot 2 after external registration removal: %v", tk6Detail)
	}
	env.mustAPI("POST", "/api/v1/tickets/"+t6ID+"/actions/cancel", map[string]any{}, 200)
	env.waitSlotFree(2, 15*time.Second)
	if err := os.RemoveAll(filepath.Join(root, ".worktrees", "registered-one")); err != nil {
		t.Fatal(err)
	}

	// Resource page should show no orphans and audit/lease history populated.
	slotsOut := env.mustAPI("GET", "/api/v1/slots", nil, 200)
	if len(slotsOut["history"].([]any)) == 0 {
		t.Fatal("lease history empty")
	}
	// Profile validation endpoint with mock runtime.
	profilesOut := env.mustAPI("GET", "/api/v1/profiles", nil, 200)
	pitems := profilesOut["items"].([]any)
	if len(pitems) < 3 {
		t.Fatalf("expected seed profiles, got %d", len(pitems))
	}
	workerProfileID := ""
	for _, it := range pitems {
		p := it.(map[string]any)
		if p["role"] == "worker" && p["runtime"] == "pi" {
			workerProfileID = fmt.Sprintf("%.0f", p["id"].(float64))
		}
	}
	valOut := env.mustAPI("POST", "/api/v1/profiles/"+workerProfileID+"/validate", map[string]any{}, 200)
	if valOut["result"].(map[string]any)["ok"] != true {
		t.Fatalf("profile validation failed: %v", valOut)
	}
	// Settings audit recorded.
	auditOut := env.mustAPI("GET", "/api/v1/settings/audit", nil, 200)
	if len(auditOut["items"].([]any)) == 0 {
		t.Fatal("settings audit empty")
	}
	// Logout invalidates session.
	env.mustAPI("POST", "/api/v1/auth/logout", map[string]any{}, 200)
	code, _ = env.api("GET", "/api/v1/tickets", nil)
	if code != 401 {
		t.Fatalf("expected 401 after logout, got %d", code)
	}
}
