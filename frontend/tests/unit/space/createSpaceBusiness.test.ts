import { describe, expect, it } from 'vitest';

import { getBusinessBizId, getBusinessName, mapBusinessOptions } from '@/views/space/components/createSpaceBusiness';

describe('createSpaceBusiness', () => {
  it('应兼容 camelCase 业务字段', () => {
    expect(
      mapBusinessOptions([
        {
          bkBizId: '2001',
          bkBizName: '蓝鲸游戏',
        },
      ]),
    ).toEqual([
      {
        label: '蓝鲸游戏 (2001)',
        value: 2001,
      },
    ]);
  });

  it('应兼容 snake_case 业务字段', () => {
    expect(getBusinessBizId({ bk_biz_id: 2002 })).toBe(2002);
    expect(getBusinessName({ bk_biz_name: '蓝鲸平台' })).toBe('蓝鲸平台');
  });

  it('应兼容字符串业务 ID', () => {
    expect(getBusinessBizId({ bkBizId: '100133' })).toBe(100133);
    expect(getBusinessBizId({ bkBizId: ' 398 ' })).toBe(398);
  });

  it('缺少必要字段时应过滤掉无效选项', () => {
    expect(
      mapBusinessOptions([
        { bkBizId: 0, bkBizName: '零值业务' },
        { bkBizId: 2003 },
        { bkBizName: '缺少 ID' },
      ]),
    ).toEqual([
      {
        label: '零值业务 (0)',
        value: 0,
      },
    ]);
  });
});
