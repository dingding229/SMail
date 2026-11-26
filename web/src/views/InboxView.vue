<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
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
const searchInputRef = ref<HTMLInputElement | null>(null);
const sentinelRef = ref<HTMLElement | null>(null);
const listScrollRef = ref<HTMLElement | null>(null);
const pullRefreshing = ref(false);

let debounceTimer: number | null = null;
let observer: IntersectionObserver | null = null;
let pullStartY = 0;

const forceSwipeDemo = computed(() => route.query.swipe === '1');
const effectiveDensity = computed(() =>
  route.query.density === 'compact' ? 'compact' : preferencesStore.listDensity,
);
const groupedMessages = computed(() => groupMessagesByDate(messagesStore.items));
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

const unreadCount = computed(() => messagesStore.items.filter((m) => !m.flags.seen).length);

const moreMenuItems = computed(() => [
  { id: 'batch', label: batchMode.value ? '退出批量选择' : messages.inbox.batchSelect },
  { id: 'refresh', label: messages.inbox.syncAll },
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

async function refreshList(): Promise<void> {
  await messagesStore.fetchList(buildListParams());
}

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
  messagesStore.activeId = id;
  if (window.innerWidth < 1200) {
    void router.push(`/message/${encodeURIComponent(id)}`);
  }
}

function enterBatchWith(id: string): void {
  batchMode.value = true;
  if (!messagesStore.selectedIds.includes(id)) {
    messagesStore.toggleSelect(id);
  }
}

function toggleBatchMode(): void {
  batchMode.value = !batchMode.value;
  if (!batchMode.value) {
    messagesStore.clearSelection();
  }
}

function onMoreSelect(id: string): void {
  if (id === 'batch') toggleBatchMode();
  else if (id === 'refresh') {
    void refreshList();
    toastStore.show('已刷新邮件列表', 'info');
  } else if (id === 'shortcuts') {
    shortcutsOpen.value = true;
  }
}

async function runBatch(
  action: 'markRead' | 'markUnread' | 'star' | 'archive' | 'delete',
): Promise<void> {
  const ids = [...messagesStore.selectedIds];
  const ok = await messagesStore.batchOptimistic(ids, action);
  if (ok) {
    toastStore.show(`已处理 ${ids.length} 封邮件`, 'success');
    if (messagesStore.selectedIds.length === 0) batchMode.value = false;
  }
}

async function runBatchMove(folderId: string): Promise<void> {
  moveBatchOpen.value = false;
  const ids = [...messagesStore.selectedIds];
  const ok = await messagesStore.batchOptimistic(ids, 'move', folderId);
  if (ok) {
    toastStore.show(`已移动 ${ids.length} 封邮件`, 'success');
    batchMode.value = false;
  }
}

// 手机端下拉刷新
function onListTouchStart(e: TouchEvent): void {
  if ((listScrollRef.value?.scrollTop ?? 0) === 0) {
    pullStartY = e.touches[0]?.clientY ?? 0;
  } else {
    pullStartY = 0;
  }
}

async function onListTouchEnd(e: TouchEvent): Promise<void> {
  if (!pullStartY) return;
  const dy = (e.changedTouches[0]?.clientY ?? 0) - pullStartY;
  pullStartY = 0;
  if (dy > 70 && !pullRefreshing.value) {
    pullRefreshing.value = true;
    await refreshList();
    pullRefreshing.value = false;
  }
}

// 桌面键盘快捷键
function onKeydown(e: KeyboardEvent): void {
  const target = e.target as HTMLElement | null;
  if (
    target &&
    (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable)
  ) {
    return;
  }
  if (e.metaKey || e.ctrlKey || e.altKey) return;

  const list = messagesStore.items;
  const idx = list.findIndex((m) => m.id === messagesStore.activeId);

  if (e.key === '/') {
    e.preventDefault();
    searchInputRef.value?.focus();
  } else if (e.key === 'j') {
    const next = list[Math.min(idx + 1, list.length - 1)];
    if (next) messagesStore.activeId = next.id;
  } else if (e.key === 'k') {
    const prev = list[Math.max(idx - 1, 0)];
    if (prev) messagesStore.activeId = prev.id;
  } else if ((e.key === 'o' || e.key === 'Enter') && messagesStore.activeId) {
    handleOpenMail(messagesStore.activeId);
  } else if (e.key === 'e' && messagesStore.activeId) {
    void messagesStore.batchOptimistic([messagesStore.activeId], 'archive');
  } else if (e.key === '#' && messagesStore.activeId) {
    void messagesStore.batchOptimistic([messagesStore.activeId], 'delete');
  } else if (e.key === 's' && messagesStore.activeId) {
    const cur = list.find((m) => m.id === messagesStore.activeId);
    if (cur) void messagesStore.patchOptimistic(cur.id, { flagged: !cur.flags.flagged });
  } else if (e.key === 'u' && messagesStore.activeId) {
    void messagesStore.patchOptimistic(messagesStore.activeId, { seen: false });
  }
}

onMounted(() => {
  window.addEventListener('keydown', onKeydown);
  void messagesStore.fetchLatestOtp();
  if (typeof IntersectionObserver !== 'undefined' && sentinelRef.value) {
    observer = new IntersectionObserver((entries) => {
      if (entries[0]?.isIntersecting) {
        void messagesStore.loadMore();
      }
    });
    observer.observe(sentinelRef.value);
  }
});

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown);
  observer?.disconnect();
  if (debounceTimer !== null) window.clearTimeout(debounceTimer);
});
</script>

<template>
  <AppShell :title="pageTitle" no-body-scroll>
    <template #topbar-badge>
      <SBadge v-if="unreadCount > 0" variant="brand" class="tnum">{{ unreadCount }} 未读</SBadge>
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
        <div v-if="batchMode" class="batch-bar">
          <span>{{ messages.inbox.selectedCount(messagesStore.selectedIds.length) }}</span>
          <div class="batch-actions">
            <SButton variant="ghost" size="sm" @click="runBatch('markRead')">
              {{ messages.inbox.markRead }}
            </SButton>
            <SButton variant="ghost" size="sm" @click="runBatch('markUnread')">
              {{ messages.inbox.markUnread }}
            </SButton>
            <SButton variant="ghost" size="sm" @click="runBatch('star')">
              {{ messages.inbox.star }}
            </SButton>
            <SButton variant="ghost" size="sm" @click="runBatch('archive')">
              {{ messages.inbox.archive }}
            </SButton>
            <SButton variant="ghost" size="sm" @click="moveBatchOpen = true">
              {{ messages.inbox.move }}
            </SButton>
            <SButton variant="danger-soft" size="sm" @click="runBatch('delete')">
              {{ messages.inbox.delete }}
            </SButton>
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

        <div v-if="pullRefreshing" class="pull-banner">{{ messages.inbox.pullRefreshHint }}</div>

        <!-- 顶部最新验证码悬浮条 -->
        <OtpFloatingBar
          v-if="preferencesStore.otpExtraction && messagesStore.latestOtp"
          :item="messagesStore.latestOtp"
          @open="handleOpenMail"
          @dismiss="messagesStore.dismissLatestOtp()"
          @expired="messagesStore.latestOtp = null"
        />

        <!-- 新邮件到达浮标（不在列表顶部时显示） -->
        <button
          v-if="newMailPillCount > 0"
          type="button"
          class="new-mail-pill"
          data-testid="new-mail-pill"
          @click="scrollToTopForNewMail"
        >
          {{ newMailPillCount }} 封新邮件 ↑
        </button>

        <!-- 列表滚动区 -->
        <div
          ref="listScrollRef"
          class="list-scroll"
          aria-label="邮件条目"
          @scroll.passive="onListScroll"
          @touchstart.passive="onListTouchStart"
          @touchend.passive="onListTouchEnd"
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
              <SButton variant="secondary" @click="refreshList">{{ messages.inbox.retry }}</SButton>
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
                  :checked="messagesStore.selectedIds.includes(item.id)"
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
                  @delete="(id) => messagesStore.batchOptimistic([id], 'delete')"
                  @mark-read="(id) => messagesStore.patchOptimistic(id, { seen: true })"
                />
              </div>
            </section>
            <div ref="sentinelRef" class="sentinel">
              <span v-if="messagesStore.loadingMore">{{ messages.inbox.loadingMore }}</span>
            </div>
          </template>
        </div>
      </section>

      <!-- 桌面端右侧阅读预览 -->
      <section class="desktop-reader" aria-label="邮件阅读预览">
        <MailReader :message-id="messagesStore.activeId" />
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

    <!-- 批量移动文件夹弹窗 -->
    <SDialog :open="moveBatchOpen" :title="messages.inbox.moveTitle" @close="moveBatchOpen = false">
      <div v-if="foldersStore.items.length === 0" class="empty-msg">
        {{ messages.inbox.noTargetFolders }}
      </div>
      <div v-else class="folder-list">
        <button
          v-for="f in foldersStore.items"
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

.new-mail-pill {
  position: absolute;
  top: 108px;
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

.batch-actions {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-wrap: wrap;
}

.swipe-tip {
  display: none;
}

.pull-banner {
  padding: 8px;
  text-align: center;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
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
  padding: 10px 12px;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: var(--text-sm);
}

.folder-path {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.empty-msg {
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}

/* 平板与手机：列表全宽，点击进入 /message/:id */
@media (max-width: 1199px) {
  .list-pane {
    width: 100%;
    border-right: none;
  }

  .desktop-reader {
    display: none;
  }
}

@media (max-width: 767px) {
  .desktop-batch-btn {
    display: none;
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
</style>
