<script setup lang="ts">
import { onMounted, watch } from 'vue';
import { RouterView } from 'vue-router';
import { SToastContainer } from '@/components/ui';
import { useAuthStore } from '@/stores/auth';
import { usePreferencesStore } from '@/stores/preferences';
import { usePwaStore } from '@/stores/pwa';
import { useRealtimeStore } from '@/stores/realtime';

const authStore = useAuthStore();
const preferencesStore = usePreferencesStore();
const pwaStore = usePwaStore();
const realtimeStore = useRealtimeStore();

onMounted(() => {
  pwaStore.init();
});

watch(
  () => authStore.authenticated,
  (authed) => {
    if (authed) {
      realtimeStore.start();
      void preferencesStore.loadFromServer();
    } else {
      realtimeStore.stop();
    }
  },
  { immediate: true },
);
</script>

<template>
  <RouterView />
  <SToastContainer />
</template>
