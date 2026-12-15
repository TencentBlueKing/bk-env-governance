import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ref } from 'vue';

import CreateSpaceDialog from '@/views/space/components/CreateSpaceDialog.vue';

const { createSpace } = vi.hoisted(() => ({
  createSpace: vi.fn(),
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

vi.mock('bkui-vue', () => ({ Message: vi.fn() }));

vi.mock('@/composables/useUser', () => ({
  useUser: () => ({
    user: ref({ username: 'alice' }),
  }),
}));

vi.mock('@/utils/auth', () => ({
  isLoginEnabled: () => true,
}));

vi.mock('@/api/spaceservice/api', () => ({
  SearchBkccBusinesses: vi.fn().mockResolvedValue({ businesses: [] }),
}));

vi.mock('@/views/space/components/createSpaceBcs', async importOriginal => {
  const actual = await importOriginal<typeof import('@/views/space/components/createSpaceBcs')>();
  return {
    ...actual,
    submitCreateSpace: (...args: unknown[]) => createSpace(...args),
  };
});

const mountDialog = () =>
  mount(CreateSpaceDialog, {
    props: { isShow: true },
    global: {
      stubs: {
        BkDialog: { template: '<div><slot /><slot name="footer" /></div>' },
        BkForm: {
          template: '<form><slot /></form>',
          methods: {
            validate() {
              return Promise.resolve(true);
            },
          },
        },
        BkFormItem: {
          props: ['label', 'property'],
          template: '<div :data-property="property"><span>{{ label }}</span><slot /></div>',
        },
        BkInput: {
          props: ['modelValue', 'placeholder'],
          emits: ['update:modelValue', 'blur'],
          template:
            '<input :value="modelValue" :placeholder="placeholder" @input="$emit(\'update:modelValue\', $event.target.value)" @blur="$emit(\'blur\')" />',
        },
        BkSelect: {
          props: ['placeholder'],
          template: '<div data-testid="biz-select" :data-placeholder="placeholder" />',
        },
        BkOption: { template: '<div />' },
        BkRadioGroup: {
          props: ['modelValue'],
          emits: ['update:modelValue'],
          template: '<div><slot /></div>',
        },
        BkRadio: {
          props: ['label'],
          template:
            '<button type="button" :data-source="label" @click="$parent.$emit(\'update:modelValue\', label)"></button>',
        },
        BkButton: { template: '<button><slot /></button>' },
        UserSelector: {
          props: { modelValue: {}, multiple: { type: Boolean } },
          template:
            '<div data-testid="managers-selector" :data-multiple="multiple">{{ Array.isArray(modelValue) ? modelValue.join(",") : modelValue }}</div>',
        },
        AuthorizedBcsProjectSelect: {
          props: ['modelValue', 'bkBizId'],
          emits: ['update:modelValue'],
          template:
            '<div data-testid="authorized-bcs-select"><button type="button" data-testid="pick-alpha" @click="$emit(\'update:modelValue\', \'alpha\')"></button></div>',
        },
        Info: { template: '<span />' },
      },
    },
  });

const fillBasicInfo = async (wrapper: ReturnType<typeof mountDialog>) => {
  await wrapper.get('[data-property="name"] input').setValue('demo');
  await wrapper.get('[data-property="displayName"] input').setValue('演示空间');
};

const clickConfirm = async (wrapper: ReturnType<typeof mountDialog>) => {
  const confirm = wrapper.findAll('button').find(button => button.text() === '确定');
  if (!confirm) {
    throw new Error('未找到确定按钮');
  }
  await confirm.trigger('click');
  await flushPromises();
};

describe('CreateSpaceDialog 表单布局', () => {
  it('空间名称提示写入 placeholder，不单独占一行', () => {
    const wrapper = mountDialog();
    const nameInput = wrapper.get('[data-property="name"] input');

    expect(nameInput.attributes('placeholder')).toBe('空间标识，由英文，数字和中划线组成。创建后不可修改');
    expect(wrapper.findAll('p').filter(node => node.text().includes('空间标识')).length).toBe(0);
  });

  it('管理员在空间描述之后、关联业务之前', () => {
    const wrapper = mountDialog();
    const properties = wrapper.findAll('[data-property]').map(node => node.attributes('data-property'));

    expect(properties.indexOf('description')).toBeLessThan(properties.indexOf('managers'));
    expect(properties.indexOf('managers')).toBeLessThan(properties.indexOf('bkBizId'));
  });

  it('关联业务下拉占位为请选择', () => {
    const wrapper = mountDialog();

    expect(wrapper.get('[data-testid="biz-select"]').attributes('data-placeholder')).toBe('请选择');
  });
});

describe('CreateSpaceDialog managers', () => {
  beforeEach(() => {
    createSpace.mockReset();
    createSpace.mockResolvedValue({ space: { spaceId: 'space-1' } });
  });

  it('展示人员选择器并预填创建者，支持多人', async () => {
    const wrapper = mountDialog();
    await flushPromises();

    const selector = wrapper.find('[data-testid="managers-selector"]');
    expect(selector.exists()).toBe(true);
    expect(selector.text()).toBe('alice');
    expect(selector.attributes('data-multiple')).toBe('true');
  });

  it('绑定已有时仍展示管理员选择器', async () => {
    const wrapper = mountDialog();
    await wrapper.find('[data-source="bind"]').trigger('click');
    await flushPromises();

    expect(wrapper.find('[data-testid="managers-selector"]').exists()).toBe(true);
  });
});

describe('CreateSpaceDialog 容器项目来源', () => {
  beforeEach(() => {
    createSpace.mockReset();
    createSpace.mockResolvedValue({ space: { spaceId: 'space-1' } });
  });

  it('不指定时创建请求省略 bcsProject', async () => {
    const wrapper = mountDialog();
    await fillBasicInfo(wrapper);
    await clickConfirm(wrapper);

    expect(createSpace).toHaveBeenCalledTimes(1);
    expect(createSpace.mock.calls[0][0]).not.toHaveProperty('bcsProject');
  });

  it('绑定已有时提交所选项目标识', async () => {
    const wrapper = mountDialog();
    await fillBasicInfo(wrapper);
    await wrapper.get('[data-source="bind"]').trigger('click');
    await flushPromises();
    await wrapper.get('[data-testid="pick-alpha"]').trigger('click');
    await clickConfirm(wrapper);

    expect(createSpace.mock.calls[0][0]).toMatchObject({
      managers: ['alice'],
      bcsProject: { sourceType: 'bind', projectCode: 'alpha' },
    });
  });

  it('新建时按空间名称推导项目标识', async () => {
    const wrapper = mountDialog();
    await fillBasicInfo(wrapper);
    await wrapper.get('[data-source="create"]').trigger('click');
    await clickConfirm(wrapper);

    expect(createSpace.mock.calls[0][0]).toMatchObject({
      bcsProject: { sourceType: 'create', projectCode: 'bkenv-demo' },
    });
  });

  it('选过项目后切回不指定应清空，创建请求不带 bcsProject', async () => {
    const wrapper = mountDialog();
    await fillBasicInfo(wrapper);
    await wrapper.get('[data-source="bind"]').trigger('click');
    await flushPromises();
    await wrapper.get('[data-testid="pick-alpha"]').trigger('click');
    await wrapper.get('[data-source="none"]').trigger('click');
    await clickConfirm(wrapper);

    expect(createSpace.mock.calls[0][0]).not.toHaveProperty('bcsProject');
  });
});
