<template>
  <div>
    <div class="page-card cmd-card">
      <div class="page-header">
        <div>
          <span class="page-title">{{ t('指令中心', 'Command center') }}</span>
          <div class="page-sub">{{ mode === 'up' ? t('在需要加入组网的设备上执行', 'Run on the device you want to join') : t('修改已连接节点的配置时执行', 'Run to change settings of a connected node') }}</div>
        </div>
        <el-segmented v-model="mode" :options="modeOptions" />
      </div>

      <div class="cmd-box" :title="t('点击复制命令', 'Click to copy command')" @click="copyCmd">
        <div class="cmd-bar">
          <i></i><i></i><i></i>
          <span>tailscale {{ mode }}</span>
          <span class="cmd-copy">
            <el-icon><CopyDocument /></el-icon>{{ copied ? t('已复制', 'Copied') : t('点击复制', 'Click to copy') }}
          </span>
        </div>
        <pre class="cmd-text">{{ command }}</pre>
      </div>

      <div class="cmd-hint">
        <el-icon><InfoFilled /></el-icon>
        <template v-if="mode === 'up'">
          {{ t('先安装 tailscale，再用管理员 / root 权限执行；点击命令区域即可复制，下方选项会实时写入命令。', 'Install Tailscale first, then run with administrator / root privileges. Click the command area to copy; the options below are added to the command live.') }}
        </template>
        <template v-else>
          {{ t('节点已通过 up 加入组网后，用 set 修改该设备的配置；点击命令区域即可复制。', 'After a node has joined with up, use set to change its configuration. Click the command area to copy.') }}
        </template>
      </div>
    </div>

    <div class="page-card">
      <div class="page-header deploy-head">
        <div>
          <span class="page-title">{{ tab === 'options' ? t('连接选项', 'Connection options') : t('高级参数', 'Advanced options') }}</span>
          <div class="page-sub">{{ tab === 'options' ? t('按需开启，自动拼进上方命令', 'Toggle as needed; added to the command above automatically') : t('留空则不写入命令', 'Leave empty to omit from the command') }}</div>
        </div>
        <el-segmented v-model="tab" :options="tabOptions" />
      </div>

      <div v-show="tab === 'options'" class="opt-list">
        <div v-for="o in optionItems" :key="o.key" class="opt-row">
          <div class="opt-text">
            <div class="opt-title">{{ o.title }}</div>
            <div class="opt-desc">{{ o.desc }}</div>
          </div>
          <el-switch v-model="opts[o.key]" />
        </div>
      </div>

      <el-form v-show="tab === 'advanced'" label-position="top" class="adv-form">
        <el-form-item v-if="mode === 'up'" :label="t('预授权密钥 auth-key', 'Pre-auth key auth-key')">
          <el-input v-model="opts.authKey" :placeholder="t('从「密钥」页生成后填入', 'Generate one on the Keys page')" clearable />
        </el-form-item>
        <el-form-item :label="t('自定义名称 hostname', 'Custom hostname')">
          <el-input v-model="opts.hostname" placeholder="my-node" clearable />
        </el-form-item>
        <el-form-item :label="t('通告路由 advertise-routes', 'Advertise routes')">
          <el-input v-model="opts.advertiseRoutes" placeholder="192.168.1.0/24" clearable />
        </el-form-item>
        <el-form-item :label="t('通告标签 advertise-tags', 'Advertise tags')">
          <el-input v-model="opts.advertiseTags" placeholder="tag:server,tag:prod" clearable />
        </el-form-item>
        <el-form-item :label="t('指定出口 exit-node', 'Exit node')">
          <el-input v-model="opts.exitNode" placeholder="100.64.0.1" clearable />
        </el-form-item>
      </el-form>
    </div>
  </div>
</template>

<script setup>
import { ElMessage } from 'element-plus/es/components/message/index'
import { computed, reactive, ref, onMounted } from 'vue'
import { CopyDocument, InfoFilled } from '@element-plus/icons-vue'
import api, { ok } from '../api'
import { t } from '../i18n'

const serverUrl = ref('')
const mode = ref('up')
const modeOptions = [
  { label: 'up', value: 'up' },
  { label: 'set', value: 'set' },
]
const copied = ref(false)
let copiedTimer = null
const tab = ref('options')
// 选项在 computed 里生成，切换语言时随 t() 重新计算
const tabOptions = computed(() => [
  { label: t('连接选项', 'Connection options'), value: 'options' },
  { label: t('高级参数', 'Advanced options'), value: 'advanced' },
])

const opts = reactive({
  acceptDns: false,
  acceptRoutes: false,
  advertiseExitNode: false,
  exitNodeLanAccess: false,
  ssh: false,
  shieldsUp: false,
  statefulFiltering: false,
  snatDisable: false,
  authKey: '',
  hostname: '',
  advertiseRoutes: '',
  advertiseTags: '',
  exitNode: '',
})

const optionItems = computed(() => [
  { key: 'acceptDns', title: t('接收 DNS 设置', 'Accept DNS settings'), desc: t('使用 Headscale 下发的 DNS / MagicDNS', 'Use DNS / MagicDNS pushed by Headscale') },
  { key: 'acceptRoutes', title: t('接收子网路由', 'Accept subnet routes'), desc: t('访问其它节点通告的网段', 'Access subnets advertised by other nodes') },
  { key: 'advertiseExitNode', title: t('作为出口节点', 'Advertise as exit node'), desc: t('让该设备转发其它节点的全部流量', 'Route all traffic from other nodes through this device') },
  { key: 'exitNodeLanAccess', title: t('出口节点允许局域网', 'Exit node LAN access'), desc: t('经出口节点访问其所在局域网', "Access the exit node's local network") },
  { key: 'ssh', title: 'Tailscale SSH', desc: t('开启基于 ACL 的远程 SSH', 'Enable ACL-based remote SSH') },
  { key: 'shieldsUp', title: t('节点隔离', 'Shields up'), desc: t('拒绝其它节点主动连接本机', 'Reject incoming connections from other nodes') },
  { key: 'statefulFiltering', title: t('有状态过滤', 'Stateful filtering'), desc: t('只放行已建立连接的返回流量', 'Only allow return traffic for established connections') },
  { key: 'snatDisable', title: t('禁用源地址转换', 'Disable source NAT'), desc: t('子网路由不做 SNAT，保留原始来源 IP', 'Skip SNAT for subnet routes, preserving original source IPs') },
])

const command = computed(() => {
  const parts = mode.value === 'set'
    ? ['tailscale', 'set']
    : ['tailscale', 'up', `--login-server=${serverUrl.value || t('https://<你的域名>:8080', 'https://<your-domain>:8080')}`]
  if (!opts.acceptDns) parts.push('--accept-dns=false')
  if (opts.acceptRoutes) parts.push('--accept-routes')
  if (opts.advertiseExitNode) parts.push('--advertise-exit-node')
  if (opts.exitNodeLanAccess) parts.push('--exit-node-allow-lan-access')
  if (opts.ssh) parts.push('--ssh')
  if (opts.shieldsUp) parts.push('--shields-up')
  if (opts.statefulFiltering) parts.push('--stateful-filtering')
  if (opts.snatDisable) parts.push('--snat-subnet-routes=false')
  if (mode.value === 'up' && opts.authKey) parts.push(`--auth-key=${opts.authKey}`)
  if (opts.hostname) parts.push(`--hostname=${opts.hostname}`)
  if (opts.advertiseRoutes) parts.push(`--advertise-routes=${opts.advertiseRoutes}`)
  if (opts.advertiseTags) parts.push(`--advertise-tags=${opts.advertiseTags}`)
  if (opts.exitNode) parts.push(`--exit-node=${opts.exitNode}`)
  return parts.join(' ')
})

// navigator.clipboard 只在安全上下文（HTTPS / localhost）里可用，
// 用 http://ip:8080 直接访问时它是 undefined，所以补一个 textarea 回退。
async function copyText(text) {
  if (navigator.clipboard && window.isSecureContext) {
    await navigator.clipboard.writeText(text)

    return
  }

  const ta = document.createElement('textarea')
  ta.value = text
  ta.setAttribute('readonly', '')
  ta.style.position = 'fixed'
  ta.style.top = '-1000px'
  document.body.appendChild(ta)
  ta.select()

  const ok = document.execCommand('copy')
  document.body.removeChild(ta)

  if (!ok) throw new Error('copy failed')
}

async function copyCmd() {
  try {
    await copyText(command.value)
    ElMessage.success(t('已复制', 'Copied'))
    copied.value = true
    clearTimeout(copiedTimer)
    copiedTimer = setTimeout(() => { copied.value = false }, 1600)
  } catch (e) {
    ElMessage.warning(t('复制失败，请手动选择', 'Copy failed, please select manually'))
  }
}

onMounted(async () => {
  const res = await api.me()
  if (ok(res) && res.data?.server_url) serverUrl.value = res.data.server_url
})
</script>

<style scoped>
.cmd-card { margin-bottom: 16px; }
.cmd-actions { display: flex; align-items: center; gap: 10px; }

.cmd-box {
  cursor: pointer;
  border: 1px solid rgba(93, 135, 255, 0.3);
  border-radius: 14px;
  overflow: hidden;
  background:
    radial-gradient(900px 220px at 0% 0%, rgba(93, 135, 255, 0.2), transparent 60%),
    linear-gradient(160deg, #1b2436 0%, #151c2a 100%);
  box-shadow: 0 16px 40px rgba(20, 35, 80, 0.28), inset 0 0 0 1px rgba(255, 255, 255, 0.04);
  transition: border-color 0.18s, box-shadow 0.18s, transform 0.18s;
}
.cmd-box:hover {
  border-color: rgba(93, 135, 255, 0.55);
  box-shadow: 0 20px 48px rgba(20, 35, 80, 0.34), inset 0 0 0 1px rgba(255, 255, 255, 0.06);
  transform: translateY(-1px);
}
.cmd-bar {
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 10px 16px;
  border-bottom: 1px solid rgba(255, 255, 255, 0.06);
}
.cmd-bar > i { width: 10px; height: 10px; border-radius: 50%; background: #ff5f57; }
.cmd-bar > i:nth-child(2) { background: #febc2e; }
.cmd-bar > i:nth-child(3) { background: #28c840; }
.cmd-bar span { margin-left: 8px; color: #8b97ad; font-size: 12px; letter-spacing: 0.02em; }
.cmd-bar .cmd-copy {
  margin-left: auto;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: #9fb0d0;
  font-size: 12px;
}
.cmd-text {
  margin: 0;
  padding: 24px 26px;
  color: #e8efff;
  font-family: Menlo, Monaco, Consolas, "Liberation Mono", monospace;
  font-size: 14.5px;
  font-weight: 500;
  line-height: 1.8;
  white-space: pre-wrap;
  word-break: break-all;
  letter-spacing: 0.01em;
}
.cmd-hint {
  display: flex;
  align-items: center;
  gap: 7px;
  margin-top: 12px;
  color: var(--text-3);
  font-size: 12.5px;
}

.deploy-head { margin-bottom: 18px; }

.opt-list {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(320px, 1fr));
  gap: 12px;
}
.opt-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 13px 15px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--surface-2);
  transition: border-color 0.16s, background 0.16s;
}
.opt-row:hover { border-color: var(--el-color-primary-light-7); background: var(--el-color-primary-light-9); }
.opt-title { font-size: 13.5px; color: var(--text); font-weight: 500; }
.opt-desc { font-size: 12px; color: var(--text-3); margin-top: 2px; }

.adv-form {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
  column-gap: 20px;
}
.adv-form :deep(.el-form-item) { margin-bottom: 16px; }
.adv-form :deep(.el-form-item__label) { font-size: 13px; color: var(--text-2); padding-bottom: 5px; }

@media (max-width: 900px) {
  .opt-list, .adv-form { grid-template-columns: 1fr; }
  .cmd-actions { flex-wrap: wrap; justify-content: flex-end; }
  .cmd-hint { align-items: flex-start; }
}

@media (max-width: 600px) {
  .cmd-text { padding: 16px 14px; font-size: 12.5px; line-height: 1.7; }
  .cmd-bar { padding: 9px 12px; gap: 6px; }
  .cmd-bar > i { width: 8px; height: 8px; }
  .opt-row { padding: 12px 13px; gap: 12px; }
  .page-header :deep(.el-segmented) { width: 100%; }
}
</style>
