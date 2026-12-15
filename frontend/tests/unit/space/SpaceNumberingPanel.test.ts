import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const { getSpaceNumberingMock, updateSpaceNumberingMock, createRangeMock, updateRangeMock } = vi.hoisted(() => ({
  getSpaceNumberingMock: vi.fn(),
  updateSpaceNumberingMock: vi.fn(),
  createRangeMock: vi.fn(),
  updateRangeMock: vi.fn(),
}));

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key }),
}));

vi.mock('bkui-vue', () => ({
  Message: vi.fn(),
}));

vi.mock('@/api/spaceservice/api', () => ({
  GetSpaceNumbering: getSpaceNumberingMock,
  UpdateSpaceNumbering: updateSpaceNumberingMock,
  CreateSpaceNumberRange: createRangeMock,
  UpdateSpaceNumberRange: updateRangeMock,
}));

import SpaceNumberingPanel from '@/views/space/components/SpaceNumberingPanel.vue';

const stubs = {
  BcsContent: {
    props: ['title', 'showEditIcon'],
    template: '<section><h3>{{ title }}</h3><slot /></section>',
  },
  InfoItem: {
    props: ['label', 'value'],
    template: '<div><span>{{ label }}</span><slot>{{ value }}</slot></div>',
  },
  'bk-tag': { template: '<span class="bk-tag"><slot /></span>' },
  'bk-button': { template: '<button @click="$emit(\'click\')"><slot /></button>' },
  'bk-dialog': { template: '<div class="bk-dialog"><slot /></div>' },
  'bk-switcher': { template: '<input type="checkbox" />' },
  'bk-input': { template: '<input />' },
};

describe('SpaceNumberingPanel', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('普通空间成员只读查看空间编号配置与号段列表，不显示追加按钮', async () => {
    getSpaceNumberingMock.mockResolvedValue({
      config: {
        space_id: 'space-sgame',
        enabled: true,
        max_count: 32,
        cooldown_seconds: 600,
        external_scope: 'Tcaplus App A',
        can_manage: false,
      },
      ranges: [
        {
          range_id: 'nrange-1',
          start_number: 10000,
          end_number: 10499,
          max_contiguous_available: 492,
          cooling_count: 4,
          enabled: true,
          total_count: 500,
          allocated_count: 4,
          remaining_count: 492,
          verification_note: 'Avatar excluded',
        },
      ],
      summary: {
        total_count: 500,
        allocated_count: 4,
        cooling_count: 4,
        remaining_count: 492,
        max_contiguous_available: 492,
      },
    });

    const wrapper = mount(SpaceNumberingPanel, {
      props: { spaceId: 'space-sgame' },
      global: { stubs, directives: { bkloading: () => undefined } },
    });
    await flushPromises();

    expect(getSpaceNumberingMock).toHaveBeenCalledWith({ spaceId: 'space-sgame' });
    expect(wrapper.text()).toContain('nrange-1');
    expect(wrapper.text()).toContain('10000 ~ 10499');
    expect(wrapper.find('[data-testid="add-number-range-btn"]').exists()).toBe(false);
  });

  it('平台管理员展示追加号段与启停操作按钮', async () => {
    getSpaceNumberingMock.mockResolvedValue({
      config: {
        space_id: 'space-sgame',
        enabled: true,
        max_count: 32,
        can_manage: true,
      },
      ranges: [],
      summary: { total_count: 0, allocated_count: 0, remaining_count: 0, max_contiguous_available: 0 },
    });

    const wrapper = mount(SpaceNumberingPanel, {
      props: { spaceId: 'space-sgame' },
      global: { stubs, directives: { bkloading: () => undefined } },
    });
    await flushPromises();

    expect(wrapper.find('[data-testid="add-number-range-btn"]').exists()).toBe(true);
  });
});
