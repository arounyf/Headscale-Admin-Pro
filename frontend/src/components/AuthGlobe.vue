<template>
  <div class="auth-globe" aria-hidden="true">
    <canvas ref="canvasEl"></canvas>
  </div>
</template>

<script setup>
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { theme } from '../theme'

// 登录页主视觉：点云半球地球（大陆/经纬网/大圆航线）+ 轨道卫星。
// 纯 canvas 2D 投影，不依赖 3D 库。
const canvasEl = ref(null)

const D2R = Math.PI / 180
const TILT = 0.30
const SIN_T = Math.sin(TILT)
const COS_T = Math.cos(TILT)

// 极简大陆轮廓（经度, 纬度），够点云认出形状即可
const LAND = [
  [[-17, 15], [0, 35], [30, 32], [40, 10], [35, -10], [20, -35], [10, -35], [0, -5], [-15, 5]],
  [[-10, 35], [0, 70], [60, 70], [140, 50], [140, 20], [100, 5], [70, 20], [50, 25], [30, 35], [10, 40]],
  [[-160, 70], [-60, 70], [-60, 15], [-100, 10], [-125, 30], [-140, 60]],
  [[-80, 10], [-35, 5], [-40, -20], [-55, -55], [-75, -50], [-80, -10]],
  [[115, -35], [150, -35], [150, -15], [115, -15]],
]

let ctx = null
let raf = 0
let running = true
let reduced = false
let size = 0
let cx = 0
let cy = 0
let R = 0
let rot = 0
let tick = 0
let points = []
let color = '93, 135, 255'
let accent = '139, 107, 255'
let trail = []

function readColors() {
  const root = getComputedStyle(document.documentElement)
  const c1 = root.getPropertyValue('--primary-rgb').trim()
  const c2 = root.getPropertyValue('--accent-2-rgb').trim()
  if (c1) color = c1
  if (c2) accent = c2
}

function inPoly(lon, lat, poly) {
  let inside = false
  for (let i = 0, j = poly.length - 1; i < poly.length; j = i++) {
    const xi = poly[i][0]
    const yi = poly[i][1]
    const xj = poly[j][0]
    const yj = poly[j][1]
    const hit = yi > lat !== yj > lat && lon < ((xj - xi) * (lat - yi)) / (yj - yi) + xi
    if (hit) inside = !inside
  }
  return inside
}

function isLand(lon, lat) {
  const l = lon > 180 ? lon - 360 : lon
  return LAND.some((poly) => inPoly(l, lat, poly))
}

function buildSurface() {
  points = []
  for (let lat = 0; lat <= 88; lat += 4) {
    const cols = Math.max(24, Math.round(90 * Math.cos(lat * D2R)))
    for (let i = 0; i < cols; i++) {
      const lon = (i / cols) * 360
      points.push({ lon: lon * D2R, lat: lat * D2R, land: isLand(lon, lat) })
    }
  }
}

function resize() {
  const c = canvasEl.value
  if (!c || !ctx) return

  const dpr = Math.min(window.devicePixelRatio || 1, 2)
  size = c.clientWidth
  c.width = Math.floor(size * dpr)
  c.height = Math.floor(size * dpr)
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)

  cx = size / 2
  cy = size / 2 + size * 0.02
  R = size * 0.39
}

function project(lon, lat, sinR, cosR) {
  const clat = Math.cos(lat)
  const x0 = clat * Math.sin(lon + rot)
  const z0 = clat * Math.cos(lon + rot)
  const y0 = Math.sin(lat)
  const y2 = y0 * COS_T - z0 * SIN_T
  const z2 = y0 * SIN_T + z0 * COS_T

  return { x: cx + x0 * R, y: cy - y2 * R, z: z2 }
}

function projectVec(v) {
  const sinR = Math.sin(rot)
  const cosR = Math.cos(rot)
  const x0 = v.x * cosR + v.z * sinR
  const z0 = -v.x * sinR + v.z * cosR
  return {
    x: cx + x0 * R,
    y: cy - (v.y * COS_T - z0 * SIN_T) * R,
    z: v.y * SIN_T + z0 * COS_T,
  }
}

function vecFromLonLat(lon, lat) {
  return {
    x: Math.cos(lat) * Math.sin(lon),
    y: Math.sin(lat),
    z: Math.cos(lat) * Math.cos(lon),
  }
}

function drawHalo() {
  const halo = ctx.createRadialGradient(cx, cy, R * 0.3, cx, cy, R * 1.55)
  halo.addColorStop(0, `rgba(${color}, 0.18)`)
  halo.addColorStop(0.5, `rgba(${color}, 0.07)`)
  halo.addColorStop(1, `rgba(${color}, 0)`)
  ctx.fillStyle = halo
  ctx.beginPath()
  ctx.arc(cx, cy, R * 1.55, 0, Math.PI * 2)
  ctx.fill()
}

function drawDisc() {
  const ry = R * Math.sin(TILT)

  const disc = ctx.createLinearGradient(cx - R, cy, cx + R, cy)
  disc.addColorStop(0, `rgba(${color}, 0.20)`)
  disc.addColorStop(0.5, `rgba(${color}, 0.04)`)
  disc.addColorStop(1, `rgba(${color}, 0.20)`)
  ctx.fillStyle = disc
  ctx.beginPath()
  ctx.ellipse(cx, cy, R, ry, 0, 0, Math.PI * 2)
  ctx.fill()

  ctx.strokeStyle = `rgba(${color}, 0.5)`
  ctx.lineWidth = 1.4
  ctx.stroke()

  // 切面里的同心刻度
  for (const k of [0.82, 0.58]) {
    ctx.strokeStyle = `rgba(${color}, 0.12)`
    ctx.lineWidth = 0.9
    ctx.beginPath()
    ctx.ellipse(cx, cy, R * k, ry * k, 0, 0, Math.PI * 2)
    ctx.stroke()
  }
}

// 切面盘上的雷达波纹，向外扩散
function drawRipples() {
  const ry = R * Math.sin(TILT)
  for (let k = 0; k < 3; k++) {
    const t = (tick * 0.006 + k / 3) % 1
    const rr = R * (0.12 + t * 0.86)
    ctx.strokeStyle = `rgba(${color}, ${0.26 * (1 - t)})`
    ctx.lineWidth = 1.2
    ctx.beginPath()
    ctx.ellipse(cx, cy, rr, ry * (rr / R), 0, 0, Math.PI * 2)
    ctx.stroke()
  }
}

function drawGrid(sinR, cosR) {
  ctx.lineWidth = 0.9
  ctx.strokeStyle = `rgba(${color}, 0.16)`

  // 纬线
  for (const lat of [0, 30, 60]) {
    ctx.beginPath()
    let started = false
    for (let lon = 0; lon <= 360; lon += 4) {
      const q = project(lon * D2R, lat * D2R, sinR, cosR)
      if (q.z > 0.02) {
        if (!started) {
          ctx.moveTo(q.x, q.y)
          started = true
        } else ctx.lineTo(q.x, q.y)
      } else started = false
    }
    ctx.stroke()
  }

  // 经线
  for (let lon = 0; lon < 360; lon += 30) {
    ctx.beginPath()
    let started = false
    for (let lat = 2; lat <= 88; lat += 4) {
      const q = project(lon * D2R, lat * D2R, sinR, cosR)
      if (q.z > 0.02) {
        if (!started) {
          ctx.moveTo(q.x, q.y)
          started = true
        } else ctx.lineTo(q.x, q.y)
      } else started = false
    }
    ctx.stroke()
  }
}

function slerp(a, b, t, omega) {
  const s = Math.sin(omega)
  if (s < 1e-6) return a
  const k1 = Math.sin((1 - t) * omega) / s
  const k2 = Math.sin(t * omega) / s
  return {
    x: a.x * k1 + b.x * k2,
    y: a.y * k1 + b.y * k2,
    z: a.z * k1 + b.z * k2,
  }
}

const ARCS = [
  [[20, 15], [100, 35]],
  [[20, 15], [-100, 45]],
  [[100, 35], [-100, 45]],
]

function drawArcs(phase) {
  ARCS.forEach(([a, b], idx) => {
    const va = vecFromLonLat(a[0] * D2R, a[1] * D2R)
    const vb = vecFromLonLat(b[0] * D2R, b[1] * D2R)
    const dot = Math.max(-1, Math.min(1, va.x * vb.x + va.y * vb.y + va.z * vb.z))
    const omega = Math.acos(dot)

    ctx.strokeStyle = `rgba(${accent}, 0.45)`
    ctx.lineWidth = 1.2
    ctx.beginPath()
    let started = false

    for (let i = 0; i <= 60; i++) {
      const q = projectVec(slerp(va, vb, i / 60, omega))
      if (q.z > 0.02) {
        if (!started) {
          ctx.moveTo(q.x, q.y)
          started = true
        } else ctx.lineTo(q.x, q.y)
      } else started = false
    }
    ctx.stroke()

    // 沿弧线移动的数据光点
    const t = (phase + idx * 0.33) % 1
    const q = projectVec(slerp(va, vb, t, omega))
    if (q.z > 0.05) {
      const g = ctx.createRadialGradient(q.x, q.y, 0, q.x, q.y, 9)
      g.addColorStop(0, `rgba(${accent}, 0.9)`)
      g.addColorStop(1, `rgba(${accent}, 0)`)
      ctx.fillStyle = g
      ctx.beginPath()
      ctx.arc(q.x, q.y, 9, 0, Math.PI * 2)
      ctx.fill()
    }
  })
}

function drawSurface(sinR, cosR) {
  const vis = []
  for (const p of points) {
    const q = project(p.lon, p.lat, sinR, cosR)
    if (q.z <= 0) continue
    vis.push({ x: q.x, y: q.y, z: q.z, land: p.land })
  }
  vis.sort((a, b) => a.z - b.z)

  for (const p of vis) {
    const depth = p.z
    if (p.land) {
      ctx.fillStyle = `rgba(${color}, ${0.48 + depth * 0.50})`
      ctx.beginPath()
      ctx.arc(p.x, p.y, 1.3 + depth * 2.4, 0, Math.PI * 2)
      ctx.fill()
    } else {
      ctx.fillStyle = `rgba(${color}, ${0.04 + depth * 0.18})`
      ctx.beginPath()
      ctx.arc(p.x, p.y, 0.5 + depth * 1.0, 0, Math.PI * 2)
      ctx.fill()
    }
  }

  // 左上方向的高光，让球体更像被照亮
  const light = ctx.createRadialGradient(
    cx - R * 0.38, cy - R * 0.42, R * 0.05,
    cx - R * 0.3, cy - R * 0.3, R * 1.1,
  )
  light.addColorStop(0, 'rgba(255, 255, 255, 0.20)')
  light.addColorStop(1, 'rgba(255, 255, 255, 0)')
  ctx.fillStyle = light
  ctx.beginPath()
  ctx.arc(cx, cy, R, Math.PI, Math.PI * 2)
  ctx.fill()

  // 边缘光
  ctx.strokeStyle = `rgba(${color}, 0.5)`
  ctx.lineWidth = 1.3
  ctx.beginPath()
  ctx.ellipse(cx, cy, R, R * Math.cos(TILT), 0, Math.PI, Math.PI * 2)
  ctx.stroke()
}

function orbitPoint(a, rx, ry, rotAng) {
  const x0 = Math.cos(a) * rx
  const y0 = Math.sin(a) * ry
  return {
    x: cx + x0 * Math.cos(rotAng) - y0 * Math.sin(rotAng),
    y: cy + x0 * Math.sin(rotAng) + y0 * Math.cos(rotAng),
  }
}

function drawOrbit(rx, ry, rotAng, alpha) {
  ctx.strokeStyle = `rgba(${color}, ${alpha})`
  ctx.lineWidth = 1
  ctx.setLineDash([5, 7])
  ctx.beginPath()

  for (let i = 0; i <= 96; i++) {
    const p = orbitPoint((i / 96) * Math.PI * 2, rx, ry, rotAng)
    if (i === 0) ctx.moveTo(p.x, p.y)
    else ctx.lineTo(p.x, p.y)
  }

  ctx.stroke()
  ctx.setLineDash([])
}

function drawSatellite(a) {
  const rx = R * 1.18
  const ry = R * 0.46
  const rotAng = -0.55
  const p = orbitPoint(a * 0.9, rx, ry, rotAng)

  trail.push({ x: p.x, y: p.y })
  if (trail.length > 20) trail.shift()

  for (let i = 1; i < trail.length; i++) {
    const k = i / trail.length
    ctx.strokeStyle = `rgba(${accent}, ${0.32 * k})`
    ctx.lineWidth = 1.6
    ctx.beginPath()
    ctx.moveTo(trail[i - 1].x, trail[i - 1].y)
    ctx.lineTo(trail[i].x, trail[i].y)
    ctx.stroke()
  }

  const glow = ctx.createRadialGradient(p.x, p.y, 0, p.x, p.y, 24)
  glow.addColorStop(0, `rgba(${accent}, 0.5)`)
  glow.addColorStop(1, `rgba(${accent}, 0)`)
  ctx.fillStyle = glow
  ctx.beginPath()
  ctx.arc(p.x, p.y, 24, 0, Math.PI * 2)
  ctx.fill()

  ctx.save()
  ctx.translate(p.x, p.y)
  ctx.rotate(a * 0.9 + 0.6)

  // 太阳能板
  ctx.fillStyle = `rgba(${accent}, 0.55)`
  ctx.fillRect(-20, -3, 12, 6)
  ctx.fillRect(8, -3, 12, 6)
  ctx.strokeStyle = `rgba(${accent}, 0.85)`
  ctx.lineWidth = 0.6
  for (const x of [-18, -14, -10, 10, 14, 18]) {
    ctx.beginPath()
    ctx.moveTo(x, -3)
    ctx.lineTo(x, 3)
    ctx.stroke()
  }

  // 主体
  ctx.shadowColor = `rgba(${accent}, 0.95)`
  ctx.shadowBlur = 14
  ctx.fillStyle = `rgba(${accent}, 1)`
  ctx.fillRect(-4.5, -4.5, 9, 9)
  ctx.shadowBlur = 0

  // 天线
  ctx.strokeStyle = `rgba(${accent}, 0.9)`
  ctx.lineWidth = 1
  ctx.beginPath()
  ctx.moveTo(0, -4.5)
  ctx.lineTo(0, -12)
  ctx.stroke()

  // 闪烁信标
  const blink = 0.4 + 0.6 * Math.abs(Math.sin(tick * 0.08))
  ctx.fillStyle = `rgba(255, 255, 255, ${blink})`
  ctx.beginPath()
  ctx.arc(0, -12, 1.6, 0, Math.PI * 2)
  ctx.fill()

  ctx.restore()
}

function draw() {
  if (!ctx) return

  ctx.clearRect(0, 0, size, size)
  tick += 1
  if (!reduced) rot += 0.0045

  const sinR = Math.sin(rot)
  const cosR = Math.cos(rot)

  drawHalo()
  drawDisc()
  drawRipples()
  drawSurface(sinR, cosR)
  drawGrid(sinR, cosR)
  drawArcs((tick * 0.004) % 1)
  drawOrbit(R * 1.18, R * 0.46, -0.55, 0.22)
  drawOrbit(R * 1.05, R * 0.34, 0.5, 0.10)
  drawSatellite(rot * 2.2)
}

function frame() {
  if (!running) return
  draw()
  raf = requestAnimationFrame(frame)
}

function onVisibility() {
  const visible = document.visibilityState === 'visible'
  if (visible && !reduced) {
    running = true
    cancelAnimationFrame(raf)
    frame()
  } else {
    running = false
    cancelAnimationFrame(raf)
  }
}

onMounted(() => {
  const c = canvasEl.value
  if (!c) return

  ctx = c.getContext('2d')
  reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches
  readColors()
  buildSurface()
  resize()
  window.addEventListener('resize', resize)
  document.addEventListener('visibilitychange', onVisibility)

  if (reduced) draw()
  else frame()
})

watch(() => theme.ui, () => {
  readColors()
  if (reduced) draw()
})

onBeforeUnmount(() => {
  running = false
  cancelAnimationFrame(raf)
  window.removeEventListener('resize', resize)
  document.removeEventListener('visibilitychange', onVisibility)
})
</script>

<style scoped>
.auth-globe {
  width: 100%;
  height: 100%;
  position: relative;
}
.auth-globe canvas {
  width: 100%;
  height: 100%;
  display: block;
}
</style>
