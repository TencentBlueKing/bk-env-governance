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
      :title="selectedStep?.name || t('步骤详情')"
      :width="640"
      @closed="selectedStep = null"
    >
      <div
        v-if="selectedStep"
        class="p-5 flex flex-col gap-5"
      >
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
              <bk-tag :theme="getStepStatusTheme(selectedStep.status)">
                {{ getStepStatusText(selectedStep.status) }}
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

        <!-- 输入参数 -->
        <section v-if="selectedStep.inputParams.config && Object.keys(selectedStep.inputParams.config).length > 0">
          <h4 class="text-3.5 font-500 text-title mb-3">{{ t('输入参数') }}</h4>
          <div class="bg-bg rounded-sm p-3">
            <pre class="text-3 text-content m-0 whitespace-pre-wrap break-all">{{
              formatJson(selectedStep.inputParams.config)
            }}</pre>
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

  // ─── Shape 注册 ───

  const stepShapeRegistry: ShapeRegistryItem[] = [
    { shape: 'audit-step-node', component: AuditStepNode, width: 200, height: 70 },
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
      failed: t('失败'),
      running: t('执行中'),
      pending: t('排队中'),
      init: t('未开始'),
      skipped: t('已跳过'),
    };
    return map[status || ''] || status || '-';
  };
</script>
