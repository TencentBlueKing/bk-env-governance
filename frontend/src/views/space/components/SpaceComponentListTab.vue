<template>
  <div
    :aria-busy="componentsLoading"
    class="h-full min-h-0 min-w-0 flex flex-col"
  >
    <div class="gov-toolbar shrink-0">
      <LayerFilter v-model="layerFilter" />
      <bk-input
        v-model="searchKey"
        :aria-label="t('搜索实例名称')"
        class="!w-[260px] max-w-full"
        clearable
        :placeholder="t('搜索实例名称')"
        type="search"
      />
    </div>
    <div
      ref="tableWrapperRef"
      class="flex-1 min-h-0 min-w-0 overflow-x-auto"
    >
      <Table
        class="text-xs"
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
              <span
                class="truncate text-sm text-title"
                data-testid="space-component-name"
                :title="row.displayName || row.name"
                >{{ row.displayName || row.name || '--' }}</span
              >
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
            <StatusDot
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
          min-width="180"
          :title="t('更新时间')"
        >
          <template #default="{ row }">{{ formatTime(row.updatedAt) }}</template>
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
                data-testid="retry-space-components"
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
  </div>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/tdesign-ui';
  import { useI18n } from 'vue-i18n';

  import LayerFilter from '@/components/common/LayerFilter.vue';
  import LayerTag from '@/components/common/LayerTag.vue';
  import StatusDot from '@/components/common/StatusDot.vue';
  import { usePagination } from '@/composables/usePagination';
  import { usePolling } from '@/composables/usePolling';
  import { useTableMaxHeight } from '@/composables/useTableMaxHeight';
  import { resolveComponentLayer } from '@/constants/componentLayers';
  import { loadInstanceTemplates, loadSpaceScopedInstances } from '@/services/componentCatalog';
  import { formatTime } from '@/utils/time';

  import type { ComponentInstance, ComponentTemplate } from '@/api/componentservice/types';
  import type { StatusTheme } from '@/components/common/status';
  import type { LayerFilterValue } from '@/constants/componentLayers';

  defineOptions({ name: 'SpaceComponentListTab' });
  const props = defineProps<{ active: boolean; spaceId: string }>();
  const { t } = useI18n();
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

  const IN_PROGRESS_STATUSES = new Set(['creating', 'deploying', 'updating', 'deleting']);
  const hasInProgress = computed(() => components.value.some(row => IN_PROGRESS_STATUSES.has(row.status || '')));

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
    if (!components.value.length) return t('空间暂无共享组件');
    if (searchKey.value.trim()) return t('无搜索结果');
    return t('该层暂无实例');
  });

  const fetchComponents = async (options?: { silent?: boolean }) => {
    const silent = options?.silent ?? false;
    if (silent && componentsLoading.value) return;
    const version = ++requestVersion;
    const currentSpaceId = props.spaceId;
    const isCurrent = () => version === requestVersion && currentSpaceId === props.spaceId;
    if (!currentSpaceId || currentSpaceId === 'undefined') return;
    if (!silent) componentsLoading.value = true;
    loadError.value = '';
    try {
      const instances = await loadSpaceScopedInstances(currentSpaceId);
      if (!isCurrent()) return;
      const instanceTemplates = await loadInstanceTemplates(instances);
      if (!isCurrent()) return;
      components.value = instances;
      templates.value = instanceTemplates;
      hasLoaded.value = true;
    } catch (error: unknown) {
      if (!isCurrent()) return;
      components.value = [];
      templates.value = new Map();
      loadError.value = error instanceof Error ? error.message : t('获取组件列表失败');
    } finally {
      if (isCurrent()) componentsLoading.value = false;
    }
  };
  watch(
    () => props.spaceId,
    () => {
      requestVersion++;
      components.value = [];
      templates.value = new Map();
      componentsLoading.value = false;
      loadError.value = '';
      hasLoaded.value = false;
      clearFilters();
      resetPagination();
      if (props.active) fetchComponents();
    },
    { immediate: true },
  );
  watch(
    () => props.active,
    active => {
      if (active && !hasLoaded.value && !componentsLoading.value) fetchComponents();
    },
  );
  // 只有存在部署 / 销毁中的组件时才刷新，稳定后不再请求。
  usePolling(
    () => {
      if (hasInProgress.value && !loadError.value && !componentsLoading.value) {
        return fetchComponents({ silent: hasLoaded.value });
      }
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
  const STATUS_TEXT_MAP: Record<string, string> = {
    creating: t('创建中'),
    deploying: t('部署中'),
    updating: t('更新中'),
    running: t('运行中'),
    stopped: t('已停止'),
    failed: t('失败'),
    delete_failed: t('删除失败'),
    deleting: t('删除中'),
    undeployed: t('未部署'),
    degraded: t('降级'),
    unknown: t('未知'),
  };
  const STATUS_THEME_MAP: Record<string, StatusTheme> = {
    creating: 'warning',
    deploying: 'warning',
    updating: 'warning',
    running: 'success',
    stopped: '',
    failed: 'danger',
    delete_failed: 'danger',
    deleting: 'warning',
    undeployed: 'info',
    degraded: 'warning',
    unknown: 'info',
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
