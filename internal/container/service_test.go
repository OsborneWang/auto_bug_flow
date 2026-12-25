package container

import (
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"bugflow/internal/store"
)

func TestResolveDockerBinFallbackToLocalBin(t *testing.T) {
	home := t.TempDir()
	binDir := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dockerPath := filepath.Join(binDir, "docker")
	if err := os.WriteFile(dockerPath, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("BUGFLOW_DOCKER_BIN", "")
	t.Setenv("PATH", "/usr/bin:/bin")

	if got := resolveDockerBin(); got != dockerPath {
		t.Fatalf("resolveDockerBin() = %q, want %q", got, dockerPath)
	}
}

func TestResolveDockerBinEnvOverride(t *testing.T) {
	t.Setenv("BUGFLOW_DOCKER_BIN", "/custom/docker")
	if got := resolveDockerBin(); got != "/custom/docker" {
		t.Fatalf("resolveDockerBin() = %q, want /custom/docker", got)
	}
}

func writeFakeDocker(t *testing.T, script string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "docker")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestStopExecutionPropagatesDockerFailure(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	bin := writeFakeDocker(t, `
if [ "$1" = "inspect" ]; then echo ""; exit 0; fi
if [ "$1" = "rm" ]; then echo "Cannot connect to docker daemon" >&2; exit 1; fi
exit 0
`)
	s := &Service{st: st, docker: bin}
	if err := s.StopExecution(17); err == nil || !strings.Contains(err.Error(), "停止执行容器") {
		t.Fatalf("expected StopExecution error, got %v", err)
	}
}

func TestStopExecutionSucceedsWhenContainerMissing(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	bin := writeFakeDocker(t, `
if [ "$1" = "inspect" ]; then echo ""; exit 1; fi
if [ "$1" = "rm" ]; then echo "Error: No such container: bugflow-exec-t17"; exit 1; fi
exit 0
`)
	s := &Service{st: st, docker: bin}
	if err := s.StopExecution(17); err != nil {
		t.Fatalf("expected nil for missing container, got %v", err)
	}
}

func TestReconcileExecutionContainersRemovesOnlyOrphans(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Ticket 17: merged (terminal) -> should be removed.
	// Ticket 19: running with leased slot 1 -> must be kept.
	ids := map[int64]int64{}
	for _, tc := range []struct {
		bug    int
		status string
	}{{1701, "merged"}, {1901, "running"}} {
		tk := &store.Ticket{ZentaoBugID: tc.bug, Title: "t", Status: tc.status}
		id, err := st.InsertTicket(tk)
		if err != nil {
			t.Fatal(err)
		}
		ids[int64(tc.bug/100)] = id
	}
	mergedID, activeID := ids[17], ids[19]
	if err := st.SyncSlots([]store.SlotSeed{{Slot: 1, PreviewPort: 18010, BackendPort: 18011, Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ClaimSlot(1, activeID, "slug19", "/tmp/w19", "b19", "http://127.0.0.1:18010", "db19"); err != nil {
		t.Fatal(err)
	}

	logFile := filepath.Join(t.TempDir(), "rm.log")
	bin := writeFakeDocker(t, `
if [ "$1" = "ps" ]; then printf "bugflow-exec-t`+itoa(mergedID)+`\nbugflow-exec-t`+itoa(activeID)+`\n"; exit 0; fi
if [ "$1" = "inspect" ]; then echo ""; exit 1; fi
if [ "$1" = "rm" ]; then echo "$3" >> `+logFile+`; exit 0; fi
exit 0
`)
	s := &Service{st: st, docker: bin, logger: slog.Default()}
	s.ReconcileExecutionContainers()

	b, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	mergedName := "bugflow-exec-t" + itoa(mergedID)
	activeName := "bugflow-exec-t" + itoa(activeID)
	if !strings.Contains(got, mergedName) {
		t.Fatalf("orphan container for merged ticket was not removed: %q", got)
	}
	if strings.Contains(got, activeName) {
		t.Fatalf("active leased container must not be removed: %q", got)
	}
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }
