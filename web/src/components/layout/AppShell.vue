<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import { SDrawer, SIcon, SIconButton } from '@/components/ui';
import { messages } from '@/i18n/zh-CN';
import { useAccountsStore } from '@/stores/accounts';
import { useFoldersStore } from '@/stores/folders';
import { usePwaStore } from '@/stores/pwa';
import { useRealtimeStore } from '@/stores/realtime';
import { buildOAuthStartUrl, resolveOAuthProvider } from '@/utils/oauth';

withDefaults(
  defineProps<{
    title: string;
    hideDrawerToggle?: boolean;
    hideMobileNav?: boolean;
    noBodyScroll?: boolean;
  }>(),
  {
    hideDrawerToggle: false,
    hideMobileNav: false,
    noBodyScroll: false,
  },
);

const route = useRoute();
const accountsStore = useAccountsStore();
const foldersStore = useFoldersStore();
const pwaStore = usePwaStore();
const realtimeStore = useRealtimeStore();
const drawerOpen = ref(false);
const expandedAccounts = ref<Record<string, boolean>>({});

const authErrorAccounts = computed(() =>
  accountsStore.items.filter((a) => a.status === 'auth_error'),
);

const firstOAuthErrorAccount = computed(
  () => authErrorAccounts.value.find((a) => a.authType === 'oauth2') ?? null,
);

function startOAuthReauth(): void {
  const acc = firstOAuthErrorAccount.value;
  if (!acc) return;
  const provider = resolveOAuthProvider(acc.providerId, acc.email);
  window.location.assign(buildOAuthStartUrl(provider, acc.id));
}

const unifiedItems = [
  { key: 'inbox', label: messages.nav.inbox, icon: 'inbox' as const, to: '/inbox' },
  {
    key: 'starred',
    label: messages.nav.starred,
    icon: 'star' as const,
    to: '/inbox?filter=starred',
  },
  { key: 'sent', label: messages.nav.sent, icon: 'send' as const, to: '/inbox?role=sent' },
  { key: 'drafts', label: messages.nav.drafts, icon: 'draft' as const, to: '/inbox?role=drafts' },
  {
    key: 'archive',
    label: messages.nav.archive,
    icon: 'archive' as const,
    to: '/inbox?role=archive',
  },
  { key: 'trash', label: messages.nav.trash, icon: 'trash' as const, to: '/inbox?role=trash' },
];

function isPathActive(prefix: string): boolean {
  return route.path === prefix || route.path.startsWith(`${prefix}/`);
}

function isUnifiedActive(key: string): boolean {
  if (!isPathActive('/inbox') || route.query.accountId || route.query.folderId) return false;
  if (key === 'inbox') return !route.query.role && !route.query.filter;
  if (key === 'starred') return route.query.filter === 'starred';
  return route.query.role === key;
}

function toggleAccountExpand(id: string): void {
  expandedAccounts.value[id] = !expandedAccounts.value[id];
}

function closeDrawer(): void {
  drawerOpen.value = false;
}

onMounted(() => {
  void accountsStore.fetchAccounts();
  void foldersStore.fetchFolders();
});
</script>

<template>
  <div class="shell">
    <!-- 桌面端固定左侧栏 -->
    <aside class="shell-sidebar shell-sidebar--desktop" aria-label="邮箱与文件夹导航">
      <div class="sidebar-top">
        <RouterLink class="brand-mark" to="/inbox">
          <span class="brand-icon" aria-hidden="true">
            <SIcon name="mail" :size="17" />
          </span>
          <span>{{ messages.app.name }}</span>
        </RouterLink>
        <RouterLink class="compose-cta" to="/compose">
          <SIcon name="compose" :size="16" />
          <span>{{ messages.nav.compose }}</span>
        </RouterLink>
      </div>

      <nav class="sidebar-scroll">
        <div class="sidebar-section-title">{{ messages.nav.unifiedView }}</div>
        <RouterLink
          v-for="item in unifiedItems"
          :key="item.key"
          :to="item.to"
          :class="['nav-item', { 'is-active': isUnifiedActive(item.key) }]"
        >
          <SIcon :name="item.icon" :size="16" />
          <span class="nav-item-label">{{ item.label }}</span>
          <span
            v-if="item.key === 'inbox' && foldersStore.unifiedInboxUnread > 0"
            class="nav-count"
          >
            {{ foldersStore.unifiedInboxUnread }}
          </span>
        </RouterLink>

        <div class="sidebar-section-title">
          <span>{{ messages.nav.accountsSection }} ({{ accountsStore.items.length }})</span>
          <RouterLink class="sidebar-manage-link" to="/accounts">{{
            messages.nav.manage
          }}</RouterLink>
        </div>

        <div v-if="accountsStore.items.length === 0" class="sidebar-empty-accounts">
          {{ messages.nav.noAccountsYet }}
        </div>
        <div v-for="acc in accountsStore.items" :key="acc.id" class="acc-tree">
          <div class="acc-tree-head">
            <RouterLink
              :to="`/inbox?accountId=${encodeURIComponent(acc.id)}`"
              :class="[
                'nav-item',
                { 'is-active': route.query.accountId === acc.id && !route.query.folderId },
              ]"
            >
              <span class="acc-dot" :style="{ background: acc.color || 'var(--acc-cobalt)' }" />
              <span class="nav-item-label">{{ acc.label || acc.email }}</span>
              <span
                v-if="realtimeStore.syncProgress[acc.id]"
                class="sync-badge"
                :title="`正在同步 ${realtimeStore.syncProgress[acc.id]?.done}/${realtimeStore.syncProgress[acc.id]?.total}`"
              >
                {{ realtimeStore.syncProgress[acc.id]?.done }}/{{
                  realtimeStore.syncProgress[acc.id]?.total
                }}
              </span>
              <span v-else-if="acc.unreadCount" class="nav-count">{{ acc.unreadCount }}</span>
            </RouterLink>
            <button
              v-if="(foldersStore.byAccount.get(acc.id) ?? []).length > 0"
              type="button"
              class="tree-toggle"
              :aria-label="`展开或折叠 ${acc.label || acc.email} 的文件夹`"
              @click="toggleAccountExpand(acc.id)"
            >
              {{ expandedAccounts[acc.id] ? '▾' : '▸' }}
            </button>
          </div>
          <div v-if="expandedAccounts[acc.id]" class="acc-tree-folders">
            <RouterLink
              v-for="folder in foldersStore.byAccount.get(acc.id) ?? []"
              :key="folder.id"
              :to="`/inbox?accountId=${encodeURIComponent(acc.id)}&folderId=${encodeURIComponent(folder.id)}`"
              :class="[
                'nav-item nav-item--sub',
                { 'is-active': route.query.folderId === folder.id },
              ]"
            >
              <span class="nav-item-label">{{ folder.name }}</span>
              <span v-if="folder.unreadCount" class="nav-count">{{ folder.unreadCount }}</span>
            </RouterLink>
          </div>
        </div>
      </nav>

      <div class="sidebar-footer">
        <RouterLink
          :class="['nav-item', { 'is-active': isPathActive('/accounts') }]"
          to="/accounts"
        >
          <SIcon name="users" :size="16" />
          <span class="nav-item-label">{{ messages.nav.accounts }}</span>
        </RouterLink>
        <RouterLink
          :class="['nav-item', { 'is-active': isPathActive('/settings') }]"
          to="/settings"
        >
          <SIcon name="settings" :size="16" />
          <span class="nav-item-label">{{ messages.nav.settings }}</span>
        </RouterLink>
      </div>
    </aside>

    <!-- 平板与手机抽屉 -->
    <SDrawer :open="drawerOpen" @close="closeDrawer">
      <div class="sidebar-top">
        <div class="drawer-brand-row">
          <RouterLink class="brand-mark" to="/inbox" @click="closeDrawer">
            <span class="brand-icon" aria-hidden="true">
              <SIcon name="mail" :size="17" />
            </span>
            <span>{{ messages.app.name }}</span>
          </RouterLink>
          <SIconButton :label="messages.nav.closeSidebar" @click="closeDrawer">
            <SIcon name="close" :size="18" />
          </SIconButton>
        </div>
        <RouterLink class="compose-cta" to="/compose" @click="closeDrawer">
          <SIcon name="compose" :size="16" />
          <span>{{ messages.nav.compose }}</span>
        </RouterLink>
      </div>

      <nav class="sidebar-scroll">
        <div class="sidebar-section-title">{{ messages.nav.unifiedView }}</div>
        <RouterLink
          v-for="item in unifiedItems"
          :key="item.key"
          :to="item.to"
          :class="['nav-item', { 'is-active': isUnifiedActive(item.key) }]"
          @click="closeDrawer"
        >
          <SIcon :name="item.icon" :size="16" />
          <span class="nav-item-label">{{ item.label }}</span>
          <span
            v-if="item.key === 'inbox' && foldersStore.unifiedInboxUnread > 0"
            class="nav-count"
          >
            {{ foldersStore.unifiedInboxUnread }}
          </span>
        </RouterLink>

        <div class="sidebar-section-title">
          <span>{{ messages.nav.accountsSection }} ({{ accountsStore.items.length }})</span>
          <RouterLink class="sidebar-manage-link" to="/accounts" @click="closeDrawer">
            {{ messages.nav.manage }}
          </RouterLink>
        </div>

        <div v-if="accountsStore.items.length === 0" class="sidebar-empty-accounts">
          {{ messages.nav.noAccountsYet }}
        </div>
        <div v-for="acc in accountsStore.items" :key="acc.id" class="acc-tree">
          <RouterLink
            :to="`/inbox?accountId=${encodeURIComponent(acc.id)}`"
            class="nav-item"
            @click="closeDrawer"
          >
            <span class="acc-dot" :style="{ background: acc.color || 'var(--acc-cobalt)' }" />
            <span class="nav-item-label">{{ acc.label || acc.email }}</span>
            <span v-if="acc.unreadCount" class="nav-count">{{ acc.unreadCount }}</span>
          </RouterLink>
          <div class="acc-tree-folders">
            <RouterLink
              v-for="folder in foldersStore.byAccount.get(acc.id) ?? []"
              :key="folder.id"
              :to="`/inbox?accountId=${encodeURIComponent(acc.id)}&folderId=${encodeURIComponent(folder.id)}`"
              :class="[
                'nav-item nav-item--sub',
                { 'is-active': route.query.folderId === folder.id },
              ]"
              @click="closeDrawer"
            >
              <span class="nav-item-label">{{ folder.name }}</span>
              <span v-if="folder.unreadCount" class="nav-count">{{ folder.unreadCount }}</span>
            </RouterLink>
          </div>
        </div>
      </nav>

      <div class="sidebar-footer">
        <RouterLink
          :class="['nav-item', { 'is-active': isPathActive('/accounts') }]"
          to="/accounts"
          @click="closeDrawer"
        >
          <SIcon name="users" :size="16" />
          <span class="nav-item-label">{{ messages.nav.accounts }}</span>
        </RouterLink>
        <RouterLink
          :class="['nav-item', { 'is-active': isPathActive('/settings') }]"
          to="/settings"
          @click="closeDrawer"
        >
          <SIcon name="settings" :size="16" />
          <span class="nav-item-label">{{ messages.nav.settings }}</span>
        </RouterLink>
      </div>
    </SDrawer>

    <!-- 主内容区 -->
    <div class="shell-main">
      <header class="shell-topbar">
        <div class="shell-topbar__left">
          <SIconButton
            v-if="!hideDrawerToggle"
            class="shell-menu-btn"
            :label="messages.nav.openSidebar"
            @click="drawerOpen = true"
          >
            <SIcon name="menu" :size="20" />
          </SIconButton>
          <slot name="topbar-left" />
          <h1 class="shell-topbar__title">{{ title }}</h1>
          <slot name="topbar-badge" />
        </div>
        <div class="shell-topbar__right">
          <slot name="topbar-right" />
        </div>
      </header>

      <!-- 全局状态提示条（离线 / 新版本 / 账户认证失效） -->
      <div
        v-if="pwaStore.isOffline"
        class="global-banner global-banner--offline"
        data-testid="offline-banner"
        role="status"
      >
        <SIcon name="alert" :size="15" />
        <span>离线中 · 当前仅可浏览已加载内容，写操作需恢复网络</span>
      </div>
      <div
        v-if="pwaStore.needRefresh"
        class="global-banner global-banner--update"
        data-testid="update-banner"
        role="status"
      >
        <span>有新版本可用</span>
        <button type="button" class="banner-action" @click="pwaStore.applyUpdate()">
          点击刷新
        </button>
      </div>
      <div
        v-if="authErrorAccounts.length > 0"
        class="global-banner global-banner--danger"
        data-testid="auth-error-banner"
        role="alert"
      >
        <SIcon name="alert" :size="15" />
        <span>
          邮箱账户「{{ authErrorAccounts.map((a) => a.label || a.email).join('、') }}」认证已失效
        </span>
        <button
          v-if="firstOAuthErrorAccount"
          type="button"
          class="banner-action"
          data-testid="global-reauth-btn"
          @click="startOAuthReauth"
        >
          重新授权
        </button>
        <RouterLink class="banner-action" to="/accounts">前往处理</RouterLink>
      </div>

      <main
        :class="[
          'shell-body',
          { 'shell-body--no-mobile-nav': hideMobileNav, 'shell-body--fixed': noBodyScroll },
        ]"
      >
        <slot />
      </main>
    </div>

    <!-- 手机端底部 Tab 栏（适配安全区；键盘弹出时隐藏） -->
    <nav v-if="!hideMobileNav" class="mobile-bottom-bar" aria-label="底部主导航">
      <RouterLink
        :class="['mobile-tab', { 'is-active': isPathActive('/inbox') || isPathActive('/message') }]"
        to="/inbox"
      >
        <SIcon name="inbox" :size="20" />
        <span>{{ messages.nav.mobileInbox }}</span>
      </RouterLink>
      <RouterLink :class="['mobile-tab', { 'is-active': isPathActive('/compose') }]" to="/compose">
        <SIcon name="compose" :size="20" />
        <span>{{ messages.nav.mobileCompose }}</span>
      </RouterLink>
      <RouterLink
        :class="['mobile-tab', { 'is-active': isPathActive('/accounts') }]"
        to="/accounts"
      >
        <SIcon name="users" :size="20" />
        <span>{{ messages.nav.mobileAccounts }}</span>
      </RouterLink>
      <RouterLink
        :class="['mobile-tab', { 'is-active': isPathActive('/settings') }]"
        to="/settings"
      >
        <SIcon name="settings" :size="20" />
        <span>{{ messages.nav.mobileSettings }}</span>
      </RouterLink>
    </nav>
  </div>
</template>

<style scoped>
.shell {
  display: flex;
  height: 100vh;
  height: 100dvh;
  width: 100%;
  overflow: hidden;
  overscroll-behavior: none;
  background: var(--color-bg-app);
}

.shell-sidebar {
  width: var(--sidebar-width);
  background: var(--color-bg-sidebar);
  border-right: 1px solid var(--color-border-default);
  display: flex;
  flex-direction: column;
  height: 100%;
  flex-shrink: 0;
  overflow: hidden;
}

.sidebar-top {
  padding: 14px 14px 10px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.drawer-brand-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.brand-mark {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  font-weight: var(--weight-bold);
  font-size: var(--text-lg);
  color: var(--color-text-primary);
  text-decoration: none;
  letter-spacing: -0.02em;
}

.brand-mark:hover {
  text-decoration: none;
}

.brand-icon {
  width: 30px;
  height: 30px;
  border-radius: 8px;
  background: linear-gradient(135deg, #2563eb 0%, #1d4ed8 100%);
  color: #ffffff;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  box-shadow: 0 2px 6px rgba(37, 99, 235, 0.32);
  flex-shrink: 0;
}

.compose-cta {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  min-height: 38px;
  padding: 0 14px;
  border-radius: var(--radius-md);
  background: var(--color-brand);
  color: var(--color-on-brand);
  font-size: var(--text-base);
  font-weight: var(--weight-medium);
  text-decoration: none;
  box-shadow: var(--shadow-xs);
  transition: background var(--duration-fast) var(--ease-standard);
}

.compose-cta:hover {
  background: var(--color-brand-hover);
  text-decoration: none;
}

.sidebar-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: 4px 10px 14px;
}

.sidebar-section-title {
  font-size: 11px;
  font-weight: var(--weight-semibold);
  text-transform: uppercase;
  letter-spacing: 0.05em;
  color: var(--color-text-tertiary);
  padding: 12px 10px 6px;
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.sidebar-manage-link {
  font-size: 11px;
  font-weight: var(--weight-medium);
  text-transform: none;
}

.sidebar-empty-accounts {
  padding: 8px 10px;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.acc-tree-head {
  display: flex;
  align-items: center;
}

.tree-toggle {
  width: 26px;
  height: 28px;
  border-radius: var(--radius-sm);
  color: var(--color-text-tertiary);
  flex-shrink: 0;
}

.tree-toggle:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.acc-tree-folders {
  padding-left: 18px;
  display: flex;
  flex-direction: column;
  gap: 1px;
}

.nav-item {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  border-radius: var(--radius-md);
  font-size: var(--text-sm);
  font-weight: var(--weight-medium);
  color: var(--color-text-secondary);
  text-decoration: none;
  transition:
    background var(--duration-fast) var(--ease-standard),
    color var(--duration-fast) var(--ease-standard);
}

.nav-item--sub {
  padding: 6px 10px;
  font-size: var(--text-xs);
}

.nav-item:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
  text-decoration: none;
}

.nav-item.is-active {
  background: var(--color-brand-soft);
  color: var(--color-brand-text);
  font-weight: var(--weight-semibold);
}

.nav-item-label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.nav-count {
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
}

.acc-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}

.sidebar-footer {
  padding: 10px;
  border-top: 1px solid var(--color-border-subtle);
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.shell-main {
  flex: 1;
  min-width: 0;
  min-height: 0;
  height: 100%;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.shell-topbar {
  flex-shrink: 0;
  z-index: var(--z-sticky);
  min-height: var(--topbar-height);
  padding: env(safe-area-inset-top, 0px) 20px 0;
  background: var(--color-bg-surface);
  border-bottom: 1px solid var(--color-border-default);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.shell-topbar__left,
.shell-topbar__right {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.shell-topbar__title {
  margin: 0;
  font-size: var(--text-md);
  font-weight: var(--weight-semibold);
  color: var(--color-text-primary);
  white-space: nowrap;
}

.shell-menu-btn {
  display: none;
}

.shell-body {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow-y: auto;
  overscroll-behavior: contain;
}

.shell-body--fixed {
  overflow: hidden;
}

.sync-badge {
  font-size: 11px;
  font-variant-numeric: tabular-nums;
  padding: 1px 6px;
  border-radius: var(--radius-full);
  background: var(--color-brand-soft);
  color: var(--color-brand-text);
  white-space: nowrap;
}

.global-banner {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 7px 14px;
  font-size: var(--text-xs);
  font-weight: var(--weight-medium);
  border-bottom: 1px solid var(--color-border-subtle);
  flex-wrap: wrap;
}

.global-banner--offline {
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
}

.global-banner--update {
  background: var(--color-brand-soft);
  color: var(--color-brand-text);
}

.global-banner--danger {
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
}

.banner-action {
  padding: 2px 10px;
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  border: 1px solid currentColor;
  color: inherit;
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
  text-decoration: none;
  cursor: pointer;
}

.mobile-bottom-bar {
  display: none;
}

@media (max-width: 1199px) {
  .shell-sidebar--desktop {
    display: none;
  }

  .shell-menu-btn {
    display: inline-flex;
  }
}

@media (max-width: 767px) {
  .shell-topbar {
    padding: env(safe-area-inset-top, 0px) 12px 0;
  }

  .shell-body {
    padding-bottom: calc(var(--bottombar-height) + env(safe-area-inset-bottom, 0px));
  }

  .shell-body.shell-body--no-mobile-nav {
    padding-bottom: 0;
  }

  .nav-item,
  .compose-cta {
    min-height: var(--touch-target);
  }

  .mobile-bottom-bar {
    display: flex;
    position: fixed;
    left: 0;
    right: 0;
    bottom: 0;
    min-height: calc(var(--bottombar-height) + env(safe-area-inset-bottom, 0px));
    padding: 0 6px env(safe-area-inset-bottom, 0px);
    background: var(--color-bg-surface);
    border-top: 1px solid var(--color-border-default);
    z-index: var(--z-sticky);
    align-items: center;
    justify-content: space-around;
  }

  .mobile-tab {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 2px;
    min-width: 56px;
    min-height: var(--touch-target);
    font-size: 11px;
    font-weight: var(--weight-medium);
    color: var(--color-text-secondary);
    text-decoration: none;
    border-radius: var(--radius-md);
    padding: 4px 8px;
  }

  .mobile-tab:hover {
    text-decoration: none;
  }

  .mobile-tab.is-active {
    color: var(--color-brand-text);
  }
}
</style>
