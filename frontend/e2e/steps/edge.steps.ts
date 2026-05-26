import { expect } from '@playwright/test';
import { createBdd } from 'playwright-bdd';
import {
  extractSpaceId,
  rememberPreferredSpaceId,
  uniqueSpaceName,
  waitForEnvironmentReadyByName,
  waitForReachableSpaceByName,
} from './space-api.utils';

const { Given, When, Then } = createBdd();

const API_BASE = 'http://127.0.0.1:8080';

async function getSpaceByName(spaceName: string): Promise<any> {
  return waitForReachableSpaceByName(spaceName);
}

async function getEnvByName(spaceId: string, envName: string): Promise<any> {
  return waitForEnvironmentReadyByName(spaceId, envName);
}

Given('系统中存在名为{string}且类型为{string}的空间', async ({}, displayName: string, type: string) => {
  const createPayload = {
    name: uniqueSpaceName(displayName),
    display_name: displayName,
    description: `E2E 测试自动创建 - ${displayName}`,
    owner: 'current-user',
    labels: { type },
  };
  let response: Response | null = null;
  for (let attempt = 1; attempt <= 8; attempt++) {
    try {
      response = await fetch(`${API_BASE}/api/v1/spaces`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(createPayload),
      });
      if (response.status >= 500 && attempt < 8) {
        await new Promise(resolve => setTimeout(resolve, 600 * attempt));
        continue;
      }
      break;
    } catch (err) {
      if (attempt === 8) throw err;
      await new Promise(resolve => setTimeout(resolve, 600 * attempt));
    }
  }
  if (!response) {
    throw new Error(`创建空间 "${displayName}" 失败：未获得响应`);
  }
  if (!response.ok) {
    const body = await response.text();
    const isConflict = response.status === 409 || body.includes('already exists');
    if (!isConflict) {
      throw new Error(`创建空间 "${displayName}" 失败: ${response.status} ${body}`);
    }
  } else {
    const createData = await response.json().catch(() => ({}));
    const createdSpaceId =
      createData?.data?.space?.spaceId ||
      createData?.data?.space?.space_id ||
      createData?.space?.spaceId ||
      createData?.space?.space_id ||
      '';
    if (createdSpaceId) {
      rememberPreferredSpaceId(displayName, createdSpaceId);
    }
  }
  await waitForReachableSpaceByName(displayName);
});

When('我访问空间{string}的旧版创建环境路径', async ({ page }, spaceName: string) => {
  const space = await getSpaceByName(spaceName);
  const spaceId = extractSpaceId(space);
  await page.goto(`/spaces/${spaceId}/create-env`);
  await page.waitForLoadState('networkidle');
});

When('我访问空间{string}的成员管理页面', async ({ page }, spaceName: string) => {
  const space = await getSpaceByName(spaceName);
  const spaceId = extractSpaceId(space);
  await page.goto(`/spaces/${spaceId}/members`);
  await page.waitForLoadState('networkidle');
});

When('我访问空间{string}的空间设置页面', async ({ page }, spaceName: string) => {
  const space = await getSpaceByName(spaceName);
  const spaceId = extractSpaceId(space);
  await page.goto(`/spaces/${spaceId}/settings`);
  await page.waitForLoadState('networkidle');
});

When('我访问空间{string}下环境{string}的任务列表页面', async ({ page }, spaceName: string, envName: string) => {
  const space = await getSpaceByName(spaceName);
  const spaceId = extractSpaceId(space);
  const env = await getEnvByName(spaceId, envName);
  const envId = env.environmentId || env.environment_id || env.id;
  await page.goto(`/spaces/${spaceId}/envs/${envId}/tasks`);
  await page.waitForLoadState('networkidle');
});

When(
  '我访问空间{string}下环境{string}任务{string}的详情页面',
  async ({ page }, spaceName: string, envName: string, taskId: string) => {
    const space = await getSpaceByName(spaceName);
    const spaceId = extractSpaceId(space);
    const env = await getEnvByName(spaceId, envName);
    const envId = env.environmentId || env.environment_id || env.id;
    await page.goto(`/spaces/${spaceId}/envs/${envId}/tasks/${taskId}`);
    await page.waitForLoadState('networkidle');
  },
);

When('我在空间类型筛选中选择{string}', async ({ page }, optionLabel: string) => {
  const selectTrigger = page.locator('.filter-type .bk-select-trigger, .filter-type [role="textbox"]').first();
  await expect(selectTrigger).toBeVisible();
  await selectTrigger.click();
  const optionItem = page
    .locator('.bk-select-option:visible, li.bk-select-option:visible')
    .filter({ hasText: optionLabel })
    .first();
  await optionItem.waitFor({ state: 'visible', timeout: 5000 });
  await optionItem.evaluate(el => (el as HTMLElement).click());
  await page.waitForTimeout(300);
});

When('我清空空间搜索条件', async ({ page }) => {
  const searchInput = page.locator('input[type="search"], .filter-search input').first();
  await expect(searchInput).toBeVisible();
  await searchInput.fill('');
  await searchInput.press('Enter');
  await page.waitForTimeout(300);
});

When('我点击空间卡片{string}中的{string}按钮', async ({ page }, spaceName: string, actionName: string) => {
  const card = page.locator('.space-card, .portal-card').filter({ hasText: spaceName }).first();
  await expect(card).toHaveCount(1);
  await card.scrollIntoViewIfNeeded();
  await card.locator('button').filter({ hasText: actionName }).first().click();
  await page.waitForTimeout(600);
});

When('我清空实例名称', async ({ page }) => {
  const nameInput = page.locator('.modal-body .form-group').filter({ hasText: '实例名称' }).locator('input').first();
  await expect(nameInput).toBeVisible();
  await nameInput.fill('');
});

When('我点击组件详情页返回按钮', async ({ page }) => {
  const backBtn = page.locator('.back-bar button, .back-bar .btn-text').first();
  await expect(backBtn).toBeVisible();
  await backBtn.click();
});

Then('当前路径应匹配{string}', async ({ page }, pattern: string) => {
  const regex = new RegExp(pattern);
  await expect.poll(() => new URL(page.url()).pathname, { timeout: 8000 }).toMatch(regex);
});

Then('创建环境的{string}按钮应为禁用状态', async ({ page }, buttonName: string) => {
  const button = page.getByRole('button', { name: buttonName }).first();
  await expect(button).toBeDisabled();
});

Then('创建环境的{string}按钮应为可用状态', async ({ page }, buttonName: string) => {
  const button = page.getByRole('button', { name: buttonName }).first();
  await expect(button).toBeEnabled();
});

Then('空间卡片{string}应显示状态标签{string}', async ({ page }, spaceName: string, statusLabel: string) => {
  const card = page.locator('.space-card, .portal-card').filter({ hasText: spaceName }).first();
  await card.scrollIntoViewIfNeeded();
  await expect(card.locator('.space-card-badge').filter({ hasText: statusLabel }).first()).toBeVisible();
});

Then('空间列表应包含空间{string}', async ({ page }, spaceName: string) => {
  const card = page.locator('.space-card, .portal-card').filter({ hasText: spaceName });
  await expect(card).toHaveCount(1);
});

Then('空间列表不应包含空间{string}', async ({ page }, spaceName: string) => {
  const card = page.locator('.space-card, .portal-card').filter({ hasText: spaceName });
  await expect(card).toHaveCount(0);
});

Then('空间类型筛选应显示{string}', async ({ page }, optionLabel: string) => {
  const inputValue = page.locator('.filter-type input[role="textbox"], .filter-type input').first();
  if (await inputValue.count()) {
    await expect(inputValue).toHaveValue(optionLabel);
    return;
  }
  const filterValue = page.locator('.filter-type .bk-select-trigger').first();
  await expect(filterValue).toContainText(optionLabel);
});

Then('空间列表至少显示{int}个空间卡片', async ({ page }, count: number) => {
  const cards = page.locator('.space-card, .portal-card');
  await expect(cards.first()).toBeVisible({ timeout: 10000 });
  const actual = await cards.count();
  expect(actual).toBeGreaterThanOrEqual(count);
});

Then('空间选择器在空间列表页不应显示', async ({ page }) => {
  await expect(page.locator('.space-selector')).toHaveCount(0);
});

Then('空间选择器在非空间列表页应显示', async ({ page }) => {
  await expect(page.locator('.space-selector')).toBeVisible();
});

Then('组件创建对话框应保持打开', async ({ page }) => {
  const dialog = page.locator('.modal-dialog').filter({ hasText: '配置组件参数' }).first();
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole('button', { name: '确认创建' })).toBeVisible();
});
