<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { sanitizePastedHtml } from '@/utils/compose';

const props = withDefaults(
  defineProps<{
    modelValue: string;
    placeholder?: string;
    forceKeyboardOffset?: number;
  }>(),
  {
    placeholder: '请输入邮件正文…',
    forceKeyboardOffset: 0,
  },
);

const emit = defineEmits<{
  'update:modelValue': [value: string];
  'paste-files': [files: File[]];
  'drop-files': [files: File[]];
}>();

const editorRef = ref<HTMLElement | null>(null);
const keyboardOffset = ref(0);
const isDragging = ref(false);

const effectiveKeyboardOffset = computed(() =>
  props.forceKeyboardOffset > 0 ? props.forceKeyboardOffset : keyboardOffset.value,
);

function syncFromProps(html: string): void {
  if (!editorRef.value) return;
  if (editorRef.value.innerHTML !== html) {
    editorRef.value.innerHTML = html;
  }
}

watch(
  () => props.modelValue,
  (val) => {
    syncFromProps(val);
  },
);

function emitCurrentHtml(): void {
  if (!editorRef.value) return;
  emit('update:modelValue', editorRef.value.innerHTML);
}

function exec(command: string, value?: string): void {
  editorRef.value?.focus();
  document.execCommand(command, false, value);
  emitCurrentHtml();
}

function insertLink(): void {
  const url = window.prompt('请输入链接地址（https://...）', 'https://');
  if (url && /^https?:\/\/|^mailto:/i.test(url.trim())) {
    exec('createLink', url.trim());
  }
}

function onPaste(e: ClipboardEvent): void {
  const files = Array.from(e.clipboardData?.files ?? []);
  if (files.length > 0) {
    e.preventDefault();
    emit('paste-files', files);
    return;
  }
  const html = e.clipboardData?.getData('text/html');
  if (html) {
    e.preventDefault();
    const clean = sanitizePastedHtml(html);
    document.execCommand('insertHTML', false, clean);
    emitCurrentHtml();
  }
}

function onDrop(e: DragEvent): void {
  isDragging.value = false;
  const files = Array.from(e.dataTransfer?.files ?? []);
  if (files.length > 0) {
    e.preventDefault();
    emit('drop-files', files);
  }
}

function updateViewport(): void {
  if (typeof window === 'undefined' || !window.visualViewport) return;
  const vv = window.visualViewport;
  const offset = Math.max(0, Math.round(window.innerHeight - vv.height - vv.offsetTop));
  keyboardOffset.value = offset > 80 ? offset : 0;
}

onMounted(() => {
  syncFromProps(props.modelValue);
  if (typeof window !== 'undefined' && window.visualViewport) {
    window.visualViewport.addEventListener('resize', updateViewport);
    window.visualViewport.addEventListener('scroll', updateViewport);
    updateViewport();
  }
});

onBeforeUnmount(() => {
  if (typeof window !== 'undefined' && window.visualViewport) {
    window.visualViewport.removeEventListener('resize', updateViewport);
    window.visualViewport.removeEventListener('scroll', updateViewport);
  }
});
</script>

<template>
  <div
    :class="['editor-shell', { 'is-dragging': isDragging }]"
    @dragover.prevent="isDragging = true"
    @dragleave="isDragging = false"
    @drop="onDrop"
  >
    <div
      :class="['editor-toolbar', { 'is-keyboard-sticky': effectiveKeyboardOffset > 0 }]"
      :style="effectiveKeyboardOffset > 0 ? { bottom: `${effectiveKeyboardOffset}px` } : undefined"
      role="toolbar"
      aria-label="富文本格式工具栏"
    >
      <button
        type="button"
        class="tool-btn"
        title="加粗"
        aria-label="加粗"
        @mousedown.prevent="exec('bold')"
      >
        <strong>B</strong>
      </button>
      <button
        type="button"
        class="tool-btn"
        title="斜体"
        aria-label="斜体"
        @mousedown.prevent="exec('italic')"
      >
        <em>I</em>
      </button>
      <button
        type="button"
        class="tool-btn"
        title="下划线"
        aria-label="下划线"
        @mousedown.prevent="exec('underline')"
      >
        <span style="text-decoration: underline">U</span>
      </button>
      <span class="tool-sep" aria-hidden="true" />
      <button
        type="button"
        class="tool-btn"
        title="无序列表"
        aria-label="无序列表"
        @mousedown.prevent="exec('insertUnorderedList')"
      >
        • 列表
      </button>
      <button
        type="button"
        class="tool-btn"
        title="有序列表"
        aria-label="有序列表"
        @mousedown.prevent="exec('insertOrderedList')"
      >
        1. 列表
      </button>
      <button
        type="button"
        class="tool-btn"
        title="引用"
        aria-label="引用"
        @mousedown.prevent="exec('formatBlock', 'blockquote')"
      >
        引用
      </button>
      <button
        type="button"
        class="tool-btn"
        title="插入链接"
        aria-label="插入链接"
        @mousedown.prevent="insertLink"
      >
        链接
      </button>
      <button
        type="button"
        class="tool-btn"
        title="清除格式"
        aria-label="清除格式"
        @mousedown.prevent="exec('removeFormat')"
      >
        清除
      </button>
    </div>

    <div
      ref="editorRef"
      class="editor-body"
      contenteditable="true"
      role="textbox"
      aria-multiline="true"
      aria-label="邮件正文"
      :data-placeholder="placeholder"
      @input="emitCurrentHtml"
      @paste="onPaste"
    />
  </div>
</template>

<style scoped>
.editor-shell {
  display: flex;
  flex-direction: column;
  flex: 1;
}

.editor-shell.is-dragging {
  outline: 2px dashed var(--color-brand);
  outline-offset: -4px;
}

.editor-toolbar {
  padding: 6px 14px;
  background: var(--color-bg-surface-subtle);
  border-bottom: 1px solid var(--color-border-subtle);
  display: flex;
  align-items: center;
  gap: 4px;
  flex-wrap: wrap;
}

.tool-btn {
  min-height: 32px;
  min-width: 32px;
  padding: 0 8px;
  border-radius: var(--radius-sm);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.tool-btn:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.tool-sep {
  width: 1px;
  height: 16px;
  background: var(--color-border-default);
  margin: 0 4px;
}

.editor-body {
  min-height: 240px;
  flex: 1;
  padding: 16px 18px;
  font-size: var(--text-md);
  line-height: var(--leading-relaxed);
  color: var(--color-text-primary);
  outline: none;
  word-break: break-word;
}

.editor-body:empty::before {
  content: attr(data-placeholder);
  color: var(--color-text-tertiary);
  pointer-events: none;
}

@media (max-width: 767px) {
  .tool-btn {
    min-height: var(--touch-target);
    min-width: var(--touch-target);
  }

  .editor-toolbar.is-keyboard-sticky {
    position: fixed;
    left: 0;
    right: 0;
    z-index: var(--z-modal);
    border-top: 1px solid var(--color-border-default);
    border-bottom: 1px solid var(--color-border-default);
    background: var(--color-bg-surface);
    box-shadow: var(--shadow-md);
    flex-wrap: nowrap;
    overflow-x: auto;
  }

  .editor-body {
    min-height: 200px;
    padding: 14px;
  }
}
</style>
