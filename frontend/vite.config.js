import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// 版本号取自仓库根目录的 VERSION（镜像构建时 Dockerfile 把它拷到 /web/VERSION）
function readPanelVersion() {
  for (const p of [resolve(process.cwd(), 'VERSION'), resolve(process.cwd(), '../VERSION')]) {
    try {
      const v = readFileSync(p, 'utf8').trim().replace(/^v/i, '')
      if (v) return v
    } catch (e) { /* try next */ }
  }
  return '5.8'
}

const panelVersion = readPanelVersion()

export default defineConfig({
  define: {
    __PANEL_VERSION__: JSON.stringify(panelVersion),
  },
  plugins: [vue()],
  base: '/web/',
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    chunkSizeWarningLimit: 1400,
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (!id.includes('node_modules')) return
          if (id.includes('echarts') || id.includes('zrender')) return 'echarts'
          if (id.includes('element-plus') || id.includes('@element-plus')) return 'element'
          if (id.includes('codemirror') || id.includes('@codemirror') || id.includes('lezer')) return 'editor'
          return 'vendor'
        },
      },
    },
  },
  server: {
    port: 5173,
    proxy: (() => {
      // 本地开发时用 VITE_PROXY_TARGET 指向实际面板地址；不写死任何内网 IP
      const target = process.env.VITE_PROXY_TARGET || 'https://localhost:8080'
      const entry = { target, changeOrigin: true, secure: false }
      return {
        '/api': entry,
        '/get_captcha': entry,
        '/password': entry,
      }
    })(),
    https: false,
  },
})
