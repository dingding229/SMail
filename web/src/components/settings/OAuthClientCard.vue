<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { ApiError, type OAuthClient, type OAuthClientInput } from '@/api/client';
import { SBadge, SButton, SDialog, SIcon, SInput, SPasswordInput, SSelect } from '@/components/ui';
import { useToastStore } from '@/stores/toast';

const props = defineProps<{
  client: OAuthClient;
  saving?: boolean;
  deleting?: boolean;
}>();

const emit = defineEmits<{
  save: [provider: 'gmail' | 'outlook', input: OAuthClientInput];
  delete: [provider: 'gmail' | 'outlook'];
}>();

const toastStore = useToastStore();

const PRESET_TENANTS = ['common', 'consumers', 'organizations'] as const;
const tenantOptions = [
  { label: 'common（个人 + 组织账户，推荐）', value: 'common' },
  { label: 'consumers（仅个人 Microsoft 账户）', value: 'consumers' },
  { label: 'organizations（仅工作或学校账户）', value: 'organizations' },
  { label: '自定义租户 ID（UUID）', value: 'custom' },
];

const clientId = ref('');
const clientSecret = ref('');
const tenantMode = ref<string>('common');
const customTenant = ref('');
const formError = ref('');
const confirmDeleteOpen = ref(false);

const isOutlook = computed(() => props.client.provider === 'outlook');
const isEnvReadonly = computed(() => props.client.source === 'env');
const isSettingsConfigured = computed(() => props.client.source === 'settings');

const providerTitle = computed(() =>
  isOutlook.value ? 'Microsoft / Outlook OAuth' : 'Google / Gmail OAuth',
);

const statusBadge = computed<{ label: string; variant: 'neutral' | 'success' | 'info' }>(() => {
  if (props.client.source === 'env') {
    return { label: '已配置（来自环境变量）', variant: 'info' };
  }
  if (props.client.source === 'settings' && props.client.configured) {
    return { label: '已配置（来自设置页）', variant: 'success' };
  }
  return { label: '未配置', variant: 'neutral' };
});

const deployDocAnchor = computed(() =>
  isOutlook.value ? '#microsoft-entra-idazure-应用注册' : '#google-cloud-console',
);

const setupSteps = computed(() =>
  isOutlook.value
    ? [
        '在 Microsoft Entra 管理中心进入「应用注册」→「新注册」，账户类型选含个人 Microsoft 账户（或按组织策略选择）。',
        '平台选择「Web」，将上方回调地址原样填入重定向 URI（不要选 SPA）。',
        '在「API 权限」中添加 Exchange Online 委托权限：IMAP.AccessAsUser.All、SMTP.Send、offline_access。',
        '在「证书和机密」中新建客户端密码，复制其「值」作为 Client Secret 填入下方。',
      ]
    : [
        '在 Google Cloud Console 配置 OAuth 同意屏幕（个人自用可将受众设为外部并添加自己为测试用户）。',
        '创建「Web 应用」OAuth 客户端，将上方回调地址原样填入「已获授权的重定向 URI」。',
        '在数据访问范围中添加 https://mail.google.com/（同时自动申请 openid、email）。',
        '将生成的客户端 ID 与客户端密钥填入下方；个人长期使用也可继续选择应用专用密码。',
      ],
);

function syncFromProp(c: OAuthClient): void {
  clientId.value = c.clientId ?? '';
  clientSecret.value = '';
  formError.value = '';
  if (c.provider === 'outlook') {
    const t = (c.tenant || 'common').trim();
    if ((PRESET_TENANTS as readonly string[]).includes(t)) {
      tenantMode.value = t;
      customTenant.value = '';
    } else {
      tenantMode.value = 'custom';
      customTenant.value = t;
    }
  }
}

watch(
  () => props.client,
  (next) => {
    syncFromProp(next);
  },
  { immediate: true, deep: true },
);

async function copyRedirectUri(): Promise<void> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(props.client.redirectUri);
    }
    toastStore.show('已复制回调地址', 'success');
  } catch {
    toastStore.show('复制失败，请手动选中复制', 'warning');
  }
}

function handleSubmit(): void {
  if (isEnvReadonly.value) return;
  formError.value = '';

  const trimmedId = clientId.value.trim();
  const trimmedSecret = clientSecret.value.trim();

  if (!trimmedId) {
    formError.value = '请填写 Client ID';
    return;
  }
  if (!props.client.hasSecret && !trimmedSecret) {
    formError.value = '首次保存必须填写 Client Secret';
    return;
  }

  const payload: OAuthClientInput = {
    clientId: trimmedId,
  };
  // Secret 留空时不发送 clientSecret 字段，由后端保留已保存的加密密钥
  if (trimmedSecret.length > 0) {
    payload.clientSecret = trimmedSecret;
  }
  if (isOutlook.value) {
    const resolvedTenant =
      tenantMode.value === 'custom' ? customTenant.value.trim() : tenantMode.value;
    if (!resolvedTenant) {
      formError.value = '请填写自定义租户 ID';
      return;
    }
    payload.tenant = resolvedTenant;
  }

  emit('save', props.client.provider, payload);
}

function confirmDelete(): void {
  confirmDeleteOpen.value = false;
  emit('delete', props.client.provider);
}

function setExternalError(err: unknown): void {
  formError.value = err instanceof ApiError ? err.message : '操作失败，请稍后重试';
}

defineExpose({ setExternalError });
</script>

<template>
  <article
    :id="`oauth-${client.provider}`"
    class="oauth-client-card"
    :data-testid="`oauth-card-${client.provider}`"
  >
    <div class="oauth-head">
      <h3 class="oauth-title">{{ providerTitle }}</h3>
      <SBadge :variant="statusBadge.variant" :data-testid="`oauth-status-${client.provider}`">
        {{ statusBadge.label }}
      </SBadge>
    </div>

    <!-- 回调地址 -->
    <div class="redirect-box">
      <div class="redirect-label">回调地址（Redirect URI）</div>
      <div class="redirect-row">
        <code class="redirect-uri mono">{{ client.redirectUri }}</code>
        <SButton type="button" variant="secondary" size="sm" @click="copyRedirectUri">
          复制
        </SButton>
      </div>
      <p class="redirect-hint">
        请在 {{ isOutlook ? 'Microsoft Entra' : 'Google Cloud' }} 应用注册中原样填写此回调地址。
      </p>
    </div>

    <!-- 环境变量配置：只读模式 -->
    <div v-if="isEnvReadonly" class="env-readonly" data-testid="oauth-env-readonly">
      <div class="readonly-field">
        <span class="readonly-key">Client ID</span>
        <code class="mono readonly-val">{{ client.clientId }}</code>
      </div>
      <div v-if="isOutlook && client.tenant" class="readonly-field">
        <span class="readonly-key">Tenant</span>
        <code class="mono readonly-val">{{ client.tenant }}</code>
      </div>
      <p class="env-note">
        <SIcon name="alert" :size="15" />
        <span>当前由环境变量配置，界面为只读。如需更改，请修改环境变量后重启服务。</span>
      </p>
    </div>

    <!-- 界面可编辑表单 -->
    <form v-else class="oauth-form" @submit.prevent="handleSubmit">
      <div v-if="formError" class="err-box" role="alert">
        <SIcon name="alert" :size="15" />
        <span>{{ formError }}</span>
      </div>

      <SInput
        :id="`oauth-${client.provider}-client-id`"
        v-model="clientId"
        label="Client ID"
        placeholder="请输入应用客户端 ID"
        mono
        required
      />

      <SPasswordInput
        :id="`oauth-${client.provider}-client-secret`"
        v-model="clientSecret"
        label="Client Secret"
        :placeholder="client.hasSecret ? '已保存，留空则不修改' : '请输入客户端密钥'"
        :hint="client.hasSecret ? '已加密保存，留空则保持原密钥不变' : undefined"
        autocomplete="new-password"
      />

      <template v-if="isOutlook">
        <SSelect
          :id="`oauth-${client.provider}-tenant`"
          v-model="tenantMode"
          label="Tenant（租户类型）"
          :options="tenantOptions"
        />
        <SInput
          v-if="tenantMode === 'custom'"
          :id="`oauth-${client.provider}-tenant-custom`"
          v-model="customTenant"
          label="自定义租户 ID"
          placeholder="例如：xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
          mono
          required
        />
      </template>

      <div class="oauth-actions">
        <SButton
          type="submit"
          variant="primary"
          size="sm"
          :loading="saving"
          :data-testid="`oauth-save-${client.provider}`"
        >
          保存配置
        </SButton>
        <SButton
          v-if="isSettingsConfigured"
          type="button"
          variant="danger-soft"
          size="sm"
          :loading="deleting"
          :data-testid="`oauth-delete-${client.provider}`"
          @click="confirmDeleteOpen = true"
        >
          删除配置
        </SButton>
      </div>
    </form>

    <!-- 注册要点 -->
    <div class="steps-box">
      <div class="steps-title">配置要点</div>
      <ol class="steps-list">
        <li v-for="(step, idx) in setupSteps" :key="idx">{{ step }}</li>
      </ol>
      <p class="steps-doc">
        完整图文步骤请查阅部署文档 <code>docs/DEPLOY.md</code>（{{ deployDocAnchor }}）。
      </p>
    </div>

    <SDialog
      :open="confirmDeleteOpen"
      :title="`删除 ${providerTitle} 配置`"
      @close="confirmDeleteOpen = false"
    >
      <p class="confirm-text">
        删除后，已授权的邮箱账户会继续保留，但在现有令牌失效后将变为认证异常，需要重新配置并重新授权。确定要删除吗？
      </p>
      <template #footer>
        <SButton type="button" variant="ghost" @click="confirmDeleteOpen = false">取消</SButton>
        <SButton
          type="button"
          variant="danger"
          :data-testid="`oauth-confirm-delete-${client.provider}`"
          @click="confirmDelete"
        >
          确认删除
        </SButton>
      </template>
    </SDialog>
  </article>
</template>

<style scoped>
.oauth-client-card {
  padding: 18px 20px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.oauth-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.oauth-title {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--weight-semibold);
  color: var(--color-text-primary);
}

.redirect-box {
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-subtle);
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.redirect-label {
  font-size: var(--text-xs);
  font-weight: var(--weight-medium);
  color: var(--color-text-secondary);
}

.redirect-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.redirect-uri {
  flex: 1;
  min-width: 0;
  font-size: var(--text-xs);
  color: var(--color-text-primary);
  word-break: break-all;
  padding: 6px 8px;
  border-radius: var(--radius-sm);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
}

.redirect-hint {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.env-readonly {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border-radius: var(--radius-md);
  background: var(--color-info-soft);
  border: 1px solid var(--color-info-border);
}

.readonly-field {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  font-size: var(--text-xs);
}

.readonly-key {
  font-weight: var(--weight-semibold);
  color: var(--color-text-secondary);
  min-width: 72px;
}

.readonly-val {
  color: var(--color-text-primary);
  word-break: break-all;
}

.env-note {
  margin: 0;
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: var(--text-xs);
  color: var(--color-info-text);
}

.oauth-form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.err-box {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  border-radius: var(--radius-md);
  background: var(--color-danger-soft);
  border: 1px solid var(--color-danger-border);
  color: var(--color-danger-text);
  font-size: var(--text-xs);
}

.oauth-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.steps-box {
  padding-top: 10px;
  border-top: 1px solid var(--color-border-subtle);
}

.steps-title {
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
  color: var(--color-text-secondary);
  margin-bottom: 6px;
}

.steps-list {
  margin: 0;
  padding-left: 18px;
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: var(--leading-normal);
}

.steps-doc {
  margin: 8px 0 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.confirm-text {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: var(--leading-normal);
}
</style>
