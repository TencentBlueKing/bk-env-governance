<template>
  <div class="shrink-0 flex gap-4 mb-5 items-center">
    <bk-input
      v-model="envSearchQuery"
      class="!w-100 min-w-40"
      clearable
      :placeholder="t('搜索环境名称')"
    >
      <template #prefix>
        <span class="flex text-(#c4c6cc) items-center pl-2">
          <search :size="14" />
        </span>
      </template>
    </bk-input>
    <bk-select
      v-model="statusFilter"
      class="w-45"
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

  <div
    ref="tableWrapperRef"
    class="flex-1 min-h-0"
  >
    <Table
      class="border border-[#cac9c9]"
      :data="environments"
      hover
      :loading="loading"
      :max-height="maxHeight"
      :pagination="pagination"
      row-key="id"
      size="small"
      @page-change="onPageChange"
    >
      <TableColumn
        col-key="name"
        min-width="160"
        :title="t('环境名称')"
      >
        <template #default="{ row }">
          <div class="flex flex-col line-height-4 py-2">
            <router-link
              class="text-primary no-underline"
              :to="'/spaces/' + spaceId + '/envs/' + (row.environmentId || row.id)"
            >
              {{ row.displayName || row.name }}
            </router-link>
            <span class="text-[#c4c6cc]">{{ row.name }}</span>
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
        :title="t('组件数')"
        width="100"
      >
        <template #default="{ row }">
          {{ instanceCountMap[row.environmentId || row.id] ?? 0 }}
        </template>
      </TableColumn>

      <TableColumn
        col-key="healthScore"
        min-width="140"
        :title="t('健康评分')"
      >
        <template #default="{ row }">
          <div class="flex items-center gap-2">
            <bk-progress
              :percent="row.statistics?.healthScore ?? 100"
              :show-text="false"
            />
            <span>{{ row.statistics?.healthScore ?? 100 }}</span>
          </div>
        </template>
      </TableColumn>

      <TableColumn
        col-key="createdBy"
        min-width="100"
        :title="t('创建者')"
      />

      <TableColumn
        col-key="updatedAt"
        min-width="160"
        :title="t('最后更新')"
      >
        <template #default="{ row }">
          {{ formatTime(row.updatedAt) }}
        </template>
      </TableColumn>

      <TableColumn
        col-key="operations"
        fixed="right"
        :title="t('操作')"
        width="220"
      >
        <template #default="{ row }">
          <div class="flex gap-3">
            <bk-button
              v-bk-tooltips="{
                content: t('环境正在发布，无法删除'),
                disabled: row.status !== 'deploying',
              }"
              :disabled="row.status === 'deploying'"
              text
              theme="primary"
              @click="handleDeployClick(row)"
            >
              {{ t('发布') }}
            </bk-button>
            <bk-button
              v-bk-tooltips="{
                content: t('环境正在发布，无法删除'),
                disabled: row.status !== 'deploying',
              }"
              :disabled="row.status === 'deploying'"
              text
              theme="primary"
              @click="emit('edit-canvas', row)"
            >
              {{ t('编排') }}
            </bk-button>
            <bk-button
              v-bk-tooltips="{
                content: getInstanceCount(row) > 0 ? t('环境下存在组件，无法删除') : t('环境正在发布，无法删除'),
                disabled: row.status !== 'deploying' && getInstanceCount(row) === 0,
              }"
              :disabled="row.status === 'deploying' || getInstanceCount(row) > 0"
              text
              theme="danger"
              @click="openDeleteDialog(row)"
            >
              {{ t('删除') }}
            </bk-button>
          </div>
        </template>
      </TableColumn>
    </Table>
  </div>

  <!-- 发布确认 Dialog - 组件变更列表 -->
  <DeployConfirmDialog
    v-model="showDeployDialog"
    :env-name="pendingDeployEnv?.displayName || pendingDeployEnv?.name || ''"
    :environment-id="pendingDeployEnv?.environmentId || pendingDeployEnv?.id || ''"
    :space-id="spaceId"
    @error="onDeployError"
    @success="onDeploySuccess"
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
        :disabled="deleteForm.confirmName !== selectedEnv?.name"
        :loading="deleteLoading"
        theme="danger"
        @click="handleDelete"
        >{{ t('确认删除') }}</bk-button
      >
    </template>
  </bk-dialog>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/tdesign-ui';
  import { useDebounceFn } from '@vueuse/core';
  import { Message } from 'bkui-vue';
  import { Search } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  import { ListInstances } from '@/api/componentservice/api';
  import { DeleteEnvironment, ListEnvironments } from '@/api/environmentservice/api';
  import { Environment } from '@/api/environmentservice/types';
  import DeployConfirmDialog from '@/components/common/DeployConfirmDialog.vue';
  import StatusDot from '@/components/common/StatusDot.vue';
  import { usePagination } from '@/composables/usePagination';
  import { usePolling } from '@/composables/usePolling';
  import { useTableMaxHeight } from '@/composables/useTableMaxHeight';
  import { formatTime } from '@/utils/time';

  const props = defineProps<{
    active: boolean;
    /** 当前空间 ID */
    spaceId: string;
  }>();

  const emit = defineEmits<{
    (e: 'clone', env: Environment): void;
    (e: 'create'): void;
    (e: 'deleted'): void;
    (e: 'deploy-error', payload: { env: Environment; failureReason: string }): void;
    (e: 'deploy-success', env: Environment): void;
    (e: 'edit-canvas', env: Environment): void;
  }>();

  const { t } = useI18n();

  // 表格自适应高度
  const tableWrapperRef = ref<HTMLElement>();
  const { maxHeight } = useTableMaxHeight(tableWrapperRef);

  // 环境列表数据
  const loading = ref(false);
  const environments = ref<Environment[]>([]);
  const instanceCountMap = ref<Record<string, number>>({});

  // 分页（TDesign 格式：current / pageSize / total）
  const { pagination, handlePageChange, resetPagination } = usePagination();

  /** 分页获取环境下的全部实例，返回实例总数 */
  const listAllInstancesInEnvironment = async (currentSpaceId: string, currentEnvironmentId: string) => {
    if (!currentSpaceId || !currentEnvironmentId) {
      return 0;
    }
    const pageSize = 200;
    let page = 1;
    let total = 0;
    let loaded = 0;

    while (true) {
      const resp = await ListInstances({
        spaceId: currentSpaceId,
        environmentId: currentEnvironmentId,
        page,
        pageSize: pageSize,
      });
      const instances = resp.instances || [];
      loaded += instances.length;

      const respTotal = Number(resp.total);
      if (Number.isFinite(respTotal) && respTotal >= 0) {
        total = respTotal;
      }

      if (instances.length === 0) break;
      if (total > 0 && loaded >= total) break;
      if (instances.length < pageSize && total === 0) break;

      page += 1;
    }

    return total > 0 ? total : loaded;
  };

  // 筛选状态（组件内部管理）
  const envSearchQuery = ref('');
  const statusFilter = ref('all');
  const fetchEnvironments = async (options?: { silent?: boolean }) => {
    const currentSpaceId = props.spaceId;
    if (!currentSpaceId) return;
    if (!options?.silent) {
      loading.value = true;
    }
    try {
      const res = await ListEnvironments({
        spaceId: currentSpaceId,
        page: pagination.current,
        pageSize: pagination.pageSize,
        keyword: envSearchQuery.value || undefined,
        status: statusFilter.value === 'all' ? undefined : statusFilter.value,
      });
      environments.value = res.environments || [];
      pagination.total = res.total || 0;

      // 并发获取每个环境的组件实例数
      const countEntries = await Promise.all(
        environments.value.map(async env => {
          const envId = env.environmentId || env.id || '';
          if (!envId) return [envId, 0] as const;
          try {
            const count = await listAllInstancesInEnvironment(currentSpaceId, envId);
            return [envId, count] as const;
          } catch {
            return [envId, 0] as const;
          }
        }),
      );
      instanceCountMap.value = Object.fromEntries(countEntries);
    } catch (e) {
      console.error('获取环境列表失败:', e);
    } finally {
      if (!options?.silent) {
        loading.value = false;
      }
    }
  };

  onMounted(() => {
    fetchEnvironments();
  });

  watch(
    () => props.spaceId,
    () => {
      fetchEnvironments();
    },
  );

  // 轮询刷新环境列表
  usePolling(async () => await fetchEnvironments({ silent: true }), {
    interval: 5000,
    enabled: computed(() => !!props.active),
  });

  // 发布 Dialog 状态
  const showDeployDialog = ref(false);
  const pendingDeployEnv = ref<Environment | null>(null);

  const handleDeployClick = (env: Environment) => {
    pendingDeployEnv.value = env;
    showDeployDialog.value = true;
  };

  const onDeploySuccess = () => {
    if (pendingDeployEnv.value) {
      emit('deploy-success', pendingDeployEnv.value);
    }
  };

  const onDeployError = (payload: { failureReason: string }) => {
    if (pendingDeployEnv.value) {
      emit('deploy-error', { env: pendingDeployEnv.value, failureReason: payload.failureReason });
    }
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
  const debouncedSearch = useDebounceFn(() => {
    handleSearch();
  }, 300);

  // 状态筛选立即触发
  watch(statusFilter, () => {
    handleSearch();
  });

  // 关键词搜索防抖触发
  watch(envSearchQuery, () => {
    debouncedSearch();
  });

  // 分页
  const onPageChange = handlePageChange(fetchEnvironments);

  const getInstanceCount = (env: Environment) => {
    const envId = env.environmentId || env.id || '';
    return instanceCountMap.value[envId] ?? 0;
  };

  // 删除环境
  const showDeleteDialog = ref(false);
  const selectedEnv = ref<Environment | null>(null);
  const deleteLoading = ref(false);
  const deleteForm = reactive({ confirmName: '' });

  const openDeleteDialog = (env: Environment) => {
    selectedEnv.value = env;
    deleteForm.confirmName = '';
    showDeleteDialog.value = true;
  };

  const handleDelete = async () => {
    if (!selectedEnv.value) return;

    try {
      deleteLoading.value = true;
      await DeleteEnvironment({
        spaceId: props.spaceId,
        environmentId: selectedEnv.value.environmentId || selectedEnv.value.id,
      });
      Message({ theme: 'success', message: t('环境 {name} 已删除', { name: selectedEnv.value.name }) });
      showDeleteDialog.value = false;
      selectedEnv.value = null;
      deleteForm.confirmName = '';
      // 刷新环境列表并通知父组件
      fetchEnvironments();
      emit('deleted');
    } catch (e) {
      console.error('删除环境失败:', e);
    } finally {
      deleteLoading.value = false;
    }
  };
</script>
