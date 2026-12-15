import { describe, expect, it, vi } from 'vitest';
import { mount } from '@vue/test-utils';

import DagCanvas from '@/components/dag-editor/DagCanvas.vue';

vi.mock('@antv/x6', () => {
  class History {
    constructor(_opts?: unknown) {}
  }
  class NodeView {
    static config = vi.fn();
    static registry = { register: vi.fn() };
    cell: unknown;
    cid = 'v1';
    graph = { view: { cid: 'g1' } };
    selectors: Record<string, unknown> = {};
    confirmUpdate(flag: number) {
      return flag;
    }
    handleAction(flag: number, _action: string, handler: () => void) {
      handler();
      return flag;
    }
    onMouseDown() {}
    unmount() {
      return this;
    }
  }
  class Graph {
    static registerEdge = vi.fn();
    view = { cid: 'g1' };
    constructor() {}
    on = vi.fn();
    off = vi.fn();
    use = vi.fn();
    dispose = vi.fn();
    clearCells = vi.fn();
    addNode = vi.fn();
    addEdge = vi.fn();
    removeEdge = vi.fn();
    cleanHistory = vi.fn();
    clientToLocal = (x: number, y: number) => ({ x, y });
    zoom = () => 1;
    translate = () => ({ tx: 0, ty: 0 });
  }
  return { Graph, History, NodeView };
});

vi.mock('@antv/x6-vue-shape', () => ({
  register: vi.fn(),
  shapeMaps: {},
}));

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (value: string) => value,
  }),
  createI18n: () => ({
    global: { t: (value: string) => value },
    install: () => {},
  }),
}));

describe('DagCanvas', () => {
  it('应渲染画布容器并触发 graph-ready', async () => {
    const wrapper = mount(DagCanvas, {
      props: {
        nodes: [],
        edges: [],
        readonly: false,
      },
      attachTo: document.body,
      global: {
        mocks: {
          $t: (key: string) => key,
        },
        stubs: {
          EmptyState: { template: '<div class="empty-state-stub" />' },
          TeleportContainerStub: true,
        },
        directives: {
          bkloading: () => {},
        },
      },
    });

    expect(wrapper.find('.relative.w-full.h-full').exists()).toBe(true);
    await wrapper.vm.$nextTick();
    // onMounted 内初始化 Graph 后发出 graph-ready
    await Promise.resolve();
    expect(wrapper.emitted('graph-ready')).toBeTruthy();
    const { register } = await import('@antv/x6-vue-shape');
    expect(register).toHaveBeenCalledWith(expect.objectContaining({ primer: 'rect' }));
    wrapper.unmount();
  });

  it('hidePorts 开启时渲染节点不挂载可见连接桩', async () => {
    const wrapper = mount(DagCanvas, {
      props: {
        nodes: [
          {
            id: 'step-1',
            templateId: 'task-step',
            refName: 'step-1',
            displayName: 'step-1',
            type: 'create',
            config: {},
            position: { x: 0, y: 0 },
            size: { width: 200, height: 76 },
            status: 'deployed',
            topologyLevel: 0,
          },
        ],
        edges: [],
        readonly: true,
        disableInteraction: true,
        hidePorts: true,
      },
      attachTo: document.body,
      global: {
        mocks: { $t: (key: string) => key },
        stubs: {
          EmptyState: { template: '<div class="empty-state-stub" />' },
        },
        directives: { bkloading: () => {} },
      },
    });
    await wrapper.vm.$nextTick();
    const graph = wrapper.vm.getGraph() as unknown as { addNode: ReturnType<typeof vi.fn> };
    expect(graph.addNode).toHaveBeenCalledTimes(1);
    expect(graph.addNode.mock.calls[0][0].ports).toBeUndefined();
    wrapper.unmount();
  });

  it('多个 DagCanvas 共存以及同 ID 节点卸载再重建时均能稳定渲染且不抛出 Teleport 异常', async () => {
    const { DAG_VUE_SHAPE_VIEW, DagVueNodeHostItem, ensureDagVueShapeViewRegistered, useGraphVueEntries } =
      await import('@/components/dag-editor/x6VueNodeView');
    const { defineComponent, h } = await import('vue');
    const { NodeView } = await import('@antv/x6');
    const { shapeMaps } = await import('@antv/x6-vue-shape');
    ensureDagVueShapeViewRegistered();
    shapeMaps['test-group-shape'] = {
      component: {
        props: ['node'],
        template: '<div class="mounted-test-node">{{ node.id }}</div>',
      },
    };
    const RegisteredView = (NodeView.registry.register as ReturnType<typeof vi.fn>).mock.calls.find(
      call => call[0] === DAG_VUE_SHAPE_VIEW,
    )?.[1] as new () => {
      cell: { id: string; shape: string };
      cid: string;
      graph: { view: { cid: string } };
      renderVueComponent: () => void;
      selectors: Record<string, Element>;
      unmountVueComponent: () => void;
    };
    expect(RegisteredView).toBeTruthy();

    const makeHost = (cid: string) =>
      mount(
        defineComponent({
          setup() {
            const getEntries = useGraphVueEntries(() => cid);
            return () => getEntries().map(entry => h(DagVueNodeHostItem, { key: entry.mountKey, entry }));
          },
        }),
      );
    const host1 = makeHost('graph-a');
    const host2 = makeHost('graph-b');

    const containerA1 = document.createElement('div');
    const viewA1 = new RegisteredView();
    viewA1.cid = 'view-1';
    viewA1.graph = { view: { cid: 'graph-a' } };
    viewA1.cell = { id: 'group:component:mysql', shape: 'test-group-shape' };
    viewA1.selectors = { foContent: containerA1 };
    viewA1.renderVueComponent();

    const containerB1 = document.createElement('div');
    const viewB1 = new RegisteredView();
    viewB1.cid = 'view-2';
    viewB1.graph = { view: { cid: 'graph-b' } };
    viewB1.cell = { id: 'step-1', shape: 'test-group-shape' };
    viewB1.selectors = { foContent: containerB1 };
    viewB1.renderVueComponent();

    await host1.vm.$nextTick();
    expect(containerA1.querySelector('.mounted-test-node')?.textContent).toBe('group:component:mysql');
    expect(containerB1.querySelector('.mounted-test-node')?.textContent).toBe('step-1');

    // 模拟展开后又收起：旧节点卸载且同批次以相同 cell.id 新建节点视图
    viewA1.unmountVueComponent();
    const containerA2 = document.createElement('div');
    const viewA2 = new RegisteredView();
    viewA2.cid = 'view-3';
    viewA2.graph = { view: { cid: 'graph-a' } };
    viewA2.cell = { id: 'group:component:mysql', shape: 'test-group-shape' };
    viewA2.selectors = { foContent: containerA2 };
    viewA2.renderVueComponent();

    await host1.vm.$nextTick();
    expect(containerA2.querySelector('.mounted-test-node')?.textContent).toBe('group:component:mysql');
    expect(containerB1.querySelector('.mounted-test-node')?.textContent).toBe('step-1');

    host1.unmount();
    host2.unmount();
  });
});
