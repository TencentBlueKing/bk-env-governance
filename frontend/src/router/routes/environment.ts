import { ROUTE_NAMES } from '../constants';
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

const ENV_DETAIL_TAB_PATTERN = 'components|topology|config|health|healing|collaborators|logs';

export const environmentRoutes: RouteRecordRaw[] = [
  {
    path: '/spaces/:spaceId/envs/create',
    name: ROUTE_NAMES.ENV_CREATE,
    component: () => import('@/views/environment/EnvironmentCreate.vue'),
    meta: {
      title: t('创建环境'),
      navId: 'envs',
    },
  },
  {
    path: '/spaces/:spaceId/envs/:envId',
    redirect: to => `/spaces/${to.params.spaceId}/envs/${to.params.envId}/components`,
  },
  {
    path: `/spaces/:spaceId/envs/:envId/:tab(${ENV_DETAIL_TAB_PATTERN})`,
    name: ROUTE_NAMES.ENV_DETAIL,
    component: () => import('@/views/environment/EnvironmentDetail.vue'),
    meta: {
      title: t('环境详情'),
      navId: 'envs',
      breadcrumb: [
        { label: t('首页'), to: { name: ROUTE_NAMES.HOME } },
        { label: ':spaceName', to: { name: ROUTE_NAMES.SPACE_DETAIL } },
        { label: ':envName' },
      ],
    },
  },
  {
    path: '/spaces/:spaceId/envs/:envId/edit',
    name: ROUTE_NAMES.ENV_EDIT,
    component: () => import('@/views/environment/EnvironmentEdit.vue'),
    meta: {
      title: t('编辑环境'),
      navId: 'envs',
      breadcrumb: [
        { label: t('首页'), to: { name: ROUTE_NAMES.HOME } },
        { label: ':spaceName', to: { name: ROUTE_NAMES.SPACE_DETAIL } },
        { label: ':envName', to: { name: ROUTE_NAMES.ENV_DETAIL, params: { tab: 'components' } } },
        { label: t('编排') },
      ],
    },
  },
  {
    path: '/spaces/:spaceId/envs/:envId/tasks',
    name: ROUTE_NAMES.TASK_LIST,
    component: () => import('@/views/task/TaskList.vue'),
    meta: {
      title: t('任务列表'),
      navId: 'envs',
      breadcrumb: [
        { label: t('首页'), to: { name: ROUTE_NAMES.HOME } },
        { label: ':spaceName', to: { name: ROUTE_NAMES.SPACE_DETAIL } },
        { label: ':envName', to: { name: ROUTE_NAMES.ENV_DETAIL, params: { tab: 'components' } } },
        { label: t('任务列表') },
      ],
    },
  },
  {
    path: '/spaces/:spaceId/envs/:envId/tasks/:taskId',
    name: ROUTE_NAMES.TASK_DETAIL,
    component: () => import('@/views/task/TaskDetail.vue'),
    meta: {
      title: t('任务详情'),
      navId: 'envs',
      breadcrumb: [
        { label: t('首页'), to: { name: ROUTE_NAMES.HOME } },
        { label: ':spaceName', to: { name: ROUTE_NAMES.SPACE_DETAIL } },
        { label: ':envName', to: { name: ROUTE_NAMES.ENV_DETAIL, params: { tab: 'components' } } },
        { label: t('任务列表'), to: { name: ROUTE_NAMES.TASK_LIST } },
        { label: t('任务详情') },
      ],
    },
  },
];
