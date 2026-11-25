import { test, expect } from '../fixtures';
import type { Page } from '@playwright/test';
import { execFile } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { promisify } from 'node:util';

const run = promisify(execFile);
const unique = () => `t55-${randomBytes(12).toString('hex')}`;
type Mail = { subject: string; text: string; html: string; inReplyTo: string; references: string; attachments: {filename: string; base64: string}[]; related: {contentType: string; contentId: string; base64: string}[][] };
async function probe(user: string, folder: string, marker: string): Promise<Mail[]> {
  const { stdout } = await run('python3', ['/seed/compose_probe.py', user, folder, marker], { env: { ...process.env, SMAIL_T54_MAIL_HOST: process.env.SMAIL_MAIL_HOST } });
  return JSON.parse(stdout);
}
async function mail(...args: string[]): Promise<string> { return (await run('/tools/mail-helper.sh', args, { env: process.env })).stdout.trim(); }
const filename = '测试附件.txt';
const attachment = Buffer.from('T57 附件数据\n', 'utf8');
async function addAttachment(page: Page): Promise<void> {
  await page.locator('input[type="file"]').setInputFiles({ name: filename, mimeType: 'text/plain', buffer: attachment });
  await expect(page.getByText(filename, { exact: true })).toBeVisible();
  await expect(page.locator('.att-progress')).toHaveCount(0);
  await expect(page.locator('.att-err')).toHaveCount(0);
}
async function fillCompose(page: Page, subject: string, withFile = false): Promise<void> {
  await page.goto('/compose');
  await expect(page.locator('#compose-from option')).not.toHaveCount(0);
  await page.locator('#compose-to').fill('bob@test.local'); await page.locator('#compose-to').press('Enter');
  await page.locator('#compose-subject').fill(subject);
  await page.locator('[contenteditable="true"]').fill('T57 中文正文');
  if (withFile) await addAttachment(page);
}

test('写信：中文主题、附件及 HTML/纯文本均送达 Bob', async ({ page, mailbox }) => {
  void mailbox; const marker = unique(); const subject = `中文邮件 ${marker}`;
  await fillCompose(page, subject, true);
  await page.getByTestId('send-btn').click();
  await expect.poll(async () => (await probe('bob', 'INBOX', marker)).length, { timeout: 30_000 }).toBe(1);
  const [message] = await probe('bob', 'INBOX', marker);
  expect(message.subject).toBe(subject); expect(message.text).toContain('T57 中文正文'); expect(message.html).toContain('T57 中文正文');
  expect(message.attachments).toContainEqual({ filename, base64: attachment.toString('base64') });
});

test('回复：引用头正确且原邮件 Answered', async ({ page, server, mailbox }) => {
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
    await expect.poll(async () => (await probe('bob', 'INBOX', marker)).length, { timeout: 30_000 }).toBe(1);
    const [reply] = await probe('bob', 'INBOX', marker); const parent = `<${marker}@test.local>`;
    expect(reply.inReplyTo).toContain(parent); expect(reply.references).toContain(parent);
    await expect.poll(() => mail('assert', marker, 'INBOX', 'answered').catch(() => ''), { timeout: 15_000 }).toMatch(/ answered$/);
  } finally { await mail('clean', marker, 'INBOX'); }
});

test('草稿：3 秒自动保存、从草稿箱打开、恢复附件并删除', async ({ page, server, mailbox }, info) => {
  const marker = unique(); let draftId = '';
  try {
    await fillCompose(page, `草稿 ${marker}`, true);
    await expect(page.getByTestId('draft-saved-badge')).toBeVisible({ timeout: 20_000 });
    await expect.poll(async () => {
      const r = await page.request.get(`${server.url}/api/v1/messages`, { params: { role: 'drafts', q: marker } });
      if (!r.ok()) return false;
      draftId = (await r.json()).items[0]?.id || ''; return !!draftId;
    }, { timeout: 30_000 }).toBe(true);
    await expect.poll(async () => (await probe('alice', 'Drafts', marker)).length).toBe(1);
    await page.goto('/inbox?role=drafts');
    await page.locator('.mail-wrap').filter({ hasText: marker }).locator('[role="option"]').click();
    await expect(page).toHaveURL(/\/compose\?draftId=/);
    await expect(page.locator('#compose-subject')).toHaveValue(`草稿 ${marker}`);
    await expect(page.locator('[contenteditable="true"]')).toContainText('T57 中文正文');
    await expect(page.getByText(filename, { exact: true })).toBeVisible();
    if (info.project.name === 'mobile') { await page.getByRole('button', { name: '更多操作' }).click(); await page.getByRole('menuitem', { name: '丢弃草稿' }).click(); }
    else await page.getByRole('button', { name: '丢弃', exact: true }).click();
    await expect.poll(async () => (await probe('alice', 'Drafts', marker)).length, { timeout: 20_000 }).toBe(0);
    draftId = '';
  } finally { if (draftId) await page.request.delete(`${server.url}/api/v1/drafts/${draftId}`, { headers: { 'X-CSRF-Token': mailbox.csrf } }); }
});

test('撤销发送：15 秒后 Bob 没收到邮件', async ({ page, mailbox }) => {
  void mailbox; const marker = unique(); let sentRequests = 0;
  page.on('request', (r) => { if (r.method() === 'POST' && r.url().endsWith('/api/v1/send')) sentRequests++; });
  await fillCompose(page, `撤销 ${marker}`); await page.getByTestId('send-btn').click();
  await page.getByRole('button', { name: '撤销', exact: true }).click();
  await page.waitForTimeout(15_000);
  expect(sentRequests).toBe(0); expect(await probe('bob', 'INBOX', marker)).toHaveLength(0);
});


test('联系人补全：输入 bob 出现真实联系人', async ({ page, server, mailbox }) => {
  void mailbox;
  const marker = await mail('send');
  try {
    await expect.poll(async () => {
      const response = await page.request.get(`${server.url}/api/v1/contacts`, { params: { q: 'bob' } });
      return response.ok() && (await response.json()).some((item: { address: string }) => item.address === 'bob@test.local');
    }, { timeout: 30_000 }).toBe(true);
    await page.goto('/compose');
    await page.locator('#compose-to').fill('bob');
    const suggestions = page.getByTestId('contact-suggest-list');
    await expect(suggestions).toBeVisible();
    await expect(suggestions).toContainText('bob@test.local');
    await suggestions.getByText('bob@test.local', { exact: false }).click();
    await expect(page.locator('.addr-chip')).toContainText('bob@test.local');
  } finally { await mail('clean', marker, 'INBOX'); }
});

test('粘贴内联图片：Bob 收到 related MIME 与对应 Content-ID', async ({ page, mailbox }) => {
  void mailbox;
  const marker = unique();
  const image = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/a9sAAAAASUVORK5CYII=', 'base64');
  await fillCompose(page, `内联图片 ${marker}`);
  const editor = page.locator('[contenteditable="true"]');
  await editor.focus();
  await editor.evaluate((element, bytes) => {
    const data = new DataTransfer();
    data.items.add(new File([new Uint8Array(bytes)], 'inline.png', { type: 'image/png' }));
    element.dispatchEvent(new ClipboardEvent('paste', { bubbles: true, cancelable: true, clipboardData: data }));
  }, [...image]);
  await expect(editor.locator('img[data-smail-cid]')).toHaveCount(1, { timeout: 20_000 });
  const cid = await editor.locator('img[data-smail-cid]').getAttribute('data-smail-cid');
  expect(cid).toBeTruthy();
  await page.getByTestId('send-btn').click();
  await expect.poll(async () => (await probe('bob', 'INBOX', marker)).length, { timeout: 30_000 }).toBe(1);
  const [message] = await probe('bob', 'INBOX', marker);
  expect(message.html).toContain(`cid:${cid}`);
  expect(message.related.some(parts => parts.some(part => part.contentType === 'image/png' && part.contentId.replace(/^<|>$/g, '') === cid && part.base64 === image.toString('base64')))).toBe(true);
});
