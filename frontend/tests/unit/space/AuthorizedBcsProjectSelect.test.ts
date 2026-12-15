import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import AuthorizedBcsProjectSelect from '@/views/space/components/AuthorizedBcsProjectSelect.vue';

const { listAuthorizedBcsProjects } = vi.hoisted(() => ({
  listAuthorizedBcsProjects: vi.fn(),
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

vi.mock('@/api/spaceservice/api', () => ({
  ListAuthorizedBcsProjects: (...args: unknown[]) => listAuthorizedBcsProjects(...args),
}));

const mountSelect = (bkBizId?: number) =>
  mount(AuthorizedBcsProjectSelect, {
    props: { bkBizId },
    global: {
      stubs: {
        BkFormItem: {
          props: ['label'],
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

describe('AuthorizedBcsProjectSelect', () => {
  beforeEach(() => {
    listAuthorizedBcsProjects.mockReset();
  });

  it('有 bkBizId 时拉取授权项目并展示名称与标识', async () => {
    listAuthorizedBcsProjects.mockResolvedValue({
      projects: [
        { projectId: 'p-1', projectCode: 'alpha', projectName: 'Alpha' },
        { projectId: 'p-2', projectCode: 'gamma', projectName: 'Gamma' },
      ],
    });

    const wrapper = mountSelect(1001);
    await flushPromises();

    expect(listAuthorizedBcsProjects).toHaveBeenCalledWith({ bkBizId: 1001 });
    const options = wrapper.findAll('[data-testid="bcs-project-option"]');
    expect(options.map(option => option.text())).toEqual(['Alpha (alpha)', 'Gamma (gamma)']);
  });

  it('接口失败时清空候选并展示错误信息', async () => {
    listAuthorizedBcsProjects.mockRejectedValue(new Error('BCS 项目服务未配置'));

    const wrapper = mountSelect(1001);
    await flushPromises();

    expect(wrapper.findAll('[data-testid="bcs-project-option"]')).toHaveLength(0);
    expect(wrapper.text()).toContain('BCS 项目服务未配置');
  });

  it('没有 bkBizId 时不发起请求', async () => {
    const wrapper = mountSelect();
    await flushPromises();

    expect(listAuthorizedBcsProjects).not.toHaveBeenCalled();
    expect(wrapper.findAll('[data-testid="bcs-project-option"]')).toHaveLength(0);
  });
});
