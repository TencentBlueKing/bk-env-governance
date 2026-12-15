/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import { reactive } from 'vue';

import { flushPromises, mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const { getTaskMock, messageMock, retryTaskMock, routerPushMock } = vi.hoisted(() => ({
  getTaskMock: vi.fn(),
  retryTaskMock: vi.fn(),
  routerPushMock: vi.fn(),
  messageMock: vi.fn(),
}));

const mockRoute = reactive<{ params: Record<string, string> }>({
  params: {
    spaceId: 'space-1',
    envId: 'env-1',
    taskId: 'task-1',
  },
});

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (k: string, params?: Record<string, unknown>) => (params ? `${k}:${JSON.stringify(params)}` : k),
  }),
}));

vi.mock('@/i18n', () => ({
  default: { global: { t: (k: string) => k } },
}));

vi.mock('vue-router', () => ({
  useRoute: () => mockRoute,
  useRouter: () => ({ push: routerPushMock }),
}));

vi.mock('bkui-vue', () => ({
  Message: messageMock,
}));

vi.mock('@/api/taskservice/api', () => ({
  GetTask: getTaskMock,
  RetryTask: retryTaskMock,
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

vi.mock('@/views/audit/components/AuditStepNode.vue', () => ({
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

vi.mock('@/views/audit/taskStepAdapter', () => ({
  mapStepsToDag: vi.fn().mockResolvedValue({ nodes: [], edges: [] }),
}));

import TaskDetail from './TaskDetail.vue';
import { routePaths } from '@/router/constants';

const stubs = {
  'bk-button': {
    template: '<button :disabled="disabled" @click="$emit(\'click\')"><slot /></button>',
    props: ['disabled', 'loading', 'theme'],
    emits: ['click'],
  },
  'bk-sideslider': {
    template: '<div v-if="isShow" data-testid="sideslider-stub"><slot /></div>',
    props: ['isShow', 'title', 'width'],
    emits: ['closed'],
  },
  'bk-tag': { template: '<span><slot /></span>', props: ['theme'] },
};

let activeWrapper: null | ReturnType<typeof mount> = null;

function mountTaskDetail() {
  activeWrapper = mount(TaskDetail, {
    global: { directives: { bkloading: {} }, stubs },
  });
  return activeWrapper;
}

describe('TaskDetail.vue', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    getTaskMock.mockReset();
    retryTaskMock.mockReset();
    mockRoute.params = {
      spaceId: 'space-1',
      envId: 'env-1',
      taskId: 'task-1',
    };
  });

  afterEach(() => {
    activeWrapper?.unmount();
    activeWrapper = null;
  });

  it('loads task detail, auto-selects single step, and renders script result and logs', async () => {
    getTaskMock.mockResolvedValue({
      task: {
        taskId: 'task-1',
        name: '执行脚本 reload.sh',
        type: 'component_action',
        status: 'success',
        createdBy: 'admin',
        createdAt: '2026-12-09T10:00:00Z',
        finishedAt: '2026-12-09T10:00:05Z',
        trigger: { source: 'web' },
      },
      steps: [
        {
          stepId: 'op-reload-sh',
          name: '执行脚本 reload.sh',
          action: '_custom_action',
          status: 'success',
          sequence: 1,
          durationMs: 1200,
          inputParams: {},
          logs: [{ level: 'info', message: 'script started' }],
          outputResult: {
            _step_result: {
              configset: 'game-ops',
              configset_version: 3,
              file: 'reload.sh',
              job_link: 'https://job.example.com/task/123',
              hosts: [{ ip: '10.0.0.1', name: 'node-1', exit_code: 0, log_tail: 'reloaded ok' }],
            },
          },
        },
      ],
    });

    const wrapper = mountTaskDetail();
    await flushPromises();

    expect(getTaskMock).toHaveBeenCalledWith({ taskId: 'task-1', includeSteps: true });
    expect(wrapper.find('[data-testid="task-detail-id"]').text()).toBe('task-1');
    expect(wrapper.find('[data-testid="dag-canvas-stub"]').exists()).toBe(true);

    const scriptSection = wrapper.find('[data-testid="step-script-result"]');
    expect(scriptSection.exists()).toBe(true);
    expect(scriptSection.text()).toContain('game-ops');
    expect(scriptSection.text()).toContain('(v3)');
    expect(scriptSection.text()).toContain('reload.sh');
    expect(scriptSection.text()).toContain('10.0.0.1 (node-1)');
    expect(scriptSection.text()).toContain('reloaded ok');

    const link = wrapper.find('[data-testid="step-script-job-link"]');
    expect(link.exists()).toBe(true);
    expect(link.attributes('href')).toBe('https://job.example.com/task/123');

    const logsSection = wrapper.find('[data-testid="step-logs-section"]');
    expect(logsSection.exists()).toBe(true);
    expect(logsSection.text()).toContain('[info] script started');
  });

  it('omits unsafe javascript: job_link in script result', async () => {
    getTaskMock.mockResolvedValue({
      task: {
        taskId: 'task-xss',
        status: 'failed',
        createdAt: '2026-12-09T10:00:00Z',
      },
      steps: [
        {
          stepId: 'step-xss',
          name: 'evil.sh',
          status: 'failed',
          sequence: 1,
          inputParams: {},
          outputResult: {
            _step_result: {
              configset: 'ops',
              file: 'evil.sh',
              job_link: 'javascript:alert(1)',
              hosts: [{ ip: '10.0.0.2', exit_code: 1, log_tail: '' }],
            },
          },
        },
      ],
    });

    const wrapper = mountTaskDetail();
    await flushPromises();

    expect(wrapper.find('[data-testid="step-script-result"]').exists()).toBe(true);
    expect(wrapper.find('[data-testid="step-script-job-link"]').exists()).toBe(false);
  });

  it('retries failed task and navigates when newTaskId is returned', async () => {
    getTaskMock.mockResolvedValue({
      task: {
        taskId: 'task-1',
        name: '环境发布',
        status: 'failed',
        error: { message: 'deploy failed on step 2' },
      },
      steps: [
        { stepId: 'step-1', name: '步骤一', status: 'success', sequence: 1, inputParams: {} },
        {
          stepId: 'step-2',
          name: '步骤二',
          status: 'failed',
          sequence: 2,
          inputParams: {},
          error: { message: 'boom' },
        },
      ],
    });
    retryTaskMock.mockResolvedValue({ newTaskId: 'task-2' });

    const wrapper = mountTaskDetail();
    await flushPromises();

    expect(wrapper.find('[data-testid="task-error-banner"]').text()).toContain('deploy failed on step 2');
    const retryBtn = wrapper.find('[data-testid="retry-task-btn"]');
    expect(retryBtn.exists()).toBe(true);

    await retryBtn.trigger('click');
    await flushPromises();

    expect(retryTaskMock).toHaveBeenCalledWith({ taskId: 'task-1' });
    expect(routerPushMock).toHaveBeenCalledWith(routePaths.taskDetail('space-1', 'env-1', 'task-2'));
  });

  it('navigates back to environment detail when clicking back button', async () => {
    getTaskMock.mockResolvedValue({
      task: { taskId: 'task-1', status: 'success' },
      steps: [],
    });

    const wrapper = mountTaskDetail();
    await flushPromises();

    expect(wrapper.find('[data-testid="task-steps-empty"]').exists()).toBe(true);
    await wrapper.find('[data-testid="back-env-btn"]').trigger('click');
    expect(routerPushMock).toHaveBeenCalledWith(routePaths.envDetail('space-1', 'env-1'));
  });

  it('renders error state on fetch failure and supports reloading', async () => {
    getTaskMock.mockRejectedValueOnce(new Error('network error')).mockResolvedValueOnce({
      task: { taskId: 'task-1', status: 'success' },
      steps: [],
    });

    const wrapper = mountTaskDetail();
    await flushPromises();

    expect(wrapper.find('[data-testid="task-detail-error"]').text()).toContain('network error');

    await wrapper.find('[data-testid="reload-task-btn"]').trigger('click');
    await flushPromises();

    expect(wrapper.find('[data-testid="task-detail-error"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="task-steps-empty"]').exists()).toBe(true);
  });

  it('re-fetches task detail when route taskId changes', async () => {
    getTaskMock
      .mockResolvedValueOnce({
        task: { taskId: 'task-1', name: '任务一', status: 'success' },
        steps: [],
      })
      .mockResolvedValueOnce({
        task: { taskId: 'task-2', name: '任务二', status: 'success' },
        steps: [],
      });

    const wrapper = mountTaskDetail();
    await flushPromises();
    expect(wrapper.text()).toContain('任务一');

    mockRoute.params.taskId = 'task-2';
    await flushPromises();

    expect(getTaskMock).toHaveBeenLastCalledWith({ taskId: 'task-2', includeSteps: true });
    expect(wrapper.text()).toContain('任务二');
  });
});
