<template>
  <div
    ref="tableWrapperRef"
    class="h-full"
  >
    <Table
      class="border border-[#cac9c9]"
      :data="components"
      hover
      :loading="componentsLoading"
      :max-height="maxHeight"
      :pagination="pagination"
      row-key="id"
      @page-change="onPageChange"
    >
      <TableColumn
        col-key="displayName"
        min-width="160"
        :title="$t('组件名称')"
      >
        <template #default="{ row }">
          <bk-button
            text
            theme="primary"
            @click="$emit('open-config', row)"
            >{{ row.displayName }}</bk-button
          >
        </template>
      </TableColumn>
      <TableColumn
        col-key="componentType"
        min-width="140"
        :title="$t('组件模板')"
      >
        <template #default="{ row }">
          {{ row.componentType }}
        </template>
      </TableColumn>
      <TableColumn
        col-key="category"
        :title="$t('类型')"
        width="120"
      >
        <template #default="{ row }">
          <span class="inline-block px-2 h-5.5 leading-5.5 rounded-sm bg-btn-secondary text-content text-xs">{{
            categoryMap[row.category || ''] || row.category || '-'
          }}</span>
        </template>
      </TableColumn>
      <TableColumn
        col-key="status"
        :title="$t('状态')"
        width="120"
      >
        <template #default="{ row }">
          <StatusDot
            :message="getComponentStatusTooltip(row)"
            :status="resolveComponentDisplayStatus(row)"
            :text-map="STATUS_TEXT_MAP"
            :theme-map="STATUS_THEME_MAP"
          />
        </template>
      </TableColumn>
      <TableColumn
        col-key="updatedAt"
        min-width="160"
        :title="$t('更新时间')"
      >
        <template #default="{ row }">
          {{ formatTime(row.updatedAt) }}
        </template>
      </TableColumn>
    </Table>
  </div>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/tdesign-ui';
  import { useI18n } from 'vue-i18n';

  import { resolveComponentDisplayStatus } from './componentStatus';
  import { ListInstances } from '@/api/componentservice/api';
  import { StatusTheme } from '@/components/common/status';
  import StatusDot from '@/components/common/StatusDot.vue';
  import { usePagination } from '@/composables/usePagination';
  import { usePolling } from '@/composables/usePolling';
  import { useTableMaxHeight } from '@/composables/useTableMaxHeight';
  import { COMPONENT_CATEGORIES } from '@/constants/componentCategories';
  import { formatTime } from '@/utils/time';

  import type { ComponentInstance } from '@/api/componentservice/types';

  defineOptions({ name: 'ComponentList' });

  const props = defineProps<{
    active: boolean;
    envId: string;
    spaceId: string;
  }>();

  defineEmits<{
    'open-config': [row: ComponentInstance];
  }>();

  const { t } = useI18n();

  // 表格自适应高度
  const tableWrapperRef = ref<HTMLElement>();
  const { maxHeight } = useTableMaxHeight(tableWrapperRef);

  const components = ref<ComponentInstance[]>([]);
  const componentsLoading = ref(false);

  // 分页
  const { pagination, handlePageChange } = usePagination();

  const fetchComponents = async (options?: { silent?: boolean }) => {
    const silent = options?.silent ?? false;
    const currentSpaceId = props.spaceId;
    const currentEnvId = props.envId;

    if (!currentSpaceId || currentSpaceId === 'undefined' || !currentEnvId || currentEnvId === 'undefined') {
      return;
    }

    if (!silent) componentsLoading.value = true;

    try {
      const instancesRes = await ListInstances({
        spaceId: currentSpaceId,
        environmentId: currentEnvId,
        page: pagination.current,
        pageSize: pagination.pageSize,
      });

      components.value = instancesRes.instances || [];
      pagination.total = instancesRes.total || 0;
    } catch (e: unknown) {
      console.error(t('获取组件列表失败'), e);
      if (!silent) components.value = [];
    } finally {
      if (!silent) componentsLoading.value = false;
    }
  };

  const onPageChange = handlePageChange(fetchComponents);

  // tab 激活时拉取数据
  watch(
    () => props.active,
    (newActive, oldActive) => {
      if (newActive && (newActive !== oldActive || components.value.length === 0)) {
        fetchComponents();
      }
    },
    { immediate: true },
  );

  // 组件列表 tab 激活时轮询
  usePolling(() => fetchComponents({ silent: true }), {
    interval: 5000,
    enabled: computed(() => props.active),
  });

  const STATUS_TEXT_MAP: Record<string, string> = {
    creating: t('创建中'),
    deploying: t('部署中'),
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
    pending: t('待部署'),
    pending_remove: t('待删除'),
    unknown: t('未知'),
  };

  const STATUS_THEME_MAP: Record<string, StatusTheme> = {
    creating: 'warning',
    deploying: 'warning',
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
    pending: 'info',
    pending_remove: 'danger',
    unknown: 'info',
  };

  const TOOLTIP_STATUSES = new Set(['failed', 'error', 'degraded', 'delete_failed']);

  const categoryMap = computed(() =>
    COMPONENT_CATEGORIES.reduce(
      (acc, cur) => {
        acc[cur.id] = cur.name;
        return acc;
      },
      {} as Record<string, string>,
    ),
  );

  const getComponentStatusTooltip = (row: { status: string; statusMessage?: string }) => {
    const tooltipContent = row.statusMessage || (TOOLTIP_STATUSES.has(row.status) ? t('任务执行失败') : '');
    return tooltipContent;
  };

  /** 暴露刷新方法供父组件调用 */
  defineExpose({ fetchComponents });
</script>
