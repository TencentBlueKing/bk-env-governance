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

import { buildCanvasPayload } from './useDagTopology';

import type { DagEdge, DagNode } from '../types';

const node = (id: string, extra: Partial<DagNode> = {}): DagNode => ({
  id,
  templateId: 'tpl-mysql',
  refName: id,
  displayName: id,
  type: 'mysql',
  config: {},
  position: { x: 0, y: 0 },
  size: { width: 200, height: 80 },
  status: 'running',
  topologyLevel: 0,
  metadata: { serverId: id, instanceName: id },
  ...extra,
});

const edge = (source: string, target: string): DagEdge => ({
  id: `${source}-${target}`,
  source,
  target,
  dependencyType: 'required',
  mappings: [],
  lineStyle: 'solid',
  validated: true,
});

describe('buildCanvasPayload 依赖保真', () => {
  it('AC-001 外部依赖（公共组件）随 payload 原样回传', () => {
    const target = node('app', {
      metadata: {
        serverId: 'app',
        instanceName: 'app',
        externalDependencies: [{ componentId: 'cmp-shared-clb', componentRef: 'shared_clb', isRequired: true }],
      },
    });
    const payload = buildCanvasPayload([node('db'), target], [edge('db', 'app')]);
    const app = payload.find(item => item.name === 'app');
    expect(app?.dependencies).toEqual([
      { componentId: 'db', componentRef: 'db', isRequired: true },
      { componentId: 'cmp-shared-clb', componentRef: 'shared_clb', isRequired: true },
    ]);
  });

  it('AC-002 显式传递依赖不被约简，三条连线全部保留', () => {
    const nodes = [node('a'), node('b'), node('c')];
    const edges = [edge('b', 'a'), edge('c', 'b'), edge('c', 'a')];
    const payload = buildCanvasPayload(nodes, edges);
    expect(payload.find(item => item.name === 'a')?.dependencies).toHaveLength(2);
    expect(payload.find(item => item.name === 'b')?.dependencies).toHaveLength(1);
    expect(payload.find(item => item.name === 'c')?.dependencies).toHaveLength(0);
  });

  it('回收站 remove 节点不进入保存载荷', () => {
    const removed = node('removed', {
      metadata: { serverId: 'removed', instanceName: 'removed', pendingChangeType: 'remove' },
    });
    const payload = buildCanvasPayload([node('a'), removed], []);
    expect(payload.map(item => item.name)).toEqual(['a']);
  });
});
