<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { NIcon, NSpin, NButton } from 'naive-ui'
import { TerminalOutline, CheckmarkCircleOutline, CloseCircleOutline, OpenOutline, DocumentTextOutline } from '@vicons/ionicons5'
import type { Run, ToolAction, LiveState } from '@/types'
import { runKindLabel, runStatusLabel, roleLabel } from '@/utils/format'
import { assetUrl } from '@/api/client'

const props = defineProps<{ run: Run; live?: LiveState; compact?: boolean }>()
const scroller = ref<HTMLElement | null>(null)

const actions = computed(() => props.live?.toolActions?.length ? props.live.toolActions : [])
const text = computed(() => props.live?.text || '')
const streaming = computed(() => props.run.status === 'running' || props.run.status === 'starting')

function toolIcon(a: ToolAction) {
  return a.is_error ? CloseCircleOutline : a.status === 'done' ? CheckmarkCircleOutline : TerminalOutline
}

watch(
  () => [text.value, actions.value.length],
  async () => {
    await nextTick()
    if (scroller.value) scroller.value.scrollTop = scroller.value.scrollHeight
  },
)

function sessionUrl() {
  return assetUrl(`/runs/${props.run.id}/session`)
}
</script>

<template>
  <div class="live-panel" :class="{ compact }">
    <div class="live-head">
      <div class="live-title">
        <n-spin v-if="streaming" :size="14" />
        <n-icon v-else :component="DocumentTextOutline" :size="16" />
        <span>{{ roleLabel(run.role) }} · {{ runKindLabel(run.kind) }} #{{ run.id }}</span>
        <span class="live-status" :class="{ blink: streaming }">{{ runStatusLabel(run.status) }}</span>
      </div>
      <div class="live-meta">
        <span v-if="run.started_at">开始 {{ new Date(run.started_at).toLocaleTimeString() }}</span>
        <a v-if="run.session_file" :href="sessionUrl()" target="_blank" rel="noopener" class="link">
          <n-icon :component="OpenOutline" :size="13" /> 会话文件
        </a>
      </div>
    </div>

    <div ref="scroller" class="live-body" :style="{ maxHeight: compact ? '220px' : '420px' }">
      <div v-if="live?.statusLine" class="status-line">{{ live.statusLine }}</div>

      <div v-if="actions.length" class="tool-list">
        <div v-for="(a, idx) in actions" :key="a.tool_call_id || idx" class="tool-row" :class="{ error: a.is_error, running: a.status !== 'done' }">
          <div class="tool-line">
            <n-icon :component="toolIcon(a)" :size="15" />
            <span class="tool-name">{{ a.tool }}</span>
            <span class="tool-args mono">{{ a.args_summary || '（无参数）' }}</span>
            <span v-if="a.status === 'running'" class="tool-state">执行中…</span>
            <span v-else-if="a.duration_ms" class="tool-state">{{ Math.round(a.duration_ms) }}ms</span>
          </div>
          <div v-if="a.result_summary" class="tool-result mono" :class="{ err: a.is_error }">{{ a.result_summary }}</div>
        </div>
      </div>

      <div v-if="live?.thinking && !text" class="thinking-line">
        <span class="dot" /><span class="dot" /><span class="dot" /> 模型思考中…
      </div>

      <div v-if="text" class="stream-text">{{ text }}<span v-if="streaming" class="cursor bf-blink">▍</span></div>

      <div v-if="!actions.length && !text && !live?.thinking" class="waiting">
        <n-spin :size="14" /> 等待模型输出…
      </div>
    </div>
    <div v-if="run.error" class="live-error">{{ run.error }}</div>
  </div>
</template>

<style scoped>
.live-panel {
  border: 1px solid color-mix(in srgb, var(--bf-primary) 35%, var(--bf-border));
  background: linear-gradient(180deg, color-mix(in srgb, var(--bf-primary) 7%, var(--bf-surface)), var(--bf-surface));
  border-radius: 14px;
  overflow: hidden;
}
.live-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 10px 14px;
  border-bottom: 1px solid var(--bf-border);
  flex-wrap: wrap;
}
.live-title {
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 12.5px;
  font-weight: 700;
  color: var(--bf-text);
}
.live-status {
  font-size: 11px;
  font-weight: 700;
  color: var(--bf-primary);
  padding: 2px 8px;
  border-radius: 999px;
  background: var(--bf-primary-soft);
}
.live-meta {
  display: flex;
  align-items: center;
  gap: 12px;
  font-size: 11.5px;
  color: var(--bf-text-3);
}
.link {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  color: var(--bf-primary);
  font-weight: 600;
}
.live-body {
  padding: 12px 14px;
  max-height: 420px;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.status-line {
  font-size: 11.5px;
  color: var(--bf-text-3);
  background: var(--bf-surface-3);
  padding: 5px 10px;
  border-radius: 8px;
  align-self: flex-start;
}
.tool-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.tool-row {
  border: 1px solid var(--bf-border);
  background: var(--bf-surface);
  border-radius: 10px;
  padding: 7px 10px;
  font-size: 12px;
}
.tool-row.running {
  border-color: color-mix(in srgb, var(--bf-primary) 40%, var(--bf-border));
}
.tool-row.error {
  border-color: rgba(239, 68, 68, 0.4);
  background: rgba(239, 68, 68, 0.05);
}
.tool-line {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
}
.tool-name {
  font-weight: 700;
  color: var(--bf-text);
  flex-shrink: 0;
}
.tool-args {
  color: var(--bf-text-2);
  font-size: 11.5px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  flex: 1;
  min-width: 0;
}
.tool-state {
  font-size: 11px;
  color: var(--bf-text-3);
  flex-shrink: 0;
}
.tool-result {
  margin-top: 5px;
  padding: 6px 8px;
  background: var(--bf-surface-2);
  border-radius: 7px;
  font-size: 11px;
  color: var(--bf-text-3);
  white-space: pre-wrap;
  max-height: 110px;
  overflow-y: auto;
  word-break: break-word;
}
.tool-result.err {
  color: #ef4444;
}
.thinking-line {
  display: flex;
  align-items: center;
  gap: 5px;
  color: var(--bf-text-3);
  font-size: 12px;
}
.thinking-line .dot {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--bf-primary);
  animation: bf-blink 1.2s infinite;
}
.thinking-line .dot:nth-child(2) {
  animation-delay: 0.2s;
}
.thinking-line .dot:nth-child(3) {
  animation-delay: 0.4s;
}
.stream-text {
  white-space: pre-wrap;
  word-break: break-word;
  font-size: 13px;
  line-height: 1.7;
  color: var(--bf-text-2);
  background: var(--bf-surface);
  border: 1px solid var(--bf-border);
  border-radius: 10px;
  padding: 10px 12px;
  max-height: 260px;
  overflow-y: auto;
}
.cursor {
  color: var(--bf-primary);
  margin-left: 1px;
}
.waiting {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--bf-text-3);
  font-size: 12.5px;
  padding: 8px 0;
}
.live-error {
  border-top: 1px solid rgba(239, 68, 68, 0.25);
  background: rgba(239, 68, 68, 0.07);
  color: #dc2626;
  padding: 8px 14px;
  font-size: 12px;
  word-break: break-word;
}
html.dark .live-error {
  color: #fca5a5;
}
</style>
