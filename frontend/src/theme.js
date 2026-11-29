import { reactive } from 'vue'

// 强调色主题：只改主色和它的色阶，夜间模式独立保留。
// 色阶按 Element Plus 的规则现算：浅色模式与白混合，深色模式与背景混合。
export const ACCENTS = {
  blue: { base: '#5d87ff', dark: '#4570ea', second: '#8b6bff', zh: '蓝色', en: 'Blue' },
  cyan: { base: '#06b6d4', dark: '#0891b2', second: '#22d3ee', zh: '青色', en: 'Cyan' },
  green: { base: '#10b981', dark: '#059669', second: '#34d399', zh: '绿色', en: 'Green' },
  purple: { base: '#8b5cf6', dark: '#7c3aed', second: '#a78bfa', zh: '紫色', en: 'Purple' },
  orange: { base: '#f59e0b', dark: '#d97706', second: '#fbbf24', zh: '橙色', en: 'Orange' },
  pink: { base: '#ec4899', dark: '#db2777', second: '#f472b6', zh: '粉色', en: 'Pink' },
}

function hexToRgb(hex) {
  const h = hex.replace('#', '')
  return [
    parseInt(h.slice(0, 2), 16),
    parseInt(h.slice(2, 4), 16),
    parseInt(h.slice(4, 6), 16),
  ]
}

function toHex(rgb) {
  return '#' + rgb.map((v) => Math.round(v).toString(16).padStart(2, '0')).join('')
}

// ratio 是 b 的占比
function mix(a, b, ratio) {
  const A = hexToRgb(a)
  const B = hexToRgb(b)
  return toHex(A.map((v, i) => v * (1 - ratio) + B[i] * ratio))
}

const stored = (() => {
  try { return localStorage.getItem('hs-theme') } catch (e) { return null }
})()

const storedAccent = (() => {
  try { return localStorage.getItem('hs-accent') } catch (e) { return null }
})()

const prefersDark = typeof window !== 'undefined' &&
  window.matchMedia &&
  window.matchMedia('(prefers-color-scheme: dark)').matches

export const theme = reactive({
  dark: stored ? stored === 'dark' : prefersDark,
  accent: ACCENTS[storedAccent] ? storedAccent : 'blue',
})

export function applyAccent() {
  const t = ACCENTS[theme.accent] || ACCENTS.blue
  const s = document.documentElement.style
  const bg = theme.dark ? '#151b26' : '#ffffff'

  s.setProperty('--primary', t.base)
  s.setProperty('--primary-2', t.dark)
  s.setProperty('--primary-rgb', hexToRgb(t.base).join(', '))
  s.setProperty('--accent-2', t.second)
  s.setProperty('--el-color-primary', t.base)

  for (const n of [3, 5, 7, 8, 9]) {
    s.setProperty(`--el-color-primary-light-${n}`, mix(t.base, bg, n / 10))
  }
  s.setProperty('--el-color-primary-dark-2', theme.dark ? mix(t.base, '#ffffff', 0.2) : t.dark)

  try { localStorage.setItem('hs-accent', theme.accent) } catch (e) { /* ignore */ }
}

export function setAccent(key) {
  if (!ACCENTS[key]) return
  theme.accent = key
  applyAccent()
}

export function applyTheme() {
  document.documentElement.classList.toggle('dark', theme.dark)
  try { localStorage.setItem('hs-theme', theme.dark ? 'dark' : 'light') } catch (e) { /* ignore */ }
  // 明暗切换后色阶要按新背景重算
  applyAccent()
}

export function toggleTheme() {
  theme.dark = !theme.dark
  applyTheme()
}

applyTheme()
