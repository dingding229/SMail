<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import type { Otp } from '@/api/client';
import { SButton, SIcon } from '@/components/ui';
import { useToastStore } from '@/stores/toast';
import { copyOtpCode, formatOtpForCopy, getOtpCountdown, isLowConfidenceOtp } from '@/utils/otp';

const props = defineProps<{
  otp: Otp;
}>();

const toastStore = useToastStore();
const nowMs = ref(Date.now());
const codeRef = ref<HTMLElement | null>(null);
const expiredAnnouncement = ref('');
let timer: number | null = null;

const countdown = computed(() => getOtpCountdown(props.otp.expiresAt, nowMs.value));
const copyValue = computed(() => formatOtpForCopy(props.otp.code));
const lowConfidence = computed(() => isLowConfidenceOtp(props.otp.confidence));

watch(
  () => countdown.value.expired,
  (isExpired, wasExpired) => {
    if (isExpired && wasExpired === false) {
      expiredAnnouncement.value = '验证码可能已过期';
    }
  },
);

watch(
  () => props.otp.code,
  () => {
    expiredAnnouncement.value = '';
    nowMs.value = Date.now();
  },
);

async function handleCopy(): Promise<void> {
  await copyOtpCode(props.otp.code, codeRef.value);
  toastStore.show('已复制验证码', 'success');
}

onMounted(() => {
  timer = window.setInterval(() => {
    nowMs.value = Date.now();
  }, 1000);
});

onBeforeUnmount(() => {
  if (timer !== null) {
    window.clearInterval(timer);
    timer = null;
  }
});
</script>

<template>
  <section
    :class="['otp-card', { 'is-expired': countdown.expired }]"
    data-testid="reader-otp-card"
    aria-label="验证码卡片"
  >
    <div class="otp-card__left">
      <div class="otp-card__head">
        <SIcon name="shield" :size="16" />
        <span class="otp-card__label">验证码</span>
        <span v-if="countdown.label" class="otp-card__timer tnum" aria-live="off">
          {{ countdown.label }}
        </span>
      </div>
      <div ref="codeRef" class="otp-card__code mono">{{ otp.code }}</div>
      <div v-if="lowConfidence" class="otp-card__low-conf" data-testid="otp-low-confidence">
        识别置信度较低，请核对
      </div>
    </div>

    <div class="otp-card__actions">
      <SButton
        :variant="countdown.expired ? 'secondary' : 'primary'"
        size="sm"
        :aria-label="`验证码 ${copyValue}，复制`"
        @click="handleCopy"
      >
        <SIcon name="copy" :size="14" />
        <span>复制</span>
      </SButton>
    </div>

    <span class="sr-only" aria-live="polite">{{ expiredAnnouncement }}</span>
  </section>
</template>

<style scoped>
.otp-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 14px 16px;
  border-radius: var(--radius-lg);
  background: var(--color-success-soft);
  border: 1px solid var(--color-success-border);
  color: var(--color-success-text);
}

.otp-card.is-expired {
  background: var(--color-bg-surface-subtle);
  border-color: var(--color-border-default);
  color: var(--color-text-tertiary);
}

.otp-card__left {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.otp-card__head {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
}

.otp-card__timer {
  font-weight: var(--weight-regular);
  opacity: 0.9;
}

.otp-card__code {
  font-size: 24px;
  font-weight: var(--weight-bold);
  letter-spacing: 0.1em;
  line-height: 1.2;
  color: var(--color-text-primary);
}

.otp-card.is-expired .otp-card__code {
  color: var(--color-text-tertiary);
  text-decoration: line-through;
}

.otp-card__low-conf {
  font-size: 11px;
  color: var(--color-text-tertiary);
  line-height: 1.3;
}

.otp-card__actions {
  flex-shrink: 0;
}

.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}
</style>
