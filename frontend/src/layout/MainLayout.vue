<template>
  <div class="shell">
    <div class="route-progress" :class="{ run: progress }"></div>
    <div v-if="isMobile && mobileOpen" class="side-mask" @click="mobileOpen = false"></div>
    <aside class="side" :class="{ collapsed, open: mobileOpen }">
      <div class="brand" @click="go('/dashboard')">
        <AppLogo class="brand-logo" />
        <transition name="fade">
          <div v-if="!collapsed || isMobile" class="brand-text">
            <div class="brand-name">{{ t('异地组网', 'Mesh Network') }}</div>
            <div class="brand-sub">Headscale Admin Pro</div>
          </div>
        </transition>
      </div>

      <nav class="nav">
        <div v-for="g in visibleGroups" :key="g.label" class="nav-group">
          <div v-if="!collapsed || isMobile" class="nav-group-label">{{ g.label }}</div>
          <div
            v-for="m in g.items"
            :key="m.path"
            class="nav-item"
            :class="{ active: isActive(m.path) }"
            @click="go(m.path)"
          >
            <el-icon class="nav-ico"><component :is="m.icon" /></el-icon>
            <transition name="fade">
              <span v-if="!collapsed || isMobile" class="nav-text">{{ m.title }}</span>
            </transition>
          </div>
        </div>
      </nav>

    </aside>

    <div class="main">
      <header class="topbar">
        <div class="crumb">
          <el-icon class="collapse-btn" @click="toggleSide">
            <Menu v-if="isMobile" /><Expand v-else-if="collapsed" /><Fold v-else />
          </el-icon>
          <el-breadcrumb separator="/">
            <el-breadcrumb-item>{{ t('首页', 'Home') }}</el-breadcrumb-item>
            <el-breadcrumb-item>{{ pageTitle }}</el-breadcrumb-item>
          </el-breadcrumb>
        </div>

        <div class="top-actions">
          <el-tooltip :content="t('GitHub 仓库', 'GitHub repository')" placement="bottom">
            <a class="git-link github" href="https://github.com/arounyf/Headscale-Admin-Pro" target="_blank" rel="noopener noreferrer" :aria-label="t('GitHub 仓库', 'GitHub repository')">
              <svg viewBox="0 0 16 16" width="17" height="17" fill="currentColor" aria-hidden="true">
                <path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.01 8.01 0 0 0 16 8c0-4.42-3.58-8-8-8Z"/>
              </svg>
            </a>
          </el-tooltip>
          <el-tooltip :content="t('Gitee 仓库', 'Gitee repository')" placement="bottom">
            <a class="git-link gitee" href="https://gitee.com/arounyf/headscale-admin-pro" target="_blank" rel="noopener noreferrer" :aria-label="t('Gitee 仓库', 'Gitee repository')">
              <svg viewBox="0 0 24 24" width="17" height="17" fill="currentColor" aria-hidden="true">
                <path d="M11.984 0A12 12 0 0 0 0 12a12 12 0 0 0 12 12 12 12 0 0 0 12-12A12 12 0 0 0 12 0a12 12 0 0 0-.016 0zm6.09 5.333c.328 0 .593.266.592.593v1.482a.594.594 0 0 1-.593.592H9.777c-.982 0-1.778.796-1.778 1.778v5.63c0 .327.266.592.593.592h5.63c.982 0 1.778-.796 1.778-1.778v-.296a.593.593 0 0 0-.592-.593h-4.15a.592.592 0 0 1-.592-.592v-1.482a.593.593 0 0 1 .593-.592h6.815c.327 0 .593.265.593.592v3.408a4 4 0 0 1-4 4H5.926a.593.593 0 0 1-.593-.593V9.778a4.444 4.444 0 0 1 4.445-4.444h8.296Z"/>
              </svg>
            </a>
          </el-tooltip>
          <el-tooltip :content="t(theme.dark ? '切换到日间模式' : '切换到夜间模式', theme.dark ? 'Switch to light mode' : 'Switch to dark mode')" placement="bottom">
            <el-icon class="icon-btn" @click="toggleTheme">
              <Sunny v-if="theme.dark" /><Moon v-else />
            </el-icon>
          </el-tooltip>
          <el-tooltip :content="t('切换语言', 'Switch language')" placement="bottom">
            <button class="lang-btn" type="button" @click="toggleLang">{{ isEn ? '中' : 'EN' }}</button>
          </el-tooltip>
          <el-popover placement="bottom" :width="248" trigger="click">
            <template #reference>
              <el-icon class="icon-btn" :aria-label="t('外观主题', 'Theme')"><Brush /></el-icon>
            </template>
            <div class="ui-theme-grid">
              <button
                v-for="(v, k) in UI_THEMES"
                :key="k"
                type="button"
                class="ui-theme"
                :class="{ active: theme.ui === k }"
                @click="setUi(k)"
              >
                <span class="ui-swatch" :style="{ background: v.preview }"></span>
                <span class="ui-name">{{ t(v.zh, v.en) }}</span>
              </button>
            </div>
            <div class="accent-tip">{{ t('外观主题', 'Theme') }}</div>
          </el-popover>
          <el-tag type="success" effect="plain" round size="small" class="status-pill">
            <span class="status-dot"></span> {{ t('Headscale 运行中', 'Headscale running') }}
          </el-tag>
          <el-tooltip v-if="auth.user && auth.user.role === 'manager'" :content="t('开启后只查看自己的数据', 'Only show your own data when enabled')" placement="bottom">
            <div class="mode-toggle" :class="{ on: userMode }">
              <span>{{ t('用户视图', 'User view') }}</span>
              <el-switch v-model="userMode" size="small" @change="toggleUserMode" />
            </div>
          </el-tooltip>
          <el-tooltip :content="t('刷新当前页', 'Reload page')" placement="bottom">
            <el-icon class="icon-btn" @click="reloadPage"><Refresh /></el-icon>
          </el-tooltip>
          <el-dropdown @command="onUserCommand">
            <div class="user-chip">
              <div class="avatar">{{ (auth.user?.name || '?').slice(0, 1).toUpperCase() }}</div>
              <span class="user-name">{{ auth.user?.display_name || auth.user?.name }}</span>
              <el-icon class="chev"><ArrowDown /></el-icon>
            </div>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item command="profile">{{ t('基本资料', 'Profile') }}</el-dropdown-item>
                <el-dropdown-item command="password">{{ t('修改密码', 'Change password') }}</el-dropdown-item>
                <el-dropdown-item command="logout" divided>{{ t('退出登录', 'Sign out') }}</el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </header>

      <main class="content">
        <router-view v-slot="{ Component }">
          <transition name="fade-slide" mode="out-in">
            <!-- 用户模式切换后强制重挂载当前页，让页面按新身份重新拉数据 -->
            <component :is="Component" :key="pageKey" />
          </transition>
        </router-view>
      </main>
    </div>
  </div>
</template>

<script setup>
import { ElMessage } from 'element-plus/es/components/message/index'
import { ElMessageBox } from 'element-plus/es/components/message-box/index'
import AppLogo from '../components/AppLogo.vue'
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import api, { ok } from '../api'
import { auth, fetchMe, isManager, isManagerRole, clearAuth } from '../store'
import { t, toggleLang, isEn, apiMsg, okCancel } from '../i18n'
import { theme, toggleTheme, setUi, UI_THEMES } from '../theme'
import { useMediaQuery } from '../useMedia'

const route = useRoute()
const router = useRouter()
const collapsed = ref(false)
const progress = ref(false)

// 手机上侧栏改成抽屉，默认收起，点导航后自动关闭
const isMobile = useMediaQuery('(max-width: 900px)')
const mobileOpen = ref(false)
watch(isMobile, () => { mobileOpen.value = false })

function toggleSide() {
  if (isMobile.value) mobileOpen.value = !mobileOpen.value
  else collapsed.value = !collapsed.value
}

function go(path) {
  if (isMobile.value) mobileOpen.value = false
  if (route.path !== path) router.push(path)
}

// 页面的 key 带上用户模式：模式一变就重新挂载，触发 onMounted 里的 load()。
const pageKey = computed(() => `${route.path}:${auth.user?.user_mode ? 'user' : 'admin'}`)

let progressTimer = null
watch(() => route.fullPath, () => {
  if (isMobile.value) mobileOpen.value = false
  progress.value = false
  requestAnimationFrame(() => {
    progress.value = true
    clearTimeout(progressTimer)
    progressTimer = setTimeout(() => { progress.value = false }, 620)
  })
})

const menuGroups = computed(() => [
  { label: t('概览', 'Overview'), items: [{ path: '/dashboard', title: t('控制台', 'Dashboard'), icon: 'Odometer', roleOnly: true }] },
  {
    label: t('网络管理', 'Network'),
    items: [
      { path: '/users', title: t('用户', 'Users'), icon: 'User', managerOnly: true },
      { path: '/nodes', title: t('节点', 'Nodes'), icon: 'Monitor' },
      { path: '/routes', title: t('路由', 'Routes'), icon: 'Share' },
      { path: '/acl', title: 'ACL', icon: 'Lock', managerOnly: true },
      { path: '/keys', title: t('密钥', 'Keys'), icon: 'Key' },
    ],
  },
  {
    label: t('系统管理', 'System'),
    items: [
      { path: '/logs', title: t('日志', 'Logs'), icon: 'Document' },
      { path: '/settings', title: t('设置', 'Settings'), icon: 'Setting', managerOnly: true },
    ],
  },
  {
    label: t('帮助', 'Help'),
    items: [
      { path: '/deploy', title: t('指令', 'Commands'), icon: 'Cpu' },
      { path: '/help', title: t('文档', 'Docs'), icon: 'Reading' },
    ],
  },
])

const visibleGroups = computed(() =>
  menuGroups.value
    .map((g) => ({
      label: g.label,
      items: g.items.filter((m) => {
        if (m.roleOnly) return isManagerRole()
        if (!m.managerOnly) return true
        return isManager()
      }),
    }))
    .filter((g) => g.items.length)
)

const allItems = computed(() => menuGroups.value.flatMap((g) => g.items))
const pageTitle = computed(() => {
  if (route.path === '/profile') return t('基本资料', 'Profile')
  if (route.path === '/password') return t('修改密码', 'Change password')
  const m = allItems.value.find((x) => route.path.startsWith(x.path))
  return m ? m.title : ''
})

const isActive = (p) => route.path === p

const userMode = ref(!!auth.user?.user_mode)
watch(() => auth.user?.user_mode, (v) => { userMode.value = !!v })

async function toggleUserMode(val) {
  try {
    const res = await api.userMode(val ? 'user' : 'admin')
    if (ok(res)) {
      ElMessage.success(apiMsg(res.msg, '已切换', 'Switched'))
      await fetchMe(true)
      if (!isManager() && !['/nodes', '/keys', '/logs', '/deploy', '/help', '/profile', '/password'].includes(route.path)) {
        router.push('/nodes')
      }
    } else {
      ElMessage.error(apiMsg(res.msg, '切换失败', 'Failed to switch'))
      userMode.value = !val
    }
  } catch (e) {
    ElMessage.error(t('切换失败', 'Failed to switch'))
    userMode.value = !val
  }
}

function reloadPage() {
  window.location.reload()
}

async function onUserCommand(cmd) {
  if (cmd === 'profile') return router.push('/profile')
  if (cmd === 'password') return router.push('/password')
  if (cmd === 'logout') {
    try {
      await ElMessageBox.confirm(t('确认退出登录？', 'Sign out of the panel?'), t('提示', 'Confirm'), { type: 'warning', ...okCancel() })
    } catch (e) { return }
    await api.logout()
    clearAuth()
    router.push('/login')
  }
}
</script>

<style scoped>
.shell { display: flex; height: 100%; position: relative; }

.route-progress {
  position: fixed;
  top: 0;
  left: 0;
  height: 2px;
  width: 0;
  z-index: 3000;
  border-radius: 0 2px 2px 0;
  background: linear-gradient(90deg, #5d87ff, #38c0fc);
  box-shadow: 0 0 8px rgba(93, 135, 255, 0.55);
  opacity: 0;
  pointer-events: none;
}
.route-progress.run { animation: route-bar 0.6s cubic-bezier(0.3, 0.8, 0.4, 1) forwards; }
@keyframes route-bar {
  0% { width: 0; opacity: 1; }
  70% { width: 72%; opacity: 1; }
  100% { width: 100%; opacity: 0; }
}

.side {
  width: 232px;
  flex-shrink: 0;
  background: var(--panel-grad);
  border-right: 1px solid var(--border);
  box-shadow: inset -1px 0 0 var(--raise-hi), 8px 0 26px -24px var(--ambient);
  display: flex;
  flex-direction: column;
  transition: width 0.22s ease;
  overflow: hidden;
}
.side.collapsed { width: 74px; }

.brand {
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 18px 18px 14px;
  cursor: pointer;
}
.brand-logo {
  width: 38px;
  height: 38px;
  flex-shrink: 0;
  border-radius: 11px;
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.35),
    0 8px 18px -6px color-mix(in srgb, var(--logo-mid) 45%, transparent);
}
.brand-name { color: var(--text); font-size: 14.5px; font-weight: 650; }
.brand-sub { color: var(--text-3); font-size: 11px; margin-top: 1px; }

.nav { flex: 1; padding: 4px 12px; overflow-y: auto; }
.nav-group { margin-bottom: 8px; }
.nav-group-label {
  color: var(--text-3);
  font-size: 11.5px;
  letter-spacing: 0.04em;
  padding: 10px 12px 6px;
}
.nav-item {
  position: relative;
  display: flex;
  align-items: center;
  gap: 11px;
  height: 40px;
  padding: 0 12px;
  border-radius: 9px;
  color: var(--text-2);
  cursor: pointer;
  margin-bottom: 2px;
  transition: background 0.15s ease, color 0.15s ease, padding-left 0.15s ease;
  white-space: nowrap;
}
.nav-item.active::before {
  content: "";
  position: absolute;
  left: 0;
  top: 50%;
  width: 3px;
  height: 0;
  border-radius: 3px;
  background: var(--primary);
  transform: translateY(-50%);
  animation: nav-marker 0.22s ease forwards;
}
@keyframes nav-marker { to { height: 18px; } }
.nav-item:hover {
  background: linear-gradient(180deg, var(--surface-2), color-mix(in srgb, var(--surface-2) 88%, var(--surface)));
  color: var(--text);
  box-shadow: inset 0 1px 0 var(--raise-hi);
}
.nav-item.active {
  background: linear-gradient(
    180deg,
    color-mix(in srgb, var(--primary) 14%, var(--surface)),
    color-mix(in srgb, var(--primary) 6%, var(--surface))
  );
  color: var(--primary);
  font-weight: 500;
  box-shadow:
    inset 0 1px 0 var(--raise-hi),
    inset 0 0 0 1px rgba(var(--primary-rgb), 0.18),
    0 4px 12px -6px rgba(var(--primary-rgb), 0.4);
}
.nav-ico { font-size: 17px; }
.nav-text { font-size: 13.5px; }

.main { flex: 1; display: flex; flex-direction: column; min-width: 0; }

.topbar {
  height: 60px;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 22px;
  background: var(--panel-grad);
  border-bottom: 1px solid var(--border);
  box-shadow: inset 0 1px 0 var(--raise-hi), 0 12px 26px -24px var(--ambient);
}
.crumb { display: flex; align-items: center; gap: 12px; }
.collapse-btn { font-size: 17px; color: var(--text-2); cursor: pointer; }
.collapse-btn:hover { color: var(--primary); }

.top-actions { display: flex; align-items: center; gap: 12px; }
.git-link {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--text-2);
  transition: background 0.15s, color 0.15s;
}
.git-link:hover {
  background: var(--surface-2);
  color: var(--text);
  box-shadow: inset 0 1px 0 var(--raise-hi), 0 3px 8px -5px var(--ambient);
}
.lang-btn {
  height: 32px;
  min-width: 34px;
  padding: 0 9px;
  border: 1px solid var(--border);
  border-radius: 9px;
  background: linear-gradient(180deg, var(--surface), var(--surface-2));
  color: var(--text-2);
  font-family: inherit;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  box-shadow: inset 0 1px 0 var(--raise-hi), 0 1px 2px var(--raise-lo);
  transition: border-color 0.15s, background 0.15s, color 0.15s, box-shadow 0.15s;
}
.lang-btn:hover {
  border-color: var(--el-color-primary-light-5);
  color: var(--primary);
  box-shadow: inset 0 1px 0 var(--raise-hi), 0 4px 10px -6px var(--ambient);
}
.git-link.github:hover { color: #24292f; }
.git-link.gitee:hover { color: #c71d23; }
.mode-toggle {
  display: flex;
  align-items: center;
  gap: 9px;
  height: 30px;
  padding: 0 8px 0 12px;
  border: 1px solid var(--border);
  border-radius: 15px;
  background: var(--surface-2);
  color: var(--text-2);
  font-size: 12.5px;
  cursor: pointer;
  transition: border-color 0.16s, background 0.16s, color 0.16s;
}
.mode-toggle:hover { border-color: var(--el-color-primary-light-5); }
.mode-toggle.on {
  border-color: var(--el-color-primary-light-7);
  background: var(--el-color-primary-light-9);
  color: var(--primary);
}
.mode-toggle :deep(.el-switch) { --el-switch-on-color: var(--primary); }
.status-pill { display: flex; align-items: center; }
.status-dot {
  width: 6px; height: 6px; border-radius: 50%;
  background: var(--success);
  box-shadow: 0 0 0 3px rgba(103, 194, 58, 0.18);
  display: inline-block;
  margin-right: 5px;
}
.icon-btn {
  width: 32px;
  height: 32px;
  padding: 0;
  font-size: 17px;
  color: var(--text-2);
  cursor: pointer;
  border-radius: 9px;
  transition: background 0.15s, color 0.15s, transform 0.15s;
}
.icon-btn svg { flex-shrink: 0; }
.icon-btn:hover {
  background: var(--surface-2);
  color: var(--primary);
  transform: translateY(-1px);
  box-shadow: inset 0 1px 0 var(--raise-hi), 0 3px 8px -5px var(--ambient);
}
.user-chip {
  display: flex;
  align-items: center;
  gap: 9px;
  cursor: pointer;
  padding: 5px 8px;
  border-radius: 10px;
  transition: background 0.15s;
}
.user-chip:hover { background: var(--surface-2); }
.avatar {
  width: 30px;
  height: 30px;
  border-radius: 9px;
  background: linear-gradient(135deg, var(--primary), var(--primary-2));
  color: #fff;
  font-size: 14px;
  font-weight: 600;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.35),
    0 6px 14px -6px rgba(var(--primary-rgb), 0.55);
}
.user-name { font-size: 13.5px; color: var(--text); }
.chev { font-size: 12px; color: var(--text-3); }

.content { flex: 1; overflow-y: auto; padding: 24px 26px; }
.content > * { width: 100%; max-width: 1320px; margin-left: auto; margin-right: auto; }

.fade-enter-active, .fade-leave-active { transition: opacity 0.15s; }
.fade-enter-from, .fade-leave-to { opacity: 0; }

/* ===== 外观主题选择 ===== */
.ui-theme-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
}
.ui-theme {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  padding: 7px 9px;
  border: 1px solid var(--border);
  border-radius: 9px;
  background: var(--surface);
  color: var(--text-2);
  font-family: inherit;
  font-size: 12.5px;
  cursor: pointer;
  transition: border-color 0.15s ease, background 0.15s ease, color 0.15s ease;
}
.ui-theme:hover { border-color: var(--primary); color: var(--text); }
.ui-theme.active {
  border-color: var(--primary);
  background: var(--el-color-primary-light-9);
  color: var(--primary);
}
.ui-swatch {
  width: 22px;
  height: 22px;
  flex-shrink: 0;
  border-radius: 6px;
  box-shadow: inset 0 0 0 1px rgba(0, 0, 0, 0.08);
}
.ui-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.accent-tip {
  margin-top: 10px;
  text-align: center;
  color: var(--text-3);
  font-size: 12px;
}

/* ===== 移动端：侧栏改抽屉 ===== */
@media (max-width: 900px) {
  .side {
    position: fixed;
    top: 0;
    left: 0;
    bottom: 0;
    z-index: 220;
    width: 252px;
    max-width: 84vw;
    transform: translateX(-100%);
    transition: transform 0.24s ease, box-shadow 0.24s ease;
    box-shadow: none;
  }
  .side.open {
    transform: translateX(0);
    box-shadow: 14px 0 40px rgba(0, 0, 0, 0.18);
  }
  /* 抽屉里永远显示完整宽度，折叠状态只影响桌面 */
  .side.collapsed { width: 252px; }
  .side-mask {
    position: fixed;
    inset: 0;
    z-index: 210;
    background: rgba(9, 14, 22, 0.45);
    animation: mask-in 0.2s ease;
  }
  @keyframes mask-in { from { opacity: 0; } to { opacity: 1; } }

  .topbar { height: 54px; padding: 0 12px; gap: 8px; }
  .crumb { gap: 8px; min-width: 0; }
  .crumb :deep(.el-breadcrumb__item:first-child),
  .crumb :deep(.el-breadcrumb__separator) { display: none; }
  .crumb :deep(.el-breadcrumb) { font-size: 13.5px; white-space: nowrap; }
  .crumb :deep(.el-breadcrumb__inner) { color: var(--text); font-weight: 600; }

  .top-actions { gap: 6px; }
  .git-link, .status-pill, .user-name, .chev { display: none; }
  .icon-btn { width: 30px; height: 30px; font-size: 16px; }
  .lang-btn { height: 30px; min-width: 30px; padding: 0 7px; }
  .user-chip { padding: 3px; }
  .avatar { width: 28px; height: 28px; font-size: 13px; }
  .mode-toggle { height: 28px; padding: 0 6px 0 9px; gap: 6px; }
  .mode-toggle > span { display: none; }

  .content { padding: 14px 12px calc(20px + env(safe-area-inset-bottom)); }
}
</style>
