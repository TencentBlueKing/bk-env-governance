import { mount } from '@vue/test-utils';
import { afterEach, describe, expect, it, vi } from 'vitest';
import Button from 'bkui-vue/lib/button';

import SpaceCard from '@/views/home/components/SpaceCard.vue';

import type { Space } from '@/api/spaceservice/types';

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));
vi.mock('@/i18n', () => ({ default: { global: { t: (key: string) => key } } }));

const wrappers: Array<{ unmount: () => void }> = [];

const baseSpace: Space = {
  spaceId: 'space-1',
  name: 'pay-test',
  displayName: '支付测试空间',
  status: 'active',
  labels: { type: 'team' },
  bkBizId: 1024,
  updatedBy: 'sheen',
  statistics: { environmentCount: 8, componentCount: 0 },
  quota: { maxEnvironments: 10 },
} as Space;

const mountCard = (space: Partial<Space> = {}, businessName = '蓝鲸支付') => {
  const wrapper = mount(SpaceCard, {
    props: { space: { ...baseSpace, ...space } as Space, businessName },
    global: {
      components: { BkButton: Button },
      directives: { bkTooltips: () => {} },
      stubs: {
        BkPopover: {
          name: 'BkPopover',
          template: '<div><slot /><div data-testid="popover-content"><slot name="content" /></div></div>',
        },
      },
    },
  });
  wrappers.push(wrapper);
  return wrapper;
};

afterEach(() => {
  wrappers.splice(0).forEach(wrapper => wrapper.unmount());
});

describe('空间卡片', () => {
  it('展示名称、标识、类型、关联业务与两项用量', () => {
    const wrapper = mountCard();

    expect(wrapper.get('[data-testid="space-card-title"]').text()).toBe('支付测试空间');
    expect(wrapper.get('[data-testid="space-card-sub-id"]').text()).toBe('pay-test');
    expect(wrapper.text()).toContain('团队');
    expect(wrapper.get('[data-testid="space-card-business"]').text()).toContain('蓝鲸支付');
    expect(wrapper.get('[data-testid="space-card-business"]').text()).toContain('(1024)');

    const envMetric = wrapper.get('[data-testid="space-card-metric-env"]');
    expect(envMetric.text()).toContain('8');
    expect(envMetric.text()).toContain('/ 10');
    // 8 / 10 达到 80% 预警线
    expect(envMetric.find('.text-warning').exists()).toBe(true);
    expect(wrapper.get('[data-testid="space-card-metric-component"]').find('.text-text-light').exists()).toBe(true);
  });

  it('显示名称与标识相同时不重复展示标识，未关联业务展示占位', () => {
    const wrapper = mountCard({ displayName: 'pay-test', bkBizId: 0 });

    expect(wrapper.find('[data-testid="space-card-sub-id"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="space-card-business"]').exists()).toBe(false);
  });

  it('点击卡片或按回车进入空间', async () => {
    const wrapper = mountCard();
    const card = wrapper.get('[data-testid="space-card"]');

    await card.trigger('click');
    await card.trigger('keydown', { key: 'Enter' });

    expect(wrapper.emitted('enter')).toHaveLength(2);
  });

  it('点击卡片内操作区不触发进入空间', async () => {
    const wrapper = mountCard();

    await wrapper.get('[data-testid="space-card-create-env"]').trigger('click');
    await wrapper.get('[data-testid="space-card-more"]').trigger('click');

    expect(wrapper.emitted('createEnv')).toHaveLength(1);
    expect(wrapper.emitted('enter')).toBeUndefined();
  });

  it('更多菜单按状态提供禁用或启用，并可删除', async () => {
    const active = mountCard();
    expect(active.find('[data-testid="space-card-enable"]').exists()).toBe(false);
    await active.get('[data-testid="space-card-disable"]').trigger('click');
    await active.get('[data-testid="space-card-delete"]').trigger('click');
    expect(active.emitted('disable')).toHaveLength(1);
    expect(active.emitted('delete')).toHaveLength(1);

    const disabled = mountCard({ status: 'disabled' });
    expect(disabled.find('[data-testid="space-card-disable"]').exists()).toBe(false);
    await disabled.get('[data-testid="space-card-enable"]').trigger('click');
    expect(disabled.emitted('enable')).toHaveLength(1);
  });

  it('已禁用空间弱化展示且不可创建环境', () => {
    const wrapper = mountCard({ status: 'disabled' });

    expect(wrapper.get('[data-testid="space-card"]').classes()).toContain('is-disabled');
    expect(wrapper.text()).toContain('已禁用');
    expect(wrapper.get('[data-testid="space-card-create-env"]').attributes('disabled')).toBeDefined();
  });
});
