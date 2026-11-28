<template>
  <div class="list-stack">
    <div class="page-card list-toolbar">
    <div class="page-header">
      <div class="toolbar-left">
        <template v-if="canSearch">
          <el-input v-model="search" :placeholder="t('请输入用户名搜索', 'Search by username')" clearable style="width: 260px" @keyup.enter="load(1)" @clear="load(1)" />
          <el-button type="primary" :icon="Search" @click="load(1)">{{ t('搜索', 'Search') }}</el-button>
        </template>
        <span class="version-tip">
          <el-icon><WarningFilled /></el-icon>
          {{ t('客户端版本低于 ', 'Nodes older than ') }}<b>v1.80.0</b>{{ t(' 的节点请尽快升级', ' should be upgraded') }}
        </span>
      </div>
      <div class="toolbar-right">
        <el-button type="primary" plain :icon="Plus" @click="registerDlg = true">{{ t('添加节点', 'Add node') }}</el-button>
        <el-button :icon="Refresh" @click="load()">{{ t('刷新', 'Refresh') }}</el-button>
      </div>
    </div>
    </div>

    <div class="page-card list-body">
    <el-table :data="rows" v-loading="loading" size="small" table-layout="fixed" style="width: 1110px; max-width: 100%">
      <el-table-column prop="id" label="ID" width="70" />
      <el-table-column :label="t('用户名/标签', 'User / Tags')" width="150" show-overflow-tooltip>
        <template #default="{ row }">
          <template v-if="row.isTagged">
            <el-tag v-for="tag in row.tags" :key="tag" size="small" style="margin-right: 4px">{{ tag }}</el-tag>
          </template>
          <span v-else>{{ row.userName }}</span>
        </template>
      </el-table-column>
      <el-table-column prop="name" :label="t('节点名', 'Node name')" width="160" show-overflow-tooltip />
      <el-table-column :label="t('IP地址', 'IP address')" width="220">
        <template #default="{ row }">
          <span v-for="ip in (row.ip || '').split(', ').filter((i) => i && !i.includes(':'))" :key="ip" class="ip-chip">{{ ip }}</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('状态', 'Status')" width="180">
        <template #default="{ row }">
          <el-tag :type="row.online ? 'success' : 'info'" size="small">{{ row.online ? t('在线', 'Online') : t('离线', 'Offline') }}</el-tag>
          <el-tag v-if="row.isExitNode" size="small" style="margin-left: 4px">Exit</el-tag>
          <el-tag v-if="row.hasSubnets" type="warning" size="small" style="margin-left: 4px">Subnet</el-tag>
          <el-tag v-if="row.Client" size="small" style="margin-left: 4px">
            v{{ (row.Client || '').split('-')[0] }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('最后在线', 'Last seen')" width="130">
        <template #default="{ row }">
          <span :style="{ color: row.online ? '#10b981' : 'var(--text-3)' }">{{ relativeTime(row.lastTime) }}</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('操作', 'Actions')" width="200">
        <template #default="{ row }">
          <el-button size="small" link type="primary" @click="openEdit(row)">{{ t('编辑', 'Edit') }}</el-button>
          <el-button size="small" link @click="showDetail(row)">{{ t('查看', 'View') }}</el-button>
          <el-button size="small" link type="danger" @click="del(row)">{{ t('删除', 'Delete') }}</el-button>
        </template>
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

    <el-dialog v-model="editDlg" :title="t('编辑节点', 'Edit node')" width="500px">
      <el-form label-width="80px">
        <el-form-item :label="t('节点名', 'Node name')">
          <el-input v-model="editName" :placeholder="t('节点名称', 'Node name')" @keyup.enter="saveEdit" />
        </el-form-item>
        <el-form-item :label="t('标签', 'Tags')">
          <el-select v-model="editTags" multiple filterable :placeholder="t('不设置标签则保持原归属', 'Leave empty to keep current ownership')" style="width: 100%">
            <el-option v-for="tag in tagOptions" :key="tag" :label="tag" :value="tag" />
          </el-select>
          <div class="edit-tip">{{ t('修改标签会改变节点归属且不可撤销，撤销只能删除节点重新注册', 'Changing tags changes node ownership and cannot be undone; reverting requires deleting and re-registering the node') }}</div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="editDlg = false">{{ t('取消', 'Cancel') }}</el-button>
        <el-button type="primary" :loading="editSaving" @click="saveEdit">{{ t('保存', 'Save') }}</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="detailDlg" :title="t('节点详情', 'Node details')" width="560px">
      <el-descriptions :column="1" border size="small">
        <el-descriptions-item v-for="item in detailRows" :key="item.label" :label="item.label">{{ item.value || '-' }}</el-descriptions-item>
      </el-descriptions>
    </el-dialog>

    <el-dialog v-model="registerDlg" :title="t('添加节点', 'Add node')" width="460px">
      <el-input v-model="registerKey" :placeholder="t('请输入节点注册密钥（authID / nodekey）', 'Enter the node registration key (authID / nodekey)')" />
      <div style="color: var(--text-3); font-size: 12px; margin-top: 8px">
        {{ t('节点用交互方式登录时，浏览器地址里的 /register/ 后面那串就是。', 'When a node logs in interactively, it is the string after /register/ in the browser address bar.') }}
      </div>
      <template #footer>
        <el-button @click="registerDlg = false">{{ t('取消', 'Cancel') }}</el-button>
        <el-button type="primary" @click="doRegister">{{ t('注册', 'Register') }}</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Search, Refresh, Plus } from '@element-plus/icons-vue'
import api, { ok } from '../api'
import { t, apiMsg, okCancel } from '../i18n'
import { isManager } from '../store'

const rows = ref([])
const total = ref(0)
const page = ref(1)
const limit = ref(10)
const search = ref('')
const loading = ref(false)

// 普通用户/用户视图只看到自己的节点，按用户名搜索没有意义
const canSearch = computed(() => isManager())
watch(canSearch, (v) => {
  if (!v && search.value) { search.value = ''; load(1) }
})

const editDlg = ref(false)
const editRow = ref(null)
const editName = ref('')
const editTags = ref([])
const editSaving = ref(false)
const detailDlg = ref(false)
const detailData = ref(null)
const tagOptions = ref([])
const registerDlg = ref(false)
const registerKey = ref('')

// 详情行的文案在浏览器渲染时再取 t()，切换语言后弹窗内容跟着变
const detailRows = computed(() => {
  const d = detailData.value
  if (!d) return []
  return [
    { label: t('节点名', 'Node name'), value: d.name },
    { label: t('主机名', 'Hostname'), value: d.hostname },
    { label: t('用户名', 'User'), value: d.isTagged ? t('标签归属', 'Tag-owned') : d.userName },
    { label: t('标签', 'Tags'), value: (d.tags || []).join(', ') },
    { label: t('邮箱', 'Email'), value: d.userEmail },
    { label: 'IPv4', value: d.ipv4 },
    { label: 'IPv6', value: d.ipv6 },
    { label: t('客户端版本', 'Client version'), value: d.Client },
    { label: t('操作系统', 'OS'), value: `${d.OS || ''} ${d.OSVersion || ''}`.trim() },
    { label: t('发行版', 'Distro'), value: `${d.Distro || ''} ${d.DistroVersion || ''}`.trim() },
    { label: t('架构', 'Architecture'), value: d.Machine },
    { label: t('发布路由', 'Advertised routes'), value: d.Routes },
    { label: t('创建时间', 'Created'), value: d.createdAt },
    { label: t('最后在线', 'Last seen'), value: d.lastSeen },
  ]
})

function relativeTime(str) {
  if (!str) return '-'
  const ts = new Date(str.replace(' ', 'T')).getTime()
  if (Number.isNaN(ts)) return str
  const diff = Date.now() - ts
  if (diff < 60 * 1000) return t('刚刚', 'just now')
  if (diff < 3600 * 1000) return t('{n} 分钟前', '{n} min ago', { n: Math.floor(diff / 60000) })
  if (diff < 86400 * 1000) return t('{n} 小时前', '{n} hr ago', { n: Math.floor(diff / 3600000) })
  if (diff < 30 * 86400 * 1000) return t('{n} 天前', '{n} days ago', { n: Math.floor(diff / 86400000) })
  return str.slice(0, 10)
}

async function load(p) {
  if (p) page.value = p
  loading.value = true
  try {
    const res = await api.nodes({ page: page.value, limit: limit.value, search_name: search.value })
    if (ok(res)) {
      total.value = res.count || 0
      rows.value = res.data || []
    } else ElMessage.error(apiMsg(res.msg, '加载失败', 'Failed to load'))
  } finally {
    loading.value = false
  }
}

async function openEdit(row) {
  editRow.value = row
  editName.value = row.name || ''
  editTags.value = [...(row.tags || [])]
  try {
    const res = await api.tagOptions()
    if (ok(res)) tagOptions.value = res.data || []
  } catch (e) { /* 标签列表取不到时仍可改名 */ }
  editDlg.value = true
}

async function saveEdit() {
  const row = editRow.value
  const name = editName.value.trim()
  if (!name) { ElMessage.warning(t('节点名不能为空', 'Node name cannot be empty')); return }

  const nameChanged = name !== row.name
  const oldTags = [...(row.tags || [])].sort().join(',')
  const newTags = [...editTags.value].sort().join(',')
  const tagsChanged = oldTags !== newTags

  if (!nameChanged && !tagsChanged) { editDlg.value = false; return }
  if (tagsChanged && !editTags.value.length) { ElMessage.warning(t('至少选择一个标签', 'Select at least one tag')); return }

  if (tagsChanged) {
    try {
      await ElMessageBox.confirm(t('修改标签会改变节点归属且不可撤销，确认保存？', 'Changing tags changes node ownership and cannot be undone. Save anyway?'), t('确认', 'Confirm'), { type: 'warning', ...okCancel() })
    } catch (e) { return }
  }

  editSaving.value = true
  try {
    if (nameChanged) {
      const res = await api.renameNode({ nodeId: row.id, nodeName: name })
      if (!ok(res)) { ElMessage.error(apiMsg(res.msg, '修改节点名失败', 'Failed to rename node')); return }
    }
    if (tagsChanged) {
      const res = await api.setTags({ node_id: row.id, tags: editTags.value.join(',') })
      if (!ok(res)) { ElMessage.error(apiMsg(res.msg, '修改标签失败', 'Failed to update tags')); return }
    }
    ElMessage.success(t('已保存', 'Saved'))
    editDlg.value = false
    load()
  } finally {
    editSaving.value = false
  }
}

async function showDetail(row) {
  const res = await api.nodeInfo({ NodeId: row.id })
  if (ok(res) && res.data?.length) {
    detailData.value = res.data[0]
    detailDlg.value = true
  } else ElMessage.error(apiMsg(res.msg, '获取详情失败', 'Failed to load details'))
}

async function del(row) {
  try {
    await ElMessageBox.confirm(t('确认删除节点 {name}？', 'Delete node {name}?', { name: row.name }), t('删除节点', 'Delete node'), { type: 'warning', ...okCancel() })
  } catch (e) { return }
  const res = await api.deleteNode({ NodeId: row.id })
  if (ok(res)) { ElMessage.success(t('删除成功', 'Deleted')); load() }
  else ElMessage.error(apiMsg(res.msg, '删除失败', 'Failed to delete'))
}

async function doRegister() {
  if (!registerKey.value.trim()) { ElMessage.warning(t('请输入注册密钥', 'Enter the registration key')); return }
  const res = await api.registerNode({ nodekey: registerKey.value.trim() })
  if (ok(res)) {
    ElMessage.success(t('节点添加成功', 'Node added'))
    registerDlg.value = false
    registerKey.value = ''
    load()
  } else ElMessage.error(apiMsg(res.msg, '注册失败', 'Registration failed'))
}

onMounted(() => load())
</script>

<style scoped>
.page-header { flex-wrap: wrap; row-gap: 10px; }
.edit-tip { color: var(--warn); font-size: 12px; line-height: 1.5; margin-top: 6px; }
.version-tip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 32px;
  margin-left: 2px;
  color: var(--warn);
  font-size: 12.5px;
  line-height: 1;
  white-space: nowrap;
}
.version-tip .el-icon { font-size: 14px; }
</style>
