import { expect } from '@playwright/test';
import { createBdd } from 'playwright-bdd';

const { When, Then } = createBdd();

// ==================== 空间表单步骤 ====================

When('我填写空间名称为{string}', async ({ page }, name: string) => {
  const dialog = page.locator('.bk-dialog');
  const nameInput = dialog.locator('.bk-form-item').filter({ hasText: '空间名称' }).locator('input');
  await nameInput.fill(name);
});

When('我填写显示名称为{string}', async ({ page }, name: string) => {
  const dialog = page.locator('.bk-dialog');
  const displayNameInput = dialog.locator('.bk-form-item').filter({ hasText: '显示名称' }).locator('input');
  await displayNameInput.fill(name);
});

When('我填写空间描述为{string}', async ({ page }, desc: string) => {
  const dialog = page.locator('.bk-dialog');
  const descInput = dialog.locator('.bk-form-item').filter({ hasText: '描述' }).locator('textarea');
  await descInput.fill(desc);
});

// ==================== 空间导航步骤 ====================

When('我点击空间卡片{string}', async ({ page }, name: string) => {
  const card = page.locator('.space-card, .portal-card').filter({ hasText: name }).first();
  await card.click();
  await page.waitForLoadState('networkidle');
});

// 注意: '我在空间{string}的详情页' 步骤定义在 common.steps.ts 中

// ==================== 空间断言步骤 ====================

Then('空间列表应包含 {int} 条记录', async ({ page }, count: number) => {
  const cards = page.locator('.space-card, .portal-card');
  await expect(cards).toHaveCount(count);
});

Then('创建空间对话框仍然可见', async ({ page }) => {
  // bk-dialog 的外层 .bk-dialog 容器无尺寸，需要检查内层 .bk-modal-wrapper 的可见性
  const dialogWrapper = page.locator('.bk-modal-wrapper').first();
  await expect(dialogWrapper).toBeVisible({ timeout: 5000 });
});

Then('空间卡片{string}应展示环境数量', async ({ page }, name: string) => {
  const card = page.locator('.space-card, .portal-card').filter({ hasText: name });
  await expect(card.locator('.space-card-label').filter({ hasText: '环境数量' })).toBeVisible();
});

Then('空间卡片{string}应展示资源使用率', async ({ page }, name: string) => {
  const card = page.locator('.space-card, .portal-card').filter({ hasText: name });
  await expect(card.locator('.space-card-label').filter({ hasText: '资源使用率' })).toBeVisible();
});

// ==================== 空间详情标签页步骤 ====================

Then('标签页{string}应处于激活状态', async ({ page }, tabName: string) => {
  const tab = page.locator('.tab-item').filter({ hasText: tabName });
  await expect(tab.first()).toHaveClass(/active/);
});

When('我点击标签页{string}', async ({ page }, tabName: string) => {
  const tab = page.locator('.tab-item').filter({ hasText: tabName });
  await tab.first().click();
  await page.waitForTimeout(300);
});

// ==================== 空间详情面包屑步骤 ====================

Then('我应该看到面包屑包含{string}', async ({ page }, text: string) => {
  const breadcrumb = page.locator('.breadcrumb');
  await expect(breadcrumb.getByText(text, { exact: false }).first()).toBeVisible();
});
