import { test, expect } from '../fixtures';
import type { Page } from '@playwright/test';
import { execFile } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { promisify } from 'node:util';

const run = promisify(execFile);
const unique = () => `t55-${randomBytes(12).toString('hex')}`;
async function probe(user: string, folder: string, marker: string): Promise<Array<{ subject: string; text: string }>> {
  const { stdout } = await run('python3', ['/seed/compose_probe.py', user, folder, marker], {
    env: { ...process.env, SMAIL_T54_MAIL_HOST: process.env.SMAIL_MAIL_HOST },
  });
  return JSON.parse(stdout);
}
async function mail(...args: string[]): Promise<string> { return (await run('/tools/mail-helper.sh', args, { env: process.env })).stdout.trim(); }
async function fillCompose(page: Page, subject: string): Promise<void> {
  await page.goto('/compose');
  await page.locator('#compose-to').fill('bob@test.local');
  await page.locator('#compose-to').press('Enter');
  await page.locator('#compose-subject').fill(subject);
  await page.locator('[contenteditable="true"]').fill('T32 自建测试正文');
}

test.fixme('写信：发送后 Bob 收到完整邮件', async ({ page, mailbox }) => {
  void mailbox; const marker = unique();
  await fillCompose(page, `新邮件 ${marker}`);
  await page.getByTestId('send-btn').click();
  await expect.poll(async () => (await probe('bob', 'INBOX', marker)).length, { timeout: 20_000 }).toBe(1);
  const [message] = await probe('bob', 'INBOX', marker);
  expect(message.subject).toContain(marker); expect(message.text).toContain('T32 自建测试正文');
});

test.fixme('回复：从自建邮件进入回复并送达 Bob', async ({ page, server, mailbox }) => {
  void mailbox; const marker = await mail('send');
  try {
    await expect.poll(async () => {
      const r = await page.request.get(`${server.url}/api/v1/messages`, { params: { q: marker } });
      return r.ok() && (await r.json()).items.some((m: { subject: string }) => m.subject.includes(marker));
    }, { timeout: 30_000 }).toBe(true);
    await page.goto('/inbox'); await page.locator('.mail-wrap').filter({ hasText: marker }).locator('[role="option"]').click();
    await page.getByRole('button', { name: '回复', exact: true }).click();
    await expect(page).toHaveURL(/\/compose/); await page.locator('[contenteditable="true"]').fill('回复正文');
    await page.getByTestId('send-btn').click();
    await expect.poll(async () => (await probe('bob', 'INBOX', marker)).length, { timeout: 20_000 }).toBe(1);
  } finally { await mail('clean', marker, 'INBOX'); }
});

test.fixme('草稿：自动保存并重新打开恢复内容', async ({ page, server, mailbox }) => {
  const marker = unique(); let draftId = '';
  try {
    await fillCompose(page, `草稿 ${marker}`);
    await expect.poll(async () => {
      const r = await page.request.get(`${server.url}/api/v1/messages`, { params: { role: 'drafts', q: marker } });
      if (!r.ok()) return false;
      draftId = (await r.json()).items[0]?.id || ''; return !!draftId;
    }, { timeout: 30_000 }).toBe(true);
    await page.goto(`/compose?draftId=${encodeURIComponent(draftId)}`);
    await expect(page.locator('#compose-subject')).toHaveValue(`草稿 ${marker}`);
    await expect(page.locator('[contenteditable="true"]')).toContainText('T32 自建测试正文');
  } finally {
    if (draftId) await page.request.delete(`${server.url}/api/v1/drafts/${draftId}`, { headers: { 'X-CSRF-Token': mailbox.csrf } });
  }
});

test.fixme('撤销发送：撤销窗口后未产生 SMTP 邮件', async ({ page, mailbox }) => {
  void mailbox; const marker = unique(); let sentRequests = 0;
  page.on('request', (r) => { if (r.method() === 'POST' && r.url().endsWith('/api/v1/send')) sentRequests++; });
  await fillCompose(page, `撤销 ${marker}`);
  await page.getByTestId('send-btn').click();
  await page.getByRole('button', { name: '撤销', exact: true }).click();
  await page.waitForTimeout(6000);
  expect(sentRequests).toBe(0); expect(await probe('bob', 'INBOX', marker)).toHaveLength(0);
});
