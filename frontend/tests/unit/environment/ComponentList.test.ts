import { flushPromises, mount, shallowMount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import Button from 'bkui-vue/lib/button';
import Dialog from 'bkui-vue/lib/dialog';
import Input from 'bkui-vue/lib/input';
import Radio from 'bkui-vue/lib/radio';
import Tab from 'bkui-vue/lib/tab';
import Tag from 'bkui-vue/lib/tag';
import { Table } from '@blueking/tdesign-ui';
import { defineComponent, reactive } from 'vue';

import ComponentList from '@/views/environment/components/ComponentList.vue';
import EnvironmentDetail from '@/views/environment/EnvironmentDetail.vue';
import LayerFilter from '@/components/common/LayerFilter.vue';
import LayerTag from '@/components/common/LayerTag.vue';
import StatusDot from '@/components/common/StatusDot.vue';
import { loadEnvironmentInstances, loadInstanceTemplates } from '@/services/componentCatalog';
import { GetEnvironment } from '@/api/environmentservice/api';
import { routePaths, ROUTE_NAMES } from '@/router/constants';

import type { ComponentInstance, ComponentTemplate } from '@/api/componentservice/types';
import type { PropType, Slot } from 'vue';

const { push, listInstances, getEnvironment, getSpace } = vi.hoisted(() => ({
  push: vi.fn(),
  listInstances: vi.fn(),
  getEnvironment: vi.fn(),
  getSpace: vi.fn(),
}));
const route = reactive({ name: ROUTE_NAMES.ENV_DETAIL, params: { spaceId: 'space-1', envId: 'env-1', tab: 'components' } });

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));
vi.mock('bkui-vue', () => ({ Message: vi.fn() }));
vi.mock('@/i18n', () => ({ default: { global: { t: (key: string) => key } } }));
vi.mock('vue-router', async importOriginal => ({
  ...(await importOriginal<typeof import('vue-router')>()),
  useRouter: () => ({ push }),
  useRoute: () => route,
}));
vi.mock('@/services/componentCatalog', () => ({ loadEnvironmentInstances: vi.fn(), loadInstanceTemplates: vi.fn() }));
// 现有 TDesign 适配包直接加载 CSS，jsdom 中替换渲染壳，保留真实列表数据与列插槽。
vi.mock('@blueking/tdesign-ui', async () => {
  const { defineComponent, h } = await import('vue');
  return {
  TableColumn: defineComponent({ name: 'TableColumn', props: ['colKey', 'title'] }),
  Table: defineComponent({
    name: 'Table',
    props: {
      data: { type: Array as PropType<ComponentInstance[]>, default: () => [] },
      pagination: Object,
      loading: Boolean,
      tableContentWidth: String,
      size: String,
    },
    emits: ['page-change'],
    setup(props, { slots }) {
      return () => {
        const columns = (slots.default?.() || []).filter(node => node.props?.['col-key'] || node.props?.colKey);
        return h('section', [
          h('table', [
            h('thead', [h('tr', columns.map(column => h('th', column.props?.title)))]),
            h('tbody', props.data.map(row => h('tr', columns.map(column => h('td',
              (column.children as { default?: Slot })?.default?.({ row }),
            ))))),
          ]),
          props.data.length ? null : slots.empty?.(),
        ]);
      };
    },
  }),
  };
});
vi.mock('@/api/componentservice/api', () => ({ ListInstances: listInstances, ExecuteAction: vi.fn() }));
vi.mock('@/api/environmentservice/api', () => ({
  GetEnvironment: getEnvironment, DeleteEnvironment: vi.fn(), RestartEnvironment: vi.fn(),
}));
vi.mock('@/api/spaceservice/api', () => ({ GetSpace: getSpace }));
vi.mock('@/components/dag-editor', () => ({ TopologyViewer: { template: '<div />' } }));
vi.mock('@/components/common/DeployConfirmDialog.vue', () => ({ default: { template: '<div />' } }));
vi.mock('@/components/environment/ExportYamlDialog.vue', () => ({ default: { template: '<div />' } }));
vi.mock('@/views/audit/AuditLog.vue', () => ({ default: { template: '<div />' } }));
vi.mock('@/views/audit/components/TaskStepDialog.vue', () => ({ default: { template: '<div />' } }));
vi.mock('@/views/environment/components/RunScriptDialog.vue', () => ({ default: { template: '<div />' } }));
vi.mock('@/composables/useBreadcrumb', () => ({ setBreadcrumbData: vi.fn(), clearBreadcrumbData: vi.fn() }));

const wrappers: Array<{ unmount: () => void }> = [];
const global = {
  components: {
    BkButton: Button,
    BkDialog: Dialog,
    BkInput: Input,
    BkRadioButton: Radio.Button,
    BkRadioGroup: Radio.Group,
    BkTab: Tab,
    BkTabPanel: Tab.TabPanel,
    BkTag: Tag,
  },
  mocks: { $t: (key: string) => key },
  directives: { 'bk-tooltips': {}, bkloading: {} },
};
const instance = (name: string, extra: Partial<ComponentInstance> = {}): ComponentInstance => ({
  id: name, componentId: name, name, templateId: 'tpl-resource', status: 'running',
  ...extra,
});
const deferred = <T>() => {
  let resolve!: (value: T) => void;
  let reject!: (reason: Error) => void;
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no; });
  return { promise, resolve, reject };
};
const mountList = (active = true) => {
  const wrapper = mount(ComponentList, { props: { active, spaceId: 'space-1', envId: 'env-1' }, global });
  wrappers.push(wrapper);
  return wrapper;
};
const TabStub = defineComponent({
  props: ['active'],
  emits: ['change'],
  template: '<div><slot /></div>',
});
const TabPanelStub = defineComponent({
  props: ['name', 'label', 'renderDirective'],
  template: '<section><slot /></section>',
});
const mountDetail = () => {
  const wrapper = shallowMount(EnvironmentDetail, {
    global: {
      ...global,
      renderStubDefaultSlot: true,
      stubs: { BkTab: TabStub, BkTabPanel: TabPanelStub },
    },
  });
  wrappers.push(wrapper);
  return wrapper;
};

beforeEach(() => {
  vi.useFakeTimers();
  vi.clearAllMocks();
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} });
  route.params = { spaceId: 'space-1', envId: 'env-1', tab: 'components' };
  vi.mocked(loadEnvironmentInstances).mockResolvedValue([]);
  vi.mocked(loadInstanceTemplates).mockResolvedValue(new Map<string, ComponentTemplate>([
    ['tpl-resource', { displayName: 'Namespace', layer: 'resource' }],
    ['tpl-app', { displayName: 'Helm 应用', layer: 'application' }],
    ['tpl-unknown', { displayName: '未声明模板', layer: 'unexpected', category: 'application' }],
  ]));
  listInstances.mockResolvedValue({ instances: [], total: 0 });
  getSpace.mockResolvedValue({ space: { name: '空间' } });
  getEnvironment.mockResolvedValue({ environment: { name: '环境一', status: 'running', statistics: { totalComponents: 0 } } });
});
afterEach(() => {
  wrappers.splice(0).forEach(wrapper => wrapper.unmount());
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('环境详情实例列表', () => {
  it('首次激活只启动一次完整目录请求', async () => {
    const pending = deferred<ComponentInstance[]>();
    vi.mocked(loadEnvironmentInstances).mockReturnValue(pending.promise);
    mountList();
    await flushPromises();
    expect(loadEnvironmentInstances).toHaveBeenCalledTimes(1);
    pending.resolve([]);
    await flushPromises();
  });
  it('使用完整目录并展示五列、模板层级与配置入口', async () => {
    const row = instance('ns-app', { displayName: '应用命名空间' });
    vi.mocked(loadEnvironmentInstances).mockResolvedValue([row]);
    const wrapper = mountList();
    await flushPromises();
    expect(loadEnvironmentInstances).toHaveBeenCalledWith('space-1', 'env-1');
    expect(loadInstanceTemplates).toHaveBeenCalledWith([row]);
    expect(wrapper.findAll('thead th').map(cell => cell.text())).toEqual([
      '名称与模板', '层级', '运行状态', '配置变更', '更新时间', '操作',
    ]);
    expect(wrapper.text()).toContain('Namespace');
    expect(wrapper.findComponent(LayerTag).props('layer')).toBe('resource');
    await wrapper.get('[data-testid="instance-name"]').trigger('click');
    expect(wrapper.emitted('open-config')?.[0]).toEqual([row]);
    expect(wrapper.findComponent(Table).props('tableContentWidth')).toBeUndefined();
    expect(wrapper.findComponent(Table).props('size')).toBe('small');
    expect(wrapper.findAll('input[type="search"]')).toHaveLength(1);
    expect(wrapper.findAll('.bk-input--suffix-icon svg')).toHaveLength(1);
  });

  it('完整筛选后才分页且切换层级、搜索、页大小重置页码', async () => {
    const rows = Array.from({ length: 15 }, (_, index) => instance(`resource-${index}`));
    rows.push(instance('app-web', { templateId: 'tpl-app' }));
    vi.mocked(loadEnvironmentInstances).mockResolvedValue(rows);
    const wrapper = mountList();
    await flushPromises();
    expect(wrapper.findAll('tbody tr')).toHaveLength(10);
    wrapper.findComponent(Table).vm.$emit('page-change', { current: 2, pageSize: 10 });
    await flushPromises();
    expect(wrapper.text()).toContain('app-web');
    wrapper.findComponent(LayerFilter).vm.$emit('update:modelValue', 'application');
    await flushPromises();
    expect(wrapper.findComponent(Table).props('pagination')).toMatchObject({ current: 1, total: 1 });
    expect(wrapper.findAll('tbody tr')).toHaveLength(1);
    wrapper.findComponent(LayerFilter).vm.$emit('update:modelValue', 'all');
    await flushPromises();
    wrapper.findComponent(Table).vm.$emit('page-change', { current: 2, pageSize: 10 });
    await wrapper.get('input[type="search"]').setValue('RESOURCE-14');
    await flushPromises();
    expect(wrapper.findComponent(Table).props('pagination')).toMatchObject({ current: 1, total: 1 });
    expect(wrapper.text()).toContain('resource-14');
    await wrapper.get('input[type="search"]').setValue('');
    wrapper.findComponent(Table).vm.$emit('page-change', { current: 2, pageSize: 20 });
    await flushPromises();
    expect(wrapper.findComponent(Table).props('pagination')).toMatchObject({ current: 1, pageSize: 20 });
    expect(wrapper.findAll('tbody tr')).toHaveLength(16);
  });

  it('缺失和未知层级都待分类，不能按实例或模板类别猜测', async () => {
    vi.mocked(loadEnvironmentInstances).mockResolvedValue([
      instance('missing', { templateId: 'missing', category: 'application' }),
      instance('unknown', { templateId: 'tpl-unknown' }),
    ]);
    const wrapper = mountList();
    await flushPromises();
    expect(wrapper.findAllComponents(LayerTag).map(tag => tag.props('layer'))).toEqual(['unclassified', 'unclassified']);
    wrapper.findComponent(LayerFilter).vm.$emit('update:modelValue', 'unclassified');
    await flushPromises();
    expect(wrapper.findComponent(Table).props('pagination')).toMatchObject({ total: 2 });
  });

  it.each([
    ['add', '新增草稿'], ['config_update', '修改草稿'], ['remove', '删除草稿'], ['', '--'], ['future', '--'],
  ])('运行失败与 %s 配置变更独立展示', async (pendingChangeType, label) => {
    vi.mocked(loadEnvironmentInstances).mockResolvedValue([
      instance('failed-app', { status: 'failed', statusMessage: '容器启动失败', pendingChangeType, hasPendingChanges: true }),
    ]);
    const wrapper = mountList();
    await flushPromises();
    const status = wrapper.findComponent(StatusDot);
    expect(status.props('status')).toBe('failed');
    expect(status.props('message')).toBe('容器启动失败');
    expect(wrapper.get('tbody tr').text()).toContain(label);
    expect(wrapper.text()).not.toContain('待同步');
    expect(wrapper.text()).not.toContain('已回滚');
  });

  it('删除草稿不把实际运行状态改为待删除', async () => {
    vi.mocked(loadEnvironmentInstances).mockResolvedValue([instance('running', { pendingChangeType: 'remove' })]);
    const wrapper = mountList();
    await flushPromises();
    expect(wrapper.findComponent(StatusDot).props('status')).toBe('running');
    expect(wrapper.text()).toContain('删除草稿');
  });

  it('失败只凭有效 metadata.taskId 跳既有任务详情', async () => {
    vi.mocked(loadEnvironmentInstances).mockResolvedValue([
      instance('linked', { status: 'failed', metadata: { taskId: 'task-123' } }),
      instance('unlinked', { status: 'failed', metadata: { latestTaskId: 'task-latest' } }),
      instance('invalid', { status: 'failed', metadata: { taskId: { id: 'task-object' } } }),
      instance('blank', { status: 'failed', metadata: { taskId: ' undefined ' } }),
      instance('healthy', { status: 'running', metadata: { taskId: 'task-old' } }),
    ]);
    const wrapper = mountList();
    await flushPromises();
    expect(wrapper.findAll('[data-testid="failed-task-link"]')).toHaveLength(1);
    await wrapper.get('[data-testid="failed-task-link"]').trigger('click');
    expect(push).toHaveBeenCalledWith(routePaths.taskDetail('space-1', 'env-1', 'task-123'));
  });

  it('区分加载、空环境、层级空和搜索空且筛选不显示数量', async () => {
    const pending = deferred<ComponentInstance[]>();
    vi.mocked(loadEnvironmentInstances).mockReturnValue(pending.promise);
    const wrapper = mountList();
    await flushPromises();
    expect(wrapper.text()).toContain('加载中');
    expect(wrapper.text()).not.toContain('环境暂无实例');
    pending.resolve([]);
    await flushPromises();
    expect(wrapper.text()).toContain('环境暂无实例');
    vi.mocked(loadEnvironmentInstances).mockResolvedValue([instance('namespace')]);
    await wrapper.vm.fetchComponents();
    wrapper.findComponent(LayerFilter).vm.$emit('update:modelValue', 'application');
    await flushPromises();
    expect(wrapper.text()).toContain('该层暂无实例');
    await wrapper.get('input[type="search"]').setValue('absent');
    await flushPromises();
    expect(wrapper.text()).toContain('无搜索结果');
    expect(wrapper.findComponent(LayerFilter).text()).not.toMatch(/\d/);
  });

  it('加载失败清空数据并能重试，包括静默轮询失败', async () => {
    vi.mocked(loadEnvironmentInstances).mockResolvedValue([instance('old-row')]);
    const wrapper = mountList();
    await flushPromises();
    vi.mocked(loadEnvironmentInstances).mockRejectedValue(new Error('目录数据不完整，请重试'));
    await wrapper.vm.fetchComponents({ silent: true });
    await flushPromises();
    expect(wrapper.text()).not.toContain('old-row');
    expect(wrapper.text()).toContain('目录数据不完整，请重试');
    vi.mocked(loadEnvironmentInstances).mockResolvedValue([instance('new-row')]);
    await wrapper.get('[data-testid="retry-components"]').trigger('click');
    await flushPromises();
    expect(wrapper.text()).toContain('new-row');
    expect(wrapper.find('[data-testid="retry-components"]').exists()).toBe(false);
  });

  it('Hook 失败汇总完整列表，激活才轮询', async () => {
    const rows = Array.from({ length: 11 }, (_, i) => instance(`row-${i}`));
    rows.push(instance('hook-failed', { status: 'deleted_with_hook_failure' }));
    vi.mocked(loadEnvironmentInstances).mockResolvedValue(rows);
    const wrapper = mountList(false);
    await flushPromises();
    expect(loadEnvironmentInstances).not.toHaveBeenCalled();
    await wrapper.setProps({ active: true });
    await flushPromises();
    expect(wrapper.emitted('hook-failed-change')?.at(-1)).toEqual([true]);
    const count = vi.mocked(loadEnvironmentInstances).mock.calls.length;
    await vi.advanceTimersByTimeAsync(5000);
    expect(loadEnvironmentInstances).toHaveBeenCalledTimes(count + 1);
    await wrapper.setProps({ active: false });
    await vi.advanceTimersByTimeAsync(10000);
    expect(loadEnvironmentInstances).toHaveBeenCalledTimes(count + 1);
  });

  it('上下文切换立即清空，旧模板请求不能覆盖新环境', async () => {
    const oldTemplates = deferred<Map<string, ComponentTemplate>>();
    vi.mocked(loadEnvironmentInstances).mockResolvedValueOnce([instance('old-env')]).mockResolvedValue([instance('new-env')]);
    vi.mocked(loadInstanceTemplates).mockReturnValueOnce(oldTemplates.promise).mockResolvedValue(new Map());
    const wrapper = mountList();
    await flushPromises();
    await wrapper.setProps({ envId: 'env-2' });
    await flushPromises();
    expect(loadEnvironmentInstances).toHaveBeenLastCalledWith('space-1', 'env-2');
    expect(wrapper.text()).toContain('new-env');
    oldTemplates.resolve(new Map());
    await flushPromises();
    expect(wrapper.text()).not.toContain('old-env');
    expect(wrapper.text()).toContain('new-env');
  });

  it('同环境新刷新优先，旧失败不覆盖新成功', async () => {
    const old = deferred<ComponentInstance[]>();
    vi.mocked(loadEnvironmentInstances).mockReturnValueOnce(old.promise).mockResolvedValue([instance('fresh')]);
    const wrapper = mountList();
    await flushPromises();
    await wrapper.vm.fetchComponents();
    old.reject(new Error('过时错误'));
    await flushPromises();
    expect(wrapper.text()).toContain('fresh');
    expect(wrapper.text()).not.toContain('过时错误');
  });
});

describe('环境详情页头和加载', () => {
  it.each([
    ['deploying', true], ['stopping', true], ['archived', true], ['running', false], ['unknown', false],
  ] as const)('状态 %s 下编排按钮禁用值和跳转一致', async (status, disabled) => {
    getEnvironment.mockResolvedValue({ environment: { name: '环境一', status } });
    const wrapper = mountDetail();
    await flushPromises();
    const button = wrapper.getComponent('[data-testid="env-edit-entry"]');
    expect(button.props('disabled')).toBe(disabled);
    button.vm.$emit('click');
    if (disabled) expect(push).not.toHaveBeenCalled();
    else expect(push).toHaveBeenCalledWith(routePaths.envEdit('space-1', 'env-1'));
  });

  it('移除健康评分并保留四 Tab、发布环境及已有入口', async () => {
    const wrapper = mountDetail();
    await flushPromises();
    expect(wrapper.text()).not.toContain('健康评分');
    expect(wrapper.text()).toContain('发布环境');
    expect(wrapper.findAllComponents(TabPanelStub).map(tab => ({ name: tab.props('name'), label: tab.props('label') }))).toEqual([
      { name: 'components', label: '组件列表' },
      { name: 'topology', label: '拓扑' },
      { name: 'logs', label: '审计日志' },
      { name: 'settings', label: '环境设置' },
    ]);
    expect(wrapper.findComponent(TabStub).props('active')).toBe('components');
    wrapper.findComponent(TabStub).vm.$emit('change', 'topology');
    expect(push).toHaveBeenCalledWith(routePaths.envDetail('space-1', 'env-1', 'topology'));
  });

  it('环境请求失败清空旧环境并提供重试', async () => {
    const wrapper = mountDetail();
    await flushPromises();
    expect(wrapper.text()).toContain('环境一');
    getEnvironment.mockRejectedValue(new Error('读取失败'));
    route.params.envId = 'env-2';
    await flushPromises();
    expect(wrapper.text()).not.toContain('环境一');
    expect(wrapper.text()).toContain('读取失败');
    getEnvironment.mockResolvedValue({ environment: { name: '环境二', status: 'running' } });
    wrapper.getComponent('[data-testid="retry-environment"]').vm.$emit('click');
    await flushPromises();
    expect(wrapper.text()).toContain('环境二');
  });

  it('旧环境晚返回不能覆盖当前路由', async () => {
    const old = deferred<Awaited<ReturnType<typeof GetEnvironment>>>();
    getEnvironment.mockReturnValueOnce(old.promise);
    const wrapper = mountDetail();
    await flushPromises();
    getEnvironment.mockResolvedValue({ environment: { name: '新环境', status: 'running' } });
    route.params.envId = 'env-2';
    await flushPromises();
    old.resolve({ environment: { name: '旧环境' } });
    await flushPromises();
    expect(wrapper.text()).toContain('新环境');
    expect(wrapper.text()).not.toContain('旧环境');
  });
});
