<script setup lang="ts">
import {
  computed,
  defineAsyncComponent,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  watch,
} from 'vue';
import { RouterLink, useRoute, useRouter } from 'vue-router';
import {
  ApiError,
  isCurrentPasswordInvalid,
  pushApi,
  type HtmlDarkMode,
  type ListDensity,
  type OAuthClientInput,
} from '@/api/client';
import AppShell from '@/components/layout/AppShell.vue';
import SettingsSectionSkeleton from '@/components/settings/SettingsSectionSkeleton.vue';
import {
  SBadge,
  SButton,
  SIcon,
  SIconButton,
  SPasswordInput,
  SSegmented,
  SSwitch,
} from '@/components/ui';
import type { IconName } from '@/components/ui/SIcon.vue';
import { messages } from '@/i18n/zh-CN';
import { isSettingsSection, type SettingsSection } from '@/router';
import { useAboutStore } from '@/stores/about';
import { useAccountsStore } from '@/stores/accounts';
import { useAuthStore } from '@/stores/auth';
import { useOAuthStore } from '@/stores/oauth';
import { usePreferencesStore } from '@/stores/preferences';
import { usePwaStore } from '@/stores/pwa';
import { useThemeStore, type ThemeMode } from '@/stores/theme';
import { useToastStore } from '@/stores/toast';
import { formatFullDateTime } from '@/utils/date';
import {
  detectPushSupport,
  getPushStateExplanation,
  togglePushNotifications,
  type PushSupportState,
} from '@/utils/push';

const AboutSection = defineAsyncComponent({
  loader: () => import('@/components/settings/AboutSection.vue'),
  loadingComponent: SettingsSectionSkeleton,
  delay: 120,
});
const BackupSection = defineAsyncComponent({
  loader: () => import('@/components/settings/BackupSection.vue'),
  loadingComponent: SettingsSectionSkeleton,
  delay: 120,
});
const OAuthClientCard = defineAsyncComponent({
  loader: () => import('@/components/settings/OAuthClientCard.vue'),
  loadingComponent: SettingsSectionSkeleton,
  delay: 120,
});
const ProfileSection = defineAsyncComponent({
  loader: () => import('@/components/settings/ProfileSection.vue'),
  loadingComponent: SettingsSectionSkeleton,
  delay: 120,
});
const TelegramSection = defineAsyncComponent({
  loader: () => import('@/components/settings/TelegramSection.vue'),
  loadingComponent: SettingsSectionSkeleton,
  delay: 120,
});
const TranslationAISection = defineAsyncComponent({
  loader: () => import('@/components/settings/TranslationAISection.vue'),
  loadingComponent: SettingsSectionSkeleton,
  delay: 120,
});

interface SectionMeta {
  id: SettingsSection;
  label: string;
  desc: string;
  icon: IconName;
}

const SECTIONS: SectionMeta[] = [
  { id: 'appearance', label: '外观', desc: '界面主题与显示语言', icon: 'palette' },
  { id: 'reading', label: '阅读', desc: '列表密度、摘要、外链图片与验证码', icon: 'sliders' },
  {
    id: 'translation',
    label: '翻译与 AI',
    desc: '邮件翻译引擎、AI 总结与密钥配置',
    icon: 'languages',
  },
  { id: 'sync', label: '同步', desc: '轮询间隔与各邮箱同步状态', icon: 'refresh' },
  { id: 'notifications', label: '通知', desc: '新邮件推送、验证码提醒与 PWA 安装', icon: 'bell' },
  {
    id: 'telegram',
    label: 'Telegram',
    desc: 'Bot 通知推送、账号绑定与免打扰时段',
    icon: 'send',
  },
  { id: 'oauth', label: 'OAuth 应用', desc: 'Gmail 与 Outlook OAuth 客户端凭据', icon: 'key' },
  {
    id: 'security',
    label: '安全',
    desc: '账户资料、修改主密码、两步验证与退出登录',
    icon: 'shield',
  },
  { id: 'backup', label: '备份', desc: '加密备份口令、定时备份与数据恢复', icon: 'archive' },
  { id: 'about', label: '关于', desc: '版本信息、更新检查与更新日志', icon: 'info' },
];

const route = useRoute();
const router = useRouter();
const themeStore = useThemeStore();
const preferencesStore = usePreferencesStore();
const pwaStore = usePwaStore();
const authStore = useAuthStore();
const aboutStore = useAboutStore();
const accountsStore = useAccountsStore();
const oauthStore = useOAuthStore();
const toastStore = useToastStore();

const isMobile = ref(typeof window !== 'undefined' ? window.innerWidth < 768 : false);

function onResize(): void {
  isMobile.value = window.innerWidth < 768;
}

const routeSection = computed<SettingsSection | null>(() => {
  const raw = Array.isArray(route.params.section) ? route.params.section[0] : route.params.section;
  return isSettingsSection(raw) ? raw : null;
});

const showMobileIndex = computed(() => isMobile.value && !routeSection.value);
const activeSection = computed<SettingsSection>(() => routeSection.value ?? 'appearance');
const activeMeta = computed<SectionMeta>(
  () => SECTIONS.find((s) => s.id === activeSection.value) ?? SECTIONS[0]!,
);

const topbarTitle = computed(() =>
  isMobile.value && routeSection.value ? activeMeta.value.label : messages.settings.title,
);

function selectSection(section: SettingsSection): void {
  void router.push(`/settings/${section}`);
}

// ---------- 外观 ----------
const themeOptions: { label: string; value: ThemeMode }[] = [
  { label: messages.settings.themeSystem, value: 'system' },
  { label: messages.settings.themeLight, value: 'light' },
  { label: messages.settings.themeDark, value: 'dark' },
];

const languageOptions: { label: string; value: 'zh-CN' | 'en' }[] = [
  { label: '简体中文', value: 'zh-CN' },
  { label: 'English', value: 'en' },
];

function onThemeChange(next: ThemeMode): void {
  themeStore.setMode(next);
  void preferencesStore.syncPatch({ theme: next });
  const label = themeOptions.find((o) => o.value === next)?.label ?? next;
  toastStore.show(messages.settings.themeSaved(label), 'success');
}

function onLanguageChange(next: 'zh-CN' | 'en'): void {
  preferencesStore.setLanguage(next);
  toastStore.show(
    next === 'zh-CN' ? '界面语言已切换为简体中文' : '语言偏好已保存为 English',
    'success',
  );
}

// ---------- 阅读 ----------
const densityOptions: { label: string; value: ListDensity }[] = [
  { label: '舒适', value: 'comfortable' },
  { label: '紧凑', value: 'compact' },
];

const htmlDarkModeOptions: { label: string; value: HtmlDarkMode }[] = [
  { label: '智能暗色', value: 'smart' },
  { label: '原样显示', value: 'original' },
];

const pageSizeOptions = [20, 50, 100];

function onDensityChange(next: ListDensity): void {
  preferencesStore.setListDensity(next);
  toastStore.show(`列表密度已切换为${next === 'compact' ? '紧凑' : '舒适'}`, 'success');
}

function onHtmlDarkModeChange(next: HtmlDarkMode): void {
  preferencesStore.setHtmlDarkMode(next);
  toastStore.show(next === 'original' ? '已切换为原样显示' : '已切换为智能暗色', 'success');
}

function onShowSnippetChange(next: boolean): void {
  preferencesStore.setShowSnippet(next);
  toastStore.show(next ? '已开启列表正文摘要' : '已隐藏列表正文摘要', 'success');
}

function onMarkReadChange(next: boolean): void {
  preferencesStore.setMarkReadOnOpen(next);
  toastStore.show(next ? '已开启打开邮件自动标为已读' : '已关闭自动标为已读', 'success');
}

function onBlockRemoteImagesChange(next: boolean): void {
  preferencesStore.setBlockRemoteImages(next);
  toastStore.show(next ? '已开启默认拦截外部图片' : '已关闭默认拦截外部图片', 'success');
}

function onOtpExtractionChange(next: boolean): void {
  preferencesStore.setOtpExtraction(next);
  toastStore.show(next ? '已开启验证码识别与一键复制' : '已关闭验证码识别', 'success');
}

function onPageSizeChange(e: Event): void {
  const val = Number.parseInt((e.target as HTMLSelectElement).value, 10);
  if (Number.isFinite(val)) {
    preferencesStore.setPageSize(val);
    toastStore.show(`每页显示已更新为 ${val} 封`, 'success');
  }
}

// ---------- 同步 ----------
const syncIntervalOptions = [1, 5, 15, 30, 60];

function onSyncIntervalChange(e: Event): void {
  const val = Number.parseInt((e.target as HTMLSelectElement).value, 10);
  if (Number.isFinite(val)) {
    preferencesStore.setSyncIntervalMinutes(val);
    toastStore.show(`非收件箱轮询间隔已更新为 ${val} 分钟`, 'success');
  }
}

function accountStatusLabel(status?: string): {
  text: string;
  variant: 'success' | 'warning' | 'danger' | 'neutral';
} {
  if (status === 'ok') return { text: '正常', variant: 'success' };
  if (status === 'syncing') return { text: '同步中', variant: 'warning' };
  if (status === 'auth_error') return { text: '认证失败', variant: 'danger' };
  if (status === 'error') return { text: '连接异常', variant: 'danger' };
  return { text: '待同步', variant: 'neutral' };
}

// ---------- 通知与 PWA ----------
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

function onOtpInNotificationsChange(next: boolean): void {
  preferencesStore.setOtpInNotifications(next);
  toastStore.show(
    next ? '已开启在推送通知中显示验证码' : '已关闭推送通知中的验证码展示',
    'success',
  );
}

async function handleInstall(): Promise<void> {
  const outcome = await pwaStore.promptInstall();
  if (outcome === 'accepted') {
    toastStore.show('正在将 SMail 安装到设备', 'success');
  }
}

// ---------- OAuth ----------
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

// ---------- 安全 ----------
const oldPassword = ref('');
const newPassword = ref('');
const confirmPassword = ref('');
const pwdError = ref('');
const oldPasswordError = ref('');
const pwdSuccess = ref('');
const updatingPwd = ref(false);
const loggingOut = ref(false);

async function handleChangePassword(): Promise<void> {
  pwdError.value = '';
  oldPasswordError.value = '';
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
    if (isCurrentPasswordInvalid(err)) {
      oldPasswordError.value = messages.settings.currentPasswordInvalid;
    } else {
      pwdError.value = err instanceof ApiError ? err.message : messages.common.unknownError;
    }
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

watch(
  activeSection,
  async (sec) => {
    if (sec === 'oauth') {
      await oauthStore.fetchClients();
      const providerQuery = typeof route.query.provider === 'string' ? route.query.provider : '';
      if (providerQuery === 'gmail' || providerQuery === 'outlook') {
        await nextTick();
        document.getElementById(`oauth-${providerQuery}`)?.scrollIntoView({
          behavior: 'smooth',
          block: 'start',
        });
      }
    } else if (sec === 'sync' || sec === 'telegram' || sec === 'security') {
      void accountsStore.fetchAccounts();
    }
  },
  { immediate: true },
);

onMounted(() => {
  window.addEventListener('resize', onResize);
  refreshPushSupport();
  void preferencesStore.loadFromServer();
  // 在设置页内静默检查更新以展示侧栏「关于」红点，不打扰主界面
  void (async () => {
    const s = await aboutStore.fetchSettings();
    if (s.updateCheck) {
      await aboutStore.checkForUpdate(true);
    }
  })();
});

onBeforeUnmount(() => {
  window.removeEventListener('resize', onResize);
});
</script>

<template>
  <AppShell :title="topbarTitle" :hide-drawer-toggle="isMobile && Boolean(routeSection)">
    <template v-if="isMobile && routeSection" #topbar-left>
      <SIconButton label="返回设置列表" @click="router.push('/settings')">
        <SIcon name="back" :size="18" />
      </SIconButton>
    </template>

    <!-- 手机端 7 模块索引列表 -->
    <div v-if="showMobileIndex" class="settings-mobile-index" data-testid="settings-mobile-index">
      <p class="settings-intro">{{ messages.settings.intro }}</p>
      <nav class="mobile-index-card" aria-label="设置模块列表">
        <button
          v-for="sec in SECTIONS"
          :key="sec.id"
          type="button"
          class="mobile-index-item"
          :data-testid="`settings-index-${sec.id}`"
          @click="selectSection(sec.id)"
        >
          <span class="mobile-index-icon" aria-hidden="true">
            <SIcon :name="sec.icon" :size="18" />
          </span>
          <span class="mobile-index-meta">
            <span class="mobile-index-title">
              {{ sec.label }}
              <span
                v-if="sec.id === 'about' && aboutStore.updateAvailable"
                class="nav-update-dot"
                aria-label="有新版本"
                data-testid="settings-about-update-dot-mobile"
              />
            </span>
            <span class="mobile-index-desc">{{ sec.desc }}</span>
          </span>
          <SIcon name="chevron-right" :size="16" class="mobile-index-arrow" />
        </button>
      </nav>
    </div>

    <!-- 桌面/平板分栏 或 手机子页 -->
    <div v-else class="settings-layout">
      <aside class="settings-nav" aria-label="设置分类导航">
        <RouterLink
          v-for="sec in SECTIONS"
          :key="sec.id"
          :to="`/settings/${sec.id}`"
          :class="['settings-nav-item', { 'is-active': activeSection === sec.id }]"
          :data-testid="`settings-nav-${sec.id}`"
        >
          <SIcon :name="sec.icon" :size="16" />
          <span>{{ sec.label }}</span>
          <span
            v-if="sec.id === 'about' && aboutStore.updateAvailable"
            class="nav-update-dot"
            aria-label="有新版本"
            data-testid="settings-about-update-dot"
          />
        </RouterLink>
      </aside>

      <div class="settings-panel">
        <!-- 1. 外观 -->
        <section
          v-if="activeSection === 'appearance'"
          class="card"
          data-testid="settings-section-appearance"
          aria-label="外观设置"
        >
          <div class="card-header">
            <h2 class="card-title">外观</h2>
            <p class="card-subtitle">自定义界面主题与显示语言</p>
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
              <div class="setting-name">界面语言</div>
              <div class="setting-desc">切换应用界面显示语言（实时保存至服务端）</div>
            </div>
            <SSegmented
              :model-value="preferencesStore.language"
              :options="languageOptions"
              aria-label="界面语言"
              @update:model-value="onLanguageChange"
            />
          </div>
        </section>

        <!-- 2. 阅读 -->
        <section
          v-else-if="activeSection === 'reading'"
          class="card"
          data-testid="settings-section-reading"
          aria-label="阅读设置"
        >
          <div class="card-header">
            <h2 class="card-title">阅读</h2>
            <p class="card-subtitle">调整邮件列表排版、隐私拦截与验证码提取</p>
          </div>
          <div class="setting-row setting-row--divider">
            <div class="setting-info">
              <div class="setting-name">列表密度</div>
              <div class="setting-desc">舒适模式展示三行与摘要；紧凑模式每行仅展示发件人与主题</div>
            </div>
            <SSegmented
              :model-value="preferencesStore.listDensity"
              :options="densityOptions"
              aria-label="列表密度"
              @update:model-value="onDensityChange"
            />
          </div>
          <div class="setting-row setting-row--divider">
            <div class="setting-info">
              <div class="setting-name">列表显示正文摘要</div>
              <div class="setting-desc">
                在舒适模式下，列表第三行显示一行业务摘要（无摘要时自动隐藏）
              </div>
            </div>
            <SSwitch
              :model-value="preferencesStore.showSnippet"
              :disabled="preferencesStore.listDensity === 'compact'"
              label="列表显示正文摘要"
              @update:model-value="onShowSnippetChange"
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
              @update:model-value="onMarkReadChange"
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
              @update:model-value="onBlockRemoteImagesChange"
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
          <div class="setting-row setting-row--divider">
            <div class="setting-info">
              <div class="setting-name">暗色模式下 HTML 邮件显示</div>
              <div class="setting-desc">
                智能暗色会自动转换白底黑字并保留品牌色块与图片；原样显示则保留白色信纸
              </div>
            </div>
            <SSegmented
              :model-value="preferencesStore.htmlDarkMode"
              :options="htmlDarkModeOptions"
              aria-label="暗色模式下 HTML 邮件显示"
              @update:model-value="onHtmlDarkModeChange"
            />
          </div>
          <div class="setting-row">
            <div class="setting-info">
              <div class="setting-name">验证码识别与一键复制</div>
              <div class="setting-desc">
                自动识别登录/安全验证码，在列表、顶栏与阅读页提供一键复制
              </div>
            </div>
            <SSwitch
              :model-value="preferencesStore.otpExtraction"
              label="验证码识别与一键复制"
              @update:model-value="onOtpExtractionChange"
            />
          </div>
        </section>

        <!-- 2.5 翻译与 AI -->
        <TranslationAISection v-else-if="activeSection === 'translation'" />

        <!-- 3. 同步 -->
        <section
          v-else-if="activeSection === 'sync'"
          class="card"
          data-testid="settings-section-sync"
          aria-label="同步设置"
        >
          <div class="card-header">
            <h2 class="card-title">同步</h2>
            <p class="card-subtitle">管理后台同步周期并查看各邮箱最近同步状态</p>
          </div>
          <div class="setting-row setting-row--divider">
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
          <div class="setting-row setting-row--divider">
            <div class="setting-info">
              <div class="setting-name">邮箱账户管理</div>
              <div class="setting-desc">添加、编辑、删除邮箱或手动触发单个账户同步</div>
            </div>
            <RouterLink class="inline-link-btn" to="/accounts">前往账户管理 →</RouterLink>
          </div>
          <div class="card-body">
            <h3 class="sub-heading">各账户同步状态</h3>
            <div v-if="accountsStore.items.length === 0" class="muted-note">暂未连接邮箱账户。</div>
            <div v-else class="sync-status-list">
              <div v-for="acc in accountsStore.items" :key="acc.id" class="sync-status-item">
                <div class="sync-status-left">
                  <span
                    class="sync-acc-dot"
                    :style="{ background: acc.color || 'var(--acc-cobalt)' }"
                  />
                  <div class="sync-acc-meta">
                    <div class="sync-acc-name">{{ acc.label || acc.email }}</div>
                    <div class="sync-acc-time mono">
                      最近同步：{{
                        acc.lastSyncAt ? formatFullDateTime(acc.lastSyncAt) : '尚未同步'
                      }}
                    </div>
                  </div>
                </div>
                <SBadge :variant="accountStatusLabel(acc.status).variant">
                  {{ accountStatusLabel(acc.status).text }}
                </SBadge>
              </div>
            </div>
          </div>
        </section>

        <!-- 4. 通知 -->
        <section
          v-else-if="activeSection === 'notifications'"
          class="card"
          data-testid="settings-section-notifications"
          aria-label="通知设置"
        >
          <div class="card-header">
            <h2 class="card-title">通知与桌面安装</h2>
            <p class="card-subtitle">管理 Web Push 桌面通知、验证码提醒与 PWA 安装</p>
          </div>

          <div class="setting-row setting-row--divider">
            <div class="setting-info">
              <div class="setting-name">新邮件通知</div>
              <div class="setting-desc">{{ pushHint }}</div>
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

          <div class="setting-row setting-row--divider">
            <div class="setting-info">
              <div class="setting-name">推送通知中显示验证码</div>
              <div class="setting-desc">开启后，新验证码邮件的系统推送正文将直接包含验证码</div>
              <p
                v-if="preferencesStore.otpInNotifications"
                class="push-note"
                data-testid="otp-lockscreen-warning"
                role="note"
              >
                锁屏状态下可能被他人看到
              </p>
            </div>
            <SSwitch
              :model-value="preferencesStore.otpInNotifications"
              label="推送通知中显示验证码"
              @update:model-value="onOtpInNotificationsChange"
            />
          </div>

          <div class="setting-row" data-testid="pwa-install-row">
            <div class="setting-info">
              <div class="setting-name">安装到桌面 / 主屏幕</div>
              <div v-if="pwaStore.isStandalone" class="setting-desc">
                当前已作为独立 PWA 应用运行。
              </div>
              <div v-else-if="pwaStore.isIosSafari" class="setting-desc">
                iOS Safari：点击浏览器底部「分享」按钮，选择「添加到主屏幕」即可像原生 App
                一样使用。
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

        <!-- 4.5 Telegram -->
        <TelegramSection v-else-if="activeSection === 'telegram'" />

        <!-- 5. OAuth 应用 -->
        <section
          v-else-if="activeSection === 'oauth'"
          id="oauth"
          class="card"
          data-testid="oauth-clients-section"
          aria-label="OAuth 应用配置"
        >
          <div class="card-header">
            <h2 class="card-title">OAuth 应用</h2>
            <p class="card-subtitle">
              为自托管实例配置 Google / Gmail 与 Microsoft / Outlook 授权凭据
            </p>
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

        <!-- 6. 安全 -->
        <section
          v-else-if="activeSection === 'security'"
          class="card"
          data-testid="settings-section-security"
          aria-label="安全与认证设置"
        >
          <div class="card-header">
            <h2 class="card-title">{{ messages.settings.securityTitle }}</h2>
            <p class="card-subtitle">管理账户资料、主密码、两步验证与当前登录会话</p>
          </div>

          <div class="card-body card-body--divider">
            <ProfileSection />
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
                  :error="oldPasswordError"
                  required
                  @update:model-value="oldPasswordError = ''"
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

          <div class="setting-row setting-row--divider">
            <div class="setting-info">
              <div class="setting-name">两步验证（TOTP）</div>
              <div class="setting-desc">
                {{
                  authStore.totpEnabled
                    ? '当前已启用基于时间的一次性动态口令保护登录。'
                    : '尚未启用两步验证；可通过服务端 TOTP 密钥环境变量开启二次校验。'
                }}
              </div>
            </div>
            <SBadge :variant="authStore.totpEnabled ? 'success' : 'neutral'">
              {{ authStore.totpEnabled ? '已启用' : '未启用' }}
            </SBadge>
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

        <!-- 7. 备份 -->
        <BackupSection v-else-if="activeSection === 'backup'" />

        <!-- 8. 关于 -->
        <AboutSection v-else-if="activeSection === 'about'" />
      </div>
    </div>
  </AppShell>
</template>

<style scoped>
.settings-layout {
  width: 100%;
  max-width: 1040px;
  margin: 0 auto;
  padding: 24px 20px 48px;
  display: grid;
  grid-template-columns: 204px minmax(0, 1fr);
  gap: 20px;
  align-items: start;
}

.settings-nav {
  position: sticky;
  top: 20px;
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 8px;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
}

.settings-nav-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 12px;
  border-radius: var(--radius-md);
  font-size: var(--text-sm);
  font-weight: var(--weight-medium);
  color: var(--color-text-secondary);
  text-decoration: none;
  transition:
    background var(--duration-fast) var(--ease-standard),
    color var(--duration-fast) var(--ease-standard);
}

.settings-nav-item:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
  text-decoration: none;
}

.settings-nav-item.is-active {
  background: var(--color-brand-soft);
  color: var(--color-brand-text);
  font-weight: var(--weight-semibold);
}

.nav-update-dot {
  display: inline-block;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--color-danger);
  margin-left: auto;
  flex-shrink: 0;
}

.settings-panel {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.settings-mobile-index {
  width: 100%;
  padding: 16px 12px 28px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.settings-intro {
  margin: 0;
  padding: 0 4px;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.mobile-index-card {
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  overflow: hidden;
}

.mobile-index-item {
  width: 100%;
  min-height: 58px;
  padding: 12px 14px;
  display: flex;
  align-items: center;
  gap: 12px;
  text-align: left;
  border-bottom: 1px solid var(--color-border-subtle);
  background: transparent;
}

.mobile-index-item:last-child {
  border-bottom: none;
}

.mobile-index-item:hover {
  background: var(--color-bg-hover);
}

.mobile-index-icon {
  width: 34px;
  height: 34px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-subtle);
  color: var(--color-brand);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.mobile-index-meta {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.mobile-index-title {
  font-size: var(--text-base);
  font-weight: var(--weight-semibold);
  color: var(--color-text-primary);
}

.mobile-index-desc {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.mobile-index-arrow {
  color: var(--color-text-tertiary);
  flex-shrink: 0;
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

.card-subtitle {
  margin: 4px 0 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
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

.muted-note {
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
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

.inline-link-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 6px 12px;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface-subtle);
  color: var(--color-brand-text);
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
  text-decoration: none;
  flex-shrink: 0;
}

.inline-link-btn:hover {
  background: var(--color-bg-hover);
  text-decoration: none;
}

.sync-status-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.sync-status-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-subtle);
}

.sync-status-left {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.sync-acc-dot {
  width: 9px;
  height: 9px;
  border-radius: 50%;
  flex-shrink: 0;
}

.sync-acc-meta {
  min-width: 0;
}

.sync-acc-name {
  font-size: var(--text-sm);
  font-weight: var(--weight-semibold);
  color: var(--color-text-primary);
}

.sync-acc-time {
  font-size: 11px;
  color: var(--color-text-tertiary);
  margin-top: 2px;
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
  .settings-layout {
    grid-template-columns: 1fr;
    padding: 14px 12px 28px;
  }

  .settings-nav {
    display: none;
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
