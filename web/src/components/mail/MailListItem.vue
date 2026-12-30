<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import type { Account, ListDensity, MessageSummary } from '@/api/client';
import { SIcon } from '@/components/ui';
import SenderAvatar from '@/components/ui/SenderAvatar.vue';
import { messages } from '@/i18n/zh-CN';
import { useToastStore } from '@/stores/toast';
import { formatMailDate } from '@/utils/date';
import { copyOtpCode, formatOtpForCopy, getOtpCountdown, isLowConfidenceOtp } from '@/utils/otp';

const props = withDefaults(
  defineProps<{
    item: MessageSummary;
    account?: Account;
    active: boolean;
    batchMode: boolean;
    checked: boolean;
    density?: ListDensity;
    showSnippet?: boolean;
    otpExtraction?: boolean;
    forceSwipedLeft?: boolean;
  }>(),
  {
    account: undefined,
    density: 'comfortable',
    showSnippet: true,
    otpExtraction: true,
    forceSwipedLeft: false,
  },
);

const emit = defineEmits<{
  open: [id: string];
  toggleSelect: [id: string];
  enterBatch: [id: string];
  toggleStar: [id: string];
  archive: [id: string];
  delete: [id: string];
  markRead: [id: string];
}>();

const toastStore = useToastStore();
const swipedLeft = ref(false);
const nowMs = ref(Date.now());
const otpCodeRef = ref<HTMLElement | null>(null);
let startX = 0;
let startY = 0;
let longPressTimer: number | null = null;
let otpTimer: number | null = null;

const isCompact = computed(() => props.density === 'compact');
const isUnread = computed(() => !props.item.flags.seen);
const senderLabel = computed(() => props.item.from.name || props.item.from.address);
const accountShortName = computed(
  () => props.account?.label || props.account?.email || props.item.accountId,
);

const showOtpRow = computed(
  () => !isCompact.value && props.otpExtraction && Boolean(props.item.otp),
);
const otpCountdown = computed(() =>
  props.item.otp ? getOtpCountdown(props.item.otp.expiresAt, nowMs.value) : null,
);
const otpCopyValue = computed(() => (props.item.otp ? formatOtpForCopy(props.item.otp.code) : ''));
const otpLowConfidence = computed(() => isLowConfidenceOtp(props.item.otp?.confidence));
const showSnippetRow = computed(
  () => !isCompact.value && !showOtpRow.value && props.showSnippet && Boolean(props.item.snippet),
);

function clearLongPress(): void {
  if (longPressTimer !== null) {
    window.clearTimeout(longPressTimer);
    longPressTimer = null;
  }
}

function onTouchStart(e: TouchEvent): void {
  const t = e.touches[0];
  if (!t) return;
  startX = t.clientX;
  startY = t.clientY;
  clearLongPress();
  longPressTimer = window.setTimeout(() => {
    emit('enterBatch', props.item.id);
  }, 500);
}

function onTouchMove(e: TouchEvent): void {
  const t = e.touches[0];
  if (!t) return;
  if (Math.abs(t.clientX - startX) > 10 || Math.abs(t.clientY - startY) > 10) {
    clearLongPress();
  }
}

function onTouchEnd(e: TouchEvent): void {
  clearLongPress();
  const t = e.changedTouches[0];
  if (!t) return;
  const dx = t.clientX - startX;
  const dy = t.clientY - startY;
  if (Math.abs(dx) > 48 && Math.abs(dx) > Math.abs(dy) * 1.4) {
    if (dx < 0) {
      swipedLeft.value = true;
    } else {
      swipedLeft.value = false;
      emit('markRead', props.item.id);
    }
  }
}

function onRowClick(): void {
  if (swipedLeft.value) {
    swipedLeft.value = false;
    return;
  }
  if (props.batchMode) {
    emit('toggleSelect', props.item.id);
  } else {
    emit('open', props.item.id);
  }
}

async function handleCopyOtp(): Promise<void> {
  if (!props.item.otp) return;
  await copyOtpCode(props.item.otp.code, otpCodeRef.value);
  toastStore.show('已复制验证码', 'success');
}

onMounted(() => {
  if (props.item.otp?.expiresAt) {
    otpTimer = window.setInterval(() => {
      nowMs.value = Date.now();
    }, 15_000);
  }
});

onBeforeUnmount(() => {
  clearLongPress();
  if (otpTimer !== null) {
    window.clearInterval(otpTimer);
    otpTimer = null;
  }
});
</script>

<template>
  <div
    :class="[
      'mail-wrap',
      { 'is-swiped-left': forceSwipedLeft || swipedLeft, 'is-compact': isCompact },
    ]"
    :data-message-id="item.id"
    role="listitem"
    @touchstart.passive="onTouchStart"
    @touchmove.passive="onTouchMove"
    @touchend.passive="onTouchEnd"
  >
    <div v-if="forceSwipedLeft || swipedLeft" class="mail-swipe-actions">
      <button
        type="button"
        class="swipe-btn swipe-btn--archive"
        @click.stop="emit('archive', item.id)"
      >
        <SIcon name="archive" :size="17" />
        <span>{{ messages.inbox.archive }}</span>
      </button>
      <button
        type="button"
        class="swipe-btn swipe-btn--delete"
        @click.stop="emit('delete', item.id)"
      >
        <SIcon name="trash" :size="17" />
        <span>{{ messages.inbox.delete }}</span>
      </button>
    </div>

    <article
      :class="[
        'mail-item',
        {
          'is-unread': isUnread,
          'is-active': active,
          'is-checked': checked,
          'is-compact': isCompact,
        },
      ]"
      :style="{
        '--item-acc': account?.color || 'var(--acc-cobalt)',
      }"
    >
      <input
        v-if="batchMode"
        type="checkbox"
        class="mail-check"
        :checked="checked"
        aria-label="选择邮件"
        @click.stop="emit('toggleSelect', item.id)"
      />
      <SenderAvatar
        v-else
        class="mail-avatar-slot"
        :from="item.from"
        :seen="Boolean(item.flags.seen)"
        :size="isCompact ? 24 : 32"
      />

      <div class="mail-content-col">
        <div
          class="mail-option-wrap"
          role="listbox"
          :aria-label="item.subject || messages.reader.noSubject"
        >
          <div
            class="mail-body"
            role="option"
            :aria-selected="active"
            tabindex="0"
            @click="onRowClick"
            @keydown.enter.prevent="onRowClick"
            @keydown.space.prevent="onRowClick"
          >
            <div class="mail-row-1">
              <div class="mail-row-1__left">
                <span v-if="isUnread" class="unread-dot" aria-hidden="true" />
                <span class="mail-sender">{{ senderLabel }}</span>
                <span class="inline-account" :title="accountShortName">
                  <span class="inline-account__dot" aria-hidden="true" />
                  <span class="inline-account__name">{{ accountShortName }}</span>
                </span>
              </div>

              <div class="mail-row-1__right">
                <span v-if="item.hasAttachments" class="mail-icons" title="含附件">
                  <svg
                    width="13"
                    height="13"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="2"
                    aria-hidden="true"
                  >
                    <path
                      d="m21.44 11.05-9.19 9.19a6 6 0 0 1-8.49-8.49l9.19-9.19a4 4 0 0 1 5.66 5.66l-9.2 9.19a2 2 0 0 1-2.83-2.83l8.49-8.48"
                    />
                  </svg>
                </span>
                <span class="mail-time tnum">{{ formatMailDate(item.date) }}</span>
              </div>
            </div>

            <div class="mail-row-2">
              <span class="mail-subject">{{ item.subject || messages.reader.noSubject }}</span>
            </div>

            <div v-if="showSnippetRow" class="mail-snippet">{{ item.snippet }}</div>
          </div>
        </div>

        <!-- 验证码行放在 [role="option"] 外部作为兄弟节点，避免嵌套交互控件；点击整个徽章只复制不打开邮件 -->
        <div
          v-if="showOtpRow && item.otp"
          :class="['mail-otp-row', { 'is-expired': otpCountdown?.expired }]"
          data-testid="list-otp-badge"
          @click.stop="handleCopyOtp"
        >
          <span class="mail-otp-row__info">
            <SIcon name="shield" :size="13" />
            <span class="mail-otp-row__label">验证码</span>
            <span ref="otpCodeRef" class="mail-otp-row__code mono">{{ item.otp.code }}</span>
            <span v-if="otpCountdown?.label" class="mail-otp-row__timer tnum" aria-live="off">
              {{ otpCountdown.label }}
            </span>
            <span
              v-if="otpLowConfidence"
              class="mail-otp-row__low-conf"
              data-testid="list-otp-low-confidence"
            >
              识别置信度较低，请核对
            </span>
          </span>
          <button
            type="button"
            class="mail-otp-row__copy"
            :aria-label="`验证码 ${otpCopyValue}，复制`"
            @click.stop="handleCopyOtp"
          >
            复制
          </button>
        </div>
      </div>

      <button
        type="button"
        :class="['star-btn', { 'is-starred': item.flags.flagged }]"
        aria-label="切换星标"
        @click.stop="emit('toggleStar', item.id)"
      >
        <svg
          width="14"
          height="14"
          viewBox="0 0 24 24"
          :fill="item.flags.flagged ? 'currentColor' : 'none'"
          stroke="currentColor"
          stroke-width="2"
          aria-hidden="true"
        >
          <polygon
            points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"
          />
        </svg>
      </button>
    </article>
  </div>
</template>

<style scoped>
.mail-wrap {
  position: relative;
  overflow: hidden;
  border-bottom: 1px solid var(--color-border-default);
  content-visibility: auto;
  contain-intrinsic-size: auto 76px;
}

.mail-wrap.is-compact {
  contain-intrinsic-size: auto 44px;
}

.mail-swipe-actions {
  position: absolute;
  top: 0;
  right: 0;
  bottom: 0;
  display: flex;
  z-index: 1;
}

.swipe-btn {
  width: 72px;
  height: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 4px;
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
  color: #ffffff;
}

.swipe-btn--archive {
  background: var(--color-brand);
}

.swipe-btn--delete {
  background: var(--color-danger);
}

.mail-item {
  position: relative;
  z-index: 2;
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 10px 12px 10px 14px;
  background: var(--color-bg-read);
  cursor: pointer;
  transition:
    transform var(--duration-normal) var(--ease-standard),
    background var(--duration-fast) var(--ease-standard);
}

.mail-item.is-compact {
  align-items: center;
  padding: 7px 12px 7px 14px;
  gap: 8px;
}

.mail-wrap.is-swiped-left .mail-item {
  transform: translateX(-144px);
}

.mail-item::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0;
  bottom: 0;
  width: 3px;
  background: var(--item-acc, var(--color-brand));
}

.mail-item.is-unread {
  background: var(--color-bg-unread);
}

.mail-item:hover {
  background: var(--color-bg-hover);
}

.mail-item.is-active,
.mail-item.is-checked {
  background:
    linear-gradient(var(--color-bg-selected), var(--color-bg-selected)), var(--color-bg-surface);
}

.mail-check {
  margin-top: 6px;
  width: 18px;
  height: 18px;
  accent-color: var(--color-brand);
  flex-shrink: 0;
}

.mail-avatar-slot {
  margin-top: 2px;
}

.mail-item.is-compact .mail-avatar-slot {
  margin-top: 0;
}

.mail-content-col {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.mail-option-wrap {
  min-width: 0;
}

.mail-body {
  display: flex;
  flex-direction: column;
  gap: 2px;
  border-radius: var(--radius-xs);
}

.mail-row-1 {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  min-width: 0;
}

.mail-row-1__left {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  flex: 1;
}

.mail-row-1__right {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.unread-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--color-brand);
  flex-shrink: 0;
}

.mail-sender {
  font-size: var(--text-base);
  font-weight: var(--weight-regular);
  color: var(--color-text-secondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.mail-item.is-unread .mail-sender {
  font-weight: var(--weight-semibold);
  color: var(--color-text-primary);
}

.inline-account {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  max-width: 96px;
  padding: 1px 6px;
  border-radius: var(--radius-full);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-subtle);
  font-size: 11px;
  color: var(--color-text-tertiary);
  flex-shrink: 0;
}

.inline-account__dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--item-acc, var(--color-brand));
  flex-shrink: 0;
}

.inline-account__name {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.mail-time {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  white-space: nowrap;
  flex-shrink: 0;
}

.mail-item.is-unread .mail-time {
  color: var(--color-text-secondary);
  font-weight: var(--weight-medium);
}

.mail-row-2 {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.mail-subject {
  font-size: var(--text-sm);
  font-weight: var(--weight-regular);
  color: var(--color-text-secondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.mail-item.is-unread .mail-subject {
  font-weight: var(--weight-semibold);
  color: var(--color-text-primary);
}

.mail-icons {
  display: inline-flex;
  align-items: center;
  color: var(--color-text-tertiary);
  flex-shrink: 0;
}

.mail-snippet {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.mail-otp-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 4px 8px;
  margin-top: 2px;
  border-radius: var(--radius-sm);
  background: var(--color-success-soft);
  border: 1px solid var(--color-success-border);
  color: var(--color-success-text);
  font-size: var(--text-xs);
}

.mail-otp-row.is-expired {
  background: var(--color-bg-surface-subtle);
  border-color: var(--color-border-default);
  color: var(--color-text-tertiary);
}

.mail-otp-row__info {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  flex-wrap: wrap;
}

.mail-otp-row__label {
  font-weight: var(--weight-semibold);
}

.mail-otp-row__code {
  font-size: var(--text-sm);
  font-weight: var(--weight-bold);
  letter-spacing: 0.06em;
  color: var(--color-text-primary);
}

.mail-otp-row.is-expired .mail-otp-row__code {
  color: var(--color-text-tertiary);
  text-decoration: line-through;
}

.mail-otp-row__timer {
  font-size: 11px;
  opacity: 0.9;
}

.mail-otp-row__low-conf {
  font-size: 11px;
  color: var(--color-text-tertiary);
}

.mail-otp-row__copy {
  padding: 2px 8px;
  border-radius: var(--radius-xs);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-success-border);
  color: var(--color-success-text);
  font-size: 11px;
  font-weight: var(--weight-semibold);
  flex-shrink: 0;
  cursor: pointer;
}

.mail-otp-row.is-expired .mail-otp-row__copy {
  border-color: var(--color-border-default);
  color: var(--color-text-tertiary);
}

.mail-otp-row__copy:hover {
  background: var(--color-bg-hover);
}

.star-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  color: var(--color-text-tertiary);
  flex-shrink: 0;
  border-radius: var(--radius-xs);
}

.star-btn:hover {
  background: var(--color-bg-hover);
}

.star-btn.is-starred {
  color: var(--color-star);
}

@media (max-width: 767px) {
  .star-btn {
    width: 36px;
    height: 36px;
  }

  .mail-otp-row__copy {
    min-height: 28px;
    padding: 4px 10px;
  }

  .inline-account {
    max-width: 72px;
  }
}
</style>
