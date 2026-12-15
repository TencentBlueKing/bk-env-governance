<template>
  <div
    :aria-busy="componentsLoading"
    class="h-full min-h-0 min-w-0 flex flex-col gap-4"
  >
    <div class="flex flex-wrap items-center justify-between gap-3 shrink-0">
      <LayerFilter v-model="layerFilter" />
      <bk-input
        v-model="searchKey"
        :aria-label="t('搜索实例名称')"
        class="!w-[280px] max-w-full"
        clearable
        :placeholder="t('搜索实例名称')"
        type="search"
      />
    </div>
    <div
      ref="tableWrapperRef"
      class="flex-1 min-h-0 min-w-0 overflow-x-auto"
    >
      <!-- 沿用已有蓝鲸 TDesign 表格适配，复用分页事件与 useTableMaxHeight 的内部滚动测量。 -->
      <Table
        class="border border-border rounded-[2px] text-xs"
        :data="pageComponents"
        disable-data-page
        hover
        :loading="componentsLoading"
        :max-height="maxHeight"
        :pagination="pagination"
        row-key="componentId"
        size="small"
        @page-change="onPageChange"
      >
        <TableColumn
          col-key="name"
          min-width="280"
          :title="t('名称与模板')"
        >
          <template #default="{ row }">
            <div class="flex flex-col min-w-0 gap-1 py-2">
              <bk-button
                class="!justify-start !text-sm min-w-0 max-w-full"
                data-testid="instance-name"
                text
                theme="primary"
                :title="row.displayName || row.name"
                @click="emit('open-config', row)"
              >
                <span class="truncate">{{ row.displayName || row.name || '--' }}</span>
              </bk-button>
              <span
                class="truncate text-sub text-xs"
                :title="getTemplateName(row)"
                >{{ getTemplateName(row) }}</span
              >
            </div>
          </template>
        </TableColumn>
        <TableColumn
          col-key="layer"
          :title="t('层级')"
          width="120"
        >
          <template #default="{ row }"><LayerTag :layer="getLayer(row)" /></template>
        </TableColumn>
        <TableColumn
          col-key="status"
          :title="t('运行状态')"
          width="140"
        >
          <template #default="{ row }">
            <bk-button
              v-if="getFailedTaskId(row)"
              :aria-label="t('查看失败任务')"
              class="!p-0 !h-auto"
              data-testid="failed-task-link"
              text
              theme="primary"
              @click="openFailedTask(row)"
            >
              <StatusDot
                :message="row.statusMessage"
                :status="row.status"
                :text-map="STATUS_TEXT_MAP"
                :theme-map="STATUS_THEME_MAP"
              />
            </bk-button>
            <StatusDot
              v-else
              :message="row.statusMessage"
              :status="row.status"
              :text-map="STATUS_TEXT_MAP"
              :theme-map="STATUS_THEME_MAP"
            />
          </template>
        </TableColumn>
        <TableColumn
          col-key="pendingChangeType"
          :title="t('配置变更')"
          width="140"
        >
          <template #default="{ row }">
            <bk-tag
              v-if="getDraftLabel(row)"
              class="!m-0 !rounded-[2px] !text-xs"
              theme="warning"
            >
              {{ getDraftLabel(row) }}
            </bk-tag>
            <span
              v-else
              class="text-sub"
              >--</span
            >
          </template>
        </TableColumn>
        <TableColumn
          col-key="updatedAt"
          :title="t('更新时间')"
          width="180"
        >
          <template #default="{ row }">{{ formatTime(row.updatedAt) }}</template>
        </TableColumn>
        <TableColumn
          col-key="actions"
          fixed="right"
          :title="t('操作')"
          width="180"
        >
          <template #default="{ row }">
            <div class="flex flex-wrap items-center gap-2">
              <template v-if="getRowActions(row).length">
                <span
                  v-for="action in getRowActions(row)"
                  :key="action.name"
                  v-bk-tooltips="{
                    content: getCustomActionDisabledReason(row, action) || action.description || '',
                    disabled: !getCustomActionDisabledReason(row, action) && !action.description,
                  }"
                  class="inline-flex"
                >
                  <bk-button
                    :data-testid="`component-action-${row.componentId}-${action.name}`"
                    :disabled="Boolean(getCustomActionDisabledReason(row, action))"
                    text
                    :theme="getActionMeta(action).theme || 'primary'"
                    @click="handleTriggerAction(row, action)"
                  >
                    {{ t(getActionMeta(action).label) }}
                  </bk-button>
                </span>
              </template>
              <bk-button
                v-if="getActiveActionTaskId(row)"
                data-testid="active-action-task-link"
                text
                theme="primary"
                @click="openActionTask(getActiveActionTaskId(row))"
              >
                {{ t('查看任务') }}
              </bk-button>
              <span
                v-else-if="!getRowActions(row).length"
                class="text-sub"
              >
                --
              </span>
            </div>
          </template>
        </TableColumn>
        <template #empty>
          <div
            aria-live="polite"
            class="flex flex-col items-center justify-center gap-3 py-12 px-4 text-content text-xs"
          >
            <template v-if="componentsLoading"
              ><span>{{ t('加载中') }}</span></template
            >
            <template v-else-if="loadError">
              <span class="text-danger">{{ t('加载失败') }}</span>
              <span class="max-w-full break-all">{{ loadError }}</span>
              <bk-button
                data-testid="retry-components"
                @click="fetchComponents()"
                >{{ t('重试') }}</bk-button
              >
            </template>
            <template v-else>
              <span>{{ emptyText }}</span>
              <bk-button
                v-if="components.length && (searchKey || layerFilter !== 'all')"
                text
                theme="primary"
                @click="clearFilters"
              >
                {{ t('清空筛选') }}
              </bk-button>
            </template>
          </div>
        </template>
      </Table>
    </div>

    <RunScriptDialog
      v-model="showRunScriptDialog"
      :component="selectedActionComponent"
      :space-id="spaceId"
      @submitted="handleActionSubmitted"
    />

    <bk-dialog
      v-model:is-show="showConfirmActionDialog"
      header-align="left"
      :quick-close="false"
      :theme="confirmActionMeta?.dangerous ? 'danger' : 'primary'"
      :title="confirmDialogTitle"
      :width="480"
    >
      <div class="flex flex-col gap-3 text-sm text-content">
        <div
          v-if="confirmActionMeta?.confirmText || pendingConfirmAction?.description"
          class="p-3 rounded-[2px] border text-xs"
          :class="
            confirmActionMeta?.dangerous
              ? 'bg-[#FFF5F5] border-[#FDE8E8] text-[#EA3636]'
              : 'bg-[#F0F5FF] border-[#A3C5FD] text-[#3A84FF]'
          "
        >
          {{ confirmActionMeta?.confirmText || pendingConfirmAction?.description }}
        </div>
        <p class="m-0">
          {{ t('确认对组件') }}
          <strong>{{ selectedActionComponent?.displayName || selectedActionComponent?.name }}</strong>
          {{ t('执行') }}
          <strong>{{ confirmActionMeta ? t(confirmActionMeta.label) : pendingConfirmAction?.name }}</strong
          >？
        </p>
      </div>
      <template #footer>
        <bk-button @click="showConfirmActionDialog = false">{{ t('取消') }}</bk-button>
        <bk-button
          class="ml-2"
          data-testid="confirm-custom-action-btn"
          :loading="actionSubmitting"
          :theme="confirmActionMeta?.dangerous ? 'danger' : 'primary'"
          @click="submitConfirmedAction"
        >
          {{ t('确认执行') }}
        </bk-button>
      </template>
    </bk-dialog>

    <TaskStepDialog
      v-model:is-show="showActionTaskDialog"
      :task-id="activeActionTaskId"
    />
  </div>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/tdesign-ui';
  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';

  import {
    getActionMeta,
    getActiveActionTaskId,
    getComponentCustomActions,
    getCustomActionDisabledReason,
    hasActionInputSchema,
  } from './customActions';
  import RunScriptDialog from './RunScriptDialog.vue';
  import { ExecuteAction } from '@/api/componentservice/api';
  import LayerFilter from '@/components/common/LayerFilter.vue';
  import LayerTag from '@/components/common/LayerTag.vue';
  import StatusDot from '@/components/common/StatusDot.vue';
  import { usePagination } from '@/composables/usePagination';
  import { usePolling } from '@/composables/usePolling';
  import { useTableMaxHeight } from '@/composables/useTableMaxHeight';
  import { resolveComponentLayer } from '@/constants/componentLayers';
  import { routePaths } from '@/router/constants';
  import { loadEnvironmentInstances, loadInstanceTemplates } from '@/services/componentCatalog';
  import { formatTime } from '@/utils/time';
  import TaskStepDialog from '@/views/audit/components/TaskStepDialog.vue';

  import type { ComponentInstance, ComponentTemplate, CustomAction } from '@/api/componentservice/types';
  import type { StatusTheme } from '@/components/common/status';
  import type { LayerFilterValue } from '@/constants/componentLayers';

  defineOptions({ name: 'ComponentList' });
  const props = defineProps<{ active: boolean; envId: string; spaceId: string }>();
  const emit = defineEmits<{
    'hook-failed-change': [hasHookFailed: boolean];
    'open-config': [row: ComponentInstance];
  }>();
  const { t } = useI18n();
  const router = useRouter();
  const tableWrapperRef = ref<HTMLElement>();
  const { maxHeight } = useTableMaxHeight(tableWrapperRef);
  const components = ref<ComponentInstance[]>([]);
  const templates = ref(new Map<string, ComponentTemplate>());
  const componentsLoading = ref(false);
  const loadError = ref('');
  const hasLoaded = ref(false);
  const layerFilter = ref<LayerFilterValue>('all');
  const searchKey = ref('');
  const { pagination, handlePageChange, resetPagination } = usePagination();
  let requestVersion = 0;

  const getTemplate = (row: ComponentInstance) => templates.value.get(row.templateId || '');
  const getLayer = (row: ComponentInstance) => resolveComponentLayer(getTemplate(row)?.layer);
  const getTemplateName = (row: ComponentInstance) => {
    const template = getTemplate(row);
    return template?.displayName || template?.name || row.componentType || row.templateId || '--';
  };
  const filteredComponents = computed(() => {
    const query = searchKey.value.trim().toLowerCase();
    return components.value.filter(
      row =>
        (layerFilter.value === 'all' || getLayer(row) === layerFilter.value) &&
        (!query || [row.name, row.displayName].some(value => value?.toLowerCase().includes(query))),
    );
  });
  const pageComponents = computed(() => {
    const offset = (pagination.current - 1) * pagination.pageSize;
    return filteredComponents.value.slice(offset, offset + pagination.pageSize);
  });
  watch([layerFilter, searchKey], resetPagination);
  watch(
    () => filteredComponents.value.length,
    count => {
      pagination.total = count;
      pagination.current = Math.min(pagination.current, Math.max(1, Math.ceil(count / pagination.pageSize)));
    },
    { immediate: true },
  );
  const onPageChange = handlePageChange(() => {});
  const clearFilters = () => {
    layerFilter.value = 'all';
    searchKey.value = '';
  };
  const emptyText = computed(() => {
    if (!components.value.length) return t('环境暂无实例');
    if (searchKey.value.trim()) return t('无搜索结果');
    return t('该层暂无实例');
  });

  const fetchComponents = async (options?: { silent?: boolean }) => {
    const silent = options?.silent ?? false;
    if (silent && componentsLoading.value) return;
    const version = ++requestVersion;
    const currentSpaceId = props.spaceId;
    const currentEnvId = props.envId;
    const isCurrent = () =>
      version === requestVersion && currentSpaceId === props.spaceId && currentEnvId === props.envId;
    if (!currentSpaceId || currentSpaceId === 'undefined' || !currentEnvId || currentEnvId === 'undefined') return;
    if (!silent) componentsLoading.value = true;
    loadError.value = '';
    try {
      // 共用目录负责最多 10000 条的完整有界分页；关联模板缺失不删除实例。
      const instances = await loadEnvironmentInstances(currentSpaceId, currentEnvId);
      if (!isCurrent()) return;
      const instanceTemplates = await loadInstanceTemplates(instances);
      if (!isCurrent()) return;
      components.value = instances;
      templates.value = instanceTemplates;
      hasLoaded.value = true;
      emit(
        'hook-failed-change',
        instances.some(row => row.status === 'deleted_with_hook_failure'),
      );
    } catch (error: unknown) {
      if (!isCurrent()) return;
      components.value = [];
      templates.value = new Map();
      loadError.value = error instanceof Error ? error.message : t('获取组件列表失败');
      emit('hook-failed-change', false);
    } finally {
      if (isCurrent()) componentsLoading.value = false;
    }
  };
  watch(
    () => [props.spaceId, props.envId],
    () => {
      requestVersion++;
      components.value = [];
      templates.value = new Map();
      componentsLoading.value = false;
      loadError.value = '';
      hasLoaded.value = false;
      clearFilters();
      resetPagination();
      emit('hook-failed-change', false);
      if (props.active) fetchComponents();
    },
    { immediate: true },
  );
  usePolling(
    () => {
      if (!loadError.value && !componentsLoading.value) return fetchComponents({ silent: hasLoaded.value });
    },
    { interval: 5000, enabled: computed(() => props.active) },
  );
  onBeforeUnmount(() => {
    requestVersion++;
  });

  const getDraftLabel = (row: ComponentInstance): string => {
    switch (row.pendingChangeType) {
      case 'add':
        return t('新增草稿');
      case 'config_update':
        return t('修改草稿');
      case 'remove':
        return t('删除草稿');
      default:
        return '';
    }
  };
  const FAILURE_STATUSES = new Set(['failed', 'error', 'degraded', 'delete_failed', 'deleted_with_hook_failure']);
  const getFailedTaskId = (row: ComponentInstance): string => {
    if (!FAILURE_STATUSES.has(row.status || '')) return '';
    const taskId: unknown = row.metadata?.taskId;
    if (typeof taskId !== 'string') return '';
    const value = taskId.trim();
    return value && value !== 'undefined' && value !== 'null' ? value : '';
  };
  const openFailedTask = (row: ComponentInstance) => {
    const taskId = getFailedTaskId(row);
    if (taskId) router.push(routePaths.taskDetail(props.spaceId, props.envId, taskId));
  };
  const STATUS_TEXT_MAP: Record<string, string> = {
    creating: t('创建中'),
    deploying: t('部署中'),
    updating: t('更新中'),
    running: t('运行中'),
    partial_running: t('部分运行'),
    stopped: t('已停止'),
    failed: t('失败'),
    delete_failed: t('删除失败'),
    deleting: t('删除中'),
    archived: t('已归档'),
    undeployed: t('未部署'),
    out_of_sync: t('未同步'),
    deployed: t('已部署'),
    error: t('异常'),
    degraded: t('降级'),
    pending: t('待部署'),
    pending_remove: t('待删除'),
    deleted_with_hook_failure: t('删除 Hook 失败'),
    unknown: t('未知'),
  };
  const STATUS_THEME_MAP: Record<string, StatusTheme> = {
    creating: 'warning',
    deploying: 'warning',
    updating: 'warning',
    running: 'success',
    partial_running: 'warning',
    stopped: '',
    failed: 'danger',
    delete_failed: 'danger',
    deleting: 'warning',
    archived: '',
    undeployed: 'info',
    out_of_sync: 'warning',
    deployed: 'success',
    error: 'danger',
    degraded: 'warning',
    pending: 'info',
    pending_remove: 'danger',
    deleted_with_hook_failure: 'danger',
    unknown: 'info',
  };

  const selectedActionComponent = ref<ComponentInstance | null>(null);
  const pendingConfirmAction = ref<CustomAction | null>(null);
  const showRunScriptDialog = ref(false);
  const showConfirmActionDialog = ref(false);
  const actionSubmitting = ref(false);
  const showActionTaskDialog = ref(false);
  const activeActionTaskId = ref('');

  const getRowActions = (row: ComponentInstance): CustomAction[] => getComponentCustomActions(row, getTemplate(row));

  const confirmActionMeta = computed(() =>
    pendingConfirmAction.value ? getActionMeta(pendingConfirmAction.value) : null,
  );
  const confirmDialogTitle = computed(() => {
    const label = confirmActionMeta.value ? t(confirmActionMeta.value.label) : '';
    return label ? `${t('确认执行')} - ${label}` : t('确认执行');
  });

  const handleTriggerAction = (row: ComponentInstance, action: CustomAction) => {
    selectedActionComponent.value = row;
    if (action.name === 'run_script' || hasActionInputSchema(action)) {
      showRunScriptDialog.value = true;
      return;
    }
    pendingConfirmAction.value = action;
    showConfirmActionDialog.value = true;
  };

  const openActionTask = (taskId: string) => {
    if (!taskId) return;
    activeActionTaskId.value = taskId;
    showActionTaskDialog.value = true;
  };

  const handleActionSubmitted = async (taskId: string) => {
    Message({ theme: 'success', message: t('操作任务已提交') });
    await fetchComponents({ silent: true });
    if (taskId) {
      openActionTask(taskId);
    }
  };

  const submitConfirmedAction = async () => {
    const componentId = selectedActionComponent.value?.componentId;
    const actionName = pendingConfirmAction.value?.name;
    if (!componentId || !actionName) return;
    actionSubmitting.value = true;
    try {
      const resp = await ExecuteAction({
        spaceId: props.spaceId,
        componentId,
        actionName,
      });
      showConfirmActionDialog.value = false;
      await handleActionSubmitted(resp.taskId || '');
    } catch (error: unknown) {
      Message({ theme: 'error', message: error instanceof Error ? error.message : t('触发操作失败') });
    } finally {
      actionSubmitting.value = false;
    }
  };

  defineExpose({ fetchComponents });
</script>

<style scoped>
  :deep(.t-table) {
    font-size: 12px;
  }
  :deep(.t-table__content) {
    overflow-x: auto;
  }
  :deep(.status-dot-tag) {
    border-radius: 2px;
    font-size: 12px;
  }
</style>
