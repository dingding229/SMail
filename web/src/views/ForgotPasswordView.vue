<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue';
import { RouterLink, useRouter } from 'vue-router';
import { ApiError, authApi, type ResetIdentity } from '@/api/client';
import { SButton, SIcon, SInput, SPasswordInput } from '@/components/ui';
import { messages } from '@/i18n/zh-CN';
import { useToastStore } from '@/stores/toast';

const UNIFIED_SENT_NOTICE = '如果信息匹配且已配置发信邮箱，验证码已发送到注册邮箱，10 分钟内有效';

const router = useRouter();
const toastStore = useToastStore();

const step = ref<1 | 2>(1);
const identityInput = ref('');
const code = ref('');
const newPassword = ref('');
const confirmPassword = ref('');

const requesting = ref(false);
const confirming = ref(false);
const unifiedNotice = ref('');
const errorMessage = ref('');
const cooldown = ref(0);

let cooldownTimer: number | null = null;

function stopCooldown(): void {
  if (cooldownTimer !== null) {
    window.clearInterval(cooldownTimer);
    cooldownTimer = null;
  }
}

function startCooldown(seconds = 60): void {
  stopCooldown();
  cooldown.value = seconds;
  cooldownTimer = window.setInterval(() => {
    if (cooldown.value <= 1) {
      cooldown.value = 0;
      stopCooldown();
    } else {
      cooldown.value -= 1;
    }
  }, 1000);
}

function buildIdentity(): ResetIdentity {
  const val = identityInput.value.trim();
  return val.includes('@') ? { email: val } : { username: val };
}

async function handleRequestCode(): Promise<void> {
  if (cooldown.value > 0 || requesting.value) return;
  errorMessage.value = '';
  if (!identityInput.value.trim()) {
    errorMessage.value = '请输入用户名或找回邮箱';
    return;
  }

  requesting.value = true;
  try {
    await authApi.requestPasswordReset(buildIdentity());
    unifiedNotice.value = UNIFIED_SENT_NOTICE;
    step.value = 2;
    startCooldown(60);
  } catch (err) {
    // 即使遇到网络/限流外的 202 语义，仅在参数非法时提示
    errorMessage.value = err instanceof ApiError ? err.message : messages.common.unknownError;
  } finally {
    requesting.value = false;
  }
}

async function handleConfirmReset(): Promise<void> {
  errorMessage.value = '';
  const trimmedCode = code.value.trim();
  if (!/^[0-9]{6}$/.test(trimmedCode)) {
    errorMessage.value = '请输入 6 位数字验证码';
    return;
  }
  if (newPassword.value.length < 8) {
    errorMessage.value = messages.setup.passwordTooShort;
    return;
  }
  if (newPassword.value !== confirmPassword.value) {
    errorMessage.value = messages.setup.passwordMismatch;
    return;
  }

  confirming.value = true;
  try {
    await authApi.confirmPasswordReset({
      ...buildIdentity(),
      code: trimmedCode,
      newPassword: newPassword.value,
    });
    toastStore.show('密码已重置，请重新登录', 'success');
    await router.replace('/login');
  } catch (err) {
    errorMessage.value = err instanceof ApiError ? err.message : messages.common.unknownError;
  } finally {
    confirming.value = false;
  }
}

onBeforeUnmount(() => {
  stopCooldown();
});
</script>

<template>
  <div class="auth-page">
    <header class="auth-topbar">
      <div class="brand-mark">
        <span class="brand-icon" aria-hidden="true">
          <SIcon name="mail" :size="17" />
        </span>
        <span>{{ messages.app.name }}</span>
      </div>
    </header>

    <main class="auth-main">
      <section class="auth-card" data-testid="forgot-password-card">
        <div class="auth-header">
          <div class="auth-logo-lg" aria-hidden="true">
            <SIcon name="key" :size="22" />
          </div>
          <h1>找回密码</h1>
          <p>
            {{
              step === 1
                ? '输入管理员用户名或找回邮箱以获取一次性验证码'
                : '输入邮件收到的 6 位验证码并设置新密码'
            }}
          </p>
        </div>

        <div
          v-if="unifiedNotice"
          class="auth-notice"
          role="status"
          data-testid="reset-unified-notice"
        >
          <SIcon name="info" :size="16" />
          <span>{{ unifiedNotice }}</span>
        </div>

        <div v-if="errorMessage" class="auth-alert" role="alert" data-testid="reset-error">
          <SIcon name="alert" :size="16" />
          <span>{{ errorMessage }}</span>
        </div>

        <!-- 第 1 步：请求验证码 -->
        <form v-if="step === 1" class="auth-form" novalidate @submit.prevent="handleRequestCode">
          <SInput
            id="reset-identity"
            v-model="identityInput"
            label="用户名或找回邮箱"
            placeholder="输入管理员用户名或绑定的找回邮箱"
            autocomplete="username"
            required
          />

          <SButton
            type="submit"
            variant="primary"
            size="lg"
            block
            :loading="requesting"
            data-testid="reset-request-btn"
          >
            发送验证码
          </SButton>
        </form>

        <!-- 第 2 步：输入验证码 + 新密码 -->
        <form v-else class="auth-form" novalidate @submit.prevent="handleConfirmReset">
          <SInput
            id="reset-code"
            v-model="code"
            label="6 位验证码"
            placeholder="请输入邮件中的 6 位数字验证码"
            inputmode="numeric"
            autocomplete="one-time-code"
            :maxlength="6"
            mono
            required
          />

          <SPasswordInput
            id="reset-new-password"
            v-model="newPassword"
            label="新密码"
            placeholder="至少 8 位字符"
            autocomplete="new-password"
            required
          />

          <SPasswordInput
            id="reset-confirm-password"
            v-model="confirmPassword"
            label="确认新密码"
            placeholder="再次输入新密码"
            autocomplete="new-password"
            required
          />

          <div class="step2-actions">
            <SButton
              type="button"
              variant="secondary"
              size="sm"
              :disabled="cooldown > 0 || requesting"
              data-testid="reset-resend-btn"
              @click="handleRequestCode"
            >
              {{ cooldown > 0 ? `重新发送 (${cooldown}s)` : '重新发送' }}
            </SButton>

            <SButton
              type="submit"
              variant="primary"
              size="md"
              :loading="confirming"
              data-testid="reset-confirm-btn"
            >
              重置密码
            </SButton>
          </div>
        </form>

        <div class="cli-fallback" role="note" data-testid="reset-cli-fallback">
          若未收到邮件（例如尚未配置发信邮箱），可在服务器执行
          <code>docker exec -it smail /app/smail reset-password --username &lt;用户名&gt;</code>
        </div>

        <div class="auth-footer">
          <RouterLink to="/login" class="back-login-link">← 返回登录</RouterLink>
          <span class="mono">{{ messages.app.version }}</span>
        </div>
      </section>
    </main>
  </div>
</template>

<style scoped>
.auth-page {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  background:
    radial-gradient(circle at 18% 12%, var(--color-brand-soft) 0%, transparent 42%),
    var(--color-bg-app);
}

.auth-topbar {
  height: var(--topbar-height);
  padding: 0 20px;
  display: flex;
  align-items: center;
}

.brand-mark {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  font-weight: var(--weight-bold);
  font-size: var(--text-lg);
  color: var(--color-text-primary);
}

.brand-icon {
  width: 30px;
  height: 30px;
  border-radius: 8px;
  background: linear-gradient(135deg, #2563eb 0%, #1d4ed8 100%);
  color: #ffffff;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  box-shadow: 0 2px 6px rgba(37, 99, 235, 0.32);
}

.auth-main {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px 16px 40px;
}

.auth-card {
  width: 100%;
  max-width: 440px;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-md);
  padding: 28px 28px 24px;
}

.auth-header {
  text-align: center;
  margin-bottom: 20px;
}

.auth-logo-lg {
  width: 48px;
  height: 48px;
  border-radius: 13px;
  background: linear-gradient(135deg, #2563eb 0%, #1d4ed8 100%);
  color: #ffffff;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  box-shadow: 0 6px 18px rgba(37, 99, 235, 0.32);
  margin-bottom: 14px;
}

.auth-header h1 {
  margin: 0 0 6px;
  font-size: var(--text-xl);
  font-weight: var(--weight-semibold);
}

.auth-header p {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.auth-notice {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 10px 12px;
  margin-bottom: 14px;
  border-radius: var(--radius-md);
  background: var(--color-brand-soft);
  border: 1px solid var(--color-brand-border);
  color: var(--color-brand-text);
  font-size: var(--text-xs);
  line-height: 1.55;
}

.auth-alert {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 10px 12px;
  margin-bottom: 14px;
  border-radius: var(--radius-md);
  background: var(--color-danger-soft);
  border: 1px solid var(--color-danger-border);
  color: var(--color-danger-text);
  font-size: var(--text-sm);
}

.auth-form {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.step2-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.cli-fallback {
  margin-top: 18px;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-subtle);
  font-size: var(--text-xs);
  line-height: 1.6;
  color: var(--color-text-secondary);
  word-break: break-word;
}

.cli-fallback code {
  display: inline-block;
  margin-top: 4px;
  padding: 2px 6px;
  border-radius: var(--radius-xs);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  font-family: var(--font-mono);
  font-size: 11px;
  color: var(--color-text-primary);
  word-break: break-all;
}

.auth-footer {
  margin-top: 16px;
  padding-top: 14px;
  border-top: 1px solid var(--color-border-subtle);
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.back-login-link {
  color: var(--color-brand-text);
  text-decoration: none;
  font-weight: var(--weight-medium);
}

.back-login-link:hover {
  text-decoration: underline;
}

@media (max-width: 767px) {
  .auth-card {
    padding: 22px 18px 20px;
  }
}
</style>
