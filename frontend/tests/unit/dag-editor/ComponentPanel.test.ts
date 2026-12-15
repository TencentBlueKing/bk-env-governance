import { mount } from '@vue/test-utils';
import { expect, it, vi } from 'vitest';
import { ref } from 'vue';

import { createDagEditorContext, DAG_EDITOR_KEY } from '@/components/dag-editor/composables/context';
import ComponentCategory from '@/components/dag-editor/editor/ComponentCategory.vue';
import ComponentPanel from '@/components/dag-editor/editor/ComponentPanel.vue';

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (value: string) => value }) }));

it('按模板层级分组，保留未声明层级的模板，搜索后隐藏空组', async () => {
  const templates = ['application', 'component', 'resource', undefined].map(layer => ({
    id: layer ?? 'legacy',
    layer,
    displayName: layer ?? '旧模板',
    name: layer ?? 'legacy',
    category: 'database',
    type: '',
    description: '',
    icon: '',
    inputs: [],
    outputs: [],
    inputSchema: {},
    defaultConfig: {},
  }));
  const panel = mount(ComponentPanel, {
    props: { templates },
    global: {
      provide: { [DAG_EDITOR_KEY]: createDagEditorContext(ref('空间'), ref('环境'), ref(false)) },
      stubs: {
        BkInput: {
          props: ['modelValue'],
          emits: ['update:modelValue'],
          template: '<input :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />',
        },
      },
    },
  });
  const groups = () =>
    panel.findAllComponents(ComponentCategory).map(group => [group.props('title'), group.props('items')[0].id]);
  expect(groups()).toEqual([
    ['资源', 'resource'],
    ['组件', 'component'],
    ['应用', 'application'],
    ['待分类', 'legacy'],
  ]);
  await panel.get('input').setValue('旧模板');
  expect(groups()).toEqual([['待分类', 'legacy']]);
});

it('过滤掉已停止新建（deprecated）与已停用模板', () => {
  const base = {
    layer: 'component',
    category: 'network',
    type: 'clb',
    description: '',
    icon: '',
    inputs: [],
    outputs: [],
    inputSchema: {},
    defaultConfig: {},
  };
  const panel = mount(ComponentPanel, {
    props: {
      templates: [
        { ...base, id: 'clb', name: 'clb', displayName: 'CLB', status: 'published', enabled: true },
        { ...base, id: 'listener', name: 'listener', displayName: '监听器', status: 'deprecated', enabled: true },
        { ...base, id: 'disabled', name: 'disabled', displayName: '停用', status: 'published', enabled: false },
      ],
    },
    global: {
      provide: { [DAG_EDITOR_KEY]: createDagEditorContext(ref('空间'), ref('环境'), ref(false)) },
      stubs: { BkInput: true },
    },
  });
  const items = panel.findAllComponents(ComponentCategory).flatMap(group => group.props('items'));
  expect(items.map((item: { id: string }) => item.id)).toEqual(['clb']);
});

it('回收站展示拖拽恢复提示与快捷恢复按钮，点击后向上发出恢复事件', async () => {
  const ctx = createDagEditorContext(ref('空间'), ref('环境'), ref(false));
  const recycledNode = {
    id: 'cmp-1',
    templateId: 'tpl-1',
    refName: 'sbx_1',
    displayName: '游戏服沙箱',
    type: 'sandbox',
    config: {},
    position: { x: 0, y: 0 },
    size: { width: 200, height: 76 },
    status: 'running' as const,
    topologyLevel: 0,
    metadata: { serverId: 'cmp-1', pendingChangeType: 'remove' },
  };
  ctx.recycledNodes.value = [recycledNode];

  const panel = mount(ComponentPanel, {
    props: { templates: [], showRecycleBin: true },
    global: {
      provide: { [DAG_EDITOR_KEY]: ctx },
      stubs: {
        BkInput: { template: '<input />' },
        StatusDot: { template: '<span />' },
      },
    },
  });

  expect(panel.text()).toContain('拖拽到画布恢复');
  const restoreBtn = panel.findAll('button').find(btn => btn.text().trim() === '恢复');
  expect(restoreBtn).toBeTruthy();
  await restoreBtn!.trigger('click');
  expect(panel.emitted('restore-recycle-node')?.[0]?.[0]).toEqual(recycledNode);
});
