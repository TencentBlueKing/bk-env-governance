import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, h, ref } from 'vue';

import * as configSetApi from '@/api/configsetservice/api';
import * as memberApi from '@/api/memberservice/api';
import { Message } from 'bkui-vue';
import { useConfigSetFileHints } from '@/components/dag-editor/composables/useConfigSetFileHints';
import ConfigSetFormSideSlider from '@/views/space/components/ConfigSetFormSideSlider.vue';
import ConfigSetManagementTab from '@/views/space/components/ConfigSetManagementTab.vue';
import {
  collectConfigSetGroups,
  configSetFileExpression,
  formatBytes,
  groupConfigSetFiles,
  validateConfigSetFiles,
} from '@/views/space/components/configSetForm';

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (value: string, params?: Record<string, unknown>) =>
      params ? value.replace(/\{(\w+)\}/g, (_, k) => String(params[k] ?? '')) : value,
  }),
}));

vi.mock('bkui-vue', () => ({ Message: vi.fn() }));
vi.mock('@/utils/time', () => ({ formatTime: (v?: string) => v || '--' }));
vi.mock('@vueuse/core', async importOriginal => ({
  ...(await importOriginal<typeof import('@vueuse/core')>()),
  useClipboard: () => ({ copy: vi.fn() }),
}));

vi.mock('@blueking/tdesign-ui', async () => {
  const { defineComponent: define, h: render, inject, provide } = await import('vue');
  const tableRows = Symbol('table rows');
  return {
    Table: define({
      props: { data: { type: Array, default: () => [] } },
      setup(props, { slots }) {
        provide(tableRows, () => props.data);
        return () => render('div', { class: 'table' }, slots.default?.());
      },
    }),
    TableColumn: define({
      props: { colKey: { type: String, default: '' } },
      setup(props, { slots }) {
        const rows = inject<() => unknown[]>(tableRows, () => []);
        return () => render('div', { 'data-col': props.colKey }, rows().flatMap(row => slots.default?.({ row }) ?? []));
      },
    }),
  };
});

vi.mock('@/composables/useTableMaxHeight', () => ({
  useTableMaxHeight: () => ({ maxHeight: ref(500) }),
}));

vi.mock('@/composables/useUser', () => ({
  useUser: () => ({ user: ref({ username: 'tester' }) }),
}));

vi.mock('@/api/memberservice/api', () => ({ CheckPermission: vi.fn() }));

vi.mock('@/api/configsetservice/api', () => ({
  CreateConfigSet: vi.fn().mockResolvedValue({}),
  UpdateConfigSet: vi.fn().mockResolvedValue({ versionCreated: true, configSet: { latestVersion: 3 } }),
  GetConfigSet: vi.fn(),
  ListConfigSets: vi.fn(),
  DeleteConfigSet: vi.fn().mockResolvedValue({}),
  ListConfigSetReferences: vi.fn(),
}));

describe('configSetForm', () => {
  it('生成引用表达式并格式化字节数', () => {
    expect(configSetFileExpression('game', 'start.sh')).toBe('{{ configSetFile "game/start.sh" }}');
    expect(formatBytes(10)).toBe('10 B');
    expect(formatBytes(2048)).toBe('2.0 KiB');
    expect(formatBytes(3 * 1024 * 1024)).toBe('3.00 MiB');
  });

  it('校验文件约束', () => {
    expect(validateConfigSetFiles([{ name: 'start.sh', content: 'echo' }])).toBeNull();
    expect(validateConfigSetFiles([])?.key).toBe('配置集至少包含一个文件');
    expect(validateConfigSetFiles([{ name: 'a/b', content: '' }])?.key).toContain('不合法');
    expect(
      validateConfigSetFiles([
        { name: 'a', content: '' },
        { name: 'a', content: '' },
      ])?.key,
    ).toContain('重复');
    expect(validateConfigSetFiles([{ name: 'a', content: 'x\u0000' }])?.key).toContain('空字节');
    expect(validateConfigSetFiles([{ name: 'a', content: '{{ configSetFile "g/b" }}' }])?.key).toContain('嵌套');
    expect(validateConfigSetFiles([{ name: 'a', content: 'x'.repeat(512 * 1024 + 1) }])?.key).toContain('512 KiB');
    const big = Array.from({ length: 5 }, (_, i) => ({ name: `f${i}`, content: 'x'.repeat(512 * 1024) }));
    expect(validateConfigSetFiles(big)?.key).toContain('2 MiB');
    const many = Array.from({ length: 65 }, (_, i) => ({ name: `f${i}`, content: '' }));
    expect(validateConfigSetFiles(many)?.key).toContain('最多');
    expect(validateConfigSetFiles([{ name: 'a', content: '', group: 'g'.repeat(65) }])?.key).toContain('分组名称超过');
  });

  it('按分组聚合文件列表并保留原始索引', () => {
    const files = [
      { name: 'bootstrap.sh', content: '', group: '生命周期' },
      { name: 'tcaplus.env', content: '' },
      { name: 'start.sh', content: '', group: ' 生命周期 ' },
      { name: 'cfg-adjust-time.sh', content: '', group: '配置操作' },
    ];
    expect(collectConfigSetGroups(files, ['自定义分组'])).toEqual(['生命周期', '配置操作', '自定义分组']);
    const groups = groupConfigSetFiles(files, '未分组', ['自定义分组']);
    expect(groups.map(g => ({ key: g.key, label: g.label, indices: g.items.map(i => i.index) }))).toEqual([
      { key: '生命周期', label: '生命周期', indices: [0, 2] },
      { key: '配置操作', label: '配置操作', indices: [3] },
      { key: '自定义分组', label: '自定义分组', indices: [] },
      { key: '', label: '未分组', indices: [1] },
    ]);
  });
});

const buttonStub = defineComponent({
  props: { disabled: Boolean, theme: { type: String, default: '' } },
  emits: ['click'],
  setup(props, { slots, attrs, emit }) {
    return () =>
      h(
        'button',
        { ...attrs, disabled: props.disabled, 'data-theme': props.theme, onClick: () => emit('click') },
        slots.default?.(),
      );
  },
});

describe('ConfigSetManagementTab', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(configSetApi.ListConfigSets).mockResolvedValue({
      configSets: [{ configSetId: 'configset-1', name: 'kingswar-game', latestVersion: 2, fileCount: 3, referenceCount: 1 }],
      total: 1,
    });
  });

  const mountTab = (active = true) =>
    mount(ConfigSetManagementTab, {
      props: { spaceId: 'space-1', active },
      global: {
        directives: { bkTooltips: () => {} },
        stubs: { ConfigSetFormSideSlider: true, BkDialog: true, BkInput: true, BkButton: buttonStub },
      },
    });

  it('激活后按空间加载配置集，并以 space:update 校验管理权限', async () => {
    vi.mocked(memberApi.CheckPermission).mockResolvedValue({ allowed: true });
    const wrapper = mountTab();
    await flushPromises();
    expect(configSetApi.ListConfigSets).toHaveBeenCalledWith(expect.objectContaining({ spaceId: 'space-1' }));
    expect(memberApi.CheckPermission).toHaveBeenCalledWith({
      spaceId: 'space-1',
      userId: 'tester',
      permission: 'space:update',
    });
    expect(wrapper.text()).toContain('kingswar-game');
    expect(wrapper.find('[data-testid="create-configset"]').attributes('disabled')).toBeUndefined();
    // 版本号仅作内部标识，列表不展示
    expect(wrapper.find('[data-col="latestVersion"]').exists()).toBe(false);
    expect(wrapper.find('[data-col="fileCount"]').exists()).toBe(true);
    await wrapper.get('[data-testid="configset-name-link"]').trigger('click');
    expect(wrapper.getComponent(ConfigSetFormSideSlider).props('configSetName')).toBe('kingswar-game');
  });

  it('未激活时不请求，无管理权限时禁用新建', async () => {
    vi.mocked(memberApi.CheckPermission).mockResolvedValue({ allowed: false });
    const wrapper = mountTab(false);
    await flushPromises();
    expect(configSetApi.ListConfigSets).not.toHaveBeenCalled();
    await wrapper.setProps({ active: true });
    await flushPromises();
    expect(configSetApi.ListConfigSets).toHaveBeenCalledTimes(1);
    expect(wrapper.find('[data-testid="create-configset"]').attributes('disabled')).toBeDefined();
  });
});

const passthrough = (tag: string) => ({ template: `<${tag}><slot /><slot name="footer" /></${tag}>` });
const inputStub = defineComponent({
  props: { modelValue: { type: String, default: '' } },
  emits: ['update:modelValue'],
  setup(props, { emit, attrs }) {
    return () =>
      h('input', {
        'data-testid': attrs['data-testid'],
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
const sliderStubs = {
  BkSideslider: passthrough('section'),
  BkForm: formStub,
  BkFormItem: passthrough('label'),
  BkInput: inputStub,
  BkTag: passthrough('span'),
  BkButton: buttonStub,
};

describe('ConfigSetFormSideSlider', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  const mountSlider = async (configSetName?: string) => {
    const wrapper = mount(ConfigSetFormSideSlider, {
      props: { isShow: false, spaceId: 'space-1', configSetName },
      global: { stubs: sliderStubs, directives: { bkloading: () => {} } },
    });
    await wrapper.setProps({ isShow: true });
    await flushPromises();
    return wrapper;
  };

  it('新建配置集提交文件列表', async () => {
    const wrapper = await mountSlider();
    await wrapper.find('[data-testid="configset-name"]').setValue('kingswar-game');
    await wrapper.find('[data-testid="configset-file-name"]').setValue('start.sh');
    await wrapper.find('[data-testid="configset-file-content"]').setValue('echo start');
    expect(wrapper.text()).toContain('{{ configSetFile "kingswar-game/start.sh" }}');
    await wrapper.find('[data-testid="configset-submit"]').trigger('click');
    await flushPromises();
    expect(configSetApi.CreateConfigSet).toHaveBeenCalledWith(
      expect.objectContaining({
        spaceId: 'space-1',
        name: 'kingswar-game',
        files: [{ name: 'start.sh', content: 'echo start', description: undefined }],
      }),
    );
    expect(wrapper.emitted('success')).toBeTruthy();
  });

  it('文件约束不满足时不提交', async () => {
    const wrapper = await mountSlider();
    await wrapper.find('[data-testid="configset-name"]').setValue('game');
    await wrapper.find('[data-testid="configset-file-name"]').setValue('bad/name');
    await wrapper.find('[data-testid="configset-submit"]').trigger('click');
    await flushPromises();
    expect(configSetApi.CreateConfigSet).not.toHaveBeenCalled();
  });

  it('引用查询失败时允许重试', async () => {
    vi.mocked(configSetApi.GetConfigSet).mockResolvedValue({ configSet: { name: 'game' } });
    vi.mocked(configSetApi.ListConfigSetReferences).mockRejectedValueOnce(new Error('network'));
    const wrapper = await mountSlider('game');
    expect(wrapper.text()).toContain('引用信息加载失败');
    expect(wrapper.text()).not.toContain('暂无引用');
    vi.mocked(configSetApi.ListConfigSetReferences).mockResolvedValueOnce({ references: [] });
    await wrapper
      .findAll('button')
      .find(button => button.text() === '重试')!
      .trigger('click');
    await flushPromises();
    expect(wrapper.text()).toContain('暂无引用');
  });

  it('编辑时加载正文与引用方，并以当前版本号为期望版本更新', async () => {
    vi.mocked(configSetApi.GetConfigSet).mockResolvedValue({
      configSet: { name: 'game', latestVersion: 2, files: [{ name: 'start.sh', content: 'echo v2' }] },
    });
    vi.mocked(configSetApi.ListConfigSetReferences).mockResolvedValue({
      references: [
        { environmentName: 'dev', componentId: 'c1', componentName: 'app' },
        { componentId: 'c2', componentName: 'shared' },
      ],
    });
    const wrapper = await mountSlider('game');
    const refs = wrapper.find('[data-testid="configset-references"]');
    expect(wrapper.text()).toContain('引用方（2）');
    expect(refs.findAll('li').map(li => li.text())).toEqual(['dev / app', '公共组件 / shared']);
    // 不展示版本号与正文静态分析信息
    expect(wrapper.text()).not.toMatch(/v2\b/);
    expect(wrapper.text()).not.toContain('正文引用');
    await wrapper.find('[data-testid="configset-file-content"]').setValue('echo v3');
    await wrapper.find('[data-testid="configset-submit"]').trigger('click');
    await flushPromises();
    expect(configSetApi.UpdateConfigSet).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'game',
        expectedVersion: 2,
        files: [expect.objectContaining({ content: 'echo v3' })],
      }),
    );
    expect(Message).toHaveBeenCalledWith(expect.objectContaining({ message: '配置集已保存' }));
  });

  it('支持按分组折叠展示、新建分组、组内新增文件与快捷切换分组', async () => {
    vi.mocked(configSetApi.GetConfigSet).mockResolvedValue({
      configSet: {
        name: 'kingswar-flow',
        latestVersion: 1,
        files: [
          { name: 'bootstrap.sh', content: 'echo boot', group: '生命周期' },
          { name: 'cfg-adjust-time.sh', content: 'echo time', group: '配置脚本' },
          { name: 'tcaplus.env', content: 'ZONE=1' },
        ],
      },
    });
    vi.mocked(configSetApi.ListConfigSetReferences).mockResolvedValue({ references: [] });
    const wrapper = await mountSlider('kingswar-flow');

    const headers = wrapper.findAll('[data-testid="configset-group-header"]');
    expect(headers.map(h => h.text())).toEqual([
      expect.stringContaining('生命周期（1）'),
      expect.stringContaining('配置脚本（1）'),
      expect.stringContaining('未分组（1）'),
    ]);

    // 点击分组头部可折叠/展开
    await headers[0].trigger('click');
    expect(headers[0].text()).toContain('▸');
    await headers[0].trigger('click');
    expect(headers[0].text()).toContain('▾');

    // 新增分组并添加组内文件
    await wrapper.find('[data-testid="configset-add-group"]').trigger('click');
    await wrapper.find('[data-testid="configset-new-group-input"]').setValue('环境配置');
    await wrapper.find('[data-testid="configset-confirm-add-group"]').trigger('click');

    // 切换到未分组的 tcaplus.env 并通过快捷标签归入「环境配置」
    const fileItems = wrapper.findAll('[data-testid="configset-file-item"]');
    await fileItems[2].trigger('click');
    const envChip = wrapper
      .findAll('[data-testid="configset-group-chip"]')
      .find(chip => chip.text() === '环境配置')!;
    await envChip.trigger('click');

    // 在「生命周期」分组下直接点击 + 新增文件
    await wrapper.findAll('[data-testid="configset-group-add-file"]')[0].trigger('click');
    await wrapper.find('[data-testid="configset-file-name"]').setValue('start.sh');
    await wrapper.find('[data-testid="configset-file-content"]').setValue('echo start');

    await wrapper.find('[data-testid="configset-submit"]').trigger('click');
    await flushPromises();
    expect(configSetApi.UpdateConfigSet).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'kingswar-flow',
        expectedVersion: 1,
        files: [
          { name: 'bootstrap.sh', content: 'echo boot', description: undefined, group: '生命周期' },
          { name: 'cfg-adjust-time.sh', content: 'echo time', description: undefined, group: '配置脚本' },
          { name: 'tcaplus.env', content: 'ZONE=1', description: undefined, group: '环境配置' },
          { name: 'start.sh', content: 'echo start', description: undefined, group: '生命周期' },
        ],
      }),
    );
  });
});

describe('useConfigSetFileHints', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });
  it('加载空间配置集文件并生成引用提示', async () => {
    vi.mocked(configSetApi.ListConfigSets).mockResolvedValue({ configSets: [{ name: 'game' }] });
    vi.mocked(configSetApi.GetConfigSet).mockResolvedValue({
      configSet: { name: 'game', files: [{ name: 'start.sh', description: '启动' }] },
    });
    const enabled = ref(false);
    const { configSet, files } = useConfigSetFileHints(ref('space-1'), enabled);
    await flushPromises();
    expect(configSetApi.ListConfigSets).not.toHaveBeenCalled();
    enabled.value = true;
    await flushPromises();
    expect(configSetApi.GetConfigSet).not.toHaveBeenCalled();
    configSet.value = 'game';
    await flushPromises();
    expect(files.value).toEqual([{ name: 'start.sh', description: '启动' }]);
  });
});
