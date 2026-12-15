import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { reactive } from 'vue';

import { controlStubs, deferred, environment, TableStub } from './environmentList.helpers';
import { ListInstances } from '@/api/componentservice/api';
import { DeleteEnvironment, ListEnvironments } from '@/api/environmentservice/api';
import { GetSpace, ListSpaces } from '@/api/spaceservice/api';
import { loadEnvironmentInstances } from '@/services/componentCatalog';
import SpaceDetail from '@/views/space/SpaceDetail.vue';
import EnvironmentListTab from '@/views/space/components/EnvironmentListTab.vue';

import type { ComponentInstance } from '@/api/componentservice/types';
import type { Environment } from '@/api/environmentservice/types';

const routing = vi.hoisted(() => ({ push: vi.fn(), route: { params: { spaceId: 'space-1', tab: 'envs' }, name: 'SpaceDetail' } }));
const deployMounts = vi.hoisted(() => ({
  records: [] as Array<{ spaceId: string; environmentId: string; initial: boolean; changes: boolean[] }>,
  onMounted: undefined as undefined | (() => void),
}));
vi.mock('vue-router', async importOriginal => ({
  ...await importOriginal<typeof import('vue-router')>(),
  useRouter: () => ({ push: routing.push }),
  useRoute: () => routing.route,
}));
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));
vi.mock('@/i18n', () => ({ default: { global: { t: (key: string) => key } } }));
vi.mock('bkui-vue', () => ({ Message: vi.fn() }));
vi.mock('@blueking/tdesign-ui', async () => ({ Table: (await import('./environmentList.helpers')).TableStub, TableColumn: { template: '<div />' } }));
vi.mock('@/api/environmentservice/api', () => ({ ListEnvironments: vi.fn(), DeleteEnvironment: vi.fn() }));
vi.mock('@/api/componentservice/api', () => ({ ListInstances: vi.fn() }));
vi.mock('@/api/spaceservice/api', () => ({ GetSpace: vi.fn(), ListSpaces: vi.fn(), EnableSpace: vi.fn() }));
vi.mock('@/services/componentCatalog', () => ({ loadEnvironmentInstances: vi.fn() }));
vi.mock('@/utils/time', () => ({ formatTime: (date: Date) => date?.toISOString() || '--' }));
vi.mock('@/components/common/DeployConfirmDialog.vue', async () => {
  const { onMounted, watch } = await import('vue');
  return { default: {
    name: 'DeployConfirmDialog',
    props: ['modelValue', 'spaceId', 'environmentId'],
    emits: ['success', 'error'],
    setup(props) {
      const record = { spaceId: props.spaceId, environmentId: props.environmentId, initial: props.modelValue, changes: [] as boolean[] };
      deployMounts.records.push(record);
      // 模拟公共 Dialog 非 immediate 的监听，记录父组件实际传入的打开时序。
      watch(() => props.modelValue, value => record.changes.push(value));
      onMounted(() => deployMounts.onMounted?.());
    },
    template: '<div />',
  } };
});
vi.mock('@/views/space/components/DeleteSpaceDialog.vue', () => ({ default: { template: '<div />' } }));
vi.mock('@/views/space/components/DisableSpaceDialog.vue', () => ({ default: { template: '<div />' } }));
vi.mock('@/views/space/components/MemberManagementTab.vue', () => ({ default: { template: '<div />' } }));
vi.mock('@/views/space/components/SpaceSettingsTab.vue', () => ({ default: { template: '<div />' } }));
vi.mock('@/views/space/components/CredentialManagementTab.vue', () => ({ default: { template: '<div />' } }));
vi.mock('@/views/space/components/ConfigSetManagementTab.vue', () => ({ default: { template: '<div />' } }));
vi.mock('@/views/space/components/TemplateManagementTab.vue', () => ({
  default: { name: 'TemplateManagementTab', props: ['spaceId'], template: '<div />' },
}));
vi.mock('@/views/space/components/CreateEnvironmentFromTemplateSideSlider.vue', () => ({
  default: { name: 'CreateEnvironmentFromTemplateSideSlider', props: ['isShow', 'spaceId'], template: '<div />' },
}));
vi.mock('@/views/space/components/SaveEnvironmentTemplateSideSlider.vue', () => ({
  default: { name: 'SaveEnvironmentTemplateSideSlider', props: ['isShow', 'spaceId', 'environmentId'], template: '<div />' },
}));

const wrappers: ReturnType<typeof mount>[] = [];
const mountTab = (active = false) => {
  const wrapper = mount(EnvironmentListTab, {
    props: { spaceId: 'space-1', active },
    global: {
      directives: { 'bk-tooltips': (el, { value }) => { el.title = value.content; } },
      stubs: { ...controlStubs, RouterLink: RouterLinkStub, StatusDot: { props: ['status'], template: '<span>{{ status }}</span>' } },
    },
  });
  wrappers.push(wrapper);
  return wrapper;
};
const mountDetail = () => {
  const wrapper = mount(SpaceDetail, {
    global: {
      directives: { bkloading: () => {} },
      stubs: {
        ...controlStubs,
        EnvironmentListTab: true,
        SpaceComponentListTab: { name: 'SpaceComponentListTab', props: ['active', 'spaceId'], template: '<div />' },
        ConfigSetManagementTab: { name: 'ConfigSetManagementTab', props: ['active', 'spaceId'], template: '<div />' },
        BkTab: { template: '<div><slot /></div>' },
        BkTabPanel: { name: 'BkTabPanelStub', props: ['name', 'label', 'renderDirective'], template: '<div><slot /></div>' },
      },
    },
  });
  wrappers.push(wrapper);
  return wrapper;
};
const button = (wrapper: ReturnType<typeof mount>, label: string) => wrapper.findAll('button').find(item => item.text() === label)!;
const instances = (count: number) => Array.from({ length: count }, (_, i) => ({ componentId: `instance-${i}` }) as ComponentInstance);

beforeEach(() => {
  vi.resetAllMocks();
  deployMounts.records.length = 0;
  deployMounts.onMounted = undefined;
  routing.route = reactive({ params: { spaceId: 'space-1', tab: 'envs' }, name: 'SpaceDetail' });
  vi.mocked(ListEnvironments).mockResolvedValue({ environments: [environment()], total: 1 });
  vi.mocked(ListInstances).mockResolvedValue({ instances: [], total: 0 });
  vi.mocked(loadEnvironmentInstances).mockResolvedValue(instances(7));
  vi.mocked(GetSpace).mockResolvedValue({ space: { spaceId: 'space-1', displayName: '业务中台', labels: { type: 'team' }, status: 'active', statistics: { environmentCount: 3, componentCount: 15, memberCount: 8 } } });
  vi.mocked(ListSpaces).mockResolvedValue({ spaces: [] });
});
afterEach(() => {
  wrappers.splice(0).forEach(wrapper => wrapper.unmount());
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('环境列表精简交付', () => {
  it('从工具栏打开模板创建，从行操作传入保存模板的来源环境', async () => {
    const wrapper = mountTab();
    await flushPromises();
    await button(wrapper, '从模板创建').trigger('click');
    expect(wrapper.findComponent({ name: 'CreateEnvironmentFromTemplateSideSlider' }).props()).toEqual({
      isShow: true,
      spaceId: 'space-1',
    });
    const saveButtons = wrapper.findAll('button').filter(item => item.text() === '保存为模板');
    expect(saveButtons).toHaveLength(1);
    await saveButtons[0].trigger('click');
    expect(wrapper.findComponent({ name: 'SaveEnvironmentTemplateSideSlider' }).props()).toEqual({
      isShow: true,
      spaceId: 'space-1',
      environmentId: 'env-1',
    });
  });

  it('只展示六列与创建时间，不展示健康评分或更新时间', async () => {
    const wrapper = mountTab();
    await flushPromises();
    expect(wrapper.findAll('th').map(item => item.text())).toEqual(['环境名称', '状态', '实例总数', '创建者', '创建时间', '操作']);
    expect(wrapper.text()).toContain('2026-11-01T08:00:00.000Z');
    expect(wrapper.text()).not.toContain('2026-11-05T08:00:00.000Z');
  });

  it('通过共用完整分页目录统计所有实例，并禁止删除非空环境', async () => {
    const wrapper = mountTab();
    await flushPromises();
    expect(loadEnvironmentInstances).toHaveBeenCalledWith('space-1', 'env-1');
    expect(wrapper.get('[data-column="instanceCount"]').text()).toBe('7');
    expect(button(wrapper, '删除').attributes('disabled')).toBeDefined();
  });

  it.each(['pending', 'failed'])('计数 %s 时显示 -- 并禁删除', async state => {
    const request = deferred<ComponentInstance[]>();
    vi.mocked(loadEnvironmentInstances).mockReturnValue(request.promise);
    const wrapper = mountTab();
    await flushPromises();
    if (state === 'failed') {
      request.reject(new Error('计数失败'));
      await flushPromises();
    }
    expect(wrapper.get('[data-column="instanceCount"]').text()).toBe('--');
    expect(button(wrapper, '删除').attributes('disabled')).toBeDefined();
  });

  it('已确认零实例时保留名称确认删除和通知', async () => {
    vi.mocked(loadEnvironmentInstances).mockResolvedValue([]);
    vi.mocked(DeleteEnvironment).mockResolvedValue({});
    const wrapper = mountTab();
    await flushPromises();
    expect(wrapper.get('[data-column="instanceCount"]').text()).toBe('0');
    await button(wrapper, '删除').trigger('click');
    expect(button(wrapper, '确认删除').attributes('disabled')).toBeDefined();
    await wrapper.findAll('input')[1].setValue('env-1');
    await button(wrapper, '确认删除').trigger('click');
    await flushPromises();
    expect(DeleteEnvironment).toHaveBeenCalledWith({ spaceId: 'space-1', environmentId: 'env-1' });
    expect(wrapper.emitted('deleted')).toHaveLength(1);
  });

  it('名称和进入都打开默认环境详情且不附加层级查询，同时提供编排入口', async () => {
    const wrapper = mountTab();
    await flushPromises();
    const links = wrapper.findAllComponents(RouterLinkStub);
    expect(links.map(link => link.text())).toEqual(['环境 env-1', '进入', '编排']);
    expect(links.map(link => link.props('to'))).toEqual([
      '/spaces/space-1/envs/env-1',
      '/spaces/space-1/envs/env-1',
      { name: 'EnvironmentEdit', params: { spaceId: 'space-1', envId: 'env-1' } },
    ]);
  });

  it.each([
    ['deploying', '环境正在发布，请稍后编排'],
    ['stopping', '环境正在停止，请稍后编排'],
    ['archived', '环境已归档，无法编排'],
  ])('%s 状态的编排入口保留禁用文案且不能跳转', async (status, reason) => {
    vi.mocked(ListEnvironments).mockResolvedValue({ environments: [environment('env-1', status)], total: 1 });
    const wrapper = mountTab();
    await flushPromises();
    expect(wrapper.findAllComponents(RouterLinkStub).some(link => link.text() === '编排')).toBe(false);
    expect(wrapper.get(`[title="${reason}"]`).text()).toBe('编排');
  });

  it('提供编排入口，保留发布成功失败事件', async () => {
    const wrapper = mountTab();
    await flushPromises();
    expect(wrapper.findAllComponents(RouterLinkStub).some(link => link.text() === '编排')).toBe(true);
    await button(wrapper, '发布').trigger('click');
    const dialog = wrapper.findComponent({ name: 'DeployConfirmDialog' });
    expect(dialog.props('modelValue')).toBe(true);
    dialog.vm.$emit('success');
    dialog.vm.$emit('error', { failureReason: '发布失败' });
    expect(wrapper.emitted('deploy-success')?.[0]).toEqual([environment()]);
    expect(wrapper.emitted('deploy-error')?.[0]).toEqual([{ env: environment(), failureReason: '发布失败' }]);
  });

  it('首次发布先以关闭状态挂载，再打开触发变更列表监听', async () => {
    const wrapper = mountTab();
    await flushPromises();
    await button(wrapper, '发布').trigger('click');
    await flushPromises();
    expect(deployMounts.records).toEqual([
      { spaceId: 'space-1', environmentId: 'env-1', initial: false, changes: [true] },
    ]);
    expect(wrapper.findComponent({ name: 'DeployConfirmDialog' }).props('modelValue')).toBe(true);
  });

  it('挂载等待期间切换空间，不打开旧发布；新空间仍从关闭状态打开', async () => {
    const wrapper = mountTab();
    await flushPromises();
    deployMounts.onMounted = () => {
      deployMounts.onMounted = undefined;
      void wrapper.setProps({ spaceId: 'space-b' });
    };
    await button(wrapper, '发布').trigger('click');
    await flushPromises();
    expect(wrapper.findComponent({ name: 'DeployConfirmDialog' }).exists()).toBe(false);
    expect(deployMounts.records).toEqual([
      { spaceId: 'space-1', environmentId: 'env-1', initial: false, changes: [] },
    ]);

    await button(wrapper, '发布').trigger('click');
    await flushPromises();
    expect(deployMounts.records[1]).toEqual(
      { spaceId: 'space-b', environmentId: 'env-1', initial: false, changes: [true] },
    );
  });

  it.each(['success', 'error'] as const)('切换空间并打开新发布后，捕获的旧 %s 回调不能冒充新环境', async outcome => {
    const wrapper = mountTab();
    await flushPromises();
    await button(wrapper, '发布').trigger('click');
    const oldDialog = wrapper.findComponent({ name: 'DeployConfirmDialog' });
    // 保存父组件实际绑定的回调，模拟已发出请求在弹窗更换后的迟到结果。
    const oldCallback = oldDialog.vm.$.vnode.props![outcome === 'success' ? 'onSuccess' : 'onError'];

    const nextEnv = environment('env-b');
    vi.mocked(ListEnvironments).mockResolvedValue({ environments: [nextEnv], total: 1 });
    await wrapper.setProps({ spaceId: 'space-b' });
    await flushPromises();
    await button(wrapper, '发布').trigger('click');
    const currentDialog = wrapper.findComponent({ name: 'DeployConfirmDialog' });
    expect(currentDialog.props('modelValue')).toBe(true);

    oldCallback({ failureReason: '旧空间发布失败' });
    expect(wrapper.emitted('deploy-success')).toBeUndefined();
    expect(wrapper.emitted('deploy-error')).toBeUndefined();

    currentDialog.vm.$emit('success');
    currentDialog.vm.$emit('error', { failureReason: '当前发布失败' });
    expect(wrapper.emitted('deploy-success')).toEqual([[nextEnv]]);
    expect(wrapper.emitted('deploy-error')).toEqual([[{ env: nextEnv, failureReason: '当前发布失败' }]]);
  });

  it('发布弹窗按空间与环境隔离实例，同名环境跨空间也不复用', async () => {
    const wrapper = mountTab();
    await flushPromises();
    await button(wrapper, '发布').trigger('click');
    const firstDialog = wrapper.findComponent({ name: 'DeployConfirmDialog' });
    const firstKey = firstDialog.vm.$.vnode.key;
    expect(firstKey).not.toBeNull();

    await wrapper.setProps({ spaceId: 'space-b' });
    await flushPromises();
    await button(wrapper, '发布').trigger('click');
    const nextDialog = wrapper.findComponent({ name: 'DeployConfirmDialog' });
    expect(nextDialog.vm.$.vnode.key).not.toBe(firstKey);
    expect(nextDialog.vm === firstDialog.vm).toBe(false);

    vi.mocked(ListEnvironments).mockResolvedValue({ environments: [environment('env-b')], total: 1 });
    wrapper.findComponent(TableStub).vm.$emit('page-change', { current: 1, pageSize: 10 });
    await flushPromises();
    await button(wrapper, '发布').trigger('click');
    const anotherDialog = wrapper.findComponent({ name: 'DeployConfirmDialog' });
    expect(anotherDialog.vm.$.vnode.key).not.toBe(nextDialog.vm.$.vnode.key);
    expect(anotherDialog.vm === nextDialog.vm).toBe(false);
  });

  it('发布中的环境仍禁用发布删除', async () => {
    vi.mocked(ListEnvironments).mockResolvedValue({ environments: [environment('env-1', 'deploying')], total: 1 });
    vi.mocked(loadEnvironmentInstances).mockResolvedValue([]);
    const wrapper = mountTab();
    await flushPromises();
    for (const label of ['发布', '删除']) expect(button(wrapper, label).attributes('disabled')).toBeDefined();
  });

  it('列表失败清除上次成功数据，显示重试并恢复', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {});
    const wrapper = mountTab();
    await flushPromises();
    vi.mocked(ListEnvironments).mockRejectedValueOnce(new Error('网络失败'));
    wrapper.findComponent(TableStub).vm.$emit('page-change', { current: 2, pageSize: 10 });
    await flushPromises();
    expect(wrapper.text()).toContain('加载失败，请重试');
    expect(wrapper.findAll('[data-env]')).toHaveLength(0);
    expect(wrapper.text()).not.toContain('暂无环境');
    await button(wrapper, '重试').trigger('click');
    await flushPromises();
    expect(wrapper.get('[data-env="env-1"]').exists()).toBe(true);
    expect(wrapper.text()).not.toContain('加载失败，请重试');
  });

  it('空环境支持创建，搜索或状态无结果支持清空筛选', async () => {
    vi.mocked(ListEnvironments).mockResolvedValue({ environments: [], total: 0 });
    const wrapper = mountTab();
    await flushPromises();
    expect(wrapper.text()).toContain('暂无环境');
    await button(wrapper, '创建环境').trigger('click');
    expect(wrapper.emitted('create')).toHaveLength(1);
    await wrapper.get('select').setValue('running');
    await flushPromises();
    expect(wrapper.text()).toContain('没有符合条件的环境');
    expect(wrapper.text()).not.toContain('暂无环境');
    await button(wrapper, '清空筛选').trigger('click');
    await flushPromises();
    expect(wrapper.text()).toContain('暂无环境');
    expect(wrapper.get('select').element.value).toBe('all');
  });

  it('保留分页与搜索防抖，搜索重置第一页', async () => {
    vi.useFakeTimers();
    const wrapper = mountTab();
    await flushPromises();
    wrapper.findComponent(TableStub).vm.$emit('page-change', { current: 3, pageSize: 10 });
    await flushPromises();
    expect(ListEnvironments).toHaveBeenLastCalledWith(expect.objectContaining({ page: 3 }));
    await wrapper.get('input').setValue('prod');
    await vi.advanceTimersByTimeAsync(300);
    await flushPromises();
    expect(ListEnvironments).toHaveBeenLastCalledWith(expect.objectContaining({ keyword: 'prod', page: 1 }));
    await wrapper.get('select').setValue('stopped');
    await flushPromises();
    expect(ListEnvironments).toHaveBeenLastCalledWith(expect.objectContaining({ status: 'stopped', page: 1 }));
  });

  it('空间切换后旧列表响应不得覆盖新空间', async () => {
    const old = deferred<{ environments: Environment[]; total: number }>();
    vi.mocked(ListEnvironments).mockReturnValueOnce(old.promise).mockResolvedValue({ environments: [environment('env-new')], total: 1 });
    const wrapper = mountTab();
    await wrapper.setProps({ spaceId: 'space-new' });
    await flushPromises();
    old.resolve({ environments: [environment('env-old')], total: 1 });
    await flushPromises();
    expect(wrapper.text()).toContain('env-new');
    expect(wrapper.text()).not.toContain('env-old');
    expect(loadEnvironmentInstances).not.toHaveBeenCalledWith('space-1', 'env-old');
  });

  it('空间切换后旧计数不得覆盖同名环境新计数', async () => {
    const old = deferred<ComponentInstance[]>();
    vi.mocked(loadEnvironmentInstances).mockReturnValueOnce(old.promise).mockResolvedValue(instances(3));
    const wrapper = mountTab();
    await flushPromises();
    await wrapper.setProps({ spaceId: 'space-new' });
    await flushPromises();
    old.resolve(instances(9));
    await flushPromises();
    expect(wrapper.get('[data-column="instanceCount"]').text()).toBe('3');
  });

  it('同空间筛选的新响应优先于旧响应', async () => {
    const old = deferred<{ environments: Environment[]; total: number }>();
    vi.mocked(ListEnvironments).mockReturnValueOnce(old.promise).mockResolvedValue({ environments: [environment('filtered')], total: 1 });
    const wrapper = mountTab();
    await wrapper.get('select').setValue('running');
    await flushPromises();
    old.resolve({ environments: [environment('old')], total: 1 });
    await flushPromises();
    expect(wrapper.text()).toContain('filtered');
    expect(wrapper.find('[data-env="old"]').exists()).toBe(false);
  });

  it('只在激活页轮询，退出后停止轮询', async () => {
    vi.useFakeTimers();
    const wrapper = mountTab(true);
    await flushPromises();
    const initial = vi.mocked(ListEnvironments).mock.calls.length;
    await vi.advanceTimersByTimeAsync(5000);
    await flushPromises();
    expect(vi.mocked(ListEnvironments).mock.calls.length).toBe(initial + 1);
    await wrapper.setProps({ active: false });
    await vi.advanceTimersByTimeAsync(10000);
    expect(vi.mocked(ListEnvironments).mock.calls.length).toBe(initial + 1);
  });

  it('激活页初始化只请求一次列表', async () => {
    mountTab(true);
    await flushPromises();
    expect(ListEnvironments).toHaveBeenCalledTimes(1);
  });

  it('弹窗打开后刷新为发布中，不能提交删除', async () => {
    vi.mocked(loadEnvironmentInstances).mockResolvedValue([]);
    const wrapper = mountTab();
    await flushPromises();
    await button(wrapper, '删除').trigger('click');
    await wrapper.findAll('input')[1].setValue('env-1');
    vi.mocked(ListEnvironments).mockResolvedValue({ environments: [environment('env-1', 'deploying')], total: 1 });
    wrapper.findComponent(TableStub).vm.$emit('page-change', { current: 1, pageSize: 10 });
    await flushPromises();
    expect(button(wrapper, '确认删除').attributes('disabled')).toBeDefined();
    await button(wrapper, '确认删除').trigger('click');
    expect(DeleteEnvironment).not.toHaveBeenCalled();
  });

  it('删除响应返回前切换空间，不发出旧空间删除通知', async () => {
    const deletion = deferred<Awaited<ReturnType<typeof DeleteEnvironment>>>();
    vi.mocked(DeleteEnvironment).mockReturnValue(deletion.promise);
    vi.mocked(loadEnvironmentInstances).mockResolvedValue([]);
    const wrapper = mountTab();
    await flushPromises();
    await button(wrapper, '删除').trigger('click');
    await wrapper.findAll('input')[1].setValue('env-1');
    await button(wrapper, '确认删除').trigger('click');
    await wrapper.setProps({ spaceId: 'space-new' });
    await flushPromises();
    deletion.resolve({});
    await flushPromises();
    expect(wrapper.emitted('deleted')).toBeUndefined();
  });

  it('仅搜索无结果时可以立即清空关键词', async () => {
    vi.useFakeTimers();
    vi.mocked(ListEnvironments).mockResolvedValue({ environments: [], total: 0 });
    const wrapper = mountTab();
    await flushPromises();
    await wrapper.get('input').setValue('missing');
    await vi.advanceTimersByTimeAsync(300);
    await flushPromises();
    await button(wrapper, '清空筛选').trigger('click');
    await flushPromises();
    expect(ListEnvironments).toHaveBeenLastCalledWith(expect.objectContaining({ keyword: undefined, page: 1 }));
  });

  it('旧空间请求失败不会清除新空间列表', async () => {
    const old = deferred<Awaited<ReturnType<typeof ListEnvironments>>>();
    vi.mocked(ListEnvironments).mockReturnValueOnce(old.promise);
    const wrapper = mountTab();
    await wrapper.setProps({ spaceId: 'space-new' });
    await flushPromises();
    old.reject(new Error('旧空间网络失败'));
    await flushPromises();
    expect(wrapper.get('[data-env="env-1"]').exists()).toBe(true);
    expect(wrapper.text()).not.toContain('加载失败，请重试');
  });
});

describe('空间概览', () => {
  it('展示接口三项真实统计并移除固定健康分数', async () => {
    const wrapper = mountDetail();
    await flushPromises();
    expect(wrapper.findAll('strong').map(item => item.text())).toEqual(['3', '15', '8']);
    expect(wrapper.text()).not.toContain('健康评分');
  });

  it('保留真实零值，缺失的统计显示 --', async () => {
    vi.mocked(GetSpace).mockResolvedValue({ space: { spaceId: 'space-1', statistics: { environmentCount: 0 } } });
    const wrapper = mountDetail();
    await flushPromises();
    expect(wrapper.findAll('strong').map(item => item.text())).toEqual(['0', '--', '--']);
  });

  it('共享组件支持路由直达', async () => {
    routing.route.params.tab = 'components';
    const wrapper = mountDetail();
    await flushPromises();
    expect(wrapper.get('h1').text()).toBe('共享组件');
    const tab = wrapper.findComponent({ name: 'SpaceComponentListTab' });
    expect(tab.props()).toMatchObject({ active: true, spaceId: 'space-1' });
  });

  it('配置集页签支持路由直达', async () => {
    routing.route.params.tab = 'configSets';
    const wrapper = mountDetail();
    await flushPromises();
    const tab = wrapper.findComponent({ name: 'ConfigSetManagementTab' });
    expect(tab.props()).toMatchObject({ active: true, spaceId: 'space-1' });
  });

  it('环境模板管理支持路由直达并传入当前空间', async () => {
    routing.route.params.tab = 'templates';
    const wrapper = mountDetail();
    await flushPromises();
    expect(wrapper.findComponent({ name: 'TemplateManagementTab' }).props('spaceId')).toBe('space-1');
  });

  it('成员管理路由展示成员页面', async () => {
    routing.route.params.tab = 'members';
    const wrapper = mountDetail();
    await flushPromises();
    expect(wrapper.get('h1').text()).toBe('成员管理');
    expect(wrapper.findComponent({ name: 'EnvironmentListTab' }).exists()).toBe(false);
  });

  it('切换空间后旧概览不能回写', async () => {
    const old = deferred<Awaited<ReturnType<typeof GetSpace>>>();
    vi.mocked(GetSpace).mockReturnValueOnce(old.promise).mockResolvedValue({ space: { spaceId: 'space-new', displayName: '新空间', statistics: { memberCount: 17 } } });
    const wrapper = mountDetail();
    routing.route.params.spaceId = 'space-new';
    await flushPromises();
    old.resolve({ space: { spaceId: 'space-1', displayName: '旧空间', statistics: { memberCount: 2 } } });
    await flushPromises();
    expect(wrapper.findAll('strong').map(item => item.text())).toEqual(['--', '--', '17']);
  });
});
