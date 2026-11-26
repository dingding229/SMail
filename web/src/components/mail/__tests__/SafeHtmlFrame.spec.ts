import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';
import SafeHtmlFrame from '@/components/mail/SafeHtmlFrame.vue';

describe('SafeHtmlFrame 安全隔离与高度校验', () => {
  it('sandbox 严格禁止 allow-same-origin，CSP script-src 仅允许单条 frame-helper.js URL', () => {
    const wrapper = mount(SafeHtmlFrame, {
      props: {
        html: '<p>Hello <b>SMail</b></p>',
        darkSmart: true,
      },
    });

    const iframe = wrapper.find('iframe');
    expect(iframe.exists()).toBe(true);

    const sandbox = iframe.attributes('sandbox') ?? '';
    expect(sandbox).toContain('allow-scripts');
    expect(sandbox).toContain('allow-popups');
    expect(sandbox).toContain('allow-popups-to-escape-sandbox');
    expect(sandbox).not.toContain('allow-same-origin');

    const srcdoc = iframe.attributes('srcdoc') ?? '';
    expect(srcdoc).toContain("default-src 'none'");
    expect(srcdoc).toContain('data-smail-dark="1"');
    expect(srcdoc).toMatch(/script-src https?:\/\/[^\s;]+\/frame-helper\.js;/);
    expect(srcdoc).not.toMatch(/script-src[^;]*'unsafe-inline'/);
    expect(srcdoc).not.toMatch(/script-src[^;]*'unsafe-hashes'/);
    expect(srcdoc).toMatch(
      /<script src="https?:\/\/[^"]+\/frame-helper\.js\?v=[0-9a-f]{12}" defer><\/script>/,
    );
    expect(srcdoc).toMatch(/img-src https?:\/\/[^\s;]+ data:/);

    wrapper.unmount();
  });

  it('darkOriginal 模式包裹白色信纸容器，且忽略伪造 source/id 的高度消息', async () => {
    const wrapper = mount(SafeHtmlFrame, {
      props: {
        html: '<p>Body</p>',
        darkOriginal: true,
      },
    });

    expect(wrapper.find('[data-testid="safe-html-wrap"]').classes()).toContain('is-original-paper');
    const iframe = wrapper.find('iframe');
    const initialStyle = iframe.attributes('style');

    // 伪造的 postMessage（source !== iframe.contentWindow）必须被忽略
    window.dispatchEvent(
      new MessageEvent('message', {
        data: { type: 'smail-frame-height', id: 'fake-id', height: 9999 },
        source: window,
      }),
    );
    await wrapper.vm.$nextTick();
    expect(iframe.attributes('style')).toBe(initialStyle);

    wrapper.unmount();
  });
});
