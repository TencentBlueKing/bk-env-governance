<template>
  <div class="px-5 py-4 flex flex-col gap-3 h-[calc(100%-52px)] overflow-hidden">
    <div class="flex flex-wrap items-center justify-between gap-3 min-h-[40px] shrink-0">
      <h1
        v-if="isSpacePage"
        class="m-0 text-[17px] font-semibold text-title leading-[1.3]"
      >
        {{ t('审计日志') }}
      </h1>
      <PlatformScopeSelect
        v-if="isSpacePage"
        :space-id="spaceId"
      />
      <span
        v-else
        class="text-xs text-text-light"
        >{{ t('查询范围') }} · {{ currentSpace?.displayName || currentSpace?.name || spaceId }} /
        {{ envName || envId }}</span
      >
    </div>
    <p
      v-if="!spaceId"
      class="gov-panel p-6 text-content m-0"
    >
      {{ t('请选择空间查看审计日志') }}
    </p>

    <section
      v-show="spaceId"
      class="gov-panel flex-1 min-h-0 flex flex-col overflow-hidden"
    >
      <!-- 过滤栏 -->
      <div class="gov-toolbar shrink-0">
        <div class="flex items-center flex-wrap gap-2">
          <bk-select
            v-model="filter.action"
            :clearable="true"
            :placeholder="t('动作')"
            style="width: 130px"
          >
            <bk-option
              v-for="opt in actionOptions"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </bk-select>
          <bk-select
            v-model="filter.resourceType"
            :clearable="true"
            :placeholder="t('资源类型')"
            style="width: 140px"
          >
            <bk-option
              v-for="opt in resourceTypeOptions"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </bk-select>
          <bk-select
            v-model="filter.result"
            :clearable="true"
            :placeholder="t('结果')"
            style="width: 110px"
          >
            <bk-option
              v-for="opt in resultOptions"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </bk-select>
          <UserSelector
            v-model="filter.operatorUserId"
            style="width: 220px"
          />
          <bk-input
            v-model="filter.keyword"
            :clearable="true"
            :placeholder="t('搜索关键词')"
            style="width: 200px"
            type="search"
          />
          <bk-date-picker
            v-model="filter.timeRange"
            class="w-72"
            format="yyyy-MM-dd"
            :placeholder="$t('开始日期') + ' - ' + $t('结束日期')"
            type="daterange"
          />
          <bk-button @click="handleReset">
            {{ t('重置') }}
          </bk-button>
          <bk-button
            :loading="loading"
            @click="fetchAuditLogs()"
          >
            {{ t('刷新') }}
          </bk-button>
        </div>
        <span class="text-[12px] text-text-light font-mono tabular-nums">
          {{ t('共 {count} 条', { count: pagination.total ?? auditLogs.length }) }}
        </span>
      </div>

      <!-- 错误提示 -->
      <div
        v-if="errorMessage"
        class="mx-4 mt-3 px-3 py-2 rounded-sm bg-[#fff1f0] border border-[#ffccc7] flex items-center justify-between gap-3 text-[12px] text-[#ea3636]"
      >
        <span>{{ errorMessage }}</span>
        <bk-button
          text
          theme="primary"
          @click="fetchAuditLogs()"
        >
          {{ t('重试') }}
        </bk-button>
      </div>

      <!-- 表格 -->
      <div
        ref="tableWrapperRef"
        class="flex-1 min-h-0"
      >
        <Table
          class="text-xs"
          :data="auditLogs"
          hover
          :loading="loading"
          :max-height="maxHeight"
          :pagination="pagination"
          row-key="id"
          size="small"
          @page-change="onPageChange"
        >
          <TableColumn
            col-key="createdAt"
            min-width="160"
            :title="t('时间')"
          >
            <template #default="{ row }">
              <span class="font-mono tabular-nums text-text-light">{{ formatTime(row.createdAt) }}</span>
            </template>
          </TableColumn>

          <TableColumn
            col-key="action"
            min-width="140"
            :title="t('动作')"
          >
            <template #default="{ row }">
              <div class="inline-flex items-center gap-1.5">
                <bk-tag :theme="getAuditActionTheme(row.action)">
                  {{ getAuditActionLabel(row.action, t) }}
                </bk-tag>
                <bk-tag
                  v-if="row.isSensitive"
                  theme="danger"
                >
                  {{ t('敏感') }}
                </bk-tag>
              </div>
            </template>
          </TableColumn>

          <TableColumn
            col-key="resourceType"
            min-width="100"
            :title="t('资源类型')"
          >
            <template #default="{ row }">
              <span class="text-content">{{ getAuditResourceTypeLabel(row.resourceType, t) }}</span>
            </template>
          </TableColumn>

          <TableColumn
            col-key="resourceName"
            min-width="80"
            :title="t('资源名称')"
          >
            <template #default="{ row }">
              <span class="font-mono text-title">{{ row.resourceName || '-' }}</span>
            </template>
          </TableColumn>

          <TableColumn
            col-key="operator"
            min-width="120"
            :title="t('操作人')"
          >
            <template #default="{ row }">
              <span class="font-medium text-title">{{ getOperatorName(row.operator) }}</span>
            </template>
          </TableColumn>

          <TableColumn
            col-key="result"
            min-width="80"
            :title="t('结果')"
          >
            <template #default="{ row }">
              <bk-tag
                v-bk-tooltips="{
                  content: row.errorMessage,
                  disabled: !row.errorMessage,
                  extCls: 'max-w-250 whitespace-pre-wrap break-all',
                }"
                :theme="getAuditResultTheme(row.result)"
              >
                {{ getAuditResultLabel(row.result, t) }}
              </bk-tag>
            </template>
          </TableColumn>

          <TableColumn
            v-if="!isSpacePage"
            col-key="taskStatus"
            min-width="180"
            :title="t('任务状态')"
          >
            <template #default="{ row }">
              <div
                v-if="getTaskEntries(row).length"
                class="flex flex-col gap-1 py-1"
              >
                <div
                  v-for="entry in getTaskEntries(row)"
                  :key="entry.taskId"
                  class="flex items-center gap-2"
                >
                  <span class="text-text-light text-3">{{ t(entry.label) }}</span>
                  <bk-tag
                    v-if="taskStatusMap[entry.taskId]"
                    v-bk-tooltips="{
                      content: taskInfoMap[entry.taskId]?.error?.message,
                      disabled: !taskInfoMap[entry.taskId]?.error?.message,
                      extCls: 'max-w-250 whitespace-pre-wrap break-all',
                    }"
                    :theme="getAuditTaskStatusTheme(taskStatusMap[entry.taskId])"
                  >
                    {{ getAuditTaskStatusLabel(taskStatusMap[entry.taskId], t) }}
                  </bk-tag>
                  <StatusIcon
                    v-else
                    status="deploying"
                  />
                </div>
              </div>
              <span
                v-else
                class="text-text-light"
                >—</span
              >
            </template>
          </TableColumn>

          <TableColumn
            col-key="operations"
            fixed="right"
            :title="t('操作')"
            :width="150"
          >
            <template #default="{ row }">
              <div class="flex gap-2">
                <bk-button
                  v-if="getTaskEntries(row).length"
                  class="!text-[12px]"
                  text
                  theme="primary"
                  @click="openTaskDetail(row)"
                >
                  {{ t('任务步骤') }}
                </bk-button>
                <bk-button
                  class="!text-[12px]"
                  text
                  theme="primary"
                  @click="openDetailSidebar(row)"
                >
                  {{ t('日志详情') }}
                </bk-button>
              </div>
            </template>
          </TableColumn>
        </Table>
      </div>
    </section>

    <!-- 任务步骤详情弹窗 -->
    <TaskStepDialog
      v-model:is-show="showTaskDialog"
      :task-id="selectedTaskId"
    />

    <!-- 日志详情侧边栏 -->
    <AuditDetailSidebar
      v-model:is-show="showDetailSidebar"
      :log="selectedLog"
      :task-status-map="taskStatusMap"
      @open-task="openTaskDetailById"
    />
  </div>
</template>

<script setup lang="ts">
  import { type Ref, computed, inject, onBeforeUnmount, reactive, ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/tdesign-ui';
  import { useI18n } from 'vue-i18n';
  import { useRoute } from 'vue-router';

  import {
    getAuditActionLabel,
    getAuditActionOptions,
    getAuditActionTheme,
    getAuditResourceTypeLabel,
    getAuditResourceTypeOptions,
    getAuditResultLabel,
    getAuditResultOptions,
    getAuditResultTheme,
    getAuditTaskStatusLabel,
    getAuditTaskStatusTheme,
    normalizeEndOfDay,
  } from './auditMeta';
  import { collectAuditTaskIds, getAuditTaskEntries, getPrimaryAuditTaskId } from './auditTaskStatus';
  import AuditDetailSidebar from './components/AuditDetailSidebar.vue';
  import TaskStepDialog from './components/TaskStepDialog.vue';
  import { ListAuditLogs } from '@/api/auditservice/api';
  import { GetTask } from '@/api/taskservice/api';
  import StatusIcon from '@/components/common/StatusIcon.vue';
  import UserSelector from '@/components/common/UserSelector.vue';
  import PlatformScopeSelect from '@/components/layout/PlatformScopeSelect.vue';
  import { usePagination } from '@/composables/usePagination';
  import { usePolling } from '@/composables/usePolling';
  import { useTableMaxHeight } from '@/composables/useTableMaxHeight';
  import { formatTime } from '@/utils/time';

  import type { AuditLog, ListAuditLogsRequest, Operator } from '@/api/auditservice/types';
  import type { Space } from '@/api/spaceservice/types';
  import type { Task } from '@/api/taskservice/types';

  interface Props {
    active?: boolean;
    envName?: string;
  }
  const props = defineProps<Props>();

  const { t } = useI18n();
  const route = useRoute();

  // 表格自适应高度
  const tableWrapperRef = ref<HTMLElement>();
  const { maxHeight } = useTableMaxHeight(tableWrapperRef);

  // 页面类型判断
  const currentSpace = inject<Ref<null | Space>>('currentSpace', ref(null));
  const spaceId = computed(() => {
    const id = route.params.spaceId || route.query.spaceId;
    return typeof id === 'string' ? id : '';
  });
  const envId = computed(() => route.params.envId as string);
  const isSpacePage = computed(() => !envId.value);

  // 过滤条件
  const filter = reactive({
    action: '',
    resourceType: '',
    result: '',
    keyword: '',
    operatorUserId: '',
    timeRange: [] as Date[],
  });

  // 分页（TDesign 格式：current / pageSize / total）
  const { pagination, handlePageChange, resetPagination } = usePagination();

  // 数据
  const loading = ref(false);
  const errorMessage = ref('');
  const auditLogs = ref<AuditLog[]>([]);
  const taskInfoMap = ref<Record<string, null | Task>>({});
  const taskStatusMap = computed(() => {
    const map: Record<string, string> = {};
    Object.entries(taskInfoMap.value).forEach(([taskId, task]) => {
      map[taskId] = task?.status || '';
    });
    return map;
  });

  // 弹窗
  const showTaskDialog = ref(false);
  const selectedTaskId = ref('');
  const showDetailSidebar = ref(false);
  const selectedLog = ref<AuditLog | null>(null);

  // 选项列表（复用统一审计字典）
  const actionOptions = computed(() => getAuditActionOptions(t, isSpacePage.value));
  const resourceTypeOptions = computed(() => getAuditResourceTypeOptions(t, isSpacePage.value));
  const resultOptions = computed(() => getAuditResultOptions(t));

  // 获取操作人名称
  const getOperatorName = (operator?: Operator): string => {
    if (!operator) return '-';
    return operator.displayName || operator.username || operator.userId || '-';
  };

  const getTaskEntries = (log: AuditLog) => getAuditTaskEntries(log);

  // 已完成的任务终态集合
  const TERMINAL_TASK_STATUSES = new Set(['success', 'failed', 'cancelled', 'canceled', 'finished', 'rolledback']);

  // 正在请求中的 taskId，防止重复发起
  const pendingTaskIds = new Set<string>();

  // 获取审计日志实际状态（含 task_id 时从 TaskService 同步）
  const fetchTaskStatuses = async (logs: AuditLog[]) => {
    // 只轮询进行中（非终态）的任务：未查过的 或 状态非终态的，且不在请求中的
    const taskIds = collectAuditTaskIds(logs).filter((id): id is string => {
      if (!id) return false;
      // 正在请求中 → 跳过
      if (pendingTaskIds.has(id)) return false;
      const existing = taskInfoMap.value[id]?.status;
      // 未查过 → 需要查
      if (!existing) return true;
      // 已完成 → 不再查
      if (TERMINAL_TASK_STATUSES.has(existing)) return false;
      // 进行中 → 继续查
      return true;
    });

    if (taskIds.length === 0) return;

    // 标记为请求中
    taskIds.forEach(id => pendingTaskIds.add(id));

    await Promise.allSettled(
      taskIds.map(async taskId => {
        try {
          const resp = await GetTask({ taskId: taskId });
          const taskInfo = resp?.task;
          if (taskInfo) {
            taskInfoMap.value[taskId] = taskInfo;
          }
        } catch {
          // 获取失败，回退展示审计 result
          taskInfoMap.value[taskId] = null;
        } finally {
          pendingTaskIds.delete(taskId);
        }
      }),
    );
  };

  let requestVersion = 0;
  // 查询审计日志
  const fetchAuditLogs = async (options?: { silent?: boolean }) => {
    const currentSpaceId = spaceId.value;
    if (!currentSpaceId || (options?.silent && loading.value)) return;
    const version = ++requestVersion;

    if (!options?.silent) {
      loading.value = true;
      errorMessage.value = '';
    }
    try {
      // 不再硬编码 category，确保空间/环境/组件（含 WebConsole、文件传输等）审计记录均可按权限完整展示
      const params: ListAuditLogsRequest = {
        spaceId: currentSpaceId,
        action: filter.action || undefined,
        resourceType: filter.resourceType || undefined,
        result: filter.result || undefined,
        keyword: filter.keyword.trim() || undefined,
        operatorUserId: filter.operatorUserId || undefined,
        page: pagination.current,
        pageSize: pagination.pageSize,
      };

      // 环境页按 labels.environment_id 范围限定（覆盖环境本身及环境下组件/实例的操作审计）
      if (!isSpacePage.value && envId.value) {
        params.labels = { environment_id: envId.value };
      }

      // 时间范围（校验两端均为有效 Date，并将截止日期补齐到当天 23:59:59.999）
      if (
        filter.timeRange?.length === 2 &&
        filter.timeRange[0] instanceof Date &&
        filter.timeRange[1] instanceof Date &&
        !Number.isNaN(filter.timeRange[0].getTime()) &&
        !Number.isNaN(filter.timeRange[1].getTime())
      ) {
        params.startTime = filter.timeRange[0];
        params.endTime = normalizeEndOfDay(filter.timeRange[1]);
      }

      const resp = await ListAuditLogs(params);
      if (version !== requestVersion) return;
      auditLogs.value = resp.logs || [];
      pagination.total = resp.total || 0;

      // 同步含 task_id 日志的实际任务状态
      fetchTaskStatuses(auditLogs.value);
    } catch (e) {
      console.error('获取审计日志失败:', e);
      if (version === requestVersion) {
        errorMessage.value = e instanceof Error && e.message ? e.message : t('获取审计日志失败，请稍后重试');
      }
    } finally {
      if (version === requestVersion) {
        loading.value = false;
      }
    }
  };

  // 搜索
  const handleSearch = () => {
    resetPagination();
    fetchAuditLogs();
  };

  // 过滤条件变化时自动搜索（防抖 300ms）
  let searchTimer: null | ReturnType<typeof setTimeout> = null;
  watch(
    filter,
    () => {
      if (searchTimer) clearTimeout(searchTimer);
      searchTimer = setTimeout(handleSearch, 300);
    },
    { deep: true },
  );

  // 重置
  const handleReset = () => {
    filter.action = '';
    filter.resourceType = '';
    filter.result = '';
    filter.keyword = '';
    filter.operatorUserId = '';
    filter.timeRange = [];
    resetPagination();
    fetchAuditLogs();
  };

  // 分页
  const onPageChange = handlePageChange(fetchAuditLogs);

  // 打开任务步骤弹窗
  const openTaskDetail = (log: AuditLog) => {
    const taskId = getPrimaryAuditTaskId(log);
    if (taskId) {
      selectedTaskId.value = taskId;
      showTaskDialog.value = true;
    }
  };

  const openTaskDetailById = (taskId: string) => {
    if (!taskId) return;
    selectedTaskId.value = taskId;
    showTaskDialog.value = true;
  };

  // 打开日志详情侧边栏
  const openDetailSidebar = (log: AuditLog) => {
    selectedLog.value = log;
    showDetailSidebar.value = true;
  };

  // 仅当当前页存在未终态关联任务时，轻量轮询任务状态（避免无条件 5 秒全表刷审计日志）
  const hasRunningTasks = computed(() => {
    const taskIds = collectAuditTaskIds(auditLogs.value);
    return taskIds.some(id => {
      const status = taskInfoMap.value[id]?.status;
      return !status || !TERMINAL_TASK_STATUSES.has(status);
    });
  });

  usePolling(async () => await fetchTaskStatuses(auditLogs.value), {
    immediate: false,
    interval: 5000,
    enabled: computed(() => props.active !== false && hasRunningTasks.value),
  });

  watch(
    [spaceId, envId],
    () => {
      requestVersion++;
      auditLogs.value = [];
      pagination.total = 0;
      resetPagination();
      taskInfoMap.value = {};
      selectedLog.value = null;
      showDetailSidebar.value = false;
      showTaskDialog.value = false;
      loading.value = false;
      fetchAuditLogs();
    },
    { immediate: true },
  );

  onBeforeUnmount(() => {
    requestVersion++;
    if (searchTimer) clearTimeout(searchTimer);
  });
</script>
