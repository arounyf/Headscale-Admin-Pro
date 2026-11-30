<template>
  <div style="display: grid; grid-template-columns: 2.2fr 1fr; gap: 16px" class="set-row">
    <div class="page-card">
      <div class="page-header">
        <span class="page-title">{{ t('系统设置', 'System Settings') }}</span>
        <span class="auto-hint" :class="{ saved: savedTip }">{{ savedTip ? t('已自动保存', 'Saved automatically') : t('修改后自动保存', 'Auto-save on change') }}</span>
      </div>

      <el-tabs v-model="tab" class="settings-tabs">
        <el-tab-pane :label="t('基础设置', 'Basic')" name="basic">
          <el-form :label-position="narrow ? 'top' : 'right'" :label-width="narrow ? 'auto' : (isEn ? '210px' : '130px')" style="max-width: 720px">
            <el-form-item :label="t('服务地址', 'Server URL')">
              <el-input v-model="form.serverUrl" @change="saveField({ SERVER_URL: form.serverUrl })" />
              <div class="tip">
                {{ t('headscale 对外提供服务的 URL，修改后需重启 headscale', 'Public URL headscale serves on. Restart headscale after changing it.') }}
                <span v-if="form.serverUrlPending" style="color: var(--el-color-warning); margin-left: 8px">
                  {{ t('已保存，待重启生效', 'Saved, pending restart') }}
                </span>
              </div>
            </el-form-item>
            <el-form-item :label="t('新用户默认天数', 'Default days for new users')">
              <el-input v-model="form.defaultRegDays" style="width: 200px" @change="saveField({ DEFAULT_REG_DAYS: form.defaultRegDays })" />
              <div class="tip">{{ t('新用户注册默认到期天数，0 代表默认禁用', 'Default expiry days for new users; 0 means disabled by default') }}</div>
            </el-form-item>
            <el-form-item :label="t('默认节点限制', 'Default node limit')">
              <el-input v-model="form.defaultNodeCount" style="width: 200px" @change="saveField({ DEFAULT_NODE_COUNT: form.defaultNodeCount })" />
              <div class="tip">{{ t('新用户注册默认节点数量限制', 'Default node limit for new users') }}</div>
            </el-form-item>
            <el-form-item :label="t('对外注册', 'Open registration')">
              <el-switch v-model="form.openUserReg" @change="(v) => saveField({ OPEN_USER_REG: onoff(v) })" />
              <div class="tip">{{ t('是否允许新用户注册', 'Whether new users can register') }}</div>
            </el-form-item>
            <el-form-item :label="t('用户模式', 'User mode')">
              <el-switch v-model="form.userMode" @change="onUserModeChange" />
              <div class="tip">{{ t('管理员以用户视角查看数据（只看自己的节点/路由等）', 'Admins view data as a regular user (only their own nodes, routes, etc.)') }}</div>
            </el-form-item>
            <el-form-item :label="t('记录登录 IP', 'Log login IPs')">
              <el-switch v-model="form.ipLogEnabled" @change="(v) => saveField({ IP_LOG_ENABLED: onoff(v) })" />
              <div class="tip">{{ t('开启后登录、注册、找回密码的面板日志会记录来源 IP，不再查询归属地', 'When enabled, panel logs for sign-in, sign-up and password recovery record the source IP instead of looking up its location') }}</div>
            </el-form-item>
            <el-form-item :label="t('流量网卡', 'Traffic interface')">
              <el-select v-model="form.monitorIface" clearable style="width: 260px" :placeholder="t('自动（默认路由网卡）', 'Auto (default route)')" @change="(v) => saveField({ MONITOR_IFACE: v || '' })">
                <el-option :label="t('自动（默认路由网卡）', 'Auto (default route)')" value="" />
                <el-option v-for="n in form.netInterfaces" :key="n.name" :label="n.name + (n.up ? '' : t('（未启用）', ' (down)'))" :value="n.name" />
              </el-select>
              <div class="tip">{{ t('仪表盘的实时/历史流量统计这张网卡；留空按默认路由自动选择', 'The dashboard live/history charts monitor this interface; empty follows the default route') }}</div>
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane :label="t('MagicDNS 与 DNS', 'MagicDNS & DNS')" name="dns">
          <el-form :label-position="narrow ? 'top' : 'right'" :label-width="narrow ? 'auto' : (isEn ? '210px' : '130px')" style="max-width: 720px">
            <el-form-item label="MagicDNS">
              <el-switch v-model="form.magicDns" @change="saveDns" />
            </el-form-item>
            <el-form-item :label="t('基础域名', 'Base domain')">
              <el-input v-model="form.baseDomain" placeholder="example.com" @change="saveDns" />
              <div class="tip">{{ t('必须是 FQDN，且与 server_url 的域名不同，否则 headscale 起不来', 'Must be an FQDN different from the server_url domain, or headscale will fail to start') }}</div>
            </el-form-item>
            <el-form-item :label="t('DNS 服务器', 'DNS servers')">
              <el-input v-model="form.nameserversText" type="textarea" :rows="4" placeholder="1.1.1.1&#10;8.8.8.8" @change="saveDns" />
              <div class="tip">{{ t('一行一个，支持 IPv4 / IPv6 / https:// 的 DoH 地址', 'One per line; IPv4 / IPv6 / https:// DoH addresses are supported') }}</div>
            </el-form-item>
            <el-form-item :label="t('搜索域', 'Search domains')">
              <el-input v-model="form.searchDomainsText" type="textarea" :rows="2" placeholder="corp.example.com" @change="saveDns" />
              <div class="tip">{{ t('修改后自动保存，点右侧「重启 headscale」生效', 'Saved automatically. Click "Restart headscale" on the right to apply.') }}</div>
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane :label="t('邮件设置', 'Email')" name="mail">
          <el-form :label-position="narrow ? 'top' : 'right'" :label-width="narrow ? 'auto' : (isEn ? '210px' : '130px')" style="max-width: 720px">
            <el-form-item :label="t('邮箱验证注册', 'Email verification for registration')">
              <el-switch v-model="form.emailVerifyReg" @change="(v) => saveField({ EMAIL_VERIFY_REG: onoff(v) })" />
              <div class="tip">{{ t('开启后注册需邮箱验证码；关闭时用图形验证码', 'When enabled, registration requires an email code; otherwise a CAPTCHA is used') }}</div>
            </el-form-item>
            <el-form-item :label="t('SMTP服务器', 'SMTP server')">
              <el-input v-model="form.smtpHost" placeholder="smtp.qq.com" style="width: 300px" @change="saveField({ SMTP_HOST: form.smtpHost })" />
            </el-form-item>
            <el-form-item :label="t('SMTP端口', 'SMTP port')">
              <el-input v-model="form.smtpPort" placeholder="465" style="width: 120px" @change="saveField({ SMTP_PORT: form.smtpPort })" />
              <div class="tip">465(SSL) / 587(STARTTLS)</div>
            </el-form-item>
            <el-form-item :label="t('发件邮箱', 'From address')">
              <el-input v-model="form.smtpFrom" placeholder="xxx@qq.com" style="width: 300px" @change="saveField({ SMTP_FROM: form.smtpFrom })" />
            </el-form-item>
            <el-form-item :label="t('登录用户', 'SMTP user')">
              <el-input v-model="form.smtpUser" placeholder="xxx@qq.com" style="width: 300px" @change="saveField({ SMTP_USER: form.smtpUser })" />
            </el-form-item>
            <el-form-item :label="t('授权码', 'Auth code')">
              <el-input v-model="form.smtpPassword" show-password style="width: 300px" @change="saveField({ SMTP_PASSWORD: form.smtpPassword })" />
            </el-form-item>
            <el-form-item :label="t('发件昵称', 'Sender name')">
              <el-input v-model="form.smtpFromName" style="width: 300px" @change="saveField({ SMTP_FROM_NAME: form.smtpFromName })" />
            </el-form-item>
            <el-form-item :label="t('SSL加密', 'SSL encryption')">
              <el-switch v-model="form.smtpSsl" @change="(v) => saveField({ SMTP_SSL: onoff(v) })" />
              <div class="tip">{{ t('开启用 SSL(465)，关闭用 STARTTLS(587)', 'Enabled: SSL (465); disabled: STARTTLS (587)') }}</div>
            </el-form-item>
          </el-form>
        </el-tab-pane>
      </el-tabs>
    </div>

    <div>
      <div class="page-card" style="margin-bottom: 16px">
        <div class="page-header"><span class="page-title">{{ t('headscale 进程管理', 'headscale process') }}</span></div>
        <el-button type="primary" plain :loading="restarting" @click="restart">{{ t('重启 headscale', 'Restart headscale') }}</el-button>
      </div>
      <div class="page-card">
        <div class="page-header"><span class="page-title">{{ t('headscale 日志', 'headscale logs') }}</span></div>
        <el-button type="primary" plain @click="openLog">{{ t('查看日志', 'View logs') }}</el-button>
      </div>
    </div>

    <el-dialog v-model="logDlg" :title="t('headscale 日志', 'headscale logs')" width="860px" @closed="logText = ''">
      <pre class="log-box">{{ logText || t('加载中...', 'Loading...') }}</pre>
      <div style="display: flex; gap: 8px; margin-top: 10px; align-items: center">
        <el-button size="small" @click="loadLog(1)">{{ t('最新', 'Latest') }}</el-button>
        <el-button size="small" :disabled="!hasOlder" @click="loadLog(logPage + 1)">{{ t('更早', 'Older') }}</el-button>
        <span style="color: var(--text-3); font-size: 12px">{{ t('第 {n} 页', 'Page {n}', { n: logPage }) }}</span>
      </div>
    </el-dialog>
  </div>
</template>

<script setup>
import { ElMessage } from 'element-plus/es/components/message/index'
import { onMounted, onBeforeUnmount, ref } from 'vue'
import { useRouter } from 'vue-router'
import api, { ok } from '../api'
import { fetchMe } from '../store'
import { t, apiMsg, isEn } from '../i18n'
import { useNarrow } from '../useMedia'

const router = useRouter()
const narrow = useNarrow()
const tab = ref('basic')
const savedTip = ref(false)
const restarting = ref(false)
let savedTimer = null

function flashSaved() {
  savedTip.value = true
  clearTimeout(savedTimer)
  savedTimer = setTimeout(() => { savedTip.value = false }, 1600)
}
const logDlg = ref(false)
const logText = ref('')
const logPage = ref(1)
const hasOlder = ref(false)

const form = ref({
  serverUrl: '',
  serverUrlPending: false,
  defaultRegDays: '',
  defaultNodeCount: '',
  openUserReg: false,
  userMode: false,
  ipLogEnabled: true,
  monitorIface: '',
  netInterfaces: [],
  magicDns: true,
  baseDomain: '',
  nameserversText: '',
  searchDomainsText: '',
  emailVerifyReg: false,
  smtpHost: '',
  smtpPort: '',
  smtpUser: '',
  smtpPassword: '',
  smtpFrom: '',
  smtpFromName: '',
  smtpSsl: true,
})

const onoff = (v) => (v ? 'on' : 'off')

async function load() {
  const res = await api.settings()
  if (!ok(res) || !res.data) return
  const d = res.data
  form.value = {
    serverUrl: d.serverUrl || '',
    serverUrlPending: !!d.serverUrlPending,
    defaultRegDays: d.defaultRegDays || '',
    defaultNodeCount: d.defaultNodeCount || '',
    openUserReg: !!d.openUserReg,
    userMode: !!d.userMode,
    ipLogEnabled: d.ipLogEnabled !== false,
    monitorIface: d.monitorIface || '',
    netInterfaces: d.netInterfaces || [],
    magicDns: !!d.magicDns,
    baseDomain: d.baseDomain || '',
    nameserversText: (d.nameservers || []).join('\n'),
    searchDomainsText: (d.searchDomains || []).join('\n'),
    emailVerifyReg: !!d.emailVerifyReg,
    smtpHost: d.smtpHost || '',
    smtpPort: d.smtpPort || '',
    smtpUser: d.smtpUser || '',
    smtpPassword: d.smtpPassword || '',
    smtpFrom: d.smtpFrom || '',
    smtpFromName: d.smtpFromName || '',
    smtpSsl: d.smtpSsl !== false,
  }
}

function toastSaved(text = t('已保存', 'Saved')) {
  ElMessage({ message: text, type: 'success', duration: 2000, grouping: true, showClose: false })
}

// 单个设置项自动保存：失焦/切换开关时提交，一次只发一个值
async function saveField(payload) {
  const res = await api.upset(payload)
  if (!ok(res)) { ElMessage.error(apiMsg(res.msg, '保存失败', 'Failed to save')); return }
  flashSaved()
  if (res.msg && res.msg.includes('重启')) {
    if (payload.SERVER_URL !== undefined) form.value.serverUrlPending = true
    toastSaved(t('已保存，重启 headscale 后生效', 'Saved. Restart headscale to apply.'))
  } else toastSaved()
}

async function saveDns() {
  const f = form.value
  const res = await api.upsetDns({
    magicDns: onoff(f.magicDns),
    baseDomain: f.baseDomain,
    nameservers: f.nameserversText,
    searchDomains: f.searchDomainsText,
  })
  if (!ok(res)) { ElMessage.error(apiMsg(res.msg, '保存失败', 'Failed to save')); return }
  flashSaved()
  if (!String(res.msg || '').includes('未修改')) toastSaved(t('已保存，重启 headscale 后生效', 'Saved. Restart headscale to apply.'))
}

async function onUserModeChange(v) {
  const res = await api.userMode(v ? 'user' : 'admin')
  if (ok(res)) {
    toastSaved()
    await fetchMe(true)
    // 用户模式下设置页不可见，切过去后离开当前页
    if (v) router.push('/nodes')
  } else { ElMessage.error(apiMsg(res.msg, '切换失败', 'Failed to switch')); form.value.userMode = !v }
}

async function restart() {
  restarting.value = true
  try {
    const res = await api.restartHeadscale()
    if (ok(res)) {
      form.value.serverUrlPending = false
      ElMessage.success(apiMsg(res.msg, '正在重启', 'Restarting headscale. Refresh the page in a few seconds.'))
    } else ElMessage.error(apiMsg(res.msg, '重启失败', 'Failed to restart'))
  } finally { restarting.value = false }
}

function openLog() {
  logDlg.value = true
  loadLog(1)
}

async function loadLog(page) {
  const res = await api.headscaleLog({ page, size: 100, pos: 'tail', total: page === 1 ? 1 : '' })
  if (!ok(res) || !res.data) {
    const detail = res.msg ? t('加载失败：', 'Failed to load: ') + res.msg : ''
    logText.value = apiMsg(detail, '加载失败', 'Failed to load')
    return
  }
  logPage.value = res.data.page
  hasOlder.value = !!res.data.has_older
  logText.value = res.data.lines || t('（没有日志）', '(No logs)')
}

onMounted(load)
onBeforeUnmount(() => clearTimeout(savedTimer))
</script>

<style scoped>
.tip { color: var(--text-3); font-size: 12px; margin-left: 10px; line-height: 1.4; }
.auto-hint { font-size: 12px; color: var(--text-3); font-weight: 400; }
.auto-hint.saved { color: var(--success); }
.auto-hint { transition: color 0.2s; }
@media (max-width: 700px) {
  .tip { margin-left: 0; margin-top: 2px; }
  .settings-tabs :deep(.el-tabs__item) { padding: 0 14px; font-size: 13.5px; }
  .log-box { max-height: 52vh; }
}
.log-box {
  max-height: 420px;
  overflow: auto;
  background: #2d2d2d;
  color: #e0e0e0;
  padding: 12px;
  font-size: 12px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-all;
  margin: 0;
  font-family: Menlo, Monaco, Consolas, monospace;
}
@media (max-width: 1100px) { .set-row { grid-template-columns: 1fr !important; } }
</style>

<style scoped>
.settings-tabs :deep(.el-tabs__header) { margin-bottom: 28px; }
/* 给输入框的聚焦光环留出空间，避免被 tabs 的 overflow:hidden 削平顶部 */
.settings-tabs :deep(.el-tabs__content) { padding-top: 8px; }
.settings-tabs :deep(.el-tabs__nav-wrap::after) { height: 1px; background: var(--border); }
.settings-tabs :deep(.el-tabs__item) {
  height: 46px;
  padding: 0 24px;
  font-size: 14.5px;
  font-weight: 500;
  color: var(--text-2);
}
.settings-tabs :deep(.el-tabs__item.is-active) { color: var(--primary); font-weight: 650; }
.settings-tabs :deep(.el-tabs__active-bar) { height: 3px; border-radius: 3px; }
</style>
