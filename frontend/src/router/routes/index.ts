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
import { ROUTE_NAMES } from '../constants';
import { auditRoutes } from './audit';
import { environmentRoutes } from './environment';
import { marketRoutes } from './market';
import { spaceRoutes } from './space';
import i18n from '@/i18n';

import type { RouteRecordRaw } from 'vue-router';

const t = i18n.global.t;

export const routes: RouteRecordRaw[] = [
  // 根路径重定向
  {
    path: '/',
    redirect: '/home',
  },

  // 主布局路由
  {
    path: '/',
    component: () => import('@/layouts/MainLayout.vue'),
    children: [
      {
        path: '/home',
        name: ROUTE_NAMES.HOME,
        component: () => import('@/views/home/HomeView.vue'),
        meta: { title: t('首页'), public: true, breadcrumb: false },
      },
      ...spaceRoutes,
      ...environmentRoutes,
      ...marketRoutes,
      ...auditRoutes,
    ],
  },

  // 兼容性重定向（旧路径）
  {
    path: '/operation-logs',
    redirect: '/home',
  },
  {
    path: '/component-market',
    redirect: '/home',
  },
  {
    path: '/component-market/:componentId',
    redirect: '/home',
  },
  {
    path: '/audit',
    redirect: '/home',
  },
  {
    path: '/spaces/:spaceId/create-env',
    redirect: to => `/spaces/${to.params.spaceId}/envs/create`,
  },

  // 404 兜底
  {
    path: '/:pathMatch(.*)*',
    name: ROUTE_NAMES.NOT_FOUND,
    component: () => import('@/views/error/NotFound.vue'),
    meta: { title: t('页面未找到'), public: true, breadcrumb: false },
  },
];
