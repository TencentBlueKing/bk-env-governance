import { describe, it, expect } from 'vitest';
import { mount } from '@vue/test-utils';
import StatCard from '@/components/common/StatCard.vue';

describe('StatCard', () => {
  it('renders label and value', () => {
    const wrapper = mount(StatCard, {
      props: { label: '总空间', value: 42 },
    });
    expect(wrapper.find('.stat-card-label').text()).toBe('总空间');
    expect(wrapper.find('.stat-card-value').text()).toBe('42');
  });

  it('renders string value', () => {
    const wrapper = mount(StatCard, {
      props: { label: '状态', value: '正常' },
    });
    expect(wrapper.find('.stat-card-value').text()).toBe('正常');
  });

  it('does not apply highlight class by default', () => {
    const wrapper = mount(StatCard, {
      props: { label: 'Test', value: 10 },
    });
    expect(wrapper.find('.stat-card-value').classes()).not.toContain('highlight');
  });

  it('applies highlight class when highlight is true', () => {
    const wrapper = mount(StatCard, {
      props: { label: 'Test', value: 10, highlight: true },
    });
    expect(wrapper.find('.stat-card-value').classes()).toContain('highlight');
  });
});
