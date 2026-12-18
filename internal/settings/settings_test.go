package settings_test

import (
	"path/filepath"
	"testing"

	"bugflow/internal/events"
	"bugflow/internal/settings"
	"bugflow/internal/store"
)

func TestDefaultsValidationAndHotUpdate(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	bus := events.New()
	ch, cancel := bus.Subscribe()
	defer cancel()
	m, err := settings.New(st, bus)
	if err != nil {
		t.Fatal(err)
	}
	def := m.Get()
	if def.ZentaoSyncIntervalMin != 10 || def.ZentaoProductID != 1 || def.ZentaoAssignedTo != "demo" || len(def.Slots) != 5 {
		t.Fatalf("unexpected defaults: %+v", def)
	}
	if def.Slots[0].PreviewPort != 8010 || def.Slots[0].BackendPort != 8011 || def.Slots[4].PreviewPort != 8050 {
		t.Fatalf("unexpected slot ports: %+v", def.Slots)
	}
	if def.CommitMessageTemplate != "fix：{bugID} {bugTitle}" {
		t.Errorf("commit template = %q", def.CommitMessageTemplate)
	}
	if len(def.CommandTemplates.WorktreeCreate) != 0 || len(def.CommandTemplates.WorktreeCleanup) != 0 {
		t.Errorf("default adapter commands should be empty (built-in generic adapter)")
	}
	if def.RuntimeMode != "container" || def.ProjectRoot != "/path/to/project" {
		t.Errorf("unexpected generic defaults: runtime=%q root=%q", def.RuntimeMode, def.ProjectRoot)
	}
	// Update hot.
	newCfg := m.Get()
	newCfg.ZentaoSyncIntervalMin = 3
	newCfg.WorkerMaxConcurrency = 2
	newCfg.ZentaoAssignedTo = "alice"
	upd, changed, err := m.Update(newCfg, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if upd.ZentaoSyncIntervalMin != 3 || upd.WorkerMaxConcurrency != 2 || upd.ZentaoAssignedTo != "alice" {
		t.Fatalf("update not applied: %+v", upd)
	}
	if len(changed) < 3 {
		t.Errorf("expected changed keys, got %v", changed)
	}
	if m.Get().ZentaoSyncIntervalMin != 3 {
		t.Error("hot get mismatch")
	}
	select {
	case ev := <-ch:
		if ev.Type != "settings.updated" {
			t.Errorf("unexpected event type %q", ev.Type)
		}
	default:
		t.Error("expected settings.updated event")
	}
	audit, _ := st.ListSettingsAudit(100)
	if len(audit) < 3 {
		t.Fatalf("expected audit rows, got %d", len(audit))
	}
	// Invalid values rejected without changing current settings.
	bad := m.Get()
	bad.WorkerMaxConcurrency = 6
	if _, _, err := m.Update(bad, "admin"); err == nil {
		t.Fatal("expected concurrency validation error")
	}
	bad2 := m.Get()
	bad2.Slots[0].PreviewPort = 8020
	if _, _, err := m.Update(bad2, "admin"); err == nil {
		t.Fatal("expected duplicate port validation error")
	}
	bad3 := m.Get()
	bad3.PreviewHost = "localhost"
	if _, _, err := m.Update(bad3, "admin"); err == nil {
		t.Fatal("expected localhost rejection")
	}
	bad4 := m.Get()
	bad4.CommitMessageTemplate = "no placeholder"
	if _, _, err := m.Update(bad4, "admin"); err == nil {
		t.Fatal("expected commit template validation error")
	}
	if m.Get().ZentaoSyncIntervalMin != 3 {
		t.Error("failed update must not mutate current settings")
	}
	// Persistence across reload.
	m2, err := settings.New(st, bus)
	if err != nil {
		t.Fatal(err)
	}
	if m2.Get().ZentaoAssignedTo != "alice" || m2.Get().WorkerMaxConcurrency != 2 {
		t.Fatalf("settings not persisted: %+v", m2.Get())
	}
	// Reset defaults.
	reset, _, err := m.Reset("admin")
	if err != nil {
		t.Fatal(err)
	}
	if reset.ZentaoSyncIntervalMin != 10 || reset.ZentaoAssignedTo != "demo" {
		t.Fatalf("reset failed: %+v", reset)
	}
}
