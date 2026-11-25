<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';

const props = defineProps<{
  html: string;
}>();

const containerRef = ref<HTMLElement | null>(null);
const containerWidth = ref(680);

let resizeObserver: ResizeObserver | null = null;

onMounted(() => {
  if (containerRef.value) {
    containerWidth.value = containerRef.value.clientWidth || 680;
    if (typeof ResizeObserver !== 'undefined') {
      resizeObserver = new ResizeObserver((entries) => {
        const w = entries[0]?.contentRect.width;
        if (w && w > 0) containerWidth.value = w;
      });
      resizeObserver.observe(containerRef.value);
    }
  }
});

onBeforeUnmount(() => {
  resizeObserver?.disconnect();
});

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

const srcdoc = computed(() => {
  const csp = `default-src 'none'; img-src ${cspOrigin.value} data:; style-src 'unsafe-inline'`;
  return `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="${csp}"><base target="_blank"><style>html,body{margin:0;padding:16px 18px;font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Microsoft YaHei",sans-serif;font-size:15px;line-height:1.7;color:#111827;background:#ffffff;word-break:break-word}img{max-width:100%;height:auto}a{color:#2563eb}pre{overflow:auto;background:#f4f5f7;padding:10px;border-radius:6px}</style></head><body>${props.html}</body></html>`;
});

// 父页面根据容器宽度与正文结构量测高度（不依赖 iframe 内脚本，不放开 allow-same-origin）
const frameHeight = computed(() => {
  const plain = props.html
    .replace(/<[^>]+>/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();
  const blockCount = (props.html.match(/<(p|div|li|tr|blockquote|h[1-6]|br)\b/gi) ?? []).length;
  const imgCount = (props.html.match(/<img\b/gi) ?? []).length;
  const charsPerLine = Math.max(24, Math.floor((containerWidth.value - 36) / 15));
  const textLines = Math.ceil(plain.length / charsPerLine);
  const estimated = 64 + textLines * 26 + blockCount * 14 + imgCount * 220;
  return `${Math.min(Math.max(estimated, 240), 1600)}px`;
});
</script>

<template>
  <div ref="containerRef" class="safe-html-paper">
    <iframe
      class="safe-html-frame"
      sandbox="allow-popups allow-popups-to-escape-sandbox"
      :srcdoc="srcdoc"
      :style="{ height: frameHeight }"
      title="邮件正文"
      referrerpolicy="no-referrer"
    />
  </div>
</template>

<style scoped>
.safe-html-paper {
  background: #ffffff;
  color: #111827;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-subtle);
  overflow: hidden;
}

.safe-html-frame {
  display: block;
  width: 100%;
  border: 0;
  background: #ffffff;
}
</style>
