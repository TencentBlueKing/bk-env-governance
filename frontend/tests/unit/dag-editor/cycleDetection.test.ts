import { describe, it, expect } from 'vitest';
import { detectCycle } from '@/utils/dag/cycleDetection';

describe('detectCycle', () => {
  it('应正确检测无环图', () => {
    const nodes = ['A', 'B', 'C'];
    const edges = new Map<string, string[]>([
      ['A', ['B']],
      ['B', ['C']],
      ['C', []],
    ]);

    const result = detectCycle(nodes, edges);
    expect(result.hasCycle).toBe(false);
    expect(result.cyclePath).toHaveLength(0);
  });

  it('应正确检测有环图并返回路径', () => {
    const nodes = ['A', 'B', 'C'];
    const edges = new Map<string, string[]>([
      ['A', ['B']],
      ['B', ['C']],
      ['C', ['A']],
    ]);

    const result = detectCycle(nodes, edges);
    expect(result.hasCycle).toBe(true);
    expect(result.cyclePath).toEqual(expect.arrayContaining(['A', 'B', 'C']));
  });
});
