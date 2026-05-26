import { expect } from '@playwright/test';
import { createBdd } from 'playwright-bdd';
import {
  rememberPreferredSpaceId,
  uniqueSpaceName,
  waitForEnvironmentReadyByName,
  waitForReachableSpaceByName,
} from './space-api.utils';

const { Given, When, Then } = createBdd();

const API_BASE = 'http://127.0.0.1:8080';

async function gotoUntilNoNotFoundError(page: any, url: string, maxRetry = 5) {
  for (let attempt = 1; attempt <= maxRetry; attempt++) {
    await page.goto(url);
    await page.waitForLoadState('networkidle');
    const errorState = page.locator('.error-state').first();
    const hasErrorState = await errorState
      .count()
      .then((c: number) => c > 0)
      .catch(() => false);
    if (!hasErrorState) {
      return;
    }
    const errorText = (await errorState.textContent().catch(() => '')) || '';
    const isNotFound =
      errorText.includes('ENV-NF-002') || errorText.includes('404') || errorText.includes('空间不存在');
    if (!isNotFound || attempt === maxRetry) {
      return;
    }
    await page.waitForTimeout(800 * attempt);
  }
}

// ==================== 导航步骤 ====================

Given('我在{string}页面', async ({ page }, path: string) => {
  await page.goto(`/${path}`);
  await page.waitForLoadState('networkidle');
});

Given('我在空间{string}的详情页', async ({ page }, spaceName: string) => {
  const space = await waitForReachableSpaceByName(spaceName);
  const spaceId = space.spaceId || space.space_id;
  await gotoUntilNoNotFoundError(page, `/spaces/${spaceId}`);
});

// ==================== 点击步骤 ====================

When('我点击{string}按钮', async ({ page }, name: string) => {
  // 兼容文案调整：部分页面由“下一步”改为“保存并下一步”
  if (name === '下一步') {
    const aliasBtn = page.getByRole('button', { name: /保存并下一步|下一步/ }).first();
    await expect(aliasBtn).toBeVisible();
    const inCreateEnvPage = /\/spaces\/[^/]+\/(create-env|envs\/create)/.test(page.url());
    const currentSpaceId = (page.url().match(/\/spaces\/([^/]+)\/(?:create-env|envs\/create)/) || [])[1] || '';
    // 环境服务在空间刚创建时可能短暂返回 ENV-NF-002，这里做有限重试避免偶发失败
    if (inCreateEnvPage && currentSpaceId) {
      for (let attempt = 1; attempt <= 5; attempt++) {
        const createEnvRespPromise = page
          .waitForResponse(
            resp => {
              const req = resp.request();
              return (
                req.method() === 'POST' && new RegExp(`/api/v1/spaces/${currentSpaceId}/environments$`).test(resp.url())
              );
            },
            { timeout: 10000 },
          )
          .catch(() => null);
        await aliasBtn.click();
        const createEnvResp = await createEnvRespPromise;
        if (!createEnvResp) {
          throw new Error('点击“下一步”后 10 秒内未捕获到创建环境接口请求');
        }
        if (createEnvResp.ok()) {
          return;
        }
        const body = await createEnvResp.text();
        const isSpaceNotReady = createEnvResp.status() === 404 && body.includes('ENV-NF-002');
        const isServiceUnavailable = createEnvResp.status() >= 500 || body.includes('UNAVAILABLE');
        if ((isSpaceNotReady || isServiceUnavailable) && attempt < 5) {
          await page.waitForTimeout(800 * attempt);
          continue;
        }
        throw new Error(`创建环境接口失败: ${createEnvResp.status()} ${body}`);
      }
      return;
    }
    await aliasBtn.click();
    return;
  }
  await page.getByRole('button', { name }).first().click();
});

// ==================== 输入步骤 ====================

When('我在搜索框中输入{string}', async ({ page }, text: string) => {
  const searchInput = page.locator('input[type="search"], .filter-search input');
  await searchInput.fill(text);
  await searchInput.press('Enter');
  // 等待搜索结果刷新
  await page.waitForTimeout(500);
});

// ==================== 断言步骤 ====================

Then('页面标题应包含{string}', async ({ page }, text: string) => {
  await expect(page).toHaveTitle(new RegExp(text));
});

Then('我应该看到{string}', async ({ page }, text: string) => {
  const candidates = page.getByText(text, { exact: false });
  await expect
    .poll(
      async () => {
        const count = await candidates.count();
        for (let i = 0; i < count; i++) {
          if (await candidates.nth(i).isVisible()) {
            return true;
          }
        }
        return false;
      },
      { timeout: 5000 },
    )
    .toBeTruthy();
});

Then('我不应该看到{string}', async ({ page }, text: string) => {
  await expect(page.getByText(text, { exact: true })).not.toBeVisible();
});

// ==================== API 预置数据步骤 ====================

Given('系统中存在名为{string}的空间', async ({}, name: string) => {
  const createPayload = {
    name: uniqueSpaceName(name),
    display_name: name,
    description: `E2E 测试自动创建 - ${name}`,
    owner: 'current-user',
  };
  let createResp: Response | null = null;
  for (let attempt = 1; attempt <= 8; attempt++) {
    try {
      createResp = await fetch(`${API_BASE}/api/v1/spaces`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(createPayload),
      });
      if (createResp.status >= 500 && attempt < 8) {
        await new Promise(resolve => setTimeout(resolve, 600 * attempt));
        continue;
      }
      break;
    } catch (err) {
      if (attempt === 8) throw err;
      await new Promise(resolve => setTimeout(resolve, 600 * attempt));
    }
  }
  if (!createResp) {
    throw new Error(`创建空间 "${name}" 失败：未获得响应`);
  }

  if (createResp.ok) {
    const createData = await createResp.json().catch(() => ({}));
    const createdSpaceId =
      createData?.data?.space?.spaceId ||
      createData?.data?.space?.space_id ||
      createData?.space?.spaceId ||
      createData?.space?.space_id ||
      '';
    if (createdSpaceId) {
      rememberPreferredSpaceId(name, createdSpaceId);
    }
  } else {
    const body = await createResp.text();
    const isConflict = createResp.status === 409 || body.includes('already exists');
    if (!isConflict) {
      throw new Error(`创建空间 "${name}" (name=${createPayload.name}) 失败: ${createResp.status} ${body}`);
    }
  }
  await waitForReachableSpaceByName(name);
});

Given('空间{string}下存在环境{string}', async ({}, spaceName: string, envName: string) => {
  const space = await waitForReachableSpaceByName(spaceName);
  const spaceId = space.spaceId || space.space_id;
  const response = await fetch(`${API_BASE}/api/v1/spaces/${spaceId}/environments`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      name: envName,
      display_name: envName,
      description: `E2E 测试自动创建 - ${envName}`,
    }),
  });
  if (!response.ok) {
    const body = await response.text();
    // 如果是重复创建（已存在），忽略错误
    if (response.status !== 409 && !body.includes('already exists')) {
      throw new Error(`创建环境 "${envName}" 失败: ${response.status} ${body}`);
    }
  }
  await waitForEnvironmentReadyByName(spaceId, envName);
});
