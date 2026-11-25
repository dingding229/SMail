<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue';
import { useRouter } from 'vue-router';
import { ApiError } from '@/api/client';
import { SButton, SIcon, SInput, SPasswordInput } from '@/components/ui';
import { messages } from '@/i18n/zh-CN';
import { useAuthStore } from '@/stores/auth';

const router = useRouter();
const authStore = useAuthStore();

const password = ref('');
const totpCode = ref('');
const showTotp = ref(false);
const submitting = ref(false);
const errorMessage = ref('');
const retryRemaining = ref(0);

let timerId: number | null = null;

function stopCountdown(): void {
  if (timerId !== null) {
    window.clearInterval(timerId);
    timerId = null;
  }
}

function startCountdown(seconds: number): void {
  stopCountdown();
  retryRemaining.value = Math.max(1, Math.ceil(seconds));
  timerId = window.setInterval(() => {
    if (retryRemaining.value <= 1) {
      retryRemaining.value = 0;
      stopCountdown();
    } else {
      retryRemaining.value -= 1;
    }
  }, 1000);
}

onBeforeUnmount(() => {
  stopCountdown();
});

async function handleSubmit(): Promise<void> {
  if (retryRemaining.value > 0) return;
  errorMessage.value = '';
  if (!password.value) {
    errorMessage.value = messages.login.passwordRequired;
    return;
  }

  submitting.value = true;
  try {
    await authStore.login(password.value, showTotp.value ? totpCode.value : undefined);
    await router.replace('/inbox');
  } catch (err) {
    if (err instanceof ApiError) {
      if (err.status === 429) {
        startCountdown(err.retryAfter ?? 60);
        errorMessage.value = err.message;
      } else {
        if (
          err.code === 'totp_required' ||
          err.message.includes('TOTP') ||
          err.message.includes('验证码')
        ) {
          showTotp.value = true;
        }
        errorMessage.value = err.message;
      }
    } else {
      errorMessage.value = messages.common.unknownError;
    }
  } finally {
    submitting.value = false;
  }
}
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
      <section class="auth-card">
        <div class="auth-header">
          <div class="auth-logo-lg" aria-hidden="true">
            <SIcon name="mail" :size="24" />
          </div>
          <h1>{{ messages.login.title }}</h1>
          <p>{{ messages.login.subtitle }}</p>
        </div>

        <div
          v-if="retryRemaining > 0"
          class="auth-alert"
          role="alert"
          data-testid="rate-limit-banner"
        >
          <SIcon name="alert" :size="16" />
          <div>
            <strong>{{ messages.login.rateLimitedTitle }}</strong>
            <div>{{ messages.login.rateLimitedDesc(retryRemaining) }}</div>
          </div>
        </div>
        <div v-else-if="errorMessage" class="auth-alert" role="alert">
          <SIcon name="alert" :size="16" />
          <span>{{ errorMessage }}</span>
        </div>

        <form class="auth-form" @submit.prevent="handleSubmit">
          <SPasswordInput
            id="login-password"
            v-model="password"
            :label="messages.login.passwordLabel"
            :placeholder="messages.login.passwordPlaceholder"
            autocomplete="current-password"
            required
          />

          <SInput
            v-if="showTotp"
            id="login-totp"
            v-model="totpCode"
            :label="messages.login.totpLabel"
            :placeholder="messages.login.totpPlaceholder"
            :hint="messages.login.totpHint"
            inputmode="numeric"
            autocomplete="one-time-code"
            :maxlength="6"
            mono
          />

          <button type="button" class="totp-toggle-btn" @click="showTotp = !showTotp">
            {{ showTotp ? messages.login.totpToggleHide : messages.login.totpToggleShow }}
          </button>

          <SButton
            type="submit"
            variant="primary"
            size="lg"
            block
            :loading="submitting"
            :disabled="retryRemaining > 0"
          >
            <template v-if="retryRemaining > 0">
              {{ messages.login.lockedButton(retryRemaining) }}
            </template>
            <template v-else>
              {{ submitting ? messages.login.submitting : messages.login.submit }}
            </template>
          </SButton>
        </form>

        <div class="auth-footer">
          <span>{{ messages.login.footerLeft }}</span>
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
  max-width: 420px;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-md);
  padding: 28px 28px 24px;
}

.auth-header {
  text-align: center;
  margin-bottom: 22px;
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

.auth-alert {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 10px 12px;
  margin-bottom: 16px;
  border-radius: var(--radius-md);
  background: var(--color-danger-soft);
  border: 1px solid var(--color-danger-border);
  color: var(--color-danger-text);
  font-size: var(--text-sm);
}

.auth-form {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.totp-toggle-btn {
  align-self: flex-start;
  font-size: var(--text-xs);
  color: var(--color-brand-text);
  min-height: 32px;
}

.totp-toggle-btn:hover {
  text-decoration: underline;
}

.auth-footer {
  margin-top: 18px;
  padding-top: 14px;
  border-top: 1px solid var(--color-border-subtle);
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

@media (max-width: 767px) {
  .auth-card {
    padding: 22px 18px 20px;
  }
  .totp-toggle-btn {
    min-height: var(--touch-target);
  }
}
</style>
