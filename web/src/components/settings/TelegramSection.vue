<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import {
  ApiError,
  telegramSettingsApi,
  type TelegramBindCode,
  type TelegramSettings,
  type TelegramSettingsUpdate,
  type TelegramTestResult,
} from '@/api/client';
import { SBadge, SButton, SDialog, SIcon, SInput, SPasswordInput, SSwitch } from '@/components/ui';
import { useAccountsStore } from '@/stores/accounts';
import { usePreferencesStore } from '@/stores/preferences';
import { useToastStore } from '@/stores/toast';
import { isSafeHttpUrl } from '@/utils/aiTranslate';
import { formatFullDateTime } from '@/utils/date';
import { copyOtpCode } from '@/utils/otp';
import { formatBindCountdown, getBrowserTimezone, mapTelegramError } from '@/utils/telegram';

type SecretAction = 'keep' | 'replace' | 'clear';

const accountsStore = useAccountsStore();
const preferencesStore = usePreferencesStore();
const toastStore = useToastStore();

const isEn = computed(() => preferencesStore.language === 'en');

const loading = ref(false);
const settings = ref<TelegramSettings | null>(null);

// ---------- Bot 配置 ----------
const enabled = ref(false);
const botTokenSet = ref(false);
const botTokenAction = ref<SecretAction>('keep');
const botTokenInput = ref('');

const proxySet = ref(false);
const proxyDisplay = ref('');
const proxyAction = ref<SecretAction>('keep');
const proxyInput = ref('');

const savingBot = ref(false);
const testingBot = ref(false);
const testResult = ref<TelegramTestResult | null>(null);

// ---------- 绑定 ----------
const generatingCode = ref(false);
const bindCode = ref<TelegramBindCode | null>(null);
const nowMs = ref(Date.now());
const unbindDialogOpen = ref(false);
const unbinding = ref(false);

let countdownTimer: number | null = null;
let pollTimer: number | null = null;

// ---------- 推送范围 ----------
const accountToggles = ref<Record<string, boolean>>({});
const quietHoursEnabled = ref(false);
const quietStart = ref('23:00');
const quietEnd = ref('08:00');
const quietTimezone = ref(getBrowserTimezone());
const savingScope = ref(false);

const bindCountdown = computed(() =>
  bindCode.value ? formatBindCountdown(bindCode.value.expiresAt, nowMs.value) : null,
);

const safeDeepLink = computed(() =>
  bindCode.value && isSafeHttpUrl(bindCode.value.deepLink) ? bindCode.value.deepLink : '',
);

function stopBindTimers(): void {
  if (countdownTimer !== null) {
    window.clearInterval(countdownTimer);
    countdownTimer = null;
  }
  if (pollTimer !== null) {
    window.clearInterval(pollTimer);
    pollTimer = null;
  }
}

function syncFromSettings(s: TelegramSettings): void {
  settings.value = s;
  enabled.value = Boolean(s.enabled);
  botTokenSet.value = Boolean(s.botTokenSet);
  botTokenAction.value = 'keep';
  botTokenInput.value = '';

  proxySet.value = Boolean(s.proxySet);
  proxyDisplay.value = s.proxyUrl || '';
  proxyAction.value = 'keep';
  proxyInput.value = '';

  const policyMap = new Map((s.accounts ?? []).map((p) => [p.accountId, p.enabled]));
  const nextToggles: Record<string, boolean> = {};
  for (const acc of accountsStore.items) {
    nextToggles[acc.id] = policyMap.has(acc.id) ? Boolean(policyMap.get(acc.id)) : true;
  }
  for (const p of s.accounts ?? []) {
    if (!(p.accountId in nextToggles)) {
      nextToggles[p.accountId] = p.enabled;
    }
  }
  accountToggles.value = nextToggles;

  if (s.quietHours) {
    quietHoursEnabled.value = true;
    quietStart.value = s.quietHours.start || '23:00';
    quietEnd.value = s.quietHours.end || '08:00';
    quietTimezone.value = s.quietHours.timezone || getBrowserTimezone();
  } else {
    quietHoursEnabled.value = false;
    quietTimezone.value = getBrowserTimezone();
  }

  if (s.binding) {
    bindCode.value = null;
    stopBindTimers();
  }
}

async function fetchSettings(): Promise<void> {
  loading.value = true;
  try {
    const data = await telegramSettingsApi.get();
    syncFromSettings(data);
  } catch (err) {
    toastStore.show(
      err instanceof ApiError ? mapTelegramError(err.code, err.message) : '加载 Telegram 设置失败',
      'danger',
    );
  } finally {
    loading.value = false;
  }
}

async function handleSaveBot(): Promise<void> {
  savingBot.value = true;
  try {
    const payload: TelegramSettingsUpdate = {
      enabled: enabled.value,
    };

    if (botTokenAction.value === 'clear') {
      payload.botToken = '';
    } else if (botTokenAction.value === 'replace') {
      const trimmed = botTokenInput.value.trim();
      if (trimmed) {
        payload.botToken = trimmed;
      }
    } else if (!botTokenSet.value && botTokenInput.value.trim()) {
      payload.botToken = botTokenInput.value.trim();
    }

    if (proxyAction.value === 'clear') {
      payload.proxyUrl = '';
    } else if (proxyAction.value === 'replace') {
      const trimmed = proxyInput.value.trim();
      if (trimmed) {
        payload.proxyUrl = trimmed;
      }
    } else if (!proxySet.value && proxyInput.value.trim()) {
      payload.proxyUrl = proxyInput.value.trim();
    }

    const updated = await telegramSettingsApi.update(payload);
    syncFromSettings(updated);
    toastStore.show(
      isEn.value ? 'Telegram Bot settings saved' : 'Telegram Bot 配置已保存',
      'success',
    );
  } catch (err) {
    toastStore.show(
      err instanceof ApiError ? mapTelegramError(err.code, err.message) : '保存 Bot 配置失败',
      'danger',
    );
  } finally {
    savingBot.value = false;
  }
}

async function handleTestBot(): Promise<void> {
  testingBot.value = true;
  testResult.value = null;
  try {
    const res = await telegramSettingsApi.test();
    testResult.value = res;
    if (res.ok) {
      toastStore.show(
        isEn.value
          ? `Connected to @${res.botUsername} (${res.latencyMs} ms)`
          : `连接成功：@${res.botUsername}（${res.latencyMs} ms）`,
        'success',
      );
    } else {
      toastStore.show(
        mapTelegramError(res.error?.code, res.error?.message || 'Telegram 连接测试失败'),
        'danger',
      );
    }
  } catch (err) {
    const msg =
      err instanceof ApiError ? mapTelegramError(err.code, err.message) : 'Telegram 连接测试失败';
    testResult.value = {
      ok: false,
      botUsername: '',
      latencyMs: 0,
      error: { code: err instanceof ApiError ? err.code : 'error', message: msg },
    };
    toastStore.show(msg, 'danger');
  } finally {
    testingBot.value = false;
  }
}

function startBindPolling(): void {
  stopBindTimers();
  nowMs.value = Date.now();

  countdownTimer = window.setInterval(() => {
    nowMs.value = Date.now();
    if (bindCountdown.value?.expired) {
      stopBindTimers();
    }
  }, 1000);

  pollTimer = window.setInterval(async () => {
    if (!bindCode.value || formatBindCountdown(bindCode.value.expiresAt, Date.now()).expired) {
      stopBindTimers();
      return;
    }
    try {
      const latest = await telegramSettingsApi.get();
      if (latest.binding) {
        syncFromSettings(latest);
        toastStore.show(
          isEn.value ? 'Telegram account bound successfully' : 'Telegram 账号绑定成功',
          'success',
        );
      }
    } catch {
      // 轮询失败静默重试，直至过期
    }
  }, 3000);
}

async function handleCreateBindCode(): Promise<void> {
  generatingCode.value = true;
  try {
    const res = await telegramSettingsApi.createBindCode();
    bindCode.value = res;
    startBindPolling();
  } catch (err) {
    toastStore.show(
      err instanceof ApiError ? mapTelegramError(err.code, err.message) : '生成绑定码失败',
      'danger',
    );
  } finally {
    generatingCode.value = false;
  }
}

async function handleCopyBindCommand(): Promise<void> {
  if (!bindCode.value) return;
  await copyOtpCode(`/start ${bindCode.value.code}`);
  toastStore.show(isEn.value ? 'Bind command copied' : '已复制绑定指令', 'success');
}

async function handleConfirmUnbind(): Promise<void> {
  unbinding.value = true;
  try {
    await telegramSettingsApi.unbind();
    unbindDialogOpen.value = false;
    const latest = await telegramSettingsApi.get();
    syncFromSettings(latest);
    toastStore.show(isEn.value ? 'Telegram unbound' : '已解除 Telegram 绑定', 'info');
  } catch (err) {
    toastStore.show(
      err instanceof ApiError ? mapTelegramError(err.code, err.message) : '解绑失败',
      'danger',
    );
  } finally {
    unbinding.value = false;
  }
}

async function handleSaveScope(): Promise<void> {
  if (quietHoursEnabled.value && quietStart.value === quietEnd.value) {
    toastStore.show(
      isEn.value
        ? 'Quiet hours start and end time cannot be the same'
        : '免打扰开始与结束时间不能相同',
      'warning',
    );
    return;
  }
  savingScope.value = true;
  try {
    const accounts = accountsStore.items.map((acc) => ({
      accountId: acc.id,
      enabled: accountToggles.value[acc.id] ?? true,
    }));
    const payload: TelegramSettingsUpdate = {
      accounts,
      quietHours: quietHoursEnabled.value
        ? {
            start: quietStart.value,
            end: quietEnd.value,
            timezone: quietTimezone.value.trim() || getBrowserTimezone(),
          }
        : null,
    };
    const updated = await telegramSettingsApi.update(payload);
    syncFromSettings(updated);
    toastStore.show(isEn.value ? 'Notification scope saved' : '推送范围设置已保存', 'success');
  } catch (err) {
    toastStore.show(
      err instanceof ApiError ? mapTelegramError(err.code, err.message) : '保存推送范围失败',
      'danger',
    );
  } finally {
    savingScope.value = false;
  }
}

onMounted(async () => {
  await Promise.all([
    accountsStore.items.length === 0
      ? accountsStore.fetchAccounts().catch(() => undefined)
      : Promise.resolve(),
    fetchSettings(),
  ]);
  if (settings.value) {
    syncFromSettings(settings.value);
  }
});

onBeforeUnmount(() => {
  stopBindTimers();
});
</script>

<template>
  <div class="tg-stack" data-testid="settings-section-telegram">
    <!-- 未配置 HTTPS 公网地址提示 -->
    <div
      v-if="settings && !settings.webAppAvailable"
      class="warn-banner"
      role="note"
      data-testid="tg-webapp-warning"
    >
      <SIcon name="alert" :size="16" />
      <span>
        {{
          isEn
            ? 'HTTPS public URL (SMAIL_BASE_URL) is not configured. The "Open in Telegram" mail button will be hidden.'
            : '未配置 HTTPS 公网地址（SMAIL_BASE_URL），Telegram 内打开邮件按钮将隐藏'
        }}
      </span>
    </div>

    <!-- 1. Bot 配置 -->
    <section class="card" aria-label="Telegram Bot 配置">
      <div class="card-header">
        <h2 class="card-title">{{ isEn ? 'Telegram Bot' : 'Bot 配置' }}</h2>
        <p class="card-subtitle">
          {{
            isEn
              ? 'Configure Bot Token and optional HTTP/SOCKS5 proxy to push inbox alerts'
              : '配置 Telegram Bot Token 与可选代理，用于接收新邮件实时推送'
          }}
        </p>
      </div>

      <div class="setting-row setting-row--divider">
        <div class="setting-info">
          <div class="setting-name">{{ isEn ? 'Enable Telegram Push' : '启用 Telegram 通知' }}</div>
          <div class="setting-desc">
            {{
              isEn
                ? 'Push new inbox emails to your bound Telegram chat'
                : '开启后将向已绑定的 Telegram 私聊推送新邮件提醒'
            }}
          </div>
        </div>
        <SSwitch
          v-model="enabled"
          :label="isEn ? 'Enable Telegram Push' : '启用 Telegram 通知'"
          data-testid="tg-enabled-switch"
        />
      </div>

      <div class="card-body">
        <!-- Bot Token 写只读三态 -->
        <div class="field-block">
          <div class="field-label-row">
            <span class="field-label">Bot Token</span>
            <SBadge v-if="botTokenSet && botTokenAction !== 'clear'" variant="success">
              {{ isEn ? 'Configured' : '已设置' }}
            </SBadge>
            <span v-if="settings?.botUsername" class="mono bot-username-tag">
              @{{ settings.botUsername }}
            </span>
          </div>

          <div
            v-if="botTokenSet && botTokenAction === 'keep'"
            class="secret-bar"
            data-testid="tg-token-status"
          >
            <span class="secret-bar__text">
              {{
                isEn
                  ? 'Bot Token is saved (leave untouched to keep)'
                  : '已设置 · 保存时默认保留不变'
              }}
            </span>
            <div class="secret-bar__actions">
              <SButton
                variant="secondary"
                size="sm"
                data-testid="tg-token-replace-btn"
                @click="botTokenAction = 'replace'"
              >
                {{ isEn ? 'Replace' : '替换' }}
              </SButton>
              <SButton
                variant="ghost"
                size="sm"
                data-testid="tg-token-clear-btn"
                @click="botTokenAction = 'clear'"
              >
                {{ isEn ? 'Clear' : '清除' }}
              </SButton>
            </div>
          </div>

          <div
            v-else-if="botTokenAction === 'clear'"
            class="secret-bar secret-bar--warn"
            data-testid="tg-token-clearing"
          >
            <span class="secret-bar__text">
              {{
                isEn
                  ? 'Bot Token will be cleared and existing binding revoked on save'
                  : '保存后将清除 Bot Token 并撤销已有绑定'
              }}
            </span>
            <SButton variant="ghost" size="sm" @click="botTokenAction = 'keep'">
              {{ isEn ? 'Undo' : '撤销' }}
            </SButton>
          </div>

          <div v-else class="secret-input-wrap">
            <SPasswordInput
              id="settings-tg-token"
              v-model="botTokenInput"
              label=""
              placeholder="123456789:AAHxxxxxxxxxxxxxxxxxxxxxxxx"
              autocomplete="off"
              data-testid="tg-token-input"
            />
            <SButton
              v-if="botTokenSet"
              variant="ghost"
              size="sm"
              @click="
                botTokenAction = 'keep';
                botTokenInput = '';
              "
            >
              {{ isEn ? 'Cancel' : '取消替换' }}
            </SButton>
          </div>
        </div>

        <!-- 可选代理地址 -->
        <div class="field-block">
          <div class="field-label-row">
            <span class="field-label">
              {{ isEn ? 'Proxy URL (Optional)' : '代理地址（可选，HTTP / SOCKS5）' }}
            </span>
            <SBadge v-if="proxySet && proxyAction !== 'clear'" variant="info">
              {{ isEn ? 'Proxy Set' : '已配置代理' }}
            </SBadge>
          </div>

          <div
            v-if="proxySet && proxyAction === 'keep'"
            class="secret-bar"
            data-testid="tg-proxy-status"
          >
            <span class="secret-bar__text">
              {{ isEn ? 'Current proxy:' : '当前代理：' }}
              <span class="mono">{{ proxyDisplay || '已设置' }}</span>
            </span>
            <div class="secret-bar__actions">
              <SButton
                variant="secondary"
                size="sm"
                data-testid="tg-proxy-replace-btn"
                @click="proxyAction = 'replace'"
              >
                {{ isEn ? 'Replace' : '替换' }}
              </SButton>
              <SButton
                variant="ghost"
                size="sm"
                data-testid="tg-proxy-clear-btn"
                @click="proxyAction = 'clear'"
              >
                {{ isEn ? 'Direct' : '清除（直连）' }}
              </SButton>
            </div>
          </div>

          <div
            v-else-if="proxyAction === 'clear'"
            class="secret-bar secret-bar--warn"
            data-testid="tg-proxy-clearing"
          >
            <span class="secret-bar__text">
              {{ isEn ? 'Will switch to direct connection on save' : '保存后将清除代理并改为直连' }}
            </span>
            <SButton variant="ghost" size="sm" @click="proxyAction = 'keep'">
              {{ isEn ? 'Undo' : '撤销' }}
            </SButton>
          </div>

          <div v-else class="secret-input-wrap">
            <SInput
              id="settings-tg-proxy"
              v-model="proxyInput"
              label=""
              placeholder="http://127.0.0.1:7890 或 socks5://127.0.0.1:1080"
              data-testid="tg-proxy-input"
            />
            <SButton
              v-if="proxySet"
              variant="ghost"
              size="sm"
              @click="
                proxyAction = 'keep';
                proxyInput = '';
              "
            >
              {{ isEn ? 'Cancel' : '取消' }}
            </SButton>
          </div>
          <div class="field-desc">
            {{ isEn ? 'Leave empty for direct connection' : '不填则直连 Telegram 服务器' }}
          </div>
        </div>

        <div
          v-if="testResult"
          :class="['test-banner', testResult.ok ? 'test-banner--ok' : 'test-banner--err']"
          role="status"
          data-testid="tg-test-result"
        >
          <SIcon :name="testResult.ok ? 'check' : 'alert'" :size="15" />
          <span v-if="testResult.ok">
            {{
              isEn
                ? `Connected · @${testResult.botUsername} · ${testResult.latencyMs} ms`
                : `连接成功 · @${testResult.botUsername} · 耗时 ${testResult.latencyMs} ms`
            }}
          </span>
          <span v-else>
            {{ isEn ? 'Connection failed: ' : '连接失败：'
            }}{{
              mapTelegramError(testResult.error?.code, testResult.error?.message || '未知错误')
            }}
          </span>
        </div>

        <div class="form-footer">
          <SButton
            variant="secondary"
            size="sm"
            :loading="testingBot"
            :disabled="loading"
            data-testid="tg-test-btn"
            @click="handleTestBot"
          >
            {{ isEn ? 'Test Connection' : '测试连接' }}
          </SButton>
          <SButton
            variant="primary"
            size="sm"
            :loading="savingBot"
            :disabled="loading"
            data-testid="tg-save-bot-btn"
            @click="handleSaveBot"
          >
            {{ isEn ? 'Save Bot Settings' : '保存 Bot 配置' }}
          </SButton>
        </div>
      </div>
    </section>

    <!-- 2. Telegram 账号绑定 -->
    <section class="card" aria-label="Telegram 绑定">
      <div class="card-header">
        <h2 class="card-title">{{ isEn ? 'Chat Binding' : '账号绑定' }}</h2>
        <p class="card-subtitle">
          {{
            isEn
              ? 'Bind a single private Telegram chat to receive notifications and open mails'
              : '绑定一个 Telegram 私聊会话以接收邮件提醒并在内嵌页面查看邮件'
          }}
        </p>
      </div>

      <div class="card-body">
        <!-- 已绑定态 -->
        <div v-if="settings?.binding" class="binding-card" data-testid="tg-binding-card">
          <div class="binding-info">
            <div class="binding-title-row">
              <SBadge variant="success">{{ isEn ? 'Bound' : '已绑定' }}</SBadge>
              <span class="binding-chat-title">{{ settings.binding.title }}</span>
            </div>
            <div class="binding-meta mono">
              Chat ID: {{ settings.binding.chatId }} · {{ isEn ? 'Bound at ' : '绑定时间：'
              }}{{ formatFullDateTime(settings.binding.boundAt) }}
            </div>
          </div>
          <SButton
            variant="secondary"
            size="sm"
            data-testid="tg-unbind-btn"
            @click="unbindDialogOpen = true"
          >
            {{ isEn ? 'Unbind' : '解绑' }}
          </SButton>
        </div>

        <!-- 未绑定态 -->
        <div v-else class="unbind-box" data-testid="tg-unbound-box">
          <div v-if="!bindCode" class="unbind-empty">
            <p class="field-desc">
              {{
                isEn
                  ? 'Generate a one-time bind code valid for 10 minutes and send it to your Bot.'
                  : '尚未绑定 Telegram 账号。保存 Bot Token 并启用后，点击下方按钮生成一次性绑定码。'
              }}
            </p>
            <SButton
              variant="primary"
              size="sm"
              :loading="generatingCode"
              data-testid="tg-bind-code-btn"
              @click="handleCreateBindCode"
            >
              {{ isEn ? 'Generate Bind Code' : '生成绑定码' }}
            </SButton>
          </div>

          <div v-else class="bind-code-panel" data-testid="tg-bind-code-panel">
            <div class="bind-code-head">
              <span class="field-label">{{ isEn ? 'One-Time Bind Code' : '一次性绑定码' }}</span>
              <SBadge
                :variant="bindCountdown?.expired ? 'danger' : 'info'"
                data-testid="tg-bind-countdown"
              >
                {{ bindCountdown?.label }}
              </SBadge>
            </div>

            <div class="bind-code-value-row">
              <code class="bind-code-text mono" data-testid="tg-bind-code-value">
                {{ bindCode.code }}
              </code>
              <SButton variant="secondary" size="sm" @click="handleCopyBindCommand">
                <SIcon name="copy" :size="13" />
                <span>{{ isEn ? 'Copy /start' : '复制指令' }}</span>
              </SButton>
            </div>

            <p class="bind-instruction" data-testid="tg-bind-instruction">
              {{
                isEn
                  ? `Open your Bot in Telegram and send /start ${bindCode.code}`
                  : `在 Telegram 中打开 Bot 并发送 /start ${bindCode.code}`
              }}
            </p>

            <div class="bind-code-actions">
              <a
                v-if="safeDeepLink"
                :href="safeDeepLink"
                target="_blank"
                rel="noopener noreferrer"
                class="deeplink-btn"
                data-testid="tg-deeplink-btn"
              >
                <SIcon name="send" :size="14" />
                <span>{{ isEn ? 'Open in Telegram' : '在 Telegram 中打开 Bot' }}</span>
              </a>
              <SButton
                variant="ghost"
                size="sm"
                :loading="generatingCode"
                @click="handleCreateBindCode"
              >
                {{ isEn ? 'Regenerate' : '重新生成' }}
              </SButton>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- 3. 推送范围与免打扰 -->
    <section class="card" aria-label="推送范围与免打扰">
      <div class="card-header">
        <h2 class="card-title">{{ isEn ? 'Push Scope & Quiet Hours' : '推送范围与免打扰' }}</h2>
        <p class="card-subtitle">
          {{
            isEn
              ? 'Only new inbox messages are pushed; spam is never pushed.'
              : '仅推送收件箱新邮件，垃圾邮件不推送'
          }}
        </p>
      </div>

      <div class="card-body">
        <div class="field-block">
          <div class="field-label">{{ isEn ? 'Per-Account Push' : '按邮箱控制推送' }}</div>
          <div v-if="accountsStore.items.length === 0" class="field-desc">
            {{ isEn ? 'No mail accounts connected yet.' : '暂未连接邮箱账户。' }}
          </div>
          <div v-else class="account-policy-list">
            <div v-for="acc in accountsStore.items" :key="acc.id" class="account-policy-row">
              <div class="account-policy-meta">
                <span
                  class="account-dot"
                  :style="{ background: acc.color || 'var(--acc-cobalt)' }"
                />
                <span class="account-policy-name">{{ acc.label || acc.email }}</span>
                <span v-if="acc.label && acc.label !== acc.email" class="account-policy-email mono">
                  {{ acc.email }}
                </span>
              </div>
              <SSwitch
                :model-value="accountToggles[acc.id] ?? true"
                :label="`推送 ${acc.label || acc.email}`"
                :data-testid="`tg-account-switch-${acc.id}`"
                @update:model-value="accountToggles[acc.id] = $event"
              />
            </div>
          </div>
        </div>

        <div class="quiet-box">
          <div class="quiet-head">
            <div class="setting-info">
              <div class="setting-name">{{ isEn ? 'Quiet Hours' : '免打扰时段' }}</div>
              <div class="setting-desc">
                {{
                  isEn
                    ? 'Silence Telegram pushes during the selected period (cross-midnight supported)'
                    : '在指定时段内暂停推送（支持跨午夜，默认使用浏览器时区）'
                }}
              </div>
            </div>
            <SSwitch
              v-model="quietHoursEnabled"
              :label="isEn ? 'Enable Quiet Hours' : '启用免打扰时段'"
              data-testid="tg-quiet-switch"
            />
          </div>

          <div v-if="quietHoursEnabled" class="field-grid-3">
            <label class="field-block">
              <span class="field-label">{{ isEn ? 'Start' : '开始时间' }}</span>
              <input
                v-model="quietStart"
                type="time"
                class="setting-input"
                aria-label="免打扰开始时间"
                data-testid="tg-quiet-start"
              />
            </label>
            <label class="field-block">
              <span class="field-label">{{ isEn ? 'End' : '结束时间' }}</span>
              <input
                v-model="quietEnd"
                type="time"
                class="setting-input"
                aria-label="免打扰结束时间"
                data-testid="tg-quiet-end"
              />
            </label>
            <label class="field-block">
              <span class="field-label">{{ isEn ? 'Timezone (IANA)' : '时区（IANA）' }}</span>
              <input
                v-model="quietTimezone"
                type="text"
                class="setting-input mono"
                aria-label="免打扰时区"
                data-testid="tg-quiet-tz"
              />
            </label>
          </div>
        </div>

        <div class="form-footer">
          <SButton
            variant="primary"
            size="sm"
            :loading="savingScope"
            data-testid="tg-save-scope-btn"
            @click="handleSaveScope"
          >
            {{ isEn ? 'Save Push Scope' : '保存推送范围' }}
          </SButton>
        </div>
      </div>
    </section>

    <!-- 解绑二次确认弹窗 -->
    <SDialog
      :open="unbindDialogOpen"
      :title="isEn ? 'Confirm Unbind Telegram' : '确认解除 Telegram 绑定'"
      @close="unbindDialogOpen = false"
    >
      <p class="confirm-text" data-testid="tg-unbind-confirm-dialog">
        {{
          isEn
            ? 'Unbinding will stop all Telegram notifications and invalidate pending messages. Continue?'
            : '解绑后将立即停止向该 Telegram 会话推送新邮件，并清空待发队列。确定要继续吗？'
        }}
      </p>
      <div class="confirm-actions">
        <SButton variant="secondary" size="sm" @click="unbindDialogOpen = false">
          {{ isEn ? 'Cancel' : '取消' }}
        </SButton>
        <SButton
          variant="danger"
          size="sm"
          :loading="unbinding"
          data-testid="tg-unbind-confirm-btn"
          @click="handleConfirmUnbind"
        >
          {{ isEn ? 'Confirm Unbind' : '确认解绑' }}
        </SButton>
      </div>
    </SDialog>
  </div>
</template>

<style scoped>
.tg-stack {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.warn-banner {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 14px;
  border-radius: var(--radius-md);
  background: var(--color-warning-soft);
  border: 1px solid var(--color-warning-border);
  color: var(--color-warning-text);
  font-size: var(--text-xs);
  line-height: 1.5;
}

.card {
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  overflow: hidden;
}

.card-header {
  padding: 18px 20px 14px;
  border-bottom: 1px solid var(--color-border-subtle);
}

.card-title {
  margin: 0;
  font-size: var(--text-lg);
  font-weight: var(--weight-semibold);
}

.card-subtitle {
  margin: 4px 0 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.card-body {
  padding: 18px 20px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.setting-row {
  padding: 14px 20px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
}

.setting-row--divider {
  border-bottom: 1px solid var(--color-border-subtle);
}

.setting-info {
  flex: 1;
  min-width: 200px;
}

.setting-name {
  font-size: var(--text-sm);
  font-weight: var(--weight-medium);
}

.setting-desc {
  margin-top: 2px;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.field-block {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.field-label-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.field-label {
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
  color: var(--color-text-secondary);
}

.field-desc {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.bot-username-tag {
  font-size: var(--text-xs);
  color: var(--color-brand-text);
}

.secret-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  padding: 8px 12px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-default);
}

.secret-bar--warn {
  background: var(--color-warning-soft);
  border-color: var(--color-warning-border);
  color: var(--color-warning-text);
}

.secret-bar__text {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.secret-bar--warn .secret-bar__text {
  color: var(--color-warning-text);
}

.secret-bar__actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.secret-input-wrap {
  display: flex;
  align-items: flex-end;
  gap: 8px;
}

.secret-input-wrap > :first-child {
  flex: 1;
}

.test-banner {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  font-size: var(--text-xs);
  font-weight: var(--weight-medium);
}

.test-banner--ok {
  background: var(--color-success-soft);
  border: 1px solid var(--color-success-border);
  color: var(--color-success-text);
}

.test-banner--err {
  background: var(--color-danger-soft);
  border: 1px solid var(--color-danger-border);
  color: var(--color-danger-text);
}

.binding-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding: 12px 14px;
  border-radius: var(--radius-md);
  background: var(--color-success-soft);
  border: 1px solid var(--color-success-border);
}

.binding-info {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.binding-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.binding-chat-title {
  font-size: var(--text-sm);
  font-weight: var(--weight-semibold);
  color: var(--color-text-primary);
}

.binding-meta {
  font-size: 11px;
  color: var(--color-text-secondary);
}

.unbind-empty {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.bind-code-panel {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-default);
}

.bind-code-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.bind-code-value-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.bind-code-text {
  font-size: var(--text-base);
  font-weight: var(--weight-bold);
  letter-spacing: 0.04em;
  color: var(--color-text-primary);
  word-break: break-all;
}

.bind-instruction {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.bind-code-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.deeplink-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 12px;
  border-radius: var(--radius-sm);
  background: var(--color-brand);
  color: var(--color-text-on-brand);
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
  text-decoration: none;
}

.deeplink-btn:hover {
  background: var(--color-brand-hover);
  text-decoration: none;
}

.account-policy-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.account-policy-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-subtle);
}

.account-policy-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex-wrap: wrap;
}

.account-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}

.account-policy-name {
  font-size: var(--text-sm);
  font-weight: var(--weight-medium);
}

.account-policy-email {
  font-size: 11px;
  color: var(--color-text-tertiary);
}

.quiet-box {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 12px 14px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-subtle);
}

.quiet-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.field-grid-3 {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}

.setting-input {
  height: 36px;
  padding: 0 10px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}

.form-footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
  padding-top: 4px;
}

.confirm-text {
  margin: 0 0 16px;
  font-size: var(--text-sm);
  line-height: 1.6;
  color: var(--color-text-secondary);
}

.confirm-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
}

@media (max-width: 767px) {
  .field-grid-3 {
    grid-template-columns: 1fr;
  }
}
</style>
