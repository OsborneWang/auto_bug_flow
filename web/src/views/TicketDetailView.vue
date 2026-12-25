<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  NButton, NIcon, NInput, NModal, NAlert, NSpin, NCheckbox, NTooltip, NBadge, NPopconfirm,
} from 'naive-ui'
import { useDialog, useMessage } from 'naive-ui'
import {
  ArrowBackOutline,
  OpenOutline,
  CreateOutline,
  CheckmarkCircleOutline,
  CloseCircleOutline,
  PlayOutline,
  StopCircleOutline,
  TrashOutline,
  RefreshOutline,
  SendOutline,
  DocumentTextOutline,
  ChatbubbleEllipsesOutline,
  GitBranchOutline,
  LinkOutline,
  WarningOutline,
  TimeOutline,
  SparklesOutline,
  ShieldCheckmarkOutline,
  ServerOutline,
  LayersOutline,
  InformationCircleOutline,
  SaveOutline,
  RocketOutline,
  TerminalOutline,
  ChevronForwardOutline,
  FlashOutline,
} from '@vicons/ionicons5'
import StatusTag from '@/components/StatusTag.vue'
import MarkdownView from '@/components/MarkdownView.vue'
import ImagePasteInput from '@/components/ImagePasteInput.vue'
import EmptyState from '@/components/EmptyState.vue'
import LiveRunPanel from '@/components/LiveRunPanel.vue'
import RunCard from '@/components/RunCard.vue'
import { api, ApiError, assetUrl } from '@/api/client'
import { useAppStore } from '@/stores/app'
import type { Attachment, LiveState, Plan, Run, Ticket, TicketEvent, TicketMessage, ToolAction } from '@/types'
import {
  statusMeta,
  statusLabel,
  clarityLabel,
  clarityColor,
  priorityColor,
  severityLabel,
  roleLabel,
  runKindLabel,
  runStatusLabel,
  runStatusColor,
  formatTime,
  formatShortTime,
  relativeTime,
  formatDuration,
  shortSha,
  waitingDuration,
  eventMeta,
  slotStatusLabel,
  slotStatusColor,
  notificationMeta,
} from '@/utils/format'

const route = useRoute()
const router = useRouter()
const app = useAppStore()
const message = useMessage()
const dialog = useDialog()

const ticketId = computed(() => Number(route.params.id))
const loading = ref(true)
const reloading = ref(false)
const errorMsg = ref('')
const detail = ref<any>(null)
const actionBusy = ref('')

const ticket = computed<Ticket | null>(() => detail.value?.ticket || null)
const messages = computed<TicketMessage[]>(() => detail.value?.messages || [])
const plans = computed<Plan[]>(() => detail.value?.plans || [])
const runs = computed<Run[]>(() => detail.value?.runs || [])
const events = computed<TicketEvent[]>(() => detail.value?.events || [])
const slot = computed<any>(() => detail.value?.slot || null)
const previewSlot = computed<any>(() => detail.value?.preview_slot || null)
const previewBusy = ref(false)

const latestWorkerRun = computed<Run | null>(() => runs.value.find((r) => r.role === 'worker') || null)
const activeWorker = computed<Run | null>(() => runs.value.find((r) => r.role === 'worker' && ['starting', 'running'].includes(r.status)) || null)
const activeAnalyst = computed<Run | null>(() => runs.value.find((r) => r.role === 'analyst' && ['starting', 'running'].includes(r.status)) || null)
const queuedAnalyst = computed<Run | null>(() => runs.value.find((r) => r.role === 'analyst' && r.status === 'queued') || null)

const latestResult = computed(() => latestWorkerRun.value?.result || null)
const openQuestions = computed(() => {
  if (ticket.value?.status !== 'needs_input') return []
  return latestResult.value?.questions || []
})

const liveMap = reactive<Record<number, LiveState>>({})
const logsLoading = reactive<Record<number, boolean>>({})

function liveFor(run: Run): LiveState {
  if (!liveMap[run.id]) {
    liveMap[run.id] = { text: '', thinking: false, toolActions: [], statusLine: '' }
  }
  return liveMap[run.id]
}

// ---- git info ----
const gitInfo = ref<any>(null)
const gitLoading = ref(false)
const gitError = ref('')
let gitSeq = 0

async function loadGit(silent = false) {
  const t = ticket.value
  if (!t || (!t.worktree && !t.preview_url && !(t.ports && t.ports.length))) {
    gitInfo.value = null
    return
  }
  const seq = ++gitSeq
  if (!silent) gitLoading.value = true
  gitError.value = ''
  try {
    const res = await api<any>(`/tickets/${t.id}/git-info`)
    if (seq !== gitSeq) return
    gitInfo.value = res
  } catch (e) {
    if (seq !== gitSeq) return
    gitError.value = e instanceof ApiError ? e.message : '读取 git 信息失败'
  } finally {
    if (seq === gitSeq) gitLoading.value = false
  }
}

// While awaiting acceptance, poll the live listening state so the preview
// banner/button appear automatically once the worker's services are up.
const PREVIEW_POLL_MS = 4000
let portPollTimer: number | undefined
let portPollBusy = false

function stopPortPolling() {
  if (portPollTimer !== undefined) {
    window.clearInterval(portPollTimer)
    portPollTimer = undefined
  }
}

function syncPortPolling() {
  if (ticket.value?.status === 'awaiting_acceptance') {
    if (portPollTimer === undefined) {
      portPollTimer = window.setInterval(async () => {
        if (ticket.value?.status !== 'awaiting_acceptance') {
          stopPortPolling()
          return
        }
        if (portPollBusy) return
        portPollBusy = true
        try {
          await loadGit(true)
        } finally {
          portPollBusy = false
        }
      }, PREVIEW_POLL_MS)
    }
  } else {
    stopPortPolling()
  }
}

async function loadDetail(silent = false) {
  if (!ticketId.value) return
  if (!silent) loading.value = true
  else reloading.value = true
  if (!silent) errorMsg.value = ''
  try {
    const res = await api<any>(`/tickets/${ticketId.value}`)
    detail.value = res
    syncPortPolling()
    const active = (res.runs || []).filter((r: Run) => ['starting', 'running'].includes(r.status))
    for (const r of active) {
      if (!liveMap[r.id]) {
        liveMap[r.id] = { text: '', thinking: false, toolActions: [], statusLine: '' }
      }
      if (!logsLoading[r.id]) {
        logsLoading[r.id] = true
        api<any>(`/runs/${r.id}/logs`)
          .then((logs) => {
            const live = liveFor(r)
            if (!live.text && logs.final_text) live.text = logs.final_text
            if (!live.toolActions.length && logs.tool_actions) live.toolActions = logs.tool_actions
          })
          .catch(() => {})
          .finally(() => {
            logsLoading[r.id] = false
          })
      }
    }
    await loadGit(silent)
    ensureSelectedPlan()
  } catch (e) {
    if (!silent) errorMsg.value = e instanceof ApiError ? e.message : '加载工单详情失败'
  } finally {
    loading.value = false
    reloading.value = false
  }
}

let reloadTimer: number | undefined
function scheduleReload() {
  window.clearTimeout(reloadTimer)
  reloadTimer = window.setTimeout(() => loadDetail(true), 300)
}

// ---- live SSE ----
function handleSSE(ev: any) {
  if (!ticketId.value) return
  if (ev.type === 'run.output' && Number(ev.data?.ticket_id) === ticketId.value) {
    const rid = Number(ev.data.run_id)
    if (!liveMap[rid]) liveMap[rid] = { text: '', thinking: false, toolActions: [], statusLine: '' }
    const live = liveMap[rid]
    const stream = ev.data.stream
    if (stream === 'text') {
      live.text += ev.data.delta || ''
      live.thinking = false
    } else if (stream === 'thinking') {
      live.thinking = true
    } else if (stream === 'tool_start') {
      const a = ev.data.action as ToolAction
      if (a) live.toolActions.push(a)
    } else if (stream === 'tool_end') {
      const a = ev.data.action as ToolAction
      if (a) {
        const idx = live.toolActions.findIndex((x) => x.tool_call_id === a.tool_call_id)
        if (idx >= 0) live.toolActions[idx] = a
        else live.toolActions.push(a)
      }
    } else if (stream === 'status') {
      const st = ev.data.status
      if (st === 'settled' || st === 'agent_end') live.statusLine = '模型输出结束，等待进程退出…'
      else if (st === 'started') live.statusLine = `进程已启动（PID ${ev.data.pid || '?'}）`
      else if (st === 'timeout') live.statusLine = '运行超时，正在终止进程组…'
      else live.statusLine = String(st)
    } else if (stream === 'assistant') {
      live.thinking = false
    }
  } else if (ev.type === 'run.updated' && Number(ev.data?.ticket_id) === ticketId.value) {
    scheduleReload()
  } else if (ev.type === 'ticket.updated' && Number(ev.data?.id) === ticketId.value) {
    scheduleReload()
  } else if ((ev.type === 'ticket.message' || ev.type === 'ticket.event') && Number(ev.data?.ticket_id) === ticketId.value) {
    scheduleReload()
  } else if (ev.type === 'ticket.deleted' && Number(ev.data?.id) === ticketId.value) {
    message.info('该工单已被删除')
    router.push('/tickets')
  }
}

// ---- plans ----
const selectedPlanId = ref<number | null>(null)
const selectedPlan = computed<Plan | null>(() => plans.value.find((p) => p.id === selectedPlanId.value) || null)
const planEditing = ref(false)
const planEditText = ref('')
const planSaving = ref(false)

function ensureSelectedPlan() {
  if (selectedPlanId.value && plans.value.some((p) => p.id === selectedPlanId.value)) return
  const preferred = plans.value.find((p) => p.status === 'draft') || plans.value.find((p) => p.status === 'approved') || plans.value[0]
  selectedPlanId.value = preferred ? preferred.id : null
  planEditing.value = false
}

const planStatusMeta = (st: string) => {
  if (st === 'approved') return { label: '已批准', color: '#10b981' }
  if (st === 'superseded') return { label: '已作废', color: '#94a3b8' }
  return { label: '草稿', color: '#8b5cf6' }
}

function startPlanEdit() {
  if (!selectedPlan.value) return
  planEditText.value = selectedPlan.value.content_md
  planEditing.value = true
}

async function savePlanEdit() {
  if (!selectedPlan.value) return
  planSaving.value = true
  try {
    await api(`/tickets/${ticketId.value}/plans/${selectedPlan.value.id}`, { method: 'PUT', body: { content_md: planEditText.value } })
    message.success('计划草稿已保存')
    planEditing.value = false
    await loadDetail(true)
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '保存失败')
  } finally {
    planSaving.value = false
  }
}

// new draft modal
const draftModal = reactive({
  show: false,
  title: '新建计划草稿',
  content: '',
  saving: false,
})
function openNewDraft(content = '', title = '新建计划草稿') {
  draftModal.title = title
  draftModal.content = content || selectedPlan.value?.content_md || ''
  draftModal.show = true
}
async function submitNewDraft() {
  if (!draftModal.content.trim()) {
    message.warning('计划内容不能为空')
    return
  }
  draftModal.saving = true
  try {
    const res = await api<any>(`/tickets/${ticketId.value}/plans`, { method: 'POST', body: { content_md: draftModal.content } })
    message.success(`已保存计划草稿 v${res.plan?.version ?? ''}`)
    draftModal.show = false
    selectedPlanId.value = res.plan?.id ?? selectedPlanId.value
    await loadDetail(true)
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '保存失败')
  } finally {
    draftModal.saving = false
  }
}

// ---- action modal ----
const actionModal = reactive({
  show: false,
  action: '',
  title: '',
  description: '',
  note: '',
  feedback: '',
  instruction: '',
  plan_id: 0,
  trigger_analyst: true,
  update_plan: false,
  showNote: false,
  showFeedback: false,
  showInstruction: false,
  showTriggerAnalyst: false,
  showUpdatePlan: false,
  noteRequired: false,
  confirmText: '确认',
  loading: false,
  attachments: [] as Attachment[],
  uploading: false,
})

function openAction(action: string, plan?: Plan) {
  Object.assign(actionModal, {
    show: true,
    action,
    title: '',
    description: '',
    note: '',
    feedback: '',
    instruction: '',
    plan_id: 0,
    trigger_analyst: true,
    update_plan: false,
    showNote: false,
    showFeedback: false,
    showInstruction: false,
    showTriggerAnalyst: false,
    showUpdatePlan: false,
    noteRequired: false,
    confirmText: '确认',
    loading: false,
    attachments: [],
    uploading: false,
  })
  switch (action) {
    case 'confirm-clear':
      actionModal.title = '确认清晰并批准派单'
      actionModal.description = '确认该 Bug 需求清晰，直接进入派单队列。调度器会按 FIFO 分配空闲槽位与 Worker。'
      actionModal.showNote = true
      actionModal.confirmText = '确认清晰并派单'
      break
    case 'needs-clarification':
      actionModal.title = '标记为需要澄清'
      actionModal.description = '将工单转入「待澄清」，可立即触发只读分析师首轮，逐轮提问并产出修复计划。'
      actionModal.showNote = true
      actionModal.showTriggerAnalyst = true
      actionModal.note = ''
      actionModal.confirmText = '标记需要澄清'
      break
    case 'return-to-discussion':
      actionModal.title = '退回继续讨论'
      actionModal.description = '将工单退回「待澄清」，继续与分析师讨论或修订计划。'
      actionModal.showNote = true
      actionModal.showTriggerAnalyst = true
      actionModal.trigger_analyst = false
      actionModal.confirmText = '退回讨论'
      break
    case 'approve-plan':
      actionModal.title = `批准计划 v${plan?.version ?? selectedPlan.value?.version ?? ''} 并派单`
      actionModal.description = '批准后将冻结该计划版本（记录批准人与时间），工单进入排队队列；计划作为 Worker 的不可变输入。'
      actionModal.plan_id = plan?.id || selectedPlan.value?.id || 0
      actionModal.showNote = true
      actionModal.confirmText = '批准计划并派单'
      break
    case 'reject':
      actionModal.title = '退回修改'
      actionModal.description = '把验收意见退回给 Worker，将在同一会话、同一 worktree 与租约上继续修复。'
      actionModal.showFeedback = true
      actionModal.noteRequired = true
      actionModal.confirmText = '退回修改'
      break
    case 'trigger-analyst':
      actionModal.title = '触发分析师'
      actionModal.description = '分析师使用只读工具阅读项目源码与工单信息，逐轮提问或产出修复计划。'
      actionModal.showInstruction = true
      actionModal.showUpdatePlan = true
      actionModal.instruction = '请根据当前 Bug 信息、讨论记录与计划草稿，更新修复计划。'
      actionModal.confirmText = '触发分析师'
      break
    case 'trigger-analyst-update':
      actionModal.title = '交给分析师更新计划'
      actionModal.description = '分析师会基于当前讨论与计划草稿输出新版完整修复计划，并自动保存为新的草稿版本。'
      actionModal.showInstruction = true
      actionModal.showUpdatePlan = true
      actionModal.update_plan = true
      actionModal.instruction = '请根据当前 Bug 信息、讨论记录与计划草稿，输出完整的新版修复计划。'
      actionModal.confirmText = '交给分析师更新'
      actionModal.action = 'trigger-analyst'
      break
  }
}

async function submitActionModal() {
  if (actionModal.loading || actionModal.uploading) return
  if (actionModal.action === 'reject' && !actionModal.feedback.trim() && !actionModal.attachments.length) {
    message.warning('请填写退回修改意见或附上图片')
    return
  }
  actionModal.loading = true
  try {
    const attachment_ids = actionModal.attachments.map((a) => a.id)
    let res: any
    switch (actionModal.action) {
      case 'confirm-clear':
        res = await api(`/tickets/${ticketId.value}/actions/confirm-clear`, { method: 'POST', body: { note: actionModal.note, attachment_ids } })
        message.success('已确认清晰，工单进入排队队列')
        break
      case 'needs-clarification':
        res = await api(`/tickets/${ticketId.value}/actions/needs-clarification`, {
          method: 'POST',
          body: { note: actionModal.note, trigger_analyst: actionModal.trigger_analyst, attachment_ids },
        })
        message.success('已标记为需要澄清')
        if (res?.warning) message.warning(res.warning)
        break
      case 'return-to-discussion':
        res = await api(`/tickets/${ticketId.value}/actions/return-to-discussion`, {
          method: 'POST',
          body: { note: actionModal.note, trigger_analyst: actionModal.trigger_analyst, attachment_ids },
        })
        message.success('已退回继续讨论')
        if (res?.warning) message.warning(res.warning)
        break
      case 'approve-plan':
        res = await api(`/tickets/${ticketId.value}/plans/${actionModal.plan_id}/approve`, { method: 'POST', body: { note: actionModal.note, attachment_ids } })
        message.success('计划已批准，工单进入排队队列')
        break
      case 'reject':
        res = await api(`/tickets/${ticketId.value}/actions/reject`, { method: 'POST', body: { feedback: actionModal.feedback, attachment_ids } })
        message.success('已退回修改，Worker 继续修复')
        break
      case 'trigger-analyst': {
        res = await api(`/tickets/${ticketId.value}/actions/trigger-analyst`, {
          method: 'POST',
          body: {
            instruction: actionModal.instruction,
            update_plan: actionModal.update_plan,
            attachment_ids,
          },
        })
        message.success('分析师任务已入队')
        break
      }
      default:
        break
    }
    if (res?.warning) message.warning(res.warning)
    actionModal.attachments = []
    actionModal.show = false
    await loadDetail(true)
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '操作失败')
  } finally {
    actionModal.loading = false
  }
}

// ---- simple actions ----
async function doSimple(action: string, label: string) {
  actionBusy.value = action
  try {
    const res = await api<any>(`/tickets/${ticketId.value}/actions/${action}`, { method: 'POST', body: {} })
    if (res?.warning) message.warning(res.warning)
    message.success(label)
    await loadDetail(true)
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '操作失败')
  } finally {
    actionBusy.value = ''
  }
}

function acceptTicket() {
  dialog.warning({
    title: '验收通过并合并推送',
    content: '将校验分支提交与提交信息模板，依次合并到主工作区并推送 origin；成功后自动清理预览服务、端口、worktree、分支与隔离数据库（保留验收材料目录）。任何一步失败会进入失败状态并可重试。确定验收吗？',
    positiveText: '验收通过并合并',
    negativeText: '再检查一下',
    onPositiveClick: async () => {
      actionBusy.value = 'accept'
      try {
        await api(`/tickets/${ticketId.value}/actions/accept`, { method: 'POST', body: {} })
        message.success('验收通过，正在合并推送…')
        await loadDetail(true)
      } catch (e) {
        message.error(e instanceof ApiError ? e.message : '验收失败')
      } finally {
        actionBusy.value = ''
      }
    },
  })
}

function cancelTicket() {
  dialog.warning({
    title: '取消工单',
    content: '取消后将终止运行中的进程组，清理 Worktree/预览/端口/数据库并释放租约，工单进入终态「已取消」。确定取消吗？',
    positiveText: '确认取消',
    negativeText: '返回',
    onPositiveClick: async () => {
      actionBusy.value = 'cancel'
      try {
        await api(`/tickets/${ticketId.value}/actions/cancel`, { method: 'POST', body: {} })
        message.success('工单已取消，开始清理资源')
        await loadDetail(true)
      } catch (e) {
        message.error(e instanceof ApiError ? e.message : '取消失败')
      } finally {
        actionBusy.value = ''
      }
    },
  })
}

function terminateWorker() {
  dialog.warning({
    title: '终止 Worker',
    content: '将向 Worker 整个进程组发送终止信号。工单进入「失败/需处理」，保留 worktree 与租约，可重试或取消清理。确定终止吗？',
    positiveText: '终止 Worker',
    negativeText: '取消',
    onPositiveClick: async () => {
      actionBusy.value = 'terminate'
      try {
        await api(`/tickets/${ticketId.value}/actions/terminate`, { method: 'POST', body: {} })
        message.success('已发送终止信号')
        await loadDetail(true)
      } catch (e) {
        message.error(e instanceof ApiError ? e.message : '终止失败')
      } finally {
        actionBusy.value = ''
      }
    },
  })
}

function isMergeConflictFailure() {
  const err = String(ticket.value?.last_error || '')
  if (ticket.value?.last_failure_stage !== 'merge') return false
  if (err.includes('主仓库基线分支与远端')) return false
  return err.includes('合并冲突') || /conflict/i.test(err)
}

async function retryTicket(mode: 'auto' | 'merge' | 'worker' = 'auto') {
  actionBusy.value = 'retry'
  try {
    const res = await api<any>(`/tickets/${ticketId.value}/actions/retry`, { method: 'POST', body: { mode } })
    if (res?.ticket?.status === 'merging') {
      message.success('已重新开始合并推送')
    } else {
      message.success('已进入派单队列，Worker 将处理失败原因并重新提交')
    }
    await loadDetail(true)
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '重试失败')
  } finally {
    actionBusy.value = ''
  }
}

// ---- messages ----
const newMessage = ref('')
const messageAttachments = ref<Attachment[]>([])
const messageUploading = ref(false)
const triggerAnalystReply = ref(true)
const sending = ref(false)

const composerPlaceholder = computed(() => {
  const st = ticket.value?.status
  if (st === 'needs_input') return '回复 Worker 的问题（发送后将自动继续执行同一会话/Worktree）…'
  if (st === 'needs_clarification') return '输入澄清说明或讨论内容…'
  if (st === 'plan_review') return '补充备注（计划请在上方编辑或交给分析师更新）…'
  return '添加讨论备注…'
})

async function sendMessage() {
  if ((!newMessage.value.trim() && !messageAttachments.value.length) || sending.value || messageUploading.value) return
  sending.value = true
  try {
    const res = await api<any>(`/tickets/${ticketId.value}/messages`, {
      method: 'POST',
      body: {
        content: newMessage.value,
        trigger_analyst: ticket.value?.status === 'needs_clarification' ? triggerAnalystReply.value : false,
        attachment_ids: messageAttachments.value.map((a) => a.id),
      },
    })
    if (res?.warning) message.warning(res.warning)
    newMessage.value = ''
    messageAttachments.value = []
    if (ticket.value?.status === 'needs_input') message.success('已发送回复，Worker 将继续执行')
    else if (res?.analyst_run) message.success('已发送，并已触发分析师回复')
    else message.success('已发送')
    await loadDetail(true)
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '发送失败')
  } finally {
    sending.value = false
  }
}

// ---- logs modal ----
const logsModal = reactive({
  show: false,
  title: '',
  loading: false,
  data: null as any,
})
async function openRunLogs(run: Run) {
  logsModal.show = true
  logsModal.title = `运行 #${run.id} 日志 · ${runKindLabel(run.kind)}`
  logsModal.loading = true
  logsModal.data = null
  try {
    logsModal.data = await api<any>(`/runs/${run.id}/logs`)
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '加载日志失败')
  } finally {
    logsModal.loading = false
  }
}

// ---- preview & git derived ----
const previewURL = computed(() => {
  if (ticket.value?.status === 'awaiting_acceptance' && previewSlot.value?.preview_url) {
    return String(previewSlot.value.preview_url).trim()
  }
  if (ticket.value?.status === 'awaiting_acceptance') return ''
  return (ticket.value?.preview_url || '').trim()
})
const previewURLValid = computed(() => {
  if (!previewURL.value) return false
  try {
    const u = new URL(previewURL.value)
    if (u.protocol !== 'http:' && u.protocol !== 'https:') return false
    const host = u.hostname.toLowerCase()
    if (!host || host === 'localhost' || host === '127.0.0.1' || host === '::1' || host === '[::1]') return false
    return true
  } catch {
    return false
  }
})
const portBusy = computed(() => gitInfo.value?.port_busy || null)
const ticketPorts = computed<number[]>(() => {
  if (ticket.value?.status === 'awaiting_acceptance') {
    return previewSlot.value ? [previewSlot.value.frontend_port, previewSlot.value.backend_port] : []
  }
  return ticket.value?.ports || []
})
const isAwaitingAcceptance = computed(() => ticket.value?.status === 'awaiting_acceptance')
const previewPortListening = computed(() => portBusy.value?.preview === true)
const backendPortListening = computed(() => portBusy.value?.backend === true)
// 验收预览开放条件：待验收 + 有效预览地址 + 预览端口（及配置的后端端口）实测监听。
const previewReady = computed(() =>
  isAwaitingAcceptance.value &&
  previewURLValid.value &&
  ticketPorts.value.length >= 1 &&
  previewPortListening.value &&
  (ticketPorts.value.length < 2 || backendPortListening.value),
)
const awaitPortsNote = computed(() => {
  const ports = ticketPorts.value
  if (!ports.length) return '尚未分配预览端口'
  if (!portBusy.value) return `端口 ${ports.join('/')} 正在探测监听状态`
  const parts: string[] = []
  if (ports[0]) parts.push(`预览端口 ${ports[0]}${portBusy.value.preview ? '已监听' : '未监听'}`)
  if (ports[1]) parts.push(`后端端口 ${ports[1]}${portBusy.value.backend ? '已监听' : '未监听'}`)
  return parts.join('，')
})
const devPortsNote = computed(() => {
  const ports = ticketPorts.value
  if (!ports.length) return ''
  const listening = !!portBusy.value && (portBusy.value.preview || portBusy.value.backend)
  return `端口 ${ports.join(' / ')} · ${listening ? '端口监听中（开发中）' : '尚未探测到监听'}`
})
const previewPending = computed<{ tone: 'warn' | 'neutral'; title: string; detail: string }>(() => {
  const t = ticket.value
  if (!t) return { tone: 'neutral', title: '当前状态不开放验收预览', detail: '' }
  switch (t.status) {
    case 'awaiting_acceptance':
      if (!previewSlot.value) {
        return {
          tone: 'neutral',
          title: '开发已完成，执行槽位已释放；点击下方「启动按需预览容器」开启验收预览',
          detail: '将按需分配预览槽位（8060/8061 或 8070/8071），不再占用开发端口。',
        }
      }
      if (!previewURLValid.value) {
        return {
          tone: 'warn',
          title: '预览容器已租用，正在等待预览地址就绪',
          detail: '请稍候，或检查预览槽位状态。',
        }
      }
      return {
        tone: 'warn',
        title: `Worker 已完成，但预览服务尚未监听（端口 ${ticketPorts.value.join('/') || '—'}），请稍候或检查`,
        detail: awaitPortsNote.value,
      }
    case 'running':
      return {
        tone: 'neutral',
        title: 'Worker 正在开发中，验收预览将在开发完成且服务启动后开放',
        detail: devPortsNote.value,
      }
    case 'queued':
      return {
        tone: 'neutral',
        title: '工单已入队，等待分配槽位并启动 Worker；验收预览将在开发完成且服务监听后开放',
        detail: '',
      }
    case 'needs_input':
      return {
        tone: 'neutral',
        title: 'Worker 正在等待人工补充信息，验收预览将在开发完成并进入待验收后开放',
        detail: devPortsNote.value,
      }
    case 'pending_triage':
    case 'needs_clarification':
    case 'plan_review':
      return {
        tone: 'neutral',
        title: '尚未进入开发阶段，验收预览将在 Worker 完成开发且服务监听后开放',
        detail: '',
      }
    case 'failed':
      return { tone: 'neutral', title: '开发未完成或失败，验收预览未开放', detail: '' }
    case 'cancelled':
      return { tone: 'neutral', title: '工单已取消，验收预览不可用', detail: '' }
    case 'merging':
      return { tone: 'neutral', title: '已验收，正在合并推送与清理资源，预览入口已关闭', detail: '' }
    case 'merged':
      return { tone: 'neutral', title: '已验收上线，预览已关闭', detail: '' }
    default:
      return { tone: 'neutral', title: '当前状态不开放验收预览', detail: '' }
  }
})
const showAcceptanceCard = computed(() => {
  const t = ticket.value
  if (!t) return false
  if (t.preview_url || t.worktree) return true
  return ['queued', 'running', 'needs_input', 'awaiting_acceptance', 'merging', 'merged', 'failed', 'cancelled'].includes(t.status)
})
const sidePreviewNote = computed(() => {
  const st = ticket.value?.status || ''
  if (st === 'awaiting_acceptance') return previewSlot.value ? '按需预览启动中，暂未开放' : '开发已完成，点击「启动预览」开启按需预览'
  if (st === 'running') return '开发中，暂未开放预览'
  if (st === 'needs_input') return '等待人工补充，暂未开放预览'
  if (st === 'queued' || st === 'pending_triage' || st === 'needs_clarification' || st === 'plan_review') return '尚未进入待验收，暂未开放预览'
  if (st === 'merging') return '合并中，预览已关闭'
  if (st === 'merged') return '已验收，预览已关闭'
  if (st === 'failed') return '开发失败，预览未开放'
  if (st === 'cancelled') return '工单已取消，预览不可用'
  return '当前状态不可预览'
})
const mergeRepoStates = computed(() => ticket.value?.merge_state?.repos || {})
const cleanupLabel = computed(() => {
  const st = ticket.value?.cleanup_status
  if (!st) return ''
  return st === 'cleaned' ? '已清理' : st === 'failed' ? '清理失败' : st === 'cleaning' ? '清理中' : st === 'pending' ? '待清理' : st
})

const deleteBlockedReason = computed(() => {
  const t = ticket.value
  if (!t) return '工单不存在'
  if (!t.zentao_gone) return '仅禅道侧已关闭、已转派或已不再指派给当前账号的工单可删除'
  if (['queued', 'running', 'needs_input', 'awaiting_acceptance', 'merging'].includes(t.status)) {
    return '工单仍处于排队/执行/验收流程中，请先取消并完成资源清理'
  }
  if (t.cleanup_status && t.cleanup_status !== 'cleaned') {
    return '工单资源清理尚未完成，请先在资源页完成清理'
  }
  if (activeWorker.value || activeAnalyst.value || queuedAnalyst.value) {
    return '工单仍有运行或排队中的任务，请先终止或取消'
  }
  const sl: any = slot.value
  if (sl && Number(sl.ticket_id) === t.id && ['leased', 'cleaning'].includes(sl.status)) {
    return '工单仍绑定槽位租约，请先取消并完成资源清理'
  }
  if (!sl && t.slot > 0 && !['merged', 'cancelled'].includes(t.status)) {
    return '工单仍可能绑定槽位资源，请先取消并完成资源清理'
  }
  return ''
})

function deleteTicket() {
  if (deleteBlockedReason.value) {
    message.warning(deleteBlockedReason.value)
    return
  }
  const t = ticket.value
  if (!t) return
  dialog.warning({
    title: '删除工单',
    content: `将从 BugFlow 本地删除工单 #${t.zentao_bug_id}「${t.title}」及其讨论、计划、运行记录、附件与通知；不会修改禅道中的数据，也不会影响已合并的代码或验收材料目录。确定删除吗？`,
    positiveText: '确认删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      actionBusy.value = 'delete'
      try {
        await api(`/tickets/${t.id}`, { method: 'DELETE', body: { confirm: true } })
        message.success('工单已删除')
        router.push('/tickets')
      } catch (e) {
        message.error(e instanceof ApiError ? e.message : '删除失败')
      } finally {
        actionBusy.value = ''
      }
    },
  })
}

function sessionUrl(run: Run) {
  return assetUrl(`/runs/${run.id}/session`)
}

function eventIconColor(type: string) {
  return eventMeta(type).color
}

// ---- lifecycle ----
let offEvent: (() => void) | null = null
let offWatch: (() => void) | null = null
onMounted(async () => {
  await app.fetchMeta()
  await loadDetail()
  offEvent = app.onEvent(handleSSE)
  offWatch = watch(
    () => app.ticketRevision,
    () => scheduleReload(),
  )
})
watch(
  () => route.params.id,
  () => {
    loading.value = true
    detail.value = null
    selectedPlanId.value = null
    gitSeq++
    gitInfo.value = null
    stopPortPolling()
    Object.keys(liveMap).forEach((k) => delete liveMap[Number(k)])
    loadDetail()
  },
)
watch(
  () => ticket.value?.status,
  () => syncPortPolling(),
)

onBeforeUnmount(() => {
  window.clearTimeout(reloadTimer)
  stopPortPolling()
  offEvent?.()
  offWatch?.()
})

function closeTicket() {
  const t = ticket.value
  if (!t) return
  if (!t.zentao_gone) {
    message.warning('只有禅道侧已不再指派给当前账号的工单才允许关闭')
    return
  }
  if (!['pending_triage', 'needs_clarification', 'plan_review', 'merged'].includes(t.status)) {
    message.warning('只有「待启动」或「已完成」列的工单可以关闭')
    return
  }
  dialog.warning({
    title: '关闭工单',
    content: `将关闭工单 #${t.zentao_bug_id}「${t.title}」，关闭后不再显示在工单看板，可在「历史任务」页面恢复。确定关闭吗？`,
    positiveText: '确认关闭',
    negativeText: '取消',
    onPositiveClick: async () => {
      actionBusy.value = 'close'
      try {
        await api(`/tickets/${t.id}/actions/close`, { method: 'POST', body: {} })
        message.success('工单已关闭')
        await loadDetail(true)
        app.fetchOverview()
      } catch (e) {
        message.error(e instanceof ApiError ? e.message : '关闭失败')
      } finally {
        actionBusy.value = ''
      }
    },
  })
}

async function restoreTicket() {
  const t = ticket.value
  if (!t) return
  actionBusy.value = 'restore'
  try {
    await api(`/tickets/${t.id}/actions/restore`, { method: 'POST', body: {} })
    message.success('工单已恢复显示到看板')
    await loadDetail(true)
    app.fetchOverview()
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '恢复失败')
  } finally {
    actionBusy.value = ''
  }
}

async function askAiDiagnose() {
  const t = ticket.value
  if (!t) return
  actionBusy.value = 'ai'
  try {
    const res = await api<any>('/assistant/sessions', {
      method: 'POST',
      body: {
        kind: 'ticket_diag',
        ticket_id: t.id,
        project_id: t.project_id || 0,
        initial_message: `工单 #${t.zentao_bug_id} 出现了异常/失败，请根据平台上下文帮我分析原因；如需要我补充信息，请直接提问。`,
      },
    })
    const sid = res.session?.id
    if (sid) router.push({ path: '/assistant', query: { session: String(sid) } })
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '创建 AI 排查会话失败')
  } finally {
    actionBusy.value = ''
  }
}

async function startTicketPreview() {
  const t = ticket.value
  if (!t || previewBusy.value) return
  previewBusy.value = true
  try {
    await api(`/tickets/${t.id}/preview/start`, { method: 'POST', body: {} })
    message.success('预览容器已启动')
    await loadDetail(true)
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '启动预览失败')
  } finally {
    previewBusy.value = false
  }
}

async function stopTicketPreview() {
  const t = ticket.value
  if (!t || previewBusy.value) return
  previewBusy.value = true
  try {
    await api(`/tickets/${t.id}/preview/stop`, { method: 'POST', body: {} })
    message.success('预览已停止并释放预览槽位')
    await loadDetail(true)
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '停止预览失败')
  } finally {
    previewBusy.value = false
  }
}

function goSource() {
  if (ticket.value?.source_url) window.open(ticket.value.source_url, '_blank', 'noopener')
}
</script>

<template>
  <div class="page-wrap detail-page">
    <div v-if="loading" class="bf-card detail-loading">
      <n-spin size="large" />
      <div>正在加载工单详情…</div>
    </div>

    <div v-else-if="errorMsg && !ticket" class="bf-card">
      <EmptyState emoji="⚠️" title="加载工单失败" :desc="errorMsg">
        <n-button type="primary" @click="loadDetail()">重试</n-button>
        <n-button secondary style="margin-left: 8px" @click="router.push('/tickets')">返回看板</n-button>
      </EmptyState>
    </div>

    <template v-else-if="ticket">
      <!-- Header -->
      <div class="detail-header bf-card">
        <div class="dh-top">
          <button type="button" class="back-btn" @click="router.push('/tickets')">
            <n-icon :component="ArrowBackOutline" :size="18" />
          </button>
          <div class="dh-title-wrap">
            <div class="dh-bug-line">
              <a v-if="ticket.source_url" :href="ticket.source_url" target="_blank" rel="noopener" class="bug-link">
                禅道 #{{ ticket.zentao_bug_id }} <n-icon :component="OpenOutline" :size="13" />
              </a>
              <span v-else class="bug-link">禅道 #{{ ticket.zentao_bug_id }}</span>
              <span class="bf-dot" style="background: var(--bf-border-strong)" />
              <span class="bf-muted">同步于 {{ relativeTime(ticket.last_synced_at) }}</span>
              <span v-if="ticket.status !== 'merged' && ticket.status !== 'cancelled'" class="bf-muted">· 已等待 {{ waitingDuration(ticket) }}</span>
            </div>
            <div class="dh-title-line">
              <h1>{{ ticket.title }}</h1>
              <StatusTag :status="ticket.status" size="lg" />
            </div>
            <div class="dh-tags">
              <span class="bf-chip" :style="{ background: priorityColor(ticket.priority) + '1f', color: priorityColor(ticket.priority) }">优先级 P{{ ticket.priority }}</span>
              <span class="bf-chip soft">{{ severityLabel(ticket.severity) }}</span>
              <span class="bf-chip" :style="{ background: clarityColor(ticket.clarity) + '1c', color: clarityColor(ticket.clarity) }">清晰度：{{ clarityLabel(ticket.clarity) }}</span>
              <span v-if="ticket.assigned_to" class="bf-chip soft">指派：{{ ticket.assigned_to }}</span>
              <span v-if="ticket.opened_by" class="bf-chip soft">创建：{{ ticket.opened_by }} · {{ ticket.opened_date }}</span>
              <span v-if="ticket.deadline" class="bf-chip soft">截止：{{ ticket.deadline }}</span>
              <span v-if="ticket.plan_approved_id" class="bf-chip" style="background: rgba(16,185,129,.14); color: #059669">计划已批准</span>
              <span v-if="ticket.slot" class="bf-chip soft">槽位 {{ ticket.slot }}</span>
            </div>
          </div>
          <div class="dh-actions">
            <a v-if="previewReady" :href="previewURL" target="_blank" rel="noopener" class="preview-btn">
              <n-icon :component="OpenOutline" :size="16" /> 打开预览
            </a>
            <template v-if="ticket.status === 'pending_triage'">
              <n-button type="primary" :loading="actionBusy === 'confirm-clear'" @click="openAction('confirm-clear')">
                <template #icon><n-icon :component="CheckmarkCircleOutline" /></template>确认清晰并批准派单
              </n-button>
              <n-button secondary @click="openAction('needs-clarification')">
                <template #icon><n-icon :component="ChatbubbleEllipsesOutline" /></template>需要澄清
              </n-button>
            </template>
            <template v-else-if="ticket.status === 'needs_clarification'">
              <n-button type="primary" @click="openAction('trigger-analyst')">
                <template #icon><n-icon :component="SparklesOutline" /></template>触发分析师
              </n-button>
              <n-button secondary @click="openAction('confirm-clear')">
                <template #icon><n-icon :component="CheckmarkCircleOutline" /></template>确认清晰并派单
              </n-button>
              <n-button type="error" quaternary @click="cancelTicket">取消</n-button>
            </template>
            <template v-else-if="ticket.status === 'plan_review'">
              <n-button type="primary" :disabled="!selectedPlan || selectedPlan.status !== 'draft'" @click="selectedPlan && openAction('approve-plan', selectedPlan)">
                <template #icon><n-icon :component="CheckmarkCircleOutline" /></template>批准计划并派单
              </n-button>
              <n-button secondary @click="openAction('return-to-discussion')">退回讨论</n-button>
              <n-button type="error" quaternary @click="cancelTicket">取消</n-button>
            </template>
            <template v-else-if="ticket.status === 'queued'">
              <n-button type="error" secondary @click="cancelTicket">取消工单</n-button>
            </template>
            <template v-else-if="ticket.status === 'running'">
              <n-button type="error" secondary :loading="actionBusy === 'terminate'" @click="terminateWorker">
                <template #icon><n-icon :component="StopCircleOutline" /></template>终止 Worker
              </n-button>
              <n-button quaternary @click="cancelTicket">取消工单</n-button>
            </template>
            <template v-else-if="ticket.status === 'needs_input'">
              <n-button type="error" secondary @click="cancelTicket">取消工单</n-button>
            </template>
            <template v-else-if="ticket.status === 'awaiting_acceptance'">
              <n-button
                v-if="!previewReady && !previewSlot"
                type="primary"
                secondary
                :loading="previewBusy"
                @click="startTicketPreview"
              >
                <template #icon><n-icon :component="PlayOutline" /></template>启动预览
              </n-button>
              <n-button
                v-else-if="!previewReady && previewSlot"
                warning
                secondary
                :loading="previewBusy"
                @click="stopTicketPreview"
              >
                <template #icon><n-icon :component="StopCircleOutline" /></template>停止预览
              </n-button>
              <n-button type="primary" class="accept-btn" :loading="actionBusy === 'accept'" @click="acceptTicket">
                <template #icon><n-icon :component="RocketOutline" /></template>验收通过并合并
              </n-button>
              <n-button warning secondary @click="openAction('reject')">退回修改</n-button>
              <n-button type="error" quaternary @click="cancelTicket">取消</n-button>
            </template>
            <template v-else-if="ticket.status === 'failed'">
              <template v-if="ticket.last_failure_stage === 'merge' && isMergeConflictFailure()">
                <n-button type="primary" :loading="actionBusy === 'retry'" @click="retryTicket('worker')">
                  <template #icon><n-icon :component="RefreshOutline" /></template>
                  让 Worker 解决冲突并重试
                </n-button>
                <n-button secondary :loading="actionBusy === 'retry'" @click="retryTicket('merge')">
                  已手工解决，重试合并推送
                </n-button>
              </template>
              <n-button v-else type="primary" :loading="actionBusy === 'retry'" @click="retryTicket(ticket.last_failure_stage === 'merge' ? 'merge' : 'worker')">
                <template #icon><n-icon :component="RefreshOutline" /></template>
                {{ ticket.last_failure_stage === 'merge' ? '重试合并推送' : '重试 Worker' }}
              </n-button>
              <n-button type="error" secondary @click="cancelTicket">取消并清理</n-button>
            </template>
            <template v-else-if="ticket.status === 'merging'">
              <n-button type="primary" loading disabled>正在合并推送…</n-button>
            </template>
            <template v-else-if="ticket.status === 'merged'">
              <span class="merged-badge"><n-icon :component="CheckmarkCircleOutline" /> 已验收上线</span>
            </template>
            <template v-else-if="ticket.status === 'cancelled'">
              <span class="cancelled-badge">已取消</span>
            </template>
            <n-button v-if="!!ticket.closed_at" type="primary" secondary :loading="actionBusy === 'restore'" @click="restoreTicket">恢复显示</n-button>
            <n-button
              v-else-if="ticket.zentao_gone && ['pending_triage', 'needs_clarification', 'plan_review', 'merged'].includes(ticket.status)"
              secondary
              :loading="actionBusy === 'close'"
              @click="closeTicket"
            >关闭工单</n-button>
            <n-button
              v-if="ticket.status === 'failed' || ticket.cleanup_status === 'failed' || !!ticket.last_error"
              type="primary"
              secondary
              :loading="actionBusy === 'ai'"
              @click="askAiDiagnose"
            >
              <template #icon><n-icon :component="SparklesOutline" /></template>问 AI 排查
            </n-button>
            <n-button
              v-if="ticket.zentao_gone"
              type="error"
              secondary
              :loading="actionBusy === 'delete'"
              :title="deleteBlockedReason || '删除本地工单记录'"
              @click="deleteTicket"
            >
              <template #icon><n-icon :component="TrashOutline" /></template>删除工单
            </n-button>
          </div>
        </div>

        <n-alert v-if="ticket.closed_at" type="info" :show-icon="true" class="dh-alert">
          <strong>工单已关闭：</strong>{{ ticket.closed_by }} · {{ formatTime(ticket.closed_at) }}{{ ticket.closed_note ? ' · ' + ticket.closed_note : '' }}。已从看板隐藏，可在「历史任务」页面或点击右上角恢复。
        </n-alert>
        <n-alert v-if="ticket.zentao_gone" type="warning" :show-icon="true" class="dh-alert">
          <strong>禅道侧标记：</strong>
          {{ ticket.zentao_flag === 'closed' ? '该 Bug 在禅道已关闭' : ticket.zentao_flag === 'reassigned' ? '该 Bug 已转派给他人' : '该 Bug 已不再指派给当前账号' }}；BugFlow 不会自动删除工单，如确认无需继续处理，可点击右上角「删除工单」移除本地记录（不会修改禅道，且需无运行中任务与槽位资源）。
        </n-alert>
        <n-alert v-if="ticket.status === 'failed' && ticket.last_error" type="error" :show-icon="true" class="dh-alert">
          <strong>失败原因（阶段：{{ ticket.last_failure_stage || 'unknown' }}）：</strong>{{ ticket.last_error }}
          <span v-if="ticket.last_failure_stage === 'merge'" class="bf-muted">
            · 合并前会自动同步远端基线；已成功推送的仓库重试时跳过，已合并未推送的仓库只重试推送；内容冲突可让 Worker 在隔离 worktree 中 rebase 解决。
          </span>
        </n-alert>
        <n-alert v-if="ticket.cleanup_status === 'failed'" type="error" :show-icon="true" class="dh-alert">
          <strong>资源清理失败：</strong>{{ ticket.cleanup_error || '请前往资源管理页重试清理' }}
          <n-button text type="primary" style="margin-left: 8px" @click="router.push('/resources')">前往资源页重试清理 →</n-button>
        </n-alert>
        <n-alert v-if="ticket.cleanup_status === 'cleaned' && ticket.cleanup_at" type="success" :show-icon="true" class="dh-alert">
          资源已清理完成（{{ formatTime(ticket.cleanup_at) }}）：端口已释放，worktree 与分支已按约定清理，验收材料保留在 .workflow/changes/{{ ticket.slug }}。
        </n-alert>
      </div>

      <div class="detail-grid">
        <!-- LEFT COLUMN -->
        <div class="detail-main">
          <!-- Description -->
          <section class="bf-card">
            <div class="bf-card-header">
              <div class="bf-card-title"><n-icon class="icon" :component="DocumentTextOutline" /> Bug 描述</div>
              <div class="desc-head-actions">
                <a v-if="ticket.source_url" :href="ticket.source_url" target="_blank" rel="noopener" class="ext-link">
                  <n-icon :component="LinkOutline" :size="14" /> 禅道原始页面
                </a>
              </div>
            </div>
            <MarkdownView v-if="ticket.description_md" :source="ticket.description_md" />
            <EmptyState v-else emoji="📝" title="暂无 Bug 描述" desc="同步时未能从禅道详情页提取描述，请打开禅道原始页面查看，或让分析师只读核对源码。" />
            <details v-if="ticket.raw_snapshot" class="raw-snapshot">
              <summary>查看原始文本快照（禅道详情提取）</summary>
              <pre>{{ ticket.raw_snapshot }}</pre>
            </details>
          </section>

          <!-- Discussion -->
          <section class="bf-card">
            <div class="bf-card-header">
              <div class="bf-card-title">
                <n-icon class="icon" :component="ChatbubbleEllipsesOutline" /> 讨论线程
                <span class="count-pill">{{ messages.length }}</span>
              </div>
              <div class="thread-actions">
                <n-button v-if="ticket.status === 'needs_clarification' || ticket.status === 'plan_review'" size="small" secondary @click="openAction('trigger-analyst')">
                  <template #icon><n-icon :component="SparklesOutline" /></template>触发分析师
                </n-button>
              </div>
            </div>

            <div v-if="messages.length === 0 && !activeAnalyst && !queuedAnalyst" class="thread-empty">暂无讨论消息。{{ ticket.status === 'needs_clarification' ? '可以触发分析师首轮，或先写一条说明。' : '' }}</div>
            <div v-else class="thread">
              <div v-for="m in messages" :key="m.id" class="msg" :class="m.role">
                <div class="msg-avatar" :class="m.role">{{ roleLabel(m.role).slice(0, 1) }}</div>
                <div class="msg-body">
                  <div class="msg-head">
                    <span class="msg-role">{{ roleLabel(m.role) }}</span>
                    <span v-if="m.kind === 'note'" class="bf-chip soft">备注</span>
                    <span v-if="m.kind === 'feedback'" class="bf-chip" style="background: rgba(249,115,22,.14); color: #ea580c">退回意见</span>
                    <span v-if="m.kind === 'result'" class="bf-chip" style="background: rgba(16,185,129,.14); color: #059669">Worker 报告</span>
                    <span v-if="m.run_id" class="bf-muted mono">run #{{ m.run_id }}</span>
                    <span class="msg-time" :title="formatTime(m.created_at)">{{ relativeTime(m.created_at) }}</span>
                    <n-button
                      v-if="m.role === 'analyst' && (ticket.status === 'needs_clarification' || ticket.status === 'plan_review')"
                      size="tiny"
                      quaternary
                      type="primary"
                      class="save-plan-btn"
                      @click="openNewDraft(m.content, '保存分析师回复为计划草稿')"
                    >
                      <template #icon><n-icon :component="SaveOutline" /></template>保存为计划草稿
                    </n-button>
                  </div>
                  <div class="msg-content">
                    <MarkdownView v-if="m.content && m.content.trim()" :source="m.content" />
                    <div v-if="m.attachments && m.attachments.length" class="msg-attachments">
                      <a v-for="a in m.attachments" :key="a.id" :href="a.url" target="_blank" rel="noopener" class="msg-attachment" :title="a.filename">
                        <img :src="a.url" :alt="a.filename" loading="lazy" />
                      </a>
                    </div>
                  </div>
                </div>
              </div>
            </div>

            <div v-if="activeAnalyst" class="active-analyst-panel">
              <LiveRunPanel :run="activeAnalyst" :live="liveFor(activeAnalyst)" compact />
            </div>
            <div v-else-if="queuedAnalyst" class="queued-banner">
              <n-spin :size="14" /> 分析师任务已入队（#{{ queuedAnalyst.id }}），等待并发额度…
            </div>

            <div v-if="ticket.status === 'needs_input'" class="needs-input-box">
              <div class="ni-title"><n-icon :component="WarningOutline" /> Worker 正在等待人工补充信息</div>
              <ul v-if="openQuestions.length" class="ni-questions">
                <li v-for="(q, i) in openQuestions" :key="i">{{ q }}</li>
              </ul>
              <div class="bf-muted">在下方回复后将自动在<strong>同一会话、同一 Worktree 与租约</strong>上继续 Worker 执行。</div>
            </div>

            <div class="composer">
              <template v-if="ticket.status === 'merged' || ticket.status === 'cancelled'">
                <div class="composer-closed">工单已处于终态（{{ statusLabel(ticket.status) }}），讨论线程已关闭。</div>
              </template>
              <template v-else>
                <ImagePasteInput
                  v-model="newMessage"
                  v-model:attachments="messageAttachments"
                  v-model:uploading="messageUploading"
                  :ticket-id="ticketId"
                  :placeholder="composerPlaceholder"
                  :disabled="sending"
                  :min-rows="2"
                  :max-rows="8"
                  @submit="sendMessage"
                />
                <div class="composer-foot">
                  <div class="composer-hint">
                    <template v-if="ticket.status === 'needs_clarification'">
                      <n-checkbox v-model:checked="triggerAnalystReply">同时让分析师回复</n-checkbox>
                    </template>
                    <template v-else-if="ticket.status === 'needs_input'">
                      <span class="resume-hint"><n-icon :component="FlashOutline" :size="13" /> 回复后将自动继续 Worker</span>
                    </template>
                    <template v-else>
                      <span class="bf-muted">支持粘贴图片 · Ctrl / ⌘ + Enter 发送</span>
                    </template>
                  </div>
                  <n-button
                    type="primary"
                    :loading="sending"
                    :disabled="(!newMessage.trim() && !messageAttachments.length) || sending || messageUploading"
                    @click="sendMessage"
                  >
                    <template #icon><n-icon :component="SendOutline" /></template>发送
                  </n-button>
                </div>
              </template>
            </div>
          </section>

          <!-- Plans -->
          <section class="bf-card">
            <div class="bf-card-header">
              <div class="bf-card-title">
                <n-icon class="icon" :component="LayersOutline" /> 计划版本
                <span class="count-pill">{{ plans.length }}</span>
              </div>
              <div class="plan-head-actions">
                <n-button
                  v-if="['needs_clarification', 'plan_review'].includes(ticket.status)"
                  size="small"
                  secondary
                  @click="openNewDraft()"
                >
                  <template #icon><n-icon :component="CreateOutline" /></template>新建草稿
                </n-button>
                <n-button
                  v-if="['needs_clarification', 'plan_review'].includes(ticket.status)"
                  size="small"
                  secondary
                  @click="openAction('trigger-analyst-update')"
                >
                  <template #icon><n-icon :component="SparklesOutline" /></template>交给分析师更新计划
                </n-button>
              </div>
            </div>

            <EmptyState
              v-if="plans.length === 0"
              emoji="📋"
              title="还没有计划草稿"
              :desc="ticket.status === 'pending_triage' ? '先标记「需要澄清」后，与分析师讨论并保存计划草稿。' : ticket.status === 'needs_clarification' ? '可以点击「交给分析师更新计划」，或在讨论后手动新建计划草稿。' : '点击上方「新建草稿」编写修复计划。'"
            >
              <n-button v-if="['needs_clarification', 'plan_review'].includes(ticket.status)" type="primary" secondary @click="openNewDraft()">新建计划草稿</n-button>
            </EmptyState>

            <template v-else>
              <div class="plan-layout">
                <div class="plan-side">
                  <button
                    v-for="p in plans"
                    :key="p.id"
                    type="button"
                    class="plan-tab"
                    :class="{ active: p.id === selectedPlanId }"
                    @click="selectedPlanId = p.id; planEditing = false"
                  >
                    <span class="pv">v{{ p.version }}</span>
                    <span class="bf-chip" :style="{ background: planStatusMeta(p.status).color + '1c', color: planStatusMeta(p.status).color }">{{ planStatusMeta(p.status).label }}</span>
                    <span class="ptime">{{ formatShortTime(p.updated_at || p.created_at) }}</span>
                  </button>
                </div>
                <div v-if="selectedPlan" class="plan-view">
                  <div class="plan-meta-row">
                    <span class="bf-muted">v{{ selectedPlan.version }} · 创建人 {{ selectedPlan.created_by }} · 更新于 {{ formatTime(selectedPlan.updated_at) }}</span>
                    <span v-if="selectedPlan.status === 'approved'" class="approved-stamp">
                      <n-icon :component="ShieldCheckmarkOutline" :size="14" />
                      已批准 · {{ selectedPlan.approved_by }} · {{ formatTime(selectedPlan.approved_at) }}
                    </span>
                    <span v-if="selectedPlan.status === 'superseded'" class="bf-chip soft">已被新版本取代</span>
                  </div>

                  <template v-if="planEditing">
                    <n-input v-model:value="planEditText" type="textarea" :autosize="{ minRows: 10, maxRows: 24 }" />
                    <div class="plan-edit-actions">
                      <n-button @click="planEditing = false">取消</n-button>
                      <n-button type="primary" :loading="planSaving" @click="savePlanEdit">
                        <template #icon><n-icon :component="SaveOutline" /></template>保存草稿修改
                      </n-button>
                    </div>
                  </template>
                  <template v-else>
                    <div class="plan-content">
                      <MarkdownView :source="selectedPlan.content_md" />
                    </div>
                    <div class="plan-actions">
                      <n-button v-if="selectedPlan.status === 'draft' && ['needs_clarification', 'plan_review'].includes(ticket.status)" size="small" secondary @click="startPlanEdit">
                        <template #icon><n-icon :component="CreateOutline" /></template>编辑草稿
                      </n-button>
                      <n-button
                        v-if="selectedPlan.status === 'draft' && ticket.status === 'plan_review'"
                        size="small"
                        type="primary"
                        @click="openAction('approve-plan', selectedPlan)"
                      >
                        <template #icon><n-icon :component="CheckmarkCircleOutline" /></template>批准计划并派单
                      </n-button>
                      <n-button v-if="ticket.status === 'plan_review'" size="small" secondary @click="openAction('return-to-discussion')">退回继续讨论</n-button>
                      <n-button v-if="['needs_clarification','plan_review'].includes(ticket.status)" size="small" quaternary @click="openAction('trigger-analyst-update')">
                        <template #icon><n-icon :component="SparklesOutline" /></template>交给分析师更新计划
                      </n-button>
                    </div>
                  </template>
                </div>
              </div>
            </template>
          </section>

          <!-- Worker execution -->
          <section class="bf-card">
            <div class="bf-card-header">
              <div class="bf-card-title">
                <n-icon class="icon" :component="TerminalOutline" /> Worker 执行
                <span class="count-pill">{{ runs.length }}</span>
              </div>
              <div class="exec-head-meta">
                <span v-if="ticket.worker_session_id" class="bf-muted mono">worker session {{ ticket.worker_session_id }}</span>
              </div>
            </div>

            <div v-if="runs.length === 0" class="thread-empty">尚未运行过分析师或 Worker。</div>
            <div v-else class="runs-list">
              <template v-for="r in runs" :key="r.id">
                <RunCard :run="r" :live="liveFor(r)" :default-open="r.id === runs[0]?.id" @logs="openRunLogs" />
              </template>
            </div>

            <div v-if="ticket.status === 'queued'" class="queued-tip">
              <n-icon :component="TimeOutline" /> 工单已批准，正在按 FIFO 等待空闲槽位与 Worker；分配后会自动创建隔离 Worktree 并开始执行。
            </div>
            <div v-if="ticket.status === 'merging'" class="queued-tip merging">
              <n-spin :size="14" /> 正在校验提交信息并按子仓库依次合并/推送，请稍候…
            </div>
          </section>

          <!-- Acceptance -->
          <section v-if="showAcceptanceCard" class="bf-card acceptance-card">
            <div class="bf-card-header">
              <div class="bf-card-title"><n-icon class="icon" :component="RocketOutline" /> 验收区</div>
              <div class="accept-head-tags">
                <span v-if="ticket.cleanup_status" class="bf-chip" :style="{ background: ticket.cleanup_status === 'failed' ? 'rgba(239,68,68,.13)' : ticket.cleanup_status === 'cleaned' ? 'rgba(16,185,129,.14)' : 'rgba(245,158,11,.14)', color: ticket.cleanup_status === 'failed' ? '#dc2626' : ticket.cleanup_status === 'cleaned' ? '#059669' : '#d97706' }">清理：{{ cleanupLabel }}</span>
                <span v-if="ticket.merged_at" class="bf-chip" style="background: rgba(34,197,94,.15); color: #16a34a">上线于 {{ formatTime(ticket.merged_at) }}</span>
              </div>
            </div>

            <div v-if="previewReady" class="preview-banner">
              <div class="pb-left">
                <div class="pb-label">验收预览地址（局域网 IP · 预览槽位 P{{ previewSlot?.id || '?' }}）</div>
                <a :href="previewURL" target="_blank" rel="noopener" class="pb-url">{{ previewURL }}</a>
                <div class="pb-ports">
                  <span v-if="ticket.ports && ticket.ports.length >= 1 && portBusy?.preview" class="bf-chip soft">预览端口 {{ ticket.ports[0] }} <span class="bf-dot" style="background: #10b981" /> 监听中</span>
                  <span v-if="ticket.ports && ticket.ports.length >= 2 && portBusy?.backend" class="bf-chip soft">后端端口 {{ ticket.ports[1] }} <span class="bf-dot" style="background: #10b981" /> 监听中</span>
                </div>
              </div>
              <div class="pb-actions">
                <a :href="previewURL" target="_blank" rel="noopener" class="preview-btn big">
                  <n-icon :component="OpenOutline" :size="17" /> 打开预览验收
                </a>
                <n-button secondary :loading="previewBusy" @click="stopTicketPreview">停止预览</n-button>
              </div>
            </div>
            <div v-else-if="previewPending" class="preview-pending" :class="previewPending.tone">
              <div class="preview-pending-title">
                <n-icon :component="previewPending.tone === 'warn' ? WarningOutline : TimeOutline" :size="15" />
                {{ previewPending.title }}
              </div>
              <div v-if="previewPending.detail" class="preview-pending-detail">{{ previewPending.detail }}</div>
              <div v-if="isAwaitingAcceptance" class="preview-slot-actions">
                <n-button v-if="previewSlot" type="warning" secondary :loading="previewBusy" @click="stopTicketPreview">停止预览（P{{ previewSlot.id }}）</n-button>
                <n-button v-else type="primary" :loading="previewBusy" @click="startTicketPreview">
                  <template #icon><n-icon :component="PlayOutline" /></template>启动按需预览容器
                </n-button>
                <span class="bf-muted">最多同时 2 个预览；启动后自动映射到预览槽位 8060/8061 或 8070/8071。</span>
              </div>
            </div>

            <div class="accept-info-grid">
              <div class="bf-kv"><span class="k">slug</span><span class="v mono">{{ ticket.slug || '—' }}</span></div>
              <div class="bf-kv"><span class="k">分支</span><span class="v mono">{{ ticket.branch || '—' }}</span></div>
              <div class="bf-kv"><span class="k">worktree</span><span class="v mono">{{ ticket.worktree || '—' }}</span></div>
              <div class="bf-kv"><span class="k">专属数据库</span><span class="v mono">{{ ticket.db_name || '—' }}</span></div>
              <div class="bf-kv"><span class="k">槽位 / 端口</span><span class="v">{{ ticket.slot || '—' }} / {{ (ticket.ports || []).join(', ') || '—' }}</span></div>
              <div class="bf-kv"><span class="k">验收材料目录</span><span class="v mono">.workflow/changes/{{ ticket.slug || '<slug>' }}/</span></div>
            </div>

            <div v-if="ticket.status === 'awaiting_acceptance'" class="accept-action-bar">
              <n-button type="primary" size="large" class="accept-btn" :loading="actionBusy === 'accept'" @click="acceptTicket">
                <template #icon><n-icon :component="CheckmarkCircleOutline" /></template>验收通过并合并推送
              </n-button>
              <n-button warning size="large" secondary @click="openAction('reject')">
                <template #icon><n-icon :component="CloseCircleOutline" /></template>退回修改
              </n-button>
              <span class="bf-muted">验收通过后：校验提交信息模板 → 子仓库合并/推送 → 自动清理资源（保留验收材料）</span>
            </div>

            <!-- Git info / commits -->
            <div class="accept-sub">
              <div class="sub-head">
                <div class="sub-title"><n-icon :component="GitBranchOutline" /> 提交与变更</div>
                <n-button size="tiny" quaternary :loading="gitLoading" @click="loadGit()">
                  <template #icon><n-icon :component="RefreshOutline" /></template>刷新
                </n-button>
              </div>
              <n-alert v-if="gitError" type="error">{{ gitError }}</n-alert>
              <div v-else-if="gitLoading && !gitInfo" class="sub-loading"><n-spin size="small" /> 检查 worktree 分支…</div>
              <div v-else-if="gitInfo?.error" class="sub-warn">{{ gitInfo.error }}</div>
              <div v-if="gitInfo?.repos?.length" class="repo-list">
                <div v-for="repo in gitInfo.repos" :key="repo.repo" class="repo-box">
                  <div class="repo-head">
                    <span class="repo-name mono">{{ repo.repo }}</span>
                    <span class="bf-chip soft">{{ repo.current_branch || '—' }}</span>
                    <span v-if="repo.ahead > 0" class="bf-chip" style="background: rgba(16,185,129,.14); color: #059669">{{ repo.ahead }} 个提交领先</span>
                    <span v-else class="bf-chip soft">无新提交</span>
                    <span v-if="repo.dirty" class="bf-chip" style="background: rgba(239,68,68,.13); color: #dc2626">未提交改动 {{ repo.dirty_files }} 个</span>
                    <span v-if="repo.error" class="bf-chip" style="background: rgba(239,68,68,.13); color: #dc2626">{{ repo.error }}</span>
                  </div>
                  <div v-if="repo.commits && repo.commits.length" class="commit-list">
                    <div v-for="c in repo.commits" :key="c.sha" class="commit-row">
                      <span class="bf-mono-chip">{{ shortSha(c.sha) }}</span>
                      <span class="c-subject">{{ c.subject }}</span>
                      <span class="bf-muted">{{ c.author }} · {{ formatShortTime(c.date) }}</span>
                    </div>
                  </div>
                  <details v-if="repo.diff_stat" class="diff-stat">
                    <summary>变更摘要</summary>
                    <pre>{{ repo.diff_stat }}</pre>
                  </details>
                </div>
              </div>
              <div v-else-if="gitInfo && !gitInfo?.error" class="bf-muted">worktree 中未找到已配置的仓库目录。</div>

              <div v-if="Object.keys(mergeRepoStates).length" class="merge-states">
                <div class="sub-title" style="margin-top: 10px"><n-icon :component="LayersOutline" /> 合并推送记录</div>
                <div v-for="(st, repo) in mergeRepoStates" :key="repo" class="merge-row">
                  <span class="mono repo-name">{{ repo }}</span>
                  <span class="bf-chip" :style="{ background: st.merged ? 'rgba(16,185,129,.14)' : 'rgba(148,163,184,.14)', color: st.merged ? '#059669' : '#64748b' }">{{ st.merged ? '已合并' : '未合并' }}</span>
                  <span class="bf-chip" :style="{ background: st.pushed ? 'rgba(34,197,94,.15)' : st.error ? 'rgba(239,68,68,.13)' : 'rgba(148,163,184,.14)', color: st.pushed ? '#16a34a' : st.error ? '#dc2626' : '#64748b' }">{{ st.pushed ? '已推送' : st.skipped ? '已跳过' : '未推送' }}</span>
                  <span class="bf-muted mono">{{ shortSha(st.before_sha) }} → {{ shortSha(st.after_sha) }}</span>
                  <span v-if="st.error" class="merge-err">{{ st.error }}</span>
                </div>
              </div>
            </div>

            <!-- Test evidence -->
            <div v-if="latestResult || latestWorkerRun?.result_parse_error" class="accept-sub">
              <div class="sub-head"><div class="sub-title"><n-icon :component="ShieldCheckmarkOutline" /> Worker 验收证据</div></div>
              <template v-if="latestResult">
                <div class="evidence-summary">
                  <span class="bf-chip" :style="{ background: latestResult.status === 'ready_for_acceptance' ? 'rgba(16,185,129,.14)' : latestResult.status === 'needs_input' ? 'rgba(249,115,22,.14)' : 'rgba(239,68,68,.13)', color: latestResult.status === 'ready_for_acceptance' ? '#059669' : latestResult.status === 'needs_input' ? '#ea580c' : '#dc2626' }">{{ latestResult.status === 'ready_for_acceptance' ? '可验收' : latestResult.status === 'needs_input' ? '需要补充' : '报告失败' }}</span>
                  <span class="ev-summary">{{ latestResult.summary }}</span>
                </div>
                <div v-if="latestResult.tests && latestResult.tests.length" class="evidence-block">
                  <div class="detail-label">测试证据</div>
                  <ul><li v-for="(t, i) in latestResult.tests" :key="i">{{ t }}</li></ul>
                </div>
                <div v-if="latestResult.questions && latestResult.questions.length" class="evidence-block question">
                  <div class="detail-label">需要人工确认的问题</div>
                  <ul><li v-for="(q, i) in latestResult.questions" :key="i">{{ q }}</li></ul>
                </div>
              </template>
              <n-alert v-if="latestWorkerRun?.result_parse_error" type="warning" style="margin-top: 8px">
                Worker 最终结果块解析失败，已按流程进入待验收，请人工阅读原始报告后判断：
                <strong>{{ latestWorkerRun.result_parse_error }}</strong>
                <details class="raw-report"><summary>查看最终回复原文</summary><pre>{{ latestWorkerRun.final_text || latestWorkerRun.result_raw }}</pre></details>
              </n-alert>
              <div v-if="latestWorkerRun?.verification" class="ev-ver">
                <span class="bf-chip" :style="{ background: latestWorkerRun.verification.ok ? 'rgba(16,185,129,.14)' : 'rgba(239,68,68,.13)', color: latestWorkerRun.verification.ok ? '#059669' : '#dc2626' }">{{ latestWorkerRun.verification.ok ? '模型核验通过' : '模型核验失败' }}</span>
                <span class="bf-muted mono">{{ latestWorkerRun.verification.observed_provider }}/{{ latestWorkerRun.verification.observed_model }} · 思考 {{ latestWorkerRun.verification.observed_thinking }} · fallback={{ latestWorkerRun.verification.resolved_model_is_fallback }}</span>
              </div>
            </div>
          </section>
        </div>

        <!-- RIGHT SIDEBAR -->
        <aside class="detail-side">
          <section class="bf-card side-card">
            <div class="bf-card-header">
              <div class="bf-card-title"><n-icon class="icon" :component="ServerOutline" /> 资源租约</div>
            </div>
            <template v-if="slot">
              <div class="slot-mini-head">
                <div class="slot-mini-num" :style="{ background: slotStatusColor(slot.status) + '1e', color: slotStatusColor(slot.status) }">{{ slot.slot }}</div>
                <div>
                  <div class="slot-mini-status" :style="{ color: slotStatusColor(slot.status) }">
                    <span class="bf-dot" :class="{ pulse: slot.status === 'leased' }" :style="{ background: slotStatusColor(slot.status) }" />
                    {{ slotStatusLabel(slot.status) }}
                  </div>
                  <div class="bf-muted">端口 {{ slot.preview_port }} / {{ slot.backend_port }}</div>
                </div>
                <n-button size="tiny" quaternary @click="router.push('/resources')">资源页 →</n-button>
              </div>
              <div class="side-kv">
                <div class="info-row"><span class="k">slug</span><span class="v mono">{{ slot.slug || '—' }}</span></div>
                <div class="info-row"><span class="k">分支</span><span class="v mono">{{ slot.branch || '—' }}</span></div>
                <div class="info-row"><span class="k">数据库</span><span class="v mono">{{ slot.db_name || '—' }}</span></div>
                <div class="info-row"><span class="k">worktree</span><span class="v mono">{{ slot.worktree || '—' }}</span></div>
                <div class="info-row"><span class="k">PID</span><span class="v mono">{{ slot.pid || '—' }}</span></div>
                <div class="info-row"><span class="k">心跳</span><span class="v">{{ slot.heartbeat_at ? relativeTime(slot.heartbeat_at) : '—' }}</span></div>
                <div v-if="slot.external_owner" class="info-row"><span class="k">外部占用</span><span class="v">{{ slot.external_owner }}（项目登记）</span></div>
                <div v-if="slot.error" class="info-row"><span class="k">错误</span><span class="v" style="color: #dc2626">{{ slot.error }}</span></div>
              </div>
              <a v-if="previewReady && slot.preview_url" :href="slot.preview_url" target="_blank" rel="noopener" class="side-preview-link">
                <n-icon :component="OpenOutline" :size="14" /> {{ slot.preview_url }}
              </a>
              <div v-else-if="slot.preview_url" class="side-preview-text">
                <span class="side-preview-note">{{ sidePreviewNote }}</span>
                <span class="mono">{{ slot.preview_url }}</span>
              </div>
            </template>
            <template v-else-if="ticket.slug">
              <div class="side-kv">
                <div class="info-row"><span class="k">slug</span><span class="v mono">{{ ticket.slug }}</span></div>
                <div class="info-row"><span class="k">分支</span><span class="v mono">{{ ticket.branch }}</span></div>
                <div class="info-row"><span class="k">数据库</span><span class="v mono">{{ ticket.db_name }}</span></div>
                <div class="info-row"><span class="k">worktree</span><span class="v mono">{{ ticket.worktree }}</span></div>
                <div class="info-row"><span class="k">槽位</span><span class="v">{{ ticket.slot }}</span></div>
              </div>
            </template>
            <div v-else class="bf-muted">尚未分配槽位与隔离资源（派单后自动创建）。</div>
          </section>

          <section class="bf-card side-card">
            <div class="bf-card-header">
              <div class="bf-card-title"><n-icon class="icon" :component="TimeOutline" /> 活动时间线</div>
              <span class="bf-muted">{{ events.length }} 条</span>
            </div>
            <div v-if="events.length === 0" class="bf-muted">暂无活动记录。</div>
            <div v-else class="timeline">
              <div v-for="ev in [...events].reverse()" :key="ev.id" class="tl-item">
                <div class="tl-rail">
                  <span class="bf-dot" :style="{ background: eventIconColor(ev.type) }" />
                </div>
                <div class="tl-body">
                  <div class="tl-head">
                    <span class="tl-type" :style="{ background: eventIconColor(ev.type) + '1a', color: eventIconColor(ev.type) }">{{ eventMeta(ev.type).label }}</span>
                    <span class="tl-time" :title="formatTime(ev.created_at)">{{ relativeTime(ev.created_at) }}</span>
                  </div>
                  <div class="tl-msg">{{ ev.message }}</div>
                  <div class="tl-meta">{{ ev.actor }} · {{ formatShortTime(ev.created_at) }}</div>
                </div>
              </div>
            </div>
          </section>
        </aside>
      </div>
    </template>

    <!-- Action modal -->
    <n-modal v-model:show="actionModal.show" preset="card" :title="actionModal.title" style="width: min(560px, 94vw)" :bordered="false">
      <div class="modal-desc">{{ actionModal.description }}</div>
      <div v-if="actionModal.showNote" class="field">
        <label>备注{{ actionModal.noteRequired ? '（必填）' : '（可选）' }}</label>
        <ImagePasteInput
          v-model="actionModal.note"
          v-model:attachments="actionModal.attachments"
          v-model:uploading="actionModal.uploading"
          :ticket-id="ticketId"
          :min-rows="2"
          :max-rows="5"
          placeholder="填写备注信息…"
        />
      </div>
      <div v-if="actionModal.showFeedback" class="field">
        <label>退回修改意见（必填，可贴图说明）</label>
        <ImagePasteInput
          v-model="actionModal.feedback"
          v-model:attachments="actionModal.attachments"
          v-model:uploading="actionModal.uploading"
          :ticket-id="ticketId"
          :min-rows="3"
          :max-rows="7"
          placeholder="说明需要修改的内容、验收不通过的原因…（可直接粘贴截图）"
        />
      </div>
      <div v-if="actionModal.showInstruction" class="field">
        <label>给分析师的指示（可选）</label>
        <ImagePasteInput
          v-model="actionModal.instruction"
          v-model:attachments="actionModal.attachments"
          v-model:uploading="actionModal.uploading"
          :ticket-id="ticketId"
          :min-rows="2"
          :max-rows="5"
          placeholder="例如：请核对权限过滤相关实现并更新计划…"
        />
      </div>
      <div v-if="actionModal.showTriggerAnalyst" class="check-line">
        <n-checkbox v-model:checked="actionModal.trigger_analyst">立即触发分析师首轮（只读工具）</n-checkbox>
      </div>
      <div v-if="actionModal.showUpdatePlan" class="check-line">
        <n-checkbox v-model:checked="actionModal.update_plan">让分析师输出并自动保存为新版计划草稿</n-checkbox>
      </div>
      <template #footer>
        <div class="modal-footer">
          <n-button @click="actionModal.show = false">取消</n-button>
          <n-button
            type="primary"
            :loading="actionModal.loading"
            :disabled="actionModal.loading || actionModal.uploading || (actionModal.action === 'reject' && !actionModal.feedback.trim() && !actionModal.attachments.length)"
            @click="submitActionModal"
          >{{ actionModal.confirmText }}</n-button>
        </div>
      </template>
    </n-modal>

    <!-- New plan draft modal -->
    <n-modal v-model:show="draftModal.show" preset="card" :title="draftModal.title" style="width: min(760px, 95vw)" :bordered="false">
      <div class="modal-desc">保存后生成新的计划草稿版本（自动作废旧草稿），并把工单转入「计划待批准」。</div>
      <n-input v-model:value="draftModal.content" type="textarea" :autosize="{ minRows: 12, maxRows: 26 }" placeholder="使用 Markdown 编写修复计划…" class="plan-textarea" />
      <template #footer>
        <div class="modal-footer">
          <n-button @click="draftModal.show = false">取消</n-button>
          <n-button type="primary" :loading="draftModal.saving" @click="submitNewDraft">
            <template #icon><n-icon :component="SaveOutline" /></template>保存为计划草稿
          </n-button>
        </div>
      </template>
    </n-modal>

    <!-- Run logs modal -->
    <n-modal v-model:show="logsModal.show" preset="card" :title="logsModal.title" style="width: min(880px, 96vw)" :bordered="false">
      <div v-if="logsModal.loading" class="center-spin"><n-spin /> 正在读取运行日志…</div>
      <div v-else-if="logsModal.data" class="logs-content">
        <div class="logs-head">
          <span class="bf-chip soft">事件 {{ logsModal.data.event_count }}</span>
          <span class="bf-chip" :style="{ background: logsModal.data.run?.verification_ok ? 'rgba(16,185,129,.14)' : 'rgba(239,68,68,.13)', color: logsModal.data.run?.verification_ok ? '#059669' : '#dc2626' }">{{ logsModal.data.run?.verification_ok ? '模型核验通过' : '模型核验失败/未完成' }}</span>
          <span class="bf-muted">状态 {{ runStatusLabel(logsModal.data.run?.status || '') }}</span>
          <span v-if="logsModal.data.run?.error" class="logs-err">{{ logsModal.data.run.error }}</span>
        </div>
        <div v-if="logsModal.data.verification" class="logs-section">
          <div class="detail-label">模型核验详情</div>
          <pre class="logs-pre">{{ JSON.stringify(logsModal.data.verification, null, 2) }}</pre>
        </div>
        <div v-if="logsModal.data.tool_actions?.length" class="logs-section">
          <div class="detail-label">工具动作（{{ logsModal.data.tool_actions.length }}）</div>
          <div class="log-tools">
            <div v-for="(a, i) in logsModal.data.tool_actions" :key="a.tool_call_id || i" class="log-tool" :class="{ err: a.is_error }">
              <div class="lt-line">
                <span class="mono lt-name">{{ a.tool }}</span>
                <span class="mono lt-args">{{ a.args_summary }}</span>
                <span class="bf-muted">{{ a.status === 'done' ? (a.is_error ? '失败' : '完成') : '运行中' }}</span>
              </div>
              <div v-if="a.result_summary" class="lt-result">{{ a.result_summary }}</div>
            </div>
          </div>
        </div>
        <div v-if="logsModal.data.final_text" class="logs-section">
          <div class="detail-label">最终回复文本</div>
          <pre class="logs-pre">{{ logsModal.data.final_text }}</pre>
        </div>
        <div v-if="logsModal.data.stderr" class="logs-section">
          <div class="detail-label">stderr 日志</div>
          <pre class="logs-pre err">{{ logsModal.data.stderr }}</pre>
        </div>
        <div v-if="logsModal.data.result" class="logs-section">
          <div class="detail-label">结构化结果</div>
          <pre class="logs-pre">{{ JSON.stringify(logsModal.data.result, null, 2) }}</pre>
        </div>
      </div>
      <template #footer>
        <div class="modal-footer">
          <n-button @click="logsModal.show = false">关闭</n-button>
        </div>
      </template>
    </n-modal>
  </div>
</template>

<style scoped>
.detail-page {
  gap: 16px;
}
.detail-loading {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
  padding: 60px;
  color: var(--bf-text-3);
}
.detail-header {
  padding: 18px 20px;
}
.dh-top {
  display: flex;
  gap: 14px;
  align-items: flex-start;
}
.back-btn {
  width: 36px;
  height: 36px;
  border-radius: 11px;
  border: 1px solid var(--bf-border);
  background: var(--bf-surface-2);
  color: var(--bf-text-2);
  cursor: pointer;
  display: grid;
  place-items: center;
  flex-shrink: 0;
  margin-top: 2px;
}
.back-btn:hover {
  border-color: var(--bf-primary);
  color: var(--bf-primary);
}
.dh-title-wrap {
  flex: 1;
  min-width: 0;
}
.dh-bug-line {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 12px;
}
.bug-link {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-family: 'JetBrains Mono', Menlo, monospace;
  font-weight: 700;
  font-size: 12px;
  color: var(--bf-primary);
  background: var(--bf-primary-soft);
  padding: 3px 9px;
  border-radius: 8px;
}
.dh-title-line {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  flex-wrap: wrap;
  margin-top: 6px;
}
.dh-title-line h1 {
  margin: 0;
  font-size: 21px;
  font-weight: 800;
  letter-spacing: -0.02em;
  line-height: 1.38;
  color: var(--bf-text);
  flex: 1;
  min-width: 240px;
}
.dh-tags {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
  margin-top: 10px;
}
.dh-actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  justify-content: flex-end;
  align-items: center;
  max-width: 46%;
}
.preview-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 8px 14px;
  border-radius: 10px;
  font-size: 13px;
  font-weight: 700;
  color: #fff;
  background: linear-gradient(100deg, #0d9488, #14b8a6);
  box-shadow: 0 8px 20px rgba(20, 184, 166, 0.3);
  transition: transform 0.14s ease, box-shadow 0.14s ease;
}
.preview-btn:hover {
  transform: translateY(-1px);
  box-shadow: 0 12px 26px rgba(20, 184, 166, 0.4);
}
.pb-actions,
.preview-slot-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.preview-slot-actions {
  margin-top: 10px;
}
.preview-btn.big {
  padding: 11px 20px;
  font-size: 14px;
  border-radius: 12px;
}
.merged-badge,
.cancelled-badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 13px;
  font-weight: 700;
  padding: 7px 14px;
  border-radius: 999px;
}
.merged-badge {
  background: rgba(34, 197, 94, 0.15);
  color: #16a34a;
}
.cancelled-badge {
  background: rgba(148, 163, 184, 0.16);
  color: #64748b;
}
.dh-alert {
  margin-top: 12px;
  font-size: 12.5px;
}
.detail-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.65fr) minmax(280px, 0.75fr);
  gap: 16px;
  align-items: start;
}
.detail-main {
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-width: 0;
}
.detail-side {
  display: flex;
  flex-direction: column;
  gap: 16px;
  position: sticky;
  top: 84px;
  max-height: calc(100vh - 100px);
  overflow-y: auto;
  padding-bottom: 8px;
}
.count-pill {
  font-size: 11px;
  font-weight: 700;
  color: var(--bf-text-3);
  background: var(--bf-surface-3);
  padding: 2px 8px;
  border-radius: 999px;
}
.ext-link {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  font-weight: 600;
  color: var(--bf-primary);
}
.raw-snapshot {
  margin-top: 14px;
  border-top: 1px dashed var(--bf-border);
  padding-top: 10px;
}
.raw-snapshot summary {
  font-size: 12px;
  color: var(--bf-text-3);
  cursor: pointer;
  font-weight: 600;
}
.raw-snapshot pre {
  margin: 8px 0 0;
  background: var(--bf-surface-2);
  border-radius: 10px;
  padding: 10px 12px;
  font-size: 11.5px;
  line-height: 1.55;
  white-space: pre-wrap;
  max-height: 260px;
  overflow-y: auto;
  color: var(--bf-text-2);
}
.thread {
  display: flex;
  flex-direction: column;
  gap: 13px;
  max-height: 520px;
  overflow-y: auto;
  padding-right: 4px;
  margin-bottom: 12px;
}
.thread-empty {
  color: var(--bf-text-3);
  font-size: 12.5px;
  padding: 18px 14px;
  background: var(--bf-surface-2);
  border-radius: 11px;
  text-align: center;
  margin-bottom: 12px;
}
.msg {
  display: flex;
  gap: 10px;
}
.msg-avatar {
  width: 30px;
  height: 30px;
  border-radius: 10px;
  display: grid;
  place-items: center;
  color: #fff;
  font-size: 12px;
  font-weight: 700;
  flex-shrink: 0;
  margin-top: 2px;
}
.msg-avatar.human {
  background: linear-gradient(135deg, #6366f1, #818cf8);
}
.msg-avatar.analyst {
  background: linear-gradient(135deg, #8b5cf6, #a78bfa);
}
.msg-avatar.worker {
  background: linear-gradient(135deg, #0d9488, #2dd4bf);
}
.msg-avatar.system {
  background: linear-gradient(135deg, #64748b, #94a3b8);
}
.msg-body {
  flex: 1;
  min-width: 0;
  background: var(--bf-surface-2);
  border: 1px solid var(--bf-border);
  border-radius: 4px 13px 13px 13px;
  padding: 9px 12px;
}
.msg.human .msg-body {
  background: color-mix(in srgb, var(--bf-primary) 5%, var(--bf-surface));
}
.msg-head {
  display: flex;
  align-items: center;
  gap: 7px;
  flex-wrap: wrap;
  margin-bottom: 5px;
}
.msg-role {
  font-size: 12px;
  font-weight: 700;
  color: var(--bf-text);
}
.msg-time {
  margin-left: auto;
  font-size: 11px;
  color: var(--bf-text-3);
}
.save-plan-btn {
  font-size: 11px;
}
.msg-content :deep(.md-body) {
  font-size: 13px;
}
.msg-attachments {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 6px;
}
.msg-content > .msg-attachments:first-child {
  margin-top: 0;
}
.msg-attachment {
  display: block;
  width: 128px;
  height: 96px;
  border-radius: 9px;
  overflow: hidden;
  border: 1px solid var(--bf-border);
  background: var(--bf-surface);
}
.msg-attachment img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}
.msg-attachment:hover {
  border-color: var(--bf-primary);
}
.active-analyst-panel {
  margin: 12px 0;
}
.queued-banner {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 9px 12px;
  background: var(--bf-surface-2);
  border-radius: 10px;
  font-size: 12.5px;
  color: var(--bf-text-2);
  margin: 10px 0;
}
.needs-input-box {
  background: rgba(249, 115, 22, 0.08);
  border: 1px solid rgba(249, 115, 22, 0.3);
  border-radius: 12px;
  padding: 11px 13px;
  margin-bottom: 12px;
}
.ni-title {
  display: flex;
  align-items: center;
  gap: 6px;
  font-weight: 700;
  color: #ea580c;
  font-size: 13px;
  margin-bottom: 5px;
}
.ni-questions {
  margin: 4px 0 8px;
  padding-left: 20px;
  font-size: 12.5px;
  color: var(--bf-text);
  line-height: 1.65;
}
.composer {
  border-top: 1px dashed var(--bf-border);
  padding-top: 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.composer-closed {
  font-size: 12.5px;
  color: var(--bf-text-3);
}
.composer-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}
.composer-hint {
  font-size: 12px;
  color: var(--bf-text-3);
}
.resume-hint {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: #ea580c;
  font-weight: 600;
}
.plan-head-actions {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
}
.plan-layout {
  display: grid;
  grid-template-columns: 150px minmax(0, 1fr);
  gap: 14px;
}
.plan-side {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.plan-tab {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px;
  border: 1px solid var(--bf-border);
  background: var(--bf-surface-2);
  border-radius: 10px;
  padding: 7px 9px;
  cursor: pointer;
  text-align: left;
  font-family: inherit;
}
.plan-tab.active {
  border-color: var(--bf-primary);
  background: var(--bf-primary-soft);
}
.pv {
  font-size: 12.5px;
  font-weight: 800;
  color: var(--bf-text);
}
.ptime {
  font-size: 10.5px;
  color: var(--bf-text-3);
  width: 100%;
}
.plan-view {
  min-width: 0;
  border: 1px solid var(--bf-border);
  border-radius: 12px;
  padding: 12px 14px;
  background: var(--bf-surface-2);
}
.plan-meta-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  margin-bottom: 10px;
  font-size: 11.5px;
}
.approved-stamp {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: #059669;
  font-weight: 700;
  background: rgba(16, 185, 129, 0.13);
  padding: 3px 9px;
  border-radius: 999px;
  font-size: 11.5px;
}
.plan-content {
  background: var(--bf-surface);
  border-radius: 10px;
  padding: 12px 14px;
  border: 1px solid var(--bf-border);
}
.plan-actions,
.plan-edit-actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  margin-top: 10px;
}
.runs-list {
  display: flex;
  flex-direction: column;
  gap: 9px;
}
.exec-head-meta {
  font-size: 11px;
}
.queued-tip {
  display: flex;
  align-items: center;
  gap: 7px;
  margin-top: 12px;
  padding: 9px 12px;
  border-radius: 10px;
  background: var(--bf-surface-2);
  font-size: 12.5px;
  color: var(--bf-text-2);
}
.queued-tip.merging {
  color: var(--bf-primary);
  background: var(--bf-primary-soft);
}
.acceptance-card {
  border-color: color-mix(in srgb, #14b8a6 35%, var(--bf-border));
}
.accept-head-tags {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
}
.preview-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  flex-wrap: wrap;
  padding: 15px 16px;
  border-radius: 14px;
  background: linear-gradient(110deg, rgba(20, 184, 166, 0.14), rgba(99, 102, 241, 0.1));
  border: 1px solid rgba(20, 184, 166, 0.28);
  margin-bottom: 14px;
}
.pb-label {
  font-size: 11.5px;
  font-weight: 700;
  color: #0d9488;
  letter-spacing: 0.04em;
  margin-bottom: 4px;
}
.pb-url {
  display: block;
  font-family: 'JetBrains Mono', Menlo, monospace;
  font-size: 15px;
  font-weight: 700;
  color: var(--bf-text);
  word-break: break-all;
}
.pb-url:hover {
  color: #0d9488;
}
.pb-ports {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
  margin-top: 7px;
}
.preview-pending {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 12px 14px;
  border-radius: 12px;
  background: var(--bf-surface-2);
  border: 1px dashed var(--bf-border-strong);
  margin-bottom: 14px;
  color: var(--bf-text-2);
}
.preview-pending.warn {
  background: rgba(245, 158, 11, 0.08);
  border: 1px solid rgba(245, 158, 11, 0.38);
  color: #b45309;
}
.preview-pending-title {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  font-weight: 700;
  line-height: 1.45;
}
.preview-pending-detail {
  font-size: 12px;
  color: var(--bf-text-3);
  line-height: 1.5;
}
.preview-pending.warn .preview-pending-detail {
  color: #92400e;
}
.accept-info-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px 14px;
  margin-bottom: 14px;
}
.accept-action-bar {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  padding: 12px 14px;
  border-radius: 12px;
  background: var(--bf-surface-2);
  border: 1px dashed var(--bf-border-strong);
  margin-bottom: 14px;
}
.accept-btn {
  background: linear-gradient(100deg, #059669, #10b981) !important;
  border: 0 !important;
  box-shadow: 0 8px 20px rgba(16, 185, 129, 0.3);
}
.accept-sub {
  border-top: 1px dashed var(--bf-border);
  padding-top: 12px;
  margin-top: 12px;
}
.sub-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 8px;
}
.sub-title {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  font-weight: 700;
  color: var(--bf-text);
}
.sub-loading {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--bf-text-3);
  font-size: 12.5px;
}
.sub-warn {
  color: #d97706;
  font-size: 12.5px;
}
.repo-list {
  display: flex;
  flex-direction: column;
  gap: 9px;
}
.repo-box {
  border: 1px solid var(--bf-border);
  border-radius: 11px;
  padding: 10px 12px;
  background: var(--bf-surface-2);
}
.repo-head {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.repo-name {
  font-size: 12.5px;
  font-weight: 700;
  color: var(--bf-text);
}
.commit-list {
  margin-top: 8px;
  display: flex;
  flex-direction: column;
  gap: 5px;
}
.commit-row {
  display: flex;
  align-items: center;
  gap: 7px;
  flex-wrap: wrap;
  font-size: 12px;
}
.c-subject {
  font-weight: 600;
  color: var(--bf-text);
  word-break: break-word;
}
.diff-stat {
  margin-top: 7px;
}
.diff-stat summary {
  font-size: 11.5px;
  color: var(--bf-text-3);
  cursor: pointer;
}
.diff-stat pre {
  margin: 6px 0 0;
  background: var(--bf-surface);
  border: 1px solid var(--bf-border);
  border-radius: 8px;
  padding: 8px 10px;
  font-size: 11px;
  overflow-x: auto;
}
.merge-states {
  margin-top: 12px;
}
.merge-row {
  display: flex;
  align-items: center;
  gap: 7px;
  flex-wrap: wrap;
  padding: 7px 9px;
  border-radius: 9px;
  background: var(--bf-surface-2);
  margin-top: 6px;
  font-size: 12px;
}
.merge-err {
  color: #dc2626;
  font-size: 11.5px;
  width: 100%;
  word-break: break-word;
}
.evidence-summary {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 13px;
  margin-bottom: 8px;
}
.ev-summary {
  font-weight: 600;
  color: var(--bf-text);
}
.evidence-block ul {
  margin: 4px 0 0;
  padding-left: 18px;
  font-size: 12.5px;
  color: var(--bf-text-2);
  line-height: 1.6;
}
.evidence-block.question .detail-label {
  color: #ea580c;
}
.ev-ver {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  margin-top: 10px;
}
.raw-report {
  margin-top: 6px;
}
.raw-report summary {
  cursor: pointer;
  font-size: 11.5px;
}
.raw-report pre {
  margin: 6px 0 0;
  background: var(--bf-code-bg);
  color: #dbe4f5;
  border-radius: 8px;
  padding: 10px;
  font-size: 11.5px;
  white-space: pre-wrap;
  max-height: 220px;
  overflow-y: auto;
}
.detail-label {
  font-size: 11px;
  font-weight: 700;
  color: var(--bf-text-3);
  letter-spacing: 0.04em;
  margin-bottom: 4px;
}
.side-card {
  padding: 16px 16px 15px;
}
.slot-mini-head {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 11px;
}
.slot-mini-num {
  width: 38px;
  height: 38px;
  border-radius: 11px;
  display: grid;
  place-items: center;
  font-weight: 800;
  font-size: 17px;
  flex-shrink: 0;
}
.slot-mini-status {
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 12.5px;
  font-weight: 700;
}
.slot-mini-head .n-button {
  margin-left: auto;
}
.side-kv {
  display: flex;
  flex-direction: column;
  gap: 5px;
  background: var(--bf-surface-2);
  border-radius: 10px;
  padding: 9px 11px;
}
.info-row {
  display: flex;
  gap: 8px;
  font-size: 11.5px;
}
.info-row .k {
  width: 62px;
  flex-shrink: 0;
  color: var(--bf-text-3);
  font-weight: 600;
}
.info-row .v {
  min-width: 0;
  color: var(--bf-text-2);
  word-break: break-all;
}
.side-preview-link {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-top: 10px;
  padding: 7px 10px;
  border-radius: 9px;
  background: rgba(20, 184, 166, 0.11);
  color: #0d9488;
  font-size: 11.5px;
  font-weight: 600;
  word-break: break-all;
}
.side-preview-text {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin-top: 10px;
  padding: 7px 10px;
  border-radius: 9px;
  background: var(--bf-surface-2);
  border: 1px dashed var(--bf-border);
  color: var(--bf-text-3);
  font-size: 11px;
  line-height: 1.45;
  word-break: break-all;
}
.side-preview-note {
  font-weight: 600;
  color: var(--bf-text-2);
}
.timeline {
  display: flex;
  flex-direction: column;
  max-height: 520px;
  overflow-y: auto;
  padding-right: 2px;
}
.tl-item {
  display: flex;
  gap: 9px;
}
.tl-rail {
  width: 14px;
  display: flex;
  flex-direction: column;
  align-items: center;
  flex-shrink: 0;
}
.tl-rail .bf-dot {
  margin-top: 7px;
  width: 8px;
  height: 8px;
  flex-shrink: 0;
}
.tl-rail::after {
  content: '';
  flex: 1;
  width: 1px;
  background: var(--bf-border);
  margin: 3px 0;
}
.tl-item:last-child .tl-rail::after {
  display: none;
}
.tl-body {
  padding-bottom: 13px;
  min-width: 0;
  flex: 1;
}
.tl-head {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.tl-type {
  font-size: 10.5px;
  font-weight: 700;
  padding: 2px 7px;
  border-radius: 999px;
}
.tl-time {
  font-size: 10.5px;
  color: var(--bf-text-3);
  margin-left: auto;
}
.tl-msg {
  margin-top: 4px;
  font-size: 12px;
  line-height: 1.55;
  color: var(--bf-text-2);
  word-break: break-word;
}
.tl-meta {
  margin-top: 2px;
  font-size: 10.5px;
  color: var(--bf-text-3);
}
.modal-desc {
  font-size: 13px;
  line-height: 1.65;
  color: var(--bf-text-2);
  margin-bottom: 14px;
}
.field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-bottom: 12px;
}
.field label {
  font-size: 12.5px;
  font-weight: 700;
  color: var(--bf-text-2);
}
.check-line {
  margin-top: 6px;
}
.modal-footer {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
}
.plan-textarea :deep(textarea) {
  font-family: 'JetBrains Mono', Menlo, Consolas, monospace;
  font-size: 12.5px;
  line-height: 1.65;
}
.center-spin {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 28px;
  color: var(--bf-text-3);
}
.logs-content {
  max-height: 70vh;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.logs-head {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 12px;
}
.logs-err {
  color: #dc2626;
  width: 100%;
}
.logs-section {
  min-width: 0;
}
.logs-pre {
  margin: 0;
  background: var(--bf-code-bg);
  color: #dbe4f5;
  border-radius: 10px;
  padding: 10px 12px;
  font-size: 11.5px;
  line-height: 1.55;
  white-space: pre-wrap;
  word-break: break-word;
  max-height: 280px;
  overflow: auto;
}
.logs-pre.err {
  color: #fca5a5;
}
.log-tools {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.log-tool {
  border: 1px solid var(--bf-border);
  border-radius: 9px;
  padding: 7px 9px;
  background: var(--bf-surface-2);
  font-size: 11.5px;
}
.log-tool.err {
  border-color: rgba(239, 68, 68, 0.35);
  background: rgba(239, 68, 68, 0.05);
}
.lt-line {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.lt-name {
  font-weight: 700;
  color: var(--bf-text);
}
.lt-args {
  flex: 1;
  color: var(--bf-text-2);
  word-break: break-all;
}
.lt-result {
  margin-top: 5px;
  padding: 5px 7px;
  background: var(--bf-surface);
  border-radius: 7px;
  font-family: 'JetBrains Mono', Menlo, monospace;
  font-size: 11px;
  color: var(--bf-text-3);
  white-space: pre-wrap;
  max-height: 110px;
  overflow-y: auto;
}
@media (max-width: 1080px) {
  .detail-grid {
    grid-template-columns: 1fr;
  }
  .detail-side {
    position: static;
    max-height: none;
    overflow: visible;
  }
  .dh-actions {
    max-width: 100%;
    justify-content: flex-start;
  }
  .dh-top {
    flex-wrap: wrap;
  }
}
@media (max-width: 720px) {
  .plan-layout {
    grid-template-columns: 1fr;
  }
  .plan-side {
    flex-direction: row;
    overflow-x: auto;
    padding-bottom: 4px;
  }
  .plan-tab {
    flex-shrink: 0;
  }
  .accept-info-grid {
    grid-template-columns: 1fr 1fr;
  }
}
</style>
