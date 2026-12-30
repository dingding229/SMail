<script setup lang="ts">
import { SSkeleton } from '@/components/ui';
</script>

<template>
  <div class="settings-skeleton" aria-busy="true" aria-label="正在加载设置模块">
    <div class="skeleton-card">
      <SSkeleton height="22px" width="38%" />
      <SSkeleton height="14px" width="64%" />
      <SSkeleton height="44px" width="100%" radius="var(--radius-md)" />
      <SSkeleton height="44px" width="100%" radius="var(--radius-md)" />
    </div>
    <div class="skeleton-card">
      <SSkeleton height="20px" width="32%" />
      <SSkeleton height="88px" width="100%" radius="var(--radius-md)" />
    </div>
  </div>
</template>

<style scoped>
.settings-skeleton {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.skeleton-card {
  padding: 20px;
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  display: flex;
  flex-direction: column;
  gap: 14px;
}
</style>
