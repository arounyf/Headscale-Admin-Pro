import { ref, watch } from 'vue'

// 列表页筛选条件记忆：存 localStorage，刷新页面或切到别的页面再回来时还在。
// 用法：const { filterStatus } = useCachedFilters('hs-filters-users', { filterStatus: '' })
// 重置按钮只需要把值设回空字符串，变更会自动写回存储。
export function useCachedFilters(key, defaults) {
  const names = Object.keys(defaults)

  let saved = {}
  try {
    saved = JSON.parse(localStorage.getItem(key) || '{}') || {}
  } catch (e) {
    saved = {}
  }

  const refs = {}
  for (const name of names) {
    refs[name] = ref(typeof saved[name] === 'string' ? saved[name] : defaults[name])
  }

  watch(
    names.map((name) => refs[name]),
    () => {
      const data = {}
      for (const name of names) data[name] = refs[name].value
      try {
        localStorage.setItem(key, JSON.stringify(data))
      } catch (e) { /* 无痕模式等场景写不进去就算了 */ }
    }
  )

  return refs
}
