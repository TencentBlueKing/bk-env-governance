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

import {
  applySchemaAnnotations,
  collectCarrierCandidates,
  collectDeployScriptOptions,
  findCarrierNodeByName,
} from './schemaAnnotations';

import type { DagNode, JSONSchema } from '../types';

const makeNode = (id: string, type: string, name: string, displayName?: string): DagNode =>
  ({
    id,
    type,
    refName: name,
    displayName: displayName || name,
    metadata: { instanceName: name },
  }) as unknown as DagNode;

describe('schemaAnnotations', () => {
  it('annotates carrier.name and deploy.sequences.* as allowCreate select bound to context', () => {
    const schema: JSONSchema = {
      type: 'object',
      properties: {
        carrier: {
          type: 'object',
          properties: {
            type: { type: 'string', enum: ['cvm', 'sandbox'] },
            name: { type: 'string', 'x-update': 'immutable' },
          },
        },
        deploy: {
          type: 'object',
          properties: {
            sequences: {
              type: 'object',
              properties: {
                create: { type: 'array', items: { type: 'string' } },
                update: { type: 'array', items: { type: 'string' } },
              },
            },
          },
        },
      },
    };

    const annotated = applySchemaAnnotations(schema, { isCommitted: false, isReadonly: false });
    const carrierNameComp = (annotated.properties?.carrier?.properties?.name as Record<string, unknown>)?.[
      'ui:component'
    ] as Record<string, unknown>;
    expect(carrierNameComp).toMatchObject({
      suggestions: '{{$context.carrierOptions}}',
    });

    const seqCreateItems = (
      annotated.properties?.deploy?.properties?.sequences?.properties?.create as Record<string, unknown>
    )?.items as Record<string, unknown>;
    expect(seqCreateItems?.['ui:component']).toMatchObject({
      suggestions: '{{$context.deployScriptOptions}}',
    });
  });

  it('collects deploy script names uniquely in order', () => {
    const opts = collectDeployScriptOptions({
      deploy: {
        scripts: [{ name: 'install' }, { name: 'start' }, { name: 'install' }, { name: '  ' }, {}],
      },
    });
    expect(opts).toEqual([
      { label: 'install', value: 'install' },
      { label: 'start', value: 'start' },
    ]);
  });

  it('collects carrier candidates by type and finds matching carrier node for auto-edge', () => {
    const nodes = [
      makeNode('n-sb', 'sandbox', 'sb_01', '沙箱1'),
      makeNode('n-cvm', 'cvm', 'cvm_01'),
      makeNode('n-app', 'binary_app', 'app_01'),
    ];
    expect(collectCarrierCandidates(nodes, 'n-app', ['sandbox'])).toEqual([{ label: '沙箱1 (sb_01)', value: 'sb_01' }]);
    expect(findCarrierNodeByName(nodes, 'n-app', 'sb_01', ['sandbox'])?.id).toBe('n-sb');
    expect(findCarrierNodeByName(nodes, 'n-app', 'cvm_01', ['sandbox'])).toBeNull();
  });
});
