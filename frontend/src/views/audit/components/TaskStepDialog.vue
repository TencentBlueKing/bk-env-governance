<template>
  <bk-dialog
    v-model:is-show="isVisible"
    :full-content="true"
    :quick-close="true"
    :show-footer="false"
    :title="t('任务步骤详情')"
    :width="1200"
    @closed="handleClose"
  >
    <div
      v-bkloading="{ loading: taskLoading }"
      class="flex flex-col"
      style="height: 800px"
    >
      <template v-if="taskData">
        <!-- 任务基本信息 -->
        <div class="shrink-0 pb-3 border-b border-solid border-border bg-white">
          <div class="flex items-center gap-4 mb-2">
            <span class="text-3 text-text-light">{{ t('任务 ID') }}:</span>
            <span class="text-3 text-content">{{ taskData.taskId || taskData.id }}</span>
            <bk-tag :theme="getTaskStatusTheme(taskData.status)">
              {{ getTaskStatusText(taskData.status) }}
            </bk-tag>
          </div>
          <div class="flex items-center gap-6 text-3">
            <span>
              <span class="text-text-light">{{ t('创建时间') }}:</span>
              <span class="text-content ml-1">{{ formatTime(taskData.createdAt) }}</span>
            </span>
            <span>
              <span class="text-text-light">{{ t('完成时间') }}:</span>
              <span class="text-content ml-1">{{ taskData.finishedAt ? formatTime(taskData.finishedAt) : '-' }}</span>
            </span>
          </div>
        </div>

        <!-- DAG 画布 -->
        <div class="flex-1 min-h-0">
          <DagCanvas
            ref="canvasRef"
            :auto-render="false"
            disable-interaction
            :edges="ctx.edges.value"
            hide-ports
            :loading="taskLoading"
            :nodes="ctx.nodes.value"
            readonly
            :shape-registry="stepShapeRegistry"
            @graph-ready="handleGraphReady"
          >
            <template #toolbar="{ zoomPercent }">
              <EditorToolbar
                :canvas-ref="canvasRef"
                mode="readonly"
                :zoom-percent="zoomPercent"
              />
            </template>
          </DagCanvas>
        </div>

        <!-- 步骤详情面板 -->
      </template>
    </div>

    <!-- 步骤详情 SideSlider -->
    <bk-sideslider
      :is-show="!!selectedStep"
      :quick-close="true"
      :title="selectedStep?.name || t('步骤详情')"
      :transfer="true"
      :width="640"
      @closed="selectedStep = null"
    >
      <div
        v-if="selectedStep"
        class="p-5 flex flex-col gap-5"
      >
        <!-- Noop / IdempotentSkip 提示条 -->
        <div
          v-if="isNoopStep(selectedStep.inputParams)"
          class="flex items-center gap-2 px-3 py-2 rounded-sm bg-[#F0F5FF] border border-[#A3C5FD] text-3 text-[#3A84FF]"
        >
          <span>ℹ</span>
          <span>{{ t('此次部署仅 Hook 配置变更，宿主未实际更新') }}</span>
        </div>
        <div
          v-if="isIdempotentSkipStep(selectedStep.inputParams)"
          class="flex items-center gap-2 px-3 py-2 rounded-sm bg-[#F0F5FF] border border-[#A3C5FD] text-3 text-[#3A84FF]"
        >
          <span>ℹ</span>
          <span>{{ t('此次重试跳过外部资源删除（上一轮已成功），仅重跑 afterDelete Hook') }}</span>
        </div>
        <div
          v-if="
            isHookStep(selectedStep.stepId || selectedStep.id) && isOptionalHookFailureOutput(selectedStep.outputResult)
          "
          class="flex flex-col gap-1 px-3 py-2 rounded-sm bg-[#FFF7E6] border border-[#FFD695] text-3 text-[#FF9C01]"
        >
          <div class="flex items-center gap-2">
            <span>⚠</span>
            <span>{{ t('optional_hook_failed_hint') }}</span>
          </div>
          <div
            v-if="getOptionalHookFailureMessage(selectedStep.outputResult)"
            class="pl-6 text-xs text-content break-all font-mono"
          >
            {{ getOptionalHookFailureMessage(selectedStep.outputResult) }}
          </div>
        </div>

        <!-- 基本信息 -->
        <section>
          <h4 class="text-3.5 font-500 text-title mb-3">{{ t('基本信息') }}</h4>
          <div class="flex flex-col gap-2">
            <div class="flex items-center justify-between text-3">
              <span class="text-text-light">{{ t('步骤名称') }}</span>
              <span class="text-content">{{ selectedStep.name || '-' }}</span>
            </div>
            <div class="flex items-center justify-between text-3">
              <span class="text-text-light">{{ t('状态') }}</span>
              <bk-tag :theme="getStepStatusTheme(selectedStepDisplayStatus)">
                {{ getStepStatusText(selectedStepDisplayStatus) }}
              </bk-tag>
            </div>
            <div class="flex items-center justify-between text-3">
              <span class="text-text-light">{{ t('操作') }}</span>
              <span class="text-content">{{ selectedStep.action || '-' }}</span>
            </div>
            <div
              v-if="selectedStep.target"
              class="flex items-center justify-between text-3"
            >
              <span class="text-text-light">{{ t('目标') }}</span>
              <span class="text-content">{{ selectedStep.target.name }} ({{ selectedStep.target.type }})</span>
            </div>
            <div
              v-if="selectedStep.startedAt"
              class="flex items-center justify-between text-3"
            >
              <span class="text-text-light">{{ t('开始时间') }}</span>
              <span class="text-content">{{ formatTime(selectedStep.startedAt) }}</span>
            </div>
            <div
              v-if="selectedStep.finishedAt"
              class="flex items-center justify-between text-3"
            >
              <span class="text-text-light">{{ t('完成时间') }}</span>
              <span class="text-content">{{ formatTime(selectedStep.finishedAt) }}</span>
            </div>
          </div>
        </section>

        <!-- 执行进度（当插件输出包含 phase / message / task_url 时高亮透出） -->
        <section
          v-if="stepProgressInfo"
          data-testid="step-progress-info"
        >
          <h4 class="text-3.5 font-500 text-title mb-3">{{ t('执行进度') }}</h4>
          <div class="flex flex-col gap-2 rounded-sm border border-[#A3C5FD] bg-[#F0F5FF] p-3 text-3">
            <div
              v-if="stepProgressInfo.phase"
              class="flex items-center justify-between gap-2"
            >
              <span class="text-text-light">{{ t('当前阶段') }}</span>
              <bk-tag theme="info">{{ stepProgressInfo.phase }}</bk-tag>
            </div>
            <div
              v-if="stepProgressInfo.message"
              class="flex items-start justify-between gap-3"
            >
              <span class="shrink-0 text-text-light">{{ t('进度说明') }}</span>
              <span class="text-right text-content break-all">{{ stepProgressInfo.message }}</span>
            </div>
            <div
              v-if="stepProgressInfo.taskUrl"
              class="flex items-center justify-between gap-2"
            >
              <span class="text-text-light">{{ t('外部任务') }}</span>
              <a
                class="text-xs text-[#3A84FF] no-underline hover:underline"
                data-testid="step-progress-task-url"
                :href="stepProgressInfo.taskUrl"
                rel="noopener noreferrer"
                target="_blank"
              >
                {{ t('查看子任务详情') }}
              </a>
            </div>
          </div>
        </section>

        <!-- Hook 详情（仅 hook step 展示） -->
        <section v-if="isHookStep(selectedStep.stepId)">
          <h4 class="text-3.5 font-500 text-title mb-3">{{ t('Hook 详情') }}</h4>
          <div class="flex flex-col gap-2">
            <div
              v-if="getHookParams(selectedStep.inputParams).hook_event"
              class="flex items-center justify-between text-3"
            >
              <span class="text-text-light">{{ t('触发事件') }}</span>
              <bk-tag theme="info">
                {{
                  HOOK_EVENT_LABELS[getHookParams(selectedStep.inputParams).hook_event ?? ''] ||
                  getHookParams(selectedStep.inputParams).hook_event
                }}
              </bk-tag>
            </div>
            <div
              v-if="getHookParams(selectedStep.inputParams).name"
              class="flex items-center justify-between text-3"
            >
              <span class="text-text-light">Hook Name</span>
              <span class="text-content font-mono text-xs">{{ getHookParams(selectedStep.inputParams).name }}</span>
            </div>
            <div
              v-if="getHookParams(selectedStep.inputParams).template_ref"
              class="flex items-center justify-between text-3"
            >
              <span class="text-text-light">{{ t('模板') }}</span>
              <span class="text-content">{{ getHookParams(selectedStep.inputParams).template_ref }}</span>
            </div>
          </div>
        </section>

        <!-- row_cleanup 简洁提示 -->
        <section v-if="isRowCleanupStep(selectedStep.stepId)">
          <div
            class="flex items-center gap-2 px-3 py-2 rounded-sm bg-[#F5F7FA] border border-border text-3 text-text-light"
          >
            <span>{{ selectedStep.status === 'success' ? t('宿主记录已清理') : t('等待 afterDelete 重试') }}</span>
          </div>
        </section>

        <!-- 输入参数 -->
        <section v-if="selectedStep.inputParams.config && Object.keys(selectedStep.inputParams.config).length > 0">
          <h4 class="text-3.5 font-500 text-title mb-3">{{ t('输入参数') }}</h4>
          <div class="bg-bg rounded-sm p-3">
            <pre class="text-3 text-content m-0 whitespace-pre-wrap break-all">{{
              formatJson(selectedStep.inputParams.config)
            }}</pre>
          </div>
        </section>

        <!-- 脚本执行详情（存在 _step_result 时优先渲染） -->
        <section
          v-if="stepScriptResult"
          data-testid="step-script-result"
        >
          <div class="flex items-center justify-between gap-2 mb-3">
            <h4 class="text-3.5 font-500 text-title m-0">{{ t('脚本执行详情') }}</h4>
            <a
              v-if="isSafeHttpUrl(stepScriptResult.jobLink)"
              class="text-xs text-[#3A84FF] no-underline hover:underline"
              data-testid="step-script-job-link"
              :href="stepScriptResult.jobLink"
              rel="noopener noreferrer"
              target="_blank"
            >
              {{ t('查看蓝鲸 JOB 作业') }}
            </a>
          </div>
          <div class="mb-3 px-3 py-2 rounded-sm bg-[#F5F7FA] border border-border text-xs flex flex-wrap gap-4">
            <span>
              <span class="text-text-light">{{ t('配置集') }}:</span>
              <span class="text-content ml-1">
                {{ stepScriptResult.configset }}
                <template v-if="stepScriptResult.configsetVersion">
                  (v{{ stepScriptResult.configsetVersion }})
                </template>
              </span>
            </span>
            <span>
              <span class="text-text-light">{{ t('脚本文件') }}:</span>
              <span class="text-content ml-1 font-mono">{{ stepScriptResult.file }}</span>
            </span>
          </div>
          <div class="flex flex-col gap-3">
            <div
              v-for="host in stepScriptResult.hosts"
              :key="host.ip"
              class="border border-border rounded-sm overflow-hidden"
            >
              <div class="flex items-center justify-between px-3 py-1.5 bg-[#FAFBFD] border-b border-border text-xs">
                <span class="font-mono text-content">
                  {{ host.ip }}<template v-if="host.name"> ({{ host.name }})</template>
                </span>
                <bk-tag
                  v-if="host.exitCode !== undefined"
                  :theme="host.exitCode === 0 ? 'success' : 'danger'"
                >
                  exit {{ host.exitCode }}
                </bk-tag>
              </div>
              <pre
                class="m-0 p-3 max-h-[220px] overflow-auto bg-bg text-xs font-mono text-content whitespace-pre-wrap break-all"
                >{{ host.logTail || t('无输出') }}</pre
              >
            </div>
          </div>
        </section>

        <!-- 输出结果 -->
        <section v-if="selectedStep.outputResult && Object.keys(selectedStep.outputResult).length > 0">
          <h4 class="text-3.5 font-500 text-title mb-3">{{ t('输出结果') }}</h4>
          <div class="bg-bg rounded-sm p-3">
            <pre class="text-3 text-content m-0 whitespace-pre-wrap break-all">{{
              formatJson(selectedStep.outputResult)
            }}</pre>
          </div>
        </section>

        <!-- 失败信息 -->
        <section v-if="selectedStep.status === 'failed' && selectedStep.error">
          <h4 class="text-3.5 font-500 text-title mb-3">{{ t('失败信息') }}</h4>
          <div class="flex flex-col gap-2 text-3 bg-[#FFF5F5] border border-[#FDE8E8] rounded-sm p-3 break-all">
            <span class="text-danger">{{ selectedStep.error.message || '-' }}</span>
          </div>
        </section>
      </div>
    </bk-sideslider>
  </bk-dialog>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, provide, ref, watch } from 'vue';

  import { useI18n } from 'vue-i18n';

  import {
    getEffectiveStepDisplayStatus,
    getHookParams,
    getOptionalHookFailureMessage,
    HOOK_EVENT_LABELS,
    isHookStep,
    isIdempotentSkipStep,
    isNoopStep,
    isOptionalHookFailureOutput,
    isRowCleanupStep,
  } from '../stepUtils';
  import { mapStepsToDag } from '../taskStepAdapter';
  import AuditStepNode from './AuditStepNode.vue';
  import { GetTask } from '@/api/taskservice/api';
  import { Task, TaskStep } from '@/api/taskservice/types';
  import { createDagEditorContext, DAG_EDITOR_KEY } from '@/components/dag-editor/composables/context';
  import { useDagGraph } from '@/components/dag-editor/composables/useDagGraph';
  import DagCanvas from '@/components/dag-editor/DagCanvas.vue';
  import EditorToolbar from '@/components/dag-editor/editor/EditorToolbar.vue';
  import { usePolling } from '@/composables/usePolling';
  import { formatJson } from '@/utils/common';
  import { formatTime } from '@/utils/time';
  import { isSafeHttpUrl, parseStepScriptResult } from '@/views/environment/components/customActions';

  import type { DagCanvasExposed, ShapeRegistryItem } from '@/components/dag-editor/types';

  const props = defineProps<{
    isShow: boolean;
    taskId: string;
  }>();

  const emit = defineEmits<{
    (e: 'update:isShow', value: boolean): void;
  }>();

  const { t } = useI18n();

  const isVisible = computed({
    get: () => props.isShow,
    set: (val: boolean) => emit('update:isShow', val),
  });

  const taskLoading = ref(false);
  const taskData = ref<null | Task>(null);
  const taskSteps = ref<TaskStep[]>([]);
  const selectedStep = ref<null | TaskStep>(null);

  const selectedStepDisplayStatus = computed(() =>
    selectedStep.value ? getEffectiveStepDisplayStatus(selectedStep.value) : '',
  );
  const stepScriptResult = computed(() =>
    parseStepScriptResult(selectedStep.value?.outputResult as Record<string, unknown> | undefined),
  );
  const stepProgressInfo = computed(() => {
    const raw = selectedStep.value?.outputResult as Record<string, unknown> | undefined;
    if (!raw || typeof raw !== 'object') return null;
    const nested = (raw.outputValues ?? raw.output_values) as Record<string, unknown> | undefined;
    const source = nested && typeof nested === 'object' ? { ...nested, ...raw } : raw;
    const statusObj =
      source.status && typeof source.status === 'object' ? (source.status as Record<string, unknown>) : null;
    const phase =
      typeof statusObj?.phase === 'string' && statusObj.phase.trim()
        ? statusObj.phase.trim()
        : typeof source.phase === 'string'
          ? source.phase.trim()
          : '';
    const message =
      typeof statusObj?.message === 'string' && statusObj.message.trim()
        ? statusObj.message.trim()
        : typeof source.message === 'string'
          ? source.message.trim()
          : '';
    let rawUrl =
      typeof source.task_url === 'string'
        ? source.task_url.trim()
        : typeof source.taskUrl === 'string'
          ? source.taskUrl.trim()
          : '';
    if (!rawUrl) {
      const list = Array.isArray(source.hosts) ? source.hosts : Array.isArray(source.instances) ? source.instances : [];
      for (const item of list) {
        if (!item || typeof item !== 'object') continue;
        const rec = item as Record<string, unknown>;
        const candidate =
          typeof rec.task_url === 'string'
            ? rec.task_url.trim()
            : typeof rec.taskUrl === 'string'
              ? rec.taskUrl.trim()
              : '';
        if (candidate) {
          rawUrl = candidate;
          break;
        }
      }
    }
    const taskUrl = rawUrl && isSafeHttpUrl(rawUrl) ? rawUrl : '';
    if (!phase && !message && !taskUrl) return null;
    return { phase, message, taskUrl };
  });

  // ─── Shape 注册 ───

  const stepShapeRegistry: ShapeRegistryItem[] = [
    { shape: 'audit-step-node', component: AuditStepNode, width: 200, height: 76 },
  ];

  // ─── DagEditorContext & useDagGraph ───

  const isReadOnlyRef = ref(true);
  const spaceIdRef = ref('');
  const environmentIdRef = ref('');

  const ctx = createDagEditorContext(spaceIdRef, environmentIdRef, isReadOnlyRef);
  provide(DAG_EDITOR_KEY, ctx);

  const dagGraph = useDagGraph(ctx);

  // ─── 画布实例 & 步骤数据转换 ───

  const canvasRef = ref<InstanceType<typeof DagCanvas> | null>(null);

  /** 将步骤数据映射为 DAG 节点/边 */
  const updateDagData = async (silent = false) => {
    if (taskSteps.value.length === 0) {
      ctx.nodes.value = [];
      ctx.edges.value = [];
      return;
    }
    const result = await mapStepsToDag(taskSteps.value);
    ctx.nodes.value = result.nodes;
    ctx.edges.value = result.edges;
    if (ctx.canvas.value) {
      if (silent) {
        dagGraph.patchGraph();
      } else {
        dagGraph.renderGraph();
        dagGraph.resetViewport();
      }
    }
  };

  // 步骤数据变化时重新计算 DAG（由 fetchTaskDetail 手动触发）

  // ─── 画布事件 ───

  const handleGraphReady = () => {
    if (!canvasRef.value) return;
    dagGraph.handleGraphReady(canvasRef.value as unknown as DagCanvasExposed);
    // 画布就绪后，如果已有数据则渲染
    if (ctx.nodes.value.length > 0) {
      dagGraph.renderGraph();
      dagGraph.resetViewport();
    }
  };

  /** 画布节点双击 → 映射回步骤 */
  const handleNodeClick = (nodeId: string) => {
    const step = taskSteps.value.find(s => (s.stepId || s.id) === nodeId);
    if (step) handleStepClick(step);
  };

  ctx.on('node:dblclick', handleNodeClick);

  onBeforeUnmount(() => {
    ctx.off('node:dblclick', handleNodeClick);
  });

  // 弹窗打开时加载任务数据
  watch(
    () => props.isShow,
    async show => {
      if (show && props.taskId) {
        await fetchTaskDetail();
      } else if (!show) {
        taskData.value = null;
        taskSteps.value = [];
        selectedStep.value = null;
      }
    },
  );

  const isTaskRunning = computed(() => {
    const s = taskData.value?.status;
    return s === 'running' || s === 'pending';
  });

  const fetchTaskDetail = async (options?: { silent?: boolean }) => {
    if (!props.taskId) return;
    if (!options?.silent) {
      taskLoading.value = true;
    }
    try {
      const resp = await GetTask({ taskId: props.taskId, includeSteps: true });
      taskData.value = (resp.task ?? null) as null | Task;
      taskSteps.value = ((resp.steps ?? []) as TaskStep[]).sort((a, b) => (a.sequence ?? 0) - (b.sequence ?? 0));
      if (selectedStep.value) {
        const refreshed = taskSteps.value.find(
          s => (s.stepId || s.id) === (selectedStep.value?.stepId || selectedStep.value?.id),
        );
        if (refreshed) selectedStep.value = refreshed;
      } else if (taskSteps.value.length === 1) {
        selectedStep.value = taskSteps.value[0];
      }
      await updateDagData(options?.silent ?? false);
    } catch (e) {
      console.error('获取任务详情失败:', e);
    } finally {
      if (!options?.silent) {
        taskLoading.value = false;
      }
    }
  };

  // 任务未完成时轮询刷新
  usePolling(async () => await fetchTaskDetail({ silent: true }), {
    enabled: computed(() => props.isShow && isTaskRunning.value),
    interval: 5000,
  });

  const handleClose = () => {
    isVisible.value = false;
  };

  const handleStepClick = (step: TaskStep) => {
    selectedStep.value = selectedStep.value?.stepId === step.stepId ? null : step;
  };

  // 任务状态
  const getTaskStatusTheme = (status?: string): string => {
    const map: Record<string, string> = {
      success: 'success',
      failed: 'danger',
      running: 'warning',
      pending: 'warning',
    };
    return map[status || ''] ?? '';
  };

  const getTaskStatusText = (status?: string): string => {
    const map: Record<string, string> = {
      success: t('成功'),
      failed: t('失败'),
      running: t('执行中'),
      pending: t('排队中'),
      paused: t('已暂停'),
      init: t('未开始'),
      cancelled: t('已取消'),
      canceled: t('已取消'),
    };
    return map[status || ''] || status || '-';
  };

  // 步骤状态
  const getStepStatusTheme = (status?: string): string => {
    const map: Record<string, string> = {
      success: 'success',
      warning: 'warning',
      failed: 'danger',
      running: 'warning',
      pending: 'warning',
      init: '',
    };
    return map[status || ''] ?? '';
  };

  const getStepStatusText = (status?: string): string => {
    const map: Record<string, string> = {
      success: t('成功'),
      warning: t('告警'),
      failed: t('失败'),
      running: t('执行中'),
      pending: t('排队中'),
      init: t('未开始'),
      skipped: t('已跳过'),
    };
    return map[status || ''] || status || '-';
  };
</script>
