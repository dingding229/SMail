// SMail 原型截图与自动化校验脚本（在测试服务器 Playwright 容器中运行）
// 用法：node design/tools/capture.mjs
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
// Playwright 官方镜像全局安装了 playwright（位于 /usr/lib/node_modules 或当前环境）
let playwright;
for (const candidate of ['playwright-core', 'playwright', '/tmp/pw/node_modules/playwright-core', '/usr/lib/node_modules/playwright']) {
  try {
    playwright = require(candidate);
    break;
  } catch {}
}
if (!playwright) {
  throw new Error('Cannot resolve playwright module in container');
}

const { chromium } = playwright;
const WORKDIR = process.cwd();
const PROTO_DIR = path.join(WORKDIR, 'design', 'prototype');
const SHOT_DIR = process.argv[2] ? path.resolve(WORKDIR, process.argv[2]) : path.join(WORKDIR, 'design', 'screenshots');
fs.mkdirSync(SHOT_DIR, { recursive: true });

const PAGES = ['index', 'login', 'inbox', 'message', 'compose', 'accounts', 'settings'];
const VIEWPORTS = [
  { w: 1440, h: 900, tag: '1440' },
  { w: 1024, h: 768, tag: '1024' },
  { w: 390, h: 844, tag: '390' },
];
const DARK_PAGES = new Set(['inbox', 'message']);

const jobs = [];
for (const page of PAGES) {
  for (const vp of VIEWPORTS) {
    jobs.push({ page, vp, query: 'theme=light', file: `${page}-${vp.tag}.png` });
  }
  if (DARK_PAGES.has(page)) {
    for (const vp of VIEWPORTS) {
      jobs.push({ page, vp, query: 'theme=dark', file: `${page}-${vp.tag}-dark.png` });
    }
  }
}
// 额外要求：手机收件箱左滑状态截图
jobs.push({ page: 'inbox', vp: { w: 390, h: 844, tag: '390' }, query: 'theme=light&swipe=1', file: 'inbox-390-swipe.png' });

const browser = await chromium.launch({ headless: true });
const errors = [];
const externalReqs = [];
const overflowIssues = [];
const truncationIssues = [];
const touchIssues = [];

try {
  for (const job of jobs) {
    const context = await browser.newContext({
      viewport: { width: job.vp.w, height: job.vp.h },
      deviceScaleFactor: 2,
    });
    const page = await context.newPage();

    page.on('pageerror', (err) => errors.push(`[${job.file}] PageError: ${err.message}`));
    page.on('console', (msg) => {
      if (msg.type() === 'error') errors.push(`[${job.file}] ConsoleError: ${msg.text()}`);
    });
    page.on('request', (req) => {
      const url = req.url();
      if (url && !url.startsWith('file://') && !url.startsWith('data:') && !url.startsWith('about:')) {
        externalReqs.push(`[${job.file}] ExternalRequest: ${url}`);
      }
    });

    const url = `file://${encodeURI(path.join(PROTO_DIR, `${job.page}.html`))}?${job.query}`;
    await page.goto(url, { waitUntil: 'load' });
    await page.waitForTimeout(200);

    // 校验横向溢出、标题截断（所有宽度）与 390px 触控目标
    const check = await page.evaluate((vw) => {
      const overflow = document.documentElement.scrollWidth > window.innerWidth;
      const truncated = [];
      document.querySelectorAll('h1, .list-heading, .app-topbar-title').forEach((el) => {
        const r = el.getBoundingClientRect();
        if (r.width === 0 || r.height === 0) return;
        if (el.scrollWidth > el.clientWidth + 1) {
          truncated.push({ text: el.textContent.trim(), scrollW: Math.round(el.scrollWidth), clientW: Math.round(el.clientWidth) });
        }
      });
      const smallTargets = [];
      if (vw === 390) {
        document.querySelectorAll('button, a.btn, a.icon-btn, a.mobile-bottom-item').forEach((el) => {
          const r = el.getBoundingClientRect();
          const cs = getComputedStyle(el);
          if (r.width === 0 || r.height === 0 || cs.display === 'none' || cs.visibility === 'hidden') return;
          if (el.classList.contains('chip-remove') || el.classList.contains('color-swatch-btn')) return;
          if (r.height < 43.5) {
            smallTargets.push({ text: (el.innerText || el.getAttribute('aria-label') || el.className).trim().slice(0, 24), w: Math.round(r.width), h: Math.round(r.height) });
          }
        });
      }
      return { overflow, scrollWidth: document.documentElement.scrollWidth, innerWidth: window.innerWidth, truncated, smallTargets };
    }, job.vp.w);

    if (check.overflow) overflowIssues.push(`${job.file}: scrollWidth=${check.scrollWidth} > innerWidth=${check.innerWidth}`);
    if (check.truncated.length) truncationIssues.push(`${job.file}: ${JSON.stringify(check.truncated)}`);
    if (check.smallTargets.length) touchIssues.push(`${job.file}: ${JSON.stringify(check.smallTargets)}`);

    await page.screenshot({ path: path.join(SHOT_DIR, job.file) });
    await context.close();
  }

  // 额外校验 768px 临界平板宽度的标题不截断与无横向溢出
  for (const pageName of PAGES) {
    const context = await browser.newContext({ viewport: { width: 768, height: 1024 } });
    const page = await context.newPage();
    await page.goto(`file://${encodeURI(path.join(PROTO_DIR, `${pageName}.html`))}?theme=light`, { waitUntil: 'load' });
    await page.waitForTimeout(150);
    const check = await page.evaluate(() => {
      const overflow = document.documentElement.scrollWidth > window.innerWidth;
      const truncated = [];
      document.querySelectorAll('h1, .list-heading, .app-topbar-title').forEach((el) => {
        const r = el.getBoundingClientRect();
        if (r.width === 0 || r.height === 0) return;
        if (el.scrollWidth > el.clientWidth + 1) {
          truncated.push({ text: el.textContent.trim(), scrollW: Math.round(el.scrollWidth), clientW: Math.round(el.clientWidth) });
        }
      });
      return { overflow, scrollWidth: document.documentElement.scrollWidth, innerWidth: window.innerWidth, truncated };
    });
    if (check.overflow) overflowIssues.push(`${pageName}-768: scrollWidth=${check.scrollWidth} > innerWidth=${check.innerWidth}`);
    if (check.truncated.length) truncationIssues.push(`${pageName}-768: ${JSON.stringify(check.truncated)}`);
    await context.close();
  }

  console.log(`Captured ${jobs.length} screenshots into ${SHOT_DIR}`);
  console.log(`Console/Page errors: ${errors.length}`);
  if (errors.length) console.log(errors.join('\n'));
  console.log(`External requests: ${externalReqs.length}`);
  if (externalReqs.length) console.log(externalReqs.join('\n'));
  console.log(`Horizontal overflow issues: ${overflowIssues.length}`);
  if (overflowIssues.length) console.log(overflowIssues.join('\n'));
  console.log(`Title truncation issues (1440/1024/768/390): ${truncationIssues.length}`);
  if (truncationIssues.length) console.log(truncationIssues.join('\n'));
  console.log(`390px touch targets <44px: ${touchIssues.length}`);
  if (touchIssues.length) console.log(touchIssues.join('\n'));

  if (errors.length || externalReqs.length || overflowIssues.length || truncationIssues.length || touchIssues.length) {
    process.exitCode = 1;
  }
} finally {
  await browser.close();
}
