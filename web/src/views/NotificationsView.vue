<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { NButton, NIcon, NSwitch, NSpin } from 'naive-ui'
import { CheckmarkDoneOutline, NotificationsOutline, OpenOutline, RefreshOutline } from '@vicons/ionicons5'
import EmptyState from '@/components/EmptyState.vue'
import { useAppStore } from '@/stores/app'
import type { Notification } from '@/types'
import { formatTime, relativeTime, notificationMeta } from '@/utils/format'
import { useMessage } from 'naive-ui'

const app = useAppStore()
const router = useRouter()
const message = useMessage()

const loading = ref(true)
const unreadOnly = ref(false)
const errorMsg = ref('')

const list = computed(() => (unreadOnly.value ? app.notifications.filter((n) => !n.read_at) : app.notifications))

async function load() {
  loading.value = true
  errorMsg.value = ''
  try {
    await app.loadNotifications()
  } catch (e: any) {
    errorMsg.value = e?.message || '加载通知失败'
  } finally {
    loading.value = false
  }
}

async function openNotification(n: Notification) {
  try {
    if (!n.read_at) await app.markRead(n.id)
  } catch {
    // ignore
  }
  if (n.ticket_id) router.push(`/tickets/${n.ticket_id}`)
}

async function readOne(n: Notification) {
  try {
    await app.markRead(n.id)
  } catch (e: any) {
    message.error(e?.message || '操作失败')
  }
}

async function readAll() {
  try {
    await app.markAllRead()
    message.success('已全部标记为已读')
  } catch (e: any) {
    message.error(e?.message || '操作失败')
  }
}

async function toggleBrowser(val: boolean) {
  if (!val) {
    app.setBrowserNotify(false)
    return
  }
  const ok = await app.enableBrowserNotify()
  if (!ok) {
    message.warning('浏览器未授予通知权限')
  } else {
    message.success('已开启浏览器桌面通知')
  }
}

let offEvent: (() => void) | null = null
onMounted(async () => {
  await load()
  offEvent = app.onEvent((ev) => {
    if (ev.type === 'notification') load()
  })
})
onBeforeUnmount(() => offEvent?.())
</script>

<template>
  <div class="page-wrap">
    <div class="page-header">
      <div>
        <h1 class="page-title">
          通知中心
          <span v-if="app.unread > 0" class="unread-pill">{{ app.unread }} 未读</span>
        </h1>
        <p class="page-subtitle">新 Bug、待审批、待验收、需要输入、失败与同步失败等提醒持久化在 SQLite，并通过 SSE 实时推送。</p>
      </div>
      <div class="header-actions">
        <n-button secondary :loading="loading" @click="load">
          <template #icon><n-icon :component="RefreshOutline" /></template>刷新
        </n-button>
        <n-button type="primary" :disabled="app.unread === 0" @click="readAll">
          <template #icon><n-icon :component="CheckmarkDoneOutline" /></template>全部已读
        </n-button>
      </div>
    </div>

    <div class="bf-card filter-bar">
      <div class="filter-left">
        <button type="button" class="seg-btn" :class="{ active: !unreadOnly }" @click="unreadOnly = false">全部（{{ app.notifications.length }}）</button>
        <button type="button" class="seg-btn" :class="{ active: unreadOnly }" @click="unreadOnly = true">未读（{{ app.unread }}）</button>
      </div>
      <div class="browser-toggle">
        <span>浏览器桌面通知</span>
        <n-switch size="small" :value="app.browserNotifyEnabled" @update:value="toggleBrowser" />
      </div>
    </div>

    <div v-if="errorMsg" class="bf-card"><EmptyState emoji="⚠️" title="加载失败" :desc="errorMsg"><n-button type="primary" @click="load">重试</n-button></EmptyState></div>
    <div v-else-if="loading" class="bf-card center-spin"><n-spin /> 正在加载通知…</div>
    <div v-else-if="list.length === 0" class="bf-card">
      <EmptyState emoji="🔔" :title="unreadOnly ? '没有未读通知' : '暂无通知'" desc="新 Bug 同步、计划待批准、待验收、需要补充或失败时，会在这里出现提醒。" />
    </div>
    <div v-else class="notif-list">
      <div
        v-for="n in list"
        :key="n.id"
        class="bf-card notif-card"
        :class="{ unread: !n.read_at }"
      >
        <div class="notif-icon" :style="{ background: notificationMeta(n.type).color + '1c', color: notificationMeta(n.type).color }">
          <n-icon :component="NotificationsOutline" :size="20" />
        </div>
        <div class="notif-main" @click="openNotification(n)">
          <div class="notif-head">
            <span class="bf-chip" :style="{ background: notificationMeta(n.type).color + '1c', color: notificationMeta(n.type).color }">{{ notificationMeta(n.type).label }}</span>
            <span class="notif-title">{{ n.title }}</span>
            <span v-if="!n.read_at" class="unread-dot" />
          </div>
          <div v-if="n.body" class="notif-body">{{ n.body }}</div>
          <div class="notif-meta">
            <span>{{ formatTime(n.created_at) }} · {{ relativeTime(n.created_at) }}</span>
            <span v-if="n.ticket_id" class="ticket-link">查看工单 #{{ n.ticket_id }} <n-icon :component="OpenOutline" :size="12" /></span>
          </div>
        </div>
        <div class="notif-actions">
          <n-button v-if="!n.read_at" size="small" secondary @click="readOne(n)">标记已读</n-button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.unread-pill {
  font-size: 12px;
  font-weight: 700;
  color: #dc2626;
  background: rgba(239, 68, 68, 0.13);
  padding: 4px 10px;
  border-radius: 999px;
}
.header-actions {
  display: flex;
  gap: 10px;
}
.filter-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 16px;
  flex-wrap: wrap;
}
.filter-left {
  display: flex;
  gap: 6px;
}
.seg-btn {
  border: 1px solid var(--bf-border);
  background: var(--bf-surface-2);
  color: var(--bf-text-2);
  font-size: 12.5px;
  font-weight: 600;
  padding: 6px 13px;
  border-radius: 999px;
  cursor: pointer;
  font-family: inherit;
}
.seg-btn.active {
  background: var(--bf-primary-soft);
  border-color: var(--bf-primary);
  color: var(--bf-primary);
}
.browser-toggle {
  display: flex;
  align-items: center;
  gap: 9px;
  font-size: 12.5px;
  color: var(--bf-text-2);
}
.center-spin {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 32px;
  color: var(--bf-text-3);
}
.notif-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.notif-card {
  display: flex;
  align-items: flex-start;
  gap: 13px;
  padding: 15px 17px;
  transition: border-color 0.15s ease, transform 0.15s ease;
}
.notif-card.unread {
  border-left: 3px solid var(--bf-primary);
  background: color-mix(in srgb, var(--bf-primary) 4%, var(--bf-surface));
}
.notif-card:hover {
  border-color: color-mix(in srgb, var(--bf-primary) 40%, var(--bf-border));
}
.notif-icon {
  width: 40px;
  height: 40px;
  border-radius: 12px;
  display: grid;
  place-items: center;
  flex-shrink: 0;
}
.notif-main {
  flex: 1;
  min-width: 0;
  cursor: pointer;
}
.notif-head {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.notif-title {
  font-size: 14px;
  font-weight: 700;
  color: var(--bf-text);
}
.unread-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--bf-primary);
}
.notif-body {
  margin-top: 6px;
  font-size: 13px;
  line-height: 1.6;
  color: var(--bf-text-2);
  white-space: pre-wrap;
  word-break: break-word;
}
.notif-meta {
  margin-top: 8px;
  display: flex;
  align-items: center;
  gap: 14px;
  flex-wrap: wrap;
  font-size: 11.5px;
  color: var(--bf-text-3);
}
.ticket-link {
  color: var(--bf-primary);
  font-weight: 600;
  display: inline-flex;
  align-items: center;
  gap: 3px;
}
.notif-actions {
  flex-shrink: 0;
}
</style>
