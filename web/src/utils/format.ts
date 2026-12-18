export const STATUS_ORDER = [
  'pending_triage',
  'needs_clarification',
  'plan_review',
  'queued',
  'running',
  'needs_input',
  'awaiting_acceptance',
  'merging',
  'merged',
  'failed',
  'cancelled',
]

export interface StatusMeta {
  label: string
  color: string
  soft: string
  description: string
}

const STATUS_META: Record<string, StatusMeta> = {
  pending_triage: { label: '待评估', color: '#64748b', soft: 'rgba(100,116,139,.14)', description: '新同步的禅道 Bug，等待人工评估清晰度' },
  needs_clarification: { label: '待澄清', color: '#f59e0b', soft: 'rgba(245,158,11,.15)', description: '需求描述模糊，与分析师讨论补充' },
  plan_review: { label: '计划待批准', color: '#8b5cf6', soft: 'rgba(139,92,246,.15)', description: '已有计划草稿，等待人工修改并批准' },
  queued: { label: '排队中', color: '#0ea5e9', soft: 'rgba(14,165,233,.15)', description: '已批准，等待空闲槽位与 Worker' },
  running: { label: '执行中', color: '#3b82f6', soft: 'rgba(59,130,246,.16)', description: '分析师或 Worker 正在运行' },
  needs_input: { label: '待补充', color: '#f97316', soft: 'rgba(249,115,22,.16)', description: 'Worker 提出问题，等待人工回复后继续' },
  awaiting_acceptance: { label: '待验收', color: '#10b981', soft: 'rgba(16,185,129,.16)', description: 'Worker 完成并通过模型核验，预览可查看' },
  merging: { label: '合并推送中', color: '#a855f7', soft: 'rgba(168,85,247,.16)', description: '验收通过，正在合并并推送' },
  merged: { label: '已验收上线', color: '#22c55e', soft: 'rgba(34,197,94,.16)', description: '合并推送成功，资源自动清理' },
  failed: { label: '失败/需处理', color: '#ef4444', soft: 'rgba(239,68,68,.15)', description: '运行、校验、合并或清理失败，可重试' },
  cancelled: { label: '已取消', color: '#94a3b8', soft: 'rgba(148,163,184,.16)', description: '人工取消并回收资源' },
}

export function statusMeta(status: string): StatusMeta {
  return STATUS_META[status] || { label: status, color: '#64748b', soft: 'rgba(100,116,139,.14)', description: '' }
}

export function statusLabel(status: string): string {
  return statusMeta(status).label
}

export function clarityLabel(clarity: string): string {
  switch (clarity) {
    case 'clear':
      return '清晰'
    case 'needs_clarification':
      return '需澄清'
    default:
      return '未评估'
  }
}

export function clarityColor(clarity: string): string {
  switch (clarity) {
    case 'clear':
      return '#10b981'
    case 'needs_clarification':
      return '#f59e0b'
    default:
      return '#94a3b8'
  }
}

export function priorityLabel(priority: number): string {
  return `P${priority}`
}

export function priorityColor(priority: number): string {
  if (priority <= 1) return '#dc2626'
  if (priority === 2) return '#f97316'
  if (priority === 3) return '#0ea5e9'
  return '#94a3b8'
}

export function severityLabel(severity: number): string {
  const names: Record<number, string> = { 1: '致命', 2: '严重', 3: '一般', 4: '轻微' }
  return `S${severity} ${names[severity] || ''}`.trim()
}

export function roleLabel(role: string): string {
  switch (role) {
    case 'human':
      return '人工'
    case 'analyst':
      return '分析师'
    case 'worker':
      return 'Worker'
    case 'system':
      return '系统'
    default:
      return role
  }
}

export function runKindLabel(kind: string): string {
  const map: Record<string, string> = {
    analyst_discuss: '分析师讨论',
    analyst_plan_update: '分析师更新计划',
    worker_dispatch: 'Worker 执行',
    worker_resume: 'Worker 继续（人工补充）',
    worker_fix: 'Worker 退回修改',
    worker_retry: 'Worker 重试',
  }
  return map[kind] || kind
}

export function runStatusLabel(status: string): string {
  const map: Record<string, string> = {
    queued: '排队中',
    starting: '启动中',
    running: '运行中',
    completed: '已完成',
    failed: '失败',
    killed: '已终止',
  }
  return map[status] || status
}

export function runStatusColor(status: string): string {
  switch (status) {
    case 'running':
    case 'starting':
      return '#3b82f6'
    case 'completed':
      return '#10b981'
    case 'failed':
      return '#ef4444'
    case 'killed':
      return '#f59e0b'
    default:
      return '#94a3b8'
  }
}

export function slotStatusLabel(status: string): string {
  const map: Record<string, string> = { free: '空闲', leased: '已租用', cleaning: '清理中', blocked: '外部占用/端口占用' }
  return map[status] || status
}

export function slotStatusColor(status: string): string {
  switch (status) {
    case 'free':
      return '#10b981'
    case 'leased':
      return '#6366f1'
    case 'cleaning':
      return '#f59e0b'
    case 'blocked':
      return '#ef4444'
    default:
      return '#94a3b8'
  }
}

export function notificationMeta(type: string): { label: string; color: string } {
  const map: Record<string, { label: string; color: string }> = {
    new_bug: { label: '新 Bug', color: '#0ea5e9' },
    plan_review: { label: '待审批', color: '#8b5cf6' },
    awaiting_acceptance: { label: '待验收', color: '#10b981' },
    needs_input: { label: '需要输入', color: '#f97316' },
    failed: { label: '失败', color: '#ef4444' },
    sync_failed: { label: '同步失败', color: '#dc2626' },
    zentao_gone: { label: '禅道标记', color: '#f59e0b' },
    assistant_reply: { label: 'AI 助手', color: '#8b5cf6' },
  }
  return map[type] || { label: type, color: '#64748b' }
}

export function eventMeta(type: string): { label: string; color: string } {
  const map: Record<string, { label: string; color: string }> = {
    sync_created: { label: '同步', color: '#0ea5e9' },
    sync_updated: { label: '内容变化', color: '#0ea5e9' },
    zentao_gone: { label: '禅道标记', color: '#f59e0b' },
    zentao_restored: { label: '恢复', color: '#10b981' },
    status_changed: { label: '状态', color: '#6366f1' },
    clear_confirmed: { label: '确认清晰', color: '#10b981' },
    needs_clarification: { label: '需澄清', color: '#f59e0b' },
    plan_saved: { label: '计划草稿', color: '#8b5cf6' },
    plan_updated: { label: '计划修改', color: '#8b5cf6' },
    plan_approved: { label: '计划批准', color: '#22c55e' },
    plan_returned: { label: '退回讨论', color: '#f59e0b' },
    analyst_queued: { label: '分析师入队', color: '#8b5cf6' },
    analyst_run_completed: { label: '分析师完成', color: '#8b5cf6' },
    analyst_failed: { label: '分析师失败', color: '#ef4444' },
    dispatch_started: { label: '派发', color: '#0ea5e9' },
    dispatch_failed: { label: '派发失败', color: '#ef4444' },
    run_started: { label: '运行开始', color: '#3b82f6' },
    run_completed: { label: '运行完成', color: '#10b981' },
    run_failed: { label: '运行失败', color: '#ef4444' },
    run_interrupted: { label: '运行中断', color: '#ef4444' },
    result_parse_failed: { label: '结果解析', color: '#f59e0b' },
    result_warning: { label: '结果提示', color: '#f59e0b' },
    rejected: { label: '退回修改', color: '#f97316' },
    accept: { label: '验收通过', color: '#10b981' },
    merge_validated: { label: '校验通过', color: '#10b981' },
    merge_repo: { label: '仓库合并', color: '#22c55e' },
    merge_repo_failed: { label: '合并失败', color: '#ef4444' },
    merge_failed: { label: '合并失败', color: '#ef4444' },
    merge_succeeded: { label: '合并推送成功', color: '#22c55e' },
    cleanup_succeeded: { label: '清理完成', color: '#10b981' },
    cleanup_failed: { label: '清理失败', color: '#ef4444' },
    legacy_cleanup_started: { label: '历史 slug 清理', color: '#f59e0b' },
    legacy_cleanup_succeeded: { label: '历史 slug 清理完成', color: '#10b981' },
    legacy_cleanup_failed: { label: '历史 slug 清理失败', color: '#ef4444' },
    cancel: { label: '取消', color: '#94a3b8' },
    worker_terminated: { label: '终止 Worker', color: '#ef4444' },
    orphan_detected: { label: '孤儿进程', color: '#f59e0b' },
    orphan_reclaimed: { label: '回收孤儿', color: '#f59e0b' },
    message: { label: '讨论', color: '#64748b' },
    retry: { label: '重试', color: '#0ea5e9' },
    retry_merge: { label: '重试合并', color: '#0ea5e9' },
    closed: { label: '关闭', color: '#94a3b8' },
    restored: { label: '恢复', color: '#10b981' },
    assistant_diag: { label: 'AI 排查', color: '#8b5cf6' },
  }
  return map[type] || { label: type, color: '#64748b' }
}

export function formatTime(value?: string | null): string {
  if (!value) return '—'
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return value
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}

export function formatShortTime(value?: string | null): string {
  if (!value) return '—'
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return value
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

export function relativeTime(value?: string | null): string {
  if (!value) return '—'
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return value
  const diff = Date.now() - d.getTime()
  if (diff < 0) {
    const future = -diff
    if (future < 60_000) return `${Math.max(1, Math.round(future / 1000))} 秒后`
    if (future < 3_600_000) return `${Math.round(future / 60_000)} 分钟后`
    return formatShortTime(value)
  }
  if (diff < 10_000) return '刚刚'
  if (diff < 60_000) return `${Math.floor(diff / 1000)} 秒前`
  if (diff < 3_600_000) return `${Math.floor(diff / 60_000)} 分钟前`
  if (diff < 86_400_000) return `${Math.floor(diff / 3_600_000)} 小时前`
  if (diff < 30 * 86_400_000) return `${Math.floor(diff / 86_400_000)} 天前`
  return formatShortTime(value)
}

export function formatDuration(start?: string | null, end?: string | null): string {
  if (!start) return '—'
  const s = new Date(start).getTime()
  const e = end ? new Date(end).getTime() : Date.now()
  if (Number.isNaN(s) || Number.isNaN(e) || e < s) return '—'
  const sec = Math.floor((e - s) / 1000)
  if (sec < 60) return `${sec} 秒`
  const min = Math.floor(sec / 60)
  if (min < 60) return `${min} 分 ${sec % 60} 秒`
  const hr = Math.floor(min / 60)
  if (hr < 24) return `${hr} 小时 ${min % 60} 分`
  return `${Math.floor(hr / 24)} 天 ${hr % 24} 小时`
}

export function waitingDuration(ticket: { updated_at?: string; status?: string }): string {
  if (!ticket.updated_at) return '—'
  if (ticket.status === 'merged' || ticket.status === 'cancelled') return '—'
  return formatDuration(ticket.updated_at, null)
}

export function shortSha(sha?: string): string {
  if (!sha) return '—'
  return sha.slice(0, 10)
}
