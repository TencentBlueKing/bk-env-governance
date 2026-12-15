import { expect, type Page } from '@playwright/test';
import { createBdd } from 'playwright-bdd';

import type { AvatarTemplateBlueprint } from '../../src/views/workbench/avatarTemplate';

const { Given, When, Then } = createBdd();
const space = { spaceId: 'avatar-fixture', name: 'avatar-fixture', displayName: 'Avatar 测试空间', status: 'active' };
const api = `/api/v1/spaces/${space.spaceId}/environment-templates`;
const saas = `/saas-api/v1/spaces/${space.spaceId}/workbench/templates`;
const instantiate = `/api/v1/spaces/${space.spaceId}/environments/from-template`;
const legacyYaml = 'version: "2"\nkind: Environment\nmetadata: {}\ncomponents: [{name: redis}]\n';
const defaultFile = 'PORT=2000\nREGION=test\n';

function input(page: Page, label: string) {
  return page.locator('.bk-form-item').filter({ hasText: label }).getByRole('textbox');
}

function edit(page: Page, name: string) {
  return page.getByRole('row').filter({ hasText: name }).getByRole('button', { name: '编辑', exact: true }).click();
}

Given('我打开有独立测试数据的 Avatar 环境模板页', async ({ page }) => {
  const legacy = { templateId: 'old', name: 'old-template', displayName: '旧模板', version: '1.0.0', enabled: true, manifestYaml: legacyYaml };
  const templates: (typeof legacy & { variables?: { name: string; type: string; defaultValue: string }[] })[] = [legacy];
  let blueprint: AvatarTemplateBlueprint;
  const mutations: string[] = [];

  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname;
    if (!path.startsWith('/api/')) return route.continue();
    const method = route.request().method();
    if (path === instantiate && method === 'POST') {
      const { dryRun } = route.request().postDataJSON();
      const data = dryRun
        ? { dryRun: true, renderedYaml: 'kind: Environment', summary: { create: 2 } }
        : { dryRun: false, environment: { environmentId: 'new-env' } };
      return route.fulfill({ json: { data } });
    }
    if (method !== 'GET' && !path.endsWith('/permissions/check')) {
      return route.fulfill({ status: 501, json: { message: `非预期的平台写请求：${method} ${path}` } });
    }
    let data: unknown = {};
    if (path === '/api/v1/spaces') data = { spaces: [space], total: 1 };
    else if (path === `/api/v1/spaces/${space.spaceId}`) data = { space };
    else if (path === api) data = { templates, total: templates.length };
    else if (path.startsWith(`${api}/`)) data = { template: templates.find(row => path === `${api}/${row.templateId}`) };
    else if (path.endsWith('/permissions/check')) data = { allowed: true, results: {} };
    return route.fulfill({ json: { data } });
  });
  await page.route('**/saas-api/**', async route => {
    const { pathname } = new URL(route.request().url());
    const method = route.request().method();
    if (pathname.endsWith('/workbench/config')) {
      return route.fulfill({ json: {
        spaceId: space.spaceId, avatarView: true, supportsAvatarView: true, isSpaceAdmin: true,
        defaultView: 'avatar', opsScripts: [], availablePacks: [], versionCatalog: [],
      } });
    }
    if (pathname === `${saas}/old` && method === 'GET') {
      return route.fulfill({ json: { data: {
        template: legacy,
        blueprint: {
          ...legacy, sandbox: {}, tcaplus: {}, clb: {}, binaryApp: { configFiles: null },
          extraComponents: ['redis'], unmappedWarnings: ['缺少沙箱实例组件'],
        },
      } } });
    }
    if (pathname === `${saas}/new` && method === 'GET') {
      return route.fulfill({ json: { data: { template: templates[1], blueprint } } });
    }
    if ((pathname === saas && method === 'POST') || (pathname === `${saas}/new` && method === 'PUT')) {
      mutations.push(method);
      blueprint = route.request().postDataJSON() as AvatarTemplateBlueprint;
      expect(blueprint.sandbox.image).toBe('registry.example/avatar:v1');
      expect(blueprint.sandbox.replicas).toBe(2);
      expect(blueprint.sandbox.dataDisks).toEqual([{ name: 'game', mountPath: '/data-1', size: 100 }]);
      expect(blueprint.binaryApp.configFiles).toEqual([{
        targetPath: '/data/game/game.env', content: defaultFile,
      }]);
      expect(blueprint).not.toHaveProperty('blueprint');
      expect(blueprint).not.toHaveProperty('template');
      expect(mutations).toEqual(method === 'POST' ? ['POST'] : ['POST', 'PUT']);
      templates[1] = {
        templateId: 'new', name: blueprint.name, displayName: blueprint.displayName,
        version: blueprint.version, enabled: blueprint.enabled, manifestYaml: legacyYaml,
      };
      return route.fulfill({ status: method === 'POST' ? 201 : 200, json: { data: { blueprint, template: templates[1] } } });
    }
    return route.fulfill({ status: 404, json: { message: `未配置的 SaaS 测试路由：${method} ${pathname}` } });
  });
  await page.goto(`/spaces/${space.spaceId}/templates`);
  await expect(page.getByText('与默认视图共享空间环境模板', { exact: false })).toBeVisible();
});

When('我填写并保存 Avatar 模板', async ({ page }) => {
  await page.getByRole('button', { name: '新建模板', exact: true }).click();
  await input(page, '模板标识').fill('avatar-demo');
  await input(page, '显示名称').fill('Avatar 新模板');
  await input(page, '基础镜像').fill('registry.example/avatar:v1');
  await page.locator('.bk-form-item').filter({ hasText: '实例数量' }).locator('input').fill('2');
  await page.getByRole('button', { name: '添加数据盘', exact: true }).click();
  await input(page, '数据盘名称（可选）').fill('game');
  await input(page, '挂载路径（可选）').fill('/data-1');
  await page.getByRole('button', { name: '添加配置文件', exact: true }).click();
  await input(page, '目标路径').fill('/data/game/game.env');
  await page.locator('.bk-form-item').filter({ hasText: '配置文件内容' }).locator('textarea').fill(defaultFile);
  await page.getByRole('button', { name: '保存', exact: true }).click();
});

Then('Avatar 新模板出现在共享列表', async ({ page }) => {
  const row = page.getByRole('row').filter({ hasText: 'Avatar 新模板' });
  await expect(row.getByRole('button', { name: '创建环境', exact: true })).toBeEnabled();
});

When('我打开新模板的 Avatar 编辑表单并重命名', async ({ page }) => {
  await edit(page, 'Avatar 新模板');
  await expect(input(page, '显示名称')).toHaveValue('Avatar 新模板');
  await input(page, '显示名称').fill('Avatar 已编辑');
  await page.getByRole('button', { name: '保存', exact: true }).click();
});

Then('Avatar 模板通过 SaaS 更新并刷新共享列表', async ({ page }) => {
  await expect(page.getByRole('row').filter({ hasText: 'Avatar 已编辑' })).toBeVisible();
});

When('我从已编辑的模板创建环境并覆盖多行文件参数', async ({ page }) => {
  const row = page.getByRole('row').filter({ hasText: 'Avatar 已编辑' });
  await row.getByRole('button', { name: '创建环境', exact: true }).click();
  await input(page, '环境标识').fill('avatar-env');
  await input(page, '显示名称').fill('Avatar 实例化环境');
});

Then('平台预检及创建请求均保留完整多行正文', async ({ page }) => {
  for (const [label, dryRun] of [['预检', true], ['创建环境', false]] as const) {
    const [response] = await Promise.all([
      page.waitForResponse(result => new URL(result.url()).pathname === instantiate && result.request().method() === 'POST'),
      page.locator('.bk-sideslider').getByRole('button', { name: label, exact: true }).click(),
    ]);
    expect(response.ok()).toBe(true);
    expect(response.request().postDataJSON()).toMatchObject({
      dryRun, name: 'avatar-env', templateId: 'new',
    });
  }
  await expect(page.getByText('环境已创建', { exact: true })).toBeVisible();
});

When('我打开旧模板的 Avatar 编辑表单', async ({ page }) => { await edit(page, '旧模板'); });

Then('Avatar 表单提示不兼容配置且无法保存', async ({ page }) => {
  await expect(page.getByText('缺少沙箱实例组件')).toBeVisible();
  await expect(page.getByRole('button', { name: '保存', exact: true })).toBeDisabled();
});

When('我切换到默认 YAML 表单', async ({ page }) => {
  await page.getByRole('button', { name: '切换为标准编辑', exact: true }).click();
});

Then('默认 YAML 表单保留了旧模板原文', async ({ page }) => {
  await expect(page.getByRole('textbox', { name: 'Manifest YAML' })).toHaveValue(legacyYaml);
});
