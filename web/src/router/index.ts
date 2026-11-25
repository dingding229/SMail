import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router';
import { useAuthStore } from '@/stores/auth';

const routes: RouteRecordRaw[] = [
  { path: '/', redirect: '/inbox' },
  {
    path: '/setup',
    name: 'setup',
    component: () => import('@/views/SetupView.vue'),
    meta: { public: true },
  },
  {
    path: '/login',
    name: 'login',
    component: () => import('@/views/LoginView.vue'),
    meta: { public: true },
  },
  {
    path: '/inbox',
    name: 'inbox',
    component: () => import('@/views/InboxView.vue'),
  },
  {
    path: '/message/:id',
    name: 'message',
    component: () => import('@/views/MessageView.vue'),
  },
  {
    path: '/compose',
    name: 'compose',
    component: () => import('@/views/ComposeView.vue'),
  },
  {
    path: '/accounts',
    name: 'accounts',
    component: () => import('@/views/AccountsView.vue'),
  },
  {
    path: '/settings',
    name: 'settings',
    component: () => import('@/views/SettingsView.vue'),
  },
  { path: '/:pathMatch(.*)*', redirect: '/inbox' },
];

export const router = createRouter({
  history: createWebHistory(),
  routes,
});

router.beforeEach(async (to) => {
  const auth = useAuthStore();
  if (!auth.booted) {
    try {
      await auth.checkBoot();
    } catch {
      // 如果后端暂不可达，保持当前导航避免死循环
      return true;
    }
  }

  if (!auth.initialized) {
    return to.path === '/setup' ? true : { path: '/setup' };
  }

  if (to.path === '/setup') {
    return auth.authenticated ? { path: '/inbox' } : { path: '/login' };
  }

  if (to.path === '/login') {
    return auth.authenticated ? { path: '/inbox' } : true;
  }

  if (!auth.authenticated) {
    return { path: '/login' };
  }

  return true;
});
