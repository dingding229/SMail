<script setup lang="ts">
import AppShell from '@/components/layout/AppShell.vue';
import { SButton, SEmptyState, SIcon, SIconButton } from '@/components/ui';
import { messages } from '@/i18n/zh-CN';
import { useToastStore } from '@/stores/toast';

const toast = useToastStore();
</script>

<template>
  <AppShell :title="messages.placeholders.composeTitle" hide-drawer-toggle>
    <template #topbar-left>
      <RouterLink to="/inbox">
        <SIconButton label="返回收件箱">
          <SIcon name="back" :size="19" />
        </SIconButton>
      </RouterLink>
    </template>
    <template #topbar-right>
      <SButton
        variant="secondary"
        size="sm"
        class="desktop-only"
        @click="toast.show('草稿保存将在 T-32 接入')"
      >
        保存草稿
      </SButton>
      <SButton
        variant="ghost"
        size="sm"
        class="desktop-only"
        @click="toast.show('丢弃草稿将在 T-32 接入')"
      >
        丢弃
      </SButton>
      <SButton variant="primary" @click="toast.show('发信功能将在 T-32 接入')">
        <SIcon name="send" :size="16" />
        <span>发送</span>
      </SButton>
    </template>

    <div class="page-center">
      <SEmptyState
        icon="compose"
        :title="messages.placeholders.composeEmptyTitle"
        :description="messages.placeholders.composeEmptyDesc"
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

@media (max-width: 767px) {
  .desktop-only {
    display: none;
  }
}
</style>
