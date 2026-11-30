<template>
  <div class="list-stack">
    <div class="page-card list-toolbar">
    <div class="page-header">
      <div class="toolbar-left">
        <template v-if="canSearch">
          <el-input v-model="search" :placeholder="t('节点名 / IP / 用户名', 'Node name / IP / username')" clearable style="width: 240px" @keyup.enter="load(1)" @clear="load(1)" />
          <el-button type="primary" :icon="Search" @click="load(1)">{{ t('搜索', 'Search') }}</el-button>
          <el-select v-model="filterUser" clearable :placeholder="t('全部用户', 'All users')" style="width: 150px" @change="load(1)">
            <el-option :label="t('标签节点', 'Tag-owned')" value="tag-owned" />
            <el-option v-for="u in filterUsers" :key="u" :label="u" :value="u" />
          </el-select>
          <el-select v-model="filterTag" clearable :placeholder="t('全部标签', 'All tags')" style="width: 140px" @change="load(1)">
            <el-option v-for="tag in filterTags" :key="tag" :label="tag" :value="tag" />
          </el-select>
          <el-select v-model="filterStatus" clearable :placeholder="t('全部状态', 'Any status')" style="width: 120px" @change="load(1)">
            <el-option :label="t('在线', 'Online')" value="online" />
            <el-option :label="t('离线', 'Offline')" value="offline" />
          </el-select>
          <el-select v-model="filterRoute" clearable :placeholder="t('全部路由', 'Any route')" style="width: 130px" @change="load(1)">
            <el-option :label="t('出口节点', 'Exit node')" value="exit" />
            <el-option :label="t('子网路由', 'Subnet router')" value="subnet" />
            <el-option :label="t('无路由', 'No route')" value="none" />
          </el-select>
          <el-button v-if="hasFilters" link @click="resetFilters">{{ t('重置', 'Reset') }}</el-button>
        </template>
      </div>
      <div class="toolbar-right">
        <el-button
          v-if="canSearch"
          class="version-tip-btn"
          :type="versionTipOpen ? 'warning' : 'info'"
          plain
          :icon="WarningFilled"
          :title="versionTipText"
          @click="versionTipOpen = !versionTipOpen"
        >{{ t('版本提醒', 'Version notice') }}</el-button>
        <el-button type="primary" plain :icon="Plus" @click="registerDlg = true">{{ t('添加节点', 'Add node') }}</el-button>
        <el-button :icon="Refresh" @click="load()">{{ t('刷新', 'Refresh') }}</el-button>
      </div>
    </div>
    </div>

    <div v-if="canSearch && versionTipOpen" class="version-hint">
      <el-icon><WarningFilled /></el-icon>
      <span>{{ t('客户端版本低于 ', 'Nodes older than ') }}<b>v1.80.0</b>{{ t(' 的节点请尽快升级', ' should be upgraded') }}</span>
    </div>

    <div class="page-card list-body">
    <el-table
      :data="rows"
      v-loading="loading"
      size="small"
      table-layout="fixed"
      style="width: 1130px; max-width: 100%"
      :default-sort="{ prop: 'online', order: 'descending' }"
      @sort-change="onSort"
    >
      <el-table-column prop="id" label="ID" width="70" sortable="custom" />
      <el-table-column v-if="isManager()" prop="userName" :label="t('用户名/标签', 'User / Tags')" width="150" show-overflow-tooltip sortable="custom">
        <template #default="{ row }">
          <template v-if="row.isTagged">
            <el-tag v-for="tag in row.tags" :key="tag" size="small" style="margin-right: 4px">{{ tag }}</el-tag>
          </template>
          <span v-else>{{ row.userName }}</span>
        </template>
      </el-table-column>
      <el-table-column prop="name" :label="t('节点名', 'Node name')" width="160" show-overflow-tooltip sortable="custom" />
      <el-table-column prop="ip" :label="t('IP地址', 'IP address')" width="150" sortable="custom">
        <template #default="{ row }">
          <span v-for="ip in (row.ip || '').split(', ').filter((i) => i && !i.includes(':'))" :key="ip" class="ip-chip">{{ ip }}</span>
        </template>
      </el-table-column>
      <el-table-column prop="online" :label="t('状态', 'Status')" width="275" sortable="custom">
        <template #default="{ row }">
          <el-tag :type="row.online ? 'success' : 'info'" size="small">{{ row.online ? t('在线', 'Online') : t('离线', 'Offline') }}</el-tag>
          <el-tag v-if="row.isExitNode" size="small" style="margin-left: 4px">Exit</el-tag>
          <el-tag v-if="row.hasSubnets" type="warning" size="small" style="margin-left: 4px">Subnet</el-tag>
          <el-tag v-if="row.Client" size="small" style="margin-left: 4px">
            v{{ (row.Client || '').split('-')[0] }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="lastTime" :label="t('最后在线', 'Last seen')" width="130" sortable="custom">
        <template #default="{ row }">
          <span :style="{ color: row.online ? '#10b981' : 'var(--text-3)' }">{{ relativeTime(row.lastTime) }}</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('操作', 'Actions')" width="190">
        <template #default="{ row }">
          <el-button size="small" link type="primary" @click="openEdit(row)">{{ t('编辑', 'Edit') }}</el-button>
          <el-button size="small" link @click="openNodeDetail(row)">{{ t('查看', 'View') }}</el-button>
          <el-button size="small" link type="danger" @click="del(row)">{{ t('删除', 'Delete') }}</el-button>
        </template>
      </el-table-column>
    </el-table>

    <TablePager v-model:page="page" v-model:limit="limit" :total="total" @change="load()" />
    </div>

    <el-dialog v-model="editDlg" :title="t('编辑节点', 'Edit node')" width="500px">
      <el-form :label-position="narrow ? 'top' : 'right'" :label-width="narrow ? 'auto' : '80px'">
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

    <el-dialog v-model="detailDlg" :title="t('节点详情', 'Node details')" width="720px" destroy-on-close @closed="onDetailClosed">
      <NodeDetailContent v-if="detailDlg && detailNodeId" :node-id="detailNodeId" />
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
import { ElMessage } from 'element-plus/es/components/message/index'
import { ElMessageBox } from 'element-plus/es/components/message-box/index'
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import NodeDetailContent from '../components/NodeDetailContent.vue'
import TablePager from '../components/TablePager.vue'
import { Search, Refresh, Plus } from '@element-plus/icons-vue'
import api, { ok } from '../api'
import { t, apiMsg, okCancel } from '../i18n'
import { isManager } from '../store'
import { useNarrow } from '../useMedia'
import { useCachedFilters } from '../useCachedFilters'

const narrow = useNarrow()
const route = useRoute()
const router = useRouter()
const rows = ref([])
const total = ref(0)
const page = ref(1)
const limit = ref(10)
const search = ref('')
const { filterUser, filterTag, filterStatus, filterRoute } = useCachedFilters('hs-filters-nodes', {
  filterUser: '',
  filterTag: '',
  filterStatus: '',
  filterRoute: '',
})
const filterUsers = ref([])
const filterTags = ref([])
const hasFilters = computed(() => !!(filterUser.value || filterTag.value || filterStatus.value || filterRoute.value))
// 低版本节点提醒：工具栏只放一个按钮，具体提示显示在表格上方，可折叠
const versionTipOpen = ref(true)
const versionTipText = computed(() => t('客户端版本低于 v1.80.0 的节点请尽快升级', 'Nodes running a client older than v1.80.0 should be upgraded'))
const loading = ref(false)
// 排序：空字符串表示交给后端默认规则（在线优先、最后在线、IP）
const sortKey = ref('')
const sortOrder = ref('')

function onSort({ prop, order }) {
  sortKey.value = prop || ''
  sortOrder.value = order || ''
  load(1)
}

// 普通用户/用户视图只看到自己的节点，按用户名搜索没有意义
const canSearch = computed(() => isManager())
watch(canSearch, (v) => {
  if (!v && (search.value || hasFilters.value)) {
    search.value = ''
    resetFilters(false)
    load(1)
  }
})

function resetFilters(reload = true) {
  filterUser.value = ''
  filterTag.value = ''
  filterStatus.value = ''
  filterRoute.value = ''
  if (reload) load(1)
}

async function loadFilterOptions() {
  try {
    const [userRes, tagRes] = await Promise.all([
      api.users({ page: 1, limit: -1 }),
      api.tagOptions(),
    ])
    if (ok(userRes)) filterUsers.value = (userRes.data || []).map((r) => r.userName).filter(Boolean)
    if (ok(tagRes)) filterTags.value = tagRes.data || []
  } catch (e) { /* 筛选选项拿不到时仍可搜索 */ }
}

const editDlg = ref(false)
const editRow = ref(null)
const editName = ref('')
const editTags = ref([])
const editSaving = ref(false)
const detailDlg = ref(false)
const detailNodeId = ref(null)
const tagOptions = ref([])
const registerDlg = ref(false)
const registerKey = ref('')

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
    const res = await api.nodes({
      page: page.value,
      limit: limit.value,
      search_name: search.value,
      filter_user: filterUser.value,
      filter_tag: filterTag.value,
      filter_status: filterStatus.value,
      filter_route: filterRoute.value,
      sort: sortKey.value,
      order: sortOrder.value,
    })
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

function openNodeDetail(row) {
  detailNodeId.value = row.id
  detailDlg.value = true
}

function openFromQuery(id) {
  if (!id) return
  detailNodeId.value = id
  detailDlg.value = true
}

function onDetailClosed() {
  if (route.query.view) router.replace('/nodes')
}

watch(() => route.query.view, (id) => openFromQuery(id))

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

onMounted(() => {
  openFromQuery(route.query.view)
  load()
  if (canSearch.value) loadFilterOptions()
})
</script>

<style scoped>
.page-header { flex-wrap: wrap; row-gap: 10px; }
/* 筛选很多，固定两行：第一行搜索与筛选，第二行操作按钮，避免挤成一行 */
.list-toolbar .toolbar-left { flex: 1 1 100%; }
.list-toolbar .toolbar-right { flex: 1 1 100%; justify-content: flex-start; }
.edit-tip { color: var(--warn); font-size: 12px; line-height: 1.5; margin-top: 6px; }
.version-hint {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: -4px 4px 0;
  color: var(--danger);
  font-size: 12.5px;
  line-height: 1.5;
}
.version-hint .el-icon { font-size: 14px; flex: none; }
</style>
