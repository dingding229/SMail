<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import type { LatestOtp } from '@/api/client';
import { SButton, SIcon, SIconButton } from '@/components/ui';
import { useToastStore } from '@/stores/toast';
import { copyOtpCode, formatOtpForCopy, getOtpCountdown } from '@/utils/otp';

const props = defineProps<{
  item: LatestOtp;
}>();

const emit = defineEmits<{
  open: [messageId: string];
  dismiss: [];
  expired: [];
}>();

const toastStore = useToastStore();
const nowMs = ref(Date.now());
const codeRef = ref<HTMLElement | null>(null);
const expiredAnnouncement = ref('');
let timer: number | null = null;

const countdown = computed(() => getOtpCountdown(props.item.otp.expiresAt, nowMs.value));
const copyValue = computed(() => formatOtpForCopy(props.item.otp.code));
const senderLabel = computed(() => props.item.from.name || props.item.from.address);

watch(
  () => countdown.value.expired,
  (isExpired) => {
    if (isExpired) {
      expiredAnnouncement.value = '验证码已过期';
      emit('expired');
    }
  },
);

async function handleCopy(): Promise<void> {
  await copyOtpCode(props.item.otp.code, codeRef.value);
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
  <div
    v-if="!countdown.expired"
    class="otp-bar"
    data-testid="otp-floating-bar"
    role="region"
    aria-label="最新验证码"
  >
    <button
      type="button"
      class="otp-bar__main"
      :aria-label="`打开 ${senderLabel} 的验证码邮件`"
      @click="emit('open', item.messageId)"
    >
      <span class="otp-bar__icon" aria-hidden="true">
        <SIcon name="shield" :size="15" />
      </span>
      <span class="otp-bar__meta">
        <span class="otp-bar__sender">{{ senderLabel }}</span>
        <span ref="codeRef" class="otp-bar__code mono">{{ item.otp.code }}</span>
        <span v-if="countdown.label" class="otp-bar__timer tnum" aria-live="off">
          {{ countdown.label }}
        </span>
      </span>
    </button>

    <div class="otp-bar__actions">
      <SButton
        variant="primary"
        size="sm"
        :aria-label="`验证码 ${copyValue}，复制`"
        @click.stop="handleCopy"
      >
        复制
      </SButton>
      <SIconButton label="关闭验证码条" @click.stop="emit('dismiss')">
        <SIcon name="close" :size="15" />
      </SIconButton>
    </div>

    <span class="sr-only" aria-live="polite">{{ expiredAnnouncement }}</span>
  </div>
</template>

<style scoped>
.otp-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 10px 8px 12px;
  background: var(--color-success-soft);
  border-bottom: 1px solid var(--color-success-border);
  color: var(--color-success-text);
  flex-shrink: 0;
}

.otp-bar__main {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  text-align: left;
  color: inherit;
  border-radius: var(--radius-xs);
  padding: 2px 4px;
}

.otp-bar__main:hover {
  background: rgba(0, 0, 0, 0.04);
}

.otp-bar__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.otp-bar__meta {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex-wrap: wrap;
}

.otp-bar__sender {
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
  max-width: 120px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.otp-bar__code {
  font-size: var(--text-md);
  font-weight: var(--weight-bold);
  letter-spacing: 0.06em;
  color: var(--color-text-primary);
}

.otp-bar__timer {
  font-size: 11px;
  opacity: 0.9;
  white-space: nowrap;
}

.otp-bar__actions {
  display: flex;
  align-items: center;
  gap: 4px;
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
