<template>
  <div class="p-6 flex flex-col h-[calc(100%-52px)] overflow-hidden">
    <!-- 过滤栏 -->
    <div
      class="shrink-0 flex items-center flex-wrap gap-2 bg-white border border-solid border-border rounded-sm p-4 mb-4"
    >
      <bk-select
        v-model="filter.action"
        :clearable="true"
        :placeholder="t('动作')"
        style="width: 140px"
      >
        <bk-option
          v-for="opt in actionOptions"
          :key="opt.value"
          :label="opt.label"
          :value="opt.value"
        />
      </bk-select>
      <bk-select
        v-if="isSpacePage"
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
        style="width: 120px"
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
        style="width: 240px"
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
        class="w-75"
        format="yyyy-MM-dd"
        :placeholder="$t('开始日期') + ' - ' + $t('结束日期')"
        type="daterange"
      />
      <bk-button
        theme="primary"
        @click="handleReset"
      >
        {{ t('重置') }}
      </bk-button>
    </div>

    <!-- 表格 -->
    <div
      ref="tableWrapperRef"
      class="flex-1 min-h-0"
    >
      <Table
        class="border border-[#cac9c9]"
        :data="auditLogs"
        hover
        :loading="loading"
        :max-height="maxHeight"
        :pagination="pagination"
        row-key="id"
        @page-change="onPageChange"
      >
        <TableColumn
          col-key="createdAt"
          min-width="160"
          :title="t('时间')"
        >
          <template #default="{ row }">
            <span class="text-content">{{ formatTime(row.createdAt) }}</span>
          </template>
        </TableColumn>

        <TableColumn
          col-key="action"
          min-width="100"
          :title="t('动作')"
        >
          <template #default="{ row }">
            <bk-tag :theme="getActionTheme(row.action)">
              {{ getActionText(row.action) }}
            </bk-tag>
          </template>
        </TableColumn>

        <TableColumn
          v-if="isSpacePage"
          col-key="resourceType"
          min-width="100"
          :title="t('资源类型')"
        >
          <template #default="{ row }">
            <span class="text-content">{{ getResourceTypeText(row.resourceType) }}</span>
          </template>
        </TableColumn>

        <TableColumn
          col-key="resourceName"
          min-width="80"
          :title="t('资源名称')"
        >
          <template #default="{ row }">
            <span>{{ row.resourceName || '-' }}</span>
          </template>
        </TableColumn>

        <TableColumn
          col-key="operator"
          min-width="120"
          :title="t('操作人')"
        >
          <template #default="{ row }">
            <span class="text-content">{{ getOperatorName(row.operator) }}</span>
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
              :theme="getResultTheme(row.result)"
            >
              {{ getResultText(row.result) }}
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
                  :theme="getTaskStatusTheme(taskStatusMap[entry.taskId])"
                >
                  {{ getTaskStatusText(taskStatusMap[entry.taskId]) }}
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
          :width="isSpacePage ? 80 : 120"
        >
          <template #default="{ row }">
            <div class="flex gap-2">
              <bk-button
                v-if="getTaskEntries(row).length"
                text
                theme="primary"
                @click="openTaskDetail(row)"
              >
                {{ t('详情') }}
              </bk-button>
              <bk-button
                text
                theme="primary"
                @click="openDetailSidebar(row)"
              >
                {{ t('查看') }}
              </bk-button>
            </div>
          </template>
        </TableColumn>
      </Table>
    </div>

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
  import { computed, onMounted, reactive, ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/tdesign-ui';
  import { useI18n } from 'vue-i18n';
  import { useRoute } from 'vue-router';

  import { collectAuditTaskIds, getAuditTaskEntries, getPrimaryAuditTaskId } from './auditTaskStatus';
  import AuditDetailSidebar from './components/AuditDetailSidebar.vue';
  import TaskStepDialog from './components/TaskStepDialog.vue';
  import { ListAuditLogs } from '@/api/auditservice/api';
  import { GetTask } from '@/api/taskservice/api';
  import StatusIcon from '@/components/common/StatusIcon.vue';
  import UserSelector from '@/components/common/UserSelector.vue';
  import { usePagination } from '@/composables/usePagination';
  import { usePolling } from '@/composables/usePolling';
  import { useTableMaxHeight } from '@/composables/useTableMaxHeight';
  import { formatTime } from '@/utils/time';

  import type { AuditLog, ListAuditLogsRequest, Operator } from '@/api/auditservice/types';
  import type { Task } from '@/api/taskservice/types';

  interface Props {
    active?: boolean;
  }
  const props = defineProps<Props>();

  const { t } = useI18n();
  const route = useRoute();

  // 表格自适应高度
  const tableWrapperRef = ref<HTMLElement>();
  const { maxHeight } = useTableMaxHeight(tableWrapperRef);

  // 页面类型判断
  const spaceId = computed(() => route.params.spaceId as string);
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
  const auditLogs = ref<AuditLog[]>([]);
  const taskInfoMap = ref<Record<string, Task>>({});
  const taskStatusMap = computed(() => {
    const map = {};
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

  // 选项列表
  const actionOptions = computed(() => {
    const base = [
      { label: t('创建'), value: 'create' },
      { label: t('更新'), value: 'update' },
      { label: t('删除'), value: 'delete' },
      { label: t('部署'), value: 'deploy' },
      { label: t('启用'), value: 'enable' },
      { label: t('禁用'), value: 'disable' },
      { label: t('添加'), value: 'add' },
      { label: t('移除'), value: 'remove' },
      { label: t('克隆'), value: 'clone' },
      { label: t('归档'), value: 'archive' },
      { label: t('停止'), value: 'stop' },
      { label: t('重启'), value: 'restart' },
      { label: t('销毁'), value: 'destroy' },
    ];
    if (isSpacePage.value) {
      base.push(
        { label: t('批量添加'), value: 'batch_add' },
        { label: t('批量移除'), value: 'batch_remove' },
        { label: t('取消归档'), value: 'unarchive' },
      );
    }
    return base;
  });

  const resourceTypeOptions = computed(() => [
    { label: t('空间'), value: 'space' },
    { label: t('空间配额'), value: 'space_quota' },
    { label: t('环境'), value: 'environment' },
    { label: t('成员'), value: 'member' },
  ]);

  const resultOptions = computed(() => [
    { label: t('成功'), value: 'success' },
    { label: t('失败'), value: 'failed' },
    { label: t('拒绝'), value: 'denied' },
  ]);

  // 获取操作人名称
  const getOperatorName = (operator?: Operator): string => {
    if (!operator) return '-';
    return operator.displayName || operator.username || operator.userId || '-';
  };

  const getTaskEntries = (log: AuditLog) => getAuditTaskEntries(log);

  // 动作标签
  const getActionTheme = (action?: string): string => {
    const map: Record<string, string> = {
      create: 'success',
      update: '',
      delete: 'danger',
      deploy: 'warning',
      enable: 'success',
      disable: '',
      add: 'success',
      remove: 'danger',
      clone: '',
      archive: '',
      stop: '',
      restart: 'warning',
      destroy: 'danger',
      batch_add: 'success',
      batch_remove: 'danger',
    };
    return map[action || ''] ?? '';
  };

  const getActionText = (action?: string): string => {
    const map: Record<string, string> = {
      create: t('创建'),
      update: t('更新'),
      delete: t('删除'),
      deploy: t('部署'),
      enable: t('启用'),
      disable: t('禁用'),
      add: t('添加'),
      remove: t('移除'),
      clone: t('克隆'),
      archive: t('归档'),
      unarchive: t('取消归档'),
      stop: t('停止'),
      restart: t('重启'),
      destroy: t('销毁'),
      batch_add: t('批量添加'),
      batch_remove: t('批量移除'),
      update_quota: t('更新配额'),
    };
    return map[action || ''] || action || '-';
  };

  // 资源类型
  const getResourceTypeText = (type?: string): string => {
    const map: Record<string, string> = {
      space: t('空间'),
      space_quota: t('空间配额'),
      environment: t('环境'),
      member: t('成员'),
    };
    return map[type || ''] || type || '-';
  };

  // 结果标签
  const getResultTheme = (result?: string): string => {
    const map: Record<string, string> = {
      success: 'success',
      failed: 'danger',
      denied: 'warning',
    };
    return map[result || ''] ?? '';
  };

  const getResultText = (result?: string): string => {
    const map: Record<string, string> = {
      success: t('成功'),
      failed: t('失败'),
      denied: t('拒绝'),
    };
    return map[result || ''] || result || '-';
  };

  // 任务状态
  const getTaskStatusTheme = (status: string): string => {
    const map: Record<string, string> = {
      success: 'success',
      failed: 'danger',
      running: 'warning',
      pending: 'warning',
      paused: '',
      init: '',
      cancelled: '',
      canceled: '',
    };
    return map[status] ?? '';
  };

  const getTaskStatusText = (status: string): string => {
    const map: Record<string, string> = {
      success: t('成功'),
      failed: t('失败'),
      running: t('执行中'),
      pending: t('排队中'),
      paused: t('已暂停'),
      init: t('未开始'),
      cancelled: t('已取消'),
      canceled: t('已取消'),
      finished: t('已完成'),
      rolledback: t('已回滚'),
    };
    return map[status] || status;
  };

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

  // 查询审计日志
  const fetchAuditLogs = async (options?: { silent?: boolean }) => {
    const currentSpaceId = spaceId.value;
    if (!currentSpaceId) return;

    if (!options?.silent) {
      loading.value = true;
    }
    try {
      const params: ListAuditLogsRequest = {
        spaceId: currentSpaceId,
        category: isSpacePage.value ? 'space' : 'environment',
        action: filter.action || undefined,
        result: filter.result || undefined,
        keyword: filter.keyword || undefined,
        operatorUserId: filter.operatorUserId || undefined,
        page: pagination.current,
        pageSize: pagination.pageSize,
      };

      // 空间页才传 resourceType
      if (isSpacePage.value && filter.resourceType) {
        params.resourceType = filter.resourceType;
      }

      // 环境页必须传 labels.environment_id
      if (!isSpacePage.value && envId.value) {
        params.labels = { environment_id: envId.value };
      }

      // 时间范围（校验两端均为有效 Date，过滤空字符串等无效值）
      if (
        filter.timeRange?.length === 2 &&
        filter.timeRange[0] instanceof Date &&
        filter.timeRange[1] instanceof Date &&
        !Number.isNaN(filter.timeRange[0].getTime()) &&
        !Number.isNaN(filter.timeRange[1].getTime())
      ) {
        params.startTime = filter.timeRange[0];
        params.endTime = filter.timeRange[1];
      }

      const resp = await ListAuditLogs(params);
      auditLogs.value = resp.logs || [];
      pagination.total = resp.total || 0;

      // 环境页：获取含 task_id 日志的实际状态
      if (!isSpacePage.value) {
        fetchTaskStatuses(auditLogs.value);
      }
    } catch (e) {
      console.error('获取审计日志失败:', e);
    } finally {
      if (!options?.silent) {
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

  // 列表轮询
  usePolling(async () => await fetchAuditLogs({ silent: true }), {
    immediate: true,
    interval: 5000,
    enabled: computed(() => props?.active),
  });

  // 页面加载
  onMounted(() => {
    fetchAuditLogs();
  });

  // 路由参数变化时重新加载
  watch(
    () => [route.params.spaceId, route.params.envId],
    () => {
      if (route.name === 'AuditLog' || route.name === 'EnvAuditLog') {
        resetPagination();
        taskInfoMap.value = {};
        fetchAuditLogs();
      }
    },
  );
</script>
