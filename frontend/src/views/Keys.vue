<template>
  <div class="list-stack">
    <div class="page-card list-toolbar">
    <div class="page-header">
      <div style="display: flex; gap: 10px; flex-wrap: wrap; align-items: center">
        <el-input v-if="canSearch" v-model="search" :placeholder="t('请输入用户名搜索', 'Search by username')" clearable style="width: 230px" @keyup.enter="load(1)" @clear="load(1)" />
        <el-button v-if="canSearch" type="primary" :icon="Search" @click="load(1)">{{ t('搜索', 'Search') }}</el-button>
        <el-select v-model="filterExpire" clearable :placeholder="t('全部到期', 'Any expiry')" style="width: 130px" @change="load(1)">
          <el-option :label="t('未过期', 'Active')" value="active" />
          <el-option :label="t('已过期', 'Expired')" value="expired" />
          <el-option :label="t('永不过期', 'Never expires')" value="none" />
        </el-select>
        <el-select v-model="filterReusable" clearable :placeholder="t('全部可复用', 'Any reusable')" style="width: 130px" @change="load(1)">
          <el-option :label="t('可复用', 'Reusable')" value="yes" />
          <el-option :label="t('一次性', 'Single use')" value="no" />
        </el-select>
        <el-select v-model="filterEphemeral" clearable :placeholder="t('全部节点类型', 'Any node type')" style="width: 140px" @change="load(1)">
          <el-option :label="t('临时节点', 'Ephemeral')" value="yes" />
          <el-option :label="t('持久节点', 'Persistent')" value="no" />
        </el-select>
        <transition name="reset-fade">
          <el-button v-if="hasFilters" @click="resetFilters">{{ t('重置', 'Reset') }}</el-button>
        </transition>
      </div>
      <div style="display: flex; gap: 8px">
        <el-button type="primary" plain :icon="Plus" @click="openAdd">{{ t('新建', 'New') }}</el-button>
        <el-button :icon="Refresh" @click="load()">{{ t('刷新', 'Refresh') }}</el-button>
      </div>
    </div>
    </div>

    <div class="page-card list-body">
    <el-table
      :data="rows"
      v-loading="loading"
      size="small"
      table-layout="fixed"
      style="width: 920px; max-width: 100%"
      :default-sort="{ prop: 'expiration', order: 'ascending' }"
      @sort-change="onSort"
    >
      <el-table-column prop="id" label="ID" width="80" sortable="custom" />
      <el-table-column v-if="isManager()" prop="name" :label="t('用户名', 'User')" width="120" show-overflow-tooltip sortable="custom" />
      <el-table-column prop="key" :label="t('密钥', 'Key')" width="300" show-overflow-tooltip />
      <el-table-column prop="expiration" :label="t('到期时间', 'Expires')" width="140" sortable="custom">
        <template #default="{ row }">
          <span :style="{ color: keyExpired(row.expiration) ? 'var(--danger)' : 'var(--text-2)' }">
            {{ expireText(row.expiration) }}
          </span>
        </template>
      </el-table-column>
      <el-table-column prop="reusable" :label="t('可复用', 'Reusable')" width="90" sortable="custom">
        <template #default="{ row }">
          <el-tag :type="row.reusable ? 'success' : 'info'" size="small">{{ row.reusable ? t('是', 'Yes') : t('否', 'No') }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="ephemeral" :label="t('临时节点', 'Ephemeral')" width="100" sortable="custom">
        <template #default="{ row }">
          <el-tag :type="row.ephemeral ? 'warning' : 'info'" size="small">{{ row.ephemeral ? t('临时', 'Ephemeral') : t('持久', 'Persistent') }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('操作', 'Actions')" width="90">
        <template #default="{ row }">
          <el-button size="small" type="danger" link @click="del(row)">{{ t('删除', 'Delete') }}</el-button>
        </template>
      </el-table-column>
    </el-table>

    <TablePager v-model:page="page" v-model:limit="limit" :total="total" @change="load()" />
    </div>

    <el-dialog v-model="addDlg" :title="t('新建预授权密钥', 'New pre-auth key')" width="420px">
      <el-form :label-position="narrow ? 'top' : 'right'" :label-width="narrow ? 'auto' : '90px'">
        <el-form-item :label="t('可复用', 'Reusable')">
          <el-switch v-model="form.reusable" />
        </el-form-item>
        <el-form-item :label="t('临时节点', 'Ephemeral')">
          <el-switch v-model="form.ephemeral" />
        </el-form-item>
        <el-form-item :label="t('有效期', 'Validity')">
          <el-select v-model="form.expireDays" style="width: 160px">
            <el-option v-for="d in [1, 7, 30, 90, 365]" :key="d" :label="d === 1 ? t('1 天', '1 day') : t('{n} 天', '{n} days', { n: d })" :value="d" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="addDlg = false">{{ t('取消', 'Cancel') }}</el-button>
        <el-button type="primary" :loading="adding" @click="doAdd">{{ t('确认创建', 'Create') }}</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="keyDlg" :title="t('密钥只显示一次，请立即保存', 'The key is shown only once — save it now')" width="520px">
      <el-input v-model="newKey" type="textarea" :rows="2" readonly />
      <template #footer>
        <el-button type="primary" @click="keyDlg = false">{{ t('我已保存', 'Done') }}</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ElMessage } from 'element-plus/es/components/message/index'
import { ElMessageBox } from 'element-plus/es/components/message-box/index'
import { computed, onMounted, ref, watch } from 'vue'
import { Search, Refresh, Plus } from '@element-plus/icons-vue'
import TablePager from '../components/TablePager.vue'
import api, { ok } from '../api'
import { t, apiMsg, okCancel } from '../i18n'
import { isManager } from '../store'
import { useNarrow } from '../useMedia'
import { useCachedFilters } from '../useCachedFilters'

const narrow = useNarrow()
const rows = ref([])
const total = ref(0)
const page = ref(1)
const limit = ref(10)
const search = ref('')
const { filterExpire, filterReusable, filterEphemeral } = useCachedFilters('hs-filters-keys', {
  filterExpire: '',
  filterReusable: '',
  filterEphemeral: '',
})
const hasFilters = computed(() => !!(filterExpire.value || filterReusable.value || filterEphemeral.value))
const loading = ref(false)

function resetFilters() {
  filterExpire.value = ''
  filterReusable.value = ''
  filterEphemeral.value = ''
  load(1)
}
// 默认排序由后端决定（未过期 → 永不过期 → 已过期）；点列头才带 sort/order
const sortKey = ref('')
const sortOrder = ref('')

function onSort({ prop, order }) {
  sortKey.value = prop || ''
  sortOrder.value = order || ''
  load(1)
}

// 普通用户/用户视图只看到自己的密钥，按用户名搜索没有意义
const canSearch = computed(() => isManager())
watch(canSearch, (v) => {
  if (!v && search.value) { search.value = ''; load(1) }
})

const addDlg = ref(false)
const adding = ref(false)
const form = ref({ reusable: true, ephemeral: false, expireDays: 7 })
const keyDlg = ref(false)
const newKey = ref('')

function keyTime(str) {
  if (!str) return NaN
  return new Date(str.replace(' ', 'T')).getTime()
}

function keyExpired(str) {
  const ts = keyTime(str)
  return !Number.isNaN(ts) && ts <= Date.now()
}

// 到期时间显示成“N 天后”，参考 layui 的相对时间展示
function expireText(str) {
  if (!str) return t('永不过期', 'Never expires')
  const ts = keyTime(str)
  if (Number.isNaN(ts)) return str
  const diff = ts - Date.now()
  if (diff <= 0) return t('已过期', 'Expired')
  const days = Math.ceil(diff / 86400000)
  return days === 1 ? t('1 天后', 'in 1 day') : t('{n} 天后', 'in {n} days', { n: days })
}

async function load(p) {
  if (p) page.value = p
  loading.value = true
  try {
    const res = await api.keys({
      page: page.value,
      limit: limit.value,
      search_name: search.value,
      filter_expire: filterExpire.value,
      filter_reusable: filterReusable.value,
      filter_ephemeral: filterEphemeral.value,
      sort: sortKey.value,
      order: sortOrder.value,
    })
    if (ok(res)) { total.value = res.count || 0; rows.value = res.data || [] }
    else ElMessage.error(apiMsg(res.msg, '加载失败', 'Failed to load'))
  } finally { loading.value = false }
}

function openAdd() {
  form.value = { reusable: true, ephemeral: false, expireDays: 7 }
  addDlg.value = true
}

async function doAdd() {
  adding.value = true
  try {
    const res = await api.addKey({
      reusable: form.value.reusable ? 'true' : 'false',
      ephemeral: form.value.ephemeral ? 'true' : 'false',
      expireDays: form.value.expireDays,
    })
    if (ok(res)) {
      let key = ''
      try { key = JSON.parse(res.data).preAuthKey.key } catch (e) { key = res.data }
      newKey.value = key
      addDlg.value = false
      keyDlg.value = true
      load()
    } else ElMessage.error(apiMsg(res.msg, '创建失败', 'Failed to create'))
  } finally { adding.value = false }
}

async function del(row) {
  try {
    await ElMessageBox.confirm(t('确认删除该密钥？', 'Delete this key?'), t('提示', 'Confirm'), { type: 'warning', ...okCancel() })
  } catch (e) { return }
  const res = await api.delKey({ keyId: row.id })
  if (ok(res)) { ElMessage.success(t('删除成功', 'Deleted')); load() }
  else ElMessage.error(apiMsg(res.msg, '删除失败', 'Failed to delete'))
}

onMounted(() => load())
</script>
