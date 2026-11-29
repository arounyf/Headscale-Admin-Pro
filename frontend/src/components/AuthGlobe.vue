<template>
  <div class="auth-globe" aria-hidden="true">
    <canvas ref="canvasEl"></canvas>
  </div>
</template>

<script setup>
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { theme } from '../theme'

// 登录页主视觉：旋转的点云半球地球 + 一颗沿轨道运行的卫星。
// 纯 canvas 2D 投影，不依赖 3D 库。
const canvasEl = ref(null)

let ctx = null
let raf = 0
let running = true
let reduced = false
let size = 0
let cx = 0
let cy = 0
let R = 0
let points = []
let rot = 0
let tick = 0
let color = '93, 135, 255'
let accent = '139, 107, 255'

const TILT = 0.42
let trail = []

function readColors() {
  const root = getComputedStyle(document.documentElement)
  const c1 = root.getPropertyValue('--primary-rgb').trim()
  const c2 = root.getPropertyValue('--accent-2-rgb').trim()
  if (c1) color = c1
  if (c2) accent = c2
}

function buildPoints() {
  const n = 520
  points = []
  for (let i = 0; i < n; i++) {
    // 斐波那契球面分布，只取上半球（y ∈ [0,1]）
    const y = 1 - i / (n - 1)
    const radius = Math.sqrt(Math.max(0, 1 - y * y))
    const theta = i * 2.399963229728653
    points.push({ x: Math.cos(theta) * radius, y, z: Math.sin(theta) * radius })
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
  cy = size / 2 + size * 0.04
  R = size * 0.345
}

function project(p, sinR, cosR) {
  const x1 = p.x * cosR + p.z * sinR
  const z1 = -p.x * sinR + p.z * cosR
  const y2 = p.y * Math.cos(TILT) - z1 * Math.sin(TILT)
  const z2 = p.y * Math.sin(TILT) + z1 * Math.cos(TILT)

  return { x: cx + x1 * R, y: cy - y2 * R, z: z2 }
}

function drawGlobe(sinR, cosR) {
  // 球体背后的光晕
  const halo = ctx.createRadialGradient(cx, cy, R * 0.2, cx, cy, R * 1.55)
  halo.addColorStop(0, `rgba(${color}, 0.22)`)
  halo.addColorStop(0.55, `rgba(${color}, 0.08)`)
  halo.addColorStop(1, `rgba(${color}, 0)`)
  ctx.fillStyle = halo
  ctx.beginPath()
  ctx.arc(cx, cy, R * 1.55, 0, Math.PI * 2)
  ctx.fill()

  // 赤道切面：半球被切开的圆盘
  const ry = R * Math.sin(TILT)
  const disc = ctx.createLinearGradient(cx - R, cy, cx + R, cy)
  disc.addColorStop(0, `rgba(${color}, 0.30)`)
  disc.addColorStop(0.5, `rgba(${color}, 0.10)`)
  disc.addColorStop(1, `rgba(${color}, 0.30)`)
  ctx.fillStyle = disc
  ctx.beginPath()
  ctx.ellipse(cx, cy, R, ry, 0, 0, Math.PI * 2)
  ctx.fill()
  ctx.strokeStyle = `rgba(${color}, 0.55)`
  ctx.lineWidth = 1.4
  ctx.stroke()

  // 球面点云：按深度排序，近的亮
  const proj = points.map((p) => project(p, sinR, cosR))
  proj.sort((a, b) => a.z - b.z)

  for (const p of proj) {
    const depth = Math.max(0, Math.min(1, (p.z + 1) / 2))
    const alpha = 0.10 + depth * 0.62
    const r = 0.7 + depth * 1.9
    ctx.fillStyle = `rgba(${color}, ${alpha})`
    ctx.beginPath()
    ctx.arc(p.x, p.y, r, 0, Math.PI * 2)
    ctx.fill()
  }

  // 球体轮廓：只画上半部分的弧，增强"半个地球"的感觉
  ctx.strokeStyle = `rgba(${color}, 0.35)`
  ctx.lineWidth = 1.1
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
  ctx.setLineDash([4, 6])
  ctx.beginPath()

  for (let i = 0; i <= 72; i++) {
    const p = orbitPoint((i / 72) * Math.PI * 2, rx, ry, rotAng)
    if (i === 0) ctx.moveTo(p.x, p.y)
    else ctx.lineTo(p.x, p.y)
  }

  ctx.stroke()
  ctx.setLineDash([])
}

function drawSatellite(a) {
  const rx = R * 1.42
  const ry = R * 0.52
  const rotAng = -0.38
  const p = orbitPoint(a * 0.9, rx, ry, rotAng)

  trail.push({ x: p.x, y: p.y })
  if (trail.length > 16) trail.shift()

  for (let i = 1; i < trail.length; i++) {
    const k = i / trail.length
    ctx.strokeStyle = `rgba(${accent}, ${0.34 * k})`
    ctx.lineWidth = 1.6
    ctx.beginPath()
    ctx.moveTo(trail[i - 1].x, trail[i - 1].y)
    ctx.lineTo(trail[i].x, trail[i].y)
    ctx.stroke()
  }

  const glow = ctx.createRadialGradient(p.x, p.y, 0, p.x, p.y, 18)
  glow.addColorStop(0, `rgba(${accent}, 0.55)`)
  glow.addColorStop(1, `rgba(${accent}, 0)`)
  ctx.fillStyle = glow
  ctx.beginPath()
  ctx.arc(p.x, p.y, 18, 0, Math.PI * 2)
  ctx.fill()

  ctx.save()
  ctx.translate(p.x, p.y)
  ctx.rotate(a * 0.9 + 0.6)
  ctx.shadowColor = `rgba(${accent}, 0.95)`
  ctx.shadowBlur = 12
  ctx.fillStyle = `rgba(${accent}, 1)`
  ctx.fillRect(-4, -4, 8, 8)
  ctx.fillStyle = `rgba(${accent}, 0.65)`
  ctx.fillRect(-14, -1.5, 8, 3)
  ctx.fillRect(6, -1.5, 8, 3)
  ctx.restore()
  ctx.shadowBlur = 0
}

function draw() {
  if (!ctx) return

  ctx.clearRect(0, 0, size, size)
  tick += 1
  if (!reduced) rot += 0.0045

  const sinR = Math.sin(rot)
  const cosR = Math.cos(rot)

  drawGlobe(sinR, cosR)
  drawOrbit(R * 1.42, R * 0.52, -0.38, 0.22)
  drawOrbit(R * 1.18, R * 0.40, 0.5, 0.10)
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
  buildPoints()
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
