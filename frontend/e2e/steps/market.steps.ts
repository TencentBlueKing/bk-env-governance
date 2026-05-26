import { expect } from '@playwright/test';
import { createBdd } from 'playwright-bdd';

const { Given, When, Then } = createBdd();

const API_BASE = 'http://127.0.0.1:8080';

// ==================== 组件市场导航步骤 ====================

Given('我在组件{string}的详情页', async ({ page }, templateId: string) => {
  await page.goto(`/component-market/${templateId}`);
  await page.waitForLoadState('networkidle');
});

// ==================== 组件市场交互步骤 ====================

When('我点击分类{string}', async ({ page }, categoryName: string) => {
  const item = page.locator('.category-item').filter({ hasText: categoryName });
  await item.click();
  await page.waitForTimeout(300);
});

When('我点击第一个组件卡片', async ({ page }) => {
  const firstCard = page.locator('.market-card').first();
  await firstCard.click();
  await page.waitForURL(/component-market\/.+/, { timeout: 5000 });
});

When('我点击第一个组件的{string}按钮', async ({ page }, buttonName: string) => {
  const firstCard = page.locator('.market-card').first();
  const btn = firstCard.locator('button').filter({ hasText: buttonName });
  await btn.click();
  // 等待 URL 变化（跳转到详情页）
  await page.waitForURL(/component-market\/.+/, { timeout: 5000 }).catch(() => {});
  await page.waitForTimeout(500);
});

When('我点击组件{string}的{string}按钮', async ({ page }, compName: string, buttonName: string) => {
  // 通过卡片标题精确匹配组件名，避免描述中包含同名关键字的误匹配
  const card = page
    .locator('.market-card')
    .filter({ has: page.locator('.comp-name', { hasText: compName }) })
    .first();
  const btn = card.locator('button').filter({ hasText: buttonName }).first();
  await btn.click();
  await page.waitForTimeout(500);
});

When('我选择环境{string}', async ({ page }, envName: string) => {
  // 打开 bk-select 下拉
  const selectTrigger = page.locator('.modal-body .bk-select').first();
  await selectTrigger.click();
  await page.waitForTimeout(500);
  // bkui-vue 3 select 选项渲染到 body 级别的 popover 中
  // 使用 JS click 绕过 modal-footer 的 pointer-events 遮挡
  const optionItem = page
    .locator('.bk-select-option:visible, li.bk-select-option:visible')
    .filter({ hasText: envName })
    .first();
  await optionItem.waitFor({ state: 'visible', timeout: 5000 });
  await optionItem.evaluate(el => el.click());
  await page.waitForTimeout(500);
});

When('我选择第一个环境', async ({ page }) => {
  const selectTrigger = page.locator('.modal-body .bk-select').first();
  await selectTrigger.click();
  await page.waitForTimeout(500);
  const optionItem = page
    .locator('.bk-select-option:visible, li.bk-select-option:visible')
    .filter({ hasText: '/' })
    .first();
  await optionItem.waitFor({ state: 'visible', timeout: 5000 });
  await optionItem.evaluate(el => el.click());
  await page.waitForTimeout(500);
});

When('我填写实例名称{string}', async ({ page }, name: string) => {
  const nameInput = page.locator('.modal-body .form-group').filter({ hasText: '实例名称' }).locator('input');
  await nameInput.fill(name);
});

When('我填写配置字段{string}为{string}', async ({ page }, fieldLabel: string, value: string) => {
  const field = page.locator('.schema-form .form-field').filter({ hasText: fieldLabel });
  const input = field.locator('input').first();
  await input.fill(value);
});

// ==================== 组件市场断言步骤 ====================

Then('我应该看到组件分类列表', async ({ page }) => {
  const sidebar = page.locator('.market-sidebar, .category-list');
  await expect(sidebar.first()).toBeVisible();
});

Then('搜索结果区域应该可见', async ({ page }) => {
  const content = page.locator('.market-content, .component-grid');
  await expect(content.first()).toBeVisible();
});

Then('搜索结果中应包含{string}相关组件', async ({ page }, keyword: string) => {
  const cards = page.locator('.market-card, .component-card');
  const count = await cards.count();
  let found = false;
  for (let i = 0; i < count; i++) {
    const text = await cards.nth(i).textContent();
    if (text && text.includes(keyword)) {
      found = true;
      break;
    }
  }
  expect(found).toBeTruthy();
});

Then('我应该看到排序选项区域', async ({ page }) => {
  const sortArea = page.locator('.sort-options, .market-toolbar, .market-header');
  await expect(sortArea.first()).toBeVisible();
});

Then('MySQL 卡片应展示依赖标签{string}', async ({ page }, depName: string) => {
  const mysqlCard = page.locator('.market-card').filter({ hasText: 'MySQL' });
  const depTag = mysqlCard.locator('.dep-tag').filter({ hasText: depName });
  await expect(depTag.first()).toBeVisible();
});

Then('{string} 卡片应展示依赖为空', async ({ page }, compName: string) => {
  const card = page
    .locator('.market-card')
    .filter({ has: page.locator('.comp-name', { hasText: compName }) })
    .first();
  await expect(card.locator('.comp-deps .dep-label')).toHaveText('依赖:');
  await expect(card.locator('.comp-deps .dep-empty')).toHaveText('空');
});

Then('组件卡片不应展示操作按钮', async ({ page }) => {
  const cards = page.locator('.market-card');
  const count = await cards.count();
  for (let i = 0; i < count; i++) {
    const card = cards.nth(i);
    await expect(card.getByRole('button', { name: '添加到环境' })).toHaveCount(0);
    await expect(card.getByRole('button', { name: '查看详情' })).toHaveCount(0);
  }
});

Then('页面 URL 应包含{string}', async ({ page }, urlPart: string) => {
  expect(page.url()).toContain(urlPart);
});

Then('页面应有加载指示器或内容已展示', async ({ page }) => {
  // 验证页面不是空白 — 要么有 loading，要么有内容
  const hasContent = await page.locator('.market-content, .bk-loading, .component-grid').first().isVisible();
  expect(hasContent).toBeTruthy();
});
