import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';

vi.mock('bkui-vue', () => ({
  Message: vi.fn(),
}));

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key }),
}));

vi.mock('@/utils/time', () => ({
  formatTime: () => '-',
}));

import EnvSettingsTab from '@/views/environment/components/EnvSettingsTab.vue';

const stubs = {
  BcsContent: {
    props: ['title'],
    template: '<section><h3>{{ title }}</h3><slot /></section>',
  },
  InfoItem: {
    props: ['label', 'value'],
    template: '<div><span>{{ label }}</span><slot>{{ value }}</slot></div>',
  },
  'bk-tag': { template: '<span class="bk-tag"><slot /></span>' },
};

describe('EnvSettingsTab numbering section', () => {
  it('普通环境不渲染环境编号区块', () => {
    const wrapper = mount(EnvSettingsTab, {
      props: { env: { name: 'plain-env', displayName: 'Plain Env' } },
      global: { stubs },
    });
    expect(wrapper.find('[data-testid="env-numbering-section"]').exists()).toBe(false);
  });

  it('已绑定环境展示主编号与完整连续编号列表', () => {
    const wrapper = mount(EnvSettingsTab, {
      props: {
        env: {
          name: 'sgame-01',
          displayName: 'Sgame 01',
          numbering: {
            status: 'BOUND',
            requested_count: 4,
            number: 10000,
            numbers: [10000, 10001, 10002, 10003],
          },
        },
      },
      global: { stubs },
    });
    expect(wrapper.find('[data-testid="env-numbering-section"]').exists()).toBe(true);
    expect(wrapper.text()).toContain('已绑定');
    expect(wrapper.text()).toContain('10000');
    expect(wrapper.text()).toContain('10003');
    expect(wrapper.get('[data-testid="env-builtin-var-number"]').text()).toContain('{{ .__env.number }}');
    expect(wrapper.get('[data-testid="env-builtin-var-number"]').text()).toContain('10000');
    expect(wrapper.get('[data-testid="env-builtin-var-numbers"]').text()).toContain('[10000, 10001, 10002, 10003]');
  });

  it('待分配环境在内置模板变量表中展示首次发布时分配提示', () => {
    const wrapper = mount(EnvSettingsTab, {
      props: {
        env: {
          name: 'sgame-pending',
          displayName: 'Sgame Pending',
          numbering: {
            status: 'PENDING',
            requested_count: 2,
            numbers: [],
          },
        },
      },
      global: { stubs },
    });
    expect(wrapper.get('[data-testid="env-builtin-var-number"]').text()).toContain('首次发布时分配');
    expect(wrapper.get('[data-testid="env-builtin-var-numbers"]').text()).toContain('首次发布时分配');
  });
});
