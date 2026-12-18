import { defineStore } from 'pinia'
import { ref } from 'vue'
import { api } from '@/api/client'

export const useAuthStore = defineStore('auth', () => {
  const user = ref<{ username: string } | null>(null)
  const loaded = ref(false)
  const loading = ref(false)

  async function ensureLoaded() {
    if (loaded.value) return
    loading.value = true
    try {
      const res = await api<{ user: { username: string } }>('/auth/me')
      user.value = res.user
    } catch {
      user.value = null
    } finally {
      loaded.value = true
      loading.value = false
    }
  }

  async function login(username: string, password: string) {
    const res = await api<{ user: { username: string } }>('/auth/login', {
      method: 'POST',
      body: { username, password },
    })
    user.value = res.user
    loaded.value = true
    return res.user
  }

  async function logout() {
    try {
      await api('/auth/logout', { method: 'POST', body: {} })
    } catch {
      // ignore logout errors
    }
    user.value = null
    loaded.value = true
  }

  function clear() {
    user.value = null
  }

  return { user, loaded, loading, ensureLoaded, login, logout, clear }
})
