-- 平台重构：项目适配器、工单关闭/失败阶段、助手会话、预览槽位与容器运行字段

CREATE TABLE IF NOT EXISTS projects (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  project_key TEXT NOT NULL UNIQUE,
  root_path TEXT NOT NULL,
  config TEXT NOT NULL DEFAULT '{}',
  is_default INTEGER NOT NULL DEFAULT 0,
  enabled INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS project_config_versions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  version INTEGER NOT NULL,
  config TEXT NOT NULL,
  created_by TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_project_config_versions ON project_config_versions(project_id, version);

CREATE TABLE IF NOT EXISTS assistant_sessions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  project_id INTEGER NOT NULL DEFAULT 1,
  ticket_id INTEGER NOT NULL DEFAULT 0,
  kind TEXT NOT NULL DEFAULT 'general',
  title TEXT NOT NULL DEFAULT '',
  pi_session_id TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'idle',
  context_json TEXT NOT NULL DEFAULT '{}',
  draft_config TEXT NOT NULL DEFAULT '',
  error TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_assistant_sessions_project ON assistant_sessions(project_id, id);

CREATE TABLE IF NOT EXISTS assistant_messages (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  session_id INTEGER NOT NULL REFERENCES assistant_sessions(id) ON DELETE CASCADE,
  role TEXT NOT NULL,
  content TEXT NOT NULL,
  meta TEXT NOT NULL DEFAULT '{}',
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_assistant_messages_session ON assistant_messages(session_id, id);

ALTER TABLE tickets ADD COLUMN project_id INTEGER NOT NULL DEFAULT 1;
ALTER TABLE tickets ADD COLUMN closed_at TEXT;
ALTER TABLE tickets ADD COLUMN closed_by TEXT NOT NULL DEFAULT '';
ALTER TABLE tickets ADD COLUMN closed_note TEXT NOT NULL DEFAULT '';
ALTER TABLE tickets ADD COLUMN failed_from_status TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_tickets_project ON tickets(project_id, status);

ALTER TABLE slots ADD COLUMN kind TEXT NOT NULL DEFAULT 'exec';

CREATE TABLE IF NOT EXISTS preview_slots (
  id INTEGER PRIMARY KEY,
  frontend_port INTEGER NOT NULL,
  backend_port INTEGER NOT NULL,
  enabled INTEGER NOT NULL DEFAULT 1,
  status TEXT NOT NULL DEFAULT 'free',
  ticket_id INTEGER NOT NULL DEFAULT 0,
  container_name TEXT NOT NULL DEFAULT '',
  preview_url TEXT NOT NULL DEFAULT '',
  pid INTEGER NOT NULL DEFAULT 0,
  error TEXT NOT NULL DEFAULT '',
  updated_at TEXT NOT NULL,
  created_at TEXT NOT NULL
);
