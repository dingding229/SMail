<script setup lang="ts">
import { reactive, ref, watch } from 'vue';
import { ApiError, type Account, type AccountPatch, type Security } from '@/api/client';
import { SButton, SDialog, SIcon, SInput, SPasswordInput, SSelect, SSwitch } from '@/components/ui';
import { messages } from '@/i18n/zh-CN';
import { ACCOUNT_COLOR_PALETTE, useAccountsStore } from '@/stores/accounts';
import { useToastStore } from '@/stores/toast';

const props = defineProps<{
  account: Account | null;
}>();

const emit = defineEmits<{
  close: [];
  saved: [];
}>();

const accountsStore = useAccountsStore();
const toastStore = useToastStore();

const securityOptions = [
  { label: 'SSL / TLS', value: 'tls' },
  { label: 'STARTTLS', value: 'starttls' },
  { label: '无加密', value: 'none' },
];

const form = reactive({
  label: '',
  displayName: '',
  color: ACCOUNT_COLOR_PALETTE[0] as string,
  signature: '',
  enabled: true,
  username: '',
  password: '',
  imapHost: '',
  imapPort: '993',
  imapSecurity: 'tls' as Security,
  imapSkipTls: false,
  smtpHost: '',
  smtpPort: '465',
  smtpSecurity: 'tls' as Security,
  smtpSkipTls: false,
});

const saving = ref(false);
const errorMsg = ref('');

watch(
  () => props.account,
  (acc) => {
    if (!acc) return;
    form.label = acc.label ?? acc.email;
    form.displayName = acc.displayName ?? '';
    form.color = acc.color ?? ACCOUNT_COLOR_PALETTE[0];
    form.signature = acc.signature ?? '';
    form.enabled = acc.enabled ?? true;
    form.username = acc.username ?? acc.email;
    form.password = '';
    form.imapHost = acc.imap?.host ?? '';
    form.imapPort = String(acc.imap?.port ?? 993);
    form.imapSecurity = acc.imap?.security ?? 'tls';
    form.imapSkipTls = Boolean(acc.imap?.skipTlsVerify);
    form.smtpHost = acc.smtp?.host ?? '';
    form.smtpPort = String(acc.smtp?.port ?? 465);
    form.smtpSecurity = acc.smtp?.security ?? 'tls';
    form.smtpSkipTls = Boolean(acc.smtp?.skipTlsVerify);
    errorMsg.value = '';
  },
  { immediate: true },
);

async function handleSave(): Promise<void> {
  if (!props.account) return;
  saving.value = true;
  errorMsg.value = '';
  const patch: AccountPatch = {
    label: form.label.trim() || props.account.email,
    displayName: form.displayName.trim(),
    color: /^#[0-9a-fA-F]{6}$/.test(form.color.trim())
      ? form.color.trim()
      : ACCOUNT_COLOR_PALETTE[0],
    signature: form.signature,
    enabled: form.enabled,
    username: form.username.trim() || props.account.email,
    imap: {
      host: form.imapHost.trim(),
      port: Number(form.imapPort) || 993,
      security: form.imapSecurity,
      skipTlsVerify: form.imapSkipTls,
    },
    smtp: {
      host: form.smtpHost.trim(),
      port: Number(form.smtpPort) || 465,
      security: form.smtpSecurity,
      skipTlsVerify: form.smtpSkipTls,
    },
  };
  if (form.password.length > 0) {
    patch.password = form.password;
  }

  try {
    await accountsStore.updateAccount(props.account.id, patch);
    toastStore.show(messages.accounts.updatedSuccess, 'success');
    emit('saved');
    emit('close');
  } catch (err) {
    errorMsg.value = err instanceof ApiError ? err.message : messages.common.unknownError;
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <SDialog :open="Boolean(account)" :title="messages.accounts.editTitle" @close="emit('close')">
    <form class="edit-form" @submit.prevent="handleSave">
      <div class="two-col">
        <SInput
          id="edit-label"
          v-model="form.label"
          :label="messages.accounts.labelField"
          required
        />
        <SInput
          id="edit-display-name"
          v-model="form.displayName"
          :label="messages.accounts.displayNameField"
        />
      </div>

      <div class="color-field">
        <span class="field-title">{{ messages.accounts.colorField }}</span>
        <div class="color-row">
          <button
            v-for="c in ACCOUNT_COLOR_PALETTE"
            :key="c"
            type="button"
            :aria-label="c"
            :class="['color-swatch', { 'is-active': form.color.toUpperCase() === c }]"
            :style="{ background: c }"
            @click="form.color = c"
          />
          <input
            v-model="form.color"
            class="custom-color-input mono"
            maxlength="7"
            aria-label="自定义颜色"
          />
        </div>
      </div>

      <div class="switch-row">
        <span class="field-title">{{ messages.accounts.enabledField }}</span>
        <SSwitch v-model="form.enabled" :label="messages.accounts.enabledField" />
      </div>

      <SPasswordInput
        id="edit-password"
        v-model="form.password"
        :label="messages.accounts.passwordField"
        :hint="messages.accounts.passwordEditHint"
        placeholder="留空不修改"
        autocomplete="new-password"
      />

      <div class="sig-field">
        <label for="edit-signature" class="field-title">{{
          messages.accounts.signatureField
        }}</label>
        <textarea id="edit-signature" v-model="form.signature" class="sig-textarea" rows="3" />
      </div>

      <div class="server-card">
        <div class="server-card__title">{{ messages.accounts.imapSection }}</div>
        <div class="server-grid">
          <SInput id="edit-imap-host" v-model="form.imapHost" mono required />
          <SInput id="edit-imap-port" v-model="form.imapPort" type="number" mono required />
          <SSelect id="edit-imap-security" v-model="form.imapSecurity" :options="securityOptions" />
        </div>
        <label class="checkbox-row">
          <input v-model="form.imapSkipTls" type="checkbox" />
          <span>{{ messages.accounts.skipTlsLabel }}</span>
        </label>
      </div>

      <div class="server-card">
        <div class="server-card__title">{{ messages.accounts.smtpSection }}</div>
        <div class="server-grid">
          <SInput id="edit-smtp-host" v-model="form.smtpHost" mono required />
          <SInput id="edit-smtp-port" v-model="form.smtpPort" type="number" mono required />
          <SSelect id="edit-smtp-security" v-model="form.smtpSecurity" :options="securityOptions" />
        </div>
        <label class="checkbox-row">
          <input v-model="form.smtpSkipTls" type="checkbox" />
          <span>{{ messages.accounts.skipTlsLabel }}</span>
        </label>
      </div>

      <div v-if="errorMsg" class="err-box" role="alert">
        <SIcon name="alert" :size="16" />
        <span>{{ errorMsg }}</span>
      </div>

      <div class="edit-actions">
        <SButton type="button" variant="ghost" @click="emit('close')">
          {{ messages.common.cancel }}
        </SButton>
        <SButton type="submit" variant="primary" :loading="saving">
          {{ saving ? messages.accounts.savingBtn : messages.accounts.saveBtn }}
        </SButton>
      </div>
    </form>
  </SDialog>
</template>

<style scoped>
.edit-form {
  display: flex;
  flex-direction: column;
  gap: 12px;
  max-height: 75vh;
  overflow-y: auto;
}

.two-col {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.color-field,
.sig-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.field-title {
  font-size: var(--text-sm);
  font-weight: var(--weight-medium);
}

.color-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.color-swatch {
  width: 26px;
  height: 26px;
  border-radius: 50%;
  border: 2px solid transparent;
}

.color-swatch.is-active {
  box-shadow:
    0 0 0 2px var(--color-bg-surface),
    0 0 0 4px var(--color-brand);
}

.custom-color-input {
  width: 92px;
  height: 30px;
  padding: 0 8px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-input);
  font-size: var(--text-xs);
}

.switch-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.sig-textarea {
  width: 100%;
  padding: 8px 10px;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-input);
  color: var(--color-text-primary);
  resize: vertical;
}

.server-card {
  padding: 10px;
  border-radius: var(--radius-sm);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-subtle);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.server-card__title {
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
  color: var(--color-text-secondary);
}

.server-grid {
  display: grid;
  grid-template-columns: 2fr 1fr 1fr;
  gap: 8px;
}

.checkbox-row {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  cursor: pointer;
}

.err-box {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--color-danger-soft);
  border: 1px solid var(--color-danger-border);
  color: var(--color-danger-text);
  font-size: var(--text-xs);
}

.edit-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding-top: 8px;
  border-top: 1px solid var(--color-border-subtle);
}

@media (max-width: 767px) {
  .two-col,
  .server-grid {
    grid-template-columns: 1fr;
  }
}
</style>
