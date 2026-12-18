<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { NIcon, NBadge } from 'naive-ui'
import {
  GridOutline,
  ServerOutline,
  HardwareChipOutline,
  SettingsOutline,
  NotificationsOutline,
  BugOutline,
  TimeOutline,
  SparklesOutline,
} from '@vicons/ionicons5'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { STATUS_GROUPS, groupCounts, normalizeStatusGroupKey } from '@/constants/statusGroups'

const emit = defineEmits<{ (e: 'navigate'): void }>()
const app = useAppStore()
const auth = useAuthStore()
const route = useRoute()
const router = useRouter()

const statuses = computed(() => {
  const totals = app.columnCounts && Object.keys(app.columnCounts).length ? app.columnCounts : groupCounts(app.counts || {})
  return STATUS_GROUPS.map((g) => ({ ...g, count: totals[g.key] || 0 }))
})

const navItems = computed(() => [
  { to: '/tickets', label: '工单看板', icon: GridOutline, badge: app.totalAll, active: route.path === '/tickets' || route.path.startsWith('/tickets/') },
  { to: '/history', label: '历史任务', icon: TimeOutline, badge: 0, active: route.path === '/history' },
  { to: '/assistant', label: 'AI 助手', icon: SparklesOutline, badge: 0, active: route.path === '/assistant' },
  { to: '/resources', label: '资源管理', icon: ServerOutline, badge: 0, active: route.path === '/resources' },
  { to: '/agents', label: 'Agent 管理', icon: HardwareChipOutline, badge: 0, active: route.path === '/agents' },
  { to: '/settings', label: '设置', icon: SettingsOutline, badge: 0, active: route.path === '/settings' },
  { to: '/notifications', label: '通知中心', icon: NotificationsOutline, badge: app.unread, active: route.path === '/notifications', danger: true },
])

function goStatus(key: string) {
  router.push({ path: '/tickets', query: { status: key } })
  emit('navigate')
}

function isStatusActive(key: string) {
  const current = typeof route.query.status === 'string' ? normalizeStatusGroupKey(route.query.status) : ''
  return route.path === '/tickets' && current === key
}
</script>

<template>
  <div class="sidebar-inner">
    <div class="brand">
      <div class="brand-logo">
        <n-icon :component="BugOutline" :size="24" />
      </div>
      <div class="brand-text">
        <div class="brand-name">BugFlow</div>
        <div class="brand-sub">禅道工单 · Worker 管控</div>
      </div>
    </div>

    <nav class="nav">
      <router-link
        v-for="item in navItems"
        :key="item.to"
        :to="item.to"
        class="nav-item"
        :class="{ active: item.active }"
        @click="emit('navigate')"
      >
        <n-icon :component="item.icon" :size="18" />
        <span class="label">{{ item.label }}</span>
        <span v-if="item.badge > 0" class="nav-badge" :class="{ danger: item.danger }">{{ item.badge > 99 ? '99+' : item.badge }}</span>
      </router-link>
    </nav>

    <div class="section-title">工单状态分布</div>
    <div class="status-list">
      <button
        v-for="st in statuses"
        :key="st.key"
        class="status-item"
        :class="{ active: isStatusActive(st.key) }"
        type="button"
        @click="goStatus(st.key)"
      >
        <span class="bf-dot" :style="{ background: st.color }" />
        <span class="label">{{ st.label }}</span>
        <span class="count" :style="{ color: st.count ? st.color : undefined }">{{ st.count }}</span>
      </button>
    </div>

    <div class="sidebar-footer">
      <div class="sync-mini">
        <span class="bf-dot" :class="{ pulse: app.syncStatus.running }" :style="{ background: app.syncStatus.running ? '#3b82f6' : app.syncStatus.last_run?.status === 'failed' ? '#ef4444' : app.syncStatus.last_run?.status === 'warning' ? '#f59e0b' : '#10b981' }" />
        <span>{{ app.syncStatus.running ? '禅道同步中…' : app.syncStatus.last_run ? '禅道同步 ' + app.syncStatus.last_run.status : '尚未同步' }}</span>
      </div>
      <div class="version-line">BugFlow v{{ app.version }} · {{ auth.user?.username || 'admin' }}</div>
    </div>
  </div>
</template>

<style scoped>
.sidebar-inner {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  overflow: hidden;
  padding: 4px 4px 10px;
  color: var(--bf-sidebar-text);
}
.brand {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 6px 8px 18px;
}
.brand-logo {
  width: 40px;
  height: 40px;
  border-radius: 13px;
  display: grid;
  place-items: center;
  color: #fff;
  background: linear-gradient(135deg, #6366f1, #a855f7 60%, #ec4899);
  box-shadow: 0 8px 22px rgba(99, 102, 241, 0.45);
}
.brand-name {
  font-size: 19px;
  font-weight: 800;
  letter-spacing: -0.02em;
  color: #fff;
  line-height: 1.1;
}
.brand-sub {
  font-size: 11px;
  color: var(--bf-sidebar-muted);
  margin-top: 4px;
  letter-spacing: 0.02em;
}
.nav {
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.nav-item {
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 10px 12px;
  border-radius: 11px;
  color: var(--bf-sidebar-text);
  font-size: 13.5px;
  font-weight: 600;
  transition: background 0.15s ease, color 0.15s ease, transform 0.15s ease;
  position: relative;
}
.nav-item:hover {
  background: rgba(255, 255, 255, 0.06);
  color: #fff;
}
.nav-item.active {
  background: linear-gradient(100deg, rgba(99, 102, 241, 0.9), rgba(139, 92, 246, 0.82));
  color: #fff;
  box-shadow: 0 8px 22px rgba(79, 70, 229, 0.32);
}
.nav-item .label {
  flex: 1;
}
.nav-badge {
  font-size: 11px;
  font-weight: 700;
  min-width: 22px;
  text-align: center;
  padding: 1px 7px;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.14);
  color: #fff;
}
.nav-badge.danger {
  background: #ef4444;
  color: #fff;
}
.nav-item.active .nav-badge {
  background: rgba(255, 255, 255, 0.24);
}
.nav-item.active .nav-badge.danger {
  background: #fff;
  color: #dc2626;
}
.section-title {
  flex-shrink: 0;
  margin: 22px 10px 8px;
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.12em;
  color: var(--bf-sidebar-muted);
  text-transform: uppercase;
}
.status-list {
  display: flex;
  flex-direction: column;
  gap: 1px;
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding-right: 2px;
}
.status-item {
  display: flex;
  align-items: center;
  gap: 9px;
  width: 100%;
  padding: 6px 10px;
  border: 0;
  background: transparent;
  color: var(--bf-sidebar-text);
  font-size: 12.5px;
  border-radius: 8px;
  cursor: pointer;
  text-align: left;
  transition: background 0.12s ease;
  font-family: inherit;
}
.status-item:hover {
  background: rgba(255, 255, 255, 0.06);
  color: #fff;
}
.status-item.active {
  background: rgba(255, 255, 255, 0.1);
  color: #fff;
}
.status-item .label {
  flex: 1;
}
.status-item .count {
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  color: var(--bf-sidebar-muted);
  font-size: 12px;
}
.sidebar-footer {
  flex-shrink: 0;
  margin-top: 14px;
  padding: 12px 10px 2px;
  border-top: 1px solid rgba(255, 255, 255, 0.08);
}
.sync-mini {
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 11.5px;
  color: var(--bf-sidebar-text);
}
.version-line {
  margin-top: 6px;
  font-size: 10.5px;
  color: var(--bf-sidebar-muted);
}
</style>
