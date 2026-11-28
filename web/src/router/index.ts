import {
  createRouter,
  createWebHistory,
  type RouteLocationNormalized,
  type RouteLocationRaw,
  type RouteRecordRaw,
} from 'vue-router';
import { useAuthStore } from '@/stores/auth';

export const SETTINGS_SECTIONS = [
  'appearance',
  'reading',
  'translation',
  'sync',
  'notifications',
  'telegram',
  'oauth',
  'security',
  'backup',
  'about',
] as const;

export type SettingsSection = (typeof SETTINGS_SECTIONS)[number];

export function isSettingsSection(value: unknown): value is SettingsSection {
  return typeof value === 'string' && (SETTINGS_SECTIONS as readonly string[]).includes(value);
}

export function resolveSettingsRedirect(
  to: Pick<RouteLocationNormalized, 'path' | 'params' | 'query' | 'hash'>,
  isMobile: boolean,
): RouteLocationRaw | null {
  if (to.path === '/settings') {
    const provider = typeof to.query.provider === 'string' ? to.query.provider : '';
    if (to.hash === '#oauth' || provider === 'gmail' || provider === 'outlook') {
      return { path: '/settings/oauth', query: { ...to.query } };
    }
    if (!isMobile) {
      return { path: '/settings/appearance', query: { ...to.query } };
    }
    return null;
  }

  if (to.path.startsWith('/settings/')) {
    const rawSection = Array.isArray(to.params.section) ? to.params.section[0] : to.params.section;
    if (!isSettingsSection(rawSection)) {
      return { path: isMobile ? '/settings' : '/settings/appearance' };
    }
  }

  return null;
}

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
    path: '/forgot-password',
    name: 'forgot-password',
    component: () => import('@/views/ForgotPasswordView.vue'),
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
  {
    path: '/settings/:section',
    name: 'settings-section',
    component: () => import('@/views/SettingsView.vue'),
  },
  {
    path: '/tma/mail/:id',
    name: 'tma-mail',
    component: () => import('@/views/TelegramMailView.vue'),
    meta: { public: true, tma: true },
  },
  { path: '/:pathMatch(.*)*', redirect: '/inbox' },
];

export const router = createRouter({
  history: createWebHistory(),
  routes,
});

router.beforeEach(async (to) => {
  // Telegram Mini App 查看邮件页：完全独立，不走主站登录守卫、不触发主站 session 检查
  if (to.meta.tma) {
    return true;
  }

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

  if (to.path === '/login' || to.path === '/forgot-password') {
    return auth.authenticated ? { path: '/inbox' } : true;
  }

  if (!auth.authenticated) {
    return { path: '/login' };
  }

  const isMobile = typeof window !== 'undefined' ? window.innerWidth < 768 : false;
  const settingsRedirect = resolveSettingsRedirect(to, isMobile);
  if (settingsRedirect) {
    return settingsRedirect;
  }

  return true;
});
