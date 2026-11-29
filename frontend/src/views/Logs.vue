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
      <el-table-column prop="content" :label="t('详情', 'Detail')" min-width="260" show-overflow-tooltip />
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
import { computed, onMounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { Search, Refresh } from '@element-plus/icons-vue'
import api, { ok } from '../api'
import { t, apiMsg } from '../i18n'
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
