<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { ApiError } from '@/api/client';
import { SBadge, SButton, SIcon, SSwitch } from '@/components/ui';
import { useAboutStore } from '@/stores/about';
import { usePreferencesStore } from '@/stores/preferences';
import { useToastStore } from '@/stores/toast';
import { isSafeHttpUrl } from '@/utils/aiTranslate';
import { formatFullDateTime } from '@/utils/date';

const aboutStore = useAboutStore();
const preferencesStore = usePreferencesStore();
const toastStore = useToastStore();

const isEn = computed(() => preferencesStore.language === 'en');

const expandedVersions = ref<Record<string, boolean>>({});

const shortCommit = computed(() => {
  const c = aboutStore.info?.commit?.trim() || '';
  return c ? c.slice(0, 8) : 'dev';
});

const safeReleaseUrl = computed(() => {
  const u = aboutStore.update?.releaseUrl;
  return u && isSafeHttpUrl(u) ? u : '';
});

function isVersionExpanded(version: string, idx: number): boolean {
  if (version in expandedVersions.value) {
    return Boolean(expandedVersions.value[version]);
  }
  return idx === 0;
}

function toggleVersion(version: string, idx: number): void {
  expandedVersions.value[version] = !isVersionExpanded(version, idx);
}

async function onToggleUpdateCheck(next: boolean): Promise<void> {
  try {
    await aboutStore.setUpdateCheck(next);
    toastStore.show(
      next
        ? isEn.value
          ? 'Update check enabled'
          : '已开启自动检查更新'
        : isEn.value
          ? 'Update check disabled'
          : '已关闭更新检查',
      'success',
    );
  } catch (err) {
    toastStore.show(err instanceof ApiError ? err.message : '更新设置保存失败', 'danger');
  }
}

async function handleCheckUpdate(): Promise<void> {
  const res = await aboutStore.checkForUpdate(false);
  if (res) {
    toastStore.show(
      res.updateAvailable
        ? isEn.value
          ? `New version available: ${res.latestVersion || res.latestCommit || ''}`
          : `发现新版本 ${res.latestVersion || res.latestCommit || ''}`
        : isEn.value
          ? 'You are on the latest version'
          : '当前已是最新版本',
      res.updateAvailable ? 'info' : 'success',
    );
  }
}

onMounted(async () => {
  await Promise.all([aboutStore.fetchInfo(), aboutStore.fetchSettings()]);
  if (aboutStore.settings.updateCheck && !aboutStore.update) {
    void aboutStore.checkForUpdate(true);
  }
});
</script>

<template>
  <div class="about-stack" data-testid="settings-section-about">
    <!-- 1. 版本与构建信息 -->
    <section class="card" aria-label="关于 SMail">
      <div class="card-header">
        <h2 class="card-title">{{ isEn ? 'About SMail' : '关于 SMail' }}</h2>
        <p class="card-subtitle">
          {{
            isEn
              ? 'Self-hosted multi-account Web / PWA email client'
              : '自托管多邮箱聚合 Web / PWA 客户端'
          }}
        </p>
      </div>

      <div class="setting-row setting-row--divider">
        <div class="setting-info">
          <div class="setting-name">{{ isEn ? 'Version' : '当前版本' }}</div>
          <div class="setting-desc">
            Commit <code class="mono">{{ shortCommit }}</code>
            <template v-if="aboutStore.info?.builtAt">
              · {{ isEn ? 'Built at ' : '构建时间：'
              }}{{ formatFullDateTime(aboutStore.info.builtAt) }}
            </template>
          </div>
        </div>
        <SBadge variant="brand" class="mono" data-testid="about-version">
          {{ aboutStore.info?.version || 'dev' }}
        </SBadge>
      </div>

      <!-- 更新检查开关与手动检查 -->
      <div class="setting-row setting-row--divider">
        <div class="setting-info">
          <div class="setting-name">{{ isEn ? 'Update Check' : '检查更新' }}</div>
          <div class="setting-desc">
            <template v-if="aboutStore.envDisabled">
              {{
                isEn
                  ? 'Update checks are disabled by server environment configuration.'
                  : '当前实例已通过环境变量强制关闭更新检查（只读）'
              }}
            </template>
            <template v-else>
              {{
                isEn
                  ? 'Check GitHub Releases for newer SMail versions (cached for 6 hours)'
                  : '检查 GitHub 新版本发布（成功结果缓存 6 小时）'
              }}
            </template>
          </div>
        </div>
        <div class="update-controls">
          <SSwitch
            :model-value="aboutStore.settings.updateCheck"
            :disabled="aboutStore.envDisabled"
            :label="isEn ? 'Enable Update Check' : '启用更新检查'"
            data-testid="about-update-switch"
            @update:model-value="onToggleUpdateCheck"
          />
          <SButton
            variant="secondary"
            size="sm"
            :disabled="aboutStore.envDisabled || !aboutStore.settings.updateCheck"
            :loading="aboutStore.checking"
            data-testid="about-check-update-btn"
            @click="handleCheckUpdate"
          >
            {{ isEn ? 'Check Now' : '检查更新' }}
          </SButton>
        </div>
      </div>

      <!-- 新版本提示卡片（严格纯文本渲染，禁止 v-html） -->
      <div
        v-if="aboutStore.update?.updateAvailable"
        class="update-banner"
        role="status"
        data-testid="about-update-banner"
      >
        <div class="update-banner__head">
          <div class="update-banner__title">
            <SBadge variant="info">{{ isEn ? 'Update Available' : '发现新版本' }}</SBadge>
            <strong class="mono">
              {{ aboutStore.update.latestVersion || aboutStore.update.latestCommit }}
            </strong>
          </div>
          <a
            v-if="safeReleaseUrl"
            :href="safeReleaseUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="release-link"
            data-testid="about-release-link"
          >
            {{ isEn ? 'View Release ↗' : '查看发布说明 ↗' }}
          </a>
        </div>

        <p v-if="aboutStore.update.notes" class="update-notes" data-testid="about-update-notes">
          {{ aboutStore.update.notes }}
        </p>

        <div class="upgrade-cmd">
          <span>{{ isEn ? 'Upgrade command:' : '升级命令：' }}</span>
          <code class="mono">docker compose pull &amp;&amp; docker compose up -d</code>
        </div>
      </div>

      <div
        v-else-if="aboutStore.checkError"
        class="err-banner-pad"
        role="alert"
        data-testid="about-check-error"
      >
        <SIcon name="alert" :size="15" />
        <span>{{ aboutStore.checkError }}</span>
      </div>
    </section>

    <!-- 2. 更新日志（按版本折叠，最新展开；严格纯文本，禁止 v-html） -->
    <section class="card" aria-label="更新日志" data-testid="about-changelog">
      <div class="card-header">
        <h2 class="card-title">{{ isEn ? 'Changelog' : '更新日志' }}</h2>
        <p class="card-subtitle">
          {{ isEn ? 'Built-in release history by version' : '内置版本变更记录' }}
        </p>
      </div>

      <div v-if="!aboutStore.info?.changelog?.length" class="card-body">
        <p class="muted-note">{{ isEn ? 'No changelog entries.' : '暂无更新日志。' }}</p>
      </div>

      <div v-else class="changelog-list">
        <div
          v-for="(entry, idx) in aboutStore.info.changelog"
          :key="entry.version"
          class="changelog-item"
          :data-testid="`changelog-version-${entry.version}`"
        >
          <button
            type="button"
            class="changelog-toggle"
            :aria-expanded="isVersionExpanded(entry.version, idx)"
            @click="toggleVersion(entry.version, idx)"
          >
            <div class="changelog-toggle__left">
              <span class="changelog-ver mono">{{ entry.version }}</span>
              <SBadge v-if="idx === 0" variant="success">
                {{ isEn ? 'Latest' : '最新' }}
              </SBadge>
              <span v-if="entry.date" class="changelog-date mono">{{ entry.date }}</span>
            </div>
            <span class="changelog-caret" aria-hidden="true">
              {{ isVersionExpanded(entry.version, idx) ? '▴' : '▾' }}
            </span>
          </button>

          <div v-if="isVersionExpanded(entry.version, idx)" class="changelog-body">
            <div v-for="(sec, sIdx) in entry.sections" :key="sIdx" class="changelog-section">
              <h3 class="changelog-sec-title">{{ sec.title }}</h3>
              <ul class="changelog-ul">
                <li v-for="(item, iIdx) in sec.items" :key="iIdx">{{ item }}</li>
              </ul>
            </div>
          </div>
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.about-stack {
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
}

.setting-row {
  padding: 16px 20px;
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
  margin-top: 3px;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.update-controls {
  display: inline-flex;
  align-items: center;
  gap: 12px;
}

.update-banner {
  margin: 14px 20px 18px;
  padding: 14px 16px;
  border-radius: var(--radius-md);
  background: var(--color-brand-soft);
  border: 1px solid var(--color-brand-border);
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.update-banner__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.update-banner__title {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.release-link {
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
  color: var(--color-brand-text);
  text-decoration: underline;
}

.update-notes {
  margin: 0;
  font-size: var(--text-xs);
  line-height: 1.6;
  color: var(--color-text-secondary);
  white-space: pre-wrap;
  word-break: break-word;
}

.upgrade-cmd {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.upgrade-cmd code {
  padding: 2px 7px;
  border-radius: var(--radius-xs);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  color: var(--color-text-primary);
}

.err-banner-pad {
  margin: 12px 20px 16px;
  padding: 9px 12px;
  border-radius: var(--radius-md);
  background: var(--color-danger-soft);
  border: 1px solid var(--color-danger-border);
  color: var(--color-danger-text);
  font-size: var(--text-xs);
  display: flex;
  align-items: center;
  gap: 8px;
}

.muted-note {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.changelog-list {
  display: flex;
  flex-direction: column;
}

.changelog-item {
  border-bottom: 1px solid var(--color-border-subtle);
}

.changelog-item:last-child {
  border-bottom: none;
}

.changelog-toggle {
  width: 100%;
  padding: 14px 20px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  text-align: left;
  background: transparent;
  cursor: pointer;
}

.changelog-toggle:hover {
  background: var(--color-bg-hover);
}

.changelog-toggle__left {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.changelog-ver {
  font-size: var(--text-sm);
  font-weight: var(--weight-semibold);
  color: var(--color-text-primary);
}

.changelog-date {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.changelog-caret {
  font-size: 12px;
  color: var(--color-text-tertiary);
}

.changelog-body {
  padding: 0 20px 16px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.changelog-sec-title {
  margin: 0 0 6px;
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
  color: var(--color-text-secondary);
}

.changelog-ul {
  margin: 0;
  padding-left: 18px;
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: var(--text-xs);
  line-height: 1.55;
  color: var(--color-text-primary);
}
</style>
