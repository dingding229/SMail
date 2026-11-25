import { messages } from '@/i18n/zh-CN';
import type { components } from './schema';

export type Account = components['schemas']['Account'];
export type ApiErrorBody = components['schemas']['Error'];

export interface SessionData {
  csrfToken: string;
  totpEnabled?: boolean;
  expiresAt?: string;
}

export interface SetupStatus {
  initialized: boolean;
}

export class ApiError extends Error {
  status: number;
  code: string;
  details?: Record<string, unknown>;
  retryAfter?: number;

  constructor(
    status: number,
    code: string,
    message: string,
    options?: { details?: Record<string, unknown>; retryAfter?: number },
  ) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.details = options?.details;
    this.retryAfter = options?.retryAfter;
  }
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

  let response: Response;
  try {
    response = await fetch(`${API_BASE}${path}`, {
      method,
      credentials: 'same-origin',
      headers,
      body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
    });
  } catch {
    throw new ApiError(0, 'network_error', messages.common.networkError);
  }

  if (response.status === 204) {
    return undefined as T;
  }

  const contentType = response.headers.get('Content-Type') ?? '';
  const isJson = contentType.includes('application/json');
  const payload = isJson ? await response.json().catch(() => null) : null;

  if (!response.ok) {
    const retryAfter = parseRetryAfter(response.headers.get('Retry-After'));
    const errBody = payload as Partial<ApiErrorBody> | null;
    const code = typeof errBody?.code === 'string' ? errBody.code : 'unknown_error';
    const message =
      typeof errBody?.message === 'string' && errBody.message.length > 0
        ? errBody.message
        : messages.common.unknownError;

    if (response.status === 401 && !options.skipAuthRedirect) {
      csrfTokenInMemory = null;
      unauthorizedHandler?.();
    }

    throw new ApiError(response.status, code, message, {
      details: errBody?.details,
      retryAfter,
    });
  }

  return payload as T;
}

export const authApi = {
  getSetupStatus(): Promise<SetupStatus> {
    return apiRequest<SetupStatus>('/setup', { skipAuthRedirect: true });
  },
  setup(password: string): Promise<SessionData> {
    return apiRequest<SessionData>('/setup', {
      method: 'POST',
      body: { password },
      skipAuthRedirect: true,
    });
  },
  getSession(): Promise<SessionData> {
    return apiRequest<SessionData>('/auth/session', { skipAuthRedirect: true });
  },
  login(password: string, totpCode?: string): Promise<SessionData> {
    const body: { password: string; totpCode?: string } = { password };
    if (totpCode && totpCode.trim().length > 0) {
      body.totpCode = totpCode.trim();
    }
    return apiRequest<SessionData>('/auth/login', {
      method: 'POST',
      body,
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

export const accountsApi = {
  list(): Promise<Account[]> {
    return apiRequest<Account[]>('/accounts');
  },
};
