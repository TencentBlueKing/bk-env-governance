import type { Page } from '@playwright/test';

export const layerTemplates = [
  { templateId: 'tpl-namespace', name: 'namespace', displayName: 'Namespace', layer: 'resource', category: 'compute', description: '共享命名空间；Helm 载体' },
  { templateId: 'tpl-cvm', name: 'cvm', displayName: 'CVM', layer: 'resource', category: 'compute', description: '主机载体；托管 / 纳管' },
  { templateId: 'tpl-mysql', name: 'mysql', displayName: 'MySQL', layer: 'component', category: 'database', description: '账号与授权' },
  { templateId: 'tpl-etcd', name: 'etcd', displayName: 'Etcd', layer: 'component', category: 'middleware', description: '服务发现与连接信息' },
  { templateId: 'tpl-clb', name: 'clb', displayName: 'CLB', layer: 'component', category: 'access', description: '监听器与转发规则' },
  { templateId: 'tpl-helm', name: 'helm_app', displayName: 'Helm 应用', layer: 'application', category: 'application', description: 'Helm Chart；载体 Namespace' },
  { templateId: 'tpl-binary', name: 'binary_app', displayName: '二进制应用', layer: 'application', category: 'application', description: 'bkrepo 制品包；载体 CVM' },
].map(item => ({ ...item, id: item.templateId, version: 'v1.0.0', status: 'published', enabled: true, icon: '', tags: [], inputSchema: { type: 'object', properties: {} }, outputSchema: { type: 'object', properties: {} }, instanceTypes: {} }));

export const layerInstances = [
  { componentId: 'cmp-ns', name: 'ns_app', templateId: 'tpl-namespace', componentType: 'namespace', status: 'running', inputConfig: {} },
  { componentId: 'cmp-cvm', name: 'cvm_group', templateId: 'tpl-cvm', componentType: 'cvm', status: 'running', inputConfig: {} },
  { componentId: 'cmp-mysql', name: 'mysql_main', templateId: 'tpl-mysql', componentType: 'mysql', status: 'running', inputConfig: {} },
  { componentId: 'cmp-etcd', name: 'etcd_main', templateId: 'tpl-etcd', componentType: 'etcd', status: 'running', inputConfig: {} },
  { componentId: 'cmp-clb', name: 'clb_main', templateId: 'tpl-clb', componentType: 'clb', status: 'running', inputConfig: {}, desiredConfig: { region: 'gz' }, hasPendingChanges: true, pendingChangeType: 'config_update', policies: { rules: [{ backends: '{{ .app_svr.instance_ids }}' }] } },
  { componentId: 'cmp-helm', name: 'app_web', templateId: 'tpl-helm', componentType: 'helm_app', status: 'running', inputConfig: { carrier: { ref: 'ns_app' }, mysql: '{{ .mysql_main.host }}', etcd: '{{ .etcd_main.host }}' } },
  { componentId: 'cmp-binary', name: 'app_svr', templateId: 'tpl-binary', componentType: 'binary_app', status: 'failed', inputConfig: { carrier: { ref: 'cvm_group' } }, desiredConfig: { carrier: { ref: 'cvm_group' }, mysql: '{{ .mysql_main.host }}', etcd: '{{ .etcd_main.host }}' }, hasPendingChanges: true, pendingChangeType: 'config_update', statusMessage: '应用发布失败，等待重试' },
].map(item => ({ ...item, id: item.componentId, displayName: item.name, environmentId: 'ui-env', spaceId: 'ui-space', instanceType: 'managed', provider: 'system', dependencies: [], outputValues: {}, metadata: {}, createdBy: 'tester', createdAt: '2026-11-05T01:00:00Z', updatedAt: '2026-11-05T02:00:00Z', hooks: [] }));

export const layerSpace = { id: 'ui-space', spaceId: 'ui-space', name: 'ui_space', displayName: '业务中台', status: 'active', labels: { type: 'team' }, statistics: { environmentCount: 3, componentCount: 15, memberCount: 8 }, createdBy: 'tester' };
export const layerEnvironments = [
  { id: 'ui-env', environmentId: 'ui-env', name: 'production', displayName: '生产环境', status: 'partial_running', statistics: { totalComponents: 7 } },
  { id: 'ui-staging', environmentId: 'ui-staging', name: 'staging', displayName: '预发布环境', status: 'running', statistics: { totalComponents: 5 } },
  { id: 'ui-dev', environmentId: 'ui-dev', name: 'development', displayName: '开发环境', status: 'running', statistics: { totalComponents: 3 } },
].map(item => ({ ...item, spaceId: 'ui-space', createdBy: 'tester', createdAt: '2026-11-05T01:00:00Z', updatedAt: '2026-11-05T02:00:00Z' }));

export async function installLayerFixtures(page: Page) {
  const state = { failComponents: false, failTemplates: false, mutations: [] as string[] };
  await page.route('**/api/**', async route => {
    const request = route.request();
    const url = new URL(request.url());
    const path = url.pathname;
    if (!path.startsWith('/api/')) { await route.continue(); return; }
    if (request.method() === 'POST' && path.endsWith('/permissions/check')) {
      await route.fulfill({ status: 200, json: { data: { allowed: true, results: {} } } });
      return;
    }
    if (request.method() !== 'GET') {
      state.mutations.push(`${request.method()} ${path}`);
      await route.abort();
      return;
    }
    let data: unknown;
    if (path.endsWith('/components')) {
      if (state.failComponents) { await route.fulfill({ status: 503, json: { error: { message: '隔离测试：实例加载失败' } } }); return; }
      const envId = path.split('/').at(-2);
      const instances = envId === 'ui-env' ? layerInstances : layerInstances.slice(0, envId === 'ui-staging' ? 5 : 3);
      data = { instances, total: instances.length };
    } else if (path.endsWith('/component-templates')) {
      if (state.failTemplates) { await route.fulfill({ status: 503, json: { error: { message: '隔离测试：模板加载失败' } } }); return; }
      data = { templates: layerTemplates, total: layerTemplates.length };
    } else if (path.includes('/component-templates/')) {
      data = { template: layerTemplates.find(item => item.templateId === path.split('/').at(-1)) };
    } else if (path === '/api/v1/spaces') {
      data = { spaces: [layerSpace], total: 1 };
    } else if (path === '/api/v1/spaces/ui-space') {
      data = { space: layerSpace };
    } else if (path.endsWith('/environments')) {
      const keyword = (url.searchParams.get('keyword') || '').toLowerCase();
      const status = url.searchParams.get('status');
      const environments = layerEnvironments.filter(item => (!keyword || `${item.name} ${item.displayName}`.toLowerCase().includes(keyword)) && (!status || item.status === status));
      data = { environments, total: environments.length };
    } else if (path.includes('/environments/')) {
      data = { environment: layerEnvironments.find(item => item.environmentId === path.split('/').at(-1)) || layerEnvironments[0] };
    } else if (path.includes('/auth/')) {
      data = { user: { username: 'tester', displayName: 'tester' } };
    } else {
      data = {};
    }
    await route.fulfill({ status: 200, json: { data } });
  });
  return state;
}
