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
    <el-popover placement="bottom-end" :width="248" trigger="click">
      <template #reference>
        <button class="ctrl" type="button" :aria-label="t('外观主题', 'Theme')">
          <el-icon><Brush /></el-icon>
        </button>
      </template>
      <div class="ui-theme-grid">
        <button
          v-for="(v, k) in UI_THEMES"
          :key="k"
          type="button"
          class="ui-theme"
          :class="{ active: theme.ui === k }"
          @click="setUi(k)"
        >
          <span class="ui-swatch" :style="{ background: v.preview }"></span>
          <span class="ui-name">{{ t(v.zh, v.en) }}</span>
        </button>
      </div>
      <div class="accent-tip">{{ t('外观主题', 'Theme') }}</div>
    </el-popover>
  </div>
</template>

<script setup>
import { t, toggleLang, isEn } from '../i18n'
import { theme, toggleTheme, setUi, UI_THEMES } from '../theme'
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

.ui-theme-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
}
.ui-theme {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  padding: 7px 9px;
  border: 1px solid var(--border);
  border-radius: 9px;
  background: var(--surface);
  color: var(--text-2);
  font-family: inherit;
  font-size: 12.5px;
  cursor: pointer;
  transition: border-color 0.15s ease, background 0.15s ease, color 0.15s ease;
}
.ui-theme:hover { border-color: var(--primary); color: var(--text); }
.ui-theme.active {
  border-color: var(--primary);
  background: var(--el-color-primary-light-9);
  color: var(--primary);
}
.ui-swatch {
  width: 22px;
  height: 22px;
  flex-shrink: 0;
  border-radius: 6px;
  box-shadow: inset 0 0 0 1px rgba(0, 0, 0, 0.08);
}
.ui-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.accent-tip {
  margin-top: 10px;
  text-align: center;
  color: var(--text-3);
  font-size: 12px;
}
</style>
