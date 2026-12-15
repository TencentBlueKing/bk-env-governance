import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import BcsProjectCandidateSelect from '@/views/environment/components/BcsProjectCandidateSelect.vue';

const { listBcsProjects } = vi.hoisted(() => ({
  listBcsProjects: vi.fn(),
}));

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (value: string) => value,
  }),
  createI18n: () => ({
    global: { t: (value: string) => value },
    install: () => {},
  }),
}));

vi.mock('@/api/environmentservice/api', () => ({
  ListBcsProjects: (...args: unknown[]) => listBcsProjects(...args),
}));

const mountSelect = (spaceId = 'space-1') =>
  mount(BcsProjectCandidateSelect, {
    props: { spaceId, required: true },
    global: {
      stubs: {
        BkFormItem: {
          props: ['label', 'required'],
          template: '<div><span>{{ label }}</span><slot /></div>',
        },
        BkSelect: { template: '<div data-testid="bcs-project-select"><slot /></div>' },
        BkOption: {
          props: ['label', 'value'],
          template: '<div data-testid="bcs-project-option">{{ label }}</div>',
        },
      },
    },
  });

describe('BcsProjectCandidateSelect', () => {
  beforeEach(() => {
    listBcsProjects.mockReset();
  });

  it('挂载时按 spaceId 拉取候选项目并展示名称与标识', async () => {
    listBcsProjects.mockResolvedValue({
      projects: [
        { projectId: 'p-1', projectCode: 'alpha', projectName: 'Alpha' },
        { projectId: 'p-2', projectCode: 'gamma', projectName: 'Gamma' },
      ],
    });

    const wrapper = mountSelect();
    await flushPromises();

    expect(listBcsProjects).toHaveBeenCalledWith({ spaceId: 'space-1' });
    const options = wrapper.findAll('[data-testid="bcs-project-option"]');
    expect(options.map(option => option.text())).toEqual(['Alpha (alpha)', 'Gamma (gamma)']);
  });

  it('接口失败时清空候选并展示错误信息', async () => {
    listBcsProjects.mockRejectedValue(new Error('BCS 项目服务未配置'));

    const wrapper = mountSelect();
    await flushPromises();

    expect(wrapper.findAll('[data-testid="bcs-project-option"]')).toHaveLength(0);
    expect(wrapper.text()).toContain('BCS 项目服务未配置');
  });

  it('没有 spaceId 时不发起请求', async () => {
    const wrapper = mountSelect('');
    await flushPromises();

    expect(listBcsProjects).not.toHaveBeenCalled();
    expect(wrapper.findAll('[data-testid="bcs-project-option"]')).toHaveLength(0);
  });
});
