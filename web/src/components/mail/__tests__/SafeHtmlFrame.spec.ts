import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';
import SafeHtmlFrame from '@/components/mail/SafeHtmlFrame.vue';

describe('SafeHtmlFrame 安全隔离属性', () => {
  it('sandbox 属性严格不包含 allow-scripts 与 allow-same-origin，且注入绝对 origin CSP', () => {
    const wrapper = mount(SafeHtmlFrame, {
      props: {
        html: '<p>Hello <b>SMail</b></p>',
      },
    });

    const iframe = wrapper.find('iframe');
    expect(iframe.exists()).toBe(true);

    const sandbox = iframe.attributes('sandbox') ?? '';
    expect(sandbox).toContain('allow-popups');
    expect(sandbox).toContain('allow-popups-to-escape-sandbox');
    expect(sandbox).not.toContain('allow-scripts');
    expect(sandbox).not.toContain('allow-same-origin');

    const srcdoc = iframe.attributes('srcdoc') ?? '';
    expect(srcdoc).toContain("default-src 'none'");
    expect(srcdoc).toContain("style-src 'unsafe-inline'");
    expect(srcdoc).not.toContain("img-src 'self'");
    expect(srcdoc).toMatch(/img-src https?:\/\/[^\s;]+ data:/);
  });
});
