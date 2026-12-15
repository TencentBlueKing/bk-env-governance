import { flushPromises, mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';

import EnvSettingsTab from '@/views/environment/components/EnvSettingsTab.vue';
import InfoItem from '@/components/common/InfoItem.vue';

import type { Environment } from '@/api/environmentservice/types';

vi.mock('bkui-vue', () => ({
  Message: vi.fn(),
}));

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (value: string) => value,
  }),
}));

vi.mock('@/utils/time', () => ({
  formatTime: (input?: Date | number | string) => {
    if (!input) return '-';
    return String(input);
  },
}));

const mountTab = (env: null | Partial<Environment>) =>
  mount(EnvSettingsTab, {
    props: {
      env: env as Environment | null,
    },
    global: {
      stubs: {
        BcsContent: {
          props: ['title'],
          template: '<section><h2>{{ title }}</h2><slot /></section>',
        },
        'bk-tag': { template: '<span class="bk-tag"><slot /></span>' },
      },
    },
  });

describe('EnvSettingsTab', () => {
  it('在基本信息中展示已引用的容器项目', async () => {
    const wrapper = mountTab({
      name: 'dev-detail',
      bcsProjectCode: 'alpha',
    });
    await flushPromises();

    expect(wrapper.findAll('h2').map(h => h.text())).toEqual(['基本信息', '内置模板变量']);
    expect(wrapper.get('[data-testid="env-bcs-project-code"]').text()).toContain('alpha');
    expect(wrapper.text()).not.toContain('关联项目');
  });

  it('未引用时展示占位符且不对标识做 trim', async () => {
    const emptyWrapper = mountTab({
      name: 'dev-empty',
      bcsProjectCode: '',
    });
    await flushPromises();
    expect(emptyWrapper.get('[data-testid="env-bcs-project-code"]').text()).toContain('-');

    const spacedWrapper = mountTab({
      name: 'dev-spaced',
      bcsProjectCode: '  alpha  ',
    });
    await flushPromises();
    expect(spacedWrapper.get('[data-testid="env-bcs-project-code"]').html()).toContain('  alpha  ');
  });

  it('基本信息展示环境 ID、名称与创建信息', async () => {
    const wrapper = mountTab({
      environmentId: 'env-12345',
      spaceId: 'space-demo',
      name: 'dev-detail',
      displayName: '详情环境',
      description: '用于联调',
      createdBy: 'jamesge',
      bcsProjectCode: 'proj-alpha',
    });
    await flushPromises();

    expect(wrapper.get('[data-testid="env-id"]').text()).toContain('env-12345');
    expect(wrapper.text()).toContain('dev-detail');
    expect(wrapper.text()).toContain('详情环境');
    expect(wrapper.text()).toContain('jamesge');
    expect(wrapper.findAllComponents(InfoItem).map(item => item.props('label'))).toEqual([
      '环境 ID',
      '环境名称',
      '显示名称',
      '创建者',
      '创建时间',
      '容器项目',
      '环境描述',
    ]);
  });

  it('内置模板变量表格展示基础元数据并支持复制变量表达式', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    });

    const wrapper = mountTab({
      environmentId: 'env-meta-01',
      spaceId: 'space-qz',
      name: 'qz-demo-single-001',
      displayName: '轻舟 demo 通用单服 001',
      createdBy: 'sheenwang',
      bcsProjectCode: 'proj-qz',
    });
    await flushPromises();

    expect(wrapper.find('[data-testid="env-builtin-vars-section"]').exists()).toBe(true);
    expect(wrapper.get('[data-testid="env-builtin-var-id"]').text()).toContain('{{ .__env.id }}');
    expect(wrapper.get('[data-testid="env-builtin-var-id"]').text()).toContain('env-meta-01');
    expect(wrapper.get('[data-testid="env-builtin-var-name"]').text()).toContain('qz-demo-single-001');
    expect(wrapper.get('[data-testid="env-builtin-var-display_name"]').text()).toContain('轻舟 demo 通用单服 001');
    expect(wrapper.get('[data-testid="env-builtin-var-created_by"]').text()).toContain('sheenwang');
    expect(wrapper.get('[data-testid="env-builtin-var-space_id"]').text()).toContain('space-qz');
    expect(wrapper.get('[data-testid="env-builtin-var-bcs_project_code"]').text()).toContain('proj-qz');
    expect(wrapper.find('[data-testid="env-builtin-var-number"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="env-builtin-var-numbers"]').exists()).toBe(false);

    await wrapper.get('[data-testid="env-builtin-var-name"] .cursor-pointer').trigger('click');
    await flushPromises();
    expect(writeText).toHaveBeenCalledWith('{{ .__env.name }}');
  });

  it('有来源时才展示模板与克隆字段', async () => {
    const withoutSource = mountTab({ name: 'plain' });
    await flushPromises();
    expect(withoutSource.text()).not.toContain('模板 ID');
    expect(withoutSource.text()).not.toContain('来源环境 ID');

    const withSource = mountTab({
      name: 'from-tpl',
      templateId: 'tpl-9',
      templateVersion: 'v2',
      sourceEnvId: 'env-src',
    });
    await flushPromises();
    expect(withSource.text()).toContain('模板 ID');
    expect(withSource.text()).toContain('tpl-9');
    expect(withSource.text()).toContain('模板版本');
    expect(withSource.text()).toContain('v2');
    expect(withSource.text()).toContain('来源环境 ID');
    expect(withSource.text()).toContain('env-src');
  });
});
