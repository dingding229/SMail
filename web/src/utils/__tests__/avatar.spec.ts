import { describe, expect, it } from 'vitest';
import { getSenderAvatarTone, getSenderInitial, hashAddress } from '@/utils/avatar';

describe('发件人头像首字与颜色哈希', () => {
  it('按中文首字、英文首字母大写与邮箱兜底提取首字', () => {
    expect(getSenderInitial({ name: '周明远', address: 'zhou@example.com' })).toBe('周');
    expect(getSenderInitial({ name: 'alice smith', address: 'alice@example.com' })).toBe('A');
    expect(getSenderInitial({ name: '  "GitHub"  ', address: 'noreply@github.com' })).toBe('G');
    expect(getSenderInitial({ name: '', address: 'bob@test.local' })).toBe('B');
    expect(getSenderInitial({ address: '123@qq.com' })).toBe('1');
    expect(getSenderInitial({ name: '', address: '' })).toBe('?');
  });

  it('相同邮箱地址（忽略大小写与空格）生成确定性颜色哈希，已读态返回中性灰', () => {
    expect(hashAddress('Alice@Test.Local')).toBe(hashAddress('  alice@test.local '));
    const toneA = getSenderAvatarTone('Alice@Test.Local', false);
    const toneB = getSenderAvatarTone('alice@test.local', false);
    expect(toneA).toEqual(toneB);
    expect(toneA.bg).toMatch(/^#/);
    expect(toneA.fg).toMatch(/^#/);

    const readTone = getSenderAvatarTone('alice@test.local', true);
    expect(readTone.bg).toContain('var(--color-bg-hover)');
  });
});
