import { flushPromises, mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import Button from 'bkui-vue/lib/button';
import Input from 'bkui-vue/lib/input';
import Radio from 'bkui-vue/lib/radio';
import Tag from 'bkui-vue/lib/tag';

import LayerFilter from '@/components/common/LayerFilter.vue';
import LayerTag from '@/components/common/LayerTag.vue';
import StatusDot from '@/components/common/StatusDot.vue';
import { loadInstanceTemplates, loadSpaceScopedInstances } from '@/services/componentCatalog';
import SpaceComponentListTab from '@/views/space/components/SpaceComponentListTab.vue';

import type { ComponentInstance, ComponentTemplate } from '@/api/componentservice/types';
import type { PropType, Slot } from 'vue';

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));
vi.mock('@/i18n', () => ({ default: { global: { t: (key: string) => key } } }));
vi.mock('@/services/componentCatalog', () => ({ loadSpaceScopedInstances: vi.fn(), loadInstanceTemplates: vi.fn() }));
vi.mock('@blueking/tdesign-ui', async () => {
  const { defineComponent, h } = await import('vue');
  return {
    TableColumn: defineComponent({ name: 'TableColumn', props: ['colKey', 'title'] }),
    Table: defineComponent({
      name: 'Table',
      props: {
        data: { type: Array as PropType<ComponentInstance[]>, default: () => [] },
        pagination: Object,
        loading: Boolean,
      },
      emits: ['page-change'],
      setup(props, { slots }) {
        return () => {
          const columns = (slots.default?.() || []).filter(node => node.props?.['col-key'] || node.props?.colKey);
          return h('section', [
            h('table', [
              h('thead', [h('tr', columns.map(column => h('th', column.props?.title)))]),
              h('tbody', props.data.map(row => h('tr', columns.map(column => h('td',
                (column.children as { default?: Slot })?.default?.({ row }),
              ))))),
            ]),
            props.data.length ? null : slots.empty?.(),
          ]);
        };
      },
    }),
  };
});

const wrappers: Array<{ unmount: () => void }> = [];
const global = {
  components: { BkButton: Button, BkInput: Input, BkRadioButton: Radio.Button, BkRadioGroup: Radio.Group, BkTag: Tag },
  mocks: { $t: (key: string) => key },
};
const instance = (name: string, extra: Partial<ComponentInstance> = {}): ComponentInstance => ({
  id: name, componentId: name, name, templateId: 'tpl-clb', status: 'running', ...extra,
});
const mountTab = (active = true, spaceId = 'space-1') => {
  const wrapper = mount(SpaceComponentListTab, { props: { active, spaceId }, global });
  wrappers.push(wrapper);
  return wrapper;
};

beforeEach(() => {
  vi.useFakeTimers();
  vi.clearAllMocks();
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} });
  vi.mocked(loadSpaceScopedInstances).mockResolvedValue([]);
  vi.mocked(loadInstanceTemplates).mockResolvedValue(new Map<string, ComponentTemplate>([
    ['tpl-clb', { displayName: '负载均衡', layer: 'resource' }],
    ['tpl-rainbow', { displayName: '七彩石应用', layer: 'component' }],
  ]));
});
afterEach(() => {
  wrappers.splice(0).forEach(wrapper => wrapper.unmount());
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('空间详情公共组件页签', () => {
  it('激活后按空间加载公共组件并展示五列与模板层级', async () => {
    const row = instance('shared_clb', { displayName: '共享公网 CLB' });
    vi.mocked(loadSpaceScopedInstances).mockResolvedValue([row]);
    const wrapper = mountTab();
    await flushPromises();
    expect(loadSpaceScopedInstances).toHaveBeenCalledWith('space-1');
    expect(loadInstanceTemplates).toHaveBeenCalledWith([row]);
    expect(wrapper.findAll('thead th').map(cell => cell.text())).toEqual([
      '名称与模板', '层级', '运行状态', '配置变更', '更新时间',
    ]);
    expect(wrapper.text()).toContain('共享公网 CLB');
    expect(wrapper.text()).toContain('负载均衡');
    expect(wrapper.findComponent(LayerTag).props('layer')).toBe('resource');
  });

  it('只读：不提供新建、编辑、删除入口', async () => {
    vi.mocked(loadSpaceScopedInstances).mockResolvedValue([instance('shared_clb')]);
    const wrapper = mountTab();
    await flushPromises();
    const labels = wrapper.findAll('button').map(item => item.text());
    expect(labels.some(text => /新建|编辑|删除/.test(text))).toBe(false);
  });

  it('未激活时不加载', async () => {
    mountTab(false);
    await flushPromises();
    expect(loadSpaceScopedInstances).not.toHaveBeenCalled();
  });

  it('按层级筛选与名称搜索', async () => {
    vi.mocked(loadSpaceScopedInstances).mockResolvedValue([
      instance('shared_clb'),
      instance('rainbow_app', { templateId: 'tpl-rainbow', displayName: '七彩石配置' }),
    ]);
    const wrapper = mountTab();
    await flushPromises();
    wrapper.findComponent(LayerFilter).vm.$emit('update:modelValue', 'component');
    await flushPromises();
    expect(wrapper.findAll('tbody tr')).toHaveLength(1);
    expect(wrapper.text()).toContain('七彩石配置');
    wrapper.findComponent(LayerFilter).vm.$emit('update:modelValue', 'all');
    await wrapper.get('input[type="search"]').setValue('CLB');
    await flushPromises();
    expect(wrapper.findAll('tbody tr')).toHaveLength(1);
    expect(wrapper.text()).toContain('shared_clb');
  });

  it('失败状态展示失败原因，草稿单独展示', async () => {
    vi.mocked(loadSpaceScopedInstances).mockResolvedValue([
      instance('shared_clb', { status: 'failed', statusMessage: 'bk-hcm 创建失败', pendingChangeType: 'config_update' }),
    ]);
    const wrapper = mountTab();
    await flushPromises();
    const status = wrapper.findComponent(StatusDot);
    expect(status.props('status')).toBe('failed');
    expect(status.props('message')).toBe('bk-hcm 创建失败');
    expect(wrapper.get('tbody tr').text()).toContain('修改草稿');
  });

  it('区分空空间与加载失败，失败可重试', async () => {
    const wrapper = mountTab();
    await flushPromises();
    expect(wrapper.text()).toContain('空间暂无共享组件');
    vi.mocked(loadSpaceScopedInstances).mockRejectedValue(new Error('目录数据不完整，请重试'));
    await wrapper.vm.fetchComponents();
    await flushPromises();
    expect(wrapper.text()).toContain('目录数据不完整，请重试');
    vi.mocked(loadSpaceScopedInstances).mockResolvedValue([instance('shared_clb')]);
    await wrapper.get('[data-testid="retry-space-components"]').trigger('click');
    await flushPromises();
    expect(wrapper.text()).toContain('shared_clb');
  });

  it('存在进行中状态时轮询，全部稳定后停止', async () => {
    vi.mocked(loadSpaceScopedInstances).mockResolvedValue([instance('shared_clb', { status: 'deploying' })]);
    mountTab();
    await flushPromises();
    expect(loadSpaceScopedInstances).toHaveBeenCalledTimes(1);
    vi.mocked(loadSpaceScopedInstances).mockResolvedValue([instance('shared_clb', { status: 'running' })]);
    await vi.advanceTimersByTimeAsync(5000);
    expect(loadSpaceScopedInstances).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(15000);
    expect(loadSpaceScopedInstances).toHaveBeenCalledTimes(2);
  });

  it('切换空间立即清空旧数据并重新加载', async () => {
    vi.mocked(loadSpaceScopedInstances).mockResolvedValueOnce([instance('old-clb')]).mockResolvedValue([instance('new-clb')]);
    const wrapper = mountTab();
    await flushPromises();
    await wrapper.setProps({ spaceId: 'space-2' });
    await flushPromises();
    expect(loadSpaceScopedInstances).toHaveBeenLastCalledWith('space-2');
    expect(wrapper.text()).toContain('new-clb');
    expect(wrapper.text()).not.toContain('old-clb');
  });
});
