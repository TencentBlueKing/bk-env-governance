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
  await expect(card.locator('.space-card-label').filter({ hasText: '环境' })).toBeVisible();
});

Then('空间卡片{string}应展示组件数量', async ({ page }, name: string) => {
  const card = page.locator('.space-card, .portal-card').filter({ hasText: name });
  await expect(card.locator('.space-card-label').filter({ hasText: '组件' })).toBeVisible();
});

Then('空间导航{string}应处于激活状态', async ({ page }, name: string) => {
  await expect(page.getByRole('navigation', { name: '主导航' }).getByRole('link', { name, exact: true })).toHaveAttribute('aria-current', 'page');
});

When('我点击空间导航{string}', async ({ page }, name: string) => {
  await page.getByRole('navigation', { name: '主导航' }).getByRole('link', { name, exact: true }).click();
});

// ==================== 空间详情面包屑步骤 ====================

Then('我应该看到面包屑包含{string}', async ({ page }, text: string) => {
  const breadcrumb = page.locator('.breadcrumb');
  await expect(breadcrumb.getByText(text, { exact: false }).first()).toBeVisible();
});

When('我访问平台首页', async ({ page }) => { await page.goto('/home'); });
Then('平台查询范围为{string}', async ({ page }, scope: string) => {
  await expect(page.getByLabel('查询范围')).toHaveValue(scope);
});
Then('平台审计提示选择空间', async ({ page }) => {
  await expect(page.getByText('请选择空间查看审计日志')).toBeVisible();
});
When('我选择审计空间{string}', async ({ page }, spaceId: string) => {
  await Promise.all([
    page.waitForRequest(req => {
      const url = new URL(req.url());
      return url.pathname === '/api/v1/audit/logs' && url.searchParams.get('spaceId') === spaceId;
    }),
    page.getByLabel('查询范围').selectOption(spaceId),
  ]);
});
Then('审计查询仅指向所选空间{string}', async ({ page }, spaceId: string) => {
  await expect(page.getByLabel('查询范围')).toHaveValue(spaceId);
  await expect(page).toHaveURL(new RegExp('/audit\\?spaceId=' + spaceId + '$'));
});
When('我筛选环境名称{string}', async ({ page }, text: string) => {
  await page.getByPlaceholder('搜索环境名称').fill(text);
  await expect(page.getByRole('row').filter({ hasText: 'production' })).toHaveCount(0);
});
Then('环境筛选仍为{string}', async ({ page }, text: string) => {
  await expect(page.getByPlaceholder('搜索环境名称')).toHaveValue(text);
});
When('我收起空间导航', async ({ page }) => { await page.getByRole('button', { name: '收起导航' }).click(); });
Then('空间导航占用宽度为 {int}', async ({ page }, width: number) => {
  await expect.poll(async () => (await page.locator('.navigation-nav').boundingBox())?.width).toBe(width);
});
Then('键盘可从导航进入模板市场', async ({ page }) => {
  const link = page.getByRole('navigation').getByRole('link', { name: '模板市场' });
  await link.focus();
  await page.keyboard.press('Enter');
  await expect(page.getByRole('heading', { name: '模板市场' })).toBeVisible();
});

Then('平台入口靠近侧栏顶部', async ({ page }) => {
  const nav = page.getByRole('navigation', { name: '主导航' });
  const top = await nav.getByRole('link', { name: '空间列表' }).boundingBox();
  expect(top!.y - (await nav.boundingBox())!.y).toBeLessThan(64);
});
Then('平台入口位于折叠按钮上方', async ({ page }) => {
  const lastLink = page.getByRole('navigation').getByRole('link', { name: '审计日志' });
  const bounds = await lastLink.boundingBox();
  const toggle = await page.getByRole('button', { name: /^(收起|展开)导航$/ }).boundingBox();
  const gap = toggle!.y - (bounds!.y + bounds!.height);
  expect(gap).toBeGreaterThanOrEqual(0);
  expect(gap).toBeLessThan(24);
});
When('我将窗口高度缩小到 {int}', async ({ page }, height: number) => {
  await page.setViewportSize({ width: page.viewportSize()!.width, height });
});
