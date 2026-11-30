<template>
  <div class="list-stack">
    <div class="page-card list-toolbar">
      <div class="page-header">
        <div style="display: flex; gap: 10px; flex-wrap: wrap; align-items: center">
          <el-input v-model="search" :placeholder="t('请输入用户名搜索', 'Search by username')" clearable style="width: 240px" @keyup.enter="load(1)" @clear="load(1)" />
          <el-button type="primary" :icon="Search" @click="load(1)">{{ t('搜索', 'Search') }}</el-button>
          <template v-if="isManager()">
            <el-select v-model="filterRole" clearable :placeholder="t('全部角色', 'All roles')" style="width: 130px" @change="load(1)">
              <el-option :label="t('超级管理员', 'Admin')" value="manager" />
              <el-option :label="t('普通用户', 'User')" value="user" />
            </el-select>
            <el-select v-model="filterStatus" clearable :placeholder="t('全部状态', 'Any status')" style="width: 120px" @change="load(1)">
              <el-option :label="t('启用', 'Enabled')" value="enabled" />
              <el-option :label="t('停用', 'Disabled')" value="disabled" />
            </el-select>
            <el-select v-model="filterExpire" clearable :placeholder="t('全部到期', 'Any expiry')" style="width: 130px" @change="load(1)">
              <el-option :label="t('未到期', 'Active')" value="active" />
              <el-option :label="t('已到期', 'Expired')" value="expired" />
              <el-option :label="t('未设置', 'Not set')" value="none" />
            </el-select>
            <el-select v-model="filterRoute" clearable :placeholder="t('全部路由权限', 'Any route access')" style="width: 140px" @change="load(1)">
              <el-option :label="t('允许', 'Allowed')" value="allowed" />
              <el-option :label="t('禁止', 'Blocked')" value="blocked" />
            </el-select>
            <el-select v-model="filterOnline" clearable :placeholder="t('全部在线状态', 'Any online state')" style="width: 150px" @change="load(1)">
              <el-option :label="t('有在线节点', 'Has online node')" value="has" />
              <el-option :label="t('无在线节点', 'No online node')" value="none" />
            </el-select>
            <el-button v-if="hasFilters" link @click="resetFilters">{{ t('重置', 'Reset') }}</el-button>
          </template>
        </div>
        <el-button :icon="Refresh" @click="load()">{{ t('刷新', 'Refresh') }}</el-button>
      </div>
    </div>

    <div class="page-card list-body">
      <el-table
        :data="rows"
        v-loading="loading"
        size="small"
        table-layout="fixed"
        style="width: 1200px; max-width: 100%"
        :default-sort="{ prop: 'online', order: 'descending' }"
        @sort-change="onSort"
      >
        <el-table-column prop="id" label="ID" width="70" sortable="custom" />
        <el-table-column prop="userName" :label="t('用户名', 'User')" width="170" show-overflow-tooltip sortable="custom" />
        <el-table-column prop="role" :label="t('角色', 'Role')" width="120" sortable="custom">
          <template #default="{ row }">
            <el-tag :type="row.role === 'manager' ? 'success' : 'info'" size="small">
              {{ row.role === 'manager' ? t('超级管理员', 'Admin') : t('普通用户', 'User') }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="expire" :label="t('到期时间', 'Expires')" width="200" sortable="custom">
          <template #default="{ row }">
            <span v-if="!row.expire" style="color: var(--text-3)">{{ t('未设置', 'Not set') }}</span>
            <span v-else-if="isExpired(row.expire_iso)" style="color: var(--danger)">{{ t('已到期', 'Expired') }}</span>
            <span v-else>{{ row.expire }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="node" :label="t('节点限制', 'Limit')" width="100" sortable="custom">
          <template #default="{ row }">{{ row.node }}</template>
        </el-table-column>
        <el-table-column prop="online" :label="t('节点（在线/总）', 'Nodes (online/total)')" width="150" sortable="custom">
          <template #default="{ row }">
            <span :style="{ color: row.online ? 'var(--success)' : 'var(--text-3)' }">{{ row.online }}</span>
            <span style="color: var(--text-3)"> / {{ row.nodes }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="route" :label="t('路由权限', 'Route')" width="100" sortable="custom">
          <template #default="{ row }">
            <el-tag :type="row.routeOn ? 'success' : 'info'" size="small" effect="plain">
              {{ row.routeOn ? t('允许', 'Allowed') : t('禁止', 'Blocked') }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="enable" :label="t('状态', 'Status')" width="100" sortable="custom">
          <template #default="{ row }">
            <el-tag :type="row.enableOn ? 'success' : 'danger'" size="small" effect="plain">
              {{ row.enableOn ? t('启用', 'Enabled') : t('停用', 'Disabled') }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('操作', 'Actions')" width="230">
          <template #default="{ row }">
            <el-button size="small" type="primary" link @click="openEdit(row)">{{ t('编辑', 'Edit') }}</el-button>
            <el-button v-if="isManager()" size="small" link @click="openGroups(row)">{{ t('分组', 'Groups') }}</el-button>
            <el-button size="small" link @click="showDetail(row)">{{ t('查看', 'View') }}</el-button>
            <el-button size="small" type="danger" link @click="del(row)">{{ t('删除', 'Delete') }}</el-button>
          </template>
        </el-table-column>
      </el-table>

      <TablePager v-model:page="page" v-model:limit="limit" :total="total" @change="load()" />
    </div>

    <el-dialog v-model="editDlg" :title="t('编辑用户', 'Edit user')" width="460px">
      <el-form :label-position="narrow ? 'top' : 'right'" :label-width="narrow ? 'auto' : (isEn ? '110px' : '90px')">
        <el-form-item :label="t('用户名', 'User')">
          <span>{{ editRow?.userName }}</span>
        </el-form-item>
        <el-form-item :label="t('到期时间', 'Expires')">
          <el-date-picker v-model="editForm.expire" type="datetime" :placeholder="t('留空表示不设置到期', 'Leave empty for no expiry')"
            format="YYYY-MM-DD HH:mm:ss" value-format="YYYY-MM-DD HH:mm:ss" style="width: 100%" />
        </el-form-item>
        <el-form-item :label="t('节点限制', 'Node limit')">
          <el-input-number v-model="editForm.node" :min="0" :max="9999" controls-position="right" style="width: 140px" />
        </el-form-item>
        <el-form-item :label="t('路由权限', 'Route access')">
          <el-switch v-model="editForm.routeOn" />
        </el-form-item>
        <el-form-item :label="t('账号状态', 'Account')">
          <el-switch v-model="editForm.enableOn" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="editDlg = false">{{ t('取消', 'Cancel') }}</el-button>
        <el-button type="primary" :loading="editSaving" @click="saveEdit">{{ t('保存', 'Save') }}</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="groupDlg" :title="t('ACL 分组', 'ACL groups') + (groupUser ? ' · ' + groupUser.userName : '')" width="480px">
      <div v-if="!allGroups.length" class="group-empty">{{ t('策略里还没有分组，可以在下面新建。', 'No groups in the policy yet. Create one below.') }}</div>
      <el-checkbox-group v-else v-model="selectedGroups" class="group-list">
        <el-checkbox v-for="g in allGroups" :key="g" :value="g">{{ g }}</el-checkbox>
      </el-checkbox-group>
      <div class="group-new">
        <el-input v-model="newGroup" placeholder="group:dev" @keyup.enter="addNewGroup" />
        <el-button @click="addNewGroup">{{ t('添加', 'Add') }}</el-button>
      </div>
      <div class="edit-tip">{{ t('分组名单保存在 ACL 策略里；保存会重新生成策略文本，注释会被移除。', 'Group membership lives in the ACL policy; saving regenerates the policy text and drops comments.') }}</div>
      <template #footer>
        <el-button @click="groupDlg = false">{{ t('取消', 'Cancel') }}</el-button>
        <el-button type="primary" :loading="groupSaving" @click="saveGroups">{{ t('保存', 'Save') }}</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="detailDlg" :title="t('用户信息', 'User details')" width="820px" @opened="renderStatsChart">
      <el-descriptions :column="narrow ? 1 : 2" border size="small">
        <el-descriptions-item :label="t('用户名', 'User')">{{ detail.userName }}</el-descriptions-item>
        <el-descriptions-item :label="t('手机号码', 'Phone')">{{ detail.cellphone || t('未填写', 'Not set') }}</el-descriptions-item>
        <el-descriptions-item :label="t('邮箱', 'Email')">{{ detail.email || t('未填写', 'Not set') }}</el-descriptions-item>
        <el-descriptions-item :label="t('注册时间', 'Registered')">{{ detail.createTime || '-' }}</el-descriptions-item>
        <el-descriptions-item :label="t('到期时间', 'Expires')">{{ detail.expire || t('未设置', 'Not set') }}</el-descriptions-item>
        <el-descriptions-item :label="t('节点限制', 'Node limit')">{{ detail.node }}</el-descriptions-item>
      </el-descriptions>

      <div class="analysis-head">
        <div>
          <span class="analysis-title">{{ t('分析汇总', 'Analytics') }}</span>
          <span class="analysis-sub">{{ t('创建节点 / 登录次数', 'Created nodes / logins') }}</span>
        </div>
        <el-radio-group v-model="statDays" size="small" @change="loadStats">
          <el-radio-button :value="1">{{ t('1 天', '1 day') }}</el-radio-button>
          <el-radio-button :value="3">{{ t('3 天', '3 days') }}</el-radio-button>
          <el-radio-button :value="7">{{ t('7 天', '7 days') }}</el-radio-button>
          <el-radio-button :value="15">{{ t('15 天', '15 days') }}</el-radio-button>
          <el-radio-button :value="30">{{ t('30 天', '30 days') }}</el-radio-button>
        </el-radio-group>
      </div>

      <div class="stat-chips">
        <div class="stat-chip"><span>{{ t('创建节点', 'Created nodes') }}</span><b>{{ stats.total.nodes }}</b></div>
        <div class="stat-chip"><span>{{ t('登录次数', 'Logins') }}</span><b>{{ stats.total.logins }}</b></div>
      </div>

      <div ref="userChartEl" class="user-chart" v-loading="statsLoading" :element-loading-text="t('加载统计数据', 'Loading stats')"></div>
    </el-dialog>
  </div>
</template>

<script setup>
import { ElMessage } from 'element-plus/es/components/message/index'
import { ElMessageBox } from 'element-plus/es/components/message-box/index'
import { computed, onMounted, ref, watch } from 'vue'
import * as echarts from 'echarts/core'
import { LineChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'

echarts.use([LineChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer])
import { Search, Refresh } from '@element-plus/icons-vue'
import TablePager from '../components/TablePager.vue'
import api, { ok } from '../api'
import { t, apiMsg, isEn, okCancel } from '../i18n'
import { theme } from '../theme'
import { useNarrow } from '../useMedia'
import { isManager } from '../store'
import { asUserReference, isValidGroupName, parsePolicy, serializePolicy } from '../aclPolicy'

const narrow = useNarrow()
const rows = ref([])
const total = ref(0)
const page = ref(1)
const limit = ref(10)
const search = ref('')
const filterRole = ref('')
const filterStatus = ref('')
const filterExpire = ref('')
const filterRoute = ref('')
const filterOnline = ref('')
const hasFilters = computed(() => !!(filterRole.value || filterStatus.value || filterExpire.value || filterRoute.value || filterOnline.value))
const loading = ref(false)

function resetFilters() {
  filterRole.value = ''
  filterStatus.value = ''
  filterExpire.value = ''
  filterRoute.value = ''
  filterOnline.value = ''
  load(1)
}
// 排序：空字符串表示不指定，由后端用默认规则（在线节点多的在前）
const sortKey = ref('')
const sortOrder = ref('')

function onSort({ prop, order }) {
  sortKey.value = prop || ''
  sortOrder.value = order || ''
  load(1)
}

const editDlg = ref(false)
const editRow = ref(null)
const editSaving = ref(false)
const editForm = ref({ expire: '', node: 0, routeOn: false, enableOn: false })

const detailDlg = ref(false)
const detail = ref({})

const groupDlg = ref(false)
const groupUser = ref(null)
const groupSaving = ref(false)
const allGroups = ref([])
const selectedGroups = ref([])
const newGroup = ref('')
const groupPolicy = ref(null)
const groupHasComments = ref(false)

async function openGroups(row) {
  try {
    const res = await api.getAcl()
    if (!ok(res)) {
      ElMessage.error(apiMsg(res.msg, '加载 ACL 失败', 'Failed to load ACL'))
      return
    }
    const parsed = parsePolicy(res.data || '')
    if (!parsed.ok) {
      ElMessage.error(t('ACL 策略有语法错误，请先到 ACL 页面修正', 'Fix the ACL syntax errors first'))
      return
    }
    groupPolicy.value = parsed.policy
    groupHasComments.value = parsed.hasComments
    allGroups.value = Object.keys(parsed.policy.groups).sort()
    const refName = asUserReference(row.userName)
    selectedGroups.value = allGroups.value.filter((g) => {
      const members = parsed.policy.groups[g] || []
      return members.includes(refName) || members.includes(row.userName)
    })
    groupUser.value = row
    newGroup.value = ''
    groupDlg.value = true
  } catch (e) {
    ElMessage.error(t('加载 ACL 失败', 'Failed to load ACL'))
  }
}

function addNewGroup() {
  const name = newGroup.value.trim()
  if (!name) return
  if (!isValidGroupName(name)) {
    ElMessage.warning(t('分组名必须以 group: 开头，只能包含小写字母、数字和短横线', 'Group names must start with group: and use lowercase letters, numbers and dashes'))
    return
  }
  if (!allGroups.value.includes(name)) allGroups.value = [...allGroups.value, name].sort()
  if (!selectedGroups.value.includes(name)) selectedGroups.value = [...selectedGroups.value, name]
  newGroup.value = ''
}

async function saveGroups() {
  if (!groupUser.value || !groupPolicy.value) return
  if (groupHasComments.value) {
    try {
      await ElMessageBox.confirm(
        t('保存会重新生成 ACL 策略文本并移除注释，继续？', 'Saving regenerates the ACL policy and removes comments. Continue?'),
        t('提示', 'Notice'),
        { type: 'warning', ...okCancel() },
      )
    } catch (e) { return }
  }
  groupSaving.value = true
  try {
    const refName = asUserReference(groupUser.value.userName)
    const selected = new Set(selectedGroups.value)
    const groups = { ...groupPolicy.value.groups }
    for (const g of selected) if (!groups[g]) groups[g] = []
    for (const [g, members] of Object.entries(groups)) {
      const rest = members.filter((m) => m !== refName && m !== groupUser.value.userName)
      groups[g] = selected.has(g) ? [...rest, refName] : rest
    }
    for (const g of Object.keys(groups)) {
      if (!selected.has(g) && groups[g].length === 0) delete groups[g]
    }
    const res = await api.saveAcl(serializePolicy({ ...groupPolicy.value, groups }))
    if (ok(res)) {
      ElMessage.success(t('分组已保存', 'Groups saved'))
      groupDlg.value = false
    } else {
      ElMessage.error(apiMsg(res.msg, '保存失败', 'Failed to save'))
    }
  } finally {
    groupSaving.value = false
  }
}

const statDays = ref(7)
const statsLoading = ref(false)
const userChartEl = ref(null)
const statUser = ref(null)
let userChart = null
let statsSeq = 0

const emptyStats = () => ({
  labels: [], logins: [], nodes: [],
  total: { logins: 0, nodes: 0 },
})
const stats = ref(emptyStats())

function isExpired(iso) {
  return iso && new Date(iso).getTime() < Date.now()
}

async function load(p) {
  if (p) page.value = p
  loading.value = true
  try {
    const res = await api.users({
      page: page.value,
      limit: limit.value,
      search_name: search.value,
      filter_role: filterRole.value,
      filter_status: filterStatus.value,
      filter_expire: filterExpire.value,
      filter_route: filterRoute.value,
      filter_online: filterOnline.value,
      sort: sortKey.value,
      order: sortOrder.value,
    })
    if (ok(res)) {
      total.value = res.count || 0
      rows.value = (res.data || []).map((r) => ({
        ...r,
        routeOn: String(r.route) === '1',
        enableOn: String(r.enable) === '1',
        node: Number(r.node) || 0,
      }))
    } else {
      ElMessage.error(apiMsg(res.msg, '加载失败', 'Failed to load'))
    }
  } finally {
    loading.value = false
  }
}

function openEdit(row) {
  editRow.value = row
  editForm.value = {
    expire: row.expire || '',
    node: Number(row.node) || 0,
    routeOn: !!row.routeOn,
    enableOn: !!row.enableOn,
  }
  editDlg.value = true
}

async function saveEdit() {
  const row = editRow.value
  editSaving.value = true
  try {
    if ((editForm.value.expire || '') !== (row.expire || '')) {
      const res = await api.reExpire({ user_id: row.id, new_expire: editForm.value.expire || '' })
      if (!ok(res)) { ElMessage.error(apiMsg(res.msg, '到期时间修改失败', 'Failed to update expiry')); return }
    }
    if (Number(editForm.value.node) !== Number(row.node)) {
      const res = await api.reNode({ user_id: row.id, new_node: editForm.value.node })
      if (!ok(res)) { ElMessage.error(apiMsg(res.msg, '节点限制修改失败', 'Failed to update node limit')); return }
    }
    if (!!editForm.value.routeOn !== !!row.routeOn) {
      const res = await api.routeEnable({ user_id: row.id, enable: editForm.value.routeOn })
      if (!ok(res)) { ElMessage.error(apiMsg(res.msg, '路由权限修改失败', 'Failed to update route access')); return }
    }
    if (!!editForm.value.enableOn !== !!row.enableOn) {
      const res = await api.userEnable({ user_id: row.id, enable: editForm.value.enableOn })
      if (!ok(res)) { ElMessage.error(apiMsg(res.msg, '账号状态修改失败', 'Failed to update account status')); return }
    }
    ElMessage.success(t('已保存', 'Saved'))
    editDlg.value = false
    load()
  } finally {
    editSaving.value = false
  }
}

function showDetail(row) {
  detail.value = row
  statUser.value = row
  statDays.value = 7
  stats.value = emptyStats()
  detailDlg.value = true
  loadStats()
}

async function loadStats() {
  if (!statUser.value) return

  const seq = ++statsSeq
  statsLoading.value = true
  try {
    const res = await api.userStats(statUser.value.id, statDays.value)
    if (seq !== statsSeq) return
    if (ok(res) && res.data) {
      stats.value = res.data
      renderStatsChart()
    }
  } finally {
    if (seq === statsSeq) statsLoading.value = false
  }
}

function renderStatsChart() {
  const d = stats.value
  if (!userChartEl.value || !d.labels || !d.labels.length) return

  if (!userChart) userChart = echarts.init(userChartEl.value)
  userChart.resize()

  const axisColor = theme.dark ? '#8b96a8' : '#909399'
  const lineColor = theme.dark ? '#2b3646' : '#e4e7ed'
  const splitColor = theme.dark ? '#232c3a' : '#f0f2f5'
  const legendColor = theme.dark ? '#aab4c5' : '#606266'
  const sep = t('：', ': ')
  const unitLogins = t(' 次', '')
  const unitNodes = t(' 个', '')

  userChart.setOption({
    color: ['#10b981', '#5d87ff'],
    animationDuration: 500,
    tooltip: {
      trigger: 'axis',
      formatter: (ps) => {
        return ps[0].axisValue + ps.map((p) => {
          const v = p.value + (p.seriesIndex === 0 ? unitLogins : unitNodes)
          return `<br/>${p.marker}${p.seriesName}${sep}${v}`
        }).join('')
      },
    },
    legend: { bottom: 0, right: 6, itemWidth: 10, itemHeight: 10, textStyle: { color: legendColor, fontSize: 12 } },
    grid: { left: 12, right: 12, top: 34, bottom: 34, containLabel: true },
    xAxis: {
      type: 'category',
      data: d.labels,
      boundaryGap: true,
      axisLine: { lineStyle: { color: lineColor } },
      axisTick: { show: false },
      axisLabel: { color: axisColor, hideOverlap: true },
    },
    yAxis: {
      type: 'value',
      name: t('数量', 'Count'),
      minInterval: 1,
      nameTextStyle: { color: axisColor },
      axisLabel: { color: axisColor },
      splitLine: { lineStyle: { color: splitColor } },
    },
    series: [
      { name: t('登录次数', 'Logins'), type: 'line', smooth: 0.3, showSymbol: false, data: d.logins },
      { name: t('创建节点', 'Created nodes'), type: 'line', smooth: 0.3, showSymbol: false, lineStyle: { width: 2 }, data: d.nodes },
    ],
  }, true)
}

async function del(row) {
  try {
    await ElMessageBox.confirm(t('确认删除用户 {name}？', 'Delete user {name}?', { name: row.userName }), t('删除用户', 'Delete user'), { type: 'warning', ...okCancel() })
  } catch (e) { return }
  const res = await api.delUser({ user_id: row.id })
  if (ok(res)) { ElMessage.success(t('删除成功', 'Deleted')); load() }
  else ElMessage.error(apiMsg(res.msg, '删除失败', 'Failed to delete'))
}

watch(() => theme.dark, () => renderStatsChart())
watch(() => isEn.value, () => renderStatsChart())

onMounted(() => load())
</script>

<style scoped>
.analysis-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-top: 20px;
  flex-wrap: wrap;
}
.analysis-title { font-size: 14px; font-weight: 600; color: var(--text); }
.analysis-title::before {
  content: "";
  display: inline-block;
  width: 3px;
  height: 13px;
  border-radius: 2px;
  background: var(--primary);
  margin-right: 7px;
  vertical-align: -1px;
}
.analysis-sub { margin-left: 8px; font-size: 12px; color: var(--text-3); }

.stat-chips { display: flex; gap: 12px; margin: 14px 0 4px; flex-wrap: wrap; }
.stat-chip {
  display: flex;
  align-items: baseline;
  gap: 10px;
  padding: 8px 14px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--surface-2);
  font-size: 12.5px;
  color: var(--text-3);
}
.stat-chip b { font-size: 16px; color: var(--text); font-weight: 600; }

.user-chart { height: 280px; margin-top: 8px; }
.group-list { display: flex; flex-direction: column; gap: 8px; max-height: 300px; overflow-y: auto; margin-bottom: 14px; }
.group-new { display: flex; gap: 8px; margin-bottom: 10px; }
.group-empty { margin-bottom: 14px; color: var(--text-3); font-size: 13px; }

@media (max-width: 600px) {
  .analysis-head { margin-top: 14px; }
  .analysis-sub { display: block; margin-left: 0; margin-top: 4px; }
  .stat-chip { padding: 7px 11px; }
  .user-chart { height: 220px; }
}
</style>
