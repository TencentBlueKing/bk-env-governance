<template>
  <div class="h-full min-h-0 min-w-0 flex flex-col">
    <div class="gov-toolbar shrink-0">
      <bk-button
        v-bk-tooltips="{ content: t('仅空间管理员可维护配置集'), disabled: canManage }"
        data-testid="create-configset"
        :disabled="!canManage"
        theme="primary"
        @click="openCreate"
      >
        <template #icon>
          <Plus :size="14" />
        </template>
        {{ t('新建配置集') }}
      </bk-button>
      <bk-input
        v-model="keyword"
        class="!w-[260px] max-w-full"
        clearable
        :placeholder="t('搜索配置集名称')"
        type="search"
      />
    </div>

    <div
      ref="tableWrapperRef"
      class="flex-1 min-h-0"
    >
      <Table
        class="text-xs"
        :data="configSets"
        hover
        :loading="loading"
        :max-height="maxHeight"
        :pagination="pagination"
        row-key="configSetId"
        size="small"
        @page-change="onPageChange"
      >
        <TableColumn
          col-key="name"
          min-width="240"
          :title="t('配置集名称')"
        >
          <template #default="{ row }">
            <div class="flex flex-col gap-0.5 py-1.5 min-w-0">
              <bk-button
                class="!justify-start font-mono font-semibold"
                data-testid="configset-name-link"
                text
                theme="primary"
                @click="openEdit(row)"
              >
                {{ row.name }}
              </bk-button>
              <span
                v-if="row.displayName && row.displayName !== row.name"
                class="truncate text-sub"
                >{{ row.displayName }}</span
              >
            </div>
          </template>
        </TableColumn>
        <TableColumn
          col-key="fileCount"
          :title="t('文件数')"
          width="100"
        >
          <template #default="{ row }">
            <span class="font-mono tabular-nums text-title">{{ row.fileCount ?? 0 }}</span>
          </template>
        </TableColumn>
        <TableColumn
          col-key="referenceCount"
          :title="t('被引用数')"
          width="100"
        >
          <template #default="{ row }">
            <span class="font-mono tabular-nums text-title">{{ row.referenceCount ?? 0 }}</span>
          </template>
        </TableColumn>
        <TableColumn
          col-key="updatedBy"
          :title="t('更新人')"
          width="140"
        />
        <TableColumn
          col-key="updatedAt"
          :title="t('更新时间')"
          width="180"
        >
          <template #default="{ row }">
            <span class="font-mono tabular-nums text-text-light">{{ formatTime(row.updatedAt) }}</span>
          </template>
        </TableColumn>
        <TableColumn
          col-key="operations"
          fixed="right"
          :title="t('操作')"
          width="160"
        >
          <template #default="{ row }">
            <div class="flex gap-2.5">
              <bk-button
                class="!text-[12px]"
                text
                theme="primary"
                @click="openEdit(row)"
              >
                {{ canManage ? t('编辑') : t('查看') }}
              </bk-button>
              <bk-button
                v-bk-tooltips="{
                  content: row.referenceCount ? t('配置集仍被引用，无法删除') : t('无权限'),
                  disabled: canManage && !row.referenceCount,
                }"
                class="!text-[12px]"
                :disabled="!canManage || !!row.referenceCount"
                text
                theme="danger"
                @click="confirmDelete(row)"
              >
                {{ t('删除') }}
              </bk-button>
            </div>
          </template>
        </TableColumn>
        <template #empty>
          <div class="flex flex-col items-center justify-center gap-2 py-12 text-content">
            <span>{{ keyword ? t('无搜索结果') : t('空间暂无配置集') }}</span>
            <span
              v-if="!keyword"
              class="text-sub"
            >
              {{ t('配置集用于在多套环境间复用脚本与配置文件正文') }}
            </span>
          </div>
        </template>
      </Table>
    </div>

    <bk-dialog
      v-model:is-show="showDeleteDialog"
      header-align="left"
      :quick-close="false"
      theme="danger"
      :title="t('确认删除配置集')"
      :width="480"
    >
      <p class="m-0">
        {{ t('删除后配置集 {name} 的全部版本将被清除且不可恢复。', { name: pendingDelete?.name || '' }) }}
      </p>
      <template #footer>
        <bk-button @click="showDeleteDialog = false">{{ t('取消') }}</bk-button>
        <bk-button
          class="ml-2"
          :loading="deleteLoading"
          theme="danger"
          @click="handleDelete"
        >
          {{ t('确认删除') }}
        </bk-button>
      </template>
    </bk-dialog>

    <ConfigSetFormSideSlider
      :key="`${spaceId}/${editing}`"
      v-model:is-show="showForm"
      :config-set-name="editing"
      :readonly="!canManage"
      :space-id="spaceId"
      @success="fetchConfigSets"
    />
  </div>
</template>

<script setup lang="ts">
  import { ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/tdesign-ui';
  import { useDebounceFn } from '@vueuse/core';
  import { Message } from 'bkui-vue';
  import { Plus } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  import ConfigSetFormSideSlider from './ConfigSetFormSideSlider.vue';
  import { DeleteConfigSet, ListConfigSets } from '@/api/configsetservice/api';
  import { CheckPermission } from '@/api/memberservice/api';
  import { usePagination } from '@/composables/usePagination';
  import { useTableMaxHeight } from '@/composables/useTableMaxHeight';
  import { useUser } from '@/composables/useUser';
  import { formatTime } from '@/utils/time';

  import type { ConfigSet } from '@/api/environmentservice/types';

  defineOptions({ name: 'ConfigSetManagementTab' });
  const props = defineProps<{ active: boolean; spaceId: string }>();

  const { t } = useI18n();
  const { user } = useUser();
  const tableWrapperRef = ref<HTMLElement>();
  const { maxHeight } = useTableMaxHeight(tableWrapperRef);
  const { pagination, handlePageChange, resetPagination } = usePagination();

  const configSets = ref<ConfigSet[]>([]);
  const loading = ref(false);
  const loaded = ref(false);
  const keyword = ref('');
  const canManage = ref(false);
  const showForm = ref(false);
  const editing = ref<string | undefined>(undefined);
  const showDeleteDialog = ref(false);
  const pendingDelete = ref<ConfigSet | null>(null);
  const deleteLoading = ref(false);
  let requestVersion = 0;

  const fetchConfigSets = async () => {
    const currentSpaceId = props.spaceId;
    if (!currentSpaceId) return;
    const version = ++requestVersion;
    loading.value = true;
    const resp = await ListConfigSets({
      spaceId: currentSpaceId,
      keyword: keyword.value.trim() || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
    }).catch(() => ({ configSets: [], total: 0 }));
    if (version !== requestVersion) return;
    configSets.value = resp.configSets || [];
    pagination.total = Number(resp.total || 0);
    loading.value = false;
    loaded.value = true;
  };

  const checkPermission = async () => {
    const username = user.value?.username;
    if (!props.spaceId || !username) {
      canManage.value = false;
      return;
    }
    const resp = await CheckPermission({
      spaceId: props.spaceId,
      userId: username,
      permission: 'space:update',
    }).catch(() => ({ allowed: false }));
    canManage.value = !!resp.allowed;
  };

  const onPageChange = handlePageChange(fetchConfigSets);
  const debouncedSearch = useDebounceFn(() => {
    resetPagination();
    fetchConfigSets();
  }, 300);
  watch(keyword, () => debouncedSearch());

  const openCreate = () => {
    editing.value = undefined;
    showForm.value = true;
  };
  const openEdit = (row: ConfigSet) => {
    editing.value = row.name;
    showForm.value = true;
  };
  const confirmDelete = (row: ConfigSet) => {
    pendingDelete.value = row;
    showDeleteDialog.value = true;
  };
  const handleDelete = async () => {
    if (!pendingDelete.value?.name) return;
    deleteLoading.value = true;
    await DeleteConfigSet({ spaceId: props.spaceId, name: pendingDelete.value.name })
      .then(() => {
        Message({ theme: 'success', message: t('配置集已删除') });
        showDeleteDialog.value = false;
        pendingDelete.value = null;
        fetchConfigSets();
      })
      .catch(() => {})
      .finally(() => {
        deleteLoading.value = false;
      });
  };

  watch(
    () => [props.spaceId, props.active] as const,
    ([spaceId, active], previous) => {
      if (previous && previous[0] !== spaceId) {
        loaded.value = false;
        configSets.value = [];
        resetPagination();
      }
      if (active && spaceId && !loaded.value) {
        fetchConfigSets();
        checkPermission();
      }
    },
    { immediate: true },
  );
  watch(
    () => user.value,
    () => checkPermission(),
  );

  defineExpose({ fetchConfigSets });
</script>

<style scoped>
  :deep(.t-table) {
    font-size: 12px;
  }
</style>
