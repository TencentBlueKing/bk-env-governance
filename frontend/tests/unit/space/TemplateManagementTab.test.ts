import { flushPromises, mount } from '@vue/test-utils';
import { expect, it, vi } from 'vitest';

import { ListTemplates } from '@/api/environmentservice/api';
import AvatarTemplateFormSideSlider from '@/views/workbench/components/AvatarTemplateFormSideSlider.vue';
import CreateEnvironmentFromTemplateSideSlider from '@/views/space/components/CreateEnvironmentFromTemplateSideSlider.vue';
import TemplateFormSideSlider from '@/views/space/components/TemplateFormSideSlider.vue';
import TemplateManagementTab from '@/views/space/components/TemplateManagementTab.vue';

vi.mock(import('vue-i18n'), async importOriginal => ({
  ...await importOriginal(),
  useI18n: () => ({ t: (value: string) => value }),
}));

vi.mock('@blueking/tdesign-ui', () => ({
  Table: { template: '<div><slot /></div>' },
  TableColumn: { template: '<div />' },
}));
vi.mock('@/api/environmentservice/api', () => ({
  ListTemplates: vi.fn(),
  DeleteTemplate: vi.fn(),
  SetTemplateEnabled: vi.fn(),
}));
vi.mock('@/views/space/components/CreateEnvironmentFromTemplateSideSlider.vue', () => ({
  default: { name: 'CreateEnvironmentFromTemplateSideSlider', props: ['isShow'], template: '<div />' },
}));
vi.mock('@/views/workbench/components/AvatarTemplateFormSideSlider.vue', () => ({
  default: {
    name: 'AvatarTemplateFormSideSlider', props: ['isShow', 'templateId'], emits: ['use-yaml'], template: '<div />',
  },
}));
vi.mock('@/views/space/components/TemplateFormSideSlider.vue', () => ({
  default: { name: 'TemplateFormSideSlider', props: ['isShow', 'templateId'], template: '<div />' },
}));

it('保留共享列表与创建环境抽屉，并按视图选择或切换编辑器', async () => {
  vi.mocked(ListTemplates).mockResolvedValue({ templates: [], total: 0 });
  const wrapper = mount(TemplateManagementTab, {
    props: { spaceId: 'space-1', avatarView: true },
    global: {
      directives: { 'bk-tooltips': () => {} },
      stubs: {
        BkButton: { template: '<button><slot /></button>' },
        BkSelect: true,
        BkOption: true,
        BkInput: true,
        BkDialog: true,
      },
    },
  });
  await flushPromises();
  await wrapper.get('button').trigger('click');
  const avatar = wrapper.getComponent(AvatarTemplateFormSideSlider);
  const yaml = wrapper.getComponent(TemplateFormSideSlider);
  expect(avatar.props('isShow')).toBe(true);
  expect(yaml.props('isShow')).toBe(false);
  avatar.vm.$emit('use-yaml');
  await wrapper.vm.$nextTick();
  expect(avatar.props('isShow')).toBe(false);
  expect(yaml.props('isShow')).toBe(true);

  await wrapper.setProps({ avatarView: false });
  await wrapper.get('button').trigger('click');
  expect(yaml.props('isShow')).toBe(true);
  expect(wrapper.findComponent(AvatarTemplateFormSideSlider).exists()).toBe(false);
  expect(wrapper.findComponent(CreateEnvironmentFromTemplateSideSlider).exists()).toBe(true);
  expect(ListTemplates).toHaveBeenCalledWith(expect.objectContaining({ spaceId: 'space-1' }));
  wrapper.unmount();
});
