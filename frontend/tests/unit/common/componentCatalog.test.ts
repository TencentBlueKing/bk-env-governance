import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AxiosError, CanceledError } from 'axios';

import { GetTemplate, ListInstances, ListSpaceScopedComponents, ListTemplates } from '@/api/componentservice/api';
import { HttpRequestError } from '@/api/errors';
import { resolveComponentLayer } from '@/constants/componentLayers';
import {
  loadEnvironmentInstances,
  loadInstanceTemplates,
  loadPublishedTemplates,
  loadSpaceScopedInstances,
} from '@/services/componentCatalog';

vi.mock('@/api/componentservice/api', () => ({
  GetTemplate: vi.fn(),
  ListInstances: vi.fn(),
  ListSpaceScopedComponents: vi.fn(),
  ListTemplates: vi.fn(),
}));
vi.mock('@/i18n', () => ({ default: { global: { t: (key: string) => key } } }));

function httpError(status: number, code = '') {
  return new HttpRequestError({
    status,
    code,
    message: `模板请求失败 ${status}`,
    request: { url: '/api/v1/component-templates/old', method: 'GET' },
  });
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>(done => {
    resolve = done;
  });
  return { promise, resolve };
}

describe('三层目录数据', () => {
  beforeEach(() => vi.resetAllMocks());

  it('只接受声明的层级，不按技术类别猜测', () => {
    expect(resolveComponentLayer('resource')).toBe('resource');
    expect(resolveComponentLayer('component')).toBe('component');
    expect(resolveComponentLayer('application')).toBe('application');
    expect(resolveComponentLayer('database')).toBe('unclassified');
    expect(resolveComponentLayer(undefined)).toBe('unclassified');
  });

  it('完整翻页而不是只查询第一页', async () => {
    vi.mocked(ListInstances)
      .mockResolvedValueOnce({ instances: [{ componentId: 'a' }], total: 2 })
      .mockResolvedValueOnce({ instances: [{ componentId: 'b' }], total: 2 });
    expect(await loadEnvironmentInstances('space', 'env')).toHaveLength(2);
    expect(ListInstances).toHaveBeenLastCalledWith({ spaceId: 'space', environmentId: 'env', page: 2, pageSize: 200 });
  });

  it('未完整加载的数据与真实空列表不能混淆', async () => {
    vi.mocked(ListInstances).mockResolvedValueOnce({ instances: [], total: 7 });
    await expect(loadEnvironmentInstances('space', 'env')).rejects.toThrow();
    vi.mocked(ListInstances).mockResolvedValueOnce({ instances: [], total: 0 });
    await expect(loadEnvironmentInstances('space', 'env')).resolves.toEqual([]);
  });

  it('超出全量边界时失败，不展示截断后的假计数', async () => {
    vi.mocked(ListInstances).mockResolvedValue({ instances: [{ componentId: 'a' }], total: 10001 });
    await expect(loadEnvironmentInstances('space', 'env')).rejects.toThrow();
  });

  it('重复页和查询中变动的总数不会产生伪完整列表', async () => {
    vi.mocked(ListInstances).mockResolvedValue({ instances: [{ componentId: 'a' }], total: 2 });
    await expect(loadEnvironmentInstances('space', 'env')).rejects.toThrow();
  });

  it('模板逐个加载且缺失模板保留未分类实例', async () => {
    vi.mocked(GetTemplate).mockResolvedValueOnce({ template: { templateId: 'mysql', layer: 'component' } });
    vi.mocked(GetTemplate).mockRejectedValueOnce(httpError(404));
    const result = await loadInstanceTemplates([
      { templateId: 'mysql' },
      { templateId: 'mysql' },
      { templateId: 'old' },
    ]);
    expect(GetTemplate).toHaveBeenCalledTimes(2);
    expect(result.get('mysql')?.layer).toBe('component');
    expect(result.has('old')).toBe(false);
  });

  it('市场按真实发布状态过滤，允许缺层级', async () => {
    vi.mocked(ListTemplates).mockResolvedValue({
      templates: [
        { templateId: 'a', status: 'published', enabled: true },
        { templateId: 'b', status: 'deprecated', enabled: true },
        { templateId: 'c', status: 'published', enabled: false },
      ],
      total: 3,
    });
    expect((await loadPublishedTemplates('space')).map(item => item.templateId)).toEqual(['a']);
  });

  it.each([httpError(404), httpError(500, 'NOT_FOUND')])('只有明确不存在错误允许模板缺失待分类：%s', async error => {
    vi.mocked(GetTemplate).mockRejectedValueOnce(error);
    expect(await loadInstanceTemplates([{ templateId: 'old' }])).toEqual(new Map());
  });

  it.each([
    httpError(401),
    httpError(403),
    httpError(0),
    httpError(500),
    httpError(401, 'NOT_FOUND'),
    httpError(403, 'NOT_FOUND'),
    httpError(0, 'NOT_FOUND'),
    new Error('missing'),
    new CanceledError('路由取消'),
    new DOMException('请求取消', 'AbortError'),
    new AxiosError('Network Error', 'ERR_NETWORK'),
  ])('取消、认证、权限及网络错误必须原样拒绝：%s', async error => {
    vi.mocked(GetTemplate).mockRejectedValueOnce(error);
    await expect(loadInstanceTemplates([{ templateId: 'old' }])).rejects.toBe(error);
  });

  it('成功响应缺少模板不是明确404，必须拒绝而不是伪装成待分类', async () => {
    vi.mocked(GetTemplate).mockResolvedValueOnce({});
    await expect(loadInstanceTemplates([{ templateId: 'old' }])).rejects.toThrow();
  });

  it('无signal时保持原单参数GetTemplate调用和Map返回值', async () => {
    const template = { templateId: 'a', layer: 'resource' };
    vi.mocked(GetTemplate).mockResolvedValueOnce({ template });
    expect(await loadInstanceTemplates([{ templateId: 'a' }], undefined)).toEqual(new Map([['a', template]]));
    expect(GetTemplate).toHaveBeenCalledWith({ templateId: 'a' });
  });

  it('逐模板请求转发调用方signal且防止路由拦截器覆盖', async () => {
    const { signal } = new AbortController();
    vi.mocked(GetTemplate).mockResolvedValue({ template: { templateId: 'a' } });
    await loadInstanceTemplates([{ templateId: 'a' }], signal);
    expect(GetTemplate).toHaveBeenCalledWith({ templateId: 'a' }, { signal, cancelOnRouteChange: false });
  });

  it('模板加载开始前已经取消时不发请求，包括空输入', async () => {
    const controller = new AbortController();
    const reason = new DOMException('已取消', 'AbortError');
    controller.abort(reason);
    await expect(loadInstanceTemplates([{ templateId: 'a' }], controller.signal)).rejects.toBe(reason);
    await expect(loadInstanceTemplates([], controller.signal)).rejects.toBe(reason);
    expect(GetTemplate).not.toHaveBeenCalled();
  });

  it('每批最多八个模板请求，批次取消后不发送后续批次', async () => {
    const controller = new AbortController();
    const pending = deferred<Awaited<ReturnType<typeof GetTemplate>>>();
    vi.mocked(GetTemplate).mockReturnValue(pending.promise);
    const result = loadInstanceTemplates(
      Array.from({ length: 9 }, (_, i) => ({ templateId: `tpl-${i}` })),
      controller.signal,
    );
    const rejection = expect(result).rejects.toMatchObject({ name: 'AbortError' });
    expect(GetTemplate).toHaveBeenCalledTimes(8);
    controller.abort();
    pending.resolve({ template: { templateId: 'a' } });
    await rejection;
    expect(GetTemplate).toHaveBeenCalledTimes(8);
  });

  it('取消优先于404降级，不发送同批后续请求', async () => {
    const controller = new AbortController();
    vi.mocked(GetTemplate).mockImplementationOnce(async () => {
      controller.abort();
      throw httpError(404);
    });
    await expect(
      loadInstanceTemplates([{ templateId: 'a' }, { templateId: 'b' }], controller.signal),
    ).rejects.toMatchObject({ name: 'AbortError' });
    expect(GetTemplate).toHaveBeenCalledTimes(1);
  });

  it('API取消错误无signal时也不能吞掉并继续下一批', async () => {
    const error = new CanceledError('请求已取消');
    vi.mocked(GetTemplate).mockRejectedValue(error);
    await expect(loadInstanceTemplates(Array.from({ length: 9 }, (_, i) => ({ templateId: `tpl-${i}` })))).rejects.toBe(
      error,
    );
    expect(GetTemplate).toHaveBeenCalledTimes(8);
  });

  it('实例全量分页逐页转发signal且显式undefined保持旧调用形态', async () => {
    const { signal } = new AbortController();
    vi.mocked(ListInstances)
      .mockResolvedValueOnce({ instances: [{ componentId: 'a' }], total: 2 })
      .mockResolvedValueOnce({ instances: [{ componentId: 'b' }], total: 2 });
    expect(await loadEnvironmentInstances('space', 'env', signal)).toHaveLength(2);
    expect(ListInstances).toHaveBeenNthCalledWith(
      1,
      { spaceId: 'space', environmentId: 'env', page: 1, pageSize: 200 },
      { signal, cancelOnRouteChange: false },
    );
    expect(ListInstances).toHaveBeenNthCalledWith(
      2,
      { spaceId: 'space', environmentId: 'env', page: 2, pageSize: 200 },
      { signal, cancelOnRouteChange: false },
    );
    vi.mocked(ListInstances).mockResolvedValueOnce({ instances: [], total: 0 });
    await loadEnvironmentInstances('space', 'env', undefined);
    expect(ListInstances).toHaveBeenLastCalledWith({ spaceId: 'space', environmentId: 'env', page: 1, pageSize: 200 });
  });

  it('实例分页开始前取消不发请求', async () => {
    const controller = new AbortController();
    controller.abort();
    await expect(loadEnvironmentInstances('space', 'env', controller.signal)).rejects.toMatchObject({
      name: 'AbortError',
    });
    expect(ListInstances).not.toHaveBeenCalled();
  });

  it.each([1, 2])('实例分页取消后拒绝当前结果，不发送后续页：total=%s', async total => {
    const controller = new AbortController();
    const pending = deferred<Awaited<ReturnType<typeof ListInstances>>>();
    vi.mocked(ListInstances).mockReturnValueOnce(pending.promise);
    const result = loadEnvironmentInstances('space', 'env', controller.signal);
    const rejection = expect(result).rejects.toMatchObject({ name: 'AbortError' });
    controller.abort();
    pending.resolve({ instances: [{ componentId: 'a' }], total });
    await rejection;
    expect(ListInstances).toHaveBeenCalledTimes(1);
  });
});

describe('空间级公共组件目录', () => {
  beforeEach(() => vi.resetAllMocks());

  it('通过空间级接口完整翻页', async () => {
    vi.mocked(ListSpaceScopedComponents)
      .mockResolvedValueOnce({ instances: [{ componentId: 'clb' }], total: 2 })
      .mockResolvedValueOnce({ instances: [{ componentId: 'rainbow' }], total: 2 });
    const result = await loadSpaceScopedInstances('space');
    expect(result.map(item => item.componentId)).toEqual(['clb', 'rainbow']);
    expect(ListSpaceScopedComponents).toHaveBeenLastCalledWith({ spaceId: 'space', page: 2, pageSize: 200 });
    expect(ListInstances).not.toHaveBeenCalled();
  });

  it('转发调用方 signal 且防止路由拦截器覆盖', async () => {
    const { signal } = new AbortController();
    vi.mocked(ListSpaceScopedComponents).mockResolvedValueOnce({ instances: [], total: 0 });
    await expect(loadSpaceScopedInstances('space', signal)).resolves.toEqual([]);
    expect(ListSpaceScopedComponents).toHaveBeenCalledWith(
      { spaceId: 'space', page: 1, pageSize: 200 },
      { signal, cancelOnRouteChange: false },
    );
  });

  it('未完整加载时拒绝，不展示截断列表', async () => {
    vi.mocked(ListSpaceScopedComponents).mockResolvedValueOnce({ instances: [], total: 3 });
    await expect(loadSpaceScopedInstances('space')).rejects.toThrow();
  });
});
