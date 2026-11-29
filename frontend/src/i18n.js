import { ElMessageBox } from 'element-plus/es/components/message-box/index'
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

// 后端提示大部分是中文，少量是 headscale 原样返回的英文。英文模式下：
// 英文原文直接显示；中文命中映射的显示映射；其余用调用方给的英文兜底。
const BACKEND_EN = {
  '验证码错误': 'Invalid verification code',
  '用户名或密码错误': 'Incorrect username or password',
  '当前服务器已关闭对外注册': 'Registration is disabled on this server',
  '用户名与邮箱不匹配': 'Username and email do not match',
  '请填写用户名和邮箱': 'Enter your username and email',
  '请输入有效的邮箱地址': 'Enter a valid email address',
  '新密码已发送至邮箱，请查收': 'New password sent to your email',
  '验证码已发送至邮箱，请查收': 'Verification code sent to your email',
  '注册成功，请登录': 'Registered. Please sign in',
  '当前密码不正确': 'Current password is incorrect',
  '两次输入的新密码不一致': 'The new passwords do not match',
  '新密码长度需为 6 到 16 个字符': 'New password must be 6-16 characters',
  '需要管理员权限': 'Administrator permission required',
  '未登录': 'Not signed in',
  '缺少参数': 'Missing parameters',
  '非法请求': 'Invalid request',
  '节点不存在': 'Node not found',
  '节点添加成功': 'Node added',
  '删除成功': 'Deleted',
  '修改成功': 'Updated',
  '更新成功': 'Updated',
  '标签已更新': 'Tags updated',
  '删除失败，无法删除admin用户': 'The admin user cannot be deleted',
  '停用失败，无法停用admin用户': 'The admin user cannot be disabled',
  'ACL 已保存并生效': 'ACL saved and applied',
  'DNS 配置已保存，重启 headscale 后生效': 'DNS saved. Restart headscale to apply.',
  '正在重启 headscale，稍等几秒后刷新页面': 'Restarting headscale. Refresh in a few seconds.',
  '节点名称不能为空': 'Node name cannot be empty',
}

const BACKEND_PATTERNS = [
  [/^登录失败次数过多，请 (\d+) 分钟后再试$/, 'Too many failed attempts. Try again in $1 minutes'],
  [/^邮件发送失败：(.+)$/, 'Failed to send email: $1'],
  [/^保存失败：(.+)$/, 'Failed to save: $1'],
  [/^删除失败：(.+)$/, 'Failed to delete: $1'],
  [/^写入配置失败：(.+)$/, 'Failed to write config: $1'],
  [/^写入 DNS 配置失败：(.+)$/, 'Failed to write DNS config: $1'],
  [/^读取失败[:：]\s*(.+)$/, 'Failed to read: $1'],
]

export function apiMsg(resMsg, zh, en) {
  const msg = String(resMsg ?? '').trim()

  if (i18n.lang === 'en') {
    if (!msg) return en ?? zh
    // headscale 自己返回的英文错误原样显示，不要用泛化的兜底把它吃掉
    if (!/[一-鿿]/.test(msg)) return msg
    if (BACKEND_EN[msg]) return BACKEND_EN[msg]
    for (const [re, out] of BACKEND_PATTERNS) {
      if (re.test(msg)) return msg.replace(re, out)
    }

    return en ?? zh
  }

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
