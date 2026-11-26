import { test, expect } from '../fixtures';
import { openSettings } from '../settings';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
const run = promisify(execFile);
async function mail(...args: string[]) { return (await run('/tools/mail-helper.sh', args, { env: process.env })).stdout.trim(); }

test('列表 v2 分组、样式、密度、快捷键与批量选择', async ({ page, server, mailbox }, info) => {
  const unread = await mail('send'); const read = await mail('send');
  try {
    const find = async (marker: string) => { const r = await page.request.get(`${server.url}/api/v1/messages`, { params: { q: marker } }); return r.ok() ? (await r.json()).items.find((m: {subject:string}) => m.subject.includes(marker)) : null; };
    await expect.poll(async () => !!(await find(unread)) && !!(await find(read)), {timeout:30000}).toBe(true);
    const item = await find(read);
    const changed = await page.request.patch(`${server.url}/api/v1/messages/${item.id}`, { headers: {'X-CSRF-Token':mailbox.csrf}, data:{seen:true} }); expect(changed.ok()).toBe(true);
    await page.goto('/inbox');
    await expect(page.locator('.date-group-header').first()).toBeVisible();
    const u = page.locator('.mail-wrap').filter({hasText:unread}); const r = page.locator('.mail-wrap').filter({hasText:read});
    await expect(u).toBeVisible(); await expect(r).toBeVisible();
    const style = async (which: typeof u) => which.locator('.mail-subject').evaluate(e => ({weight:getComputedStyle(e).fontWeight,color:getComputedStyle(e).color}));
    const us=await style(u), rs=await style(r); expect(Number(us.weight)).toBeGreaterThan(Number(rs.weight)); expect(us.color).not.toBe(rs.color);
    await page.keyboard.press('j');
    const selected = page.locator('.mail-wrap:has(.mail-item.is-active)').first();
    const normal = page.locator('.mail-wrap:not(:has(.mail-item.is-active))').first();
    await expect(selected).toBeVisible(); await expect(normal).toBeVisible();
    const bg = (which: typeof u) => which.locator('.mail-item').evaluate(e => { const s = getComputedStyle(e); return `${s.backgroundColor}|${s.backgroundImage}`; });
    expect(await bg(selected)).not.toBe(await bg(normal));
    const row = page.locator('.mail-wrap').filter({hasText:unread});
    await expect(row.locator('.mail-snippet')).toBeVisible(); const height = await row.locator('.mail-item').evaluate(e=>e.getBoundingClientRect().height);
    await openSettings(page,'reading'); await page.getByRole('group',{name:'列表密度'}).getByRole('button',{name:'紧凑'}).click();
    await page.goto('/inbox'); await expect(row.locator('.mail-snippet')).toHaveCount(0); expect(await row.locator('.mail-item').evaluate(e=>e.getBoundingClientRect().height)).toBeLessThan(height);
    await page.reload(); await expect(row.locator('.mail-item')).toHaveClass(/is-compact/); await expect(row.locator('.mail-snippet')).toHaveCount(0);
    await page.keyboard.press('j'); const one=await page.locator('.mail-item.is-active .mail-subject').first().textContent(); await page.keyboard.press('k'); const two=await page.locator('.mail-item.is-active .mail-subject').first().textContent(); expect(one).not.toBe(two);
    if(info.project.name==='mobile') {await page.getByRole('button',{name:'更多操作'}).click(); await page.getByRole('menuitem',{name:'批量选择'}).click();} else await page.getByRole('button',{name:'批量选择'}).click();
    await row.getByRole('checkbox',{name:'选择邮件'}).check(); await page.locator('.mail-wrap').filter({hasText:read}).getByRole('checkbox',{name:'选择邮件'}).check();
    await expect(page.getByRole('checkbox',{name:'选择邮件',checked:true})).toHaveCount(2);
  } finally { await mail('clean',unread,'INBOX'); await mail('clean',read,'INBOX'); }
});
