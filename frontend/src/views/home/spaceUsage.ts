export interface SpaceMetric {
  count: number;
  label: '环境' | '组件';
  limit: number;
  percent: number;
  tone: SpaceMetricTone;
}
export type SpaceMetricTone = 'danger' | 'normal' | 'warning' | 'zero';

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
type Counts = {
  component_count?: number;
  componentCount?: number;
  environment_count?: number;
  environmentCount?: number;
};

type Limits = {
  max_components?: number;
  max_environments?: number;
  maxComponents?: number;
  maxEnvironments?: number;
};

const WARNING_RATIO = 0.8;

export function spaceMetrics(space: { quota?: Limits; statistics?: Counts }): SpaceMetric[] {
  const { quota, statistics } = space;
  return [
    buildMetric(
      '环境',
      statistics?.environmentCount ?? statistics?.environment_count ?? 0,
      quota?.maxEnvironments ?? quota?.max_environments ?? 0,
    ),
    buildMetric(
      '组件',
      statistics?.componentCount ?? statistics?.component_count ?? 0,
      quota?.maxComponents ?? quota?.max_components ?? 0,
    ),
  ];
}

function buildMetric(label: SpaceMetric['label'], count: number, limit: number): SpaceMetric {
  return {
    label,
    count,
    limit,
    percent: limit > 0 ? Math.round((count / limit) * 100) : 0,
    tone: resolveMetricTone(count, limit),
  };
}

function resolveMetricTone(count: number, limit: number): SpaceMetricTone {
  if (limit > 0) {
    const ratio = count / limit;
    if (ratio >= 1) return 'danger';
    if (ratio >= WARNING_RATIO) return 'warning';
  }
  return count === 0 ? 'zero' : 'normal';
}
