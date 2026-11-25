<script setup lang="ts">
import { ref } from 'vue';
import { useRouter } from 'vue-router';
import { ApiError } from '@/api/client';
import AppShell from '@/components/layout/AppShell.vue';
import { SButton, SIcon, SPasswordInput, SSegmented, SSwitch } from '@/components/ui';
import { messages } from '@/i18n/zh-CN';
import { useAccountsStore } from '@/stores/accounts';
import { useAuthStore } from '@/stores/auth';
import { usePreferencesStore } from '@/stores/preferences';
import { useThemeStore, type ThemeMode } from '@/stores/theme';
import { useToastStore } from '@/stores/toast';

const router = useRouter();
const themeStore = useThemeStore();
const preferencesStore = usePreferencesStore();
const authStore = useAuthStore();
const accountsStore = useAccountsStore();
const toastStore = useToastStore();

const themeOptions: { label: string; value: ThemeMode }[] = [
  { label: messages.settings.themeSystem, value: 'system' },
  { label: messages.settings.themeLight, value: 'light' },
  { label: messages.settings.themeDark, value: 'dark' },
];

function onThemeChange(next: ThemeMode): void {
  themeStore.setMode(next);
  const label = themeOptions.find((o) => o.value === next)?.label ?? next;
  toastStore.show(messages.settings.themeSaved(label), 'success');
}

const oldPassword = ref('');
const newPassword = ref('');
const confirmPassword = ref('');
const pwdError = ref('');
const pwdSuccess = ref('');
const updatingPwd = ref(false);
const loggingOut = ref(false);

async function handleChangePassword(): Promise<void> {
  pwdError.value = '';
  pwdSuccess.value = '';

  if (!oldPassword.value) {
    pwdError.value = messages.settings.oldPasswordRequired;
    return;
  }
  if (newPassword.value.length < 8) {
    pwdError.value = messages.setup.passwordTooShort;
    return;
  }
  if (newPassword.value !== confirmPassword.value) {
    pwdError.value = messages.setup.passwordMismatch;
    return;
  }

  updatingPwd.value = true;
  try {
    await authStore.changePassword(oldPassword.value, newPassword.value);
    oldPassword.value = '';
    newPassword.value = '';
    confirmPassword.value = '';
    pwdSuccess.value = messages.settings.passwordUpdated;
    toastStore.show(messages.settings.passwordUpdated, 'success');
  } catch (err) {
    pwdError.value = err instanceof ApiError ? err.message : messages.common.unknownError;
  } finally {
    updatingPwd.value = false;
  }
}

async function handleLogout(): Promise<void> {
  loggingOut.value = true;
  try {
    await authStore.logout();
    accountsStore.reset();
    toastStore.show(messages.settings.loggedOutToast, 'info');
    await router.replace('/login');
  } finally {
    loggingOut.value = false;
  }
}
</script>

<template>
  <AppShell :title="messages.settings.title">
    <div class="settings-wrap">
      <p class="settings-intro">{{ messages.settings.intro }}</p>

      <!-- 外观主题 -->
      <section class="card" aria-label="外观设置">
        <div class="card-header">
          <h2 class="card-title">{{ messages.settings.appearanceTitle }}</h2>
        </div>
        <div class="setting-row setting-row--divider">
          <div class="setting-info">
            <div class="setting-name">{{ messages.settings.themeName }}</div>
            <div class="setting-desc">{{ messages.settings.themeDesc }}</div>
          </div>
          <SSegmented
            :model-value="themeStore.mode"
            :options="themeOptions"
            :aria-label="messages.settings.themeName"
            @update:model-value="onThemeChange"
          />
        </div>
        <div class="setting-row">
          <div class="setting-info">
            <div class="setting-name">{{ messages.settings.markReadName }}</div>
            <div class="setting-desc">{{ messages.settings.markReadDesc }}</div>
          </div>
          <SSwitch
            :model-value="preferencesStore.markReadOnOpen"
            :label="messages.settings.markReadName"
            @update:model-value="preferencesStore.setMarkReadOnOpen"
          />
        </div>
      </section>

      <!-- 安全与认证 -->
      <section class="card" aria-label="安全与认证设置">
        <div class="card-header">
          <h2 class="card-title">{{ messages.settings.securityTitle }}</h2>
        </div>

        <div class="card-body card-body--divider">
          <h3 class="sub-heading">{{ messages.settings.changePasswordTitle }}</h3>

          <div v-if="pwdError" class="alert alert--danger" role="alert">
            <SIcon name="alert" :size="16" />
            <span>{{ pwdError }}</span>
          </div>
          <div v-else-if="pwdSuccess" class="alert alert--success" role="status">
            <SIcon name="check" :size="16" />
            <span>{{ pwdSuccess }}</span>
          </div>

          <form class="pwd-form" @submit.prevent="handleChangePassword">
            <div class="pwd-grid">
              <SPasswordInput
                id="settings-old-password"
                v-model="oldPassword"
                :label="messages.settings.oldPasswordLabel"
                :placeholder="messages.settings.oldPasswordPlaceholder"
                autocomplete="current-password"
                required
              />
              <SPasswordInput
                id="settings-new-password"
                v-model="newPassword"
                :label="messages.settings.newPasswordLabel"
                :placeholder="messages.settings.newPasswordPlaceholder"
                autocomplete="new-password"
                required
              />
              <SPasswordInput
                id="settings-confirm-password"
                v-model="confirmPassword"
                :label="messages.settings.confirmPasswordLabel"
                :placeholder="messages.settings.confirmPasswordPlaceholder"
                autocomplete="new-password"
                required
              />
            </div>

            <div class="pwd-actions">
              <SButton type="submit" variant="primary" size="sm" :loading="updatingPwd">
                {{
                  updatingPwd
                    ? messages.settings.updatingPasswordBtn
                    : messages.settings.updatePasswordBtn
                }}
              </SButton>
            </div>
          </form>
        </div>

        <div class="setting-row">
          <div class="setting-info">
            <div class="setting-name">{{ messages.settings.logoutTitle }}</div>
            <div class="setting-desc">{{ messages.settings.logoutDesc }}</div>
          </div>
          <SButton variant="danger-soft" size="sm" :loading="loggingOut" @click="handleLogout">
            {{ messages.settings.logoutBtn }}
          </SButton>
        </div>
      </section>
    </div>
  </AppShell>
</template>

<style scoped>
.settings-wrap {
  width: 100%;
  max-width: 880px;
  margin: 0 auto;
  padding: 24px 20px 48px;
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.settings-intro {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.card {
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-xs);
}

.card-header {
  padding: 16px 20px;
  border-bottom: 1px solid var(--color-border-subtle);
}

.card-title {
  margin: 0;
  font-size: var(--text-md);
  font-weight: var(--weight-semibold);
}

.card-body {
  padding: 20px;
}

.card-body--divider {
  border-bottom: 1px solid var(--color-border-subtle);
}

.sub-heading {
  margin: 0 0 14px;
  font-size: var(--text-base);
  font-weight: var(--weight-semibold);
}

.setting-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 16px 20px;
}

.setting-row--divider {
  border-bottom: 1px solid var(--color-border-subtle);
}

.setting-info {
  min-width: 0;
  flex: 1;
}

.setting-name {
  font-size: var(--text-base);
  font-weight: var(--weight-medium);
  color: var(--color-text-primary);
}

.setting-desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  margin-top: 3px;
}

.pwd-form {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.pwd-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}

.pwd-actions {
  display: flex;
  justify-content: flex-end;
}

.alert {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  margin-bottom: 14px;
  border-radius: var(--radius-md);
  font-size: var(--text-sm);
}

.alert--danger {
  background: var(--color-danger-soft);
  border: 1px solid var(--color-danger-border);
  color: var(--color-danger-text);
}

.alert--success {
  background: var(--color-success-soft);
  border: 1px solid var(--color-success-border);
  color: var(--color-success-text);
}

@media (max-width: 767px) {
  .settings-wrap {
    padding: 16px 12px 24px;
  }

  .setting-row {
    flex-direction: column;
    align-items: flex-start;
    padding: 14px 16px;
  }

  .card-body {
    padding: 16px;
  }

  .pwd-grid {
    grid-template-columns: 1fr;
  }
}
</style>
