package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bugflow/internal/config"
)

// TestRealPiSmoke is an opt-in smoke test that runs the real Pi runtime with
// the shipped default Worker and Analyst profiles and verifies the actual JSONL
// evidence (model id, thinking level max, fallback=false equivalent).
//
// Run with: BUGFLOW_REAL_PI_SMOKE=1 go test ./internal/agent -run TestRealPiSmoke -v
func TestRealPiSmoke(t *testing.T) {
	if os.Getenv("BUGFLOW_REAL_PI_SMOKE") != "1" {
		t.Skip("set BUGFLOW_REAL_PI_SMOKE=1 to run the real Pi smoke test")
	}
	cfg := config.Default()
	if _, err := os.Stat(cfg.PiBin); err != nil {
		t.Skipf("pi binary not found at %s: %v", cfg.PiBin, err)
	}
	profiles := DefaultProfiles()
	for _, profile := range profiles {
		if profile.Runtime != "pi" {
			continue
		}
		t.Run(profile.Role, func(t *testing.T) {
			dir := t.TempDir()
			sessionDir := filepath.Join(dir, "sessions")
			sessionID := "smoke-" + profile.Role + "-1"
			svc := NewService(nil, cfg, nil)
			exe, args, env, err := svc.BuildCommand(profile, BuildOptions{
				SessionID:    sessionID,
				SessionDir:   sessionDir,
				Prompt:       "请只回答 1+1 的数值，不要调用任何工具，不要解释。",
				GlobalPrompt: "",
			})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, exe, args...)
			cmd.Dir = dir
			cmd.Env = env
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			if err := cmd.Run(); err != nil {
				t.Fatalf("pi run failed: %v\nstderr: %s", err, stderr.String())
			}
			parser := NewStreamParser(StreamCallbacks{})
			sc := bufio.NewScanner(&stdout)
			sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
			for sc.Scan() {
				parser.HandleLine(sc.Text())
			}
			// Locate session JSONL.
			var sessionFile string
			_ = filepath.WalkDir(sessionDir, func(path string, d os.DirEntry, err error) error {
				if err == nil && !d.IsDir() && strings.HasSuffix(d.Name(), ".jsonl") {
					if sessionFile == "" || strings.Contains(d.Name(), sessionID) {
						sessionFile = path
					}
				}
				return nil
			})
			if sessionFile == "" {
				t.Fatalf("session file not found in %s", sessionDir)
			}
			provider, model := SplitModel(profile.Model)
			ver := VerifyRun(VerifyInput{
				Runtime: profile.Runtime, ExpectedProvider: provider, ExpectedModel: model, ExpectedThinking: profile.Thinking,
				SessionID: sessionID, SessionFile: sessionFile, Parser: parser, Stderr: stderr.String(),
			})
			if !ver.OK {
				b, _ := json.MarshalIndent(ver, "", "  ")
				t.Fatalf("real Pi verification failed:\n%s\nstdout=%s\nstderr=%s", b, stdout.String(), stderr.String())
			}
			if ver.ObservedModel != model || ver.ObservedThinking != "max" || ver.ResolvedModelIsFallback {
				t.Fatalf("unexpected observations: %+v", ver)
			}
			t.Logf("REAL PI SMOKE OK profile=%s session=%s observed_model=%s/%s thinking=%s resolved_model_is_fallback=%v checks=%d final=%q",
				profile.Name, sessionFile, ver.ObservedProvider, ver.ObservedModel, ver.ObservedThinking, ver.ResolvedModelIsFallback, len(ver.Checks), strings.TrimSpace(parser.FinalText))
		})
	}
}
