import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';
import SafeHtmlFrame from '@/components/mail/SafeHtmlFrame.vue';

describe('SafeHtmlFrame PMail 无脚本沙箱与父页面高度测量（T-39）', () => {
  it('sandbox 恰好为三个令牌且严禁 allow-scripts，srcdoc 无脚本且 CSP 无 script-src', () => {
    const wrapper = mount(SafeHtmlFrame, {
      props: {
        html: '<p>Hello <b>SMail</b></p>',
        darkSmart: true,
      },
    });

    const iframe = wrapper.find('iframe');
    expect(iframe.exists()).toBe(true);

    const tokens = (iframe.attributes('sandbox') ?? '').trim().split(/\s+/).sort();
    expect(tokens).toEqual(['allow-popups', 'allow-popups-to-escape-sandbox', 'allow-same-origin']);
    expect(tokens).not.toContain('allow-scripts');

    const srcdoc = iframe.attributes('srcdoc') ?? '';
    expect(srcdoc.toLowerCase()).not.toContain('<script');
    expect(srcdoc).not.toContain('script-src');
    expect(srcdoc).toContain("default-src 'none'");
    expect(srcdoc).toContain("style-src 'unsafe-inline'");
    expect(srcdoc).toMatch(/img-src https?:\/\/[^\s;]+ data: cid: blob:;/);
    expect(srcdoc).toContain('font-src data:');
    expect(srcdoc).toContain('<base target="_blank">');
    expect(srcdoc).toContain('<meta name="referrer" content="no-referrer">');
    expect(srcdoc).toContain(
      'html:root,html:root>body{height:auto!important;min-height:0!important;max-height:none!important}',
    );

    wrapper.unmount();
  });

  it('darkOriginal 模式包裹白色信纸容器', () => {
    const wrapper = mount(SafeHtmlFrame, {
      props: {
        html: '<p>Body</p>',
        darkOriginal: true,
      },
    });

    expect(wrapper.find('[data-testid="safe-html-wrap"]').classes()).toContain('is-original-paper');
    wrapper.unmount();
  });

  it('iframe load 后由父页面读取 contentDocument.scrollHeight 设置高度（下限 120 加 8）', async () => {
    const wrapper = mount(SafeHtmlFrame, {
      props: {
        html: '<p>Tall mail</p>',
      },
      attachTo: document.body,
    });

    const iframe = wrapper.find('iframe');
    const el = iframe.element as HTMLIFrameElement;

    const fakeDoc = document.implementation.createHTMLDocument('mail');
    fakeDoc.body.innerHTML = '<p>Tall mail</p>';
    Object.defineProperty(fakeDoc.body, 'scrollHeight', { configurable: true, value: 920 });
    Object.defineProperty(fakeDoc.documentElement, 'scrollHeight', {
      configurable: true,
      value: 920,
    });
    Object.defineProperty(el, 'contentDocument', { configurable: true, value: fakeDoc });

    await iframe.trigger('load');
    await wrapper.vm.$nextTick();

    expect(iframe.attributes('style')).toContain('height: 928px');

    wrapper.unmount();
  });
});
