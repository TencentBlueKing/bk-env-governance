import { flushPromises, mount } from '@vue/test-utils';
import { expect, it, vi } from 'vitest';

import { CreateEnvironmentFromTemplate, GetTemplate, ListTemplates } from '@/api/environmentservice/api';
import { GetSpaceNumbering } from '@/api/spaceservice/api';
import CreateEnvironmentFromTemplateSideSlider from '@/views/space/components/CreateEnvironmentFromTemplateSideSlider.vue';

vi.mock(import('vue-i18n'), async importOriginal => ({
  ...await importOriginal(),
  useI18n: () => ({ t: (value: string) => value }),
}));

vi.mock('bkui-vue', () => ({ Message: vi.fn() }));
vi.mock('@/api/environmentservice/api', () => ({
  CreateEnvironmentFromTemplate: vi.fn(),
  GetTemplate: vi.fn(),
  ListTemplates: vi.fn(),
}));
vi.mock('@/api/spaceservice/api', () => ({ GetSpaceNumbering: vi.fn() }));
vi.mock('@/views/environment/components/BcsProjectCandidateSelect.vue', () => ({
  default: { template: '<div />' },
}));

function open() {
  return mount(CreateEnvironmentFromTemplateSideSlider, {
    props: { spaceId: 'space-1', isShow: false, templateId: 'tpl-1' },
    global: {
      directives: { bkloading: () => {} },
      stubs: {
        BkSideslider: { template: '<div><slot /><slot name="footer" /></div>' },
        BkForm: { template: '<div><slot /></div>' },
        BkFormItem: { props: ['label'], template: '<div :data-label="label"><slot /></div>' },
        BkInput: {
          props: ['modelValue', 'type'],
          template: `
            <textarea v-if="type === 'textarea'" :value="modelValue" @input="$emit('update:modelValue', $event.target.value)" />
            <input v-else :type="type || 'text'" :value="modelValue" @input="$emit('update:modelValue', $event.target.value)" />
          `,
        },
        BkSelect: true,
        BkOption: true,
        BkCheckbox: true,
        BkButton: {
          props: ['disabled'],
          template: '<button :disabled="disabled"><slot /></button>',
        },
        RouterLink: true,
      },
    },
  });
}

async function fillEnvironment(wrapper: ReturnType<typeof open>) {
  await wrapper.setProps({ isShow: true });
  await flushPromises();
  await wrapper.get('[data-label="环境标识"] input').setValue('demo');
  await wrapper.get('[data-label="显示名称"] input').setValue('测试环境');
}

it('像普通参数一样提交 toString 和 Vue 内部属性同名的参数，修改值后须重新预检', async () => {
  vi.mocked(ListTemplates).mockResolvedValue({ templates: [], total: 0 });
  vi.mocked(GetSpaceNumbering).mockResolvedValue({});
  vi.mocked(GetTemplate).mockResolvedValue({
    template: {
      templateId: 'tpl-1',
      enabled: true,
      version: '1.0.0',
      variables: [
        { name: 'toString', type: 'string' },
        { name: '__v_raw', type: 'string', defaultValue: 'default' },
      ],
    },
  });
  vi.mocked(CreateEnvironmentFromTemplate).mockResolvedValue({ dryRun: true });

  const wrapper = open();
  await fillEnvironment(wrapper);
  const toStringInput = wrapper.get<HTMLInputElement>('[data-label="toString"] input');
  const vueKey = wrapper.get<HTMLInputElement>('[data-label="__v_raw"] input');
  expect(toStringInput.element.value).toBe('');
  expect(vueKey.element.value).toBe('default');
  await toStringInput.setValue('kept');
  await vueKey.setValue('changed');
  await wrapper.findAll('button').find(button => button.text() === '预检')?.trigger('click');
  await flushPromises();

  const variables = vi.mocked(CreateEnvironmentFromTemplate).mock.lastCall?.[0].variables;
  expect(Object.entries(variables || {}).sort()).toEqual([
    ['__v_raw', 'changed'],
    ['toString', 'kept'],
  ]);
  const create = wrapper.findAll('button').find(button => button.text() === '创建环境');
  expect(create?.attributes('disabled')).toBeUndefined();
  await toStringInput.setValue('updated');
  expect(create?.attributes('disabled')).toBeDefined();
  wrapper.unmount();
});

it('保留配置文件覆盖值的换行，预检和创建提交相同正文，敏感参数不回填', async () => {
  vi.mocked(ListTemplates).mockResolvedValue({ templates: [], total: 0 });
  vi.mocked(GetSpaceNumbering).mockResolvedValue({});
  vi.mocked(GetTemplate).mockResolvedValue({
    template: {
      templateId: 'tpl-1',
      enabled: true,
      version: '1.0.0',
      variables: [
        { name: 'avatar_env_file_1', type: 'string', defaultValue: 'PORT=2000\nREGION=test\n' },
        { name: 'avatar_file_2', type: 'string', defaultValue: 'single line' },
        { name: 'custom_file', type: 'string', defaultValue: 'first\nsecond' },
        { name: 'secret', type: 'string', sensitive: true, defaultValue: 'first\nsecond' },
        { name: 'workers', type: 'number', defaultValue: '3' },
      ],
    },
  });
  vi.mocked(CreateEnvironmentFromTemplate)
    .mockResolvedValueOnce({ dryRun: true })
    .mockResolvedValueOnce({ environment: { environmentId: 'env-1' } });

  const wrapper = open();
  await fillEnvironment(wrapper);
  const content = wrapper.get<HTMLTextAreaElement>('[data-label="avatar_env_file_1"] textarea');
  expect(content.element.value).toBe('PORT=2000\nREGION=test\n');
  expect(wrapper.get<HTMLTextAreaElement>('[data-label="avatar_file_2"] textarea').element.value).toBe('single line');
  expect(wrapper.get<HTMLTextAreaElement>('[data-label="custom_file"] textarea').element.value).toBe('first\nsecond');
  expect(wrapper.get<HTMLInputElement>('[data-label="secret"] input[type="password"]').element.value).toBe('');
  expect(wrapper.get<HTMLInputElement>('[data-label="workers"] input[type="number"]').element.value).toBe('3');

  const override = 'PORT=3000\n\nREGION=updated\n';
  await content.setValue(override);
  await wrapper.findAll('button').find(button => button.text() === '预检')?.trigger('click');
  await flushPromises();
  expect(CreateEnvironmentFromTemplate).toHaveBeenLastCalledWith(expect.objectContaining({
    dryRun: true, variables: expect.objectContaining({ avatar_env_file_1: override }),
  }));
  const create = wrapper.findAll('button').find(button => button.text() === '创建环境');
  expect(create?.attributes('disabled')).toBeUndefined();
  await create?.trigger('click');
  await flushPromises();
  expect(CreateEnvironmentFromTemplate).toHaveBeenLastCalledWith(expect.objectContaining({
    dryRun: false, variables: expect.objectContaining({ avatar_env_file_1: override }),
  }));
  expect(wrapper.emitted('created')).toHaveLength(1);
  wrapper.unmount();
});
