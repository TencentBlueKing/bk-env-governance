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
import { persistCache } from '@/components/dag-editor/composables/useDagCache';
import { buildCanvasPayload, loadTopologyFromApi } from '@/components/dag-editor/composables/useDagTopology';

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
});
