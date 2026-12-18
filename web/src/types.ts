export interface Ticket {
  id: number
  zentao_bug_id: number
  title: string
  priority: number
  severity: number
  status: string
  clarity: string
  zentao_status: string
  zentao_gone: boolean
  zentao_flag: string
  assigned_to: string
  opened_by: string
  opened_date: string
  deadline: string
  source_url: string
  description_md: string
  raw_snapshot?: string
  content_hash: string
  last_synced_at: string
  queued_at: string
  plan_approved_id: number
  analyst_session_id: string
  worker_session_id: string
  slug: string
  branch: string
  worktree: string
  db_name: string
  slot: number
  preview_url: string
  ports: number[]
  last_failure_stage: string
  last_error: string
  merge_state?: any
  cleanup_status: string
  cleanup_error: string
  cleanup_at: string
  merged_at: string
  accepted_by: string
  accepted_at: string
  project_id: number
  closed_at: string
  closed_by: string
  closed_note: string
  failed_from_status: string
  created_at: string
  updated_at: string
}

export interface ProjectAdapterConfig {
  project_repos?: string[]
  worktree_dir_template?: string
  worktree_branch_prefix?: string
  base_branch?: string
  remote_name?: string
  database_name_template?: string
  commit_message_template?: string
  evidence_dir_template?: string
  command_templates?: Record<string, string[]>
  runtime_mode?: string
  container_image?: string
  container_internal_frontend_port?: number
  container_internal_backend_port?: number
  container_jar_path?: string
  container_dist_path?: string
  container_java_opts?: string
  container_memory_mb?: number
  container_db_host?: string
  container_db_port?: number
  container_db_user?: string
  container_db_password?: string
  container_redis_host?: string
  container_redis_port?: number
  redis_key_prefix_template?: string
  build_backend_command?: string[]
  build_frontend_command?: string[]
  worker_system_prompt?: string
  analyst_system_prompt?: string
  [key: string]: any
}

export interface Project {
  id: number
  name: string
  project_key: string
  root_path: string
  config: ProjectAdapterConfig
  is_default: boolean
  enabled: boolean
  created_at: string
  updated_at: string
}

export interface AssistantSession {
  id: number
  project_id: number
  ticket_id: number
  kind: string
  title: string
  pi_session_id: string
  status: string
  context_json: string
  draft_config: string
  draft_parsed?: any
  error: string
  created_at: string
  updated_at: string
}

export interface AssistantMessage {
  id: number
  session_id: number
  role: string
  content: string
  meta: string
  created_at: string
}

export interface PreviewSlot {
  id: number
  frontend_port: number
  backend_port: number
  enabled: boolean
  status: string
  ticket_id: number
  ticket?: { id: number; zentao_bug_id: number; title: string; status: string }
  container_name: string
  preview_url: string
  pid: number
  error: string
  updated_at: string
  created_at: string
}

export interface Attachment {
  id: number
  ticket_id: number
  message_id: number
  filename: string
  mime_type: string
  size_bytes: number
  url: string
  created_at: string
}

export interface TicketMessage {
  id: number
  ticket_id: number
  role: string
  content: string
  run_id: number
  kind: string
  meta: string
  created_at: string
  attachments?: Attachment[]
}

export interface Plan {
  id: number
  ticket_id: number
  version: number
  content_md: string
  status: string
  created_by: string
  approved_by: string
  approved_at: string
  created_at: string
  updated_at: string
}

export interface VerificationCheck {
  name: string
  ok: boolean
  detail: string
}

export interface Verification {
  ok: boolean
  runtime: string
  expected_provider: string
  expected_model: string
  expected_thinking: string
  observed_provider: string
  observed_model: string
  observed_thinking: string
  session_id: string
  session_file: string
  assistant_messages: number
  resolved_model_is_fallback: boolean
  fallback_confirmed: boolean
  checks: VerificationCheck[]
  error: string
  notes: string[]
}

export interface WorkerResult {
  status: string
  summary: string
  preview_url?: string
  ports?: number[]
  db_name?: string
  tests?: string[]
  questions?: string[]
}

export interface ToolAction {
  tool_call_id: string
  tool: string
  args_summary: string
  is_error: boolean
  result_summary?: string
  duration_ms?: number
  status: string
}

export interface Run {
  id: number
  ticket_id: number
  role: 'analyst' | 'worker'
  kind: string
  profile_id: number
  profile_name: string
  profile_snapshot?: string
  session_id: string
  session_file: string
  pid: number
  pgid: number
  status: string
  exit_code: number | null
  error: string
  verification_ok: boolean
  verification: Verification | null
  verification_error?: string
  result_json: string
  result: WorkerResult | null
  result_raw: string
  result_parse_error: string
  final_text: string
  preview_url: string
  ports: number[]
  worktree: string
  branch: string
  slot: number
  prompt?: string
  events_file: string
  log_file: string
  orphan: boolean
  started_at: string
  ended_at: string
  heartbeat_at: string
  created_at: string
  updated_at: string
}

export interface TicketEvent {
  id: number
  ticket_id: number
  type: string
  message: string
  data: string
  actor: string
  created_at: string
}

export interface Slot {
  slot: number
  preview_port: number
  backend_port: number
  enabled: boolean
  status: string
  ticket_id: number
  run_id: number
  slug: string
  worktree: string
  branch: string
  preview_url: string
  db_name: string
  pid: number
  heartbeat_at: string
  error: string
  updated_at: string
  created_at: string
  preview_busy?: boolean
  backend_busy?: boolean
  preview_ready?: boolean
  blocked_by_port?: boolean
  project_registered?: boolean
  external_owner?: string
  external_source?: string
  external_module_file?: string
  external_preview_port?: number
  external_backend_port?: number
  external_db_name?: string
  ticket?: { id: number; zentao_bug_id: number; title: string; status: string; cleanup_status?: string }
}

export interface LeaseHistory {
  id: number
  slot: number
  ticket_id: number
  run_id: number
  slug: string
  worktree: string
  branch: string
  preview_port: number
  backend_port: number
  db_name: string
  action: string
  detail: string
  created_at: string
}

export interface Notification {
  id: number
  type: string
  title: string
  body: string
  ticket_id: number
  read_at: string
  created_at: string
}

export interface Profile {
  id: number
  name: string
  role: 'analyst' | 'worker'
  runtime: 'pi' | 'omp'
  executable: string
  model: string
  thinking: string
  tools: string
  system_prompt: string
  append_prompt: string
  extra_args: string[]
  enabled: boolean
  is_default: boolean
  current_version: number
  created_at: string
  updated_at: string
  availability?: RuntimeAvailability
}

export interface RuntimeAvailability {
  available: boolean
  reason?: string
  path?: string
  version?: string
}

export interface SyncRun {
  id: number
  trigger: string
  started_at: string
  finished_at: string
  status: string
  added: number
  updated: number
  errors: string
  detail: string
}

export interface AppEvent {
  id: number
  type: string
  data: any
  ts: string
}

export interface LiveState {
  text: string
  thinking: boolean
  toolActions: ToolAction[]
  statusLine: string
}
