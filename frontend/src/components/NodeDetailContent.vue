<template>
  <div class="node-detail">
    <div v-if="loading" v-loading="loading" style="min-height: 160px" />

    <template v-else-if="node">
      <div class="name-card">
        <div class="ico">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
            <rect x="3" y="4" width="18" height="12" rx="2"></rect>
            <path d="M8 20h8M12 16v4"></path>
          </svg>
        </div>
        <div class="device-main">
          <div class="device-name">{{ node.name || node.hostname || '-' }}</div>
          <div class="device-status" :class="{ on: node.online }">
            <span class="dot"></span>{{ node.online ? t('已连接', 'Connected') : t('离线', 'Offline') }}
          </div>
        </div>
      </div>

      <div class="detail-menu" role="tablist">
        <button
          v-for="item in detailTabs"
          :key="item.name"
          type="button"
          class="detail-menu-item"
          :class="{ active: tab === item.name }"
          role="tab"
          :aria-selected="tab === item.name"
          @click="tab = item.name"
        >
          <el-icon><component :is="item.icon" /></el-icon>
          <span>{{ item.label }}</span>
        </button>
      </div>

      <transition name="pane" mode="out-in">
        <div :key="tab" class="detail-pane">
          <div v-if="tab === 'general'" class="rows">
            <div class="row"><span class="k">{{ t('所属用户', 'Managed by') }}</span><span class="v">{{ node.userName || '-' }}</span></div>
            <div class="row"><span class="k">{{ t('注册时间', 'Registered') }}</span><span class="v">{{ node.createdAt || '-' }}</span></div>
            <div class="row">
              <span class="k">{{ t('机器名', 'Machine name') }}</span>
              <span class="v">{{ node.hostname || '-' }}<button v-if="node.hostname" class="copy" @click="copy(node.hostname)">{{ t('复制', 'Copy') }}</button></span>
            </div>
            <div class="row"><span class="k">{{ t('操作系统', 'OS') }}</span><span class="v">{{ osText }}</span></div>
            <div class="row"><span class="k">{{ t('系统版本', 'OS version') }}</span><span class="v">{{ osVersionText }}</span></div>
            <div class="row">
              <span class="k">{{ t('节点 ID', 'ID') }}</span>
              <span class="v">{{ node.id }}<button class="copy" @click="copy(String(node.id))">{{ t('复制', 'Copy') }}</button></span>
            </div>
            <div class="row"><span class="k">{{ t('Tailscale 版本', 'Tailscale version') }}</span><span class="v">{{ node.Client || '-' }}</span></div>
            <div class="row">
              <span class="k">{{ t('到期时间', 'Key expiry') }}</span>
              <span class="v">
                {{ node.expiry || t('永不过期', 'No expiry') }}
                <button v-if="isManager()" class="copy" @click="openExpireDlg">{{ t('修改', 'Edit') }}</button>
              </span>
            </div>
          </div>

          <div v-else-if="tab === 'address'" class="rows">
            <div class="row">
              <span class="k">Tailscale IPv4</span>
              <span class="v">{{ node.ipv4 || '-' }}<button v-if="node.ipv4" class="copy" @click="copy(node.ipv4)">{{ t('复制', 'Copy') }}</button></span>
            </div>
            <div class="row">
              <span class="k">Tailscale IPv6</span>
              <span class="v">{{ node.ipv6 || '-' }}<button v-if="node.ipv6" class="copy" @click="copy(node.ipv6)">{{ t('复制', 'Copy') }}</button></span>
            </div>
            <div class="row">
              <span class="k">{{ t('短域名', 'Short domain') }}</span>
              <span class="v">{{ node.shortDomain || '-' }}<button v-if="node.shortDomain" class="copy" @click="copy(node.shortDomain)">{{ t('复制', 'Copy') }}</button></span>
            </div>
            <div class="row">
              <span class="k">{{ t('完整域名', 'Full domain') }}</span>
              <span class="v">{{ node.fqdn || '-' }}<button v-if="node.fqdn" class="copy" @click="copy(node.fqdn)">{{ t('复制', 'Copy') }}</button></span>
            </div>
          </div>

          <div v-else-if="tab === 'routes'" class="rows">
            <div v-if="node.tags && node.tags.length" class="row">
              <span class="k">{{ t('标签', 'Tags') }}</span>
              <span class="v"><el-tag v-for="tag in node.tags" :key="tag" size="small" style="margin-right: 6px">{{ tag }}</el-tag></span>
            </div>
            <div v-if="node.Routes" class="row"><span class="k">{{ t('已批准路由', 'Approved routes') }}</span><span class="v">{{ node.Routes }}</span></div>
          </div>

          <div v-else-if="tab === 'connectivity'" class="rows">
            <div v-if="node.endpoints && node.endpoints.length" class="row">
              <span class="k">Endpoints</span>
              <span class="v">
                <span v-for="ep in node.endpoints" :key="ep" class="ep">{{ ep }}</span>
                <button class="copy" @click="copy(node.endpoints.join('\n'))">{{ t('复制', 'Copy') }}</button>
              </span>
            </div>
            <div v-if="hasNetInfo" class="row"><span class="k">{{ t('首选 DERP', 'Preferred DERP') }}</span><span class="v">{{ netInfo.preferredDerp ? netInfo.preferredDerp : '-' }}</span></div>
            <div v-if="hasNetInfo && netInfo.linkType" class="row"><span class="k">{{ t('链路类型', 'Link type') }}</span><span class="v">{{ netInfo.linkType }}</span></div>
            <div v-if="hasNetInfo" class="row"><span class="k">{{ t('NAT 映射随目标变化', 'NAT mapping varies') }}</span><span class="v">{{ tri(netInfo.mappingVariesByDestIP) }}</span></div>
            <div v-if="hasNetInfo" class="row"><span class="k">{{ t('IPv6 可用', 'IPv6 works') }}</span><span class="v">{{ tri(netInfo.workingIPv6) }}</span></div>
            <div v-if="hasNetInfo" class="row"><span class="k">{{ t('UDP 可用', 'UDP works') }}</span><span class="v">{{ tri(netInfo.workingUDP) }}</span></div>
            <div v-if="hasNetInfo" class="row"><span class="k">{{ t('端口映射', 'Port mapping') }}</span><span class="v">{{ netInfo.havePortMap ? t('已建立', 'Active') : t('无', 'None') }}</span></div>
            <div v-if="hasNetInfo" class="row"><span class="k">UPnP / NAT-PMP / PCP</span><span class="v">{{ [tri(netInfo.upnp), tri(netInfo.pmp), tri(netInfo.pcp)].join(' / ') }}</span></div>
            <div v-if="hasNetInfo && netInfo.firewallMode" class="row"><span class="k">{{ t('防火墙模式', 'Firewall mode') }}</span><span class="v">{{ netInfo.firewallMode }}</span></div>
          </div>
        </div>
      </transition>
    </template>

    <el-empty v-else :description="t('节点不存在或无权查看', 'Node not found or no access')" :image-size="60" />

    <el-dialog v-model="expireDlg" :title="t('修改节点到期时间', 'Edit key expiry')" width="420px" append-to-body>
      <el-radio-group v-model="expireMode" class="expire-modes">
        <el-radio value="date">{{ t('指定时间', 'Set a date') }}</el-radio>
        <el-radio value="never">{{ t('永不过期', 'Never expire') }}</el-radio>
        <el-radio value="now">{{ t('立即过期', 'Expire now') }}</el-radio>
      </el-radio-group>
      <el-date-picker
        v-if="expireMode === 'date'"
        v-model="expireAt"
        type="datetime"
        :placeholder="t('选择到期时间', 'Pick an expiry time')"
        format="YYYY-MM-DD HH:mm:ss"
        value-format="YYYY-MM-DD HH:mm:ss"
        style="width: 100%; margin-top: 12px"
      />
      <div v-else-if="expireMode === 'now'" class="expire-tip">{{ t('节点会立即失去连接，需要重新认证后才能回来。', 'The node is disconnected immediately and must re-authenticate to come back.') }}</div>
      <div v-else class="expire-tip">{{ t('节点 Key 不再过期。', 'The node key will never expire.') }}</div>
      <template #footer>
        <el-button @click="expireDlg = false">{{ t('取消', 'Cancel') }}</el-button>
        <el-button type="primary" :loading="expireSaving" :disabled="expireMode === 'date' && !expireAt" @click="saveExpire">{{ t('保存', 'Save') }}</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ElMessage } from 'element-plus/es/components/message/index'
import { computed, ref, watch } from 'vue'
import { Connection, Link, Monitor, PriceTag } from '@element-plus/icons-vue'
import api, { ok } from '../api'
import { t, apiMsg } from '../i18n'
import { isManager } from '../store'

const props = defineProps({
  nodeId: { type: [String, Number], required: true },
})

const node = ref(null)
const loading = ref(true)
const tab = ref('general')

const osText = computed(() => {
  const n = node.value
  if (!n) return '-'
  if (n.Distro) return [n.Distro, n.DistroVersion].filter(Boolean).join(' ')
  return n.OS || '-'
})

// 系统版本：内核版本 + 客户端 Go 版本
const osVersionText = computed(() => {
  const n = node.value
  if (!n) return '-'
  const parts = []
  if (n.OSVersion) parts.push(n.OSVersion)
  if (n.GoVersion) parts.push(n.GoVersion.replace(/^go/i, 'Go '))
  return parts.join(' · ') || '-'
})

const netInfo = computed(() => node.value?.netInfo || {})
const hasNetInfo = computed(() => Object.keys(netInfo.value).length > 0)
const hasConnectivity = computed(() => hasNetInfo.value || (node.value?.endpoints?.length > 0))
const hasRoutes = computed(() => !!(node.value?.tags?.length || node.value?.Routes))

const detailTabs = computed(() => {
  const items = [
    { name: 'general', label: t('常规', 'General'), icon: Monitor },
    { name: 'address', label: t('地址', 'Addresses'), icon: Link },
  ]
  if (hasRoutes.value) items.push({ name: 'routes', label: t('标签与路由', 'Tags & routes'), icon: PriceTag })
  if (hasConnectivity.value) items.push({ name: 'connectivity', label: t('连通性', 'Connectivity'), icon: Connection })
  return items
})

function tri(value) {
  if (value === 'true') return t('是', 'Yes')
  if (value === 'false') return t('否', 'No')
  return t('未上报', 'Not reported')
}

const expireDlg = ref(false)
const expireSaving = ref(false)
const expireMode = ref('date')
const expireAt = ref('')

function openExpireDlg() {
  expireMode.value = node.value?.expiry ? 'date' : 'never'
  expireAt.value = node.value?.expiry || ''
  expireDlg.value = true
}

async function saveExpire() {
  if (expireMode.value === 'date' && !expireAt.value) return
  expireSaving.value = true
  try {
    const res = await api.expireNode({
      node_id: props.nodeId,
      expiry: expireMode.value === 'date' ? expireAt.value : '',
      disable_expiry: expireMode.value === 'never' ? '1' : '0',
    })
    if (ok(res)) {
      ElMessage.success(t('已更新', 'Updated'))
      expireDlg.value = false
      await load()
    } else {
      ElMessage.error(apiMsg(res.msg, '修改失败', 'Failed to update'))
    }
  } finally {
    expireSaving.value = false
  }
}

async function load() {
  loading.value = true
  try {
    const res = await api.nodeInfo({ NodeId: props.nodeId })
    node.value = ok(res) && res.data && res.data.length ? res.data[0] : null
  } catch (e) {
    node.value = null
  } finally {
    loading.value = false
  }
}

async function copy(text) {
  if (!text) return
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text)
    } else {
      const ta = document.createElement('textarea')
      ta.value = text
      ta.setAttribute('readonly', '')
      ta.style.position = 'fixed'
      ta.style.top = '-1000px'
      document.body.appendChild(ta)
      ta.select()
      const okCopy = document.execCommand('copy')
      document.body.removeChild(ta)
      if (!okCopy) throw new Error('copy failed')
    }
    ElMessage.success(t('已复制', 'Copied'))
  } catch (e) {
    ElMessage.warning(t('复制失败，请手动选择', 'Copy failed, please select manually'))
  }
}

watch(() => props.nodeId, () => {
  tab.value = 'general'
  load()
}, { immediate: true })
</script>

<style scoped>
.name-card { display: flex; align-items: center; gap: 12px; padding: 4px 0 16px; border-bottom: 1px solid var(--border); }
.ico { width: 40px; height: 40px; border-radius: 50%; background: var(--surface-2); display: grid; place-items: center; color: var(--text); flex: none; }
.device-main { min-width: 0; }
.device-name { font-size: 16px; font-weight: 650; word-break: break-all; }
.device-status { display: flex; align-items: center; gap: 6px; color: var(--text-3); font-size: 12.5px; margin-top: 3px; }
.device-status .dot { width: 7px; height: 7px; border-radius: 50%; background: #9ca3af; }
.device-status.on .dot { background: #22c55e; }
.detail-menu {
  display: flex;
  gap: 3px;
  padding: 4px;
  margin: 12px 0 16px;
  border: 1px solid var(--border);
  border-radius: 11px;
  background: var(--surface-2);
  overflow-x: auto;
  scrollbar-width: none;
}
.detail-menu::-webkit-scrollbar { display: none; }
.detail-menu-item {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 13px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--text-3);
  font-size: 12.5px;
  font-weight: 500;
  white-space: nowrap;
  cursor: pointer;
  transition: color 0.16s ease, background 0.16s ease, box-shadow 0.16s ease;
}
.detail-menu-item .el-icon { font-size: 14px; }
.detail-menu-item:hover { color: var(--text); background: color-mix(in srgb, var(--surface) 65%, transparent); }
.detail-menu-item.active {
  color: var(--primary);
  background: var(--surface);
  box-shadow: 0 1px 3px rgba(0, 21, 41, 0.08), 0 4px 12px rgba(0, 21, 41, 0.05);
}
html.dark .detail-menu-item.active { box-shadow: 0 1px 3px rgba(0, 0, 0, 0.35); }
.detail-pane { min-height: 240px; }
.pane-enter-active, .pane-leave-active { transition: opacity 0.16s ease, transform 0.16s ease; }
.pane-enter-from { opacity: 0; transform: translateY(5px); }
.pane-leave-to { opacity: 0; transform: translateY(-5px); }
.rows { display: flex; flex-direction: column; gap: 11px; }
.row { display: flex; gap: 16px; align-items: flex-start; font-size: 13.5px; line-height: 1.6; }
.row .k { width: 130px; flex: none; color: var(--text-3); }
.row .v { color: var(--text); word-break: break-all; }
.copy { border: 0; background: none; color: var(--primary); cursor: pointer; font-size: 12.5px; padding: 0 0 0 6px; }
.copy:hover { text-decoration: underline; }
.ep { display: inline-block; margin-right: 10px; font-family: Menlo, Monaco, Consolas, "Liberation Mono", monospace; font-size: 12.5px; }
.expire-modes { display: flex; flex-wrap: wrap; gap: 4px 16px; }
.expire-tip { margin-top: 12px; color: var(--text-3); font-size: 12.5px; line-height: 1.5; }
@media (max-width: 600px) {
  .detail-menu { margin: 10px 0 14px; }
  .detail-menu-item { height: 28px; padding: 0 10px; font-size: 12px; }
  .detail-pane { min-height: 0; }
  .row { flex-direction: column; gap: 2px; }
  .row .k { width: auto; }
}
</style>
