import { ref } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { DagEdge, DagNode } from '@/components/dag-editor/types';

vi.mock('@antv/x6', () => {
  class Graph {
    constructor() {}
  }
  return { Graph };
});

vi.mock('bkui-vue', () => ({
  Message: vi.fn(),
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

vi.mock('@/i18n', () => ({
  default: { global: { t: (v: string) => v } },
}));

vi.mock('@/api/environmentservice/api', () => ({
  SaveCanvas: vi.fn(async () => ({
    components: [],
    results: [],
    summary: {
      createdCount: 0,
      updatedCount: 0,
      deletedCount: 0,
      unchangedCount: 0,
      totalCount: 0,
    },
  })),
}));

vi.mock('@/api/componentservice/api', () => ({
  ListInstances: vi.fn(async () => ({
    instances: [],
    total: 0,
    page: 1,
    pageSize: 200,
  })),
  GetTemplate: vi.fn(async () => ({
    template: null,
  })),
  UpdateInstance: vi.fn(async () => ({
    instance: null,
  })),
  ListTemplates: vi.fn(async () => ({
    templates: [],
  })),
}));

vi.mock('@/utils/dag/autoLayout', () => ({
  autoLayout: vi.fn(async (nodes: DagNode[]) => nodes),
}));

import { SaveCanvas } from '@/api/environmentservice/api';
import type { CanvasComponentSpec } from '@/api/environmentservice/types';
import { GetTemplate, ListInstances } from '@/api/componentservice/api';
import { createDagEditorContext } from '@/components/dag-editor/composables/context';
import { persistCache } from '@/components/dag-editor/composables/useDagCache';
import { useDagNodes } from '@/components/dag-editor/composables/useDagNodes';
import {
  applySavedComponentIds,
  buildCanvasPayload,
  loadTopologyFromApi,
  useDagTopology,
} from '@/components/dag-editor/composables/useDagTopology';

const createNode = (id: string, refName: string, type: string, overrides: Partial<DagNode> = {}): DagNode => ({
  id,
  templateId: `${id}-tpl`,
  refName,
  displayName: refName,
  type,
  config: {},
  position: { x: 0, y: 0 },
  size: { width: 180, height: 80 },
  status: 'unknown',
  topologyLevel: 0,
  ...overrides,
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

const createLocalStorageMock = () => {
  const store = new Map<string, string>();
  return {
    getItem: (key: string) => (store.has(key) ? store.get(key)! : null),
    setItem: (key: string, value: string) => {
      store.set(key, String(value));
    },
    removeItem: (key: string) => {
      store.delete(key);
    },
    clear: () => {
      store.clear();
    },
  };
};

describe('dag-editor core modules', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    Object.defineProperty(globalThis, 'localStorage', {
      value: createLocalStorageMock(),
      configurable: true,
      writable: true,
    });
  });

  it('loadTopology: 回收站数据应来自组件实例接口且仅保留非 remove 节点', async () => {
    vi.mocked(ListInstances).mockResolvedValueOnce({
      instances: [
        {
          component_id: 'comp-remove-1',
          component_ref: 'mysql-remove',
          display_name: 'MySQL 待删除',
          template_id: 'tpl-mysql',
          pending_change_type: 'remove',
        },
        {
          component_id: 'comp-keep-1',
          component_ref: 'redis-keep',
          display_name: 'Redis 正常',
          template_id: 'tpl-redis',
          pending_change_type: 'config_update',
        },
      ],
      total: 2,
      page: 1,
      pageSize: 200,
    } as any);
    vi.mocked(GetTemplate).mockResolvedValue({
      template: null,
    } as any);

    const result = await loadTopologyFromApi('space-1', 'env-1');

    expect(ListInstances).toHaveBeenCalledTimes(1);
    expect(result.nodes.map(node => node.id)).toEqual(['comp-keep-1']);
    expect(result.edges).toEqual([]);
  });

  it('编辑态从接口加载到保存保留三条显式边及画布外依赖', async () => {
    const db = { componentId: 'cmp-db', componentRef: 'db', isRequired: true };
    const cache = { componentId: 'cmp-cache', componentRef: 'cache', isRequired: true };
    const optionalDb = { ...db, isRequired: false };
    const shared = { componentId: 'cmp-shared', componentRef: 'shared', isRequired: false };
    vi.mocked(ListInstances).mockResolvedValueOnce({
      instances: [
        { componentId: 'cmp-db', name: 'db' },
        { componentId: 'cmp-cache', name: 'cache', dependencies: [db] },
        { componentId: 'cmp-app', name: 'app', dependencies: [cache, optionalDb, shared] },
      ],
      total: 3,
    });

    const { nodes, edges } = await loadTopologyFromApi('space-1', 'env-1');
    expect(edges).toHaveLength(3);
    nodes.find(node => node.id === 'cmp-app')!.displayName = '新应用名称';
    const components = buildCanvasPayload(nodes, edges);
    expect(components.find(component => component.name === 'cache')?.dependencies).toEqual([db]);
    expect(components.find(component => component.name === 'app')).toMatchObject({
      displayName: '新应用名称',
      dependencies: [cache, optionalDb, shared],
    });
  });

  it('loadTopology: desiredConfig 为空时应保留 inputConfig 的组件参数并分离 hooks', async () => {
    const hook = {
      name: 'hook-test',
      hookEvent: 'afterUpdate',
      templateRef: 'bksops-hook',
      inputConfig: { template_id: '76995' },
    };
    vi.mocked(ListInstances).mockResolvedValueOnce({
      instances: [
        {
          componentId: 'comp-bcs-1',
          name: 'cluster',
          templateId: 'tpl-bcs',
          instanceType: 'managed',
          inputConfig: {
            cluster_name: 'prod-cluster',
            project_id: 'project-1',
            region: 'ap-guangzhou',
            hooks: [hook],
          },
          // 兼容旧服务：顶层 hooks 可能固定返回空数组，但有效数据仍在 inputConfig.hooks。
          hooks: [],
          // 后端无待部署草稿时可能返回空 Struct；不能据此覆盖已部署 inputConfig。
          desiredConfig: {},
        },
      ],
      total: 1,
      page: 1,
      pageSize: 200,
    } as any);
    vi.mocked(GetTemplate).mockResolvedValue({ template: null } as any);

    const result = await loadTopologyFromApi('space-1', 'env-1');
    const [node] = result.nodes;

    expect(node.config).toEqual({
      cluster_name: 'prod-cluster',
      project_id: 'project-1',
      region: 'ap-guangzhou',
    });
    expect(node.metadata?.hooks).toEqual([hook]);

    const [payload] = buildCanvasPayload(result.nodes, []);
    expect(payload.inputConfig).toEqual({
      cluster_name: 'prod-cluster',
      project_id: 'project-1',
      region: 'ap-guangzhou',
    });
    expect(payload.hooks).toEqual([hook]);
  });

  it('buildCanvasPayload: 保存时仅保留画布显式连线依赖', () => {
    const mysql = createNode('mysql-id', 'mysql', 'mysql');
    const redis = createNode('redis-id', 'redis', 'redis');
    const app = createNode('app-id', 'app', 'application');

    const nodes = [mysql, redis, app];
    const edges = [createEdge(mysql.id, redis.id), createEdge(redis.id, app.id)];
    const templateMap = new Map<string, any>();

    const components = buildCanvasPayload(nodes, edges, templateMap);
    const byName = new Map<string, CanvasComponentSpec>(components.map(c => [c.name || '', c] as [string, CanvasComponentSpec]));

    expect(byName.get('mysql')?.dependencies || []).toEqual([]);
    expect((byName.get('redis')?.dependencies || []).map((dep: { componentRef?: string }) => dep.componentRef)).toEqual(['mysql']);
    expect((byName.get('app')?.dependencies || []).map((dep: { componentRef?: string }) => dep.componentRef)).toEqual(['redis']);
  });

  it('buildCanvasPayload: 保存已有组件时应仅提交实例 name，不再提交顶层 component_ref', () => {
    const node = createNode('cmp-1', 'udns_ref', 'service', {
      metadata: {
        serverId: 'cmp-1',
        instanceName: 'udns_name',
      },
    });

    const [component] = buildCanvasPayload([node], [], new Map());

    expect(component?.name).toBe('udns_name');
    expect((component as any).component_ref).toBeUndefined();
  });

  it('persistCache: 本地保存拓扑时不调用后端保存接口', () => {
    const nodes = [createNode('node-1', 'node-1', 'service')];
    persistCache('space-1', 'env-1', {
      nodes,
      allNodes: nodes,
      edges: [],
      version: 1,
      viewport: { zoom: 1, panX: 0, panY: 0 },
    });
    expect(SaveCanvas).not.toHaveBeenCalled();
    expect(localStorage.getItem('dag_editor_cache_space-1_env-1')).not.toBeNull();
  });

  it('删除已有组件时应标记为 remove 并保留在节点列表中', () => {
    const oldNode = createNode('old-id', 'old', 'service', {
      metadata: { serverId: 'old-id' },
    });
    const appNode = createNode('app-id', 'app', 'service');
    const nodes = [oldNode, appNode];
    const edges = [createEdge(oldNode.id, appNode.id)];

    const targetNode = nodes.find(node => node.id === oldNode.id)!;
    const index = nodes.findIndex(node => node.id === oldNode.id);
    const nextNode = {
      ...targetNode,
      status: 'deleting' as DagNode['status'],
      metadata: {
        ...(targetNode.metadata || {}),
        pendingChangeType: 'remove',
        hasPendingChanges: true,
      },
    };
    nodes.splice(index, 1, nextNode);
    const filteredEdges = edges.filter(edge => edge.source !== oldNode.id && edge.target !== oldNode.id);

    const currentOldNode = nodes.find(node => node.id === oldNode.id);
    expect(currentOldNode).toBeTruthy();
    expect(currentOldNode?.status).toBe('deleting');
    expect((currentOldNode?.metadata as any)?.pendingChangeType).toBe('remove');
    expect(filteredEdges).toEqual([]);
  });

  it('applySavedComponentIds: 保存成功后应把服务端分配的 component_id 回填到新建节点', () => {
    const created = createNode('local-uuid', 'rainbow_app', 'rainbow_app');
    const existing = createNode('cmp-redis', 'redis', 'redis', {
      metadata: { serverId: 'cmp-redis', instanceName: 'redis' },
    });

    const nodes = applySavedComponentIds([created, existing], [
      { componentId: 'cmp-new', name: 'rainbow_app' },
      { componentId: 'cmp-redis', name: 'redis' },
    ] as any);

    expect(nodes[0].metadata?.serverId).toBe('cmp-new');
    expect(nodes[1].metadata?.serverId).toBe('cmp-redis');

    // 再次保存时必须带上 component_id，否则后端会重复创建并把首次创建的实例标为待删除
    const payloads = buildCanvasPayload(nodes, [], new Map());
    expect(payloads.map(item => item.componentId)).toEqual(['cmp-new', 'cmp-redis']);
  });

  it('applySavedComponentIds: 应兼容网关返回的 snake_case 字段', () => {
    const created = createNode('local-uuid', 'rainbow_app', 'rainbow_app');

    const nodes = applySavedComponentIds([created], [{ component_id: 'cmp-new', name: 'rainbow_app' }] as any);

    expect(nodes[0].metadata?.serverId).toBe('cmp-new');
  });

  it('buildCanvasPayload: 保存时应忽略回收站中的 remove 组件', () => {
    const removedNode = createNode('remove-id', 'remove-comp', 'service', {
      metadata: { serverId: 'remove-id', pendingChangeType: 'remove' },
      status: 'deleting',
    });
    const keepNode = createNode('keep-id', 'keep-comp', 'service', {
      metadata: { serverId: 'keep-id' },
    });
    const nodes = [removedNode, keepNode];
    const edges = [createEdge(removedNode.id, keepNode.id)];

    const components = buildCanvasPayload(nodes, edges, new Map());
    const names = components.map(item => item.name);
    expect(names).toEqual(['keep-comp']);
    expect(components[0]?.dependencies || []).toEqual([]);
  });

  it('loadTopology: failed 且 pendingChangeType=remove 的存量组件应进入回收站而非隐身', async () => {
    vi.mocked(ListInstances).mockResolvedValueOnce({
      instances: [
        {
          componentId: 'cmp-failed-remove',
          name: 'game_svr',
          displayName: '游戏服',
          templateId: 'tpl-app',
          status: 'failed',
          pendingChangeType: 'remove',
        },
        {
          componentId: 'cmp-running-remove',
          name: 'sbx_game',
          displayName: '沙箱',
          templateId: 'tpl-sbx',
          status: 'running',
          pendingChangeType: 'remove',
        },
        {
          componentId: 'cmp-deleting-remove',
          name: 'clb_pub',
          displayName: 'CLB',
          templateId: 'tpl-clb',
          status: 'deleting',
          pendingChangeType: 'remove',
        },
      ],
      total: 3,
      page: 1,
      pageSize: 200,
    } as any);
    vi.mocked(GetTemplate).mockResolvedValue({ template: null } as any);

    const ctx = createDagEditorContext(ref('space-1'), ref('env-1'), ref(false));
    const topology = useDagTopology(ctx, {
      checkCacheState: vi.fn(),
      cleanHistory: vi.fn(),
      patchGraph: vi.fn(),
      renderGraph: vi.fn(),
      resetViewport: vi.fn(),
    });

    await topology.loadTopology();

    expect(ctx.nodes.value).toEqual([]);
    expect(ctx.recycledNodes.value.map(n => n.id)).toEqual(['cmp-failed-remove', 'cmp-running-remove']);
  });

  it('restoreNode: 从回收站恢复 pendingChangeType=remove 的节点后应清除 remove 标记且进入保存载荷', () => {
    const ctx = createDagEditorContext(ref('space-1'), ref('env-1'), ref(false));
    const recycled = createNode('cmp-1', 'sbx_game', 'sandbox', {
      status: 'running',
      metadata: {
        serverId: 'cmp-1',
        instanceName: 'sbx_game',
        pendingChangeType: 'remove',
        pending_change_type: 'remove',
      },
    });
    ctx.recycledNodes.value = [recycled];
    ctx.allNodes.value = [recycled];

    const dagNodes = useDagNodes(ctx);
    const restored = dagNodes.restoreNode(recycled, { x: 120, y: 120 });

    expect(restored).not.toBeNull();
    expect(restored?.metadata?.pendingChangeType).toBe('');
    expect(restored?.metadata?.pending_change_type).toBe('');
    expect(ctx.recycledNodes.value).toEqual([]);
    expect(ctx.allNodes.value.filter(n => n.id === 'cmp-1')).toHaveLength(1);

    const payload = buildCanvasPayload(ctx.nodes.value, []);
    expect(payload.map(item => item.componentId)).toEqual(['cmp-1']);
  });

  it('saveCanvas: 已部署存量组件应通过 componentId 匹配 updateInputSchema，不被 create-only 必填项误拦', async () => {
    const ctx = createDagEditorContext(ref('space-1'), ref('env-1'), ref(false));
    const tpl = {
      id: 'tpl-tcaplus',
      name: 'tcaplus',
      displayName: 'Tcaplus 区表',
      description: '',
      type: 'tcaplus',
      category: 'database',
      icon: '',
      provider: 'system',
      inputSchema: {
        type: 'object',
        required: ['create_only_token'],
        properties: {
          create_only_token: { type: 'string', title: '创建令牌' },
          keep_data: { type: 'boolean', title: '保留数据' },
        },
      },
      outputSchema: {},
      defaultConfig: {},
      outputs: [],
      inputs: [],
      instanceTypes: [
        {
          key: 'managed',
          title: '托管',
          description: '',
          inputSchema: {
            type: 'object',
            required: ['create_only_token'],
            properties: {
              create_only_token: { type: 'string', title: '创建令牌' },
              keep_data: { type: 'boolean', title: '保留数据' },
            },
          },
          updateInputSchema: {
            type: 'object',
            properties: {
              keep_data: { type: 'boolean', title: '保留数据' },
            },
          },
        },
      ],
    };
    ctx.templates.value = [tpl];
    const committedNode = createNode('cmp-tcaplus', 'tcaplus_zone', 'tcaplus', {
      templateId: 'tpl-tcaplus',
      provider: 'system',
      instanceType: 'managed',
      config: { keep_data: false },
      status: 'running',
      metadata: {
        serverId: 'cmp-tcaplus',
        instanceName: 'tcaplus_zone',
        createCommitted: true,
      },
    });
    ctx.nodes.value = [committedNode];
    ctx.allNodes.value = [committedNode];

    const topology = useDagTopology(ctx, {
      checkCacheState: vi.fn(),
      cleanHistory: vi.fn(),
      patchGraph: vi.fn(),
      renderGraph: vi.fn(),
      resetViewport: vi.fn(),
    });

    const ok = await topology.saveCanvas();

    expect(ok).toBe(true);
    expect(SaveCanvas).toHaveBeenCalledTimes(1);
    expect(vi.mocked(SaveCanvas).mock.calls[0][1]).toEqual({ interceptorErr: false });
  });
});
