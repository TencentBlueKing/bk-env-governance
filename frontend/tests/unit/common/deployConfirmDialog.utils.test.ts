import { describe, expect, it } from 'vitest';

import { getPendingChangeComponentType, getPendingChangesList } from '@/components/common/deployConfirmDialog.utils';

describe('deployConfirmDialog utils', () => {
  it('应只保留存在待发布变更的组件，并映射出 componentType', () => {
    expect(
      getPendingChangesList([
        {
          componentId: 'cmp-1',
          name: 'gslb',
          displayName: 'gslb',
          componentType: 'gslb',
          hasPendingChanges: true,
          pendingChangeType: 'add',
        },
        {
          componentId: 'cmp-2',
          name: 'cluster',
          displayName: 'cluster',
          componentType: 'cluster',
          hasPendingChanges: false,
          pendingChangeType: '',
        },
      ]),
    ).toEqual([
      expect.objectContaining({
        componentId: 'cmp-1',
        name: 'gslb',
        displayName: 'gslb',
        componentType: 'gslb',
        pendingChangeType: 'add',
      }),
    ]);
  });

  it('应优先使用 componentType 展示组件类型', () => {
    expect(
      getPendingChangeComponentType({
        category: 'network',
        componentType: 'clb',
      }),
    ).toBe('clb');
  });

  it('组件类型字段缺失时应展示占位符', () => {
    expect(
      getPendingChangeComponentType({
        category: 'middleware',
      }),
    ).toBe('-');
  });
});
