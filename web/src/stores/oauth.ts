import { defineStore } from 'pinia';
import { ref } from 'vue';
import { oauthApi, type OAuthClient, type OAuthClientInput, type OAuthConfig } from '@/api/client';

function buildFallbackClients(): OAuthClient[] {
  const origin = typeof window !== 'undefined' ? window.location.origin : '';
  return [
    {
      provider: 'gmail',
      source: 'none',
      configured: false,
      clientId: '',
      hasSecret: false,
      redirectUri: `${origin}/api/v1/oauth/gmail/callback`,
    },
    {
      provider: 'outlook',
      source: 'none',
      configured: false,
      clientId: '',
      hasSecret: false,
      tenant: 'common',
      redirectUri: `${origin}/api/v1/oauth/outlook/callback`,
    },
  ];
}

export const useOAuthStore = defineStore('oauth', () => {
  const config = ref<OAuthConfig>({ gmail: false, outlook: false });
  const clients = ref<OAuthClient[]>(buildFallbackClients());
  const loadingClients = ref(false);
  const configLoaded = ref(false);

  async function fetchConfig(force = false): Promise<OAuthConfig> {
    if (configLoaded.value && !force) return config.value;
    try {
      config.value = await oauthApi.getConfig();
      configLoaded.value = true;
    } catch {
      config.value = { gmail: false, outlook: false };
    }
    return config.value;
  }

  async function fetchClients(): Promise<OAuthClient[]> {
    loadingClients.value = true;
    try {
      const list = await oauthApi.listClients();
      if (Array.isArray(list) && list.length > 0) {
        clients.value = list;
      }
    } catch {
      // 若后端尚未升级 /oauth/clients 接口，保持兜底占位卡片不报错崩溃
      if (clients.value.length === 0) {
        clients.value = buildFallbackClients();
      }
    } finally {
      loadingClients.value = false;
    }
    return clients.value;
  }

  async function saveClient(
    provider: 'gmail' | 'outlook',
    input: OAuthClientInput,
  ): Promise<OAuthClient> {
    const updated = await oauthApi.saveClient(provider, input);
    const idx = clients.value.findIndex((c) => c.provider === provider);
    if (idx >= 0) {
      clients.value = clients.value.map((c, i) => (i === idx ? updated : c));
    } else {
      clients.value = [...clients.value, updated];
    }
    // 保存后立即刷新 /oauth/config 缓存，使向导立即可见授权按钮
    await fetchConfig(true);
    return updated;
  }

  async function deleteClient(provider: 'gmail' | 'outlook'): Promise<void> {
    await oauthApi.deleteClient(provider);
    await Promise.all([fetchClients(), fetchConfig(true)]);
  }

  return {
    config,
    clients,
    loadingClients,
    fetchConfig,
    fetchClients,
    saveClient,
    deleteClient,
  };
});
