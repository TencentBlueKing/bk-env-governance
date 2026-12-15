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

/** 孤立节点数超过该阈值时使用二维网格排布，避免 Dagre 将大量孤立节点排成极长的单列竖线 */
const GRID_LAYOUT_THRESHOLD = 6;
const GRID_GAP_X = 80;
const GRID_GAP_Y = 56;
const GRID_PADDING = 40;
const GRID_SECTION_GAP_Y = 120;

export async function autoLayout(
  nodes: DagNode[],
  edges: DagEdge[],
  options: Record<string, unknown> = {},
): Promise<DagNode[]> {
  if (nodes.length === 0) {
    return [];
  }

  const nodeIdSet = new Set(nodes.map(node => node.id));
  const validEdges = edges.filter(edge => nodeIdSet.has(edge.source) && nodeIdSet.has(edge.target));
  const connectedIds = new Set<string>();
  validEdges.forEach(edge => {
    connectedIds.add(edge.source);
    connectedIds.add(edge.target);
  });

  const connectedNodes = nodes.filter(node => connectedIds.has(node.id));
  const isolatedNodes = nodes.filter(node => !connectedIds.has(node.id));

  if (isolatedNodes.length > GRID_LAYOUT_THRESHOLD) {
    const positionMap = new Map<string, { x: number; y: number }>();
    let gridStartX = GRID_PADDING;
    let gridStartY = GRID_PADDING;

    if (connectedNodes.length > 0) {
      const connectedPositions = await runDagreLayout(connectedNodes, validEdges, options);
      let minX = Number.POSITIVE_INFINITY;
      let maxBottom = Number.NEGATIVE_INFINITY;
      connectedNodes.forEach(node => {
        const pos = connectedPositions.get(node.id);
        if (!pos) return;
        positionMap.set(node.id, pos);
        minX = Math.min(minX, pos.x);
        maxBottom = Math.max(maxBottom, pos.y + (node.size.height || 76));
      });
      if (Number.isFinite(minX)) {
        gridStartX = minX;
      }
      if (Number.isFinite(maxBottom)) {
        gridStartY = maxBottom + GRID_SECTION_GAP_Y;
      }
    }

    const gridPositions = layoutGridNodes(isolatedNodes, gridStartX, gridStartY);
    gridPositions.forEach((pos, id) => {
      positionMap.set(id, pos);
    });

    return nodes.map(node => {
      const position = positionMap.get(node.id);
      return position ? { ...node, position } : node;
    });
  }

  const positionMap = await runDagreLayout(nodes, validEdges, options);
  return nodes.map(node => {
    const position = positionMap.get(node.id);
    return position ? { ...node, position } : node;
  });
}

function layoutGridNodes(nodes: DagNode[], startX: number, startY: number): Map<string, { x: number; y: number }> {
  const columns = Math.ceil(Math.sqrt(nodes.length));
  const cellWidth = Math.max(...nodes.map(n => n.size.width || 200)) + GRID_GAP_X;
  const cellHeight = Math.max(...nodes.map(n => n.size.height || 76)) + GRID_GAP_Y;
  const map = new Map<string, { x: number; y: number }>();
  nodes.forEach((node, index) => {
    const col = index % columns;
    const row = Math.floor(index / columns);
    map.set(node.id, {
      x: startX + col * cellWidth,
      y: startY + row * cellHeight,
    });
  });
  return map;
}

async function runDagreLayout(
  nodes: DagNode[],
  edges: DagEdge[],
  options: Record<string, unknown>,
): Promise<Map<string, { x: number; y: number }>> {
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

  const nodeSizeMap = new Map(nodes.map(node => [node.id, node.size]));
  const positionMap = new Map<string, { x: number; y: number }>();
  result.nodes?.forEach(node => {
    if (node.id != null) {
      const id = String(node.id);
      const size = nodeSizeMap.get(id);
      positionMap.set(id, {
        x: (node.data.x || 0) - (size?.width ?? 0) / 2,
        y: (node.data.y || 0) - (size?.height ?? 0) / 2,
      });
    }
  });
  return positionMap;
}
