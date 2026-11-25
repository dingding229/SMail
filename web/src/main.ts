import '@design/tokens.css';
import '@/styles/base.css';

import { createPinia } from 'pinia';
import { createApp } from 'vue';
import { setUnauthorizedHandler } from '@/api/client';
import { router } from '@/router';
import { useAccountsStore } from '@/stores/accounts';
import { useAuthStore } from '@/stores/auth';
import { useThemeStore } from '@/stores/theme';
import App from './App.vue';

const app = createApp(App);
const pinia = createPinia();

app.use(pinia);
app.use(router);

const themeStore = useThemeStore(pinia);
themeStore.init();

const authStore = useAuthStore(pinia);
const accountsStore = useAccountsStore(pinia);

setUnauthorizedHandler(() => {
  authStore.clearSession();
  accountsStore.reset();
  if (router.currentRoute.value.path !== '/login') {
    void router.push('/login');
  }
});

app.mount('#app');
