<template>
  <div class="list-stack">
    <div class="page-card list-toolbar">
    <div class="page-header">
      <div v-if="canSearch" style="display: flex; gap: 10px">
        <el-input v-model="search" :placeholder="t('请输入用户名搜索', 'Search by username')" clearable style="width: 260px" @keyup.enter="load(1)" @clear="load(1)" />
        <el-button type="primary" :icon="Search" @click="load(1)">{{ t('搜索', 'Search') }}</el-button>
      </div>
      <el-button :icon="Refresh" @click="load()">{{ t('刷新', 'Refresh') }}</el-button>
    </div>
    </div>

    <div class="page-card list-body">
    <el-table :data="rows" v-loading="loading" size="small" table-layout="fixed" style="width: 1180px; max-width: 100%">
      <el-table-column prop="id" label="ID" width="70" />
      <el-table-column prop="create_time" :label="t('时间', 'Time')" width="170" />
      <el-table-column v-if="canSearch" prop="name" :label="t('用户', 'User')" width="130" show-overflow-tooltip />
      <el-table-column :label="t('操作', 'Action')" width="150" show-overflow-tooltip>
        <template #default="{ row }">{{ actionText(row) }}</template>
      </el-table-column>
      <el-table-column v-if="canSearch" :label="t('对象', 'Target')" width="170" show-overflow-tooltip>
        <template #default="{ row }">{{ row.target || '—' }}</template>
      </el-table-column>
      <el-table-column :label="t('结果', 'Result')" width="90">
        <template #default="{ row }">
          <el-tag v-if="row.result" :type="row.result === 'success' ? 'success' : 'danger'" size="small" effect="plain">
            {{ resultText(row.result) }}
          </el-tag>
          <span v-else>—</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('IP', 'IP')" width="140" show-overflow-tooltip>
        <template #default="{ row }">{{ row.ip || '—' }}</template>
      </el-table-column>
      <el-table-column prop="content" :label="t('详情', 'Detail')" min-width="260" show-overflow-tooltip>
        <template #default="{ row }">{{ contentText(row) }}</template>
      </el-table-column>
    </el-table>

    <el-pagination
      style="margin-top: 14px; justify-content: flex-end"
      layout="total, sizes, prev, pager, next"
      :total="total"
      v-model:current-page="page"
      v-model:page-size="limit"
      :page-sizes="[10, 20, 30, 50]"
      @current-change="load()"
      @size-change="load(1)"
    />
    </div>
  </div>
</template>

<script setup>
import { ElMessage } from 'element-plus/es/components/message/index'
import { computed, onMounted, ref, watch } from 'vue'
import { Search, Refresh } from '@element-plus/icons-vue'
import api, { ok } from '../api'
import { t, apiMsg, isEn } from '../i18n'
import { isManager } from '../store'

const ACTIONS = {
  login: ['登录', 'Sign in'],
  register: ['注册', 'Register'],
  'password.reset': ['重置密码', 'Reset password'],
  'password.change': ['修改密码', 'Change password'],
  'node.rename': ['重命名节点', 'Rename node'],
  'node.delete': ['删除节点', 'Delete node'],
  'node.tags': ['设置节点标签', 'Set node tags'],
  'node.register': ['注册节点', 'Register node'],
  'user.expire': ['修改到期时间', 'Update expiry'],
  'user.node_limit': ['修改节点限制', 'Update node limit'],
  'user.delete': ['删除用户', 'Delete user'],
  'user.enable': ['启用用户', 'Enable user'],
  'user.disable': ['停用用户', 'Disable user'],
  'user.route': ['修改路由权限', 'Update route access'],
  'route.enable': ['启用路由', 'Enable route'],
  'route.disable': ['停用路由', 'Disable route'],
  'acl.save': ['保存 ACL', 'Save ACL'],
  'key.create': ['创建密钥', 'Create key'],
  'key.delete': ['删除密钥', 'Delete key'],
  'headscale.restart': ['重启 headscale', 'Restart headscale'],
  'settings.update': ['修改系统设置', 'Update settings'],
  'dns.update': ['修改 DNS', 'Update DNS'],
}

function actionText(row) {
  const item = ACTIONS[row.action]
  if (item) return t(item[0], item[1])
  if (row.content) return t('旧日志', 'Legacy log')
  return '—'
}

function resultText(result) {
  if (result === 'success') return t('成功', 'Success')
  if (result === 'failure') return t('失败', 'Failed')
  return result
}

// 设置项的英文名，日志详情里的中文列表（「服务地址、SMTP 服务器」）逐项替换。
const SETTING_EN = {
  '服务地址': 'Server URL',
  '默认节点限制': 'Default node limit',
  '对外注册': 'Open registration',
  '新用户默认天数': 'Default days',
  'SMTP 服务器': 'SMTP server',
  'SMTP 端口': 'SMTP port',
  'SMTP 登录用户': 'SMTP user',
  'SMTP 授权码': 'SMTP auth code',
  '发件邮箱': 'From address',
  '发件昵称': 'Sender name',
  'SMTP 加密方式': 'SMTP encryption',
  '邮箱验证注册': 'Email verification',
  '记录登录 IP': 'Log login IPs',
}

function settingListEN(text) {
  return text
    .split('、')
    .map((s) => SETTING_EN[s] || s)
    .join(', ')
}

// 后端把详情写成中文；英文模式下按稳定格式翻译，认不出的保留原文。
const CONTENT_EN = [
  [/^新用户注册$/, 'New user registered'],
  [/^注册失败：(.+)，用户 (.+)$/, 'Registration failed: $1 (user $2)'],
  [/^登录失败：用户名不存在$/, 'Sign-in failed: user not found'],
  [/^登录失败：密码错误$/, 'Sign-in failed: wrong password'],
  [/^登录失败：账号已停用$/, 'Sign-in failed: account disabled'],
  [/^登录成功$/, 'Signed in'],
  [/^节点注册成功。节点IP：(.+)$/, 'Node registered. Node IP: $1'],
  [/^节点添加成功。节点IP：(.+)$/, 'Node added. Node IP: $1'],
  [/^通过邮箱重置密码$/, 'Password reset via email'],
  [/^重命名节点为：(.+)$/, 'Renamed node: $1'],
  [/^删除节点：(.+)$/, 'Deleted node: $1'],
  [/^设置节点标签：(.+) -> (.+)$/, 'Set node tags: $1 -> $2'],
  [/^修改用户到期时间：(.+) -> (.+)$/, 'Updated user expiry: $1 -> $2'],
  [/^修改用户节点限制：(.+) -> (.+)$/, 'Updated user node limit: $1 -> $2'],
  [/^删除用户：(.+)$/, 'Deleted user: $1'],
  [/^启用用户：(.+)$/, 'Enabled user: $1'],
  [/^停用用户：(.+)$/, 'Disabled user: $1'],
  [/^修改用户路由权限：(.+) -> (.+)$/, 'Updated user route access: $1 -> $2'],
  [/^启用路由：(.+)$/, 'Enabled route: $1'],
  [/^停用路由：(.+)$/, 'Disabled route: $1'],
  [/^保存 ACL 策略$/, 'Saved ACL policy'],
  [/^创建预授权密钥：(.+)，有效期 (\d+) 天$/, 'Created pre-auth key: $1, valid $2 days'],
  [/^删除预授权密钥：ID (\d+)$/, 'Deleted pre-auth key: ID $1'],
  [/^重启 headscale$/, 'Restarted headscale'],
  [/^修改密码$/, 'Changed password'],
  [/^修改系统设置：(.+)$/, (m, list) => 'Updated settings: ' + settingListEN(list)],
  [/^修改 DNS 配置：(.+)$/, (m, list) => 'Updated DNS config: ' + settingListEN(list)],
]

function contentText(row) {
  const c = row.content || ''
  if (!c) return '—'
  if (!isEn.value) return c
  for (const [re, out] of CONTENT_EN) {
    const m = c.match(re)
    if (m) return typeof out === 'function' ? out(...m) : c.replace(re, out)
  }
  return c
}

const rows = ref([])
const total = ref(0)
const page = ref(1)
const limit = ref(10)
const search = ref('')
const loading = ref(false)

// 普通用户/用户视图只能看到自己的日志，按用户名搜索没有意义
const canSearch = computed(() => isManager())
watch(canSearch, (v) => {
  if (!v && search.value) { search.value = ''; load(1) }
})

async function load(p) {
  if (p) page.value = p
  loading.value = true
  try {
    const res = await api.logs({ page: page.value, limit: limit.value, search_name: search.value })
    if (ok(res)) { total.value = res.count || 0; rows.value = res.data || [] }
    else ElMessage.error(apiMsg(res.msg, '加载失败', 'Failed to load'))
  } finally { loading.value = false }
}

onMounted(() => load())
</script>
