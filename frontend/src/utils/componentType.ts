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
const TYPE_ALIAS_MAP: Record<string, string> = {
  'bcs-cluster': 'cluster',
  bcscluster: 'cluster',
  'k8s-cluster': 'cluster',
  k8scluster: 'cluster',
  'kubernetes-cluster': 'cluster',
  kubernetescluster: 'cluster',
};

export const normalizeComponentType = (value?: string): string => {
  const normalized = (value || '').trim().toLowerCase().replace(/_/g, '-').replace(/\s+/g, '-');

  if (!normalized) {
    return '';
  }

  const aliasType = TYPE_ALIAS_MAP[normalized];
  if (aliasType) {
    return aliasType;
  }

  if (normalized === 'cluster' || (normalized.includes('cluster') && /(bcs|k8s|kubernetes)/.test(normalized))) {
    return 'cluster';
  }
  if (normalized.includes('集群')) {
    return 'cluster';
  }
  if (normalized.includes('namespace')) {
    return 'namespace';
  }
  if (normalized.includes('命名空间')) {
    return 'namespace';
  }
  if (normalized.includes('mysql') || normalized.includes('pxc')) {
    return 'mysql';
  }

  return normalized;
};

export const isSameComponentType = (left?: string, right?: string): boolean => {
  const leftType = normalizeComponentType(left);
  const rightType = normalizeComponentType(right);
  return !!leftType && leftType === rightType;
};
