<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { FolderRole, MessageListParams } from '@/api/client';
import AppShell from '@/components/layout/AppShell.vue';
import MailListItem from '@/components/mail/MailListItem.vue';
import MailReader from '@/components/mail/MailReader.vue';
import OtpFloatingBar from '@/components/mail/OtpFloatingBar.vue';
import {
  SBadge,
  SButton,
  SChip,
  SDialog,
  SEmptyState,
  SIcon,
  SIconButton,
  SMenu,
  SSkeleton,
} from '@/components/ui';
import { messages } from '@/i18n/zh-CN';
import { useAccountsStore } from '@/stores/accounts';
import { useFoldersStore } from '@/stores/folders';
import { useMessagesStore } from '@/stores/messages';
import { usePreferencesStore } from '@/stores/preferences';
import { useToastStore } from '@/stores/toast';
import { groupMessagesByDate } from '@/utils/listGroups';

const DESKTOP_MIN_WIDTH = 1200;
const PULL_DAMPING = 0.55;
const PULL_TRIGGER_DY = 70;
const PULL_TRIGGER_DISTANCE = Math.round(PULL_TRIGGER_DY * PULL_DAMPING);
const PULL_MAX_OFFSET = 96;

const route = useRoute();
const router = useRouter();
const accountsStore = useAccountsStore();
const foldersStore = useFoldersStore();
const messagesStore = useMessagesStore();
const preferencesStore = usePreferencesStore();
const toastStore = useToastStore();

const searchInput = ref('');
const debouncedQuery = ref('');
const activeFilter = ref<'all' | 'unread' | 'starred' | 'attachments'>('all');
const batchMode = ref(false);
const shortcutsOpen = ref(false);
const moveBatchOpen = ref(false);
const permanentDeletePending = ref<{
  ids: string[];
  permanentCount: number;
  moveToTrashCount: number;
} | null>(null);
const searchInputRef = ref<HTMLInputElement | null>(null);
const sentinelRef = ref<HTMLElement | null>(null);
const listScrollRef = ref<HTMLElement | null>(null);
const pullRefreshing = ref(false);
const pullDistance = ref(0);
const isDesktop = ref(
  typeof window !== 'undefined' ? window.innerWidth >= DESKTOP_MIN_WIDTH : true,
);

let debounceTimer: number | null = null;
let observer: IntersectionObserver | null = null;
let pullStartY = 0;

function onViewportResize(): void {
  isDesktop.value = window.innerWidth >= DESKTOP_MIN_WIDTH;
}

const forceSwipeDemo = computed(() => route.query.swipe === '1');
const effectiveDensity = computed(() =>
  route.query.density === 'compact' ? 'compact' : preferencesStore.listDensity,
);
const groupedMessages = computed(() => groupMessagesByDate(messagesStore.items));
const selectedIdSet = computed(() => new Set(messagesStore.selectedIds));
const selectedCount = computed(() => messagesStore.selectedIds.length);
const allLoadedSelected = computed(
  () => messagesStore.items.length > 0 && selectedCount.value === messagesStore.items.length,
);

// 批量移动目标：仅允许同一账户下的文件夹，跨账户时禁用并提示原因
const selectedAccountIds = computed(() => {
  const ids = new Set<string>();
  for (const m of messagesStore.items) {
    if (selectedIdSet.value.has(m.id)) {
      ids.add(m.accountId);
    }
  }
  return ids;
});

const batchMoveCrossAccount = computed(() => selectedAccountIds.value.size > 1);
const batchMoveFolders = computed(() => {
  if (selectedAccountIds.value.size !== 1) return [];
  const accountId = Array.from(selectedAccountIds.value)[0]!;
  return foldersStore.byAccount.get(accountId) ?? [];
});

// 仅在列表已向下滚动离开顶部时显示“N 封新邮件 ↑”浮标；已在顶部时直接插入列表不遮挡第一封邮件
const newMailPillCount = computed(() => {
  if (!messagesStore.isScrolledDown) return 0;
  return messagesStore.pendingNewCount;
});

function onListScroll(): void {
  const top = listScrollRef.value?.scrollTop ?? 0;
  messagesStore.isScrolledDown = top > 40;
  if (top <= 16 && messagesStore.pendingNewCount > 0) {
    messagesStore.clearPendingNew();
  }
  maybeLoadMoreAtEnd();
}

function scrollToTopForNewMail(): void {
  listScrollRef.value?.scrollTo({ top: 0, behavior: 'smooth' });
  messagesStore.clearPendingNew();
}

const pageTitle = computed(() => {
  if (debouncedQuery.value) return '搜索结果';
  const accountId = typeof route.query.accountId === 'string' ? route.query.accountId : '';
  const folderId = typeof route.query.folderId === 'string' ? route.query.folderId : '';
  if (folderId) {
    const f = foldersStore.items.find((x) => x.id === folderId);
    if (f) return f.name;
  }
  if (accountId) {
    const acc = accountsStore.byId.get(accountId);
    if (acc) return acc.label || acc.email;
  }
  const role = typeof route.query.role === 'string' ? route.query.role : '';
  if (role === 'sent') return messages.nav.sent;
  if (role === 'drafts') return messages.nav.drafts;
  if (role === 'archive') return messages.nav.archive;
  if (role === 'trash') return messages.nav.trash;
  if (route.query.filter === 'starred') return messages.nav.starred;
  return messages.nav.inbox;
});

/**
 * 顶部未读徽标：使用服务端真实计数（统一收件箱 / 账户 / 文件夹），
 * 无可靠总数的视图（搜索、筛选、星标、已发送等）返回 null 不显示徽标。
 */
const unreadBadgeCount = computed<number | null>(() => {
  if (debouncedQuery.value || activeFilter.value !== 'all' || route.query.filter === 'starred') {
    return null;
  }
  const folderId = typeof route.query.folderId === 'string' ? route.query.folderId : '';
  if (folderId) {
    const folder = foldersStore.items.find((f) => f.id === folderId);
    return folder ? (folder.unreadCount ?? 0) : null;
  }
  const accountId = typeof route.query.accountId === 'string' ? route.query.accountId : '';
  if (accountId) {
    const acc = accountsStore.byId.get(accountId);
    return acc ? (acc.unreadCount ?? 0) : null;
  }
  const role = typeof route.query.role === 'string' ? route.query.role : '';
  if (!role || role === 'inbox') {
    return foldersStore.unifiedInboxUnread;
  }
  return null;
});

const moreMenuItems = computed(() => [
  { id: 'batch', label: batchMode.value ? '退出批量选择' : messages.inbox.batchSelect },
  { id: 'refresh', label: messages.inbox.refreshList },
  { id: 'shortcuts', label: messages.inbox.shortcuts },
]);

function buildListParams(): MessageListParams {
  const params: MessageListParams = {};
  const accountId = typeof route.query.accountId === 'string' ? route.query.accountId : undefined;
  const folderId = typeof route.query.folderId === 'string' ? route.query.folderId : undefined;
  const role = typeof route.query.role === 'string' ? (route.query.role as FolderRole) : undefined;

  if (accountId) params.accountId = accountId;
  if (folderId) params.folderId = folderId;
  if (!folderId && !accountId) {
    params.role = role ?? 'inbox';
  }
  if (debouncedQuery.value) params.q = debouncedQuery.value;
  if (activeFilter.value === 'unread') params.unread = true;
  if (activeFilter.value === 'starred' || route.query.filter === 'starred') params.starred = true;
  if (activeFilter.value === 'attachments') params.hasAttachments = true;
  return params;
}

async function refreshList(): Promise<boolean> {
  await messagesStore.fetchList(buildListParams());
  return !messagesStore.error;
}

function maybeLoadMoreAtEnd(): void {
  if (
    !messagesStore.nextCursor ||
    messagesStore.loading ||
    messagesStore.loadingMore ||
    messagesStore.loadMoreError
  ) {
    return;
  }
  const el = listScrollRef.value;
  if (!el || el.clientHeight <= 0) return;
  // 首屏过短，或切换列表后哨兵一直可见时，观察器不一定再次通知。
  if (el.scrollHeight - el.scrollTop <= el.clientHeight + 24) {
    void messagesStore.loadMore();
  }
}

function bindSentinelObserver(el: HTMLElement | null): void {
  observer?.disconnect();
  observer = null;
  if (!el || typeof IntersectionObserver === 'undefined') return;
  observer = new IntersectionObserver(
    (entries) => {
      if (entries.some((entry) => entry.isIntersecting) && !messagesStore.loadMoreError) {
        void messagesStore.loadMore();
      }
    },
    { root: listScrollRef.value ?? null },
  );
  observer.observe(el);
}

watch(sentinelRef, (el) => {
  bindSentinelObserver(el);
  if (el) {
    void nextTick(() => maybeLoadMoreAtEnd());
  }
});

watch(
  [
    () => messagesStore.items.length,
    () => messagesStore.nextCursor,
    () => messagesStore.loading,
    () => messagesStore.loadingMore,
    () => messagesStore.loadMoreError,
  ],
  () => {
    void nextTick(() => maybeLoadMoreAtEnd());
  },
);

watch(searchInput, (val) => {
  if (debounceTimer !== null) window.clearTimeout(debounceTimer);
  debounceTimer = window.setTimeout(() => {
    debouncedQuery.value = val.trim();
  }, 300);
});

watch(
  [
    () => route.query.accountId,
    () => route.query.folderId,
    () => route.query.role,
    () => route.query.filter,
    debouncedQuery,
    activeFilter,
  ],
  () => {
    // 切换文件夹、搜索或筛选条件时清空批量选择
    if (messagesStore.selectedIds.length > 0) {
      messagesStore.clearSelection();
    }
    if (batchMode.value) {
      batchMode.value = false;
    }
    void refreshList();
  },
  { immediate: true },
);

function clearSearch(): void {
  searchInput.value = '';
  debouncedQuery.value = '';
}

function handleOpenMail(id: string): void {
  const clicked = messagesStore.items.find((m) => m.id === id);
  if (clicked?.flags.draft || route.query.role === 'drafts') {
    void router.push({ path: '/compose', query: { draftId: id } });
    return;
  }
  messagesStore.setActive(id, 'user');
  if (!isDesktop.value) {
    void router.push(`/message/${encodeURIComponent(id)}`);
  }
}

function enterBatchWith(id: string): void {
  batchMode.value = true;
  if (!selectedIdSet.value.has(id)) {
    messagesStore.toggleSelect(id);
  }
}

function toggleBatchMode(): void {
  batchMode.value = !batchMode.value;
  if (!batchMode.value) {
    messagesStore.clearSelection();
  }
}

function toggleSelectAllLoaded(): void {
  if (allLoadedSelected.value) {
    messagesStore.clearSelection();
  } else {
    messagesStore.selectAllLoaded();
  }
}

async function onMoreSelect(id: string): Promise<void> {
  if (id === 'batch') toggleBatchMode();
  else if (id === 'refresh') {
    const ok = await refreshList();
    toastStore.show(
      ok ? messages.inbox.refreshSuccess : messages.inbox.refreshFailed,
      ok ? 'success' : 'danger',
    );
  } else if (id === 'shortcuts') {
    shortcutsOpen.value = true;
  }
}

function countPermanentDeleteIds(ids: string[]): number {
  if (route.query.role === 'trash') return ids.length;
  const folderId = typeof route.query.folderId === 'string' ? route.query.folderId : '';
  if (folderId && foldersStore.items.find((f) => f.id === folderId)?.role === 'trash') {
    return ids.length;
  }
  const trashFolderIds = new Set(
    foldersStore.items.filter((f) => f.role === 'trash').map((f) => f.id),
  );
  if (trashFolderIds.size === 0) return 0;
  let count = 0;
  for (const id of ids) {
    const msg = messagesStore.items.find((m) => m.id === id);
    if (msg && trashFolderIds.has(msg.folderId)) {
      count += 1;
    }
  }
  return count;
}

async function executeDelete(
  ids: string[],
  permanentCount: number,
  moveToTrashCount: number,
): Promise<void> {
  if (ids.length === 0) return;
  const ok = await messagesStore.batchOptimistic(ids, 'delete');
  if (ok) {
    if (permanentCount > 0 && moveToTrashCount > 0) {
      toastStore.show(
        messages.inbox.permanentDeleteMixedSuccess(permanentCount, moveToTrashCount),
        'info',
      );
    } else if (permanentCount > 0) {
      toastStore.show(messages.inbox.permanentDeleteSuccess(permanentCount), 'info');
    } else if (batchMode.value) {
      toastStore.show(`已处理 ${ids.length} 封邮件`, 'success');
    }
    if (messagesStore.selectedIds.length === 0) batchMode.value = false;
  }
}

function requestDelete(ids: string[]): void {
  if (ids.length === 0) return;
  const permanentCount = countPermanentDeleteIds(ids);
  if (permanentCount > 0) {
    permanentDeletePending.value = {
      ids: [...ids],
      permanentCount,
      moveToTrashCount: ids.length - permanentCount,
    };
    return;
  }
  void executeDelete(ids, 0, ids.length);
}

async function confirmPermanentDelete(): Promise<void> {
  const pending = permanentDeletePending.value;
  if (!pending) return;
  permanentDeletePending.value = null;
  await executeDelete(pending.ids, pending.permanentCount, pending.moveToTrashCount);
}

async function runBatch(
  action: 'markRead' | 'markUnread' | 'star' | 'archive' | 'delete',
): Promise<void> {
  const ids = [...messagesStore.selectedIds];
  if (ids.length === 0) return;
  if (action === 'delete') {
    requestDelete(ids);
    return;
  }
  const ok = await messagesStore.batchOptimistic(ids, action);
  if (ok) {
    toastStore.show(`已处理 ${ids.length} 封邮件`, 'success');
    if (messagesStore.selectedIds.length === 0) batchMode.value = false;
  }
}

async function runBatchMove(folderId: string): Promise<void> {
  moveBatchOpen.value = false;
  const ids = [...messagesStore.selectedIds];
  if (ids.length === 0) return;
  const ok = await messagesStore.batchOptimistic(ids, 'move', folderId);
  if (ok) {
    toastStore.show(`已移动 ${ids.length} 封邮件`, 'success');
    batchMode.value = false;
  }
}

// 手机端跟手下拉刷新（展示文案与松手触发共用同一阈值，对应约 70px 手指位移）
const pullReadyToRefresh = computed(() => pullDistance.value >= PULL_TRIGGER_DISTANCE);
const pullStatusText = computed(() => {
  if (pullRefreshing.value) return messages.inbox.pullRefreshHint;
  if (pullReadyToRefresh.value) return messages.inbox.releaseToRefresh;
  if (pullDistance.value > 0) return messages.inbox.pullToRefresh;
  return '';
});

function onListTouchStart(e: TouchEvent): void {
  if ((listScrollRef.value?.scrollTop ?? 0) === 0 && !pullRefreshing.value) {
    pullStartY = e.touches[0]?.clientY ?? 0;
  } else {
    pullStartY = 0;
  }
}

function onListTouchMove(e: TouchEvent): void {
  if (!pullStartY || pullRefreshing.value) return;
  if ((listScrollRef.value?.scrollTop ?? 0) > 0) {
    pullStartY = 0;
    pullDistance.value = 0;
    return;
  }
  const dy = (e.touches[0]?.clientY ?? 0) - pullStartY;
  pullDistance.value = dy > 0 ? Math.min(PULL_MAX_OFFSET, Math.round(dy * PULL_DAMPING)) : 0;
}

function onListTouchCancel(): void {
  pullStartY = 0;
  pullDistance.value = 0;
}

async function onListTouchEnd(): Promise<void> {
  if (!pullStartY) return;
  const shouldRefresh = pullReadyToRefresh.value;
  pullStartY = 0;
  pullDistance.value = 0;
  if (shouldRefresh && !pullRefreshing.value) {
    pullRefreshing.value = true;
    const ok = await refreshList();
    pullRefreshing.value = false;
    if (!ok) {
      toastStore.show(messages.inbox.refreshFailed, 'danger');
    }
  }
}

function scrollRowIntoView(id: string): void {
  void nextTick(() => {
    const container = listScrollRef.value;
    if (!container) return;
    const rows = container.querySelectorAll<HTMLElement>('[data-message-id]');
    for (const row of rows) {
      if (row.dataset.messageId === id) {
        if (typeof row.scrollIntoView === 'function') {
          row.scrollIntoView({ block: 'nearest' });
        }
        break;
      }
    }
  });
}

function hasBlockingOverlayOpen(): boolean {
  if (shortcutsOpen.value || moveBatchOpen.value || Boolean(permanentDeletePending.value)) {
    return true;
  }
  if (typeof document === 'undefined') return false;
  if (document.querySelector('[role="menu"]')) return true;
  const dialogs = document.querySelectorAll<HTMLElement>('[role="dialog"][aria-modal="true"]');
  for (const dlg of dialogs) {
    if (dlg.getAttribute('aria-hidden') !== 'true') return true;
  }
  return false;
}

// 桌面键盘快捷键
function onKeydown(e: KeyboardEvent): void {
  const target = e.target as HTMLElement | null;
  if (
    target &&
    (target.tagName === 'INPUT' ||
      target.tagName === 'TEXTAREA' ||
      target.tagName === 'SELECT' ||
      target.isContentEditable)
  ) {
    return;
  }
  if (e.metaKey || e.ctrlKey || e.altKey) return;
  if (hasBlockingOverlayOpen()) return;

  if (e.key === '/') {
    e.preventDefault();
    searchInputRef.value?.focus();
    return;
  }

  // 批量选择模式下不触发单封邮件的归档/删除/星标/未读等快捷键
  if (batchMode.value) return;

  const list = messagesStore.items;
  const idx = list.findIndex((m) => m.id === messagesStore.activeId);

  if (e.key === 'j') {
    const nextIdx = idx < 0 ? 0 : Math.min(idx + 1, list.length - 1);
    const next = list[nextIdx];
    if (next) {
      messagesStore.setActive(next.id, 'user');
      scrollRowIntoView(next.id);
    }
  } else if (e.key === 'k') {
    const prevIdx = idx < 0 ? 0 : Math.max(idx - 1, 0);
    const prev = list[prevIdx];
    if (prev) {
      messagesStore.setActive(prev.id, 'user');
      scrollRowIntoView(prev.id);
    }
  } else if ((e.key === 'o' || e.key === 'Enter') && messagesStore.activeId) {
    handleOpenMail(messagesStore.activeId);
  } else if (e.key === 'e' && messagesStore.activeId) {
    void messagesStore.batchOptimistic([messagesStore.activeId], 'archive');
  } else if (e.key === '#' && messagesStore.activeId) {
    requestDelete([messagesStore.activeId]);
  } else if (e.key === 's' && messagesStore.activeId) {
    const cur = list.find((m) => m.id === messagesStore.activeId);
    if (cur) void messagesStore.patchOptimistic(cur.id, { flagged: !cur.flags.flagged });
  } else if (e.key === 'u' && messagesStore.activeId) {
    void messagesStore.patchOptimistic(messagesStore.activeId, { seen: false });
  }
}

onMounted(() => {
  window.addEventListener('keydown', onKeydown);
  window.addEventListener('resize', onViewportResize);
  void messagesStore.fetchLatestOtp();
  if (sentinelRef.value) {
    bindSentinelObserver(sentinelRef.value);
  }
});

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown);
  window.removeEventListener('resize', onViewportResize);
  observer?.disconnect();
  if (debounceTimer !== null) window.clearTimeout(debounceTimer);
});
</script>

<template>
  <AppShell :title="pageTitle" no-body-scroll>
    <template #topbar-badge>
      <SBadge
        v-if="unreadBadgeCount !== null && unreadBadgeCount > 0"
        variant="brand"
        class="tnum"
        data-testid="topbar-unread-badge"
      >
        {{ unreadBadgeCount }} 未读
      </SBadge>
    </template>

    <template #topbar-right>
      <SMenu :items="moreMenuItems" @select="onMoreSelect" />
    </template>

    <div class="inbox-split">
      <!-- 邮件列表栏 -->
      <section class="list-pane" aria-label="邮件列表">
        <div class="list-controls">
          <div class="search-wrap">
            <input
              ref="searchInputRef"
              v-model="searchInput"
              type="search"
              class="search-input"
              :placeholder="messages.inbox.searchPlaceholder"
              aria-label="搜索邮件"
            />
          </div>

          <div class="filter-bar">
            <div class="filter-chips" role="group" aria-label="快速筛选">
              <SChip :active="activeFilter === 'all'" @click="activeFilter = 'all'">
                {{ messages.inbox.filterAll }}
              </SChip>
              <SChip :active="activeFilter === 'unread'" @click="activeFilter = 'unread'">
                {{ messages.inbox.filterUnread }}
              </SChip>
              <SChip :active="activeFilter === 'starred'" @click="activeFilter = 'starred'">
                {{ messages.inbox.filterStarred }}
              </SChip>
              <SChip :active="activeFilter === 'attachments'" @click="activeFilter = 'attachments'">
                {{ messages.inbox.filterAttachments }}
              </SChip>
            </div>
            <SButton variant="ghost" size="sm" class="desktop-batch-btn" @click="toggleBatchMode">
              {{ batchMode ? messages.common.cancel : messages.inbox.batchSelect }}
            </SButton>
          </div>
        </div>

        <!-- 搜索结果横幅 -->
        <div v-if="debouncedQuery" class="search-banner">
          <span>{{ messages.inbox.searchResultBanner(debouncedQuery) }}</span>
          <SButton variant="ghost" size="sm" @click="clearSearch">
            {{ messages.inbox.clearSearch }}
          </SButton>
        </div>

        <!-- 批量操作栏 -->
        <div v-if="batchMode" class="batch-bar" data-testid="batch-bar">
          <div class="batch-bar__left">
            <span>{{ messages.inbox.selectedCount(selectedCount) }}</span>
            <SButton
              variant="ghost"
              size="sm"
              :disabled="messagesStore.items.length === 0"
              data-testid="batch-select-all"
              @click="toggleSelectAllLoaded"
            >
              {{ allLoadedSelected ? messages.inbox.deselectAll : messages.inbox.selectAllLoaded }}
            </SButton>
          </div>
          <div class="batch-actions">
            <SButton
              variant="ghost"
              size="sm"
              :disabled="selectedCount === 0"
              data-testid="batch-mark-read"
              @click="runBatch('markRead')"
            >
              {{ messages.inbox.markRead }}
            </SButton>
            <SButton
              variant="ghost"
              size="sm"
              :disabled="selectedCount === 0"
              data-testid="batch-mark-unread"
              @click="runBatch('markUnread')"
            >
              {{ messages.inbox.markUnread }}
            </SButton>
            <SButton
              variant="ghost"
              size="sm"
              :disabled="selectedCount === 0"
              data-testid="batch-star"
              @click="runBatch('star')"
            >
              {{ messages.inbox.star }}
            </SButton>
            <SButton
              variant="ghost"
              size="sm"
              :disabled="selectedCount === 0"
              data-testid="batch-archive"
              @click="runBatch('archive')"
            >
              {{ messages.inbox.archive }}
            </SButton>
            <SButton
              variant="ghost"
              size="sm"
              :disabled="selectedCount === 0 || batchMoveCrossAccount"
              :title="batchMoveCrossAccount ? messages.inbox.crossAccountMoveDisabled : undefined"
              data-testid="batch-move"
              @click="moveBatchOpen = true"
            >
              {{ messages.inbox.move }}
            </SButton>
            <SButton
              variant="danger-soft"
              size="sm"
              :disabled="selectedCount === 0"
              data-testid="batch-delete"
              @click="runBatch('delete')"
            >
              {{ messages.inbox.delete }}
            </SButton>
          </div>
          <div
            v-if="batchMoveCrossAccount"
            class="batch-cross-hint"
            role="note"
            data-testid="batch-cross-account-hint"
          >
            {{ messages.inbox.crossAccountMoveDisabled }}
          </div>
        </div>

        <!-- 手机端首次滑动提示（关闭后 localStorage 记住不再出现） -->
        <div
          v-if="!preferencesStore.swipeTipDismissed && !forceSwipeDemo"
          class="swipe-tip"
          data-testid="swipe-tip"
          role="note"
        >
          <span>{{ messages.inbox.swipeTip }}</span>
          <SIconButton
            :label="messages.inbox.swipeTipClose"
            @click="preferencesStore.dismissSwipeTip()"
          >
            <SIcon name="close" :size="16" />
          </SIconButton>
        </div>

        <!-- 顶部最新验证码悬浮条 -->
        <OtpFloatingBar
          v-if="preferencesStore.otpExtraction && messagesStore.latestOtp"
          :item="messagesStore.latestOtp"
          @open="handleOpenMail"
          @dismiss="messagesStore.dismissLatestOtp()"
          @expired="messagesStore.latestOtp = null"
        />

        <!-- 列表滚动区容器：新邮件浮标相对此容器顶部定位，避免被上方横幅/批量栏/验证码条遮挡 -->
        <div class="list-scroll-wrap">
          <button
            v-if="newMailPillCount > 0"
            type="button"
            class="new-mail-pill"
            data-testid="new-mail-pill"
            @click="scrollToTopForNewMail"
          >
            {{ newMailPillCount }} 封新邮件 ↑
          </button>

          <div
            v-if="pullStatusText"
            class="pull-banner"
            :style="pullDistance > 0 ? { height: `${Math.max(32, pullDistance)}px` } : undefined"
            role="status"
            data-testid="pull-refresh-banner"
          >
            {{ pullStatusText }}
          </div>

          <!-- 列表滚动区 -->
          <div
            ref="listScrollRef"
            class="list-scroll"
            aria-label="邮件条目"
            @scroll.passive="onListScroll"
            @touchstart.passive="onListTouchStart"
            @touchmove.passive="onListTouchMove"
            @touchend.passive="onListTouchEnd"
            @touchcancel.passive="onListTouchCancel"
          >
            <div
              v-if="messagesStore.loading && messagesStore.items.length === 0"
              class="skeleton-wrap"
            >
              <SSkeleton v-for="i in 6" :key="i" height="74px" radius="var(--radius-sm)" />
            </div>

            <SEmptyState
              v-else-if="messagesStore.error"
              icon="alert"
              :title="messages.inbox.errorTitle"
              :description="messagesStore.error"
            >
              <template #action>
                <SButton variant="secondary" @click="refreshList">{{
                  messages.inbox.retry
                }}</SButton>
              </template>
            </SEmptyState>

            <SEmptyState
              v-else-if="messagesStore.items.length === 0"
              icon="inbox"
              :title="messages.inbox.emptyTitle"
              :description="messages.inbox.emptyDesc"
            />

            <template v-else>
              <section
                v-for="(group, gIdx) in groupedMessages"
                :key="group.key"
                class="date-group"
                :aria-label="group.label"
              >
                <div class="date-group-header">{{ group.label }}</div>
                <div class="date-group-list" role="list" :aria-label="`${group.label}的邮件`">
                  <MailListItem
                    v-for="(item, idx) in group.items"
                    :key="item.id"
                    :item="item"
                    :account="accountsStore.byId.get(item.accountId)"
                    :active="item.id === messagesStore.activeId"
                    :batch-mode="batchMode"
                    :checked="selectedIdSet.has(item.id)"
                    :density="effectiveDensity"
                    :show-snippet="preferencesStore.showSnippet"
                    :otp-extraction="preferencesStore.otpExtraction"
                    :force-swiped-left="forceSwipeDemo && gIdx === 0 && idx === 1"
                    @open="handleOpenMail"
                    @toggle-select="messagesStore.toggleSelect"
                    @enter-batch="enterBatchWith"
                    @toggle-star="
                      (id) => messagesStore.patchOptimistic(id, { flagged: !item.flags.flagged })
                    "
                    @archive="(id) => messagesStore.batchOptimistic([id], 'archive')"
                    @delete="(id) => requestDelete([id])"
                    @mark-read="(id) => messagesStore.patchOptimistic(id, { seen: true })"
                  />
                </div>
              </section>
              <div ref="sentinelRef" class="sentinel" data-testid="list-sentinel">
                <span v-if="messagesStore.loadingMore">{{ messages.inbox.loadingMore }}</span>
                <div
                  v-else-if="messagesStore.loadMoreError"
                  class="load-more-error"
                  role="alert"
                  data-testid="load-more-error"
                >
                  <span>{{ messagesStore.loadMoreError }}</span>
                  <SButton
                    variant="secondary"
                    size="sm"
                    data-testid="load-more-retry"
                    @click="messagesStore.loadMore()"
                  >
                    {{ messages.inbox.retry }}
                  </SButton>
                </div>
              </div>
            </template>
          </div>
        </div>
      </section>

      <!-- 桌面端右侧阅读预览：仅在宽屏挂载，避免手机/平板后台加载正文与误标已读 -->
      <section v-if="isDesktop" class="desktop-reader" aria-label="邮件阅读预览">
        <MailReader
          :message-id="messagesStore.activeId"
          :auto-mark-read="messagesStore.activeSelectionSource === 'user'"
        />
      </section>
    </div>

    <!-- 键盘快捷键弹窗 -->
    <SDialog :open="shortcutsOpen" :title="messages.inbox.shortcuts" @close="shortcutsOpen = false">
      <ul class="shortcut-list">
        <li><kbd>j</kbd> / <kbd>k</kbd> <span>下一封 / 上一封邮件</span></li>
        <li><kbd>o</kbd> / <kbd>Enter</kbd> <span>打开当前邮件</span></li>
        <li><kbd>e</kbd> <span>归档当前邮件</span></li>
        <li><kbd>#</kbd> <span>删除当前邮件</span></li>
        <li><kbd>s</kbd> <span>切换星标</span></li>
        <li><kbd>u</kbd> <span>标为未读</span></li>
        <li><kbd>/</kbd> <span>聚焦搜索框</span></li>
      </ul>
    </SDialog>

    <!-- 批量移动文件夹弹窗（仅列出所选账户的文件夹） -->
    <SDialog :open="moveBatchOpen" :title="messages.inbox.moveTitle" @close="moveBatchOpen = false">
      <div v-if="batchMoveFolders.length === 0" class="empty-msg">
        {{ messages.inbox.noTargetFolders }}
      </div>
      <div v-else class="folder-list" data-testid="batch-move-folder-list">
        <button
          v-for="f in batchMoveFolders"
          :key="f.id"
          type="button"
          class="folder-item"
          @click="runBatchMove(f.id)"
        >
          <span>{{ f.name }}</span>
          <span class="mono folder-path">{{ f.path }}</span>
        </button>
      </div>
    </SDialog>

    <!-- 永久删除确认弹窗（回收站邮件） -->
    <SDialog
      :open="Boolean(permanentDeletePending)"
      :title="messages.inbox.permanentDeleteTitle"
      @close="permanentDeletePending = null"
    >
      <p v-if="permanentDeletePending" class="empty-msg" data-testid="permanent-delete-dialog">
        {{
          permanentDeletePending.moveToTrashCount > 0
            ? messages.inbox.permanentDeleteMixedDesc(
                permanentDeletePending.permanentCount,
                permanentDeletePending.moveToTrashCount,
              )
            : messages.inbox.permanentDeleteDesc(permanentDeletePending.permanentCount)
        }}
      </p>
      <template #footer>
        <SButton variant="secondary" size="sm" @click="permanentDeletePending = null">
          {{ messages.common.cancel }}
        </SButton>
        <SButton
          variant="danger"
          size="sm"
          data-testid="permanent-delete-confirm"
          @click="confirmPermanentDelete"
        >
          {{ messages.inbox.permanentDeleteConfirm }}
        </SButton>
      </template>
    </SDialog>
  </AppShell>
</template>

<style scoped>
.inbox-split {
  flex: 1;
  min-height: 0;
  height: 100%;
  display: flex;
  overflow: hidden;
}

.list-pane {
  position: relative;
  width: var(--list-width-desktop);
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  min-height: 0;
  height: 100%;
  overflow: hidden;
  background: var(--color-bg-surface);
  border-right: 1px solid var(--color-border-default);
  min-width: 0;
}

.list-scroll-wrap {
  position: relative;
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.new-mail-pill {
  position: absolute;
  top: 12px;
  left: 50%;
  transform: translateX(-50%);
  z-index: var(--z-sticky);
  padding: 6px 14px;
  border-radius: var(--radius-full);
  background: var(--color-brand);
  color: #ffffff;
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
  box-shadow: var(--shadow-md);
  cursor: pointer;
}

.new-mail-pill:hover {
  background: var(--color-brand-hover);
}

.list-controls {
  padding: 10px 12px;
  border-bottom: 1px solid var(--color-border-subtle);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.search-input {
  width: 100%;
  height: 36px;
  padding: 0 12px;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface-subtle);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}

.search-input:focus {
  outline: none;
  background: var(--color-bg-input);
  border-color: var(--color-border-focus);
  box-shadow: var(--shadow-focus);
}

.filter-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
}

.filter-chips {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.search-banner {
  padding: 6px 12px;
  background: var(--color-info-soft);
  color: var(--color-info-text);
  border-bottom: 1px solid var(--color-info-border);
  font-size: var(--text-xs);
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.batch-bar {
  padding: 8px 12px;
  background: var(--color-brand-soft);
  border-bottom: 1px solid var(--color-brand-border);
  color: var(--color-brand-text);
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  flex-wrap: wrap;
}

.batch-bar__left {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.batch-actions {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-wrap: wrap;
}

.batch-cross-hint {
  width: 100%;
  font-size: 11px;
  font-weight: var(--weight-regular);
  color: var(--color-warning-text);
}

.swipe-tip {
  display: none;
}

.pull-banner {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 32px;
  padding: 6px 8px;
  text-align: center;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  background: var(--color-bg-surface-subtle);
  border-bottom: 1px solid var(--color-border-subtle);
  transition: height var(--duration-fast) var(--ease-standard);
}

.list-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
}

.date-group-header {
  position: sticky;
  top: 0;
  z-index: 5;
  padding: 5px 14px;
  font-size: 11px;
  font-weight: var(--weight-semibold);
  color: var(--color-text-secondary);
  background: var(--color-bg-surface-subtle);
  border-bottom: 1px solid var(--color-border-subtle);
  letter-spacing: 0.02em;
}

.skeleton-wrap {
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.sentinel {
  padding: 12px;
  text-align: center;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.load-more-error {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  color: var(--color-danger-text);
}

.desktop-reader {
  flex: 1;
  min-width: 0;
  min-height: 0;
  height: 100%;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}

.shortcut-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
  font-size: var(--text-sm);
}

.shortcut-list li {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

kbd {
  display: inline-block;
  padding: 2px 7px;
  border-radius: var(--radius-xs);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface-subtle);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.folder-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.folder-item {
  width: 100%;
  min-height: 40px;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  background: var(--color-bg-surface);
  cursor: pointer;
}

.folder-item:hover {
  background: var(--color-bg-hover);
}

.folder-path {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.empty-msg {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

/* 平板与手机：列表全宽，点击进入 /message/:id */
@media (max-width: 1199px) {
  .list-pane {
    width: 100%;
    border-right: none;
  }
}

@media (max-width: 767px) {
  .desktop-batch-btn {
    display: none;
  }

  .folder-item {
    min-height: var(--touch-target);
  }

  .swipe-tip {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 4px 6px 4px 12px;
    font-size: var(--text-xs);
    color: var(--color-info-text);
    background: var(--color-info-soft);
    border-bottom: 1px solid var(--color-info-border);
  }
}

@media (prefers-reduced-motion: reduce) {
  .pull-banner {
    transition: none;
  }
}
</style>
