<script setup lang="ts">
import { ref } from 'vue';
import { useRouter } from 'vue-router';
import { ApiError } from '@/api/client';
import { SButton, SIcon, SPasswordInput } from '@/components/ui';
import { messages } from '@/i18n/zh-CN';
import { useAuthStore } from '@/stores/auth';
import { useToastStore } from '@/stores/toast';

const router = useRouter();
const authStore = useAuthStore();
const toastStore = useToastStore();

const password = ref('');
const confirmPassword = ref('');
const submitting = ref(false);
const errorMessage = ref('');

async function handleSubmit(): Promise<void> {
  errorMessage.value = '';
  if (password.value.length < 8) {
    errorMessage.value = messages.setup.passwordTooShort;
    return;
  }
  if (password.value !== confirmPassword.value) {
    errorMessage.value = messages.setup.passwordMismatch;
    return;
  }

  submitting.value = true;
  try {
    await authStore.setup(password.value);
    toastStore.show(messages.setup.successToast, 'success');
    await router.replace('/inbox');
  } catch (err) {
    errorMessage.value = err instanceof ApiError ? err.message : messages.common.unknownError;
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
            <SIcon name="shield" :size="24" />
          </div>
          <h1>{{ messages.setup.title }}</h1>
          <p>{{ messages.setup.subtitle }}</p>
        </div>

        <div v-if="errorMessage" class="auth-alert" role="alert">
          <SIcon name="alert" :size="16" />
          <span>{{ errorMessage }}</span>
        </div>

        <form class="auth-form" @submit.prevent="handleSubmit">
          <SPasswordInput
            id="setup-password"
            v-model="password"
            :label="messages.setup.passwordLabel"
            :placeholder="messages.setup.passwordPlaceholder"
            :hint="messages.setup.hint"
            autocomplete="new-password"
            required
          />

          <SPasswordInput
            id="setup-confirm"
            v-model="confirmPassword"
            :label="messages.setup.confirmLabel"
            :placeholder="messages.setup.confirmPlaceholder"
            autocomplete="new-password"
            required
          />

          <SButton type="submit" variant="primary" size="lg" block :loading="submitting">
            {{ submitting ? messages.setup.submitting : messages.setup.submit }}
          </SButton>
        </form>

        <div class="auth-footer">
          <span>{{ messages.setup.footerLeft }}</span>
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
  align-items: center;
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
}
</style>
