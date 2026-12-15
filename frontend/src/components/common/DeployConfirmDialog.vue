<template>
  <bk-dialog
    v-model:is-show="dialogVisible"
    :is-loading="deploying"
    :title="t('组件变更列表')"
    width="640"
  >
    <div class="bg-[#E1ECFF] border border-primary rounded-sm p-4 mb-4">
      <p class="m-0 mb-2">
        {{ t('您正在发布环境') }} <strong>{{ envName }}</strong>
      </p>
      <p class="text-xs text-text-light m-0">
        {{ t('发布将更新环境中的组件配置，发布过程中环境可能短暂不可用。确定要继续吗？') }}
      </p>
    </div>
    <div
      v-if="previewFailed"
      class="text-danger"
    >
      {{ t('获取变更列表失败') }}
      <bk-button
        text
        theme="primary"
        @click="fetchPendingChanges"
        >{{ t('重试') }}</bk-button
      >
    </div>
    <Table
      v-else
      bordered
      :data="pendingChanges"
      :empty="t('暂无待发布变更')"
      hover
      :loading="loading"
      max-height="320"
      row-key="componentId"
    >
      <TableColumn
        col-key="displayName"
        min-width="160"
        :title="t('组件名称')"
      >
        <template #default="{ row }">
          {{ row.displayName || row.name }}
          <div
            v-for="file in row.configSetChanges"
            :key="`${file.configSet}/${file.file}`"
            class="text-xs text-sub"
          >
            {{ t('文件有更新') }} · {{ file.configSet }}/{{ file.file }}
          </div>
        </template>
      </TableColumn>
      <TableColumn
        col-key="componentType"
        min-width="120"
        :title="t('组件类型')"
      >
        <template #default="{ row }">
          <bk-tag>{{ row.componentType || '-' }}</bk-tag>
        </template>
      </TableColumn>
      <TableColumn
        col-key="changeType"
        :title="t('变更类型')"
        width="120"
      >
        <template #default="{ row }">
          <bk-tag
            class="inline-flex items-center"
            :theme="getChangeTypeTheme(row.pendingChangeType)"
          >
            {{ getChangeTypeText(row.pendingChangeType) }}
          </bk-tag>
        </template>
      </TableColumn>
    </Table>
    <template #footer>
      <bk-button
        :disabled="loading || previewFailed"
        :loading="deploying"
        theme="primary"
        @click="handleConfirm"
      >
        {{ t('确认') }}
      </bk-button>
      <bk-button
        class="ml-2"
        :disabled="deploying"
        @click="dialogVisible = false"
        >{{ t('取消') }}</bk-button
      >
    </template>
  </bk-dialog>
</template>

<script setup lang="ts">
  import { ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/tdesign-ui';
  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';

  import { DeployEnvironment, PreviewDeploy } from '@/api/environmentservice/api';
  import { GetTask } from '@/api/taskservice/api';

  import type { ComponentChangePreview } from '@/api/environmentservice/types';
  import type { DeployEnvironmentResponse } from '@/api/environmentservice/types';
  import type { GetTaskResponse } from '@/api/taskservice/types';

  const props = defineProps<{
    /** 环境 ID */
    environmentId: string;
    /** 环境名称 */
    envName: string;
    /** 是否显示弹窗 */
    modelValue: boolean;
    /** 当前空间 ID */
    spaceId: string;
  }>();

  const emit = defineEmits<{
    (e: 'error', payload: { failureReason: string }): void;
    (e: 'submitted', payload: { taskId: string }): void;
    (e: 'success'): void;
    (e: 'update:modelValue', value: boolean): void;
  }>();

  const { t } = useI18n();

  const dialogVisible = ref(props.modelValue);
  const loading = ref(false);
  const deploying = ref(false);
  const previewFailed = ref(false);
  let previewRequest = 0;
  const pendingChanges = ref<ComponentChangePreview[]>([]);

  // ==================== 辅助函数 ====================

  const TERMINAL_TASK_STATUS = new Set(['success', 'failed', 'finished', 'rolledback', 'canceled', 'cancelled']);

  const sleep = (ms: number) => new Promise(resolve => setTimeout(resolve, ms));

  const firstValidText = (...values: unknown[]): string => {
    for (const value of values) {
      if (value === undefined || value === null) continue;
      const text = String(value).trim();
      if (text) return text;
    }
    return '';
  };

  const normalizeTaskFailureReason = (taskResp: GetTaskResponse): string => {
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    const task = (taskResp?.task || {}) as any;
    const error = task?.error || {};
    return firstValidText(
      error?.message,
      task?.error_message,
      task?.errorMessage,
      task?.failure_reason,
      task?.failureReason,
      task?.reason,
      task?.message,
      task?.status_message,
      task?.statusMessage,
    );
  };

  const collectTaskIdsFromActiveTasks = (environment?: DeployEnvironmentResponse['environment']): string[] => {
    if (!environment) return [];
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    const activeTasks = (environment as any).activeTasks || [];
    if (!Array.isArray(activeTasks)) return [];
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    return activeTasks.map((task: any) => String(task?.taskId || task?.task_id || '').trim()).filter(Boolean);
  };

  const collectDeployTaskIds = (deployResp: DeployEnvironmentResponse): string[] => {
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    const resp = deployResp as any;
    const ids = [resp?.task_id, resp?.taskId, resp?.delete_task_id, resp?.deleteTaskId]
      .map((id: string) => String(id || '').trim())
      .filter(Boolean);
    ids.push(...collectTaskIdsFromActiveTasks(deployResp?.environment));
    return [...new Set(ids)];
  };

  const waitTasksFinished = async (taskIds: string[], options: { intervalMs?: number; timeoutMs?: number } = {}) => {
    if (!Array.isArray(taskIds) || taskIds.length === 0) {
      return { completed: true, hasFailed: false, failureReason: '' };
    }

    const timeoutMs = Number(options.timeoutMs || 5 * 60 * 1000);
    const intervalMs = Number(options.intervalMs || 2000);
    const deadline = Date.now() + timeoutMs;

    while (Date.now() <= deadline) {
      const taskStates = await Promise.all(
        taskIds.map(async taskId => {
          try {
            const resp = await GetTask({ taskId: taskId });
            return {
              status: String(resp?.task?.status || '').toLowerCase(),
              reason: normalizeTaskFailureReason(resp),
            };
          } catch {
            return { status: '', reason: '' };
          }
        }),
      );
      const statuses = taskStates.map(item => item.status);

      const allKnown = statuses.every(status => !!status);
      const allTerminal = allKnown && statuses.every(status => TERMINAL_TASK_STATUS.has(status));
      if (allTerminal) {
        const hasFailed = statuses.some(
          status => status === 'failed' || status === 'canceled' || status === 'cancelled',
        );
        const failureReason = hasFailed
          ? firstValidText(
              ...taskStates
                .filter(item => ['failed', 'canceled', 'cancelled'].includes(item.status))
                .map(item => item.reason),
            )
          : '';
        return { completed: true, hasFailed, failureReason };
      }

      await sleep(intervalMs);
    }

    return { completed: false, hasFailed: false, failureReason: '' };
  };

  // ==================== 核心逻辑 ====================

  const fetchPendingChanges = async () => {
    const request = ++previewRequest;
    loading.value = true;
    previewFailed.value = false;
    pendingChanges.value = [];
    try {
      const resp = await PreviewDeploy({ spaceId: props.spaceId, environmentId: props.environmentId });
      if (request === previewRequest) pendingChanges.value = resp.changes || [];
    } catch {
      if (request === previewRequest) previewFailed.value = true;
    } finally {
      if (request === previewRequest) loading.value = false;
    }
  };

  watch(
    () => [props.modelValue, props.spaceId, props.environmentId] as const,
    ([show]) => {
      dialogVisible.value = show;
      if (show && props.environmentId) fetchPendingChanges();
      else previewRequest++;
    },
    { immediate: true },
  );

  watch(dialogVisible, val => emit('update:modelValue', val));

  const handleConfirm = async () => {
    if (loading.value || previewFailed.value || deploying.value) return;
    dialogVisible.value = false;
    deploying.value = true;
    try {
      const deployResp = await DeployEnvironment({
        spaceId: props.spaceId,
        environmentId: props.environmentId,
      });
      Message({ theme: 'success', message: t('发布任务已提交') });

      const taskIds = collectDeployTaskIds(deployResp);
      if (taskIds.length > 0) {
        emit('submitted', { taskId: taskIds[0] });
        const waitResult = await waitTasksFinished(taskIds);

        if (!waitResult.completed) {
          Message({ theme: 'warning', message: t('任务执行时间较长，页面已刷新，请稍后查看最新状态') });
        } else if (waitResult.hasFailed) {
          emit('error', { failureReason: waitResult.failureReason || t('发布任务执行失败，请查看任务详情') });
          return;
        }
      }

      emit('success');
    } catch (e: unknown) {
      console.error(t('发布失败:'), e);
      emit('error', { failureReason: t('发布失败') });
    } finally {
      deploying.value = false;
    }
  };

  const getChangeTypeText = (type: string) => {
    const map: Record<string, string> = {
      add: t('新增'),
      config_update: t('修改'),
      remove: t('删除'),
    };
    return map[type] || type;
  };

  const getChangeTypeTheme = (type: string) => {
    const map: Record<string, string> = {
      add: 'success',
      config_update: 'warning',
      remove: 'danger',
    };
    return map[type] || '';
  };
</script>
