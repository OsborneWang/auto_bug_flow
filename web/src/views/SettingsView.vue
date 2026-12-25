<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  NButton, NIcon, NInput, NInputNumber, NSelect, NSwitch, NAlert, NSpin, NTabs, NTabPane, NTag, NDynamicTags, NTooltip, NPopconfirm,
} from 'naive-ui'
import {
  CloudDownloadOutline,
  ServerOutline,
  CodeSlashOutline,
  DocumentTextOutline,
  WifiOutline,
  SettingsOutline,
  SaveOutline,
  RefreshOutline,
  WarningOutline,
  ShieldCheckmarkOutline,
  TrashOutline,
  TimeOutline,
  SparklesOutline,
} from '@vicons/ionicons5'
import { useDialog, useMessage } from 'naive-ui'
import { api, ApiError } from '@/api/client'
import { useAppStore } from '@/stores/app'
import { formatTime, relativeTime } from '@/utils/format'

const app = useAppStore()
const route = useRoute()
const router = useRouter()
const dialog = useDialog()
const message = useMessage()

const loading = ref(true)
const saving = ref(false)
const resetting = ref(false)
const syncing = ref(false)
const errorMsg = ref('')
const saveError = ref('')
const activeSection = ref('zentao')
const form = ref<any>(null)
const snapshot = ref('')
const startup = ref<any>({})
const audit = ref<any[]>([])
const syncRuns = ref<any[]>([])
const syncStatus = ref<any>({ running: false, last_run: null })
const placeholders = ref<string[]>([])
const defaultsRef = ref<any>(null)
const cookieInput = ref('')
const cookieConfigured = ref(false)
const cookieSaving = ref(false)
const cookieTesting = ref(false)
const testResult = ref<any>(null)
const buildBackendText = ref('')
const buildFrontendText = ref('')
const passwordForm = reactive({ current: '', next: '', confirm: '' })
const passwordSaving = ref(false)
const passwordError = ref('')

const cmdKeys = [
  { key: 'worktree_create', label: '工作区创建命令', desc: '留空使用平台内置通用适配器（git worktree + 隔离数据库）；也可配置项目自定义命令' },
  { key: 'worktree_stop', label: '停止预览服务命令', desc: '清理时先尝试停止服务（失败忽略），如 scripts/slug down {slug}' },
  { key: 'db_delete', label: '隔离数据库删除命令', desc: '取消/通用清理时在移除 worktree 前执行（未知库错误可忽略）' },
  { key: 'worktree_cleanup', label: 'Worktree 清理命令', desc: '移除隔离 worktree（保留 .workflow/changes/<slug>）' },
  { key: 'cleanup_merged', label: '已验收清理命令（可选）', desc: '留空则使用通用清理流程；配置后合并上线时优先执行项目自定义清理脚本' },
  { key: 'branch_delete', label: '分支删除命令', desc: '每个子仓库执行一次，{repo} 为仓库目录名；用于验收/取消后删除分支' },
]
const cmdText = reactive<Record<string, string>>({})
const cmdLabels = Object.fromEntries(cmdKeys.map((c) => [c.key, c]))

const sections = [
  { key: 'zentao', label: '禅道同步', icon: CloudDownloadOutline, desc: '只读同步开关、间隔与同步记录' },
  { key: 'worker', label: 'Worker 与槽位', icon: ServerOutline, desc: '并发、超时与 5 槽位端口对' },
  { key: 'project', label: '项目与命令模板', icon: CodeSlashOutline, desc: '项目根目录、仓库与隔离/清理适配器' },
  { key: 'prompt', label: '提交与提示词', icon: DocumentTextOutline, desc: '提交信息模板与全局系统提示' },
  { key: 'network', label: '预览网络', icon: WifiOutline, desc: '局域网预览主机与网卡' },
  { key: 'account', label: '账户与密码', icon: ShieldCheckmarkOutline, desc: '自定义管理员登录密码' },
  { key: 'startup', label: '启动配置与审计', icon: SettingsOutline, desc: '只读启动配置、设置审计与恢复默认' },
]

function arraysToText(obj: any) {
  for (const c of cmdKeys) {
    const arr = obj?.command_templates?.[c.key] || []
    cmdText[c.key] = (arr as string[]).join('\n')
  }
  buildBackendText.value = (obj?.build_backend_command || []).join('\n')
  buildFrontendText.value = (obj?.build_frontend_command || []).join('\n')
}

function textToArrays(obj: any) {
  const templates = { ...(obj.command_templates || {}) }
  for (const c of cmdKeys) {
    const text = cmdText[c.key] || ''
    templates[c.key] = text
      .split('\n')
      .map((s) => s.trim())
      .filter((s) => s.length > 0)
  }
  obj.command_templates = templates
  obj.build_backend_command = (buildBackendText.value || '').split('\n').map((s) => s.trim()).filter(Boolean)
  obj.build_frontend_command = (buildFrontendText.value || '').split('\n').map((s) => s.trim()).filter(Boolean)
  return obj
}

function applySettings(s: any) {
  form.value = JSON.parse(JSON.stringify(s))
  arraysToText(form.value)
  // cmdText changes do not belong to form JSON; snapshot includes them manually.
  snapshot.value = snapshotOf()
}

function snapshotOf(): string {
  if (!form.value) return ''
  const copy = JSON.parse(JSON.stringify(form.value))
  const templates = { ...(copy.command_templates || {}) }
  for (const c of cmdKeys) {
    templates[c.key] = (cmdText[c.key] || '').split('\n').map((s) => s.trim()).filter(Boolean)
  }
  copy.command_templates = templates
  copy.build_backend_command = (buildBackendText.value || '').split('\n').map((s) => s.trim()).filter(Boolean)
  copy.build_frontend_command = (buildFrontendText.value || '').split('\n').map((s) => s.trim()).filter(Boolean)
  return JSON.stringify(copy)
}

const dirty = computed(() => {
  if (!form.value) return false
  return snapshotOf() !== snapshot.value
})

async function load(silent = false) {
  if (!silent) loading.value = true
  errorMsg.value = ''
  try {
    const res = await api<any>('/settings')
    applySettings(res.settings)
    defaultsRef.value = res.defaults
    startup.value = res.startup || {}
    cookieConfigured.value = !!res.zentao_cookie_configured
    audit.value = res.audit || []
    syncRuns.value = res.sync_runs || []
    syncStatus.value = res.sync_status || { running: false, last_run: null }
    placeholders.value = res.meta?.placeholders || []
  } catch (e) {
    errorMsg.value = e instanceof ApiError ? e.message : '加载设置失败'
  } finally {
    loading.value = false
  }
}

async function reloadMeta() {
  try {
    const res = await api<any>('/settings')
    audit.value = res.audit || []
    syncRuns.value = res.sync_runs || []
    syncStatus.value = res.sync_status || syncStatus.value
    startup.value = res.startup || startup.value
    cookieConfigured.value = !!res.zentao_cookie_configured
  } catch {
    // ignore
  }
}

async function save() {
  if (saving.value || !form.value) return
  saveError.value = ''
  const payload = textToArrays(JSON.parse(JSON.stringify(form.value)))
  saving.value = true
  try {
    const res = await api<any>('/settings', { method: 'PUT', body: payload })
    applySettings(res.settings)
    message.success(res.changed?.length ? `已保存并热加载生效（${res.changed.length} 项变更）` : '配置未变化')
    await reloadMeta()
    app.fetchOverview()
  } catch (e) {
    saveError.value = e instanceof ApiError ? e.message : '保存失败'
    message.error(saveError.value)
  } finally {
    saving.value = false
  }
}

function resetDefaults() {
  dialog.warning({
    title: '恢复默认配置',
    content: '将把所有热配置恢复为出厂默认值（包括禅道地址、项目根目录、槽位端口、命令模板与提示词）。正在运行的工单会继续使用其冻结快照。确定继续吗？',
    positiveText: '恢复默认',
    negativeText: '取消',
    onPositiveClick: async () => {
      resetting.value = true
      try {
        const res = await api<any>('/settings/reset', { method: 'POST', body: { confirm: true } })
        applySettings(res.settings)
        message.success('已恢复默认配置并热加载生效')
        await reloadMeta()
        app.fetchOverview()
      } catch (e) {
        message.error(e instanceof ApiError ? e.message : '恢复默认失败')
      } finally {
        resetting.value = false
      }
    },
  })
}

async function triggerSync() {
  if (syncing.value) return
  syncing.value = true
  try {
    const res = await api<any>('/sync/run', { method: 'POST', body: {} })
    const run = res.run
    syncStatus.value = res.status || syncStatus.value
    if (run?.status === 'failed') message.error(`同步失败：${run.errors || '未知错误'}`)
    else if (run?.status === 'warning') message.warning(`同步完成（有告警）：新增 ${run.added}，更新 ${run.updated}`)
    else message.success(`同步完成：新增 ${run?.added ?? 0}，更新 ${run?.updated ?? 0}`)
    await reloadMeta()
    app.fetchOverview()
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '同步请求失败')
  } finally {
    syncing.value = false
  }
}

function addSlot() {
  if (!form.value) return
  const used = new Set((form.value.slots || []).map((s: any) => s.slot))
  let n = 1
  while (used.has(n)) n++
  const allPorts = [...(form.value.slots || []), ...(form.value.preview_slots || [])].flatMap((s: any) => [s.preview_port, s.backend_port])
  let port = 8010 + (n - 1) * 10
  while (allPorts.includes(port) || allPorts.includes(port + 1)) port += 10
  form.value.slots.push({ slot: n, preview_port: port, backend_port: port + 1, enabled: true })
  form.value.slots.sort((a: any, b: any) => a.slot - b.slot)
}

function removeSlot(index: number) {
  if (!form.value || form.value.slots.length <= 1) return
  form.value.slots.splice(index, 1)
}

function addPreviewSlot() {
  if (!form.value) return
  const used = new Set((form.value.preview_slots || []).map((s: any) => s.slot))
  let n = 1
  while (used.has(n)) n++
  const allPorts = [...(form.value.slots || []), ...(form.value.preview_slots || [])].flatMap((s: any) => [s.preview_port, s.backend_port])
  let port = 8060 + (n - 1) * 10
  while (allPorts.includes(port) || allPorts.includes(port + 1)) port += 10
  form.value.preview_slots.push({ slot: n, preview_port: port, backend_port: port + 1, enabled: true })
  form.value.preview_slots.sort((a: any, b: any) => a.slot - b.slot)
}

function removePreviewSlot(index: number) {
  if (!form.value || form.value.preview_slots.length <= 1) return
  form.value.preview_slots.splice(index, 1)
}

async function saveCookie() {
  if (!cookieInput.value.trim()) {
    message.warning('请粘贴禅道 Cookie')
    return
  }
  cookieSaving.value = true
  testResult.value = null
  try {
    const res = await api<any>('/settings/zentao-cookie', { method: 'POST', body: { cookie: cookieInput.value } })
    cookieConfigured.value = !!res.zentao_cookie_configured
    cookieInput.value = ''
    message.success('禅道 Cookie 已加密/安全保存')
    await reloadMeta()
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '保存 Cookie 失败')
  } finally {
    cookieSaving.value = false
  }
}

function clearCookie() {
  dialog.warning({
    title: '清空禅道 Cookie',
    content: '清空后禅道同步将无法连接，直到重新配置 Cookie。确定清空吗？',
    positiveText: '清空',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await api('/settings/zentao-cookie', { method: 'DELETE', body: {} })
        cookieConfigured.value = false
        cookieInput.value = ''
        message.success('禅道 Cookie 已清空')
        await reloadMeta()
      } catch (e) {
        message.error(e instanceof ApiError ? e.message : '清空失败')
      }
    },
  })
}

async function testZentao() {
  cookieTesting.value = true
  testResult.value = null
  try {
    const res = await api<any>('/zentao/test', { method: 'POST', body: { cookie: cookieInput.value.trim() } })
    testResult.value = res.result || { ok: false, message: '未知结果' }
    if (res.result?.ok) message.success(`禅道连接成功，读取到 ${res.result.count ?? 0} 条指派 Bug`)
    else message.error(res.result?.message || '禅道连接失败')
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '测试请求失败')
  } finally {
    cookieTesting.value = false
  }
}

const passwordSource = computed(() => String(startup.value?.admin_password_source || ''))
const passwordSourceLabel = computed(() => {
  if (passwordSource.value === 'custom') return '已使用自定义密码'
  if (passwordSource.value === 'password_file') return '使用默认密码文件'
  if (passwordSource.value === 'config') return '使用启动配置默认密码'
  return '未知来源'
})
const passwordSourceStyle = computed(() =>
  passwordSource.value === 'custom'
    ? { background: 'rgba(16,185,129,.14)', color: '#059669' }
    : { background: 'rgba(245,158,11,.15)', color: '#d97706' },
)

function clearPasswordForm() {
  passwordForm.current = ''
  passwordForm.next = ''
  passwordForm.confirm = ''
  passwordError.value = ''
}

async function changePassword() {
  if (passwordSaving.value) return
  passwordError.value = ''
  if (!passwordForm.current) {
    passwordError.value = '请输入当前密码'
    return
  }
  if ([...passwordForm.next].length < 8) {
    passwordError.value = '新密码长度至少 8 位'
    return
  }
  if (new TextEncoder().encode(passwordForm.next).length > 72) {
    passwordError.value = '新密码长度不能超过 72 字节'
    return
  }
  if (passwordForm.next !== passwordForm.confirm) {
    passwordError.value = '两次输入的新密码不一致'
    return
  }
  passwordSaving.value = true
  try {
    const res = await api<any>('/auth/password', {
      method: 'PUT',
      body: { current_password: passwordForm.current, new_password: passwordForm.next },
    })
    if (res?.startup) startup.value = res.startup
    clearPasswordForm()
    message.success('自定义密码已更新并立即生效，其他会话已失效')
    await reloadMeta()
  } catch (e) {
    passwordError.value = e instanceof ApiError ? e.message : '修改密码失败'
    message.error(passwordError.value)
  } finally {
    passwordSaving.value = false
  }
}

const startupRows = computed(() => {
  const s = startup.value || {}
  const rows: { label: string; value: any; note?: string }[] = [
    { label: '监听地址', value: s.listen, note: '默认 0.0.0.0:8090' },
    { label: '数据目录', value: s.data_dir, note: 'SQLite、会话、运行日志' },
    { label: 'SQLite 路径', value: s.database_path },
    { label: '禅道凭据文件（旧兼容字段，已停用）', value: s.zentao_cred_file, note: '现仅使用平台 Cookie 认证配置' },
    { label: 'Pi 可执行文件', value: s.pi_bin },
    { label: 'OMP 可执行文件', value: s.omp_bin },
    { label: '管理员账号', value: s.admin_username },
    {
      label: '管理员密码来源',
      value:
        s.admin_password_source === 'custom'
          ? '自定义密码（SQLite 覆盖，立即生效）'
          : s.admin_password_source === 'config'
            ? 'config.yaml password_hash'
            : s.admin_password_source === 'password_file'
              ? 'password_file（600）'
              : '—',
      note: s.admin_password_source === 'custom' && s.admin_password_updated_at
        ? `更新于 ${formatTime(s.admin_password_updated_at)}${s.admin_password_updated_by ? ' · ' + s.admin_password_updated_by : ''}`
        : '',
    },
    { label: '会话有效期（小时）', value: s.session_ttl_hours },
    { label: '日志级别', value: s.log_level },
    { label: '配置文件路径', value: s.config_path || '环境变量 / 默认值' },
  ]
  return rows
})

const syncStatusLabel = computed(() => {
  const lr = syncStatus.value?.last_run
  if (!lr) return '尚未同步'
  return lr.status === 'success' ? '同步成功' : lr.status === 'warning' ? '同步有告警' : lr.status === 'failed' ? '同步失败' : lr.status
})

let offEvent: (() => void) | null = null
onMounted(async () => {
  const sec = typeof route.query.section === 'string' ? route.query.section : ''
  if (sections.some((s) => s.key === sec)) activeSection.value = sec
  await load()
  offEvent = app.onEvent((ev) => {
    if (ev.type === 'sync.status' || ev.type === 'ticket.updated') {
      if (!syncing.value) reloadMeta()
    }
  })
})
watch(
  () => app.syncRevision,
  () => {
    if (!syncing.value) reloadMeta()
  },
)
watch(
  () => route.query.section,
  (sec) => {
    if (typeof sec === 'string' && sections.some((s) => s.key === sec)) activeSection.value = sec
  },
)
onBeforeUnmount(() => offEvent?.())

</script>

<template>
  <div class="page-wrap">
    <div class="page-header">
      <div>
        <h1 class="page-title">
          设置
          <span v-if="dirty" class="dirty-pill">有未保存修改</span>
        </h1>
        <p class="page-subtitle">业务配置保存在 SQLite，保存后立即热加载生效（无需重启）；启动配置仅启动时加载，标注「重启生效」。</p>
      </div>
      <div class="header-actions">
        <n-button secondary :disabled="resetting" @click="resetDefaults">
          <template #icon><n-icon :component="TrashOutline" /></template>
          恢复默认
        </n-button>
        <n-button type="primary" :loading="saving" :disabled="!dirty && !saveError" @click="save">
          <template #icon><n-icon :component="SaveOutline" /></template>
          保存并热加载
        </n-button>
      </div>
    </div>

    <n-alert v-if="errorMsg" type="error">{{ errorMsg }} <n-button text type="primary" @click="load()">重试</n-button></n-alert>
    <n-alert v-if="saveError" type="error" closable @close="saveError = ''">保存失败：{{ saveError }}</n-alert>
    <n-alert v-if="dirty" type="warning" :show-icon="true">当前有未保存修改；保存后新任务立即使用新配置，已启动的 Run 继续使用其冻结的 Profile 快照。</n-alert>

    <div v-if="loading" class="bf-card center-spin"><n-spin /> 正在加载设置…</div>

    <div v-else-if="form" class="settings-layout">
      <aside class="settings-nav bf-card">
        <button
          v-for="sec in sections"
          :key="sec.key"
          type="button"
          class="nav-row"
          :class="{ active: activeSection === sec.key }"
          @click="activeSection = sec.key"
        >
          <n-icon :component="sec.icon" :size="18" />
          <div class="nav-text">
            <div class="nav-label">{{ sec.label }}</div>
            <div class="nav-desc">{{ sec.desc }}</div>
          </div>
        </button>
        <div class="save-mini">
          <n-button type="primary" block :loading="saving" :disabled="!dirty" @click="save">保存热配置</n-button>
        </div>
      </aside>

      <div class="settings-main">
        <!-- 禅道同步 -->
        <div v-show="activeSection === 'zentao'" class="section-stack">
          <div class="bf-card">
            <div class="bf-card-header">
              <div class="bf-card-title"><n-icon class="icon" :component="CloudDownloadOutline" /> 禅道同步（热配置）</div>
              <span class="bf-chip" style="background: rgba(14, 165, 233, 0.14); color: #0284c7">只读同步 · 不回写禅道</span>
            </div>
            <div class="form-grid two">
              <div class="field">
                <label>启用定时同步</label>
                <div class="inline-switch"><n-switch v-model:value="form.zentao_sync_enabled" /><span>{{ form.zentao_sync_enabled ? '按间隔自动轮询禅道' : '已暂停自动轮询（仍可手动同步）' }}</span></div>
              </div>
              <div class="field">
                <label>同步间隔（分钟）</label>
                <n-input-number v-model:value="form.zentao_sync_interval_minutes" :min="1" :max="1440" style="width: 100%" />
                <div class="hint">默认 10 分钟；修改后热生效，无需重启。</div>
              </div>
              <div class="field">
                <label>协议</label>
                <n-select v-model:value="form.zentao_scheme" :options="[{ label: 'HTTP', value: 'http' }, { label: 'HTTPS', value: 'https' }]" />
              </div>
              <div class="field">
                <label>禅道主机</label>
                <n-input v-model:value="form.zentao_host" placeholder="例如 zentao.example.com 或 IP" />
              </div>
              <div class="field">
                <label>禅道端口（0 表示默认端口）</label>
                <n-input-number v-model:value="form.zentao_port" :min="0" :max="65535" style="width: 100%" />
              </div>
              <div class="field">
                <label>产品 ID</label>
                <n-input-number v-model:value="form.zentao_product_id" :min="1" style="width: 100%" />
              </div>
              <div class="field">
                <label>指派给（展示/筛选提示）</label>
                <n-input v-model:value="form.zentao_assigned_to" placeholder="例如 zhangsan" />
              </div>
              <div class="field span2">
                <label>当前生效地址</label>
                <div class="readonly-value mono">{{ form.zentao_base_url || '（保存后生成）' }}</div>
              </div>
            </div>
            <n-alert type="info" :show-icon="true" style="margin-top: 14px">
              只读同步：仅使用 Cookie 访问禅道列表/详情，不会回写禅道。账号密码模式已停用。
            </n-alert>
          </div>

          <div class="bf-card">
            <div class="bf-card-header">
              <div class="bf-card-title"><n-icon class="icon" :component="CloudDownloadOutline" /> 禅道 Cookie 认证</div>
              <span class="bf-chip" :style="{ background: cookieConfigured ? 'rgba(16,185,129,.14)' : 'rgba(239,68,68,.12)', color: cookieConfigured ? '#059669' : '#dc2626' }">{{ cookieConfigured ? '已配置' : '未配置' }}</span>
            </div>
            <div class="field">
              <label>用户 Cookie（支持完整 Cookie 头或裸 zentaosid=...）</label>
              <n-input v-model:value="cookieInput" type="textarea" :autosize="{ minRows: 3, maxRows: 6 }" class="mono-input" placeholder="例如：zentaosid=xxxxx 或 Cookie: zentaosid=xxxxx; other=yyy" />
              <div class="hint">Cookie 会安全存储（600 权限文件），不会回显、不写入设置审计与日志；前端只显示是否已配置。</div>
            </div>
            <div class="cookie-actions">
              <n-button type="primary" :loading="cookieSaving" @click="saveCookie">保存 Cookie</n-button>
              <n-button secondary :loading="cookieTesting" @click="testZentao">测试连接</n-button>
              <n-button type="error" secondary :disabled="!cookieConfigured" @click="clearCookie">清空 Cookie</n-button>
            </div>
            <n-alert v-if="testResult" :type="testResult.ok ? 'success' : 'error'" style="margin-top: 10px">
              {{ testResult.message }}<span v-if="testResult.ok">（读取到 {{ testResult.count ?? 0 }} 条指派 Bug）</span>
            </n-alert>
          </div>

          <div class="bf-card">
            <div class="bf-card-header">
              <div class="bf-card-title"><n-icon class="icon" :component="TimeOutline" /> 同步状态与手动同步</div>
              <n-button type="primary" size="small" :loading="syncing || syncStatus?.running" @click="triggerSync">
                <template #icon><n-icon :component="RefreshOutline" /></template>
                立即同步
              </n-button>
            </div>
            <div class="sync-overview">
              <div class="sync-stat">
                <div class="bf-label">最近一次同步</div>
                <div class="sync-stat-val">{{ syncStatus?.last_run ? formatTime(syncStatus.last_run.finished_at || syncStatus.last_run.started_at) : '尚未同步' }}</div>
                <div class="bf-muted">触发方式：{{ syncStatus?.last_run?.trigger === 'manual' ? '手动' : syncStatus?.last_run?.trigger === 'auto' ? '自动' : '—' }} · {{ relativeTime(syncStatus?.last_run?.finished_at || syncStatus?.last_run?.started_at) }}</div>
              </div>
              <div class="sync-stat">
                <div class="bf-label">最近结果</div>
                <div class="sync-stat-val" :style="{ color: syncStatus?.last_run?.status === 'failed' ? '#ef4444' : syncStatus?.last_run?.status === 'warning' ? '#f59e0b' : syncStatus?.last_run?.status === 'success' ? '#10b981' : undefined }">{{ syncStatusLabel }}</div>
                <div class="bf-muted">新增 {{ syncStatus?.last_run?.added ?? '—' }} · 更新 {{ syncStatus?.last_run?.updated ?? '—' }}</div>
              </div>
              <div class="sync-stat">
                <div class="bf-label">定时轮询</div>
                <div class="sync-stat-val">{{ syncStatus?.enabled ? `每 ${syncStatus?.interval_minutes} 分钟` : '已停用' }}</div>
                <div class="bf-muted">{{ syncStatus?.running || syncing ? '正在同步中…' : '等待下次同步' }}</div>
              </div>
            </div>
            <n-alert v-if="syncStatus?.last_run?.errors" :type="syncStatus.last_run.status === 'failed' ? 'error' : 'warning'" style="margin-top: 12px">
              <strong>{{ syncStatus.last_run.status === 'failed' ? '失败原因' : '告警' }}：</strong>{{ syncStatus.last_run.errors }}
            </n-alert>
          </div>

          <div class="bf-card">
            <div class="bf-card-header">
              <div class="bf-card-title">同步记录</div>
              <span class="bf-muted">最近 {{ syncRuns.length }} 条</span>
            </div>
            <div v-if="syncRuns.length === 0" class="bf-empty"><div class="title">暂无同步记录</div><div class="desc">点击「立即同步」或等待定时轮询触发。</div></div>
            <div v-else class="table-scroll">
              <table class="data-table">
                <thead><tr><th>开始时间</th><th>触发</th><th>状态</th><th>新增</th><th>更新</th><th>错误 / 告警</th></tr></thead>
                <tbody>
                  <tr v-for="r in syncRuns" :key="r.id">
                    <td class="nowrap">{{ formatTime(r.started_at) }}</td>
                    <td><span class="bf-chip soft">{{ r.trigger === 'manual' ? '手动' : '自动' }}</span></td>
                    <td>
                      <span class="bf-chip" :style="{ background: r.status === 'success' ? 'rgba(16,185,129,.14)' : r.status === 'warning' ? 'rgba(245,158,11,.14)' : r.status === 'failed' ? 'rgba(239,68,68,.12)' : 'rgba(59,130,246,.14)', color: r.status === 'success' ? '#059669' : r.status === 'warning' ? '#d97706' : r.status === 'failed' ? '#dc2626' : '#3b82f6' }">{{ r.status }}</span>
                    </td>
                    <td>{{ r.added }}</td>
                    <td>{{ r.updated }}</td>
                    <td class="err-cell">{{ r.errors || '—' }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </div>

        <!-- Worker 与槽位 -->
        <div v-show="activeSection === 'worker'" class="section-stack">
          <div class="bf-card">
            <div class="bf-card-header">
              <div class="bf-card-title"><n-icon class="icon" :component="ServerOutline" /> Worker 并发与超时（热配置）</div>
            </div>
            <div class="form-grid two">
              <div class="field">
                <label>最大同时执行容器数</label>
                <n-input-number v-model:value="form.worker_max_concurrency" :min="1" :max="32" style="width: 100%" />
                <div class="hint">不能超过已启用执行槽位数；平台按 FIFO 调度，等待空闲槽位与容器资源。</div>
              </div>
              <div class="field">
                <label>最大同时预览容器数</label>
                <n-input-number v-model:value="form.preview_max_concurrency" :min="1" :max="(form.preview_slots || []).length || 1" style="width: 100%" />
                <div class="hint">不能超过已启用预览槽位数（如 2）。</div>
              </div>
              <div class="field">
                <label>分析师独立并发上限（不占 Worker 槽位）</label>
                <n-input-number v-model:value="form.analyst_max_concurrency" :min="1" :max="10" style="width: 100%" />
              </div>
              <div class="field">
                <label>Worker 运行超时（分钟）</label>
                <n-input-number v-model:value="form.worker_timeout_minutes" :min="1" :max="1440" style="width: 100%" />
                <div class="hint">超时会终止整个进程组并标记失败（可重试）。</div>
              </div>
              <div class="field">
                <label>分析师运行超时（分钟）</label>
                <n-input-number v-model:value="form.analyst_timeout_minutes" :min="1" :max="1440" style="width: 100%" />
              </div>
            </div>
          </div>

          <div class="bf-card">
            <div class="bf-card-header">
              <div class="bf-card-title">执行槽位（平台可自由配置端口对与启用数量）</div>
              <n-button size="small" secondary @click="addSlot">添加执行槽位</n-button>
            </div>
            <div class="slot-edit-list">
              <div v-for="(sl, idx) in form.slots" :key="sl.slot" class="slot-edit-row">
                <div class="slot-id-box">{{ sl.slot }}</div>
                <div class="slot-field">
                  <label>前端端口（frontend）</label>
                  <n-input-number v-model:value="sl.preview_port" :min="1024" :max="65535" style="width: 100%" />
                </div>
                <div class="slot-field">
                  <label>后端端口</label>
                  <n-input-number v-model:value="sl.backend_port" :min="1024" :max="65535" style="width: 100%" />
                </div>
                <div class="slot-field switch-field">
                  <label>启用</label>
                  <n-switch v-model:value="sl.enabled" />
                </div>
                <n-button quaternary circle type="error" :disabled="form.slots.length <= 1" title="移除槽位" @click="removeSlot(idx)">
                  <template #icon><n-icon :component="TrashOutline" /></template>
                </n-button>
              </div>
            </div>
            <n-alert type="info" :show-icon="true" style="margin-top: 12px">
              平台校验端口唯一与范围；启用 5 个、6 个或更多执行槽位均可由平台调度。正在租用/清理中的槽位不能修改端口或移除。
            </n-alert>
          </div>

          <div class="bf-card">
            <div class="bf-card-header">
              <div class="bf-card-title">预览槽位（默认 8060/8061、8070/8071）</div>
              <n-button size="small" secondary @click="addPreviewSlot">添加预览槽位</n-button>
            </div>
            <div class="slot-edit-list">
              <div v-for="(sl, idx) in form.preview_slots" :key="sl.slot" class="slot-edit-row">
                <div class="slot-id-box">P{{ sl.slot }}</div>
                <div class="slot-field">
                  <label>预览前端端口</label>
                  <n-input-number v-model:value="sl.preview_port" :min="1024" :max="65535" style="width: 100%" />
                </div>
                <div class="slot-field">
                  <label>预览后端端口</label>
                  <n-input-number v-model:value="sl.backend_port" :min="1024" :max="65535" style="width: 100%" />
                </div>
                <div class="slot-field switch-field">
                  <label>启用</label>
                  <n-switch v-model:value="sl.enabled" />
                </div>
                <n-button quaternary circle type="error" :disabled="form.preview_slots.length <= 1" title="移除预览槽位" @click="removePreviewSlot(idx)">
                  <template #icon><n-icon :component="TrashOutline" /></template>
                </n-button>
              </div>
            </div>
          </div>

          <div class="bf-card">
            <div class="bf-card-header">
              <div class="bf-card-title">容器运行配置</div>
            </div>
            <div class="form-grid two">
              <div class="field">
                <label>运行模式</label>
                <n-select v-model:value="form.runtime_mode" :options="[{ label: 'Legacy 宿主机模式（兼容）', value: 'legacy' }, { label: 'Container 容器模式', value: 'container' }]" />
              </div>
              <div class="field">
                <label>容器镜像</label>
                <n-input v-model:value="form.container_image" placeholder="bugflow/runtime:local" />
              </div>
              <div class="field">
                <label>容器内前端端口</label>
                <n-input-number v-model:value="form.container_internal_frontend_port" :min="1" :max="65535" style="width: 100%" />
              </div>
              <div class="field">
                <label>容器内后端端口</label>
                <n-input-number v-model:value="form.container_internal_backend_port" :min="1" :max="65535" style="width: 100%" />
              </div>
              <div class="field">
                <label>容器内后端 jar 相对路径</label>
                <n-input v-model:value="form.container_jar_path" placeholder="backend/target/app.jar" />
              </div>
              <div class="field">
                <label>容器内前端 dist 相对路径</label>
                <n-input v-model:value="form.container_dist_path" placeholder="frontend/dist" />
              </div>
              <div class="field">
                <label>单容器内存上限（MB）</label>
                <n-input-number v-model:value="form.container_memory_mb" :min="128" :max="16384" style="width: 100%" />
              </div>
              <div class="field">
                <label>Redis Key 前缀模板</label>
                <n-input v-model:value="form.redis_key_prefix_template" placeholder="bugflow:ticket:{slug}:" />
              </div>
              <div class="field span2">
                <label>容器 JVM 参数</label>
                <n-input v-model:value="form.container_java_opts" class="mono-input" />
              </div>
              <div class="field">
                <label>容器访问 MySQL 地址</label>
                <n-input v-model:value="form.container_db_host" placeholder="例如 host.docker.internal 或宿主机局域网 IP" />
              </div>
              <div class="field">
                <label>MySQL 端口</label>
                <n-input-number v-model:value="form.container_db_port" :min="1" :max="65535" style="width: 100%" />
              </div>
              <div class="field">
                <label>MySQL 用户</label>
                <n-input v-model:value="form.container_db_user" />
              </div>
              <div class="field">
                <label>MySQL 密码</label>
                <n-input v-model:value="form.container_db_password" type="password" show-password-on="click" />
              </div>
              <div class="field">
                <label>容器访问 Redis 地址</label>
                <n-input v-model:value="form.container_redis_host" placeholder="例如 host.docker.internal 或宿主机局域网 IP" />
              </div>
              <div class="field">
                <label>Redis 端口</label>
                <n-input-number v-model:value="form.container_redis_port" :min="1" :max="65535" style="width: 100%" />
              </div>
              <div class="field span2">
                <label>前端构建命令（每行一个 argv 参数）</label>
                <n-input v-model:value="buildFrontendText" type="textarea" :autosize="{ minRows: 2, maxRows: 5 }" class="mono-input" />
              </div>
              <div class="field span2">
                <label>后端构建命令（每行一个 argv 参数）</label>
                <n-input v-model:value="buildBackendText" type="textarea" :autosize="{ minRows: 2, maxRows: 5 }" class="mono-input" />
              </div>
            </div>
          </div>
        </div>

        <!-- 项目与命令模板 -->
        <div v-show="activeSection === 'project'" class="section-stack">
          <div class="bf-card">
            <div class="bf-card-header">
              <div class="bf-card-title"><n-icon class="icon" :component="CodeSlashOutline" /> 项目与隔离工作区（热配置）</div>
              <n-button size="small" type="primary" secondary @click="router.push('/assistant')">
                <template #icon><n-icon :component="SparklesOutline" /></template>AI 辅助配置项目
              </n-button>
            </div>
            <div class="form-grid two">
              <div class="field span2">
                <label>项目根目录（绝对路径）</label>
                <n-input v-model:value="form.project_root" placeholder="/path/to/project" />
                <div class="hint">只读分析师读取该目录源码；Worker 的隔离 worktree 默认建在其 .worktrees/ 下。</div>
              </div>
              <div class="field span2">
                <label>参与合并/清理的子仓库目录名</label>
                <n-dynamic-tags v-model:value="form.project_repos" />
                <div class="hint">例如 backend / frontend；验收时仅合并有提交且存在 worktree 的子仓库。</div>
              </div>
              <div class="field">
                <label>Worktree 目录模板</label>
                <n-input v-model:value="form.worktree_dir_template" placeholder="{root}/.worktrees/{slug}" />
              </div>
              <div class="field">
                <label>验收材料目录模板（清理时保留）</label>
                <n-input v-model:value="form.evidence_dir_template" placeholder="{root}/.workflow/changes/{slug}" />
              </div>
              <div class="field">
                <label>分支前缀</label>
                <n-input v-model:value="form.worktree_branch_prefix" placeholder="feat/" />
              </div>
              <div class="field">
                <label>基线分支</label>
                <n-input v-model:value="form.base_branch" placeholder="master" />
              </div>
              <div class="field">
                <label>远端名</label>
                <n-input v-model:value="form.remote_name" placeholder="origin" />
              </div>
              <div class="field">
                <label>专属数据库名模板</label>
                <n-input v-model:value="form.database_name_template" placeholder="bugflow_{slug_underscored}" />
              </div>
              <div class="field">
                <label>提交信息模板</label>
                <n-input v-model:value="form.commit_message_template" placeholder="fix：{bugID} {bugTitle}" />
              </div>
            </div>
          </div>

          <div class="bf-card">
            <div class="bf-card-header">
              <div class="bf-card-title">项目适配器命令模板（每行一个参数，绝不经过 shell）</div>
            </div>
            <div class="placeholder-box">
              <div class="bf-label">可用占位符</div>
              <div class="placeholder-chips">
                <span v-for="p in placeholders" :key="p" class="bf-mono-chip">{{ p }}</span>
              </div>
              <div class="hint" style="margin-top: 8px">命令以参数数组直接 exec 执行，不做 shell 拼接；每行对应一个 argv 元素，占位符按字面替换。命令模板留空时使用平台内置通用适配器；配置后按项目实际脚本接口执行。</div>
            </div>
            <div class="cmd-grid">
              <div v-for="ck in cmdKeys" :key="ck.key" class="field cmd-field">
                <label>{{ ck.label }} <code class="mono">{{ ck.key }}</code></label>
                <n-input v-model:value="cmdText[ck.key]" type="textarea" :autosize="{ minRows: 2, maxRows: 6 }" class="mono-input" placeholder="每行一个参数，留空表示不执行" />
                <div class="hint">{{ ck.desc }}</div>
              </div>
            </div>
          </div>
        </div>

        <!-- 提交与提示词 -->
        <div v-show="activeSection === 'prompt'" class="section-stack">
          <div class="bf-card">
            <div class="bf-card-header">
              <div class="bf-card-title"><n-icon class="icon" :component="DocumentTextOutline" /> 提交模板与全局提示词（热配置）</div>
            </div>
            <div class="field">
              <label>提交信息模板</label>
              <n-input v-model:value="form.commit_message_template" placeholder="fix：{bugID} {bugTitle}" />
              <div class="hint">验收合并前会用该模板校验子仓库最新提交主题；支持 {bugID} 与 {bugTitle}。当前示例：<code class="mono">{{ (form.commit_message_template || '').replace('{bugID}', '10001').replace('{bugTitle}', '示例 Bug 标题') }}</code></div>
            </div>
            <div class="field" style="margin-top: 16px">
              <label>Worker 全局系统提示（追加到 Worker Profile 系统提示之后）</label>
              <n-input v-model:value="form.worker_system_prompt" type="textarea" :autosize="{ minRows: 8, maxRows: 18 }" />
              <div class="hint">包含资源隔离、端口/数据库/预览要求、提交信息格式、验收材料、needs_input 与最终 bugflow-result JSON 协议。</div>
            </div>
            <div class="field" style="margin-top: 16px">
              <label>分析师全局系统提示（追加到分析师 Profile 系统提示之后）</label>
              <n-input v-model:value="form.analyst_system_prompt" type="textarea" :autosize="{ minRows: 5, maxRows: 12 }" />
            </div>
            <div class="field" style="margin-top: 16px">
              <label>通知偏好</label>
              <div class="inline-switch">
                <n-switch v-model:value="form.browser_notification_default" />
                <span>新部署默认开启浏览器桌面通知（每台浏览器仍可单独开关）</span>
              </div>
            </div>
          </div>
        </div>

        <!-- 预览网络 -->
        <div v-show="activeSection === 'network'" class="section-stack">
          <div class="bf-card">
            <div class="bf-card-header">
              <div class="bf-card-title"><n-icon class="icon" :component="WifiOutline" /> 预览网络（热配置）</div>
            </div>
            <div class="form-grid two">
              <div class="field">
                <label>预览主机 IP / 主机名（留空自动探测局域网 IPv4）</label>
                <n-input v-model:value="form.preview_host" placeholder="例如 192.0.2.10；留空自动探测局域网 IP" />
                <div class="hint">禁止 localhost / 127.0.0.1；预览链接格式固定为 http://&lt;主机&gt;:&lt;预览端口&gt;。</div>
              </div>
              <div class="field">
                <label>优先网卡名（可选）</label>
                <n-input v-model:value="form.preview_interface" placeholder="例如 enp2s0；留空使用第一个私有 IPv4" />
                <div class="hint">当未手动指定预览主机时，从该网卡探测 IPv4 地址。</div>
              </div>
            </div>
            <n-alert type="info" :show-icon="true" style="margin-top: 14px">
              预览 URL 会在派发时写入工单并作为 Worker 的验收链接；Worker 结果块中的 preview_url 若为回环地址会被拒绝并回退到槽位预览地址。
            </n-alert>
          </div>
        </div>

        <!-- 账户与密码 -->
        <div v-show="activeSection === 'account'" class="section-stack">
          <div class="bf-card">
            <div class="bf-card-header">
              <div class="bf-card-title"><n-icon class="icon" :component="ShieldCheckmarkOutline" /> 管理员登录密码</div>
              <span class="bf-chip" :style="passwordSourceStyle">{{ passwordSourceLabel }}</span>
            </div>
            <div class="form-grid two">
              <div class="field span2">
                <label>当前密码</label>
                <n-input
                  v-model:value="passwordForm.current"
                  type="password"
                  show-password-on="click"
                  autocomplete="current-password"
                  placeholder="请输入当前登录密码"
                  @keyup.enter="changePassword"
                />
              </div>
              <div class="field">
                <label>新密码</label>
                <n-input
                  v-model:value="passwordForm.next"
                  type="password"
                  show-password-on="click"
                  autocomplete="new-password"
                  placeholder="至少 8 位，最多 72 字节"
                  @keyup.enter="changePassword"
                />
              </div>
              <div class="field">
                <label>确认新密码</label>
                <n-input
                  v-model:value="passwordForm.confirm"
                  type="password"
                  show-password-on="click"
                  autocomplete="new-password"
                  placeholder="再次输入新密码"
                  @keyup.enter="changePassword"
                />
              </div>
            </div>
            <div v-if="startup.admin_password_updated_at" class="bf-muted" style="margin-top: 10px">
              上次自定义更新：{{ formatTime(startup.admin_password_updated_at) }}{{ startup.admin_password_updated_by ? ' · ' + startup.admin_password_updated_by : '' }}
            </div>
            <n-alert v-if="passwordError" type="error" :show-icon="true" style="margin-top: 10px">{{ passwordError }}</n-alert>
            <div class="cookie-actions">
              <n-button type="primary" :loading="passwordSaving" @click="changePassword">保存新密码</n-button>
              <n-button secondary :disabled="passwordSaving" @click="clearPasswordForm">清空</n-button>
            </div>
            <n-alert type="info" :show-icon="true" style="margin-top: 14px">
              自定义密码保存在 SQLite（仅保存 bcrypt 散列），保存后立即生效并覆盖 config.yaml / password_file 中的默认密码，无需重启；修改后保留当前会话，其他已登录会话会自动失效。
              如忘记自定义密码，可在服务器执行 <code class="mono">./bin/bugflow reset-password -config config.yaml</code> 清除自定义密码并回退使用默认密码。
            </n-alert>
          </div>
        </div>

        <!-- 启动配置与审计 -->
        <div v-show="activeSection === 'startup'" class="section-stack">
          <div class="bf-card">
            <div class="bf-card-header">
              <div class="bf-card-title"><n-icon class="icon" :component="SettingsOutline" /> 启动配置（只读 · 修改后需重启生效）</div>
              <span class="bf-chip" style="background: rgba(245, 158, 11, 0.15); color: #d97706">重启生效</span>
            </div>
            <div class="startup-grid">
              <div v-for="row in startupRows" :key="row.label" class="startup-row">
                <div class="s-label">{{ row.label }}</div>
                <div class="s-value mono">{{ row.value || '—' }}</div>
                <div v-if="row.note" class="s-note">{{ row.note }}</div>
              </div>
            </div>
            <n-alert type="warning" :show-icon="true" style="margin-top: 14px">
              启动配置来自 config.yaml / 环境变量：监听地址、data_dir、SQLite 路径、Pi/OMP 默认可执行文件、管理员账号与默认密码散列、会话密钥与 TTL、日志级别。默认配置修改请编辑 config.yaml 并重启服务；自定义管理员密码可在「账户与密码」中设置，立即生效并覆盖默认密码。禅道认证 Cookie 在平台设置中独立安全存储，不落设置审计、不回传前端。
            </n-alert>
            <div class="reset-box">
              <div>
                <div class="reset-title">恢复默认热配置</div>
                <div class="hint">清空所有热配置修改并恢复出厂默认值（危险操作，需二次确认）。启动配置不受影响。</div>
              </div>
              <n-button type="error" secondary :loading="resetting" @click="resetDefaults">
                <template #icon><n-icon :component="TrashOutline" /></template>
                恢复默认
              </n-button>
            </div>
          </div>

          <div class="bf-card">
            <div class="bf-card-header">
              <div class="bf-card-title">设置审计记录</div>
              <span class="bf-muted">最近 {{ audit.length }} 条</span>
            </div>
            <div v-if="audit.length === 0" class="bf-empty"><div class="title">暂无审计记录</div></div>
            <div v-else class="table-scroll">
              <table class="data-table">
                <thead><tr><th>时间</th><th>配置项</th><th>动作</th><th>操作人</th><th>新值摘要</th></tr></thead>
                <tbody>
                  <tr v-for="a in audit" :key="a.id">
                    <td class="nowrap">{{ formatTime(a.created_at) }}</td>
                    <td class="mono">{{ a.key }}</td>
                    <td><span class="bf-chip soft">{{ a.action === 'reset' ? '恢复默认' : a.action === 'bootstrap' ? '初始化' : '修改' }}</span></td>
                    <td>{{ a.actor }}</td>
                    <td class="audit-val mono">{{ (a.new_value || '').slice(0, 160) }}{{ (a.new_value || '').length > 160 ? '…' : '' }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.dirty-pill {
  font-size: 11.5px;
  font-weight: 700;
  color: #d97706;
  background: rgba(245, 158, 11, 0.15);
  padding: 4px 10px;
  border-radius: 999px;
}
.header-actions {
  display: flex;
  gap: 10px;
}
.center-spin {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 32px;
  color: var(--bf-text-3);
}
.settings-layout {
  display: grid;
  grid-template-columns: 264px minmax(0, 1fr);
  gap: 18px;
  align-items: start;
}
.settings-nav {
  padding: 10px;
  position: sticky;
  top: 86px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.nav-row {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  width: 100%;
  padding: 10px 11px;
  border: 0;
  background: transparent;
  border-radius: 11px;
  cursor: pointer;
  text-align: left;
  color: var(--bf-text-2);
  font-family: inherit;
  transition: background 0.13s ease, color 0.13s ease;
}
.nav-row:hover {
  background: var(--bf-surface-2);
}
.nav-row.active {
  background: var(--bf-primary-soft);
  color: var(--bf-primary);
}
.nav-label {
  font-size: 13px;
  font-weight: 700;
}
.nav-desc {
  font-size: 11px;
  color: var(--bf-text-3);
  margin-top: 2px;
  line-height: 1.4;
}
.cookie-actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  margin-top: 10px;
}
.save-mini {
  margin-top: 8px;
  padding: 10px 4px 4px;
  border-top: 1px solid var(--bf-border);
}
.section-stack {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.form-grid.two {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}
.span2 {
  grid-column: 1 / -1;
}
.field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.field label {
  font-size: 12.5px;
  font-weight: 700;
  color: var(--bf-text-2);
}
.field label code {
  font-size: 11px;
  font-weight: 500;
  color: var(--bf-text-3);
  background: var(--bf-surface-3);
  padding: 1px 5px;
  border-radius: 5px;
}
.hint {
  font-size: 11.5px;
  color: var(--bf-text-3);
  line-height: 1.5;
}
.hint code {
  background: var(--bf-surface-3);
  padding: 1px 5px;
  border-radius: 5px;
  color: var(--bf-primary);
}
.inline-switch {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 13px;
  color: var(--bf-text-2);
  min-height: 34px;
}
.readonly-value {
  font-size: 12px;
  background: var(--bf-surface-2);
  border: 1px dashed var(--bf-border-strong);
  border-radius: 10px;
  padding: 8px 11px;
  color: var(--bf-text-2);
  word-break: break-all;
}
.sync-overview {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}
.sync-stat {
  background: var(--bf-surface-2);
  border-radius: 12px;
  padding: 11px 13px;
}
.sync-stat-val {
  font-size: 14px;
  font-weight: 700;
  margin: 4px 0 3px;
  color: var(--bf-text);
}
.table-scroll {
  overflow-x: auto;
}
.data-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12.5px;
}
.data-table th {
  text-align: left;
  font-size: 11.5px;
  color: var(--bf-text-3);
  font-weight: 700;
  padding: 9px 10px;
  border-bottom: 1px solid var(--bf-border);
  white-space: nowrap;
}
.data-table td {
  padding: 9px 10px;
  border-bottom: 1px solid var(--bf-border);
  vertical-align: top;
}
.data-table tr:last-child td {
  border-bottom: 0;
}
.nowrap {
  white-space: nowrap;
}
.err-cell {
  max-width: 380px;
  word-break: break-word;
  color: var(--bf-text-2);
}
.audit-val {
  max-width: 420px;
  word-break: break-all;
  font-size: 11.5px;
  color: var(--bf-text-3);
}
.slot-edit-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.slot-edit-row {
  display: flex;
  align-items: flex-end;
  gap: 12px;
  background: var(--bf-surface-2);
  border-radius: 12px;
  padding: 11px 12px;
  flex-wrap: wrap;
}
.slot-id-box {
  width: 42px;
  height: 42px;
  border-radius: 11px;
  display: grid;
  place-items: center;
  font-weight: 800;
  font-size: 17px;
  color: var(--bf-primary);
  background: var(--bf-primary-soft);
  flex-shrink: 0;
}
.slot-field {
  flex: 1;
  min-width: 130px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.slot-field label {
  font-size: 11.5px;
  color: var(--bf-text-3);
  font-weight: 600;
}
.switch-field {
  flex: 0 0 70px;
  min-width: 70px;
}
.placeholder-box {
  background: var(--bf-surface-2);
  border-radius: 12px;
  padding: 12px 14px;
  margin-bottom: 14px;
}
.placeholder-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 6px;
}
.cmd-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}
.cmd-field {
  min-width: 0;
}
.mono-input :deep(textarea) {
  font-family: 'JetBrains Mono', Menlo, Consolas, monospace;
  font-size: 12px;
  line-height: 1.55;
}
.startup-grid {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.startup-row {
  display: grid;
  grid-template-columns: 180px minmax(0, 1fr);
  gap: 10px;
  padding: 9px 4px;
  border-bottom: 1px dashed var(--bf-border);
  align-items: baseline;
}
.startup-row:last-child {
  border-bottom: 0;
}
.s-label {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--bf-text-2);
}
.s-value {
  font-size: 12.5px;
  color: var(--bf-text);
  word-break: break-all;
}
.s-note {
  grid-column: 2;
  font-size: 11.5px;
  color: var(--bf-text-3);
  margin-top: -4px;
}
.reset-box {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  margin-top: 16px;
  padding: 14px 16px;
  border: 1px solid rgba(239, 68, 68, 0.25);
  background: rgba(239, 68, 68, 0.05);
  border-radius: 13px;
  flex-wrap: wrap;
}
.reset-title {
  font-size: 13px;
  font-weight: 700;
  color: #dc2626;
  margin-bottom: 3px;
}
@media (max-width: 1040px) {
  .settings-layout {
    grid-template-columns: 1fr;
  }
  .settings-nav {
    position: static;
    flex-direction: row;
    flex-wrap: wrap;
  }
  .nav-row {
    width: auto;
    flex: 1 1 150px;
  }
  .nav-desc {
    display: none;
  }
  .save-mini {
    width: 100%;
    border-top: 0;
  }
}
@media (max-width: 760px) {
  .form-grid.two,
  .cmd-grid,
  .sync-overview {
    grid-template-columns: 1fr;
  }
  .startup-row {
    grid-template-columns: 1fr;
  }
  .s-note {
    grid-column: 1;
  }
}
</style>
