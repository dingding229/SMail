<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router';
import {
  ApiError,
  composeApi,
  contactsApi,
  messagesApi,
  type Address,
  type ComposeInput,
  type InlineImageInput,
} from '@/api/client';
import AddressChipInput from '@/components/compose/AddressChipInput.vue';
import RichTextEditor from '@/components/compose/RichTextEditor.vue';
import AppShell from '@/components/layout/AppShell.vue';
import { SButton, SDialog, SIcon, SIconButton, SMenu } from '@/components/ui';
import { messages } from '@/i18n/zh-CN';
import { useAccountsStore } from '@/stores/accounts';
import { useFoldersStore } from '@/stores/folders';
import { useToastStore } from '@/stores/toast';
import {
  buildQuotedHtml,
  computeReplyRecipients,
  createDraftAutoSaver,
  createUndoableSend,
  formatSubjectPrefix,
  mentionsAttachment,
  replaceAccountSignature,
} from '@/utils/compose';
import { formatFileSize } from '@/utils/date';
import {
  extractDraftInlineImageMap,
  extractReferencedCids,
  generateContentId,
  replaceUrlsWithCid,
} from '@/utils/inlineImages';

interface UploadedAttachmentItem {
  localId: string;
  uploadId?: string;
  forwardMessageId?: string;
  forwardAttachmentId?: string;
  filename: string;
  size: number;
  progress: number;
  uploading: boolean;
  error?: string;
}

interface InlineImageTrack {
  uploadId: string;
  contentId: string;
  previewUrl: string;
  isBlob: boolean;
}

const MAX_ATTACHMENT_BYTES = 25 * 1024 * 1024; // 25 MB

const route = useRoute();
const router = useRouter();
const accountsStore = useAccountsStore();
const foldersStore = useFoldersStore();
const toastStore = useToastStore();

const mode = ref<'new' | 'reply' | 'replyAll' | 'forward'>('new');
const inReplyToMessageId = ref<string | null>(null);
const accountId = ref('');
const toList = ref<Address[]>([]);
const ccList = ref<Address[]>([]);
const bccList = ref<Address[]>([]);
const showCcBcc = ref(false);
const subject = ref('');
const htmlBody = ref('');
const attachments = ref<UploadedAttachmentItem[]>([]);
const inlineImages = ref<InlineImageTrack[]>([]);
const draftInlineUrlToCid = ref<Map<string, string>>(new Map());
const editorCompRef = ref<InstanceType<typeof RichTextEditor> | null>(null);
const fileInputRef = ref<HTMLInputElement | null>(null);

const dirty = ref(false);
const initialized = ref(false);
const savedTimeText = ref('');
const sending = ref(false);
const pendingUndo = ref(false);
const sendError = ref('');
const sendWarning = ref('');
const recipientError = ref('');
const confirmDialog = ref<{
  open: boolean;
  title: string;
  message: string;
  onConfirm: (() => void) | null;
}>({ open: false, title: '', message: '', onConfirm: null });

const forceKeyboardOffset = computed(() => (route.query.keyboard === '1' ? 260 : 0));
const keyboardOpen = ref(false);

const enabledAccounts = computed(() => accountsStore.items.filter((a) => a.enabled !== false));

const selectedAccount = computed(() => accountsStore.items.find((a) => a.id === accountId.value));

// 地址自动补全改用后端 GET /contacts?q= 接口
async function searchContacts(query: string): Promise<Address[]> {
  const items = await contactsApi.search(query, 10);
  return items.map((c) => ({ name: c.name, address: c.address }));
}

const mobileMoreItems = [
  { id: 'saveDraft', label: '保存草稿' },
  { id: 'discard', label: '丢弃草稿', danger: true },
];

function nowHHmm(): string {
  const d = new Date();
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
}

function buildComposePayload(): ComposeInput {
  const uploadIds = attachments.value
    .filter((a) => a.uploadId && !a.uploading && !a.error)
    .map((a) => a.uploadId as string);
  const forwardAttachments = attachments.value
    .filter((a) => a.forwardMessageId && a.forwardAttachmentId)
    .map((a) => ({
      messageId: a.forwardMessageId as string,
      attachmentId: a.forwardAttachmentId as string,
    }));

  // 将编辑器中的 blob 预览 URL 与草稿签名 URL 统一还原为 cid:<contentId>
  const urlToCid = new Map<string, string>(draftInlineUrlToCid.value);
  for (const img of inlineImages.value) {
    urlToCid.set(img.previewUrl, img.contentId);
  }
  const outgoingHtml = replaceUrlsWithCid(htmlBody.value, urlToCid);
  const referencedCids = extractReferencedCids(outgoingHtml);
  const activeInlineImages: InlineImageInput[] = inlineImages.value
    .filter((img) => referencedCids.has(img.contentId))
    .map((img) => ({ uploadId: img.uploadId, contentId: img.contentId }));

  return {
    accountId: accountId.value,
    draftId: autoSaver.getDraftId(),
    to: toList.value,
    cc: ccList.value.length ? ccList.value : undefined,
    bcc: bccList.value.length ? bccList.value : undefined,
    subject: subject.value,
    html: outgoingHtml,
    uploadIds: uploadIds.length ? uploadIds : undefined,
    inlineImages: activeInlineImages.length ? activeInlineImages : undefined,
    forwardAttachments: forwardAttachments.length ? forwardAttachments : undefined,
    inReplyToMessageId: inReplyToMessageId.value,
    mode: mode.value,
  };
}

const autoSaver = createDraftAutoSaver(
  {
    postDraft: async () => {
      const res = await composeApi.saveDraft(buildComposePayload());
      return res.draftId;
    },
    putDraft: async (id) => {
      const res = await composeApi.updateDraft(id, buildComposePayload());
      return res.draftId;
    },
    onSaved: () => {
      dirty.value = false;
      savedTimeText.value = `已保存 · ${nowHHmm()}`;
      void foldersStore.fetchFolders(true);
    },
    onError: () => {
      // 自动保存静默失败，保留 dirty 标记
    },
  },
  3000,
);

const undoableSend = createUndoableSend(5000);

function markDirty(): void {
  if (!initialized.value) return;
  dirty.value = true;
  if (
    accountId.value &&
    (toList.value.length > 0 || subject.value.trim() || htmlBody.value.trim())
  ) {
    autoSaver.schedule();
  }
}

watch([toList, ccList, bccList, subject, htmlBody], () => {
  markDirty();
});

watch(
  () => accountsStore.items,
  (list) => {
    if (!accountId.value && list.length > 0) {
      const preferred = enabledAccounts.value[0] ?? list[0];
      accountId.value = preferred?.id ?? '';
    }
  },
);

watch(accountId, (nextId, prevId) => {
  if (!initialized.value || !nextId || nextId === prevId) return;
  const acc = accountsStore.items.find((a) => a.id === nextId);
  htmlBody.value = replaceAccountSignature(htmlBody.value, acc?.signature);
  markDirty();
});

async function handleSaveDraftManual(): Promise<void> {
  if (!accountId.value) {
    toastStore.show('请先选择发件账户', 'warning');
    return;
  }
  const id = await autoSaver.saveNow();
  if (id) {
    toastStore.show('草稿已保存', 'success');
  } else {
    toastStore.show('保存草稿失败，请稍后重试', 'danger');
  }
}

async function handleDiscard(): Promise<void> {
  autoSaver.cancel();
  const id = autoSaver.getDraftId();
  if (id) {
    try {
      await composeApi.deleteDraft(id);
    } catch {
      // ignore delete error on discard
    }
  }
  dirty.value = false;
  toastStore.show('草稿已丢弃', 'info');
  await router.replace('/inbox');
}

function onMobileMore(id: string): void {
  if (id === 'saveDraft') void handleSaveDraftManual();
  else if (id === 'discard') void handleDiscard();
}

async function handleInlineImages(files: File[]): Promise<void> {
  for (const file of files) {
    if (file.size > MAX_ATTACHMENT_BYTES) {
      toastStore.show(`图片「${file.name}」超过 25 MB 上限`, 'danger');
      continue;
    }
    try {
      const uploaded = await composeApi.uploadAttachment(file);
      const contentId = generateContentId(file.name.replace(/\.[^.]+$/, ''));
      const previewUrl = URL.createObjectURL(file);
      inlineImages.value = [
        ...inlineImages.value,
        { uploadId: uploaded.uploadId, contentId, previewUrl, isBlob: true },
      ];
      editorCompRef.value?.insertInlineImage(previewUrl, file.name || '内联图片', contentId);
      markDirty();
    } catch {
      toastStore.show(`图片「${file.name || '粘贴图片'}」上传失败`, 'danger');
    }
  }
}

async function handleFiles(files: File[]): Promise<void> {
  for (const file of files) {
    if (file.size > MAX_ATTACHMENT_BYTES) {
      toastStore.show(`附件「${file.name}」超过 25 MB 上限`, 'danger');
      continue;
    }
    const localId = `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
    const entry: UploadedAttachmentItem = {
      localId,
      filename: file.name || '粘贴图片.png',
      size: file.size,
      progress: 0,
      uploading: true,
    };
    attachments.value = [...attachments.value, entry];

    try {
      const uploaded = await composeApi.uploadAttachment(file, (pct) => {
        const target = attachments.value.find((a) => a.localId === localId);
        if (target) target.progress = pct;
      });
      const target = attachments.value.find((a) => a.localId === localId);
      if (target) {
        target.uploadId = uploaded.uploadId;
        target.filename = uploaded.filename;
        target.size = uploaded.size;
        target.progress = 100;
        target.uploading = false;
      }
      markDirty();
    } catch (err) {
      const target = attachments.value.find((a) => a.localId === localId);
      if (target) {
        target.uploading = false;
        target.error = err instanceof ApiError ? err.message : '上传失败';
      }
      toastStore.show(`附件「${file.name}」上传失败`, 'danger');
    }
  }
}

function onFileInputChange(e: Event): void {
  const input = e.target as HTMLInputElement;
  const files = Array.from(input.files ?? []);
  input.value = '';
  if (files.length > 0) void handleFiles(files);
}

function removeAttachment(localId: string): void {
  attachments.value = attachments.value.filter((a) => a.localId !== localId);
  markDirty();
}

async function executeRealSend(): Promise<void> {
  sending.value = true;
  sendError.value = '';
  sendWarning.value = '';
  try {
    const res = await composeApi.send(buildComposePayload());
    dirty.value = false;
    pendingUndo.value = false;
    autoSaver.setDraftId(null);
    void foldersStore.fetchFolders(true);

    if (res.warning) {
      // 202 带 warning 表示邮件已发出，提示用户且绝不重发
      sendWarning.value = `邮件已发出（${res.warning}）`;
      toastStore.show(sendWarning.value, 'warning', 6000);
      await router.replace('/inbox');
    } else {
      toastStore.show('邮件已发送', 'success');
      await router.replace('/inbox');
    }
  } catch (err) {
    pendingUndo.value = false;
    if (err instanceof ApiError) {
      if (err.status === 429) {
        const wait = err.retryAfter ?? 60;
        sendError.value = `发件过于频繁，请等待 ${wait} 秒后再试`;
        toastStore.show(sendError.value, 'warning', 5000);
      } else {
        sendError.value = err.message;
        toastStore.show(err.message, 'danger', 5000);
      }
    } else {
      sendError.value = messages.common.unknownError;
      toastStore.show(sendError.value, 'danger');
    }
  } finally {
    sending.value = false;
  }
}

function scheduleSendWithUndo(): void {
  autoSaver.cancel();
  pendingUndo.value = true;
  const handle = undoableSend.schedule(() => {
    void executeRealSend();
  });

  toastStore.show('邮件将在 5 秒后发送', 'info', 5000, {
    actionLabel: '撤销',
    onAction: () => {
      if (handle.cancel()) {
        pendingUndo.value = false;
        toastStore.show('已撤销发送', 'info');
      }
    },
  });
}

function handleSendClick(): void {
  if (sending.value || pendingUndo.value) return;
  recipientError.value = '';
  sendError.value = '';

  if (toList.value.length === 0) {
    recipientError.value = '请至少填写一位收件人';
    return;
  }
  if (attachments.value.some((a) => a.uploading)) {
    toastStore.show('请等待附件上传完成', 'warning');
    return;
  }

  const checkAttachmentHint = () => {
    if (attachments.value.length === 0 && mentionsAttachment(subject.value, htmlBody.value)) {
      confirmDialog.value = {
        open: true,
        title: '似乎忘记添加附件',
        message: '您的邮件中提到了“附件”，但当前未附加任何文件。仍要继续发送吗？',
        onConfirm: () => {
          confirmDialog.value.open = false;
          scheduleSendWithUndo();
        },
      };
      return;
    }
    scheduleSendWithUndo();
  };

  if (!subject.value.trim()) {
    confirmDialog.value = {
      open: true,
      title: '主题为空',
      message: '当前邮件没有填写主题，确定要直接发送吗？',
      onConfirm: () => {
        confirmDialog.value.open = false;
        checkAttachmentHint();
      },
    };
    return;
  }

  checkAttachmentHint();
}

function onBeforeUnload(e: BeforeUnloadEvent): void {
  if (dirty.value) {
    e.preventDefault();
    e.returnValue = '';
  }
}

onBeforeRouteLeave(() => {
  if (dirty.value && !pendingUndo.value) {
    return window.confirm('当前邮件还有未保存的修改，确定要离开吗？');
  }
  return true;
});

onMounted(async () => {
  window.addEventListener('beforeunload', onBeforeUnload);
  await accountsStore.fetchAccounts();

  const qAccountId = typeof route.query.accountId === 'string' ? route.query.accountId : '';
  const qMode = typeof route.query.mode === 'string' ? route.query.mode : 'new';
  const qReplyToId = typeof route.query.replyToId === 'string' ? route.query.replyToId : '';
  const qDraftId = typeof route.query.draftId === 'string' ? route.query.draftId : '';
  const qTo = typeof route.query.to === 'string' ? route.query.to.trim() : '';
  const qToName = typeof route.query.toName === 'string' ? route.query.toName.trim() : '';

  if (qMode === 'reply' || qMode === 'replyAll' || qMode === 'forward') {
    mode.value = qMode;
  }

  // 默认账户：优先 query.accountId，其次第一个已启用账户
  const defaultAcc =
    accountsStore.items.find((a) => a.id === qAccountId) ??
    enabledAccounts.value[0] ??
    accountsStore.items[0];
  accountId.value = defaultAcc?.id ?? '';

  if (qDraftId) {
    // 恢复草稿箱中的草稿（含附件）
    try {
      const draft = await messagesApi.get(qDraftId);
      autoSaver.setDraftId(draft.id);
      accountId.value = draft.accountId || accountId.value;
      toList.value = draft.to ?? [];
      ccList.value = draft.cc ?? [];
      bccList.value = draft.bcc ?? [];
      if (ccList.value.length || bccList.value.length) showCcBcc.value = true;
      subject.value = draft.subject ?? '';
      const rawDraftHtml = draft.html ?? (draft.text ? `<p>${draft.text}</p>` : '');
      htmlBody.value = rawDraftHtml;
      draftInlineUrlToCid.value = extractDraftInlineImageMap(rawDraftHtml, draft.attachments ?? []);
      attachments.value = (draft.attachments ?? [])
        .filter((a) => Boolean(a.id) && !(a.inline && a.contentId))
        .map((a) => ({
          localId: `draft-${a.id}`,
          forwardMessageId: draft.id,
          forwardAttachmentId: a.id,
          filename: a.filename ?? '附件',
          size: a.size ?? 0,
          progress: 100,
          uploading: false,
        }));
      savedTimeText.value = '已恢复草稿';
    } catch {
      toastStore.show('加载草稿失败', 'danger');
    }
  } else if (qReplyToId && mode.value !== 'new') {
    // 回复 / 全部回复 / 转发
    try {
      const orig = await messagesApi.get(qReplyToId);
      inReplyToMessageId.value = orig.id;
      if (orig.accountId) accountId.value = orig.accountId;
      const ownEmails = accountsStore.items.map((a) => a.email);
      const recips = computeReplyRecipients(orig, mode.value, ownEmails);
      toList.value = recips.to;
      ccList.value = recips.cc;
      if (ccList.value.length > 0) showCcBcc.value = true;
      subject.value = formatSubjectPrefix(orig.subject ?? '', mode.value);
      const acc = accountsStore.items.find((a) => a.id === accountId.value);
      htmlBody.value = replaceAccountSignature('', acc?.signature) + buildQuotedHtml(orig);
      if (mode.value === 'forward') {
        attachments.value = (orig.attachments ?? [])
          .filter((a) => Boolean(a.id))
          .map((a) => ({
            localId: `fwd-${a.id}`,
            forwardMessageId: orig.id,
            forwardAttachmentId: a.id,
            filename: a.filename ?? '附件',
            size: a.size ?? 0,
            progress: 100,
            uploading: false,
          }));
      }
    } catch {
      toastStore.show('加载原邮件失败', 'danger');
    }
  } else {
    if (qTo) {
      toList.value = [{ address: qTo, name: qToName || undefined }];
    }
    if (defaultAcc?.signature) {
      htmlBody.value = replaceAccountSignature('', defaultAcc.signature);
    }
  }

  initialized.value = true;
});

onBeforeUnmount(() => {
  window.removeEventListener('beforeunload', onBeforeUnload);
  autoSaver.cancel();
  undoableSend.clear();
  for (const img of inlineImages.value) {
    if (img.isBlob) URL.revokeObjectURL(img.previewUrl);
  }
});
</script>

<template>
  <AppShell
    :title="messages.placeholders.composeTitle"
    hide-drawer-toggle
    :hide-mobile-nav="keyboardOpen"
  >
    <template #topbar-left>
      <RouterLink to="/inbox">
        <SIconButton label="返回收件箱">
          <SIcon name="back" :size="19" />
        </SIconButton>
      </RouterLink>
    </template>

    <template #topbar-badge>
      <span v-if="savedTimeText" class="saved-badge" data-testid="draft-saved-badge">
        <SIcon name="check" :size="13" />
        <span>{{ savedTimeText }}</span>
      </span>
    </template>

    <template #topbar-right>
      <SButton
        variant="secondary"
        size="sm"
        class="desktop-only"
        data-testid="save-draft-btn"
        @click="handleSaveDraftManual"
      >
        保存草稿
      </SButton>
      <SButton variant="ghost" size="sm" class="desktop-only discard-btn" @click="handleDiscard">
        丢弃
      </SButton>
      <SMenu class="mobile-only" :items="mobileMoreItems" @select="onMobileMore" />
      <SButton
        variant="primary"
        :loading="sending || pendingUndo"
        :disabled="sending || pendingUndo"
        data-testid="send-btn"
        @click="handleSendClick"
      >
        <SIcon name="send" :size="16" />
        <span>{{ pendingUndo ? '准备发送…' : '发送' }}</span>
      </SButton>
    </template>

    <div class="compose-shell">
      <div v-if="sendError" class="banner banner--danger" role="alert">
        <SIcon name="alert" :size="16" />
        <span>{{ sendError }}</span>
      </div>
      <div v-if="sendWarning" class="banner banner--warning" role="status">
        <SIcon name="alert" :size="16" />
        <span>{{ sendWarning }}</span>
      </div>

      <section class="compose-card">
        <!-- 发件人 -->
        <div class="compose-row">
          <label class="compose-label" for="compose-from">发件人</label>
          <div class="from-wrap">
            <span
              class="from-dot"
              :style="{ background: selectedAccount?.color || 'var(--acc-cobalt)' }"
            />
            <select id="compose-from" v-model="accountId" class="from-select">
              <option v-for="acc in accountsStore.items" :key="acc.id" :value="acc.id">
                {{ acc.label || acc.email }} &lt;{{ acc.email }}&gt;
              </option>
            </select>
          </div>
        </div>

        <!-- 收件人 -->
        <div class="compose-row">
          <label class="compose-label" for="compose-to">收件人</label>
          <div class="compose-row__main">
            <AddressChipInput
              id="compose-to"
              v-model="toList"
              :fetch-suggestions="searchContacts"
            />
            <p v-if="recipientError" class="inline-err" role="alert">{{ recipientError }}</p>
          </div>
          <button type="button" class="cc-toggle" @click="showCcBcc = !showCcBcc">抄送/密送</button>
        </div>

        <!-- 抄送 / 密送 -->
        <div v-if="showCcBcc" class="compose-row">
          <label class="compose-label" for="compose-cc">抄送</label>
          <AddressChipInput
            id="compose-cc"
            v-model="ccList"
            placeholder="添加抄送人…"
            :fetch-suggestions="searchContacts"
          />
        </div>
        <div v-if="showCcBcc" class="compose-row">
          <label class="compose-label" for="compose-bcc">密送</label>
          <AddressChipInput
            id="compose-bcc"
            v-model="bccList"
            placeholder="添加密送人…"
            :fetch-suggestions="searchContacts"
          />
        </div>

        <!-- 主题 -->
        <div class="compose-row">
          <label class="compose-label" for="compose-subject">主题</label>
          <input
            id="compose-subject"
            v-model="subject"
            type="text"
            class="subject-input"
            placeholder="请输入邮件主题"
          />
        </div>

        <!-- 富文本编辑器 -->
        <RichTextEditor
          ref="editorCompRef"
          v-model="htmlBody"
          :force-keyboard-offset="forceKeyboardOffset"
          @inline-images="handleInlineImages"
          @paste-files="handleFiles"
          @drop-files="handleFiles"
          @keyboard-change="(open) => (keyboardOpen = open)"
        />

        <!-- 底部附件区（无重复的发送/草稿/丢弃按钮） -->
        <div class="attachments-bar">
          <input
            ref="fileInputRef"
            type="file"
            multiple
            class="sr-only"
            aria-label="添加附件"
            @change="onFileInputChange"
          />
          <div v-for="att in attachments" :key="att.localId" class="att-pill">
            <span class="att-name">{{ att.filename }}</span>
            <span class="mono att-size">{{ formatFileSize(att.size) }}</span>
            <span v-if="att.uploading" class="mono att-progress">{{ att.progress }}%</span>
            <span v-else-if="att.error" class="att-err">{{ att.error }}</span>
            <button
              type="button"
              class="att-rm"
              :aria-label="`移除附件 ${att.filename}`"
              @click="removeAttachment(att.localId)"
            >
              ×
            </button>
          </div>
          <SButton variant="secondary" size="sm" @click="fileInputRef?.click()">
            + 添加附件
          </SButton>
        </div>
      </section>
    </div>

    <!-- 发送前确认弹窗（空主题 / 疑似忘记附件） -->
    <SDialog
      :open="confirmDialog.open"
      :title="confirmDialog.title"
      @close="confirmDialog.open = false"
    >
      <p class="confirm-msg">{{ confirmDialog.message }}</p>
      <template #footer>
        <SButton variant="ghost" @click="confirmDialog.open = false">
          {{ messages.common.cancel }}
        </SButton>
        <SButton variant="primary" @click="confirmDialog.onConfirm?.()">继续发送</SButton>
      </template>
    </SDialog>
  </AppShell>
</template>

<style scoped>
.saved-badge {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: var(--text-xs);
  color: var(--color-success-text);
  white-space: nowrap;
}

.discard-btn {
  color: var(--color-danger-text);
}

.mobile-only {
  display: none;
}

.compose-shell {
  width: 100%;
  max-width: 900px;
  margin: 18px auto 36px;
  padding: 0 20px;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.banner {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 14px;
  border-radius: var(--radius-md);
  font-size: var(--text-sm);
}

.banner--danger {
  background: var(--color-danger-soft);
  border: 1px solid var(--color-danger-border);
  color: var(--color-danger-text);
}

.banner--warning {
  background: var(--color-warning-soft);
  border: 1px solid var(--color-warning-border);
  color: var(--color-warning-text);
}

.compose-card {
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-sm);
  overflow: hidden;
  display: flex;
  flex-direction: column;
  flex: 1;
}

.compose-row {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 9px 16px;
  border-bottom: 1px solid var(--color-border-subtle);
  min-height: 46px;
}

.compose-row__main {
  flex: 1;
  min-width: 0;
}

.compose-label {
  width: 60px;
  flex-shrink: 0;
  padding-top: 7px;
  font-size: var(--text-sm);
  font-weight: var(--weight-medium);
  color: var(--color-text-tertiary);
}

.from-wrap {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 8px;
}

.from-dot {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  flex-shrink: 0;
}

.from-select {
  flex: 1;
  min-width: 0;
  height: 34px;
  border: none;
  background: transparent;
  font-size: var(--text-base);
  font-weight: var(--weight-medium);
  color: var(--color-text-primary);
}

.from-select:focus:not(:focus-visible) {
  outline: none;
}

.cc-toggle {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  padding: 6px 8px;
  border-radius: var(--radius-sm);
  white-space: nowrap;
}

.cc-toggle:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.subject-input {
  flex: 1;
  min-width: 0;
  height: 34px;
  border: none;
  background: transparent;
  font-size: var(--text-md);
  font-weight: var(--weight-semibold);
  color: var(--color-text-primary);
}

.subject-input:focus:not(:focus-visible) {
  outline: none;
}

.inline-err {
  margin: 4px 0 0;
  font-size: var(--text-xs);
  color: var(--color-danger-text);
}

.attachments-bar {
  padding: 12px 16px;
  border-top: 1px solid var(--color-border-subtle);
  background: var(--color-bg-surface-subtle);
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.att-pill {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 4px 6px 4px 10px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  font-size: var(--text-xs);
  max-width: 100%;
}

.att-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 180px;
}

.att-size,
.att-progress {
  color: var(--color-text-tertiary);
}

.att-err {
  color: var(--color-danger-text);
}

.att-rm {
  width: 22px;
  height: 22px;
  border-radius: var(--radius-sm);
  color: var(--color-text-tertiary);
}

.att-rm:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.confirm-msg {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

@media (max-width: 767px) {
  .desktop-only {
    display: none;
  }

  .mobile-only {
    display: inline-flex;
  }

  .compose-shell {
    margin: 0;
    padding: 0;
    max-width: none;
  }

  .compose-card {
    border: none;
    border-radius: 0;
    box-shadow: none;
  }

  .compose-row {
    padding: 8px 12px;
  }

  .compose-label {
    width: 50px;
  }

  .cc-toggle,
  .att-rm {
    min-height: var(--touch-target);
  }
}
</style>
