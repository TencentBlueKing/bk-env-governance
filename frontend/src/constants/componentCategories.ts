import type { Component } from 'vue';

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
import { Activity, Box, Boxes, Cpu, Database, HardDrive, LayoutGrid, Network, Zap } from 'lucide-vue-next';

import i18n from '@/i18n';

export interface CategoryDef {
  icon: Component;
  id: string;
  name: string;
}

const t = i18n.global.t;

export const COMPONENT_CATEGORIES: CategoryDef[] = [
  { id: 'base', name: t('基础支撑'), icon: Box },
  { id: 'compute', name: t('计算'), icon: Cpu },
  { id: 'database', name: t('数据库'), icon: Database },
  { id: 'storage', name: t('存储'), icon: HardDrive },
  { id: 'network', name: t('网络接入'), icon: Network },
  { id: 'middleware', name: t('中间件'), icon: Zap },
  { id: 'application', name: t('应用'), icon: LayoutGrid },
  { id: 'observability', name: t('可观测'), icon: Activity },
];

export const CATEGORY_MAP = new Map<string, CategoryDef>(COMPONENT_CATEGORIES.map(cat => [cat.id, cat]));

export const DEFAULT_CATEGORY: CategoryDef = {
  id: 'other',
  name: '其他',
  icon: Boxes,
};

export const getCategoryDef = (categoryId: string): CategoryDef => {
  return CATEGORY_MAP.get(categoryId) || DEFAULT_CATEGORY;
};
