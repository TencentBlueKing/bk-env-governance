import { beforeEach, describe, expect, it, vi } from 'vitest';
import { flushPromises, mount } from '@vue/test-utils';

import type { ComponentHookSpec } from '@/api/environmentservice/types';
import type { DagEdge, DagNode } from '@/components/dag-editor/types';
import LifecycleHookDialog from '@/components/dag-editor/editor/LifecycleHookDialog.vue';
import {
  HOOK_EVENTS,
  generateHookName,
  groupHooksByEvent,
  normalizeHookOrder,
  resolveHooksFromSources,
  summarizeHookBadge,
  validateBeforeCreateBindings,
} from '@/components/dag-editor/editor/lifecycleHook';

vi.mock('@blueking/bkui-form', () => ({
  __esModule: true,
  default: () => ({
    name: 'BkSchemaForm',
    props: ['modelValue', 'schema'],
    methods: {
      validateForm() {
        return true;
      },
    },
    template: '<div class="mock-schema-form"></div>',
  }),
}));

vi.mock('@antv/x6', () => {
  class Graph {
    constructor() {}
  }
  return { Graph };
});

vi.mock('bkui-vue', () => ({
  Message: vi.fn(),
}));

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (value: string) => value,
  }),
  createI18n: () => ({
    global: { t: (value: string) => value },
    install: () => {},
  }),
}));

vi.mock('@/api/http-client', () => ({
  default: {
    request: vi.fn(async () => ({ data: {} })),
  },
}));

vi.mock('@/api/environmentservice/api', () => ({
  SaveCanvas: vi.fn(async () => ({
    components: [],
    results: [],
    summary: { createdCount: 0, updatedCount: 0, deletedCount: 0, unchangedCount: 0, totalCount: 0 },
  })),
  ListLifecycleHookTemplates: vi.fn(async () => ({
    templates: [
      {
        name: 'http-hook',
        displayName: 'HTTP',
        componentType: '',
        supportedEvents: [
          'beforeCreate',
          'afterCreate',
          'beforeUpdate',
          'afterUpdate',
          'beforeDelete',
          'afterDelete',
        ],
        implementation: 'builtin-http',
        version: 'v1',
        inputSchema: {
          type: 'object',
          required: ['url'],
          'ui:order': ['url', 'method', 'headers', 'body'],
          properties: {
            url: {
              type: 'string',
              title: 'URL',
              'ui:component': {
                suggestions: '{{$context.upstreamSuggestions}}',
                suggestionTemplate: '{{$context.suggestionTemplate}}',
              },
            },
            method: {
              type: 'string',
              default: 'POST',
              'ui:component': {
                name: 'select',
                datasource: [
                  { label: 'GET', value: 'GET' },
                  { label: 'POST', value: 'POST' },
                ],
              },
            },
            headers: {
              type: 'array',
              title: 'headers',
              default: [],
              'ui:component': { name: 'bfArray' },
              items: {
                type: 'object',
                'ui:order': ['key', 'value'],
                properties: {
                  key: { type: 'string', title: 'key', 'ui:rules': ['required'] },
                  value: {
                    type: 'string',
                    title: 'value',
                    'ui:component': {
                      suggestions: '{{$context.upstreamSuggestions}}',
                      suggestionTemplate: '{{$context.suggestionTemplate}}',
                    },
                  },
                },
              },
            },
            body: {
              type: 'string',
              title: 'body',
              'ui:component': {
                type: 'textarea',
                rows: 6,
                suggestions: '{{$context.upstreamSuggestions}}',
                suggestionTemplate: '{{$context.suggestionTemplate}}',
              },
            },
          },
        },
        defaultBindings: {},
        allowUserEditFields: [],
      },
    ],
  })),
}));

vi.mock('@/api/componentservice/api', () => ({
  ListInstances: vi.fn(async () => ({ instances: [], total: 0, page: 1, pageSize: 200 })),
  GetTemplate: vi.fn(async () => ({ template: null })),
  UpdateInstance: vi.fn(async () => ({ instance: null })),
  ListTemplates: vi.fn(async () => ({ templates: [] })),
}));

vi.mock('@/utils/dag/autoLayout', () => ({
  autoLayout: vi.fn(async (nodes: DagNode[]) => nodes),
}));

vi.mock('@/i18n', () => ({
  default: { global: { t: (v: string) => v } },
}));

const makeHook = (
  name: string,
  event: string,
  order: number,
  required = false,
): ComponentHookSpec => ({
  name,
  hookEvent: event,
  orderIndex: order,
  templateRef: 'http-hook',
  displayName: `Hook-${name}`,
  required,
  inputConfig: {},
});

// ——————————————————————————————————————————
// groupHooksByEvent
// ——————————————————————————————————————————
describe('groupHooksByEvent', () => {
  it('应返回包含 6 个触发点 key 的对象（即使没有数据）', () => {
    const result = groupHooksByEvent([]);
    expect(Object.keys(result)).toEqual(HOOK_EVENTS);
  });

  it('应正确按 hookEvent 分组', () => {
    const hooks: ComponentHookSpec[] = [
      makeHook('h1', 'beforeCreate', 0),
      makeHook('h2', 'afterCreate', 0),
      makeHook('h3', 'beforeCreate', 1),
    ];
    const result = groupHooksByEvent(hooks);
    expect(result.beforeCreate).toHaveLength(2);
    expect(result.afterCreate).toHaveLength(1);
    expect(result.beforeUpdate).toHaveLength(0);
  });

  it('同一触发点内应按 orderIndex 升序排列', () => {
    const hooks: ComponentHookSpec[] = [
      makeHook('h2', 'afterCreate', 5),
      makeHook('h1', 'afterCreate', 1),
      makeHook('h3', 'afterCreate', 3),
    ];
    const result = groupHooksByEvent(hooks);
    expect(result.afterCreate.map(h => h.name)).toEqual(['h1', 'h3', 'h2']);
  });

  it('未知 event 的 hook 被忽略（不计入任何分组）', () => {
    const hooks: ComponentHookSpec[] = [
      makeHook('h1', 'unknownEvent', 0),
    ];
    const result = groupHooksByEvent(hooks);
    const total = HOOK_EVENTS.reduce((sum, e) => sum + result[e].length, 0);
    expect(total).toBe(0);
  });
});

// ——————————————————————————————————————————
// normalizeHookOrder
// ——————————————————————————————————————————
describe('normalizeHookOrder', () => {
  it('重新按数组顺序分配 orderIndex（从 0 开始）', () => {
    const hooks: ComponentHookSpec[] = [
      makeHook('h1', 'afterCreate', 10),
      makeHook('h2', 'afterCreate', 5),
      makeHook('h3', 'afterCreate', 99),
    ];
    const result = normalizeHookOrder(hooks);
    expect(result.map(h => h.orderIndex)).toEqual([0, 1, 2]);
  });

  it('不修改原数组（返回新数组）', () => {
    const hooks: ComponentHookSpec[] = [makeHook('h1', 'afterCreate', 0)];
    const result = normalizeHookOrder(hooks);
    expect(result).not.toBe(hooks);
    expect(result[0]).not.toBe(hooks[0]);
  });

  it('拖拽重排只更新 orderIndex，不重生 name', () => {
    const hooks: ComponentHookSpec[] = [
      makeHook('stable-a', 'afterCreate', 0),
      makeHook('stable-b', 'afterCreate', 1),
    ];
    const reordered = normalizeHookOrder([hooks[1], hooks[0]]);
    expect(reordered.map(h => h.name)).toEqual(['stable-b', 'stable-a']);
    expect(reordered.map(h => h.orderIndex)).toEqual([0, 1]);
  });
});

// ——————————————————————————————————————————
// resolveHooksFromSources
// ——————————————————————————————————————————
describe('resolveHooksFromSources', () => {
  it('优先读取 metadata.hooks', () => {
    const metadataHooks = [makeHook('metadata', 'afterCreate', 0)];
    const desiredHooks = [makeHook('desired', 'afterCreate', 0)];
    const inputHooks = [makeHook('input', 'afterCreate', 0)];

    expect(resolveHooksFromSources({ hooks: metadataHooks }, { hooks: desiredHooks }, { hooks: inputHooks }))
      .toEqual(metadataHooks);
  });

  it('metadata 无 hooks 时读取 desiredConfig.hooks', () => {
    const desiredHooks = [makeHook('desired', 'afterCreate', 0)];
    const inputHooks = [makeHook('input', 'afterCreate', 0)];

    expect(resolveHooksFromSources({}, { hooks: desiredHooks }, { hooks: inputHooks })).toEqual(desiredHooks);
  });

  it('metadata/desiredConfig 无 hooks 时读取 inputConfig.hooks', () => {
    const inputHooks = [makeHook('input', 'afterCreate', 0)];

    expect(resolveHooksFromSources({}, {}, { hooks: inputHooks })).toEqual(inputHooks);
  });

  it('规范化为 camelCase name 模型', () => {
    const hooks = resolveHooksFromSources({}, {
      hooks: [
        {
          displayName: 'dawdwad',
          hookEvent: 'beforeCreate',
          name: 'hook-1778551352347-zc1vdm',
          inputConfig: {
            method: 'POST',
            url: 'aaa',
          },
          orderIndex: 0,
          templateRef: 'http-hook',
          timeoutSeconds: 30,
        },
      ],
    }, {});

    expect(hooks).toEqual([
      {
        displayName: 'dawdwad',
        hookEvent: 'beforeCreate',
        name: 'hook-1778551352347-zc1vdm',
        inputConfig: {
          method: 'POST',
          url: 'aaa',
        },
        orderIndex: 0,
        templateRef: 'http-hook',
        timeoutSeconds: 30,
      },
    ]);
    expect(groupHooksByEvent(hooks).beforeCreate).toHaveLength(1);
  });

  it('纯 hookId/hook_id 不得填充 name（无旧字段 fallback）', () => {
    const fromCamel = resolveHooksFromSources({}, {
      hooks: [
        {
          hookId: 'legacy-camel',
          hookEvent: 'afterCreate',
          templateRef: 'http-hook',
        },
      ],
    }, {});
    expect(fromCamel[0].name).toBeUndefined();
    expect(fromCamel[0]).not.toHaveProperty('hookId');
    expect(fromCamel[0]).not.toHaveProperty('hook_id');

    const fromSnake = resolveHooksFromSources({}, {
      hooks: [
        {
          hook_id: 'legacy-snake',
          hook_event: 'afterCreate',
          template_ref: 'http-hook',
        },
      ],
    }, {});
    expect(fromSnake[0].name).toBeUndefined();
    expect(fromSnake[0]).not.toHaveProperty('hookId');
    expect(fromSnake[0]).not.toHaveProperty('hook_id');
  });

  it('同时存在 name 与旧 hookId 时只保留 name', () => {
    const hooks = resolveHooksFromSources({}, {
      hooks: [
        {
          name: 'keep-me',
          hookId: 'ignore-me',
          hook_id: 'ignore-me-snake',
          hookEvent: 'afterCreate',
          templateRef: 'http-hook',
        },
      ],
    }, {});
    expect(hooks[0].name).toBe('keep-me');
    expect(hooks[0]).not.toHaveProperty('hookId');
    expect(hooks[0]).not.toHaveProperty('hook_id');
  });
});

// ——————————————————————————————————————————
// generateHookName / name 稳定性
// ——————————————————————————————————————————
describe('generateHookName', () => {
  it('生成符合稳定名称规则的 name', () => {
    const name = generateHookName();
    expect(name).toMatch(/^[a-z0-9][a-z0-9._-]{0,63}$/);
    expect(name.startsWith('hook-')).toBe(true);
  });

  it('连续调用产生不同 name', () => {
    const a = generateHookName();
    const b = generateHookName();
    expect(a).not.toBe(b);
  });
});

// ——————————————————————————————————————————
// summarizeHookBadge
// ——————————————————————————————————————————
describe('summarizeHookBadge', () => {
  it('无 hook 时返回 none severity', () => {
    const result = summarizeHookBadge([]);
    expect(result.severity).toBe('none');
    expect(result.count).toBe(0);
  });

  it('有 hook 且无状态信息时返回 gray', () => {
    const hooks = [makeHook('h1', 'afterCreate', 0)];
    const result = summarizeHookBadge(hooks);
    expect(result.severity).toBe('gray');
    expect(result.count).toBe(1);
    expect(result.message).toContain('1');
  });

  it('有 running hook 时返回 blue', () => {
    const hooks = [makeHook('h1', 'afterCreate', 0)];
    const result = summarizeHookBadge(hooks, { h1: 'running' });
    expect(result.severity).toBe('blue');
    expect(result.message).toContain('执行中');
  });

  it('有非必需失败 hook 时返回 yellow', () => {
    const hooks = [makeHook('h1', 'afterCreate', 0, false)];
    const result = summarizeHookBadge(hooks, { h1: 'failed' });
    expect(result.severity).toBe('yellow');
    expect(result.message).toContain('非必需');
  });

  it('有必需失败 hook 时返回 red', () => {
    const hooks = [makeHook('h1', 'afterCreate', 0, true)];
    const result = summarizeHookBadge(hooks, { h1: 'failed' });
    expect(result.severity).toBe('red');
    expect(result.message).toContain('失败');
  });

  it('状态优先级：红 > 黄 > 蓝 > 灰', () => {
    const hooks = [
      makeHook('h1', 'afterCreate', 0, true),   // required, failed → red
      makeHook('h2', 'afterCreate', 1, false),   // non-required, failed → yellow
      makeHook('h3', 'afterCreate', 2, false),   // running → blue
      makeHook('h4', 'afterCreate', 3, false),   // success → gray
    ];
    const statuses = { h1: 'failed' as const, h2: 'failed' as const, h3: 'running' as const, h4: 'success' as const };
    const result = summarizeHookBadge(hooks, statuses);
    expect(result.severity).toBe('red');
  });

  it('componentStatus=deleted_with_hook_failure 时返回 red + afterDelete 失败信息', () => {
    const hooks = [makeHook('h1', 'afterDelete', 0)];
    const result = summarizeHookBadge(hooks, {}, 'deleted_with_hook_failure');
    expect(result.severity).toBe('red');
    expect(result.message).toContain('afterDelete');
  });
});

// ——————————————————————————————————————————
// validateBeforeCreateBindings
// ——————————————————————————————————————————
describe('validateBeforeCreateBindings', () => {
  it('空配置不报错', () => {
    expect(validateBeforeCreateBindings({})).toEqual([]);
  });

  it('普通配置不报错', () => {
    const cfg = { url: 'https://example.com', method: 'POST' };
    expect(validateBeforeCreateBindings(cfg)).toEqual([]);
  });

  it('引用 .self.output.* 时报错', () => {
    const cfg = { url: '{{.self.output.host}}' };
    const errors = validateBeforeCreateBindings(cfg);
    expect(errors.length).toBeGreaterThan(0);
  });

  it('引用 .self.address 时报错', () => {
    const cfg = { host: '{{.self.address}}' };
    const errors = validateBeforeCreateBindings(cfg);
    expect(errors.length).toBeGreaterThan(0);
  });

  it('引用 .self.port 时报错', () => {
    const cfg = { port: '{{.self.port}}' };
    const errors = validateBeforeCreateBindings(cfg);
    expect(errors.length).toBeGreaterThan(0);
  });

  it('引用其他组件输出字段时不报错', () => {
    const cfg = { host: '{{.other-comp.output.host}}' };
    expect(validateBeforeCreateBindings(cfg)).toEqual([]);
  });
});

// ——————————————————————————————————————————
// LifecycleHookDialog
// ——————————————————————————————————————————

const dialogStubs = {
  BkDialog: {
    template: '<div><slot /></div>',
    props: ['isShow'],
  },
  BkForm: {
    template: '<form><slot /></form>',
    methods: {
      clearValidate: vi.fn(),
      validate: vi.fn(async () => true),
    },
  },
  BkFormItem: { template: '<div><slot /></div>' },
  BkButton: { template: '<button><slot /></button>' },
  BkInput: { template: '<input />', props: ['modelValue'] },
  BkOption: { template: '<option />' },
  BkSelect: { template: '<select><slot /></select>', props: ['modelValue'] },
  BkSwitcher: { template: '<button />', props: ['modelValue'] },
};

describe('LifecycleHookDialog', () => {
  const baseProps = {
    spaceId: 'space-1',
    componentType: 'mysql',
    schemaFormContext: { spaceId: 'space-1', environmentId: 'env-1' },
  };

  it('保存 http-hook 时应保留自定义 headers 和 JSON body', async () => {
    const wrapper = mount(LifecycleHookDialog, {
      props: { ...baseProps, visible: true, defaultEvent: 'afterCreate' },
      global: { stubs: dialogStubs },
    });

    await flushPromises();

    Object.assign(wrapper.vm.form, {
      name: 'notify-cmdb',
      hookEvent: 'afterCreate',
      templateRef: 'http-hook',
    });
    Object.assign(wrapper.vm.hookFormConfig, {
      url: 'https://example.com/hook',
      method: 'POST',
      headers: [{ key: 'X-Token', value: 'abc' }],
      body: '{"ok":true}',
    });

    await wrapper.vm.handleConfirm();

    const saved = wrapper.emitted('save')?.[0]?.[0] as ComponentHookSpec;
    expect(saved.inputConfig).toMatchObject({
      url: 'https://example.com/hook',
      method: 'POST',
      headers: [{ key: 'X-Token', value: 'abc' }],
      body: '{"ok":true}',
    });
    expect(saved.name).toBe('notify-cmdb');
    expect(saved).not.toHaveProperty('hook_id');
    expect(saved).not.toHaveProperty('hookId');
  });

  it('新增时用户填写 name；编辑时保留原 name', async () => {
    const createWrapper = mount(LifecycleHookDialog, {
      props: { ...baseProps, visible: true, defaultEvent: 'afterCreate', isEdit: false },
      global: { stubs: dialogStubs },
    });
    await flushPromises();

    Object.assign(createWrapper.vm.form, {
      name: 'first-create-hook',
      hookEvent: 'afterCreate',
      templateRef: 'http-hook',
    });
    Object.assign(createWrapper.vm.hookFormConfig, {
      url: 'https://example.com/hook',
      method: 'POST',
    });
    await createWrapper.vm.handleConfirm();
    const created = createWrapper.emitted('save')?.[0]?.[0] as ComponentHookSpec;
    expect(created.name).toBe('first-create-hook');
    const stableName = created.name as string;

    const editWrapper = mount(LifecycleHookDialog, {
      props: {
        ...baseProps,
        visible: true,
        defaultEvent: 'afterCreate',
        isEdit: true,
        modelValue: {
          ...created,
        },
      },
      global: { stubs: dialogStubs },
    });
    await flushPromises();

    Object.assign(editWrapper.vm.form, {
      name: stableName,
      hookEvent: 'afterCreate',
      templateRef: 'http-hook',
    });
    Object.assign(editWrapper.vm.hookFormConfig, {
      url: 'https://example.com/hook-v2',
      method: 'POST',
    });
    await editWrapper.vm.handleConfirm();
    const edited = editWrapper.emitted('save')?.[0]?.[0] as ComponentHookSpec;
    expect(edited.name).toBe(stableName);
  });

  it('beforeCreate 引用宿主输出字段时不应保存', async () => {
    const wrapper = mount(LifecycleHookDialog, {
      props: { ...baseProps, visible: true, defaultEvent: 'beforeCreate' },
      global: { stubs: dialogStubs },
    });

    await flushPromises();

    Object.assign(wrapper.vm.form, {
      name: 'pre-check',
      hookEvent: 'beforeCreate',
      templateRef: 'http-hook',
    });
    Object.assign(wrapper.vm.hookFormConfig, {
      url: 'https://example.com/{{ .self.address }}',
      method: 'POST',
    });

    await wrapper.vm.handleConfirm();

    expect(wrapper.emitted('save')).toBeUndefined();
  });
});

// ——————————————————————————————————————————
// SaveCanvas payload 包含 hooks
// ——————————————————————————————————————————
describe('buildCanvasPayload includes hooks', () => {
  const createNode = (id: string, hooks?: ComponentHookSpec[]): DagNode => ({
    id,
    templateId: `${id}-tpl`,
    refName: id,
    displayName: id,
    type: 'service',
    config: {},
    position: { x: 0, y: 0 },
    size: { width: 180, height: 80 },
    status: 'unknown',
    topologyLevel: 0,
    metadata: {
      serverId: id,
      hooks,
    },
  });

  it('节点有 hooks 时 payload 包含 hooks', async () => {
    const { buildCanvasPayload } = await import('@/components/dag-editor/composables/useDagTopology');
    const hooks: ComponentHookSpec[] = [makeHook('h1', 'afterCreate', 0)];
    const node = createNode('node-1', hooks);
    const result = buildCanvasPayload([node], []);
    expect(result[0].hooks).toEqual(hooks);
  });

  it('节点无 hooks 时 payload hooks 为 undefined 或空数组', async () => {
    const { buildCanvasPayload } = await import('@/components/dag-editor/composables/useDagTopology');
    const node = createNode('node-2', undefined);
    const result = buildCanvasPayload([node], []);
    const hooks = result[0].hooks;
    expect(hooks === undefined || (Array.isArray(hooks) && hooks.length === 0)).toBe(true);
  });
});

// ——————————————————————————————————————————
// DagNodeMetadata 包含 hooks 字段
// ——————————————————————————————————————————
describe('DagNodeMetadata hooks field', () => {
  it('DagNode metadata 可以存储 hooks 数组', () => {
    const hooks: ComponentHookSpec[] = [makeHook('h1', 'beforeCreate', 0)];
    const node: DagNode = {
      id: 'node-1',
      templateId: 'tpl-1',
      refName: 'mysql',
      displayName: 'MySQL',
      type: 'database',
      config: {},
      position: { x: 0, y: 0 },
      size: { width: 180, height: 80 },
      status: 'running',
      topologyLevel: 0,
      metadata: { hooks },
    };
    expect(node.metadata?.hooks).toHaveLength(1);
    expect(node.metadata?.hooks?.[0].hookEvent).toBe('beforeCreate');
    expect(node.metadata?.hooks?.[0].name).toBe('h1');
  });
});
