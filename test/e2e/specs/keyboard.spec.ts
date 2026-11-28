import { test, expect, INITIAL_PASSWORD } from '../fixtures';
import type { Page, Locator } from '@playwright/test';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
const run=promisify(execFile);
async function mail(...args:string[]):Promise<string>{return (await run('/tools/mail-helper.sh',args,{env:process.env})).stdout.trim();}
async function tabTo(page:Page,target:Locator):Promise<void>{
  for(let n=0;n<100;n++){
    await page.keyboard.press('Tab');
    const ring=await page.evaluate(()=>{const e=document.activeElement as HTMLElement|null;if(!e||e===document.body)return {visible:true,element:'body'};const s=getComputedStyle(e);return {visible:e.matches(':focus-visible')&&((s.outlineStyle!=='none'&&parseFloat(s.outlineWidth)>0)||s.boxShadow!=='none'),element:`${e.tagName.toLowerCase()}#${e.id}.${Array.from(e.classList).join('.')}[${e.getAttribute('aria-label')||''}]`};});
    expect.soft(ring.visible,`Tab 后焦点框应可见：${ring.element}`).toBe(true);
    if(await target.evaluate((el)=>el===document.activeElement).catch(()=>false))return;
  }
  throw new Error('Tab 未能到达目标控件');
}

test('桌面仅键盘：登录、首封邮件、回复并发送',async({page,server,mailbox},info)=>{
  test.skip(info.project.name!=='desktop','仅桌面键盘');
  const marker=await mail('send');
  try{
    await expect.poll(async()=>{const r=await page.request.get(`${server.url}/api/v1/messages`,{params:{q:marker}});return r.ok()&&(await r.json()).items.some((m:{subject:string})=>m.subject.includes(marker));},{timeout:30_000}).toBe(true);
    expect((await page.request.post(`${server.url}/api/v1/auth/logout`,{headers:{'X-CSRF-Token':mailbox.csrf}})).status()).toBe(204);
    await page.goto('/login'); await page.waitForLoadState('networkidle'); await expect(page).toHaveURL(/\/login$/);
    await tabTo(page,page.locator('#login-username'));await page.keyboard.type('admin');
    await tabTo(page,page.locator('#login-password'));await page.keyboard.type(INITIAL_PASSWORD);
    await tabTo(page,page.locator('button[type="submit"]'));await page.keyboard.press('Enter');await expect(page).toHaveURL(/\/inbox$/);
    await expect(page.locator('.mail-wrap').first()).toContainText(marker);
    await page.keyboard.press('j'); await page.keyboard.press('k'); await page.keyboard.press('Enter');
    await tabTo(page,page.getByRole('button',{name:'回复',exact:true}));await page.keyboard.press('Enter');await expect(page).toHaveURL(/\/compose/);
    await tabTo(page,page.locator('[contenteditable="true"]'));await page.keyboard.type('键盘回复');
    await tabTo(page,page.getByTestId('send-btn'));await page.keyboard.press('Enter');
    await expect.poll(async()=>JSON.parse((await run('python3',['/seed/compose_probe.py','bob','INBOX',marker],{env:{...process.env,SMAIL_T54_MAIL_HOST:process.env.SMAIL_MAIL_HOST}})).stdout).length,{timeout:30_000}).toBe(1);
  }finally{await mail('clean',marker,'INBOX');}
});

test('桌面仅键盘：Dialog 焦点限制及 Esc 关闭',async({page,authenticated},info)=>{
  test.skip(info.project.name!=='desktop','仅桌面键盘');void authenticated;
  await page.goto('/accounts'); await expect(page.getByTestId('add-account-btn')).toBeVisible(); await page.waitForTimeout(500);
  await tabTo(page,page.getByTestId('add-account-btn'));await page.keyboard.press('Enter');
  const dialog=page.getByRole('dialog',{name:'添加邮箱账户'});await expect(dialog).toBeVisible();
  for(let i=0;i<15;i++){
    await page.keyboard.press('Tab');
    expect.soft(await page.evaluate(()=>!!document.activeElement?.closest('[role="dialog"]')),'对话框打开时焦点不应离开').toBe(true);
  }
  await page.keyboard.press('Escape');await expect(dialog).toBeHidden();
});
