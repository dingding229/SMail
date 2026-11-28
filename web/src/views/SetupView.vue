<script setup lang="ts">
import { reactive, ref } from 'vue';
import { useRouter } from 'vue-router';
import { ApiError } from '@/api/client';
import { SButton, SIcon, SInput, SPasswordInput } from '@/components/ui';
import { messages } from '@/i18n/zh-CN';
import { useAuthStore } from '@/stores/auth';
import { useToastStore } from '@/stores/toast';

const USERNAME_RE = /^[A-Za-z0-9._-]{3,32}$/;
const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

const router = useRouter();
const authStore = useAuthStore();
const toastStore = useToastStore();

const installKey = ref('');
const username = ref('');
const password = ref('');
const confirmPassword = ref('');
const email = ref('');
const submitting = ref(false);
const errorMessage = ref('');

const fieldErrors = reactive({
  installKey: '',
  username: '',
  password: '',
  confirmPassword: '',
  email: '',
});

function clearFieldErrors(): void {
  fieldErrors.installKey = '';
  fieldErrors.username = '';
  fieldErrors.password = '';
  fieldErrors.confirmPassword = '';
  fieldErrors.email = '';
}

function validate(): boolean {
  clearFieldErrors();
  let ok = true;

  if (!installKey.value.trim()) {
    fieldErrors.installKey = '请输入安装 Key';
    ok = false;
  }
  if (!USERNAME_RE.test(username.value.trim())) {
    fieldErrors.username = '用户名需为 3–32 位字母、数字或 . _ -';
    ok = false;
  }
  if (password.value.length < 8) {
    fieldErrors.password = messages.setup.passwordTooShort;
    ok = false;
  }
  if (password.value !== confirmPassword.value) {
    fieldErrors.confirmPassword = messages.setup.passwordMismatch;
    ok = false;
  }
  if (!EMAIL_RE.test(email.value.trim())) {
    fieldErrors.email = '请输入有效的找回邮箱地址';
    ok = false;
  }
  return ok;
}

async function handleSubmit(): Promise<void> {
  errorMessage.value = '';
  if (!validate()) return;

  submitting.value = true;
  try {
    await authStore.setup({
      installKey: installKey.value.trim(),
      username: username.value.trim(),
      password: password.value,
      email: email.value.trim(),
    });
    toastStore.show(messages.setup.successToast, 'success');
    await router.replace('/inbox');
  } catch (err) {
    if (err instanceof ApiError) {
      if (err.code === 'install_key_invalid') {
        fieldErrors.installKey = err.message || '安装 Key 无效';
      } else if (err.details) {
        const d = err.details as Record<string, unknown>;
        if (typeof d.installKey === 'string') fieldErrors.installKey = d.installKey;
        if (typeof d.username === 'string') fieldErrors.username = d.username;
        if (typeof d.password === 'string') fieldErrors.password = d.password;
        if (typeof d.email === 'string') fieldErrors.email = d.email;
      }
      errorMessage.value = err.message;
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
      <section class="auth-card" data-testid="setup-card">
        <div class="auth-header">
          <div class="auth-logo-lg" aria-hidden="true">
            <SIcon name="shield" :size="24" />
          </div>
          <h1>{{ messages.setup.title }}</h1>
          <p>首次启动需凭安装 Key 创建管理员账号与找回邮箱</p>
        </div>

        <div class="setup-tip" role="note" data-testid="setup-install-key-tip">
          安装 Key 在首次启动时生成，可通过 <code>docker logs smail</code> 或数据卷中的
          <code>install-key.txt</code> 查看。
        </div>

        <div v-if="errorMessage" class="auth-alert" role="alert" data-testid="setup-error">
          <SIcon name="alert" :size="16" />
          <span>{{ errorMessage }}</span>
        </div>

        <form class="auth-form" novalidate @submit.prevent="handleSubmit">
          <SInput
            id="setup-install-key"
            v-model="installKey"
            label="安装 Key"
            placeholder="粘贴首次启动生成的一次性安装 Key"
            :error="fieldErrors.installKey"
            autocomplete="off"
            mono
            required
          />

          <SInput
            id="setup-username"
            v-model="username"
            label="用户名"
            placeholder="3–32 位字母、数字、. _ -"
            :error="fieldErrors.username"
            autocomplete="username"
            required
          />

          <SPasswordInput
            id="setup-password"
            v-model="password"
            :label="messages.setup.passwordLabel"
            :placeholder="messages.setup.passwordPlaceholder"
            :hint="fieldErrors.password ? '' : messages.setup.hint"
            :error="fieldErrors.password"
            autocomplete="new-password"
            required
          />

          <SPasswordInput
            id="setup-confirm"
            v-model="confirmPassword"
            :label="messages.setup.confirmLabel"
            :placeholder="messages.setup.confirmPlaceholder"
            :error="fieldErrors.confirmPassword"
            autocomplete="new-password"
            required
          />

          <SInput
            id="setup-email"
            v-model="email"
            label="找回邮箱"
            type="email"
            placeholder="用于接收重置密码验证码，如 you@example.com"
            :error="fieldErrors.email"
            autocomplete="email"
            required
          />

          <SButton
            type="submit"
            variant="primary"
            size="lg"
            block
            :loading="submitting"
            data-testid="setup-submit-btn"
          >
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
  max-width: 440px;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-md);
  padding: 28px 28px 24px;
}

.auth-header {
  text-align: center;
  margin-bottom: 18px;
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

.setup-tip {
  padding: 10px 12px;
  margin-bottom: 16px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-subtle);
  font-size: var(--text-xs);
  line-height: 1.6;
  color: var(--color-text-secondary);
}

.setup-tip code {
  padding: 1px 5px;
  border-radius: var(--radius-xs);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  font-family: var(--font-mono);
  font-size: 11px;
  color: var(--color-text-primary);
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
  gap: 14px;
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
