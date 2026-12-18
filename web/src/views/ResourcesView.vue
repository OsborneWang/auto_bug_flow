<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { NButton, NIcon, NSpin, NAlert } from 'naive-ui'
import {
  RefreshOutline,
  ServerOutline,
  TrashOutline,
  OpenOutline,
  PulseOutline,
  WarningOutline,
  ShieldCheckmarkOutline,
  CubeOutline,
  GitBranchOutline,
  TimeOutline,
} from '@vicons/ionicons5'
import StatusTag from '@/components/StatusTag.vue'
import EmptyState from '@/components/EmptyState.vue'
import { api, ApiError } from '@/api/client'
import { useAppStore } from '@/stores/app'
import type { LeaseHistory, PreviewSlot, Slot } from '@/types'
import { useDialog, useMessage } from 'naive-ui'
import { slotStatusLabel, slotStatusColor, relativeTime, formatTime, formatShortTime, statusMeta } from '@/utils/format'

const app = useAppStore()
const router = useRouter()
const dialog = useDialog()
const message = useMessage()

const loading = ref(true)
const refreshing = ref(false)
const errorMsg = ref('')
const slots = ref<Slot[]>([])
const previewSlots = ref<PreviewSlot[]>([])
const orphans = ref<any[]>([])
const history = ref<LeaseHistory[]>([])
const limits = ref<any>({ worker_max_concurrency: 5, max_slots: 5 })
const acting = ref('')

const summary = computed(() => {
  const so = slots.value
  return {
    total: so.length,
    leased: so.filter((s) => s.status === 'leased').length,
    free: so.filter((s) => s.status === 'free').length,
    cleaning: so.filter((s) => s.status === 'cleaning').length,
    blocked: so.filter((s) => s.status === 'blocked').length,
    orphans: orphans.value.length,
    previewTotal: previewSlots.value.length,
    previewLeased: previewSlots.value.filter((p) => p.status !== 'free').length,
    previewFree: previewSlots.value.filter((p) => p.status === 'free').length,
  }
})

function previewStatusLabel(status: string) {
  return ({ free: '空闲', leased: '使用中', starting: '启动中', cleaning: '清理中', blocked: '异常' } as Record<string, string>)[status] || status
}
function previewStatusColor(status: string) {
  return ({ free: '#059669', leased: '#4f46e5', starting: '#0284c7', cleaning: '#d97706', blocked: '#dc2626' } as Record<string, string>)[status] || '#64748b'
}

async function load(silent = false, quiet = false) {
  if (!silent) loading.value = true
  else if (!quiet) refreshing.value = true
  if (!quiet) errorMsg.value = ''
  try {
    const res = await api<any>('/slots')
    slots.value = res.slots || []
    previewSlots.value = res.preview_slots || []
    orphans.value = res.orphans || []
    history.value = res.history || []
    limits.value = res.limits || limits.value
    syncResourcePolling()
  } catch (e) {
    if (!quiet) errorMsg.value = e instanceof ApiError ? e.message : '加载资源失败'
  } finally {
    loading.value = false
    if (!quiet) refreshing.value = false
  }
}

function slotStatusText(sl: Slot) {
  if (sl.status !== 'blocked') return slotStatusLabel(sl.status)
  const project = !!sl.project_registered && !!sl.external_owner
  const port = !!sl.blocked_by_port
  if (project && !port) return '项目登记占用'
  if (port && !project) return '端口占用'
  if (project && port) return '项目登记 + 端口占用'
  return slotStatusLabel(sl.status)
}

function slotAwaiting(sl: Slot) {
  return sl.ticket?.status === 'awaiting_acceptance'
}

function slotPreviewReady(sl: Slot) {
  return !!sl.preview_url && slotAwaiting(sl) && !!sl.preview_busy && !!sl.backend_busy
}

function slotPreviewPendingLabel(sl: Slot) {
  const st = sl.ticket?.status || ''
  if (slotAwaiting(sl)) return '等待预览服务监听'
  if (st === 'running' || st === 'queued' || st === 'needs_input') return '开发中'
  if (st === 'pending_triage' || st === 'needs_clarification' || st === 'plan_review') return '尚未进入开发'
  if (st === 'merging') return '合并中'
  if (st === 'merged') return '预览已关闭'
  if (st === 'failed') return '开发失败'
  if (st === 'cancelled') return '已取消'
  if (!sl.ticket && sl.status === 'free') return '空闲'
  return '预览未开放'
}

function slotPreviewPendingTitle(sl: Slot) {
  const st = sl.ticket?.status || ''
  if (slotAwaiting(sl)) return 'Worker 已完成，等待预览服务监听后开放'
  if (st === 'running' || st === 'queued' || st === 'needs_input') return 'Worker 开发中，验收预览暂未开放'
  if (st === 'merging') return '正在合并推送与清理资源，预览已关闭'
  if (st === 'merged') return '已验收上线，预览已关闭'
  if (st === 'failed') return '开发失败，验收预览不可用'
  if (st === 'cancelled') return '工单已取消，验收预览不可用'
  return ''
}

function portBusyLabel(sl: Slot) {
  const st = sl.ticket?.status || ''
  if (st === 'running' || st === 'queued' || st === 'needs_input') return '监听中（开发中）'
  return '监听中'
}

function portIdleLabel(sl: Slot) {
  if (!sl.ticket || sl.status === 'free') return '空闲'
  return '未监听'
}

function portDotColor(sl: Slot, busy?: boolean) {
  if (!busy) return sl.ticket && sl.status !== 'free' ? '#94a3b8' : '#10b981'
  if (slotPreviewReady(sl)) return '#10b981'
  return '#f59e0b'
}

let resourcePollTimer: number | undefined
let resourcePollBusy = false

function stopResourcePolling() {
  if (resourcePollTimer !== undefined) {
    window.clearInterval(resourcePollTimer)
    resourcePollTimer = undefined
  }
}

function needsPortPolling() {
  return slots.value.some((sl) => slotAwaiting(sl) && !!sl.preview_url)
}

function syncResourcePolling() {
  if (needsPortPolling()) {
    if (resourcePollTimer === undefined) {
      resourcePollTimer = window.setInterval(async () => {
        if (!needsPortPolling()) {
          stopResourcePolling()
          return
        }
        if (resourcePollBusy) return
        resourcePollBusy = true
        try {
          await load(true, true)
        } finally {
          resourcePollBusy = false
        }
      }, 4000)
    }
  } else {
    stopResourcePolling()
  }
}

let timer: number | undefined
function scheduleReload() {
  window.clearTimeout(timer)
  timer = window.setTimeout(() => load(true), 300)
}

function cleanupSlot(slot: Slot) {
  const nonTerminal = slot.ticket && !['merged', 'cancelled'].includes(slot.ticket.status)
  const force = !!nonTerminal
  dialog.warning({
    title: slot.status === 'cleaning' ? `重试清理槽位 ${slot.slot}` : `清理槽位 ${slot.slot}`,
    content: force
      ? `槽位 ${slot.slot} 正绑定未完成工单 #${slot.ticket?.zentao_bug_id}（${statusMeta(slot.ticket?.status || '').label}）。一键清理将终止其运行进程、取消工单，并删除 worktree/分支/隔离库（保留 .workflow/changes/<slug>）。确定继续吗？`
      : `将停止预览服务，清理槽位 ${slot.slot} 的 worktree、分支与隔离数据库，并复查端口释放后才释放槽位。此操作不可撤销，确定继续吗？`,
    positiveText: force ? '强制清理并取消工单' : '确认清理',
    negativeText: '取消',
    onPositiveClick: async () => {
      acting.value = `slot-${slot.slot}`
      try {
        await api(`/slots/${slot.slot}/cleanup`, { method: 'POST', body: { confirm: true, force } })
        message.success(`槽位 ${slot.slot} 清理已开始，完成后将自动释放`)
        await load(true)
      } catch (e) {
        message.error(e instanceof ApiError ? e.message : '清理失败')
      } finally {
        acting.value = ''
      }
    },
  })
}

function reclaimOrphans(runId?: number) {
  dialog.warning({
    title: runId ? `回收孤儿进程 #${runId}` : '回收全部孤儿进程',
    content: '将终止重启前遗留的孤儿进程组，取消关联工单并触发资源清理。请确认这些进程确实不再需要。',
    positiveText: '确认回收',
    negativeText: '取消',
    onPositiveClick: async () => {
      acting.value = 'orphans'
      try {
        const res = await api<any>('/slots/reclaim-orphans', { method: 'POST', body: { confirm: true, ...(runId ? { run_id: runId } : {}) } })
        message.success(`已回收 ${res.reclaimed?.length || 0} 个孤儿进程`)
        await load(true)
      } catch (e) {
        message.error(e instanceof ApiError ? e.message : '回收失败')
      } finally {
        acting.value = ''
      }
    },
  })
}

function historyActionMeta(action: string) {
  const map: Record<string, { label: string; color: string }> = {
    leased: { label: '分配槽位', color: '#6366f1' },
    prepared: { label: '工作区就绪', color: '#0ea5e9' },
    prepare_failed: { label: '创建失败回滚', color: '#ef4444' },
    cleaning_started: { label: '开始清理', color: '#f59e0b' },
    cleanup_failed: { label: '清理失败', color: '#ef4444' },
    legacy_cleanup_started: { label: '历史 slug 清理', color: '#f59e0b' },
    legacy_cleanup_succeeded: { label: '历史 slug 清理完成', color: '#10b981' },
    legacy_cleanup_failed: { label: '历史 slug 清理失败', color: '#ef4444' },
    released: { label: '已释放', color: '#10b981' },
  }
  return map[action] || { label: action, color: '#64748b' }
}

let offEvent: (() => void) | null = null
onMounted(async () => {
  await load()
  offEvent = app.onEvent((ev) => {
    if (ev.type === 'slot.updated' || ev.type === 'ticket.updated') scheduleReload()
  })
})
watch(
  () => app.slotRevision,
  () => scheduleReload(),
)
onBeforeUnmount(() => {
  window.clearTimeout(timer)
  stopResourcePolling()
  offEvent?.()
})
</script>

<template>
  <div class="page-wrap">
    <div class="page-header">
      <div>
        <h1 class="page-title">资源管理</h1>
        <p class="page-subtitle">执行槽位与按需预览槽位的实时状态；执行容器在待验收后释放槽位，预览容器按需占用预览槽位（默认 2 个）。</p>
      </div>
      <div class="header-actions">
        <n-button v-if="orphans.length > 0" type="warning" secondary :loading="acting === 'orphans'" @click="reclaimOrphans()">
          <template #icon><n-icon :component="TrashOutline" /></template>
          回收孤儿进程（{{ orphans.length }}）
        </n-button>
        <n-button secondary :loading="refreshing" @click="load(true)">
          <template #icon><n-icon :component="RefreshOutline" /></template>
          刷新检测
        </n-button>
      </div>
    </div>

    <div class="stat-grid">
      <div class="stat-card bf-card tight">
        <div class="stat-icon" style="background: rgba(99, 102, 241, 0.14); color: #6366f1"><n-icon :component="ServerOutline" :size="20" /></div>
        <div>
          <div class="stat-value">{{ summary.total }}</div>
          <div class="stat-label">执行槽位（上限 {{ limits.max_slots ?? 5 }}）</div>
        </div>
      </div>
      <div class="stat-card bf-card tight">
        <div class="stat-icon" style="background: rgba(99, 102, 241, 0.14); color: #6366f1"><n-icon :component="CubeOutline" :size="20" /></div>
        <div>
          <div class="stat-value">{{ summary.leased }}</div>
          <div class="stat-label">已租用 · 并发上限 {{ limits.worker_max_concurrency }}</div>
        </div>
      </div>
      <div class="stat-card bf-card tight">
        <div class="stat-icon" style="background: rgba(16, 185, 129, 0.14); color: #10b981"><n-icon :component="ShieldCheckmarkOutline" :size="20" /></div>
        <div>
          <div class="stat-value">{{ summary.free }}</div>
          <div class="stat-label">空闲可分配</div>
        </div>
      </div>
      <div class="stat-card bf-card tight">
        <div class="stat-icon" :style="{ background: summary.cleaning || summary.blocked || summary.orphans ? 'rgba(245,158,11,.16)' : 'rgba(148,163,184,.14)', color: summary.cleaning || summary.blocked || summary.orphans ? '#f59e0b' : '#64748b' }"><n-icon :component="PulseOutline" :size="20" /></div>
        <div>
          <div class="stat-value">{{ summary.cleaning + summary.blocked + summary.orphans }}</div>
          <div class="stat-label">清理中 {{ summary.cleaning }} · 占用/保留 {{ summary.blocked }} · 孤儿 {{ summary.orphans }}</div>
        </div>
      </div>
    </div>

    <n-alert v-if="errorMsg" type="error">{{ errorMsg }} <n-button text type="primary" @click="load()">重试</n-button></n-alert>

    <div class="bf-card preview-card-block">
      <div class="bf-card-header">
        <div class="bf-card-title"><n-icon class="icon" :component="ServerOutline" /> 预览槽位（按需启动，最多 {{ limits.preview_max_concurrency ?? 2 }} 个）</div>
        <div class="preview-summary">
          <span class="bf-chip" style="background: rgba(16,185,129,.14); color: #059669">空闲 {{ summary.previewFree }}</span>
          <span class="bf-chip" style="background: rgba(79,70,229,.14); color: #4f46e5">使用中 {{ summary.previewLeased }}</span>
          <span class="bf-muted">共 {{ summary.previewTotal }} 个预览槽位</span>
        </div>
      </div>
      <div v-if="previewSlots.length === 0" class="bf-muted preview-empty">尚未同步预览槽位，请到「设置 → 槽位与并发」检查预览槽位配置。</div>
      <div v-else class="preview-grid">
        <div v-for="ps in previewSlots" :key="ps.id" class="preview-slot-card" :style="{ borderLeftColor: previewStatusColor(ps.status) }">
          <div class="ps-head">
            <span class="ps-id">P{{ ps.id }}</span>
            <span class="bf-chip" :style="{ background: previewStatusColor(ps.status) + '22', color: previewStatusColor(ps.status) }">{{ previewStatusLabel(ps.status) }}</span>
            <span class="bf-chip soft">{{ ps.frontend_port }}/{{ ps.backend_port }}</span>
            <span v-if="!ps.enabled" class="bf-chip soft">已停用</span>
          </div>
          <div v-if="ps.ticket_id" class="ps-ticket">
            <n-button text type="primary" @click="router.push(`/tickets/${ps.ticket_id}`)">
              工单 {{ ps.ticket ? `#${ps.ticket.zentao_bug_id}` : `#${ps.ticket_id}` }}
              <span v-if="ps.ticket" class="ps-ticket-title"> · {{ ps.ticket.title }}</span>
            </n-button>
            <span v-if="ps.preview_url" class="ps-url mono">{{ ps.preview_url }}</span>
          </div>
          <div v-else class="bf-muted">空闲 · 待验收工单点击「启动按需预览」后占用</div>
          <div v-if="ps.error" class="ps-error">{{ ps.error }}</div>
        </div>
      </div>
    </div>

    <div class="section-heading">
      <div class="bf-card-title"><n-icon class="icon" :component="ServerOutline" /> 执行槽位（Worker 容器租用）</div>
      <span class="bf-muted">当前 {{ summary.total }} 个 · 已租用 {{ summary.leased }} · 空闲 {{ summary.free }}</span>
    </div>

    <div v-if="loading" class="slots-grid">
      <div v-for="i in 5" :key="i" class="bf-card slot-card skeleton"><n-spin size="small" /></div>
    </div>

    <div v-else class="slots-grid">
      <div v-for="sl in slots" :key="sl.slot" class="bf-card slot-card" :style="{ '--sc': slotStatusColor(sl.status) }">
        <div class="slot-head">
          <div class="slot-num" :style="{ background: slotStatusColor(sl.status) + '1e', color: slotStatusColor(sl.status) }">
            <span class="n">{{ sl.slot }}</span>
            <span class="s">SLOT</span>
          </div>
          <div class="slot-head-mid">
            <div class="slot-status-line">
              <span class="status-pill" :style="{ background: slotStatusColor(sl.status) + '1f', color: slotStatusColor(sl.status) }">
                <span class="bf-dot" :class="{ pulse: sl.status === 'leased' }" :style="{ background: slotStatusColor(sl.status) }" />
                {{ slotStatusText(sl) }}
              </span>
              <span v-if="!sl.enabled" class="bf-chip soft">已停用</span>
              <span v-if="sl.external_owner" class="bf-chip soft">项目登记：{{ sl.external_owner }}</span>
            </div>
            <div class="slot-ports">
              <div class="port-row" :class="{ busy: sl.preview_busy && sl.status !== 'leased' }">
                <span class="p-label">预览端口</span>
                <span class="mono p-num">{{ sl.preview_port }}</span>
                <span class="p-state"><span class="bf-dot" :style="{ background: portDotColor(sl, sl.preview_busy) }" />{{ sl.preview_busy ? portBusyLabel(sl) : portIdleLabel(sl) }}</span>
              </div>
              <div class="port-row" :class="{ busy: sl.backend_busy && sl.status !== 'leased' }">
                <span class="p-label">后端端口</span>
                <span class="mono p-num">{{ sl.backend_port }}</span>
                <span class="p-state"><span class="bf-dot" :style="{ background: portDotColor(sl, sl.backend_busy) }" />{{ sl.backend_busy ? portBusyLabel(sl) : portIdleLabel(sl) }}</span>
              </div>
            </div>
          </div>
          <a v-if="slotPreviewReady(sl)" :href="sl.preview_url" target="_blank" rel="noopener" class="preview-link">
            <n-icon :component="OpenOutline" :size="16" /> 预览
          </a>
          <span v-else-if="sl.preview_url || sl.ticket" class="preview-pending" :class="{ awaiting: slotAwaiting(sl) }" :title="slotPreviewPendingTitle(sl)">{{ slotPreviewPendingLabel(sl) }}</span>
        </div>

        <div v-if="sl.ticket" class="bound-ticket" @click="router.push(`/tickets/${sl.ticket.id}`)">
          <div class="bt-top">
            <span class="mono bug-id">#{{ sl.ticket.zentao_bug_id }}</span>
            <StatusTag :status="sl.ticket.status" size="sm" />
            <span v-if="sl.ticket.cleanup_status" class="bf-chip soft">清理：{{ sl.ticket.cleanup_status === 'cleaned' ? '已完成' : sl.ticket.cleanup_status === 'failed' ? '失败' : sl.ticket.cleanup_status === 'cleaning' ? '进行中' : sl.ticket.cleanup_status }}</span>
          </div>
          <div class="bt-title">{{ sl.ticket.title }}</div>
          <div class="bt-link">查看工单 →</div>
        </div>
        <div v-else class="no-ticket">当前未绑定工单{{ sl.status === 'free' ? ' · 可分配' : '' }}</div>

        <div class="slot-info">
          <div class="info-row"><span class="k">slug</span><span class="v mono">{{ sl.slug || '—' }}</span></div>
          <div class="info-row"><span class="k">分支</span><span class="v mono">{{ sl.branch || '—' }}</span></div>
          <div class="info-row"><span class="k">数据库</span><span class="v mono">{{ sl.db_name || '—' }}</span></div>
          <div class="info-row"><span class="k">worktree</span><span class="v mono wrap">{{ sl.worktree || '—' }}</span></div>
          <div class="info-row">
            <span class="k">PID / 心跳</span>
            <span class="v">{{ sl.pid || '—' }} · {{ sl.heartbeat_at ? relativeTime(sl.heartbeat_at) : '—' }}</span>
          </div>
        </div>

        <n-alert v-if="sl.error" type="error" :show-icon="false" class="slot-error">
          <n-icon :component="WarningOutline" /> {{ sl.error }}
        </n-alert>

        <div class="slot-foot">
          <span class="bf-muted">更新于 {{ formatShortTime(sl.updated_at) }}</span>
          <div class="slot-actions">
            <n-button v-if="sl.status === 'blocked'" size="small" secondary @click="load(true)">重新检测端口</n-button>
            <n-button
              v-if="sl.status !== 'free' && sl.status !== 'blocked'"
              size="small"
              :type="sl.status === 'cleaning' || sl.status === 'leased' ? 'warning' : 'default'"
              secondary
              :loading="acting === `slot-${sl.slot}`"
              @click="cleanupSlot(sl)"
            >
              <template #icon><n-icon :component="TrashOutline" /></template>
              {{ sl.status === 'cleaning' ? '重试清理' : '一键清理' }}
            </n-button>
          </div>
        </div>
      </div>
    </div>

    <div v-if="orphans.length > 0" class="bf-card">
      <div class="bf-card-header">
        <div class="bf-card-title"><n-icon class="icon" :component="WarningOutline" /> 孤儿进程（{{ orphans.length }}）</div>
        <n-button size="small" type="warning" secondary :loading="acting === 'orphans'" @click="reclaimOrphans()">全部回收</n-button>
      </div>
      <div class="table-scroll">
        <table class="res-table">
          <thead>
            <tr><th>Run</th><th>角色</th><th>工单</th><th>PID</th><th>进程存活</th><th>开始时间</th><th>状态</th><th></th></tr>
          </thead>
          <tbody>
            <tr v-for="o in orphans" :key="o.id">
              <td class="mono">#{{ o.id }}</td>
              <td>{{ o.role === 'analyst' ? '分析师' : 'Worker' }} · {{ o.kind }}</td>
              <td>
                <n-button text type="primary" @click="router.push(`/tickets/${o.ticket_id}`)">#{{ o.ticket_id }}</n-button>
              </td>
              <td class="mono">{{ o.pid }}</td>
              <td><span class="bf-chip" :style="{ background: o.alive ? 'rgba(245,158,11,.16)' : 'rgba(148,163,184,.16)', color: o.alive ? '#f59e0b' : '#64748b' }">{{ o.alive ? '存活（孤儿）' : '已退出' }}</span></td>
              <td class="muted">{{ formatTime(o.started_at) }}</td>
              <td>{{ o.status }}</td>
              <td><n-button size="small" type="warning" secondary :loading="acting === 'orphans'" @click="reclaimOrphans(o.id)">回收</n-button></td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <div class="bf-card">
      <div class="bf-card-header">
        <div class="bf-card-title"><n-icon class="icon" :component="TimeOutline" /> 租约历史</div>
        <span class="bf-muted">最近 {{ history.length }} 条</span>
      </div>
      <div v-if="history.length === 0"><EmptyState emoji="📜" title="暂无租约记录" desc="工单派发后会在这里记录槽位分配、准备、清理与释放。" /></div>
      <div v-else class="table-scroll">
        <table class="res-table">
          <thead>
            <tr><th style="width: 130px">时间</th><th>槽位</th><th>动作</th><th>工单</th><th>slug / 分支</th><th>端口 / 数据库</th><th>详情</th></tr>
          </thead>
          <tbody>
            <tr v-for="h in history" :key="h.id">
              <td class="muted">{{ formatShortTime(h.created_at) }}</td>
              <td><span class="bf-chip soft">{{ h.slot }}</span></td>
              <td>
                <span class="bf-chip" :style="{ background: historyActionMeta(h.action).color + '1d', color: historyActionMeta(h.action).color }">{{ historyActionMeta(h.action).label }}</span>
              </td>
              <td><span v-if="h.ticket_id" class="mono">#{{ h.ticket_id }}</span><span v-else>—</span></td>
              <td class="mono small">{{ h.slug || '—' }}<br /><span class="muted">{{ h.branch || '' }}</span></td>
              <td class="mono small">{{ h.preview_port || '—' }}/{{ h.backend_port || '—' }}<br /><span class="muted">{{ h.db_name || '' }}</span></td>
              <td class="detail-cell">{{ h.detail || '—' }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>

<style scoped>
.preview-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}
.preview-card-block {
  border: 1px solid rgba(14, 165, 233, 0.3);
  background: linear-gradient(180deg, rgba(14, 165, 233, 0.05), transparent 60%), var(--bf-card-bg, var(--bf-surface));
}
.preview-summary { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.preview-empty { padding: 8px 0; }
.section-heading { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; margin-top: 4px; }
.preview-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}
.preview-slot-card {
  border: 1px solid var(--bf-border);
  border-left: 3px solid #10b981;
  border-radius: 12px;
  padding: 11px 12px;
  background: var(--bf-surface-2);
  display: flex;
  flex-direction: column;
  gap: 7px;
}
.ps-head { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.ps-id { font-weight: 800; color: var(--bf-text); }
.ps-ticket { display: flex; flex-direction: column; gap: 3px; font-size: 12px; }
.ps-ticket-title { color: var(--bf-text-2); font-size: 12px; }
.ps-url { font-size: 11px; color: var(--bf-text-2); word-break: break-all; }
.ps-error { color: #dc2626; font-size: 11.5px; }
.header-actions {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
}
.stat-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
}
.stat-card {
  display: flex;
  align-items: center;
  gap: 12px;
}
.stat-icon {
  width: 42px;
  height: 42px;
  border-radius: 12px;
  display: grid;
  place-items: center;
  flex-shrink: 0;
}
.stat-value {
  font-size: 23px;
  font-weight: 800;
  line-height: 1.1;
  letter-spacing: -0.02em;
}
.stat-label {
  font-size: 11.5px;
  color: var(--bf-text-3);
  margin-top: 4px;
  line-height: 1.4;
}
.slots-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(330px, 1fr));
  gap: 16px;
}
.slot-card {
  border-top: 3px solid var(--sc);
  display: flex;
  flex-direction: column;
  gap: 13px;
  padding: 18px;
}
.slot-card.skeleton {
  display: grid;
  place-items: center;
  min-height: 220px;
}
.slot-head {
  display: flex;
  gap: 12px;
  align-items: flex-start;
}
.slot-num {
  width: 52px;
  height: 52px;
  border-radius: 14px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  line-height: 1;
}
.slot-num .n {
  font-size: 24px;
  font-weight: 800;
}
.slot-num .s {
  font-size: 8.5px;
  font-weight: 700;
  letter-spacing: 0.1em;
  margin-top: 3px;
  opacity: 0.7;
}
.slot-head-mid {
  flex: 1;
  min-width: 0;
}
.slot-status-line {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.status-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  font-weight: 700;
  padding: 4px 10px;
  border-radius: 999px;
}
.slot-ports {
  display: flex;
  gap: 12px;
  margin-top: 8px;
  flex-wrap: wrap;
}
.port-row {
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 11.5px;
  color: var(--bf-text-3);
  white-space: nowrap;
}
.p-num {
  font-weight: 700;
  color: var(--bf-text);
  font-size: 12px;
}
.p-state {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin-left: 2px;
}
.preview-link {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  font-weight: 700;
  color: #0d9488;
  background: rgba(20, 184, 166, 0.12);
  padding: 6px 10px;
  border-radius: 9px;
  flex-shrink: 0;
}
.preview-link:hover {
  background: rgba(20, 184, 166, 0.22);
}
.preview-pending {
  display: inline-flex;
  align-items: center;
  font-size: 11.5px;
  font-weight: 600;
  padding: 6px 10px;
  border-radius: 9px;
  background: var(--bf-surface-2);
  color: var(--bf-text-3);
  border: 1px dashed var(--bf-border-strong);
  flex-shrink: 0;
  white-space: nowrap;
  max-width: 142px;
  overflow: hidden;
  text-overflow: ellipsis;
}
.preview-pending.awaiting {
  color: #b45309;
  background: rgba(245, 158, 11, 0.1);
  border-color: rgba(245, 158, 11, 0.38);
}
.bound-ticket {
  border: 1px solid color-mix(in srgb, var(--bf-primary) 25%, var(--bf-border));
  background: color-mix(in srgb, var(--bf-primary) 5%, var(--bf-surface));
  border-radius: 12px;
  padding: 10px 12px;
  cursor: pointer;
  transition: border-color 0.15s ease;
}
.bound-ticket:hover {
  border-color: var(--bf-primary);
}
.bt-top {
  display: flex;
  align-items: center;
  gap: 7px;
  flex-wrap: wrap;
}
.bug-id {
  color: var(--bf-primary);
  font-weight: 700;
  font-size: 12px;
}
.bt-title {
  margin-top: 5px;
  font-size: 13px;
  font-weight: 600;
  color: var(--bf-text);
  line-height: 1.45;
}
.bt-link {
  margin-top: 5px;
  font-size: 11.5px;
  color: var(--bf-primary);
  font-weight: 600;
}
.no-ticket {
  border: 1px dashed var(--bf-border-strong);
  border-radius: 12px;
  padding: 13px;
  text-align: center;
  color: var(--bf-text-3);
  font-size: 12.5px;
}
.slot-info {
  display: flex;
  flex-direction: column;
  gap: 5px;
  background: var(--bf-surface-2);
  border-radius: 12px;
  padding: 10px 12px;
}
.info-row {
  display: flex;
  gap: 10px;
  font-size: 12px;
}
.info-row .k {
  width: 82px;
  flex-shrink: 0;
  color: var(--bf-text-3);
  font-weight: 600;
}
.info-row .v {
  color: var(--bf-text-2);
  min-width: 0;
  word-break: break-all;
}
.info-row .v.mono {
  font-size: 11.5px;
}
.slot-error {
  font-size: 12px;
  padding: 8px 10px;
  word-break: break-word;
}
.slot-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: auto;
}
.res-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12.5px;
}
.res-table th {
  text-align: left;
  font-size: 11.5px;
  color: var(--bf-text-3);
  font-weight: 700;
  padding: 9px 10px;
  border-bottom: 1px solid var(--bf-border);
  white-space: nowrap;
}
.res-table td {
  padding: 9px 10px;
  border-bottom: 1px solid var(--bf-border);
  vertical-align: top;
}
.res-table tr:last-child td {
  border-bottom: 0;
}
.muted {
  color: var(--bf-text-3);
}
.small {
  font-size: 11.5px;
}
.detail-cell {
  max-width: 320px;
  word-break: break-word;
  color: var(--bf-text-2);
}
.table-scroll {
  overflow-x: auto;
}
@media (max-width: 1080px) {
  .stat-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
@media (max-width: 640px) {
  .stat-grid {
    grid-template-columns: 1fr;
  }
  .slots-grid {
    grid-template-columns: 1fr;
  }
}
</style>
