/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 *
 * License for 蓝鲸智云PaaS平台 (BlueKing PaaS):
 *
 * ---------------------------------------------------
 * Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated
 * documentation files (the "Software"), to deal in the Software without restriction, including without limitation
 * the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and
 * to permit persons to whom the Software is furnished to do so, subject to the following conditions:
 *
 * The above copyright notice and this permission notice shall be included in all copies or substantial portions of
 * the Software.
 *
 * THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO
 * THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
 * AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF
 * CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS
 * IN THE SOFTWARE.
 */
import { GetTemplate, ListInstances, ListSpaceScopedComponents, ListTemplates } from '@/api/componentservice/api';
import { isHttpRequestError } from '@/api/errors';

import type { ComponentInstance, ComponentTemplate } from '@/api/componentservice/types';

const PAGE_SIZE = 200;
const MAX_ITEMS = 10000;

export function loadEnvironmentInstances(
  spaceId: string,
  environmentId: string,
  signal?: AbortSignal,
): Promise<ComponentInstance[]> {
  return loadPages(
    async page => {
      const request = { spaceId, environmentId, page, pageSize: PAGE_SIZE };
      const result = signal
        ? await ListInstances(request, { signal, cancelOnRouteChange: false })
        : await ListInstances(request);
      return { items: result.instances || [], total: result.total };
    },
    item => item.componentId || item.id,
    signal,
  );
}

export async function loadInstanceTemplates(
  instances: ComponentInstance[],
  signal?: AbortSignal,
): Promise<Map<string, ComponentTemplate>> {
  signal?.throwIfAborted();
  const ids = [...new Set(instances.map(item => item.templateId).filter((id): id is string => !!id))];
  const templates = new Map<string, ComponentTemplate>();
  // 每批最多八个请求；存量废弃模板仍可用于实例分类，不成为市场新建入口。
  for (let offset = 0; offset < ids.length; offset += 8) {
    signal?.throwIfAborted();
    await Promise.all(
      ids.slice(offset, offset + 8).map(async templateId => {
        signal?.throwIfAborted();
        try {
          // 调用方负责取消生命周期，避免全局路由拦截器覆盖传入的 signal。
          const result = signal
            ? await GetTemplate({ templateId }, { signal, cancelOnRouteChange: false })
            : await GetTemplate({ templateId });
          signal?.throwIfAborted();
          if (!result.template) throw new Error('模板详情响应不完整，请重试');
          templates.set(templateId, result.template);
        } catch (error: unknown) {
          signal?.throwIfAborted();
          // 认证、权限与网络失败不能伪装成模板缺失，只有明确不存在才保留待分类。
          if (
            !isHttpRequestError(error) ||
            [0, 401, 403].includes(error.status) ||
            (error.status !== 404 && error.code !== 'NOT_FOUND')
          ) {
            throw error;
          }
        }
      }),
    );
  }
  signal?.throwIfAborted();
  return templates;
}

export async function loadPublishedTemplates(spaceId: string): Promise<ComponentTemplate[]> {
  const items = await loadPages(
    async page => {
      const result = await ListTemplates({
        spaceId: spaceId || '-',
        status: 'published',
        enabled: true,
        page,
        pageSize: PAGE_SIZE,
      });
      return { items: result.templates || [], total: result.total };
    },
    item => item.templateId || item.id,
  );
  return items.filter(item => item.status === 'published' && item.enabled === true);
}

export function loadSpaceScopedInstances(spaceId: string, signal?: AbortSignal): Promise<ComponentInstance[]> {
  return loadPages(
    async page => {
      const request = { spaceId, page, pageSize: PAGE_SIZE };
      const result = signal
        ? await ListSpaceScopedComponents(request, { signal, cancelOnRouteChange: false })
        : await ListSpaceScopedComponents(request);
      return { items: result.instances || [], total: result.total };
    },
    item => item.componentId || item.id,
    signal,
  );
}

async function loadPages<T>(
  fetchPage: (page: number) => Promise<{ items: T[]; total?: number }>,
  identity: (item: T) => string | undefined,
  signal?: AbortSignal,
): Promise<T[]> {
  const items: T[] = [];
  const ids = new Set<string>();
  let expectedTotal: number | undefined;
  for (let page = 1; page <= MAX_ITEMS; page++) {
    signal?.throwIfAborted();
    const result = await fetchPage(page);
    signal?.throwIfAborted();
    const total = result.total;
    if (total !== undefined) {
      if (!Number.isInteger(total) || total < 0 || total > MAX_ITEMS) throw new Error('目录数据超出完整加载范围');
      if (expectedTotal !== undefined && expectedTotal !== total) throw new Error('目录数据发生变化，请重试');
      expectedTotal = total;
    }
    for (const item of result.items) {
      const id = identity(item);
      if (id && ids.has(id)) throw new Error('目录分页返回重复数据，请重试');
      if (id) ids.add(id);
      items.push(item);
    }
    if (items.length > MAX_ITEMS || (expectedTotal !== undefined && items.length > expectedTotal)) {
      throw new Error('目录数据不完整，请重试');
    }
    if (expectedTotal !== undefined && items.length === expectedTotal) return items;
    if (result.items.length === 0) {
      if (expectedTotal !== undefined && items.length < expectedTotal) throw new Error('目录数据不完整，请重试');
      return items;
    }
    if (expectedTotal === undefined && result.items.length < PAGE_SIZE) return items;
  }
  throw new Error('目录数据超出完整加载范围');
}
