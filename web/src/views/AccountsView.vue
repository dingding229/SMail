<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { ApiError, type Account } from '@/api/client';
import AccountEditDialog from '@/components/accounts/AccountEditDialog.vue';
import AccountWizardDialog from '@/components/accounts/AccountWizardDialog.vue';
import AppShell from '@/components/layout/AppShell.vue';
import { SAvatar, SBadge, SButton, SDialog, SEmptyState, SIcon, SSkeleton } from '@/components/ui';
import { messages } from '@/i18n/zh-CN';
import { useAccountsStore } from '@/stores/accounts';
import { useFoldersStore } from '@/stores/folders';
import { useToastStore } from '@/stores/toast';
import {
  buildOAuthStartUrl,
  parseOAuthCallback,
  resolveOAuthProvider,
  stripOAuthQuery,
  type OAuthCallbackInfo,
} from '@/utils/oauth';

const route = useRoute();
const router = useRouter();
const accountsStore = useAccountsStore();
const foldersStore = useFoldersStore();
const toastStore = useToastStore();

const wizardOpen = ref(false);
const editingAccount = ref<Account | null>(null);
const deletingAccount = ref<Account | null>(null);
const syncingId = ref<string | null>(null);
const deleting = ref(false);
const oauthNotice = ref<OAuthCallbackInfo | null>(null);

function needsOAuthReauth(acc: Account): boolean {
  return (
    acc.authType === 'oauth2' && (acc.status === 'auth_error' || acc.status === 'needs_reauth')
  );
}

function handleReauthorize(acc: Account): void {
  const provider = resolveOAuthProvider(acc.providerId, acc.email);
  window.location.assign(buildOAuthStartUrl(provider, acc.id));
}

function statusVariant(
  status: Account['status'],
): 'success' | 'info' | 'warning' | 'danger' | 'neutral' {
  if (status === 'ok') return 'success';
  if (status === 'syncing') return 'info';
  if (status === 'needs_reauth') return 'warning';
  if (status === 'auth_error' || status === 'connect_error') return 'danger';
  return 'neutral';
}

function statusLabel(status: Account['status']): string {
  return messages.accounts.statusMap[status] ?? status;
}

async function handleSync(acc: Account): Promise<void> {
  syncingId.value = acc.id;
  try {
    await accountsStore.syncAccount(acc.id);
    toastStore.show(messages.accounts.syncTriggered, 'info');
  } catch (err) {
    toastStore.show(err instanceof ApiError ? err.message : messages.common.unknownError, 'danger');
  } finally {
    syncingId.value = null;
  }
}

async function confirmDelete(): Promise<void> {
  if (!deletingAccount.value) return;
  deleting.value = true;
  try {
    await accountsStore.deleteAccount(deletingAccount.value.id);
    deletingAccount.value = null;
    toastStore.show(messages.accounts.deleteSuccess, 'success');
    void foldersStore.fetchFolders(true);
  } catch (err) {
    toastStore.show(err instanceof ApiError ? err.message : messages.common.unknownError, 'danger');
  } finally {
    deleting.value = false;
  }
}

onMounted(async () => {
  const cb = parseOAuthCallback(route.query);
  if (cb) {
    oauthNotice.value = cb;
    toastStore.show(cb.message, cb.status === 'success' ? 'success' : 'danger', 6000);
    await router.replace({ path: route.path, query: stripOAuthQuery(route.query) });
    if (cb.status === 'success') {
      void foldersStore.fetchFolders(true);
    }
  }
  await accountsStore.fetchAccounts(true);
  if (route.query.wizard === '1') {
    wizardOpen.value = true;
  }
});
</script>

<template>
  <AppShell :title="messages.accounts.title">
    <template #topbar-right>
      <SButton variant="primary" size="sm" data-testid="add-account-btn" @click="wizardOpen = true">
        + {{ messages.accounts.addBtn }}
      </SButton>
    </template>

    <div class="accounts-wrap">
      <p class="accounts-intro">{{ messages.accounts.intro }}</p>

      <div
        v-if="oauthNotice"
        :class="[
          'oauth-banner',
          oauthNotice.status === 'success' ? 'oauth-banner--success' : 'oauth-banner--danger',
        ]"
        data-testid="oauth-callback-banner"
        role="status"
      >
        <SIcon :name="oauthNotice.status === 'success' ? 'check' : 'alert'" :size="16" />
        <span>{{ oauthNotice.message }}</span>
        <button
          type="button"
          class="oauth-banner__close"
          aria-label="关闭提示"
          @click="oauthNotice = null"
        >
          ×
        </button>
      </div>

      <div v-if="accountsStore.loading && accountsStore.items.length === 0" class="skeleton-list">
        <SSkeleton v-for="i in 3" :key="i" height="76px" radius="var(--radius-lg)" />
      </div>

      <SEmptyState
        v-else-if="accountsStore.items.length === 0"
        icon="users"
        :title="messages.accounts.emptyTitle"
        :description="messages.accounts.emptyDesc"
      >
        <template #action>
          <SButton variant="primary" @click="wizardOpen = true">
            + {{ messages.accounts.addBtn }}
          </SButton>
        </template>
      </SEmptyState>

      <section v-else class="account-list" aria-label="已连接邮箱账户">
        <article
          v-for="acc in accountsStore.items"
          :key="acc.id"
          class="account-card"
          :style="{ '--acc-color': acc.color || 'var(--acc-cobalt)' }"
          :data-testid="`account-card-${acc.email}`"
        >
          <div class="account-main">
            <div class="account-id">
              <SAvatar :name="acc.label || acc.email" :color="acc.color || 'var(--acc-cobalt)'" />
              <div class="account-meta">
                <div class="account-title">
                  <span>{{ acc.label || acc.email }}</span>
                  <SBadge :variant="statusVariant(acc.status)">
                    {{ statusLabel(acc.status) }}
                  </SBadge>
                </div>
                <div class="account-sub">
                  <span class="mono">{{ acc.email }}</span>
                  <span v-if="acc.imap?.host">·</span>
                  <span v-if="acc.imap?.host" class="mono">
                    {{ acc.imap.host }}:{{ acc.imap.port }}
                  </span>
                </div>
              </div>
            </div>

            <div class="account-actions">
              <SButton
                v-if="needsOAuthReauth(acc)"
                variant="primary"
                size="sm"
                data-testid="reauth-btn"
                @click="handleReauthorize(acc)"
              >
                重新授权
              </SButton>
              <SButton
                variant="secondary"
                size="sm"
                :loading="syncingId === acc.id"
                @click="handleSync(acc)"
              >
                {{ messages.accounts.syncNow }}
              </SButton>
              <SButton variant="ghost" size="sm" @click="editingAccount = acc">
                {{ messages.accounts.edit }}
              </SButton>
              <SButton variant="danger-soft" size="sm" @click="deletingAccount = acc">
                {{ messages.accounts.delete }}
              </SButton>
            </div>
          </div>

          <div v-if="acc.lastError" class="account-err" role="alert">
            <SIcon name="alert" :size="15" />
            <span>{{ acc.lastError }}</span>
          </div>
        </article>
      </section>
    </div>

    <AccountWizardDialog
      :open="wizardOpen"
      @close="wizardOpen = false"
      @created="foldersStore.fetchFolders(true)"
    />

    <AccountEditDialog
      :account="editingAccount"
      @close="editingAccount = null"
      @saved="accountsStore.fetchAccounts(true)"
    />

    <SDialog
      :open="Boolean(deletingAccount)"
      :title="messages.accounts.deleteTitle"
      @close="deletingAccount = null"
    >
      <p class="delete-msg">
        确定要删除账户 <strong>{{ deletingAccount?.label || deletingAccount?.email }}</strong> 吗？
      </p>
      <p class="delete-note">{{ messages.accounts.deleteWarning }}</p>
      <template #footer>
        <SButton variant="ghost" @click="deletingAccount = null">
          {{ messages.common.cancel }}
        </SButton>
        <SButton variant="danger" :loading="deleting" @click="confirmDelete">
          {{ messages.accounts.delete }}
        </SButton>
      </template>
    </SDialog>
  </AppShell>
</template>

<style scoped>
.accounts-wrap {
  width: 100%;
  max-width: 980px;
  margin: 0 auto;
  padding: 20px 20px 48px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.accounts-intro {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.oauth-banner {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 14px;
  border-radius: var(--radius-md);
  font-size: var(--text-sm);
}

.oauth-banner--success {
  background: var(--color-success-soft);
  border: 1px solid var(--color-success-border);
  color: var(--color-success-text);
}

.oauth-banner--danger {
  background: var(--color-danger-soft);
  border: 1px solid var(--color-danger-border);
  color: var(--color-danger-text);
}

.oauth-banner__close {
  margin-left: auto;
  padding: 0 6px;
  font-size: 16px;
  color: inherit;
}

.skeleton-list,
.account-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.account-card {
  position: relative;
  overflow: hidden;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  padding: 16px 18px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.account-card::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0;
  bottom: 0;
  width: 4px;
  background: var(--acc-color, var(--color-brand));
}

.account-main {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.account-id {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}

.account-meta {
  min-width: 0;
}

.account-title {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-weight: var(--weight-semibold);
  font-size: var(--text-md);
}

.account-sub {
  margin-top: 2px;
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.account-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.account-err {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 8px 10px;
  border-radius: var(--radius-md);
  background: var(--color-danger-soft);
  border: 1px solid var(--color-danger-border);
  color: var(--color-danger-text);
  font-size: var(--text-xs);
}

.delete-msg {
  margin: 0 0 8px;
  font-size: var(--text-base);
}

.delete-note {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

@media (max-width: 767px) {
  .accounts-wrap {
    padding: 14px 12px 24px;
  }
}
</style>
