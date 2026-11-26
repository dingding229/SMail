<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { ApiError, pushApi, type OAuthClientInput } from '@/api/client';
import AppShell from '@/components/layout/AppShell.vue';
import OAuthClientCard from '@/components/settings/OAuthClientCard.vue';
import { SBadge, SButton, SIcon, SPasswordInput, SSegmented, SSwitch } from '@/components/ui';
import { messages } from '@/i18n/zh-CN';
import { useAccountsStore } from '@/stores/accounts';
import { useAuthStore } from '@/stores/auth';
import { useOAuthStore } from '@/stores/oauth';
import { usePreferencesStore } from '@/stores/preferences';
import { usePwaStore } from '@/stores/pwa';
import { useThemeStore, type ThemeMode } from '@/stores/theme';
import { useToastStore } from '@/stores/toast';
import {
  detectPushSupport,
  getPushStateExplanation,
  togglePushNotifications,
  type PushSupportState,
} from '@/utils/push';

const route = useRoute();
const router = useRouter();
const themeStore = useThemeStore();
const preferencesStore = usePreferencesStore();
const pwaStore = usePwaStore();
const authStore = useAuthStore();
const accountsStore = useAccountsStore();
const oauthStore = useOAuthStore();
const toastStore = useToastStore();

const savingOAuthProvider = ref<'gmail' | 'outlook' | null>(null);
const deletingOAuthProvider = ref<'gmail' | 'outlook' | null>(null);

async function handleSaveOAuthClient(
  provider: 'gmail' | 'outlook',
  input: OAuthClientInput,
): Promise<void> {
  savingOAuthProvider.value = provider;
  try {
    await oauthStore.saveClient(provider, input);
    toastStore.show(
      `已保存 ${provider === 'outlook' ? 'Microsoft / Outlook' : 'Google / Gmail'} OAuth 配置`,
      'success',
    );
  } catch (err) {
    toastStore.show(err instanceof ApiError ? err.message : messages.common.unknownError, 'danger');
  } finally {
    savingOAuthProvider.value = null;
  }
}

async function handleDeleteOAuthClient(provider: 'gmail' | 'outlook'): Promise<void> {
  deletingOAuthProvider.value = provider;
  try {
    await oauthStore.deleteClient(provider);
    toastStore.show(
      `已删除 ${provider === 'outlook' ? 'Microsoft / Outlook' : 'Google / Gmail'} OAuth 配置`,
      'info',
    );
  } catch (err) {
    toastStore.show(err instanceof ApiError ? err.message : messages.common.unknownError, 'danger');
  } finally {
    deletingOAuthProvider.value = null;
  }
}

const themeOptions: { label: string; value: ThemeMode }[] = [
  { label: messages.settings.themeSystem, value: 'system' },
  { label: messages.settings.themeLight, value: 'light' },
  { label: messages.settings.themeDark, value: 'dark' },
];

const pageSizeOptions = [20, 50, 100];
const syncIntervalOptions = [1, 5, 15, 30, 60];

const pushBusy = ref(false);
const pushHint = ref('');
const pushSupport = ref<PushSupportState>('supported');

function refreshPushSupport(): void {
  if (typeof window === 'undefined') return;
  const hasSw = 'serviceWorker' in navigator;
  const hasPush = 'PushManager' in window;
  const hasNotif = 'Notification' in window;
  pushSupport.value = detectPushSupport({
    isSecureContext: window.isSecureContext,
    hasServiceWorker: hasSw,
    hasPushManager: hasPush,
    hasNotification: hasNotif,
    permission: hasNotif ? Notification.permission : 'denied',
  });
  pushHint.value = getPushStateExplanation(pushSupport.value);
}

const pushWarning = computed(() => pushSupport.value !== 'supported');

async function onToggleNotifications(next: boolean): Promise<void> {
  if (pushBusy.value) return;
  pushBusy.value = true;
  try {
    const hasSw = typeof navigator !== 'undefined' && 'serviceWorker' in navigator;
    const hasPush = typeof window !== 'undefined' && 'PushManager' in window;
    const hasNotif = typeof window !== 'undefined' && 'Notification' in window;

    const result = await togglePushNotifications(next, {
      isSecureContext: typeof window !== 'undefined' ? window.isSecureContext : false,
      hasServiceWorker: hasSw,
      hasPushManager: hasPush,
      hasNotification: hasNotif,
      permission: hasNotif ? Notification.permission : 'denied',
      requestPermission: () => Notification.requestPermission(),
      getSubscription: async () => {
        const reg = await navigator.serviceWorker.ready;
        return reg.pushManager.getSubscription();
      },
      subscribePush: async (applicationServerKey) => {
        const reg = await navigator.serviceWorker.ready;
        return reg.pushManager.subscribe({
          userVisibleOnly: true,
          applicationServerKey: applicationServerKey.buffer as ArrayBuffer,
        });
      },
      getVapidKey: async () => {
        const res = await pushApi.getVapidKey();
        return res.publicKey;
      },
      registerServer: (input) => pushApi.subscribe(input),
      unregisterServer: (endpoint) => pushApi.unsubscribe(endpoint),
      updateSetting: (enabled) => preferencesStore.setNotifications(enabled),
      deviceName: typeof navigator !== 'undefined' ? navigator.userAgent.slice(0, 80) : 'Web',
    });

    if (result.state !== 'error') {
      pushSupport.value = result.state;
    }
    pushHint.value = result.message;
    toastStore.show(result.message, result.state === 'supported' ? 'success' : 'warning', 4500);
  } finally {
    pushBusy.value = false;
  }
}

async function handleInstall(): Promise<void> {
  const outcome = await pwaStore.promptInstall();
  if (outcome === 'accepted') {
    toastStore.show('正在将 SMail 安装到设备', 'success');
  }
}

function onThemeChange(next: ThemeMode): void {
  themeStore.setMode(next);
  void preferencesStore.syncPatch({ theme: next });
  const label = themeOptions.find((o) => o.value === next)?.label ?? next;
  toastStore.show(messages.settings.themeSaved(label), 'success');
}

function onPageSizeChange(e: Event): void {
  const val = Number.parseInt((e.target as HTMLSelectElement).value, 10);
  if (Number.isFinite(val)) {
    preferencesStore.setPageSize(val);
    toastStore.show(`每页显示已更新为 ${val} 封`, 'success');
  }
}

function onSyncIntervalChange(e: Event): void {
  const val = Number.parseInt((e.target as HTMLSelectElement).value, 10);
  if (Number.isFinite(val)) {
    preferencesStore.setSyncIntervalMinutes(val);
    toastStore.show(`非收件箱轮询间隔已更新为 ${val} 分钟`, 'success');
  }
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

onMounted(async () => {
  refreshPushSupport();
  void preferencesStore.loadFromServer();
  await oauthStore.fetchClients();
  const providerQuery = typeof route.query.provider === 'string' ? route.query.provider : '';
  const targetId =
    providerQuery === 'gmail' || providerQuery === 'outlook'
      ? `oauth-${providerQuery}`
      : route.hash === '#oauth'
        ? 'oauth'
        : '';
  if (targetId) {
    await nextTick();
    document.getElementById(targetId)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  }
});
</script>

<template>
  <AppShell :title="messages.settings.title">
    <div class="settings-wrap">
      <p class="settings-intro">{{ messages.settings.intro }}</p>

      <!-- 外观与阅读 -->
      <section class="card" aria-label="外观与阅读设置">
        <div class="card-header">
          <h2 class="card-title">外观与阅读</h2>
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
        <div class="setting-row setting-row--divider">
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
        <div class="setting-row setting-row--divider">
          <div class="setting-info">
            <div class="setting-name">默认拦截外部图片</div>
            <div class="setting-desc">打开 HTML 邮件时不自动加载远程图片，防追踪像素泄露 IP</div>
          </div>
          <SSwitch
            :model-value="preferencesStore.blockRemoteImages"
            label="默认拦截外部图片"
            @update:model-value="preferencesStore.setBlockRemoteImages"
          />
        </div>
        <div class="setting-row setting-row--divider">
          <div class="setting-info">
            <div class="setting-name">每页条数</div>
            <div class="setting-desc">邮件列表每次拉取的条数上限</div>
          </div>
          <select
            class="setting-select"
            aria-label="每页条数"
            :value="preferencesStore.pageSize"
            @change="onPageSizeChange"
          >
            <option v-for="n in pageSizeOptions" :key="n" :value="n">{{ n }} 封 / 页</option>
          </select>
        </div>
        <div class="setting-row">
          <div class="setting-info">
            <div class="setting-name">非收件箱轮询间隔</div>
            <div class="setting-desc">已发送、草稿箱、自定义文件夹的后台同步周期</div>
          </div>
          <select
            class="setting-select"
            aria-label="非收件箱轮询间隔"
            :value="preferencesStore.syncIntervalMinutes"
            @change="onSyncIntervalChange"
          >
            <option v-for="m in syncIntervalOptions" :key="m" :value="m">每 {{ m }} 分钟</option>
          </select>
        </div>
      </section>

      <!-- 通知与应用安装（PWA） -->
      <section class="card" aria-label="通知与安装设置">
        <div class="card-header">
          <h2 class="card-title">通知与桌面安装</h2>
        </div>

        <div class="setting-row setting-row--divider">
          <div class="setting-info">
            <div class="setting-name">新邮件通知</div>
            <div class="setting-desc">
              {{ pushHint }}
            </div>
            <p v-if="pushWarning" class="push-note" role="note">
              提示：PWA 与 Web Push 需部署在受信任的 HTTPS 域名下（参见 DEPLOY.md）。
            </p>
          </div>
          <SSwitch
            :model-value="preferencesStore.notifications && !pushWarning"
            :disabled="pushBusy"
            label="新邮件通知"
            data-testid="push-toggle"
            @update:model-value="onToggleNotifications"
          />
        </div>

        <div class="setting-row" data-testid="pwa-install-row">
          <div class="setting-info">
            <div class="setting-name">安装到桌面 / 主屏幕</div>
            <div v-if="pwaStore.isStandalone" class="setting-desc">
              当前已作为独立 PWA 应用运行。
            </div>
            <div v-else-if="pwaStore.isIosSafari" class="setting-desc">
              iOS Safari：点击浏览器底部「分享」按钮，选择「添加到主屏幕」即可像原生 App 一样使用。
            </div>
            <div v-else class="setting-desc">
              将 SMail 安装为独立应用，支持离线界面与桌面快捷写信（iOS Safari 请点击「分享 →
              添加到主屏幕」）。
            </div>
          </div>
          <SBadge v-if="pwaStore.isStandalone" variant="success">已安装</SBadge>
          <SButton
            v-else-if="pwaStore.canInstall"
            variant="primary"
            size="sm"
            data-testid="pwa-install-btn"
            @click="handleInstall"
          >
            安装到桌面 / 主屏幕
          </SButton>
          <SBadge v-else variant="neutral">支持 PWA</SBadge>
        </div>
      </section>

      <!-- OAuth 应用配置 -->
      <section
        id="oauth"
        class="card"
        data-testid="oauth-clients-section"
        aria-label="OAuth 应用配置"
      >
        <div class="card-header">
          <h2 class="card-title">OAuth 应用</h2>
        </div>
        <div class="oauth-cards-stack">
          <OAuthClientCard
            v-for="client in oauthStore.clients"
            :key="client.provider"
            :client="client"
            :saving="savingOAuthProvider === client.provider"
            :deleting="deletingOAuthProvider === client.provider"
            @save="handleSaveOAuthClient"
            @delete="handleDeleteOAuthClient"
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

.oauth-cards-stack > * + * {
  border-top: 1px solid var(--color-border-subtle);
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
  line-height: var(--leading-normal);
}

.push-note {
  margin: 6px 0 0;
  font-size: var(--text-xs);
  color: var(--color-warning-text);
}

.setting-select {
  height: 36px;
  padding: 0 12px;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-input);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  flex-shrink: 0;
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
