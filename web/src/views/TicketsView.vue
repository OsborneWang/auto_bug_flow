<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { NButton, NButtonGroup, NIcon, NInput, NSelect, NPagination, NSkeleton, NSpin, useDialog, useMessage } from 'naive-ui'
import { SearchOutline, RefreshOutline, GridOutline, ListOutline, OpenOutline, TimeOutline, AlertCircleOutline, ArrowForwardOutline, TrashOutline, CloseCircleOutline } from '@vicons/ionicons5'
import StatusTag from '@/components/StatusTag.vue'
import EmptyState from '@/components/EmptyState.vue'
import { api, ApiError } from '@/api/client'
import { useAppStore } from '@/stores/app'
import type { Ticket } from '@/types'
import {
  STATUS_GROUPS,
  groupCounts,
  groupStatuses,
  normalizeStatusGroupKey,
  shouldShowFineStatus,
  ticketColumnKey,
  ticketAbnormal,
} from '@/constants/statusGroups'
import {
  statusMeta,
  clarityLabel,
  clarityColor,
  priorityLabel,
  priorityColor,
  severityLabel,
  relativeTime,
  waitingDuration,
  formatShortTime,
} from '@/utils/format'

const app = useAppStore()
const route = useRoute()
const router = useRouter()
const dialog = useDialog()
const message = useMessage()

const viewMode = ref<'kanban' | 'list'>((localStorage.getItem('bugflow-tickets-view') as any) || 'kanban')
const loading = ref(true)
const refreshing = ref(false)
const errorMsg = ref('')
const items = ref<Ticket[]>([])
const total = ref(0)
const counts = ref<Record<string, number>>({})
const closableCount = ref(0)
const bulkClosing = ref(false)
const page = ref(1)
const pageSize = 15

const filters = reactive({
  q: '',
  status: '',
  priority: 0,
  severity: 0,
  clarity: '',
  assignee: '',
  sort: 'updated_desc',
})

const statusOptions = computed(() => [
  { label: '全部状态', value: '' },
  ...STATUS_GROUPS.map((g) => ({ label: g.label, value: g.key })),
])
const priorityOptions = [
  { label: '全部优先级', value: 0 },
  { label: 'P1 最高', value: 1 },
  { label: 'P2 高', value: 2 },
  { label: 'P3 中', value: 3 },
  { label: 'P4 低', value: 4 },
]
const severityOptions = [
  { label: '全部严重度', value: 0 },
  { label: 'S1 致命', value: 1 },
  { label: 'S2 严重', value: 2 },
  { label: 'S3 一般', value: 3 },
  { label: 'S4 轻微', value: 4 },
]
const clarityOptions = [
  { label: '全部清晰度', value: '' },
  { label: '清晰', value: 'clear' },
  { label: '需澄清', value: 'needs_clarification' },
  { label: '未评估', value: 'unreviewed' },
]
const sortOptions = [
  { label: '最近更新', value: 'updated_desc' },
  { label: '最早更新', value: 'updated_asc' },
  { label: '最新创建', value: 'created_desc' },
  { label: '最早创建', value: 'created_asc' },
  { label: '优先级最高', value: 'priority' },
  { label: 'Bug 编号升序', value: 'bug_asc' },
  { label: 'Bug 编号降序', value: 'bug_desc' },
]

const groupedCounts = computed(() => groupCounts(counts.value))

const columns = computed(() => {
  return STATUS_GROUPS.map((group) => {
    const tickets = items.value
      .filter((t) => ticketColumnKey(t) === group.key)
      .slice()
      .sort((a, b) => Number(ticketAbnormal(b) !== '') - Number(ticketAbnormal(a) !== ''))
    const count = !filters.status && app.columnCounts && Object.keys(app.columnCounts).length
      ? (app.columnCounts[group.key] || 0)
      : tickets.length
    return {
      ...group,
      meta: group,
      tickets,
      count,
    }
  })
})

function closeTicket(t: Ticket) {
  if (!canCloseTicket(t)) {
    message.warning('当前工单状态不允许关闭')
    return
  }
  dialog.warning({
    title: '关闭工单',
    content: `将关闭工单 #${t.zentao_bug_id}「${t.title}」，关闭后不再显示在当前看板，可在「历史任务」页面恢复。确定关闭吗？`,
    positiveText: '确认关闭',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await api(`/tickets/${t.id}/actions/close`, { method: 'POST', body: {} })
        message.success('工单已关闭')
        await load(true)
        app.fetchOverview()
      } catch (e) {
        message.error(e instanceof ApiError ? e.message : '关闭失败')
      }
    },
  })
}

function bulkCloseTickets() {
  if (bulkClosing.value || closableCount.value <= 0) return
  dialog.warning({
    title: '一键关闭可关闭任务',
    content: `将关闭所有当前可关闭任务（禅道侧已不再指派给我，且处于待启动/已完成、无运行任务、无槽位资源、无未完成清理）共 ${closableCount.value} 张。关闭后从看板隐藏，可在「历史任务」页面恢复。确定继续吗？`,
    positiveText: `确认关闭 ${closableCount.value} 张`,
    negativeText: '取消',
    onPositiveClick: async () => {
      bulkClosing.value = true
      try {
        const res = await api<any>('/tickets/bulk-close', { method: 'POST', body: {} })
        message.success(`已关闭 ${res.closed_count ?? 0} 张任务`)
        await load(true)
        app.fetchOverview()
      } catch (e) {
        message.error(e instanceof ApiError ? e.message : '批量关闭失败')
      } finally {
        bulkClosing.value = false
      }
    },
  })
}

function canCloseTicket(t: Ticket): boolean {
  if (!t.zentao_gone) return false
  if (!['pending_triage', 'needs_clarification', 'plan_review', 'merged'].includes(t.status)) return false
  if (t.cleanup_status && t.cleanup_status !== 'cleaned') return false
  if (t.slot > 0 && !['merged'].includes(t.status)) return false
  return true
}

const activeFilterCount = computed(
  () => [filters.q, filters.status, filters.priority, filters.severity, filters.clarity, filters.assignee].filter((v) => !!v).length,
)

function buildParams() {
  const params = new URLSearchParams()
  if (filters.q) params.set('q', filters.q)
  const statuses = groupStatuses(filters.status)
  if (statuses.length) params.set('status', statuses.join(','))
  if (filters.priority) params.set('priority', String(filters.priority))
  if (filters.severity) params.set('severity', String(filters.severity))
  if (filters.clarity) params.set('clarity', filters.clarity)
  if (filters.assignee) params.set('assignee', filters.assignee)
  if (filters.sort) params.set('sort', filters.sort)
  params.set('page', String(viewMode.value === 'kanban' ? 1 : page.value))
  params.set('page_size', String(viewMode.value === 'kanban' ? 200 : pageSize))
  return params.toString()
}

let loadSeq = 0
async function load(silent = false) {
  const seq = ++loadSeq
  if (!silent) loading.value = true
  else refreshing.value = true
  errorMsg.value = ''
  try {
    const res = await api<any>(`/tickets?${buildParams()}`)
    if (seq !== loadSeq) return
    items.value = res.items || []
    total.value = res.total || 0
    counts.value = res.counts || {}
    closableCount.value = res.closable_count || 0
  } catch (e) {
    if (seq !== loadSeq) return
    errorMsg.value = e instanceof ApiError ? e.message : '加载工单失败'
  } finally {
    if (seq === loadSeq) {
      loading.value = false
      refreshing.value = false
    }
  }
}

let reloadTimer: number | undefined
function scheduleReload() {
  window.clearTimeout(reloadTimer)
  reloadTimer = window.setTimeout(() => load(true), 280)
}

function readRoute() {
  const q = typeof route.query.q === 'string' ? route.query.q : ''
  const status = typeof route.query.status === 'string' ? route.query.status : ''
  filters.q = q
  filters.status = normalizeStatusGroupKey(status)
}

let searchTimer: number | undefined
watch(
  () => filters.q,
  (q) => {
    window.clearTimeout(searchTimer)
    searchTimer = window.setTimeout(() => {
      if (typeof route.query.q === 'string' && route.query.q === q) return
      const query: Record<string, string> = {}
      if (q.trim()) query.q = q.trim()
      if (filters.status) query.status = filters.status
      router.replace({ path: '/tickets', query })
    }, 420)
  },
)

watch(
  () => filters.status,
  (status) => {
    const currentQ = typeof route.query.q === 'string' ? route.query.q : ''
    if (status === (typeof route.query.status === 'string' ? route.query.status : '') && currentQ === filters.q) return
    const query: Record<string, string> = {}
    if (filters.q.trim()) query.q = filters.q.trim()
    if (status) query.status = status
    router.replace({ path: '/tickets', query })
  },
)

watch(
  () => [route.query.q, route.query.status],
  () => {
    readRoute()
    page.value = 1
    load()
  },
)

function onFilterChange() {
  page.value = 1
  load()
}

function resetFilters() {
  filters.q = ''
  filters.status = ''
  filters.priority = 0
  filters.severity = 0
  filters.clarity = ''
  filters.assignee = ''
  filters.sort = 'updated_desc'
  page.value = 1
  if (route.query.q || route.query.status) router.replace({ path: '/tickets' })
  else load()
}

function setView(mode: 'kanban' | 'list') {
  viewMode.value = mode
  localStorage.setItem('bugflow-tickets-view', mode)
  page.value = 1
  load()
}

function openTicket(id: number) {
  router.push(`/tickets/${id}`)
}

function cardDeleteBlocked(t: Ticket) {
  if (!t.zentao_gone) return '仅禅道侧已关闭、已转派或已不再指派给当前账号的工单可删除'
  if (['queued', 'running', 'needs_input', 'awaiting_acceptance', 'merging'].includes(t.status)) {
    return '工单仍处于排队/执行/验收流程中，请先取消并完成资源清理'
  }
  if (t.cleanup_status && t.cleanup_status !== 'cleaned') return '工单资源清理尚未完成，请先完成清理'
  if (t.slot > 0 && !['merged', 'cancelled'].includes(t.status)) {
    return '工单仍可能绑定槽位资源，请进入详情确认并清理后再删除'
  }
  return ''
}

function confirmDeleteTicket(t: Ticket) {
  const blocked = cardDeleteBlocked(t)
  if (blocked) {
    message.warning(blocked)
    return
  }
  dialog.warning({
    title: '删除工单',
    content: `将从 BugFlow 本地删除工单 #${t.zentao_bug_id}「${t.title}」及其讨论、计划、运行记录、附件与通知；不会修改禅道中的数据，也不会影响已合并的代码或验收材料目录。确定删除吗？`,
    positiveText: '确认删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await api(`/tickets/${t.id}`, { method: 'DELETE', body: { confirm: true } })
        message.success('工单已删除')
        await load(true)
        app.fetchOverview()
      } catch (e) {
        message.error(e instanceof ApiError ? e.message : '删除失败')
      }
    },
  })
}

function onPageChange(p: number) {
  page.value = p
  load()
}

let offEvent: (() => void) | null = null
onMounted(async () => {
  readRoute()
  await app.fetchMeta()
  app.fetchOverview()
  await load()
  offEvent = app.onEvent((ev) => {
    if (ev.type === 'ticket.updated' || ev.type === 'ticket.deleted' || ev.type === 'ticket.created' || ev.type === 'sync.status' || ev.type === 'settings.updated') {
      scheduleReload()
    }
  })
})

watch(
  () => app.ticketRevision,
  () => scheduleReload(),
)

onBeforeUnmount(() => {
  window.clearTimeout(reloadTimer)
  window.clearTimeout(searchTimer)
  offEvent?.()
})

const actionable = new Set(['pending_triage', 'needs_clarification', 'plan_review', 'needs_input', 'awaiting_acceptance', 'failed'])
</script>

<template>
  <div class="page-wrap tickets-page">
    <div class="page-header">
      <div>
        <h1 class="page-title">
          工单看板
          <span class="total-pill">{{ total }} 条</span>
        </h1>
        <p class="page-subtitle">从禅道只读同步的 Bug 工单，按状态流转；点击卡片查看描述、讨论、计划与 Worker 执行详情。</p>
      </div>
      <div class="header-actions">
        <n-button-group>
          <n-button :type="viewMode === 'kanban' ? 'primary' : 'default'" secondary @click="setView('kanban')">
            <template #icon><n-icon :component="GridOutline" /></template>
            看板
          </n-button>
          <n-button :type="viewMode === 'list' ? 'primary' : 'default'" secondary @click="setView('list')">
            <template #icon><n-icon :component="ListOutline" /></template>
            列表
          </n-button>
        </n-button-group>
        <n-button type="warning" secondary :loading="bulkClosing" :disabled="closableCount <= 0" @click="bulkCloseTickets">
          <template #icon><n-icon :component="CloseCircleOutline" /></template>
          一键关闭{{ closableCount > 0 ? `（${closableCount}）` : '' }}
        </n-button>
        <n-button secondary :loading="refreshing" @click="load(true)">
          <template #icon><n-icon :component="RefreshOutline" /></template>
          刷新
        </n-button>
      </div>
    </div>

    <div class="bf-card filter-card">
      <div class="filter-row">
        <n-input v-model:value="filters.q" clearable placeholder="搜索标题 / Bug 编号 / slug / 描述" class="f-search">
          <template #prefix><n-icon :component="SearchOutline" /></template>
        </n-input>
        <n-select v-model:value="filters.status" :options="statusOptions" class="f-select" placeholder="状态" />
        <n-select v-model:value="filters.priority" :options="priorityOptions" class="f-select-xs" @update:value="onFilterChange" />
        <n-select v-model:value="filters.severity" :options="severityOptions" class="f-select-xs" @update:value="onFilterChange" />
        <n-select v-model:value="filters.clarity" :options="clarityOptions" class="f-select-xs" @update:value="onFilterChange" />
        <n-input v-model:value="filters.assignee" clearable placeholder="指派人" class="f-assignee" @keyup.enter="onFilterChange" @blur="onFilterChange" />
        <n-select v-model:value="filters.sort" :options="sortOptions" class="f-select" @update:value="onFilterChange" />
        <n-button v-if="activeFilterCount > 0" quaternary @click="resetFilters">清空筛选</n-button>
      </div>
    </div>

    <div v-if="errorMsg" class="bf-card error-card">
      <n-icon :component="AlertCircleOutline" :size="26" />
      <div class="err-title">加载工单失败</div>
      <div class="err-msg">{{ errorMsg }}</div>
      <n-button type="primary" @click="load()">重试</n-button>
    </div>

    <template v-else-if="loading">
      <div class="skeleton-board">
        <div v-for="i in 5" :key="i" class="skeleton-col bf-card">
          <n-skeleton text :width="90" style="margin-bottom: 16px" />
          <div v-for="j in 2" :key="j" class="skeleton-card">
            <n-skeleton text :width="60" :height="16" />
            <n-skeleton text :repeat="2" style="margin-top: 10px" />
            <n-skeleton text :width="120" style="margin-top: 12px" />
          </div>
        </div>
      </div>
    </template>

    <template v-else-if="viewMode === 'kanban'">
      <div v-if="items.length === 0" class="bf-card empty-card">
        <EmptyState
          emoji="🪲"
          :title="activeFilterCount > 0 ? '没有符合筛选条件的工单' : '还没有同步到工单'"
          :desc="activeFilterCount > 0 ? '尝试清空筛选条件，或换个关键词搜索。' : '在设置中检查禅道同步配置，或点击右上角「立即同步」从禅道拉取指派给当前账号的 Bug。'"
        >
          <n-button v-if="activeFilterCount > 0" type="primary" secondary @click="resetFilters">清空筛选</n-button>
          <n-button v-else type="primary" secondary @click="router.push('/settings')">前往同步设置</n-button>
        </EmptyState>
      </div>
      <div v-else class="kanban">
        <div v-for="col in columns" :key="col.key" class="kanban-col" :class="{ dim: col.count === 0 }">
          <div class="col-head" :style="{ '--col-color': col.meta.color, '--col-soft': col.meta.soft }">
            <div class="col-head-top">
              <span class="bf-dot" :style="{ background: col.meta.color }" />
              <span class="col-name">{{ col.label }}</span>
              <span class="col-count" :style="{ color: col.meta.color, background: col.meta.soft }">{{ col.count }}</span>
            </div>
            <div class="col-desc">{{ col.meta.description }}</div>
          </div>
          <div class="col-body">
            <div v-if="col.tickets.length === 0" class="col-empty">暂无工单</div>
            <button
              v-for="t in col.tickets"
              :key="t.id"
              type="button"
              class="ticket-card"
              :class="{ highlight: actionable.has(t.status) && !t.zentao_gone, gone: t.zentao_gone, 'is-failed': !!ticketAbnormal(t) }"
              :style="{ '--accent': statusMeta(t.status).color }"
              @click="openTicket(t.id)"
            >
              <div class="tc-top">
                <span class="bug-id mono" :class="{ red: !!ticketAbnormal(t) }" :title="ticketAbnormal(t)">#{{ t.zentao_bug_id }}</span>
                <span
                  v-if="shouldShowFineStatus(t.status)"
                  class="tc-status"
                  :class="{ failed: t.status === 'failed' }"
                  :style="{ background: statusMeta(t.status).soft, color: statusMeta(t.status).color }"
                >
                  <span class="bf-dot" :style="{ background: statusMeta(t.status).color }" />{{ statusMeta(t.status).label }}
                </span>
                <span v-if="t.status === 'needs_input'" class="tc-inline-tag warn">等待人工补充</span>
                <span v-if="t.status === 'merging'" class="tc-inline-tag merge">合并推送中</span>
                <div v-if="t.zentao_gone || t.source_url || canCloseTicket(t)" class="tc-actions">
                  <span
                    v-if="canCloseTicket(t)"
                    class="tc-close"
                    title="关闭工单（从看板隐藏，可恢复）"
                    @click.stop="closeTicket(t)"
                  >关闭</span>
                  <span
                    v-if="t.zentao_gone"
                    class="tc-delete"
                    :class="{ disabled: !!cardDeleteBlocked(t) }"
                    :title="cardDeleteBlocked(t) || '删除工单'"
                    @click.stop="confirmDeleteTicket(t)"
                  >
                    <n-icon :component="TrashOutline" :size="13" />
                  </span>
                  <a v-if="t.source_url" :href="t.source_url" target="_blank" rel="noopener" class="tc-link" title="打开禅道详情" @click.stop>
                    <n-icon :component="OpenOutline" :size="14" />
                  </a>
                </div>
              </div>
              <div class="tc-tags">
                <span class="bf-chip" :style="{ background: priorityColor(t.priority) + '1f', color: priorityColor(t.priority) }">{{ priorityLabel(t.priority) }}</span>
                <span class="bf-chip soft">{{ severityLabel(t.severity) }}</span>
                <span class="bf-chip" :style="{ background: clarityColor(t.clarity) + '1c', color: clarityColor(t.clarity) }">{{ clarityLabel(t.clarity) }}</span>
              </div>
              <div class="tc-title">{{ t.title }}</div>
              <div v-if="t.zentao_gone" class="tc-gone">
                <n-icon :component="AlertCircleOutline" :size="13" />
                {{ t.zentao_flag === 'closed' ? '禅道侧已关闭' : t.zentao_flag === 'reassigned' ? '已转派他人' : '已不再指派给我' }}
              </div>
              <div v-if="ticketAbnormal(t) || (t.last_error && t.status === 'failed')" class="tc-error" :title="ticketAbnormal(t) || t.last_error">{{ ticketAbnormal(t) ? ticketAbnormal(t) + (t.last_error ? '：' + t.last_error : '') : t.last_error }}</div>
              <div class="tc-foot">
                <span class="foot-item" :title="'同步时间：' + formatShortTime(t.last_synced_at)">
                  <n-icon :component="TimeOutline" :size="12" /> {{ relativeTime(t.last_synced_at) }} 同步
                </span>
                <span v-if="t.assigned_to" class="foot-item">{{ t.assigned_to }}</span>
                <span class="foot-item wait" v-if="t.status !== 'merged' && t.status !== 'cancelled'">等待 {{ waitingDuration(t) }}</span>
              </div>
              <div v-if="t.slot > 0" class="tc-slot">槽位 {{ t.slot }}<span v-if="t.slug"> · {{ t.slug }}</span></div>
            </button>
          </div>
        </div>
      </div>
    </template>

    <template v-else>
      <div class="bf-card table-card">
        <div v-if="items.length === 0">
          <EmptyState emoji="🔍" :title="activeFilterCount > 0 ? '没有符合条件的工单' : '暂无工单'" desc="调整筛选条件或先执行一次禅道同步。" />
        </div>
        <div v-else class="table-scroll">
          <table class="ticket-table">
            <thead>
              <tr>
                <th style="width: 90px">Bug</th>
                <th>标题</th>
                <th style="width: 128px">状态</th>
                <th style="width: 118px">级别</th>
                <th style="width: 88px">清晰度</th>
                <th style="width: 100px">指派</th>
                <th style="width: 120px">同步时间</th>
                <th style="width: 120px">等待时长</th>
                <th style="width: 120px"></th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="t in items" :key="t.id" class="row" @click="openTicket(t.id)">
                <td><span class="bug-id mono" :class="{ red: !!ticketAbnormal(t) }" :title="ticketAbnormal(t)">#{{ t.zentao_bug_id }}</span></td>
                <td>
                  <div class="lt-title">{{ t.title }}</div>
                  <div v-if="t.zentao_gone" class="lt-gone">⚠ 禅道侧已关闭/转派</div>
                </td>
                <td><StatusTag :status="t.status" size="sm" /></td>
                <td>
                  <div class="lt-tags">
                    <span class="bf-chip" :style="{ background: priorityColor(t.priority) + '1f', color: priorityColor(t.priority) }">{{ priorityLabel(t.priority) }}</span>
                    <span class="bf-chip soft">{{ severityLabel(t.severity) }}</span>
                  </div>
                </td>
                <td><span class="bf-chip" :style="{ background: clarityColor(t.clarity) + '1c', color: clarityColor(t.clarity) }">{{ clarityLabel(t.clarity) }}</span></td>
                <td class="muted">{{ t.assigned_to || '—' }}</td>
                <td class="muted">{{ relativeTime(t.last_synced_at) }}</td>
                <td class="muted">{{ waitingDuration(t) }}</td>
                <td>
                  <div class="lt-actions">
                    <n-button text type="primary" size="small" @click.stop="openTicket(t.id)">
                      详情 <n-icon :component="ArrowForwardOutline" />
                    </n-button>
                    <n-button
                      v-if="canCloseTicket(t)"
                      text
                      size="small"
                      @click.stop="closeTicket(t)"
                    >关闭</n-button>
                    <n-button
                      v-if="t.zentao_gone"
                      text
                      type="error"
                      size="small"
                      :disabled="!!cardDeleteBlocked(t)"
                      :title="cardDeleteBlocked(t) || '删除工单'"
                      @click.stop="confirmDeleteTicket(t)"
                    >删除</n-button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-if="total > pageSize" class="pager-row">
          <span class="bf-muted">共 {{ total }} 条</span>
          <n-pagination v-model:page="page" :page-size="pageSize" :item-count="total" @update:page="onPageChange" />
        </div>
      </div>
    </template>
  </div>
</template>

<style scoped>
.tickets-page {
  flex: 1;
  height: 100%;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
}
.tickets-page > .page-header,
.tickets-page > .filter-card,
.tickets-page > .error-card {
  flex-shrink: 0;
}
.empty-card {
  flex: 1;
  min-height: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow-y: auto;
}
.total-pill {
  font-size: 12px;
  font-weight: 700;
  color: var(--bf-primary);
  background: var(--bf-primary-soft);
  padding: 4px 10px;
  border-radius: 999px;
}
.header-actions {
  display: flex;
  gap: 10px;
  align-items: center;
}
.filter-card {
  padding: 14px 16px;
}
.filter-row {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
  align-items: center;
}
.f-search {
  flex: 1 1 240px;
  min-width: 200px;
}
.f-select {
  width: 140px;
}
.f-select-xs {
  width: 132px;
}
.f-assignee {
  width: 120px;
}
.error-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  padding: 40px;
  color: var(--bf-text-3);
}
.error-card .err-title {
  font-weight: 700;
  color: var(--bf-text);
}
.error-card .err-msg {
  font-size: 13px;
  margin-bottom: 6px;
}
.skeleton-board,
.kanban {
  flex: 1;
  min-height: 0;
  min-width: 0;
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  grid-template-rows: minmax(0, 1fr);
  gap: 12px;
  align-items: stretch;
  overflow: hidden;
}
.skeleton-col {
  width: auto;
  min-width: 0;
  height: auto;
  overflow: hidden;
}
.skeleton-card {
  border: 1px solid var(--bf-border);
  border-radius: 12px;
  padding: 12px;
  margin-bottom: 10px;
}
.kanban-col {
  width: auto;
  min-width: 0;
  background: color-mix(in srgb, var(--bf-surface) 72%, transparent);
  border: 1px solid var(--bf-border);
  border-radius: 16px;
  display: flex;
  flex-direction: column;
  align-self: stretch;
  min-height: 0;
  max-height: 100%;
  overflow: hidden;
}
.kanban-col.dim {
  opacity: 0.78;
}
.col-head {
  flex-shrink: 0;
  padding: 11px 12px 9px;
  border-bottom: 1px solid var(--bf-border);
  border-top: 3px solid var(--col-color);
  border-radius: 16px 16px 0 0;
  background: linear-gradient(180deg, var(--col-soft), transparent);
}
.col-head-top {
  display: flex;
  align-items: center;
  gap: 7px;
}
.col-name {
  font-size: 13.5px;
  font-weight: 700;
  color: var(--bf-text);
  flex: 1;
}
.col-count {
  font-size: 11.5px;
  font-weight: 700;
  border-radius: 999px;
  padding: 2px 8px;
  min-width: 24px;
  text-align: center;
}
.col-desc {
  margin-top: 5px;
  font-size: 11px;
  color: var(--bf-text-3);
  line-height: 1.45;
}
.col-body {
  padding: 9px;
  overflow-y: auto;
  overflow-x: hidden;
  overscroll-behavior: contain;
  display: flex;
  flex-direction: column;
  gap: 9px;
  flex: 1;
  min-height: 0;
}
.col-empty {
  flex-shrink: 0;
  text-align: center;
  color: var(--bf-text-3);
  font-size: 12px;
  padding: 24px 0;
  border: 1px dashed var(--bf-border);
  border-radius: 12px;
  margin: 4px;
}
.ticket-card {
  flex-shrink: 0;
  text-align: left;
  border: 1px solid var(--bf-border);
  background: var(--bf-surface);
  border-radius: 12px;
  padding: 10px 11px;
  cursor: pointer;
  transition: transform 0.14s ease, box-shadow 0.14s ease, border-color 0.14s ease;
  display: flex;
  flex-direction: column;
  gap: 7px;
  font-family: inherit;
  width: 100%;
  box-shadow: 0 1px 2px rgba(15, 23, 42, 0.03);
}
.ticket-card:hover {
  transform: translateY(-2px);
  border-color: color-mix(in srgb, var(--accent) 55%, var(--bf-border));
  box-shadow: 0 10px 24px rgba(15, 23, 42, 0.09);
}
.ticket-card.highlight {
  border-left: 3px solid var(--accent);
}
.ticket-card.gone {
  background: repeating-linear-gradient(135deg, color-mix(in srgb, #f59e0b 5%, var(--bf-surface)), color-mix(in srgb, #f59e0b 5%, var(--bf-surface)) 10px, var(--bf-surface) 10px, var(--bf-surface) 20px);
}
.ticket-card.is-failed {
  border-color: color-mix(in srgb, #ef4444 42%, var(--bf-border));
  background: color-mix(in srgb, #ef4444 4%, var(--bf-surface));
}
.tc-top {
  display: flex;
  align-items: center;
  gap: 5px;
  flex-wrap: wrap;
}
.bug-id {
  font-size: 12px;
  font-weight: 700;
  color: var(--bf-primary);
}
.bug-id.red {
  color: #dc2626;
}
.tc-inline-tag {
  font-size: 10.5px;
  font-weight: 700;
  padding: 2px 7px;
  border-radius: 999px;
}
.tc-inline-tag.warn {
  background: rgba(249, 115, 22, 0.15);
  color: #ea580c;
}
.tc-inline-tag.merge {
  background: rgba(168, 85, 247, 0.15);
  color: #7c3aed;
}
.tc-close {
  font-size: 10.5px;
  font-weight: 600;
  color: var(--bf-text-3);
  padding: 2px 6px;
  border-radius: 6px;
  cursor: pointer;
}
.tc-close:hover {
  color: #dc2626;
  background: rgba(239, 68, 68, 0.12);
}
.tc-status {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 10.5px;
  font-weight: 700;
  line-height: 1.2;
  padding: 3px 7px;
  border-radius: 999px;
  white-space: nowrap;
}
.tc-status .bf-dot {
  width: 5px;
  height: 5px;
}
.tc-status.failed {
  border: 1px solid color-mix(in srgb, currentColor 38%, transparent);
}
.tc-tags {
  display: flex;
  gap: 4px;
  flex-wrap: wrap;
}
.tc-actions {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  margin-left: auto;
}
.tc-link {
  color: var(--bf-text-3);
  display: inline-flex;
  padding: 2px;
  border-radius: 6px;
}
.tc-link:hover {
  color: var(--bf-primary);
  background: var(--bf-primary-soft);
}
.tc-delete {
  color: var(--bf-text-3);
  display: inline-flex;
  padding: 2px;
  border-radius: 6px;
  cursor: pointer;
}
.tc-delete:hover {
  color: #dc2626;
  background: rgba(239, 68, 68, 0.12);
}
.tc-delete.disabled {
  opacity: 0.38;
  cursor: not-allowed;
}
.lt-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.tc-title {
  font-size: 13.2px;
  font-weight: 600;
  line-height: 1.5;
  color: var(--bf-text);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.tc-gone {
  display: flex;
  align-items: center;
  gap: 4px;
  font-size: 11.5px;
  color: #d97706;
  font-weight: 600;
}
.tc-error {
  font-size: 11.5px;
  color: #dc2626;
  background: rgba(239, 68, 68, 0.08);
  border-radius: 7px;
  padding: 4px 7px;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.tc-foot {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 11px;
  color: var(--bf-text-3);
}
.foot-item {
  display: inline-flex;
  align-items: center;
  gap: 3px;
}
.foot-item.wait {
  margin-left: auto;
  color: var(--bf-text-2);
  font-weight: 600;
}
.tc-slot {
  font-size: 11px;
  color: var(--bf-text-3);
  padding-top: 6px;
  border-top: 1px dashed var(--bf-border);
  font-family: 'JetBrains Mono', Menlo, monospace;
}
.table-card {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  padding: 6px 6px 14px;
}
.table-scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
  overscroll-behavior: contain;
}
.ticket-table {
  width: 100%;
  min-width: 980px;
  border-collapse: collapse;
  font-size: 13px;
}
.ticket-table th {
  position: sticky;
  top: 0;
  z-index: 1;
  background: var(--bf-surface);
  text-align: left;
  font-size: 11.5px;
  color: var(--bf-text-3);
  font-weight: 700;
  padding: 12px 12px;
  border-bottom: 1px solid var(--bf-border);
  white-space: nowrap;
}
.ticket-table td {
  padding: 12px 12px;
  border-bottom: 1px solid var(--bf-border);
  vertical-align: middle;
}
.ticket-table tbody tr {
  cursor: pointer;
  transition: background 0.12s ease;
}
.ticket-table tbody tr:hover {
  background: var(--bf-surface-2);
}
.lt-title {
  font-weight: 600;
  color: var(--bf-text);
  line-height: 1.45;
}
.lt-gone {
  font-size: 11.5px;
  color: #d97706;
  margin-top: 2px;
}
.lt-tags {
  display: flex;
  gap: 4px;
  flex-wrap: wrap;
}
.muted {
  color: var(--bf-text-3);
  font-size: 12.5px;
  white-space: nowrap;
}
.pager-row {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 14px 2px;
}
@media (max-width: 1240px) {
  .skeleton-board,
  .kanban {
    grid-template-columns: none;
    grid-template-rows: minmax(0, 1fr);
    grid-auto-flow: column;
    grid-auto-columns: 264px;
    overflow-x: auto;
    overflow-y: hidden;
    overscroll-behavior: contain;
    padding-bottom: 4px;
  }
}
@media (max-width: 720px) {
  .filter-row > * {
    flex: 1 1 140px;
    width: auto;
  }
  .tickets-page {
    flex: 0 0 auto;
    height: auto;
    min-height: 100%;
    overflow: visible;
  }
  .skeleton-board {
    flex: 0 0 auto;
    height: 440px;
  }
  .kanban {
    flex: 0 0 auto;
    height: 440px;
    min-height: 0;
  }
  .table-card {
    flex: 0 0 auto;
    height: 440px;
    min-height: 0;
  }
}
</style>
