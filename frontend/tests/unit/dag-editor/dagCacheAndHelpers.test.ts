import { beforeEach, describe, expect, it } from 'vitest';
import { defineComponent, ref } from 'vue';

import { mount } from '@vue/test-utils';

import { createDagEditorContext } from '@/components/dag-editor/composables/context';
import { persistCache, useDagCache } from '@/components/dag-editor/composables/useDagCache';
import { autoLayout } from '@/utils/dag/autoLayout';
import {
  createDagNode,
  generateUniqueInstanceName,
  isValidInstanceName,
  resolveConfigFormIdentity,
  resolveInstanceName,
  sanitizeInstanceName,
  withInstanceName,
} from '@/components/dag-editor/composables/helpers';

import type { ComponentTemplate, DagNode } from '@/components/dag-editor/types';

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

const createTemplate = (overrides: Partial<ComponentTemplate> = {}): ComponentTemplate => ({
  id: 'tpl-helm',
  name: 'helm_release',
  displayName: 'Helm Release',
  description: '',
  type: 'helm_release',
  category: 'application',
  icon: '',
  provider: 'system',
  inputSchema: {},
  outputSchema: {},
  defaultConfig: {},
  outputs: [],
  inputs: [],
  ...overrides,
});

const createNode = (overrides: Partial<DagNode> = {}): DagNode => ({
  id: 'node-1',
  templateId: 'tpl-helm',
  refName: 'helm_release',
  displayName: 'Helm Release',
  type: 'helm_release',
  config: {},
  position: { x: 0, y: 0 },
  size: { width: 200, height: 70 },
  status: 'pending',
  topologyLevel: 0,
  ...overrides,
});

describe('dag cache and helper regressions', () => {
  beforeEach(() => {
    Object.defineProperty(globalThis, 'localStorage', {
      value: createLocalStorageMock(),
      configurable: true,
      writable: true,
    });
  });

  it('createDagNode 应优先使用模板 displayName 作为节点展示名称', () => {
    const node = createDagNode(createTemplate(), { x: 12, y: 34 });

    expect(node.displayName).toBe('Helm Release');
    expect(node.refName).toBe('helm_release');
    expect(node.metadata?.instanceName).toBe('helm_release');
  });

  it('sanitizeInstanceName 应将中划线转为下划线', () => {
    expect(sanitizeInstanceName('rainbow-app')).toBe('rainbow_app');
    expect(sanitizeInstanceName('foo-bar-baz')).toBe('foo_bar_baz');
    expect(sanitizeInstanceName('already_ok')).toBe('already_ok');
  });

  // 与后端 CMP-VAL-010（pkg/naming.ComponentInstancePattern）保持一致
  it('isValidInstanceName 只接受字母开头的字母数字下划线组合', () => {
    expect(isValidInstanceName('mysql')).toBe(true);
    expect(isValidInstanceName('mysql_01')).toBe(true);
    expect(isValidInstanceName('M')).toBe(true);

    expect(isValidInstanceName('1mysql')).toBe(false);
    expect(isValidInstanceName('_mysql')).toBe(false);
    expect(isValidInstanceName('my sql')).toBe(false);
    expect(isValidInstanceName('my-sql')).toBe(false);
    expect(isValidInstanceName('组件')).toBe(false);
    expect(isValidInstanceName('mysql.01')).toBe(false);
  });

  it('isValidInstanceName 对空值放行，必填由 required 规则负责', () => {
    expect(isValidInstanceName('')).toBe(true);
  });

  it('createDagNode 应将模板名称中的中划线转为下划线', () => {
    const node = createDagNode(createTemplate({ name: 'rainbow-app', displayName: '七彩石项目' }), { x: 0, y: 0 });

    expect(node.refName).toBe('rainbow_app');
    expect(node.metadata?.instanceName).toBe('rainbow_app');
    expect(node.displayName).toBe('七彩石项目');
    expect(node.metadata?.identityConfirmed).toBeFalsy();
  });

  it('generateUniqueInstanceName 应对基础名中的中划线做转换后再判重', () => {
    expect(generateUniqueInstanceName('rainbow-app', [])).toBe('rainbow_app');
    expect(
      generateUniqueInstanceName('rainbow-app', [
        createNode({ refName: 'rainbow_app', metadata: { instanceName: 'rainbow_app' } }),
      ]),
    ).toBe('rainbow_app_a');
  });

  it('resolveConfigFormIdentity 首次拖拽未确认时应留空值并把建议名作为 placeholder', () => {
    const node = createDagNode(createTemplate({ name: 'rainbow-app', displayName: '七彩石项目' }), { x: 0, y: 0 });

    expect(
      resolveConfigFormIdentity(node, {
        genericNamePlaceholder: '英文开头，仅支持英文、数字和下划线',
        genericDisplayNamePlaceholder: '请输入显示名称',
      }),
    ).toEqual({
      name: '',
      displayName: '',
      namePlaceholder: 'rainbow_app',
      displayNamePlaceholder: '七彩石项目',
    });
  });

  it('resolveConfigFormIdentity 用户确认或已有服务端实例时应回填实际值', () => {
    const confirmed = createNode({
      refName: 'my_app',
      displayName: '我的应用',
      metadata: { instanceName: 'my_app', identityConfirmed: true },
    });
    const persisted = createNode({
      refName: 'rainbow_app',
      displayName: '七彩石项目',
      metadata: { instanceName: 'rainbow_app', serverId: 'comp-1' },
    });

    expect(
      resolveConfigFormIdentity(confirmed, {
        genericNamePlaceholder: '规则',
        genericDisplayNamePlaceholder: '请输入显示名称',
      }),
    ).toEqual({
      name: 'my_app',
      displayName: '我的应用',
      namePlaceholder: '规则',
      displayNamePlaceholder: '请输入显示名称',
    });
    expect(
      resolveConfigFormIdentity(persisted, {
        genericNamePlaceholder: '规则',
        genericDisplayNamePlaceholder: '请输入显示名称',
      }).name,
    ).toBe('rainbow_app');
  });

  it('restoreCache 后应同步 allNodes，避免配置面板读取到旧节点名称', () => {
    persistCache('space-1', 'env-1', {
      nodes: [createNode({ id: 'cached-node', displayName: '缓存中的组件名' })],
      edges: [],
      version: 2,
      viewport: { zoom: 1, panX: 10, panY: 20 },
    });

    const TestComponent = defineComponent({
      setup(_, { expose }) {
        const ctx = createDagEditorContext(ref('space-1'), ref('env-1'), ref(false), ref(null));
        const cache = useDagCache(ctx);
        expose({ cache, ctx });
        return () => null;
      },
    });

    const wrapper = mount(TestComponent);
    const exposed = wrapper.vm as unknown as {
      cache: ReturnType<typeof useDagCache>;
      ctx: ReturnType<typeof createDagEditorContext>;
    };

    exposed.ctx.nodes.value = [createNode({ id: 'server-node', displayName: '服务端组件名' })];
    exposed.ctx.allNodes.value = [createNode({ id: 'server-node', displayName: '服务端组件名' })];

    exposed.cache.checkCacheState();
    exposed.cache.restoreCache(() => {});

    expect(exposed.ctx.nodes.value).toHaveLength(1);
    expect(exposed.ctx.nodes.value[0]?.displayName).toBe('缓存中的组件名');
    expect(exposed.ctx.allNodes.value).toHaveLength(1);
    expect(exposed.ctx.allNodes.value[0]?.displayName).toBe('缓存中的组件名');
  });

  it('resolveInstanceName 应优先返回实例 name，而不是 component_ref', () => {
    expect(
      resolveInstanceName(
        createNode({
          refName: 'udns_ref',
          metadata: { instanceName: 'udns_name' },
        }),
      ),
    ).toBe('udns_name');

    expect(
      resolveInstanceName(
        createNode({
          refName: 'udns_ref',
          metadata: {},
        }),
      ),
    ).toBe('udns_ref');
  });

  it('generateUniqueInstanceName 应生成兼容数字的唯一实例名', () => {
    expect(
      generateUniqueInstanceName('mysql_k8s', [
        createNode({ refName: 'mysql_k8s', metadata: { instanceName: 'mysql_k8s' } }),
        createNode({ refName: 'mysql_k8s_a', metadata: { instanceName: 'mysql_k8s_a' } }),
      ]),
    ).toBe('mysql_k8s_b');
  });

  it('withInstanceName 应同步更新实例名与编辑器内镜像字段', () => {
    const nextNode = withInstanceName(
      createNode({
        refName: 'mysql',
        metadata: { instanceName: 'mysql' },
      }),
      'mysql_a',
    );

    expect(nextNode.refName).toBe('mysql_a');
    expect(nextNode.metadata?.instanceName).toBe('mysql_a');
    expect(nextNode.displayName).toBe('Helm Release');
  });

  it('restoreCache 应同步恢复回收站节点，兼容含 recycledNodes 与不含 recycledNodes 的缓存', () => {
    const kept = createNode({
      id: 'cmp-keep',
      displayName: '保留沙箱',
      metadata: { serverId: 'cmp-keep', instanceName: 'sbx_keep' },
    });
    const removed = createNode({
      id: 'cmp-removed',
      displayName: '被删区表',
      metadata: { serverId: 'cmp-removed', instanceName: 'tcaplus_removed' },
    });

    persistCache('space-1', 'env-1', {
      nodes: [kept],
      allNodes: [kept, removed],
      recycledNodes: [removed],
      edges: [],
      version: 2,
      viewport: { zoom: 1, panX: 0, panY: 0 },
    });

    const TestComponent = defineComponent({
      setup(_, { expose }) {
        const ctx = createDagEditorContext(ref('space-1'), ref('env-1'), ref(false), ref(null));
        const cache = useDagCache(ctx);
        expose({ cache, ctx });
        return () => null;
      },
    });

    const wrapper = mount(TestComponent);
    const exposed = wrapper.vm as unknown as {
      cache: ReturnType<typeof useDagCache>;
      ctx: ReturnType<typeof createDagEditorContext>;
    };

    exposed.ctx.nodes.value = [kept, removed];
    exposed.ctx.allNodes.value = [kept, removed];

    exposed.cache.checkCacheState();
    exposed.cache.restoreCache(() => {});

    expect(exposed.ctx.nodes.value.map(n => n.id)).toEqual(['cmp-keep']);
    expect(exposed.ctx.recycledNodes.value.map(n => n.id)).toEqual(['cmp-removed']);
  });

  it('autoLayout 在大量无依赖存量组件场景下应采用二维网格排布而非单列竖线', async () => {
    const nodes = Array.from({ length: 16 }, (_, index) =>
      createNode({ id: `cmp-${index}`, displayName: `comp_${index}` }),
    );
    const laidOut = await autoLayout(nodes, []);
    const uniqueX = new Set(laidOut.map(n => n.position.x));
    const uniqueY = new Set(laidOut.map(n => n.position.y));

    expect(uniqueX.size).toBe(4);
    expect(uniqueY.size).toBe(4);
  });
});
