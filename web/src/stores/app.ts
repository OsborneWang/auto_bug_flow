import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { api } from '@/api/client'
import type { AppEvent, Notification } from '@/types'

export type ThemeMode = 'system' | 'light' | 'dark'
type EventListener = (ev: AppEvent) => void

export const useAppStore = defineStore('app', () => {
  // ---- theme ----
  const themeMode = ref<ThemeMode>((localStorage.getItem('bugflow-theme') as ThemeMode) || 'system')
  const systemDark = ref(false)
  let mediaQuery: MediaQueryList | null = null
  const resolvedDark = computed(() => themeMode.value === 'dark' || (themeMode.value === 'system' && systemDark.value))

  function applyTheme() {
    document.documentElement.classList.toggle('dark', resolvedDark.value)
    document.documentElement.style.colorScheme = resolvedDark.value ? 'dark' : 'light'
  }
  function initTheme() {
    if (typeof window === 'undefined') return
    mediaQuery = window.matchMedia('(prefers-color-scheme: dark)')
    systemDark.value = mediaQuery.matches
    mediaQuery.addEventListener('change', (e) => {
      systemDark.value = e.matches
      applyTheme()
    })
    applyTheme()
  }
  function setThemeMode(mode: ThemeMode) {
    themeMode.value = mode
    localStorage.setItem('bugflow-theme', mode)
    applyTheme()
  }

  // ---- meta & overview ----
  const meta = ref<any>({
    statuses: [],
    clarity: [],
    thinking_levels: [],
    roles: [],
    runtimes: [],
    version: '',
  })
  const counts = ref<Record<string, number>>({})
  const totalAll = ref(0)
  const columnCounts = ref<Record<string, number>>({})
  const syncStatus = ref<any>({ enabled: true, interval_minutes: 10, running: false, last_run: null })
  const notifications = ref<Notification[]>([])
  const unread = ref(0)
  const ticketRevision = ref(0)
  const slotRevision = ref(0)
  const profileRevision = ref(0)
  const settingsRevision = ref(0)
  const syncRevision = ref(0)
  const version = ref('1.0.0')

  const browserNotifyEnabled = ref(localStorage.getItem('bugflow-browser-notify') === '1')

  async function fetchMeta() {
    if (meta.value.statuses?.length) return meta.value
    try {
      meta.value = await api('/meta')
      version.value = meta.value.version || '1.0.0'
    } catch {
      // ignore
    }
    return meta.value
  }

  async function fetchOverview() {
    try {
      const [list, sync, unreadRes] = await Promise.all([
        api('/tickets?page_size=1'),
        api('/sync/status'),
        api('/notifications/unread-count'),
      ])
      counts.value = list.counts || {}
      columnCounts.value = (list as any).column_counts || {}
      totalAll.value = list.total_all || 0
      syncStatus.value = sync
      unread.value = unreadRes.unread || 0
    } catch {
      // silent; 401 handled globally
    }
  }

  async function loadNotifications() {
    const res = await api<{ items: Notification[]; unread: number }>('/notifications?limit=60')
    notifications.value = res.items || []
    unread.value = res.unread || 0
  }

  async function markRead(id: number) {
    const res = await api<{ unread: number }>(`/notifications/${id}/read`, { method: 'POST', body: {} })
    unread.value = res.unread ?? unread.value
    const n = notifications.value.find((x) => x.id === id)
    if (n && !n.read_at) n.read_at = new Date().toISOString()
  }

  async function markAllRead() {
    await api('/notifications/read-all', { method: 'POST', body: {} })
    unread.value = 0
    const now = new Date().toISOString()
    notifications.value.forEach((n) => {
      if (!n.read_at) n.read_at = now
    })
  }

  function setBrowserNotify(enabled: boolean) {
    browserNotifyEnabled.value = enabled
    localStorage.setItem('bugflow-browser-notify', enabled ? '1' : '0')
  }

  async function enableBrowserNotify() {
    if (!('Notification' in window)) return false
    if (Notification.permission === 'granted') {
      setBrowserNotify(true)
      return true
    }
    const perm = await Notification.requestPermission()
    if (perm === 'granted') {
      setBrowserNotify(true)
      return true
    }
    return false
  }

  function showBrowserNotification(n: Notification) {
    if (!browserNotifyEnabled.value) return
    if (typeof Notification === 'undefined' || Notification.permission !== 'granted') return
    try {
      const notif = new Notification(n.title, { body: n.body || '', tag: `bugflow-${n.id}` })
      notif.onclick = () => {
        window.focus()
        notif.close()
      }
    } catch {
      // ignore
    }
  }

  // ---- SSE ----
  let es: EventSource | null = null
  let refreshTimer: number | undefined
  const listeners = new Set<EventListener>()

  function onEvent(fn: EventListener): () => void {
    listeners.add(fn)
    return () => listeners.delete(fn)
  }

  function scheduleRefresh() {
    if (refreshTimer) return
    refreshTimer = window.setTimeout(() => {
      refreshTimer = undefined
      fetchOverview()
    }, 350)
  }

  function handleEvent(ev: AppEvent) {
    switch (ev.type) {
      case 'notification': {
        const n: Notification | undefined = ev.data?.notification
        if (n && !notifications.value.some((x) => x.id === n.id)) {
          notifications.value.unshift(n)
          if (notifications.value.length > 80) notifications.value.pop()
        }
        if (typeof ev.data?.unread === 'number') unread.value = ev.data.unread
        if (n) showBrowserNotification(n)
        break
      }
      case 'ticket.updated':
      case 'ticket.deleted': {
        ticketRevision.value++
        scheduleRefresh()
        break
      }
      case 'slot.updated': {
        slotRevision.value++
        scheduleRefresh()
        break
      }
      case 'profile.updated': {
        profileRevision.value++
        break
      }
      case 'settings.updated': {
        settingsRevision.value++
        scheduleRefresh()
        break
      }
      case 'sync.status': {
        if (ev.data?.run) syncStatus.value = { ...syncStatus.value, last_run: ev.data.run }
        syncStatus.value = { ...syncStatus.value, running: ev.data?.status === 'running' }
        syncRevision.value++
        if (ev.data?.status !== 'running') scheduleRefresh()
        break
      }
      default:
        break
    }
    listeners.forEach((fn) => {
      try {
        fn(ev)
      } catch {
        // ignore listener errors
      }
    })
  }

  function connectSSE() {
    if (es || typeof EventSource === 'undefined') return
    es = new EventSource('/api/v1/events', { withCredentials: true })
    es.onmessage = (msg) => {
      try {
        const ev = JSON.parse(msg.data) as AppEvent
        if (ev && ev.type) handleEvent(ev)
      } catch {
        // ignore malformed event
      }
    }
    es.onerror = () => {
      // EventSource reconnects automatically; refresh overview when back.
      scheduleRefresh()
    }
  }

  function closeSSE() {
    if (es) {
      es.close()
      es = null
    }
  }

  return {
    themeMode,
    resolvedDark,
    initTheme,
    setThemeMode,
    meta,
    fetchMeta,
    counts,
    columnCounts,
    totalAll,
    syncStatus,
    fetchOverview,
    notifications,
    unread,
    loadNotifications,
    markRead,
    markAllRead,
    browserNotifyEnabled,
    setBrowserNotify,
    enableBrowserNotify,
    ticketRevision,
    slotRevision,
    profileRevision,
    settingsRevision,
    syncRevision,
    version,
    onEvent,
    connectSSE,
    closeSSE,
  }
})
