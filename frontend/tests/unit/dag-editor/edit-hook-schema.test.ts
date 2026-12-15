import { beforeEach, describe, expect, it, vi } from 'vitest';
import { flushPromises, mount } from '@vue/test-utils';
import { defineComponent, nextTick } from 'vue';

import LifecycleHookDialog from '@/components/dag-editor/editor/LifecycleHookDialog.vue';
import {
  buildHookInputFormSchema,
  coerceHookInputForSchema,
} from '@/components/dag-editor/editor/hookSchemaForm';

const mocks = vi.hoisted(() => {
  const user = { value: null as null | { username: string } };
  return {
    user,
    fetchCurrentUser: vi.fn(async () => {
      user.value = { username: 'tester' };
    }),
    httpRequest: vi.fn(async () => ({ data: {} })),
  };
});

vi.mock('@blueking/bkui-form', () => ({
  __esModule: true,
  default: () =>
    defineComponent({
      name: 'BkSchemaForm',
      props: ['httpAdapter', 'modelValue', 'schema'],
      methods: {
        validateForm() {
          return true;
        },
      },
      template: '<div class="mock-schema-form">schema-form</div>',
    }),
}));

vi.mock('bkui-vue', () => ({ Message: vi.fn() }));
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (v: string) => v }) }));
vi.mock('@/api/http-client', () => ({ default: { request: mocks.httpRequest } }));
vi.mock('@/composables/useUser', () => ({
  useUser: () => ({
    user: mocks.user,
    fetchCurrentUser: mocks.fetchCurrentUser,
  }),
}));

const bksopsTemplate = {
  name: 'bksops-hook',
  displayName: '标准运维流程',
  inputSchema: {
    type: 'object',
    required: ['template_id'],
    'ui:order': ['template_id', 'constants'],
    properties: {
      template_id: { type: 'string', title: '流程模板' },
      constants: {
        type: 'array',
        title: '全局参数',
        'ui:component': {
          name: 'bfArray',
          remoteRows: {
            url: '/api/v1/plugin-resources/bksops/template-info',
            params: {
              bkBizId: '{{ $context.bkBizId }}',
              templateId: '{{ $rootData.template_id }}',
            },
            injectCurrentUser: 'operator',
            dataKey: 'constants',
          },
        },
        items: {
          type: 'object',
          properties: {
            key: { type: 'string' },
            value: { type: 'string' },
          },
        },
      },
    },
  },
  defaultBindings: {},
  allowUserEditFields: [],
  version: 'v1',
};

const listMock = vi.fn(async () => ({ templates: [bksopsTemplate] }));

vi.mock('@/api/environmentservice/api', () => ({
  ListLifecycleHookTemplates: (...args: unknown[]) => listMock(...args),
}));

const dialogStubs = {
  BkDialog: {
    template: '<div class="dialog"><slot /><slot name="footer" /></div>',
    props: ['isShow', 'isLoading'],
  },
  BkForm: {
    template: '<form><slot /></form>',
    methods: {
      clearValidate: vi.fn(),
      validate: vi.fn(async () => true),
    },
  },
  BkFormItem: { template: '<div><slot /></div>' },
  BkButton: { template: '<button><slot /></button>' },
  BkInput: {
    template: '<input :disabled="disabled" />',
    props: ['modelValue', 'disabled'],
  },
  BkOption: { template: '<option />' },
  BkSelect: {
    template: '<select :disabled="disabled"><slot /></select>',
    props: ['modelValue', 'disabled'],
  },
  BkSwitcher: { template: '<button />', props: ['modelValue'] },
};

const editHook = {
  name: 'hook-test',
  hookEvent: 'afterUpdate',
  templateRef: 'bksops-hook',
  required: false,
  timeoutSeconds: 30,
  retryCount: 0,
  orderIndex: 0,
  inputConfig: {
    template_id: '76995',
    constants: [{ key: '${params}', name: 'params', value: 'x' }],
    bk_biz_id: '100148',
  },
};

beforeEach(() => {
  vi.clearAllMocks();
  mocks.user.value = { username: 'tester' };
});

describe('Hook 参数渲染 Schema 兼容', () => {
  it('应移除 bkui-form 不支持的隐藏字段，同时保留隐藏字段的已有值', () => {
    const template = {
      ...bksopsTemplate,
      inputSchema: {
        ...bksopsTemplate.inputSchema,
        'ui:order': ['template_id', 'constants'],
        properties: {
          bk_biz_id: {
            type: 'string',
            title: '业务 ID',
            'ui:hidden': true,
          },
          operator: {
            type: 'string',
            title: '操作人',
            'ui:hidden': true,
          },
          ...bksopsTemplate.inputSchema.properties,
        },
      },
    };

    const schema = buildHookInputFormSchema(template, false);

    expect(schema?.properties).not.toHaveProperty('bk_biz_id');
    expect(schema?.properties).not.toHaveProperty('operator');
    expect(schema?.['ui:order']).toEqual(['template_id', 'constants']);

    const formData = coerceHookInputForSchema(schema, {
      bk_biz_id: '100148',
      template_id: '76995',
      constants: [],
    });
    expect(formData.bk_biz_id).toBe('100148');
  });
});

describe('编辑 Hook 弹窗参数完整性', () => {
  it('远程参数请求应等待用户加载并注入非空 operator', async () => {
    mocks.user.value = null;

    mount(LifecycleHookDialog, {
      props: {
        spaceId: 'space-1',
        componentType: 'bcs',
        schemaFormContext: { spaceId: 'space-1', bkBizId: '100148' },
        visible: true,
        isEdit: true,
        defaultEvent: 'afterUpdate',
        modelValue: editHook,
      },
      global: { stubs: dialogStubs },
    });
    await flushPromises();
    await nextTick();

    const request = mocks.httpRequest.mock.calls.find(([config]) =>
      String((config as { url?: string }).url).includes('/plugin-resources/bksops/template-info'),
    );
    expect(mocks.fetchCurrentUser).toHaveBeenCalledTimes(1);
    expect(request?.[0]).toMatchObject({
      params: {
        bkBizId: '100148',
        operator: 'tester',
        templateId: '76995',
      },
    });
  });

  it('编辑态在模板加载中也应展示 Hook 参数区域标题', async () => {
    let resolveList!: (v: unknown) => void;
    listMock.mockImplementationOnce(
      () =>
        new Promise(resolve => {
          resolveList = resolve;
        }),
    );

    const wrapper = mount(LifecycleHookDialog, {
      props: {
        spaceId: 'space-1',
        componentType: 'bcs',
        schemaFormContext: { spaceId: 'space-1', bkBizId: '100148' },
        visible: true,
        isEdit: true,
        defaultEvent: 'afterUpdate',
        modelValue: editHook,
      },
      global: { stubs: dialogStubs },
    });

    await nextTick();
    // 关键态：只要已选模板，就应露出参数区（避免异步 schema 未就绪时整块消失）
    expect(wrapper.text()).toContain('Hook 参数');

    resolveList({ templates: [bksopsTemplate] });
    await flushPromises();
    await nextTick();

    expect(wrapper.text()).toContain('Hook 参数');
    expect(wrapper.text()).toContain('schema-form');
  });

  it('编辑态名称与触发点不可修改，其余与创建一致可编辑', async () => {
    listMock.mockResolvedValueOnce({ templates: [bksopsTemplate] });

    const wrapper = mount(LifecycleHookDialog, {
      props: {
        spaceId: 'space-1',
        componentType: 'bcs',
        schemaFormContext: { spaceId: 'space-1', bkBizId: '100148' },
        visible: true,
        isEdit: true,
        defaultEvent: 'afterUpdate',
        modelValue: editHook,
      },
      global: { stubs: dialogStubs },
    });
    await flushPromises();

    const inputs = wrapper.findAll('input');
    const selects = wrapper.findAll('select');
    expect(inputs[0].attributes('disabled')).toBeDefined();
    expect(selects[0].attributes('disabled')).toBeDefined();
    // 模板选择仍可改
    expect(selects[1].attributes('disabled')).toBeUndefined();
    expect(wrapper.text()).toContain('schema-form');
  });
});
