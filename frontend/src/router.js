import { createRouter, createWebHashHistory } from 'vue-router'
import { fetchMe, isManagerRole } from './store'
import api, { ok } from './api'

const routes = [
  { path: '/login', component: () => import('./views/Login.vue'), meta: { public: true } },
  { path: '/register', component: () => import('./views/Register.vue'), meta: { public: true } },
  { path: '/forgot', component: () => import('./views/Forgot.vue'), meta: { public: true } },
  {
    path: '/',
    component: () => import('./layout/MainLayout.vue'),
    children: [
      { path: '', redirect: '/dashboard' },
      { path: 'dashboard', component: () => import('./views/Dashboard.vue'), meta: { manager: true } },
      { path: 'users', component: () => import('./views/Users.vue') },
      { path: 'nodes', component: () => import('./views/Nodes.vue') },
      { path: 'routes', component: () => import('./views/Routes.vue') },
      { path: 'acl', component: () => import('./views/Acl.vue') },
      { path: 'keys', component: () => import('./views/Keys.vue') },
      { path: 'logs', component: () => import('./views/Logs.vue') },
      { path: 'settings', component: () => import('./views/Settings.vue') },
      { path: 'deploy', component: () => import('./views/Deploy.vue') },
      { path: 'help', component: () => import('./views/Help.vue') },
      { path: 'profile', component: () => import('./views/Profile.vue') },
      { path: 'password', component: () => import('./views/Password.vue') },
    ],
  },
]

const router = createRouter({
  history: createWebHashHistory('/web/'),
  routes,
})

// 只接受站内相对路径，避免 ?redirect= 被拿去做开放重定向。
function safeRedirect(value) {
  return typeof value === 'string' && value.startsWith('/') && !value.startsWith('//')
    ? value
    : ''
}

router.beforeEach(async (to) => {
  const user = await fetchMe()
  if (to.meta.public) {
    if (user) {
      // 节点注册流程：未登录时服务端跳到登录页并带上 redirect，
      // 这里已经登录就直接回服务端地址（不是 SPA 路由），交给浏览器整页跳转。
      const redirect = safeRedirect(to.query.redirect)
      if (redirect) {
        window.location.replace(redirect)
        return false
      }
      if (to.path === '/login' || to.path === '/register') {
        return isManagerRole() ? '/dashboard' : '/nodes'
      }
    }
    // 关闭对外注册时，直接访问注册页也退回登录页
    if (to.path === '/register') {
      try {
        const res = await api.regConfig()
        if (!ok(res) || !res.data?.open) return '/login'
      } catch (e) {
        return '/login'
      }
    }
    return true
  }
  if (!user) return { path: '/login' }
  // 控制台只给管理员
  if (to.meta.manager && !isManagerRole()) return '/nodes'
  return true
})

// 部署新版后，老页面可能还在请求旧的分包（文件名带 hash，已被替换）。
// 懒加载失败时自动整页刷新，拿到新的入口和资源，避免“点菜单没反应”。
router.onError((error, to) => {
  const msg = String((error && error.message) || error || '')
  if (!/dynamically imported module|Loading chunk|Importing a module script failed/i.test(msg)) return

  const key = 'hs-chunk-reload'
  const last = Number(sessionStorage.getItem(key) || 0)
  if (Date.now() - last < 10000) return

  sessionStorage.setItem(key, String(Date.now()))
  const target = (to && to.fullPath) || window.location.hash.replace(/^#/, '') || '/dashboard'
  window.location.href = window.location.pathname + '?r=' + Date.now() + '#' + target
})

export default router
