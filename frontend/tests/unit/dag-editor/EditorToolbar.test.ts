import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';

import EditorToolbar from '@/components/dag-editor/editor/EditorToolbar.vue';

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string, params?: Record<string, string>) => {
      if (key === '组件连线提示') {
        return `可以组件连线控制组件安装顺序，相同连线上的组件可以使用${params?.placeholder || ''}传递引用值`;
      }
      return key;
    },
  }),
}));

const mountToolbar = (props: Record<string, unknown>) =>
  mount(EditorToolbar, {
    props,
    global: {
      stubs: {
        BkPopover: {
          name: 'BkPopover',
          template:
            '<div data-testid="connect-popover"><slot /><div data-testid="connect-popover-content"><slot name="content" /></div></div>',
        },
      },
    },
  });

describe('EditorToolbar', () => {
  it('未选中组件时连线按钮应禁用，但仍展示提示文案', () => {
    const wrapper = mountToolbar({
      mode: 'editor',
      canConnect: false,
    });

    const button = wrapper.get('[data-testid="connect-button"]');
    const popoverContent = wrapper.get('[data-testid="connect-popover-content"]');

    expect(button.attributes('disabled')).toBeDefined();
    expect(popoverContent.text()).toContain('{{output}}');
  });

  it('选中组件后连线按钮应可点击并发出事件', async () => {
    const wrapper = mountToolbar({
      mode: 'editor',
      canConnect: true,
    });

    const button = wrapper.get('[data-testid="connect-button"]');
    expect(button.attributes('disabled')).toBeUndefined();

    await button.trigger('click');

    expect(wrapper.emitted('connect-toggle')).toHaveLength(1);
  });
});
