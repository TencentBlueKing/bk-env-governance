import { describe, expect, it } from 'vitest';
import type { DagEdge, DagEditorCache, DagNode } from '@/components/dag-editor/types';
import { hasDagTopologyDifference } from '@/utils/dag/cacheCompare';

const createNode = (overrides: Partial<DagNode> = {}): DagNode => ({
  id: 'node-1',
  templateId: 'tpl-1',
  refName: 'compA',
  displayName: '组件A',
  type: 'service',
  config: { replicas: 1 },
  position: { x: 0, y: 0 },
  size: { width: 180, height: 80 },
  status: 'unknown',
  topologyLevel: 0,
  ...overrides,
});

const createEdge = (overrides: Partial<DagEdge> = {}): DagEdge => ({
  id: 'node-1-node-2',
  source: 'node-1',
  target: 'node-2',
  dependencyType: 'required',
  mappings: [],
  lineStyle: 'solid',
  validated: true,
  ...overrides,
});

const createCache = (nodes: DagNode[], edges: DagEdge[]): Pick<DagEditorCache, 'nodes' | 'edges'> => ({
  nodes,
  edges,
});

describe('cacheCompare', () => {
  it('仅节点 type 差异时不应判定为画布变化', () => {
    const cache = createCache([createNode({ type: 'infrastructure' })], [createEdge()]);
    const changed = hasDagTopologyDifference(cache, {
      nodes: [createNode({ type: 'cluster' })],
      edges: [createEdge()],
    });
    expect(changed).toBe(false);
  });

  it('仅连线 lineStyle 差异时不应判定为画布变化', () => {
    const cache = createCache([createNode()], [createEdge({ lineStyle: 'dashed' })]);
    const changed = hasDagTopologyDifference(cache, {
      nodes: [createNode()],
      edges: [createEdge({ lineStyle: 'solid' })],
    });
    expect(changed).toBe(false);
  });

  it('显示名变化时应判定为画布变化', () => {
    const cache = createCache([createNode({ displayName: '组件A' })], []);
    const changed = hasDagTopologyDifference(cache, {
      nodes: [createNode({ displayName: '组件A-变更' })],
      edges: [],
    });
    expect(changed).toBe(true);
  });

  it('仅节点 id 不同但业务身份一致时不应判定为画布变化', () => {
    const cache = createCache([createNode({ id: 'cache-node', refName: 'mysql-main' })], []);
    const changed = hasDagTopologyDifference(cache, {
      nodes: [createNode({ id: 'runtime-node', refName: 'mysql-main' })],
      edges: [],
    });
    expect(changed).toBe(false);
  });

  it('仅连线 source/target id 不同但连接关系一致时不应判定为画布变化', () => {
    const cacheNodes = [
      createNode({ id: 'cache-source', refName: 'source-comp' }),
      createNode({ id: 'cache-target', refName: 'target-comp' }),
    ];
    const currentNodes = [
      createNode({ id: 'runtime-source', refName: 'source-comp' }),
      createNode({ id: 'runtime-target', refName: 'target-comp' }),
    ];
    const cache = createCache(cacheNodes, [
      createEdge({ id: 'cache-edge', source: 'cache-source', target: 'cache-target' }),
    ]);
    const changed = hasDagTopologyDifference(cache, {
      nodes: currentNodes,
      edges: [createEdge({ id: 'runtime-edge', source: 'runtime-source', target: 'runtime-target' })],
    });
    expect(changed).toBe(false);
  });
});
