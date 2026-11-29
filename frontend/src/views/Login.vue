<template>
  <div class="login-page">
    <AuthBackdrop />
    <EntryControls />
    <div class="login-left">
      <div class="login-art">
        <AuthGlobe />
      </div>
      <div class="login-slogan">{{ t('异地组网，无处不在', 'Mesh networking, everywhere') }}</div>
      <div class="login-slogan-sub">{{ t('Headscale 控制台 · 节点、路由、ACL 一站式管理', 'Headscale console · nodes, routes and ACL in one place') }}</div>
    </div>

    <div class="login-right">
      <div class="login-form">
        <div class="login-mobile-brand">
          <img :src="logoUrl" alt="logo" />
          <span>{{ t('异地组网', 'Mesh networking') }}</span>
        </div>
        <h2>{{ t('欢迎回来', 'Welcome back') }}</h2>
        <div class="login-sub">{{ t('请输入账号和密码登录', 'Sign in with your username and password') }}</div>

        <el-form :model="form" @submit.prevent>
          <el-form-item>
            <el-input v-model="form.username" :placeholder="t('用户名', 'Username')" size="large" :prefix-icon="User" />
          </el-form-item>
          <el-form-item>
            <el-input
              v-model="form.password"
              type="password"
              :placeholder="t('密码', 'Password')"
              size="large"
              show-password
              :prefix-icon="Lock"
              @keyup.enter="submit"
            />
          </el-form-item>
          <el-form-item>
            <div style="display: flex; gap: 10px; width: 100%">
              <el-input
                v-model="form.vercode"
                :placeholder="t('验证码', 'Verification code')"
                size="large"
                :prefix-icon="Key"
                @keyup.enter="submit"
              />
              <img :src="captchaSrc" class="captcha-img" :title="t('点击刷新', 'Click to refresh')" @click="refreshCaptcha" />
            </div>
          </el-form-item>
          <el-form-item>
            <div style="display: flex; justify-content: space-between; width: 100%">
              <el-link v-if="regOpen" type="primary" :underline="false" @click="$router.push('/register')">{{ t('注册账号', 'Create account') }}</el-link>
              <el-link type="info" :underline="false" style="margin-left: auto" @click="$router.push('/forgot')">{{ t('忘记密码？', 'Forgot password?') }}</el-link>
            </div>
          </el-form-item>
          <el-button type="primary" size="large" style="width: 100%; height: 44px" :loading="loading" @click="submit">
            {{ t('登 录', 'Sign in') }}
          </el-button>
        </el-form>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ElMessage } from 'element-plus/es/components/message/index'
import logoUrl from '../assets/logo.svg'
import EntryControls from '../components/EntryControls.vue'
import AuthBackdrop from '../components/AuthBackdrop.vue'
import AuthGlobe from '../components/AuthGlobe.vue'
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { User, Lock, Key } from '@element-plus/icons-vue'
import api, { ok } from '../api'
import { auth, fetchMe } from '../store'
import { t, apiMsg } from '../i18n'

const route = useRoute()
const router = useRouter()
const form = ref({ username: '', password: '', vercode: '' })
const loading = ref(false)
const regOpen = ref(false)
const captchaSrc = ref('')
let captchaUuid = ''

// 只接受站内相对路径，避免 ?redirect= 被拿去做开放重定向。
function safeRedirect(value) {
  return typeof value === 'string' && value.startsWith('/') && !value.startsWith('//')
    ? value
    : ''
}

function uuid() {
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
    const r = (Math.random() * 16) | 0
    return (c === 'x' ? r : (r & 0x3) | 0x8).toString(16)
  })
}

function refreshCaptcha() {
  captchaUuid = uuid()
  captchaSrc.value = api.captchaUrl(captchaUuid) + '&t=' + Date.now()
}

refreshCaptcha()

onMounted(async () => {
  try {
    const res = await api.regConfig()
    if (ok(res)) regOpen.value = !!res.data?.open
  } catch (e) { /* 取不到配置时保守隐藏注册入口 */ }
})

async function submit() {
  if (!form.value.username || !form.value.password || !form.value.vercode) {
    ElMessage.warning(t('请填写完整', 'Please fill in all fields'))
    return
  }
  loading.value = true
  try {
    const res = await api.login({ ...form.value, captcha_uuid: captchaUuid })
    if (ok(res)) {
      ElMessage.success(t('登录成功', 'Signed in successfully'))
      await fetchMe(true)
      // 节点注册流程会带 redirect=/register/<auth_id>，登录后整页回到服务端
      // 地址完成注册，而不是进控制台。
      const redirect = safeRedirect(route.query.redirect)
      if (redirect) {
        window.location.replace(redirect)
        return
      }
      router.push(auth?.user?.role === 'manager' ? '/dashboard' : '/nodes')
    } else {
      ElMessage.error(apiMsg(res.msg, '登录失败', 'Sign-in failed'))
      refreshCaptcha()
    }
  } catch (e) {
    ElMessage.error(apiMsg(e.response?.data?.msg, '登录失败', 'Sign-in failed'))
    refreshCaptcha()
  } finally {
    loading.value = false
  }
}
</script>
