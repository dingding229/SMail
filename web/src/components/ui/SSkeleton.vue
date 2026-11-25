<script setup lang="ts">
withDefaults(
  defineProps<{
    width?: string;
    height?: string;
    radius?: string;
  }>(),
  {
    width: '100%',
    height: '14px',
    radius: 'var(--radius-xs)',
  },
);
</script>

<template>
  <div class="s-skeleton" :style="{ width, height, borderRadius: radius }" aria-hidden="true" />
</template>

<style scoped>
@keyframes s-shimmer {
  0% {
    background-position: 200% 0;
  }
  100% {
    background-position: -200% 0;
  }
}

.s-skeleton {
  background: linear-gradient(
    90deg,
    var(--color-bg-skeleton) 25%,
    var(--color-bg-skeleton-shine) 50%,
    var(--color-bg-skeleton) 75%
  );
  background-size: 200% 100%;
  animation: s-shimmer 1.6s infinite linear;
}
</style>
