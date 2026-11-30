<template>
  <svg class="app-logo" viewBox="0 0 64 64" fill="none" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
    <defs>
      <linearGradient :id="uid + 'bg'" x1="6" y1="0" x2="58" y2="64" gradientUnits="userSpaceOnUse">
        <stop class="lg-start" offset="0" />
        <stop class="lg-mid" offset="0.45" />
        <stop class="lg-end" offset="1" />
      </linearGradient>
      <radialGradient :id="uid + 'glow'" cx="0" cy="0" r="1" gradientTransform="translate(49 11) rotate(135) scale(46)">
        <stop class="glow-start" stop-opacity="0.55" />
        <stop class="glow-end" offset="1" stop-opacity="0" />
      </radialGradient>
      <linearGradient :id="uid + 'shine'" x1="32" y1="1" x2="32" y2="39" gradientUnits="userSpaceOnUse">
        <stop stop-color="#FFFFFF" stop-opacity="0.24" />
        <stop offset="1" stop-color="#FFFFFF" stop-opacity="0" />
      </linearGradient>
    </defs>
    <rect x="2" y="2" width="60" height="60" rx="17" :fill="'url(#' + uid + 'bg)'" />
    <rect x="2" y="2" width="60" height="60" rx="17" :fill="'url(#' + uid + 'glow)'" />
    <rect x="2" y="2" width="60" height="60" rx="17" :fill="'url(#' + uid + 'shine)'" />
    <circle cx="32" cy="32" r="22.5" stroke="#FFFFFF" stroke-opacity="0.14" stroke-width="1.2" />
    <g stroke="#FFFFFF" stroke-width="7" stroke-linecap="round">
      <path d="M20.5 17.5v29" />
      <path d="M43.5 17.5v29" />
      <path d="M20.5 32h23" />
    </g>
    <circle class="dot-core" cx="32" cy="32" r="4.2" />
    <circle class="dot-inner" cx="32" cy="32" r="1.7" />
    <circle class="dot-accent" cx="47.9" cy="16.1" r="2" />
  </svg>
</template>

<script setup>
// 每个实例用独立渐变 id，避免同页面多个 logo 的 defs 冲突
const uid = 'logo' + Math.random().toString(36).slice(2, 8)
</script>

<style scoped>
.app-logo {
  display: block;
}

/* 渐变和圆点跟随主题色；具体色值由主题变量给，极简可以单独保留彩色 */
.app-logo .lg-start { stop-color: var(--logo-start); }
.app-logo .lg-mid { stop-color: var(--logo-mid); }
.app-logo .lg-end { stop-color: var(--logo-end); }
.app-logo .glow-start { stop-color: var(--logo-glow); }
.app-logo .glow-end { stop-color: var(--logo-glow); }
.app-logo .dot-core { fill: var(--logo-dot); }
.app-logo .dot-inner { fill: var(--logo-dot-inner); }
.app-logo .dot-accent { fill: var(--logo-accent); }
</style>
