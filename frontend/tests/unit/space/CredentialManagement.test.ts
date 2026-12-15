import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, h, ref } from 'vue';

import * as credentialApi from '@/api/credentialservice/api';
import * as memberApi from '@/api/memberservice/api';
import CredentialFormSideSlider from '@/views/space/components/CredentialFormSideSlider.vue';
import CredentialManagementTab from '@/views/space/components/CredentialManagementTab.vue';

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (value: string) => value,
  }),
}));

vi.mock('bkui-vue', () => ({ Message: vi.fn() }));

vi.mock('@blueking/tdesign-ui', async () => {
  const { defineComponent: define, h: render } = await import('vue');
  return {
    Table: define({
      props: { data: { type: Array, default: () => [] } },
      setup(props, { slots }) {
        return () => render('div', { class: 'table' }, [slots.default?.(), JSON.stringify(props.data)]);
      },
    }),
    TableColumn: define({ setup: () => () => null }),
  };
});

vi.mock('@/composables/useTableMaxHeight', () => ({
  useTableMaxHeight: () => ({ maxHeight: ref(500) }),
}));

vi.mock('@/composables/useUser', () => ({
  useUser: () => ({
    user: ref({ username: 'tester' }),
  }),
}));

vi.mock('@/api/memberservice/api', () => ({
  CheckPermission: vi.fn(),
}));

vi.mock('@/api/credentialservice/api', () => ({
  CreateCredential: vi.fn().mockResolvedValue({}),
  UpdateCredential: vi.fn().mockResolvedValue({}),
  DeleteCredential: vi.fn().mockResolvedValue({}),
  EnableCredential: vi.fn().mockResolvedValue({}),
  DisableCredential: vi.fn().mockResolvedValue({}),
  ListCredentials: vi.fn(),
  ListCredentialTypes: vi.fn(),
}));

const genericType = {
  code: 'generic',
  name: '通用密钥',
  schema: {
    type: 'object',
    required: ['value'],
    properties: {
      key: { type: 'string', title: '密钥名' },
      value: { type: 'string', title: '密钥值', sensitive: true },
    },
  },
};

const passthrough = (tag: string) => ({ template: `<${tag}><slot /><slot name="footer" /></${tag}>` });

const inputStub = defineComponent({
  props: { modelValue: { type: String, default: '' }, type: { type: String, default: 'text' } },
  emits: ['update:modelValue'],
  setup(props, { emit, attrs }) {
    return () =>
      h('input', {
        'data-label': attrs.placeholder,
        type: props.type,
        value: props.modelValue,
        onInput: (e: Event) => emit('update:modelValue', (e.target as HTMLInputElement).value),
      });
  },
});

const formStub = defineComponent({
  setup(_, { slots, expose }) {
    expose({ validate: () => Promise.resolve(true), clearValidate: () => {} });
    return () => h('form', slots.default?.());
  },
});

const formItemStub = defineComponent({
  props: { label: { type: String, default: '' } },
  setup(props, { slots }) {
    return () => h('label', { 'data-item': props.label }, slots.default?.());
  },
});

const sliderStubs = {
  BkSideslider: passthrough('section'),
  BkForm: formStub,
  BkFormItem: formItemStub,
  BkInput: inputStub,
  BkSelect: passthrough('div'),
  BkOption: { template: '<span />' },
  BkSwitcher: defineComponent({
    props: { modelValue: Boolean },
    emits: ['update:modelValue'],
    setup(props, { emit }) {
      return () => h('button', { class: 'switcher', onClick: () => emit('update:modelValue', !props.modelValue) });
    },
  }),
  BkButton: defineComponent({
    props: { theme: { type: String, default: '' } },
    emits: ['click'],
    setup(props, { slots, emit }) {
      return () => h('button', { 'data-theme': props.theme, onClick: () => emit('click') }, slots.default?.());
    },
  }),
};

const fillByLabel = async (wrapper: ReturnType<typeof mount>, label: string, value: string) => {
  await wrapper.find(`label[data-item="${label}"] input`).setValue(value);
};

describe('CredentialManagementTab', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(credentialApi.ListCredentialTypes).mockResolvedValue({ types: [genericType] });
    vi.mocked(credentialApi.ListCredentials).mockResolvedValue({
      credentials: [{ id: 'cred-1', name: 'biz-bkrepo', displayName: '业务 BKRepo', type: 'generic', status: 'active' }],
      total: 1,
    });
  });

  const mountTab = () =>
    mount(CredentialManagementTab, {
      props: { spaceId: 'space-1' },
      global: {
        directives: { bkTooltips: () => {} },
        stubs: {
          CredentialFormSideSlider: true,
          BkDialog: true,
          BkInput: true,
          BkTag: true,
          BkButton: defineComponent({
            props: { disabled: Boolean },
            setup(props, { slots, attrs }) {
              return () => h('button', { ...attrs, disabled: props.disabled }, slots.default?.());
            },
          }),
        },
      },
    });

  it('按空间加载凭证列表，并以 space:update 校验管理权限', async () => {
    vi.mocked(memberApi.CheckPermission).mockResolvedValue({ allowed: true });
    const wrapper = mountTab();
    await flushPromises();

    expect(credentialApi.ListCredentials).toHaveBeenCalledWith(expect.objectContaining({ spaceId: 'space-1' }));
    expect(memberApi.CheckPermission).toHaveBeenCalledWith({
      spaceId: 'space-1',
      userId: 'tester',
      permission: 'space:update',
    });
    expect(wrapper.text()).toContain('biz-bkrepo');
    expect(wrapper.find('[data-testid="create-credential"]').attributes('disabled')).toBeUndefined();
  });

  it('无管理权限时禁用新建按钮', async () => {
    vi.mocked(memberApi.CheckPermission).mockResolvedValue({ allowed: false });
    const wrapper = mountTab();
    await flushPromises();

    expect(wrapper.find('[data-testid="create-credential"]').attributes('disabled')).toBeDefined();
  });
});

describe('CredentialFormSideSlider', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  const mountSlider = async (credential: Record<string, string> | null) => {
    const wrapper = mount(CredentialFormSideSlider, {
      props: { isShow: false, spaceId: 'space-1', types: [genericType], credential },
      global: { stubs: sliderStubs },
    });
    await wrapper.setProps({ isShow: true });
    await flushPromises();
    return wrapper;
  };

  const clickConfirm = async (wrapper: ReturnType<typeof mount>) => {
    await wrapper.find('button[data-theme="primary"]').trigger('click');
    await flushPromises();
  };

  it('新建时默认 generic 类型，按 schema 字段提交空间级凭证', async () => {
    const wrapper = await mountSlider(null);
    await fillByLabel(wrapper, '凭证名称', 'biz-bkrepo');
    await fillByLabel(wrapper, '显示名称', '业务 BKRepo');
    await fillByLabel(wrapper, '密钥名', 'reader');
    await fillByLabel(wrapper, '密钥值', 'token-1');

    expect(wrapper.find('label[data-item="密钥值"] input').attributes('type')).toBe('password');
    await clickConfirm(wrapper);

    expect(credentialApi.CreateCredential).toHaveBeenCalledWith({
      spaceId: 'space-1',
      name: 'biz-bkrepo',
      displayName: '业务 BKRepo',
      description: undefined,
      type: 'generic',
      data: { key: 'reader', value: 'token-1' },
      scope: { type: 'space' },
    });
    expect(wrapper.emitted('success')).toHaveLength(1);
  });

  it('显示名称选填，不填时不提交', async () => {
    const wrapper = await mountSlider(null);
    await fillByLabel(wrapper, '凭证名称', 'rainbow-prod');
    await fillByLabel(wrapper, '密钥值', 'token-1');
    await clickConfirm(wrapper);

    expect(credentialApi.CreateCredential).toHaveBeenCalledWith(
      expect.objectContaining({ name: 'rainbow-prod', displayName: undefined }),
    );
  });

  it('编辑时默认不展示也不提交密钥字段', async () => {
    const wrapper = await mountSlider({ id: 'cred-1', name: 'biz-bkrepo', displayName: '旧名称', type: 'generic' });
    expect(wrapper.find('label[data-item="密钥值"]').exists()).toBe(false);

    await fillByLabel(wrapper, '显示名称', '新名称');
    await clickConfirm(wrapper);

    expect(credentialApi.UpdateCredential).toHaveBeenCalledWith({
      spaceId: 'space-1',
      credentialId: 'cred-1',
      displayName: '新名称',
      description: '',
      data: undefined,
    });
  });

  it('编辑时开启更新密钥后整体覆盖提交', async () => {
    const wrapper = await mountSlider({ id: 'cred-1', name: 'biz-bkrepo', displayName: '名称', type: 'generic' });
    await wrapper.find('.switcher').trigger('click');
    await fillByLabel(wrapper, '密钥名', 'reader2');
    await fillByLabel(wrapper, '密钥值', 'token-2');
    await clickConfirm(wrapper);

    expect(credentialApi.UpdateCredential).toHaveBeenCalledWith(
      expect.objectContaining({ credentialId: 'cred-1', data: { key: 'reader2', value: 'token-2' } }),
    );
  });
});
