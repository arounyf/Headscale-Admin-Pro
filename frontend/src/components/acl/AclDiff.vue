<template>
  <div class="acl-diff">
    <div v-if="!rows.length" class="diff-empty">
      {{ t('当前内容与已保存的策略一致。', 'The editor matches the saved policy.') }}
    </div>
    <div v-else class="diff-scroll">
      <div class="diff-head">
        <span class="diff-col">{{ t('已保存', 'Saved') }}</span>
        <span class="diff-col">{{ t('当前编辑', 'Current') }}</span>
      </div>
      <div v-for="(row, index) in rows" :key="index" class="diff-row" :class="row.type">
        <span class="diff-ln">{{ row.oldNo ?? '' }}</span>
        <span class="diff-ln">{{ row.newNo ?? '' }}</span>
        <span class="diff-sign">{{ row.type === 'add' ? '+' : row.type === 'del' ? '-' : ' ' }}</span>
        <span class="diff-code">{{ row.text }}</span>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { t } from '../../i18n'

const props = defineProps({
  oldText: { type: String, default: '' },
  newText: { type: String, default: '' },
})

const rows = computed(() => lineDiff(props.oldText, props.newText))
const same = (a, b) => a === b

// 行级 LCS diff，策略文件一般只有几十到几百行，直接 O(n*m) 就够。
function lineDiff(oldText, newText) {
  if (oldText === newText) return []

  const a = oldText.split('\n')
  const b = newText.split('\n')
  const n = a.length
  const m = b.length
  const dp = Array.from({ length: n + 1 }, () => new Uint32Array(m + 1))

  for (let i = n - 1; i >= 0; i--) {
    for (let j = m - 1; j >= 0; j--) {
      dp[i][j] = a[i] === b[j]
        ? dp[i + 1][j + 1] + 1
        : Math.max(dp[i + 1][j], dp[i][j + 1])
    }
  }

  const out = []
  let i = 0
  let j = 0
  let oldNo = 1
  let newNo = 1

  while (i < n && j < m) {
    if (same(a[i], b[j])) {
      out.push({ type: 'same', text: a[i], oldNo: oldNo++, newNo: newNo++ })
      i++
      j++
    } else if (dp[i + 1][j] >= dp[i][j + 1]) {
      out.push({ type: 'del', text: a[i], oldNo: oldNo++ })
      i++
    } else {
      out.push({ type: 'add', text: b[j], newNo: newNo++ })
      j++
    }
  }
  while (i < n) out.push({ type: 'del', text: a[i++], oldNo: oldNo++ })
  while (j < m) out.push({ type: 'add', text: b[j++], newNo: newNo++ })

  return out
}
</script>

<style scoped>
.acl-diff { min-height: 200px; }
.diff-empty {
  padding: 40px 16px;
  text-align: center;
  font-size: 13px;
  color: var(--text-3);
}
.diff-scroll {
  border: 1px solid var(--border);
  border-radius: 12px;
  overflow: auto;
  max-height: calc(100vh - 360px);
  font-family: Menlo, Monaco, Consolas, "Liberation Mono", monospace;
  font-size: 12px;
  line-height: 1.7;
  background: var(--surface);
}
.diff-head {
  position: sticky;
  top: 0;
  z-index: 1;
  display: flex;
  gap: 28px;
  padding: 7px 12px;
  border-bottom: 1px solid var(--border);
  background: var(--surface-2);
  color: var(--text-3);
  font-size: 11.5px;
}
.diff-row { display: flex; align-items: flex-start; min-width: max-content; }
.diff-row.same { color: var(--text-2); }
.diff-row.add { background: color-mix(in srgb, var(--success) 12%, transparent); }
.diff-row.del { background: color-mix(in srgb, var(--danger) 12%, transparent); }
.diff-ln {
  flex: none;
  width: 42px;
  padding: 0 8px;
  text-align: right;
  color: var(--text-3);
  user-select: none;
}
.diff-sign { flex: none; width: 16px; color: var(--text-3); user-select: none; }
.diff-row.add .diff-sign { color: var(--success); }
.diff-row.del .diff-sign { color: var(--danger); }
.diff-code { white-space: pre; padding-right: 16px; }
</style>
