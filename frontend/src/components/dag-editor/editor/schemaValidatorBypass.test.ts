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
import { describe, expect, it } from 'vitest';

import { patchSchemaForSchemaForm, patchSchemaStringValidatorRules } from './schemaValidatorBypass';

import type { JSONSchema } from '../types';

describe('schemaValidatorBypass', () => {
  const runValidator = (validator: unknown, value: unknown) =>
    (validator as (instance: { value: unknown }) => boolean)({ value });

  it('应为字符串字段的模板 validator 注入占位值短路逻辑', () => {
    const schema: JSONSchema = {
      type: 'object',
      properties: {
        name: {
          type: 'string',
          'ui:rules': [
            {
              validator: '{{ /^[a-z]+$/.test($self.value) }}',
              message: 'invalid',
            },
          ],
        },
      },
    };

    const patched = patchSchemaStringValidatorRules(schema);
    const field = patched.properties?.name as JSONSchema;
    const rules = (field['ui:rules'] || []) as Array<Record<string, unknown>>;
    const rule = rules[0] as { message?: string; validator?: unknown };

    expect(rules).toHaveLength(1);
    expect(typeof rule.validator).toBe('function');
    expect(rule.message).toBe('invalid');
    expect(runValidator(rule.validator, 'abc')).toBe(true);
    expect(runValidator(rule.validator, 'ABC')).toBe(false);
    expect(runValidator(rule.validator, '{{ .VAR }}')).toBe(true);
    expect((schema.properties?.name?.['ui:rules'] as Array<Record<string, unknown>>)[0]?.validator).toBe(
      '{{ /^[a-z]+$/.test($self.value) }}',
    );
  });

  it('非字符串字段和非模板 validator 不应被修改', () => {
    const schema: JSONSchema = {
      type: 'object',
      properties: {
        replicas: {
          type: 'integer',
          'ui:rules': [
            {
              validator: '{{ $self.value > 0 }}',
            },
          ],
        },
        alias: {
          type: 'string',
          'ui:rules': [
            {
              validator: 'plain-validator',
            },
          ],
        },
      },
    };

    const patched = patchSchemaStringValidatorRules(schema);

    expect(patched.properties?.replicas?.['ui:rules']).toEqual(schema.properties?.replicas?.['ui:rules']);
    expect(patched.properties?.alias?.['ui:rules']).toEqual(schema.properties?.alias?.['ui:rules']);
  });

  it('应递归处理嵌套对象和数组项中的字符串 validator', () => {
    const schema: JSONSchema = {
      type: 'object',
      properties: {
        nested: {
          type: 'object',
          properties: {
            cluster: {
              type: 'string',
              'ui:rules': [
                {
                  validator: '{{ /^[a-z0-9-]+$/.test($self.value) }}',
                },
              ],
            },
          },
        },
        list: {
          type: 'array',
          items: {
            type: 'string',
            'ui:rules': [
              {
                validator: '{{ /^item-/.test($self.value) }}',
              },
            ],
          },
        },
      },
    };

    const patched = patchSchemaStringValidatorRules(schema);
    const nestedRule = (((
      (patched.properties?.nested?.properties as Record<string, JSONSchema>)?.cluster as JSONSchema
    )?.['ui:rules'] as Array<Record<string, unknown>> | undefined) ?? [])[0];
    const listRule = (((patched.properties?.list?.items as JSONSchema)?.['ui:rules'] as
      | Array<Record<string, unknown>>
      | undefined) ?? [])[0];

    expect(typeof nestedRule?.validator).toBe('function');
    expect(typeof listRule?.validator).toBe('function');
  });

  it('应安全转换带长度限制的模板 validator', () => {
    const schema: JSONSchema = {
      type: 'object',
      properties: {
        namespace: {
          type: 'string',
          'ui:rules': [
            {
              validator: '{{ $self.value.length <= 63 && /^[a-z0-9]([-a-z0-9]*[a-z0-9])?$/.test($self.value) }}',
            },
          ],
        },
      },
    };

    const patched = patchSchemaStringValidatorRules(schema);
    const field = patched.properties?.namespace as JSONSchema;
    const rules = (field['ui:rules'] || []) as Array<Record<string, unknown>>;
    const validator = rules[0]?.validator;

    expect(typeof validator).toBe('function');
    expect(runValidator(validator, 'my-namespace')).toBe(true);
    expect(runValidator(validator, 'My-Namespace')).toBe(false);
    expect(runValidator(validator, 'a'.repeat(64))).toBe(false);
    expect(runValidator(validator, '{{ $rootData.namespace }}')).toBe(true);
  });

  it('应为可选值模板 validator 生成允许空串的字段 pattern', () => {
    const schema: JSONSchema = {
      type: 'object',
      properties: {
        cpu: {
          type: 'string',
          'ui:rules': [
            {
              validator: '{{ !$self.value || /^[0-9]+m$|^[0-9]+(\\.[0-9]+)?$/.test($self.value) }}',
            },
          ],
        },
      },
    };

    const patched = patchSchemaStringValidatorRules(schema);
    const field = patched.properties?.cpu as JSONSchema;
    const rules = (field['ui:rules'] || []) as Array<Record<string, unknown>>;
    const validator = rules[0]?.validator;

    expect(runValidator(validator, '')).toBe(true);
    expect(runValidator(validator, '500m')).toBe(true);
    expect(runValidator(validator, '0.5')).toBe(true);
    expect(runValidator(validator, 'bad')).toBe(false);
    expect(runValidator(validator, '{{ .CPU }}')).toBe(true);
  });

  it('不支持解析的模板 validator 应保持原样', () => {
    const schema: JSONSchema = {
      type: 'object',
      properties: {
        name: {
          type: 'string',
          'ui:rules': [
            {
              validator: '{{ customValidate($self.value) }}',
            },
          ],
        },
      },
    };

    const patched = patchSchemaStringValidatorRules(schema);
    const rules = (patched.properties?.name?.['ui:rules'] || []) as Array<Record<string, unknown>>;
    expect(rules[0]?.validator).toBe('{{ customValidate($self.value) }}');
  });

  it('数组项默认不展示索引标题', () => {
    const schema: JSONSchema = {
      type: 'object',
      properties: {
        project_managers: {
          type: 'array',
          title: '项目负责人',
          items: {
            type: 'string',
          },
        },
      },
    };

    const patched = patchSchemaForSchemaForm(schema);
    const item = (patched.properties?.project_managers as JSONSchema).items as JSONSchema;

    expect(item['ui:props']).toMatchObject({ showTitle: false });
    expect((schema.properties?.project_managers?.items as JSONSchema)?.['ui:props']).toBeUndefined();
  });

  it('showIndex 为 false 的数组不应展示数组项索引标题', () => {
    const schema: JSONSchema = {
      type: 'object',
      properties: {
        nodes: {
          type: 'array',
          title: '节点 IP 列表',
          showIndex: false,
          items: {
            type: 'string',
          },
        },
      },
    };

    const patched = patchSchemaForSchemaForm(schema);
    const nodes = patched.properties?.nodes as JSONSchema;
    const item = nodes.items as JSONSchema;

    expect(item['ui:props']).toMatchObject({ showTitle: false });
    expect((schema.properties?.nodes?.items as JSONSchema)?.['ui:props']).toBeUndefined();
  });

  it('仅当 showIndex 为 true 时保留数组项索引标题', () => {
    const schema: JSONSchema = {
      type: 'object',
      properties: {
        steps: {
          type: 'array',
          title: '步骤',
          showIndex: true,
          items: {
            type: 'string',
          },
        },
      },
    };

    const patched = patchSchemaForSchemaForm(schema);
    const item = (patched.properties?.steps as JSONSchema).items as JSONSchema;

    expect(item['ui:props']).toBeUndefined();
  });
});
