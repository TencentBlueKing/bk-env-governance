import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { useClipboard } from '@vueuse/core';

import { GetTemplate, UpdateTemplate } from '@/api/environmentservice/api';
import TemplateFormSideSlider from '@/views/space/components/TemplateFormSideSlider.vue';

const { copyReference } = vi.hoisted(() => ({ copyReference: vi.fn() }));
vi.mock('@vueuse/core', () => ({ useClipboard: vi.fn(() => ({ copy: copyReference })) }));
vi.mock('bkui-vue', () => ({ Message: vi.fn() }));

vi.mock(import('vue-i18n'), async importOriginal => ({
  ...await importOriginal(),
  useI18n: () => ({ t: (value: string) => value }),
}));

vi.mock('@/api/environmentservice/api', () => ({
  GetTemplate: vi.fn(),
  RegisterTemplate: vi.fn(),
  UpdateTemplate: vi.fn(),
}));

const mountForm = (templateId?: string) =>
  mount(TemplateFormSideSlider, {
    props: { isShow: false, spaceId: 'space-1', templateId },
    global: {
      directives: { bkloading: () => {} },
      stubs: {
        BkSideslider: { template: '<div><slot /><slot name="footer" /></div>' },
        BkForm: { template: '<div><slot /></div>' },
        BkFormItem: { template: '<div><slot /></div>' },
        BkTable: {
          props: ['data'],
          provide() {
            return { templateRows: () => this.data };
          },
          template: '<div><slot /></div>',
        },
        BkTableColumn: {
          inject: ['templateRows'],
          props: ['label'],
          template: '<div>{{ label }}<slot v-for="row in templateRows()" :key="row.name" :row="row" /></div>',
        },
        BkInput: true,
        BkSelect: true,
        BkOption: true,
        BkCheckbox: true,
        BkSwitcher: true,
        BkButton: {
          props: ['disabled'],
          template: '<button :disabled="disabled"><slot /></button>',
        },
      },
    },
  });

describe('TemplateFormSideSlider', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('新建模板时不提供敏感选项', async () => {
    const wrapper = mountForm();
    await wrapper.setProps({ isShow: true });

    expect(wrapper.text()).toContain('默认值');
    expect(wrapper.text()).toContain('必填');
    expect(wrapper.text()).not.toContain('敏感');
  });

  it('编辑已有模板不展示敏感选项，保存时仍保留已有标记', async () => {
    vi.mocked(GetTemplate).mockResolvedValue({
      template: {
        name: 'game',
        displayName: '游戏模板',
        version: '1.0.0',
        enabled: true,
        manifestYaml: 'kind: Environment',
        variables: [
          { name: 'existing', type: 'string', required: true, sensitive: true },
          { name: 'size', type: 'number', defaultValue: '4' },
        ],
      },
    });
    const wrapper = mountForm('template-1');
    await wrapper.setProps({ isShow: true });
    await flushPromises();

    expect(wrapper.text()).not.toContain('敏感');
    await wrapper.findAll('button').find(button => button.text() === '保存')?.trigger('click');

    expect(UpdateTemplate).toHaveBeenCalledWith(
      expect.objectContaining({
        templateId: 'template-1',
        replaceVariables: true,
        variables: [
          expect.objectContaining({ name: 'existing', sensitive: true }),
          { name: 'size', type: 'number', defaultValue: '4' },
        ],
      }),
    );
    expect(vi.mocked(UpdateTemplate).mock.lastCall?.[0].variables?.[0]?.defaultValue).toBeUndefined();
  });

  it('复制可直接粘贴为 YAML 字段值的引用', async () => {
    vi.mocked(GetTemplate).mockResolvedValue({
      template: { variables: [{ name: 'ver_line' }, { name: 'invalid.name' }] },
    });
    const wrapper = mountForm('template-1');
    await wrapper.setProps({ isShow: true });
    await flushPromises();

    const buttons = wrapper.findAll('button').filter(button => button.text() === '复制引用');
    expect(buttons).toHaveLength(2);
    expect(buttons[1].attributes('disabled')).toBeDefined();
    await buttons[0].trigger('click');
    expect(useClipboard).toHaveBeenCalled();
    expect(copyReference).toHaveBeenCalledWith(`'{{ templateVar "ver_line" }}'`);
  });
});
