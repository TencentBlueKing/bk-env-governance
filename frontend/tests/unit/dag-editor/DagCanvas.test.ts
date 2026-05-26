import { describe, it, expect, vi } from 'vitest';
import { mount } from '@vue/test-utils';
import DagCanvas from '@/components/dag-editor/DagCanvas.vue';

vi.mock('@antv/x6', () => {
  class Graph {
    static registerEdge = vi.fn();
    constructor() {}
    on = vi.fn();
    dispose = vi.fn();
    clearCells = vi.fn();
    addNode = vi.fn();
    addEdge = vi.fn();
    removeEdge = vi.fn();
    clientToLocal = (x: number, y: number) => ({ x, y });
    zoom = () => 1;
    translate = () => ({ tx: 0, ty: 0 });
  }
  return { Graph };
});

vi.mock('@antv/x6-vue-shape', () => ({
  register: vi.fn(),
}));

describe('DagCanvas', () => {
  it('应渲染画布容器并触发 graph-ready', async () => {
    const wrapper = mount(DagCanvas, {
      props: {
        nodes: [],
        edges: [],
        readonly: false,
      },
    });

    expect(wrapper.find('.dag-canvas').exists()).toBe(true);
    await wrapper.vm.$nextTick();
    expect(wrapper.emitted('graph-ready')).toBeTruthy();
  });
});
