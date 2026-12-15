import { describe, it, expect } from 'vitest';
import { autoLayout } from '@/utils/dag/autoLayout';
import type { DagEdge, DagNode } from '@/components/dag-editor/types';

const createNode = (id: string): DagNode => ({
  id,
  templateId: `${id}-tpl`,
  refName: id,
  displayName: id,
  type: 'service',
  config: {},
  position: { x: 0, y: 0 },
  size: { width: 180, height: 80 },
  status: 'unknown',
  topologyLevel: 0,
});

const createEdge = (source: string, target: string): DagEdge => ({
  id: `${source}-${target}`,
  source,
  target,
  dependencyType: 'required',
  mappings: [],
  lineStyle: 'solid',
  validated: true,
});

const centerDistance = (left: DagNode, right: DagNode): number => {
  const leftCenterX = left.position.x + left.size.width / 2;
  const leftCenterY = left.position.y + left.size.height / 2;
  const rightCenterX = right.position.x + right.size.width / 2;
  const rightCenterY = right.position.y + right.size.height / 2;
  const deltaX = rightCenterX - leftCenterX;
  const deltaY = rightCenterY - leftCenterY;
  return Math.sqrt(deltaX * deltaX + deltaY * deltaY);
};

const centerDelta = (left: DagNode, right: DagNode) => {
  const leftCenterX = left.position.x + left.size.width / 2;
  const leftCenterY = left.position.y + left.size.height / 2;
  const rightCenterX = right.position.x + right.size.width / 2;
  const rightCenterY = right.position.y + right.size.height / 2;
  return {
    x: rightCenterX - leftCenterX,
    y: rightCenterY - leftCenterY,
  };
};

const horizontalGap = (left: DagNode, right: DagNode): number => {
  const leftCenterX = left.position.x + left.size.width / 2;
  const rightCenterX = right.position.x + right.size.width / 2;
  const centerDeltaX = Math.abs(rightCenterX - leftCenterX);
  return centerDeltaX - (left.size.width + right.size.width) / 2;
};

const hasOverlap = (left: DagNode, right: DagNode): boolean => {
  const leftX1 = left.position.x;
  const leftY1 = left.position.y;
  const leftX2 = left.position.x + left.size.width;
  const leftY2 = left.position.y + left.size.height;

  const rightX1 = right.position.x;
  const rightY1 = right.position.y;
  const rightX2 = right.position.x + right.size.width;
  const rightY2 = right.position.y + right.size.height;

  const overlapX = leftX1 < rightX2 && leftX2 > rightX1;
  const overlapY = leftY1 < rightY2 && leftY2 > rightY1;
  return overlapX && overlapY;
};

describe('autoLayout', () => {
  it('无依赖连线时应比有依赖场景更宽松', async () => {
    const plainNodes = [createNode('a'), createNode('b')];
    const linkedNodes = [createNode('a'), createNode('b')];

    const plainResult = await autoLayout(plainNodes, []);
    const linkedResult = await autoLayout(linkedNodes, [createEdge('a', 'b')]);

    const plainDistance = centerDistance(plainResult[0], plainResult[1]);
    const linkedDistance = centerDistance(linkedResult[0], linkedResult[1]);

    expect(plainDistance).toBeGreaterThan(linkedDistance);
  });

  it('有依赖连线时应优先横向排布', async () => {
    const result = await autoLayout([createNode('a'), createNode('b')], [createEdge('a', 'b')]);

    const delta = centerDelta(result[0], result[1]);
    expect(Math.abs(delta.x)).toBeGreaterThan(Math.abs(delta.y));
  });

  it('有依赖连线时应预留足够横向间距用于连线', async () => {
    const result = await autoLayout([createNode('a'), createNode('b')], [createEdge('a', 'b')]);

    expect(horizontalGap(result[0], result[1])).toBeGreaterThanOrEqual(120);
  });

  it('自动布局后节点之间不应重叠', async () => {
    const result = await autoLayout(
      [createNode('a'), createNode('b'), createNode('c'), createNode('d')],
      [createEdge('a', 'c'), createEdge('b', 'c'), createEdge('c', 'd')],
    );

    for (let i = 0; i < result.length; i += 1) {
      for (let j = i + 1; j < result.length; j += 1) {
        expect(hasOverlap(result[i], result[j])).toBe(false);
      }
    }
  });

  it('大量孤立节点（无边）应按二维网格排布而非单列竖线', async () => {
    const nodes = Array.from({ length: 16 }, (_, i) => createNode(`n${i}`));
    const result = await autoLayout(nodes, []);

    const distinctXs = new Set(result.map(n => Math.round(n.position.x)));
    const distinctYs = new Set(result.map(n => Math.round(n.position.y)));

    expect(distinctXs.size).toBe(4);
    expect(distinctYs.size).toBe(4);
    for (let i = 0; i < result.length; i += 1) {
      for (let j = i + 1; j < result.length; j += 1) {
        expect(hasOverlap(result[i], result[j])).toBe(false);
      }
    }
  });

  it('混合少量连线与大量孤立节点时应分别排布连通子图与下方网格且无重叠', async () => {
    const connected = [createNode('c1'), createNode('c2'), createNode('c3')];
    const isolated = Array.from({ length: 25 }, (_, i) => createNode(`iso_${i}`));
    const result = await autoLayout(
      [...connected, ...isolated],
      [createEdge('c1', 'c2'), createEdge('c2', 'c3')],
    );

    const connectedResult = result.slice(0, 3);
    const isolatedResult = result.slice(3);

    const maxConnectedBottom = Math.max(...connectedResult.map(n => n.position.y + n.size.height));
    const minIsolatedTop = Math.min(...isolatedResult.map(n => n.position.y));
    const distinctIsolatedXs = new Set(isolatedResult.map(n => Math.round(n.position.x)));
    const distinctIsolatedYs = new Set(isolatedResult.map(n => Math.round(n.position.y)));

    expect(minIsolatedTop).toBeGreaterThan(maxConnectedBottom);
    expect(distinctIsolatedXs.size).toBe(5);
    expect(distinctIsolatedYs.size).toBe(5);
    for (let i = 0; i < result.length; i += 1) {
      for (let j = i + 1; j < result.length; j += 1) {
        expect(hasOverlap(result[i], result[j])).toBe(false);
      }
    }
  });
});
