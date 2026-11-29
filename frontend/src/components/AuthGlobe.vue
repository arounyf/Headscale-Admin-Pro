<template>
  <div class="auth-globe" aria-hidden="true">
    <canvas ref="canvasEl"></canvas>
  </div>
</template>

<script setup>
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { theme } from '../theme'

// 登录页主视觉：一颗完整自转的「星舰隔热瓦」地球。
// 球面铺满六边形瓦片，按法线打光，深色金属质感；球体远大于页面，
// 只露出左下角弧面。纯 canvas 2D。
const canvasEl = ref(null)

const D2R = Math.PI / 180
const TILT = 0.12
const SIN_T = Math.sin(TILT)
const COS_T = Math.cos(TILT)
const LIGHT = { x: -0.45, y: 0.55, z: 0.72 }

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
let tiles = []
let baseColor = [60, 70, 90]
let color = '93, 135, 255'
let accent = '139, 107, 255'
let trail = []

function readColors() {
  const root = getComputedStyle(document.documentElement)
  const c1 = root.getPropertyValue('--primary-rgb').trim()
  const c2 = root.getPropertyValue('--accent-2-rgb').trim()
  if (c1) color = c1
  if (c2) accent = c2

  const p = color.split(',').map(Number)
  // 瓦片底色：主题色混深灰，得到带主题色调的金属黑
  baseColor = [
    Math.round(p[0] * 0.34 + 24 * 0.66),
    Math.round(p[1] * 0.34 + 28 * 0.66),
    Math.round(p[2] * 0.34 + 36 * 0.66),
  ]
}

function buildTiles() {
  tiles = []
  const dLat = 6 * D2R
  const rows = Math.round(Math.PI / dLat)
  const alpha = dLat * 0.47

  for (let r = 0; r < rows; r++) {
    const lat = -Math.PI / 2 + (r + 0.5) * dLat
    const cosLat = Math.cos(lat)
    if (cosLat < 0.08) continue

    const dLon = dLat / cosLat
    const cols = Math.max(3, Math.round((2 * Math.PI) / dLon))
    const offset = (r % 2) * 0.5

    for (let c = 0; c < cols; c++) {
      const lon = (c + offset) * dLon
      const v = {
        x: cosLat * Math.sin(lon),
        y: Math.sin(lat),
        z: cosLat * Math.cos(lon),
      }
      // 球面切向基：东向、北向
      const t1 = { x: Math.cos(lon), y: 0, z: -Math.sin(lon) }
      const t2 = {
        x: -Math.sin(lat) * Math.sin(lon),
        y: Math.cos(lat),
        z: -Math.sin(lat) * Math.cos(lon),
      }

      tiles.push({
        v,
        t1,
        t2,
        alpha,
        shade: 0.88 + Math.random() * 0.24,
      })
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

  R = Math.max(W, H) * 0.80
  cx = W * 0.0
  cy = H * 1.24
}

function rotateVec(v, sinR, cosR) {
  const x = v.x * cosR + v.z * sinR
  const z = -v.x * sinR + v.z * cosR

  return {
    x,
    y: v.y * COS_T - z * SIN_T,
    z: v.y * SIN_T + z * COS_T,
  }
}

function screenOf(v, sinR, cosR) {
  const n = rotateVec(v, sinR, cosR)
  return { x: cx + n.x * R, y: cy - n.y * R, z: n.z, n }
}

function tileVertices(tile, sinR, cosR) {
  const pts = []
  const a = tile.alpha

  for (let k = 0; k < 6; k++) {
    const th = (k * Math.PI) / 3 + Math.PI / 6
    const cs = Math.cos(a)
    const sn = Math.sin(a)
    const dx = tile.t1.x * Math.cos(th) + tile.t2.x * Math.sin(th)
    const dy = tile.t1.y * Math.cos(th) + tile.t2.y * Math.sin(th)
    const dz = tile.t1.z * Math.cos(th) + tile.t2.z * Math.sin(th)

    const p = screenOf(
      { x: tile.v.x * cs + dx * sn, y: tile.v.y * cs + dy * sn, z: tile.v.z * cs + dz * sn },
      sinR,
      cosR,
    )
    pts.push(p)
  }

  return pts
}

function drawHalo() {
  const halo = ctx.createRadialGradient(cx, cy, R * 0.97, cx, cy, R * 1.12)
  halo.addColorStop(0, `rgba(${color}, 0.22)`)
  halo.addColorStop(1, `rgba(${color}, 0)`)
  ctx.fillStyle = halo
  ctx.beginPath()
  ctx.arc(cx, cy, R * 1.12, 0, Math.PI * 2)
  ctx.fill()
}

function drawTiles(sinR, cosR) {
  const vis = []

  for (const t of tiles) {
    const s = screenOf(t.v, sinR, cosR)
    if (s.z <= 0.02) continue
    if (s.x < -100 || s.x > W + 100 || s.y < -100 || s.y > H + 100) continue
    vis.push({ t, s })
  }

  vis.sort((a, b) => a.s.z - b.s.z)

  for (const { t, s } of vis) {
    const lit = Math.max(0, s.n.x * LIGHT.x + s.n.y * LIGHT.y + s.n.z * LIGHT.z)
    const b = (0.30 + lit * 0.62) * t.shade

    const r = Math.min(255, Math.round(baseColor[0] * b))
    const g = Math.min(255, Math.round(baseColor[1] * b))
    const bl = Math.min(255, Math.round(baseColor[2] * b))

    const pts = tileVertices(t, sinR, cosR)

    ctx.fillStyle = `rgb(${r}, ${g}, ${bl})`
    ctx.beginPath()
    ctx.moveTo(pts[0].x, pts[0].y)
    for (let k = 1; k < pts.length; k++) ctx.lineTo(pts[k].x, pts[k].y)
    ctx.closePath()
    ctx.fill()
  }
}

function drawSheen() {
  // 左上方向的金属高光
  const g = ctx.createRadialGradient(
    cx - R * 0.4, cy - R * 0.55, R * 0.05,
    cx - R * 0.4, cy - R * 0.55, R * 1.05,
  )
  g.addColorStop(0, 'rgba(255, 255, 255, 0.16)')
  g.addColorStop(0.4, 'rgba(255, 255, 255, 0.04)')
  g.addColorStop(1, 'rgba(255, 255, 255, 0)')
  ctx.fillStyle = g
  ctx.beginPath()
  ctx.arc(cx, cy, R, Math.PI, Math.PI * 2)
  ctx.fill()
}

function drawRim() {
  ctx.strokeStyle = `rgba(${color}, 0.65)`
  ctx.lineWidth = 2
  ctx.beginPath()
  ctx.arc(cx, cy, R, 0, Math.PI * 2)
  ctx.stroke()

  ctx.strokeStyle = `rgba(${accent}, 0.14)`
  ctx.lineWidth = 8
  ctx.beginPath()
  ctx.arc(cx, cy, R + 4, 0, Math.PI * 2)
  ctx.stroke()
}

// 球面上方的大圆轨道，转到背面时隐藏
function orbitPos(a) {
  const orbitR = R * 1.06
  const inc = 0.34

  return {
    x: cx + Math.cos(a) * orbitR,
    y: cy - Math.sin(a) * orbitR * Math.sin(inc),
    z: Math.sin(a) * Math.cos(inc),
  }
}

function drawOrbit() {
  ctx.strokeStyle = `rgba(${color}, 0.18)`
  ctx.lineWidth = 1
  ctx.setLineDash([5, 8])

  for (let i = 0; i < 120; i++) {
    const p1 = orbitPos((i / 120) * Math.PI * 2)
    const p2 = orbitPos(((i + 1) / 120) * Math.PI * 2)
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
  if (!reduced) rot += 0.0016

  const sinR = Math.sin(rot)
  const cosR = Math.cos(rot)

  drawHalo()

  // 球体底色：瓦片缝隙里透出的深色
  ctx.fillStyle = '#0a0d13'
  ctx.beginPath()
  ctx.arc(cx, cy, R, 0, Math.PI * 2)
  ctx.fill()

  drawTiles(sinR, cosR)
  drawSheen()
  drawRim()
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
  buildTiles()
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
