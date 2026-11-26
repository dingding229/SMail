<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { FRAME_MIN_HEIGHT, validateFrameHeightMessage } from '@/utils/reader';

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
function nextFrameId(): string {
  frameSeq += 1;
  return `smail-frame-${Date.now()}-${frameSeq}-${Math.random().toString(36).slice(2, 8)}`;
}

const iframeRef = ref<HTMLIFrameElement | null>(null);
const frameId = ref(nextFrameId());
const measuredHeight = ref(160);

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

const helperScriptPath = computed(() => `${cspOrigin.value}/frame-helper.js`);
const helperVersion =
  typeof __FRAME_HELPER_VERSION__ === 'string' ? __FRAME_HELPER_VERSION__ : 'dev';
const helperScriptUrl = computed(() => `${helperScriptPath.value}?v=${helperVersion}`);

const frameKey = computed(() => `${frameId.value}-${props.darkSmart ? 'dark' : 'light'}`);

watch(
  () => [props.html, props.darkSmart] as const,
  () => {
    frameId.value = nextFrameId();
    measuredHeight.value = 160;
  },
);

const srcdoc = computed(() => {
  const scriptUrl = helperScriptUrl.value;
  // script-src 仅允许这一条完整 URL，严禁 'unsafe-inline' 与 'unsafe-hashes'
  const csp = `default-src 'none'; script-src ${helperScriptPath.value}; img-src ${cspOrigin.value} data:; style-src 'unsafe-inline'`;
  const darkAttr = props.darkSmart ? '1' : '0';
  const baseBg = props.darkSmart ? '#151A23' : '#ffffff';
  const baseFg = props.darkSmart ? '#E2E8F0' : '#111827';
  const linkColor = props.darkSmart ? '#60A5FA' : '#2563eb';
  const preBg = props.darkSmart ? '#1C2330' : '#f4f5f7';
  const quoteBtnBg = props.darkSmart ? '#1E2533' : '#f1f3f6';
  const quoteBtnBorder = props.darkSmart ? '#2A3345' : '#dcdfe5';

  const closeScript = '</' + 'script>';
  const trailingOverride =
    '<style>html:root,html:root>body{height:auto!important;min-height:0!important;max-height:none!important}</style>';

  return `<!doctype html><html data-smail-frame-id="${frameId.value}" data-smail-dark="${darkAttr}"><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="${csp}"><base target="_blank"><style>html{margin:0;padding:0;height:auto!important;background:${baseBg}}body{margin:0;padding:0;display:flow-root;height:auto!important;overflow-x:auto;overflow-y:hidden;font-family:-apple-system,BlinkMacSystemFont,"SF Pro Text","PingFang SC","Microsoft YaHei",sans-serif;font-size:15px;line-height:1.68;color:${baseFg};background:${baseBg};word-break:break-word}img{max-width:100%;height:auto}table{max-width:100%}a{color:${linkColor}}pre{overflow:auto;background:${preBg};padding:10px;border-radius:6px}p:first-child,h1:first-child,h2:first-child,h3:first-child{margin-top:0}p:last-child,ul:last-child,ol:last-child{margin-bottom:0}.smail-quote-wrap{margin-top:10px}.smail-quote-toggle{display:inline-flex;align-items:center;justify-content:center;min-width:34px;height:22px;padding:0 8px;border-radius:9999px;border:1px solid ${quoteBtnBorder};background:${quoteBtnBg};color:${baseFg};font-size:13px;line-height:1;cursor:pointer}.smail-quote-body{margin-top:8px}</style><script src="${scriptUrl}" defer>${closeScript}</head><body>${props.html}${trailingOverride}</body></html>`;
});

function onMessage(ev: MessageEvent): void {
  const height = validateFrameHeightMessage(ev, iframeRef.value?.contentWindow, frameId.value);
  if (height !== null) {
    measuredHeight.value = Math.max(height, FRAME_MIN_HEIGHT);
  }
}

onMounted(() => {
  window.addEventListener('message', onMessage);
});

onBeforeUnmount(() => {
  window.removeEventListener('message', onMessage);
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
      sandbox="allow-scripts allow-popups allow-popups-to-escape-sandbox"
      :srcdoc="srcdoc"
      :style="{ height: `${measuredHeight}px` }"
      title="邮件正文"
      referrerpolicy="no-referrer"
      scrolling="no"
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
