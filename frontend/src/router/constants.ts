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
/**
 * 路由名称常量
 */
export const ROUTE_NAMES = {
  HOME: 'Home',
  SPACE_LIST: 'SpaceList',
  SPACE_DETAIL: 'SpaceDetail',
  MEMBER_MANAGEMENT: 'MemberManagement',
  ENV_CREATE: 'EnvironmentCreate',
  ENV_DETAIL: 'EnvironmentDetail',
  ENV_EDIT: 'EnvironmentEdit',
  TASK_LIST: 'TaskList',
  TASK_DETAIL: 'TaskDetail',
  MARKET: 'ComponentMarket',
  MARKET_DETAIL: 'ComponentDetail',
  AUDIT: 'AuditLog',
  ENV_AUDIT: 'EnvAuditLog',
  NOT_FOUND: 'NotFound',
} as const;

/**
 * 路径生成函数（消除硬编码）
 * 使用方式：router.push(routePaths.spaceDetail('space-1'))
 */
export const routePaths = {
  home: () => ({ name: ROUTE_NAMES.HOME }),
  spaceList: () => ({ name: ROUTE_NAMES.HOME }),
  spaceDetail: (spaceId: string, tab = 'envs') => ({ name: ROUTE_NAMES.SPACE_DETAIL, params: { spaceId, tab } }),
  memberManagement: (spaceId: string) => ({ name: ROUTE_NAMES.MEMBER_MANAGEMENT, params: { spaceId } }),
  envCreate: (spaceId: string) => ({ name: ROUTE_NAMES.ENV_CREATE, params: { spaceId } }),
  envDetail: (spaceId: string, envId: string, tab = 'components') => ({
    name: ROUTE_NAMES.ENV_DETAIL,
    params: { spaceId, envId, tab },
  }),
  envEdit: (spaceId: string, envId: string) => ({ name: ROUTE_NAMES.ENV_EDIT, params: { spaceId, envId } }),
  taskList: (spaceId: string, envId: string) => ({ name: ROUTE_NAMES.TASK_LIST, params: { spaceId, envId } }),
  taskDetail: (spaceId: string, envId: string, taskId: string) => ({
    name: ROUTE_NAMES.TASK_DETAIL,
    params: { spaceId, envId, taskId },
  }),
  componentMarket: (spaceId = '') => ({ name: ROUTE_NAMES.MARKET, query: { spaceId: spaceId || undefined } }),
  componentMarketDetail: (spaceId: string, componentId: string) => ({
    name: ROUTE_NAMES.MARKET_DETAIL,
    params: { componentId },
    query: { spaceId: spaceId || undefined },
  }),
  audit: (spaceId = '') => ({ name: ROUTE_NAMES.AUDIT, query: { spaceId: spaceId || undefined } }),
  envAudit: (spaceId: string, envId: string) => ({ name: ROUTE_NAMES.ENV_AUDIT, params: { spaceId, envId } }),
};
