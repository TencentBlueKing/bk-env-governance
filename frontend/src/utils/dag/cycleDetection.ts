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
enum VisitColor {
  White = 0,
  Gray = 1,
  Black = 2,
}

export interface CycleDetectionResult {
  cyclePath: string[];
  hasCycle: boolean;
}

export function detectCycle(nodes: string[], edges: Map<string, string[]>): CycleDetectionResult {
  const color = new Map<string, VisitColor>();
  const parent = new Map<string, string>();

  nodes.forEach(node => color.set(node, VisitColor.White));

  let cycleStart: null | string = null;
  let cycleEnd: null | string = null;

  const dfs = (node: string): boolean => {
    color.set(node, VisitColor.Gray);

    const neighbors = edges.get(node) || [];
    for (const neighbor of neighbors) {
      const neighborColor = color.get(neighbor) ?? VisitColor.White;
      if (neighborColor === VisitColor.White) {
        parent.set(neighbor, node);
        if (dfs(neighbor)) {
          return true;
        }
      } else if (neighborColor === VisitColor.Gray) {
        cycleStart = neighbor;
        cycleEnd = node;
        return true;
      }
    }

    color.set(node, VisitColor.Black);
    return false;
  };

  for (const node of nodes) {
    if (color.get(node) === VisitColor.White && dfs(node)) {
      break;
    }
  }

  if (!cycleStart) {
    return { hasCycle: false, cyclePath: [] };
  }

  const cyclePath = [cycleStart];
  let current = cycleEnd;
  while (current && current !== cycleStart) {
    cyclePath.unshift(current);
    current = parent.get(current);
  }
  cyclePath.push(cycleStart);

  return { hasCycle: true, cyclePath };
}
