<script setup lang="ts">
import { onBeforeUnmount, onMounted } from 'vue';

const props = defineProps<{
  open: boolean;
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
    <div v-if="open" class="s-drawer-backdrop" role="presentation" @click="emit('close')" />
    <div :class="['s-drawer-panel', { 'is-open': open }]" :aria-hidden="!open">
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
  box-shadow: var(--shadow-lg);
  z-index: var(--z-drawer);
  transform: translateX(-100%);
  transition: transform var(--duration-slow) var(--ease-standard);
  display: flex;
  flex-direction: column;
}

.s-drawer-panel.is-open {
  transform: translateX(0);
}
</style>
