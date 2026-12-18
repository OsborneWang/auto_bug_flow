package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"bugflow/migrations"
)

// TimeLayout is the canonical timestamp format used across the database.
// It is UTC, millisecond precision, and lexicographically sortable.
const TimeLayout = "2006-01-02T15:04:05.000Z"

// Now returns the current UTC timestamp in canonical format.
func Now() string { return time.Now().UTC().Format(TimeLayout) }

// Store wraps the SQLite database.
type Store struct {
	db *sql.DB
}

// Open opens (and migrates) the SQLite database at path.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// A single connection keeps SQLite transactions deterministic and avoids
	// SQLITE_BUSY between writers in this small control-plane service.
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	_ = os.Chmod(path, 0o600)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.ensureDefaultProject(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying database.
func (s *Store) Close() error { return s.db.Close() }

// DB exposes the underlying handle for transactional helpers.
func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) migrate() error {
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		return err
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		return err
	}
	for _, name := range files {
		var n int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=?`, name).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		raw, err := migrations.FS.ReadFile(name)
		if err != nil {
			return err
		}
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(raw)); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %s: %w", name, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)`, name, Now()); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// ---- models ----

type Ticket struct {
	ID               int64  `json:"id"`
	ZentaoBugID      int    `json:"zentao_bug_id"`
	Title            string `json:"title"`
	Priority         int    `json:"priority"`
	Severity         int    `json:"severity"`
	Status           string `json:"status"`
	Clarity          string `json:"clarity"`
	ZentaoStatus     string `json:"zentao_status"`
	ZentaoGone       bool   `json:"zentao_gone"`
	ZentaoFlag       string `json:"zentao_flag"`
	AssignedTo       string `json:"assigned_to"`
	OpenedBy         string `json:"opened_by"`
	OpenedDate       string `json:"opened_date"`
	Deadline         string `json:"deadline"`
	SourceURL        string `json:"source_url"`
	DescriptionMD    string `json:"description_md"`
	RawSnapshot      string `json:"-"`
	ContentHash      string `json:"content_hash"`
	LastSyncedAt     string `json:"last_synced_at"`
	QueuedAt         string `json:"queued_at"`
	PlanApprovedID   int64  `json:"plan_approved_id"`
	AnalystSessionID string `json:"analyst_session_id"`
	WorkerSessionID  string `json:"worker_session_id"`
	Slug             string `json:"slug"`
	Branch           string `json:"branch"`
	Worktree         string `json:"worktree"`
	DBName           string `json:"db_name"`
	Slot             int    `json:"slot"`
	PreviewURL       string `json:"preview_url"`
	PortsJSON        string `json:"-"`
	LastFailureStage string `json:"last_failure_stage"`
	LastError        string `json:"last_error"`
	MergeStateJSON   string `json:"-"`
	CleanupStatus    string `json:"cleanup_status"`
	CleanupError     string `json:"cleanup_error"`
	CleanupAt        string `json:"cleanup_at"`
	MergedAt         string `json:"merged_at"`
	AcceptedBy       string `json:"accepted_by"`
	AcceptedAt       string `json:"accepted_at"`
	ProjectID        int64  `json:"project_id"`
	ClosedAt         string `json:"closed_at"`
	ClosedBy         string `json:"closed_by"`
	ClosedNote       string `json:"closed_note"`
	FailedFromStatus string `json:"failed_from_status"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

type TicketMessage struct {
	ID          int64        `json:"id"`
	TicketID    int64        `json:"ticket_id"`
	Role        string       `json:"role"`
	Content     string       `json:"content"`
	RunID       int64        `json:"run_id"`
	Kind        string       `json:"kind"`
	Meta        string       `json:"meta"`
	CreatedAt   string       `json:"created_at"`
	Attachments []Attachment `json:"attachments,omitempty"`
}

type Plan struct {
	ID         int64  `json:"id"`
	TicketID   int64  `json:"ticket_id"`
	Version    int    `json:"version"`
	ContentMD  string `json:"content_md"`
	Status     string `json:"status"`
	CreatedBy  string `json:"created_by"`
	ApprovedBy string `json:"approved_by"`
	ApprovedAt string `json:"approved_at"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

type Profile struct {
	ID             int64    `json:"id"`
	Name           string   `json:"name"`
	Role           string   `json:"role"`
	Runtime        string   `json:"runtime"`
	Executable     string   `json:"executable"`
	Model          string   `json:"model"`
	Thinking       string   `json:"thinking"`
	Tools          string   `json:"tools"`
	SystemPrompt   string   `json:"system_prompt"`
	AppendPrompt   string   `json:"append_prompt"`
	ExtraArgs      []string `json:"extra_args"`
	Enabled        bool     `json:"enabled"`
	IsDefault      bool     `json:"is_default"`
	CurrentVersion int      `json:"current_version"`
	CreatedAt      string   `json:"created_at"`
	UpdatedAt      string   `json:"updated_at"`
	// Runtime availability is computed by the agent service, not stored.
	Availability *RuntimeAvailability `json:"availability,omitempty"`
}

type RuntimeAvailability struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
	Path      string `json:"path,omitempty"`
	Version   string `json:"version,omitempty"`
}

type ProfileVersion struct {
	ID        int64  `json:"id"`
	ProfileID int64  `json:"profile_id"`
	Version   int    `json:"version"`
	Snapshot  string `json:"snapshot"`
	CreatedBy string `json:"created_by"`
	CreatedAt string `json:"created_at"`
}

type Run struct {
	ID               int64  `json:"id"`
	TicketID         int64  `json:"ticket_id"`
	Role             string `json:"role"`
	Kind             string `json:"kind"`
	ProfileID        int64  `json:"profile_id"`
	ProfileName      string `json:"profile_name"`
	ProfileSnapshot  string `json:"profile_snapshot"`
	SessionID        string `json:"session_id"`
	SessionFile      string `json:"session_file"`
	PID              int    `json:"pid"`
	PGID             int    `json:"pgid"`
	Status           string `json:"status"`
	ExitCode         int    `json:"exit_code"`
	Error            string `json:"error"`
	VerificationJSON string `json:"-"`
	VerificationOK   bool   `json:"verification_ok"`
	ResultJSON       string `json:"result_json"`
	ResultRaw        string `json:"result_raw"`
	ResultParseError string `json:"result_parse_error"`
	FinalText        string `json:"final_text"`
	PreviewURL       string `json:"preview_url"`
	PortsJSON        string `json:"-"`
	Worktree         string `json:"worktree"`
	Branch           string `json:"branch"`
	Slot             int    `json:"slot"`
	Prompt           string `json:"prompt"`
	EventsFile       string `json:"events_file"`
	LogFile          string `json:"log_file"`
	Orphan           bool   `json:"orphan"`
	StartedAt        string `json:"started_at"`
	EndedAt          string `json:"ended_at"`
	HeartbeatAt      string `json:"heartbeat_at"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

type Slot struct {
	Slot        int    `json:"slot"`
	Kind        string `json:"kind"`
	PreviewPort int    `json:"preview_port"`
	BackendPort int    `json:"backend_port"`
	Enabled     bool   `json:"enabled"`
	Status      string `json:"status"`
	TicketID    int64  `json:"ticket_id"`
	RunID       int64  `json:"run_id"`
	Slug        string `json:"slug"`
	Worktree    string `json:"worktree"`
	Branch      string `json:"branch"`
	PreviewURL  string `json:"preview_url"`
	DBName      string `json:"db_name"`
	PID         int    `json:"pid"`
	HeartbeatAt string `json:"heartbeat_at"`
	Error       string `json:"error"`
	UpdatedAt   string `json:"updated_at"`
	CreatedAt   string `json:"created_at"`
}

type LeaseHistory struct {
	ID          int64  `json:"id"`
	Slot        int    `json:"slot"`
	TicketID    int64  `json:"ticket_id"`
	RunID       int64  `json:"run_id"`
	Slug        string `json:"slug"`
	Worktree    string `json:"worktree"`
	Branch      string `json:"branch"`
	PreviewPort int    `json:"preview_port"`
	BackendPort int    `json:"backend_port"`
	DBName      string `json:"db_name"`
	Action      string `json:"action"`
	Detail      string `json:"detail"`
	CreatedAt   string `json:"created_at"`
}

type TicketEvent struct {
	ID        int64  `json:"id"`
	TicketID  int64  `json:"ticket_id"`
	Type      string `json:"type"`
	Message   string `json:"message"`
	Data      string `json:"data"`
	Actor     string `json:"actor"`
	CreatedAt string `json:"created_at"`
}

type Notification struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	TicketID  int64  `json:"ticket_id"`
	ReadAt    string `json:"read_at"`
	CreatedAt string `json:"created_at"`
}

type SyncRun struct {
	ID         int64  `json:"id"`
	Trigger    string `json:"trigger"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at"`
	Status     string `json:"status"`
	Added      int    `json:"added"`
	Updated    int    `json:"updated"`
	Errors     string `json:"errors"`
	Detail     string `json:"detail"`
}

type SettingsAudit struct {
	ID        int64  `json:"id"`
	Key       string `json:"key"`
	OldValue  string `json:"old_value"`
	NewValue  string `json:"new_value"`
	Action    string `json:"action"`
	Actor     string `json:"actor"`
	CreatedAt string `json:"created_at"`
}

type AuditLog struct {
	ID        int64  `json:"id"`
	Actor     string `json:"actor"`
	Action    string `json:"action"`
	Target    string `json:"target"`
	Detail    string `json:"detail"`
	IP        string `json:"ip"`
	CreatedAt string `json:"created_at"`
}

type LoginSession struct {
	ID         string `json:"id"`
	Username   string `json:"username"`
	CreatedAt  string `json:"created_at"`
	ExpiresAt  string `json:"expires_at"`
	RevokedAt  string `json:"revoked_at"`
	LastSeenAt string `json:"last_seen_at"`
	IP         string `json:"ip"`
	UserAgent  string `json:"user_agent"`
}

func nullStr(ns sql.NullString) string {
	if ns.Valid {
		return ns.String
	}
	return ""
}

func jsonString(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}
