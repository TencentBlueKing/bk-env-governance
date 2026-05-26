import { beforeEach, describe, expect, it } from 'vitest';
import { defineComponent, ref } from 'vue';

import { mount } from '@vue/test-utils';

import { createDagEditorContext } from '@/components/dag-editor/composables/context';
import { persistCache, useDagCache } from '@/components/dag-editor/composables/useDagCache';
import {
  createDagNode,
  generateUniqueInstanceName,
  resolveInstanceName,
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
});
