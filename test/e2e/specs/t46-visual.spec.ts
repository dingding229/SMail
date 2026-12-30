import { mkdir, readFile } from 'node:fs/promises';
import { extname, join } from 'node:path';
import { expect, test } from '../fixtures';

test.use({ serviceWorkers: 'block' });
const mime: Record<string,string> = {
  '.html': 'text/html; charset=utf-8', '.js': 'text/javascript', '.css': 'text/css',
  '.svg': 'image/svg+xml', '.png': 'image/png', '.webmanifest': 'application/manifest+json',
};

for (const [width, height] of [[390,844],[1024,768],[1440,900]]) {
  test(`T46 对照三个页面 ${width} 亮暗截图`, async ({ page, context, server, mailbox, browser }, info) => {
  test.setTimeout(300000);
  const inbox = await page.request.get(`${server.url}/api/v1/messages?role=inbox&limit=10`);
  expect(inbox.ok()).toBe(true);
  const { items } = await inbox.json();
  expect(items.length).toBeGreaterThan(0);
  const paths = [
    { name: 'inbox', path: '/inbox', ready: '.list-scroll [role=option]' },
    { name: 'reader', path: `/message/${items[0].id}`, ready: '.reader-body' },
    { name: 'backup', path: '/settings/backup', ready: '[data-testid=settings-section-backup]' },
  ];
  let baseline = false;
  await page.route('**/*', async r => {
    const u = new URL(r.request().url());
    if (u.origin !== server.url) return r.abort();
    if (!baseline || u.pathname.startsWith('/api/')) return r.continue();
    const file = extname(u.pathname) ? u.pathname : '/index.html';
    try {
      const data = await readFile(join('/baseline', file));
      await r.fulfill({ body: data, contentType: mime[extname(file)] });
    } catch { await r.fulfill({ status: 404 }); }
  });
  const out = info.outputPath('comparison');
  await mkdir(out, { recursive: true });
  const canvas = await browser.newPage();
  try {
    await page.setViewportSize({ width, height });
      for (const theme of ['light','dark']) {
        expect((await context.request.put(`${server.url}/api/v1/settings`, { headers: { 'X-CSRF-Token': mailbox.csrf }, data: { theme } })).ok()).toBe(true);
        for (const target of paths) {
          const shots: string[] = [];
          for (const version of ['baseline','current']) {
            baseline = version === 'baseline';
            await page.goto(target.path, { waitUntil: 'domcontentloaded' });
            await expect(page.locator(target.ready).first()).toBeVisible();
            await expect(page.locator('.reader-body-skeleton')).toHaveCount(0);
            await expect(page.locator('html')).toHaveAttribute('data-theme', theme);
            await page.evaluate(async () => { await document.fonts.ready; });
            const file = `${out}/${width}-${theme}-${target.name}-${version}.png`;
            const bytes = await page.screenshot({ path: file, animations: 'disabled', caret: 'hide' });
            shots.push(bytes.toString('base64'));
          }
          const ratio = await canvas.evaluate(async images => {
            const pixels = await Promise.all(images.map(async data => {
              const image = await createImageBitmap(await (await fetch(`data:image/png;base64,${data}`)).blob());
              const c = document.createElement('canvas'); c.width = image.width; c.height = image.height;
              const ctx = c.getContext('2d')!; ctx.drawImage(image, 0, 0);
              return ctx.getImageData(0, 0, c.width, c.height).data;
            }));
            let changed = 0;
            for (let i = 0; i < pixels[0].length; i += 4) {
              if ([0, 1, 2].some(j => Math.abs(pixels[0][i+j] - pixels[1][i+j]) > 16)) changed++;
            }
            return 100 * changed / (pixels[0].length / 4);
          }, shots);
          if (ratio > 1) console.log(`VISUAL ${width} ${theme} ${target.name} changed=${ratio.toFixed(2)}%`);
        }
      }
  } finally { await canvas.close(); }
  });
}
