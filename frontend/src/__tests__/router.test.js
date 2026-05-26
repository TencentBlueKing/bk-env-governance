import { describe, it, expect, vi, beforeEach } from 'vitest';
import { createRouter, createWebHistory } from 'vue-router';

// Re-define routes without lazy imports to avoid issues in test env
const routes = [
  { path: '/', redirect: '/spaces' },
  // MainLayout wrapper (simplified for test)
  {
    path: '/',
    component: { template: '<router-view />' },
    children: [
      {
        path: 'spaces',
        name: 'SpaceList',
        component: { template: '<div />' },
        meta: { title: '我的空间', navId: 'spaces' },
      },
      {
        path: 'spaces/:spaceId',
        name: 'SpaceDetail',
        component: { template: '<div />' },
        meta: { title: '空间详情', navId: 'spaces' },
      },
      {
        path: 'spaces/:spaceId/members',
        name: 'MemberManagement',
        component: { template: '<div />' },
        meta: { title: '成员管理', navId: 'spaces' },
      },
      {
        path: 'spaces/:spaceId/settings',
        name: 'SpaceSettings',
        component: { template: '<div />' },
        meta: { title: '空间设置', navId: 'spaces' },
      },
      {
        path: 'spaces/:spaceId/envs/create',
        name: 'EnvironmentCreate',
        component: { template: '<div />' },
        meta: { title: '创建环境', navId: 'spaces' },
      },
      {
        path: 'spaces/:spaceId/envs/:envId',
        redirect: to => `/spaces/${to.params.spaceId}/envs/${to.params.envId}/components`,
      },
      {
        path: 'spaces/:spaceId/envs/:envId/:tab(components|topology|config|health|healing|collaborators|logs)',
        name: 'EnvironmentDetail',
        component: { template: '<div />' },
        meta: { title: '环境详情', navId: 'spaces' },
      },
      {
        path: 'spaces/:spaceId/envs/:envId/edit',
        name: 'EnvironmentEdit',
        component: { template: '<div />' },
        meta: { title: '编辑环境', navId: 'spaces' },
      },
      {
        path: 'spaces/:spaceId/envs/:envId/tasks',
        name: 'TaskList',
        component: { template: '<div />' },
        meta: { title: '任务列表', navId: 'spaces' },
      },
      {
        path: 'spaces/:spaceId/envs/:envId/tasks/:taskId',
        name: 'TaskDetail',
        component: { template: '<div />' },
        meta: { title: '任务详情', navId: 'spaces' },
      },
      {
        path: 'component-market',
        name: 'ComponentMarket',
        component: { template: '<div />' },
        meta: { title: '组件市场', navId: 'component-market' },
      },
      {
        path: 'component-market/:componentId',
        name: 'ComponentDetail',
        component: { template: '<div />' },
        meta: { title: '组件详情', navId: 'component-market' },
      },
      {
        path: 'audit',
        name: 'AuditLog',
        component: { template: '<div />' },
        meta: { title: '审计日志', navId: 'audit' },
      },
    ],
  },
  // Compatibility redirects
  { path: '/operation-logs', redirect: '/audit' },
  { path: '/spaces/:spaceId/create-env', redirect: to => `/spaces/${to.params.spaceId}/envs/create` },
  // 404
  { path: '/:pathMatch(.*)*', name: 'NotFound', component: { template: '<div />' }, meta: { title: '页面未找到' } },
];

describe('Router', () => {
  let router;

  beforeEach(() => {
    router = createRouter({
      history: createWebHistory(),
      routes,
    });

    router.afterEach(to => {
      document.title = `${to.meta.title || '首页'} - 环境治理平台`;
    });
  });

  it('redirects / to /spaces', async () => {
    await router.push('/');
    await router.isReady();
    expect(router.currentRoute.value.path).toBe('/spaces');
  });

  it('resolves /spaces to SpaceList', async () => {
    await router.push('/spaces');
    await router.isReady();
    expect(router.currentRoute.value.name).toBe('SpaceList');
  });

  it('resolves /spaces/:spaceId to SpaceDetail with params', async () => {
    await router.push('/spaces/42');
    await router.isReady();
    expect(router.currentRoute.value.name).toBe('SpaceDetail');
    expect(router.currentRoute.value.params.spaceId).toBe('42');
  });

  it('resolves /spaces/:spaceId/envs/create to EnvironmentCreate', async () => {
    await router.push('/spaces/1/envs/create');
    await router.isReady();
    expect(router.currentRoute.value.name).toBe('EnvironmentCreate');
  });

  it('resolves /spaces/:spaceId/envs/:envId to EnvironmentDetail', async () => {
    await router.push('/spaces/42/envs/101');
    await router.isReady();
    expect(router.currentRoute.value.name).toBe('EnvironmentDetail');
    expect(router.currentRoute.value.path).toBe('/spaces/42/envs/101/components');
    expect(router.currentRoute.value.params.spaceId).toBe('42');
    expect(router.currentRoute.value.params.envId).toBe('101');
    expect(router.currentRoute.value.params.tab).toBe('components');
  });

  it('resolves /spaces/:spaceId/envs/:envId/:tab to EnvironmentDetail', async () => {
    await router.push('/spaces/42/envs/101/config');
    await router.isReady();
    expect(router.currentRoute.value.name).toBe('EnvironmentDetail');
    expect(router.currentRoute.value.params.spaceId).toBe('42');
    expect(router.currentRoute.value.params.envId).toBe('101');
    expect(router.currentRoute.value.params.tab).toBe('config');
  });

  it('resolves /component-market to ComponentMarket', async () => {
    await router.push('/component-market');
    await router.isReady();
    expect(router.currentRoute.value.name).toBe('ComponentMarket');
  });

  it('resolves /audit to AuditLog', async () => {
    await router.push('/audit');
    await router.isReady();
    expect(router.currentRoute.value.name).toBe('AuditLog');
  });

  // Compatibility redirects
  it('redirects /operation-logs to /audit', async () => {
    await router.push('/operation-logs');
    await router.isReady();
    expect(router.currentRoute.value.path).toBe('/audit');
    expect(router.currentRoute.value.name).toBe('AuditLog');
  });

  it('redirects /spaces/:spaceId/create-env to /spaces/:spaceId/envs/create', async () => {
    await router.push('/spaces/1/create-env');
    await router.isReady();
    expect(router.currentRoute.value.path).toBe('/spaces/1/envs/create');
    expect(router.currentRoute.value.name).toBe('EnvironmentCreate');
  });

  // New routes
  it('resolves /spaces/:spaceId/members to MemberManagement', async () => {
    await router.push('/spaces/42/members');
    await router.isReady();
    expect(router.currentRoute.value.name).toBe('MemberManagement');
  });

  it('resolves /spaces/:spaceId/envs/:envId/tasks to TaskList', async () => {
    await router.push('/spaces/42/envs/101/tasks');
    await router.isReady();
    expect(router.currentRoute.value.name).toBe('TaskList');
  });

  // 404
  it('resolves unknown paths to NotFound', async () => {
    await router.push('/unknown-page');
    await router.isReady();
    expect(router.currentRoute.value.name).toBe('NotFound');
  });

  // Document title
  it('sets document title from route meta', async () => {
    await router.push('/spaces');
    await router.isReady();
    expect(document.title).toBe('我的空间 - 环境治理平台');
  });

  it('sets document title for nested route', async () => {
    await router.push('/spaces/42/envs/101');
    await router.isReady();
    expect(document.title).toBe('环境详情 - 环境治理平台');
  });

  // navId meta
  it('sets navId meta for space routes', async () => {
    await router.push('/spaces/42');
    await router.isReady();
    expect(router.currentRoute.value.meta.navId).toBe('spaces');
  });

  it('sets navId meta for component-market routes', async () => {
    await router.push('/component-market');
    await router.isReady();
    expect(router.currentRoute.value.meta.navId).toBe('component-market');
  });

  it('sets navId meta for audit routes', async () => {
    await router.push('/audit');
    await router.isReady();
    expect(router.currentRoute.value.meta.navId).toBe('audit');
  });
});
