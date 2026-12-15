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

import { coerceHookInputForSchema } from './hookSchemaForm';
import { validateHookTemplateBindings } from './lifecycleHook';

import type { JSONSchema } from '../types';

describe('lifecycleHook', () => {
  it('允许使用组件模板语法引用组件输出', () => {
    const errors = validateHookTemplateBindings({
      url: 'https://example.com/callback',
      headers: {
        cluster: '{{ .cluster.cluster_id }}',
      },
      body: {
        namespace: '{{ .bkenv_test_ns.name }}',
      },
    });

    expect(errors).toEqual([]);
  });

  it('拒绝旧的 .self 模板语法并提示使用组件名引用', () => {
    const errors = validateHookTemplateBindings({
      headers: {
        test: '{{ .self.cluster }}',
      },
    });

    expect(errors).toHaveLength(1);
    expect(errors[0]).toContain('{{ .组件名.变量名 }}');
    expect(errors[0]).toContain('{{ .cluster.cluster_id }}');
  });
});

describe('coerceHookInputForSchema', () => {
  it('将符合 bfArray+key/value 定义的 object 存库值转为行数组', () => {
    const schema = {
      type: 'object',
      properties: {
        headers: {
          type: 'array',
          items: {
            type: 'object',
            properties: {
              key: { type: 'string' },
              value: { type: 'string' },
            },
          },
        },
      },
    } as unknown as JSONSchema;

    expect(
      coerceHookInputForSchema(schema, {
        headers: { a: '1', b: 2 },
      }),
    ).toEqual({
      headers: [
        { key: 'a', value: '1' },
        { key: 'b', value: '2' },
      ],
    });
  });

  it('已是数组时不改写', () => {
    const schema = {
      type: 'object',
      properties: {
        headers: {
          type: 'array',
          items: {
            type: 'object',
            properties: { key: { type: 'string' }, value: { type: 'string' } },
          },
        },
      },
    } as unknown as JSONSchema;

    const rows = [{ key: 'x', value: 'y' }];
    expect(coerceHookInputForSchema(schema, { headers: rows }).headers).toBe(rows);
  });
});
