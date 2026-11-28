import { reactive } from 'vue'

// 夜间模式：html.dark 同时驱动自定义变量和 Element Plus 的暗色变量。
const stored = (() => {
  try { return localStorage.getItem('hs-theme') } catch (e) { return null }
})()

const prefersDark = typeof window !== 'undefined' &&
  window.matchMedia &&
  window.matchMedia('(prefers-color-scheme: dark)').matches

export const theme = reactive({
  dark: stored ? stored === 'dark' : prefersDark,
})

export function applyTheme() {
  document.documentElement.classList.toggle('dark', theme.dark)
  try { localStorage.setItem('hs-theme', theme.dark ? 'dark' : 'light') } catch (e) { /* ignore */ }
}

export function toggleTheme() {
  theme.dark = !theme.dark
  applyTheme()
}

applyTheme()
