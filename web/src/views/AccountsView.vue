<script setup lang="ts">
import AppShell from '@/components/layout/AppShell.vue';
import { SEmptyState } from '@/components/ui';
import { messages } from '@/i18n/zh-CN';
</script>

<template>
  <AppShell :title="messages.placeholders.accountsTitle">
    <div class="page-center">
      <SEmptyState
        icon="users"
        :title="messages.placeholders.accountsEmptyTitle"
        :description="messages.placeholders.accountsEmptyDesc"
      />
    </div>
  </AppShell>
</template>

<style scoped>
.page-center {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px 16px;
}
</style>
