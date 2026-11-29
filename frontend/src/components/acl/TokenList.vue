<template>
  <div class="token-field">
    <label v-if="label" class="token-label">{{ label }}</label>
    <div class="token-anchor">
      <div class="token-box" :class="{ focused, disabled }" @click="focusInput">
        <span v-for="value in modelValue" :key="value" class="token-chip">
          {{ value }}
          <button
            v-if="!disabled"
            type="button"
            class="token-x"
            :aria-label="t('移除', 'Remove')"
            @click.stop="remove(value)"
          >×</button>
        </span>
        <input
          ref="inputEl"
          v-model="query"
          class="token-input"
          :placeholder="modelValue.length ? '' : placeholder"
          :disabled="disabled"
          @focus="onFocus"
          @blur="onBlur"
          @input="onInput"
          @keydown.enter="onEnter"
          @keydown.delete="onBackspace"
          @keydown.esc="open = false"
        />
        <button
          v-if="!disabled && query.trim()"
          type="button"
          class="token-add"
          :title="t('添加', 'Add')"
          @mousedown.prevent
          @click="commit"
        >+</button>
      </div>
      <div v-if="showMenu" class="token-menu">
        <button
          v-for="option in filtered"
          :key="option"
          type="button"
          class="token-option"
          @mousedown.prevent
          @click="pick(option)"
        >{{ option }}</button>
      </div>
    </div>
    <div v-if="description" class="token-desc">{{ description }}</div>
    <div v-if="error" class="token-error">{{ error }}</div>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { t } from '../../i18n'

const props = defineProps({
  modelValue: { type: Array, default: () => [] },
  suggestions: { type: Array, default: () => [] },
  label: { type: String, default: '' },
  description: { type: String, default: '' },
  placeholder: { type: String, default: '' },
  error: { type: String, default: '' },
  disabled: { type: Boolean, default: false },
  // 入库前重写取值，例如给 ACL 目的地补默认端口 :*
  normalize: { type: Function, default: null },
})
const emit = defineEmits(['update:modelValue'])

const inputEl = ref(null)
const query = ref('')
const focused = ref(false)
const open = ref(false)

function prepare(value) {
  const text = String(value || '').trim()
  return props.normalize ? props.normalize(text) : text
}

const filtered = computed(() => {
  const q = query.value.trim().toLowerCase()
  const selected = new Set(props.modelValue.map(prepare))
  let list = props.suggestions.filter((item) => !selected.has(prepare(item)))
  if (q) list = list.filter((item) => item.toLowerCase().includes(q))
  return list.slice(0, 60)
})

const showMenu = computed(() => focused.value && open.value && !props.disabled && filtered.value.length > 0)

function focusInput() {
  if (props.disabled) return
  focused.value = true
  open.value = true
  inputEl.value && inputEl.value.focus()
}

// 有些输入法/移动端场景 focus 事件不一定先到，输入时也把候选面板打开。
function onInput() {
  focused.value = true
  open.value = true
}

function onFocus() {
  focused.value = true
  open.value = true
}

function onBlur() {
  focused.value = false
  open.value = false
}

function add(value) {
  const next = prepare(value)
  if (!next || props.modelValue.map(prepare).includes(next)) return
  emit('update:modelValue', [...props.modelValue, next])
}

// Enter 永远采纳输入框里的原文，避免和模糊匹配到的建议项串台。
function onEnter(e) {
  if (e.isComposing) return
  e.preventDefault()
  commit()
}

function commit() {
  if (query.value.trim()) add(query.value)
  query.value = ''
  open.value = true
}

function onBackspace(e) {
  if (query.value || !props.modelValue.length) return
  e.preventDefault()
  remove(props.modelValue[props.modelValue.length - 1])
}

function remove(value) {
  emit('update:modelValue', props.modelValue.filter((item) => item !== value))
}

function pick(value) {
  add(value)
  query.value = ''
  open.value = true
  focusInput()
}
</script>

<style scoped>
.token-field { display: flex; flex-direction: column; gap: 5px; }
.token-label { font-size: 13px; font-weight: 550; color: var(--text-2); }
.token-anchor { position: relative; }
.token-box {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
  min-height: 32px;
  padding: 3px 6px;
  border: 1px solid var(--border-2);
  border-radius: 8px;
  background: var(--surface);
  cursor: text;
  transition: border-color 0.15s ease, box-shadow 0.15s ease;
}
.token-box.focused {
  border-color: var(--primary);
  box-shadow: 0 0 0 1px color-mix(in srgb, var(--primary) 30%, transparent);
}
.token-box.disabled { background: var(--surface-2); cursor: not-allowed; }
.token-chip {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  height: 22px;
  padding: 0 3px 0 7px;
  border-radius: 5px;
  background: color-mix(in srgb, var(--primary) 12%, var(--surface-2));
  color: var(--text);
  font-family: Menlo, Monaco, Consolas, "Liberation Mono", monospace;
  font-size: 11.5px;
  line-height: 1;
  white-space: nowrap;
}
.token-x {
  border: 0;
  background: none;
  padding: 0 2px;
  margin: 0;
  color: var(--text-3);
  font-size: 13px;
  line-height: 1;
  cursor: pointer;
}
.token-x:hover { color: var(--danger); }
.token-input {
  flex: 1 1 80px;
  min-width: 80px;
  height: 22px;
  border: 0;
  outline: 0;
  padding: 0 2px;
  background: transparent;
  color: var(--text);
  font-size: 13px;
}
.token-input::placeholder { color: var(--text-3); }
.token-add {
  flex: none;
  width: 22px;
  height: 22px;
  border: 0;
  border-radius: 5px;
  background: var(--primary);
  color: #fff;
  font-size: 15px;
  line-height: 1;
  cursor: pointer;
}
.token-menu {
  position: absolute;
  top: calc(100% + 4px);
  left: 0;
  right: 0;
  z-index: 20;
  max-height: 220px;
  overflow-y: auto;
  padding: 4px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--surface);
  box-shadow: 0 10px 28px rgba(0, 21, 41, 0.14);
}
html.dark .token-menu { box-shadow: 0 10px 28px rgba(0, 0, 0, 0.45); }
.token-option {
  display: block;
  width: 100%;
  border: 0;
  border-radius: 5px;
  background: none;
  padding: 6px 9px;
  color: var(--text-2);
  font-family: Menlo, Monaco, Consolas, "Liberation Mono", monospace;
  font-size: 12px;
  text-align: left;
  cursor: pointer;
}
.token-option:hover { background: var(--surface-2); color: var(--text); }
.token-desc { font-size: 12px; line-height: 1.5; color: var(--text-3); }
.token-error { font-size: 12px; line-height: 1.5; color: var(--danger); }

@media (max-width: 600px) {
  .token-input { font-size: 16px; }
}
</style>
