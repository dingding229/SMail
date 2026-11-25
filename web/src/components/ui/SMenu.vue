<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue';
import { messages } from '@/i18n/zh-CN';
import SIcon from './SIcon.vue';
import SIconButton from './SIconButton.vue';

export interface MenuItem {
  id: string;
  label: string;
  danger?: boolean;
}

withDefaults(
  defineProps<{
    items: MenuItem[];
    label?: string;
  }>(),
  {
    label: messages.nav.moreActions,
  },
);

const emit = defineEmits<{
  select: [id: string];
}>();

const open = ref(false);
const rootRef = ref<HTMLElement | null>(null);

function handleDocClick(event: MouseEvent): void {
  if (rootRef.value && !rootRef.value.contains(event.target as Node)) {
    open.value = false;
  }
}

function choose(id: string): void {
  open.value = false;
  emit('select', id);
}

onMounted(() => document.addEventListener('click', handleDocClick));
onBeforeUnmount(() => document.removeEventListener('click', handleDocClick));
</script>

<template>
  <div ref="rootRef" class="s-menu">
    <SIconButton :label="label" :aria-expanded="open" @click.stop="open = !open">
      <SIcon name="more" :size="18" />
    </SIconButton>
    <div v-if="open" class="s-menu__popover" role="menu">
      <button
        v-for="item in items"
        :key="item.id"
        type="button"
        role="menuitem"
        :class="['s-menu__item', { 'is-danger': item.danger }]"
        @click="choose(item.id)"
      >
        {{ item.label }}
      </button>
    </div>
  </div>
</template>

<style scoped>
.s-menu {
  position: relative;
  display: inline-flex;
}

.s-menu__popover {
  position: absolute;
  right: 0;
  top: calc(100% + 4px);
  min-width: 164px;
  background: var(--color-bg-surface-elevated);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-md);
  padding: 4px;
  z-index: var(--z-modal);
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.s-menu__item {
  width: 100%;
  min-height: 36px;
  padding: 0 10px;
  border-radius: var(--radius-sm);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  text-align: left;
  white-space: nowrap;
}

.s-menu__item:hover {
  background: var(--color-bg-hover);
}

.s-menu__item.is-danger {
  color: var(--color-danger-text);
}

@media (max-width: 767px) {
  .s-menu__item {
    min-height: var(--touch-target);
  }
}
</style>
