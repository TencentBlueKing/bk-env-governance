import { describe, expect, it, vi } from 'vitest';
import { mount } from '@vue/test-utils';

import ComponentNode from '@/components/dag-editor/ComponentNode.vue';
import type { DagNode } from '@/components/dag-editor/types';

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (value: string) => value,
  }),
  createI18n: () => ({
    global: { t: (value: string) => value },
    install: () => {},
  }),
}));

vi.mock('@/components/common/status', () => ({
  resolveStatusText: (status: string) => {
    const map: Record<string, string> = {
      deploying: '部署中',
      running: '运行中',
      unknown: '未知',
    };
    return map[status] || status;
  },
}));

const buildNode = (metadata: Record<string, unknown> = {}, overrides: Partial<DagNode> = {}): DagNode => ({
  id: 'cmp-1',
  templateId: 'tpl-1',
  refName: 'mysql',
  displayName: 'MySQL',
  type: 'database',
  config: {},
  position: { x: 0, y: 0 },
  size: { width: 180, height: 80 },
  status: 'running',
  topologyLevel: 0,
  metadata,
  ...overrides,
});

const mountNode = (data: DagNode) => {
  const cell = {
    getData: () => data,
    getSize: () => data.size,
    on: vi.fn(),
    off: vi.fn(),
  };
  return mount(ComponentNode, {
    global: {
      provide: {
        getNode: () => cell,
      },
      stubs: {
        InfoItem: {
          props: ['label', 'value'],
          template: '<div class="info-item"><span class="info-label">{{ label }}</span><span class="info-value">{{ value }}</span></div>',
        },
        XCircle: true,
        Settings: true,
        RefreshCw: true,
        AlertTriangle: true,
        MoreHorizontal: { template: '<i class="more-btn" />' },
        Database: true,
        HardDrive: true,
        Server: true,
        Boxes: true,
      },
    },
  });
};

describe('ComponentNode', () => {
  it('配置有更新时应在问题区展示配置变更提示', async () => {
    const wrapper = mountNode(buildNode({ hasConfigUpdates: true }));
    await wrapper.trigger('mouseenter');
    expect(wrapper.text()).toContain('配置已变更，需重新部署');
  });

  it('根据 desiredConfig 与 inputConfig 差异展示配置变更提示', async () => {
    const wrapperWithDiff = mountNode(
      buildNode({
        desiredConfig: { port: 3307, username: 'root' },
        inputConfig: { port: 3306, username: 'root' },
      }),
    );
    await wrapperWithDiff.trigger('mouseenter');
    expect(wrapperWithDiff.text()).toContain('配置已变更，需重新部署');

    const wrapperWithoutDiff = mountNode(
      buildNode({
        desiredConfig: { username: 'root', port: 3306 },
        inputConfig: { port: 3306, username: 'root' },
      }),
    );
    await wrapperWithoutDiff.trigger('mouseenter');
    expect(wrapperWithoutDiff.text()).not.toContain('配置已变更，需重新部署');
  });

  it('只读模式下不显示操作菜单按钮', () => {
    const wrapper = mountNode(
      buildNode({
        _readonly: true,
      }),
    );

    expect(wrapper.find('.more-btn').exists()).toBe(false);
  });

  it('节点标签应展示组件模板名称', () => {
    const wrapper = mountNode({
      ...buildNode(),
      type: 'cache',
      templateData: {
        id: 'tpl-1',
        name: 'redis-template',
        displayName: 'Redis 高可用模板',
        description: '',
        type: 'cache',
        category: 'middleware',
        icon: '',
        inputSchema: {},
        defaultConfig: {},
        outputs: [],
        inputs: [],
      },
    });

    expect(wrapper.text()).toContain('Redis 高可用模板');
  });

  it('deploying 状态应展示为部署中', async () => {
    const wrapper = mountNode({
      ...buildNode(),
      status: 'deploying',
    });

    await wrapper.trigger('mouseenter');
    expect(wrapper.text()).toContain('部署中');
  });

  it('存在提供方/实例类型未选择时应展示未配置', async () => {
    const wrapper = mountNode(
      buildNode({
        configStatus: {
          filled: 1,
          total: 2,
          hasSelectionGap: true,
        },
      }),
    );

    await wrapper.trigger('mouseenter');
    expect(wrapper.text()).toContain('未配置');
  });

  it('无必填配置项且无选择缺口时不展示配置缺失问题', async () => {
    const wrapper = mountNode(
      buildNode({
        configStatus: {
          filled: 0,
          total: 0,
          hasSelectionGap: false,
        },
      }),
    );

    await wrapper.trigger('mouseenter');
    expect(wrapper.text()).not.toContain('未配置');
  });

  it('存在策略、外部依赖或已停止新建模板时应展示三层色边条与轻标记', () => {
    const wrapper = mountNode({
      ...buildNode({
        policies: { listeners: [{ name: 'http_80', port: 80 }] },
        externalDependencies: [{ componentId: 'comp-space-clb', componentRef: 'shared_clb', isRequired: true }],
      }),
      templateData: {
        id: 'tpl-listener',
        name: 'listener',
        displayName: 'CLB 监听器',
        description: '',
        type: 'listener',
        category: 'network',
        layer: 'component',
        status: 'deprecated',
        icon: '',
        inputSchema: {},
        defaultConfig: {},
        outputs: [],
        inputs: [],
      },
    });

    expect(wrapper.find('.node-layer-bar').exists()).toBe(true);
    expect(wrapper.text()).toContain('策略');
    expect(wrapper.text()).toContain('外部依赖');
    expect(wrapper.text()).toContain('已停止新建');
  });
});
