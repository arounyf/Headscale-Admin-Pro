<template>
  <div class="table-pager">
    <span class="tp-total">{{ t('共 {n} 条', 'Total {n}', { n: total }) }}</span>
    <el-pagination
      v-if="showPager"
      background
      layout="prev, pager, next"
      :total="total"
      :current-page="page"
      :page-size="pagerSize"
      @current-change="onPage"
    />
    <el-select
      class="tp-size"
      size="small"
      :model-value="limit"
      @change="onSize"
    >
      <el-option v-for="o in options" :key="o.value" :value="o.value" :label="o.label" />
    </el-select>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { t } from '../i18n'

const props = defineProps({
  total: { type: Number, default: 0 },
  page: { type: Number, default: 1 },
  limit: { type: Number, default: 10 },
})
const emit = defineEmits(['update:page', 'update:limit', 'change'])

const options = computed(() => [
  ...[10, 20, 30, 50, 100].map((n) => ({ value: n, label: t('{n} 条/页', '{n} / page', { n }) })),
  { value: -1, label: t('全部', 'All') },
])

// 「全部」模式没有页码可翻，只显示总条数
const showPager = computed(() => props.limit > 0)
const pagerSize = computed(() => (props.limit > 0 ? props.limit : Math.max(props.total, 1)))

function onPage(p) {
  emit('update:page', p)
  emit('change')
}

function onSize(v) {
  emit('update:limit', v)
  emit('update:page', 1)
  emit('change')
}
</script>

<style scoped>
.table-pager {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
  margin-top: 14px;
}
.tp-total {
  margin-right: auto;
  color: var(--text-3);
  font-size: 12.5px;
}
.tp-size { width: 108px; }
.tp-size :deep(.el-select__wrapper) { min-height: 28px; border-radius: 8px; }

@media (max-width: 900px) {
  .table-pager { justify-content: center; }
  .tp-total { width: 100%; text-align: center; margin-right: 0; }
}
</style>
