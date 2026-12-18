export interface StatusGroupMeta {
  key: string
  label: string
  color: string
  soft: string
  description: string
  statuses: string[]
}

/**
 * Presentation-only grouping of the 11 backend ticket statuses.
 * The backend state machine and exact ticket.status values are unchanged.
 */
export const STATUS_GROUPS: StatusGroupMeta[] = [
  {
    key: 'pending',
    label: '待启动',
    color: '#64748b',
    soft: 'rgba(100,116,139,.14)',
    description: '新同步 Bug、待澄清或计划待审批',
    statuses: ['pending_triage', 'needs_clarification', 'plan_review'],
  },
  {
    key: 'queued',
    label: '排队中',
    color: '#0ea5e9',
    soft: 'rgba(14,165,233,.15)',
    description: '已批准，等待空闲执行槽位与容器',
    statuses: ['queued'],
  },
  {
    key: 'executing',
    label: '执行中',
    color: '#3b82f6',
    soft: 'rgba(59,130,246,.16)',
    description: 'Worker 执行中或待人工补充',
    statuses: ['running', 'needs_input'],
  },
  {
    key: 'acceptance',
    label: '待验收',
    color: '#10b981',
    soft: 'rgba(16,185,129,.16)',
    description: '待验收预览或正在合并推送',
    statuses: ['awaiting_acceptance', 'merging'],
  },
  {
    key: 'completed',
    label: '已完成',
    color: '#22c55e',
    soft: 'rgba(34,197,94,.16)',
    description: '已验收合并并上线',
    statuses: ['merged'],
  },
]

export const STATUS_GROUP_MAP: Record<string, StatusGroupMeta> = Object.fromEntries(
  STATUS_GROUPS.map((g) => [g.key, g]),
)

export const STATUS_TO_GROUP: Record<string, StatusGroupMeta> = Object.fromEntries(
  STATUS_GROUPS.flatMap((g) => g.statuses.map((s) => [s, g])),
)

export function statusGroupForStatus(status: string): StatusGroupMeta | null {
  return STATUS_TO_GROUP[status] || null
}

/** Accepts a group key or a legacy exact status key and returns the group key. */
export function normalizeStatusGroupKey(value?: string | null): string {
  if (!value) return ''
  if (STATUS_GROUP_MAP[value]) return value
  return STATUS_TO_GROUP[value]?.key || ''
}

export function groupStatuses(groupKey?: string | null): string[] {
  if (!groupKey) return []
  return STATUS_GROUP_MAP[groupKey]?.statuses || []
}

export function groupCounts(counts: Record<string, number>): Record<string, number> {
  const out: Record<string, number> = {}
  for (const g of STATUS_GROUPS) {
    out[g.key] = g.statuses.reduce((sum, st) => sum + (counts[st] || 0), 0)
  }
  return out
}

/** Cards always keep the fine-grained status pill (e.g. 已验收上线 even in a single-state column). */
export function shouldShowFineStatus(status: string): boolean {
  return !!STATUS_TO_GROUP[status]
}


type TicketLike = { status: string; failed_from_status?: string; last_failure_stage?: string; cleanup_status?: string }

/** Map a ticket (including failed tickets) to its five-column board key. */
export function ticketColumnKey(t: TicketLike): string {
  const st = t.status
  if (st === 'failed') {
    const from = t.failed_from_status || ''
    if (from) {
      const g = STATUS_TO_GROUP[from]
      if (g) return g.key
    }
    const stage = t.last_failure_stage || ''
    if (stage === 'merge') return 'acceptance'
    if (stage === 'cleanup') return 'completed'
    if (stage === 'worktree' || stage === 'profile' || stage === 'scheduler') return 'queued'
    return 'executing'
  }
  return STATUS_TO_GROUP[st]?.key || 'pending'
}

export function ticketAbnormal(t: TicketLike): string {
  if (t.status === 'failed') return t.last_failure_stage ? `失败（阶段：${t.last_failure_stage}）` : '失败/需处理'
  if (t.cleanup_status && t.cleanup_status !== 'cleaned') return t.cleanup_status === 'failed' ? '资源清理失败' : '资源清理未完成'
  return ''
}
