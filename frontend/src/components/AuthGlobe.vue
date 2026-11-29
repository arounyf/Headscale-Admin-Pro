<template>
  <div class="auth-globe" aria-hidden="true">
    <canvas ref="canvasEl"></canvas>
  </div>
</template>

<script setup>
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { theme } from '../theme'

// 登录页背景：一颗超出屏幕的巨型网络地球（节点 + 连线），只露出左下角的弧面，
// 外加一颗沿轨道运行的卫星。纯 canvas 2D，不依赖 3D 库。
const canvasEl = ref(null)

const NODES = 620
const TILT = 0.12
const SIN_T = Math.sin(TILT)
const COS_T = Math.cos(TILT)
const GOLDEN = 2.399963229728653

let ctx = null
let raf = 0
let running = true
let reduced = false
let W = 0
let H = 0
let R = 0
let cx = 0
let cy = 0
let rot = 0
let tick = 0
let nodes = []
let edges = []
let projected = []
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

function buildNodes() {
  nodes = []
  edges = []

  const N = 2400

  // 均匀分布在球面上，再加一点位置抖动，避免整齐的网格感
  for (let i = 0; i < N; i++) {
    const y = 1 - (2 * (i + 0.5)) / N
    const r = Math.sqrt(Math.max(0, 1 - y * y))
    const th = i * GOLDEN + (Math.random() - 0.5) * 0.04
    const jitter = 1 + (Math.random() - 0.5) * 0.03
    nodes.push({
      x: Math.cos(th) * r * jitter,
      y: y * jitter,
      z: Math.sin(th) * r * jitter,
      hub: Math.random() < 0.06,
    })
  }

  // 每个节点连最近的 3 个邻居，得到自然的三角网络
  const seen = new Set()

  for (let i = 0; i < nodes.length; i++) {
    const a = nodes[i]
    let b1 = -1
    let b2 = -1
    let b3 = -1
    let d1 = Infinity
    let d2 = Infinity
    let d3 = Infinity

    for (let j = 0; j < nodes.length; j++) {
      if (j === i) continue
      const b = nodes[j]
      const dx = a.x - b.x
      const dy = a.y - b.y
      const dz = a.z - b.z
      const d = dx * dx + dy * dy + dz * dz

      if (d < d1) {
        d3 = d2; b3 = b2
        d2 = d1; b2 = b1
        d1 = d; b1 = j
      } else if (d < d2) {
        d3 = d2; b3 = b2
        d2 = d; b2 = j
      } else if (d < d3) {
        d3 = d; b3 = j
      }
    }

    for (const j of [b1, b2, b3]) {
      if (j < 0) continue
      const key = i < j ? i + '_' + j : j + '_' + i
      if (seen.has(key)) continue
      seen.add(key)
      edges.push([i, j])
    }
  }
}

function resize() {
  const c = canvasEl.value
  if (!c || !ctx) return

  const dpr = Math.min(window.devicePixelRatio || 1, 2)
  W = c.clientWidth
  H = c.clientHeight
  c.width = Math.floor(W * dpr)
  c.height = Math.floor(H * dpr)
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)

  // 球心落在左下角外侧，半径远大于页面，只露出右上弧面
  R = Math.max(W, H) * 0.80
  cx = W * 0.0
  cy = H * 1.24
}

function project(p) {
  const sinR = Math.sin(rot)
  const cosR = Math.cos(rot)
  const x0 = p.x * cosR + p.z * sinR
  const z0 = -p.x * sinR + p.z * cosR
  const y2 = p.y * COS_T - z0 * SIN_T
  const z2 = p.y * SIN_T + z0 * COS_T

  return { x: cx + x0 * R, y: cy - y2 * R, z: z2 }
}

function onScreen(p) {
  return p.x > -30 && p.x < W + 30 && p.y > -30 && p.y < H + 30
}

function drawBody() {
  const body = ctx.createRadialGradient(
    cx - R * 0.3, cy - R * 0.45, R * 0.1,
    cx, cy, R,
  )
  body.addColorStop(0, `rgba(${color}, 0.05)`)
  body.addColorStop(0.7, `rgba(${color}, 0.025)`)
  body.addColorStop(1, `rgba(${color}, 0.08)`)
  ctx.fillStyle = body
  ctx.beginPath()
  ctx.arc(cx, cy, R, 0, Math.PI * 2)
  ctx.fill()

  // 边缘光
  ctx.strokeStyle = `rgba(${color}, 0.22)`
  ctx.lineWidth = 1.4
  ctx.beginPath()
  ctx.arc(cx, cy, R, 0, Math.PI * 2)
  ctx.stroke()
}

function drawNetwork() {
  projected = nodes.map(project)

  for (const [i, j] of edges) {
    const a = projected[i]
    const b = projected[j]
    if (a.z <= 0.02 || b.z <= 0.02) continue
    if (!onScreen(a) && !onScreen(b)) continue

    // 纬线转到侧面时会被投影成一条长直线，跳过这些过长边
    const dx = b.x - a.x
    const dy = b.y - a.y
    if (dx * dx + dy * dy > 160 * 160) continue

    const depth = (a.z + b.z) / 2
    ctx.strokeStyle = `rgba(${color}, ${0.12 + depth * 0.30})`
    ctx.lineWidth = 0.8
    ctx.beginPath()
    ctx.moveTo(a.x, a.y)
    ctx.lineTo(b.x, b.y)
    ctx.stroke()
  }

  for (let i = 0; i < projected.length; i++) {
    const p = projected[i]
    if (p.z <= 0.02 || !onScreen(p)) continue

    const d = p.z
    const node = nodes[i]
    const r = (node.hub ? 1.8 : 1.0) + d * (node.hub ? 2.2 : 1.6)

    ctx.fillStyle = `rgba(${color}, ${0.36 + d * 0.58})`
    ctx.beginPath()
    ctx.arc(p.x, p.y, r, 0, Math.PI * 2)
    ctx.fill()

    if (node.hub) {
      const g = ctx.createRadialGradient(p.x, p.y, 0, p.x, p.y, r * 5)
      g.addColorStop(0, `rgba(${color}, 0.30)`)
      g.addColorStop(1, `rgba(${color}, 0)`)
      ctx.fillStyle = g
      ctx.beginPath()
      ctx.arc(p.x, p.y, r * 5, 0, Math.PI * 2)
      ctx.fill()
    }
  }
}

// 球面上方的大圆轨道；z>0 时在正面，z<0 被地球挡住
function orbitPos(a) {
  const orbitR = R * 1.045
  const inc = 0.34
  const x = cx + Math.cos(a) * orbitR
  const y = cy - Math.sin(a) * orbitR * Math.sin(inc)
  const z = Math.sin(a) * Math.cos(inc)

  return { x, y, z }
}

function drawOrbit() {
  ctx.strokeStyle = `rgba(${color}, 0.16)`
  ctx.lineWidth = 1
  ctx.setLineDash([5, 8])

  for (let i = 0; i < 120; i++) {
    const a1 = (i / 120) * Math.PI * 2
    const a2 = ((i + 1) / 120) * Math.PI * 2
    const p1 = orbitPos(a1)
    const p2 = orbitPos(a2)
    if (p1.z <= 0 || p2.z <= 0) continue

    ctx.beginPath()
    ctx.moveTo(p1.x, p1.y)
    ctx.lineTo(p2.x, p2.y)
    ctx.stroke()
  }

  ctx.setLineDash([])
}

function drawSatellite(a) {
  const p = orbitPos(a)

  if (p.z <= 0) {
    trail = []
    return
  }

  trail.push({ x: p.x, y: p.y })
  if (trail.length > 18) trail.shift()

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
  ctx.rotate(a + 0.6)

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

  ctx.shadowColor = `rgba(${accent}, 0.95)`
  ctx.shadowBlur = 14
  ctx.fillStyle = `rgba(${accent}, 1)`
  ctx.fillRect(-4.5, -4.5, 9, 9)
  ctx.shadowBlur = 0

  ctx.strokeStyle = `rgba(${accent}, 0.9)`
  ctx.lineWidth = 1
  ctx.beginPath()
  ctx.moveTo(0, -4.5)
  ctx.lineTo(0, -12)
  ctx.stroke()

  const blink = 0.4 + 0.6 * Math.abs(Math.sin(tick * 0.08))
  ctx.fillStyle = `rgba(255, 255, 255, ${blink})`
  ctx.beginPath()
  ctx.arc(0, -12, 1.6, 0, Math.PI * 2)
  ctx.fill()

  ctx.restore()
}

function draw() {
  if (!ctx) return

  ctx.clearRect(0, 0, W, H)
  tick += 1
  if (!reduced) rot += 0.0018

  drawBody()
  drawNetwork()
  drawOrbit()
  drawSatellite(0.9 + rot * 2.4)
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
  buildNodes()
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
  position: absolute;
  inset: 0;
  overflow: hidden;
  pointer-events: none;
}
.auth-globe canvas {
  width: 100%;
  height: 100%;
  display: block;
}
</style>
