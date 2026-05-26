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
import { Graph } from '@antv/graphlib';
import { AntVDagreLayout } from '@antv/layout';

import type { DagEdge, DagNode } from '@/components/dag-editor/types';

const DEFAULT_CONNECTED_LAYOUT = {
  // 横向布局时，ranksep 控制左右层级间距（为连线预留空间）
  ranksep: 160,
  // nodesep 控制同层节点上下间距（避免视觉拥挤）
  nodesep: 72,
  // edgesep 控制边与边的间距，减少走线重叠
  edgesep: 28,
};

const DEFAULT_DISCONNECTED_LAYOUT = {
  ranksep: 210,
  nodesep: 120,
  edgesep: 24,
};

export async function autoLayout(
  nodes: DagNode[],
  edges: DagEdge[],
  options: Record<string, unknown> = {},
): Promise<DagNode[]> {
  if (nodes.length === 0) {
    return [];
  }

  const graph = new Graph({
    nodes: nodes.map(node => ({
      id: node.id,
      data: {
        width: node.size.width,
        height: node.size.height,
      },
    })),
    edges: edges.map((edge, index) => ({
      id: edge.id || `e-${index}`,
      source: edge.source,
      target: edge.target,
      data: {},
    })),
  });

  const baseLayoutOptions = edges.length === 0 ? DEFAULT_DISCONNECTED_LAYOUT : DEFAULT_CONNECTED_LAYOUT;

  const layout = new AntVDagreLayout({
    rankdir: 'LR',
    align: 'UL',
    ...baseLayoutOptions,
    ...options,
  });

  const result = await layout.execute(graph);

  const positionMap = new Map<string, { x: number; y: number }>();
  result.nodes?.forEach(node => {
    if (node.id != null) {
      positionMap.set(String(node.id), {
        x: node.data.x || 0,
        y: node.data.y || 0,
      });
    }
  });

  return nodes.map(node => {
    const position = positionMap.get(node.id);
    if (!position) {
      return node;
    }
    return {
      ...node,
      position: {
        x: position.x - node.size.width / 2,
        y: position.y - node.size.height / 2,
      },
    };
  });
}
