import { describe, it, expect } from 'vitest';
import { topologySort } from '@/utils/dag/topologySort';

describe('topologySort', () => {
  it('应返回正确的拓扑排序和层级', () => {
    const nodes = ['A', 'B', 'C'];
    const edges = new Map<string, string[]>([
      ['A', ['B']],
      ['B', ['C']],
      ['C', []],
    ]);

    const result = topologySort(nodes, edges);
    expect(result.hasCycle).toBe(false);
    expect(result.order).toEqual(['A', 'B', 'C']);
    expect(result.levels.A).toBe(0);
    expect(result.levels.B).toBe(1);
    expect(result.levels.C).toBe(2);
  });

  it('应检测到循环依赖', () => {
    const nodes = ['A', 'B'];
    const edges = new Map<string, string[]>([
      ['A', ['B']],
      ['B', ['A']],
    ]);

    const result = topologySort(nodes, edges);
    expect(result.hasCycle).toBe(true);
    expect(result.order.length).toBeLessThan(nodes.length);
  });
});
