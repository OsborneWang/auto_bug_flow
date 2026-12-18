package lease_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"bugflow/internal/events"
	"bugflow/internal/lease"
	"bugflow/internal/settings"
	"bugflow/internal/store"
	"bugflow/internal/ticket"
)

func freePorts(t *testing.T, n int) []int {
	t.Helper()
	used := map[int]bool{}
	out := []int{}
	for len(out) < n {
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
		out = append(out, p)
	}
	return out
}

func writeTestFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

const defaultCreateScript = `#!/bin/sh
set -eu
slug="$1"; slot="$2"; db="$3"; branch="$4"; wt="$5"; fe="$6"; be="$7"
mkdir -p "$wt"
cat > "$wt/module.yaml" <<EOF
slug: $slug
slot: $slot
database: $db
ports:
  frontend: $fe
  backend: $be
EOF
echo "created $slug on slot $slot"
`

type leaseFixture struct {
	dir   string
	root  string
	st    *store.Store
	sm    *settings.Manager
	ls    *lease.Service
	ports []int
}

func setupLease(t *testing.T, nSlots int, root, createScript string) *leaseFixture {
	t.Helper()
	if root == "" {
		root = filepath.Join(t.TempDir(), "project")
	}
	if err := os.MkdirAll(filepath.Join(root, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if createScript == "" {
		createScript = defaultCreateScript
	}
	writeTestFile(t, filepath.Join(root, "scripts", "create.sh"), createScript, 0o755)
	writeTestFile(t, filepath.Join(root, "scripts", "cleanup.sh"), `#!/bin/sh
set -eu
wt="$1"; root="$2"
rm -rf "$wt"
echo "cleanup:$wt" >> "$root/cleanup.log"
`, 0o755)
	writeTestFile(t, filepath.Join(root, "scripts", "db.sh"), `#!/bin/sh
set -eu
echo "drop:$1" >> "$2"
`, 0o755)

	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "lease.db"))
	if err != nil {
		t.Fatal(err)
	}
	bus := events.New()
	sm, err := settings.New(st, bus)
	if err != nil {
		t.Fatal(err)
	}
	ports := freePorts(t, nSlots*2)
	cfg := sm.Get()
	cfg.RuntimeMode = "legacy"
	cfg.ProjectRoot = root
	cfg.ProjectRepos = []string{"repo_backend", "repo_frontend"}
	cfg.WorktreeDirTemplate = "{root}/.worktrees/{slug}"
	cfg.PreviewHost = "192.0.2.10"
	cfg.WorkerMaxConcurrency = nSlots
	cfg.Slots = make([]settings.SlotDef, 0, nSlots)
	for i := 0; i < nSlots; i++ {
		cfg.Slots = append(cfg.Slots, settings.SlotDef{Slot: i + 1, PreviewPort: ports[i*2], BackendPort: ports[i*2+1], Enabled: true})
	}
	cfg.CommandTemplates = settings.CommandTemplates{
		WorktreeCreate:  []string{"{root}/scripts/create.sh", "{slug}", "{slot}", "{db}", "{branch}", "{worktree}", "{preview_port}", "{backend_port}"},
		DBDelete:        []string{"{root}/scripts/db.sh", "{db}", "{root}/db-drops.log"},
		WorktreeCleanup: []string{"{root}/scripts/cleanup.sh", "{worktree}", "{root}"},
	}
	if _, _, err := sm.Update(cfg, "test"); err != nil {
		t.Fatal(err)
	}
	tk := ticket.New(st, bus)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ls := lease.New(st, sm, bus, tk, logger)
	if err := ls.SyncSlotsFromSettings(); err != nil {
		t.Fatal(err)
	}
	return &leaseFixture{dir: dir, root: root, st: st, sm: sm, ls: ls, ports: ports}
}

func createQueuedTicket(t *testing.T, st *store.Store, bugID int) *store.Ticket {
	t.Helper()
	now := store.Now()
	tk := &store.Ticket{
		ZentaoBugID: bugID,
		Title:       fmt.Sprintf("测试 Bug %d", bugID),
		Priority:    3,
		Severity:    3,
		Status:      ticket.StatusQueued,
		Clarity:     "clear",
		QueuedAt:    now,
	}
	if _, err := st.InsertTicket(tk); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetTicket(tk.ID)
	if err != nil || got == nil {
		t.Fatalf("reload ticket: %v %v", got, err)
	}
	return got
}

func writeModuleYAML(t *testing.T, root, slug string, slot int, fe, be int, db string) string {
	t.Helper()
	path := filepath.Join(root, ".worktrees", slug, "module.yaml")
	content := fmt.Sprintf("slug: %s\nslot: %d\ndatabase: %s\nports:\n  frontend: %d\n  backend: %d\n", slug, slot, db, fe, be)
	writeTestFile(t, path, content, 0o644)
	return path
}

func TestConcurrentSlotClaimAndRelease(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "lease.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	bus := events.New()
	sm, err := settings.New(st, bus)
	if err != nil {
		t.Fatal(err)
	}
	ports := freePorts(t, 4)
	cfg := sm.Get()
	cfg.ProjectRoot = t.TempDir()
	cfg.Slots = []settings.SlotDef{
		{Slot: 1, PreviewPort: ports[0], BackendPort: ports[1], Enabled: true},
		{Slot: 2, PreviewPort: ports[2], BackendPort: ports[3], Enabled: true},
	}
	cfg.WorkerMaxConcurrency = 2
	if _, _, err := sm.Update(cfg, "test"); err != nil {
		t.Fatal(err)
	}
	tk := ticket.New(st, bus)
	ls := lease.New(st, sm, bus, tk, nil)
	if err := ls.SyncSlotsFromSettings(); err != nil {
		t.Fatal(err)
	}

	// 20 goroutines race to claim the same slot: exactly one must win.
	var wins int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sl, err := st.ClaimSlot(1, int64(i+1), fmt.Sprintf("bug-%d", i+1), "/tmp/wt", "feat/x", "http://192.0.2.10:1", "db")
			if err == nil && sl != nil {
				atomic.AddInt32(&wins, 1)
			}
		}(i)
	}
	wg.Wait()
	if wins != 1 {
		t.Fatalf("expected exactly 1 winner for slot 1, got %d", wins)
	}
	sl2, err := st.ClaimSlot(2, 100, "bug-100", "/tmp/wt2", "feat/y", "http://192.0.2.10:2", "db2")
	if err != nil || sl2 == nil {
		t.Fatalf("slot 2 should be claimable: %v %v", sl2, err)
	}
	if _, err := st.ClaimSlot(2, 101, "bug-101", "/tmp/wt3", "feat/z", "", ""); err != nil {
		t.Fatal(err)
	}
	if again, _ := st.ClaimSlot(2, 102, "bug-102", "", "", "", ""); again != nil {
		t.Fatal("already leased slot must not be claimable")
	}
	if err := st.ReleaseSlot(2); err != nil {
		t.Fatal(err)
	}
	if sl, _ := st.GetSlot(2); sl == nil || sl.Status != "free" || sl.TicketID != 0 {
		t.Fatalf("slot not free after release: %+v", sl)
	}
	if re, err := st.ClaimSlot(2, 103, "bug-103", "", "", "", ""); err != nil || re == nil {
		t.Fatal("slot should be claimable after release")
	}
	_ = ls
}

func TestRefreshSlotHealthMarksBlockedPorts(t *testing.T) {
	fx := setupLease(t, 2, "", "")
	defer fx.st.Close()
	fx.ls.RefreshSlotHealth()
	if sl, _ := fx.st.GetSlot(1); sl.Status != "free" {
		t.Fatalf("expected free slot, got %s", sl.Status)
	}
	// Occupy slot 1's preview port for real.
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", fx.ports[0]))
	if err != nil {
		t.Skipf("cannot bind test port: %v", err)
	}
	fx.ls.RefreshSlotHealth()
	if sl, _ := fx.st.GetSlot(1); sl.Status != "blocked" || sl.Error == "" {
		t.Fatalf("expected blocked slot, got %+v", sl)
	}
	ln2, err := net.Listen("tcp", fmt.Sprintf(":%d", fx.ports[2]))
	if err != nil {
		t.Skipf("cannot bind test port 2: %v", err)
	}
	fx.ls.RefreshSlotHealth()
	if fx.ls.CanAllocate(1) {
		t.Fatal("expected no allocatable slot while both slots have blocked ports")
	}
	ln.Close()
	ln2.Close()
	fx.ls.RefreshSlotHealth()
	if sl, _ := fx.st.GetSlot(1); sl.Status != "free" {
		t.Fatalf("expected slot free after port release, got %+v", sl)
	}
	if !fx.ls.CanAllocate(1) {
		t.Fatal("expected capacity after port release")
	}
}

func TestAllocateSkipsProjectRegisteredSlot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "project")
	writeModuleYAML(t, root, "other", 1, 19010, 19011, "bugflow_other")
	fx := setupLease(t, 2, root, "")
	defer fx.st.Close()

	fx.ls.RefreshSlotHealth()
	sl1, _ := fx.st.GetSlot(1)
	if sl1.Status != "blocked" || !strings.Contains(sl1.Error, "项目槽位已被 other 占用") {
		t.Fatalf("slot 1 should be blocked by project registry: %+v", sl1)
	}
	sl2, _ := fx.st.GetSlot(2)
	if sl2.Status != "free" {
		t.Fatalf("slot 2 should stay free: %+v", sl2)
	}

	tk := createQueuedTicket(t, fx.st, 9101)
	alloc, err := fx.ls.AllocateAndPrepare(context.Background(), tk)
	if err != nil {
		t.Fatalf("allocate: %v", err)
	}
	if alloc.Slot != 2 {
		t.Fatalf("expected slot 2 (skipping registered slot 1), got %d", alloc.Slot)
	}
	if alloc.PreviewPort != fx.ports[2] || alloc.BackendPort != fx.ports[3] {
		t.Fatalf("allocation ports mismatch: %+v", alloc)
	}
	// Created module.yaml for our own slug must not block the lease.
	fx.ls.RefreshSlotHealth()
	sl2, _ = fx.st.GetSlot(2)
	if sl2.Status != "leased" || sl2.Slug != alloc.Slug {
		t.Fatalf("own lease should remain leased: %+v", sl2)
	}
	hist, _ := fx.st.ListLeaseHistory(2, 10)
	if len(hist) < 2 || hist[1].Action != "leased" || hist[0].Action != "prepared" {
		t.Fatalf("unexpected lease history: %+v", hist)
	}
}

func TestAllocateNoCapacityWhenAllSlotsRegistered(t *testing.T) {
	root := filepath.Join(t.TempDir(), "project")
	for i := 1; i <= 5; i++ {
		writeModuleYAML(t, root, fmt.Sprintf("other-%d", i), i, 19010+(i-1)*10, 19011+(i-1)*10, fmt.Sprintf("bugflow_other_%d", i))
	}
	fx := setupLease(t, 5, root, "")
	defer fx.st.Close()

	fx.ls.RefreshSlotHealth()
	for i := 1; i <= 5; i++ {
		sl, _ := fx.st.GetSlot(i)
		if sl.Status != "blocked" || !strings.Contains(sl.Error, fmt.Sprintf("other-%d", i)) {
			t.Fatalf("slot %d should be blocked by registry: %+v", i, sl)
		}
	}
	tk := createQueuedTicket(t, fx.st, 9102)
	if fx.ls.CanAllocate(tk.ID) {
		t.Fatal("expected no capacity while all slots are registered")
	}
	if _, err := fx.ls.AllocateAndPrepare(context.Background(), tk); !errors.Is(err, lease.ErrNoCapacity) {
		t.Fatalf("expected ErrNoCapacity, got %v", err)
	}
	cur, _ := fx.st.GetTicket(tk.ID)
	if cur.Status != ticket.StatusQueued || cur.Slot != 0 || cur.Slug != "" {
		t.Fatalf("ticket should remain queued with no lease: %+v", cur)
	}
	curSlots, _ := fx.st.ListSlots()
	for _, sl := range curSlots {
		if sl.TicketID != 0 || sl.Status == "leased" {
			t.Fatalf("no slot should be leased: %+v", sl)
		}
	}

	// Freeing one external registration restores capacity and allocation.
	if err := os.RemoveAll(filepath.Join(root, ".worktrees", "other-4")); err != nil {
		t.Fatal(err)
	}
	fx.ls.RefreshSlotHealth()
	if sl, _ := fx.st.GetSlot(4); sl.Status != "free" || sl.Error != "" {
		t.Fatalf("slot 4 should recover free after registration removed: %+v", sl)
	}
	if !fx.ls.CanAllocate(tk.ID) {
		t.Fatal("expected capacity after registration removal")
	}
	alloc, err := fx.ls.AllocateAndPrepare(context.Background(), tk)
	if err != nil {
		t.Fatalf("allocate after free: %v", err)
	}
	if alloc.Slot != 4 {
		t.Fatalf("expected slot 4 after cleanup, got %d", alloc.Slot)
	}
}

func TestRegistryToleratesCorruptAndMissingManifests(t *testing.T) {
	root := filepath.Join(t.TempDir(), "project")
	// Corrupt YAML.
	writeTestFile(t, filepath.Join(root, ".worktrees", "corrupt", "module.yaml"), "::: [not valid yaml\n\t-", 0o644)
	// Valid YAML but incomplete registration (missing slot).
	writeTestFile(t, filepath.Join(root, ".worktrees", "incomplete", "module.yaml"), "slug: incomplete\n", 0o644)
	// Directory without module.yaml.
	if err := os.MkdirAll(filepath.Join(root, ".worktrees", "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	fx := setupLease(t, 2, root, "")
	defer fx.st.Close()

	fx.ls.RefreshSlotHealth()
	for i := 1; i <= 2; i++ {
		if sl, _ := fx.st.GetSlot(i); sl.Status != "free" {
			t.Fatalf("slot %d should stay free despite corrupt/incomplete registry: %+v", i, sl)
		}
	}
	tk := createQueuedTicket(t, fx.st, 9103)
	alloc, err := fx.ls.AllocateAndPrepare(context.Background(), tk)
	if err != nil || alloc.Slot != 1 {
		t.Fatalf("expected allocation on slot 1 despite corrupt manifests: alloc=%+v err=%v", alloc, err)
	}
}

func TestOwnLeaseRegistrationDoesNotBlockReuse(t *testing.T) {
	fx := setupLease(t, 2, "", "")
	defer fx.st.Close()
	tk := createQueuedTicket(t, fx.st, 9001)

	first, err := fx.ls.AllocateAndPrepare(context.Background(), tk)
	if err != nil {
		t.Fatalf("first allocate: %v", err)
	}
	mf := filepath.Join(fx.root, ".worktrees", first.Slug, "module.yaml")
	if _, err := os.Stat(mf); err != nil {
		t.Fatalf("fixture should create own module.yaml: %v", err)
	}
	fx.ls.RefreshSlotHealth()
	sl, _ := fx.st.GetSlot(first.Slot)
	if sl.Status != "leased" || sl.TicketID != tk.ID {
		t.Fatalf("own registration must not block its lease: %+v", sl)
	}
	again, err := fx.ls.AllocateAndPrepare(context.Background(), tk)
	if err != nil {
		t.Fatalf("reuse allocate: %v", err)
	}
	if again.Slot != first.Slot || again.Slug != first.Slug {
		t.Fatalf("retry/reject should reuse own lease: first=%+v again=%+v", first, again)
	}
	fx.ls.RefreshSlotHealth()
	if sl, _ := fx.st.GetSlot(first.Slot); sl.Status != "leased" {
		t.Fatalf("own lease blocked after reuse refresh: %+v", sl)
	}
}

func TestExternalRegistrationRemovalRestoresFree(t *testing.T) {
	root := filepath.Join(t.TempDir(), "project")
	mf := writeModuleYAML(t, root, "external", 1, 19010, 19011, "bugflow_external")
	fx := setupLease(t, 2, root, "")
	defer fx.st.Close()

	fx.ls.RefreshSlotHealth()
	if sl, _ := fx.st.GetSlot(1); sl.Status != "blocked" || !strings.Contains(sl.Error, "external") {
		t.Fatalf("slot 1 should be blocked: %+v", sl)
	}
	if err := os.Remove(mf); err != nil {
		t.Fatal(err)
	}
	fx.ls.RefreshSlotHealth()
	sl, _ := fx.st.GetSlot(1)
	if sl.Status != "free" || sl.Error != "" {
		t.Fatalf("slot 1 should recover free after external cleanup: %+v", sl)
	}
}

func TestCreateEarlyFailureSkipsDestructiveRollback(t *testing.T) {
	root := filepath.Join(t.TempDir(), "project")
	failScript := `#!/bin/sh
echo "错误: 槽位 1 已被占用（用 scripts/slug slots 查看）" >&2
exit 1
`
	fx := setupLease(t, 2, root, failScript)
	defer fx.st.Close()
	tk := createQueuedTicket(t, fx.st, 9101)

	_, err := fx.ls.AllocateAndPrepare(context.Background(), tk)
	if err == nil {
		t.Fatal("expected create failure")
	}
	msg := err.Error()
	if !strings.Contains(msg, "创建工作区失败") || !strings.Contains(msg, "已被占用") {
		t.Fatalf("error should keep script cause: %s", msg)
	}
	if !strings.Contains(msg, "无需回滚") || strings.Contains(msg, "没有该 slug 的 module.yaml") || strings.Contains(msg, "db_delete失败") {
		t.Fatalf("early failure rollback message is misleading: %s", msg)
	}
	if _, statErr := os.Stat(filepath.Join(root, "db-drops.log")); statErr == nil {
		t.Fatal("db_delete should not run when no worktree/module.yaml was created")
	}
	if _, statErr := os.Stat(filepath.Join(root, "cleanup.log")); statErr == nil {
		t.Fatal("destructive cleanup should not run when no worktree/module.yaml was created")
	}

	sl1, _ := fx.st.GetSlot(1)
	if sl1.Status != "free" || sl1.TicketID != 0 || sl1.Slug != "" {
		t.Fatalf("slot 1 should be released cleanly: %+v", sl1)
	}
	cur, _ := fx.st.GetTicket(tk.ID)
	if cur.Slug != "" || cur.Branch != "" || cur.Worktree != "" || cur.DBName != "" || cur.Slot != 0 || cur.PreviewURL != "" {
		t.Fatalf("ticket lease fields not cleared: %+v", cur)
	}
	hist, _ := fx.st.ListLeaseHistory(1, 10)
	if len(hist) < 2 || hist[0].Action != "prepare_failed" {
		t.Fatalf("expected lease history prepare_failed: %+v", hist)
	}
	if !strings.Contains(hist[0].Detail, "无需回滚") || strings.Contains(hist[0].Detail, "db_delete") {
		t.Fatalf("lease history detail wrong: %s", hist[0].Detail)
	}
}

func TestCreateManifestMismatchRollsBack(t *testing.T) {
	root := filepath.Join(t.TempDir(), "project")
	mismatchScript := `#!/bin/sh
set -eu
slug="$1"; slot="$2"; db="$3"; branch="$4"; wt="$5"; fe="$6"; be="$7"
mkdir -p "$wt"
cat > "$wt/module.yaml" <<EOF
slug: $slug
slot: 5
database: $db
ports:
  frontend: $fe
  backend: $be
EOF
`
	fx := setupLease(t, 2, root, mismatchScript)
	defer fx.st.Close()
	tk := createQueuedTicket(t, fx.st, 9104)

	_, err := fx.ls.AllocateAndPrepare(context.Background(), tk)
	if err == nil || !strings.Contains(err.Error(), "module.yaml 不一致") {
		t.Fatalf("expected manifest mismatch error, got %v", err)
	}
	if !strings.Contains(err.Error(), "已回滚清理") {
		t.Fatalf("expected successful rollback summary: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "cleanup.log")); statErr != nil {
		t.Fatal("cleanup should run for partially created worktree")
	}
	if _, statErr := os.Stat(filepath.Join(root, "db-drops.log")); statErr != nil {
		t.Fatal("db_delete should run when module.yaml exists")
	}
	sl1, _ := fx.st.GetSlot(1)
	if sl1.Status != "free" || sl1.TicketID != 0 {
		t.Fatalf("slot should be released after rollback: %+v", sl1)
	}
	hist, _ := fx.st.ListLeaseHistory(1, 10)
	if len(hist) < 2 || hist[0].Action != "prepare_failed" || !strings.Contains(hist[0].Detail, "已回滚清理") {
		t.Fatalf("unexpected rollback history: %+v", hist)
	}
}
