import { describe, expect, it } from 'vitest';

import { getSpaceUsagePercent } from '@/views/home/spaceUsage';

describe('spaceUsage', () => {
  it('应使用 camelCase 配额字段计算资源使用率', () => {
    expect(
      getSpaceUsagePercent({
        quota: { maxEnvironments: 100 },
        statistics: { environmentCount: 10 },
      }),
    ).toBe(10);
  });

  it('应兼容 snake_case 配额和统计字段', () => {
    expect(
      getSpaceUsagePercent({
        quota: { max_environments: 20 },
        statistics: { environment_count: 4 },
      }),
    ).toBe(20);
  });

  it('缺少配额时应回退到默认值 10', () => {
    expect(
      getSpaceUsagePercent({
        statistics: { environmentCount: 3 },
      }),
    ).toBe(30);
  });
});
