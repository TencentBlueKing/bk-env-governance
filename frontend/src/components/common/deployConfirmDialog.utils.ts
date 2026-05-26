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
import type { ComponentInstance } from '@/api/componentservice/types';
import type { ComponentPendingChange } from '@/api/environmentservice/types';

const firstValidText = (...values: unknown[]): string => {
  for (const value of values) {
    if (value === undefined || value === null) continue;
    const text = String(value).trim();
    if (text) return text;
  }
  return '';
};

export const getPendingChangesList = (instances?: ComponentInstance[]): ComponentPendingChange[] => {
  return (instances || [])
    .filter(instance => {
      const hasPendingChanges = instance.hasPendingChanges;
      const pendingChangeType = firstValidText(instance.pendingChangeType);
      return Boolean(hasPendingChanges) || !!pendingChangeType;
    })
    .map(instance => ({
      componentId: instance.componentId,
      name: instance.name,
      displayName: instance.displayName,
      category: instance.category,
      componentType: instance.componentType,
      pendingChangeType: instance.pendingChangeType,
      currentConfig: instance.currentConfig ?? instance.inputConfig,
      desiredConfig: instance.desiredConfig,
      lastEditedBy: instance.lastEditedBy,
      lastEditedAt: instance.lastEditedAt,
    }));
};

export const getPendingChangeComponentType = (change: ComponentPendingChange): string => {
  return change.componentType || '-';
};
