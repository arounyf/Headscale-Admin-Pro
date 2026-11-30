<template>
  <div>
    <div class="dash-hero">
      <div>
        <div class="hero-title">{{ t('运行概览', 'Overview') }}</div>
        <div class="hero-sub">{{ t('组网状态、服务器流量与账户信息一览', 'Mesh status, server traffic and account summary at a glance') }}</div>
      </div>
      <div class="hero-meta"><span class="pulse"></span>{{ t('数据自动刷新', 'Auto refresh') }}</div>
    </div>

    <div class="stat-grid" style="margin-bottom: 18px">
      <div class="stat-card" @click="$router.push('/users')">
        <div class="stat-icon stat-icon-users">
          <el-icon><User /></el-icon>
        </div>
        <div><h3>{{ t('用户数量', 'Users') }}</h3><div class="num">{{ shown.user_count }}</div><div class="sub">{{ t('全部账号', 'All accounts') }}</div></div>
      </div>
      <div class="stat-card" @click="$router.push('/nodes')">
        <div class="stat-icon stat-icon-nodes">
          <el-icon><Monitor /></el-icon>
        </div>
        <div><h3>{{ t('节点数量', 'Nodes') }}</h3><div class="num">{{ shown.node_count }}</div><div class="sub">{{ t('已注册设备', 'Registered devices') }}</div></div>
      </div>
      <div class="stat-card" @click="$router.push('/routes')">
        <div class="stat-icon stat-icon-routes">
          <el-icon><Share /></el-icon>
        </div>
        <div><h3>{{ t('路由数量', 'Routes') }}</h3><div class="num">{{ shown.route_count }}</div><div class="sub">{{ t('已批准路由', 'Approved routes') }}</div></div>
      </div>
      <div class="stat-card" @click="$router.push('/keys')">
        <div class="stat-icon stat-icon-keys">
          <el-icon><Key /></el-icon>
        </div>
        <div><h3>{{ t('密钥数量', 'Keys') }}</h3><div class="num">{{ shown.key_count }}</div><div class="sub">{{ t('预授权密钥', 'Pre-auth keys') }}</div></div>
      </div>
    </div>

    <div class="dash-row" style="grid-template-columns: 2fr 1fr">
      <div class="page-card">
        <div class="page-header">
          <div>
            <span class="page-title">{{ t('服务器流量', 'Server traffic') }}</span>
            <div class="page-sub">{{ live.iface ? t('网卡 {iface}', 'Interface {iface}', { iface: live.iface }) : t('按默认路由自动选择网卡', 'Interface follows the default route') }}</div>
          </div>
          <div class="live-tools">
            <el-radio-group v-model="liveRange" size="small" @change="onRangeChange">
              <el-radio-button value="3m">{{ t('3 分钟', '3 min') }}</el-radio-button>
              <el-radio-button value="1h">{{ t('60 分钟', '60 min') }}</el-radio-button>
              <el-radio-button value="24h">{{ t('24 小时', '24 hours') }}</el-radio-button>
              <el-radio-button value="7d">{{ t('7 天', '7 days') }}</el-radio-button>
            </el-radio-group>
            <span class="live-pill"><span class="pulse"></span>{{ liveRange === '3m' ? t('实时', 'Live') : t('采样', 'Sampled') }}</span>
          </div>
        </div>
        <div class="traffic-legend">
          <span><i class="dot" style="background: #5d87ff"></i>{{ liveRange === '3m' ? t('发送', 'Sent') : t('累计发送', 'Total sent') }} <b style="color: #5d87ff">{{ liveRange === '3m' ? fmtSpeed(live.sent_speed) : fmtBytes(live.total_sent) }}</b></span>
          <span><i class="dot" style="background: #38c0fc"></i>{{ liveRange === '3m' ? t('接收', 'Received') : t('累计接收', 'Total received') }} <b style="color: #38c0fc">{{ liveRange === '3m' ? fmtSpeed(live.recv_speed) : fmtBytes(live.total_recv) }}</b></span>
          <span class="legend-note">{{ liveRange === '3m' ? t('最近 3 分钟 · 每 2 秒刷新', 'Last 3 minutes · refreshed every 2s') : t('按每分钟采样 · 每分钟刷新', 'Sampled every minute · refreshed every minute') }}</span>
        </div>
        <div class="chart-wrap">
          <div ref="chartEl" style="height: 300px"></div>
          <div v-if="emptyTraffic" class="chart-empty">
            <el-empty :description="liveRange === '3m' ? t('等待流量采样…', 'Waiting for traffic samples…') : t('还没有足够的历史采样，等几分钟再看', 'Not enough history samples yet; check back in a few minutes')" :image-size="70" />
          </div>
        </div>
      </div>

      <div class="side-stack">
        <div class="page-card">
          <div class="page-header">
            <div>
              <span class="page-title">{{ t('服务状态', 'Service status') }}</span>
              <div class="page-sub">{{ t('控制面运行情况', 'Control plane health') }}</div>
            </div>
          </div>
          <div class="status-grid narrow">
            <div class="status-item">
              <span class="k">{{ t('运行状态', 'Status') }}</span>
              <span class="v"><el-tag type="success" size="small" effect="plain" round><span class="status-dot"></span>{{ t('运行中', 'Running') }}</el-tag></span>
            </div>
            <div class="status-item">
              <span class="k">{{ t('面板版本', 'Panel') }}</span>
              <span class="v"><el-tag size="small" effect="plain" type="primary" round>v{{ panelVersion }}</el-tag></span>
            </div>
            <div class="status-item">
              <span class="k">headscale</span>
              <span class="v"><el-tag size="small" effect="plain" round>{{ headscaleVersion || '-' }}</el-tag></span>
            </div>
            <div class="status-item">
              <span class="k">{{ t('运行环境', 'Runtime') }}</span>
              <span class="v"><el-tag size="small" effect="plain" round type="info">{{ runtimeEnv || '-' }}</el-tag></span>
            </div>
          </div>
        </div>

        <div class="page-card">
          <div class="page-header"><span class="page-title">{{ t('系统资源', 'System resources') }}</span></div>
          <div style="margin-bottom: 16px">
            <div class="res-row"><span>{{ t('CPU 使用率', 'CPU usage') }}</span><span>{{ sys.cpu_usage.toFixed(1) }}%</span></div>
            <el-progress :percentage="Math.min(100, sys.cpu_usage)" :show-text="false" :color="progressColor(sys.cpu_usage)" />
          </div>
          <div>
            <div class="res-row"><span>{{ t('内存占用率', 'Memory usage') }}</span><span>{{ sys.memory_usage_percent.toFixed(1) }}%</span></div>
            <el-progress :percentage="Math.min(100, sys.memory_usage_percent)" :show-text="false" :color="progressColor(sys.memory_usage_percent)" />
          </div>
        </div>
      </div>
    </div>

  </div>
</template>

<script setup>
import { onMounted, onBeforeUnmount, ref, watch, nextTick } from 'vue'
import * as echarts from 'echarts/core'
import { LineChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'

// 按需注册：控制台只用到折线图、坐标轴、提示和图例
echarts.use([LineChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer])
import api, { ok } from '../api'
import { t, isEn } from '../i18n'
import { theme } from '../theme'

const panelVersion = __PANEL_VERSION__

const stats = ref({ user_count: 0, node_count: 0, route_count: 0, key_count: 0, created_at: '', expire: '' })
const shown = ref({ user_count: 0, node_count: 0, route_count: 0, key_count: 0 })
const sys = ref({ cpu_usage: 0, memory_usage_percent: 0 })
const live = ref({ sent_speed: 0, recv_speed: 0, total_sent: 0, total_recv: 0, iface: '' })
const liveRange = ref('3m')
const emptyTraffic = ref(false)
const countdownText = ref('-')
const headscaleVersion = ref('')
const runtimeEnv = ref('')

const chartEl = ref(null)
let chart = null
let timer = null
let trafficTimer = null

function fmtBytes(n) {
  n = Number(n) || 0
  if (!n) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  while (n >= 1024 && i < units.length - 1) { n /= 1024; i++ }
  return (i === 0 ? n : n.toFixed(2)) + ' ' + units[i]
}

function fmtSpeed(n) {
  return fmtBytes(n) + '/s'
}

// 长区间里每个点只是一个采样桶，单独看某一点的速率没有意义：
// 24 小时显示「最近 1 小时」的滚动累计，7 天显示「当天」的累计。
function windowTip(params, data, range) {
  const p = params && params[0]
  if (!p) return ''

  const tsList = data.ts || []
  const ts = Number(tsList[p.dataIndex])
  if (!ts) return ''

  let from
  let to
  let sub

  if (range === '24h') {
    from = ts - 3600
    to = ts
    sub = t('最近 1 小时', 'Last hour')
  } else {
    const d = new Date(ts * 1000)
    from = new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime() / 1000
    to = from + 86400
    sub = t('当天累计', 'Day total')
  }

  const sentBytes = data.sent_bytes || []
  const recvBytes = data.recv_bytes || []
  let sent = 0
  let recv = 0

  for (let i = 0; i < tsList.length; i++) {
    const v = Number(tsList[i])
    const inRange = range === '24h' ? v > from && v <= to : v >= from && v < to
    if (!inRange) continue
    sent += Number(sentBytes[i]) || 0
    recv += Number(recvBytes[i]) || 0
  }

  const m0 = (params[0] && params[0].marker) || ''
  const m1 = (params[1] && params[1].marker) || ''

  return `${p.axisValue} · ${sub}<br/>`
    + `${m0}${t('发送', 'Sent')} <b>${fmtBytes(sent)}</b><br/>`
    + `${m1}${t('接收', 'Received')} <b>${fmtBytes(recv)}</b>`
}

function progressColor(v) {
  return v > 80 ? '#f56c6c' : v > 50 ? '#f9a23f' : '#5d87ff'
}

const countKeys = ['user_count', 'node_count', 'route_count', 'key_count']

// 数字滚动：从当前显示值过渡到新值
function animateNumbers() {
  if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
    countKeys.forEach((k) => { shown.value[k] = Number(stats.value[k]) || 0 })
    return
  }

  const from = { ...shown.value }
  const to = {}
  countKeys.forEach((k) => { to[k] = Number(stats.value[k]) || 0 })

  const start = performance.now()
  const duration = 650

  const tick = (now) => {
    const p = Math.min(1, (now - start) / duration)
    const e = 1 - Math.pow(1 - p, 3)
    countKeys.forEach((k) => { shown.value[k] = Math.round(from[k] + (to[k] - from[k]) * e) })
    if (p < 1) requestAnimationFrame(tick)
  }
  requestAnimationFrame(tick)
}

async function loadStats() {
  const res = await api.initData()
  if (ok(res)) { stats.value = res.data; animateNumbers() }
  updateCountdown()
}

async function loadSys() {
  try {
    const res = await api.sysInfo()
    sys.value = { cpu_usage: Number(res.cpu_usage) || 0, memory_usage_percent: Number(res.memory_usage_percent) || 0 }
    if (res.headscale_version) headscaleVersion.value = res.headscale_version
    if (res.runtime_env) runtimeEnv.value = res.runtime_env
  } catch (e) { /* ignore */ }
}

async function loadLive() {
  try {
    const res = liveRange.value === '3m'
      ? await api.netLive()
      : await api.netTraffic(liveRange.value)
    const data = res && res.data
    const hasData = ok(res) && data && data.labels && data.labels.length

    emptyTraffic.value = !hasData
    if (hasData) {
      live.value = {
        sent_speed: Number(data.sent_speed) || 0,
        recv_speed: Number(data.recv_speed) || 0,
        total_sent: Number(data.total_sent) || 0,
        total_recv: Number(data.total_recv) || 0,
        iface: data.iface || '',
      }
    }

    await nextTick()

    if (!chart && chartEl.value) chart = echarts.init(chartEl.value)
    if (!chart) return

    if (!hasData) {
      chart.clear()
      return
    }

    const axisColor = theme.dark ? '#79859a' : '#909399'
    const lineColor = theme.dark ? '#2b3646' : '#e4e7ed'
    const splitColor = theme.dark ? '#232c3a' : '#f0f2f5'
    const longRange = liveRange.value === '24h' || liveRange.value === '7d'

    chart.setOption({
      color: ['#5d87ff', '#38c0fc'],
      // 实时图不做入场和更新动画：数据是「已经发生的最近 3 分钟」，
      // 每次进页面都应该直接是完整曲线，而不是从左往右重新画一遍。
      animation: false,
      tooltip: longRange
        ? { trigger: 'axis', formatter: (ps) => windowTip(ps, data, liveRange.value) }
        : { trigger: 'axis', valueFormatter: (v) => fmtSpeed(v) },
      grid: { left: 62, right: 66, top: 34, bottom: 30 },
      xAxis: {
        type: 'category',
        boundaryGap: false,
        data: data.labels,
        axisLine: { lineStyle: { color: lineColor } },
        axisTick: { show: false },
        axisLabel: { color: axisColor, hideOverlap: true },
      },
      // 发送和接收经常差两三个数量级，共用一根轴时发小的一边会贴底看不见，
      // 所以各用一根轴（左边接收、右边发送），两条曲线都能看清。
      yAxis: [
        {
          type: 'value',
          name: t('接收 B/s', 'Received B/s'),
          position: 'left',
          nameTextStyle: { color: axisColor, padding: [0, 0, 4, 0] },
          axisLabel: { formatter: (v) => fmtBytes(v), color: axisColor },
          splitLine: { lineStyle: { color: splitColor } },
        },
        {
          type: 'value',
          name: t('发送 B/s', 'Sent B/s'),
          position: 'right',
          nameTextStyle: { color: axisColor, padding: [0, 0, 4, 0] },
          axisLabel: { formatter: (v) => fmtBytes(v), color: axisColor },
          splitLine: { show: false },
        },
      ],
      series: [
        { name: t('发送', 'Sent'), type: 'line', yAxisIndex: 1, smooth: 0.3, showSymbol: false, areaStyle: { opacity: 0.14 }, data: data.sent },
        { name: t('接收', 'Received'), type: 'line', yAxisIndex: 0, smooth: 0.3, showSymbol: false, areaStyle: { opacity: 0.14 }, data: data.recv },
      ],
    }, { replaceMerge: ['series', 'yAxis'] })
  } catch (e) {
    // 重启过程中接口会短暂失败，保留上一次的图，等下一拍恢复
  }
}

watch(() => theme.dark, () => loadLive())
watch(() => isEn.value, () => loadLive())

function updateCountdown() {
  const iso = stats.value.expire_iso
  if (!iso) { countdownText.value = '未设置'; return }
  const ms = new Date(iso).getTime() - Date.now()
  if (ms <= 0) { countdownText.value = '已到期'; return }
  const d = Math.floor(ms / 86400000)
  const h = Math.floor((ms % 86400000) / 3600000)
  const m = Math.floor((ms % 3600000) / 60000)
  const s = Math.floor((ms % 60000) / 1000)
  countdownText.value = `${d} 天 ${h} 时 ${m} 分 ${s} 秒`
}

function resize() {
  chart && chart.resize()
}

// 3 分钟区间用 2 秒实时采样；更长的区间读每分钟历史，没必要 2 秒拉一次。
function scheduleTraffic() {
  clearTimeout(trafficTimer)
  trafficTimer = setTimeout(async () => {
    if (document.visibilityState === 'visible') await loadLive()
    scheduleTraffic()
  }, liveRange.value === '3m' ? 2000 : 60000)
}

async function onRangeChange() {
  await loadLive()
  scheduleTraffic()
}

onMounted(async () => {
  await Promise.all([loadStats(), loadSys(), loadLive()])
  timer = setInterval(() => { loadSys(); updateCountdown() }, 3000)
  scheduleTraffic()
  window.addEventListener('resize', resize)
})

onBeforeUnmount(() => {
  clearInterval(timer)
  clearTimeout(trafficTimer)
  window.removeEventListener('resize', resize)
  chart && chart.dispose()
})
</script>

<style scoped>
.dash-hero {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 20px 24px;
  margin-bottom: 18px;
  border-radius: var(--radius);
  border: 1px solid var(--border);
  background:
    radial-gradient(420px 160px at 8% 0%, rgba(93, 135, 255, 0.10), transparent 70%),
    radial-gradient(380px 160px at 96% 100%, rgba(180, 141, 243, 0.10), transparent 70%),
    var(--surface);
  box-shadow: var(--shadow-sm);
}
.hero-title {
  font-size: 20px;
  font-weight: 650;
  letter-spacing: -0.02em;
  color: var(--text);
}
.hero-sub { margin-top: 4px; font-size: 12.5px; color: var(--text-3); }
.hero-meta {
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 6px 11px;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: var(--surface);
  color: var(--text-2);
  font-size: 12px;
  white-space: nowrap;
}
.pulse {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #10b981;
  animation: pulse 2s ease-out infinite;
}
@keyframes pulse {
  0% { box-shadow: 0 0 0 0 rgba(16, 185, 129, 0.45); }
  70% { box-shadow: 0 0 0 7px rgba(16, 185, 129, 0); }
  100% { box-shadow: 0 0 0 0 rgba(16, 185, 129, 0); }
}

.dot { display: inline-block; width: 8px; height: 8px; border-radius: 50%; margin-right: 6px; }
.status-dot {
  display: inline-block; width: 6px; height: 6px; border-radius: 50%;
  background: #10b981; box-shadow: 0 0 0 3px rgba(16,185,129,.18);
  margin-right: 5px; vertical-align: 1px;
}

.side-stack { display: flex; flex-direction: column; gap: 16px; height: 100%; }
.side-stack > .page-card:last-child { margin-top: auto; }

.dash-row {
  display: grid;
  gap: 16px;
  margin-bottom: 16px;
}

.status-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px 28px; }
.status-grid.narrow { grid-template-columns: 1fr; gap: 15px; }
.status-item { display: flex; align-items: center; gap: 14px; font-size: 13.5px; }
.status-item .k { width: 82px; color: var(--text-3); flex-shrink: 0; }
.status-item .v { color: var(--text); display: flex; align-items: center; gap: 8px; min-width: 0; }
.status-item .muted { color: var(--text-3); font-size: 12.5px; }
.status-item .mono { font-family: Menlo, Monaco, Consolas, monospace; font-size: 12.5px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

.quick-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
.quick-item {
  display: flex; align-items: center; gap: 12px;
  padding: 15px 16px; border-radius: 12px; cursor: pointer;
  border: 1px solid var(--border);
  background: #fbfcff;
  transition: background .16s, border-color .16s, transform .16s;
}
.quick-item:hover {
  background: #f4f8ff;
  border-color: var(--el-color-primary-light-7);
  transform: translateY(-1px);
}
.quick-ico {
  width: 38px; height: 38px; border-radius: 11px;
  display: flex; align-items: center; justify-content: center; font-size: 18px;
  flex-shrink: 0;
}
.q-title { font-size: 13.5px; color: var(--text); font-weight: 500; }
.q-sub { font-size: 12px; color: var(--text-3); margin-top: 2px; }

.live-tools { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; justify-content: flex-end; }
.live-pill {
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 5px 12px;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: var(--surface);
  color: var(--text-2);
  font-size: 12px;
  white-space: nowrap;
}

.traffic-legend { display: flex; align-items: center; gap: 28px; margin-bottom: 6px; font-size: 13.5px; color: var(--text-2); }
.legend-note { margin-left: auto; color: var(--text-3); font-size: 12px; }
.chart-wrap { position: relative; }
.chart-empty {
  position: absolute; inset: 0;
  display: flex; align-items: center; justify-content: center;
  background: var(--surface);
}


.res-row { display: flex; justify-content: space-between; margin-bottom: 7px; color: var(--text-2); font-size: 13px; }

@media (max-width: 1100px) {
  .dash-row { grid-template-columns: 1fr !important; }
  .quick-grid { grid-template-columns: 1fr; }
}

@media (max-width: 900px) {
  .dash-hero { padding: 16px 16px; margin-bottom: 14px; }
  .hero-title { font-size: 17px; }
  .hero-sub { font-size: 12px; }
  .hero-meta { display: none; }
  .stat-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .traffic-legend { flex-wrap: wrap; gap: 6px 18px; font-size: 12.5px; }
  .legend-note { margin-left: 0; flex-basis: 100%; }
  .status-item .k { width: 76px; }
}

@media (max-width: 600px) {
  .chart-wrap > div:first-child { height: 220px !important; }
  .stat-card { padding: 12px 13px; gap: 10px; }
  .stat-icon { width: 34px; height: 34px; font-size: 17px; border-radius: 10px; }
  .stat-card h3 { font-size: 12px; }
  .stat-card .num { font-size: 20px; }
  .stat-card .sub { font-size: 11px; }
  .status-grid { gap: 12px; }
  /* 汇总表格保持桌面列宽，卡片内横向滑动 */
}
</style>
