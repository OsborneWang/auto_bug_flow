<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import {
  NButton, NIcon, NInput, NSelect, NSwitch, NModal, NAlert, NSpin, NCard, NAutoComplete, NInputNumber, NPopconfirm,
} from 'naive-ui'
import {
  AddOutline,
  CreateOutline,
  CopyOutline,
  TrashOutline,
  CheckmarkCircleOutline,
  CloseCircleOutline,
  FlashOutline,
  ShieldCheckmarkOutline,
  PlayOutline,
  StopOutline,
  TimeOutline,
  HardwareChipOutline,
  RefreshOutline,
  StarOutline,
} from '@vicons/ionicons5'
import { useDialog, useMessage } from 'naive-ui'
import EmptyState from '@/components/EmptyState.vue'
import { api, ApiError } from '@/api/client'
import { useAppStore } from '@/stores/app'
import type { Profile } from '@/types'
import { formatTime, relativeTime } from '@/utils/format'

const app = useAppStore()
const dialog = useDialog()
const message = useMessage()

const loading = ref(true)
const refreshing = ref(false)
const errorMsg = ref('')
const items = ref<Profile[]>([])
const runtimes = ref<any[]>([])

const toolOptions = ['read', 'bash', 'edit', 'write', 'grep', 'find', 'ls']
const thinkingOptions = ['off', 'minimal', 'low', 'medium', 'high', 'xhigh', 'max'].map((v) => ({ label: v, value: v }))
const roleOptions = [
  { label: '分析师（analyst）', value: 'analyst' },
  { label: 'Worker（worker）', value: 'worker' },
]
const runtimeOptions = [
  { label: 'Pi（pi）', value: 'pi' },
  { label: 'OMP（omp）', value: 'omp' },
]
const modelOptions = [
  'openai/gpt-4.1-mini',
  'openai/gpt-4.1',
  'anthropic/claude-sonnet-4-20250514',
  'google/gemini-2.5-pro',
].map((v) => ({ label: v, value: v }))

async function load(silent = false) {
  if (!silent) loading.value = true
  else refreshing.value = true
  errorMsg.value = ''
  try {
    const res = await api<any>('/profiles')
    items.value = res.items || []
    runtimes.value = res.runtimes || []
  } catch (e) {
    errorMsg.value = e instanceof ApiError ? e.message : '加载 Agent Profile 失败'
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

// ---- edit modal ----
const editOpen = ref(false)
const editId = ref<number | null>(null)
const saving = ref(false)
const formError = ref('')
const form = reactive({
  name: '',
  role: 'worker' as 'analyst' | 'worker',
  runtime: 'pi' as 'pi' | 'omp',
  executable: '',
  model: 'openai/gpt-4.1-mini',
  thinking: 'max',
  tools: 'read,bash,edit,write,grep,find,ls',
  system_prompt: '',
  append_prompt: '',
  extraArgsText: '',
  enabled: true,
  is_default: false,
})

const formToolList = computed(() => form.tools.split(',').map((s) => s.trim()).filter(Boolean))
function toggleTool(tool: string) {
  const set = new Set(formToolList.value)
  if (set.has(tool)) set.delete(tool)
  else set.add(tool)
  form.tools = Array.from(set).join(',')
}
function toolActive(tool: string) {
  return formToolList.value.includes(tool)
}

function openCreate() {
  editId.value = null
  formError.value = ''
  Object.assign(form, {
    name: '',
    role: 'worker',
    runtime: 'pi',
    executable: '',
    model: 'openai/gpt-4.1-mini',
    thinking: 'max',
    tools: 'read,bash,edit,write,grep,find,ls',
    system_prompt: '',
    append_prompt: '',
    extraArgsText: '',
    enabled: true,
    is_default: false,
  })
  editOpen.value = true
}

function openEdit(p: Profile) {
  editId.value = p.id
  formError.value = ''
  Object.assign(form, {
    name: p.name,
    role: p.role,
    runtime: p.runtime,
    executable: p.executable || '',
    model: p.model,
    thinking: p.thinking,
    tools: p.tools || '',
    system_prompt: p.system_prompt || '',
    append_prompt: p.append_prompt || '',
    extraArgsText: (p.extra_args || []).join('\n'),
    enabled: p.enabled,
    is_default: p.is_default,
  })
  editOpen.value = true
}

async function saveProfile() {
  if (saving.value) return
  formError.value = ''
  const extraArgs = form.extraArgsText
    .split('\n')
    .map((s) => s.trim())
    .filter(Boolean)
  const payload = {
    name: form.name.trim(),
    role: form.role,
    runtime: form.runtime,
    executable: form.executable.trim(),
    model: form.model.trim(),
    thinking: form.thinking,
    tools: form.tools.trim(),
    system_prompt: form.system_prompt,
    append_prompt: form.append_prompt,
    extra_args: extraArgs,
    enabled: form.enabled,
    is_default: form.is_default,
  }
  saving.value = true
  try {
    if (editId.value) {
      await api(`/profiles/${editId.value}`, { method: 'PUT', body: payload })
      message.success('Profile 已保存，版本号 +1')
    } else {
      await api('/profiles', { method: 'POST', body: payload })
      message.success('Profile 已创建')
    }
    editOpen.value = false
    await load(true)
  } catch (e) {
    formError.value = e instanceof ApiError ? e.message : '保存失败'
  } finally {
    saving.value = false
  }
}

// ---- validation ----
const validateOpen = ref(false)
const validateLoading = ref(false)
const validateTarget = ref<Profile | null>(null)
const validateResult = ref<any>(null)

async function runValidate(p: Profile) {
  validateTarget.value = p
  validateResult.value = null
  validateOpen.value = true
  validateLoading.value = true
  try {
    const res = await api<any>(`/profiles/${p.id}/validate`, { method: 'POST', body: {} })
    validateResult.value = res.result
  } catch (e) {
    validateResult.value = { ok: false, message: e instanceof ApiError ? e.message : '校验请求失败', checks: [] }
  } finally {
    validateLoading.value = false
  }
}

// ---- versions ----
const versionsOpen = ref(false)
const versionsLoading = ref(false)
const versionsTarget = ref<Profile | null>(null)
const versionItems = ref<any[]>([])
const expandedVersion = ref<number | null>(null)

async function openVersions(p: Profile) {
  versionsTarget.value = p
  versionsOpen.value = true
  versionsLoading.value = true
  versionItems.value = []
  expandedVersion.value = null
  try {
    const res = await api<any>(`/profiles/${p.id}/versions`)
    versionItems.value = res.items || []
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '加载版本历史失败')
  } finally {
    versionsLoading.value = false
  }
}

function prettySnapshot(raw: string): string {
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
}

function snapshotSummary(raw: string) {
  try {
    const s = JSON.parse(raw)
    return `${s.model || ''} · 思考 ${s.thinking || ''} · ${s.role || ''} / ${s.runtime || ''}`
  } catch {
    return ''
  }
}

async function setDefault(p: Profile) {
  try {
    await api(`/profiles/${p.id}/default`, { method: 'POST', body: {} })
    message.success(`已将「${p.name}」设为 ${p.role === 'analyst' ? '分析师' : 'Worker'} 默认 Profile`)
    await load(true)
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '设置默认失败')
  }
}

async function toggleEnabled(p: Profile, enabled: boolean) {
  try {
    await api(`/profiles/${p.id}/enabled`, { method: 'POST', body: { enabled } })
    message.success(enabled ? '已启用' : '已停用')
    await load(true)
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '操作失败')
  }
}

async function duplicateProfile(p: Profile) {
  try {
    const res = await api<any>(`/profiles/${p.id}/duplicate`, { method: 'POST', body: {} })
    message.success(`已复制为「${res.profile?.name || '副本'}」`)
    await load(true)
    if (res.profile) openEdit(res.profile)
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '复制失败')
  }
}

function removeProfile(p: Profile) {
  dialog.warning({
    title: '删除 Profile',
    content: `确定删除「${p.name}」吗？被运行记录引用的 Profile 或默认 Profile 将无法删除。`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await api(`/profiles/${p.id}`, { method: 'DELETE', body: {} })
        message.success('已删除')
        await load(true)
      } catch (e) {
        message.error(e instanceof ApiError ? e.message : '删除失败')
      }
    },
  })
}

function runtimeInfo(name: string) {
  return runtimes.value.find((r) => r.name === name)
}

let offEvent: (() => void) | null = null
onMounted(async () => {
  await load()
  offEvent = app.onEvent((ev) => {
    if (ev.type === 'profile.updated') load(true)
  })
})
watch(
  () => app.profileRevision,
  () => load(true),
)
onBeforeUnmount(() => offEvent?.())
</script>

<template>
  <div class="page-wrap">
    <div class="page-header">
      <div>
        <h1 class="page-title">Agent 管理</h1>
        <p class="page-subtitle">管理分析师与 Worker 的 Runtime Profile（Pi / OMP）；保存即版本 +1 并写入历史，运行时会冻结 Profile 快照并强制核验模型与思考等级。</p>
      </div>
      <div class="header-actions">
        <n-button secondary :loading="refreshing" @click="load(true)">
          <template #icon><n-icon :component="RefreshOutline" /></template>
          刷新
        </n-button>
        <n-button type="primary" @click="openCreate">
          <template #icon><n-icon :component="AddOutline" /></template>
          新建 Profile
        </n-button>
      </div>
    </div>

    <div class="runtime-strip">
      <div v-for="rt in runtimes" :key="rt.name" class="bf-card tight runtime-card" :class="{ down: !rt.availability?.available }">
        <div class="rt-icon" :style="{ background: rt.availability?.available ? 'rgba(16,185,129,.14)' : 'rgba(239,68,68,.12)', color: rt.availability?.available ? '#10b981' : '#ef4444' }">
          <n-icon :component="HardwareChipOutline" :size="20" />
        </div>
        <div class="rt-body">
          <div class="rt-name">
            {{ rt.name.toUpperCase() }}
            <span class="bf-chip" :style="{ background: rt.availability?.available ? 'rgba(16,185,129,.14)' : 'rgba(239,68,68,.12)', color: rt.availability?.available ? '#10b981' : '#ef4444' }">
              {{ rt.availability?.available ? '可用' + (rt.availability?.version ? ' · ' + rt.availability.version : '') : '不可用' }}
            </span>
          </div>
          <div class="rt-path mono">{{ rt.executable }}</div>
          <div v-if="!rt.availability?.available" class="rt-reason">{{ rt.availability?.reason || '二进制不可用' }}</div>
        </div>
      </div>
    </div>

    <n-alert v-if="errorMsg" type="error">{{ errorMsg }} <n-button text type="primary" @click="load()">重试</n-button></n-alert>

    <div v-if="loading" class="profile-grid">
      <div v-for="i in 3" :key="i" class="bf-card profile-card skeleton"><n-spin size="small" /></div>
    </div>
    <div v-else-if="items.length === 0" class="bf-card">
      <EmptyState emoji="🤖" title="还没有 Agent Profile" desc="创建第一个 Profile 来驱动分析师或 Worker；默认会预置分析师（Pi）、Worker（Pi）与 OMP Profile。">
        <n-button type="primary" @click="openCreate">新建 Profile</n-button>
      </EmptyState>
    </div>
    <div v-else class="profile-grid">
      <div v-for="p in items" :key="p.id" class="bf-card profile-card" :class="{ disabled: !p.enabled, default: p.is_default }">
        <div class="pc-head">
          <div class="pc-title-wrap">
            <div class="pc-name">{{ p.name }}</div>
            <div class="pc-tags">
              <span class="bf-chip" :style="{ background: p.role === 'analyst' ? 'rgba(139,92,246,.15)' : 'rgba(20,184,166,.15)', color: p.role === 'analyst' ? '#8b5cf6' : '#0d9488' }">{{ p.role === 'analyst' ? '分析师' : 'Worker' }}</span>
              <span class="bf-chip soft">{{ p.runtime }}</span>
              <span v-if="p.is_default" class="bf-chip" style="background: rgba(245, 158, 11, 0.16); color: #d97706">★ 默认</span>
              <span v-if="!p.enabled" class="bf-chip soft">已停用</span>
              <span class="bf-chip soft">v{{ p.current_version }}</span>
            </div>
          </div>
          <span class="avail-badge" :class="{ ok: p.availability?.available, bad: !p.availability?.available }" :title="p.availability?.reason || p.availability?.path || ''">
            <span class="bf-dot" :style="{ background: p.availability?.available ? '#10b981' : '#ef4444' }" />
            {{ p.availability?.available ? '可用' : '不可用' }}
          </span>
        </div>

        <div v-if="p.availability && !p.availability.available" class="pc-down">{{ p.availability.reason }}</div>

        <div class="pc-model-row">
          <div class="model-box">
            <div class="bf-label">模型 ID</div>
            <div class="mono model-id">{{ p.model }}</div>
          </div>
          <div class="thinking-box">
            <div class="bf-label">思考等级</div>
            <div class="thinking-val">{{ p.thinking }}</div>
          </div>
        </div>

        <div class="pc-tools">
          <span class="bf-label">工具白名单</span>
          <div class="tool-chips">
            <span v-for="t in (p.tools || '').split(',').map((x) => x.trim()).filter(Boolean)" :key="t" class="bf-mono-chip">{{ t }}</span>
            <span v-if="!p.tools" class="bf-muted">未限制</span>
          </div>
        </div>

        <div class="pc-prompt">{{ p.system_prompt || '（未设置系统提示）' }}</div>

        <div class="pc-phone-row">
          <span class="mono small">{{ p.executable || '使用默认可执行文件' }}</span>
          <span class="bf-muted">更新于 {{ relativeTime(p.updated_at) }}</span>
        </div>

        <div class="pc-actions">
          <n-button size="small" secondary type="primary" @click="openEdit(p)">
            <template #icon><n-icon :component="CreateOutline" /></template>编辑
          </n-button>
          <n-button size="small" secondary @click="runValidate(p)">
            <template #icon><n-icon :component="ShieldCheckmarkOutline" /></template>校验
          </n-button>
          <n-button v-if="!p.is_default && p.enabled" size="small" secondary @click="setDefault(p)">
            <template #icon><n-icon :component="StarOutline" /></template>设为默认
          </n-button>
          <n-button size="small" secondary @click="toggleEnabled(p, !p.enabled)">
            <template #icon><n-icon :component="p.enabled ? StopOutline : PlayOutline" /></template>{{ p.enabled ? '停用' : '启用' }}
          </n-button>
          <n-button size="small" quaternary @click="duplicateProfile(p)">
            <template #icon><n-icon :component="CopyOutline" /></template>复制
          </n-button>
          <n-button size="small" quaternary @click="openVersions(p)">
            <template #icon><n-icon :component="TimeOutline" /></template>版本
          </n-button>
          <n-button size="small" quaternary type="error" :disabled="p.is_default" @click="removeProfile(p)">
            <template #icon><n-icon :component="TrashOutline" /></template>删除
          </n-button>
        </div>
        <div v-if="p.is_default" class="default-note">默认 Profile 不能停用或删除；请先将其他 Profile 设为默认。</div>
      </div>
    </div>

    <!-- edit modal -->
    <n-modal v-model:show="editOpen" preset="card" :title="editId ? '编辑 Profile' : '新建 Profile'" style="width: min(760px, 94vw)" :bordered="false">
      <div class="edit-form">
        <n-alert v-if="formError" type="error" closable @close="formError = ''">{{ formError }}</n-alert>
        <div class="form-grid two">
          <div class="field">
            <label>名称</label>
            <n-input v-model:value="form.name" placeholder="如：Worker（Pi）" />
          </div>
          <div class="field">
            <label>角色</label>
            <n-select v-model:value="form.role" :options="roleOptions" />
          </div>
          <div class="field">
            <label>Runtime</label>
            <n-select v-model:value="form.runtime" :options="runtimeOptions" />
            <div class="hint">{{ form.runtime === 'pi' ? 'Pi JSON 模式，严格核验模型/思考等级' : 'OMP 适配器（本机可用性见上方状态）' }}</div>
          </div>
          <div class="field">
            <label>可执行文件路径（留空使用启动配置默认值）</label>
            <n-input v-model:value="form.executable" placeholder="例如 pi 或 /usr/local/bin/pi" />
          </div>
          <div class="field">
            <label>模型 ID（provider/model）</label>
            <n-auto-complete v-model:value="form.model" :options="modelOptions" placeholder="openai/gpt-4.1-mini" clearable />
          </div>
          <div class="field">
            <label>思考等级</label>
            <n-select v-model:value="form.thinking" :options="thinkingOptions" />
            <div class="hint">默认必须为 max；运行后若无法确认该等级会 fail closed。</div>
          </div>
        </div>

        <div class="field">
          <label>工具白名单（逗号分隔；可点击快速切换）</label>
          <n-input v-model:value="form.tools" placeholder="read,bash,edit,write,grep,find,ls" />
          <div class="quick-tools">
            <button v-for="t in toolOptions" :key="t" type="button" class="tool-toggle" :class="{ on: toolActive(t) }" @click="toggleTool(t)">{{ t }}</button>
          </div>
          <div class="hint">分析师只读建议：read,grep,find,ls；Worker 完整编码：read,bash,edit,write,grep,find,ls。</div>
        </div>

        <div class="field">
          <label>系统提示（--system-prompt）</label>
          <n-input v-model:value="form.system_prompt" type="textarea" :autosize="{ minRows: 4, maxRows: 9 }" placeholder="描述该 Profile 的角色、约束与回复要求" />
        </div>
        <div class="field">
          <label>追加提示（--append-system-prompt）</label>
          <n-input v-model:value="form.append_prompt" type="textarea" :autosize="{ minRows: 2, maxRows: 5 }" placeholder="可选，追加到系统提示末尾" />
        </div>
        <div class="field">
          <label>额外启动参数（每行一个参数，原样追加到 CLI 命令行）</label>
          <n-input v-model:value="form.extraArgsText" type="textarea" :autosize="{ minRows: 2, maxRows: 5 }" placeholder="例如：&#10;--max-time&#10;3600" />
        </div>
        <div class="switch-row">
          <div class="switch-item">
            <span>启用 Profile</span>
            <n-switch v-model:value="form.enabled" />
          </div>
          <div class="switch-item">
            <span>设为该角色默认 Profile</span>
            <n-switch v-model:value="form.is_default" />
          </div>
        </div>
      </div>
      <template #footer>
        <div class="modal-footer">
          <n-button @click="editOpen = false">取消</n-button>
          <n-button type="primary" :loading="saving" @click="saveProfile">{{ editId ? '保存（版本 +1）' : '创建 Profile' }}</n-button>
        </div>
      </template>
    </n-modal>

    <!-- validation modal -->
    <n-modal v-model:show="validateOpen" preset="card" :title="`环境与模型校验 · ${validateTarget?.name || ''}`" style="width: min(620px, 94vw)" :bordered="false">
      <div v-if="validateLoading" class="center-spin"><n-spin /> 正在校验可执行文件与模型列表…</div>
      <div v-else-if="validateResult">
        <div class="val-hero" :class="{ ok: validateResult.ok, bad: !validateResult.ok }">
          <n-icon :component="validateResult.ok ? CheckmarkCircleOutline : CloseCircleOutline" :size="34" />
          <div>
            <div class="val-title">{{ validateResult.ok ? '校验通过' : '校验失败' }}</div>
            <div class="val-msg">{{ validateResult.message }}</div>
          </div>
        </div>
        <div class="val-meta">
          <div class="bf-kv"><span class="k">Runtime</span><span class="v">{{ validateResult.runtime }}</span></div>
          <div class="bf-kv"><span class="k">版本</span><span class="v">{{ validateResult.version || '—' }}</span></div>
          <div class="bf-kv"><span class="k">模型</span><span class="v mono">{{ validateResult.model }}</span></div>
          <div class="bf-kv"><span class="k">思考等级</span><span class="v">{{ validateResult.thinking }}</span></div>
        </div>
        <div class="val-checks">
          <div v-for="c in validateResult.checks || []" :key="c.name" class="check-row" :class="{ bad: !c.ok }">
            <n-icon :component="c.ok ? CheckmarkCircleOutline : CloseCircleOutline" :size="17" />
            <span class="c-name">{{ c.name }}</span>
            <span class="c-detail">{{ c.detail }}</span>
          </div>
        </div>
        <div class="val-exec mono">{{ validateResult.executable }}</div>
      </div>
      <template #footer>
        <div class="modal-footer">
          <n-button @click="validateOpen = false">关闭</n-button>
          <n-button type="primary" :disabled="!validateTarget || validateLoading" @click="validateTarget && runValidate(validateTarget)">重新校验</n-button>
        </div>
      </template>
    </n-modal>

    <!-- versions modal -->
    <n-modal v-model:show="versionsOpen" preset="card" :title="`版本历史 · ${versionsTarget?.name || ''}`" style="width: min(680px, 94vw)" :bordered="false">
      <div v-if="versionsLoading" class="center-spin"><n-spin /> 加载中…</div>
      <div v-else-if="versionItems.length === 0" class="bf-empty"><div class="title">暂无版本记录</div></div>
      <div v-else class="version-list">
        <div v-for="v in versionItems" :key="v.id" class="version-item">
          <div class="v-head" @click="expandedVersion = expandedVersion === v.version ? null : v.version">
            <span class="v-num">v{{ v.version }}</span>
            <div class="v-meta">
              <div class="v-time">{{ formatTime(v.created_at) }} · {{ v.created_by }}</div>
              <div class="bf-muted">{{ snapshotSummary(v.snapshot) }}</div>
            </div>
            <span class="v-toggle">{{ expandedVersion === v.version ? '收起' : '查看快照' }}</span>
          </div>
          <pre v-if="expandedVersion === v.version" class="v-snapshot">{{ prettySnapshot(v.snapshot) }}</pre>
        </div>
      </div>
    </n-modal>
  </div>
</template>

<style scoped>
.header-actions {
  display: flex;
  gap: 10px;
}
.runtime-strip {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
  gap: 14px;
}
.runtime-card {
  display: flex;
  gap: 12px;
  align-items: flex-start;
}
.runtime-card.down {
  border-color: rgba(239, 68, 68, 0.3);
}
.rt-icon {
  width: 40px;
  height: 40px;
  border-radius: 12px;
  display: grid;
  place-items: center;
  flex-shrink: 0;
}
.rt-name {
  display: flex;
  align-items: center;
  gap: 8px;
  font-weight: 700;
  font-size: 13.5px;
}
.rt-path {
  font-size: 11.5px;
  color: var(--bf-text-3);
  margin-top: 4px;
  word-break: break-all;
}
.rt-reason {
  font-size: 12px;
  color: #dc2626;
  margin-top: 4px;
}
.profile-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(360px, 1fr));
  gap: 16px;
}
.profile-card {
  display: flex;
  flex-direction: column;
  gap: 12px;
  border-left: 3px solid transparent;
  padding: 18px 18px 14px;
}
.profile-card.default {
  border-left-color: #f59e0b;
  box-shadow: 0 8px 30px rgba(245, 158, 11, 0.1);
}
.profile-card.disabled {
  opacity: 0.68;
}
.profile-card.skeleton {
  display: grid;
  place-items: center;
  min-height: 220px;
}
.pc-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 8px;
}
.pc-name {
  font-size: 16px;
  font-weight: 800;
  color: var(--bf-text);
  letter-spacing: -0.01em;
}
.pc-tags {
  display: flex;
  gap: 5px;
  flex-wrap: wrap;
  margin-top: 7px;
}
.avail-badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 11.5px;
  font-weight: 700;
  padding: 4px 9px;
  border-radius: 999px;
  white-space: nowrap;
}
.avail-badge.ok {
  background: rgba(16, 185, 129, 0.13);
  color: #059669;
}
.avail-badge.bad {
  background: rgba(239, 68, 68, 0.12);
  color: #dc2626;
}
.pc-down {
  font-size: 12px;
  color: #dc2626;
  background: rgba(239, 68, 68, 0.07);
  border-radius: 9px;
  padding: 7px 10px;
}
.pc-model-row {
  display: flex;
  gap: 10px;
}
.model-box {
  flex: 1;
  min-width: 0;
  background: var(--bf-surface-2);
  border-radius: 11px;
  padding: 8px 11px;
}
.model-id {
  font-size: 12px;
  font-weight: 600;
  color: var(--bf-text);
  margin-top: 3px;
  word-break: break-all;
}
.thinking-box {
  width: 92px;
  background: var(--bf-surface-2);
  border-radius: 11px;
  padding: 8px 11px;
}
.thinking-val {
  font-size: 15px;
  font-weight: 800;
  color: var(--bf-primary);
  margin-top: 2px;
}
.pc-tools .tool-chips {
  display: flex;
  gap: 5px;
  flex-wrap: wrap;
  margin-top: 5px;
}
.pc-prompt {
  font-size: 12.5px;
  line-height: 1.6;
  color: var(--bf-text-2);
  background: var(--bf-surface-2);
  border-radius: 11px;
  padding: 9px 11px;
  max-height: 4.8em;
  overflow: hidden;
  white-space: pre-wrap;
  position: relative;
}
.pc-phone-row {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}
.small {
  font-size: 11px;
  color: var(--bf-text-3);
  word-break: break-all;
}
.pc-actions {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
  padding-top: 10px;
  border-top: 1px dashed var(--bf-border);
}
.default-note {
  font-size: 11px;
  color: var(--bf-text-3);
}
.edit-form {
  display: flex;
  flex-direction: column;
  gap: 13px;
  max-height: 68vh;
  overflow-y: auto;
  padding-right: 4px;
}
.form-grid.two {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 13px;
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
.hint {
  font-size: 11.5px;
  color: var(--bf-text-3);
  line-height: 1.45;
}
.quick-tools {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
}
.tool-toggle {
  border: 1px solid var(--bf-border-strong);
  background: var(--bf-surface-2);
  color: var(--bf-text-2);
  padding: 3px 10px;
  border-radius: 999px;
  font-size: 11.5px;
  font-weight: 600;
  cursor: pointer;
  font-family: 'JetBrains Mono', Menlo, monospace;
}
.tool-toggle.on {
  background: var(--bf-primary-soft);
  border-color: var(--bf-primary);
  color: var(--bf-primary);
}
.switch-row {
  display: flex;
  gap: 26px;
  flex-wrap: wrap;
  padding-top: 4px;
}
.switch-item {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 13px;
  color: var(--bf-text-2);
  font-weight: 600;
}
.modal-footer {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
}
.center-spin {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 28px;
  color: var(--bf-text-3);
}
.val-hero {
  display: flex;
  gap: 12px;
  align-items: center;
  padding: 14px 16px;
  border-radius: 13px;
  margin-bottom: 14px;
}
.val-hero.ok {
  background: rgba(16, 185, 129, 0.1);
  color: #059669;
}
.val-hero.bad {
  background: rgba(239, 68, 68, 0.09);
  color: #dc2626;
}
.val-title {
  font-size: 15px;
  font-weight: 800;
}
.val-msg {
  font-size: 12.5px;
  opacity: 0.9;
  margin-top: 2px;
}
.val-meta {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
  margin-bottom: 12px;
}
.val-checks {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.check-row {
  display: flex;
  align-items: flex-start;
  gap: 7px;
  font-size: 12.5px;
  color: var(--bf-text-2);
  background: var(--bf-surface-2);
  border-radius: 9px;
  padding: 7px 10px;
}
.check-row.bad {
  background: rgba(239, 68, 68, 0.07);
  color: #dc2626;
}
.c-name {
  font-weight: 700;
  flex-shrink: 0;
  font-family: 'JetBrains Mono', Menlo, monospace;
  font-size: 11.5px;
  padding-top: 1px;
}
.c-detail {
  flex: 1;
  word-break: break-word;
}
.val-exec {
  margin-top: 12px;
  font-size: 11.5px;
  color: var(--bf-text-3);
  word-break: break-all;
}
.version-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-height: 62vh;
  overflow-y: auto;
}
.version-item {
  border: 1px solid var(--bf-border);
  border-radius: 11px;
  overflow: hidden;
}
.v-head {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 12px;
  cursor: pointer;
}
.v-head:hover {
  background: var(--bf-surface-2);
}
.v-num {
  font-weight: 800;
  font-size: 13px;
  color: var(--bf-primary);
  background: var(--bf-primary-soft);
  padding: 3px 9px;
  border-radius: 8px;
}
.v-meta {
  flex: 1;
  min-width: 0;
}
.v-time {
  font-size: 12px;
  font-weight: 600;
  color: var(--bf-text);
}
.v-toggle {
  font-size: 11.5px;
  color: var(--bf-primary);
  font-weight: 600;
}
.v-snapshot {
  margin: 0;
  padding: 12px 14px;
  background: var(--bf-code-bg);
  color: #dbe4f5;
  font-size: 11.5px;
  line-height: 1.55;
  overflow-x: auto;
  max-height: 260px;
}
@media (max-width: 720px) {
  .profile-grid {
    grid-template-columns: 1fr;
  }
  .form-grid.two {
    grid-template-columns: 1fr;
  }
}
</style>
