<script setup lang="ts">
import { computed } from 'vue';

const props = withDefaults(
  defineProps<{
    name: string;
    color?: string;
    size?: 'sm' | 'md' | 'lg';
  }>(),
  {
    color: 'var(--color-brand)',
    size: 'md',
  },
);

const initials = computed(() => {
  const trimmed = props.name.trim();
  if (!trimmed) return '?';
  return trimmed.slice(0, 1).toUpperCase();
});
</script>

<template>
  <span
    :class="['s-avatar', `s-avatar--${size}`]"
    :style="{ background: color }"
    aria-hidden="true"
  >
    {{ initials }}
  </span>
</template>

<style scoped>
.s-avatar {
  border-radius: var(--radius-full);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-weight: var(--weight-semibold);
  color: #ffffff;
  flex-shrink: 0;
  user-select: none;
}

.s-avatar--sm {
  width: 28px;
  height: 28px;
  font-size: var(--text-xs);
}

.s-avatar--md {
  width: 36px;
  height: 36px;
  font-size: var(--text-sm);
}

.s-avatar--lg {
  width: 44px;
  height: 44px;
  font-size: var(--text-md);
}
</style>
