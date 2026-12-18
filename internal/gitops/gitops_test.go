package gitops

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"bugflow/internal/settings"
)

func TestExpandTemplateAndCommitValidation(t *testing.T) {
	ph := Placeholders{"root": "/tmp/project", "slug": "bug-123", "slot": "2", "ports": "8020,8021", "db": "bugflow_bug_123", "bug_id": "123", "bugTitle": "修复：标题", "bugID": "123"}
	got := ExpandTemplate([]string{"{root}/scripts/slug", "create", "{slug}", "--slot", "{slot}", "--db", "{db}", "--desc", "{bugTitle}"}, ph)
	if len(got) != 9 || got[0] != "/tmp/project/scripts/slug" || got[4] != "2" || got[6] != "bugflow_bug_123" || got[8] != "修复：标题" {
		t.Fatalf("unexpected expansion: %#v", got)
	}
	tpl := "fix：{bugID} {bugTitle}"
	if err := CommitSubjectMatches(tpl, "fix：123 修复：标题", 123, "修复：标题"); err != nil {
		t.Errorf("matching subject rejected: %v", err)
	}
	if err := CommitSubjectMatches(tpl, "fix：123 其它标题", 123, "修复：标题"); err != nil {
		t.Errorf("template title should accept actual bug title variants: %v", err)
	}
	if err := CommitSubjectMatches(tpl, "fixed bug 123", 123, "修复：标题"); err == nil {
		t.Error("non-matching subject accepted")
	}
	if err := CommitSubjectMatches(tpl, "fix：124 修复：标题", 123, "修复：标题"); err == nil {
		t.Error("wrong bug id accepted")
	}
}

func TestPortInUseDetection(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if !PortInUse(port) {
		t.Error("expected occupied port to be detected")
	}
	ln.Close()
	if PortInUse(port) {
		t.Error("expected released port to be free")
	}
}

func TestChoosePreviewHostPrefersLANOverTunnels(t *testing.T) {
	for _, name := range []string{"tun0", "tailscale0", "virbr0", "docker0", "veth123", "wg0"} {
		if !isVirtualPreviewInterface(name) {
			t.Errorf("%s should be treated as virtual", name)
		}
	}
	for _, name := range []string{"br0", "eth0", "enp2s0", "wlan0"} {
		if isVirtualPreviewInterface(name) {
			t.Errorf("%s should not be treated as virtual", name)
		}
	}
	got := choosePreviewHost([]previewHostCandidate{
		{IP: "10.200.0.1", Private: true, Virtual: true, PointToPoint: true},
		{IP: "192.0.2.20", Private: true, Virtual: true, HasMAC: true},
		{IP: "192.0.2.10", Private: true, Virtual: false, DefaultRoute: true, HasMAC: true},
		{IP: "100.64.0.11", Private: true, Virtual: true},
	})
	if got != "192.0.2.10" {
		t.Fatalf("expected LAN address, got %q", got)
	}
	// Even if a VPN becomes the default route, a non-virtual LAN interface wins.
	got = choosePreviewHost([]previewHostCandidate{
		{IP: "10.200.0.1", Private: true, Virtual: true, DefaultRoute: true, PointToPoint: true},
		{IP: "192.0.2.10", Private: true, Virtual: false},
	})
	if got != "192.0.2.10" {
		t.Fatalf("expected non-virtual LAN address, got %q", got)
	}
}

func TestPreviewHostValidation(t *testing.T) {
	if err := ValidatePreviewURL("http://192.0.2.10:8020"); err != nil {
		t.Errorf("LAN url rejected: %v", err)
	}
	for _, bad := range []string{"http://localhost:8020", "http://127.0.0.1:8020", "ftp://192.0.2.10:1", ""} {
		if err := ValidatePreviewURL(bad); err == nil {
			t.Errorf("expected invalid preview url to be rejected: %q", bad)
		}
	}
	host, err := ResolvePreviewHost(settings.Default())
	if err != nil {
		t.Skipf("no LAN interface in this environment: %v", err)
	}
	if host == "localhost" || host == "127.0.0.1" {
		t.Errorf("resolved loopback host: %s", host)
	}
}

func runGitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestMergeAndPushAndConflictAbort(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir()
	root := filepath.Join(tmp, "project")
	remote := filepath.Join(tmp, "remote.git")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	runGitT(t, tmp, "init", "--bare", remote)
	repo := filepath.Join(root, "repo_a")
	runGitT(t, tmp, "init", "-b", "master", repo)
	runGitT(t, repo, "config", "user.email", "test@example.com")
	runGitT(t, repo, "config", "user.name", "Tester")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitT(t, repo, "add", ".")
	runGitT(t, repo, "commit", "-m", "init")
	runGitT(t, repo, "remote", "add", "origin", remote)
	runGitT(t, repo, "push", "-u", "origin", "master")

	// Create a feature worktree with one valid commit.
	wt := filepath.Join(root, ".worktrees", "bug-55")
	runGitT(t, repo, "worktree", "add", "-b", "feat/bug-55", filepath.Join(wt, "repo_a"), "master")
	wtRepo := filepath.Join(wt, "repo_a")
	if err := os.WriteFile(filepath.Join(wtRepo, "a.txt"), []byte("fixed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitT(t, wtRepo, "add", ".")
	runGitT(t, wtRepo, "commit", "-m", "fix：55 修复问题")

	s := settings.Default()
	s.ProjectRoot = root
	s.ProjectRepos = []string{"repo_a"}
	s.BaseBranch = "master"
	s.WorktreeDirTemplate = "{root}/.worktrees/{slug}"

	infos, err := CollectRepoInfos(context.Background(), s, wt, "feat/bug-55")
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != 1 || infos[0].Ahead != 1 || infos[0].Dirty || len(infos[0].Commits) != 1 {
		t.Fatalf("unexpected infos: %+v", infos)
	}
	if subj := LatestCommitSubject(infos[0]); subj != "fix：55 修复问题" {
		t.Errorf("subject = %q", subj)
	}
	if err := CommitSubjectMatches(s.CommitMessageTemplate, LatestCommitSubject(infos[0]), 55, "修复问题"); err != nil {
		t.Errorf("commit template mismatch: %v", err)
	}
	// Merge & push.
	ms := &MergeRepoState{}
	res := MergeAndPush(context.Background(), s, "repo_a", "feat/bug-55", "fix：55 修复问题", ms)
	if res.Error != "" || !res.Merged || !res.Pushed || res.BeforeSHA == res.AfterSHA {
		t.Fatalf("merge failed: %+v", res)
	}
	// Idempotent: second call skips because pushed.
	res2 := MergeAndPush(context.Background(), s, "repo_a", "feat/bug-55", "fix：55 修复问题", res)
	if res2.Error != "" || !res2.Skipped || !res2.Pushed {
		t.Fatalf("expected skipped push: %+v", res2)
	}
	// Remote contains merge commit.
	remoteLog := runGitT(t, remote, "log", "--oneline", "master")
	if !strings.Contains(remoteLog, "fix：55 修复问题") {
		t.Errorf("remote master missing merge: %s", remoteLog)
	}

	// Conflict scenario: create another branch changing same file from base and diverge main.
	runGitT(t, repo, "checkout", "master")
	wt2 := filepath.Join(root, ".worktrees", "bug-56")
	runGitT(t, repo, "worktree", "add", "-b", "feat/bug-56", filepath.Join(wt2, "repo_a"), "master")
	if err := os.WriteFile(filepath.Join(wt2, "repo_a", "a.txt"), []byte("branch change\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitT(t, filepath.Join(wt2, "repo_a"), "add", ".")
	runGitT(t, filepath.Join(wt2, "repo_a"), "commit", "-m", "fix：56 冲突改动")
	// Main changes the same file.
	runGitT(t, repo, "checkout", "master")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("main change\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitT(t, repo, "add", ".")
	runGitT(t, repo, "commit", "-m", "main change")
	resC := MergeAndPush(context.Background(), s, "repo_a", "feat/bug-56", "fix：56 冲突改动", &MergeRepoState{})
	if resC.Error == "" || !strings.Contains(resC.Error, "冲突") || resC.Merged || resC.Pushed {
		t.Fatalf("expected conflict abort: %+v", resC)
	}
	// Main repo must be clean and not in merging state after abort.
	status := runGitT(t, repo, "status", "--porcelain")
	if status != "" {
		t.Errorf("main repo not clean after conflict abort: %q", status)
	}
	if _, err := os.Stat(filepath.Join(repo, ".git", "MERGE_HEAD")); err == nil {
		t.Error("MERGE_HEAD should not exist after abort")
	}
	_ = fmt.Sprintf("")
}

func TestMergeAndPushSyncsRemoteBaseBeforeMerge(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir()
	root := filepath.Join(tmp, "project")
	remote := filepath.Join(tmp, "remote.git")
	other := filepath.Join(tmp, "other")
	_ = os.MkdirAll(root, 0o755)
	runGitT(t, tmp, "init", "--bare", remote)
	repo := filepath.Join(root, "repo_a")
	runGitT(t, tmp, "init", "-b", "master", repo)
	runGitT(t, repo, "config", "user.email", "test@example.com")
	runGitT(t, repo, "config", "user.name", "Tester")
	_ = os.WriteFile(filepath.Join(repo, "a.txt"), []byte("base\n"), 0o644)
	runGitT(t, repo, "add", ".")
	runGitT(t, repo, "commit", "-m", "init")
	runGitT(t, repo, "remote", "add", "origin", remote)
	runGitT(t, repo, "push", "-u", "origin", "master")

	// Another clone advances remote master before this ticket merges.
	runGitT(t, tmp, "clone", "-b", "master", remote, other)
	runGitT(t, other, "config", "user.email", "other@example.com")
	runGitT(t, other, "config", "user.name", "Other")
	_ = os.WriteFile(filepath.Join(other, "remote.txt"), []byte("remote advance\n"), 0o644)
	runGitT(t, other, "add", ".")
	runGitT(t, other, "commit", "-m", "remote advance")
	runGitT(t, other, "push", "origin", "master")

	wt := filepath.Join(root, ".worktrees", "bug-57")
	runGitT(t, repo, "worktree", "add", "-b", "feat/bug-57", filepath.Join(wt, "repo_a"), "master")
	wtRepo := filepath.Join(wt, "repo_a")
	_ = os.WriteFile(filepath.Join(wtRepo, "a.txt"), []byte("fixed\n"), 0o644)
	runGitT(t, wtRepo, "add", ".")
	runGitT(t, wtRepo, "commit", "-m", "fix：57 修复问题")

	s := settings.Default()
	s.ProjectRoot = root
	s.ProjectRepos = []string{"repo_a"}
	s.BaseBranch = "master"
	res := MergeAndPush(context.Background(), s, "repo_a", "feat/bug-57", "fix：57 修复问题", &MergeRepoState{})
	if res.Error != "" || !res.Merged || !res.Pushed {
		t.Fatalf("merge should sync remote before merging, got: %+v", res)
	}
	remoteLog := runGitT(t, remote, "log", "--oneline", "master")
	if !strings.Contains(remoteLog, "remote advance") || !strings.Contains(remoteLog, "fix：57 修复问题") {
		t.Fatalf("remote master missing remote advance or fix commit: %s", remoteLog)
	}
}

func TestMergeAndPushRetryMergedRepoIntegratesRemote(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir()
	root := filepath.Join(tmp, "project")
	remote := filepath.Join(tmp, "remote.git")
	other := filepath.Join(tmp, "other")
	_ = os.MkdirAll(root, 0o755)
	runGitT(t, tmp, "init", "--bare", remote)
	repo := filepath.Join(root, "repo_a")
	runGitT(t, tmp, "init", "-b", "master", repo)
	runGitT(t, repo, "config", "user.email", "test@example.com")
	runGitT(t, repo, "config", "user.name", "Tester")
	_ = os.WriteFile(filepath.Join(repo, "a.txt"), []byte("base\n"), 0o644)
	runGitT(t, repo, "add", ".")
	runGitT(t, repo, "commit", "-m", "init")
	baseSHA := runGitT(t, repo, "rev-parse", "HEAD")
	runGitT(t, repo, "remote", "add", "origin", remote)
	runGitT(t, repo, "push", "-u", "origin", "master")

	wt := filepath.Join(root, ".worktrees", "bug-59")
	runGitT(t, repo, "worktree", "add", "-b", "feat/bug-59", filepath.Join(wt, "repo_a"), "master")
	wtRepo := filepath.Join(wt, "repo_a")
	_ = os.WriteFile(filepath.Join(wtRepo, "a.txt"), []byte("fixed\n"), 0o644)
	runGitT(t, wtRepo, "add", ".")
	runGitT(t, wtRepo, "commit", "-m", "fix：59 修复问题")

	// Simulate a previous merge that succeeded locally but failed to push.
	runGitT(t, repo, "merge", "--no-ff", "feat/bug-59", "-m", "fix：59 修复问题")
	mergedSHA := runGitT(t, repo, "rev-parse", "HEAD")

	// Remote advances independently; retry must integrate it and then push.
	runGitT(t, tmp, "clone", "-b", "master", remote, other)
	runGitT(t, other, "config", "user.email", "other@example.com")
	runGitT(t, other, "config", "user.name", "Other")
	_ = os.WriteFile(filepath.Join(other, "remote.txt"), []byte("remote advance\n"), 0o644)
	runGitT(t, other, "add", ".")
	runGitT(t, other, "commit", "-m", "remote advance")
	runGitT(t, other, "push", "origin", "master")

	s := settings.Default()
	s.ProjectRoot = root
	s.ProjectRepos = []string{"repo_a"}
	s.BaseBranch = "master"
	prev := &MergeRepoState{Repo: "repo_a", Branch: "feat/bug-59", BeforeSHA: baseSHA, AfterSHA: mergedSHA, Merged: true, Pushed: false}
	res := MergeAndPush(context.Background(), s, "repo_a", "feat/bug-59", "fix：59 修复问题", prev)
	if res.Error != "" || !res.Merged || !res.Pushed {
		t.Fatalf("retry push after merged should integrate remote, got: %+v", res)
	}
	if res.AfterSHA == mergedSHA || res.AfterSHA == "" {
		t.Fatalf("AfterSHA should refresh after integrating remote, got %q", res.AfterSHA)
	}
	remoteLog := runGitT(t, remote, "log", "--oneline", "master")
	if !strings.Contains(remoteLog, "remote advance") || !strings.Contains(remoteLog, "fix：59 修复问题") {
		t.Fatalf("remote master missing integrated changes: %s", remoteLog)
	}
}

func TestReadProjectRegistryParsesAndTolerates(t *testing.T) {
	root := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".worktrees/a-owner/module.yaml", "slug: a-owner\ntier: standard\nslot: 1\ndatabase: bugflow_a\nports:\n  frontend: 19010\n  backend: 19011\n")
	write(".worktrees/corrupt/module.yaml", "::: [broken\n\t-")
	write(".worktrees/missing-slot/module.yaml", "slug: missing-slot\n")
	write(".worktrees/out-of-range/module.yaml", "slug: out-of-range\nslot: 9\n")
	write(".worktrees/b-dup/module.yaml", "slug: b-dup\nslot: 1\n")
	write(".worktrees/empty/README.txt", "no module")

	s := settings.Default()
	s.ProjectRoot = root
	s.WorktreeDirTemplate = "{root}/.worktrees/{slug}"
	snap := ReadProjectRegistry(s)
	reg, ok := snap.ForSlot(1)
	if !ok || reg.Slug != "a-owner" || reg.PreviewPort != 19010 || reg.BackendPort != 19011 || reg.DBName != "bugflow_a" {
		t.Fatalf("unexpected registration: ok=%v reg=%+v", ok, reg)
	}
	if len(snap.BySlot) != 1 {
		t.Fatalf("expected only one registered slot, got %+v", snap.BySlot)
	}
	if len(snap.Warnings) < 4 {
		t.Fatalf("expected warnings for corrupt/incomplete/invalid/duplicate files, got %v", snap.Warnings)
	}
	m, err := ParseModuleManifest(filepath.Join(root, ".worktrees", "a-owner", "module.yaml"))
	if err != nil || m.Slug != "a-owner" || m.Slot != 1 || m.Ports.Frontend != 19010 || m.Ports.Backend != 19011 || m.Database != "bugflow_a" {
		t.Fatalf("ParseModuleManifest unexpected: m=%+v err=%v", m, err)
	}
}

func TestBuiltinGenericWorkspaceCreateAndCleanup(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir()
	root := filepath.Join(tmp, "project")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, repo := range []string{"backend", "frontend"} {
		dir := filepath.Join(root, repo)
		runGitT(t, tmp, "init", "-b", "master", dir)
		runGitT(t, dir, "config", "user.email", "test@example.com")
		runGitT(t, dir, "config", "user.name", "Tester")
		if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(repo+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if repo == "frontend" {
			if err := os.MkdirAll(filepath.Join(dir, "node_modules"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		runGitT(t, dir, "add", ".")
		runGitT(t, dir, "commit", "-m", "init")
	}
	s := settings.Default()
	s.ProjectRoot = root
	s.ProjectRepos = []string{"backend", "frontend"}
	s.WorktreeDirTemplate = "{root}/.worktrees/{slug}"
	s.BaseBranch = "master"
	slug := "bug-10001-generic"
	branch := "feat/" + slug
	wt := filepath.Join(root, ".worktrees", slug)
	c := Context{Root: root, Slug: slug, Branch: branch, Worktree: wt, DBName: ""}
	res := CreateWorkspace(context.Background(), s, c)
	if res.ExitCode != 0 {
		t.Fatalf("builtin create failed: %+v", res)
	}
	for _, repo := range []string{"backend", "frontend"} {
		if _, err := os.Stat(filepath.Join(wt, repo)); err != nil {
			t.Fatalf("missing worktree repo %s: %v", repo, err)
		}
	}
	if _, err := os.Stat(filepath.Join(wt, "frontend", "node_modules")); err != nil {
		t.Fatalf("node_modules symlink missing: %v", err)
	}
	cres := CleanupWorkspace(context.Background(), s, c, false)
	if !cres.OK {
		t.Fatalf("builtin cleanup failed: %+v", cres)
	}
	if _, err := os.Stat(wt); err == nil {
		t.Fatalf("worktree still exists after cleanup")
	}
	for _, repo := range []string{"backend", "frontend"} {
		out := runGitT(t, filepath.Join(root, repo), "branch", "--list", branch)
		if strings.TrimSpace(out) != "" {
			t.Fatalf("branch still exists in %s: %s", repo, out)
		}
	}
}
