import { describe, it, expect } from 'vitest';
import { mount } from '@vue/test-utils';
import ActionCard from '@/components/common/ActionCard.vue';

describe('ActionCard', () => {
  const defaultProps = {
    icon: 'users',
    title: '成员管理',
    description: '管理空间成员',
  };

  it('renders title and description', () => {
    const wrapper = mount(ActionCard, { props: defaultProps });
    expect(wrapper.find('.action-card-title').text()).toBe('成员管理');
    expect(wrapper.find('.action-card-desc').text()).toBe('管理空间成员');
  });

  it('applies custom iconColor', () => {
    const wrapper = mount(ActionCard, {
      props: { ...defaultProps, iconColor: '#2DCB8D' },
    });
    const iconWrap = wrapper.find('.action-card-icon');
    expect(iconWrap.attributes('style')).toContain('background-color: rgb(45, 203, 141)');
  });

  it('uses default iconColor (#3A84FF)', () => {
    const wrapper = mount(ActionCard, { props: defaultProps });
    const iconWrap = wrapper.find('.action-card-icon');
    expect(iconWrap.attributes('style')).toContain('background-color: rgb(58, 132, 255)');
  });

  it('emits click event when card is clicked', async () => {
    const wrapper = mount(ActionCard, { props: defaultProps });
    await wrapper.find('.action-card').trigger('click');
    expect(wrapper.emitted('click')).toHaveLength(1);
  });

  it('resolves known icon names to components', () => {
    const icons = ['users', 'server', 'package', 'list-checks'];
    for (const icon of icons) {
      const wrapper = mount(ActionCard, {
        props: { ...defaultProps, icon },
      });
      // Should render without error and have an icon element
      expect(wrapper.find('.action-card-icon-inner').exists()).toBe(true);
    }
  });

  it('falls back to Users icon for unknown icon name', () => {
    const wrapper = mount(ActionCard, {
      props: { ...defaultProps, icon: 'unknown-icon' },
    });
    expect(wrapper.find('.action-card-icon-inner').exists()).toBe(true);
  });
});
