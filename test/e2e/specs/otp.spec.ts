import {test,expect} from '../fixtures';
import {openSettings} from '../settings';
import {execFile} from 'node:child_process';
import {promisify} from 'node:util';
const run=promisify(execFile);
const shared='mail.smail.test';
async function mail(...args:string[]) {return (await run('/tools/mail-helper.sh',args,{env:{...process.env,SMAIL_MAIL_HOST:shared}})).stdout.trim();}

test('共享邮局验证码经 SSE 显示、复制与关闭提取',async({page,context,server,authenticated}, info)=>{
  info.setTimeout(120_000);
  await context.grantPermissions(['clipboard-read','clipboard-write'],{origin:server.url});
  const account=await page.request.post(`${server.url}/api/v1/accounts`,{headers:{'X-CSRF-Token':authenticated.csrf},data:{email:'alice@test.local',label:'Alice',authType:'password',username:'alice@test.local',password:'testpass',imap:{host:shared,port:993,security:'tls',skipTlsVerify:true},smtp:{host:shared,port:465,security:'tls',skipTlsVerify:true}}});
  expect(account.status()).toBe(201); const {id}=await account.json();
  await expect.poll(async()=>{const r=await page.request.get(`${server.url}/api/v1/accounts/${id}`);return r.ok()&&!!(await r.json()).lastSyncAt;},{timeout:60000}).toBe(true);
  await page.addInitScript(() => {
    const Original = window.EventSource;
    const seen:string[] = [];
    (window as unknown as {__t59Events:string[]}).__t59Events = seen;
    window.EventSource = class extends Original {
      constructor(url:string | URL, options?:EventSourceInit) {
        super(url,options);
        for (const type of ['message.new','message.updated']) this.addEventListener(type, (event:MessageEvent) => {
          try {const data=JSON.parse(event.data); if (data.id) seen.push(data.id);} catch { /* 保留真实事件流 */ }
        });
      }
    };
  });
  let connected=false; page.on('response',r=>{if(r.url().includes('/api/v1/events')&&r.status()===200)connected=true;});
  await page.goto('/inbox'); await expect.poll(()=>connected,{timeout:15000}).toBe(true);
  const markers:string[]=[];
  try {
    const zh=await mail('send-otp-zh'); markers.push(zh); console.log(`T59_OWNED_MARKER=${zh}`);
    const row=page.locator('.mail-wrap').filter({hasText:zh}); await expect(row).toBeVisible({timeout:30000});
    await expect(row.getByTestId('list-otp-badge')).toContainText('482913',{timeout:30000});
    const result=await page.request.get(`${server.url}/api/v1/messages`,{params:{q:zh}}); const message=(await result.json()).items.find((m:{subject:string})=>m.subject.includes(zh));
    expect(message).toBeTruthy();
    await expect.poll(()=>page.evaluate((id)=> (window as unknown as {__t59Events:string[]}).__t59Events.includes(id),message.id),{timeout:10000}).toBe(true);
    const bar=page.getByTestId('otp-floating-bar'); await expect(bar).toContainText('482913');
    await row.locator('[role=option]').click(); const card=page.getByTestId('reader-otp-card'); await expect(card).toContainText('482913');
    await card.getByRole('button',{name:/复制/}).click(); expect(await page.evaluate(()=>navigator.clipboard.readText())).toBe('482913');
    await page.goto('/inbox'); await expect(bar).toBeVisible(); await bar.getByRole('button',{name:'关闭验证码条'}).click(); await page.reload(); await expect(bar).toHaveCount(0);
    const g=await mail('send-otp-g'); markers.push(g); console.log(`T59_OWNED_MARKER=${g}`); const grow=page.locator('.mail-wrap').filter({hasText:g}); await expect(grow).toBeVisible({timeout:30000}); await expect(grow.getByTestId('list-otp-badge')).toContainText('G-482913',{timeout:30000});
    await grow.getByRole('button',{name:'验证码 482913，复制'}).click(); expect(await page.evaluate(()=>navigator.clipboard.readText())).toBe('482913');
    await openSettings(page,'reading'); await page.locator('.setting-row').filter({hasText:'验证码识别与一键复制'}).locator('label.s-switch').click({timeout:10000});
    await page.goto('/inbox'); await expect(page.getByTestId('list-otp-badge')).toHaveCount(0); await expect(bar).toHaveCount(0);
    await page.locator('.mail-wrap').filter({hasText:g}).locator('[role=option]').click(); await expect(card).toHaveCount(0);
  } finally {
    info.setTimeout(info.timeout + 30_000);
    for(const marker of markers) await mail('clean',marker,'INBOX');
    const r=await page.request.put(`${server.url}/api/v1/settings`,{headers:{'X-CSRF-Token':authenticated.csrf},data:{otpExtraction:true},timeout:5000}); expect(r.status()).toBe(200);
  }
});
