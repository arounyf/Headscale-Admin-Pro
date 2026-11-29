import { onBeforeUnmount, ref } from 'vue'

// 响应式断点判断：返回值会随窗口变化自动更新，组件卸载时移除监听。
export function useMediaQuery(query) {
  const mq = window.matchMedia(query)
  const matches = ref(mq.matches)

  const onChange = (e) => { matches.value = e.matches }
  mq.addEventListener('change', onChange)
  onBeforeUnmount(() => mq.removeEventListener('change', onChange))

  return matches
}

// 表单标签改为顶部对齐的断点，手机上右侧标签会吃掉半屏宽度。
export const useNarrow = () => useMediaQuery('(max-width: 700px)')
