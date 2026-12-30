<script setup lang="ts">
import { computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import AppShell from '@/components/layout/AppShell.vue';
import MailReader from '@/components/mail/MailReader.vue';
import { SIcon, SIconButton } from '@/components/ui';
import { messages } from '@/i18n/zh-CN';

const route = useRoute();
const router = useRouter();

const messageId = computed(() => String(route.params.id ?? ''));
</script>

<template>
  <AppShell :title="messages.placeholders.messageTitle" hide-drawer-toggle hide-mobile-nav>
    <template #topbar-left>
      <RouterLink to="/inbox">
        <SIconButton label="返回收件箱">
          <SIcon name="back" :size="19" />
        </SIconButton>
      </RouterLink>
    </template>

    <MailReader :message-id="messageId" standalone @deleted="router.replace('/inbox')" />
  </AppShell>
</template>
