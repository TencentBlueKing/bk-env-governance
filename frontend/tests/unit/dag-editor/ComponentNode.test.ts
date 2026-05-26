import { describe, it, expect } from 'vitest';
import { mount } from '@vue/test-utils';
import ComponentNode from '@/components/dag-editor/ComponentNode.vue';
import type { DagNode } from '@/components/dag-editor/types';

const buildNode = (metadata: Record<string, unknown> = {}): DagNode => ({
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
});

describe('ComponentNode', () => {
  it('配置有更新时应显示右上角黄点', () => {
    const wrapper = mount(ComponentNode, {
      props: {
        data: buildNode({ hasConfigUpdates: true }),
      },
    });

    expect(wrapper.find('.config-update-dot').exists()).toBe(true);
  });

  it('根据 desiredConfig 与 inputConfig 差异展示黄点', () => {
    const wrapperWithDiff = mount(ComponentNode, {
      props: {
        data: buildNode({
          desiredConfig: { port: 3307, username: 'root' },
          inputConfig: { port: 3306, username: 'root' },
        }),
      },
    });

    expect(wrapperWithDiff.find('.config-update-dot').exists()).toBe(true);

    const wrapperWithoutDiff = mount(ComponentNode, {
      props: {
        data: buildNode({
          desiredConfig: { username: 'root', port: 3306 },
          inputConfig: { port: 3306, username: 'root' },
        }),
      },
    });

    expect(wrapperWithoutDiff.find('.config-update-dot').exists()).toBe(false);
  });

  it('只读模式下不显示操作菜单按钮', () => {
    const wrapper = mount(ComponentNode, {
      props: {
        data: buildNode({
          _readonly: true,
        }),
      },
    });

    expect(wrapper.find('.more-btn').exists()).toBe(false);
  });

  it('节点标签应展示组件模板名称', () => {
    const wrapper = mount(ComponentNode, {
      props: {
        data: {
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
        },
      },
    });

    expect(wrapper.find('.type-tag').text()).toBe('Redis 高可用模板');
  });

  it('deploying 状态应展示为部署中并使用对应样式类', async () => {
    const wrapper = mount(ComponentNode, {
      props: {
        data: {
          ...buildNode(),
          status: 'deploying',
        },
      },
    });

    expect(wrapper.find('.status-dot').classes()).toContain('status-deploying');

    await wrapper.trigger('mouseenter');
    expect(wrapper.find('.tooltip-value.status-deploying').text()).toBe('部署中');
  });

  it('存在提供方/实例类型未选择时应展示未配置，不显示配置数量', () => {
    const wrapper = mount(ComponentNode, {
      props: {
        data: buildNode({
          configStatus: {
            filled: 1,
            total: 2,
            hasSelectionGap: true,
          },
        }),
      },
    });

    expect(wrapper.find('.config-tag').text()).toBe('未配置');
  });

  it('无必填配置项时应展示已配置', () => {
    const wrapper = mount(ComponentNode, {
      props: {
        data: buildNode({
          configStatus: {
            filled: 0,
            total: 0,
            hasSelectionGap: false,
          },
        }),
      },
    });

    expect(wrapper.find('.config-tag').text()).toBe('已配置');
  });
});
