import { messages } from '@/i18n/zh-CN';
import type { components } from './schema';

export type Account = components['schemas']['Account'];
export type AccountInput = components['schemas']['AccountInput'];
export type AccountPatch = components['schemas']['AccountPatch'];
export type Address = components['schemas']['Address'];
export type ApiErrorBody = components['schemas']['Error'];
export type Attachment = components['schemas']['Attachment'];
export type AuthType = components['schemas']['AuthType'];
export interface InlineImageInput {
  uploadId: string;
  contentId: string;
}

export type ComposeInput = components['schemas']['ComposeInput'] & {
  inlineImages?: InlineImageInput[];
};
export type FlagPatch = components['schemas']['FlagPatch'];
export type Flags = components['schemas']['Flags'];
export type Folder = components['schemas']['Folder'];
export type FolderRole = components['schemas']['FolderRole'];
export interface Otp {
  code: string;
  expiresAt?: string;
  kind?: 'login' | 'reset' | 'other';
  confidence?: number;
}

export type TranslationEngine = 'google' | 'bing' | 'mymemory' | 'deepl' | 'ai';

export interface TranslateRequest {
  targetLang: string;
  engine?: TranslationEngine;
  /** 与详情接口一致：本封邮件是否加载外部图片 */
  allowRemoteImages?: boolean;
}

export interface MailTranslation {
  subject: string;
  html?: string;
  text?: string;
  engine: TranslationEngine;
  sourceLang?: string;
  targetLang: string;
  cached: boolean;
  truncated: boolean;
}

export interface TranslationSettings {
  enabledEngines: TranslationEngine[];
  defaultEngine: TranslationEngine;
  defaultTargetLang: string;
  deeplTier: 'free' | 'pro';
  myMemoryEmail: string;
  maxChars: number;
  dailyMaxChars: number;
  timeout: number;
  deeplKeySet: boolean;
}

export interface TranslationSettingsUpdate {
  enabledEngines?: TranslationEngine[];
  defaultEngine?: TranslationEngine;
  defaultTargetLang?: string;
  deeplTier?: 'free' | 'pro';
  myMemoryEmail?: string;
  maxChars?: number;
  dailyMaxChars?: number;
  timeout?: number;
  deeplKey?: string;
}

export interface AISettings {
  enabled: boolean;
  baseUrl: string;
  model: string;
  allowPrivateNetwork: boolean;
  timeout: number;
  apiKeySet: boolean;
}

export interface AISettingsUpdate {
  enabled?: boolean;
  baseUrl?: string;
  model?: string;
  allowPrivateNetwork?: boolean;
  timeout?: number;
  apiKey?: string;
}

export interface AITestResult {
  ok: boolean;
  model: string;
  latencyMs: number;
  error?: {
    code: string;
    message: string;
  };
}

export interface TelegramAccountPolicy {
  accountId: string;
  enabled: boolean;
}

export interface TelegramQuietHours {
  start: string;
  end: string;
  timezone: string;
}

export interface TelegramBinding {
  chatId: string;
  title: string;
  boundAt: string;
}

export interface TelegramSettings {
  enabled: boolean;
  botTokenSet: boolean;
  botUsername?: string;
  proxyUrl?: string;
  proxySet: boolean;
  accounts: TelegramAccountPolicy[];
  quietHours?: TelegramQuietHours;
  binding?: TelegramBinding;
  webAppAvailable: boolean;
}

export interface TelegramSettingsUpdate {
  enabled?: boolean;
  botToken?: string;
  proxyUrl?: string;
  accounts?: TelegramAccountPolicy[];
  quietHours?: TelegramQuietHours | null;
}

export interface TelegramTestResult {
  ok: boolean;
  botUsername: string;
  latencyMs: number;
  error?: {
    code: string;
    message: string;
    retryAfter?: number;
  };
}

export interface TelegramBindCode {
  code: string;
  deepLink: string;
  expiresAt: string;
}

export interface TelegramWebAppTicket {
  ticket: string;
  expiresAt: string;
}

export interface MailAIRequest {
  lang?: string;
  refresh?: boolean;
}

export interface MailSummaryAI {
  summary: string;
  keyPoints: string[];
  model: string;
  cached: boolean;
  truncated: boolean;
}

export interface MailExtractionAI {
  actionItems: Array<{ text: string; due?: string }>;
  dates: Array<{ text: string; iso?: string }>;
  amounts: Array<{ text: string; value?: number; currency?: string }>;
  links: Array<{ text: string; url: string }>;
  codes: Array<{ type: 'verification' | 'tracking' | 'order' | 'other'; value: string }>;
  contacts: Array<{ name?: string; email?: string; phone?: string }>;
  model: string;
  cached: boolean;
  truncated: boolean;
}

export interface LatestOtp {
  messageId: string;
  accountId: string;
  from: Address;
  subject?: string;
  otp: Otp;
  receivedAt: string;
}

export type MessageDetail = Omit<components['schemas']['MessageDetail'], 'otp'> & {
  otp?: Otp | null;
};
export type MessageSummary = Omit<components['schemas']['MessageSummary'], 'otp'> & {
  otp?: Otp | null;
};
export type Provider = components['schemas']['Provider'];
export type Security = components['schemas']['Security'];
export type ServerConfig = components['schemas']['ServerConfig'];
export type TestResult = components['schemas']['TestResult'];

export interface ProviderDetectResult {
  provider?: Provider | null;
  imap?: ServerConfig;
  smtp?: ServerConfig;
}

export interface SessionData {
  csrfToken: string;
  totpEnabled?: boolean;
  expiresAt?: string;
}

export interface SetupStatus {
  initialized: boolean;
  installKeyRequired?: boolean;
}

export interface SetupInput {
  installKey: string;
  username: string;
  password: string;
  email: string;
}

export type ResetIdentity = { username: string } | { email: string };

export type PasswordResetConfirmInput = ResetIdentity & {
  code: string;
  newPassword: string;
};

export type Profile = components['schemas']['Profile'];
export type ProfileUpdate = components['schemas']['ProfileUpdate'];
export type BackupSchedule = components['schemas']['BackupSchedule'];
export type BackupInfo = components['schemas']['BackupInfo'];
export type BackupSettings = components['schemas']['BackupSettings'];
export type BackupSettingsUpdate = components['schemas']['BackupSettingsUpdate'];
export type BackupRestoreResult = components['schemas']['BackupRestoreResult'];
export type AboutSettings = components['schemas']['AboutSettings'];
export type AboutInfo = components['schemas']['AboutInfo'];
export type AboutUpdate = components['schemas']['AboutUpdate'];

export interface MessageListParams {
  accountId?: string;
  folderId?: string;
  role?: FolderRole;
  q?: string;
  unread?: boolean;
  starred?: boolean;
  hasAttachments?: boolean;
  cursor?: string;
  limit?: number;
}

export interface MessageListResponse {
  items: MessageSummary[];
  nextCursor?: string | null;
}

export type BatchAction =
  'markRead' | 'markUnread' | 'star' | 'unstar' | 'delete' | 'move' | 'archive' | 'markSpam';

export interface BatchResult {
  succeeded?: string[];
  failed?: { id?: string; error?: string }[];
}

export class ApiError extends Error {
  status: number;
  code: string;
  details?: Record<string, unknown>;
  retryAfter?: number;
  testResult?: TestResult;

  constructor(
    status: number,
    code: string,
    message: string,
    options?: {
      details?: Record<string, unknown>;
      retryAfter?: number;
      testResult?: TestResult;
    },
  ) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.details = options?.details;
    this.retryAfter = options?.retryAfter;
    this.testResult = options?.testResult;
  }
}

export function isCurrentPasswordInvalid(error: unknown): boolean {
  return (
    error instanceof ApiError && error.status === 403 && error.code === 'current_password_invalid'
  );
}

let csrfTokenInMemory: string | null = null;
let unauthorizedHandler: (() => void) | null = null;

export function setCsrfToken(token: string | null): void {
  csrfTokenInMemory = token;
}

export function getCsrfToken(): string | null {
  return csrfTokenInMemory;
}

export function setUnauthorizedHandler(handler: (() => void) | null): void {
  unauthorizedHandler = handler;
}

function parseRetryAfter(headerValue: string | null): number | undefined {
  if (!headerValue) return undefined;
  const seconds = Number(headerValue);
  if (Number.isFinite(seconds) && seconds > 0) {
    return Math.ceil(seconds);
  }
  const dateMs = Date.parse(headerValue);
  if (!Number.isNaN(dateMs)) {
    const diff = Math.ceil((dateMs - Date.now()) / 1000);
    return diff > 0 ? diff : undefined;
  }
  return undefined;
}

export interface RequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';
  body?: unknown;
  skipAuthRedirect?: boolean;
  headers?: Record<string, string>;
  signal?: AbortSignal;
}

const API_BASE = '/api/v1';

export async function apiRequest<T = void>(path: string, options: RequestOptions = {}): Promise<T> {
  const method = options.method ?? 'GET';
  const headers: Record<string, string> = {
    Accept: 'application/json',
    ...options.headers,
  };

  if (options.body !== undefined) {
    headers['Content-Type'] = 'application/json';
  }

  if (method !== 'GET' && csrfTokenInMemory) {
    headers['X-CSRF-Token'] = csrfTokenInMemory;
  }

  if (method !== 'GET' && typeof navigator !== 'undefined' && navigator.onLine === false) {
    throw new ApiError(0, 'offline', '当前处于离线状态，无法执行此操作，请恢复网络后重试');
  }

  let response: Response;
  try {
    response = await fetch(`${API_BASE}${path}`, {
      method,
      credentials: 'same-origin',
      headers,
      body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
      signal: options.signal,
    });
  } catch (err) {
    if (err instanceof Error && err.name === 'AbortError') {
      throw new ApiError(0, 'aborted', '');
    }
    throw new ApiError(0, 'network_error', messages.common.networkError);
  }

  if (response.status === 204 || response.status === 202) {
    const ct = response.headers.get('Content-Type') ?? '';
    if (!ct.includes('application/json')) {
      return undefined as T;
    }
  }

  const contentType = response.headers.get('Content-Type') ?? '';
  const isJson = contentType.includes('application/json');
  const payload = isJson ? await response.json().catch(() => null) : null;

  if (!response.ok) {
    const retryAfter = parseRetryAfter(response.headers.get('Retry-After'));
    const obj = payload as Record<string, unknown> | null;
    const isTestResult =
      response.status === 422 &&
      obj !== null &&
      typeof obj.ok === 'boolean' &&
      ('imap' in obj || 'smtp' in obj);
    const errBody = payload as Partial<ApiErrorBody> | null;
    const code =
      typeof errBody?.code === 'string'
        ? errBody.code
        : isTestResult
          ? 'connect_failed'
          : 'unknown_error';
    const message =
      typeof errBody?.message === 'string' && errBody.message.length > 0
        ? errBody.message
        : isTestResult
          ? '邮箱连接测试未通过，请检查服务器或凭据'
          : messages.common.unknownError;

    if (response.status === 401 && !options.skipAuthRedirect) {
      csrfTokenInMemory = null;
      unauthorizedHandler?.();
    }

    throw new ApiError(response.status, code, message, {
      details: errBody?.details,
      retryAfter,
      testResult: isTestResult ? (payload as TestResult) : undefined,
    });
  }

  return payload as T;
}

export const authApi = {
  getSetupStatus(): Promise<SetupStatus> {
    return apiRequest<SetupStatus>('/setup', { skipAuthRedirect: true });
  },
  setup(input: SetupInput): Promise<SessionData> {
    return apiRequest<SessionData>('/setup', {
      method: 'POST',
      body: input,
      skipAuthRedirect: true,
    });
  },
  getSession(): Promise<SessionData> {
    return apiRequest<SessionData>('/auth/session', { skipAuthRedirect: true });
  },
  login(username: string, password: string, totpCode?: string): Promise<SessionData> {
    const body: { username: string; password: string; totpCode?: string } = {
      username: username.trim(),
      password,
    };
    if (totpCode && totpCode.trim().length > 0) {
      body.totpCode = totpCode.trim();
    }
    return apiRequest<SessionData>('/auth/login', {
      method: 'POST',
      body,
      skipAuthRedirect: true,
    });
  },
  requestPasswordReset(identity: ResetIdentity): Promise<void> {
    return apiRequest<void>('/auth/password-reset/request', {
      method: 'POST',
      body: identity,
      skipAuthRedirect: true,
    });
  },
  confirmPasswordReset(input: PasswordResetConfirmInput): Promise<void> {
    return apiRequest<void>('/auth/password-reset/confirm', {
      method: 'POST',
      body: input,
      skipAuthRedirect: true,
    });
  },
  logout(): Promise<void> {
    return apiRequest<void>('/auth/logout', { method: 'POST' });
  },
  changePassword(oldPassword: string, newPassword: string): Promise<void> {
    return apiRequest<void>('/auth/password', {
      method: 'PUT',
      body: { oldPassword, newPassword },
    });
  },
};

export const providersApi = {
  list(): Promise<Provider[]> {
    return apiRequest<Provider[]>('/providers');
  },
  detect(email: string): Promise<ProviderDetectResult> {
    return apiRequest<ProviderDetectResult>(`/providers/detect?email=${encodeURIComponent(email)}`);
  },
};

export const accountsApi = {
  async list(): Promise<Account[]> {
    if (import.meta.env.VITE_MOCK === '1') {
      const { mockMailApi } = await import('@/mocks/mailMock');
      return mockMailApi.listAccounts();
    }
    return apiRequest<Account[]>('/accounts');
  },
  create(input: AccountInput): Promise<Account> {
    return apiRequest<Account>('/accounts', { method: 'POST', body: input });
  },
  update(accountId: string, patch: AccountPatch): Promise<Account> {
    return apiRequest<Account>(`/accounts/${encodeURIComponent(accountId)}`, {
      method: 'PATCH',
      body: patch,
    });
  },
  remove(accountId: string): Promise<void> {
    return apiRequest<void>(`/accounts/${encodeURIComponent(accountId)}`, { method: 'DELETE' });
  },
  test(input: AccountInput): Promise<TestResult> {
    return apiRequest<TestResult>('/accounts/test', { method: 'POST', body: input });
  },
  sync(accountId: string): Promise<void> {
    return apiRequest<void>(`/accounts/${encodeURIComponent(accountId)}/sync`, { method: 'POST' });
  },
};

export const foldersApi = {
  async list(accountId?: string): Promise<Folder[]> {
    if (import.meta.env.VITE_MOCK === '1') {
      const { mockMailApi } = await import('@/mocks/mailMock');
      return mockMailApi.listFolders(accountId);
    }
    const qs = accountId ? `?accountId=${encodeURIComponent(accountId)}` : '';
    return apiRequest<Folder[]>(`/folders${qs}`);
  },
};

export const messagesApi = {
  async list(params: MessageListParams = {}): Promise<MessageListResponse> {
    if (import.meta.env.VITE_MOCK === '1') {
      const { mockMailApi } = await import('@/mocks/mailMock');
      return mockMailApi.listMessages(params);
    }
    const qs = new URLSearchParams();
    if (params.accountId) qs.set('accountId', params.accountId);
    if (params.folderId) qs.set('folderId', params.folderId);
    if (params.role) qs.set('role', params.role);
    if (params.q) qs.set('q', params.q);
    if (params.unread) qs.set('unread', 'true');
    if (params.starred) qs.set('starred', 'true');
    if (params.hasAttachments) qs.set('hasAttachments', 'true');
    if (params.cursor) qs.set('cursor', params.cursor);
    if (params.limit) qs.set('limit', String(params.limit));
    const query = qs.toString();
    return apiRequest<MessageListResponse>(`/messages${query ? `?${query}` : ''}`);
  },
  async get(
    messageId: string,
    allowRemoteImages = false,
    signal?: AbortSignal,
  ): Promise<MessageDetail> {
    if (import.meta.env.VITE_MOCK === '1') {
      const { mockMailApi } = await import('@/mocks/mailMock');
      return mockMailApi.getMessage(messageId, allowRemoteImages);
    }
    const qs = allowRemoteImages ? '?allowRemoteImages=true' : '';
    return apiRequest<MessageDetail>(`/messages/${encodeURIComponent(messageId)}${qs}`, { signal });
  },
  async patch(messageId: string, patch: FlagPatch): Promise<void> {
    if (import.meta.env.VITE_MOCK === '1') {
      const { mockMailApi } = await import('@/mocks/mailMock');
      return mockMailApi.patchMessage(messageId, patch);
    }
    return apiRequest<void>(`/messages/${encodeURIComponent(messageId)}`, {
      method: 'PATCH',
      body: patch,
    });
  },
  async remove(messageId: string): Promise<void> {
    if (import.meta.env.VITE_MOCK === '1') {
      const { mockMailApi } = await import('@/mocks/mailMock');
      return mockMailApi.deleteMessage(messageId);
    }
    return apiRequest<void>(`/messages/${encodeURIComponent(messageId)}`, { method: 'DELETE' });
  },
  async thread(messageId: string): Promise<MessageSummary[]> {
    if (import.meta.env.VITE_MOCK === '1') {
      const { mockMailApi } = await import('@/mocks/mailMock');
      return mockMailApi.getThread(messageId);
    }
    return apiRequest<MessageSummary[]>(`/messages/${encodeURIComponent(messageId)}/thread`);
  },
  async batch(payload: {
    ids: string[];
    action: BatchAction;
    targetFolderId?: string;
  }): Promise<BatchResult> {
    if (import.meta.env.VITE_MOCK === '1') {
      const { mockMailApi } = await import('@/mocks/mailMock');
      return mockMailApi.batch(payload);
    }
    return apiRequest<BatchResult>('/messages/batch', { method: 'POST', body: payload });
  },
  rawUrl(messageId: string): string {
    return `${API_BASE}/messages/${encodeURIComponent(messageId)}/raw`;
  },
  attachmentUrl(messageId: string, attachmentId: string, inline = false): string {
    return `${API_BASE}/messages/${encodeURIComponent(messageId)}/attachments/${encodeURIComponent(
      attachmentId,
    )}${inline ? '?inline=true' : ''}`;
  },
  async getLatestOtp(): Promise<LatestOtp | null> {
    if (import.meta.env.VITE_MOCK === '1') {
      return null;
    }
    try {
      const res = await apiRequest<LatestOtp | undefined>('/messages/otp/latest');
      return res ?? null;
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) {
        return null;
      }
      throw err;
    }
  },
  translate(
    messageId: string,
    body: TranslateRequest,
    signal?: AbortSignal,
  ): Promise<MailTranslation> {
    return apiRequest<MailTranslation>(`/messages/${encodeURIComponent(messageId)}/translate`, {
      method: 'POST',
      body,
      signal,
    });
  },
  aiSummary(
    messageId: string,
    body: MailAIRequest = {},
    signal?: AbortSignal,
  ): Promise<MailSummaryAI> {
    return apiRequest<MailSummaryAI>(`/messages/${encodeURIComponent(messageId)}/ai/summary`, {
      method: 'POST',
      body,
      signal,
    });
  },
  aiExtract(
    messageId: string,
    body: MailAIRequest = {},
    signal?: AbortSignal,
  ): Promise<MailExtractionAI> {
    return apiRequest<MailExtractionAI>(`/messages/${encodeURIComponent(messageId)}/ai/extract`, {
      method: 'POST',
      body,
      signal,
    });
  },
};

export interface UploadResult {
  uploadId: string;
  filename: string;
  size: number;
  contentType: string;
}

export interface DraftResult {
  draftId: string;
}

export interface SendResult {
  messageId: string;
  warning?: string | null;
}

export const composeApi = {
  saveDraft(input: ComposeInput): Promise<DraftResult> {
    return apiRequest<DraftResult>('/drafts', { method: 'POST', body: input });
  },
  updateDraft(draftId: string, input: ComposeInput): Promise<DraftResult> {
    return apiRequest<DraftResult>(`/drafts/${encodeURIComponent(draftId)}`, {
      method: 'PUT',
      body: input,
    });
  },
  deleteDraft(draftId: string): Promise<void> {
    return apiRequest<void>(`/drafts/${encodeURIComponent(draftId)}`, { method: 'DELETE' });
  },
  send(input: ComposeInput): Promise<SendResult> {
    return apiRequest<SendResult>('/send', { method: 'POST', body: input });
  },
  uploadAttachment(file: File, onProgress?: (percent: number) => void): Promise<UploadResult> {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      xhr.open('POST', `${API_BASE}/uploads`);
      xhr.withCredentials = true;
      xhr.setRequestHeader('Accept', 'application/json');
      if (csrfTokenInMemory) {
        xhr.setRequestHeader('X-CSRF-Token', csrfTokenInMemory);
      }

      xhr.upload.onprogress = (ev) => {
        if (ev.lengthComputable && onProgress) {
          onProgress(Math.min(100, Math.round((ev.loaded / ev.total) * 100)));
        }
      };

      xhr.onload = () => {
        let parsed: Record<string, unknown> | null = null;
        try {
          parsed = JSON.parse(xhr.responseText) as Record<string, unknown>;
        } catch {
          parsed = null;
        }
        if (xhr.status >= 200 && xhr.status < 300 && parsed) {
          onProgress?.(100);
          resolve(parsed as unknown as UploadResult);
          return;
        }
        if (xhr.status === 401) {
          csrfTokenInMemory = null;
          unauthorizedHandler?.();
        }
        const code = typeof parsed?.code === 'string' ? parsed.code : 'upload_failed';
        const message =
          typeof parsed?.message === 'string' && parsed.message.length > 0
            ? parsed.message
            : '附件上传失败';
        reject(new ApiError(xhr.status, code, message));
      };

      xhr.onerror = () => {
        reject(new ApiError(0, 'network_error', messages.common.networkError));
      };

      const form = new FormData();
      form.append('file', file);
      xhr.send(form);
    });
  },
};

export type ListDensity = 'comfortable' | 'compact';
export type HtmlDarkMode = 'smart' | 'original';

export interface AppSettings {
  theme: 'system' | 'light' | 'dark';
  language: 'zh-CN' | 'en';
  blockRemoteImages: boolean;
  markReadOnOpen: boolean;
  pageSize: number;
  syncIntervalMinutes: number;
  notifications: boolean;
  listDensity?: ListDensity;
  showSnippet?: boolean;
  otpExtraction?: boolean;
  otpInNotifications?: boolean;
  htmlDarkMode?: HtmlDarkMode;
}

export const healthApi = {
  get(): Promise<{ status: string; version?: string }> {
    return apiRequest<{ status: string; version?: string }>('/health', { skipAuthRedirect: true });
  },
};

export const settingsApi = {
  get(): Promise<AppSettings> {
    return apiRequest<AppSettings>('/settings');
  },
  update(patch: Partial<AppSettings>): Promise<AppSettings> {
    return apiRequest<AppSettings>('/settings', { method: 'PUT', body: patch });
  },
};

export const translationSettingsApi = {
  get(): Promise<TranslationSettings> {
    return apiRequest<TranslationSettings>('/settings/translation');
  },
  update(patch: TranslationSettingsUpdate): Promise<TranslationSettings> {
    return apiRequest<TranslationSettings>('/settings/translation', {
      method: 'PUT',
      body: patch,
    });
  },
};

export const aiSettingsApi = {
  get(): Promise<AISettings> {
    return apiRequest<AISettings>('/settings/ai');
  },
  update(patch: AISettingsUpdate): Promise<AISettings> {
    return apiRequest<AISettings>('/settings/ai', {
      method: 'PUT',
      body: patch,
    });
  },
  test(): Promise<AITestResult> {
    return apiRequest<AITestResult>('/settings/ai/test', {
      method: 'POST',
    });
  },
};

export interface PushSubscriptionInput {
  endpoint: string;
  keys: {
    p256dh: string;
    auth: string;
  };
  deviceName?: string;
}

export interface OAuthConfig {
  gmail: boolean;
  outlook: boolean;
}

export type OAuthClientSource = 'env' | 'settings' | 'none';

export interface OAuthClient {
  provider: 'gmail' | 'outlook';
  source: OAuthClientSource;
  configured: boolean;
  clientId?: string;
  hasSecret?: boolean;
  tenant?: string;
  redirectUri: string;
  updatedAt?: string;
}

export interface OAuthClientInput {
  clientId: string;
  clientSecret?: string;
  tenant?: string;
}

export const oauthApi = {
  getConfig(): Promise<OAuthConfig> {
    return apiRequest<OAuthConfig>('/oauth/config');
  },
  listClients(): Promise<OAuthClient[]> {
    return apiRequest<OAuthClient[]>('/oauth/clients');
  },
  saveClient(provider: 'gmail' | 'outlook', input: OAuthClientInput): Promise<OAuthClient> {
    return apiRequest<OAuthClient>(`/oauth/clients/${encodeURIComponent(provider)}`, {
      method: 'PUT',
      body: input,
    });
  },
  deleteClient(provider: 'gmail' | 'outlook'): Promise<void> {
    return apiRequest<void>(`/oauth/clients/${encodeURIComponent(provider)}`, {
      method: 'DELETE',
    });
  },
};

export interface ContactItem {
  name?: string;
  address: string;
  lastSeenAt?: string;
  count?: number;
}

export const contactsApi = {
  search(q: string, limit = 10): Promise<ContactItem[]> {
    const sp = new URLSearchParams({ q, limit: String(limit) });
    return apiRequest<ContactItem[]>(`/contacts?${sp.toString()}`);
  },
};

export const pushApi = {
  getVapidKey(): Promise<{ publicKey: string }> {
    return apiRequest<{ publicKey: string }>('/push/vapid-key');
  },
  subscribe(input: PushSubscriptionInput): Promise<void> {
    return apiRequest<void>('/push/subscriptions', { method: 'POST', body: input });
  },
  unsubscribe(endpoint: string): Promise<void> {
    return apiRequest<void>('/push/subscriptions', { method: 'DELETE', body: { endpoint } });
  },
};

export const telegramSettingsApi = {
  get(): Promise<TelegramSettings> {
    return apiRequest<TelegramSettings>('/settings/telegram');
  },
  update(patch: TelegramSettingsUpdate): Promise<TelegramSettings> {
    return apiRequest<TelegramSettings>('/settings/telegram', {
      method: 'PUT',
      body: patch,
    });
  },
  test(): Promise<TelegramTestResult> {
    return apiRequest<TelegramTestResult>('/settings/telegram/test', {
      method: 'POST',
    });
  },
  createBindCode(): Promise<TelegramBindCode> {
    return apiRequest<TelegramBindCode>('/settings/telegram/bind-code', {
      method: 'POST',
    });
  },
  unbind(): Promise<void> {
    return apiRequest<void>('/settings/telegram/binding', {
      method: 'DELETE',
    });
  },
};

async function tmaRequest<T>(
  path: string,
  options: { method?: 'GET' | 'POST'; body?: unknown; signal?: AbortSignal } = {},
): Promise<T> {
  const method = options.method ?? 'GET';
  const headers: Record<string, string> = { Accept: 'application/json' };
  if (options.body !== undefined) {
    headers['Content-Type'] = 'application/json';
  }
  const response = await fetch(`${API_BASE}${path}`, {
    method,
    credentials: 'omit',
    headers,
    body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
    signal: options.signal,
  });
  const text = await response.text();
  let payload: unknown = null;
  if (text) {
    try {
      payload = JSON.parse(text);
    } catch {
      payload = null;
    }
  }
  if (!response.ok) {
    const errBody = payload as Partial<ApiErrorBody> | null;
    throw new ApiError(
      response.status,
      typeof errBody?.code === 'string' ? errBody.code : `http_${response.status}`,
      typeof errBody?.message === 'string' ? errBody.message : messages.common.unknownError,
      { details: errBody?.details },
    );
  }
  return payload as T;
}

export const telegramWebAppApi = {
  createSession(initData: string, messageId: string): Promise<TelegramWebAppTicket> {
    return tmaRequest<TelegramWebAppTicket>('/telegram/webapp/session', {
      method: 'POST',
      body: { initData, messageId },
    });
  },
  getMessage(messageId: string, ticket: string, allowRemoteImages = false): Promise<MessageDetail> {
    const sp = new URLSearchParams({ ticket });
    if (allowRemoteImages) sp.set('allowRemoteImages', 'true');
    return tmaRequest<MessageDetail>(
      `/telegram/webapp/messages/${encodeURIComponent(messageId)}?${sp.toString()}`,
    );
  },
  translate(messageId: string, ticket: string, input: TranslateRequest): Promise<MailTranslation> {
    const sp = new URLSearchParams({ ticket });
    return tmaRequest<MailTranslation>(
      `/telegram/webapp/messages/${encodeURIComponent(messageId)}/translate?${sp.toString()}`,
      { method: 'POST', body: input },
    );
  },
  aiSummary(messageId: string, ticket: string, input: MailAIRequest = {}): Promise<MailSummaryAI> {
    const sp = new URLSearchParams({ ticket });
    return tmaRequest<MailSummaryAI>(
      `/telegram/webapp/messages/${encodeURIComponent(messageId)}/ai/summary?${sp.toString()}`,
      { method: 'POST', body: input },
    );
  },
};

export const profileApi = {
  get(): Promise<Profile> {
    return apiRequest<Profile>('/settings/profile');
  },
  update(input: ProfileUpdate): Promise<Profile> {
    return apiRequest<Profile>('/settings/profile', {
      method: 'PUT',
      body: input,
    });
  },
};

export const backupSettingsApi = {
  get(): Promise<BackupSettings> {
    return apiRequest<BackupSettings>('/settings/backup');
  },
  update(input: BackupSettingsUpdate): Promise<BackupSettings> {
    return apiRequest<BackupSettings>('/settings/backup', {
      method: 'PUT',
      body: input,
    });
  },
};

export function buildRestoreFormData(input: {
  currentPassword: string;
  passphrase: string;
  file: File;
}): FormData {
  const form = new FormData();
  // 严格字段顺序：currentPassword、passphrase 在前，file 在后
  form.append('currentPassword', input.currentPassword);
  form.append('passphrase', input.passphrase);
  form.append('file', input.file);
  return form;
}

export const backupsApi = {
  list(): Promise<BackupInfo[]> {
    const headers: Record<string, string> = {};
    if (csrfTokenInMemory) {
      headers['X-CSRF-Token'] = csrfTokenInMemory;
    }
    return apiRequest<BackupInfo[]>('/backups', { headers });
  },
  create(): Promise<BackupInfo> {
    return apiRequest<BackupInfo>('/backups', { method: 'POST' });
  },
  async download(name: string): Promise<Blob> {
    const headers: Record<string, string> = {};
    if (csrfTokenInMemory) {
      headers['X-CSRF-Token'] = csrfTokenInMemory;
    }
    const response = await fetch(`${API_BASE}/backups/${encodeURIComponent(name)}/download`, {
      method: 'GET',
      credentials: 'include',
      headers,
    });
    if (!response.ok) {
      let errBody: Partial<ApiErrorBody> | null = null;
      try {
        errBody = (await response.json()) as Partial<ApiErrorBody>;
      } catch {
        errBody = null;
      }
      if (response.status === 401) {
        csrfTokenInMemory = null;
        unauthorizedHandler?.();
      }
      throw new ApiError(
        response.status,
        typeof errBody?.code === 'string' ? errBody.code : `http_${response.status}`,
        typeof errBody?.message === 'string' ? errBody.message : messages.common.unknownError,
        { details: errBody?.details },
      );
    }
    return response.blob();
  },
  remove(name: string): Promise<void> {
    return apiRequest<void>(`/backups/${encodeURIComponent(name)}`, {
      method: 'DELETE',
    });
  },
  restore(
    input: { currentPassword: string; passphrase: string; file: File },
    onProgress?: (percent: number) => void,
  ): Promise<BackupRestoreResult> {
    const form = buildRestoreFormData(input);
    return new Promise<BackupRestoreResult>((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      xhr.open('POST', `${API_BASE}/backups/restore`, true);
      xhr.withCredentials = true;
      xhr.setRequestHeader('Accept', 'application/json');
      if (csrfTokenInMemory) {
        xhr.setRequestHeader('X-CSRF-Token', csrfTokenInMemory);
      }
      xhr.upload.onprogress = (ev) => {
        if (ev.lengthComputable && ev.total > 0) {
          onProgress?.(Math.min(100, Math.round((ev.loaded / ev.total) * 100)));
        }
      };
      xhr.onload = () => {
        let payload: unknown = null;
        if (xhr.responseText) {
          try {
            payload = JSON.parse(xhr.responseText);
          } catch {
            payload = null;
          }
        }
        if (xhr.status >= 200 && xhr.status < 300) {
          onProgress?.(100);
          resolve(payload as BackupRestoreResult);
          return;
        }
        if (xhr.status === 401) {
          csrfTokenInMemory = null;
          unauthorizedHandler?.();
        }
        const errBody = payload as Partial<ApiErrorBody> | null;
        reject(
          new ApiError(
            xhr.status,
            typeof errBody?.code === 'string' ? errBody.code : `http_${xhr.status}`,
            typeof errBody?.message === 'string' ? errBody.message : messages.common.unknownError,
            {
              details: errBody?.details,
              retryAfter: parseRetryAfter(xhr.getResponseHeader('Retry-After')),
            },
          ),
        );
      };
      xhr.onerror = () => {
        reject(new ApiError(0, 'network_error', '上传失败，请检查网络连接'));
      };
      xhr.send(form);
    });
  },
};

export const aboutApi = {
  get(): Promise<AboutInfo> {
    return apiRequest<AboutInfo>('/about', { skipAuthRedirect: true });
  },
  checkUpdate(): Promise<AboutUpdate> {
    return apiRequest<AboutUpdate>('/about/update');
  },
  getSettings(): Promise<AboutSettings> {
    return apiRequest<AboutSettings>('/settings/about');
  },
  updateSettings(input: AboutSettings): Promise<AboutSettings> {
    return apiRequest<AboutSettings>('/settings/about', {
      method: 'PUT',
      body: input,
    });
  },
};
