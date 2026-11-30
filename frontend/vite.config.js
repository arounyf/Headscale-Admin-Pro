import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import Components from 'unplugin-vue-components/vite'
import { ElementPlusResolver } from 'unplugin-vue-components/resolvers'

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

// Element Plus 的官方 resolver 对新版直接从 element-plus/es 根入口导入，
// 根入口带副作用，rollup 无法把未用组件摇掉，结果整个库都进了包。
// 这里改成按组件子路径引入，只打包模板里真正出现的组件。
// 子组件没有独立目录，从父组件的 index 导出
const ELEMENT_PARENT = {
  'breadcrumb-item': 'breadcrumb',
  'checkbox-group': 'checkbox',
  'descriptions-item': 'descriptions',
  'dropdown-item': 'dropdown',
  'dropdown-menu': 'dropdown',
  'form-item': 'form',
  option: 'select',
  'radio-button': 'radio',
  'radio-group': 'radio',
  'tab-pane': 'tabs',
  'table-column': 'table',
}

function elementPlusComponent(name) {
  if (!/^El[A-Z]/.test(name)) return undefined

  let partial = name
    .slice(2)
    .replace(/([a-z0-9])([A-Z])/g, '$1-$2')
    .toLowerCase()
  partial = ELEMENT_PARENT[partial] || partial

  return {
    name,
    from: `element-plus/es/components/${partial}/index`,
    sideEffects: [`element-plus/es/components/${partial}/style/css`],
  }
}

// v-loading 的官方解析同样走 element-plus/es 根入口，会拖进整个库
function elementPlusDirective(name) {
  if (name !== 'Loading') return undefined

  return {
    name: 'ElLoadingDirective',
    from: 'element-plus/es/components/loading/index',
    sideEffects: ['element-plus/es/components/loading/style/css'],
  }
}

export default defineConfig({
  define: {
    __PANEL_VERSION__: JSON.stringify(panelVersion),
  },
  plugins: [
    vue(),
    // Element Plus 按需引入：只把模板里真正用到的组件打进包里。
    // 函数式提示必须走组件子路径，resolver 的默认实现会从 element-plus/es
    // 根入口引入，等于把整个库重新打包进来。
    Components({
      resolvers: [
        { type: 'component', resolve: elementPlusComponent },
        { type: 'directive', resolve: elementPlusDirective },
        // 其余指令（Popover/InfiniteScroll）交给官方 resolver
        ElementPlusResolver(),
      ],
    }),
  ],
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
