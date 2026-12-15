/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import { flushPromises, mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';

const { getTaskMock } = vi.hoisted(() => ({
  getTaskMock: vi.fn(),
}));

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (k: string) => k }),
}));

vi.mock('@/i18n', () => ({
  default: { global: { t: (k: string) => k } },
}));

vi.mock('@/api/taskservice/api', () => ({
  GetTask: getTaskMock,
}));

vi.mock('@/components/dag-editor/DagCanvas.vue', () => ({
  default: {
    inheritAttrs: false,
    template: '<div data-testid="dag-canvas-stub"><slot name="toolbar" :zoomPercent="100" /></div>',
    props: ['autoRender', 'disableInteraction', 'edges', 'hidePorts', 'loading', 'nodes', 'readonly', 'shapeRegistry'],
  },
}));

vi.mock('@/components/dag-editor/editor/EditorToolbar.vue', () => ({
  default: {
    inheritAttrs: false,
    template: '<div />',
    props: ['canvasRef', 'mode', 'zoomPercent'],
  },
}));

vi.mock('./AuditStepNode.vue', () => ({
  default: { template: '<div />' },
}));

vi.mock('@/components/dag-editor/composables/useDagGraph', () => ({
  useDagGraph: () => ({
    handleGraphReady: vi.fn(),
    renderGraph: vi.fn(),
    patchGraph: vi.fn(),
    resetViewport: vi.fn(),
  }),
}));

vi.mock('../taskStepAdapter', () => ({
  mapStepsToDag: vi.fn().mockResolvedValue({ nodes: [], edges: [] }),
}));

import TaskStepDialog from './TaskStepDialog.vue';

const stubs = {
  'bk-dialog': {
    template: '<div v-if="isShow"><slot /></div>',
    props: ['isShow', 'fullContent', 'quickClose', 'showFooter', 'title', 'width'],
    emits: ['update:isShow', 'closed'],
  },
  'bk-sideslider': {
    template: '<div v-if="isShow" data-testid="sideslider-stub"><slot /></div>',
    props: ['isShow', 'title', 'width'],
    emits: ['closed'],
  },
  'bk-tag': { template: '<span><slot /></span>', props: ['theme'] },
};

describe('TaskStepDialog _step_result rendering', () => {
  it('auto-selects single step and renders safe http(s) job_link and host log_tail', async () => {
    getTaskMock.mockResolvedValue({
      task: {
        taskId: 'task-run-1',
        status: 'success',
        createdAt: '2026-11-26T10:00:00Z',
        finishedAt: '2026-11-26T10:00:05Z',
      },
      steps: [
        {
          stepId: 'op-reload-sh',
          name: '执行脚本 reload.sh',
          action: '_custom_action',
          status: 'success',
          sequence: 1,
          inputParams: {},
          outputResult: {
            _step_result: {
              configset: 'game-ops',
              configset_version: 3,
              file: 'reload.sh',
              job_link: 'https://job.example.com/task/123',
              hosts: [
                {
                  ip: '10.0.0.1',
                  name: 'node-1',
                  exit_code: 0,
                  log_tail: 'reloaded ok',
                },
              ],
            },
          },
        },
      ],
    });

    const wrapper = mount(TaskStepDialog, {
      props: { isShow: false, taskId: 'task-run-1' },
      global: { directives: { bkloading: {} }, stubs },
    });

    await wrapper.setProps({ isShow: true });
    await flushPromises();

    const section = wrapper.find('[data-testid="step-script-result"]');
    expect(section.exists()).toBe(true);
    expect(section.text()).toContain('game-ops');
    expect(section.text()).toContain('(v3)');
    expect(section.text()).toContain('reload.sh');
    expect(section.text()).toContain('10.0.0.1 (node-1)');
    expect(section.text()).toContain('exit 0');
    expect(section.text()).toContain('reloaded ok');

    const link = wrapper.find('[data-testid="step-script-job-link"]');
    expect(link.exists()).toBe(true);
    expect(link.attributes('href')).toBe('https://job.example.com/task/123');
  });

  it('omits unsafe non-http job_link schemes such as javascript:', async () => {
    getTaskMock.mockResolvedValue({
      task: {
        taskId: 'task-run-xss',
        status: 'failed',
        createdAt: '2026-11-26T10:00:00Z',
      },
      steps: [
        {
          stepId: 'op-evil-sh',
          name: '执行脚本 evil.sh',
          action: '_custom_action',
          status: 'failed',
          sequence: 1,
          inputParams: {},
          outputResult: {
            _step_result: {
              configset: 'game-ops',
              file: 'evil.sh',
              job_link: 'javascript:alert(1)',
              hosts: [{ ip: '10.0.0.2', exit_code: 1, log_tail: '' }],
            },
          },
        },
      ],
    });

    const wrapper = mount(TaskStepDialog, {
      props: { isShow: false, taskId: 'task-run-xss' },
      global: { directives: { bkloading: {} }, stubs },
    });

    await wrapper.setProps({ isShow: true });
    await flushPromises();

    const section = wrapper.find('[data-testid="step-script-result"]');
    expect(section.exists()).toBe(true);
    expect(section.text()).toContain('exit 1');
    expect(section.text()).toContain('无输出');
    expect(wrapper.find('[data-testid="step-script-job-link"]').exists()).toBe(false);
  });
});
