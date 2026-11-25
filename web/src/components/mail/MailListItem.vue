<script setup lang="ts">
import { ref } from 'vue';
import type { Account, MessageSummary } from '@/api/client';
import { SBadge, SIcon } from '@/components/ui';
import { messages } from '@/i18n/zh-CN';
import { formatMailDate } from '@/utils/date';

const props = defineProps<{
  item: MessageSummary;
  account?: Account;
  active: boolean;
  batchMode: boolean;
  checked: boolean;
  forceSwipedLeft?: boolean;
}>();

const emit = defineEmits<{
  open: [id: string];
  toggleSelect: [id: string];
  enterBatch: [id: string];
  toggleStar: [id: string];
  archive: [id: string];
  delete: [id: string];
  markRead: [id: string];
}>();

const swipedLeft = ref(false);
let startX = 0;
let startY = 0;
let longPressTimer: number | null = null;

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
</script>

<template>
  <div
    :class="['mail-wrap', { 'is-swiped-left': forceSwipedLeft || swipedLeft }]"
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
        { 'is-unread': !item.flags.seen, 'is-active': active, 'is-checked': checked },
      ]"
      :style="{ '--item-acc': account?.color || 'var(--acc-cobalt)' }"
    >
      <input
        v-if="batchMode"
        type="checkbox"
        class="mail-check"
        :checked="checked"
        aria-label="选择邮件"
        @click.stop="emit('toggleSelect', item.id)"
      />
      <div v-else class="unread-wrap">
        <span class="unread-dot" aria-hidden="true" />
      </div>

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
            <span class="mail-sender">{{ item.from.name || item.from.address }}</span>
            <span class="mail-time tnum">{{ formatMailDate(item.date) }}</span>
          </div>

          <div class="mail-row-2">
            <span class="mail-subject">{{ item.subject || messages.reader.noSubject }}</span>
            <span v-if="item.hasAttachments" class="mail-icons">
              <svg
                width="13"
                height="13"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="2"
                aria-label="含附件"
              >
                <path
                  d="m21.44 11.05-9.19 9.19a6 6 0 0 1-8.49-8.49l9.19-9.19a4 4 0 0 1 5.66 5.66l-9.2 9.19a2 2 0 0 1-2.83-2.83l8.49-8.48"
                />
              </svg>
            </span>
          </div>

          <div v-if="item.snippet" class="mail-snippet">{{ item.snippet }}</div>

          <div class="mail-row-3">
            <SBadge variant="account" :dot-color="account?.color || 'var(--acc-cobalt)'">
              {{ account?.label || account?.email || item.accountId }}
            </SBadge>
          </div>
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
  border-bottom: 1px solid var(--color-border-subtle);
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
  padding: 12px 14px 12px 15px;
  background: var(--color-bg-read);
  cursor: pointer;
  transition:
    transform var(--duration-normal) var(--ease-standard),
    background var(--duration-fast) var(--ease-standard);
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
  margin-top: 2px;
  width: 18px;
  height: 18px;
  accent-color: var(--color-brand);
  flex-shrink: 0;
}

.unread-wrap {
  width: 10px;
  padding-top: 6px;
  display: flex;
  justify-content: center;
  flex-shrink: 0;
}

.unread-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--color-brand);
  opacity: 0;
}

.mail-item.is-unread .unread-dot {
  opacity: 1;
}

.mail-option-wrap {
  flex: 1;
  min-width: 0;
}

.mail-body {
  display: flex;
  flex-direction: column;
  gap: 3px;
  border-radius: var(--radius-xs);
}

.mail-row-1,
.mail-row-2 {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.mail-sender {
  font-size: var(--text-base);
  font-weight: var(--weight-medium);
  color: var(--color-text-secondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.mail-item.is-unread .mail-sender {
  font-weight: var(--weight-semibold);
  color: var(--color-text-primary);
}

.mail-time {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  white-space: nowrap;
  flex-shrink: 0;
}

.mail-subject {
  font-size: var(--text-sm);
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
  display: flex;
  align-items: center;
  gap: 4px;
  color: var(--color-text-tertiary);
  flex-shrink: 0;
}

.star-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  color: var(--color-text-tertiary);
}

.star-btn.is-starred {
  color: var(--color-star);
}

.mail-snippet {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.mail-row-3 {
  margin-top: 2px;
}
</style>
