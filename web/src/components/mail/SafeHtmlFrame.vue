<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import {
  applySmartDarkToDocument,
  measureFrameDocumentHeight,
  setupQuoteFoldingInDocument,
} from '@/utils/reader';

const props = withDefaults(
  defineProps<{
    html: string;
    darkSmart?: boolean;
    darkOriginal?: boolean;
  }>(),
  {
    darkSmart: false,
    darkOriginal: false,
  },
);

let frameSeq = 0;
function nextFrameKey(): string {
  frameSeq += 1;
  return `smail-frame-${frameSeq}`;
}

const iframeRef = ref<HTMLIFrameElement | null>(null);
const frameKey = ref(nextFrameKey());
const measuredHeight = ref(240);

let resizeObserver: ResizeObserver | null = null;
let rafId = 0;
let imgCleanup: Array<() => void> = [];

function cleanupObservers(): void {
  if (rafId && typeof window !== 'undefined' && typeof window.cancelAnimationFrame === 'function') {
    window.cancelAnimationFrame(rafId);
  }
  rafId = 0;
  resizeObserver?.disconnect();
  resizeObserver = null;
  for (const off of imgCleanup) {
    off();
  }
  imgCleanup = [];
}

const cspOrigin = computed(() => {
  if (
    typeof window !== 'undefined' &&
    window.location?.origin &&
    window.location.origin !== 'null'
  ) {
    return window.location.origin;
  }
  return 'http://localhost';
});

watch(
  () => [props.html, props.darkSmart] as const,
  () => {
    cleanupObservers();
    frameKey.value = nextFrameKey();
    measuredHeight.value = 240;
  },
);

const srcdoc = computed(() => {
  // 无任何脚本：sandbox 不含 allow-scripts，CSP 不含 script-src
  const csp = `default-src 'none'; style-src 'unsafe-inline'; img-src ${cspOrigin.value} data: cid: blob:; font-src data:`;
  const baseBg = props.darkSmart ? '#151A23' : '#ffffff';
  const baseFg = props.darkSmart ? '#E2E8F0' : '#111827';
  const linkColor = props.darkSmart ? '#60A5FA' : '#2563eb';
  const preBg = props.darkSmart ? '#1C2330' : '#f4f5f7';
  const quoteBtnBg = props.darkSmart ? '#1E2533' : '#f1f3f6';
  const quoteBtnBorder = props.darkSmart ? '#2A3345' : '#dcdfe5';
  const colorScheme = props.darkSmart ? 'dark' : 'light';

  const trailingOverride =
    '<style>html:root,html:root>body{height:auto!important;min-height:0!important;max-height:none!important}</style>';

  return `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="${csp}"><meta name="referrer" content="no-referrer"><base target="_blank"><style>:root{color-scheme:${colorScheme}}html{margin:0;padding:0;height:auto!important;background:${baseBg}}body{margin:0;padding:0;display:flow-root;height:auto!important;overflow-x:auto;overflow-y:hidden;font-family:-apple-system,BlinkMacSystemFont,"SF Pro Text","PingFang SC","Microsoft YaHei",sans-serif;font-size:15px;line-height:1.68;color:${baseFg};background:${baseBg};word-break:break-word}img{max-width:100%;height:auto}table{max-width:100%}a{color:${linkColor}}pre{overflow:auto;background:${preBg};padding:10px;border-radius:6px}p:first-child,h1:first-child,h2:first-child,h3:first-child{margin-top:0}p:last-child,ul:last-child,ol:last-child{margin-bottom:0}.smail-quote-wrap{margin-top:10px}.smail-quote-toggle{display:inline-flex;align-items:center;justify-content:center;min-width:34px;height:22px;padding:0 8px;border-radius:9999px;border:1px solid ${quoteBtnBorder};background:${quoteBtnBg};color:${baseFg};font-size:13px;line-height:1;cursor:pointer}.smail-quote-body{margin-top:8px}</style></head><body>${props.html}${trailingOverride}</body></html>`;
});

function measureHeight(): void {
  const iframe = iframeRef.value;
  if (!iframe) return;
  try {
    const doc = iframe.contentDocument;
    if (!doc) return;
    measuredHeight.value = measureFrameDocumentHeight(doc);
  } catch {
    // 忽略受限访问
  }
}

function scheduleMeasure(): void {
  if (typeof window !== 'undefined' && typeof window.requestAnimationFrame === 'function') {
    if (rafId) window.cancelAnimationFrame(rafId);
    rafId = window.requestAnimationFrame(() => {
      rafId = 0;
      measureHeight();
    });
  } else {
    measureHeight();
  }
}

function onFrameLoad(): void {
  cleanupObservers();
  const iframe = iframeRef.value;
  if (!iframe) return;
  try {
    const doc = iframe.contentDocument;
    if (!doc) return;

    setupQuoteFoldingInDocument(doc, scheduleMeasure);
    if (props.darkSmart) {
      applySmartDarkToDocument(doc);
    }
    measureHeight();

    if (doc.body && typeof ResizeObserver !== 'undefined') {
      resizeObserver = new ResizeObserver(() => {
        scheduleMeasure();
      });
      resizeObserver.observe(doc.body);
    }

    const imgs = doc.querySelectorAll('img');
    for (let i = 0; i < imgs.length; i += 1) {
      const img = imgs[i];
      if (!img || img.complete) continue;
      const handler = () => scheduleMeasure();
      img.addEventListener('load', handler);
      img.addEventListener('error', handler);
      imgCleanup.push(() => {
        img.removeEventListener('load', handler);
        img.removeEventListener('error', handler);
      });
    }
  } catch {
    // 忽略受限访问
  }
}

onBeforeUnmount(() => {
  cleanupObservers();
});
</script>

<template>
  <div
    :class="['safe-html-wrap', { 'is-original-paper': darkOriginal, 'is-smart-dark': darkSmart }]"
    data-testid="safe-html-wrap"
  >
    <iframe
      :key="frameKey"
      ref="iframeRef"
      class="safe-html-frame"
      sandbox="allow-same-origin allow-popups allow-popups-to-escape-sandbox"
      :srcdoc="srcdoc"
      :style="{ height: `${measuredHeight}px` }"
      title="邮件正文"
      referrerpolicy="no-referrer"
      scrolling="no"
      @load="onFrameLoad"
    />
  </div>
</template>

<style scoped>
.safe-html-wrap {
  width: 100%;
  overflow: hidden;
}

.safe-html-wrap.is-original-paper {
  background: #ffffff;
  color: #111827;
  padding: 12px;
  border-radius: var(--radius-md);
}

.safe-html-frame {
  display: block;
  width: 100%;
  border: 0;
  background: transparent;
}
</style>
