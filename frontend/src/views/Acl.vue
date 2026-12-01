<template>
  <div class="page-card acl-page">
    <div class="page-header acl-header">
      <div>
        <span class="page-title">{{ t('ACL 策略编辑器', 'ACL policy editor') }}</span>
        <div class="page-sub">
          {{ t('可视化编辑或直接编辑 HuJSON · 保存后立即生效', 'Edit visually or as HuJSON · applies immediately on save') }}
          <el-tag v-if="dirty" type="warning" size="small" effect="plain" class="dirty-tag">{{ t('未保存', 'Unsaved') }}</el-tag>
        </div>
      </div>
      <div class="acl-toolbar">
        <el-button :icon="Refresh" @click="reload">{{ t('重新读取', 'Reload') }}</el-button>
        <el-button @click="format">{{ t('格式化', 'Format') }}</el-button>
        <el-button :disabled="!dirty" @click="discard">{{ t('放弃修改', 'Discard') }}</el-button>
        <el-button type="primary" :loading="saving" :disabled="!dirty || !parsed.ok" @click="save">{{ t('保存', 'Save') }}</el-button>
      </div>
    </div>

    <el-tabs v-model="tab" v-loading="loading" class="acl-tabs">
      <el-tab-pane name="rules">
        <template #label>
          <span class="tab-label"><el-icon><Lock /></el-icon>{{ t('规则', 'Rules') }}</span>
        </template>
        <div v-if="!parsed.ok" class="acl-blocked">
          <el-alert type="error" :closable="false" show-icon :title="t('策略无法解析', 'The policy could not be parsed')" :description="parseErrorText" />
          <el-button type="primary" plain @click="tab = 'source'">{{ t('去源码修正', 'Fix in source') }}</el-button>
        </div>
        <PolicyEditor
          v-else
          section="rules"
          :policy="parsed.policy"
          :users="users"
          :nodes="nodes"
          :has-comments="parsed.hasComments"
          @change="applyPolicy"
        />
      </el-tab-pane>

      <el-tab-pane name="groups">
        <template #label>
          <span class="tab-label"><el-icon><CollectionTag /></el-icon>{{ t('分组与标签', 'Groups & tags') }}</span>
        </template>
        <div v-if="!parsed.ok" class="acl-blocked">
          <el-alert type="error" :closable="false" show-icon :title="t('策略无法解析', 'The policy could not be parsed')" :description="parseErrorText" />
          <el-button type="primary" plain @click="tab = 'source'">{{ t('去源码修正', 'Fix in source') }}</el-button>
        </div>
        <PolicyEditor
          v-else
          section="groups"
          :policy="parsed.policy"
          :users="users"
          :nodes="nodes"
          :has-comments="parsed.hasComments"
          @change="applyPolicy"
        />
      </el-tab-pane>

      <el-tab-pane name="source">
        <template #label>
          <span class="tab-label"><el-icon><EditPen /></el-icon>{{ t('源码', 'Source') }}</span>
        </template>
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
      </el-tab-pane>

      <el-tab-pane name="diff">
        <template #label>
          <span class="tab-label"><el-icon><View /></el-icon>{{ t('变更预览', 'Preview changes') }}</span>
        </template>
        <AclDiff :old-text="saved" :new-text="acl" />
      </el-tab-pane>
    </el-tabs>

    <div class="acl-hint">
      {{ t('策略以 headscale 为准，保存后立即生效。支持 // 与 /* */ 注释；可视化编辑和「格式化」会重新生成文本，注释会丢失、排版会统一。', 'The policy is managed by headscale and applies immediately after saving. // and /* */ comments are supported, but visual edits and Format regenerate the text, dropping comments and normalizing formatting.') }}
    </div>
  </div>
</template>

<script setup>
import { ElMessage } from 'element-plus/es/components/message/index'
import { ElMessageBox } from 'element-plus/es/components/message-box/index'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { CollectionTag, EditPen, Lock, Refresh, View } from '@element-plus/icons-vue'
import AclDiff from '../components/acl/AclDiff.vue'
import PolicyEditor from '../components/acl/PolicyEditor.vue'
import { Compartment, EditorState } from '@codemirror/state'
import { EditorView, keymap } from '@codemirror/view'
import { HighlightStyle, syntaxHighlighting } from '@codemirror/language'
import { diagnosticCount, linter } from '@codemirror/lint'
import { tags } from '@lezer/highlight'
import { basicSetup } from 'codemirror'
import { json5, json5ParseLinter } from 'codemirror-json5'
import api, { ok } from '../api'
import { formatPolicy, parsePolicy, serializePolicy } from '../aclPolicy'
import { t, apiMsg, okCancel } from '../i18n'
import { theme } from '../theme'

const acl = ref('')
const saved = ref('')
const loading = ref(true)
const saving = ref(false)
const errors = ref(0)
const posLine = ref(1)
const posCol = ref(1)
const tab = ref('rules')
const users = ref([])
const nodes = ref([])
const posText = computed(() => t('第 {line} 行，第 {col} 列', 'Line {line}, column {col}', { line: posLine.value, col: posCol.value }))
const editorEl = ref(null)

const parsed = computed(() => parsePolicy(acl.value))
const dirty = computed(() => acl.value !== saved.value)
const parseErrorText = computed(() => {
  const result = parsed.value
  if (result.ok) return ''
  if (result.code === 'not-object') return t('策略必须是一个 JSON 对象。', 'The policy must be a JSON object.')
  return t('语法错误：{error}', 'Syntax error: {error}', { error: result.error })
})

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
  '&': { backgroundColor: '#ffffff', color: '#2f3542', fontSize: '13px', height: '100%', position: 'relative', zIndex: '0' },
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
  // 当前行底色必须半透明：它画在选区图层之上，不透明会把同一行里的选区盖掉
  '.cm-activeLine': { backgroundColor: 'rgba(93, 135, 255, 0.06)' },
  '&.cm-focused': { outline: 'none' },
  '&.cm-focused .cm-cursor': { borderLeftColor: '#5d87ff' },
  '&.cm-focused .cm-selectionBackground, .cm-selectionBackground, .cm-content ::selection': {
    backgroundColor: 'rgba(93, 135, 255, 0.32) !important',
  },
  '.cm-foldPlaceholder': { backgroundColor: '#eef3ff', border: 'none', color: '#5d87ff' },
  '.cm-tooltip': { border: '1px solid #ebeef5', borderRadius: '8px', boxShadow: '0 6px 24px rgba(0,21,41,.08)' },
  '.cm-panels': { backgroundColor: '#fff', color: '#2f3542' },
}, { dark: false })

const darkEditorTheme = EditorView.theme({
  '&': { backgroundColor: '#151b26', color: '#c8d2e3', fontSize: '13px', height: '100%', position: 'relative', zIndex: '0' },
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
  '.cm-activeLine': { backgroundColor: 'rgba(126, 162, 255, 0.08)' },
  '&.cm-focused': { outline: 'none' },
  '&.cm-focused .cm-cursor': { borderLeftColor: '#7ea2ff' },
  '&.cm-focused .cm-selectionBackground, .cm-selectionBackground, .cm-content ::selection': {
    backgroundColor: 'rgba(93, 135, 255, 0.5) !important',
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
  // lint 结果是异步 dispatch 进来的，不只看 docChanged，否则错误数会一直停在旧值。
  syncStatus(update.state)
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

// 可视化编辑后把策略写回源码缓冲区，两个视图共用同一份文本。
function applyPolicy(policy) {
  setDoc(serializePolicy(policy))
}

// 切换标签时编辑器才第一次可见，重新量一下尺寸。
watch(tab, (name) => {
  if (name === 'source') nextTick(() => view && view.requestMeasure())
})

async function load() {
  loading.value = true
  try {
    const res = await api.getAcl()
    if (ok(res)) {
      const text = res.data || ''
      setDoc(text)
      saved.value = text
      if (!text.trim()) ElMessage.info(t('当前没有 ACL 策略，可直接创建后保存', 'No ACL policy yet; create one and save'))
      // 首屏：能解析就进可视化，解析不了就留在源码里修。
      if (!view) tab.value = parsePolicy(text).ok ? 'rules' : 'source'
    } else {
      ElMessage.error(apiMsg(res.msg, '加载失败', 'Failed to load'))
    }
  } finally {
    loading.value = false
  }
}

async function loadCatalogs() {
  try {
    const [userRes, nodeRes] = await Promise.all([
      api.users({ page: 1, limit: -1 }),
      api.nodes({ page: 1, limit: -1 }),
    ])
    if (ok(userRes)) {
      users.value = (userRes.data || []).map((row) => row.userName).filter(Boolean)
    }
    if (ok(nodeRes)) {
      nodes.value = nodeRes.data || []
    }
  } catch (e) { /* 建议项拿不到时不影响编辑 */ }
}

async function reload() {
  if (dirty.value) {
    try {
      await ElMessageBox.confirm(
        t('重新读取会丢弃当前未保存的修改，是否继续？', 'Reloading discards unsaved changes. Continue?'),
        t('提示', 'Notice'),
        { type: 'warning', ...okCancel() },
      )
    } catch (e) { return }
  }
  await load()
  await loadCatalogs()
}

async function discard() {
  if (!dirty.value) return
  try {
    await ElMessageBox.confirm(
      t('放弃所有未保存的修改？', 'Discard all unsaved changes?'),
      t('提示', 'Notice'),
      { type: 'warning', ...okCancel() },
    )
  } catch (e) { return }
  setDoc(saved.value)
}

async function format() {
  const text = acl.value
  if (!text.trim()) return

  const result = formatPolicy(text)
  if (!result.ok) {
    ElMessage.error(parseErrorText.value)
    return
  }

  if (text.includes('//') || text.includes('/*')) {
    try {
      await ElMessageBox.confirm(
        t('格式化会移除文件中的注释，是否继续？', 'Formatting removes comments from the file. Continue?'),
        t('提示', 'Notice'),
        { type: 'warning', ...okCancel() },
      )
    } catch (e) { return }
  }

  setDoc(result.value)
  ElMessage.success(t('已格式化', 'Formatted'))
}

async function save() {
  if (!acl.value.trim()) { ElMessage.warning(t('ACL 内容为空', 'ACL content is empty')); return }
  if (!parsed.value.ok) { ElMessage.warning(t('策略有语法错误，修正后才能保存', 'Fix the syntax errors before saving')); return }
  saving.value = true
  try {
    const res = await api.saveAcl(acl.value)
    if (ok(res)) {
      saved.value = acl.value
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
  loadCatalogs()
})

onBeforeUnmount(() => {
  if (view) {
    view.destroy()
    view = null
  }
})
</script>

<style scoped>
.acl-page { padding-bottom: 16px; }
.acl-header { align-items: flex-start; }
.dirty-tag { margin-left: 8px; vertical-align: 1px; }
.acl-toolbar { display: flex; flex-wrap: wrap; gap: 8px; justify-content: flex-end; }
.acl-toolbar .el-button + .el-button { margin-left: 0; }
.acl-tabs :deep(.el-tabs__header) { margin-bottom: 16px; }
.acl-tabs :deep(.el-tabs__item) { padding: 0 16px; font-size: 13px; }
.acl-tabs :deep(.el-tabs__item:first-child) { padding-left: 0; }
.tab-label { display: inline-flex; align-items: center; gap: 6px; }
.acl-blocked { display: flex; flex-direction: column; align-items: flex-start; gap: 14px; padding: 8px 0 24px; }
.acl-hint { margin-top: 14px; font-size: 12px; line-height: 1.6; color: var(--text-3); }

.editor-shell {
  border: 1px solid var(--border);
  border-radius: 12px;
  overflow: hidden;
  background: #fff;
}
.editor-host { height: calc(100vh - 390px); min-height: 380px; }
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
  .acl-header { flex-direction: column; gap: 12px; }
  .acl-toolbar { width: 100%; }
  .editor-host { height: calc(100dvh - 420px); min-height: 320px; }
  .editor-status { flex-wrap: wrap; gap: 6px 14px; }
  .editor-status .hint { margin-left: 0; flex-basis: 100%; }
}
@media (max-width: 600px) {
  .acl-toolbar .el-button { flex: 1 1 calc(50% - 4px); }
  .editor-host { height: calc(100dvh - 440px); min-height: 280px; }
  .editor-status .hint { display: none; }
  .acl-tabs :deep(.el-tabs__item) { padding: 0 10px; }
  .acl-tabs :deep(.el-tabs__item:first-child) { padding-left: 0; }
}
</style>
