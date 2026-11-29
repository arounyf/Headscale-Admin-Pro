<template>
  <div class="page-card">
    <div class="page-header"><span class="page-title">{{ t('修改密码', 'Change password') }}</span></div>
    <el-form :model="form" :label-position="narrow ? 'top' : 'right'" :label-width="narrow ? 'auto' : '100px'" style="max-width: 560px">
      <el-form-item :label="t('当前密码', 'Current password')">
        <el-input v-model="form.password" type="password" show-password />
      </el-form-item>
      <el-form-item :label="t('新密码', 'New password')">
        <el-input v-model="form.confirmPassword" type="password" show-password />
      </el-form-item>
      <el-form-item :label="t('确认新密码', 'Confirm new password')">
        <el-input v-model="form.new_password" type="password" show-password />
      </el-form-item>
      <el-form-item>
        <el-button type="primary" :loading="loading" @click="submit">{{ t('确认修改', 'Update password') }}</el-button>
      </el-form-item>
    </el-form>
  </div>
</template>

<script setup>
import { ElMessage } from 'element-plus/es/components/message/index'
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import api, { ok } from '../api'
import { t, apiMsg } from '../i18n'
import { clearAuth } from '../store'
import { useNarrow } from '../useMedia'

const narrow = useNarrow()
const router = useRouter()
const form = ref({ password: '', confirmPassword: '', new_password: '' })
const loading = ref(false)

async function submit() {
  loading.value = true
  try {
    const res = await api.changePassword(form.value)
    if (ok(res)) {
      ElMessage.success(t('修改成功，请重新登录', 'Password changed, please sign in again'))
      clearAuth()
      router.push('/login')
    } else ElMessage.error(apiMsg(res.msg, '修改失败', 'Failed to change password'))
  } finally { loading.value = false }
}
</script>
