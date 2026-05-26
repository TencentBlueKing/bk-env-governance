import { type ComponentTemplate } from '@/api/componentservice/types';
import i18n from '@/i18n';

const t = i18n.global.t;

export interface CreateSchemaSection {
  inputSchema: RawRecord;
  instanceType: string;
  outputSchema: RawRecord;
  title: string;
}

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
type RawRecord = Record<string, unknown>;

const INSTANCE_TYPE_LABELS: Record<string, () => string> = {
  managed: () => t('托管部署'),
  imported: () => t('导入纳管'),
  derived: () => t('派生'),
  provide: () => t('供给'),
};

export const buildCreateSchemaSections = (
  template: null | Partial<ComponentTemplate> | undefined,
): CreateSchemaSection[] => {
  if (!template) return [];

  const rawInstanceTypes = template.instanceTypes || {};
  const sections = Object.entries(rawInstanceTypes)
    .filter(([, value]) => value && typeof value === 'object')
    .map(([instanceType, value]) => {
      const valRecord = value as RawRecord;
      const lifecycle = (valRecord.lifecycle || {}) as RawRecord;
      const createAction = (lifecycle.create || {}) as RawRecord;
      return {
        instanceType,
        title: (valRecord.title as string) || INSTANCE_TYPE_LABELS[instanceType]?.() || instanceType,
        inputSchema: (createAction.inputSchema || {}) as RawRecord,
        outputSchema: (createAction.outputSchema || {}) as RawRecord,
      };
    });

  if (sections.length > 0) {
    return sections;
  }

  return [
    {
      instanceType: 'default',
      title: t('默认类型'),
      inputSchema: template.inputSchema || {},
      outputSchema: template.outputSchema || {},
    },
  ];
};
