import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import EnvironmentCreate from '@/views/environment/EnvironmentCreate.vue';

const { createEnvironment, replace } = vi.hoisted(() => ({
  createEnvironment: vi.fn(),
  replace: vi.fn(),
}));

const routeState = {
  params: { spaceId: 'space-1' },
  query: {} as Record<string, string>,
};

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (value: string) => value,
  }),
  createI18n: () => ({
    global: { t: (value: string) => value },
    install: () => {},
  }),
}));

vi.mock('bkui-vue', () => ({ Message: vi.fn() }));

vi.mock('vue-router', () => ({
  useRoute: () => routeState,
  useRouter: () => ({
    replace,
    back: vi.fn(),
    push: vi.fn(),
  }),
  onBeforeRouteLeave: vi.fn(),
}));

vi.mock('@/api/environmentservice/api', () => ({
  CreateEnvironment: (...args: unknown[]) => createEnvironment(...args),
}));

vi.mock('@/api/spaceservice/api', () => ({
  GetSpaceNumbering: async () => ({ config: { enabled: true, max_count: 4 } }),
}));

const mountPage = () =>
  mount(EnvironmentCreate, {
    global: {
      stubs: {
        BkLoading: { template: '<div><slot /></div>' },
        BkSteps: { template: '<div />' },
        BkForm: {
          template: '<form><slot /></form>',
          methods: {
            validate() {
              return Promise.resolve(true);
            },
          },
        },
        BkFormItem: {
          props: ['label', 'property', 'required'],
          template: '<div :data-property="property"><span>{{ label }}</span><slot /></div>',
        },
        BkInput: {
          props: ['modelValue', 'disabled', 'type'],
          emits: ['update:modelValue', 'blur'],
          template:
            '<input :value="modelValue" :disabled="disabled" @input="$emit(\'update:modelValue\', $event.target.value)" @blur="$emit(\'blur\')" />',
        },
        BkRadioGroup: {
          props: ['modelValue'],
          emits: ['update:modelValue'],
          template: '<div data-testid="env-bcs-source"><slot /></div>',
        },
        BkRadio: {
          props: ['label'],
          template:
            '<button type="button" :data-source="label" @click="$parent.$emit(\'update:modelValue\', label)"></button>',
        },
        BkButton: {
          props: ['disabled', 'loading', 'theme'],
          template: '<button type="button" :disabled="disabled"><slot /></button>',
        },
        BcsProjectCandidateSelect: {
          props: ['modelValue', 'spaceId', 'required'],
          emits: ['update:modelValue'],
          template:
            '<div data-testid="bcs-candidate-select" :data-space-id="spaceId"><button type="button" data-testid="pick-alpha" @click="$emit(\'update:modelValue\', \'alpha\')"></button></div>',
        },
        Info: { template: '<span />' },
      },
    },
  });

const fillBasicInfo = async (wrapper: ReturnType<typeof mountPage>) => {
  const nameInput = wrapper.get('[data-property="name"] input');
  await nameInput.setValue('dev-feature');
  const displayInput = wrapper.get('[data-property="displayName"] input');
  await displayInput.setValue('开发环境');
};

const click = async (wrapper: ReturnType<typeof mountPage>, label: string) => {
  const button = wrapper.findAll('button').find(item => item.text() === label);
  expect(button?.element.disabled).toBe(false);
  await button!.trigger('click');
  await flushPromises();
};

describe('创建环境向导', () => {
  beforeEach(() => {
    routeState.query = {};
    vi.clearAllMocks();
    createEnvironment.mockResolvedValue({ environment: { environmentId: 'env-1' } });
  });

  it('下一步和上一步保留输入，只在最终确认时创建并进入详情', async () => {
    const wrapper = mountPage();
    await fillBasicInfo(wrapper);
    expect(wrapper.text()).not.toContain('容器项目来源');
    await click(wrapper, '下一步');
    expect(wrapper.text()).toContain('容器项目来源');
    expect(wrapper.text()).not.toContain('保存画布');
    await click(wrapper, '上一步');
    expect(wrapper.get<HTMLInputElement>('[data-property="name"] input').element.value).toBe('dev-feature');
    await click(wrapper, '下一步');
    expect(createEnvironment).not.toHaveBeenCalled();
    await click(wrapper, '创建环境');
    expect(createEnvironment).toHaveBeenCalledTimes(1);
    expect(createEnvironment).toHaveBeenCalledWith({
      spaceId: 'space-1',
      name: 'dev-feature',
      displayName: '开发环境',
      description: '',
    });
    expect(replace).toHaveBeenCalledWith(
      expect.objectContaining({ params: expect.objectContaining({ envId: 'env-1' }) }),
    );
  });

  it('显式申请编号和绑定项目随创建请求提交', async () => {
    const wrapper = mountPage();
    await fillBasicInfo(wrapper);
    await click(wrapper, '下一步');
    await wrapper.get('[data-source="bind"]').trigger('click');
    expect(wrapper.findAll('button').find(item => item.text() === '创建环境')?.element.disabled).toBe(true);
    await wrapper.get('[data-testid="pick-alpha"]').trigger('click');
    await wrapper.get('[data-source="request"]').trigger('click');
    await wrapper.get('[data-testid="env-numbering-count-input"]').setValue('2');
    await click(wrapper, '创建环境');
    expect(createEnvironment).toHaveBeenCalledWith(
      expect.objectContaining({
        bcsProject: { projectCode: 'alpha' },
        numbering: { count: 2 },
      }),
    );
  });

  it('带环境 ID 的旧链接直接进入详情', async () => {
    routeState.query = { envId: 'env-1', step: '2' };
    mountPage();
    await flushPromises();
    expect(replace).toHaveBeenCalledWith(
      expect.objectContaining({ params: expect.objectContaining({ envId: 'env-1' }) }),
    );
    expect(createEnvironment).not.toHaveBeenCalled();
  });
});
