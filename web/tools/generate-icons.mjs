// 在测试服务器 Playwright 容器中将 SVG 图标渲染为各尺寸 PNG（含 maskable 与 apple-touch-icon）
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
let playwright;
for (const candidate of ['playwright-core', 'playwright', '/tmp/pw/node_modules/playwright-core']) {
  try {
    playwright = require(candidate);
    break;
  } catch {
    // try next
  }
}
if (!playwright) {
  throw new Error('Cannot resolve playwright module');
}

const { chromium } = playwright;
const OUT_DIR = path.resolve(process.cwd(), 'web/public/icons');
fs.mkdirSync(OUT_DIR, { recursive: true });

function buildSvg(maskable) {
  // maskable 图标需要留足安全区（核心图形居于中间 68%）且背景铺满无圆角
  const rx = maskable ? 0 : 112;
  const scale = maskable ? 'transform="translate(256 256) scale(0.74) translate(-256 -256)"' : '';
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512">
  <defs>
    <linearGradient id="bg" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%" stop-color="#2563eb" />
      <stop offset="100%" stop-color="#1d4ed8" />
    </linearGradient>
  </defs>
  <rect width="512" height="512" rx="${rx}" fill="url(#bg)" />
  <g ${scale}>
    <rect x="116" y="156" width="280" height="200" rx="34" fill="none" stroke="#ffffff" stroke-width="28" />
    <path d="M132 184l124 88 124-88" fill="none" stroke="#ffffff" stroke-width="28" stroke-linecap="round" stroke-linejoin="round" />
  </g>
</svg>`;
}

const TARGETS = [
  { name: 'icon-192.png', size: 192, maskable: false },
  { name: 'icon-512.png', size: 512, maskable: false },
  { name: 'icon-maskable-192.png', size: 192, maskable: true },
  { name: 'icon-maskable-512.png', size: 512, maskable: true },
  { name: 'apple-touch-icon.png', size: 180, maskable: true },
];

const browser = await chromium.launch({ headless: true });
try {
  for (const t of TARGETS) {
    const page = await browser.newPage({
      viewport: { width: t.size, height: t.size },
      deviceScaleFactor: 1,
    });
    const svg = buildSvg(t.maskable);
    await page.setContent(
      `<!doctype html><html><body style="margin:0;padding:0;background:transparent;width:${t.size}px;height:${t.size}px;overflow:hidden;">${svg}</body></html>`,
    );
    await page.screenshot({
      path: path.join(OUT_DIR, t.name),
      omitBackground: !t.maskable,
    });
    await page.close();
    console.log(`Generated ${t.name} (${t.size}x${t.size})`);
  }
} finally {
  await browser.close();
}
