import { expect } from '@playwright/test';
import { createBdd } from 'playwright-bdd';

const { When, Then } = createBdd();

// ==================== 全局导航步骤 ====================

When('我点击导航菜单{string}', async ({ page }, name: string) => {
  const navItem = page.locator('.nav-item').filter({ hasText: name });
  await navItem.first().click();
  await page.waitForLoadState('networkidle');
});

// ==================== 空间下拉框步骤 ====================

When('我点击导航栏空间下拉框', async ({ page }) => {
  const selector = page.locator('.space-selector');
  await expect(selector).toBeVisible();
  await selector.click();
  // 等待下拉菜单出现
  await expect(page.locator('.space-dropdown')).toBeVisible();
});

Then('导航栏空间选择器应该显示{string}', async ({ page }, spaceName: string) => {
  const selector = page.locator('.space-selector .space-name');
  await expect(selector).toBeVisible();
  await expect(selector).toHaveText(spaceName);
});

Then('空间下拉列表中应该显示{string}', async ({ page }, spaceName: string) => {
  const dropdown = page.locator('.space-dropdown');
  await expect(dropdown).toBeVisible();
  const item = dropdown.locator('.dropdown-item .item-name').filter({ hasText: spaceName });
  await expect(item.first()).toBeVisible();
});
