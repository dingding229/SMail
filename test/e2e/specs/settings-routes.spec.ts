import {test,expect} from '../fixtures';
test('设置模块路由兼容、直接打开及后退', async ({page,authenticated},info)=>{
  void authenticated;
  await page.goto('/settings');
  if(info.project.name==='mobile') await expect(page.getByTestId('settings-mobile-index')).toBeVisible(); else await expect(page).toHaveURL(/\/settings\/appearance$/);
  await page.goto('/settings?provider=outlook#oauth'); await expect(page).toHaveURL(/\/settings\/oauth/); await expect(page.getByTestId('oauth-clients-section')).toBeVisible();
  for(const section of ['appearance','reading','sync','notifications','oauth','security','about']) { await page.goto(`/settings/${section}`); await expect(page.getByTestId(section === 'oauth' ? 'oauth-clients-section' : `settings-section-${section}`)).toBeVisible(); }
  await page.goto('/settings/reading'); await page.goto('/settings/security'); await page.goBack(); await expect(page).toHaveURL(/\/settings\/reading$/); await expect(page.getByTestId('settings-section-reading')).toBeVisible();
});
