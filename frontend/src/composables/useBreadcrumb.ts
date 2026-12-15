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
import { type Ref, computed, inject, ref } from 'vue';

import { useRoute } from 'vue-router';

import { ROUTE_NAMES, routePaths } from '@/router/constants';

import type { RouteLocationRaw } from 'vue-router';

/**
 * 面包屑项
 */
export interface BreadcrumbItem {
  label: string;
  to?: RouteLocationRaw;
}

// ======================== 全局响应式状态 ========================
// 因为 AppBreadcrumb 在 RouterView 外部渲染，与页面组件是兄弟关系，
// 无法通过 provide/inject 获取页面组件内的数据。
// 因此使用模块级 reactive ref 作为共享通道。

/** 当前环境名（由 EnvironmentDetail / EnvironmentEdit 等页面设置） */
const _envName = ref('');

/** 当前组件名（由 ComponentDetail 页面设置） */
const _componentName = ref('');

/** 面包屑覆盖项（由 EnvironmentCreate Step2 等场景设置） */
const _breadcrumbOverride = ref<BreadcrumbItem[] | null>(null);

// ======================== 类型定义 ========================

interface SpaceInfo {
  display_name?: string;
  displayName?: string;
  name?: string;
}

// ======================== 导出函数 ========================

/**
 * 清除面包屑动态数据（页面卸载时调用）
 */
export function clearBreadcrumbData() {
  _envName.value = '';
  _componentName.value = '';
  _breadcrumbOverride.value = null;
}

/**
 * 设置面包屑动态数据
 * 各页面在 setup 中调用，传入动态名称
 */
export function setBreadcrumbData(data: { componentName?: string; envName?: string }) {
  if (data.envName !== undefined) _envName.value = data.envName;
  if (data.componentName !== undefined) _componentName.value = data.componentName;
}

/**
 * 设置面包屑覆盖（完全替换路由 meta 中的面包屑配置）
 */
export function setBreadcrumbOverride(items: BreadcrumbItem[] | null) {
  _breadcrumbOverride.value = items;
}

// ======================== Composable ========================

/**
 * 面包屑 composable
 *
 * 使用方式：
 * ```ts
 * const { breadcrumbs } = useBreadcrumb();
 * ```
 *
 * 数据来源：
 * - 路由 meta.breadcrumb：静态配置
 * - inject('currentSpace')：MainLayout 已 provide 的当前空间
 * - 全局 _envName / _componentName：各页面通过 setBreadcrumbData 设置
 * - 全局 _breadcrumbOverride：通过 setBreadcrumbOverride 设置（优先级最高）
 */
export function useBreadcrumb() {
  const route = useRoute();

  // 从 MainLayout 获取当前空间（MainLayout 是 AppBreadcrumb 的父组件，inject 可正常工作）
  const currentSpace = inject<Ref<null | SpaceInfo> | undefined>('currentSpace', undefined);

  const breadcrumbs = computed(() => {
    // 优先使用覆盖项
    if (_breadcrumbOverride.value) {
      return _breadcrumbOverride.value;
    }

    const metaBreadcrumb = route.meta.breadcrumb;

    // breadcrumb 为 false 或未配置：不显示面包屑
    if (!metaBreadcrumb || !Array.isArray(metaBreadcrumb)) {
      return [];
    }

    // 空间名（列表未返回时用语义化路由参数兜底，避免长期显示 `:spaceName`）
    const spaceObj = currentSpace?.value;
    const routeSpaceId = typeof route.params.spaceId === 'string' ? route.params.spaceId : '';
    const spaceName = spaceObj?.displayName || spaceObj?.display_name || spaceObj?.name || routeSpaceId || '';

    // 环境名 & 组件名
    const envName = _envName.value;
    const componentName = _componentName.value;

    return (metaBreadcrumb as Array<{ label: string; to?: RouteLocationRaw }>).map(
      (item): BreadcrumbItem => ({
        label: resolveDynamicLabel(item.label, { spaceName, envName, componentName }),
        ...(item.to
          ? {
              to:
                typeof item.to === 'object' && 'name' in item.to && item.to.name === ROUTE_NAMES.MARKET
                  ? routePaths.componentMarket(typeof route.query.spaceId === 'string' ? route.query.spaceId : '')
                  : item.to,
            }
          : {}),
      }),
    );
  });

  return { breadcrumbs };
}

/**
 * 解析面包屑占位符为真实值
 */
function resolveDynamicLabel(
  label: string,
  context: {
    componentName: string;
    envName: string;
    spaceName: string;
  },
): string {
  switch (label) {
    case ':spaceName':
      return context.spaceName || label;
    case ':envName':
      return context.envName || label;
    case ':componentName':
      return context.componentName || label;
    default:
      return label;
  }
}
