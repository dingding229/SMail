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
  'inline-images': [files: File[]];
  'keyboard-change': [open: boolean];
}>();

const editorRef = ref<HTMLElement | null>(null);
const keyboardOffset = ref(0);
const isDragging = ref(false);

const effectiveKeyboardOffset = computed(() =>
  props.forceKeyboardOffset > 0 ? props.forceKeyboardOffset : keyboardOffset.value,
);

watch(
  () => effectiveKeyboardOffset.value > 0,
  (open) => {
    emit('keyboard-change', open);
  },
  { immediate: true },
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

function splitImageFiles(files: File[]): { images: File[]; others: File[] } {
  const images: File[] = [];
  const others: File[] = [];
  for (const f of files) {
    if ((f.type || '').toLowerCase().startsWith('image/')) {
      images.push(f);
    } else {
      others.push(f);
    }
  }
  return { images, others };
}

function insertInlineImage(previewUrl: string, alt: string, contentId: string): void {
  if (!editorRef.value) return;
  editorRef.value.focus();
  const img = document.createElement('img');
  img.src = previewUrl;
  img.alt = alt || '内联图片';
  img.setAttribute('data-smail-cid', contentId);
  img.style.maxWidth = '100%';
  img.style.height = 'auto';
  const sel = window.getSelection();
  if (sel && sel.rangeCount > 0 && editorRef.value.contains(sel.anchorNode)) {
    const range = sel.getRangeAt(0);
    range.deleteContents();
    range.insertNode(img);
    range.setStartAfter(img);
    range.collapse(true);
    sel.removeAllRanges();
    sel.addRange(range);
  } else {
    editorRef.value.appendChild(img);
  }
  emitCurrentHtml();
}

defineExpose({ insertInlineImage });

function onPaste(e: ClipboardEvent): void {
  const files = Array.from(e.clipboardData?.files ?? []);
  if (files.length > 0) {
    e.preventDefault();
    const { images, others } = splitImageFiles(files);
    if (images.length > 0) emit('inline-images', images);
    if (others.length > 0) emit('paste-files', others);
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
    const { images, others } = splitImageFiles(files);
    if (images.length > 0) emit('inline-images', images);
    if (others.length > 0) emit('drop-files', others);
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
        <svg
          viewBox="0 0 24 24"
          width="16"
          height="16"
          fill="none"
          stroke="currentColor"
          stroke-width="2.2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="M6 4h8a4 4 0 0 1 4 4 4 4 0 0 1-4 4H6z" />
          <path d="M6 12h9a4 4 0 0 1 4 4 4 4 0 0 1-4 4H6z" />
        </svg>
      </button>
      <button
        type="button"
        class="tool-btn"
        title="斜体"
        aria-label="斜体"
        @mousedown.prevent="exec('italic')"
      >
        <svg
          viewBox="0 0 24 24"
          width="16"
          height="16"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <line x1="19" y1="4" x2="10" y2="4" />
          <line x1="14" y1="20" x2="5" y2="20" />
          <line x1="15" y1="4" x2="9" y2="20" />
        </svg>
      </button>
      <button
        type="button"
        class="tool-btn"
        title="下划线"
        aria-label="下划线"
        @mousedown.prevent="exec('underline')"
      >
        <svg
          viewBox="0 0 24 24"
          width="16"
          height="16"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="M6 3v7a6 6 0 0 0 6 6 6 6 0 0 0 6-6V3" />
          <line x1="4" y1="21" x2="20" y2="21" />
        </svg>
      </button>
      <span class="tool-sep" aria-hidden="true" />
      <button
        type="button"
        class="tool-btn"
        title="无序列表"
        aria-label="无序列表"
        @mousedown.prevent="exec('insertUnorderedList')"
      >
        <svg
          viewBox="0 0 24 24"
          width="16"
          height="16"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <line x1="9" y1="6" x2="20" y2="6" />
          <line x1="9" y1="12" x2="20" y2="12" />
          <line x1="9" y1="18" x2="20" y2="18" />
          <circle cx="4.5" cy="6" r="1" fill="currentColor" />
          <circle cx="4.5" cy="12" r="1" fill="currentColor" />
          <circle cx="4.5" cy="18" r="1" fill="currentColor" />
        </svg>
      </button>
      <button
        type="button"
        class="tool-btn"
        title="有序列表"
        aria-label="有序列表"
        @mousedown.prevent="exec('insertOrderedList')"
      >
        <svg
          viewBox="0 0 24 24"
          width="16"
          height="16"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <line x1="10" y1="6" x2="21" y2="6" />
          <line x1="10" y1="12" x2="21" y2="12" />
          <line x1="10" y1="18" x2="21" y2="18" />
          <path d="M4 6h1v4" />
          <path d="M4 10h2" />
          <path d="M6 18H4c0-1 2-2 2-3s-1-1.5-2-1" />
        </svg>
      </button>
      <button
        type="button"
        class="tool-btn"
        title="引用"
        aria-label="引用"
        @mousedown.prevent="exec('formatBlock', 'blockquote')"
      >
        <svg
          viewBox="0 0 24 24"
          width="16"
          height="16"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path
            d="M3 21c3 0 7-1 7-8V5c0-1.25-.756-2.017-2-2H4c-1.25 0-2 .75-2 1.972V11c0 1.25.75 2 2 2 1 0 1 0 1 1v1c0 1-1 2-2 2s-1 .008-1 1.031V20c0 1 0 1 1 1z"
          />
          <path
            d="M15 21c3 0 7-1 7-8V5c0-1.25-.757-2.017-2-2h-4c-1.25 0-2 .75-2 1.972V11c0 1.25.75 2 2 2h.75c0 2.25.25 4-2.75 4v3c0 1 0 1 1 1z"
          />
        </svg>
      </button>
      <button
        type="button"
        class="tool-btn"
        title="插入链接"
        aria-label="插入链接"
        @mousedown.prevent="insertLink"
      >
        <svg
          viewBox="0 0 24 24"
          width="16"
          height="16"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
          <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
        </svg>
      </button>
      <button
        type="button"
        class="tool-btn"
        title="清除格式"
        aria-label="清除格式"
        @mousedown.prevent="exec('removeFormat')"
      >
        <svg
          viewBox="0 0 24 24"
          width="16"
          height="16"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="M4 7V4h16v3" />
          <path d="M5 20h6" />
          <path d="M13 4 8 20" />
          <path d="m15 15 6 6" />
          <path d="m21 15-6 6" />
        </svg>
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
  flex-wrap: nowrap;
  overflow-x: auto;
  scrollbar-width: none;
}

.editor-toolbar::-webkit-scrollbar {
  display: none;
}

.tool-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 34px;
  height: 34px;
  border-radius: var(--radius-sm);
  color: var(--color-text-secondary);
}

.tool-btn:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.tool-sep {
  width: 1px;
  height: 16px;
  flex-shrink: 0;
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
  word-break: break-word;
}

.editor-body:focus:not(:focus-visible) {
  outline: none;
}

.editor-body:empty::before {
  content: attr(data-placeholder);
  color: var(--color-text-tertiary);
  pointer-events: none;
}

@media (max-width: 767px) {
  .editor-toolbar {
    padding: 4px 10px;
    gap: 2px;
  }

  .tool-btn {
    width: 40px;
    height: 40px;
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
