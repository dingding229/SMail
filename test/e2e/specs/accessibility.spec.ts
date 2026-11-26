import { test, expect } from '../fixtures';
import AxeBuilder from '@axe-core/playwright';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';

const run = promisify(execFile);
async function mail(...args: string[]): Promise<string> { return (await run('/tools/mail-helper.sh', args, { env: process.env })).stdout.trim(); }
for (const theme of ['light', 'dark'] as const) {
  test(`axe 六页面 ${theme}`, async ({ page, server, mailbox }) => {
    const marker = await mail('send');
    try {
      let id = '';
      await expect.poll(async () => {
        const r = await page.request.get(`${server.url}/api/v1/messages`, { params: { q: marker } });
        if (!r.ok()) return false;
        id = (await r.json()).items.find((m: { subject: string }) => m.subject.includes(marker))?.id || '';
        return !!id;
      }, { timeout: 30_000 }).toBe(true);
      const changed = await page.request.put(`${server.url}/api/v1/settings`, { headers: { 'X-CSRF-Token': mailbox.csrf }, data: { theme } });
      expect(changed.status()).toBe(200);
      await page.addInitScript((mode) => { try { if (window === window.top) localStorage.setItem('smail-theme', mode); } catch { /* sandbox */ } }, theme);
      const routes: Array<[string, string]> = [['inbox','/inbox'], ['message',`/message/${id}`], ['compose','/compose'], ['accounts','/accounts'], ['settings-reading','/settings/reading'], ['settings-security','/settings/security']];
      const scan = async (label: string) => {
        await expect(page.locator('html')).toHaveAttribute('data-theme', theme);
        const result = await new AxeBuilder({ page }).exclude('iframe').analyze();
        for (const v of result.violations.filter((x) => ['moderate','serious','critical'].includes(x.impact || ''))) {
          console.log(`AXE ${test.info().project.name} ${theme} ${label} ${v.impact} ${v.id}: ${v.help} (${v.nodes.length}) ${v.nodes.map((node) => node.target.join(' ')).join(' | ')}`);
        }
        expect.soft(result.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical').map((v) => v.id), `${label}/${theme} 无 serious 或 critical`).toEqual([]);
      };
      for (const [label, route] of routes) { await page.goto(route); await page.waitForTimeout(500); await scan(label); }
      const out = await page.request.post(`${server.url}/api/v1/auth/logout`, { headers: { 'X-CSRF-Token': mailbox.csrf } });
      expect(out.status()).toBe(204); await page.goto('/login'); await scan('login');
    } finally { await mail('clean', marker, 'INBOX'); }
  });
}
