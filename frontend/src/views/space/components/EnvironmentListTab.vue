<template>
  <div class="environment-list flex flex-col h-full min-h-0 min-w-0 text-[12px]">
    <div class="gov-toolbar shrink-0">
      <div class="flex items-center flex-wrap gap-2">
        <div
          :aria-label="t('快捷状态筛选')"
          class="env-segment inline-flex rounded-[2px]"
          role="group"
        >
          <button
            v-for="item in quickStatusFilters"
            :key="item.value"
            :aria-pressed="statusFilter === item.value"
            class="env-segment-btn"
            type="button"
            @click="statusFilter = item.value"
          >
            {{ item.label }}
          </button>
        </div>
        <bk-select
          v-model="statusFilter"
          :aria-label="t('状态')"
          class="w-[140px] max-w-full"
          :clearable="false"
        >
          <bk-option
            v-for="opt in envStatusOptions"
            :key="opt.value"
            :label="opt.label"
            :value="opt.value"
          />
        </bk-select>
      </div>
      <bk-input
        v-model="envSearchQuery"
        :aria-label="t('搜索环境名称')"
        class="!w-[220px] min-w-[160px] max-w-full"
        clearable
        :placeholder="t('搜索环境名称')"
      >
        <template #prefix>
          <span class="flex text-(#979ba5) items-center pl-2">
            <search :size="13" />
          </span>
        </template>
      </bk-input>
    </div>

    <div
      ref="tableWrapperRef"
      class="flex-1 min-h-0 min-w-0 overflow-auto"
    >
      <!-- 沿用既有蓝鲸 TDesign 表格与分页、自适应高度适配，避免本轮替换影响既有操作。 -->
      <Table
        class="environment-table"
        :data="environments"
        disable-data-page
        hover
        :loading="loading"
        :max-height="maxHeight"
        :need-custom-scroll="false"
        :pagination="pagination"
        :row-key="environments[0]?.environmentId ? 'environmentId' : 'id'"
        size="small"
        @page-change="onPageChange"
      >
        <TableColumn
          col-key="name"
          min-width="240"
          :title="t('环境名称')"
        >
          <template #default="{ row }">
            <div class="flex flex-col gap-0.5 py-1.5">
              <router-link
                class="text-primary text-[13px] font-semibold no-underline hover:underline [overflow-wrap:anywhere]"
                :to="'/spaces/' + spaceId + '/envs/' + (row.environmentId || row.id)"
              >
                {{ row.displayName || row.name }}
              </router-link>
              <span class="font-mono text-[12px] text-sub [overflow-wrap:anywhere]">{{ row.name }}</span>
            </div>
          </template>
        </TableColumn>

        <TableColumn
          col-key="status"
          :title="t('状态')"
          width="120"
        >
          <template #default="{ row }">
            <StatusDot :status="row.status" />
          </template>
        </TableColumn>

        <TableColumn
          col-key="instanceCount"
          :title="t('实例总数')"
          width="120"
        >
          <template #default="{ row }">
            <span class="font-mono tabular-nums text-title">{{ getInstanceCount(row) ?? '--' }}</span>
          </template>
        </TableColumn>

        <TableColumn
          col-key="createdBy"
          min-width="120"
          :title="t('创建者')"
        >
          <template #default="{ row }">{{ row.createdBy || '--' }}</template>
        </TableColumn>

        <TableColumn
          col-key="createdAt"
          min-width="180"
          :title="t('创建时间')"
        >
          <template #default="{ row }">
            <span class="font-mono tabular-nums text-text-light">{{
              row.createdAt ? formatTime(row.createdAt) : '--'
            }}</span>
          </template>
        </TableColumn>

        <TableColumn
          col-key="operations"
          fixed="right"
          :title="t('操作')"
          width="260"
        >
          <template #default="{ row }">
            <div class="flex items-center gap-2.5 whitespace-nowrap">
              <router-link
                class="text-primary text-[12px] no-underline hover:underline"
                :to="'/spaces/' + spaceId + '/envs/' + (row.environmentId || row.id)"
              >
                {{ t('进入') }}
              </router-link>
              <span
                v-bk-tooltips="{
                  content: t('环境正在发布，请稍后操作'),
                  disabled: row.status !== 'deploying',
                }"
                class="inline-flex"
              >
                <bk-button
                  class="!text-[12px]"
                  :disabled="row.status === 'deploying'"
                  text
                  theme="primary"
                  @click="handleDeployClick(row)"
                >
                  {{ t('发布') }}
                </bk-button>
              </span>
              <router-link
                v-if="!getEditDisabledReason(row.status)"
                class="text-primary text-[12px] no-underline hover:underline"
                :to="routePaths.envEdit(spaceId, row.environmentId || row.id)"
              >
                {{ t('编排') }}
              </router-link>
              <span
                v-else
                v-bk-tooltips="{ content: t(getEditDisabledReason(row.status)) }"
                class="text-sub text-[12px] opacity-50"
              >
                {{ t('编排') }}
              </span>
              <bk-button
                class="!text-[12px]"
                text
                theme="primary"
                @click="openSaveTemplate(row.environmentId || row.id)"
              >
                {{ t('保存为模板') }}
              </bk-button>
              <span
                v-bk-tooltips="{
                  content: getDeleteDisabledReason(row),
                  disabled: !isDeleteDisabled(row),
                }"
                class="inline-flex"
              >
                <bk-button
                  class="!text-[12px]"
                  :disabled="isDeleteDisabled(row)"
                  text
                  theme="danger"
                  @click="openDeleteDialog(row)"
                >
                  {{ t('删除') }}
                </bk-button>
              </span>
            </div>
          </template>
        </TableColumn>
        <template #empty>
          <div
            v-if="!loading"
            class="py-12 px-4 text-content text-center"
            role="status"
          >
            <template v-if="listError">
              <p>{{ t('加载失败，请重试') }}</p>
              <bk-button
                theme="primary"
                @click="fetchEnvironments()"
                >{{ t('重试') }}</bk-button
              >
            </template>
            <template v-else-if="hasFilters">
              <p>{{ t('没有符合条件的环境') }}</p>
              <bk-button
                text
                theme="primary"
                @click="clearFilters"
                >{{ t('清空筛选') }}</bk-button
              >
            </template>
            <template v-else>
              <p>{{ t('暂无环境') }}</p>
              <div class="mt-2 inline-flex items-center justify-center gap-2">
                <bk-button
                  theme="primary"
                  @click="emit('create')"
                  >{{ t('创建环境') }}</bk-button
                >
                <router-link :to="{ path: routePaths.envCreate(spaceId), query: { mode: 'template' } }">
                  <bk-button outline>{{ t('从模板创建') }}</bk-button>
                </router-link>
              </div>
            </template>
          </div>
        </template>
      </Table>
    </div>

    <!-- 发布确认 Dialog - 组件变更列表 -->
    <DeployConfirmDialog
      v-if="deployContext"
      :key="deployContext.key"
      v-model="showDeployDialog"
      :env-name="deployContext.env.displayName || deployContext.env.name || ''"
      :environment-id="deployContext.env.environmentId || deployContext.env.id || ''"
      :space-id="deployContext.spaceId"
      @error="deployContext.onError"
      @success="deployContext.onSuccess"
    />

    <!-- 删除环境 Dialog -->
    <bk-dialog
      v-model:is-show="showDeleteDialog"
      :title="t('删除环境')"
      width="480"
    >
      <div class="bg-[#FFF3E1] border border-warning rounded-sm p-4 mb-5">
        <p class="m-0 mb-2">
          {{ t('您正在删除环境') }} <strong>{{ selectedEnv?.name }}</strong>
        </p>
        <p class="text-xs text-text-light m-0">
          {{ t('删除前请先自行移除该环境下的全部组件并重新部署，完成后方可删除环境。') }}
        </p>
      </div>
      <div class="mb-5">
        <label class="block text-sm mb-2">{{ t('确认删除') }}</label>
        <p class="text-xs text-text-light mb-2">
          {{ t('请输入环境名称') }} <strong>{{ selectedEnv?.name }}</strong> {{ t('以确认') }}
        </p>
        <bk-input
          v-model="deleteForm.confirmName"
          :placeholder="t('请输入环境名称')"
          type="text"
        ></bk-input>
      </div>
      <template #footer>
        <bk-button @click="showDeleteDialog = false">{{ t('取消') }}</bk-button>
        <bk-button
          class="ml-2"
          :disabled="!selectedEnv || deleteForm.confirmName !== selectedEnv.name || isDeleteDisabled(selectedEnv)"
          :loading="deleteLoading"
          theme="danger"
          @click="handleDelete"
          >{{ t('确认删除') }}</bk-button
        >
      </template>
    </bk-dialog>
    <SaveEnvironmentTemplateSideSlider
      v-model:is-show="showSaveTemplate"
      :environment-id="saveTemplateEnvironmentId"
      :space-id="spaceId"
      @saved="handleTemplateSaved"
    />
  </div>
</template>

<script setup lang="ts">
  import { computed, inject, nextTick, onBeforeUnmount, reactive, ref, shallowRef, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/tdesign-ui';
  import { useDebounceFn } from '@vueuse/core';
  import { Message } from 'bkui-vue';
  import { Search } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  import SaveEnvironmentTemplateSideSlider from './SaveEnvironmentTemplateSideSlider.vue';
  import { DeleteEnvironment, ListEnvironments } from '@/api/environmentservice/api';
  import DeployConfirmDialog from '@/components/common/DeployConfirmDialog.vue';
  import StatusDot from '@/components/common/StatusDot.vue';
  import { environmentListStateKey } from '@/composables/useEnvironmentListState';
  import { usePagination } from '@/composables/usePagination';
  import { usePolling } from '@/composables/usePolling';
  import { useTableMaxHeight } from '@/composables/useTableMaxHeight';
  import { routePaths } from '@/router/constants';
  import { loadEnvironmentInstances } from '@/services/componentCatalog';
  import { formatTime } from '@/utils/time';
  import { getEditDisabledReason } from '@/views/environment/editAvailability';

  import type { Environment } from '@/api/environmentservice/types';

  const props = defineProps<{
    active: boolean;
    /** 当前空间 ID */
    spaceId: string;
  }>();

  const emit = defineEmits<{
    (e: 'clone', env: Environment): void;
    (e: 'create'): void;
    (e: 'created'): void;
    (e: 'deleted'): void;
    (e: 'deploy-error', payload: { env: Environment; failureReason: string }): void;
    (e: 'deploy-success', env: Environment): void;
  }>();

  const { t } = useI18n();

  const showSaveTemplate = ref(false);
  const saveTemplateEnvironmentId = ref<string>();
  function handleTemplateSaved() {
    Message({ theme: 'success', message: t('模板已保存') });
  }
  function openSaveTemplate(environmentId?: string) {
    if (!environmentId) return;
    saveTemplateEnvironmentId.value = environmentId;
    showSaveTemplate.value = true;
  }

  // 表格自适应高度
  const tableWrapperRef = ref<HTMLElement>();
  const { maxHeight } = useTableMaxHeight(tableWrapperRef);

  // 环境列表数据
  const loading = ref(false);
  const listError = ref(false);
  const environments = ref<Environment[]>([]);
  const instanceCountMap = ref<Record<string, null | number>>({});
  let requestVersion = 0;
  let fetching = false;
  let disposed = false;

  const listState = inject(environmentListStateKey, null);
  const saved = listState?.value?.spaceId === props.spaceId ? listState.value : null;
  const { pagination, handlePageChange, resetPagination } = usePagination({ defaultPageSize: saved?.pageSize });
  pagination.current = saved?.page ?? 1;
  const envSearchQuery = ref(saved?.keyword ?? '');
  const statusFilter = ref(saved?.status ?? 'all');
  watch(
    [envSearchQuery, statusFilter, () => pagination.current, () => pagination.pageSize],
    () => {
      if (listState)
        listState.value = {
          spaceId: props.spaceId,
          keyword: envSearchQuery.value,
          status: statusFilter.value,
          page: pagination.current,
          pageSize: pagination.pageSize,
        };
    },
    { flush: 'sync' },
  );
  const hasFilters = computed(() => !!envSearchQuery.value || statusFilter.value !== 'all');
  const fetchEnvironments = async (options?: { silent?: boolean }) => {
    if (disposed || (options?.silent && fetching)) return;
    const currentSpaceId = props.spaceId;
    const version = ++requestVersion;
    const query = {
      spaceId: currentSpaceId,
      page: pagination.current,
      pageSize: pagination.pageSize,
      keyword: envSearchQuery.value || undefined,
      status: statusFilter.value === 'all' ? undefined : statusFilter.value,
    };
    // 同时校验请求序号与查询条件，防止空间切换、筛选防抖和卸载后的旧响应回写。
    const isCurrent = () =>
      !disposed &&
      version === requestVersion &&
      currentSpaceId === props.spaceId &&
      query.keyword === (envSearchQuery.value || undefined) &&
      query.status === (statusFilter.value === 'all' ? undefined : statusFilter.value) &&
      query.page === pagination.current &&
      query.pageSize === pagination.pageSize;
    if (!currentSpaceId) {
      environments.value = [];
      instanceCountMap.value = {};
      pagination.total = 0;
      listError.value = true;
      loading.value = false;
      fetching = false;
      return;
    }
    fetching = true;
    if (!options?.silent) {
      loading.value = true;
      listError.value = false;
      environments.value = [];
      instanceCountMap.value = {};
    }
    try {
      const res = await ListEnvironments(query);
      if (!isCurrent()) return;
      environments.value = res.environments || [];
      pagination.total = res.total ?? 0;
      listError.value = false;
      loading.value = false;
      instanceCountMap.value = Object.fromEntries(
        environments.value.map(env => [env.environmentId || env.id || '', null]),
      );

      // 共用目录保证完整分页；未知和失败均保留 null，只有确认零实例才允许删除。
      await Promise.all(
        environments.value.map(async env => {
          const envId = env.environmentId || env.id || '';
          if (!envId) return;
          let count: null | number = null;
          try {
            count = (await loadEnvironmentInstances(currentSpaceId, envId)).length;
          } catch {
            // 完整目录获取失败时不能将部分结果当作零实例。
          }
          if (isCurrent()) instanceCountMap.value[envId] = count;
        }),
      );
    } catch (e) {
      if (!isCurrent()) return;
      environments.value = [];
      instanceCountMap.value = {};
      pagination.total = 0;
      listError.value = true;
      console.error('获取环境列表失败:', e);
    } finally {
      if (version === requestVersion && !disposed) {
        loading.value = false;
        fetching = false;
      }
    }
  };

  // 发布 Dialog 状态
  const showDeployDialog = ref(false);
  const deployContext = shallowRef<null | {
    env: Environment;
    key: string;
    onError: (payload: { failureReason: string }) => void;
    onSuccess: () => void;
    spaceId: string;
  }>(null);
  let deployVersion = 0;

  const handleDeployClick = async (environment: Environment) => {
    showDeployDialog.value = false;
    const env = { ...environment };
    const currentSpaceId = props.spaceId;
    const version = ++deployVersion;
    // 捕获本次发布上下文；切换空间或重新打开弹窗后，迟到结果不再归属当前发布。
    const isCurrent = () => !disposed && version === deployVersion && currentSpaceId === props.spaceId;
    deployContext.value = {
      env,
      spaceId: currentSpaceId,
      key: JSON.stringify([currentSpaceId, env.environmentId || env.id || '', version]),
      onSuccess: () => {
        if (isCurrent()) emit('deploy-success', env);
      },
      onError: payload => {
        if (isCurrent()) emit('deploy-error', { env, failureReason: payload.failureReason });
      },
    };
    const context = deployContext.value;
    // 公共弹窗只监听打开状态变化，须先关闭挂载，再触发 false -> true。
    await nextTick();
    if (isCurrent() && deployContext.value === context) showDeployDialog.value = true;
  };

  const envStatusOptions = computed(() => [
    { label: t('全部状态'), value: 'all' },
    { label: t('创建中'), value: 'creating' },
    { label: t('部署中'), value: 'deploying' },
    { label: t('运行中'), value: 'running' },
    { label: t('部分运行'), value: 'partial_running' },
    { label: t('已停止'), value: 'stopped' },
    { label: t('失败'), value: 'failed' },
    { label: t('删除中'), value: 'deleting' },
    { label: t('已归档'), value: 'archived' },
    { label: t('未部署'), value: 'undeployed' },
    { label: t('未同步'), value: 'out_of_sync' },
  ]);

  // 搜索/筛选时重置到第一页并查询
  const handleSearch = () => {
    resetPagination();
    fetchEnvironments();
  };

  // 搜索关键词防抖触发远程查询
  const debouncedSearch = useDebounceFn((currentSpaceId: string, keyword: string) => {
    if (!disposed && props.spaceId === currentSpaceId && envSearchQuery.value === keyword) handleSearch();
  }, 300);

  // 状态切换和清空搜索立即查询，输入关键词按当前空间防抖。
  watch([statusFilter, envSearchQuery], ([status, keyword], [oldStatus]) => {
    if (status !== oldStatus || !keyword) handleSearch();
    else debouncedSearch(props.spaceId, keyword);
  });

  // 分页
  const onPageChange = handlePageChange(fetchEnvironments);

  const getInstanceCount = (env: Environment) => {
    const envId = env.environmentId || env.id || '';
    return instanceCountMap.value[envId] ?? null;
  };

  const isDeleteDisabled = (env: Environment) => {
    const envId = env.environmentId || env.id;
    const currentEnv = environments.value.find(item => (item.environmentId || item.id) === envId);
    return !envId || !currentEnv || currentEnv.status === 'deploying' || getInstanceCount(currentEnv) !== 0;
  };
  const getDeleteDisabledReason = (env: Environment) => {
    if (env.status === 'deploying') return t('环境正在发布，无法删除');
    if (getInstanceCount(env) === null) return t('实例总数未知，无法删除');
    return t('环境下存在组件，无法删除');
  };
  const clearFilters = () => {
    envSearchQuery.value = '';
    statusFilter.value = 'all';
  };

  // 删除环境
  const showDeleteDialog = ref(false);
  const selectedEnv = ref<Environment | null>(null);
  const deleteLoading = ref(false);
  const deleteForm = reactive({ confirmName: '' });

  const openDeleteDialog = (env: Environment) => {
    if (isDeleteDisabled(env)) return;
    selectedEnv.value = env;
    deleteForm.confirmName = '';
    showDeleteDialog.value = true;
  };

  const handleDelete = async () => {
    if (!selectedEnv.value || isDeleteDisabled(selectedEnv.value) || deleteForm.confirmName !== selectedEnv.value.name)
      return;
    const env = selectedEnv.value;
    const currentSpaceId = props.spaceId;
    const isCurrent = () => !disposed && currentSpaceId === props.spaceId && selectedEnv.value === env;

    try {
      deleteLoading.value = true;
      await DeleteEnvironment({
        spaceId: currentSpaceId,
        environmentId: env.environmentId || env.id,
      });
      if (!isCurrent()) return;
      Message({ theme: 'success', message: t('环境 {name} 已删除', { name: env.name }) });
      showDeleteDialog.value = false;
      selectedEnv.value = null;
      deleteForm.confirmName = '';
      // 刷新环境列表并通知父组件
      fetchEnvironments();
      emit('deleted');
    } catch (e) {
      if (isCurrent()) console.error('删除环境失败:', e);
    } finally {
      if (!disposed && props.spaceId === currentSpaceId) deleteLoading.value = false;
    }
  };

  watch(
    () => props.spaceId,
    (_, previousSpace) => {
      if (previousSpace) {
        clearFilters();
        resetPagination();
      }
      showDeleteDialog.value = false;
      selectedEnv.value = null;
      deleteForm.confirmName = '';
      deleteLoading.value = false;
      showDeployDialog.value = false;
      deployVersion += 1;
      deployContext.value = null;
      fetchEnvironments();
    },
    { immediate: true, flush: 'sync' },
  );

  const quickStatusFilters = computed(() => [
    { value: 'all', label: t('全部') },
    { value: 'running', label: t('运行中') },
    { value: 'deploying', label: t('部署中') },
    { value: 'failed', label: t('失败') },
  ]);

  // 首次列表请求已由空间监听启动，轮询激活时复用进行中的请求。
  usePolling(async () => await fetchEnvironments({ silent: true }), {
    interval: 5000,
    enabled: computed(() => !!props.active),
  });

  onBeforeUnmount(() => {
    disposed = true;
    requestVersion += 1;
  });
</script>

<style scoped>
  .env-segment-btn {
    height: 30px;
    padding: 0 10px;
    border: 1px solid #dcdee5;
    background: #ffffff;
    color: #63656e;
    font-size: 12px;
    margin-left: -1px;
    cursor: pointer;
    white-space: nowrap;
    transition:
      border-color 0.12s,
      background-color 0.12s,
      color 0.12s;
  }
  .env-segment-btn:first-child {
    margin-left: 0;
    border-radius: 2px 0 0 2px;
  }
  .env-segment-btn:last-child {
    border-radius: 0 2px 2px 0;
  }
  .env-segment-btn:hover {
    color: #3a84ff;
  }
  .env-segment-btn[aria-pressed='true'] {
    position: relative;
    z-index: 1;
    border-color: #3a84ff;
    background: #f0f5ff;
    color: #3a84ff;
    font-weight: 500;
  }

  .environment-table :deep(table) {
    min-width: 1060px;
  }

  .environment-table :deep(.t-table__content) {
    overflow: auto;
  }

  .environment-table :deep(th),
  .environment-table :deep(td) {
    font-size: 12px;
  }

  .environment-list :deep(.bk-button),
  .environment-list :deep(.bk-input),
  .environment-list :deep(.bk-select) {
    border-radius: 2px;
  }
</style>
