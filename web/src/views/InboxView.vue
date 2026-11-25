<script setup lang="ts">
import AppShell from '@/components/layout/AppShell.vue';
import { SButton, SEmptyState, SMenu } from '@/components/ui';
import { messages } from '@/i18n/zh-CN';
import { useToastStore } from '@/stores/toast';

const toast = useToastStore();

const moreItems = [
  { id: 'refresh', label: '立即同步全部' },
  { id: 'markAllRead', label: '全部标为已读' },
];

function onMenuSelect(id: string): void {
  if (id === 'refresh') {
    toast.show('邮件同步功能将在 T-21 接入');
  } else {
    toast.show('批量操作功能将在 T-21 接入');
  }
}
</script>

<template>
  <AppShell :title="messages.placeholders.inboxTitle">
    <template #topbar-right>
      <SMenu :items="moreItems" @select="onMenuSelect" />
    </template>

    <div class="page-center">
      <SEmptyState
        icon="inbox"
        :title="messages.placeholders.inboxEmptyTitle"
        :description="messages.placeholders.inboxEmptyDesc"
      >
        <template #action>
          <RouterLink to="/accounts">
            <SButton variant="primary">前往账户管理</SButton>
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
