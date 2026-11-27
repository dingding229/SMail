<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { useRoute } from 'vue-router';
import {
  ApiError,
  telegramWebAppApi,
  type Attachment,
  type MailAIRequest,
  type MailSummaryAI,
  type MailTranslation,
  type MessageDetail,
  type TranslateRequest,
} from '@/api/client';
import MailAIPanel from '@/components/mail/MailAIPanel.vue';
import MailTranslationCard from '@/components/mail/MailTranslationCard.vue';
import OtpCard from '@/components/mail/OtpCard.vue';
import PlainTextBody from '@/components/mail/PlainTextBody.vue';
import SafeHtmlFrame from '@/components/mail/SafeHtmlFrame.vue';
import { SButton, SEmptyState, SIcon, SSkeleton } from '@/components/ui';
import type { IconName } from '@/components/ui/SIcon.vue';
import SenderAvatar from '@/components/ui/SenderAvatar.vue';
import { formatFileSize, formatFullDateTime, formatMailDate } from '@/utils/date';
import { formatRecipientSummary, getAttachmentKind, type AttachmentKind } from '@/utils/reader';
import {
  buildTelegramThemeVars,
  loadTelegramWebAppSdk,
  mapTelegramError,
  type TelegramWebApp,
} from '@/utils/telegram';

const route = useRoute();

const messageId = computed(() => String(route.params.id ?? ''));

const loading = ref(true);
const errorCode = ref('');
const errorMessage = ref('');
const ticket = ref<string | null>(null);
const detail = ref<MessageDetail | null>(null);
const allowRemoteImages = ref(false);
const recipientsExpanded = ref(false);

const translateOpen = ref(false);
const translationResult = ref<MailTranslation | null>(null);
const translationShowOriginal = ref(false);

const aiPanelOpen = ref(false);
const aiDisabled = ref(false);

const colorScheme = ref<'light' | 'dark'>('light');
const themeStyle = ref<Record<string, string>>({});

let webAppRef: TelegramWebApp | null = null;

const isDark = computed(() => colorScheme.value === 'dark');
const showingTranslatedBody = computed(
  () => translateOpen.value && Boolean(translationResult.value) && !translationShowOriginal.value,
);

const recipientSummary = computed(() =>
  detail.value ? formatRecipientSummary(detail.value.to, detail.value.cc) : '',
);

function attachmentIconName(kind: AttachmentKind): IconName {
  if (kind === 'image') return 'file-image';
  if (kind === 'sheet') return 'file-sheet';
  if (kind === 'archive') return 'file-archive';
  return 'file';
}

function isSafeAttachmentUrl(url?: string): boolean {
  if (!url) return false;
  const trimmed = url.trim();
  if (trimmed.startsWith('/')) return true;
  try {
    const parsed = new URL(trimmed);
    return parsed.protocol === 'https:' || parsed.protocol === 'http:';
  } catch {
    return false;
  }
}

function syncTelegramTheme(wa: TelegramWebApp | null): void {
  if (!wa) return;
  colorScheme.value = wa.colorScheme === 'dark' ? 'dark' : 'light';
  themeStyle.value = buildTelegramThemeVars(wa.themeParams);
}

function onThemeChanged(): void {
  syncTelegramTheme(webAppRef);
}

async function fetchDetail(remoteImages: boolean): Promise<void> {
  if (!ticket.value || !messageId.value) return;
  loading.value = true;
  errorCode.value = '';
  errorMessage.value = '';
  try {
    allowRemoteImages.value = remoteImages;
    const data = await telegramWebAppApi.getMessage(messageId.value, ticket.value, remoteImages);
    detail.value = data;
  } catch (err) {
    detail.value = null;
    if (err instanceof ApiError) {
      errorCode.value = err.code;
      errorMessage.value = mapTelegramError(err.code, err.message);
    } else {
      errorCode.value = 'unknown';
      errorMessage.value = '加载邮件失败，请稍后重试';
    }
  } finally {
    loading.value = false;
  }
}

async function bootTma(): Promise<void> {
  loading.value = true;
  errorCode.value = '';
  errorMessage.value = '';

  const wa = await loadTelegramWebAppSdk();
  webAppRef = wa;

  if (wa) {
    try {
      wa.ready();
      wa.expand();
    } catch {
      // ignore SDK errors in restricted environments
    }
    syncTelegramTheme(wa);
    wa.onEvent?.('themeChanged', onThemeChanged);
  }

  const initData = wa?.initData?.trim() || '';
  if (!initData) {
    loading.value = false;
    errorCode.value = 'no_init_data';
    errorMessage.value = '请在 Telegram 客户端内打开此邮件链接';
    return;
  }

  if (!messageId.value) {
    loading.value = false;
    errorCode.value = 'not_found';
    errorMessage.value = '邮件标识缺失';
    return;
  }

  try {
    const session = await telegramWebAppApi.createSession(initData, messageId.value);
    ticket.value = session.ticket;
    await fetchDetail(false);
  } catch (err) {
    loading.value = false;
    if (err instanceof ApiError) {
      errorCode.value = err.code;
      errorMessage.value = mapTelegramError(err.code, err.message);
    } else {
      errorCode.value = 'unknown';
      errorMessage.value = '身份验证失败，请回到 Telegram 重新打开';
    }
  }
}

function handleTranslateRequest(req: TranslateRequest): Promise<MailTranslation> {
  if (!ticket.value) {
    return Promise.reject(new ApiError(403, 'telegram_ticket_invalid', 'missing ticket'));
  }
  return telegramWebAppApi.translate(messageId.value, ticket.value, {
    ...req,
    allowRemoteImages: allowRemoteImages.value,
  });
}

function handleAISummaryRequest(req: MailAIRequest): Promise<MailSummaryAI> {
  if (!ticket.value) {
    return Promise.reject(new ApiError(403, 'telegram_ticket_invalid', 'missing ticket'));
  }
  return telegramWebAppApi.aiSummary(messageId.value, ticket.value, req);
}

function handleAIDisabled(): void {
  aiDisabled.value = true;
}

function handleTicketExpired(): void {
  errorCode.value = 'telegram_ticket_invalid';
  errorMessage.value = mapTelegramError('telegram_ticket_invalid');
  detail.value = null;
  translateOpen.value = false;
  aiPanelOpen.value = false;
}

function getAttachmentDownloadHref(att: Attachment): string {
  return isSafeAttachmentUrl(att.downloadUrl) ? att.downloadUrl! : '';
}

function getAttachmentInlineSrc(att: Attachment): string {
  return isSafeAttachmentUrl(att.inlineUrl) ? att.inlineUrl! : '';
}

onMounted(() => {
  void bootTma();
});

onBeforeUnmount(() => {
  webAppRef?.offEvent?.('themeChanged', onThemeChanged);
});
</script>

<template>
  <div class="tma-root" :data-theme="colorScheme" :style="themeStyle" data-testid="tma-mail-view">
    <!-- 顶部轻量操作栏（仅在加载出邮件时展示） -->
    <header v-if="detail" class="tma-topbar" role="toolbar" aria-label="邮件操作">
      <div class="tma-topbar__brand">
        <SIcon name="mail" :size="16" />
        <span>SMail</span>
      </div>
      <div class="tma-topbar__actions">
        <button
          type="button"
          :class="['tma-tool-btn', { 'is-active': translateOpen }]"
          :aria-pressed="translateOpen"
          data-testid="tma-translate-btn"
          @click="translateOpen = !translateOpen"
        >
          <SIcon name="languages" :size="15" />
          <span>翻译</span>
        </button>

        <button
          v-if="!aiDisabled"
          type="button"
          :class="['tma-tool-btn', { 'is-active': aiPanelOpen }]"
          :aria-pressed="aiPanelOpen"
          data-testid="tma-ai-btn"
          @click="aiPanelOpen = !aiPanelOpen"
        >
          <SIcon name="sparkles" :size="15" />
          <span>AI 总结</span>
        </button>
      </div>
    </header>

    <main class="tma-main">
      <!-- 加载中骨架屏 -->
      <div
        v-if="loading"
        class="tma-loading"
        data-testid="tma-loading"
        aria-busy="true"
        aria-label="正在加载邮件"
      >
        <SSkeleton height="24px" width="78%" />
        <SSkeleton height="42px" width="100%" />
        <SSkeleton height="180px" width="100%" radius="var(--radius-md)" />
      </div>

      <!-- 错误态（无 initData / 校验失败 / 票据过期等） -->
      <div v-else-if="errorMessage" class="tma-error" data-testid="tma-error" role="alert">
        <SEmptyState icon="alert" title="无法打开邮件" :description="errorMessage" />
      </div>

      <!-- 邮件内容 -->
      <article v-else-if="detail" class="tma-article" data-testid="tma-mail-content">
        <header class="tma-header">
          <h1 class="tma-subject" data-testid="tma-subject">
            {{ detail.subject || '（无主题）' }}
          </h1>

          <div class="tma-sender-row">
            <SenderAvatar :from="detail.from" :seen="false" :size="36" />
            <div class="tma-sender-meta">
              <div class="tma-sender-top">
                <span class="tma-sender-name">{{ detail.from.name || detail.from.address }}</span>
                <time
                  class="tma-date tnum"
                  :datetime="detail.date"
                  :title="formatFullDateTime(detail.date)"
                >
                  {{ formatMailDate(detail.date) }}
                </time>
              </div>
              <div class="tma-sender-addr mono">&lt;{{ detail.from.address }}&gt;</div>
              <button
                type="button"
                class="tma-recipients-toggle"
                :aria-expanded="recipientsExpanded"
                data-testid="tma-recipients-toggle"
                @click="recipientsExpanded = !recipientsExpanded"
              >
                <span>{{ recipientSummary }}</span>
                <span aria-hidden="true">{{ recipientsExpanded ? '▴' : '▾' }}</span>
              </button>
            </div>
          </div>

          <dl v-if="recipientsExpanded" class="tma-recipients-detail">
            <div class="tma-detail-row">
              <dt>发件人</dt>
              <dd class="mono">
                {{
                  detail.from.name
                    ? `${detail.from.name} <${detail.from.address}>`
                    : detail.from.address
                }}
              </dd>
            </div>
            <div v-if="detail.to?.length" class="tma-detail-row">
              <dt>收件人</dt>
              <dd class="mono">
                {{
                  detail.to.map((a) => (a.name ? `${a.name} <${a.address}>` : a.address)).join('，')
                }}
              </dd>
            </div>
            <div v-if="detail.cc?.length" class="tma-detail-row">
              <dt>抄送</dt>
              <dd class="mono">
                {{
                  detail.cc.map((a) => (a.name ? `${a.name} <${a.address}>` : a.address)).join('，')
                }}
              </dd>
            </div>
            <div class="tma-detail-row">
              <dt>时间</dt>
              <dd class="mono">{{ formatFullDateTime(detail.date) }}</dd>
            </div>
          </dl>
        </header>

        <!-- 验证码卡片（过期置灰、可复制） -->
        <OtpCard v-if="detail.otp" :otp="detail.otp" />

        <!-- AI 总结面板（走票据接口） -->
        <MailAIPanel
          v-if="aiPanelOpen"
          :message-id="messageId"
          :summary-fn="handleAISummaryRequest"
          :extract-fn="null"
          hide-settings-link
          @disabled="handleAIDisabled"
          @ticket-expired="handleTicketExpired"
          @close="aiPanelOpen = false"
        />

        <!-- 邮件翻译卡片（走票据接口） -->
        <MailTranslationCard
          v-if="translateOpen"
          :message-id="messageId"
          :translate-fn="handleTranslateRequest"
          hide-settings-link
          @update:result="translationResult = $event"
          @update:show-original="translationShowOriginal = $event"
          @ticket-expired="handleTicketExpired"
          @close="translateOpen = false"
        />

        <!-- 外部图片拦截横幅 -->
        <div
          v-if="detail.hasRemoteImages && !allowRemoteImages"
          class="tma-remote-banner"
          role="status"
          data-testid="tma-remote-images-banner"
        >
          <div class="tma-remote-banner__text">
            <SIcon name="shield" :size="15" />
            <span>已拦截外部图片以保护隐私</span>
          </div>
          <SButton
            variant="secondary"
            size="sm"
            data-testid="tma-show-images-btn"
            @click="fetchDetail(true)"
          >
            显示图片
          </SButton>
        </div>

        <!-- 邮件正文（无脚本 SafeHtmlFrame / PlainTextBody，严禁 v-html） -->
        <div class="tma-body">
          <template v-if="showingTranslatedBody && translationResult">
            <SafeHtmlFrame
              v-if="translationResult.html"
              :html="translationResult.html"
              :dark-smart="isDark"
              :dark-original="false"
            />
            <PlainTextBody v-else :text="translationResult.text || ''" />
          </template>
          <template v-else>
            <SafeHtmlFrame
              v-if="detail.html"
              :html="detail.html"
              :dark-smart="isDark"
              :dark-original="false"
            />
            <PlainTextBody v-else :text="detail.text || ''" />
          </template>
        </div>

        <!-- 附件列表（使用 TMA 返回的签名下载地址） -->
        <section
          v-if="detail.attachments && detail.attachments.length > 0"
          class="tma-attach-box"
          data-testid="tma-attachments"
        >
          <h2 class="tma-attach-heading">附件（{{ detail.attachments.length }}）</h2>
          <div class="tma-attach-list">
            <div v-for="att in detail.attachments" :key="att.id" class="tma-attach-card">
              <div class="tma-attach-lead">
                <img
                  v-if="
                    getAttachmentKind(att.filename, att.contentType).kind === 'image' &&
                    getAttachmentInlineSrc(att)
                  "
                  :src="getAttachmentInlineSrc(att)"
                  :alt="att.filename || '图片附件'"
                  class="tma-attach-thumb"
                  loading="lazy"
                />
                <div v-else class="tma-attach-icon" aria-hidden="true">
                  <SIcon
                    :name="
                      attachmentIconName(getAttachmentKind(att.filename, att.contentType).kind)
                    "
                    :size="17"
                  />
                </div>
                <div class="tma-attach-info">
                  <div class="tma-attach-name">{{ att.filename || '未命名附件' }}</div>
                  <div class="tma-attach-size mono">
                    {{ getAttachmentKind(att.filename, att.contentType).label }} ·
                    {{ formatFileSize(att.size) }}
                  </div>
                </div>
              </div>
              <a
                v-if="getAttachmentDownloadHref(att)"
                :href="getAttachmentDownloadHref(att)"
                download
                target="_blank"
                rel="noopener noreferrer"
                class="tma-attach-dl"
                data-testid="tma-attach-download"
              >
                下载
              </a>
            </div>
          </div>
        </section>
      </article>
    </main>
  </div>
</template>

<style scoped>
.tma-root {
  min-height: 100dvh;
  background: var(--color-bg-app);
  color: var(--color-text-primary);
  display: flex;
  flex-direction: column;
}

.tma-topbar {
  position: sticky;
  top: 0;
  z-index: 10;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 10px 14px;
  background: var(--color-bg-surface);
  border-bottom: 1px solid var(--color-border-subtle);
}

.tma-topbar__brand {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: var(--text-sm);
  font-weight: var(--weight-semibold);
  color: var(--color-text-primary);
}

.tma-topbar__actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.tma-tool-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 32px;
  padding: 0 10px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--weight-medium);
  cursor: pointer;
}

.tma-tool-btn.is-active {
  background: var(--color-brand-soft);
  border-color: var(--color-brand-border);
  color: var(--color-brand-text);
}

.tma-main {
  flex: 1;
  width: 100%;
  max-width: 640px;
  margin: 0 auto;
  padding: 14px 14px calc(24px + env(safe-area-inset-bottom, 0px));
  box-sizing: border-box;
}

.tma-loading,
.tma-article {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.tma-error {
  min-height: 60vh;
  display: flex;
  align-items: center;
  justify-content: center;
}

.tma-header {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding-bottom: 12px;
  border-bottom: 1px solid var(--color-border-subtle);
}

.tma-subject {
  margin: 0;
  font-size: var(--text-lg);
  font-weight: var(--weight-semibold);
  line-height: 1.35;
  color: var(--color-text-primary);
  word-break: break-word;
}

.tma-sender-row {
  display: flex;
  align-items: flex-start;
  gap: 10px;
}

.tma-sender-meta {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.tma-sender-top {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}

.tma-sender-name {
  font-size: var(--text-sm);
  font-weight: var(--weight-semibold);
  color: var(--color-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tma-date {
  font-size: 11px;
  color: var(--color-text-tertiary);
  flex-shrink: 0;
}

.tma-sender-addr {
  font-size: 11px;
  color: var(--color-text-tertiary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tma-recipients-toggle {
  align-self: flex-start;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 0;
  border: 0;
  background: transparent;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  cursor: pointer;
}

.tma-recipients-detail {
  margin: 0;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-subtle);
  display: flex;
  flex-direction: column;
  gap: 6px;
  font-size: var(--text-xs);
}

.tma-detail-row {
  display: grid;
  grid-template-columns: 48px minmax(0, 1fr);
  gap: 8px;
}

.tma-detail-row dt {
  color: var(--color-text-tertiary);
}

.tma-detail-row dd {
  margin: 0;
  color: var(--color-text-primary);
  word-break: break-all;
}

.tma-remote-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--color-warning-soft);
  border: 1px solid var(--color-warning-border);
  color: var(--color-warning-text);
  font-size: var(--text-xs);
}

.tma-remote-banner__text {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.tma-body {
  width: 100%;
  min-width: 0;
}

.tma-attach-box {
  padding-top: 12px;
  border-top: 1px solid var(--color-border-subtle);
}

.tma-attach-heading {
  margin: 0 0 8px;
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
  color: var(--color-text-tertiary);
}

.tma-attach-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.tma-attach-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-default);
}

.tma-attach-lead {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  flex: 1;
}

.tma-attach-thumb {
  width: 36px;
  height: 36px;
  border-radius: var(--radius-sm);
  object-fit: cover;
  flex-shrink: 0;
}

.tma-attach-icon {
  width: 36px;
  height: 36px;
  border-radius: var(--radius-sm);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  color: var(--color-text-secondary);
  flex-shrink: 0;
}

.tma-attach-info {
  min-width: 0;
}

.tma-attach-name {
  font-size: var(--text-sm);
  font-weight: var(--weight-medium);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.tma-attach-size {
  font-size: 11px;
  color: var(--color-text-tertiary);
}

.tma-attach-dl {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  padding: 6px 12px;
  border-radius: var(--radius-sm);
  background: var(--color-brand);
  color: var(--color-text-on-brand);
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
  text-decoration: none;
}
</style>
