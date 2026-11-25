<script setup lang="ts">
import { onBeforeUnmount, onMounted } from 'vue';
import { messages } from '@/i18n/zh-CN';
import SIcon from './SIcon.vue';
import SIconButton from './SIconButton.vue';

const props = defineProps<{
  open: boolean;
  title: string;
}>();

const emit = defineEmits<{
  close: [];
}>();

function onKeydown(event: KeyboardEvent): void {
  if (props.open && event.key === 'Escape') {
    emit('close');
  }
}

onMounted(() => window.addEventListener('keydown', onKeydown));
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown));
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="s-dialog-backdrop" role="presentation" @click.self="emit('close')">
      <div class="s-dialog" role="dialog" aria-modal="true" :aria-label="title">
        <div class="s-dialog__head">
          <h2 class="s-dialog__title">{{ title }}</h2>
          <SIconButton :label="messages.common.close" @click="emit('close')">
            <SIcon name="close" :size="18" />
          </SIconButton>
        </div>
        <div class="s-dialog__body">
          <slot />
        </div>
        <div v-if="$slots.footer" class="s-dialog__footer">
          <slot name="footer" />
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.s-dialog-backdrop {
  position: fixed;
  inset: 0;
  z-index: var(--z-modal-backdrop);
  background: var(--color-bg-overlay);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
}

.s-dialog {
  width: 100%;
  max-width: 460px;
  background: var(--color-bg-surface-elevated);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-lg);
  overflow: hidden;
}

.s-dialog__head {
  padding: 14px 18px;
  border-bottom: 1px solid var(--color-border-subtle);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.s-dialog__title {
  margin: 0;
  font-size: var(--text-md);
  font-weight: var(--weight-semibold);
}

.s-dialog__body {
  padding: 18px;
}

.s-dialog__footer {
  padding: 12px 18px;
  border-top: 1px solid var(--color-border-subtle);
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
}
</style>
