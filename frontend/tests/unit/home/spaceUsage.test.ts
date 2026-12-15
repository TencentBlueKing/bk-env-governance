import { describe, expect, it } from 'vitest';

import { spaceMetrics } from '@/views/home/spaceUsage';

describe('空间卡片用量', () => {
  it('无配额时只展示数量并按是否为 0 区分样式级别', () => {
    expect(spaceMetrics({ statistics: { environmentCount: 3, componentCount: 0 } })).toEqual([
      { label: '环境', count: 3, limit: 0, percent: 0, tone: 'normal' },
      { label: '组件', count: 0, limit: 0, percent: 0, tone: 'zero' },
    ]);
  });

  it('支持两种字段命名并分别取环境与组件配额', () => {
    expect(
      spaceMetrics({
        statistics: { environment_count: 4, componentCount: 18 },
        quota: { max_environments: 10, maxComponents: 40 },
      }),
    ).toEqual([
      { label: '环境', count: 4, limit: 10, percent: 40, tone: 'normal' },
      { label: '组件', count: 18, limit: 40, percent: 45, tone: 'normal' },
    ]);
  });

  it('按阈值区分预警与满载状态', () => {
    expect(
      spaceMetrics({
        statistics: { environmentCount: 14, componentCount: 100 },
        quota: { maxEnvironments: 15, maxComponents: 100 },
      }),
    ).toEqual([
      { label: '环境', count: 14, limit: 15, percent: 93, tone: 'warning' },
      { label: '组件', count: 100, limit: 100, percent: 100, tone: 'danger' },
    ]);
  });
});
