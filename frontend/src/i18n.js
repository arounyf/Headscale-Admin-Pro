import { computed, reactive } from 'vue'
import elementZhCn from 'element-plus/es/locale/lang/zh-cn'
import elementEn from 'element-plus/es/locale/lang/en'

// 轻量国际化：模板里直接写 t('中文', 'English')，不单独维护 key 字典。
// t() 读取响应式的 i18n.lang，切换语言时用到它的模板会自己重新渲染。
const stored = (() => {
  try { return localStorage.getItem('hs-lang') } catch (e) { return null }
})()

export const i18n = reactive({ lang: stored === 'en' ? 'en' : 'zh' })

export const elLocale = computed(() => (i18n.lang === 'en' ? elementEn : elementZhCn))
export const isEn = computed(() => i18n.lang === 'en')

export function t(zh, en, vars) {
  let s = i18n.lang === 'en' ? (en ?? zh) : zh
  if (vars) {
    for (const k of Object.keys(vars)) s = s.split(`{${k}}`).join(String(vars[k]))
  }
  return s
}

// 后端返回的提示都是中文；英文模式下改用前端翻译的兜底文案。
export function apiMsg(resMsg, zh, en) {
  if (i18n.lang === 'en') return en ?? zh
  return resMsg || zh
}

// ElMessageBox 是程序化挂载的，拿不到 el-config-provider 的 locale，
// 按钮文案要显式传，否则英文界面里还是「确定/取消」。
export function okCancel(extra = {}) {
  return {
    confirmButtonText: t('确定', 'OK'),
    cancelButtonText: t('取消', 'Cancel'),
    ...extra,
  }
}

export function setLang(lang) {
  i18n.lang = lang === 'en' ? 'en' : 'zh'
  try { localStorage.setItem('hs-lang', i18n.lang) } catch (e) { /* ignore */ }
  document.documentElement.lang = i18n.lang === 'en' ? 'en' : 'zh-CN'
  document.title = i18n.lang === 'en' ? 'Headscale Admin Console' : '异地组网管理中心'
}

export function toggleLang() {
  setLang(i18n.lang === 'en' ? 'zh' : 'en')
}

setLang(i18n.lang)
