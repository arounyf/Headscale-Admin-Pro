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

      <div class="section">
        <div class="section-title">{{ t('常规', 'General') }}</div>
        <div class="rows">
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
          <div class="row"><span class="k">{{ t('到期时间', 'Key expiry') }}</span><span class="v">{{ node.expiry || t('永不过期', 'No expiry') }}</span></div>
        </div>
      </div>

      <div class="section">
        <div class="section-title">{{ t('地址', 'Addresses') }}</div>
        <div class="rows">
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
      </div>

      <div v-if="(node.tags && node.tags.length) || node.Routes" class="section">
        <div class="section-title">{{ t('标签与路由', 'Tags & routes') }}</div>
        <div class="rows">
          <div v-if="node.tags && node.tags.length" class="row">
            <span class="k">{{ t('标签', 'Tags') }}</span>
            <span class="v"><el-tag v-for="tag in node.tags" :key="tag" size="small" style="margin-right: 6px">{{ tag }}</el-tag></span>
          </div>
          <div v-if="node.Routes" class="row"><span class="k">{{ t('已批准路由', 'Approved routes') }}</span><span class="v">{{ node.Routes }}</span></div>
        </div>
      </div>
    </template>

    <el-empty v-else :description="t('节点不存在或无权查看', 'Node not found or no access')" :image-size="60" />
  </div>
</template>

<script setup>
import { ElMessage } from 'element-plus/es/components/message/index'
import { computed, ref, watch } from 'vue'
import api, { ok } from '../api'
import { t } from '../i18n'

const props = defineProps({
  nodeId: { type: [String, Number], required: true },
})

const node = ref(null)
const loading = ref(true)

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

watch(() => props.nodeId, load, { immediate: true })
</script>

<style scoped>
.name-card { display: flex; align-items: center; gap: 12px; padding: 4px 0 16px; border-bottom: 1px solid var(--border); }
.ico { width: 40px; height: 40px; border-radius: 50%; background: var(--surface-2); display: grid; place-items: center; color: var(--text); flex: none; }
.device-main { min-width: 0; }
.device-name { font-size: 16px; font-weight: 650; word-break: break-all; }
.device-status { display: flex; align-items: center; gap: 6px; color: var(--text-3); font-size: 12.5px; margin-top: 3px; }
.device-status .dot { width: 7px; height: 7px; border-radius: 50%; background: #9ca3af; }
.device-status.on .dot { background: #22c55e; }
.section { margin-top: 16px; }
.section-title { font-size: 11px; letter-spacing: 0.08em; text-transform: uppercase; color: var(--text-3); margin-bottom: 12px; }
.rows { display: flex; flex-direction: column; gap: 11px; }
.row { display: flex; gap: 16px; align-items: flex-start; font-size: 13.5px; line-height: 1.6; }
.row .k { width: 130px; flex: none; color: var(--text-3); }
.row .v { color: var(--text); word-break: break-all; }
.copy { border: 0; background: none; color: var(--primary); cursor: pointer; font-size: 12.5px; padding: 0 0 0 6px; }
.copy:hover { text-decoration: underline; }
@media (max-width: 600px) {
  .row { flex-direction: column; gap: 2px; }
  .row .k { width: auto; }
}
</style>
