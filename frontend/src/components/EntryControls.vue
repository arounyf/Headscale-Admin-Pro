<template>
  <div class="entry-controls">
    <el-tooltip :content="t(theme.dark ? '切换到日间模式' : '切换到夜间模式', theme.dark ? 'Switch to light mode' : 'Switch to dark mode')" placement="bottom">
      <button class="ctrl" type="button" @click="toggleTheme">
        <el-icon><Sunny v-if="theme.dark" /><Moon v-else /></el-icon>
      </button>
    </el-tooltip>
    <el-tooltip :content="t('切换语言', 'Switch language')" placement="bottom">
      <button class="ctrl lang" type="button" @click="toggleLang">{{ isEn ? '中' : 'EN' }}</button>
    </el-tooltip>
    <el-popover placement="bottom-end" :width="216" trigger="click">
      <template #reference>
        <button class="ctrl" type="button" :aria-label="t('主题色', 'Accent color')">
          <el-icon><Brush /></el-icon>
        </button>
      </template>
      <div class="accent-grid">
        <button
          v-for="(v, k) in ACCENTS"
          :key="k"
          type="button"
          class="accent-dot"
          :class="{ active: theme.accent === k }"
          :style="{ background: v.base }"
          :title="t(v.zh, v.en)"
          @click="setAccent(k)"
        ></button>
      </div>
      <div class="accent-tip">{{ t('主题色', 'Accent color') }}</div>
    </el-popover>
  </div>
</template>

<script setup>
import { t, toggleLang, isEn } from '../i18n'
import { theme, toggleTheme, setAccent, ACCENTS } from '../theme'
</script>

<style scoped>
.entry-controls {
  position: fixed;
  top: 18px;
  right: 22px;
  display: flex;
  align-items: center;
  gap: 8px;
  z-index: 20;
}
.ctrl {
  width: 34px;
  height: 34px;
  display: flex;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--surface);
  color: var(--text-2);
  font-family: inherit;
  font-size: 16px;
  cursor: pointer;
  box-shadow: var(--shadow-sm);
  transition: border-color 0.16s, color 0.16s, background 0.16s, transform 0.16s;
}
.ctrl:hover {
  border-color: var(--el-color-primary-light-5);
  background: var(--surface-2);
  color: var(--primary);
  transform: translateY(-1px);
}
.ctrl.lang { font-size: 12px; font-weight: 600; }

.accent-grid {
  display: grid;
  grid-template-columns: repeat(6, 1fr);
  gap: 10px;
  padding: 2px;
}
.accent-dot {
  width: 26px;
  height: 26px;
  padding: 0;
  border: 2px solid transparent;
  border-radius: 50%;
  cursor: pointer;
  transition: transform 0.15s ease, box-shadow 0.15s ease;
}
.accent-dot:hover { transform: scale(1.12); }
.accent-dot.active {
  border-color: var(--surface);
  box-shadow: 0 0 0 2px var(--text-2);
}
.accent-tip {
  margin-top: 10px;
  text-align: center;
  color: var(--text-3);
  font-size: 12px;
}
</style>
