<script setup lang="ts">
import { computed } from 'vue'
import { marked } from 'marked'
import DOMPurify from 'dompurify'

const props = defineProps<{ source?: string | null }>()

marked.setOptions({ gfm: true, breaks: true })

const html = computed(() => {
  const src = (props.source || '').trim()
  if (!src) return ''
  let rendered = ''
  try {
    rendered = marked.parse(src, { async: false }) as string
  } catch {
    rendered = src.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/\n/g, '<br/>')
  }
  const clean = DOMPurify.sanitize(rendered, { ADD_ATTR: ['target'] })
  return clean.replace(/<a /g, '<a target="_blank" rel="noopener noreferrer" ')
})
</script>

<template>
  <div v-if="html" class="md-body" v-html="html" />
  <span v-else class="empty-md">（无内容）</span>
</template>

<style scoped>
.empty-md {
  color: var(--bf-text-3);
  font-size: 13px;
}
</style>
