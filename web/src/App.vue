<script setup lang="ts">
import { computed, onMounted, watch } from 'vue'
import {
  NConfigProvider,
  NDialogProvider,
  NNotificationProvider,
  NMessageProvider,
  NGlobalStyle,
  zhCN,
  dateZhCN,
  darkTheme,
} from 'naive-ui'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useRouter } from 'vue-router'
import { getThemeOverrides } from '@/theme'

const app = useAppStore()
const auth = useAuthStore()
const router = useRouter()

app.initTheme()

const overrides = computed(() => getThemeOverrides(app.resolvedDark))
const theme = computed(() => (app.resolvedDark ? darkTheme : null))

onMounted(async () => {
  window.addEventListener('bugflow:unauthorized', () => {
    app.closeSSE()
  })
})

// Connect SSE when authenticated, disconnect on logout.
watch(
  () => auth.user,
  (user) => {
    if (user) {
      app.connectSSE()
      app.fetchMeta()
      app.fetchOverview()
    } else {
      app.closeSSE()
    }
  },
  { immediate: true },
)

// If router redirects to login after auth clear, store still has user stale; handled by unauthorized listener.
void router
</script>

<template>
  <n-config-provider :theme="theme" :theme-overrides="overrides" :locale="zhCN" :date-locale="dateZhCN">
    <n-global-style />
    <n-dialog-provider>
      <n-notification-provider>
        <n-message-provider>
          <router-view />
        </n-message-provider>
      </n-notification-provider>
    </n-dialog-provider>
  </n-config-provider>
</template>
