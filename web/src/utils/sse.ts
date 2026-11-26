import type {
  Account,
  Flags,
  Folder,
  FolderRole,
  MessageListParams,
  MessageSummary,
  Otp,
} from '@/api/client';

export interface SseMessageUpdatedEvent {
  id: string;
  flags?: Flags;
  snippet?: string;
  otp?: Otp | null;
}

export interface SseAccountStatusEvent {
  id: string;
  status: Account['status'];
  lastError: string | null;
}

export interface SseSyncProgressEvent {
  accountId: string;
  folderId: string;
  done: number;
  total: number;
}

export interface SseHandlers {
  onMessageNew: (msg: MessageSummary) => void;
  onMessageUpdated: (payload: SseMessageUpdatedEvent) => void;
  onMessageDeleted: (payload: { id: string }) => void;
  onFolderUpdated: (folder: Folder) => void;
  onAccountStatus: (payload: SseAccountStatusEvent) => void;
  onSyncProgress: (payload: SseSyncProgressEvent) => void;
  onReset: () => void;
  onReconnectRefresh: () => void;
}

export interface EventSourceLike {
  addEventListener(type: string, listener: (ev: MessageEvent<string>) => void): void;
  close(): void;
}

/**
 * 判断新到达的邮件是否符合当前列表筛选条件
 */
export function matchesListParams(
  msg: MessageSummary,
  params: MessageListParams,
  folderRole?: FolderRole,
): boolean {
  if (params.accountId && msg.accountId !== params.accountId) return false;
  if (params.folderId && msg.folderId !== params.folderId) return false;
  if (params.role && !params.folderId) {
    if (params.role === 'starred') {
      if (!msg.flags?.flagged) return false;
    } else if (params.role !== 'all') {
      if (folderRole && folderRole !== params.role) return false;
    }
  }
  if (params.unread && msg.flags?.seen) return false;
  if (params.starred && !msg.flags?.flagged) return false;
  if (params.hasAttachments && !msg.hasAttachments) return false;
  if (params.q) {
    const q = params.q.toLowerCase();
    const hay =
      `${msg.subject ?? ''} ${msg.snippet ?? ''} ${msg.from?.name ?? ''} ${msg.from?.address ?? ''}`.toLowerCase();
    if (!hay.includes(q)) return false;
  }
  return true;
}

/**
 * 可测试的 SSE 管理器：
 * - 连接 EventSource('/api/v1/events')，断线后由浏览器自动重连（自带 Last-Event-ID）
 * - 页面不可见超过 5 分钟断开连接；恢复可见时重连并触发一次全量刷新
 */
export function createSseManager(
  handlers: SseHandlers,
  options?: {
    url?: string;
    hiddenDisconnectMs?: number;
    createSource?: (url: string) => EventSourceLike;
  },
) {
  const url = options?.url ?? '/api/v1/events';
  const hiddenDisconnectMs = options?.hiddenDisconnectMs ?? 5 * 60 * 1000;
  const createSource =
    options?.createSource ??
    ((u: string) => new EventSource(u, { withCredentials: true }) as unknown as EventSourceLike);

  let source: EventSourceLike | null = null;
  let active = false;
  let disconnectedByVisibility = false;
  let hideTimer: ReturnType<typeof setTimeout> | null = null;

  function parseJson<T>(raw: string): T | null {
    try {
      return JSON.parse(raw) as T;
    } catch {
      return null;
    }
  }

  function openSource(): void {
    if (source) return;
    const es = createSource(url);
    es.addEventListener('message.new', (ev) => {
      const data = parseJson<MessageSummary>(ev.data);
      if (data) handlers.onMessageNew(data);
    });
    es.addEventListener('message.updated', (ev) => {
      const data = parseJson<SseMessageUpdatedEvent>(ev.data);
      if (data) handlers.onMessageUpdated(data);
    });
    es.addEventListener('message.deleted', (ev) => {
      const data = parseJson<{ id: string }>(ev.data);
      if (data) handlers.onMessageDeleted(data);
    });
    es.addEventListener('folder.updated', (ev) => {
      const data = parseJson<Folder>(ev.data);
      if (data) handlers.onFolderUpdated(data);
    });
    es.addEventListener('account.status', (ev) => {
      const data = parseJson<SseAccountStatusEvent>(ev.data);
      if (data) handlers.onAccountStatus(data);
    });
    es.addEventListener('sync.progress', (ev) => {
      const data = parseJson<SseSyncProgressEvent>(ev.data);
      if (data) handlers.onSyncProgress(data);
    });
    es.addEventListener('reset', () => {
      handlers.onReset();
    });
    source = es;
  }

  function closeSource(): void {
    if (source) {
      source.close();
      source = null;
    }
  }

  function clearHideTimer(): void {
    if (hideTimer !== null) {
      clearTimeout(hideTimer);
      hideTimer = null;
    }
  }

  function start(): void {
    if (active) return;
    active = true;
    disconnectedByVisibility = false;
    openSource();
  }

  function stop(): void {
    active = false;
    disconnectedByVisibility = false;
    clearHideTimer();
    closeSource();
  }

  function handleVisibilityChange(hidden: boolean): void {
    if (!active) return;
    if (hidden) {
      clearHideTimer();
      hideTimer = setTimeout(() => {
        hideTimer = null;
        if (active && source) {
          closeSource();
          disconnectedByVisibility = true;
        }
      }, hiddenDisconnectMs);
    } else {
      clearHideTimer();
      if (disconnectedByVisibility) {
        disconnectedByVisibility = false;
        openSource();
        handlers.onReconnectRefresh();
      }
    }
  }

  function isConnected(): boolean {
    return source !== null;
  }

  return {
    start,
    stop,
    handleVisibilityChange,
    isConnected,
  };
}
