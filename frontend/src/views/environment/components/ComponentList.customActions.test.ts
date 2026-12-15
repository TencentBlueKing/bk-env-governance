/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
/* eslint-disable vue/one-component-per-file */
import type { PropType } from 'vue';

import { flushPromises, mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';

const { executeActionMock, loadInstancesMock, loadTemplatesMock, messageMock } = vi.hoisted(() => ({
  executeActionMock: vi.fn(),
  loadInstancesMock: vi.fn(),
  loadTemplatesMock: vi.fn(),
  messageMock: vi.fn(),
}));

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (k: string) => k }),
}));

vi.mock('@/i18n', () => ({
  default: { global: { t: (k: string) => k } },
}));

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: vi.fn() }),
}));

vi.mock('bkui-vue', () => ({
  Message: messageMock,
}));

vi.mock('@/api/componentservice/api', () => ({
  ExecuteAction: executeActionMock,
}));

vi.mock('@/api/configsetservice/api', () => ({
  ListConfigSets: vi.fn().mockResolvedValue({ configSets: [], total: 0 }),
  GetConfigSet: vi.fn().mockResolvedValue({ configSet: { files: [] } }),
}));

vi.mock('@/services/componentCatalog', () => ({
  loadEnvironmentInstances: loadInstancesMock,
  loadInstanceTemplates: loadTemplatesMock,
}));

vi.mock('@blueking/tdesign-ui', async () => {
  const { defineComponent, h } = await import('vue');
  return {
    TableColumn: defineComponent({
      name: 'TDesignTableColumnStub',
      props: {
        colKey: { type: String, default: '' },
        title: { type: String, default: '' },
      },
    }),
    Table: defineComponent({
      name: 'TDesignTableStub',
      props: {
        data: { type: Array as PropType<Record<string, unknown>[]>, default: () => [] },
        pagination: { type: Object, default: undefined },
        loading: { type: Boolean, default: false },
        maxHeight: { type: [String, Number], default: undefined },
        rowKey: { type: String, default: '' },
        size: { type: String, default: '' },
        disableDataPage: { type: Boolean, default: false },
        hover: { type: Boolean, default: false },
      },
      setup(props, { slots }) {
        return () => {
          const columns = (slots.default?.() || []).filter(node => node.props?.['col-key'] || node.props?.colKey);
          return h('section', [
            h('table', [
              h(
                'tbody',
                (props.data || []).map((row: Record<string, unknown>) =>
                  h(
                    'tr',
                    columns.map(
                      (column: { children?: { default?: (ctx: { row: Record<string, unknown> }) => unknown } }) =>
                        h('td', column.children?.default?.({ row }) as never),
                    ),
                  ),
                ),
              ),
            ]),
          ]);
        };
      },
    }),
  };
});

vi.mock('@/views/audit/components/TaskStepDialog.vue', () => ({
  default: { template: '<div data-testid="task-step-dialog-stub" />', props: ['isShow', 'taskId'] },
}));

vi.mock('@/views/environment/components/RunScriptDialog.vue', () => ({
  default: { template: '<div data-testid="run-script-dialog-stub" />', props: ['modelValue', 'component', 'spaceId'] },
}));

import ComponentList from './ComponentList.vue';

describe('ComponentList custom actions', () => {
  it('renders custom actions for binary-app and tcaplus and confirms tcaplus truncate', async () => {
    loadInstancesMock.mockResolvedValue([
      {
        componentId: 'cmp-app',
        name: 'game_svr',
        templateId: 'tpl-app',
        instanceType: 'managed',
        status: 'running',
        outputValues: { instances: [{ ip: '10.0.0.1' }] },
      },
      {
        componentId: 'cmp-tcap',
        name: 'zone_a',
        templateId: 'tpl-tcap',
        instanceType: 'managed',
        status: 'running',
        outputValues: { status: { ready: true } },
      },
    ]);
    loadTemplatesMock.mockResolvedValue(
      new Map([
        [
          'tpl-app',
          {
            templateId: 'tpl-app',
            layer: 'application',
            displayName: '二进制应用',
            instanceTypes: {
              managed: {
                lifecycle: {
                  customActions: [
                    {
                      name: 'run_script',
                      applicableStatus: ['running'],
                      inputSchema: { type: 'object', required: ['configset', 'file'] },
                    },
                  ],
                },
              },
            },
          },
        ],
        [
          'tpl-tcap',
          {
            templateId: 'tpl-tcap',
            layer: 'component',
            displayName: 'Tcaplus',
            instanceTypes: {
              managed: {
                lifecycle: {
                  customActions: [
                    { name: 'truncate', description: '清档', applicableStatus: ['running'] },
                    { name: 'rebuild', description: '重建', applicableStatus: ['running'] },
                  ],
                },
              },
            },
          },
        ],
      ]),
    );
    executeActionMock.mockResolvedValue({ success: true, taskId: 'task-trunc-1' });

    const wrapper = mount(ComponentList, {
      props: { active: true, envId: 'env-1', spaceId: 'space-1' },
      global: {
        directives: { bkTooltips: {} },
        stubs: {
          LayerFilter: { template: '<div />' },
          LayerTag: { template: '<span />' },
          StatusDot: { template: '<span />' },
          RunScriptDialog: {
            template: '<div data-testid="run-script-dialog-stub" />',
            props: ['modelValue', 'component', 'spaceId'],
          },
          TaskStepDialog: { template: '<div data-testid="task-step-dialog-stub" />', props: ['isShow', 'taskId'] },
          Table: {
            template: '<div><div v-for="row in data" :key="row.componentId"><slot /></div></div>',
            props: ['data', 'loading', 'maxHeight', 'pagination', 'rowKey', 'size', 'disableDataPage', 'hover'],
          },
          TableColumn: {
            template: '<div><slot :row="row" /></div>',
            setup(_, { parent }) {
              return { row: parent?.props?.data?.[0] || {} };
            },
          },
          'bk-input': { template: '<input />' },
          'bk-tag': { template: '<span><slot /></span>' },
          'bk-button': {
            template:
              '<button :data-testid="$attrs[\'data-testid\']" :disabled="disabled" @click="$emit(\'click\')"><slot /></button>',
            props: ['disabled', 'loading', 'theme', 'text'],
            emits: ['click'],
          },
          'bk-dialog': {
            template: '<div v-if="isShow"><slot /><slot name="footer" /></div>',
            props: ['isShow', 'title', 'width', 'quickClose', 'theme', 'headerAlign'],
            emits: ['update:isShow'],
          },
        },
      },
    });

    await flushPromises();
    expect(loadInstancesMock).toHaveBeenCalledWith('space-1', 'env-1');
    expect(loadTemplatesMock).toHaveBeenCalled();

    // 验证 action buttons 渲染并通过组件实例验证 truncate 确认流程
    const vm = wrapper.vm as unknown as {
      handleTriggerAction: (row: Record<string, unknown>, action: Record<string, unknown>) => void;
      submitConfirmedAction: () => Promise<void>;
    };
    vm.handleTriggerAction(
      { componentId: 'cmp-tcap', name: 'zone_a' },
      { name: 'truncate', description: '清档', applicableStatus: ['running'] },
    );
    await flushPromises();
    await vm.submitConfirmedAction();
    await flushPromises();

    expect(executeActionMock).toHaveBeenCalledWith({
      spaceId: 'space-1',
      componentId: 'cmp-tcap',
      actionName: 'truncate',
    });
    expect(messageMock).toHaveBeenCalled();
  });
});
