<script setup lang="ts">
import { ref, toRef } from 'vue';
import { useFocusTrap } from '@/composables/useFocusTrap';

const props = defineProps<{
  open: boolean;
}>();

const emit = defineEmits<{
  close: [];
}>();

const panelRef = ref<HTMLElement | null>(null);
useFocusTrap(panelRef, toRef(props, 'open'), () => emit('close'));
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="s-drawer-backdrop" role="presentation" @click="emit('close')" />
    <div
      ref="panelRef"
      :class="['s-drawer-panel', { 'is-open': open }]"
      :aria-hidden="!open"
      :inert="!open ? true : undefined"
      role="dialog"
      aria-modal="true"
      aria-label="导航菜单"
      tabindex="-1"
    >
      <slot />
    </div>
  </Teleport>
</template>

<style scoped>
.s-drawer-backdrop {
  position: fixed;
  inset: 0;
  background: var(--color-bg-overlay);
  z-index: var(--z-drawer-backdrop);
}

.s-drawer-panel {
  position: fixed;
  top: 0;
  left: 0;
  bottom: 0;
  width: var(--sidebar-width);
  max-width: 82vw;
  background: var(--color-bg-sidebar);
  border-right: 1px solid var(--color-border-default);
  box-shadow: none;
  visibility: hidden;
  pointer-events: none;
  z-index: var(--z-drawer);
  transform: translateX(-100%);
  transition:
    transform var(--duration-slow) var(--ease-standard),
    visibility 0s linear var(--duration-slow);
  display: flex;
  flex-direction: column;
}

.s-drawer-panel.is-open {
  transform: translateX(0);
  box-shadow: var(--shadow-lg);
  visibility: visible;
  pointer-events: auto;
  transition:
    transform var(--duration-slow) var(--ease-standard),
    visibility 0s linear 0s;
}

@media (prefers-reduced-motion: reduce) {
  .s-drawer-panel,
  .s-drawer-panel.is-open {
    transition: none;
  }
}
</style>
