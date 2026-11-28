<template>
  <div class="page-card">
    <div class="page-header"><span class="page-title">{{ t('我的资料', 'My profile') }}</span></div>
    <el-descriptions :column="1" border style="max-width: 760px">
      <el-descriptions-item :label="t('用户名', 'Username')">{{ me.name }}</el-descriptions-item>
      <el-descriptions-item :label="t('手机号码', 'Phone number')">{{ me.cellphone || t('未填写', 'Not provided') }}</el-descriptions-item>
      <el-descriptions-item :label="t('邮箱', 'Email')">{{ me.email || t('未填写', 'Not provided') }}</el-descriptions-item>
      <el-descriptions-item :label="t('可用节点数', 'Available nodes')">{{ me.node }}</el-descriptions-item>
      <el-descriptions-item :label="t('路由权限', 'Route access')">
        <el-tag :type="String(me.route) === '1' ? 'success' : 'info'" size="small">
          {{ String(me.route) === '1' ? t('已启用', 'Enabled') : t('未启用', 'Disabled') }}
        </el-tag>
      </el-descriptions-item>
      <el-descriptions-item :label="t('到期时间', 'Expires at')">{{ me.expire || t('未设置', 'Not set') }}</el-descriptions-item>
    </el-descriptions>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { t } from '../i18n'
import { auth } from '../store'

const me = computed(() => auth.user || {})
</script>
