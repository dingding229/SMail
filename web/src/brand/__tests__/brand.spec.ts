import { createPinia, setActivePinia } from 'pinia';
import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it } from 'vitest';
import { loadBrandIcons, matchBrandByEmail } from '@/brand/matcher';
import { BRAND_REGISTRY } from '@/brand/registry';
import { buildMonogramSvg, sanitizeSvg } from '@/brand/sanitizeSvg';
import SenderAvatar from '@/components/ui/SenderAvatar.vue';

describe('黄页品牌头像：域名匹配、SVG 清洗与组件降级（T-40）', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('品牌注册表包含约 150 个品牌且覆盖必含中文品牌', () => {
    expect(BRAND_REGISTRY.length).toBeGreaterThanOrEqual(140);
    const ids = new Set(BRAND_REGISTRY.map((b) => b.id));
    for (const required of [
      'qq',
      'wechat',
      'tencent-cloud',
      'aliyun',
      'alipay',
      'taobao',
      'jd',
      'cmbchina',
      'icbc',
      'ccb',
      'boc',
      'netease',
      'bilibili',
      'xiaohongshu',
      'meituan',
      'ctrip',
      '12306',
      'sf-express',
      'cainiao',
    ]) {
      expect(ids.has(required)).toBe(true);
    }
  });

  it('支持子域名逐级向上匹配父域名', () => {
    expect(matchBrandByEmail('noreply@tm.openai.com')?.id).toBe('openai');
    expect(matchBrandByEmail('no_reply@email.apple.com')?.id).toBe('apple');
    expect(matchBrandByEmail('service@ccc.cmbchina.com')?.id).toBe('cmbchina');
    expect(matchBrandByEmail('system@notice.aliyun.com')?.id).toBe('aliyun');
    expect(matchBrandByEmail('notifications@github.com')?.id).toBe('github');
  });

  it('免费个人邮箱域名不算品牌，但官方系统地址精确命中', () => {
    expect(matchBrandByEmail('alice@gmail.com')).toBeNull();
    expect(matchBrandByEmail('123456@qq.com')).toBeNull();
    expect(matchBrandByEmail('user@163.com')).toBeNull();
    expect(matchBrandByEmail('someone@outlook.com')).toBeNull();
    expect(matchBrandByEmail('person@icloud.com')).toBeNull();

    // 官方系统地址精确命中
    expect(matchBrandByEmail('no-reply@accounts.google.com')?.id).toBe('google');
    expect(matchBrandByEmail('noreply@qq.com')?.id).toBe('qq');
    expect(matchBrandByEmail('noreply@163.com')?.id).toBe('netease');
  });

  it('绝不匹配公共后缀或无效域名', () => {
    expect(matchBrandByEmail('info@unknown-shop.com.cn')).toBeNull();
    expect(matchBrandByEmail('info@com.cn')).toBeNull();
    expect(matchBrandByEmail('info@co.uk')).toBeNull();
    expect(matchBrandByEmail('invalid-email')).toBeNull();
  });

  it('sanitizeSvg 严格剥离 script、onload、onerror、href、foreignObject 与 style', () => {
    const dirty = `
      <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" onload="alert(1)" style="color:red">
        <script>alert("xss")</script>
        <foreignObject width="24" height="24"><div>bad</div></foreignObject>
        <use href="https://evil.test/x.svg#a" xlink:href="javascript:alert(1)" />
        <path d="M0 0h24v24H0z" fill="currentColor" onclick="alert(2)" />
        <rect width="10" height="10" fill="url(https://evil.test/a)" />
      </svg>
    `;
    const clean = sanitizeSvg(dirty, '#2563EB');
    expect(clean.toLowerCase()).not.toContain('<script');
    expect(clean.toLowerCase()).not.toContain('foreignobject');
    expect(clean.toLowerCase()).not.toContain('onload');
    expect(clean.toLowerCase()).not.toContain('onclick');
    expect(clean.toLowerCase()).not.toContain('href=');
    expect(clean.toLowerCase()).not.toContain('style=');
    expect(clean.toLowerCase()).not.toContain('url(');
    expect(clean).toContain('fill="#2563EB"');
    expect(clean).toContain('<path');
  });

  it('buildMonogramSvg 生成品牌色兜底 SVG', () => {
    const svg = buildMonogramSvg('#C8161D', '招');
    expect(svg).toContain('#C8161D');
    expect(svg).toContain('>招</text>');
  });

  it('SenderAvatar 命中品牌时用 img data URI 渲染，未命中时回退首字母头像', async () => {
    const brandWrapper = mount(SenderAvatar, {
      props: {
        from: { name: 'GitHub', address: 'notifications@github.com' },
        seen: false,
        size: 32,
      },
    });
    await loadBrandIcons();
    await flushPromises();
    const img = brandWrapper.find('img');
    expect(img.exists()).toBe(true);
    expect(img.attributes('src')).toMatch(/^data:image\/svg\+xml;utf8,/);
    expect(img.attributes('alt')).toBe('GitHub');
    expect(img.attributes('title')).toBe('GitHub');
    brandWrapper.unmount();

    const fallbackWrapper = mount(SenderAvatar, {
      props: {
        from: { name: '张三', address: 'zhangsan@gmail.com' },
        seen: false,
        size: 32,
      },
    });
    await flushPromises();
    expect(fallbackWrapper.find('img').exists()).toBe(false);
    expect(fallbackWrapper.find('[data-testid="initial-avatar"]').text()).toBe('张');
    fallbackWrapper.unmount();
  });
});
