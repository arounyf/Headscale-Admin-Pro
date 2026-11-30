import { ElMessage } from 'element-plus/es/components/message/index'
import axios from 'axios'

const http = axios.create({ timeout: 20000, withCredentials: true })

http.interceptors.response.use(
  (res) => res.data,
  (err) => {
    if (err.response && err.response.status === 401) {
      // 已经在登录/注册/找回页面时不要再改 hash：会把 ?redirect=... 冲掉，
      // 节点注册流程就回不到 /register/<auth_id> 了。
      const hash = window.location.hash.replace(/^#/, '')
      if (!/^\/(login|register|forgot)(\?|$)/.test(hash)) {
        window.location.hash = '#/login'
      }
    }
    return Promise.reject(err)
  }
)

// 面板兼容接口的 code 是字符串 "0"，新接口是数字 0
export const ok = (res) => res && (res.code === 0 || res.code === '0')

export function failMsg(res, fallback = '操作失败') {
  return (res && res.msg) || fallback
}

export default {
  // 认证
  login: (data) => http.post('/api/web/login', data),
  logout: () => http.post('/api/web/logout'),
  me: () => http.get('/api/web/me'),
  captchaUrl: (uuid) => `/get_captcha?captcha_uuid=${uuid}`,

  // 注册 / 找回
  regConfig: () => http.get('/api/reg/config'),
  register: (data) => http.post('/api/reg', new URLSearchParams(data)),
  sendEmailCode: (email) => http.post('/api/send_email_code', new URLSearchParams({ email })),
  forgotPassword: (data) => http.post('/api/forgot-password', new URLSearchParams(data)),

  // 概览
  initData: () => http.get('/api/user/init_data'),
  usage: () => http.get('/api/web/usage'),
  derpTraffic: (range) => http.get('/api/web/derp_traffic', { params: { range } }),
  derpLive: () => http.get('/api/web/derp_live'),
  netTraffic: (range) => http.get('/api/web/net_traffic', { params: { range } }),
  netLive: () => http.get('/api/web/net_live'),
  userStats: (user_id, days) => http.get('/api/web/user_stats', { params: { user_id, days } }),
  sysInfo: () => http.get('/api/system/info'),
  topNodes: () => http.get('/api/node/topNodes'),

  // 用户
  users: (params) => http.get('/api/user/getUsers', { params }),
  reExpire: (data) => http.post('/api/user/re_expire', new URLSearchParams(data)),
  reNode: (data) => http.post('/api/user/re_node', new URLSearchParams(data)),
  userEnable: (data) => http.post('/api/user/user_enable', new URLSearchParams(data)),
  routeEnable: (data) => http.post('/api/user/route_enable', new URLSearchParams(data)),
  delUser: (data) => http.post('/api/user/delUser', new URLSearchParams(data)),

  // 节点
  nodes: (params) => http.get('/api/node/getNodes', { params }),
  renameNode: (data) => http.post('/api/node/rename', new URLSearchParams(data)),
  deleteNode: (data) => http.post('/api/node/delete', new URLSearchParams(data)),
  nodeInfo: (data) => http.post('/api/node/node_info', new URLSearchParams(data)),
  setTags: (data) => http.post('/api/node/set_tags', new URLSearchParams(data)),
  expireNode: (data) => http.post('/api/node/expire', new URLSearchParams(data)),
  tagOptions: () => http.get('/api/node/tag_options'),
  registerNode: (data) => http.post('/api/node/register', new URLSearchParams(data)),

  // 路由
  routes: (params) => http.get('/api/route/getAllRoutes', { params }),
  toggleRoute: (data) => http.post('/api/route/toggleRoute', new URLSearchParams(data)),

  // ACL
  getAcl: () => http.post('/api/acl/get_acl'),
  saveAcl: (acl) => http.post('/api/acl/save_acl', new URLSearchParams({ acl })),
  reloadAcl: () => http.post('/api/acl/reload'),

  // 密钥
  keys: (params) => http.get('/api/preauthkey/getPreAuthKey', { params }),
  addKey: (data) => http.post('/api/preauthkey/addKey', new URLSearchParams(data)),
  delKey: (data) => http.post('/api/preauthkey/delKey', new URLSearchParams(data)),

  // 日志
  logs: (params) => http.get('/api/log/getLogs', { params }),

  // 设置
  settings: () => http.get('/api/set/settings'),
  upset: (data) => http.post('/api/set/upset', new URLSearchParams(data)),
  upsetDns: (data) => http.post('/api/set/upset_dns', new URLSearchParams(data)),
  userMode: (mode) => http.post('/api/set/user_mode', new URLSearchParams({ mode })),
  headscaleStatus: () => http.get('/api/set/headscale_status'),
  restartHeadscale: () => http.post('/api/set/restart_headscale'),
  headscaleLog: (params) => http.get('/api/set/headscale_log', { params }),

  // 自己
  changePassword: (data) => http.post('/password', new URLSearchParams(data)),
}

export { http, ElMessage }
