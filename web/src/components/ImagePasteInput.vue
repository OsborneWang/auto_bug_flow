<script setup lang="ts">
import { ref, watch } from 'vue'
import { NInput, NButton, NIcon, NSpin, useMessage } from 'naive-ui'
import { ImageOutline, CloseOutline } from '@vicons/ionicons5'
import { api, ApiError } from '@/api/client'
import type { Attachment } from '@/types'

const props = withDefaults(
  defineProps<{
    modelValue: string
    attachments?: Attachment[]
    ticketId: number
    placeholder?: string
    minRows?: number
    maxRows?: number
    disabled?: boolean
    maxAttachments?: number
  }>(),
  {
    attachments: () => [],
    placeholder: '',
    minRows: 2,
    maxRows: 8,
    disabled: false,
    maxAttachments: 6,
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: string): void
  (e: 'update:attachments', v: Attachment[]): void
  (e: 'update:uploading', v: boolean): void
  (e: 'submit'): void
}>()

const message = useMessage()
const fileInput = ref<HTMLInputElement | null>(null)
const dragOver = ref(false)
const uploadingCount = ref(0)
const MAX_BYTES = 10 << 20

watch(uploadingCount, (n) => emit('update:uploading', n > 0))

function chooseFiles() {
  if (props.disabled) return
  fileInput.value?.click()
}

function onFileChange(e: Event) {
  const input = e.target as HTMLInputElement
  const files = Array.from(input.files || []).filter((f) => f.type.startsWith('image/'))
  input.value = ''
  if (files.length) void uploadFiles(files)
}

function clipboardImageFiles(e: ClipboardEvent): File[] {
  const out: File[] = []
  const items = e.clipboardData?.items
  if (items) {
    for (const item of Array.from(items)) {
      if (item.kind === 'file' && item.type.startsWith('image/')) {
        const f = item.getAsFile()
        if (f) out.push(f)
      }
    }
  }
  if (!out.length && e.clipboardData?.files) {
    for (const f of Array.from(e.clipboardData.files)) {
      if (f.type.startsWith('image/')) out.push(f)
    }
  }
  return out
}

function onPaste(e: ClipboardEvent) {
  if (props.disabled) return
  const files = clipboardImageFiles(e)
  if (!files.length) return
  const text = e.clipboardData?.getData('text/plain') || ''
  if (!text.trim()) e.preventDefault()
  void uploadFiles(files)
}

function onDrop(e: DragEvent) {
  dragOver.value = false
  if (props.disabled) return
  const files = Array.from(e.dataTransfer?.files || []).filter((f) => f.type.startsWith('image/'))
  if (files.length) void uploadFiles(files)
}

function onKeydown(e: KeyboardEvent) {
  if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
    e.preventDefault()
    emit('submit')
  }
}

function removeAttachment(id: number) {
  emit('update:attachments', props.attachments.filter((a) => a.id !== id))
}

function readAsDataUrl(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result || ''))
    reader.onerror = () => reject(new Error('读取图片失败'))
    reader.readAsDataURL(file)
  })
}

async function uploadFiles(files: File[]) {
  if (uploadingCount.value > 0) {
    message.warning('图片正在上传，请稍候')
    return
  }
  const remain = props.maxAttachments - props.attachments.length
  if (remain <= 0) {
    message.warning(`每条消息最多添加 ${props.maxAttachments} 张图片`)
    return
  }
  let picked = files.slice(0, remain)
  if (files.length > remain) message.warning(`最多添加 ${props.maxAttachments} 张图片，已忽略多余图片`)
  picked = picked.filter((f) => {
    if (f.size > MAX_BYTES) {
      message.warning(`图片 ${f.name || ''} 超过 10MB，已忽略`)
      return false
    }
    return true
  })
  if (!picked.length) return
  uploadingCount.value++
  const added: Attachment[] = []
  try {
    for (const file of picked) {
      const dataUrl = await readAsDataUrl(file)
      const comma = dataUrl.indexOf(',')
      const header = comma > 0 ? dataUrl.slice(0, comma) : ''
      const mime = file.type || (header.match(/data:([^;]+)/)?.[1] ?? 'image/png')
      const ext = mime === 'image/jpeg' ? 'jpg' : mime.split('/')[1] || 'png'
      const filename = file.name || `pasted-image-${Date.now()}.${ext}`
      const res = await api<{ attachment: Attachment }>(`/tickets/${props.ticketId}/attachments`, {
        method: 'POST',
        body: {
          filename,
          mime_type: mime,
          data_base64: comma >= 0 ? dataUrl.slice(comma + 1) : dataUrl,
        },
      })
      if (res?.attachment) added.push(res.attachment)
    }
    if (added.length) emit('update:attachments', [...props.attachments, ...added])
  } catch (e) {
    if (added.length) emit('update:attachments', [...props.attachments, ...added])
    message.error(e instanceof ApiError ? e.message : '图片上传失败')
  } finally {
    uploadingCount.value--
  }
}
</script>

<template>
  <div
    class="image-paste-input"
    :class="{ 'drag-over': dragOver, disabled }"
    @paste="onPaste"
    @dragover.prevent="dragOver = true"
    @dragleave="dragOver = false"
    @drop.prevent="onDrop"
    @keydown="onKeydown"
  >
    <n-input
      :value="modelValue"
      type="textarea"
      :autosize="{ minRows, maxRows }"
      :placeholder="placeholder"
      :disabled="disabled"
      @update:value="emit('update:modelValue', $event)"
    />
    <div class="ipi-bar">
      <span class="ipi-hint">可直接粘贴 / 拖拽图片，Ctrl / ⌘ + Enter 发送</span>
      <div class="ipi-actions">
        <span v-if="uploadingCount > 0" class="ipi-uploading-text"><n-spin :size="12" /> 上传中…</span>
        <n-button
          size="tiny"
          secondary
          :disabled="disabled || uploadingCount > 0 || attachments.length >= maxAttachments"
          @click="chooseFiles"
        >
          <template #icon><n-icon :component="ImageOutline" /></template>添加图片
        </n-button>
        <input ref="fileInput" type="file" accept="image/*" multiple hidden @change="onFileChange" />
      </div>
    </div>
    <div v-if="attachments.length || uploadingCount > 0" class="ipi-list">
      <div v-for="a in attachments" :key="a.id" class="ipi-item" :title="`${a.filename} · ${Math.round(a.size_bytes / 1024)} KB`">
        <a :href="a.url" target="_blank" rel="noopener" class="ipi-thumb">
          <img :src="a.url" :alt="a.filename" loading="lazy" />
        </a>
        <button type="button" class="ipi-remove" :disabled="disabled" title="移除图片" @click="removeAttachment(a.id)">
          <n-icon :component="CloseOutline" :size="12" />
        </button>
      </div>
      <div v-if="uploadingCount > 0" class="ipi-item ipi-item-loading"><n-spin size="small" /></div>
    </div>
  </div>
</template>

<style scoped>
.image-paste-input {
  display: flex;
  flex-direction: column;
  gap: 6px;
  border-radius: 12px;
  transition: box-shadow 0.15s ease;
}
.image-paste-input.drag-over {
  box-shadow: 0 0 0 2px var(--bf-primary);
}
.ipi-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}
.ipi-hint {
  font-size: 11px;
  color: var(--bf-text-3);
}
.ipi-actions {
  display: flex;
  align-items: center;
  gap: 7px;
}
.ipi-uploading-text {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11px;
  color: var(--bf-text-3);
}
.ipi-list {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.ipi-item {
  position: relative;
  width: 68px;
  height: 68px;
  border-radius: 9px;
  border: 1px solid var(--bf-border);
  background: var(--bf-surface-2);
}
.ipi-thumb {
  display: block;
  width: 100%;
  height: 100%;
  overflow: hidden;
  border-radius: 8px;
}
.ipi-thumb img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}
.ipi-remove {
  position: absolute;
  top: -6px;
  right: -6px;
  width: 19px;
  height: 19px;
  border-radius: 50%;
  border: 1px solid var(--bf-border);
  background: var(--bf-surface);
  color: var(--bf-text-2);
  display: grid;
  place-items: center;
  cursor: pointer;
  padding: 0;
  box-shadow: 0 2px 6px rgba(15, 23, 42, 0.16);
}
.ipi-remove:hover {
  color: #dc2626;
  border-color: #dc2626;
}
.ipi-remove:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}
.ipi-item-loading {
  display: grid;
  place-items: center;
}
</style>
