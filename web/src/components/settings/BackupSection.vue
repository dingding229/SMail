<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue';
import { useRouter } from 'vue-router';
import {
  ApiError,
  authApi,
  backupsApi,
  backupSettingsApi,
  isCurrentPasswordInvalid,
  type BackupInfo,
  type BackupSettings,
} from '@/api/client';
import {
  SBadge,
  SButton,
  SDialog,
  SIcon,
  SPasswordInput,
  SSegmented,
  SSwitch,
} from '@/components/ui';
import { useAuthStore } from '@/stores/auth';
import { usePreferencesStore } from '@/stores/preferences';
import { useToastStore } from '@/stores/toast';
import { formatFileSize, formatFullDateTime, formatUtcScheduleToLocal } from '@/utils/date';
import { messages } from '@/i18n/zh-CN';

const router = useRouter();
const authStore = useAuthStore();
const preferencesStore = usePreferencesStore();
const toastStore = useToastStore();

const isEn = computed(() => preferencesStore.language === 'en');
const invalidPasswordText = computed(() =>
  isEn.value ? 'Current password is incorrect' : messages.settings.currentPasswordInvalid,
);

const settings = ref<BackupSettings | null>(null);
const backups = ref<BackupInfo[]>([]);
const loading = ref(false);

// ---------- 备份口令 ----------
const changingPassphrase = ref(false);
const passphrase = ref('');
const passphraseConfirm = ref('');
const passphraseCurrentPwd = ref('');
const passphraseError = ref('');
const passphrasePasswordError = ref('');
const savingPassphrase = ref(false);

// ---------- 立即备份 / 列表 ----------
const creatingBackup = ref(false);
const downloadingName = ref<string | null>(null);
const deletingBackup = ref<BackupInfo | null>(null);
const deletingBusy = ref(false);

// ---------- 定时备份 ----------
const scheduleEnabled = ref(false);
const scheduleInterval = ref<'daily' | 'weekly'>('daily');
const scheduleTime = ref('03:00');
const scheduleKeep = ref(7);
const savingSchedule = ref(false);

const intervalOptions: { label: string; value: 'daily' | 'weekly' }[] = [
  { label: '每天', value: 'daily' },
  { label: '每周（周一）', value: 'weekly' },
];

// ---------- 恢复 ----------
const restoreFile = ref<File | null>(null);
const restorePassphrase = ref('');
const restoreCurrentPwd = ref('');
const restoreConfirmOpen = ref(false);
const restoring = ref(false);
const restoreProgress = ref(0);
const restoreError = ref('');
const restoreConfirmError = ref('');
const restorePasswordError = ref('');
const restoreRetryPassword = ref(false);
const restarting = ref(false);
const preRestoreBackupName = ref('');

let restartPollTimer: number | null = null;

const passphraseSet = computed(() => Boolean(settings.value?.passphraseSet));
const localScheduleHint = computed(() =>
  formatUtcScheduleToLocal(scheduleTime.value, scheduleInterval.value),
);

function sourceLabel(source: BackupInfo['source']): {
  text: string;
  variant: 'neutral' | 'info' | 'warning';
} {
  if (source === 'scheduled') return { text: isEn.value ? 'Scheduled' : '定时', variant: 'info' };
  if (source === 'pre-restore')
    return { text: isEn.value ? 'Pre-restore' : '恢复前备份', variant: 'warning' };
  return { text: isEn.value ? 'Manual' : '手动', variant: 'neutral' };
}

function syncFromSettings(s: BackupSettings): void {
  settings.value = s;
  scheduleEnabled.value = Boolean(s.schedule?.enabled);
  scheduleInterval.value = s.schedule?.interval === 'weekly' ? 'weekly' : 'daily';
  scheduleTime.value = s.schedule?.time || '03:00';
  scheduleKeep.value = s.schedule?.keep ?? 7;
}

async function loadAll(): Promise<void> {
  loading.value = true;
  try {
    const [s, list] = await Promise.all([
      backupSettingsApi.get(),
      backupsApi.list().catch(() => [] as BackupInfo[]),
    ]);
    syncFromSettings(s);
    backups.value = Array.isArray(list) ? list : [];
  } catch (err) {
    toastStore.show(err instanceof ApiError ? err.message : '加载备份设置失败', 'danger');
  } finally {
    loading.value = false;
  }
}

async function handleSavePassphrase(): Promise<void> {
  passphraseError.value = '';
  passphrasePasswordError.value = '';
  if (passphrase.value.length < 12) {
    passphraseError.value = isEn.value
      ? 'Passphrase must be at least 12 characters'
      : '备份口令至少需要 12 个字符';
    return;
  }
  if (passphrase.value !== passphraseConfirm.value) {
    passphraseError.value = isEn.value ? 'Passphrases do not match' : '两次输入的备份口令不一致';
    return;
  }
  if (!passphraseCurrentPwd.value) {
    passphraseError.value = isEn.value ? 'Current password is required' : '请输入当前主密码';
    return;
  }

  savingPassphrase.value = true;
  try {
    const updated = await backupSettingsApi.update({
      passphrase: passphrase.value,
      currentPassword: passphraseCurrentPwd.value,
    });
    syncFromSettings(updated);
    passphrase.value = '';
    passphraseConfirm.value = '';
    passphraseCurrentPwd.value = '';
    changingPassphrase.value = false;
    toastStore.show(isEn.value ? 'Backup passphrase saved' : '备份口令已设置', 'success');
  } catch (err) {
    if (isCurrentPasswordInvalid(err)) {
      passphrasePasswordError.value = invalidPasswordText.value;
    } else {
      passphraseError.value = err instanceof ApiError ? err.message : '设置备份口令失败';
    }
  } finally {
    savingPassphrase.value = false;
  }
}

async function handleCreateBackup(): Promise<void> {
  if (!passphraseSet.value || creatingBackup.value) return;
  creatingBackup.value = true;
  try {
    const created = await backupsApi.create();
    backups.value = [created, ...backups.value.filter((b) => b.name !== created.name)];
    if (settings.value) {
      settings.value = { ...settings.value, lastBackup: created, lastError: '' };
    }
    toastStore.show(isEn.value ? 'Backup created' : '已生成加密备份', 'success');
  } catch (err) {
    toastStore.show(err instanceof ApiError ? err.message : '立即备份失败', 'danger');
  } finally {
    creatingBackup.value = false;
  }
}

async function handleDownloadBackup(item: BackupInfo): Promise<void> {
  downloadingName.value = item.name;
  try {
    const blob = await backupsApi.download(item.name);
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = item.name;
    document.body.appendChild(a);
    a.click();
    a.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  } catch (err) {
    toastStore.show(err instanceof ApiError ? err.message : '下载备份失败', 'danger');
  } finally {
    downloadingName.value = null;
  }
}

async function handleConfirmDelete(): Promise<void> {
  if (!deletingBackup.value) return;
  deletingBusy.value = true;
  try {
    const targetName = deletingBackup.value.name;
    await backupsApi.remove(targetName);
    backups.value = backups.value.filter((b) => b.name !== targetName);
    deletingBackup.value = null;
    toastStore.show(isEn.value ? 'Backup deleted' : '已删除备份文件', 'info');
  } catch (err) {
    toastStore.show(err instanceof ApiError ? err.message : '删除备份失败', 'danger');
  } finally {
    deletingBusy.value = false;
  }
}

async function handleSaveSchedule(): Promise<void> {
  savingSchedule.value = true;
  try {
    const updated = await backupSettingsApi.update({
      schedule: {
        enabled: scheduleEnabled.value,
        interval: scheduleInterval.value,
        time: scheduleTime.value,
        keep: Math.max(1, Math.min(365, Number(scheduleKeep.value) || 7)),
      },
    });
    syncFromSettings(updated);
    toastStore.show(isEn.value ? 'Backup schedule saved' : '定时备份计划已保存', 'success');
  } catch (err) {
    toastStore.show(err instanceof ApiError ? err.message : '保存定时备份失败', 'danger');
  } finally {
    savingSchedule.value = false;
  }
}

function onRestoreFileChange(e: Event): void {
  const input = e.target as HTMLInputElement;
  restoreFile.value = input.files?.[0] ?? null;
  restoreError.value = '';
}

function openRestoreConfirm(): void {
  restoreError.value = '';
  if (!restoreFile.value) {
    restoreError.value = isEn.value
      ? 'Please choose a .smailbak file'
      : '请先选择 .smailbak 备份文件';
    return;
  }
  if (!restorePassphrase.value) {
    restoreError.value = isEn.value ? 'Backup passphrase is required' : '请输入备份口令';
    return;
  }
  if (!restoreCurrentPwd.value) {
    restoreError.value = isEn.value ? 'Current password is required' : '请输入当前主密码';
    return;
  }
  restoreConfirmError.value = '';
  restorePasswordError.value = '';
  restoreRetryPassword.value = false;
  restoreConfirmOpen.value = true;
}

function closeRestoreConfirm(): void {
  if (!restoring.value) restoreConfirmOpen.value = false;
}

function stopRestartPolling(): void {
  if (restartPollTimer !== null) {
    window.clearInterval(restartPollTimer);
    restartPollTimer = null;
  }
}

function startRestartPolling(): void {
  stopRestartPolling();
  restartPollTimer = window.setInterval(async () => {
    try {
      await authApi.getSetupStatus();
      stopRestartPolling();
      toastStore.show(
        isEn.value ? 'Service restarted, please sign in again' : '服务已重启，请重新登录',
        'success',
      );
      await router.replace('/login');
    } catch {
      // 重启中连接暂不可用，继续等待
    }
  }, 2000);
}

async function handleConfirmRestore(): Promise<void> {
  if (!restoreFile.value || restoring.value) return;
  restoreConfirmError.value = '';
  restorePasswordError.value = '';
  if (!restoreCurrentPwd.value) {
    restorePasswordError.value = isEn.value ? 'Current password is required' : '请输入当前主密码';
    return;
  }
  restoring.value = true;
  restoreProgress.value = 0;
  try {
    const res = await backupsApi.restore(
      {
        currentPassword: restoreCurrentPwd.value,
        passphrase: restorePassphrase.value,
        file: restoreFile.value,
      },
      (pct) => {
        restoreProgress.value = pct;
      },
    );
    restoreConfirmOpen.value = false;
    preRestoreBackupName.value = res.preRestoreBackup?.name || '';
    restarting.value = true;
    authStore.clearSession();
    startRestartPolling();
  } catch (err) {
    if (isCurrentPasswordInvalid(err)) {
      restoreRetryPassword.value = true;
      restorePasswordError.value = invalidPasswordText.value;
      void nextTick(() => document.getElementById('backup-restore-retry-password')?.focus());
    } else {
      restoreConfirmError.value = err instanceof ApiError ? err.message : '恢复备份失败';
    }
  } finally {
    restoring.value = false;
  }
}

onMounted(() => {
  void loadAll();
});

onBeforeUnmount(() => {
  stopRestartPolling();
});
</script>

<template>
  <div class="backup-stack" data-testid="settings-section-backup">
    <!-- 重启等待遮罩状态 -->
    <section
      v-if="restarting"
      class="card restart-card"
      role="status"
      data-testid="backup-restarting"
    >
      <div class="restart-body">
        <SIcon name="refresh" :size="28" class="spin-icon" />
        <h2 class="card-title">{{ isEn ? 'Restarting service…' : '正在重启服务…' }}</h2>
        <p class="restart-desc">
          {{
            isEn
              ? 'Backup restore accepted. Waiting for SMail to come back online, then redirecting to sign in.'
              : '恢复请求已受理，服务正在重启并应用数据。恢复可用后将自动跳转至登录页。'
          }}
        </p>
        <p v-if="preRestoreBackupName" class="mono restart-meta">
          恢复前自动备份：{{ preRestoreBackupName }}
        </p>
      </div>
    </section>

    <template v-else>
      <!-- 1. 备份口令 -->
      <section class="card" aria-label="备份口令">
        <div class="card-header">
          <h2 class="card-title">{{ isEn ? 'Backup Passphrase' : '备份加密口令' }}</h2>
          <p class="card-subtitle">
            {{
              isEn
                ? 'All backups are encrypted with this passphrase. The server does not store it.'
                : '口令丢失将无法恢复备份，服务器不保存口令'
            }}
          </p>
        </div>

        <div class="card-body">
          <div class="warn-banner" role="note">
            <SIcon name="shield" :size="16" />
            <span>
              {{
                isEn
                  ? 'Warning: If you lose the backup passphrase, backups cannot be decrypted. SMail never stores the plaintext passphrase.'
                  : '重要提示：口令丢失将无法恢复备份，服务器不保存口令，请务必在密码管理器中妥善保管。'
              }}
            </span>
          </div>

          <div
            v-if="passphraseSet && !changingPassphrase"
            class="secret-bar"
            data-testid="backup-passphrase-status"
          >
            <div class="secret-bar__left">
              <SBadge variant="success">{{ isEn ? 'Set' : '已设置' }}</SBadge>
              <span class="secret-bar__text">
                {{
                  isEn
                    ? 'Passphrase is configured and ready for encrypted backups'
                    : '已设置备份口令，可执行手动与定时备份'
                }}
              </span>
            </div>
            <SButton
              variant="secondary"
              size="sm"
              data-testid="backup-passphrase-change-btn"
              @click="changingPassphrase = true"
            >
              {{ isEn ? 'Change' : '更换' }}
            </SButton>
          </div>

          <form
            v-else
            class="passphrase-form"
            data-testid="backup-passphrase-form"
            @submit.prevent="handleSavePassphrase"
          >
            <div v-if="passphraseError" class="err-banner" role="alert">
              <SIcon name="alert" :size="15" />
              <span>{{ passphraseError }}</span>
            </div>
            <div class="field-grid-3">
              <SPasswordInput
                id="backup-passphrase"
                v-model="passphrase"
                :label="isEn ? 'Backup Passphrase (min 12 chars)' : '备份口令（至少 12 位）'"
                placeholder="至少 12 位高强度口令"
                autocomplete="new-password"
                required
              />
              <SPasswordInput
                id="backup-passphrase-confirm"
                v-model="passphraseConfirm"
                :label="isEn ? 'Confirm Passphrase' : '确认备份口令'"
                placeholder="再次输入备份口令"
                autocomplete="new-password"
                required
              />
              <SPasswordInput
                id="backup-passphrase-pwd"
                v-model="passphraseCurrentPwd"
                :label="isEn ? 'Current Password' : '当前主密码'"
                placeholder="验证管理员密码"
                autocomplete="current-password"
                :error="passphrasePasswordError"
                required
                @update:model-value="passphrasePasswordError = ''"
              />
            </div>
            <div class="form-footer">
              <SButton
                v-if="passphraseSet"
                type="button"
                variant="ghost"
                size="sm"
                @click="changingPassphrase = false"
              >
                {{ isEn ? 'Cancel' : '取消' }}
              </SButton>
              <SButton
                type="submit"
                variant="primary"
                size="sm"
                :loading="savingPassphrase"
                data-testid="backup-save-passphrase-btn"
              >
                {{ isEn ? 'Save Passphrase' : '保存备份口令' }}
              </SButton>
            </div>
          </form>
        </div>
      </section>

      <!-- 2. 立即备份与备份列表 -->
      <section class="card" aria-label="本地加密备份列表">
        <div class="card-header card-header--row">
          <div>
            <h2 class="card-title">{{ isEn ? 'Encrypted Backups' : '本地加密备份' }}</h2>
            <p class="card-subtitle">
              {{
                isEn
                  ? 'Create an on-demand snapshot or download/delete existing .smailbak archives'
                  : '从一致性快照生成加密备份，支持安全下载与删除'
              }}
            </p>
          </div>
          <SButton
            variant="primary"
            size="sm"
            :disabled="!passphraseSet || loading"
            :loading="creatingBackup"
            data-testid="backup-now-btn"
            @click="handleCreateBackup"
          >
            {{ isEn ? 'Back Up Now' : '立即备份' }}
          </SButton>
        </div>

        <div class="card-body">
          <p v-if="!passphraseSet" class="muted-note" data-testid="backup-need-passphrase-hint">
            {{
              isEn
                ? 'Set a backup passphrase above before creating a backup.'
                : '请先在上方设置备份口令，再执行立即备份。'
            }}
          </p>

          <div v-if="backups.length === 0" class="muted-note">
            {{ isEn ? 'No backups yet.' : '暂无本地备份文件。' }}
          </div>
          <div v-else class="backup-list" data-testid="backup-list">
            <div v-for="b in backups" :key="b.name" class="backup-item">
              <div class="backup-item__meta">
                <div class="backup-item__head">
                  <span class="backup-item__name mono">{{ b.name }}</span>
                  <SBadge :variant="sourceLabel(b.source).variant">
                    {{ sourceLabel(b.source).text }}
                  </SBadge>
                </div>
                <div class="backup-item__sub mono">
                  {{ formatFileSize(b.size) }} · {{ formatFullDateTime(b.createdAt) }}
                </div>
              </div>
              <div class="backup-item__actions">
                <SButton
                  variant="secondary"
                  size="sm"
                  :loading="downloadingName === b.name"
                  :data-testid="`backup-download-${b.name}`"
                  @click="handleDownloadBackup(b)"
                >
                  {{ isEn ? 'Download' : '下载' }}
                </SButton>
                <SButton
                  variant="danger-soft"
                  size="sm"
                  :data-testid="`backup-delete-${b.name}`"
                  @click="deletingBackup = b"
                >
                  {{ isEn ? 'Delete' : '删除' }}
                </SButton>
              </div>
            </div>
          </div>
        </div>
      </section>

      <!-- 3. 定时备份 -->
      <section class="card" aria-label="定时备份计划">
        <div class="card-header">
          <h2 class="card-title">{{ isEn ? 'Scheduled Backup' : '定时备份' }}</h2>
          <p class="card-subtitle">
            {{
              isEn
                ? 'Automatically create encrypted backups on a daily or weekly UTC schedule'
                : '按 UTC 时间自动创建加密备份并清理过期副本'
            }}
          </p>
        </div>

        <div class="setting-row setting-row--divider">
          <div class="setting-info">
            <div class="setting-name">{{ isEn ? 'Enable Scheduled Backup' : '启用定时备份' }}</div>
            <div class="setting-desc">
              {{
                settings?.lastBackup
                  ? `最近一次备份：${formatFullDateTime(settings.lastBackup.createdAt)}`
                  : '尚未执行过备份'
              }}
            </div>
          </div>
          <SSwitch
            v-model="scheduleEnabled"
            :label="isEn ? 'Enable Scheduled Backup' : '启用定时备份'"
            data-testid="backup-schedule-switch"
          />
        </div>

        <div class="card-body">
          <div
            v-if="settings?.lastError"
            class="err-banner"
            role="alert"
            data-testid="backup-last-error"
          >
            <SIcon name="alert" :size="15" />
            <span>最近一次定时备份失败：{{ settings.lastError }}</span>
          </div>

          <div class="field-grid-3">
            <div class="field-block">
              <span class="field-label">{{ isEn ? 'Interval' : '备份周期' }}</span>
              <SSegmented
                v-model="scheduleInterval"
                :options="intervalOptions"
                aria-label="备份周期"
              />
            </div>

            <label class="field-block">
              <span class="field-label">{{ isEn ? 'Time (UTC)' : '执行时间（UTC）' }}</span>
              <input
                v-model="scheduleTime"
                type="time"
                class="setting-input mono"
                aria-label="备份执行时间"
              />
              <span
                v-if="localScheduleHint"
                class="local-time-hint"
                data-testid="backup-local-time-hint"
              >
                {{ localScheduleHint }}
              </span>
            </label>

            <label class="field-block">
              <span class="field-label">{{ isEn ? 'Retention Count' : '保留份数（1–365）' }}</span>
              <input
                v-model.number="scheduleKeep"
                type="number"
                min="1"
                max="365"
                class="setting-input mono"
                aria-label="保留备份份数"
              />
            </label>
          </div>

          <div class="form-footer">
            <SButton
              variant="primary"
              size="sm"
              :loading="savingSchedule"
              data-testid="backup-save-schedule-btn"
              @click="handleSaveSchedule"
            >
              {{ isEn ? 'Save Schedule' : '保存计划' }}
            </SButton>
          </div>
        </div>
      </section>

      <!-- 4. 恢复备份 -->
      <section class="card" aria-label="从备份恢复">
        <div class="card-header">
          <h2 class="card-title">{{ isEn ? 'Restore from Backup' : '恢复备份' }}</h2>
          <p class="card-subtitle">
            {{
              isEn
                ? 'Upload a .smailbak archive with its passphrase and your current password'
                : '上传 .smailbak 加密备份文件并验证口令与当前密码以恢复数据'
            }}
          </p>
        </div>

        <div class="card-body">
          <div
            v-if="restoreError"
            class="err-banner"
            role="alert"
            data-testid="backup-restore-error"
          >
            <SIcon name="alert" :size="15" />
            <span>{{ restoreError }}</span>
          </div>

          <div class="field-grid-3">
            <label class="field-block">
              <span class="field-label">{{
                isEn ? 'Backup File (.smailbak)' : '备份文件（.smailbak）'
              }}</span>
              <input
                id="backup-restore-file"
                type="file"
                accept=".smailbak"
                class="file-input"
                aria-label="选择备份文件"
                data-testid="backup-restore-file"
                @change="onRestoreFileChange"
              />
            </label>

            <SPasswordInput
              id="backup-restore-passphrase"
              v-model="restorePassphrase"
              :label="isEn ? 'Backup Passphrase' : '备份口令'"
              placeholder="加密该备份时的口令"
              autocomplete="off"
            />

            <SPasswordInput
              id="backup-restore-password"
              v-model="restoreCurrentPwd"
              :label="isEn ? 'Current Password' : '当前主密码'"
              placeholder="当前管理员密码"
              autocomplete="current-password"
            />
          </div>

          <div class="form-footer">
            <SButton
              variant="danger"
              size="sm"
              :loading="restoring"
              data-testid="backup-restore-btn"
              @click="openRestoreConfirm"
            >
              {{ isEn ? 'Restore Backup' : '恢复备份' }}
            </SButton>
          </div>
        </div>
      </section>
    </template>

    <!-- 删除二次确认 -->
    <SDialog
      :open="Boolean(deletingBackup)"
      :title="isEn ? 'Delete Backup' : '确认删除备份'"
      @close="deletingBackup = null"
    >
      <p class="confirm-text">
        确定要永久删除本地备份 <strong class="mono">{{ deletingBackup?.name }}</strong> 吗？
      </p>
      <div class="confirm-actions">
        <SButton variant="secondary" size="sm" @click="deletingBackup = null">取消</SButton>
        <SButton
          variant="danger"
          size="sm"
          :loading="deletingBusy"
          data-testid="backup-delete-confirm-btn"
          @click="handleConfirmDelete"
        >
          确认删除
        </SButton>
      </div>
    </SDialog>

    <!-- 恢复二次确认：当前密码错误时保留文件、备份口令及确认步骤。 -->
    <SDialog
      :open="restoreConfirmOpen"
      :title="isEn ? 'Confirm Restore' : '确认恢复备份'"
      @close="closeRestoreConfirm"
    >
      <form data-testid="backup-restore-confirm-dialog" @submit.prevent="handleConfirmRestore">
        <p class="confirm-text">
          将先自动备份当前数据，恢复后服务会重启，需重新登录。确定使用
          <strong class="mono">{{ restoreFile?.name }}</strong> 恢复吗？
        </p>
        <div v-if="restoreConfirmError" class="err-banner" role="alert">
          <SIcon name="alert" :size="15" />
          <span>{{ restoreConfirmError }}</span>
        </div>
        <SPasswordInput
          v-if="restoreRetryPassword"
          id="backup-restore-retry-password"
          v-model="restoreCurrentPwd"
          :label="isEn ? 'Current Password' : '当前主密码'"
          :error="restorePasswordError"
          :disabled="restoring"
          autocomplete="current-password"
          required
          @update:model-value="restorePasswordError = ''"
        />
        <div
          v-if="restoring"
          class="progress-wrap"
          role="status"
          data-testid="backup-restore-progress"
        >
          <div class="progress-track">
            <div class="progress-bar" :style="{ width: `${restoreProgress}%` }" />
          </div>
          <span class="mono progress-label">正在上传并校验… {{ restoreProgress }}%</span>
        </div>
        <div class="confirm-actions">
          <SButton variant="secondary" size="sm" :disabled="restoring" @click="closeRestoreConfirm"
            >取消</SButton
          >
          <SButton
            variant="danger"
            size="sm"
            type="submit"
            :loading="restoring"
            data-testid="backup-restore-confirm-btn"
          >
            确认恢复并重启
          </SButton>
        </div>
      </form>
    </SDialog>
  </div>
</template>

<style scoped>
.backup-stack {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.card {
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  overflow: hidden;
}

.card-header {
  padding: 16px 20px;
  border-bottom: 1px solid var(--color-border-subtle);
}

.card-header--row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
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
  padding: 18px 20px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.setting-row {
  padding: 14px 20px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}

.setting-row--divider {
  border-bottom: 1px solid var(--color-border-subtle);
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

.warn-banner {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--color-warning-soft);
  border: 1px solid var(--color-warning-border);
  color: var(--color-warning-text);
  font-size: var(--text-xs);
  line-height: 1.5;
}

.err-banner {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 9px 12px;
  border-radius: var(--radius-md);
  background: var(--color-danger-soft);
  border: 1px solid var(--color-danger-border);
  color: var(--color-danger-text);
  font-size: var(--text-xs);
}

.secret-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-default);
}

.secret-bar__left {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.secret-bar__text {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.passphrase-form {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.field-grid-3 {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
  align-items: end;
}

.field-block {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.field-label {
  font-size: var(--text-xs);
  font-weight: var(--weight-medium);
  color: var(--color-text-secondary);
}

.local-time-hint {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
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

.file-input {
  height: 38px;
  padding: 6px 8px;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-input);
  color: var(--color-text-primary);
  font-size: var(--text-xs);
}

.backup-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.backup-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-subtle);
}

.backup-item__meta {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.backup-item__head {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.backup-item__name {
  font-size: var(--text-sm);
  font-weight: var(--weight-semibold);
  color: var(--color-text-primary);
  word-break: break-all;
}

.backup-item__sub {
  font-size: 11px;
  color: var(--color-text-tertiary);
}

.backup-item__actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.muted-note {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.progress-wrap {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.progress-track {
  width: 100%;
  height: 6px;
  border-radius: var(--radius-full);
  background: var(--color-bg-surface-subtle);
  overflow: hidden;
}

.progress-bar {
  height: 100%;
  background: var(--color-brand);
  transition: width 150ms ease;
}

.progress-label {
  font-size: 11px;
  color: var(--color-text-secondary);
}

.form-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.restart-card {
  padding: 36px 24px;
  text-align: center;
}

.restart-body {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}

.restart-desc {
  margin: 0;
  max-width: 420px;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.6;
}

.restart-meta {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.spin-icon {
  color: var(--color-brand);
  animation: spin 1.2s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

@media (prefers-reduced-motion: reduce) {
  .spin-icon {
    animation: none;
  }
}

.confirm-text {
  margin: 0 0 16px;
  font-size: var(--text-sm);
  line-height: 1.6;
  color: var(--color-text-secondary);
}

.confirm-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

@media (max-width: 767px) {
  .field-grid-3 {
    grid-template-columns: 1fr;
  }
}
</style>
