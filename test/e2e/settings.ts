import { expect, type Page } from '@playwright/test';
export async function openSettings(page: Page, section: string): Promise<void> {
  if ((page.viewportSize()?.width ?? 0) < 768) {
    await page.goto('/settings');
    await page.getByTestId(`settings-index-${section}`).click();
  } else {
    await page.goto(`/settings/${section}`);
  }
  await expect(page).toHaveURL(new RegExp(`/settings/${section}$`));
}
