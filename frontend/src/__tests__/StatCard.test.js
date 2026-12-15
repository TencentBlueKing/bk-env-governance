import { describe, it, expect } from 'vitest';
import { mount } from '@vue/test-utils';
import StatCard from '@/components/common/StatCard.vue';

const findValue = wrapper => wrapper.find('span');

describe('StatCard', () => {
  it('renders label and value', () => {
    const wrapper = mount(StatCard, {
      props: { label: '总空间', value: 42 },
    });
    expect(wrapper.text()).toContain('总空间');
    expect(findValue(wrapper).text()).toBe('42');
  });

  it('renders string value', () => {
    const wrapper = mount(StatCard, {
      props: { label: '状态', value: '正常' },
    });
    expect(findValue(wrapper).text()).toBe('正常');
  });

  it('does not highlight value by default', () => {
    const wrapper = mount(StatCard, {
      props: { label: 'Test', value: 10 },
    });
    expect(findValue(wrapper).classes()).not.toContain('text-primary!');
  });

  it('highlights value when highlight is true', () => {
    const wrapper = mount(StatCard, {
      props: { label: 'Test', value: 10, highlight: true },
    });
    expect(findValue(wrapper).classes()).toContain('text-primary!');
  });
});
