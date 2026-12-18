<script setup lang="ts">
import { computed, ref } from 'vue'
import { NButton, NIcon, NAlert, NSpin } from 'naive-ui'
import {
  ChevronDownOutline,
  ChevronForwardOutline,
  CheckmarkCircleOutline,
  CloseCircleOutline,
  DocumentTextOutline,
  OpenOutline,
  ShieldCheckmarkOutline,
  WarningOutline,
  TerminalOutline,
} from '@vicons/ionicons5'
import LiveRunPanel from './LiveRunPanel.vue'
import type { Run, LiveState } from '@/types'
import { roleLabel, runKindLabel, runStatusLabel, runStatusColor, formatDuration, formatTime, runStatusColor as colorOf } from '@/utils/format'
import { assetUrl } from '@/api/client'

const props = defineProps<{ run: Run; live?: LiveState; defaultOpen?: boolean }>()
const emit = defineEmits<{ (e: 'logs', run: Run): void }>()

const expanded = ref(!!props.defaultOpen)
const active = computed(() => props.run.status === 'running' || props.run.status === 'starting')
const ver = computed(() => props.run.verification)
const result = computed(() => props.run.result)

function sessionUrl() {
  return assetUrl(`/runs/${props.run.id}/session`)
}
</script>

<template>
  <div class="run-card" :class="{ active, failed: run.status === 'failed', killed: run.status === 'killed' }">
    <div class="run-head">
      <div class="run-head-left">
        <span class="bf-dot" :class="{ pulse: active }" :style="{ background: runStatusColor(run.status) }" />
        <span class="role-chip" :class="run.role">{{ roleLabel(run.role) }}</span>
        <span class="run-kind">{{ runKindLabel(run.kind) }}</span>
        <span class="run-id mono">#{{ run.id }}</span>
        <span class="run-profile">{{ run.profile_name }}</span>
        <span class="run-status" :style="{ color: colorOf(run.status), background: colorOf(run.status) + '18' }">
          <n-spin v-if="active" :size="11" />
          {{ runStatusLabel(run.status) }}
        </span>
        <span v-if="run.exit_code !== null && run.exit_code !== undefined && !active" class="bf-muted mono">exit {{ run.exit_code }}</span>
        <span class="bf-muted">{{ formatDuration(run.started_at || run.created_at, run.ended_at) }}</span>
      </div>
      <div class="run-head-right">
        <n-button size="tiny" quaternary @click="emit('logs', run)">
          <template #icon><n-icon :component="DocumentTextOutline" /></template>日志
        </n-button>
        <a v-if="run.session_file" :href="sessionUrl()" target="_blank" rel="noopener" class="session-link">
          <n-icon :component="OpenOutline" :size="13" /> 会话
        </a>
        <button type="button" class="expand-btn" @click="expanded = !expanded">
          <n-icon :component="expanded ? ChevronDownOutline : ChevronForwardOutline" :size="16" />
        </button>
      </div>
    </div>

    <LiveRunPanel v-if="active" :run="run" :live="live" compact />

    <div v-if="ver" class="verify-row">
      <span class="v-badge" :class="ver.ok ? 'ok' : 'bad'">
        <n-icon :component="ver.ok ? ShieldCheckmarkOutline : WarningOutline" :size="14" />
        {{ ver.ok ? '模型核验通过' : '模型核验失败' }}
      </span>
      <span class="v-item mono">{{ ver.observed_provider || '?' }}/{{ ver.observed_model || '?' }}</span>
      <span class="v-item">思考等级 <strong>{{ ver.observed_thinking || '?' }}</strong></span>
      <span class="v-item">fallback: <strong :class="{ bad: ver.resolved_model_is_fallback }">{{ ver.resolved_model_is_fallback ? 'true' : 'false' }}</strong></span>
      <span v-if="ver.session_id" class="v-item mono">session {{ ver.session_id.slice(0, 18) }}{{ ver.session_id.length > 18 ? '…' : '' }}</span>
    </div>

    <div v-if="run.error && !active" class="run-error">
      <n-icon :component="WarningOutline" :size="14" /> {{ run.error }}
    </div>

    <div v-if="result && !active" class="result-brief">
      <span class="bf-chip result-status" :class="result.status">{{ result.status === 'ready_for_acceptance' ? '待验收' : result.status === 'needs_input' ? '需要补充' : '报告失败' }}</span>
      <span class="result-summary">{{ result.summary }}</span>
      <span v-if="result.tests && result.tests.length" class="bf-muted">测试证据 {{ result.tests.length }} 项</span>
      <span v-if="result.questions && result.questions.length" class="question-count">问题 {{ result.questions.length }} 个</span>
    </div>
    <div v-if="run.result_parse_error && !active" class="parse-warn">
      <n-icon :component="WarningOutline" :size="13" /> 结果块解析失败（已进入待验收，请人工判断）：{{ run.result_parse_error }}
    </div>

    <div v-if="expanded && !active" class="run-details">
      <div v-if="ver && ver.checks && ver.checks.length" class="checks-grid">
        <div v-for="c in ver.checks" :key="c.name" class="check-item" :class="{ bad: !c.ok }">
          <n-icon :component="c.ok ? CheckmarkCircleOutline : CloseCircleOutline" :size="14" />
          <span class="c-n">{{ c.name }}</span>
          <span class="c-d">{{ c.detail }}</span>
        </div>
      </div>
      <div v-if="ver && ver.notes && ver.notes.length" class="ver-notes">
        <div v-for="(n, i) in ver.notes" :key="i">· {{ n }}</div>
      </div>
      <div v-if="run.error" class="detail-label">错误信息</div>
      <n-alert v-if="run.error" type="error" :show-icon="false">{{ run.error }}</n-alert>
      <template v-if="result">
        <div class="detail-label">结构化结果 JSON</div>
        <div class="result-grid">
          <div class="bf-kv"><span class="k">状态</span><span class="v">{{ result.status }}</span></div>
          <div class="bf-kv"><span class="k">预览链接</span><span class="v mono">{{ result.preview_url || '—' }}</span></div>
          <div class="bf-kv"><span class="k">端口</span><span class="v mono">{{ (result.ports || []).join(', ') || '—' }}</span></div>
          <div class="bf-kv"><span class="k">数据库</span><span class="v mono">{{ result.db_name || '—' }}</span></div>
        </div>
        <div v-if="result.tests && result.tests.length" class="test-list">
          <div class="detail-label">测试证据</div>
          <ul>
            <li v-for="(t, i) in result.tests" :key="i">{{ t }}</li>
          </ul>
        </div>
        <div v-if="result.questions && result.questions.length" class="question-list">
          <div class="detail-label">待人工回答的问题</div>
          <ul>
            <li v-for="(q, i) in result.questions" :key="i">{{ q }}</li>
          </ul>
        </div>
      </template>
      <div class="run-meta-grid">
        <div class="bf-kv"><span class="k">开始时间</span><span class="v">{{ formatTime(run.started_at) }}</span></div>
        <div class="bf-kv"><span class="k">结束时间</span><span class="v">{{ formatTime(run.ended_at) }}</span></div>
        <div class="bf-kv"><span class="k">PID</span><span class="v mono">{{ run.pid || '—' }}</span></div>
        <div class="bf-kv"><span class="k">Session ID</span><span class="v mono">{{ run.session_id || '—' }}</span></div>
      </div>
      <div v-if="run.final_text || run.result_raw" class="final-text-box">
        <div class="detail-label">最终回复原文</div>
        <pre class="final-pre">{{ run.final_text || run.result_raw }}</pre>
      </div>
    </div>
  </div>
</template>

<style scoped>
.run-card {
  border: 1px solid var(--bf-border);
  border-radius: 13px;
  background: var(--bf-surface);
  overflow: hidden;
  transition: border-color 0.15s ease;
}
.run-card.active {
  border-color: color-mix(in srgb, var(--bf-primary) 45%, var(--bf-border));
}
.run-card.failed {
  border-color: rgba(239, 68, 68, 0.32);
}
.run-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 10px 13px;
  flex-wrap: wrap;
}
.run-head-left {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  min-width: 0;
}
.role-chip {
  font-size: 11px;
  font-weight: 700;
  padding: 2px 8px;
  border-radius: 999px;
}
.role-chip.worker {
  background: rgba(20, 184, 166, 0.15);
  color: #0d9488;
}
.role-chip.analyst {
  background: rgba(139, 92, 246, 0.15);
  color: #7c3aed;
}
.run-kind {
  font-size: 12.5px;
  font-weight: 700;
  color: var(--bf-text);
}
.run-id {
  font-size: 11.5px;
  color: var(--bf-text-3);
}
.run-profile {
  font-size: 11.5px;
  color: var(--bf-text-3);
}
.run-status {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 11.5px;
  font-weight: 700;
  padding: 3px 9px;
  border-radius: 999px;
}
.run-head-right {
  display: flex;
  align-items: center;
  gap: 6px;
}
.session-link {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  font-size: 11.5px;
  font-weight: 600;
  color: var(--bf-primary);
}
.expand-btn {
  border: 0;
  background: transparent;
  color: var(--bf-text-3);
  cursor: pointer;
  width: 26px;
  height: 26px;
  border-radius: 7px;
  display: grid;
  place-items: center;
}
.expand-btn:hover {
  background: var(--bf-surface-3);
  color: var(--bf-text);
}
.verify-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  padding: 8px 13px;
  background: var(--bf-surface-2);
  border-top: 1px solid var(--bf-border);
  font-size: 11.5px;
  color: var(--bf-text-3);
}
.v-badge {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-weight: 700;
  padding: 2px 8px;
  border-radius: 999px;
}
.v-badge.ok {
  background: rgba(16, 185, 129, 0.14);
  color: #059669;
}
.v-badge.bad {
  background: rgba(239, 68, 68, 0.13);
  color: #dc2626;
}
.v-item {
  padding: 2px 7px;
  border-radius: 7px;
  background: var(--bf-surface);
  border: 1px solid var(--bf-border);
  color: var(--bf-text-2);
  font-size: 11px;
}
.v-item strong {
  color: var(--bf-text);
}
.v-item strong.bad {
  color: #dc2626;
}
.run-error {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 0 13px 10px;
  padding: 8px 10px;
  border-radius: 9px;
  background: rgba(239, 68, 68, 0.08);
  color: #dc2626;
  font-size: 12px;
  word-break: break-word;
  line-height: 1.5;
}
.result-brief {
  display: flex;
  align-items: center;
  gap: 9px;
  flex-wrap: wrap;
  padding: 8px 13px 11px;
  font-size: 12px;
  color: var(--bf-text-2);
}
.result-status {
  background: var(--bf-surface-3);
}
.result-status.ready_for_acceptance {
  background: rgba(16, 185, 129, 0.15);
  color: #059669;
}
.result-status.needs_input {
  background: rgba(249, 115, 22, 0.15);
  color: #ea580c;
}
.result-status.failed {
  background: rgba(239, 68, 68, 0.13);
  color: #dc2626;
}
.result-summary {
  font-weight: 600;
  color: var(--bf-text);
}
.question-count {
  color: #ea580c;
  font-weight: 600;
}
.parse-warn {
  display: flex;
  align-items: center;
  gap: 5px;
  padding: 0 13px 10px;
  font-size: 11.5px;
  color: #d97706;
}
.run-details {
  border-top: 1px dashed var(--bf-border);
  padding: 12px 13px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  background: color-mix(in srgb, var(--bf-surface-2) 60%, transparent);
}
.checks-grid {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.check-item {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  font-size: 11.5px;
  color: var(--bf-text-2);
  line-height: 1.45;
}
.check-item.bad {
  color: #dc2626;
}
.c-n {
  font-weight: 700;
  font-family: 'JetBrains Mono', Menlo, monospace;
  flex-shrink: 0;
  min-width: 110px;
}
.c-d {
  flex: 1;
  word-break: break-word;
}
.ver-notes {
  font-size: 11px;
  color: var(--bf-text-3);
  line-height: 1.5;
  border-left: 2px solid var(--bf-border-strong);
  padding-left: 8px;
}
.detail-label {
  font-size: 11px;
  font-weight: 700;
  color: var(--bf-text-3);
  letter-spacing: 0.04em;
  margin-bottom: 4px;
}
.result-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
}
.test-list ul,
.question-list ul {
  margin: 4px 0 0;
  padding-left: 18px;
  font-size: 12px;
  color: var(--bf-text-2);
  line-height: 1.6;
}
.question-list {
  color: #ea580c;
}
.question-list .detail-label {
  color: #ea580c;
}
.run-meta-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
}
.final-pre {
  margin: 0;
  background: var(--bf-code-bg);
  color: #dbe4f5;
  border-radius: 10px;
  padding: 10px 12px;
  font-size: 11.5px;
  line-height: 1.55;
  max-height: 260px;
  overflow: auto;
  white-space: pre-wrap;
  word-break: break-word;
}
@media (max-width: 640px) {
  .result-grid,
  .run-meta-grid {
    grid-template-columns: 1fr;
  }
  .c-n {
    min-width: 80px;
  }
}
</style>
