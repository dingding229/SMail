<script setup lang="ts">
import { useRoute } from 'vue-router';
import AppShell from '@/components/layout/AppShell.vue';
import { SButton, SEmptyState, SIcon, SIconButton } from '@/components/ui';
import { messages } from '@/i18n/zh-CN';

const route = useRoute();
</script>

<template>
  <AppShell :title="messages.placeholders.messageTitle">
    <template #topbar-left>
      <RouterLink to="/inbox">
        <SIconButton label="返回收件箱">
          <SIcon name="back" :size="19" />
        </SIconButton>
      </RouterLink>
    </template>

    <div class="page-center">
      <SEmptyState
        icon="mail"
        :title="`${messages.placeholders.messageEmptyTitle} #${String(route.params.id ?? '')}`"
        :description="messages.placeholders.messageEmptyDesc"
      >
        <template #action>
          <RouterLink to="/inbox">
            <SButton variant="secondary">返回收件箱</SButton>
          </RouterLink>
        </template>
      </SEmptyState>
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
