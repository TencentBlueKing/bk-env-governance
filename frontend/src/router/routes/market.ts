import { ROUTE_NAMES, routePaths } from '../constants';
import i18n from '@/i18n';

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
import type { RouteRecordRaw } from 'vue-router';

const t = i18n.global.t;

export const marketRoutes: RouteRecordRaw[] = [
  {
    path: '/spaces/:spaceId/market',
    redirect: to => routePaths.componentMarket(String(to.params.spaceId)),
  },
  {
    path: '/spaces/:spaceId/market/:componentId',
    redirect: to => routePaths.componentMarketDetail(String(to.params.spaceId), String(to.params.componentId)),
  },
  {
    path: '/component-market',
    name: ROUTE_NAMES.MARKET,
    component: () => import('@/views/market/ComponentMarket.vue'),
    meta: {
      title: t('组件市场'),
      navId: 'market',
      breadcrumb: [{ label: t('首页'), to: { name: ROUTE_NAMES.HOME } }, { label: t('组件市场') }],
    },
  },
  {
    path: '/component-market/:componentId',
    name: ROUTE_NAMES.MARKET_DETAIL,
    component: () => import('@/views/market/ComponentDetail.vue'),
    meta: {
      title: t('组件详情'),
      navId: 'market',
      breadcrumb: [
        { label: t('首页'), to: { name: ROUTE_NAMES.HOME } },
        { label: t('组件市场'), to: { name: ROUTE_NAMES.MARKET } },
        { label: ':componentName' },
      ],
    },
  },
];
