<template>
  <div
    v-bkloading="{ loading }"
    class="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-[360px_minmax(0,1fr)] gap-3 items-start"
  >
    <!-- 左侧任务列表 -->
    <section class="gov-panel flex flex-col max-h-full overflow-hidden">
      <div class="p-2.5 border-b border-[#eaebf0] shrink-0">
        <div
          class="wb-segment"
          role="group"
        >
          <button
            v-for="s in ['全部', '执行中', '失败', '已完成']"
            :key="s"
            :aria-pressed="statusFilter === s"
            class="wb-segment-btn"
            type="button"
            @click="statusFilter = s"
          >
            {{ s }}
          </button>
        </div>
      </div>

      <div class="overflow-y-auto flex-1">
        <div
          v-if="!filteredTasks.length"
          class="p-6 text-center text-[#979ba5]"
        >
          {{ t('当前筛选下无任务。') }}
        </div>
        <button
          v-for="task in filteredTasks"
          :key="task.taskId"
          :aria-selected="selectedTaskId === task.taskId"
          class="wb-list-item"
          type="button"
          @click="selectTask(task.taskId || '')"
        >
          <div class="flex items-center justify-between gap-2">
            <strong class="text-[#313238] truncate">{{ task.name || task.type || task.taskId }}</strong>
            <WorkbenchStatusBadge :label="mapTaskStatus(task.status)" />
          </div>
          <div class="text-[11px] text-[#979ba5] font-mono truncate">
            {{ task.taskId }}
          </div>
          <div class="text-[11px] text-[#979ba5]">
            {{ task.trigger?.source || t('页面') }} · {{ task.createdBy || '-' }} ·
            <span class="font-mono">{{ task.createdAt ? formatTime(task.createdAt) : '-' }}</span>
          </div>
        </button>
      </div>
    </section>

    <!-- 右侧任务详情与步骤 -->
    <section class="gov-panel flex flex-col max-h-full overflow-hidden">
      <template v-if="selectedTask">
        <div class="px-4 py-3 border-b border-[#eaebf0] flex items-center justify-between gap-3 flex-wrap shrink-0">
          <h2 class="text-[14px] font-semibold text-[#313238] m-0">
            {{ selectedTask.name || selectedTask.type || '-' }}
            <span class="font-mono text-[12px] text-[#979ba5] font-normal ml-1.5">{{ selectedTask.taskId }}</span>
          </h2>
          <div class="flex items-center gap-2">
            <bk-button
              v-if="mapTaskStatus(selectedTask.status) === '失败'"
              :loading="retrying"
              size="small"
              theme="primary"
              @click="handleRetry(selectedTask.taskId || '')"
            >
              {{ t('重试任务') }}
            </bk-button>
            <bk-button
              v-if="targetEnvId"
              size="small"
              @click="router.push(routePaths.envDetail(spaceId, targetEnvId))"
            >
              {{ t('查看目标环境') }}
            </bk-button>
          </div>
        </div>

        <div class="p-4 flex flex-col gap-4 overflow-y-auto">
          <dl class="grid grid-cols-2 sm:grid-cols-4 gap-3 m-0">
            <div>
              <dt class="text-[12px] text-[#979ba5]">{{ t('任务类型') }}</dt>
              <dd class="m-0 mt-0.5 font-mono text-[12px] text-[#313238]">{{ selectedTask.type || '-' }}</dd>
            </div>
            <div>
              <dt class="text-[12px] text-[#979ba5]">{{ t('操作入口') }}</dt>
              <dd class="m-0 mt-0.5">
                <span class="px-1.5 py-0.5 rounded-[2px] bg-[#f0f1f5] text-[#63656e] text-[11px]">
                  {{ selectedTask.trigger?.source || t('页面') }}
                </span>
              </dd>
            </div>
            <div>
              <dt class="text-[12px] text-[#979ba5]">{{ t('状态') }}</dt>
              <dd class="m-0 mt-0.5">
                <WorkbenchStatusBadge :label="mapTaskStatus(selectedTask.status)" />
              </dd>
            </div>
            <div>
              <dt class="text-[12px] text-[#979ba5]">{{ t('提交人 / 时间') }}</dt>
              <dd class="m-0 mt-0.5 text-[12px] text-[#313238]">
                {{ selectedTask.createdBy || '-' }} ·
                <span class="font-mono text-[#979ba5]">{{
                  selectedTask.createdAt ? formatTime(selectedTask.createdAt) : '-'
                }}</span>
              </dd>
            </div>
          </dl>

          <!-- 执行步骤 -->
          <div>
            <div class="text-[12px] font-semibold text-[#313238] mb-1.5">{{ t('执行步骤') }}</div>
            <div class="border border-[#dcdee5] rounded-[2px] overflow-x-auto">
              <table class="wb-step-table">
                <thead>
                  <tr>
                    <th>#</th>
                    <th>{{ t('步骤名称') }}</th>
                    <th>{{ t('状态') }}</th>
                    <th>{{ t('节点输出') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-if="!selectedSteps.length">
                    <td
                      class="text-center py-4 text-[#979ba5]"
                      colspan="4"
                    >
                      {{ detailLoading ? t('加载步骤中...') : t('暂无步骤记录') }}
                    </td>
                  </tr>
                  <tr
                    v-for="(step, idx) in selectedSteps"
                    :key="step.stepId || idx"
                  >
                    <td class="font-mono">{{ idx + 1 }}</td>
                    <td class="text-[#313238]">{{ step.name || step.stepId || '-' }}</td>
                    <td>
                      <WorkbenchStatusBadge :label="mapTaskStatus(step.status)" />
                    </td>
                    <td class="text-[12px] text-[#63656e]">
                      {{ step.error?.message || step.status || '-' }}
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>

          <!-- 任务执行日志与结果 -->
          <div>
            <div class="text-[12px] font-semibold text-[#313238] mb-1.5">{{ t('任务执行日志与结果') }}</div>
            <div class="wb-code-block">{{ taskLogSummary }}</div>
          </div>
        </div>
      </template>

      <div
        v-else
        class="p-6 text-[#979ba5]"
      >
        {{ t('请选择左侧任务查看步骤与输出日志。') }}
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';

  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';

  import WorkbenchStatusBadge from './components/WorkbenchStatusBadge.vue';
  import { GetTask, ListTasks, RetryTask } from '@/api/taskservice/api';
  import { routePaths } from '@/router/constants';
  import { formatTime } from '@/utils/time';
  import { isSafeHttpUrl, parseStepScriptResult } from '@/views/environment/components/customActions';

  import type { Task, TaskStep } from '@/api/taskservice/types';

  const props = defineProps<{
    spaceId: string;
  }>();

  const { t } = useI18n();
  const router = useRouter();

  const loading = ref(false);
  const detailLoading = ref(false);
  const retrying = ref(false);
  const statusFilter = ref('全部');
  const tasks = ref<Task[]>([]);
  const selectedTaskId = ref('');
  const selectedSteps = ref<TaskStep[]>([]);

  function mapTaskStatus(status?: string): string {
    const s = String(status || '').toLowerCase();
    if (['succeeded', 'success', 'completed', 'done'].includes(s)) return '已完成';
    if (['failed', 'error', 'cancelled', 'canceled'].includes(s)) return '失败';
    if (['running', 'pending', 'in_progress', 'init', 'starting'].includes(s)) return '执行中';
    return status || '-';
  }

  const filteredTasks = computed(() => {
    if (statusFilter.value === '全部') return tasks.value;
    return tasks.value.filter(t => mapTaskStatus(t.status) === statusFilter.value);
  });

  const selectedTask = computed(() => {
    return filteredTasks.value.find(t => t.taskId === selectedTaskId.value) ?? filteredTasks.value[0] ?? null;
  });

  const targetEnvId = computed(() => {
    const t = selectedTask.value;
    if (!t) return '';
    return String(
      t.labels?.environment_id ||
        t.labels?.environmentId ||
        t.inputParams?.environmentId ||
        t.inputParams?.environment_id ||
        '',
    );
  });

  function formatStepOutput(step: TaskStep, idx: number): string {
    const sections: string[] = [];
    const header = `[#${step.sequence || idx + 1} ${step.name || step.stepId || 'step'}] (${step.status || 'unknown'})`;

    if (step.error?.message) {
      sections.push(`ERROR: ${step.error.message}`);
    }

    if (step.logs?.length) {
      const logLines = step.logs.map(l => `[${l.level || 'info'}] ${l.message || ''}`.trim()).filter(Boolean);
      if (logLines.length) {
        sections.push(logLines.join('\n'));
      }
    }

    const output = step.outputResult;
    const script = parseStepScriptResult(output) ?? parseStepScriptResult({ _step_result: output?.last_custom_action });
    if (script) {
      const file = [script.configset, script.file].filter(Boolean).join('/');
      if (file) sections.push(`脚本: ${file}`);
      if (isSafeHttpUrl(script.jobLink)) sections.push(`作业链接: ${script.jobLink}`);
      for (const host of script.hosts) {
        const exit = host.exitCode === undefined ? '' : ` exit_code=${host.exitCode}`;
        sections.push(`[${host.ip}]${exit}\n${host.logTail}`.trimEnd());
      }
    }

    if (!sections.length) return '';
    return `${header}\n${sections.join('\n')}`;
  }

  const taskLogSummary = computed(() => {
    const t = selectedTask.value;
    if (!t) return '';
    const stepSummaries = selectedSteps.value.map((s, idx) => formatStepOutput(s, idx)).filter(Boolean);
    if (stepSummaries.length) {
      return stepSummaries.join('\n\n');
    }
    if (t.error?.message) return t.error.message;
    return t.description || `${t.name || t.taskId} (${t.status || 'unknown'})`;
  });

  async function fetchTasks() {
    if (!props.spaceId) return;
    loading.value = true;
    try {
      const res = await ListTasks({ spaceId: props.spaceId, page: 1, pageSize: 50 });
      tasks.value = res.tasks || [];
      if (!selectedTaskId.value && tasks.value.length) {
        selectedTaskId.value = tasks.value[0].taskId || '';
      }
    } finally {
      loading.value = false;
    }
  }

  async function handleRetry(taskId: string) {
    if (!taskId) return;
    retrying.value = true;
    try {
      await RetryTask({ taskId });
      Message({ theme: 'success', message: t('已提交重试任务 {id}', { id: taskId }) });
      await fetchTasks();
      await selectTask(taskId);
    } finally {
      retrying.value = false;
    }
  }

  async function selectTask(taskId: string) {
    selectedTaskId.value = taskId;
    if (!taskId) {
      selectedSteps.value = [];
      return;
    }
    detailLoading.value = true;
    try {
      const res = await GetTask({ taskId, includeSteps: true });
      selectedSteps.value = res.steps || [];
    } catch {
      selectedSteps.value = [];
    } finally {
      detailLoading.value = false;
    }
  }

  watch(
    () => props.spaceId,
    () => {
      selectedTaskId.value = '';
      selectedSteps.value = [];
      void fetchTasks();
    },
    { immediate: true },
  );

  watch(
    () => selectedTask.value?.taskId,
    id => {
      if (id) void selectTask(id);
    },
    { immediate: true },
  );
</script>

<style scoped>
  .wb-segment {
    display: inline-flex;
    border-radius: 2px;
  }
  .wb-segment-btn {
    height: 30px;
    padding: 0 10px;
    border: 1px solid #dcdee5;
    background: #ffffff;
    color: #63656e;
    font-size: 12px;
    margin-left: -1px;
    cursor: pointer;
  }
  .wb-segment-btn:first-child {
    margin-left: 0;
    border-radius: 2px 0 0 2px;
  }
  .wb-segment-btn:last-child {
    border-radius: 0 2px 2px 0;
  }
  .wb-segment-btn[aria-pressed='true'] {
    position: relative;
    z-index: 1;
    border-color: #3a84ff;
    background: #f0f5ff;
    color: #3a84ff;
    font-weight: 500;
  }

  .wb-list-item {
    width: 100%;
    padding: 11px 14px;
    border: 0;
    border-bottom: 1px solid #eaebf0;
    background: #ffffff;
    text-align: left;
    display: flex;
    flex-direction: column;
    gap: 4px;
    cursor: pointer;
  }
  .wb-list-item:hover {
    background: #f5f7fa;
  }
  .wb-list-item[aria-selected='true'] {
    background: #f0f5ff;
    box-shadow: inset 3px 0 0 #3a84ff;
  }

  .wb-step-table {
    width: 100%;
    border-collapse: collapse;
    font-size: 12px;
    text-align: left;
  }
  .wb-step-table th {
    padding: 7px 10px;
    background: #f0f1f5;
    color: #313238;
    font-weight: 600;
    border-bottom: 1px solid #dcdee5;
  }
  .wb-step-table td {
    padding: 8px 10px;
    border-bottom: 1px solid #eaebf0;
  }

  .wb-code-block {
    background: #1b2432;
    color: #d6e2f0;
    padding: 12px;
    border-radius: 2px;
    font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
    font-size: 12px;
    line-height: 1.55;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
