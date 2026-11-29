import { createApp } from 'vue'
// 组件按需引入由 vite 插件自动完成；保留全量样式表，函数式提示（ElMessage
// 等）和 v-loading 的样式都从这里来，体积经 gzip 后只有几十 KB。
import 'element-plus/dist/index.css'
import 'element-plus/theme-chalk/dark/css-vars.css'
import { panelIcons } from './icons'
import App from './App.vue'
import router from './router'
import './i18n'
import './theme'
import './style.css'

const app = createApp(App)
for (const [key, component] of Object.entries(panelIcons)) {
  app.component(key, component)
}
app.use(router)
app.mount('#app')
setTimeout(() => sessionStorage.removeItem('hs-chunk-reload'), 5000)
