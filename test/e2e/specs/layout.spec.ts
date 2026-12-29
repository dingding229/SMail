import {test,expect} from '../fixtures';
import {execFile} from 'node:child_process';
import {promisify} from 'node:util';
const run=promisify(execFile);
async function mail(...args:string[]) {return (await run('/tools/mail-helper.sh',args,{env:process.env})).stdout.trim();}
for(const viewport of [{width:1464,height:783},{width:1440,height:900},{width:1280,height:720}]) {
 test(`桌面 ${viewport.width}×${viewport.height} 文档不滚动`,async({page,mailbox,server},info)=>{
  test.skip(info.project.name!=='desktop','只在桌面项目运行'); void mailbox;
  const marker=await mail('send-long'); try {
  // 布局用例需要一封已同步的长邮件；实时投递另由 SSE 用例覆盖。
  await expect.poll(async () => {
    const r = await page.request.get(`${server.url}/api/v1/messages`, { params: { q: marker } });
    if (!r.ok()) return false;
    const { items } = await r.json() as { items: { subject: string }[] };
    return items.some((message) => message.subject.includes(marker));
  }, { timeout: 30000, message: '等待长邮件夹具同步' }).toBe(true);
  await page.setViewportSize(viewport); await page.goto('/inbox'); const row=page.locator('.mail-wrap').filter({hasText:marker}); await expect(row).toBeVisible({timeout:30000}); await row.locator('[role=option]').click();
  const check=async()=>{const state=await page.evaluate(()=>({height:document.scrollingElement!.scrollHeight, inner:innerHeight, top:document.scrollingElement!.scrollTop, bar:document.querySelector('.shell-topbar')?.getBoundingClientRect().top})); expect(state.height).toBe(state.inner); expect(state.top).toBe(0); expect(state.bar).toBe(0);};
  await check(); const list=page.locator('.list-scroll'); await list.evaluate(e=>{e.scrollTop=e.scrollHeight}); await expect.poll(()=>list.evaluate(e=>e.scrollTop)).toBeGreaterThan(0); await check();
  const reader=page.locator('.desktop-reader .reader-scroll'); await expect(reader).toBeVisible();
  await expect.poll(()=>reader.evaluate(e=>e.scrollHeight-e.clientHeight),{timeout:15000}).toBeGreaterThan(0);
  await reader.evaluate(e=>{e.scrollTop=e.scrollHeight}); await expect.poll(()=>reader.evaluate(e=>e.scrollTop)).toBeGreaterThan(0); await check();
  } finally {await mail('clean',marker,'INBOX');}
 });
}
