import { defineStore } from 'pinia';
import { ref } from 'vue';
import { authApi, setCsrfToken, type SessionData, type SetupInput } from '@/api/client';

export const useAuthStore = defineStore('auth', () => {
  const booted = ref(false);
  const initialized = ref<boolean>(true);
  const authenticated = ref(false);
  const totpEnabled = ref(false);
  const expiresAt = ref<string | null>(null);

  function applySession(session: SessionData): void {
    setCsrfToken(session.csrfToken);
    authenticated.value = true;
    initialized.value = true;
    totpEnabled.value = Boolean(session.totpEnabled);
    expiresAt.value = session.expiresAt ?? null;
  }

  function clearSession(): void {
    setCsrfToken(null);
    authenticated.value = false;
    totpEnabled.value = false;
    expiresAt.value = null;
  }

  async function checkBoot(force = false): Promise<void> {
    if (booted.value && !force) return;
    const status = await authApi.getSetupStatus();
    initialized.value = status.initialized;
    if (!status.initialized) {
      clearSession();
      booted.value = true;
      return;
    }
    try {
      const session = await authApi.getSession();
      applySession(session);
    } catch {
      clearSession();
    } finally {
      booted.value = true;
    }
  }

  async function setup(input: SetupInput): Promise<void> {
    const session = await authApi.setup(input);
    applySession(session);
    booted.value = true;
  }

  async function login(username: string, password: string, totpCode?: string): Promise<void> {
    const session = await authApi.login(username, password, totpCode);
    applySession(session);
    booted.value = true;
  }

  async function logout(): Promise<void> {
    try {
      await authApi.logout();
    } finally {
      clearSession();
    }
  }

  async function changePassword(oldPassword: string, newPassword: string): Promise<void> {
    await authApi.changePassword(oldPassword, newPassword);
  }

  return {
    booted,
    initialized,
    authenticated,
    totpEnabled,
    expiresAt,
    checkBoot,
    setup,
    login,
    logout,
    changePassword,
    clearSession,
  };
});
