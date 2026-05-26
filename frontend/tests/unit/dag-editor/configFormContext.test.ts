import { describe, expect, it } from 'vitest';

import { buildSchemaFormContext } from '@/components/dag-editor/editor/configFormContext';

describe('buildSchemaFormContext', () => {
  it('应暴露 bkBizId、spaceId 和 environmentId', () => {
    expect(
      buildSchemaFormContext({
        bkBizId: 2001,
        environmentId: 'env-1',
        spaceId: 'space-1',
      }),
    ).toEqual({
      bkBizId: 2001,
      environmentId: 'env-1',
      spaceId: 'space-1',
    });
  });

  it('未绑定业务时不应注入无效 bkBizId', () => {
    expect(
      buildSchemaFormContext({
        bkBizId: 0,
        environmentId: 'env-1',
        spaceId: 'space-1',
      }),
    ).toEqual({
      bkBizId: 0,
      environmentId: 'env-1',
      spaceId: 'space-1',
    });
  });

  it('bkBizId 为 null 时不应包含该属性', () => {
    expect(
      buildSchemaFormContext({
        bkBizId: null,
        environmentId: 'env-1',
        spaceId: 'space-1',
      }),
    ).toEqual({
      environmentId: 'env-1',
      spaceId: 'space-1',
    });
  });
});
