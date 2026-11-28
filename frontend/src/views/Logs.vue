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
    <el-table :data="rows" v-loading="loading" size="small" table-layout="fixed" style="width: 880px; max-width: 100%">
      <el-table-column prop="id" label="ID" width="80" />
      <el-table-column prop="name" :label="t('用户名', 'User')" width="140" />
      <el-table-column prop="create_time" :label="t('时间', 'Time')" width="180" />
      <el-table-column prop="content" :label="t('内容', 'Content')" width="480" show-overflow-tooltip />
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
