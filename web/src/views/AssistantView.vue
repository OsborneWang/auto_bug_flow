<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { NButton, NIcon, NInput, NSpin, NAlert, NTooltip, useDialog, useMessage } from 'naive-ui'
import { AddOutline, RefreshOutline, SendOutline, SparklesOutline, TrashOutline, CheckmarkCircleOutline, ChatbubbleEllipsesOutline } from '@vicons/ionicons5'
import MarkdownView from '@/components/MarkdownView.vue'
import { api, ApiError } from '@/api/client'
import { useAppStore } from '@/stores/app'
import type { AssistantMessage, AssistantSession, Project } from '@/types'
import { formatShortTime } from '@/utils/format'

const app = useAppStore()
const route = useRoute()
const router = useRouter()
const dialog = useDialog()
const message = useMessage()

const loading = ref(true)
const sessions = ref<AssistantSession[]>([])
const activeId = ref<number>(0)
const detail = ref<{ session: AssistantSession; messages: AssistantMessage[] } | null>(null)
const detailLoading = ref(false)
const input = ref('')
const sending = ref(false)
const projects = ref<Project[]>([])
const defaultProject = computed(() => projects.value.find((p) => p.is_default) || projects.value[0] || null)
const threadRef = ref<HTMLElement | null>(null)

const activeSession = computed(() => detail.value?.session || sessions.value.find((s) => s.id === activeId.value) || null)
const draft = computed<any>(() => activeSession.value?.draft_parsed || null)
const draftKeys = computed(() => draft.value ? Object.keys(draft.value) : [])
const running = computed(() => activeSession.value?.status === 'running' || sending.value)

async function loadSessions() {
  const res = await api<any>('/assistant/sessions')
  sessions.value = res.items || []
  if (!activeId.value && sessions.value.length) activeId.value = sessions.value[0].id
}

async function loadProjects() {
  try {
    const res = await api<any>('/projects')
    projects.value = res.projects || []
  } catch {
    projects.value = []
  }
}

async function loadDetail(id = activeId.value) {
  if (!id) {
    detail.value = null
    return
  }
  detailLoading.value = true
  try {
    detail.value = await api<any>(`/assistant/sessions/${id}`)
    await scrollBottom()
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '加载会话失败')
    detail.value = null
  } finally {
    detailLoading.value = false
  }
}

async function scrollBottom() {
  await nextTick()
  if (threadRef.value) threadRef.value.scrollTop = threadRef.value.scrollHeight
}

function selectSession(id: number) {
  activeId.value = id
  router.replace({ path: '/assistant', query: { session: String(id) } })
  loadDetail(id)
}

async function createSession(kind: 'project_setup' | 'general') {
  try {
    const res = await api<any>('/assistant/sessions', {
      method: 'POST',
      body: {
        kind,
        title: kind === 'project_setup' ? '项目接入配置助手' : 'AI 助手',
        project_id: defaultProject.value?.id || 0,
        initial_message: kind === 'project_setup'
          ? '请扫描当前项目目录，分析仓库结构、构建方式与运行产物，帮助我完善平台内的项目适配配置；遇到不确定的地方请直接向我提问。'
          : '你好，请介绍一下你能帮我做什么。',
      },
    })
    const s = res.session
    await loadSessions()
    selectSession(s.id)
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '创建会话失败')
  }
}

async function send() {
  const content = input.value.trim()
  if (!content || !activeId.value || running.value) return
  sending.value = true
  try {
    await api(`/assistant/sessions/${activeId.value}/messages`, { method: 'POST', body: { content } })
    input.value = ''
    await loadDetail()
    await loadSessions()
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '发送失败')
  } finally {
    sending.value = false
  }
}

function removeSession(s: AssistantSession) {
  dialog.warning({
    title: '删除会话',
    content: `删除助手会话「${s.title}」及其聊天记录？`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await api(`/assistant/sessions/${s.id}`, { method: 'DELETE', body: {} })
        if (activeId.value === s.id) activeId.value = 0
        await loadSessions()
        if (activeId.value) await loadDetail()
        else detail.value = null
      } catch (e) {
        message.error(e instanceof ApiError ? e.message : '删除失败')
      }
    },
  })
}

async function applyDraftConfig() {
  const p = defaultProject.value
  if (!p || !draft.value || !activeSession.value) return
  dialog.info({
    title: '应用 AI 建议的项目配置',
    content: `将把 AI 建议的 ${draftKeys.value.length} 项配置合并应用到默认项目「${p.name}」；应用前平台会校验配置，改动会写入项目配置版本历史。确定应用吗？`,
    positiveText: '确认应用',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        const res = await api<any>(`/projects/${p.id}`, {
          method: 'PUT',
          body: { root_path: p.root_path, config: draft.value },
        })
        message.success('项目配置已应用')
        await loadProjects()
        // Refresh draft? keep message; emit reload events via settings.updated
        window.dispatchEvent(new CustomEvent('bugflow:settings-updated'))
      } catch (e) {
        message.error(e instanceof ApiError ? e.message : '应用配置失败')
      }
    },
  })
}

let offEvent: (() => void) | null = null
onMounted(async () => {
  await loadProjects()
  await loadSessions()
  const qid = Number(route.query.session || 0)
  if (qid) activeId.value = qid
  if (activeId.value) await loadDetail()
  loading.value = false
  offEvent = app.onEvent((ev) => {
    if (ev.type === 'assistant.updated') {
      loadSessions()
      if (detail.value && ev.data?.session?.id === detail.value.session.id) loadDetail()
    } else if (ev.type === 'assistant.message' && Number(ev.data?.session_id) === activeId.value) {
      loadDetail()
    }
  })
})
watch(activeId, (id, old) => {
  if (id && id !== old) loadDetail(id)
})
onBeforeUnmount(() => offEvent?.())

function roleLabel(role: string) {
  if (role === 'human') return '我'
  if (role === 'assistant') return 'AI 助手'
  return '系统'
}
</script>

<template>
  <div class="page-wrap assistant-page">
    <div class="page-header">
      <div>
        <h1 class="page-title">AI 助手 <span class="ai-pill">接入配置 · 故障排查</span></h1>
        <p class="page-subtitle">让 AI 只读扫描项目并协助生成项目适配配置；运行异常时可结合上下文诊断并向你提问。</p>
      </div>
      <div class="header-actions">
        <n-button type="primary" secondary @click="createSession('project_setup')">
          <template #icon><n-icon :component="SparklesOutline" /></template>项目接入助手
        </n-button>
        <n-button secondary @click="createSession('general')">
          <template #icon><n-icon :component="AddOutline" /></template>新建对话
        </n-button>
      </div>
    </div>

    <div v-if="loading" class="bf-card center-spin"><n-spin /> 正在加载助手会话…</div>
    <div v-else class="assistant-layout">
      <aside class="bf-card session-list">
        <div class="session-head">
          <span>会话记录</span>
          <n-button quaternary circle size="tiny" @click="loadSessions"><n-icon :component="RefreshOutline" /></n-button>
        </div>
        <div v-if="sessions.length === 0" class="session-empty">暂无会话，点击右上角「项目接入助手」开始。</div>
        <button
          v-for="s in sessions"
          :key="s.id"
          type="button"
          class="session-item"
          :class="{ active: s.id === activeId }"
          @click="selectSession(s.id)"
        >
          <div class="si-top">
            <span class="si-title">{{ s.title || 'AI 助手' }}</span>
            <span v-if="s.status === 'running'" class="bf-dot pulse" style="background: #8b5cf6" />
            <span v-if="s.ticket_id" class="si-tag">工单 #{{ s.ticket_id }}</span>
            <span v-else class="si-tag">项目</span>
          </div>
          <div class="si-bottom">
            <span>{{ formatShortTime(s.updated_at) }}</span>
            <n-button quaternary circle size="tiny" type="error" @click.stop="removeSession(s)">
              <template #icon><n-icon :component="TrashOutline" /></template>
            </n-button>
          </div>
        </button>
      </aside>

      <section class="bf-card chat-panel">
        <div v-if="!activeSession" class="chat-empty">
          <n-icon :component="ChatbubbleEllipsesOutline" :size="38" />
          <div class="ce-title">选择或新建一个 AI 会话</div>
          <div class="ce-desc">项目接入助手会读取项目目录结构、构建配置与平台当前项目配置，给出可审阅的项目适配配置建议。</div>
          <n-button type="primary" @click="createSession('project_setup')">开始项目接入助手</n-button>
        </div>
        <template v-else>
          <div class="chat-head">
            <div>
              <div class="chat-title">{{ activeSession.title }}</div>
              <div class="chat-sub">
                <span class="bf-chip soft">{{ activeSession.kind === 'project_setup' ? '项目接入' : activeSession.kind === 'ticket_diag' ? '故障诊断' : '通用助手' }}</span>
                <span v-if="activeSession.ticket_id" class="bf-chip soft">工单 #{{ activeSession.ticket_id }}</span>
                <span v-if="activeSession.status === 'running'" class="running-hint"><n-spin :size="12" /> 助手正在思考…</span>
                <span v-else-if="activeSession.error" class="err-hint">{{ activeSession.error }}</span>
              </div>
            </div>
          </div>

          <div ref="threadRef" class="chat-thread">
            <div v-if="detailLoading && !detail" class="center-spin"><n-spin /> 加载会话…</div>
            <div v-else-if="detail?.messages?.length === 0" class="thread-empty">尚无消息，发送第一条消息开始对话。</div>
            <div v-for="m in (detail?.messages || [])" :key="m.id" class="chat-msg" :class="m.role">
              <div class="cm-avatar">{{ roleLabel(m.role).slice(0, 1) }}</div>
              <div class="cm-body">
                <div class="cm-head">
                  <span class="cm-role">{{ roleLabel(m.role) }}</span>
                  <span class="cm-time">{{ formatShortTime(m.created_at) }}</span>
                </div>
                <MarkdownView v-if="m.role !== 'human'" :source="m.content" />
                <div v-else class="cm-text">{{ m.content }}</div>
              </div>
            </div>
          </div>

          <div v-if="draft" class="draft-box">
            <div class="draft-head">
              <div><n-icon :component="SparklesOutline" /> AI 建议的项目配置</div>
              <n-button type="primary" size="small" @click="applyDraftConfig">
                <template #icon><n-icon :component="CheckmarkCircleOutline" /></template>应用配置到默认项目
              </n-button>
            </div>
            <div class="draft-fields">
              <span v-for="k in draftKeys" :key="k" class="bf-chip soft">{{ k }}</span>
            </div>
            <details class="draft-json"><summary>查看配置 JSON</summary><pre>{{ JSON.stringify(draft, null, 2) }}</pre></details>
          </div>

          <div class="chat-composer">
            <n-input
              v-model:value="input"
              type="textarea"
              :autosize="{ minRows: 2, maxRows: 8 }"
              placeholder="向 AI 提问或回复它的问题…（Ctrl / ⌘ + Enter 发送）"
              :disabled="running"
              @keydown.ctrl.enter.prevent="send"
              @keydown.meta.enter.prevent="send"
            />
            <div class="composer-foot">
              <span class="bf-muted">AI 只读扫描项目与平台配置；应用配置前必须由你确认。</span>
              <n-button type="primary" :loading="running" :disabled="!input.trim() || running" @click="send">
                <template #icon><n-icon :component="SendOutline" /></template>发送
              </n-button>
            </div>
          </div>
        </template>
      </section>
    </div>
  </div>
</template>

<style scoped>
.assistant-page { display: flex; flex-direction: column; height: 100%; min-height: 0; }
.assistant-layout { flex: 1; min-height: 0; display: grid; grid-template-columns: 280px minmax(0, 1fr); gap: 14px; }
.session-list { display: flex; flex-direction: column; min-height: 0; overflow: hidden; padding: 12px; }
.session-head { display: flex; align-items: center; justify-content: space-between; font-weight: 700; margin-bottom: 8px; }
.session-empty { color: var(--bf-text-3); font-size: 12px; padding: 20px 8px; text-align: center; }
.session-item { text-align: left; border: 1px solid var(--bf-border); background: var(--bf-surface); border-radius: 10px; padding: 9px 10px; margin-bottom: 7px; cursor: pointer; font-family: inherit; }
.session-item.active { border-color: #8b5cf6; background: rgba(139, 92, 246, 0.08); }
.si-top { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.si-title { font-size: 12.5px; font-weight: 700; flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.si-tag { font-size: 10px; color: var(--bf-text-3); background: var(--bf-surface-2); padding: 2px 6px; border-radius: 999px; }
.si-bottom { display: flex; align-items: center; justify-content: space-between; margin-top: 5px; font-size: 11px; color: var(--bf-text-3); }
.chat-panel { display: flex; flex-direction: column; min-height: 0; overflow: hidden; padding: 0; }
.chat-empty { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 10px; color: var(--bf-text-3); padding: 40px; text-align: center; }
.ce-title { font-size: 16px; font-weight: 700; color: var(--bf-text); }
.ce-desc { max-width: 480px; font-size: 13px; line-height: 1.6; }
.chat-head { padding: 13px 16px; border-bottom: 1px solid var(--bf-border); }
.chat-title { font-weight: 800; font-size: 15px; }
.chat-sub { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; margin-top: 6px; font-size: 11.5px; }
.running-hint { display: inline-flex; align-items: center; gap: 4px; color: #8b5cf6; }
.err-hint { color: #dc2626; }
.chat-thread { flex: 1; min-height: 0; overflow-y: auto; padding: 16px; display: flex; flex-direction: column; gap: 12px; }
.thread-empty { color: var(--bf-text-3); text-align: center; padding: 30px; font-size: 13px; }
.chat-msg { display: flex; gap: 9px; }
.cm-avatar { width: 28px; height: 28px; border-radius: 9px; display: grid; place-items: center; color: #fff; font-size: 12px; font-weight: 700; flex-shrink: 0; background: #64748b; }
.chat-msg.human .cm-avatar { background: linear-gradient(135deg, #6366f1, #818cf8); }
.chat-msg.assistant .cm-avatar { background: linear-gradient(135deg, #8b5cf6, #a78bfa); }
.chat-msg.system .cm-avatar { background: #dc2626; }
.cm-body { flex: 1; min-width: 0; background: var(--bf-surface-2); border: 1px solid var(--bf-border); border-radius: 4px 12px 12px 12px; padding: 9px 12px; }
.chat-msg.human .cm-body { background: color-mix(in srgb, var(--bf-primary) 5%, var(--bf-surface)); }
.cm-head { display: flex; justify-content: space-between; margin-bottom: 5px; font-size: 11px; color: var(--bf-text-3); }
.cm-role { font-weight: 700; color: var(--bf-text-2); }
.cm-text { white-space: pre-wrap; font-size: 13px; line-height: 1.65; }
.cm-body :deep(.md-body) { font-size: 13px; }
.draft-box { border-top: 1px dashed var(--bf-border); padding: 10px 16px; background: rgba(139, 92, 246, 0.05); }
.draft-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 13px; font-weight: 700; margin-bottom: 7px; }
.draft-fields { display: flex; flex-wrap: wrap; gap: 5px; margin-bottom: 6px; }
.draft-json summary { cursor: pointer; font-size: 12px; color: var(--bf-text-3); }
.draft-json pre { max-height: 220px; overflow: auto; background: var(--bf-code-bg); color: #dbe4f5; padding: 10px; border-radius: 8px; font-size: 11px; }
.chat-composer { border-top: 1px solid var(--bf-border); padding: 12px 16px; display: flex; flex-direction: column; gap: 8px; }
.composer-foot { display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 11.5px; }
.center-spin { display: flex; align-items: center; justify-content: center; gap: 8px; padding: 60px; color: var(--bf-text-3); }
.ai-pill { font-size: 11px; font-weight: 700; color: #7c3aed; background: rgba(139, 92, 246, 0.14); padding: 4px 10px; border-radius: 999px; }
</style>
