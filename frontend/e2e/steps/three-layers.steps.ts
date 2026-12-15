import { expect, type Page } from '@playwright/test';
import { createBdd } from 'playwright-bdd';
import { installLayerFixtures } from '../fixtures/threeLayers';

const { Given, When, Then, After } = createBdd();
const states = new WeakMap<Page, Awaited<ReturnType<typeof installLayerFixtures>>>();
const failures = new WeakMap<Page, string[]>();
const body = (page: Page) => page.locator('body').first();
const open = (page: Page, suffix = '') => page.goto(`/spaces/ui-space${suffix}`);

Given('已安装三层页面隔离数据', async ({ page }) => {
  states.set(page, await installLayerFixtures(page));
  failures.set(page, []);
  page.on('pageerror', error => failures.get(page)?.push(error.message));
});
Given('三层实例接口暂时失败', async ({ page }) => { states.get(page)!.failComponents = true; });
Given('三层页面视口宽度为 {int}', async ({ page }, width: number) => { await page.setViewportSize({ width, height: 940 }); });
When('我打开三层环境列表', async ({ page }) => { await open(page); });
When('我打开三层模板市场', async ({ page }) => { await open(page, '/market'); });
When('我打开三层详情实例列表', async ({ page }) => { await open(page, '/envs/ui-env/components'); });
When('我打开三层拓扑', async ({ page }) => { await open(page, '/envs/ui-env/topology'); });
Then('三层环境列表展示完整实例总数和创建时间', async ({ page }) => {
  await expect(page.getByRole('columnheader', { name: '实例总数' })).toBeVisible();
  await expect(page.getByRole('columnheader', { name: '创建时间' })).toBeVisible();
  const rows = page.getByRole('row');
  await expect(rows.filter({ hasText: 'production' })).toContainText('7');
  await expect(rows.filter({ hasText: 'staging' })).toContainText('5');
  await expect(rows.filter({ hasText: 'development' })).toContainText('3');
  await expect(body(page)).not.toContainText('健康评分');
});
When('我进入三层生产环境', async ({ page }) => {
  await page.getByRole('row').filter({ hasText: 'production' }).getByRole('link', { name: '进入', exact: true }).click();
});
Then('三层详情默认显示组件列表', async ({ page }) => { await expect(page).toHaveURL(/\/ui-env\/components$/); });
Then('三层市场显示七个模板', async ({ page }) => { await expect(page.getByTestId('market-template-card')).toHaveCount(7); });
When('我筛选三层市场中的应用', async ({ page }) => { await page.locator('.bk-radio-group label').filter({ hasText: '应用' }).click(); });
Then('三层市场只显示两个应用模板', async ({ page }) => { await expect(page.getByTestId('market-template-card')).toHaveCount(2); });
When('我搜索三层市场模板 {string}', async ({ page }, value: string) => { await page.getByRole('searchbox', { name: '搜索模板名称、标识或描述' }).fill(value); });
Then('三层市场仅显示二进制应用', async ({ page }) => {
  await expect(page.getByTestId('market-template-card')).toHaveCount(1);
  await expect(page.getByTestId('market-template-card')).toContainText('二进制应用');
});
When('我筛选三层详情中的应用', async ({ page }) => {
  await expect(page.getByTestId('instance-name')).toHaveCount(7);
  await page.locator('.bk-radio-group label').filter({ hasText: '应用' }).click();
});
Then('三层详情保留失败和修改草稿', async ({ page }) => {
  await expect(page.getByTestId('instance-name')).toHaveCount(2);
  const row = page.getByRole('row').filter({ hasText: 'app_svr' });
  await expect(row).toContainText('失败');
  await expect(row).toContainText('修改草稿');
});
Then('三层拓扑展示七个实例七条引用', async ({ page }) => {
  await expect(page.locator('[data-testid="topology-instance"]:visible')).toHaveCount(7);
  const result = await page.evaluate(() => {
    const graph = window.__x6_graph__;
    return graph.getEdges().map(edge => ({ source: edge.getSourceCellId(), target: edge.getTargetCellId(), type: edge.getData().relationType }));
  });
  expect(result).toHaveLength(7);
  expect(result.filter(edge => edge.type === 'carrier')).toHaveLength(2);
  expect(result).toContainEqual({ source: 'cmp-binary', target: 'cmp-clb', type: 'reference' });
});
When('我选中三层拓扑的二进制应用', async ({ page }) => {
  await page.getByRole('button', { name: '适配画布', exact: true }).click();
  await page.locator('[data-component-id="cmp-binary"]:visible').click();
});
Then('三层拓扑仅选中自身且支持缩放重置', async ({ page }) => {
  const selected = await page.evaluate(() => window.__x6_graph__.getNodes().filter(node => node.getData()?._selected).map(node => node.id));
  expect(selected).toEqual(['cmp-binary']);
  await page.getByRole('button', { name: '缩小', exact: true }).click();
  expect(await page.evaluate(() => window.__x6_graph__.zoom())).toBeLessThan(1);
  await page.getByRole('button', { name: '放大', exact: true }).click();
  expect(await page.evaluate(() => window.__x6_graph__.zoom())).toBe(1);
  await page.getByRole('button', { name: '缩小', exact: true }).click();
  await page.getByRole('button', { name: '重置缩放', exact: true }).click();
  expect(await page.evaluate(() => window.__x6_graph__.zoom())).toBe(1);
});
Then('三层实例列表显示重试而不是空环境', async ({ page }) => {
  await expect(page.getByTestId('retry-components')).toBeVisible();
  await expect(body(page)).not.toContainText('环境暂无实例');
});
When('三层实例接口恢复后我重试', async ({ page }) => {
  states.get(page)!.failComponents = false;
  await page.getByTestId('retry-components').click();
});
Then('三层详情展示完整七个实例', async ({ page }) => { await expect(page.getByTestId('instance-name')).toHaveCount(7); });
Then('三层市场显示无结果并支持清空筛选', async ({ page }) => {
  await expect(page.getByTestId('market-template-card')).toHaveCount(0);
  await page.getByRole('button', { name: '清空筛选', exact: true }).click();
  await expect(page.getByTestId('market-template-card')).toHaveCount(7);
});
When('我依次浏览三层四个页面', async ({ page, $testInfo }) => {
  for (const [name, suffix] of [['space', ''], ['market', '/market'], ['detail', '/envs/ui-env/components'], ['topology', '/envs/ui-env/topology']]) {
    await open(page, suffix);
    await expect(body(page)).toContainText('业务中台');
    if (name === 'market') await expect(page.getByTestId('market-template-card')).toHaveCount(7);
    if (name === 'detail') await expect(page.getByTestId('instance-name')).toHaveCount(7);
    if (name === 'topology') {
      await expect(page.locator('[data-testid="topology-instance"]:visible')).toHaveCount(7);
      await page.getByRole('button', { name: '适配画布', exact: true }).click();
    }
    const width = page.viewportSize()!.width;
    await page.screenshot({ path: $testInfo.outputPath(`${name}-${width}.png`), fullPage: true });
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width + 1);
  }
});
Then('三层页面内容可见且无页面级横向溢出', async ({ page }) => { await expect(body(page)).not.toHaveText(''); });
After({ tags: '@three-layers' }, async ({ page }) => {
  expect(states.get(page)?.mutations).toEqual([]);
  expect(failures.get(page)).toEqual([]);
});
