<template>
  <div class="page-card acl-page">
    <div class="page-header">
      <div>
        <span class="page-title">{{ t('ACL 策略编辑器', 'ACL policy editor') }}</span>
        <div class="page-sub">{{ t('HuJSON 格式 · 保存后立即生效', 'HuJSON format · applies immediately on save') }}</div>
      </div>
      <div style="display: flex; gap: 8px">
        <el-button :icon="Refresh" @click="load">{{ t('重新读取', 'Reload') }}</el-button>
        <el-button @click="format">{{ t('格式化', 'Format') }}</el-button>
        <el-button type="primary" :loading="saving" @click="save">{{ t('保存', 'Save') }}</el-button>
      </div>
    </div>
    <el-alert type="info" :closable="false" show-icon style="margin-bottom: 12px"
      :title="t('策略以 headscale 为准，保存后立即生效。支持 // 与 /* */ 注释；「格式化」会移除注释。', 'Policy is managed by headscale and applies immediately after saving. Supports // and /* */ comments; Format removes comments.')" />
    <div class="editor-shell" :class="{ 'is-dark': theme.dark }">
      <div ref="editorEl" class="editor-host"></div>
      <div class="editor-status">
        <span :class="errors ? 'bad' : 'ok'">
          <i class="status-pill-dot"></i>
          {{ errors ? t('{n} 处语法错误', '{n} syntax errors', { n: errors }) : t('语法正确', 'Syntax OK') }}
        </span>
        <span class="pos">{{ posText }}</span>
        <span class="hint">{{ t('Ctrl/⌘ + F 搜索 · Ctrl/⌘ + Z 撤销 · Ctrl/⌘ + S 保存', 'Ctrl/⌘ + F search · Ctrl/⌘ + Z undo · Ctrl/⌘ + S save') }}</span>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ElMessage } from 'element-plus/es/components/message/index'
import { ElMessageBox } from 'element-plus/es/components/message-box/index'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Refresh } from '@element-plus/icons-vue'
import { Compartment, EditorState } from '@codemirror/state'
import { EditorView, keymap } from '@codemirror/view'
import { HighlightStyle, syntaxHighlighting } from '@codemirror/language'
import { diagnosticCount, linter } from '@codemirror/lint'
import { tags } from '@lezer/highlight'
import { basicSetup } from 'codemirror'
import { json5, json5ParseLinter } from 'codemirror-json5'
import JSON5 from 'json5'
import api, { ok } from '../api'
import { t, apiMsg, okCancel } from '../i18n'
import { theme } from '../theme'

const acl = ref('')
const saving = ref(false)
const errors = ref(0)
const posLine = ref(1)
const posCol = ref(1)
const posText = computed(() => t('第 {line} 行，第 {col} 列', 'Line {line}, column {col}', { line: posLine.value, col: posCol.value }))
const editorEl = ref(null)

let view = null

// 亮色语法高亮
const lightHighlight = HighlightStyle.define([
  { tag: tags.propertyName, color: '#3d5ee6' },
  { tag: [tags.string, tags.special(tags.string)], color: '#0f9d76' },
  { tag: tags.number, color: '#c25a00' },
  { tag: [tags.bool, tags.null], color: '#a24ad4' },
  { tag: tags.punctuation, color: '#6b7280' },
  { tag: tags.comment, color: '#9aa3b2', fontStyle: 'italic' },
  { tag: tags.invalid, color: '#f56c6c' },
])

// 暗色语法高亮：整体提亮，保证在深色背景上可读
const darkHighlight = HighlightStyle.define([
  { tag: tags.propertyName, color: '#7ea2ff' },
  { tag: [tags.string, tags.special(tags.string)], color: '#4fd1a5' },
  { tag: tags.number, color: '#f0a45b' },
  { tag: [tags.bool, tags.null], color: '#c792ea' },
  { tag: tags.punctuation, color: '#8792a6' },
  { tag: tags.comment, color: '#6b7a90', fontStyle: 'italic' },
  { tag: tags.invalid, color: '#ff7a7a' },
])

const lightEditorTheme = EditorView.theme({
  '&': { backgroundColor: '#ffffff', color: '#2f3542', fontSize: '13px', height: '100%' },
  '.cm-scroller': { fontFamily: 'Menlo, Monaco, Consolas, "Liberation Mono", monospace', lineHeight: '1.65' },
  '.cm-content': { padding: '14px 0', caretColor: '#5d87ff' },
  '.cm-gutters': {
    backgroundColor: '#f8f9fc',
    color: '#b1b5be',
    border: 'none',
    borderRight: '1px solid #eef0f4',
  },
  '.cm-lineNumbers .cm-gutterElement': { padding: '0 12px 0 16px' },
  '.cm-activeLineGutter': { backgroundColor: '#eef3ff', color: '#5d87ff' },
  '.cm-activeLine': { backgroundColor: '#f7f9ff' },
  '&.cm-focused': { outline: 'none' },
  '&.cm-focused .cm-cursor': { borderLeftColor: '#5d87ff' },
  '&.cm-focused .cm-selectionBackground, .cm-selectionBackground, .cm-content ::selection': {
    backgroundColor: '#dfe8ff !important',
  },
  '.cm-foldPlaceholder': { backgroundColor: '#eef3ff', border: 'none', color: '#5d87ff' },
  '.cm-tooltip': { border: '1px solid #ebeef5', borderRadius: '8px', boxShadow: '0 6px 24px rgba(0,21,41,.08)' },
  '.cm-panels': { backgroundColor: '#fff', color: '#2f3542' },
}, { dark: false })

const darkEditorTheme = EditorView.theme({
  '&': { backgroundColor: '#151b26', color: '#c8d2e3', fontSize: '13px', height: '100%' },
  '.cm-scroller': { fontFamily: 'Menlo, Monaco, Consolas, "Liberation Mono", monospace', lineHeight: '1.65' },
  '.cm-content': { padding: '14px 0', caretColor: '#7ea2ff' },
  '.cm-gutters': {
    backgroundColor: '#1a2230',
    color: '#5c6a80',
    border: 'none',
    borderRight: '1px solid #232d3d',
  },
  '.cm-lineNumbers .cm-gutterElement': { padding: '0 12px 0 16px' },
  '.cm-activeLineGutter': { backgroundColor: '#202b3d', color: '#8fb0ff' },
  '.cm-activeLine': { backgroundColor: '#1a2230' },
  '&.cm-focused': { outline: 'none' },
  '&.cm-focused .cm-cursor': { borderLeftColor: '#7ea2ff' },
  '&.cm-focused .cm-selectionBackground, .cm-selectionBackground, .cm-content ::selection': {
    backgroundColor: 'rgba(93,135,255,.25) !important',
  },
  '.cm-foldPlaceholder': { backgroundColor: '#202b3d', border: 'none', color: '#8fb0ff' },
  '.cm-tooltip': { border: '1px solid #2b3646', borderRadius: '8px', backgroundColor: '#1a2230', color: '#c8d2e3', boxShadow: '0 6px 24px rgba(0,0,0,.4)' },
  '.cm-tooltip.cm-tooltip-lint': { backgroundColor: '#1a2230' },
  '.cm-panels': { backgroundColor: '#1a2230', color: '#c8d2e3' },
  '.cm-panels.cm-panels-bottom': { borderTop: '1px solid #232d3d' },
  '.cm-searchMatch': { backgroundColor: 'rgba(93,135,255,.3)' },
  '.cm-searchMatch-selected': { backgroundColor: 'rgba(93,135,255,.5)' },
}, { dark: true })

// 用 Compartment 承载主题 + 语法高亮，切换夜间模式时直接重配置，不重建编辑器
const themeCompartment = new Compartment()

function themeExtensions(dark) {
  return [
    dark ? darkEditorTheme : lightEditorTheme,
    syntaxHighlighting(dark ? darkHighlight : lightHighlight),
  ]
}

const safeLinter = linter((v) => (v.state.doc.toString().trim() ? json5ParseLinter()(v) : []))

function syncStatus(state) {
  const head = state.selection.main.head
  const line = state.doc.lineAt(head)
  posLine.value = line.number
  posCol.value = head - line.from + 1
  errors.value = diagnosticCount(state)
}

const listener = EditorView.updateListener.of((update) => {
  if (update.docChanged) acl.value = update.state.doc.toString()
  if (update.docChanged || update.selectionSet) syncStatus(update.state)
})

const saveKey = keymap.of([{
  key: 'Mod-s',
  preventDefault: true,
  run: () => { save(); return true },
}])

function createEditor() {
  view = new EditorView({
    state: EditorState.create({
      doc: acl.value,
      extensions: [
        basicSetup,
        themeCompartment.of(themeExtensions(theme.dark)),
        json5(),
        safeLinter,
        saveKey,
        listener,
        EditorView.lineWrapping,
      ],
    }),
    parent: editorEl.value,
  })
  syncStatus(view.state)
}

function setDoc(text) {
  acl.value = text
  if (view) {
    view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: text } })
  }
}

async function load() {
  const res = await api.getAcl()
  if (ok(res)) {
    setDoc(res.data || '')
    if (!res.data) ElMessage.info(t('当前没有 ACL 策略，可直接输入后保存', 'No ACL policy yet; type one and save'))
  } else {
    ElMessage.error(apiMsg(res.msg, '加载失败', 'Failed to load'))
  }
}

async function format() {
  const text = acl.value
  if (!text.trim()) return

  if (text.includes('//') || text.includes('/*')) {
    try {
      await ElMessageBox.confirm(
        t('格式化会移除文件中的注释，是否继续？', 'Formatting removes comments from the file. Continue?'),
        t('提示', 'Notice'),
        { type: 'warning', ...okCancel() },
      )
    } catch (e) { return }
  }

  try {
    const obj = JSON5.parse(text)
    setDoc(JSON.stringify(obj, null, 2))
    ElMessage.success(t('已格式化', 'Formatted'))
  } catch (e) {
    ElMessage.error(t('语法错误：', 'Syntax error: ') + e.message)
  }
}

async function save() {
  if (!acl.value.trim()) { ElMessage.warning(t('ACL 内容为空', 'ACL content is empty')); return }
  saving.value = true
  try {
    const res = await api.saveAcl(acl.value)
    if (ok(res)) {
      ElMessage.success(t('保存成功，已生效', 'Saved and applied'))
    } else {
      ElMessage.error(apiMsg(res.msg, '保存失败', 'Failed to save'))
    }
  } finally {
    saving.value = false
  }
}

// 夜间模式切换时重配置编辑器主题与语法高亮
watch(() => theme.dark, (dark) => {
  if (view) view.dispatch({ effects: themeCompartment.reconfigure(themeExtensions(dark)) })
})

onMounted(async () => {
  await load()
  createEditor()
})

onBeforeUnmount(() => {
  view && view.destroy()
})
</script>

<style scoped>
.acl-page { padding-bottom: 16px; }
.editor-shell {
  border: 1px solid var(--border);
  border-radius: 12px;
  overflow: hidden;
  background: #fff;
}
.editor-host { height: calc(100vh - 330px); min-height: 460px; }
.editor-shell.is-dark { background: #151b26; }
.editor-shell.is-dark .editor-status {
  background: #151b26;
  border-top-color: #232d3d;
}
.editor-shell.is-dark .editor-status .ok { color: #3ddc97; }
.editor-shell.is-dark .editor-status .bad { color: #ff7a7a; }
.editor-status {
  display: flex;
  align-items: center;
  gap: 18px;
  padding: 8px 14px;
  border-top: 1px solid var(--border);
  background: #fafbfd;
  font-size: 12px;
  color: var(--text-3);
}
.editor-status .ok, .editor-status .bad { display: inline-flex; align-items: center; gap: 6px; }
.editor-status .ok { color: #12a06b; }
.editor-status .bad { color: #e45656; }
.status-pill-dot { width: 6px; height: 6px; border-radius: 50%; background: currentColor; display: inline-block; }
.editor-status .pos { color: var(--text-2); }
.editor-status .hint { margin-left: auto; }

@media (max-width: 900px) {
  .editor-host { height: calc(100dvh - 300px); min-height: 320px; }
  .editor-status { flex-wrap: wrap; gap: 6px 14px; }
  .editor-status .hint { margin-left: 0; flex-basis: 100%; }
}
@media (max-width: 600px) {
  .editor-host { height: calc(100dvh - 330px); min-height: 280px; }
  .editor-status .hint { display: none; }
  .acl-page :deep(.el-alert__title) { font-size: 12.5px; line-height: 1.5; }
}
</style>
