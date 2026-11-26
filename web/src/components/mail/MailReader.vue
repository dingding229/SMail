<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import {
  ApiError,
  messagesApi,
  type Attachment,
  type MessageDetail,
  type MessageSummary,
} from '@/api/client';
import {
  SAvatar,
  SBadge,
  SButton,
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
import { formatFileSize, formatFullDateTime } from '@/utils/date';
import SafeHtmlFrame from './SafeHtmlFrame.vue';

const props = withDefaults(
  defineProps<{
    messageId: string | null;
    standalone?: boolean;
  }>(),
  {
    standalone: false,
  },
);

const emit = defineEmits<{
  deleted: [id: string];
}>();

const router = useRouter();
const accountsStore = useAccountsStore();
const foldersStore = useFoldersStore();
const messagesStore = useMessagesStore();
const preferencesStore = usePreferencesStore();
const toastStore = useToastStore();

const detail = ref<MessageDetail | null>(null);
const loading = ref(false);
const error = ref<string | null>(null);
const threadItems = ref<MessageSummary[]>([]);
const threadOpen = ref(false);
const expandedThreadIds = ref<Record<string, boolean>>({});
const moveDialogOpen = ref(false);
const previewAttachment = ref<Attachment | null>(null);

const account = computed(() =>
  detail.value ? accountsStore.byId.get(detail.value.accountId) : undefined,
);

const accountFolders = computed(() =>
  detail.value ? (foldersStore.byAccount.get(detail.value.accountId) ?? []) : [],
);

function isPreviewable(att: Attachment): boolean {
  const ct = (att.contentType ?? '').toLowerCase();
  return ct.startsWith('image/') || ct === 'application/pdf';
}

async function loadMessage(id: string | null, allowRemoteImages = false): Promise<void> {
  if (!id) {
    detail.value = null;
    threadItems.value = [];
    return;
  }
  loading.value = true;
  error.value = null;
  try {
    const data = await messagesApi.get(id, allowRemoteImages);
    detail.value = data;
    if (preferencesStore.markReadOnOpen && !data.flags.seen) {
      data.flags.seen = true;
      void messagesStore.patchOptimistic(data.id, { seen: true });
    }
    if (props.standalone) {
      void loadThread(id);
    }
  } catch (err) {
    error.value = err instanceof ApiError ? err.message : messages.common.unknownError;
  } finally {
    loading.value = false;
  }
}

async function loadThread(id: string): Promise<void> {
  try {
    const list = await messagesApi.thread(id);
    threadItems.value = Array.isArray(list) ? list : [];
    threadOpen.value = true;
  } catch {
    toastStore.show('加载会话失败', 'danger');
  }
}

watch(
  () => props.messageId,
  (id) => {
    threadItems.value = [];
    threadOpen.value = false;
    expandedThreadIds.value = {};
    void loadMessage(id, !preferencesStore.blockRemoteImages);
  },
  { immediate: true },
);

function goCompose(mode: 'reply' | 'replyAll' | 'forward'): void {
  if (!detail.value) return;
  void router.push({
    path: '/compose',
    query: { mode, replyToId: detail.value.id, accountId: detail.value.accountId },
  });
}

async function toggleStar(): Promise<void> {
  if (!detail.value) return;
  const next = !detail.value.flags.flagged;
  detail.value.flags.flagged = next;
  await messagesStore.patchOptimistic(detail.value.id, { flagged: next });
}

async function markUnread(): Promise<void> {
  if (!detail.value) return;
  detail.value.flags.seen = false;
  const ok = await messagesStore.patchOptimistic(detail.value.id, { seen: false });
  if (ok) toastStore.show('已标为未读', 'info');
}

async function handleArchive(): Promise<void> {
  if (!detail.value) return;
  const id = detail.value.id;
  const ok = await messagesStore.batchOptimistic([id], 'archive');
  if (ok) {
    toastStore.show('已归档邮件', 'success');
    emit('deleted', id);
  }
}

async function handleDelete(): Promise<void> {
  if (!detail.value) return;
  const id = detail.value.id;
  const ok = await messagesStore.batchOptimistic([id], 'delete');
  if (ok) {
    toastStore.show('已移至回收站', 'info');
    emit('deleted', id);
  }
}

async function handleMove(folderId: string): Promise<void> {
  if (!detail.value) return;
  const id = detail.value.id;
  moveDialogOpen.value = false;
  const ok = await messagesStore.patchOptimistic(id, { folderId });
  if (ok) {
    toastStore.show('已移动邮件', 'success');
    emit('deleted', id);
  }
}

function toggleThreadItem(id: string): void {
  expandedThreadIds.value[id] = !expandedThreadIds.value[id];
}

const moreMenuItems = computed(() => {
  const list: { id: string; label: string }[] = [
    { id: 'replyAll', label: messages.reader.replyAll },
    { id: 'forward', label: messages.reader.forward },
    { id: 'markUnread', label: messages.reader.markUnread },
    { id: 'move', label: messages.reader.move },
    { id: 'downloadRaw', label: messages.reader.downloadRaw },
  ];
  if (!props.standalone && detail.value) {
    list.push({ id: 'viewThread', label: messages.reader.viewThread });
  }
  return list;
});

function onMoreAction(id: string): void {
  if (!detail.value) return;
  if (id === 'replyAll') goCompose('replyAll');
  else if (id === 'forward') goCompose('forward');
  else if (id === 'markUnread') void markUnread();
  else if (id === 'move') moveDialogOpen.value = true;
  else if (id === 'downloadRaw') {
    const a = document.createElement('a');
    a.href = messagesApi.rawUrl(detail.value.id);
    a.download = '';
    a.click();
  } else if (id === 'viewThread') {
    void router.push(`/message/${encodeURIComponent(detail.value.id)}`);
  }
}
</script>

<template>
  <div class="reader-root">
    <div v-if="!messageId" class="reader-empty">
      <SEmptyState
        icon="mail"
        :title="messages.reader.emptyTitle"
        :description="messages.reader.emptyDesc"
      />
    </div>

    <div v-else-if="loading && !detail" class="reader-loading">
      <SSkeleton height="28px" width="70%" />
      <SSkeleton height="44px" width="100%" />
      <SSkeleton height="220px" width="100%" radius="var(--radius-md)" />
    </div>

    <div v-else-if="error" class="reader-empty">
      <SEmptyState icon="alert" :title="messages.inbox.errorTitle" :description="error">
        <template #action>
          <SButton variant="secondary" @click="loadMessage(messageId, false)">
            {{ messages.inbox.retry }}
          </SButton>
        </template>
      </SEmptyState>
    </div>

    <div v-else-if="detail" class="reader-content-col">
      <!-- 操作工具栏（单行不换行：回复 + 归档/删除/星标 + 更多菜单） -->
      <div class="reader-toolbar" role="toolbar" aria-label="邮件操作">
        <div class="toolbar-group">
          <SButton variant="primary" size="sm" @click="goCompose('reply')">
            {{ messages.reader.reply }}
          </SButton>
        </div>

        <div class="toolbar-group">
          <SIconButton :label="messages.reader.archive" @click="handleArchive">
            <SIcon name="archive" :size="17" />
          </SIconButton>
          <SIconButton :label="messages.reader.delete" @click="handleDelete">
            <SIcon name="trash" :size="17" />
          </SIconButton>
          <SIconButton
            :label="messages.reader.star"
            :active="Boolean(detail.flags.flagged)"
            @click="toggleStar"
          >
            <SIcon name="star" :size="17" />
          </SIconButton>
          <SMenu :items="moreMenuItems" @select="onMoreAction" />
        </div>
      </div>

      <!-- 邮件详情内容 -->
      <div class="reader-scroll">
        <div class="reader-inner">
          <div class="subject-row">
            <h2 class="subject-title">{{ detail.subject || messages.reader.noSubject }}</h2>
            <SBadge variant="account" :dot-color="account?.color || 'var(--acc-cobalt)'">
              {{ account?.label || account?.email || detail.accountId }}
            </SBadge>
          </div>

          <div class="sender-card">
            <div class="sender-left">
              <SAvatar
                :name="detail.from.name || detail.from.address"
                :color="account?.color || 'var(--acc-cobalt)'"
                size="lg"
              />
              <div class="sender-info">
                <div class="sender-name">
                  <span>{{ detail.from.name || detail.from.address }}</span>
                  <span class="mono sender-addr">&lt;{{ detail.from.address }}&gt;</span>
                </div>
                <div v-if="detail.to?.length" class="meta-line">
                  {{ messages.reader.toLabel }}
                  {{ detail.to.map((a) => a.name || a.address).join('、') }}
                </div>
                <div v-if="detail.cc?.length" class="meta-line">
                  {{ messages.reader.ccLabel }}
                  {{ detail.cc.map((a) => a.name || a.address).join('、') }}
                </div>
              </div>
            </div>
            <div class="mono meta-date">{{ formatFullDateTime(detail.date) }}</div>
          </div>

          <!-- 外部图片拦截提示条 -->
          <div v-if="detail.hasRemoteImages" class="remote-banner" role="status">
            <div class="remote-banner__text">
              <SIcon name="shield" :size="16" />
              <span>{{ messages.reader.blockedImages }}</span>
            </div>
            <SButton variant="secondary" size="sm" @click="loadMessage(detail.id, true)">
              {{ messages.reader.showImages }}
            </SButton>
          </div>

          <!-- 正文：HTML 强制走安全 sandbox iframe，纯文本降级 -->
          <SafeHtmlFrame v-if="detail.html" :html="detail.html" />
          <pre v-else class="plain-body">{{ detail.text || '' }}</pre>

          <!-- 附件列表 -->
          <section v-if="detail.attachments && detail.attachments.length > 0" class="attach-box">
            <h3 class="attach-heading">
              {{ messages.reader.attachmentsTitle(detail.attachments.length) }}
            </h3>
            <div class="attach-grid">
              <div v-for="att in detail.attachments" :key="att.id" class="attach-card">
                <div class="attach-info">
                  <div class="attach-name">{{ att.filename || '未命名附件' }}</div>
                  <div class="mono attach-size">{{ formatFileSize(att.size) }}</div>
                </div>
                <div class="attach-actions">
                  <SButton
                    v-if="att.id && isPreviewable(att)"
                    variant="ghost"
                    size="sm"
                    @click="previewAttachment = att"
                  >
                    {{ messages.reader.preview }}
                  </SButton>
                  <a
                    v-if="att.id"
                    :href="messagesApi.attachmentUrl(detail.id, att.id, false)"
                    download
                    class="att-dl-link"
                  >
                    {{ messages.reader.download }}
                  </a>
                </div>
              </div>
            </div>
          </section>

          <!-- 会话线程：最新置顶，较早往来折叠 -->
          <section v-if="threadOpen && threadItems.length > 1" class="thread-box">
            <div class="thread-head">{{ messages.reader.threadTitle(threadItems.length) }}</div>
            <div v-for="(tm, idx) in threadItems" :key="tm.id" class="thread-item">
              <button type="button" class="thread-summary" @click="toggleThreadItem(tm.id)">
                <div class="thread-summary__left">
                  <SAvatar :name="tm.from.name || tm.from.address" size="sm" />
                  <div class="thread-summary__meta">
                    <span class="thread-sender">{{ tm.from.name || tm.from.address }}</span>
                    <span class="thread-snippet">{{ tm.snippet || tm.subject }}</span>
                  </div>
                </div>
                <span class="mono thread-time">{{ formatFullDateTime(tm.date) }}</span>
              </button>
              <div v-if="idx === 0 || expandedThreadIds[tm.id]" class="thread-detail">
                {{ tm.snippet || tm.subject }}
              </div>
            </div>
          </section>
        </div>
      </div>
    </div>

    <!-- 移动到文件夹弹窗 -->
    <SDialog
      :open="moveDialogOpen"
      :title="messages.inbox.moveTitle"
      @close="moveDialogOpen = false"
    >
      <div v-if="accountFolders.length === 0" class="empty-folder-msg">
        {{ messages.inbox.noTargetFolders }}
      </div>
      <div v-else class="folder-pick-list">
        <button
          v-for="f in accountFolders"
          :key="f.id"
          type="button"
          class="folder-pick-item"
          @click="handleMove(f.id)"
        >
          <span>{{ f.name }}</span>
          <span class="mono folder-pick-path">{{ f.path }}</span>
        </button>
      </div>
    </SDialog>

    <!-- 附件预览弹窗 -->
    <SDialog
      :open="Boolean(previewAttachment && detail)"
      :title="previewAttachment?.filename || messages.reader.preview"
      @close="previewAttachment = null"
    >
      <div v-if="previewAttachment && previewAttachment.id && detail" class="preview-body">
        <img
          v-if="(previewAttachment.contentType || '').startsWith('image/')"
          :src="messagesApi.attachmentUrl(detail.id, previewAttachment.id, true)"
          :alt="previewAttachment.filename"
          class="preview-img"
        />
        <iframe
          v-else
          :src="messagesApi.attachmentUrl(detail.id, previewAttachment.id, true)"
          class="preview-pdf"
          title="附件预览"
        />
      </div>
    </SDialog>
  </div>
</template>

<style scoped>
.reader-root,
.reader-content-col {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  height: 100%;
  background: var(--color-bg-surface);
}

.reader-empty {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
}

.reader-loading {
  padding: 24px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.reader-toolbar {
  padding: 8px 14px;
  border-bottom: 1px solid var(--color-border-subtle);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: nowrap;
  flex-shrink: 0;
}

.toolbar-group {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-wrap: nowrap;
}

.raw-link,
.att-dl-link {
  display: inline-flex;
  align-items: center;
  min-height: 32px;
  padding: 0 10px;
  border-radius: var(--radius-sm);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.raw-link:hover,
.att-dl-link:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
  text-decoration: none;
}

.reader-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: 20px 24px 36px;
}

.reader-inner {
  max-width: 800px;
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.subject-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.subject-title {
  margin: 0;
  font-size: var(--text-xl);
  font-weight: var(--weight-semibold);
  line-height: var(--leading-tight);
}

.sender-card {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding-bottom: 14px;
  border-bottom: 1px solid var(--color-border-subtle);
  flex-wrap: wrap;
}

.sender-left {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  min-width: 0;
}

.sender-info {
  min-width: 0;
}

.sender-name {
  font-weight: var(--weight-semibold);
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.sender-addr {
  font-size: var(--text-xs);
  font-weight: var(--weight-regular);
  color: var(--color-text-tertiary);
}

.meta-line,
.meta-date {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  margin-top: 2px;
}

.remote-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 14px;
  border-radius: var(--radius-md);
  background: var(--color-warning-soft);
  border: 1px solid var(--color-warning-border);
  color: var(--color-warning-text);
  font-size: var(--text-sm);
  flex-wrap: wrap;
}

.remote-banner__text {
  display: flex;
  align-items: center;
  gap: 8px;
}

.plain-body {
  margin: 0;
  padding: 16px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-subtle);
  white-space: pre-wrap;
  word-break: break-word;
  font-family: var(--font-sans);
  font-size: var(--text-md);
  line-height: var(--leading-relaxed);
}

.attach-box {
  padding-top: 12px;
  border-top: 1px solid var(--color-border-subtle);
}

.attach-heading {
  margin: 0 0 10px;
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
  color: var(--color-text-tertiary);
}

.attach-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.attach-card {
  padding: 10px 12px;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface-subtle);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.attach-info {
  min-width: 0;
}

.attach-name {
  font-size: var(--text-sm);
  font-weight: var(--weight-medium);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.attach-size {
  font-size: 11px;
  color: var(--color-text-tertiary);
}

.attach-actions {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.thread-box {
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  overflow: hidden;
}

.thread-head {
  padding: 10px 14px;
  background: var(--color-bg-surface-subtle);
  border-bottom: 1px solid var(--color-border-subtle);
  font-size: var(--text-sm);
  font-weight: var(--weight-semibold);
}

.thread-item {
  border-bottom: 1px solid var(--color-border-subtle);
}

.thread-item:last-child {
  border-bottom: none;
}

.thread-summary {
  width: 100%;
  padding: 10px 14px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  text-align: left;
}

.thread-summary:hover {
  background: var(--color-bg-hover);
}

.thread-summary__left {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.thread-summary__meta {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.thread-sender {
  font-size: var(--text-sm);
  font-weight: var(--weight-semibold);
}

.thread-snippet {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.thread-time {
  font-size: 11px;
  color: var(--color-text-tertiary);
  flex-shrink: 0;
}

.thread-detail {
  padding: 0 14px 12px 52px;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.folder-pick-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.folder-pick-item {
  width: 100%;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: var(--text-sm);
}

.folder-pick-item:hover {
  background: var(--color-bg-hover);
}

.folder-pick-path {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.empty-folder-msg {
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}

.preview-img {
  max-width: 100%;
  max-height: 65vh;
  display: block;
  margin: 0 auto;
}

.preview-pdf {
  width: 100%;
  height: 65vh;
  border: 0;
}

@media (max-width: 767px) {
  .reader-scroll {
    padding: 14px 12px 28px;
  }

  .subject-title {
    font-size: var(--text-lg);
  }

  .attach-grid {
    grid-template-columns: 1fr;
  }

  .raw-link,
  .att-dl-link {
    min-height: var(--touch-target);
  }
}
</style>
