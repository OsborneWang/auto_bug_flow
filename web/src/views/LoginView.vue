<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { NInput, NButton, NIcon, NAlert } from 'naive-ui'
import { BugOutline, LockClosedOutline, PersonOutline, ArrowForwardOutline, FlashOutline, ShieldCheckmarkOutline, GitNetworkOutline, PulseOutline } from '@vicons/ionicons5'
import { useAuthStore } from '@/stores/auth'
import { ApiError } from '@/api/client'

const auth = useAuthStore()
const router = useRouter()
const route = useRoute()

const username = ref('admin')
const password = ref('')
const loading = ref(false)
const errorMsg = ref('')
const usernameRef = ref<InstanceType<typeof NInput> | null>(null)
const passwordRef = ref<InstanceType<typeof NInput> | null>(null)

const features = [
  { icon: ShieldCheckmarkOutline, title: '只读禅道同步', desc: '轮询指派给我的 Bug，保留原始快照与变更事件，绝不回写禅道。' },
  { icon: GitNetworkOutline, title: '人工门禁与计划', desc: '清晰直派或与只读分析师讨论、版本化计划审批后进入队列。' },
  { icon: FlashOutline, title: 'Pi Worker 实时流', desc: '独立进程组执行，SSE 实时输出、工具动作与模型/思考等级强制核验。' },
  { icon: PulseOutline, title: '槽位资源租约', desc: '5 槽位端口对、隔离 worktree 与专属数据库，验收合并后自动清理复查。' },
]

async function submit() {
  if (loading.value) return
  errorMsg.value = ''
  if (!username.value.trim() || !password.value) {
    errorMsg.value = '请输入账号和密码'
    return
  }
  loading.value = true
  try {
    await auth.login(username.value.trim(), password.value)
    const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : '/tickets'
    router.push(redirect.startsWith('/') ? redirect : '/tickets')
  } catch (e) {
    errorMsg.value = e instanceof ApiError ? e.message : '登录失败，请稍后重试'
    password.value = ''
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  if (window.innerWidth > 720) {
    usernameRef.value?.focus()
  }
})
</script>

<template>
  <div class="login-page">
    <div class="hero">
      <div class="hero-bg" />
      <div class="hero-content">
        <div class="hero-brand">
          <div class="logo"><n-icon :component="BugOutline" :size="28" /></div>
          <div>
            <div class="name">BugFlow</div>
            <div class="tag">禅道 Bug 工单 · Worker 管控面板</div>
          </div>
        </div>
        <h1>让每一条 Bug<br /><span>都有迹可循、有人把关。</span></h1>
        <p class="lead">从禅道同步到验收合并，把分析、派单、实时执行、租约资源与清理收敛到一个清晰的控制台。</p>
        <div class="features">
          <div v-for="f in features" :key="f.title" class="feature">
            <div class="f-icon"><n-icon :component="f.icon" :size="18" /></div>
            <div>
              <div class="f-title">{{ f.title }}</div>
              <div class="f-desc">{{ f.desc }}</div>
            </div>
          </div>
        </div>
        <div class="hero-foot">只读同步 · 人工批准 · 安全合并推送 · 自动清理回收</div>
      </div>
    </div>

    <div class="form-side">
      <div class="login-card">
        <div class="card-badge">管理员登录</div>
        <h2>欢迎回来</h2>
        <p class="sub">使用部署时提供的管理员凭据进入 BugFlow 控制台。</p>

        <n-alert v-if="errorMsg" type="error" :show-icon="true" style="margin-bottom: 16px">{{ errorMsg }}</n-alert>

        <form @submit.prevent="submit">
          <label class="field-label">账号</label>
          <n-input ref="usernameRef" v-model:value="username" size="large" placeholder="管理员账号" autocomplete="username" :disabled="loading">
            <template #prefix><n-icon :component="PersonOutline" /></template>
          </n-input>

          <label class="field-label" style="margin-top: 16px">密码</label>
          <n-input
            ref="passwordRef"
            v-model:value="password"
            type="password"
            show-password-on="click"
            size="large"
            placeholder="请输入密码"
            autocomplete="current-password"
            :disabled="loading"
            @keyup.enter="submit"
          >
            <template #prefix><n-icon :component="LockClosedOutline" /></template>
          </n-input>

          <n-button attr-type="submit" type="primary" size="large" block :loading="loading" style="margin-top: 24px" class="submit-btn">
            进入控制台
            <template #icon><n-icon :component="ArrowForwardOutline" /></template>
          </n-button>
        </form>

        <div class="hint">
          <strong>安全说明：</strong>会话使用 HttpOnly + SameSite=Lax Cookie，由服务端会话表管理并可随时吊销；连续失败会触发登录限速。
        </div>
      </div>
      <div class="copyright">BugFlow v1.0 · 独立部署的禅道工单与 Worker 管控服务</div>
    </div>
  </div>
</template>

<style scoped>
.login-page {
  height: 100vh;
  height: 100dvh;
  min-height: 0;
  overflow-y: auto;
  display: grid;
  grid-template-columns: minmax(0, 1.12fr) minmax(0, 0.88fr);
  background: var(--bf-bg);
}
.hero {
  position: relative;
  overflow: hidden;
  color: #eef2ff;
  padding: 54px 58px;
  display: flex;
  align-items: center;
  background: #0d1226;
}
.hero-bg {
  position: absolute;
  inset: 0;
  background: radial-gradient(720px 520px at 10% 8%, rgba(99, 102, 241, 0.55), transparent 62%),
    radial-gradient(620px 480px at 92% 88%, rgba(168, 85, 247, 0.42), transparent 60%),
    radial-gradient(400px 300px at 70% 12%, rgba(20, 184, 166, 0.25), transparent 60%),
    linear-gradient(150deg, #0b1022 0%, #141a3a 55%, #1c1846 100%);
}
.hero-bg::after {
  content: '';
  position: absolute;
  inset: 0;
  background-image: linear-gradient(rgba(255, 255, 255, 0.045) 1px, transparent 1px),
    linear-gradient(90deg, rgba(255, 255, 255, 0.045) 1px, transparent 1px);
  background-size: 46px 46px;
  mask-image: radial-gradient(ellipse at 35% 35%, black 20%, transparent 78%);
}
.hero-content {
  position: relative;
  z-index: 1;
  max-width: 560px;
}
.hero-brand {
  display: flex;
  align-items: center;
  gap: 14px;
  margin-bottom: 46px;
}
.logo {
  width: 52px;
  height: 52px;
  border-radius: 16px;
  display: grid;
  place-items: center;
  background: linear-gradient(135deg, #6366f1, #a855f7 60%, #ec4899);
  box-shadow: 0 12px 32px rgba(99, 102, 241, 0.5);
}
.name {
  font-size: 25px;
  font-weight: 800;
  letter-spacing: -0.02em;
}
.tag {
  font-size: 12px;
  color: #a5b4fc;
  margin-top: 3px;
}
.hero h1 {
  font-size: clamp(32px, 3.8vw, 46px);
  line-height: 1.18;
  font-weight: 800;
  letter-spacing: -0.03em;
  margin: 0 0 18px;
}
.hero h1 span {
  background: linear-gradient(100deg, #a5b4fc, #c4b5fd 45%, #5eead4);
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
}
.lead {
  color: #c7d2fe;
  font-size: 14.5px;
  line-height: 1.75;
  margin: 0 0 34px;
  max-width: 480px;
}
.features {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
}
.feature {
  display: flex;
  gap: 11px;
  padding: 14px;
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.055);
  border: 1px solid rgba(255, 255, 255, 0.09);
  backdrop-filter: blur(8px);
}
.f-icon {
  width: 34px;
  height: 34px;
  border-radius: 10px;
  flex-shrink: 0;
  display: grid;
  place-items: center;
  background: rgba(129, 140, 248, 0.22);
  color: #c7d2fe;
}
.f-title {
  font-size: 13px;
  font-weight: 700;
  margin-bottom: 4px;
}
.f-desc {
  font-size: 11.8px;
  line-height: 1.55;
  color: #a5b4fc;
}
.hero-foot {
  margin-top: 36px;
  font-size: 11.5px;
  letter-spacing: 0.08em;
  color: #818cf8;
  text-transform: uppercase;
}
.form-side {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 40px 28px;
  position: relative;
}
.login-card {
  width: 100%;
  max-width: 400px;
  background: var(--bf-surface);
  border: 1px solid var(--bf-border);
  border-radius: 22px;
  padding: 36px 34px 30px;
  box-shadow: var(--bf-shadow-lg);
}
.card-badge {
  display: inline-block;
  font-size: 11.5px;
  font-weight: 700;
  letter-spacing: 0.06em;
  color: var(--bf-primary);
  background: var(--bf-primary-soft);
  padding: 4px 10px;
  border-radius: 999px;
  margin-bottom: 16px;
}
.login-card h2 {
  margin: 0 0 6px;
  font-size: 26px;
  font-weight: 800;
  letter-spacing: -0.02em;
  color: var(--bf-text);
}
.sub {
  margin: 0 0 24px;
  color: var(--bf-text-3);
  font-size: 13px;
  line-height: 1.6;
}
.field-label {
  display: block;
  font-size: 12.5px;
  font-weight: 700;
  color: var(--bf-text-2);
  margin-bottom: 7px;
}
.submit-btn {
  height: 44px;
  font-size: 14px;
  background: linear-gradient(100deg, #6366f1, #8b5cf6);
  border: 0;
  box-shadow: 0 10px 24px rgba(99, 102, 241, 0.35);
}
.hint {
  margin-top: 22px;
  font-size: 11.8px;
  line-height: 1.65;
  color: var(--bf-text-3);
  background: var(--bf-surface-2);
  border: 1px dashed var(--bf-border-strong);
  border-radius: 12px;
  padding: 11px 13px;
}
.hint strong {
  color: var(--bf-text-2);
}
.copyright {
  margin-top: 22px;
  font-size: 11.5px;
  color: var(--bf-text-3);
}
@media (max-width: 980px) {
  .login-page {
    grid-template-columns: 1fr;
  }
  .hero {
    padding: 34px 26px 30px;
  }
  .features {
    display: none;
  }
  .hero-brand {
    margin-bottom: 24px;
  }
  .lead {
    margin-bottom: 0;
  }
  .hero-foot {
    display: none;
  }
}
@media (max-width: 720px) {
  .form-side {
    padding: 24px 16px 40px;
  }
  .hero h1 {
    font-size: 26px;
  }
}
</style>
