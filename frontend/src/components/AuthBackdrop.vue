<template>
  <div class="auth-backdrop" aria-hidden="true">
    <span class="orb orb-1"></span>
    <span class="orb orb-2"></span>
    <span class="orb orb-3"></span>
    <span class="grid-floor"></span>
    <span class="scanline"></span>
    <canvas ref="canvasEl"></canvas>
  </div>
</template>

<script setup>
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { theme } from '../theme'

// 登录页背景：分层粒子 + 数据流光 + 鼠标光晕，颜色跟随主题。
const canvasEl = ref(null)

let ctx = null
let raf = 0
let running = true
let reduced = false
let width = 0
let height = 0
let color = '93, 135, 255'
let accent = '139, 107, 255'
let t0 = 0

let near = []
let far = []
let traffic = []
let stars = []
let glitchLines = []
let glitchTick = 0
const mouse = { x: 0, y: 0, active: false }

function readColors() {
  const root = getComputedStyle(document.documentElement)
  const c1 = root.getPropertyValue('--primary-rgb').trim()
  const c2 = root.getPropertyValue('--accent-2-rgb').trim()
  if (c1) color = c1
  if (c2) accent = c2
}

function rand(a, b) {
  return a + Math.random() * (b - a)
}

function resize() {
  const c = canvasEl.value
  if (!c || !ctx) return

  const dpr = Math.min(window.devicePixelRatio || 1, 2)
  width = c.clientWidth
  height = c.clientHeight
  c.width = Math.floor(width * dpr)
  c.height = Math.floor(height * dpr)
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)

  const area = width * height
  near = Array.from({ length: Math.min(30, Math.max(10, Math.floor(area / 55000))) }, () => ({
    x: Math.random() * width,
    y: Math.random() * height,
    vx: rand(-0.22, 0.22),
    vy: rand(-0.22, 0.22),
    r: rand(1.6, 3.2),
  }))
  far = Array.from({ length: Math.min(80, Math.max(30, Math.floor(area / 18000))) }, () => ({
    x: Math.random() * width,
    y: Math.random() * height,
    vx: rand(-0.12, 0.12),
    vy: rand(-0.12, 0.12),
    r: rand(0.7, 1.4),
  }))
  traffic = Array.from({ length: 14 }, () => ({
    x: Math.random() * width,
    y: Math.random() * height,
    vx: rand(-1.6, 1.6),
    vy: rand(-1.6, 1.6),
    life: rand(60, 220),
  }))
  stars = Array.from({ length: 50 }, () => ({
    x: Math.random() * width,
    y: Math.random() * height,
    r: rand(0.4, 1.1),
    phase: Math.random() * Math.PI * 2,
    speed: rand(0.4, 1.4),
  }))

  buildGlitchLines()
}

// 故障艺术红线：随机跳动、偶尔整片消失
function buildGlitchLines() {
  const count = 36 + Math.floor(Math.random() * 26)
  const lines = []

  for (let i = 0; i < count; i++) {
    const horizontal = Math.random() > 0.3
    const base = {
      x: Math.random() * width,
      y: Math.random() * height,
      len: rand(50, 340),
      horizontal,
      alpha: rand(0.35, 0.95),
      thickness: rand(1.2, 4),
      color: Math.random() < 0.86 ? '255, 45, 70' : '255, 255, 255',
    }
    lines.push(base)

    // 一部分线段带一条平行的细线，更接近故障艺术的错位感
    if (Math.random() < 0.38) {
      const off = rand(4, 12)
      lines.push({
        ...base,
        x: base.x + (horizontal ? 0 : off),
        y: base.y + (horizontal ? off : 0),
        alpha: base.alpha * 0.7,
        thickness: Math.max(1, base.thickness * 0.6),
      })
    }
  }

  glitchLines = lines
}

function drawGlitch() {
  glitchTick += 1
  if (glitchTick % 5 === 0) {
    if (Math.random() < 0.18) glitchLines = []
    else buildGlitchLines()
  }

  for (const l of glitchLines) {
    ctx.strokeStyle = `rgba(${l.color}, ${l.alpha})`
    ctx.lineWidth = l.thickness
    ctx.beginPath()
    if (l.horizontal) {
      ctx.moveTo(l.x, l.y)
      ctx.lineTo(l.x + l.len, l.y)
    } else {
      ctx.moveTo(l.x, l.y)
      ctx.lineTo(l.x, l.y + l.len)
    }
    ctx.stroke()
  }
}

function move(p) {
  p.x += p.vx
  p.y += p.vy
  if (p.x < -30) p.x = width + 30
  else if (p.x > width + 30) p.x = -30
  if (p.y < -30) p.y = height + 30
  else if (p.y > height + 30) p.y = -30
}

function links(list, dist, alpha, widthPx) {
  for (let i = 0; i < list.length; i++) {
    const a = list[i]
    for (let j = i + 1; j < list.length; j++) {
      const b = list[j]
      const dx = a.x - b.x
      const dy = a.y - b.y
      const d2 = dx * dx + dy * dy
      if (d2 > dist * dist) continue

      const k = (1 - Math.sqrt(d2) / dist) * alpha
      ctx.strokeStyle = `rgba(${color}, ${k})`
      ctx.lineWidth = widthPx
      ctx.beginPath()
      ctx.moveTo(a.x, a.y)
      ctx.lineTo(b.x, b.y)
      ctx.stroke()
    }
  }
}

function draw() {
  if (!ctx) return

  ctx.clearRect(0, 0, width, height)
  t0 += 0.016

  // 闪烁星点
  for (const s of stars) {
    const a = 0.12 + 0.22 * (0.5 + 0.5 * Math.sin(t0 * s.speed + s.phase))
    ctx.fillStyle = `rgba(${color}, ${a})`
    ctx.beginPath()
    ctx.arc(s.x, s.y, s.r, 0, Math.PI * 2)
    ctx.fill()
  }

  // 远景粒子
  for (const p of far) move(p)
  links(far, 120, 0.06, 1)
  ctx.fillStyle = `rgba(${color}, 0.28)`
  for (const p of far) {
    ctx.beginPath()
    ctx.arc(p.x, p.y, p.r, 0, Math.PI * 2)
    ctx.fill()
  }

  // 近景节点：带光晕
  for (const p of near) move(p)
  links(near, 160, 0.24, 1)
  for (const p of near) {
    ctx.shadowColor = `rgba(${color}, 0.9)`
    ctx.shadowBlur = 10
    ctx.fillStyle = `rgba(${color}, 0.85)`
    ctx.beginPath()
    ctx.arc(p.x, p.y, p.r, 0, Math.PI * 2)
    ctx.fill()
    ctx.shadowBlur = 0
  }

  // 数据流光：第二色 + 拖尾
  for (const p of traffic) {
    const px = p.x
    const py = p.y
    p.x += p.vx
    p.y += p.vy
    p.life -= 1
    if (p.life <= 0 || p.x < -40 || p.x > width + 40 || p.y < -40 || p.y > height + 40) {
      p.x = Math.random() * width
      p.y = Math.random() * height
      p.vx = rand(-1.6, 1.6)
      p.vy = rand(-1.6, 1.6)
      p.life = rand(60, 220)
      continue
    }
    ctx.strokeStyle = `rgba(${accent}, 0.55)`
    ctx.lineWidth = 1.4
    ctx.beginPath()
    ctx.moveTo(px, py)
    ctx.lineTo(p.x, p.y)
    ctx.stroke()

    ctx.shadowColor = `rgba(${accent}, 0.9)`
    ctx.shadowBlur = 8
    ctx.fillStyle = `rgba(${accent}, 0.95)`
    ctx.beginPath()
    ctx.arc(p.x, p.y, 1.8, 0, Math.PI * 2)
    ctx.fill()
    ctx.shadowBlur = 0
  }

  drawGlitch()

  // 鼠标光晕
  if (mouse.active) {
    const g = ctx.createRadialGradient(mouse.x, mouse.y, 0, mouse.x, mouse.y, 180)
    g.addColorStop(0, `rgba(${color}, 0.16)`)
    g.addColorStop(1, `rgba(${color}, 0)`)
    ctx.fillStyle = g
    ctx.beginPath()
    ctx.arc(mouse.x, mouse.y, 180, 0, Math.PI * 2)
    ctx.fill()
  }
}

function frame() {
  if (!running) return
  draw()
  raf = requestAnimationFrame(frame)
}

function onMouse(e) {
  mouse.x = e.clientX
  mouse.y = e.clientY
  mouse.active = true
}

function onLeave() {
  mouse.active = false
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
  resize()
  window.addEventListener('resize', resize)
  window.addEventListener('mousemove', onMouse)
  document.addEventListener('mouseleave', onLeave)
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
  window.removeEventListener('mousemove', onMouse)
  document.removeEventListener('mouseleave', onLeave)
  document.removeEventListener('visibilitychange', onVisibility)
})
</script>

<style scoped>
.auth-backdrop {
  position: absolute;
  inset: 0;
  overflow: hidden;
  pointer-events: none;
  z-index: 0;
}

.auth-backdrop canvas {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
}

/* 底部透视网格 */
.grid-floor {
  position: absolute;
  left: -25%;
  right: -25%;
  bottom: -32%;
  height: 72%;
  background-image:
    linear-gradient(rgba(var(--primary-rgb), 0.12) 1px, transparent 1px),
    linear-gradient(90deg, rgba(var(--primary-rgb), 0.12) 1px, transparent 1px);
  background-size: 52px 52px;
  transform: perspective(520px) rotateX(62deg);
  transform-origin: bottom center;
  -webkit-mask-image: linear-gradient(to top, rgba(0, 0, 0, 0.85), transparent 78%);
  mask-image: linear-gradient(to top, rgba(0, 0, 0, 0.85), transparent 78%);
  animation: grid-move 9s linear infinite;
  opacity: 0.8;
}

@keyframes grid-move {
  to { background-position: 0 52px, 52px 0; }
}

/* 扫描光带 */
.scanline {
  position: absolute;
  left: 0;
  right: 0;
  height: 180px;
  top: -180px;
  background: linear-gradient(180deg, transparent, rgba(var(--primary-rgb), 0.08), transparent);
  animation: scan 9s linear infinite;
}

@keyframes scan {
  to { transform: translateY(calc(100vh + 360px)); }
}

.orb {
  position: absolute;
  border-radius: 50%;
  filter: blur(72px);
  opacity: 0.55;
  animation: orb-float 20s ease-in-out infinite alternate;
}
.orb-1 {
  width: 560px;
  height: 560px;
  left: -160px;
  top: -180px;
  background: radial-gradient(circle at 45% 45%, rgba(var(--primary-rgb), 0.55), transparent 68%);
}
.orb-2 {
  width: 480px;
  height: 480px;
  right: -140px;
  bottom: -160px;
  background: radial-gradient(circle at 55% 55%, rgba(var(--accent-2-rgb, var(--primary-rgb)), 0.45), transparent 68%);
  animation-delay: -7s;
  animation-duration: 24s;
}
.orb-3 {
  width: 320px;
  height: 320px;
  left: 42%;
  top: 46%;
  background: radial-gradient(circle, rgba(var(--primary-rgb), 0.28), transparent 70%);
  animation-delay: -12s;
  animation-duration: 28s;
}

@keyframes orb-float {
  0% { transform: translate3d(0, 0, 0) scale(1); }
  100% { transform: translate3d(48px, 36px, 0) scale(1.1); }
}

@media (prefers-reduced-motion: reduce) {
  .orb, .grid-floor, .scanline { animation: none; }
}
</style>
