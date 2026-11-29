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
    <div class="login-form">
      <h2>{{ t('找回密码', 'Reset password') }}</h2>
      <el-form :model="form">
        <el-form-item><el-input v-model="form.username" :placeholder="t('用户名', 'Username')" :prefix-icon="User" /></el-form-item>
        <el-form-item><el-input v-model="form.email" :placeholder="t('注册时填写的邮箱', 'Email used at registration')" :prefix-icon="Message" /></el-form-item>
        <el-form-item>
          <div style="display: flex; gap: 10px; width: 100%">
            <el-input v-model="form.vercode" :placeholder="t('验证码', 'Verification code')" :prefix-icon="Key" />
            <img :src="captchaSrc" class="captcha-img" @click="refreshCaptcha" />
          </div>
        </el-form-item>
        <el-button type="primary" size="large" style="width: 100%" :loading="loading" @click="submit">
          {{ t('重置密码并发送到邮箱', 'Reset password and send via email') }}
        </el-button>
      </el-form>
      <div style="margin-top: 14px; text-align: center">
        <el-link type="info" :underline="false" @click="$router.push('/login')">{{ t('返回登录', 'Back to sign in') }}</el-link>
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
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { User, Key, Message } from '@element-plus/icons-vue'
import api, { ok } from '../api'
import { t, apiMsg, okCancel } from '../i18n'

const router = useRouter()
const form = ref({ username: '', email: '', vercode: '' })
const captchaSrc = ref('')
const loading = ref(false)
let captchaUuid = ''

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

async function submit() {
  if (!form.value.username || !form.value.email || !form.value.vercode) {
    ElMessage.warning(t('请填写完整', 'Please fill in all fields'))
    return
  }
  loading.value = true
  try {
    const res = await api.forgotPassword({ ...form.value, captcha_uuid: captchaUuid })
    if (ok(res)) {
      ElMessageBox.alert(apiMsg(res.msg, '新密码已发送至邮箱', 'New password sent to your email'), t('已重置', 'Password reset'), { type: 'success', ...okCancel() })
        .then(() => router.push('/login'))
    } else { ElMessage.error(apiMsg(res.msg, '操作失败', 'Operation failed')); refreshCaptcha() }
  } finally { loading.value = false }
}
</script>
