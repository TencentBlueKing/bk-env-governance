import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import TopologyViewer from '@/components/dag-editor/TopologyViewer.vue';
import { loadTopologyFromApi, fetchTemplates } from '@/components/dag-editor/composables/useDagTopology';
import { DAG_EDITOR_KEY } from '@/components/dag-editor/composables/context';
import type { DagNode } from '@/components/dag-editor/types';

vi.mock('@/components/dag-editor/composables/useDagTopology', () => ({ loadTopologyFromApi: vi.fn(), fetchTemplates: vi.fn() }));
const graphOptions = vi.hoisted(() => ({ current: undefined as undefined | { interceptNodeEvent?: (type: 'click' | 'dblclick', nodeId: string) => boolean } }));
vi.mock('@/components/dag-editor/composables/useDagGraph', () => ({ useDagGraph: (_ctx: unknown, options: typeof graphOptions.current) => { graphOptions.current = options; return { zoomPercent: { value: 100 }, renderGraph: vi.fn(), patchGraph: vi.fn(), handleGraphReady: vi.fn(), unbindMutationEvents: vi.fn(), zoomIn: vi.fn(), zoomOut: vi.fn(), zoomToFit: vi.fn() }; } }));
vi.mock('@/components/dag-editor/editor/ConfigForm.vue', () => ({ default: { template: '<span />' } }));
vi.mock('@/components/dag-editor/DagCanvas.vue', () => ({ default: { template: '<span />' } }));
vi.mock('@/components/dag-editor/TopologyNode.vue', () => ({ default: { template: '<span />' } }));
vi.mock('@/components/dag-editor/composables/useDagNodes', () => ({ useDagNodes: (ctx: { nodes: { value: DagNode[] }; templates: { value: DagNode['templateData'][] } }) => ({
  enrichNodesWithTemplates: () => { ctx.nodes.value = ctx.nodes.value.map(node => ({ ...node, templateData: node.templateData || ctx.templates.value.find(template => template?.id === node.templateId) })); },
}) }));
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));

const example: DagNode = { id: 'app', templateId: 'tpl', refName: 'app', displayName: 'app', type: 'app', status: 'running', config: {}, position: { x: 0, y: 0 }, size: { width: 190, height: 100 }, topologyLevel: 0 };
const result = () => ({ nodes: [example], allNodes: [example], edges: [] });
const pending = <T,>() => { let resolve!: (value: T) => void; const promise = new Promise<T>(done => { resolve = done; }); return { promise, resolve }; };
const mountViewer = () => mount(TopologyViewer, {
  props: { spaceId: 'space', environmentId: 'env' },
  global: {
    directives: { 'bk-tooltips': () => {}, bkloading: () => {} },
    stubs: {
      'bk-button': { template: '<button><slot /></button>' },
      'bk-input': { template: '<input />' },
      'bk-exception': { template: '<span><slot /></span>' },
      'bk-alert': { template: '<div><slot /><slot name="action" /></div>' },
    },
  },
});

describe('只读拓扑刷新与上下文', () => {
  beforeEach(() => { vi.clearAllMocks(); vi.mocked(loadTopologyFromApi).mockResolvedValue(result()); vi.mocked(fetchTemplates).mockResolvedValue([]); });

  it('静默失败后的有效刷新恢复错误态', async () => {
    const wrapper = mountViewer(); await flushPromises();
    vi.mocked(loadTopologyFromApi).mockRejectedValueOnce(new Error('fail'));
    await wrapper.vm.reloadTopology(); await flushPromises();
    expect(wrapper.findComponent({ name: 'TopologyAlert' }).props('topologyError')).toBeTruthy();
    await wrapper.vm.reloadTopology(); await flushPromises();
    expect(wrapper.findComponent({ name: 'TopologyAlert' }).props('topologyError')).toBeNull();
    wrapper.unmount();
  });

  it('重试加载期间轮询不替换请求代次，最终关闭加载', async () => {
    const wrapper = mountViewer(); await flushPromises();
    const wait = pending<ReturnType<typeof result>>();
    vi.mocked(loadTopologyFromApi).mockReturnValueOnce(wait.promise);
    wrapper.findComponent({ name: 'TopologyAlert' }).vm.$emit('reload');
    await flushPromises();
    await wrapper.vm.reloadTopology();
    expect(loadTopologyFromApi).toHaveBeenCalledTimes(2);
    wait.resolve(result()); await flushPromises();
    expect(wrapper.findComponent({ name: 'TopologyAlert' }).props('topologyError')).toBeNull();
    wrapper.unmount();
  });

  it('补全模板后才计算泳道位置', async () => {
    const template = { id: 'tpl', layer: 'application', displayName: '应用', name: 'app', description: '', category: '', type: 'app', icon: '', defaultConfig: {}, inputSchema: {}, inputs: [], outputs: [] };
    const exampleWithTemplate = { ...example, templateData: template };
    vi.mocked(loadTopologyFromApi).mockResolvedValue({ nodes: [exampleWithTemplate], allNodes: [exampleWithTemplate], edges: [] });
    const wrapper = mountViewer(); await flushPromises();
    const ctx = wrapper.vm.$.provides[DAG_EDITOR_KEY as symbol];
    expect(ctx.nodes.value[0].position.y).toBe(28);
    expect(ctx.nodes.value[0].templateData.layer).toBe('application');
    wrapper.unmount();
  });

  it('卸载中断加载，晚到响应不能回填上下文', async () => {
    const wait = pending<ReturnType<typeof result>>();
    vi.mocked(loadTopologyFromApi).mockReturnValueOnce(wait.promise);
    const wrapper = mountViewer(); await flushPromises();
    const ctx = wrapper.vm.$.provides[DAG_EDITOR_KEY as symbol];
    const options = vi.mocked(loadTopologyFromApi).mock.calls[0][2];
    wrapper.unmount();
    expect(options?.signal?.aborted).toBe(true);
    wait.resolve(result()); await flushPromises();
    expect(ctx.nodes.value).toEqual([]);
    expect(ctx.graph.value).toBeNull();
  });
});

describe('只读拓扑按模板聚合', () => {
  const template = (id: string) => ({ id, layer: 'component', displayName: id.toUpperCase(), name: id, description: '', category: '', type: id, icon: '', defaultConfig: {}, inputSchema: {}, inputs: [], outputs: [] });
  const instance = (id: string, templateId: string): DagNode => ({ ...example, id, refName: id, displayName: id, templateId, type: templateId, templateData: template(templateId) });
  const largeResult = () => {
    const nodes = [
      ...Array.from({ length: 20 }, (_, index) => instance(`mysql-${index}`, 'mysql')),
      ...Array.from({ length: 11 }, (_, index) => instance(`misc-${index}`, `misc-${index}`)),
    ];
    return { nodes, allNodes: nodes, edges: [] };
  };

  beforeEach(() => { vi.clearAllMocks(); vi.mocked(loadTopologyFromApi).mockResolvedValue(largeResult()); });

  it('超过阈值默认折叠为聚合卡片，实例数仍按全部实例统计', async () => {
    const wrapper = mountViewer(); await flushPromises();
    const ctx = wrapper.vm.$.provides[DAG_EDITOR_KEY as symbol];
    expect(ctx.nodes.value).toHaveLength(12);
    expect(ctx.nodes.value.find((node: DagNode) => node.id === 'group:component:mysql').metadata.topologyGroup.count).toBe(20);
    expect(wrapper.text()).toContain('{n} 个实例');
    expect(wrapper.find('[data-testid="topology-toggle-groups"]').exists()).toBe(true);
    wrapper.unmount();
  });

  it('单击聚合卡片展开为框，聚合节点不参与选中与打开配置', async () => {
    const wrapper = mountViewer(); await flushPromises();
    const ctx = wrapper.vm.$.provides[DAG_EDITOR_KEY as symbol];
    const intercept = graphOptions.current!.interceptNodeEvent!;
    expect(intercept('dblclick', 'group:component:mysql')).toBe(true);
    expect(ctx.nodes.value.some((node: DagNode) => node.id === 'mysql-0')).toBe(false);
    expect(intercept('click', 'group:component:mysql')).toBe(true);
    expect(ctx.nodes.value.some((node: DagNode) => node.id === 'frame:group:component:mysql')).toBe(true);
    expect(ctx.nodes.value.filter((node: DagNode) => node.id.startsWith('mysql-'))).toHaveLength(20);
    expect(intercept('click', 'frame:group:component:mysql')).toBe(true);
    expect(intercept('click', 'mysql-0')).toBe(false);
    wrapper.unmount();
  });
});
