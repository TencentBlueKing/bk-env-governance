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
export interface TopologySortResult {
  hasCycle: boolean;
  levels: Record<string, number>;
  order: string[];
}

export function topologySort(nodes: string[], edges: Map<string, string[]>): TopologySortResult {
  const allNodes = new Set(nodes);
  edges.forEach((targets, source) => {
    allNodes.add(source);
    targets.forEach(target => allNodes.add(target));
  });

  const inDegree = new Map<string, number>();
  allNodes.forEach(node => inDegree.set(node, 0));

  edges.forEach((_targets, _source) => {
    _targets.forEach(target => {
      inDegree.set(target, (inDegree.get(target) || 0) + 1);
    });
  });

  const queue: string[] = [];
  const levels: Record<string, number> = {};

  nodes.forEach(node => {
    if ((inDegree.get(node) || 0) === 0) {
      queue.push(node);
      levels[node] = 0;
    }
  });

  allNodes.forEach(node => {
    if (!nodes.includes(node) && (inDegree.get(node) || 0) === 0) {
      queue.push(node);
      levels[node] = 0;
    }
  });

  const order: string[] = [];
  while (queue.length > 0) {
    const node = queue.shift();
    if (!node) continue;
    order.push(node);

    const nextNodes = edges.get(node) || [];
    for (const next of nextNodes) {
      const nextLevel = (levels[node] ?? 0) + 1;
      if (levels[next] === undefined || nextLevel > levels[next]) {
        levels[next] = nextLevel;
      }

      const degree = (inDegree.get(next) || 0) - 1;
      inDegree.set(next, degree);
      if (degree === 0) {
        queue.push(next);
      }
    }
  }

  const hasCycle = order.length !== inDegree.size;

  return {
    order,
    levels,
    hasCycle,
  };
}
