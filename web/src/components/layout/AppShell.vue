<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import { SDrawer, SIcon, SIconButton } from '@/components/ui';
import { messages } from '@/i18n/zh-CN';
import { useAccountsStore } from '@/stores/accounts';

defineProps<{
  title: string;
}>();

const route = useRoute();
const accountsStore = useAccountsStore();
const drawerOpen = ref(false);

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

function closeDrawer(): void {
  drawerOpen.value = false;
}

onMounted(() => {
  void accountsStore.fetchAccounts();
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
          :class="[
            'nav-item',
            {
              'is-active':
                item.key === 'inbox' &&
                isPathActive('/inbox') &&
                !route.query.role &&
                !route.query.filter,
            },
          ]"
        >
          <SIcon :name="item.icon" :size="16" />
          <span class="nav-item-label">{{ item.label }}</span>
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
        <RouterLink
          v-for="acc in accountsStore.items"
          :key="acc.id"
          :to="`/inbox?accountId=${encodeURIComponent(acc.id)}`"
          class="nav-item"
        >
          <span class="acc-dot" :style="{ background: acc.color || 'var(--acc-cobalt)' }" />
          <span class="nav-item-label">{{ acc.label || acc.email }}</span>
          <span v-if="acc.unreadCount" class="nav-count">{{ acc.unreadCount }}</span>
        </RouterLink>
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
          :class="[
            'nav-item',
            {
              'is-active':
                item.key === 'inbox' &&
                isPathActive('/inbox') &&
                !route.query.role &&
                !route.query.filter,
            },
          ]"
          @click="closeDrawer"
        >
          <SIcon :name="item.icon" :size="16" />
          <span class="nav-item-label">{{ item.label }}</span>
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
        <RouterLink
          v-for="acc in accountsStore.items"
          :key="acc.id"
          :to="`/inbox?accountId=${encodeURIComponent(acc.id)}`"
          class="nav-item"
          @click="closeDrawer"
        >
          <span class="acc-dot" :style="{ background: acc.color || 'var(--acc-cobalt)' }" />
          <span class="nav-item-label">{{ acc.label || acc.email }}</span>
          <span v-if="acc.unreadCount" class="nav-count">{{ acc.unreadCount }}</span>
        </RouterLink>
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
            class="shell-menu-btn"
            :label="messages.nav.openSidebar"
            @click="drawerOpen = true"
          >
            <SIcon name="menu" :size="20" />
          </SIconButton>
          <slot name="topbar-left" />
          <h1 class="shell-topbar__title">{{ title }}</h1>
        </div>
        <div class="shell-topbar__right">
          <slot name="topbar-right" />
        </div>
      </header>

      <main class="shell-body">
        <slot />
      </main>
    </div>

    <!-- 手机端底部 Tab 栏（适配安全区） -->
    <nav class="mobile-bottom-bar" aria-label="底部主导航">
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
  min-height: 100vh;
  width: 100%;
  background: var(--color-bg-app);
}

.shell-sidebar {
  width: var(--sidebar-width);
  background: var(--color-bg-sidebar);
  border-right: 1px solid var(--color-border-default);
  display: flex;
  flex-direction: column;
  height: 100vh;
  position: sticky;
  top: 0;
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
  overflow-y: auto;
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
  display: flex;
  flex-direction: column;
  min-height: 100vh;
}

.shell-topbar {
  position: sticky;
  top: 0;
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
  display: flex;
  flex-direction: column;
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
