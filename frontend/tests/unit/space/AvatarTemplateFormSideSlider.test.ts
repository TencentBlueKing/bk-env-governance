import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { ListConfigSets } from '@/api/configsetservice/api';
import { ListCredentials } from '@/api/credentialservice/api';
import { createAvatarTemplate, getAvatarTemplate, updateAvatarTemplate } from '@/api/saas-client';
import { loadSpaceScopedInstances } from '@/services/componentCatalog';
import { createAvatarTemplateBlueprint } from '@/views/workbench/avatarTemplate';
import AvatarTemplateFormSideSlider from '@/views/workbench/components/AvatarTemplateFormSideSlider.vue';

vi.mock(import('vue-i18n'), async importOriginal => ({
  ...await importOriginal(),
  useI18n: () => ({ t: (value: string) => value }),
}));

vi.mock(import('@/api/saas-client'), () => ({
  createAvatarTemplate: vi.fn(),
  getAvatarTemplate: vi.fn(),
  updateAvatarTemplate: vi.fn(),
}));

vi.mock(import('@/api/credentialservice/api'), () => ({
  ListCredentials: vi.fn(),
}));

vi.mock(import('@/api/configsetservice/api'), () => ({
  ListConfigSets: vi.fn(),
}));

vi.mock(import('@/services/componentCatalog'), () => ({
  loadSpaceScopedInstances: vi.fn(),
}));

function open(templateId?: string) {
  return mount(AvatarTemplateFormSideSlider, {
    props: { spaceId: 'space-1', isShow: true, templateId },
    global: {
      directives: { bkloading: () => {} },
      stubs: {
        BkSideslider: { template: '<div><slot /><slot name="footer" /></div>' },
        BkForm: { template: '<div><slot /></div>' },
        BkFormItem: { props: ['label'], template: '<div :data-label="label"><slot /></div>' },
        BkInput: {
          props: ['modelValue', 'disabled'],
          template:
            '<input :value="modelValue" :disabled="disabled" @input="$emit(\'update:modelValue\', $event.target.value)" />',
        },
        BkSelect: {
          props: ['modelValue'],
          template:
            '<select :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"><slot /></select>',
        },
        BkOption: {
          props: ['id', 'name'],
          template: '<option :value="id">{{ name }}</option>',
        },
        BkSwitcher: {
          props: ['modelValue'],
          template:
            '<input type="checkbox" :checked="modelValue" @change="$emit(\'update:modelValue\', $event.target.checked)" />',
        },
        BkAlert: { template: '<div><slot /><slot name="action" /></div>' },
        BkButton: {
          props: ['disabled'],
          template: '<button :disabled="disabled"><slot /></button>',
        },
      },
    },
  });
}

function blueprintDetail() {
  const blueprint = createAvatarTemplateBlueprint();
  blueprint.name = 'old-template';
  blueprint.displayName = '旧模板';
  blueprint.sandbox.image = 'registry.example/avatar:v1';
  return { blueprint, template: { templateId: 'tpl-1' } };
}

function button(wrapper: ReturnType<typeof open>, label: string) {
  const match = wrapper.findAll('button').find(item => item.text() === label);
  if (!match) throw new Error(`按钮不存在：${label}`);
  return match;
}

beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(ListCredentials).mockResolvedValue({ credentials: [{ id: 'cred-1', name: 'oms' }] } as never);
  vi.mocked(loadSpaceScopedInstances).mockResolvedValue([
    { name: 'space_clb', displayName: '公共 CLB', componentType: 'clb' },
  ] as never);
  vi.mocked(ListConfigSets).mockResolvedValue({ configSets: [{ name: 'scripts', displayName: '脚本集' }] } as never);
});

describe('Avatar 模板表单', () => {
  it('以结构化表单提交 SaaS 新建，不提交模板元信息', async () => {
    const wrapper = open();
    const detail = blueprintDetail();
    vi.mocked(createAvatarTemplate).mockResolvedValue(detail);
    await wrapper.get('[data-label="模板标识"] input').setValue('new-template');
    await wrapper.get('[data-label="显示名称"] input').setValue('新模板');
    await wrapper.get('[data-label="基础镜像"] input').setValue(' registry.example/avatar:v2 ');
    await button(wrapper, '保存').trigger('click');
    await flushPromises();
    expect(createAvatarTemplate).toHaveBeenCalledWith(
      'space-1',
      expect.objectContaining({
        name: 'new-template',
        displayName: '新模板',
        sandbox: expect.objectContaining({ image: 'registry.example/avatar:v2' }),
      }),
    );
    expect(wrapper.emitted('saved')).toHaveLength(1);
    wrapper.unmount();
  });

  it('回填详情并通过 SaaS 更新，保留字符串形式的 ID', async () => {
    const detail = blueprintDetail();
    detail.blueprint.tcaplus.bkBizId = '9007199254740993';
    const wireDetail = {
      ...detail,
      blueprint: {
        ...detail.blueprint,
        sandbox: { ...detail.blueprint.sandbox, dataDisks: null },
        clb: { ...detail.blueprint.clb, rules: null },
        binaryApp: { ...detail.blueprint.binaryApp, configFiles: null },
      },
    };
    vi.mocked(getAvatarTemplate).mockResolvedValue(wireDetail as unknown as typeof detail);
    vi.mocked(updateAvatarTemplate).mockResolvedValue(detail);
    const wrapper = open('tpl-1');
    await flushPromises();
    await wrapper.get('[data-label="显示名称"] input').setValue('已编辑');
    await button(wrapper, '保存').trigger('click');
    await flushPromises();
    expect(getAvatarTemplate).toHaveBeenCalledWith('space-1', 'tpl-1');
    expect(updateAvatarTemplate).toHaveBeenCalledWith(
      'space-1',
      'tpl-1',
      expect.objectContaining({
        displayName: '已编辑',
        tcaplus: expect.objectContaining({ bkBizId: '9007199254740993' }),
      }),
    );
    wrapper.unmount();
  });

  it('编辑未启用 Tcaplus 的模板时，首次开启回填 1 个区并支持选择空间 OMS 凭证', async () => {
    const detail = blueprintDetail();
    Object.assign(detail.blueprint.tcaplus, { zoneCount: 0, createMode: '' });
    vi.mocked(getAvatarTemplate).mockResolvedValue(detail);
    vi.mocked(updateAvatarTemplate).mockResolvedValue(detail);
    const wrapper = open('tpl-1');
    await flushPromises();
    await wrapper.get('[data-label="启用 Tcaplus"] input').setValue(true);
    expect(wrapper.get<HTMLInputElement>('[data-label="游戏区数量"] input').element.value).toBe('1');
    await wrapper.get('[data-label="游戏区数量"] input').setValue('2');
    await wrapper.get('[data-label="OMS 凭证"] select').setValue('cred-1');
    await button(wrapper, '保存').trigger('click');
    await flushPromises();
    expect(updateAvatarTemplate).toHaveBeenCalledWith(
      'space-1',
      'tpl-1',
      expect.objectContaining({
        tcaplus: expect.objectContaining({
          enabled: true,
          zoneCount: 2,
          createMode: 'none',
          omsCredentialId: 'cred-1',
        }),
      }),
    );
    wrapper.unmount();
  });

  it('含额外组件或无法映射配置时禁止覆盖，并引导切换为标准编辑', async () => {
    const detail = blueprintDetail();
    detail.blueprint.extraComponents = ['redis'];
    detail.blueprint.unmappedWarnings = ['沙箱包含场景表单未覆盖的高级字段'];
    vi.mocked(getAvatarTemplate).mockResolvedValue(detail);
    const wrapper = open('tpl-1');
    await flushPromises();
    expect(wrapper.text()).toContain('redis');
    expect(wrapper.text()).toContain('沙箱包含场景表单未覆盖的高级字段');
    await button(wrapper, '保存').trigger('click');
    expect(updateAvatarTemplate).not.toHaveBeenCalled();
    await button(wrapper, '切换为标准编辑').trigger('click');
    expect(wrapper.emitted('use-yaml')).toHaveLength(1);
    wrapper.unmount();
  });

  it('加载失败时禁止保存并提供重试', async () => {
    vi.mocked(getAvatarTemplate).mockRejectedValueOnce(new Error('详情不可用')).mockResolvedValue(blueprintDetail());
    const wrapper = open('tpl-1');
    await flushPromises();
    expect(wrapper.text()).toContain('详情不可用');
    expect(button(wrapper, '保存').attributes('disabled')).toBeDefined();
    await button(wrapper, '重试').trigger('click');
    await flushPromises();
    expect(button(wrapper, '保存').attributes('disabled')).toBeUndefined();
    wrapper.unmount();
  });

  it('配置文件按目标路径和正文提交；失败时保留输入并允许重试', async () => {
    const detail = blueprintDetail();
    vi.mocked(getAvatarTemplate).mockResolvedValue(detail);
    vi.mocked(updateAvatarTemplate).mockRejectedValueOnce(new Error('保存失败')).mockResolvedValue(detail);
    const wrapper = open('tpl-1');
    await flushPromises();
    await button(wrapper, '添加配置文件').trigger('click');
    const pathInput = wrapper.get<HTMLInputElement>('[data-label="目标路径"] input');
    const contentInput = wrapper.get<HTMLInputElement>('[data-label="配置文件内容"] input');
    await pathInput.setValue(' /data/game/server.xml ');
    await contentInput.setValue('<server/>');
    await button(wrapper, '保存').trigger('click');
    await flushPromises();
    expect(wrapper.text()).toContain('保存失败');
    expect(pathInput.element.value).toBe(' /data/game/server.xml ');
    await button(wrapper, '保存').trigger('click');
    await flushPromises();
    expect(updateAvatarTemplate).toHaveBeenLastCalledWith(
      'space-1',
      'tpl-1',
      expect.objectContaining({
        binaryApp: expect.objectContaining({
          configFiles: [{ targetPath: '/data/game/server.xml', content: '<server/>' }],
        }),
      }),
    );
    expect(wrapper.emitted('saved')).toHaveLength(1);
    wrapper.unmount();
  });
});
