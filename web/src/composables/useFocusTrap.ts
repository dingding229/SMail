import { nextTick, onBeforeUnmount, watch, type Ref } from 'vue';

const FOCUSABLE_SELECTOR = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[tabindex]:not([tabindex="-1"])',
  '[contenteditable="true"]',
].join(', ');

const INPUT_SELECTOR = [
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
].join(', ');

let backgroundInertCount = 0;

function setBackgroundInert(enable: boolean): void {
  if (typeof document === 'undefined') return;
  const appRoot = document.getElementById('app') as (HTMLElement & { inert?: boolean }) | null;
  if (!appRoot) return;
  if (enable) {
    backgroundInertCount += 1;
    appRoot.inert = true;
    appRoot.setAttribute('inert', '');
  } else {
    backgroundInertCount = Math.max(0, backgroundInertCount - 1);
    if (backgroundInertCount === 0) {
      appRoot.inert = false;
      appRoot.removeAttribute('inert');
    }
  }
}

function getFocusableElements(container: HTMLElement): HTMLElement[] {
  const nodes = Array.from(container.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR));
  return nodes.filter((el) => {
    if (el.closest('[inert]') || el.closest('[aria-hidden="true"]')) return false;
    if (typeof window !== 'undefined') {
      const style = window.getComputedStyle(el);
      if (style.display === 'none' || style.visibility === 'hidden') return false;
    }
    return true;
  });
}

/**
 * 通用 Dialog / Drawer 焦点管理：
 * - 打开时将背景 #app 设为 inert，初始聚焦首个输入框或标题/容器
 * - Tab / Shift+Tab 在容器内循环，不逃逸到背景
 * - Esc 触发 onEscape 回调
 * - 关闭或卸载时恢复背景并还原焦点到触发元素
 */
export function useFocusTrap(
  containerRef: Ref<HTMLElement | null>,
  active: Ref<boolean>,
  onEscape?: () => void,
): void {
  let previousFocus: HTMLElement | null = null;
  let trapped = false;

  function onKeydown(event: KeyboardEvent): void {
    if (!active.value) return;
    if (event.key === 'Escape') {
      event.preventDefault();
      onEscape?.();
      return;
    }
    if (event.key !== 'Tab') return;
    const container = containerRef.value;
    if (!container) return;

    const focusables = getFocusableElements(container);
    if (focusables.length === 0) {
      event.preventDefault();
      container.focus();
      return;
    }

    const first = focusables[0]!;
    const last = focusables[focusables.length - 1]!;
    const current = document.activeElement as HTMLElement | null;

    if (!current || !container.contains(current)) {
      event.preventDefault();
      (event.shiftKey ? last : first).focus();
      return;
    }

    if (event.shiftKey) {
      if (current === first || current === container) {
        event.preventDefault();
        last.focus();
      }
    } else if (current === last) {
      event.preventDefault();
      first.focus();
    }
  }

  function activate(): void {
    if (trapped || typeof document === 'undefined') return;
    trapped = true;
    previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    setBackgroundInert(true);
    window.addEventListener('keydown', onKeydown);

    void nextTick(() => {
      const container = containerRef.value;
      if (!container || !active.value) return;
      const firstInput = container.querySelector<HTMLElement>(INPUT_SELECTOR);
      if (firstInput && getFocusableElements(container).includes(firstInput)) {
        firstInput.focus();
        return;
      }
      const heading = container.querySelector<HTMLElement>('[data-focus-initial], h1, h2');
      if (heading) {
        if (!heading.hasAttribute('tabindex')) heading.setAttribute('tabindex', '-1');
        heading.focus();
        return;
      }
      const focusables = getFocusableElements(container);
      if (focusables[0]) {
        focusables[0].focus();
      } else {
        container.focus();
      }
    });
  }

  function deactivate(): void {
    if (!trapped) return;
    trapped = false;
    window.removeEventListener('keydown', onKeydown);
    setBackgroundInert(false);
    const prev = previousFocus;
    previousFocus = null;
    if (prev && prev.isConnected) {
      prev.focus();
    }
  }

  watch(
    active,
    (isOpen) => {
      if (isOpen) {
        activate();
      } else {
        deactivate();
      }
    },
    { immediate: true },
  );

  onBeforeUnmount(() => {
    deactivate();
  });
}
