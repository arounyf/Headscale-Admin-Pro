import { reactive } from 'vue'

// 整套 UI 主题：每个主题有独立的背景、卡片、文字、边框、圆角和主色，
// 不是只换一个强调色。dark 主题会同时挂上 html.dark，复用 Element Plus
// 的暗色变量。
export const UI_THEMES = {
  default: {
    zh: '默认', en: 'Default', dark: false,
    base: '#5d87ff', darkColor: '#4570ea', second: '#8b6bff', mixBg: '#ffffff',
    preview: 'linear-gradient(135deg,#f5f7fa 0 40%,#ffffff 40% 72%,#5d87ff 72% 100%)',
  },
  night: {
    zh: '夜间', en: 'Night', dark: true,
    base: '#5d87ff', darkColor: '#4570ea', second: '#8b6bff', mixBg: '#151b26',
    preview: 'linear-gradient(135deg,#0d121b 0 40%,#151b26 40% 72%,#5d87ff 72% 100%)',
  },
  eye: {
    zh: '护眼', en: 'Eye care', dark: false,
    base: '#2e9e6b', darkColor: '#24855a', second: '#52c08a', mixBg: '#f7fbf7',
    preview: 'linear-gradient(135deg,#e8f1e8 0 40%,#f7fbf7 40% 72%,#2e9e6b 72% 100%)',
  },
  minimal: {
    zh: '极简', en: 'Minimal', dark: false,
    base: '#18181b', darkColor: '#000000', second: '#6b7280', mixBg: '#ffffff',
    preview: 'linear-gradient(135deg,#f3f4f6 0 40%,#ffffff 40% 72%,#18181b 72% 100%)',
  },
  sunset: {
    zh: '暖阳', en: 'Sunset', dark: false,
    base: '#e0762d', darkColor: '#c45f1e', second: '#f2a65a', mixBg: '#fff9f1',
    preview: 'linear-gradient(135deg,#fdf1e3 0 40%,#fff9f1 40% 72%,#e0762d 72% 100%)',
  },
  neon: {
    zh: '霓虹', en: 'Neon', dark: true,
    base: '#22d3ee', darkColor: '#06b6d4', second: '#a855f7', mixBg: '#0d1424',
    preview: 'linear-gradient(135deg,#070b14 0 40%,#0d1424 40% 72%,#22d3ee 72% 100%)',
  },
  sakura: {
    zh: '樱花', en: 'Sakura', dark: false,
    base: '#e8619a', darkColor: '#cf4c85', second: '#f28ab5', mixBg: '#fff8fb',
    preview: 'linear-gradient(135deg,#fdf2f6 0 40%,#fff8fb 40% 72%,#e8619a 72% 100%)',
  },
  ocean: {
    zh: '海洋', en: 'Ocean', dark: false,
    base: '#0e9bb8', darkColor: '#0b7f98', second: '#38c0fc', mixBg: '#f6fcfd',
    preview: 'linear-gradient(135deg,#e9f5f8 0 40%,#f6fcfd 40% 72%,#0e9bb8 72% 100%)',
  },
  forest: {
    zh: '森林', en: 'Forest', dark: true,
    base: '#34d399', darkColor: '#059669', second: '#86efac', mixBg: '#0c1c14',
    preview: 'linear-gradient(135deg,#07130d 0 40%,#0c1c14 40% 72%,#34d399 72% 100%)',
  },
  midnight: {
    zh: '午夜', en: 'Midnight', dark: true,
    base: '#a78bfa', darkColor: '#7c3aed', second: '#e879f9', mixBg: '#130d22',
    preview: 'linear-gradient(135deg,#0b0714 0 40%,#130d22 40% 72%,#a78bfa 72% 100%)',
  },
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

const storedUi = (() => {
  try { return localStorage.getItem('hs-ui') } catch (e) { return null }
})()

const legacyDark = (() => {
  try { return localStorage.getItem('hs-theme') === 'dark' } catch (e) { return false }
})()

const initialUi = UI_THEMES[storedUi] ? storedUi : legacyDark ? 'night' : 'default'

export const theme = reactive({
  ui: initialUi,
  dark: UI_THEMES[initialUi].dark,
})

export function applyTheme() {
  const t = UI_THEMES[theme.ui] || UI_THEMES.default
  const s = document.documentElement.style

  document.documentElement.dataset.ui = theme.ui
  document.documentElement.classList.toggle('dark', t.dark)

  s.setProperty('--primary', t.base)
  s.setProperty('--primary-2', t.darkColor)
  s.setProperty('--primary-rgb', hexToRgb(t.base).join(', '))
  s.setProperty('--accent-2', t.second)
  s.setProperty('--accent-2-rgb', hexToRgb(t.second).join(', '))
  s.setProperty('--el-color-primary', t.base)

  for (const n of [3, 5, 7, 8, 9]) {
    s.setProperty(`--el-color-primary-light-${n}`, mix(t.base, t.mixBg, n / 10))
  }
  s.setProperty('--el-color-primary-dark-2', t.dark ? mix(t.base, '#ffffff', 0.2) : t.darkColor)

  try {
    localStorage.setItem('hs-ui', theme.ui)
    // 兼容旧版本留下的键，首屏脚本还会读一次
    localStorage.setItem('hs-theme', t.dark ? 'dark' : 'light')
  } catch (e) { /* ignore */ }
}

export function setUi(key) {
  if (!UI_THEMES[key]) return
  theme.ui = key
  theme.dark = UI_THEMES[key].dark
  applyTheme()
}

export function toggleTheme() {
  if (theme.ui === 'default') setUi('night')
  else if (theme.ui === 'night') setUi('default')
  else setUi(theme.dark ? 'default' : 'night')
}

applyTheme()
