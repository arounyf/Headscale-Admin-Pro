<template>
  <div class="login-page">
    <AuthBackdrop />
    <EntryControls />
    <div class="login-left">
      <div class="login-art"><AuthGlobe /></div>
      <div class="login-slogan">{{ t('异地组网，无处不在', 'Mesh networking, everywhere') }}</div>
      <div class="login-slogan-sub">{{ t('Headscale 控制台 · 节点、路由、ACL 一站式管理', 'Headscale console · nodes, routes and ACL in one place') }}</div>
    </div>
    <div class="login-right">
    <div class="login-form" style="max-width: 380px">
      <h2>{{ t('账户注册', 'Create account') }}</h2>
      <el-form :model="form" label-width="0">
        <el-form-item><el-input v-model="form.username" :placeholder="t('用户名（字母开头，3-20 位）', 'Username (starts with a letter, 3-20 chars)')" :prefix-icon="User" /></el-form-item>
        <el-form-item><el-input v-model="form.phone" :placeholder="t('手机号', 'Phone number')" :prefix-icon="Iphone" /></el-form-item>
        <el-form-item><el-input v-model="form.password" type="password" show-password :placeholder="t('密码（3-20 位）', 'Password (3-20 chars)')" :prefix-icon="Lock" /></el-form-item>
        <el-form-item><el-input v-model="form.confirmPassword" type="password" show-password :placeholder="t('确认密码', 'Confirm password')" :prefix-icon="Lock" /></el-form-item>
        <el-form-item><el-input v-model="form.email" :placeholder="t('邮箱', 'Email')" :prefix-icon="Message" /></el-form-item>
        <el-form-item>
          <div style="display: flex; gap: 10px; width: 100%">
            <el-input v-model="form.vercode" :placeholder="emailVerify ? t('邮箱验证码', 'Email verification code') : t('验证码', 'Verification code')" :prefix-icon="Key" />
            <img v-if="!emailVerify" :src="captchaSrc" class="captcha-img" @click="refreshCaptcha" />
            <el-button v-else :disabled="countdown > 0" @click="sendCode">
              {{ countdown > 0 ? t('{n} 秒后重发', 'Resend in {n}s', { n: countdown }) : t('发送验证码', 'Send code') }}
            </el-button>
          </div>
        </el-form-item>
        <el-form-item>
          <el-checkbox v-model="form.agreement">{{ t('同意用户协议', 'I agree to the user agreement') }}</el-checkbox>
        </el-form-item>
        <el-button type="primary" size="large" style="width: 100%" :loading="loading" @click="submit">{{ t('注册', 'Register') }}</el-button>
      </el-form>
      <div style="margin-top: 14px; text-align: center">
        <el-link type="primary" :underline="false" @click="$router.push('/login')">{{ t('用已有帐号登入', 'Sign in with an existing account') }}</el-link>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ElMessage } from 'element-plus/es/components/message/index'
import { ElMessageBox } from 'element-plus/es/components/message-box/index'
import logoUrl from '../assets/logo.svg'
import EntryControls from '../components/EntryControls.vue'
import AuthBackdrop from '../components/AuthBackdrop.vue'
import AuthGlobe from '../components/AuthGlobe.vue'
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { User, Lock, Key, Iphone, Message } from '@element-plus/icons-vue'
import api, { ok } from '../api'
import { t, apiMsg, okCancel } from '../i18n'

const router = useRouter()
const form = ref({ username: '', phone: '', password: '', confirmPassword: '', email: '', vercode: '', agreement: false })
const loading = ref(false)
const emailVerify = ref(false)
const regOpen = ref(true)
const captchaSrc = ref('')
const countdown = ref(0)
let captchaUuid = ''
let timer = null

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

async function sendCode() {
  if (!form.value.email) { ElMessage.warning(t('请先填写邮箱', 'Please enter your email first')); return }
  try {
    const res = await api.sendEmailCode(form.value.email)
    if (ok(res)) {
      ElMessage.success(apiMsg(res.msg, '验证码已发送', 'Verification code sent'))
      countdown.value = 60
      timer = setInterval(() => {
        countdown.value--
        if (countdown.value <= 0) clearInterval(timer)
      }, 1000)
    } else ElMessage.error(apiMsg(res.msg, '发送失败', 'Failed to send'))
  } catch (e) {
    ElMessage.error(apiMsg(e.response?.data?.msg, '发送失败', 'Failed to send'))
  }
}

async function submit() {
  if (!regOpen.value) { ElMessage.warning(t('当前服务器已关闭对外注册', 'Registration is disabled on this server')); return }
  if (!form.value.agreement) { ElMessage.warning(t('请勾选同意用户协议', 'Please accept the user agreement')); return }
  if (form.value.password !== form.value.confirmPassword) { ElMessage.warning(t('两次密码不一致', 'Passwords do not match')); return }
  loading.value = true
  try {
    const res = await api.register({ ...form.value, captcha_uuid: captchaUuid })
    if (ok(res)) {
      ElMessageBox.alert(apiMsg(res.msg, '注册成功', 'Registration successful'), t('注册成功', 'Registration successful'), { type: 'success', ...okCancel() })
        .then(() => router.push('/login'))
    } else { ElMessage.error(apiMsg(res.msg, '注册失败', 'Registration failed')); refreshCaptcha() }
  } finally { loading.value = false }
}

onMounted(async () => {
  refreshCaptcha()
  try {
    const res = await api.regConfig()
    if (ok(res)) {
      regOpen.value = !!res.data.open
      emailVerify.value = !!res.data.email_verify
      if (!regOpen.value) {
        ElMessage.warning(t('当前服务器已关闭对外注册', 'Registration is disabled on this server'))
        router.replace('/login')
      }
    }
  } catch (e) { /* ignore */ }
})
</script>
