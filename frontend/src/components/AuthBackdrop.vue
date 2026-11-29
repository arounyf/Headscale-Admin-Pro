<template>
  <div class="auth-backdrop" aria-hidden="true">
    <span class="orb orb-1"></span>
    <span class="orb orb-2"></span>
    <span class="orb orb-3"></span>
    <canvas ref="canvasEl"></canvas>
  </div>
</template>

<script setup>
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { theme } from '../theme'

// 登录页背景：漂浮的「节点」互相连线，像一张组网拓扑；颜色跟随主题主色。
const canvasEl = ref(null)

let ctx = null
let raf = 0
let particles = []
let width = 0
let height = 0
let color = '93, 135, 255'
let reduced = false
let running = true

function readColor() {
  const v = getComputedStyle(document.documentElement).getPropertyValue('--primary-rgb').trim()
  if (v) color = v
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

  const count = Math.max(36, Math.min(110, Math.floor((width * height) / 22000)))
  particles = Array.from({ length: count }, () => ({
    x: Math.random() * width,
    y: Math.random() * height,
    vx: (Math.random() - 0.5) * 0.35,
    vy: (Math.random() - 0.5) * 0.35,
    r: 1.2 + Math.random() * 1.6,
  }))
}

function draw() {
  if (!ctx) return

  ctx.clearRect(0, 0, width, height)

  for (const p of particles) {
    p.x += p.vx
    p.y += p.vy
    if (p.x < -20) p.x = width + 20
    else if (p.x > width + 20) p.x = -20
    if (p.y < -20) p.y = height + 20
    else if (p.y > height + 20) p.y = -20
  }

  const linkDist = 140

  for (let i = 0; i < particles.length; i++) {
    for (let j = i + 1; j < particles.length; j++) {
      const a = particles[i]
      const b = particles[j]
      const dx = a.x - b.x
      const dy = a.y - b.y
      const d2 = dx * dx + dy * dy
      if (d2 > linkDist * linkDist) continue

      const alpha = (1 - Math.sqrt(d2) / linkDist) * 0.22
      ctx.strokeStyle = `rgba(${color}, ${alpha})`
      ctx.lineWidth = 1
      ctx.beginPath()
      ctx.moveTo(a.x, a.y)
      ctx.lineTo(b.x, b.y)
      ctx.stroke()
    }
  }

  for (const p of particles) {
    ctx.fillStyle = `rgba(${color}, 0.55)`
    ctx.beginPath()
    ctx.arc(p.x, p.y, p.r, 0, Math.PI * 2)
    ctx.fill()
  }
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
  readColor()
  resize()
  window.addEventListener('resize', resize)
  document.addEventListener('visibilitychange', onVisibility)

  if (reduced) draw()
  else frame()
})

watch(() => theme.ui, () => {
  readColor()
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
  .orb { animation: none; }
}
</style>
