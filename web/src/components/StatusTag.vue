<script setup lang="ts">
import { computed } from 'vue'
import { statusMeta } from '@/utils/format'

const props = defineProps<{ status: string; size?: 'sm' | 'md' | 'lg'; pulse?: boolean }>()
const meta = computed(() => statusMeta(props.status))
</script>

<template>
  <span class="status-tag" :class="[size || 'md']" :style="{ background: meta.soft, color: meta.color }">
    <span class="bf-dot" :class="{ pulse: pulse || status === 'running', pulseBlue: status === 'running' }" :style="{ background: meta.color }" />
    {{ meta.label }}
  </span>
</template>

<style scoped>
.status-tag {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  border-radius: 999px;
  font-weight: 700;
  white-space: nowrap;
  line-height: 1;
  border: 1px solid color-mix(in srgb, currentColor 18%, transparent);
}
.status-tag.sm {
  font-size: 11px;
  padding: 5px 9px;
}
.status-tag.md {
  font-size: 12px;
  padding: 6px 11px;
}
.status-tag.lg {
  font-size: 13.5px;
  padding: 8px 14px;
}
.bf-dot {
  width: 7px;
  height: 7px;
}
</style>
