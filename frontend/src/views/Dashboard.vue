<template>
  <div>
    <div class="dash-hero">
      <div>
        <div class="hero-title">{{ t('运行概览', 'Overview') }}</div>
        <div class="hero-sub">{{ t('组网状态、DERP 流量与账户信息一览', 'Mesh status, DERP traffic and account summary at a glance') }}</div>
      </div>
      <div class="hero-meta"><span class="pulse"></span>{{ t('数据自动刷新', 'Auto refresh') }}</div>
    </div>

    <div class="stat-grid" style="margin-bottom: 18px">
      <div class="stat-card" @click="$router.push('/users')">
        <div class="stat-icon" style="background: linear-gradient(135deg,#34d399,#059669)">
          <el-icon><User /></el-icon>
        </div>
        <div><h3>{{ t('用户数量', 'Users') }}</h3><div class="num">{{ shown.user_count }}</div><div class="sub">{{ t('全部账号', 'All accounts') }}</div></div>
      </div>
      <div class="stat-card" @click="$router.push('/nodes')">
        <div class="stat-icon" style="background: linear-gradient(135deg,#60a5fa,#2563eb)">
          <el-icon><Monitor /></el-icon>
        </div>
        <div><h3>{{ t('节点数量', 'Nodes') }}</h3><div class="num">{{ shown.node_count }}</div><div class="sub">{{ t('已注册设备', 'Registered devices') }}</div></div>
      </div>
      <div class="stat-card" @click="$router.push('/routes')">
        <div class="stat-icon" style="background: linear-gradient(135deg,#fbbf24,#d97706)">
          <el-icon><Share /></el-icon>
        </div>
        <div><h3>{{ t('路由数量', 'Routes') }}</h3><div class="num">{{ shown.route_count }}</div><div class="sub">{{ t('已批准路由', 'Approved routes') }}</div></div>
      </div>
      <div class="stat-card" @click="$router.push('/keys')">
        <div class="stat-icon" style="background: linear-gradient(135deg,#a78bfa,#7c3aed)">
          <el-icon><Key /></el-icon>
        </div>
        <div><h3>{{ t('密钥数量', 'Keys') }}</h3><div class="num">{{ shown.key_count }}</div><div class="sub">{{ t('预授权密钥', 'Pre-auth keys') }}</div></div>
      </div>
    </div>

    <div class="dash-row" style="grid-template-columns: 2fr 1fr">
      <div class="page-card">
        <div class="page-header">
          <div>
            <span class="page-title">{{ t('实时流量', 'Live traffic') }}</span>
          </div>
          <span class="live-pill"><span class="pulse"></span>{{ t('实时', 'Live') }}</span>
        </div>
        <div class="traffic-legend">
          <span><i class="dot" style="background: #5d87ff"></i>{{ t('发送', 'Sent') }} <b style="color: #5d87ff">{{ fmtSpeed(live.sent_speed) }}</b></span>
          <span><i class="dot" style="background: #38c0fc"></i>{{ t('接收', 'Received') }} <b style="color: #38c0fc">{{ fmtSpeed(live.recv_speed) }}</b></span>
          <span class="legend-note">{{ t('最近 3 分钟 · 每 2 秒刷新', 'Last 3 minutes · refreshed every 2s') }}</span>
        </div>
        <div class="chart-wrap">
          <div ref="chartEl" style="height: 300px"></div>
          <div v-if="emptyTraffic" class="chart-empty">
            <el-empty :description="t('等待流量采样…', 'Waiting for traffic samples…')" :image-size="70" />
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

    <div class="page-card usage-card" style="margin-top: 16px">
      <div class="page-header">
        <div>
          <span class="page-title">{{ t('用户情况汇总', 'User summary') }}</span>
          <div class="page-sub">{{ t('按用户汇总节点、路由与 DERP 累计收发', 'Per-user nodes, routes and cumulative DERP traffic') }}</div>
        </div>
      </div>
      <el-table :data="pagedUsage" size="small" table-layout="fixed" style="width: 760px; max-width: 100%">
        <el-table-column v-if="isManager()" prop="name" :label="t('用户名', 'User')" width="160" show-overflow-tooltip />
        <el-table-column prop="online" :label="t('在线节点', 'Online')" width="100" sortable />
        <el-table-column prop="nodes" :label="t('节点数', 'Nodes')" width="100" sortable />
        <el-table-column prop="routes" :label="t('路由数', 'Routes')" width="100" sortable />
        <el-table-column :label="t('发送', 'Sent')" width="150" sortable :sort-by="(r) => Number(r.derp_sent)">
          <template #default="{ row }">{{ fmtBytes(row.derp_sent) }}</template>
        </el-table-column>
        <el-table-column :label="t('接收', 'Received')" width="150" sortable :sort-by="(r) => Number(r.derp_recv)">
          <template #default="{ row }">{{ fmtBytes(row.derp_recv) }}</template>
        </el-table-column>
      </el-table>
      <el-empty v-if="!usage.length" :description="t('暂无用户数据', 'No user data')" :image-size="60" />
      <div v-if="usage.length > usageSize" class="usage-pager">
        <el-pagination
          v-model:current-page="usagePage"
          v-model:page-size="usageSize"
          :page-sizes="[10, 20, 50]"
          :total="usage.length"
          size="small"
          background
          layout="total, sizes, prev, pager, next"
        />
      </div>
    </div>

  </div>
</template>

<script setup>
import { computed, onMounted, onBeforeUnmount, ref, watch, nextTick } from 'vue'
import * as echarts from 'echarts/core'
import { LineChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'

// 按需注册：控制台只用到折线图、坐标轴、提示和图例
echarts.use([LineChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer])
import api, { ok } from '../api'
import { t, isEn } from '../i18n'
import { theme } from '../theme'
import { isManager } from '../store'

const panelVersion = __PANEL_VERSION__

const stats = ref({ user_count: 0, node_count: 0, route_count: 0, key_count: 0, created_at: '', expire: '' })
const shown = ref({ user_count: 0, node_count: 0, route_count: 0, key_count: 0 })
const sys = ref({ cpu_usage: 0, memory_usage_percent: 0 })
const usage = ref([])
const usagePage = ref(1)
const usageSize = ref(10)
const live = ref({ sent_speed: 0, recv_speed: 0 })
const emptyTraffic = ref(false)
const countdownText = ref('-')
const headscaleVersion = ref('')
const runtimeEnv = ref('')

const chartEl = ref(null)
let chart = null
let timer = null
let usageTimer = null
let trafficTimer = null

// 流量降序；流量相同（大多数为 0）时按用户名排，避免定时刷新后行来回跳
const sortedUsage = computed(() =>
  [...usage.value].sort((a, b) => {
    const diff =
      Number(b.derp_sent || 0) + Number(b.derp_recv || 0) -
      (Number(a.derp_sent || 0) + Number(a.derp_recv || 0))
    return diff || String(a.name || '').localeCompare(String(b.name || ''))
  }),
)

const pagedUsage = computed(() => {
  const start = (usagePage.value - 1) * usageSize.value
  return sortedUsage.value.slice(start, start + usageSize.value)
})

// 定时刷新后用户数可能变少，当前页要收回到最后一页
function clampUsagePage() {
  const max = Math.max(1, Math.ceil(sortedUsage.value.length / usageSize.value))
  if (usagePage.value > max) usagePage.value = max
}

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

async function loadUsage() {
  try {
    const res = await api.usage()
    if (ok(res)) {
      usage.value = res.data || []
      clampUsagePage()
    }
  } catch (e) { /* 容器重启瞬间接口不可用，等下一次定时刷新 */ }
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
    const res = await api.derpLive()
    const data = res && res.data
    const hasData = ok(res) && data && data.labels && data.labels.length

    emptyTraffic.value = !hasData
    if (hasData) {
      live.value = {
        sent_speed: Number(data.sent_speed) || 0,
        recv_speed: Number(data.recv_speed) || 0,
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

    chart.setOption({
      color: ['#5d87ff', '#38c0fc'],
      // 实时图不做入场和更新动画：数据是「已经发生的最近 3 分钟」，
      // 每次进页面都应该直接是完整曲线，而不是从左往右重新画一遍。
      animation: false,
      tooltip: { trigger: 'axis', valueFormatter: (v) => fmtSpeed(v) },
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

watch(usageSize, clampUsagePage)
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

function resize() { chart && chart.resize() }

onMounted(async () => {
  await Promise.all([loadStats(), loadUsage(), loadSys(), loadLive()])
  timer = setInterval(() => { loadSys(); updateCountdown() }, 3000)
  // 页面开着时重启容器，接口会短暂失败；定时刷新让数据自己恢复
  usageTimer = setInterval(loadUsage, 10000)
  trafficTimer = setInterval(() => { if (document.visibilityState === 'visible') loadLive() }, 2000)
  window.addEventListener('resize', resize)
})

onBeforeUnmount(() => {
  clearInterval(timer)
  clearInterval(usageTimer)
  clearInterval(trafficTimer)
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

.usage-pager { width: 760px; max-width: 100%; display: flex; justify-content: flex-end; margin-top: 14px; }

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
  .usage-card { overflow-x: auto; -webkit-overflow-scrolling: touch; }
  .usage-card .page-header { position: sticky; left: 0; }
  .usage-card .el-table { max-width: none !important; width: 760px !important; }
  .usage-pager { width: 100%; justify-content: center; }
}
</style>
