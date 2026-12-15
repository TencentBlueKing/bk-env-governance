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
import { formatTime } from '@/utils/time';

import type { SpaceMetric, SpaceMetricTone } from '@/views/home/spaceUsage';

/** 空间列表表格视图与卡片视图共用的展示字段 */
export interface SpaceDisplaySource {
  createdAt?: Date | string;
  displayName?: string;
  labels?: Record<string, string>;
  name?: string;
  updatedAt?: Date | string;
}

export type SpaceType = 'personal' | 'team';

type Translate = (key: string, named?: Record<string, unknown>) => string;

export function formatSpaceUpdatedTime(space: SpaceDisplaySource): string {
  const raw = space.updatedAt || space.createdAt;
  return raw ? formatTime(raw) : '-';
}

export function getMetricBarClass(tone: SpaceMetricTone): string {
  switch (tone) {
    case 'danger':
      return 'bg-danger';
    case 'warning':
      return 'bg-warning';
    case 'zero':
      return 'bg-placeholder';
    default:
      return 'bg-primary';
  }
}

export function getMetricTooltip(metric: SpaceMetric, t: Translate): string {
  if (metric.tone === 'danger') {
    return t('已达配额上限（{count} / {limit}）', { count: metric.count, limit: metric.limit });
  }
  if (metric.tone === 'warning') {
    return t('接近配额上限（{percent}%）', { percent: metric.percent });
  }
  return '';
}

export function getMetricValueClass(tone: SpaceMetricTone): string {
  switch (tone) {
    case 'danger':
      return 'font-semibold text-danger';
    case 'warning':
      return 'font-semibold text-warning';
    case 'zero':
      return 'font-normal text-text-light';
    default:
      return 'font-semibold text-title';
  }
}

export function getSpaceTitle(space: SpaceDisplaySource): string {
  return space.displayName || space.name || '--';
}

export function getSpaceType(space: SpaceDisplaySource): SpaceType {
  return space.labels?.type === 'personal' ? 'personal' : 'team';
}

/** 仅当空间标识与显示名称不同时，才在名称下方展示空间标识 */
export function showSpaceSubId(space: SpaceDisplaySource): boolean {
  return Boolean(space.name && space.displayName && space.name !== space.displayName);
}
