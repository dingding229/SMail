<script setup lang="ts">
import SIcon, { type IconName } from './SIcon.vue';

withDefaults(
  defineProps<{
    title: string;
    description?: string;
    icon?: IconName;
  }>(),
  {
    description: undefined,
    icon: 'inbox',
  },
);
</script>

<template>
  <div class="s-empty">
    <div class="s-empty__icon">
      <SIcon :name="icon" :size="24" />
    </div>
    <h2 class="s-empty__title">{{ title }}</h2>
    <p v-if="description" class="s-empty__desc">{{ description }}</p>
    <div v-if="$slots.action" class="s-empty__action">
      <slot name="action" />
    </div>
  </div>
</template>

<style scoped>
.s-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  text-align: center;
  padding: 48px 24px;
  gap: 10px;
}

.s-empty__icon {
  width: 52px;
  height: 52px;
  border-radius: var(--radius-full);
  background: var(--color-bg-hover);
  color: var(--color-text-tertiary);
  display: flex;
  align-items: center;
  justify-content: center;
  margin-bottom: 4px;
}

.s-empty__title {
  margin: 0;
  font-size: var(--text-md);
  font-weight: var(--weight-semibold);
  color: var(--color-text-primary);
}

.s-empty__desc {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
  max-width: 340px;
}

.s-empty__action {
  margin-top: 8px;
}
</style>
