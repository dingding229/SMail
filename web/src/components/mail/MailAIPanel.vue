<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { RouterLink, useRouter } from 'vue-router';
import {
  ApiError,
  messagesApi,
  type MailAIRequest,
  type MailExtractionAI,
  type MailSummaryAI,
} from '@/api/client';
import { SBadge, SButton, SIcon, SSkeleton } from '@/components/ui';
import { useToastStore } from '@/stores/toast';
import { isSafeHttpUrl, mapAITranslateError } from '@/utils/aiTranslate';
import { copyOtpCode } from '@/utils/otp';
import { mapTelegramError } from '@/utils/telegram';

const props = defineProps<{
  messageId: string;
  accountId?: string;
  summaryFn?: (req: MailAIRequest) => Promise<MailSummaryAI>;
  extractFn?: ((req: MailAIRequest) => Promise<MailExtractionAI | null>) | null;
  hideSettingsLink?: boolean;
}>();

const emit = defineEmits<{
  disabled: [];
  ticketExpired: [];
  close: [];
}>();

const router = useRouter();
const toastStore = useToastStore();

const loading = ref(false);
const summary = ref<MailSummaryAI | null>(null);
const extraction = ref<MailExtractionAI | null>(null);
const errorMsg = ref('');
const errorCode = ref('');

let reqSeq = 0;

const needsConfigLink = computed(
  () => !props.hideSettingsLink && errorCode.value === 'ai_disabled',
);

const hasExtractionGroups = computed(() => {
  const e = extraction.value;
  if (!e) return false;
  return Boolean(
    e.actionItems?.length ||
    e.dates?.length ||
    e.amounts?.length ||
    e.links?.length ||
    e.codes?.length ||
    e.contacts?.length,
  );
});

async function loadAI(refresh = false): Promise<void> {
  const seq = ++reqSeq;
  loading.value = true;
  errorMsg.value = '';
  errorCode.value = '';

  try {
    const req: MailAIRequest = { refresh };
    const summaryPromise = props.summaryFn
      ? props.summaryFn(req)
      : messagesApi.aiSummary(props.messageId, req);
    const extractPromise =
      props.extractFn === null
        ? Promise.resolve(null)
        : props.extractFn
          ? props.extractFn(req).catch(() => null)
          : messagesApi.aiExtract(props.messageId, req).catch(() => null);

    const [sumRes, extRes] = await Promise.all([summaryPromise, extractPromise]);
    if (seq !== reqSeq) return;
    summary.value = sumRes;
    extraction.value = extRes;
  } catch (err) {
    if (seq !== reqSeq) return;
    summary.value = null;
    extraction.value = null;
    if (err instanceof ApiError) {
      errorCode.value = err.code;
      if (err.code === 'ai_disabled') {
        emit('disabled');
        errorMsg.value = props.hideSettingsLink ? 'AI 总结功能未启用' : '请先在设置中配置 AI';
      } else if (err.code === 'telegram_ticket_invalid') {
        emit('ticketExpired');
        errorMsg.value = mapTelegramError(err.code, err.message);
      } else {
        errorMsg.value = mapAITranslateError(err.code, err.message);
      }
    } else {
      errorCode.value = 'unknown';
      errorMsg.value = 'AI 分析失败，请稍后重试';
    }
  } finally {
    if (seq === reqSeq) {
      loading.value = false;
    }
  }
}

async function handleCopyCode(code: string): Promise<void> {
  await copyOtpCode(code);
  toastStore.show('已复制验证码', 'success');
}

function codeTypeLabel(type: 'verification' | 'tracking' | 'order' | 'other'): string {
  switch (type) {
    case 'verification':
      return '验证码';
    case 'tracking':
      return '快递单号';
    case 'order':
      return '订单号';
    default:
      return '编号';
  }
}

function handleComposeContact(email?: string, name?: string): void {
  if (!email) return;
  void router.push({
    path: '/compose',
    query: {
      to: email,
      toName: name || undefined,
      accountId: props.accountId,
    },
  });
}

function handleClose(): void {
  reqSeq += 1;
  emit('close');
}

watch(
  () => props.messageId,
  () => {
    summary.value = null;
    extraction.value = null;
    void loadAI(false);
  },
);

onMounted(() => {
  void loadAI(false);
});
</script>

<template>
  <section class="ai-panel" data-testid="mail-ai-panel" aria-label="AI 总结与信息提取">
    <div class="ai-panel__head">
      <div class="ai-panel__title">
        <SIcon name="sparkles" :size="15" />
        <span>AI 总结</span>
        <SBadge v-if="summary?.model" variant="neutral" data-testid="ai-model-badge">
          {{ summary.model }}
        </SBadge>
        <SBadge v-if="summary?.cached" variant="info" data-testid="ai-cached-badge">
          已缓存
        </SBadge>
        <SBadge
          v-if="summary?.truncated || extraction?.truncated"
          variant="warning"
          data-testid="ai-truncated-badge"
        >
          已截断
        </SBadge>
      </div>

      <div class="ai-panel__actions">
        <SButton
          variant="ghost"
          size="sm"
          :disabled="loading"
          data-testid="ai-refresh-btn"
          @click="loadAI(true)"
        >
          <SIcon name="refresh" :size="13" />
          <span>刷新</span>
        </SButton>
        <button
          type="button"
          class="ai-close-btn"
          aria-label="关闭 AI 总结"
          data-testid="ai-close-btn"
          @click="handleClose"
        >
          <SIcon name="close" :size="15" />
        </button>
      </div>
    </div>

    <div
      v-if="loading"
      class="ai-panel__skeleton"
      data-testid="ai-loading"
      aria-busy="true"
      aria-label="正在生成 AI 总结"
    >
      <SSkeleton height="14px" width="94%" />
      <SSkeleton height="14px" width="88%" />
      <SSkeleton height="14px" width="72%" />
      <SSkeleton height="64px" width="100%" radius="var(--radius-md)" />
    </div>

    <div v-else-if="errorMsg" class="ai-panel__error" role="alert" data-testid="ai-error">
      <div class="ai-panel__error-main">
        <SIcon name="alert" :size="15" />
        <span>{{ errorMsg }}</span>
      </div>
      <div class="ai-panel__error-actions">
        <RouterLink
          v-if="needsConfigLink"
          to="/settings/translation"
          class="ai-settings-link"
          data-testid="ai-settings-link"
        >
          前往设置
        </RouterLink>
        <SButton v-else variant="secondary" size="sm" @click="loadAI(false)">重试</SButton>
      </div>
    </div>

    <div v-else-if="summary" class="ai-panel__body">
      <!-- 摘要卡片（严格纯文本渲染，禁止 v-html） -->
      <div class="ai-summary-card" data-testid="ai-summary-card">
        <p class="ai-summary-text">{{ summary.summary }}</p>
        <ul v-if="summary.keyPoints?.length" class="ai-keypoints">
          <li v-for="(pt, idx) in summary.keyPoints" :key="idx">{{ pt }}</li>
        </ul>
      </div>

      <!-- 结构化提取卡片（空分组不显示） -->
      <div
        v-if="extraction && hasExtractionGroups"
        class="ai-extract-card"
        data-testid="ai-extract-card"
      >
        <div v-if="extraction.actionItems?.length" class="ai-group" data-testid="ai-group-actions">
          <h4 class="ai-group__title">待办事项</h4>
          <ul class="ai-list">
            <li v-for="(item, idx) in extraction.actionItems" :key="idx" class="ai-list__item">
              <span class="ai-item-main">{{ item.text }}</span>
              <span v-if="item.due" class="ai-item-meta mono">截止 {{ item.due }}</span>
            </li>
          </ul>
        </div>

        <div v-if="extraction.dates?.length" class="ai-group" data-testid="ai-group-dates">
          <h4 class="ai-group__title">关键日期</h4>
          <dl class="ai-kv-list">
            <div v-for="(d, idx) in extraction.dates" :key="idx" class="ai-kv-row">
              <dt>{{ d.text }}</dt>
              <dd v-if="d.iso" class="mono">{{ d.iso }}</dd>
            </div>
          </dl>
        </div>

        <div v-if="extraction.amounts?.length" class="ai-group" data-testid="ai-group-amounts">
          <h4 class="ai-group__title">金额信息</h4>
          <dl class="ai-kv-list">
            <div v-for="(amt, idx) in extraction.amounts" :key="idx" class="ai-kv-row">
              <dt>{{ amt.text }}</dt>
              <dd v-if="amt.value !== undefined || amt.currency" class="mono">
                <template v-if="amt.value !== undefined">{{ amt.value }}</template>
                <template v-if="amt.currency"> {{ amt.currency }}</template>
              </dd>
            </div>
          </dl>
        </div>

        <div v-if="extraction.codes?.length" class="ai-group" data-testid="ai-group-codes">
          <h4 class="ai-group__title">验证码 / 编号</h4>
          <div class="ai-chip-list">
            <div v-for="(c, idx) in extraction.codes" :key="idx" class="ai-code-chip">
              <span class="mono ai-code-chip__val">{{ c.value }}</span>
              <span class="ai-code-chip__purpose">{{ codeTypeLabel(c.type) }}</span>
              <button
                type="button"
                class="ai-code-chip__copy"
                :aria-label="`复制 ${c.value}`"
                @click="handleCopyCode(c.value)"
              >
                复制
              </button>
            </div>
          </div>
        </div>

        <div v-if="extraction.links?.length" class="ai-group" data-testid="ai-group-links">
          <h4 class="ai-group__title">相关链接</h4>
          <ul class="ai-list">
            <li v-for="(lnk, idx) in extraction.links" :key="idx" class="ai-list__item">
              <a
                v-if="isSafeHttpUrl(lnk.url)"
                :href="lnk.url"
                target="_blank"
                rel="noopener noreferrer"
                class="ai-link"
              >
                {{ lnk.text || lnk.url }}
              </a>
              <span v-else class="ai-unsafe-link" data-testid="ai-unsafe-link">
                {{ lnk.text ? `${lnk.text} (${lnk.url})` : lnk.url }}
              </span>
            </li>
          </ul>
        </div>

        <div v-if="extraction.contacts?.length" class="ai-group" data-testid="ai-group-contacts">
          <h4 class="ai-group__title">联系人</h4>
          <div class="ai-chip-list">
            <template v-for="(ct, idx) in extraction.contacts" :key="idx">
              <button
                v-if="ct.email"
                type="button"
                class="ai-contact-chip"
                :title="`写信给 ${ct.email}`"
                @click="handleComposeContact(ct.email, ct.name)"
              >
                <span class="ai-contact-chip__name">{{ ct.name || ct.email }}</span>
                <span class="mono ai-contact-chip__email">&lt;{{ ct.email }}&gt;</span>
                <span v-if="ct.phone" class="mono ai-contact-chip__role">{{ ct.phone }}</span>
              </button>
              <span v-else class="ai-contact-chip ai-contact-chip--static">
                <span class="ai-contact-chip__name">{{ ct.name || ct.phone }}</span>
                <span v-if="ct.phone && ct.name" class="mono ai-contact-chip__role">
                  {{ ct.phone }}
                </span>
              </span>
            </template>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.ai-panel {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 14px 16px;
  border-radius: var(--radius-lg);
  background: var(--color-brand-soft);
  border: 1px solid var(--color-brand-border);
}

.ai-panel__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.ai-panel__title {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: var(--text-sm);
  font-weight: var(--weight-semibold);
  color: var(--color-brand-text);
  flex-wrap: wrap;
}

.ai-panel__actions {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.ai-close-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border-radius: var(--radius-xs);
  color: var(--color-text-tertiary);
  cursor: pointer;
}

.ai-close-btn:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.ai-panel__skeleton {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.ai-panel__error {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  padding: 8px 10px;
  border-radius: var(--radius-md);
  background: var(--color-danger-soft);
  border: 1px solid var(--color-danger-border);
  color: var(--color-danger-text);
  font-size: var(--text-xs);
}

.ai-panel__error-main {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.ai-panel__error-actions {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.ai-settings-link {
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
  color: var(--color-brand-text);
  text-decoration: underline;
}

.ai-panel__body {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.ai-summary-card {
  padding: 12px 14px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.ai-summary-text {
  margin: 0;
  font-size: var(--text-sm);
  line-height: 1.65;
  color: var(--color-text-primary);
  white-space: pre-wrap;
  word-break: break-word;
}

.ai-keypoints {
  margin: 0;
  padding-left: 18px;
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: var(--text-xs);
  line-height: 1.55;
  color: var(--color-text-secondary);
}

.ai-extract-card {
  padding: 12px 14px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px 16px;
}

.ai-group {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.ai-group__title {
  margin: 0;
  font-size: 11px;
  font-weight: var(--weight-semibold);
  color: var(--color-text-tertiary);
}

.ai-list {
  margin: 0;
  padding: 0;
  list-style: none;
  display: flex;
  flex-direction: column;
  gap: 5px;
  font-size: var(--text-xs);
  color: var(--color-text-primary);
}

.ai-list__item {
  display: flex;
  flex-direction: column;
  gap: 2px;
  word-break: break-word;
}

.ai-item-meta {
  font-size: 11px;
  color: var(--color-text-tertiary);
}

.ai-kv-list {
  margin: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: var(--text-xs);
}

.ai-kv-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}

.ai-kv-row dt {
  color: var(--color-text-secondary);
}

.ai-kv-row dd {
  margin: 0;
  color: var(--color-text-primary);
  font-weight: var(--weight-medium);
}

.ai-chip-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.ai-code-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 3px 8px;
  border-radius: var(--radius-sm);
  background: var(--color-success-soft);
  border: 1px solid var(--color-success-border);
  font-size: var(--text-xs);
}

.ai-code-chip__val {
  font-weight: var(--weight-bold);
  color: var(--color-text-primary);
}

.ai-code-chip__purpose {
  font-size: 11px;
  color: var(--color-text-secondary);
}

.ai-code-chip__copy {
  padding: 1px 6px;
  border-radius: var(--radius-xs);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-success-border);
  color: var(--color-success-text);
  font-size: 11px;
  font-weight: var(--weight-semibold);
  cursor: pointer;
}

.ai-link {
  color: var(--color-brand-text);
  text-decoration: underline;
  word-break: break-all;
}

.ai-unsafe-link {
  color: var(--color-text-tertiary);
  word-break: break-all;
}

.ai-contact-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 8px;
  border-radius: var(--radius-full);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface-subtle);
  color: var(--color-text-primary);
  font-size: var(--text-xs);
  cursor: pointer;
  flex-wrap: wrap;
}

.ai-contact-chip:hover {
  border-color: var(--color-brand);
  color: var(--color-brand-text);
}

.ai-contact-chip__role,
.ai-contact-chip__email {
  font-size: 11px;
  color: var(--color-text-tertiary);
}

@media (max-width: 767px) {
  .ai-panel {
    padding: 12px;
  }

  .ai-extract-card {
    grid-template-columns: 1fr;
  }
}
</style>
