<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import {
  ApiError,
  messagesApi,
  type Address,
  type Attachment,
  type MailTranslation,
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
import type { IconName } from '@/components/ui/SIcon.vue';
import SenderAvatar from '@/components/ui/SenderAvatar.vue';
import { messages } from '@/i18n/zh-CN';
import { useAccountsStore } from '@/stores/accounts';
import { useAITranslationStore } from '@/stores/aiTranslation';
import { useFoldersStore } from '@/stores/folders';
import { useMessagesStore } from '@/stores/messages';
import { usePreferencesStore } from '@/stores/preferences';
import { useThemeStore } from '@/stores/theme';
import { useToastStore } from '@/stores/toast';
import { formatFileSize, formatFullDateTime, formatMailDate } from '@/utils/date';
import {
  formatAddressDisplay,
  formatRecipientSummary,
  getAttachmentKind,
  isSameAddress,
  type AttachmentKind,
} from '@/utils/reader';
import MailAIPanel from './MailAIPanel.vue';
import MailTranslationCard from './MailTranslationCard.vue';
import OtpCard from './OtpCard.vue';
import PlainTextBody from './PlainTextBody.vue';
import SafeHtmlFrame from './SafeHtmlFrame.vue';

const props = withDefaults(
  defineProps<{
    messageId: string | null;
    standalone?: boolean;
    autoMarkRead?: boolean;
  }>(),
  {
    standalone: false,
    autoMarkRead: true,
  },
);

const emit = defineEmits<{
  deleted: [id: string];
}>();

const router = useRouter();
const accountsStore = useAccountsStore();
const aiTranslationStore = useAITranslationStore();
const foldersStore = useFoldersStore();
const messagesStore = useMessagesStore();
const preferencesStore = usePreferencesStore();
const themeStore = useThemeStore();
const toastStore = useToastStore();

const detail = ref<MessageDetail | null>(null);
const loading = ref(false);
const error = ref<string | null>(null);
const threadItems = ref<MessageSummary[]>([]);
const threadOpen = ref(false);
const expandedThreadIds = ref<Record<string, boolean>>({});
const recipientsExpanded = ref(false);
const moveDialogOpen = ref(false);
const permanentDeleteTargetId = ref<string | null>(null);
const previewAttachment = ref<Attachment | null>(null);
const translateOpen = ref(false);
const translationResult = ref<MailTranslation | null>(null);
const translationShowOriginal = ref(false);
/** 当前正文是否按“显示图片”加载；译文沿用同一策略 */
const remoteImagesAllowed = ref(false);
const aiPanelOpen = ref(false);

const showingTranslatedBody = computed(
  () => translateOpen.value && Boolean(translationResult.value) && !translationShowOriginal.value,
);

let activeController: AbortController | null = null;
let requestSeq = 0;

const summary = computed<MessageSummary | null>(() =>
  props.messageId ? (messagesStore.items.find((m) => m.id === props.messageId) ?? null) : null,
);

const headerSource = computed<MessageDetail | MessageSummary | null>(
  () => detail.value ?? summary.value,
);

const account = computed(() =>
  headerSource.value ? accountsStore.byId.get(headerSource.value.accountId) : undefined,
);

const accountFolders = computed(() =>
  headerSource.value ? (foldersStore.byAccount.get(headerSource.value.accountId) ?? []) : [],
);

const currentFolder = computed(() =>
  headerSource.value
    ? foldersStore.items.find((f) => f.id === headerSource.value?.folderId)
    : undefined,
);

const isSentMessage = computed(() => currentFolder.value?.role === 'sent');
const isTrashMessage = computed(() => currentFolder.value?.role === 'trash');

const isDarkTheme = computed(() => themeStore.resolved === 'dark');
const htmlDarkSmart = computed(
  () => isDarkTheme.value && preferencesStore.htmlDarkMode === 'smart',
);
const htmlDarkOriginal = computed(
  () => isDarkTheme.value && preferencesStore.htmlDarkMode === 'original',
);

const recipientSummary = computed(() =>
  headerSource.value
    ? formatRecipientSummary(headerSource.value.to, detail.value?.cc, account.value?.email)
    : '',
);

const distinctReplyTo = computed<Address[]>(() => {
  if (!detail.value) return [];
  const raw = (detail.value as MessageDetail & { replyTo?: Address[] }).replyTo ?? [];
  return raw.filter((a) => !isSameAddress(a.address, detail.value?.from.address));
});

function isPreviewable(att: Attachment): boolean {
  const kind = getAttachmentKind(att.filename, att.contentType).kind;
  return kind === 'image' || kind === 'pdf';
}

function attachmentIconName(kind: AttachmentKind): IconName {
  if (kind === 'image') return 'file-image';
  if (kind === 'sheet') return 'file-sheet';
  if (kind === 'archive') return 'file-archive';
  return 'file';
}

function toggleHtmlDarkMode(): void {
  const next = preferencesStore.htmlDarkMode === 'smart' ? 'original' : 'smart';
  preferencesStore.setHtmlDarkMode(next);
  toastStore.show(next === 'original' ? '已切换为原样显示' : '已切换为智能暗色', 'success');
}

function composeToAddress(addr: Address): void {
  void router.push({
    path: '/compose',
    query: {
      to: addr.address,
      toName: addr.name || undefined,
      accountId: headerSource.value?.accountId,
    },
  });
}

async function loadMessage(id: string | null, allowRemoteImages = false): Promise<void> {
  const seq = ++requestSeq;
  if (activeController) {
    activeController.abort();
    activeController = null;
  }

  if (!id) {
    detail.value = null;
    threadItems.value = [];
    loading.value = false;
    error.value = null;
    return;
  }

  remoteImagesAllowed.value = allowRemoteImages;
  const cached = messagesStore.getCachedDetail(id, allowRemoteImages);
  if (cached) {
    detail.value = cached;
    loading.value = false;
    error.value = null;
    if (props.autoMarkRead && preferencesStore.markReadOnOpen && !cached.flags.seen) {
      cached.flags.seen = true;
      void messagesStore.patchOptimistic(cached.id, { seen: true });
    }
    if (props.standalone) {
      void loadThread(id);
    }
    messagesStore.prefetchAdjacent(id, allowRemoteImages);
    return;
  }

  // 立即清空上一封正文，使头部改用新邮件摘要渲染、正文区显示骨架屏
  detail.value = null;
  loading.value = true;
  error.value = null;

  const controller = new AbortController();
  activeController = controller;

  try {
    const data = await messagesApi.get(id, allowRemoteImages, controller.signal);
    if (seq !== requestSeq || controller.signal.aborted) {
      return;
    }
    messagesStore.setCachedDetail(data, allowRemoteImages);
    detail.value = data;
    if (props.autoMarkRead && preferencesStore.markReadOnOpen && !data.flags.seen) {
      data.flags.seen = true;
      void messagesStore.patchOptimistic(data.id, { seen: true });
    }
    if (props.standalone) {
      void loadThread(id);
    }
    messagesStore.prefetchAdjacent(id, allowRemoteImages);
  } catch (err) {
    if (
      seq !== requestSeq ||
      controller.signal.aborted ||
      (err instanceof ApiError && err.code === 'aborted') ||
      (err instanceof Error && err.name === 'AbortError')
    ) {
      return;
    }
    error.value = err instanceof ApiError ? err.message : messages.common.unknownError;
  } finally {
    if (seq === requestSeq) {
      loading.value = false;
      if (activeController === controller) {
        activeController = null;
      }
    }
  }
}

onMounted(() => {
  if (!aiTranslationStore.translationLoaded) {
    void aiTranslationStore.fetchTranslationSettings();
  }
  if (!aiTranslationStore.aiLoaded) {
    void aiTranslationStore.fetchAISettings();
  }
});

onBeforeUnmount(() => {
  messagesStore.cancelAdjacentPrefetch();
  requestSeq += 1;
  activeController?.abort();
  activeController = null;
});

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
  () => props.autoMarkRead,
  (allowed) => {
    if (
      allowed &&
      preferencesStore.markReadOnOpen &&
      detail.value &&
      detail.value.id === props.messageId &&
      !detail.value.flags.seen
    ) {
      detail.value.flags.seen = true;
      void messagesStore.patchOptimistic(detail.value.id, { seen: true });
    }
  },
);

watch(
  () => props.messageId,
  (id) => {
    permanentDeleteTargetId.value = null;
    threadItems.value = [];
    threadOpen.value = false;
    expandedThreadIds.value = {};
    recipientsExpanded.value = false;
    translateOpen.value = false;
    translationResult.value = null;
    translationShowOriginal.value = false;
    aiPanelOpen.value = false;
    void loadMessage(id, !preferencesStore.blockRemoteImages);
  },
  { immediate: true },
);

function goCompose(mode: 'reply' | 'replyAll' | 'forward'): void {
  const cur = headerSource.value;
  if (!cur) return;
  void router.push({
    path: '/compose',
    query: { mode, replyToId: cur.id, accountId: cur.accountId },
  });
}

async function toggleStar(): Promise<void> {
  const cur = headerSource.value;
  if (!cur) return;
  const next = !cur.flags.flagged;
  cur.flags.flagged = next;
  await messagesStore.patchOptimistic(cur.id, { flagged: next });
}

async function markUnread(): Promise<void> {
  const cur = headerSource.value;
  if (!cur) return;
  cur.flags.seen = false;
  const ok = await messagesStore.patchOptimistic(cur.id, { seen: false });
  if (ok) toastStore.show('已标为未读', 'info');
}

async function handleArchive(): Promise<void> {
  const cur = headerSource.value;
  if (!cur) return;
  const id = cur.id;
  const ok = await messagesStore.batchOptimistic([id], 'archive');
  if (ok) {
    toastStore.show('已归档邮件', 'success');
    emit('deleted', id);
  }
}

async function executeDelete(id: string, permanent: boolean): Promise<void> {
  permanentDeleteTargetId.value = null;
  const ok = await messagesStore.batchOptimistic([id], 'delete');
  if (ok) {
    toastStore.show(permanent ? messages.inbox.permanentDeleteSuccess(1) : '已移至回收站', 'info');
    emit('deleted', id);
  }
}

async function confirmPermanentDelete(): Promise<void> {
  const id = permanentDeleteTargetId.value;
  if (!id) return;
  await executeDelete(id, true);
}

async function handleDelete(): Promise<void> {
  const cur = headerSource.value;
  if (!cur) return;
  if (isTrashMessage.value) {
    permanentDeleteTargetId.value = cur.id;
    return;
  }
  await executeDelete(cur.id, false);
}

async function handleMove(folderId: string): Promise<void> {
  const cur = headerSource.value;
  if (!cur) return;
  const id = cur.id;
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
  const list: { id: string; label: string }[] = [{ id: 'translate', label: '翻译' }];
  if (aiTranslationStore.aiAvailable) {
    list.push({ id: 'aiSummary', label: 'AI 总结' });
  }
  list.push(
    { id: 'move', label: messages.reader.move },
    { id: 'markUnread', label: messages.reader.markUnread },
    { id: 'viewRaw', label: '查看原文' },
    { id: 'print', label: '打印' },
  );
  if (!props.standalone && headerSource.value) {
    list.push({ id: 'viewThread', label: messages.reader.viewThread });
  }
  return list;
});

function onMoreAction(id: string): void {
  const cur = headerSource.value;
  if (!cur) return;
  if (id === 'translate') {
    translateOpen.value = !translateOpen.value;
  } else if (id === 'aiSummary') {
    aiPanelOpen.value = !aiPanelOpen.value;
  } else if (id === 'markUnread') void markUnread();
  else if (id === 'move') moveDialogOpen.value = true;
  else if (id === 'viewRaw') {
    window.open(messagesApi.rawUrl(cur.id), '_blank', 'noopener,noreferrer');
  } else if (id === 'print') {
    window.print();
  } else if (id === 'viewThread') {
    void router.push(`/message/${encodeURIComponent(cur.id)}`);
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

    <div v-else-if="loading && !headerSource" class="reader-loading">
      <SSkeleton height="28px" width="70%" />
      <SSkeleton height="44px" width="100%" />
      <SSkeleton height="220px" width="100%" radius="var(--radius-md)" />
    </div>

    <div v-else-if="error && !headerSource" class="reader-empty">
      <SEmptyState icon="alert" :title="messages.inbox.errorTitle" :description="error">
        <template #action>
          <SButton variant="secondary" @click="loadMessage(messageId, false)">
            {{ messages.inbox.retry }}
          </SButton>
        </template>
      </SEmptyState>
    </div>

    <div v-else-if="headerSource" class="reader-content-col">
      <!-- 桌面/平板顶部操作栏，手机端下沉为底部操作栏 -->
      <div class="reader-toolbar" role="toolbar" aria-label="邮件操作">
        <div class="toolbar-group toolbar-group--primary">
          <SButton
            variant="primary"
            size="sm"
            aria-label="回复"
            class="toolbar-action-btn"
            @click="goCompose('reply')"
          >
            <SIcon name="reply" :size="15" />
            <span class="toolbar-btn-label">{{ messages.reader.reply }}</span>
          </SButton>
          <SButton
            variant="secondary"
            size="sm"
            aria-label="全部回复"
            class="toolbar-action-btn"
            @click="goCompose('replyAll')"
          >
            <SIcon name="reply-all" :size="15" />
            <span class="toolbar-btn-label">{{ messages.reader.replyAll }}</span>
          </SButton>
          <SButton
            variant="secondary"
            size="sm"
            aria-label="转发"
            class="toolbar-action-btn"
            @click="goCompose('forward')"
          >
            <SIcon name="forward" :size="15" />
            <span class="toolbar-btn-label">{{ messages.reader.forward }}</span>
          </SButton>
        </div>

        <div class="toolbar-group toolbar-group--secondary">
          <button
            type="button"
            :class="['reader-tool-btn', 'toolbar-desktop-only', { 'is-active': translateOpen }]"
            :aria-pressed="translateOpen"
            aria-label="翻译邮件"
            data-testid="reader-translate-btn"
            @click="translateOpen = !translateOpen"
          >
            <SIcon name="languages" :size="15" />
            <span class="toolbar-btn-label">翻译</span>
          </button>

          <button
            v-if="aiTranslationStore.aiAvailable"
            type="button"
            :class="['reader-tool-btn', 'toolbar-desktop-only', { 'is-active': aiPanelOpen }]"
            :aria-pressed="aiPanelOpen"
            aria-label="AI 总结"
            data-testid="reader-ai-btn"
            @click="aiPanelOpen = !aiPanelOpen"
          >
            <SIcon name="sparkles" :size="15" />
            <span class="toolbar-btn-label">AI 总结</span>
          </button>

          <button
            v-if="isDarkTheme && detail?.html"
            type="button"
            :class="[
              'dark-body-toggle',
              { 'is-active': preferencesStore.htmlDarkMode === 'smart' },
            ]"
            :aria-pressed="preferencesStore.htmlDarkMode === 'smart'"
            :aria-label="
              preferencesStore.htmlDarkMode === 'smart'
                ? '暗色正文已开启，点击切换为原样显示'
                : '暗色正文已关闭，点击切换为智能暗色'
            "
            data-testid="dark-body-toggle"
            @click="toggleHtmlDarkMode"
          >
            <SIcon :name="preferencesStore.htmlDarkMode === 'smart' ? 'moon' : 'sun'" :size="15" />
            <span class="toolbar-btn-label">暗色正文</span>
          </button>

          <SIconButton :label="messages.reader.archive" @click="handleArchive">
            <SIcon name="archive" :size="17" />
          </SIconButton>
          <SIconButton :label="messages.reader.delete" @click="handleDelete">
            <SIcon name="trash" :size="17" />
          </SIconButton>
          <SIconButton
            :label="messages.reader.star"
            :active="Boolean(headerSource.flags.flagged)"
            @click="toggleStar"
          >
            <SIcon name="star" :size="17" />
          </SIconButton>
          <SMenu :items="moreMenuItems" @select="onMoreAction" />
        </div>
      </div>

      <!-- 统一滚动阅读区 -->
      <div class="reader-scroll">
        <div class="reader-inner">
          <!-- 邮件头部（切换邮件时立即用列表摘要渲染，不等正文请求） -->
          <header class="reader-header" data-testid="reader-header">
            <h2 class="subject-title">{{ headerSource.subject || messages.reader.noSubject }}</h2>

            <div class="sender-row">
              <div class="sender-left">
                <SenderAvatar
                  class="reader-avatar-slot"
                  :from="headerSource.from"
                  :seen="false"
                  :size="36"
                />
                <div class="sender-info">
                  <div class="sender-line">
                    <span class="sender-name">{{
                      headerSource.from.name || headerSource.from.address
                    }}</span>
                    <button
                      type="button"
                      class="addr-link mono"
                      :title="`写信给 ${headerSource.from.address}`"
                      @click="composeToAddress(headerSource.from)"
                    >
                      &lt;{{ headerSource.from.address }}&gt;
                    </button>
                  </div>

                  <button
                    type="button"
                    class="recipients-toggle"
                    :aria-expanded="recipientsExpanded"
                    data-testid="recipients-toggle"
                    @click="recipientsExpanded = !recipientsExpanded"
                  >
                    <span>{{ recipientSummary }}</span>
                    <span class="recipients-caret" aria-hidden="true">
                      {{ recipientsExpanded ? '▴' : '▾' }}
                    </span>
                  </button>
                </div>
              </div>

              <div class="sender-right">
                <time
                  class="meta-date tnum"
                  :datetime="headerSource.date"
                  :title="formatFullDateTime(headerSource.date)"
                >
                  {{ formatMailDate(headerSource.date) }}
                </time>
                <SBadge variant="account" :dot-color="account?.color || 'var(--acc-cobalt)'">
                  {{ account?.label || account?.email || headerSource.accountId }}
                </SBadge>
              </div>
            </div>

            <!-- 展开后的完整头信息 -->
            <dl
              v-if="recipientsExpanded"
              class="recipients-detail"
              data-testid="recipients-expanded"
            >
              <div class="detail-row">
                <dt>发件人</dt>
                <dd>
                  <button
                    type="button"
                    class="addr-chip"
                    @click="composeToAddress(headerSource.from)"
                  >
                    <span>{{ headerSource.from.name || headerSource.from.address }}</span>
                    <span v-if="headerSource.from.name" class="mono addr-chip__email">
                      &lt;{{ headerSource.from.address }}&gt;
                    </span>
                  </button>
                </dd>
              </div>

              <div v-if="headerSource.to?.length" class="detail-row">
                <dt>收件人</dt>
                <dd class="addr-chip-list">
                  <button
                    v-for="(addr, idx) in headerSource.to"
                    :key="`to-${idx}-${addr.address}`"
                    type="button"
                    class="addr-chip"
                    @click="composeToAddress(addr)"
                  >
                    <span>{{ formatAddressDisplay(addr, account?.email) }}</span>
                    <span class="mono addr-chip__email">&lt;{{ addr.address }}&gt;</span>
                  </button>
                </dd>
              </div>

              <div v-if="detail?.cc?.length" class="detail-row">
                <dt>抄送</dt>
                <dd class="addr-chip-list">
                  <button
                    v-for="(addr, idx) in detail.cc"
                    :key="`cc-${idx}-${addr.address}`"
                    type="button"
                    class="addr-chip"
                    @click="composeToAddress(addr)"
                  >
                    <span>{{ formatAddressDisplay(addr, account?.email) }}</span>
                    <span class="mono addr-chip__email">&lt;{{ addr.address }}&gt;</span>
                  </button>
                </dd>
              </div>

              <div v-if="isSentMessage && detail?.bcc?.length" class="detail-row">
                <dt>密送</dt>
                <dd class="addr-chip-list">
                  <button
                    v-for="(addr, idx) in detail.bcc"
                    :key="`bcc-${idx}-${addr.address}`"
                    type="button"
                    class="addr-chip"
                    @click="composeToAddress(addr)"
                  >
                    <span>{{ formatAddressDisplay(addr, account?.email) }}</span>
                    <span class="mono addr-chip__email">&lt;{{ addr.address }}&gt;</span>
                  </button>
                </dd>
              </div>

              <div v-if="distinctReplyTo.length" class="detail-row">
                <dt>回复地址</dt>
                <dd class="addr-chip-list">
                  <button
                    v-for="(addr, idx) in distinctReplyTo"
                    :key="`rt-${idx}-${addr.address}`"
                    type="button"
                    class="addr-chip"
                    @click="composeToAddress(addr)"
                  >
                    <span>{{ addr.name || addr.address }}</span>
                    <span class="mono addr-chip__email">&lt;{{ addr.address }}&gt;</span>
                  </button>
                </dd>
              </div>

              <div class="detail-row">
                <dt>日期</dt>
                <dd class="mono">{{ formatFullDateTime(headerSource.date) }}</dd>
              </div>
            </dl>
          </header>

          <!-- 验证码卡片（T-36，正文上方独立展示） -->
          <OtpCard
            v-if="preferencesStore.otpExtraction && headerSource.otp"
            :otp="headerSource.otp"
          />

          <!-- AI 总结与信息提取面板（T-41） -->
          <MailAIPanel
            v-if="aiPanelOpen && messageId"
            :message-id="messageId"
            :account-id="headerSource.accountId"
            @close="aiPanelOpen = false"
          />

          <!-- 邮件翻译卡片（T-41） -->
          <MailTranslationCard
            v-if="translateOpen && messageId"
            :message-id="messageId"
            :allow-remote-images="remoteImagesAllowed"
            @update:result="translationResult = $event"
            @update:show-original="translationShowOriginal = $event"
            @close="translateOpen = false"
          />

          <!-- 外部图片拦截提示条 -->
          <!-- hasRemoteImages 表示原文含外部图片；已放开图片（手动或全局设置）后不再提示 -->
          <div
            v-if="detail?.hasRemoteImages && !remoteImagesAllowed"
            class="remote-banner"
            data-testid="remote-images-banner"
            role="status"
          >
            <div class="remote-banner__text">
              <SIcon name="shield" :size="16" />
              <span>{{ messages.reader.blockedImages }}</span>
            </div>
            <SButton variant="secondary" size="sm" @click="loadMessage(detail.id, true)">
              {{ messages.reader.showImages }}
            </SButton>
          </div>

          <!-- 正文：加载中显示骨架屏，加载完成无灰框直接对齐阅读区 -->
          <div class="reader-body">
            <div
              v-if="loading && !detail"
              class="reader-body-skeleton"
              data-testid="reader-body-skeleton"
              aria-busy="true"
              aria-label="正在加载邮件正文"
            >
              <SSkeleton height="16px" width="92%" />
              <SSkeleton height="16px" width="84%" />
              <SSkeleton height="16px" width="96%" />
              <SSkeleton height="16px" width="68%" />
              <SSkeleton height="120px" width="100%" radius="var(--radius-md)" />
            </div>

            <SEmptyState
              v-else-if="error && !detail"
              icon="alert"
              :title="messages.inbox.errorTitle"
              :description="error"
            >
              <template #action>
                <SButton variant="secondary" @click="loadMessage(messageId, false)">
                  {{ messages.inbox.retry }}
                </SButton>
              </template>
            </SEmptyState>

            <template v-else-if="detail">
              <template v-if="showingTranslatedBody && translationResult">
                <SafeHtmlFrame
                  v-if="translationResult.html"
                  :html="translationResult.html"
                  :dark-smart="htmlDarkSmart"
                  :dark-original="htmlDarkOriginal"
                />
                <PlainTextBody v-else :text="translationResult.text || ''" />
              </template>
              <template v-else>
                <SafeHtmlFrame
                  v-if="detail.html"
                  :html="detail.html"
                  :dark-smart="htmlDarkSmart"
                  :dark-original="htmlDarkOriginal"
                />
                <PlainTextBody v-else :text="detail.text || ''" />
              </template>
            </template>
          </div>

          <!-- 附件列表（正文下方） -->
          <section v-if="detail?.attachments && detail.attachments.length > 0" class="attach-box">
            <h3 class="attach-heading">
              {{ messages.reader.attachmentsTitle(detail.attachments.length) }}
            </h3>
            <div class="attach-grid">
              <div v-for="att in detail.attachments" :key="att.id" class="attach-card">
                <div class="attach-lead">
                  <img
                    v-if="
                      att.id && getAttachmentKind(att.filename, att.contentType).kind === 'image'
                    "
                    :src="messagesApi.attachmentUrl(detail.id, att.id, true)"
                    :alt="att.filename || '图片附件'"
                    class="attach-thumb"
                    loading="lazy"
                  />
                  <div
                    v-else
                    :class="[
                      'attach-type-badge',
                      `attach-type-badge--${getAttachmentKind(att.filename, att.contentType).kind}`,
                    ]"
                    aria-hidden="true"
                  >
                    <SIcon
                      :name="
                        attachmentIconName(getAttachmentKind(att.filename, att.contentType).kind)
                      "
                      :size="18"
                    />
                  </div>

                  <div class="attach-info">
                    <div class="attach-name" :title="att.filename || '未命名附件'">
                      {{ att.filename || '未命名附件' }}
                    </div>
                    <div class="mono attach-size">
                      {{ getAttachmentKind(att.filename, att.contentType).label }} ·
                      {{ formatFileSize(att.size) }}
                    </div>
                  </div>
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

    <!-- 永久删除确认弹窗（回收站邮件） -->
    <SDialog
      :open="Boolean(permanentDeleteTargetId)"
      :title="messages.inbox.permanentDeleteTitle"
      @close="permanentDeleteTargetId = null"
    >
      <p class="empty-folder-msg" data-testid="reader-permanent-delete-dialog">
        {{ messages.inbox.permanentDeleteDesc(1) }}
      </p>
      <template #footer>
        <SButton variant="secondary" size="sm" @click="permanentDeleteTargetId = null">
          {{ messages.common.cancel }}
        </SButton>
        <SButton
          variant="danger"
          size="sm"
          data-testid="reader-permanent-delete-confirm"
          @click="confirmPermanentDelete"
        >
          {{ messages.inbox.permanentDeleteConfirm }}
        </SButton>
      </template>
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
  padding: 8px 16px;
  border-bottom: 1px solid var(--color-border-subtle);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: nowrap;
  flex-shrink: 0;
  background: var(--color-bg-surface);
}

.toolbar-group {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: nowrap;
  min-width: 0;
}

.dark-body-toggle,
.reader-tool-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 30px;
  padding: 0 10px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--weight-medium);
  white-space: nowrap;
  cursor: pointer;
}

.dark-body-toggle:hover,
.reader-tool-btn:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.dark-body-toggle.is-active,
.reader-tool-btn.is-active {
  background: var(--color-brand-soft);
  border-color: var(--color-brand-border);
  color: var(--color-brand-text);
}

.att-dl-link {
  display: inline-flex;
  align-items: center;
  min-height: 32px;
  padding: 0 10px;
  border-radius: var(--radius-sm);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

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
  padding: 22px 28px 40px;
}

.reader-inner {
  max-width: 820px;
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.reader-header {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding-bottom: 16px;
  border-bottom: 1px solid var(--color-border-subtle);
}

.subject-title {
  margin: 0;
  font-size: var(--text-xl);
  font-weight: var(--weight-semibold);
  line-height: var(--leading-tight);
  color: var(--color-text-primary);
}

.sender-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.sender-left {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  min-width: 0;
  flex: 1;
}

.reader-avatar-slot {
  margin-top: 2px;
}

.sender-info {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.sender-line {
  display: flex;
  align-items: baseline;
  gap: 6px;
  flex-wrap: wrap;
}

.sender-name {
  font-size: var(--text-base);
  font-weight: var(--weight-semibold);
  color: var(--color-text-primary);
}

.addr-link {
  padding: 0;
  border: 0;
  background: transparent;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  cursor: pointer;
}

.addr-link:hover {
  color: var(--color-brand-text);
  text-decoration: underline;
}

.recipients-toggle {
  align-self: flex-start;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 6px 2px 0;
  border: 0;
  background: transparent;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  cursor: pointer;
  border-radius: var(--radius-xs);
}

.recipients-toggle:hover {
  color: var(--color-text-primary);
}

.recipients-caret {
  font-size: 11px;
  color: var(--color-text-tertiary);
}

.sender-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.meta-date {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  white-space: nowrap;
}

.recipients-detail {
  margin: 0;
  padding: 12px 14px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-subtle);
  display: flex;
  flex-direction: column;
  gap: 8px;
  font-size: var(--text-xs);
}

.detail-row {
  display: grid;
  grid-template-columns: 64px minmax(0, 1fr);
  gap: 8px;
  align-items: baseline;
}

.detail-row dt {
  color: var(--color-text-tertiary);
  font-weight: var(--weight-medium);
}

.detail-row dd {
  margin: 0;
  color: var(--color-text-primary);
  min-width: 0;
}

.addr-chip-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.addr-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 8px;
  border-radius: var(--radius-full);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-size: var(--text-xs);
  cursor: pointer;
}

.addr-chip:hover {
  border-color: var(--color-brand);
  color: var(--color-brand-text);
}

.addr-chip__email {
  color: var(--color-text-tertiary);
  font-size: 11px;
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

.reader-body {
  width: 100%;
  min-width: 0;
}

.reader-body-skeleton {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding-top: 4px;
}

.attach-box {
  padding-top: 14px;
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
  gap: 10px;
}

.attach-lead {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  flex: 1;
}

.attach-thumb {
  width: 40px;
  height: 40px;
  border-radius: var(--radius-sm);
  object-fit: cover;
  border: 1px solid var(--color-border-subtle);
  flex-shrink: 0;
}

.attach-type-badge {
  width: 38px;
  height: 38px;
  border-radius: var(--radius-sm);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  color: var(--color-text-secondary);
}

.attach-type-badge--pdf {
  color: var(--color-danger-text);
  background: var(--color-danger-soft);
  border-color: var(--color-danger-border);
}

.attach-type-badge--sheet {
  color: var(--color-success-text);
  background: var(--color-success-soft);
  border-color: var(--color-success-border);
}

.attach-type-badge--doc {
  color: var(--color-brand-text);
  background: var(--color-brand-soft);
  border-color: var(--color-brand-border);
}

.attach-type-badge--archive {
  color: var(--color-warning-text);
  background: var(--color-warning-soft);
  border-color: var(--color-warning-border);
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

/* 窄屏（平板或较窄分栏）：文字按钮收起为图标 + aria-label */
@media (max-width: 1024px) {
  .toolbar-btn-label {
    display: none;
  }
}

/* 手机端：阅读页底部操作栏，触控区 >= 44px */
@media (max-width: 767px) {
  .toolbar-desktop-only {
    display: none;
  }

  .reader-toolbar {
    order: 2;
    border-bottom: none;
    border-top: 1px solid var(--color-border-default);
    padding: 6px 10px calc(6px + env(safe-area-inset-bottom, 0px));
    min-height: 54px;
  }

  .reader-scroll {
    order: 1;
    padding: 16px 14px 28px;
  }

  .subject-title {
    font-size: var(--text-lg);
  }

  .detail-row {
    grid-template-columns: 54px minmax(0, 1fr);
  }

  .attach-grid {
    grid-template-columns: 1fr;
  }

  .att-dl-link {
    min-height: var(--touch-target);
  }
}
</style>
