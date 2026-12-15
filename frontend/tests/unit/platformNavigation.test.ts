import { createMemoryHistory, createRouter } from 'vue-router';
import { describe, expect, it, vi } from 'vitest';

import { routePaths } from '@/router/constants';
import { routes } from '@/router/routes';

vi.mock('@/layouts/MainLayout.vue', () => ({ default: {} }));
vi.mock('@/views/market/ComponentDetail.vue', () => ({ default: {} }));
vi.mock('@/views/audit/AuditLog.vue', () => ({ default: {} }));

const router = createRouter({ history: createMemoryHistory(), routes });

describe('平台导航', () => {
  it('平台入口无需空间，空间上下文写入查询条件', () => {
    expect(router.resolve(routePaths.componentMarket()).fullPath).toBe('/component-market');
    expect(router.resolve(routePaths.audit('team')).fullPath).toBe('/audit?spaceId=team');
    expect(router.resolve(routePaths.componentMarketDetail('team', 'mysql')).fullPath).toBe(
      '/component-market/mysql?spaceId=team',
    );
  });

  it('旧书签保留空间和模板', async () => {
    await router.push('/spaces/team/market/mysql');
    expect(router.currentRoute.value.fullPath).toBe('/component-market/mysql?spaceId=team');
    await router.push('/spaces/team/audit');
    expect(router.currentRoute.value.fullPath).toBe('/audit?spaceId=team');
  });
});
