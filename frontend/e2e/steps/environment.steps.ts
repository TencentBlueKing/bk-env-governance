import { expect } from '@playwright/test';
import { createBdd } from 'playwright-bdd';
import {
  extractSpaceId,
  fetchSpaces,
  isSpaceReachable,
  waitForEnvironmentReadyByName,
  waitForReachableSpaceByName,
} from './space-api.utils';

const { Given, When, Then } = createBdd();

const API_BASE = 'http://127.0.0.1:8080';

async function gotoEnvDetailWithRetry(page: any, spaceId: string, envId: string, maxRetry = 5) {
  const url = `/spaces/${spaceId}/envs/${envId}`;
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

async function findEnvInSpace(spaceId: string, envName: string) {
  const envsResp = await fetch(`${API_BASE}/api/v1/spaces/${spaceId}/environments?page=1&pageSize=200`);
  if (!envsResp.ok) return null;
  const envsData = await envsResp.json();
  const envs = envsData.data?.environments || [];
  return envs.find((e: any) => e.name === envName || (e.displayName || e.display_name) === envName) || null;
}

async function canOpenEnvironment(spaceId: string, envId: string) {
  const detailResp = await fetch(`${API_BASE}/api/v1/spaces/${spaceId}/environments/${envId}`);
  return detailResp.ok;
}

// ==================== 环境导航步骤 ====================

Given('我在空间{string}的创建环境页面', async ({ page }, spaceName: string) => {
  const space = await waitForReachableSpaceByName(spaceName);
  const spaceId = extractSpaceId(space);
  await page.goto(`/spaces/${spaceId}/create-env`);
  await page.waitForLoadState('networkidle');
});

Given('我在环境{string}的详情页', async ({ page }, envName: string) => {
  const spaces = await fetchSpaces();

  for (const space of spaces) {
    const spaceId = extractSpaceId(space);
    if (!spaceId || !(await isSpaceReachable(spaceId))) {
      continue;
    }
    const env = await findEnvInSpace(spaceId, envName);
    if (env) {
      const envId = env.environmentId || env.environment_id || env.id || '';
      const envSpaceId = env.spaceId || env.space_id || spaceId;
      if (envId && (await canOpenEnvironment(envSpaceId, envId))) {
        await gotoEnvDetailWithRetry(page, envSpaceId, envId);
        return;
      }
    }
  }
  throw new Error(`环境 "${envName}" 不存在`);
});

Given('我在空间{string}中环境{string}的详情页', async ({ page }, spaceName: string, envName: string) => {
  const space = await waitForReachableSpaceByName(spaceName);
  const spaceId = extractSpaceId(space);
  const env = await waitForEnvironmentReadyByName(spaceId, envName);
  const envId = env.environmentId || env.environment_id || env.id || '';
  if (!envId) {
    throw new Error(`环境 "${envName}" 缺少可用ID`);
  }
  await gotoEnvDetailWithRetry(page, spaceId, envId);
});

// ==================== 环境表单步骤 ====================

When('我填写环境名称为{string}', async ({ page }, name: string) => {
  const formItem = page.locator('.bk-form-item').filter({ hasText: '环境名称' });
  const input = formItem.locator('input');
  await input.fill(name);
});

When('我填写环境显示名称为{string}', async ({ page }, name: string) => {
  const formItem = page.locator('.bk-form-item').filter({ hasText: '显示名称' });
  const input = formItem.locator('input');
  await input.fill(name);
});

// ==================== 环境断言步骤 ====================

Then('环境名称输入框应包含{string}', async ({ page }, value: string) => {
  const formItem = page.locator('.bk-form-item').filter({ hasText: '环境名称' });
  const input = formItem.locator('input');
  await expect(input).toHaveValue(value);
});

// ==================== 环境详情操作按钮步骤 ====================

Then('我应该看到{string}按钮', async ({ page }, name: string) => {
  const button = page.getByRole('button', { name }).or(page.locator('button').filter({ hasText: name }));
  await expect(button.first()).toBeVisible();
});

// ==================== 环境详情标签页步骤 ====================

Then('环境标签页{string}应处于激活状态', async ({ page }, tabName: string) => {
  const tab = page.locator('.env-detail-tab .bk-tab-header-item').filter({ hasText: tabName });
  await expect(tab.first()).toHaveClass(/bk-tab-header--active/);
});

When('我点击环境标签页{string}', async ({ page }, tabName: string) => {
  const tab = page.locator('.env-detail-tab .bk-tab-header-item').filter({ hasText: tabName });
  await tab.first().click();
  await page.waitForTimeout(300);
});
