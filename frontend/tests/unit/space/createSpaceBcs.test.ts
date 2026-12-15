import { beforeEach, describe, expect, it, vi } from 'vitest';

import { CreateSpace } from '@/api/spaceservice/api';
import {
  BCS_SOURCE_BIND,
  BCS_SOURCE_CREATE,
  BCS_SOURCE_NONE,
  CREATE_SPACE_TIMEOUT_MS,
  buildCreatedBcsProjectCode,
  buildCreateSpaceBcsProject,
  submitCreateSpace,
} from '@/views/space/components/createSpaceBcs';

vi.mock('@/api/spaceservice/api', () => ({
  CreateSpace: vi.fn(),
}));

describe('buildCreateSpaceBcsProject', () => {
  it('不指定时省略 bcsProject', () => {
    expect(buildCreateSpaceBcsProject(BCS_SOURCE_NONE, 'alpha')).toBeUndefined();
  });

  it('绑定已有时带 sourceType=bind 与 projectCode', () => {
    expect(buildCreateSpaceBcsProject(BCS_SOURCE_BIND, 'alpha')).toEqual({
      sourceType: 'bind',
      projectCode: 'alpha',
    });
  });

  it('绑定但未选项目时不带 bcsProject', () => {
    expect(buildCreateSpaceBcsProject(BCS_SOURCE_BIND, '')).toBeUndefined();
  });

  it('选新建时载荷带 sourceType=create 与自动标识', () => {
    expect(buildCreateSpaceBcsProject(BCS_SOURCE_CREATE, buildCreatedBcsProjectCode('demo'))).toEqual({
      sourceType: 'create',
      projectCode: 'bkenv-demo',
    });
  });
});

describe('buildCreatedBcsProjectCode', () => {
  it('按空间名称自动生成标识', () => {
    expect(buildCreatedBcsProjectCode('demo')).toBe('bkenv-demo');
  });
});

describe('submitCreateSpace', () => {
  beforeEach(() => {
    vi.mocked(CreateSpace).mockReset();
    vi.mocked(CreateSpace).mockResolvedValue({ space: { spaceId: 'space-1' } });
  });

  it('覆盖全局 30 秒超时，单独使用 110 秒', async () => {
    const request = { name: 'demo', displayName: '演示' };
    await submitCreateSpace(request);

    expect(CREATE_SPACE_TIMEOUT_MS).toBe(110_000);
    expect(CreateSpace).toHaveBeenCalledWith(request, expect.objectContaining({ timeout: 110_000 }));
  });

  // 中断会留下已建好但未绑定的 BCS 项目，且同名重试被 AlreadyExists 卡死，故不随路由取消。
  it('不随路由跳转取消', async () => {
    await submitCreateSpace({ name: 'demo' });

    expect(CreateSpace).toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({ cancelOnRouteChange: false }),
    );
  });
});
