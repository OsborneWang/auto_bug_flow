<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { NButton, NIcon, NInput, NSelect, NSpin, useDialog, useMessage } from 'naive-ui'
import { SearchOutline, RefreshOutline, ArrowForwardOutline, TimeOutline } from '@vicons/ionicons5'
import StatusTag from '@/components/StatusTag.vue'
import EmptyState from '@/components/EmptyState.vue'
import { api, ApiError } from '@/api/client'
import { useAppStore } from '@/stores/app'
import type { Ticket } from '@/types'
import { clarityLabel, priorityColor, severityLabel, relativeTime, formatShortTime } from '@/utils/format'

const app = useAppStore()
const router = useRouter()
const dialog = useDialog()
const message = useMessage()

const loading = ref(true)
const refreshing = ref(false)
const errorMsg = ref('')
const items = ref<Ticket[]>([])
const total = ref(0)
const q = ref('')
const status = ref('')

const statusOptions = [
  { label: '全部状态', value: '' },
  { label: '待启动', value: 'pending_triage,needs_clarification,plan_review' },
  { label: '排队中', value: 'queued' },
  { label: '执行中', value: 'running,needs_input' },
  { label: '待验收', value: 'awaiting_acceptance,merging' },
  { label: '已完成', value: 'merged' },
  { label: '异常', value: 'failed' },
  { label: '已取消', value: 'cancelled' },
]

const closedCount = computed(() => items.value.filter((t) => t.closed_at).length)

async function load(silent = false) {
  if (!silent) loading.value = true
  else refreshing.value = true
  errorMsg.value = ''
  try {
    const params = new URLSearchParams()
    params.set('history', '1')
    params.set('page_size', '200')
    if (q.value.trim()) params.set('q', q.value.trim())
    if (status.value) params.set('status', status.value)
    const res = await api<any>(`/tickets?${params.toString()}`)
    items.value = res.items || []
    total.value = res.total || 0
  } catch (e) {
    errorMsg.value = e instanceof ApiError ? e.message : '加载历史任务失败'
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

let searchTimer: number | undefined
watch(q, () => {
  window.clearTimeout(searchTimer)
  searchTimer = window.setTimeout(() => load(true), 350)
})
watch(status, () => load(true))

function restoreTicket(t: Ticket) {
  dialog.info({
    title: '恢复工单',
    content: `将恢复工单 #${t.zentao_bug_id}「${t.title}」到看板，确定恢复吗？`,
    positiveText: '恢复',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await api(`/tickets/${t.id}/actions/restore`, { method: 'POST', body: {} })
        message.success('工单已恢复，可在看板查看')
        await load(true)
        app.fetchOverview()
      } catch (e) {
        message.error(e instanceof ApiError ? e.message : '恢复失败')
      }
    },
  })
}

let offEvent: (() => void) | null = null
onMounted(async () => {
  await load()
  offEvent = app.onEvent((ev) => {
    if (ev.type === 'ticket.updated' || ev.type === 'ticket.deleted' || ev.type === 'ticket.created') {
      load(true)
    }
  })
})
watch(() => app.ticketRevision, () => load(true))
onBeforeUnmount(() => {
  window.clearTimeout(searchTimer)
  offEvent?.()
})
</script>

<template>
  <div class="page-wrap">
    <div class="page-header">
      <div>
        <h1 class="page-title">历史任务 <span class="total-pill">{{ total }} 条</span></h1>
        <p class="page-subtitle">查看历史以来的所有任务（含已关闭、已取消、已验收）；关闭的工单可在此恢复显示到看板。</p>
      </div>
      <div class="header-actions">
        <n-button secondary :loading="refreshing" @click="load(true)">
          <template #icon><n-icon :component="RefreshOutline" /></template>刷新
        </n-button>
      </div>
    </div>

    <div class="bf-card filter-card">
      <div class="filter-row">
        <n-input v-model:value="q" clearable placeholder="搜索标题 / Bug 编号 / slug / 描述" class="f-search">
          <template #prefix><n-icon :component="SearchOutline" /></template>
        </n-input>
        <n-select v-model:value="status" :options="statusOptions" class="f-select" />
        <span class="bf-muted">已关闭 {{ closedCount }} 条</span>
      </div>
    </div>

    <div v-if="errorMsg" class="bf-card">
      <EmptyState emoji="⚠️" title="加载失败" :desc="errorMsg">
        <n-button type="primary" @click="load()">重试</n-button>
      </EmptyState>
    </div>
    <div v-else-if="loading" class="bf-card center-spin"><n-spin /> 正在加载历史任务…</div>
    <div v-else class="bf-card table-card">
      <div v-if="items.length === 0">
        <EmptyState emoji="📜" title="暂无历史任务" desc="调整筛选条件或等待禅道同步更多任务。" />
      </div>
      <div v-else class="table-scroll">
        <table class="ticket-table">
          <thead>
            <tr>
              <th style="width: 92px">Bug</th>
              <th>标题</th>
              <th style="width: 132px">状态</th>
              <th style="width: 96px">标记</th>
              <th style="width: 125px">更新时间</th>
              <th style="width: 170px"></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="t in items" :key="t.id" class="row" @click="router.push(`/tickets/${t.id}`)">
              <td><span class="bug-id mono">#{{ t.zentao_bug_id }}</span></td>
              <td>
                <div class="lt-title">{{ t.title }}</div>
                <div class="lt-meta">
                  <span class="bf-chip" :style="{ background: priorityColor(t.priority) + '1f', color: priorityColor(t.priority) }">P{{ t.priority }}</span>
                  <span class="bf-chip soft">{{ severityLabel(t.severity) }}</span>
                  <span class="bf-chip soft">{{ clarityLabel(t.clarity) }}</span>
                  <span v-if="t.closed_at" class="bf-chip" style="background: rgba(148,163,184,.18); color: #475569">已关闭</span>
                  <span v-else-if="t.status === 'cancelled'" class="bf-chip" style="background: rgba(148,163,184,.18); color: #475569">已取消</span>
                </div>
                <div v-if="t.closed_note" class="bf-muted">关闭备注：{{ t.closed_note }}</div>
              </td>
              <td><StatusTag :status="t.status" size="sm" /></td>
              <td class="muted">{{ t.closed_at ? '已关闭' : t.status === 'cancelled' ? '已取消' : t.status === 'merged' ? '已完成' : '—' }}</td>
              <td class="muted" :title="formatShortTime(t.updated_at)">{{ relativeTime(t.updated_at) }}</td>
              <td>
                <div class="lt-actions">
                  <n-button text type="primary" size="small" @click.stop="router.push(`/tickets/${t.id}`)">
                    详情 <n-icon :component="ArrowForwardOutline" />
                  </n-button>
                  <n-button v-if="t.closed_at" text type="primary" size="small" @click.stop="restoreTicket(t)">恢复显示</n-button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>

<style scoped>
.total-pill {
  font-size: 12px;
  font-weight: 700;
  color: var(--bf-primary);
  background: var(--bf-primary-soft);
  padding: 4px 10px;
  border-radius: 999px;
}
.header-actions { display: flex; gap: 10px; align-items: center; }
.filter-card { padding: 14px 16px; }
.filter-row { display: flex; gap: 10px; flex-wrap: wrap; align-items: center; }
.f-search { flex: 1 1 260px; min-width: 220px; }
.f-select { width: 160px; }
.table-card { padding: 6px 6px 14px; overflow: hidden; }
.table-scroll { overflow: auto; max-height: calc(100vh - 260px); }
.ticket-table { width: 100%; min-width: 860px; border-collapse: collapse; }
.ticket-table th { text-align: left; font-size: 11.5px; color: var(--bf-text-3); padding: 10px 12px; border-bottom: 1px solid var(--bf-border); }
.ticket-table td { padding: 11px 12px; border-bottom: 1px solid var(--bf-border); vertical-align: middle; }
.row { cursor: pointer; }
.row:hover { background: var(--bf-surface-2); }
.bug-id { font-size: 12px; font-weight: 700; color: var(--bf-primary); }
.lt-title { font-weight: 600; color: var(--bf-text); line-height: 1.45; }
.lt-meta { display: flex; gap: 5px; flex-wrap: wrap; margin-top: 5px; }
.lt-actions { display: flex; gap: 8px; flex-wrap: wrap; }
.muted { color: var(--bf-text-3); font-size: 12px; }
.center-spin { display: flex; align-items: center; justify-content: center; gap: 8px; padding: 60px; color: var(--bf-text-3); }
</style>
