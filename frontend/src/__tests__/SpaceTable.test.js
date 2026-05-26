import { describe, it, expect } from 'vitest';
import { mount } from '@vue/test-utils';
import SpaceTable from '@/components/space/SpaceTable.vue';

const mockData = [
  {
    id: 1,
    name: '测试空间',
    description: '描述文本',
    appCount: 5,
    envCount: 3,
    status: 'enabled',
    creator: 'admin',
    updater: 'admin',
    updateTime: '2026-01-27',
  },
  {
    id: 2,
    name: '开发空间',
    description: '开发用',
    appCount: 2,
    envCount: 1,
    status: 'disabled',
    creator: 'joe',
    updater: 'joe',
    updateTime: '2026-01-26',
  },
];

describe('SpaceTable', () => {
  it('renders loading state', () => {
    const wrapper = mount(SpaceTable, {
      props: { loading: true },
    });
    expect(wrapper.find('.space-table-loading').exists()).toBe(true);
    expect(wrapper.find('.space-table-loading').text()).toBe('加载中...');
  });

  it('renders empty state when no data', () => {
    const wrapper = mount(SpaceTable, {
      props: { data: [] },
    });
    expect(wrapper.find('.space-table-empty').exists()).toBe(true);
    expect(wrapper.find('.space-table-empty').text()).toBe('暂无数据');
  });

  it('renders rows for each data item', () => {
    const wrapper = mount(SpaceTable, {
      props: { data: mockData },
    });
    const rows = wrapper.findAll('.space-table-row');
    expect(rows).toHaveLength(2);
  });

  it('renders space name and id', () => {
    const wrapper = mount(SpaceTable, {
      props: { data: [mockData[0]] },
    });
    expect(wrapper.find('.space-table-link').text()).toBe('测试空间');
    expect(wrapper.find('.space-table-id').text()).toBe('(1)');
  });

  it('renders correct status text for enabled', () => {
    const wrapper = mount(SpaceTable, {
      props: { data: [mockData[0]] },
    });
    expect(wrapper.find('.space-table-status-text').text()).toBe('启用中');
  });

  it('renders correct status text for disabled', () => {
    const wrapper = mount(SpaceTable, {
      props: { data: [mockData[1]] },
    });
    expect(wrapper.find('.space-table-status-text').text()).toBe('已关闭');
  });

  it('renders error status text and class', () => {
    const errorData = [{ ...mockData[0], status: 'error' }];
    const wrapper = mount(SpaceTable, {
      props: { data: errorData },
    });
    expect(wrapper.find('.space-table-status-text').text()).toBe('异常');
    expect(wrapper.find('.space-table-status-text').classes()).toContain('error');
  });

  it('applies correct toggle class for enabled status', () => {
    const wrapper = mount(SpaceTable, {
      props: { data: [mockData[0]] },
    });
    expect(wrapper.find('.space-table-toggle').classes()).toContain('enabled');
  });

  it('emits toggle-status when toggle is clicked', async () => {
    const wrapper = mount(SpaceTable, {
      props: { data: [mockData[0]] },
    });
    await wrapper.find('.space-table-toggle').trigger('click');
    expect(wrapper.emitted('toggle-status')).toBeTruthy();
    expect(wrapper.emitted('toggle-status')[0]).toEqual([mockData[0]]);
  });

  it('emits edit when edit button is clicked', async () => {
    const wrapper = mount(SpaceTable, {
      props: { data: [mockData[0]] },
    });
    await wrapper.find('.space-table-btn').trigger('click');
    expect(wrapper.emitted('edit')).toBeTruthy();
    expect(wrapper.emitted('edit')[0]).toEqual([mockData[0]]);
  });

  it('emits view-detail when name link is clicked', async () => {
    const wrapper = mount(SpaceTable, {
      props: { data: [mockData[0]] },
    });
    await wrapper.find('.space-table-link').trigger('click');
    expect(wrapper.emitted('view-detail')).toBeTruthy();
    expect(wrapper.emitted('view-detail')[0]).toEqual([mockData[0]]);
  });

  it('renders header columns', () => {
    const wrapper = mount(SpaceTable, {
      props: { data: mockData },
    });
    const header = wrapper.find('.space-table-header');
    expect(header.exists()).toBe(true);
    expect(header.text()).toContain('空间名称(ID)');
    expect(header.text()).toContain('空间描述');
    expect(header.text()).toContain('状态');
  });
});
