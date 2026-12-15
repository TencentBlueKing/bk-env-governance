import { expect } from '@playwright/test';
import { createBdd } from 'playwright-bdd';

import type { Page } from '@playwright/test';

const { When, Then } = createBdd();

function bcsProjectSelect(page: Page) {
  return page.locator('[data-testid="bcs-project-select"]');
}

// ==================== 容器项目来源步骤 ====================

When('我选择容器项目来源{string}', async ({ page }, label: string) => {
  const radio = page.locator('.bk-radio').filter({ hasText: label }).first();
  await radio.click();
});

Then('容器项目选择器应可见', async ({ page }) => {
  await expect(bcsProjectSelect(page).first()).toBeVisible();
});

Then('容器项目选择器不应可见', async ({ page }) => {
  await expect(bcsProjectSelect(page)).toHaveCount(0);
});

Then('{string}按钮应禁用', async ({ page }, name: string) => {
  const button = page.getByRole('button', { name }).first();
  await expect(button).toBeDisabled();
});

Then('{string}按钮不应禁用', async ({ page }, name: string) => {
  const button = page.getByRole('button', { name }).first();
  await expect(button).toBeEnabled();
});
