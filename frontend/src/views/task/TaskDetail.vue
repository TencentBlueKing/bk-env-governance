<template>
  <div
    v-bkloading="{ loading: taskLoading }"
    class="px-5 py-4 flex flex-col gap-3 h-[calc(100%-52px)] min-h-0 min-w-0 text-[12px]"
  >
    <!-- 页头 -->
    <div class="flex flex-wrap items-center justify-between gap-3 min-h-[40px] shrink-0">
      <div class="flex flex-wrap items-center gap-2.5 min-w-0 max-w-full">
        <h1 class="text-[17px] font-semibold text-title m-0 leading-[1.3] break-all min-w-0">
          {{ taskData?.name || taskData?.type || t('任务详情') }}
        </h1>
        <span
          v-if="displayTaskId"
          class="inline-flex items-center px-1.5 py-0.5 rounded-[2px] bg-[#f0f1f5] text-[#63656e] font-mono text-[11px]"
          data-testid="task-detail-id"
        >
          {{ displayTaskId }}
        </span>
        <bk-tag
          v-if="taskData"
          data-testid="task-status-tag"
          :theme="getTaskStatusTheme(taskData.status)"
        >
          {{ getTaskStatusText(taskData.status) }}
        </bk-tag>
        <span
          v-if="isTaskRunning"
          class="text-[12px] text-[#979ba5]"
          data-testid="task-polling-hint"
        >
          {{ t('任务执行中，每 5 秒自动刷新') }}
        </span>
      </div>
      <div class="flex flex-wrap items-center gap-2 shrink-0">
        <bk-button
          v-if="canRetry"
          data-testid="retry-task-btn"
          :loading="retrying"
          theme="primary"
          @click="handleRetryTask"
        >
          {{ t('重试任务') }}
        </bk-button>
        <bk-button
          data-testid="refresh-task-btn"
          :disabled="taskLoading || !taskId"
          @click="fetchTaskDetail()"
        >
          {{ t('刷新') }}
        </bk-button>
        <bk-button
          v-if="spaceId && targetEnvId"
          data-testid="back-env-btn"
          @click="handleBackToEnv"
        >
          {{ t('返回环境详情') }}
        </bk-button>
      </div>
    </div>

    <!-- 错误态 -->
    <div
      v-if="loadError"
      class="gov-panel p-6 flex flex-col items-center justify-center gap-3 flex-1 min-h-0"
      data-testid="task-detail-error"
      role="alert"
    >
      <div class="text-[13px] text-danger break-all text-center">{{ loadError }}</div>
      <bk-button
        data-testid="reload-task-btn"
        theme="primary"
        @click="fetchTaskDetail()"
      >
        {{ t('重试') }}
      </bk-button>
    </div>

    <!-- 空态（未找到任务） -->
    <div
      v-else-if="!taskLoading && !taskData"
      class="gov-panel p-8 flex flex-col items-center justify-center gap-3 flex-1 min-h-0 text-[#979ba5]"
      data-testid="task-detail-empty"
    >
      <span>{{ t('未找到该任务') }}</span>
      <bk-button
        v-if="spaceId && targetEnvId"
        @click="handleBackToEnv"
      >
        {{ t('返回环境详情') }}
      </bk-button>
    </div>

    <!-- 任务详情主体 -->
    <template v-else-if="taskData">
      <!-- 基本元信息 -->
      <section class="gov-panel px-4 py-3 shrink-0 flex flex-col gap-3">
        <dl class="grid grid-cols-2 md:grid-cols-3 lg:grid-cols-6 gap-3 m-0">
          <div>
            <dt class="text-[12px] text-[#979ba5]">{{ t('任务类型') }}</dt>
            <dd class="m-0 mt-0.5 font-mono text-[12px] text-[#313238] break-all">
              {{ taskData.type || '-' }}
            </dd>
          </div>
          <div>
            <dt class="text-[12px] text-[#979ba5]">{{ t('触发来源') }}</dt>
            <dd class="m-0 mt-0.5 text-[12px] text-[#313238]">
              {{ taskData.trigger?.source || taskData.trigger?.type || '-' }}
            </dd>
          </div>
          <div>
            <dt class="text-[12px] text-[#979ba5]">{{ t('创建人') }}</dt>
            <dd class="m-0 mt-0.5 text-[12px] text-[#313238]">
              {{ taskData.createdBy || taskData.trigger?.triggeredBy || '-' }}
            </dd>
          </div>
          <div>
            <dt class="text-[12px] text-[#979ba5]">{{ t('创建时间') }}</dt>
            <dd class="m-0 mt-0.5 font-mono text-[12px] text-[#313238]">
              {{ formatTime(taskData.createdAt) }}
            </dd>
          </div>
          <div>
            <dt class="text-[12px] text-[#979ba5]">{{ t('完成时间') }}</dt>
            <dd class="m-0 mt-0.5 font-mono text-[12px] text-[#313238]">
              {{ taskData.finishedAt ? formatTime(taskData.finishedAt) : '-' }}
            </dd>
          </div>
          <div>
            <dt class="text-[12px] text-[#979ba5]">{{ t('执行进度') }}</dt>
            <dd class="m-0 mt-0.5 font-mono text-[12px] text-[#313238]">
              {{ progressText }}
            </dd>
          </div>
        </dl>

        <!-- 任务级错误摘要 -->
        <div
          v-if="taskData.error?.message"
          class="px-3 py-2 rounded-sm bg-[#FFF5F5] border border-[#FDE8E8] text-danger text-[12px] break-all"
          data-testid="task-error-banner"
        >
          {{ taskData.error.message }}
        </div>
      </section>

      <!-- 步骤列表 + DAG 画布 -->
      <div
        v-if="taskSteps.length > 0"
        class="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-[320px_minmax(0,1fr)] gap-3"
      >
        <!-- 左侧步骤列表 -->
        <section class="gov-panel flex flex-col min-h-0 overflow-hidden">
          <div class="px-3.5 py-2.5 border-b border-[#eaebf0] flex items-center justify-between gap-2 shrink-0">
            <span class="text-[13px] font-semibold text-[#313238]"> {{ t('执行步骤') }} ({{ taskSteps.length }}) </span>
          </div>
          <div class="overflow-y-auto flex-1">
            <button
              v-for="(step, idx) in taskSteps"
              :key="step.stepId || step.id || idx"
              :aria-selected="isStepSelected(step)"
              class="step-list-item"
              :data-testid="`step-item-${step.stepId || step.id || idx}`"
              type="button"
              @click="handleStepSelect(step)"
            >
              <div class="flex items-center justify-between gap-2">
                <span class="text-[#313238] font-medium truncate">
                  <span class="font-mono text-[#979ba5] mr-1">#{{ step.sequence ?? idx + 1 }}</span>
                  {{ step.name || step.stepId || '-' }}
                </span>
                <bk-tag :theme="getStepStatusTheme(getEffectiveStepDisplayStatus(step))">
                  {{ getStepStatusText(getEffectiveStepDisplayStatus(step)) }}
                </bk-tag>
              </div>
              <div class="flex items-center justify-between gap-2 text-[11px] text-[#979ba5]">
                <span class="truncate">{{ step.action || '-' }}</span>
                <span
                  v-if="step.durationMs"
                  class="font-mono shrink-0"
                >
                  {{ formatDuration(step.durationMs) }}
                </span>
              </div>
              <div
                v-if="step.error?.message"
                class="text-[11px] text-danger truncate"
              >
                {{ step.error.message }}
              </div>
            </button>
          </div>
        </section>

        <!-- 右侧 DAG 画布 -->
        <section class="gov-panel flex flex-col min-h-[360px] overflow-hidden">
          <div class="px-3.5 py-2 border-b border-[#eaebf0] flex items-center justify-between gap-2 shrink-0">
            <span class="text-[13px] font-semibold text-[#313238]">{{ t('任务步骤详情') }}</span>
            <span class="text-[11px] text-[#979ba5]">{{ t('双击节点或点击左侧步骤查看详细日志') }}</span>
          </div>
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
        </section>
      </div>

      <!-- 无步骤空态 -->
      <section
        v-else
        class="gov-panel flex-1 min-h-0 flex items-center justify-center text-[#979ba5] p-6"
        data-testid="task-steps-empty"
      >
        {{ t('暂无步骤记录') }}
      </section>
    </template>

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
        <!-- Noop / IdempotentSkip / OptionalHookFailure 提示条 -->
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
            <div
              v-if="selectedStep.durationMs"
              class="flex items-center justify-between text-3"
            >
              <span class="text-text-light">{{ t('耗时') }}</span>
              <span class="text-content font-mono">{{ formatDuration(selectedStep.durationMs) }}</span>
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
        <section v-if="selectedStep.inputParams?.config && Object.keys(selectedStep.inputParams.config).length > 0">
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

        <!-- 执行日志 -->
        <section
          v-if="selectedStepLogs.length > 0"
          data-testid="step-logs-section"
        >
          <h4 class="text-3.5 font-500 text-title mb-3">{{ t('执行日志') }}</h4>
          <pre class="step-log-block m-0">{{ selectedStepLogs.join('\n') }}</pre>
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
            <pre
              v-if="selectedStep.error.stackTrace"
              class="m-0 text-xs font-mono text-content whitespace-pre-wrap break-all"
              >{{ selectedStep.error.stackTrace }}</pre
            >
          </div>
        </section>
      </div>
    </bk-sideslider>
  </div>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, provide, ref, watch } from 'vue';

  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';

  import { GetTask, RetryTask } from '@/api/taskservice/api';
  import { createDagEditorContext, DAG_EDITOR_KEY } from '@/components/dag-editor/composables/context';
  import { useDagGraph } from '@/components/dag-editor/composables/useDagGraph';
  import DagCanvas from '@/components/dag-editor/DagCanvas.vue';
  import EditorToolbar from '@/components/dag-editor/editor/EditorToolbar.vue';
  import { usePolling } from '@/composables/usePolling';
  import { routePaths } from '@/router/constants';
  import { formatJson } from '@/utils/common';
  import { formatTime } from '@/utils/time';
  import AuditStepNode from '@/views/audit/components/AuditStepNode.vue';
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
  } from '@/views/audit/stepUtils';
  import { mapStepsToDag } from '@/views/audit/taskStepAdapter';
  import { isSafeHttpUrl, parseStepScriptResult } from '@/views/environment/components/customActions';

  import type { Task, TaskStep } from '@/api/taskservice/types';
  import type { DagCanvasExposed, ShapeRegistryItem } from '@/components/dag-editor/types';

  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();

  const spaceId = computed(() => (typeof route.params.spaceId === 'string' ? route.params.spaceId : ''));
  const envId = computed(() => (typeof route.params.envId === 'string' ? route.params.envId : ''));
  const taskId = computed(() => (typeof route.params.taskId === 'string' ? route.params.taskId : ''));

  const taskLoading = ref(false);
  const retrying = ref(false);
  const loadError = ref('');
  const taskData = ref<null | Task>(null);
  const taskSteps = ref<TaskStep[]>([]);
  const selectedStep = ref<null | TaskStep>(null);

  const displayTaskId = computed(() => taskData.value?.taskId || taskData.value?.id || taskId.value);

  const targetEnvId = computed(() => {
    if (envId.value) return envId.value;
    const task = taskData.value;
    if (!task) return '';
    return String(
      task.labels?.environment_id ||
        task.labels?.environmentId ||
        task.inputParams?.environmentId ||
        task.inputParams?.environment_id ||
        '',
    );
  });

  const isTaskRunning = computed(() => {
    const s = String(taskData.value?.status || '').toLowerCase();
    return ['in_progress', 'init', 'pending', 'running', 'starting'].includes(s);
  });

  const canRetry = computed(() => {
    const s = String(taskData.value?.status || '').toLowerCase();
    return ['canceled', 'cancelled', 'error', 'failed'].includes(s);
  });

  const progressText = computed(() => {
    const p = taskData.value?.progress;
    if (p && typeof p.totalSteps === 'number' && p.totalSteps > 0) {
      return `${p.completedSteps ?? 0} / ${p.totalSteps}`;
    }
    if (taskSteps.value.length > 0) {
      const done = taskSteps.value.filter(step => ['skipped', 'success'].includes(step.status || '')).length;
      return `${done} / ${taskSteps.value.length}`;
    }
    return '-';
  });

  const selectedStepDisplayStatus = computed(() =>
    selectedStep.value ? getEffectiveStepDisplayStatus(selectedStep.value) : '',
  );

  const stepScriptResult = computed(() => {
    const output = selectedStep.value?.outputResult as Record<string, unknown> | undefined;
    return parseStepScriptResult(output) ?? parseStepScriptResult({ _step_result: output?.last_custom_action });
  });

  const selectedStepLogs = computed(() => {
    const logs = selectedStep.value?.logs ?? [];
    return logs
      .map(entry => {
        const timePart = entry.timestamp ? `[${formatTime(entry.timestamp)}] ` : '';
        const levelPart = entry.level ? `[${entry.level}] ` : '';
        return `${timePart}${levelPart}${entry.message || ''}`.trim();
      })
      .filter(Boolean);
  });

  // ─── Shape 注册 & DAG 画布 ───

  const stepShapeRegistry: ShapeRegistryItem[] = [
    { shape: 'audit-step-node', component: AuditStepNode, width: 200, height: 76 },
  ];

  const isReadOnlyRef = ref(true);
  const ctx = createDagEditorContext(spaceId, envId, isReadOnlyRef);
  provide(DAG_EDITOR_KEY, ctx);

  const dagGraph = useDagGraph(ctx);
  const canvasRef = ref<InstanceType<typeof DagCanvas> | null>(null);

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

  const handleGraphReady = () => {
    if (!canvasRef.value) return;
    dagGraph.handleGraphReady(canvasRef.value as unknown as DagCanvasExposed);
    if (ctx.nodes.value.length > 0) {
      dagGraph.renderGraph();
      dagGraph.resetViewport();
    }
  };

  const getStepKey = (step: TaskStep) => step.stepId || step.id || '';

  const isStepSelected = (step: TaskStep) => {
    if (!selectedStep.value) return false;
    return getStepKey(selectedStep.value) === getStepKey(step);
  };

  const handleStepSelect = (step: TaskStep) => {
    selectedStep.value = isStepSelected(step) ? null : step;
  };

  const handleNodeDblClick = (nodeId: string) => {
    const step = taskSteps.value.find(s => getStepKey(s) === nodeId);
    if (step) handleStepSelect(step);
  };

  ctx.on('node:dblclick', handleNodeDblClick);

  onBeforeUnmount(() => {
    ctx.off('node:dblclick', handleNodeDblClick);
  });

  // ─── 数据拉取与轮询 ───

  let requestSeq = 0;

  const fetchTaskDetail = async (options?: { silent?: boolean }) => {
    const currentTaskId = taskId.value;
    if (!currentTaskId) {
      taskData.value = null;
      taskSteps.value = [];
      selectedStep.value = null;
      loadError.value = '';
      ctx.nodes.value = [];
      ctx.edges.value = [];
      return;
    }

    const seq = ++requestSeq;
    if (!options?.silent) {
      taskLoading.value = true;
      loadError.value = '';
    }

    try {
      const resp = await GetTask({ taskId: currentTaskId, includeSteps: true });
      if (seq !== requestSeq) return;

      taskData.value = (resp.task ?? null) as null | Task;
      taskSteps.value = ((resp.steps ?? []) as TaskStep[]).sort((a, b) => (a.sequence ?? 0) - (b.sequence ?? 0));

      if (selectedStep.value) {
        const currentKey = getStepKey(selectedStep.value);
        const refreshed = taskSteps.value.find(s => getStepKey(s) === currentKey);
        selectedStep.value = refreshed ?? null;
      } else if (taskSteps.value.length === 1) {
        selectedStep.value = taskSteps.value[0];
      }

      await updateDagData(options?.silent ?? false);
    } catch (e) {
      if (seq !== requestSeq) return;
      console.error('获取任务详情失败:', e);
      if (!options?.silent) {
        const errMsg = e instanceof Error ? e.message : '';
        loadError.value = errMsg ? `${t('获取任务详情失败')}: ${errMsg}` : t('获取任务详情失败');
      }
    } finally {
      if (seq === requestSeq && !options?.silent) {
        taskLoading.value = false;
      }
    }
  };

  watch(
    taskId,
    () => {
      taskData.value = null;
      taskSteps.value = [];
      selectedStep.value = null;
      loadError.value = '';
      ctx.nodes.value = [];
      ctx.edges.value = [];
      void fetchTaskDetail();
    },
    { immediate: true },
  );

  usePolling(async () => await fetchTaskDetail({ silent: true }), {
    enabled: computed(() => Boolean(taskId.value) && isTaskRunning.value),
    interval: 5000,
  });

  // ─── 交互操作 ───

  const handleRetryTask = async () => {
    const id = taskData.value?.taskId || taskId.value;
    if (!id) return;
    retrying.value = true;
    try {
      const resp = await RetryTask({ taskId: id });
      const nextId = resp?.newTaskId || id;
      Message({ theme: 'success', message: t('已提交重试任务 {id}', { id: nextId }) });
      if (nextId !== taskId.value && spaceId.value && targetEnvId.value) {
        await router.push(routePaths.taskDetail(spaceId.value, targetEnvId.value, nextId));
      } else {
        await fetchTaskDetail();
      }
    } catch (e) {
      console.error('重试任务失败:', e);
      Message({ theme: 'error', message: t('重试任务失败') });
    } finally {
      retrying.value = false;
    }
  };

  const handleBackToEnv = () => {
    if (!spaceId.value || !targetEnvId.value) return;
    router.push(routePaths.envDetail(spaceId.value, targetEnvId.value));
  };

  // ─── 状态与时间格式化 ───

  const formatDuration = (durationMs: number): string => {
    if (durationMs < 1000) return `${durationMs}ms`;
    const seconds = durationMs / 1000;
    if (seconds < 60) return `${seconds.toFixed(1)}s`;
    const minutes = Math.floor(seconds / 60);
    const remainSeconds = Math.round(seconds % 60);
    return `${minutes}m ${remainSeconds}s`;
  };

  const getTaskStatusTheme = (status?: string): string => {
    const map: Record<string, string> = {
      success: 'success',
      succeeded: 'success',
      completed: 'success',
      failed: 'danger',
      error: 'danger',
      running: 'warning',
      pending: 'warning',
      in_progress: 'warning',
    };
    return map[String(status || '').toLowerCase()] ?? '';
  };

  const getTaskStatusText = (status?: string): string => {
    const map: Record<string, string> = {
      success: t('成功'),
      succeeded: t('成功'),
      completed: t('成功'),
      failed: t('失败'),
      error: t('失败'),
      running: t('执行中'),
      in_progress: t('执行中'),
      pending: t('排队中'),
      paused: t('已暂停'),
      init: t('未开始'),
      cancelled: t('已取消'),
      canceled: t('已取消'),
    };
    return map[String(status || '').toLowerCase()] || status || '-';
  };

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

<style scoped>
  .step-list-item {
    width: 100%;
    padding: 10px 14px;
    border: 0;
    border-bottom: 1px solid #eaebf0;
    background: #ffffff;
    text-align: left;
    display: flex;
    flex-direction: column;
    gap: 4px;
    cursor: pointer;
  }
  .step-list-item:hover {
    background: #f5f7fa;
  }
  .step-list-item[aria-selected='true'] {
    background: #f0f5ff;
    box-shadow: inset 3px 0 0 #3a84ff;
  }
  .step-log-block {
    background: #1b2432;
    color: #d6e2f0;
    padding: 12px;
    border-radius: 2px;
    font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
    font-size: 12px;
    line-height: 1.55;
    max-height: 280px;
    overflow: auto;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
