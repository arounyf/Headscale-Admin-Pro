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
  </div>
</template>

<script setup>
import { t, toggleLang, isEn } from '../i18n'
import { theme, toggleTheme } from '../theme'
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
</style>
