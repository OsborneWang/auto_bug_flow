<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useDialog, useMessage, NIcon, NInput, NButton, NTooltip, NPopover, NBadge, NSwitch, NDrawer, NDrawerContent, NDropdown, NSpin, NEmpty } from 'naive-ui'
import {
  MenuOutline,
  SearchOutline,
  SyncOutline,
  NotificationsOutline,
  MoonOutline,
  SunnyOutline,
  DesktopOutline,
  LogOutOutline,
  CheckmarkDoneOutline,
  ChevronDownOutline,
  KeyOutline,
} from '@vicons/ionicons5'
import SidebarNav from './SidebarNav.vue'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { api, ApiError } from '@/api/client'
import { formatTime, relativeTime, notificationMeta } from '@/utils/format'
import type { ThemeMode } from '@/stores/app'
import type { Notification } from '@/types'

const app = useAppStore()
const auth = useAuthStore()
const route = useRoute()
const router = useRouter()
const message = useMessage()
const dialog = useDialog()

const mobileOpen = ref(false)
const searchText = ref(typeof route.query.q === 'string' ? route.query.q : '')
const notifOpen = ref(false)
const syncing = ref(false)
const notifLoading = ref(false)

let searchTimer: number | undefined
watch(
  () => route.query.q,
  (q) => {
    if (typeof q === 'string' && q !== searchText.value) searchText.value = q
    if (!q && searchText.value) searchText.value = ''
  },
)

function onSearchInput(val: string) {
  searchText.value = val
  window.clearTimeout(searchTimer)
  searchTimer = window.setTimeout(() => {
    const query: Record<string, string> = {}
    if (route.query.status && typeof route.query.status === 'string') query.status = route.query.status
    if (val.trim()) query.q = val.trim()
    router.push({ path: '/tickets', query })
  }, 450)
}

function onSearchEnter() {
  window.clearTimeout(searchTimer)
  const query: Record<string, string> = {}
  if (route.query.status && typeof route.query.status === 'string') query.status = route.query.status
  if (searchText.value.trim()) query.q = searchText.value.trim()
  router.push({ path: '/tickets', query })
}

const syncLabel = computed(() => {
  const s = app.syncStatus
  if (s.running) return '同步中…'
  const lr = s.last_run
  if (!lr) return '尚未同步'
  const t = relativeTime(lr.finished_at || lr.started_at)
  if (lr.status === 'failed') return `同步失败 · ${t}`
  if (lr.status === 'warning') return `同步有告警 · ${t}`
  if (lr.status === 'running') return '同步中…'
  return `已同步 · ${t}`
})

const syncColor = computed(() => {
  const s = app.syncStatus
  if (s.running) return '#3b82f6'
  const st = s.last_run?.status
  if (st === 'failed') return '#ef4444'
  if (st === 'warning') return '#f59e0b'
  if (st === 'success') return '#10b981'
  return '#94a3b8'
})

const syncTooltip = computed(() => {
  const lr = app.syncStatus.last_run
  if (!lr) return '尚未执行禅道同步'
  const lines = [
    `最近同步：${lr.trigger === 'manual' ? '手动' : '自动'} · ${formatTime(lr.finished_at || lr.started_at)}`,
    `状态：${lr.status}，新增 ${lr.added}，更新 ${lr.updated}`,
  ]
  if (lr.errors) lines.push(`错误/告警：${lr.errors}`)
  return lines.join('\n')
})

async function triggerSync() {
  if (syncing.value || app.syncStatus.running) return
  syncing.value = true
  try {
    const res = await api<any>('/sync/run', { method: 'POST', body: {} })
    const run = res.run
    if (run?.status === 'failed') {
      message.error(`同步失败：${run.errors || '未知错误'}`)
    } else if (run?.status === 'warning') {
      message.warning(`同步完成（有告警）：新增 ${run.added}，更新 ${run.updated}${run.errors ? '；' + run.errors : ''}`)
    } else {
      message.success(`同步完成：新增 ${run?.added ?? 0}，更新 ${run?.updated ?? 0}`)
    }
    await app.fetchOverview()
  } catch (e) {
    const msg = e instanceof ApiError ? e.message : '同步请求失败'
    message.error(msg)
  } finally {
    syncing.value = false
  }
}

async function openNotifications(show: boolean) {
  notifOpen.value = show
  if (show) {
    notifLoading.value = true
    try {
      await app.loadNotifications()
    } catch {
      // ignore
    } finally {
      notifLoading.value = false
    }
  }
}

async function clickNotification(n: Notification) {
  try {
    if (!n.read_at) await app.markRead(n.id)
  } catch {
    // ignore
  }
  notifOpen.value = false
  if (n.ticket_id) router.push(`/tickets/${n.ticket_id}`)
  else router.push('/notifications')
}

async function readAll() {
  try {
    await app.markAllRead()
    message.success('已全部标记为已读')
  } catch (e) {
    message.error(e instanceof ApiError ? e.message : '操作失败')
  }
}

async function toggleBrowserNotify(val: boolean) {
  if (!val) {
    app.setBrowserNotify(false)
    return
  }
  const ok = await app.enableBrowserNotify()
  if (!ok) {
    app.setBrowserNotify(false)
    message.warning('浏览器未授予通知权限，无法开启桌面通知')
  } else {
    message.success('已开启浏览器通知（新事件到达时提醒）')
  }
}

const themeIcon = computed(() => {
  if (app.themeMode === 'dark') return MoonOutline
  if (app.themeMode === 'light') return SunnyOutline
  return DesktopOutline
})

const themeOptions: any[] = [
  { label: '跟随系统', key: 'system', icon: DesktopOutline },
  { label: '浅色模式', key: 'light', icon: SunnyOutline },
  { label: '深色模式', key: 'dark', icon: MoonOutline },
]

function onThemeSelect(key: ThemeMode) {
  app.setThemeMode(key)
}

const userOptions: any[] = [
  { label: '修改密码', key: 'password', icon: KeyOutline },
  { label: '退出登录', key: 'logout', icon: LogOutOutline },
]

function onUserSelect(key: string) {
  if (key === 'password') {
    router.push({ path: '/settings', query: { section: 'account' } })
    return
  }
  if (key === 'logout') {
    dialog.warning({
      title: '退出登录',
      content: '确定要退出当前账号吗？',
      positiveText: '退出',
      negativeText: '取消',
      onPositiveClick: async () => {
        await auth.logout()
        app.closeSSE()
        router.push('/login')
      },
    })
  }
}

onMounted(() => {
  app.fetchMeta()
  app.fetchOverview()
})

</script>

<template>
  <div class="bf-layout">
    <aside class="bf-sidebar desktop">
      <SidebarNav />
    </aside>
    <n-drawer v-model:show="mobileOpen" placement="left" :width="268" class="mobile-drawer">
      <n-drawer-content body-content-style="padding:0;background:var(--bf-sidebar-bg)">
        <div class="drawer-sidebar">
          <SidebarNav @navigate="mobileOpen = false" />
        </div>
      </n-drawer-content>
    </n-drawer>

    <div class="bf-main">
      <header class="bf-topbar">
        <n-button class="mobile-menu" quaternary circle @click="mobileOpen = true">
          <template #icon><n-icon :component="MenuOutline" /></template>
        </n-button>

        <div class="search-wrap">
          <n-input
            :value="searchText"
            round
            clearable
            placeholder="搜索 Bug 编号、标题、slug…"
            @update:value="onSearchInput"
            @keyup.enter="onSearchEnter"
          >
            <template #prefix><n-icon :component="SearchOutline" /></template>
          </n-input>
        </div>

        <div class="topbar-spacer" />

        <n-tooltip trigger="hover" placement="bottom" :style="{ maxWidth: '420px', whiteSpace: 'pre-wrap' }">
          <template #trigger>
            <div class="sync-pill">
              <span class="bf-dot" :class="{ pulse: app.syncStatus.running || syncing }" :style="{ background: syncColor }" />
              <span class="sync-text">{{ syncLabel }}</span>
            </div>
          </template>
          {{ syncTooltip }}
        </n-tooltip>
        <n-button size="small" secondary :loading="syncing || app.syncStatus.running" @click="triggerSync">
          <template #icon><n-icon :component="SyncOutline" /></template>
          立即同步
        </n-button>

        <n-popover
          :show="notifOpen"
          trigger="click"
          placement="bottom-end"
          :width="390"
          style="padding: 0"
          @update:show="openNotifications"
        >
          <template #trigger>
            <button class="icon-btn" type="button" aria-label="通知">
              <n-badge :value="app.unread" :max="99" :show="app.unread > 0" :offset="[-2, 4]">
                <n-icon :component="NotificationsOutline" :size="21" />
              </n-badge>
            </button>
          </template>
          <div class="notif-panel">
            <div class="notif-head">
              <div class="notif-title">
                通知中心
                <span v-if="app.unread > 0" class="unread-pill">{{ app.unread }} 未读</span>
              </div>
              <n-button text size="small" :disabled="app.unread === 0" @click="readAll">
                <template #icon><n-icon :component="CheckmarkDoneOutline" /></template>
                全部已读
              </n-button>
            </div>
            <div class="notif-list">
              <div v-if="notifLoading" class="notif-loading"><n-spin size="small" /></div>
              <div v-else-if="app.notifications.length === 0" class="notif-empty">
                <n-empty description="暂无通知" size="small" />
              </div>
              <button
                v-for="n in app.notifications.slice(0, 12)"
                :key="n.id"
                type="button"
                class="notif-item"
                :class="{ unread: !n.read_at }"
                @click="clickNotification(n)"
              >
                <span class="bf-dot" :style="{ background: notificationMeta(n.type).color, marginTop: '6px' }" />
                <div class="notif-body">
                  <div class="notif-item-title">
                    <span class="bf-chip" :style="{ background: notificationMeta(n.type).color + '22', color: notificationMeta(n.type).color }">{{ notificationMeta(n.type).label }}</span>
                    <span class="t">{{ n.title }}</span>
                  </div>
                  <div v-if="n.body" class="notif-item-body">{{ n.body }}</div>
                  <div class="notif-time">{{ relativeTime(n.created_at) }}</div>
                </div>
              </button>
            </div>
            <div class="notif-foot">
              <div class="notif-switch">
                <span>浏览器桌面通知</span>
                <n-switch size="small" :value="app.browserNotifyEnabled" @update:value="toggleBrowserNotify" />
              </div>
              <n-button text size="small" @click="notifOpen = false; router.push('/notifications')">查看全部 →</n-button>
            </div>
          </div>
        </n-popover>

        <n-dropdown trigger="click" :options="themeOptions" @select="onThemeSelect">
          <button class="icon-btn" type="button" aria-label="切换主题">
            <n-icon :component="themeIcon" :size="20" />
          </button>
        </n-dropdown>

        <n-dropdown trigger="click" :options="userOptions" @select="onUserSelect">
          <button class="user-btn" type="button">
            <span class="avatar">{{ (auth.user?.username || 'A').slice(0, 1).toUpperCase() }}</span>
            <span class="uname">{{ auth.user?.username || 'admin' }}</span>
            <n-icon :component="ChevronDownOutline" :size="14" />
          </button>
        </n-dropdown>
      </header>

      <main class="bf-content" :class="{ 'bf-content--fixed': route.name === 'tickets' }">
        <router-view v-slot="{ Component }">
          <transition name="fade-slide" mode="out-in">
            <component :is="Component" />
          </transition>
        </router-view>
      </main>
    </div>
  </div>
</template>

<style scoped>
.mobile-menu {
  display: none;
}
@media (max-width: 960px) {
  .mobile-menu {
    display: inline-flex;
  }
  .search-wrap {
    flex: 1;
    min-width: 80px;
  }
  .sync-text,
  .uname {
    display: none;
  }
}
.search-wrap {
  width: min(360px, 36vw);
}
.topbar-spacer {
  flex: 1;
}
.sync-pill {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 5px 11px;
  border-radius: 999px;
  background: var(--bf-surface-3);
  font-size: 12px;
  font-weight: 600;
  color: var(--bf-text-2);
  white-space: nowrap;
  cursor: default;
}
.icon-btn {
  width: 38px;
  height: 38px;
  border-radius: 11px;
  border: 1px solid transparent;
  background: transparent;
  color: var(--bf-text-2);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition: background 0.15s ease, color 0.15s ease;
}
.icon-btn:hover {
  background: var(--bf-surface-3);
  color: var(--bf-primary);
}
.user-btn {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  border: 1px solid var(--bf-border);
  background: var(--bf-surface);
  border-radius: 999px;
  padding: 4px 10px 4px 4px;
  cursor: pointer;
  color: var(--bf-text-2);
  font-size: 13px;
  font-weight: 600;
  font-family: inherit;
}
.user-btn:hover {
  border-color: var(--bf-primary);
}
.avatar {
  width: 28px;
  height: 28px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  background: linear-gradient(135deg, #6366f1, #a855f7);
  color: #fff;
  font-size: 12px;
  font-weight: 700;
}
.drawer-sidebar {
  height: 100vh;
  padding: 16px 12px;
  background: var(--bf-sidebar-bg);
}
.notif-panel {
  margin: -14px;
}
.notif-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 16px 10px;
  border-bottom: 1px solid var(--bf-border);
}
.notif-title {
  font-weight: 700;
  font-size: 14px;
  display: flex;
  align-items: center;
  gap: 8px;
}
.unread-pill {
  font-size: 11px;
  padding: 1px 8px;
  border-radius: 999px;
  background: rgba(239, 68, 68, 0.14);
  color: #ef4444;
  font-weight: 700;
}
.notif-list {
  max-height: 390px;
  overflow-y: auto;
}
.notif-loading {
  padding: 32px;
  text-align: center;
}
.notif-empty {
  padding: 18px;
}
.notif-item {
  display: flex;
  gap: 10px;
  width: 100%;
  text-align: left;
  border: 0;
  background: transparent;
  padding: 11px 16px;
  cursor: pointer;
  border-bottom: 1px solid var(--bf-border);
  font-family: inherit;
  transition: background 0.12s ease;
}
.notif-item:hover {
  background: var(--bf-surface-2);
}
.notif-item.unread {
  background: color-mix(in srgb, var(--bf-primary) 6%, transparent);
}
.notif-body {
  min-width: 0;
  flex: 1;
}
.notif-item-title {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--bf-text);
}
.notif-item-title .t {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.notif-item-body {
  margin-top: 4px;
  font-size: 12px;
  color: var(--bf-text-3);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  line-height: 1.5;
}
.notif-time {
  margin-top: 4px;
  font-size: 11px;
  color: var(--bf-text-3);
}
.notif-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 16px;
  border-top: 1px solid var(--bf-border);
}
.notif-switch {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: var(--bf-text-2);
}
</style>
