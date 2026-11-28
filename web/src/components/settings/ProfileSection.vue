<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { ApiError, isCurrentPasswordInvalid, profileApi, type Profile } from '@/api/client';
import { SButton, SDialog, SIcon, SInput, SPasswordInput } from '@/components/ui';
import { useAccountsStore } from '@/stores/accounts';
import { usePreferencesStore } from '@/stores/preferences';
import { useToastStore } from '@/stores/toast';
import { messages } from '@/i18n/zh-CN';

const USERNAME_RE = /^[A-Za-z0-9._-]{3,32}$/;
const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

const accountsStore = useAccountsStore();
const preferencesStore = usePreferencesStore();
const toastStore = useToastStore();

const isEn = computed(() => preferencesStore.language === 'en');

const profile = ref<Profile | null>(null);
const username = ref('');
const email = ref('');
const notifyAccountId = ref('');
const formError = ref('');

const confirmOpen = ref(false);
const currentPassword = ref('');
const confirmError = ref('');
const confirmPasswordError = ref('');
const saving = ref(false);

function syncFromProfile(p: Profile): void {
  profile.value = p;
  username.value = p.username || '';
  email.value = p.email || '';
  notifyAccountId.value = p.notifyAccountId || '';
}

async function loadProfile(): Promise<void> {
  try {
    const data = await profileApi.get();
    syncFromProfile(data);
  } catch (err) {
    toastStore.show(err instanceof ApiError ? err.message : '加载账户资料失败', 'danger');
  }
}

function openSaveConfirm(): void {
  formError.value = '';
  if (!USERNAME_RE.test(username.value.trim())) {
    formError.value = isEn.value
      ? 'Username must be 3–32 characters (letters, digits, . _ -)'
      : '用户名需为 3–32 位字母、数字或 . _ -';
    return;
  }
  const trimmedEmail = email.value.trim();
  if (trimmedEmail && !EMAIL_RE.test(trimmedEmail)) {
    formError.value = isEn.value ? 'Invalid recovery email address' : '请输入有效的找回邮箱地址';
    return;
  }
  currentPassword.value = '';
  confirmError.value = '';
  confirmPasswordError.value = '';
  confirmOpen.value = true;
}

async function handleConfirmSave(): Promise<void> {
  confirmError.value = '';
  confirmPasswordError.value = '';
  if (!currentPassword.value) {
    confirmError.value = isEn.value ? 'Current password is required' : '请输入当前密码以确认修改';
    return;
  }
  saving.value = true;
  try {
    const updated = await profileApi.update({
      username: username.value.trim(),
      email: email.value.trim(),
      notifyAccountId: notifyAccountId.value,
      currentPassword: currentPassword.value,
    });
    syncFromProfile(updated);
    confirmOpen.value = false;
    currentPassword.value = '';
    toastStore.show(isEn.value ? 'Profile updated' : '账户资料已保存', 'success');
  } catch (err) {
    if (isCurrentPasswordInvalid(err)) {
      confirmPasswordError.value = isEn.value
        ? 'Current password is incorrect'
        : messages.settings.currentPasswordInvalid;
    } else {
      confirmError.value = err instanceof ApiError ? err.message : '保存资料失败';
    }
  } finally {
    saving.value = false;
  }
}

onMounted(async () => {
  await Promise.all([
    accountsStore.items.length === 0
      ? accountsStore.fetchAccounts().catch(() => undefined)
      : Promise.resolve(),
    loadProfile(),
  ]);
});
</script>

<template>
  <section class="profile-card" data-testid="settings-profile-section" aria-label="账户资料">
    <div class="profile-header">
      <h3 class="sub-heading">{{ isEn ? 'Account Profile' : '账户资料' }}</h3>
      <p class="profile-subtitle">
        {{
          isEn
            ? 'Manage administrator username, recovery email, and system notification sender'
            : '管理管理员用户名、密码找回邮箱及系统通知发信账户'
        }}
      </p>
    </div>

    <div
      v-if="profile && !profile.resetAvailable"
      class="warn-banner"
      role="note"
      data-testid="profile-reset-unavailable"
    >
      <SIcon name="alert" :size="16" />
      <span>
        {{
          isEn
            ? 'Email password reset is currently unavailable: please set a recovery email and configure at least one outgoing mail account.'
            : '邮件找回密码当前不可用：请设置找回邮箱并配置至少一个可发信的邮箱账户'
        }}
      </span>
    </div>

    <div v-if="formError" class="err-banner" role="alert">
      <SIcon name="alert" :size="15" />
      <span>{{ formError }}</span>
    </div>

    <div class="profile-grid">
      <SInput
        id="profile-username"
        v-model="username"
        :label="isEn ? 'Username' : '用户名'"
        placeholder="3–32 位字母、数字、. _ -"
        data-testid="profile-username-input"
      />
      <SInput
        id="profile-email"
        v-model="email"
        :label="isEn ? 'Recovery Email' : '找回邮箱'"
        type="email"
        placeholder="you@example.com"
        data-testid="profile-email-input"
      />
      <label class="field-block">
        <span class="field-label">
          {{ isEn ? 'System Notification Account' : '系统通知发信账户' }}
        </span>
        <select
          v-model="notifyAccountId"
          class="profile-select"
          aria-label="系统通知发信账户"
          data-testid="profile-notify-account-select"
        >
          <option value="">{{ isEn ? 'Auto (default)' : '自动选择' }}</option>
          <option v-for="acc in accountsStore.items" :key="acc.id" :value="acc.id">
            {{ acc.label ? `${acc.label} (${acc.email})` : acc.email }}
          </option>
        </select>
      </label>
    </div>

    <div class="profile-actions">
      <SButton variant="primary" size="sm" data-testid="profile-save-btn" @click="openSaveConfirm">
        {{ isEn ? 'Save Profile' : '保存资料' }}
      </SButton>
    </div>

    <!-- 保存前验证当前密码 -->
    <SDialog
      :open="confirmOpen"
      :title="isEn ? 'Verify Current Password' : '验证当前密码'"
      @close="confirmOpen = false"
    >
      <div data-testid="profile-password-dialog">
        <p class="dialog-desc">
          {{
            isEn
              ? 'Please enter your current password to confirm profile changes.'
              : '修改账户资料需要验证当前主密码。'
          }}
        </p>
        <div v-if="confirmError" class="err-banner" role="alert">
          <SIcon name="alert" :size="15" />
          <span>{{ confirmError }}</span>
        </div>
        <form class="dialog-form" @submit.prevent="handleConfirmSave">
          <SPasswordInput
            id="profile-current-password"
            v-model="currentPassword"
            :label="isEn ? 'Current Password' : '当前密码'"
            placeholder="请输入当前主密码"
            autocomplete="current-password"
            :error="confirmPasswordError"
            @update:model-value="confirmPasswordError = ''"
            required
          />
          <div class="dialog-actions">
            <SButton variant="secondary" size="sm" type="button" @click="confirmOpen = false">
              {{ isEn ? 'Cancel' : '取消' }}
            </SButton>
            <SButton
              variant="primary"
              size="sm"
              type="submit"
              :loading="saving"
              data-testid="profile-confirm-save-btn"
            >
              {{ isEn ? 'Confirm Save' : '确认保存' }}
            </SButton>
          </div>
        </form>
      </div>
    </SDialog>
  </section>
</template>

<style scoped>
.profile-card {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.sub-heading {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--weight-semibold);
}

.profile-subtitle {
  margin: 4px 0 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.warn-banner {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--color-warning-soft);
  border: 1px solid var(--color-warning-border);
  color: var(--color-warning-text);
  font-size: var(--text-xs);
  line-height: 1.5;
}

.err-banner {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 9px 12px;
  border-radius: var(--radius-md);
  background: var(--color-danger-soft);
  border: 1px solid var(--color-danger-border);
  color: var(--color-danger-text);
  font-size: var(--text-xs);
}

.profile-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
  align-items: end;
}

.field-block {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.field-label {
  font-size: var(--text-xs);
  font-weight: var(--weight-medium);
  color: var(--color-text-secondary);
}

.profile-select {
  height: 38px;
  padding: 0 10px;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-input);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}

.profile-actions {
  display: flex;
  justify-content: flex-end;
}

.dialog-desc {
  margin: 0 0 12px;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.dialog-form {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dialog-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

@media (max-width: 767px) {
  .profile-grid {
    grid-template-columns: 1fr;
  }
}
</style>
