<template>
  <div class="gov-toolbar shrink-0">
    <bk-button
      v-bk-tooltips="{
        content: t('无权限'),
        disabled: canManage,
      }"
      data-testid="create-credential"
      :disabled="!canManage"
      theme="primary"
      @click="openCreate"
    >
      <template #icon>
        <Plus :size="14" />
      </template>
      {{ t('新建凭证') }}
    </bk-button>
    <bk-input
      v-model="searchKeyword"
      class="!w-[260px] max-w-full"
      clearable
      :placeholder="t('搜索凭证名称')"
    >
      <template #prefix>
        <span class="flex text-[#979ba5] items-center pl-2">
          <Search :size="13" />
        </span>
      </template>
    </bk-input>
  </div>

  <div
    ref="tableWrapperRef"
    class="flex-1 min-h-0"
  >
    <Table
      class="text-xs"
      :data="credentials"
      hover
      :loading="isLoading"
      :max-height="maxHeight"
      :pagination="pagination"
      row-key="id"
      size="small"
      @page-change="onPageChange"
    >
      <TableColumn
        col-key="name"
        min-width="280"
        :title="t('凭证名称')"
      >
        <template #default="{ row }">
          <div class="flex items-center gap-1">
            <span class="font-medium text-title">{{ formatCredentialName(row) }}</span>
            <bk-button
              v-bk-tooltips="{ content: t('复制凭证 ID') }"
              text
              theme="primary"
              @click="copyCredentialId(row)"
            >
              <Copy :size="13" />
            </bk-button>
          </div>
        </template>
      </TableColumn>

      <TableColumn
        col-key="type"
        min-width="120"
        :title="t('类型')"
      >
        <template #default="{ row }">{{ typeName(row.type) }}</template>
      </TableColumn>

      <TableColumn
        col-key="status"
        min-width="100"
        :title="t('状态')"
      >
        <template #default="{ row }">
          <bk-tag :theme="row.status === 'active' ? 'success' : ''">
            {{ statusLabel(row.status) }}
          </bk-tag>
        </template>
      </TableColumn>

      <TableColumn
        col-key="updatedAt"
        min-width="180"
        :title="t('更新时间')"
      >
        <template #default="{ row }">
          <span class="font-mono tabular-nums text-text-light">{{ formatTime(row.updatedAt) }}</span>
        </template>
      </TableColumn>

      <TableColumn
        col-key="operations"
        fixed="right"
        :title="t('操作')"
        width="180"
      >
        <template #default="{ row }">
          <div class="flex gap-3">
            <bk-button
              v-bk-tooltips="{ content: t('无权限'), disabled: canManage }"
              :disabled="!canManage"
              text
              theme="primary"
              @click="openEdit(row)"
            >
              {{ t('编辑') }}
            </bk-button>
            <bk-button
              v-bk-tooltips="{ content: t('无权限'), disabled: canManage }"
              :disabled="!canManage"
              text
              theme="primary"
              @click="toggleStatus(row)"
            >
              {{ row.status === 'active' ? t('禁用') : t('启用') }}
            </bk-button>
            <bk-button
              v-bk-tooltips="{ content: t('无权限'), disabled: canManage }"
              :disabled="!canManage"
              text
              theme="primary"
              @click="confirmDelete(row)"
            >
              {{ t('删除') }}
            </bk-button>
          </div>
        </template>
      </TableColumn>
    </Table>
  </div>

  <bk-dialog
    v-model:is-show="showDeleteDialog"
    header-align="left"
    :quick-close="false"
    theme="danger"
    :title="t('确认删除凭证')"
    :width="480"
  >
    <div class="bg-[#FFF3E1] border border-warning rounded-sm p-4">
      <p class="m-0 mb-2">
        {{ t('确定要删除凭证') }} <strong>{{ pendingDelete?.displayName || pendingDelete?.name }}</strong>
        {{ t('吗？') }}
      </p>
      <p class="text-xs text-text-light m-0">
        {{ t('删除后引用该凭证的组件将在下次部署时失败，且不可恢复。') }}
      </p>
    </div>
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

  <CredentialFormSideSlider
    v-model:is-show="showForm"
    :credential="editing"
    :space-id="spaceId"
    :types="types"
    :types-loading="typesLoading"
    @success="fetchCredentials"
  />
</template>

<script setup lang="ts">
  import { onMounted, ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/tdesign-ui';
  import { useClipboard, useDebounceFn } from '@vueuse/core';
  import { Message } from 'bkui-vue';
  import { Copy, Plus, Search } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  import CredentialFormSideSlider from './CredentialFormSideSlider.vue';
  import {
    DeleteCredential,
    DisableCredential,
    EnableCredential,
    ListCredentials,
    ListCredentialTypes,
  } from '@/api/credentialservice/api';
  import { CheckPermission } from '@/api/memberservice/api';
  import { usePagination } from '@/composables/usePagination';
  import { useTableMaxHeight } from '@/composables/useTableMaxHeight';
  import { useUser } from '@/composables/useUser';

  import type { Credential, CredentialType } from '@/api/credentialservice/types';

  const props = defineProps<{
    spaceId: string;
  }>();

  const { t } = useI18n();
  const { user } = useUser();
  const { copy } = useClipboard({ legacy: true });

  const tableWrapperRef = ref<HTMLElement>();
  const { maxHeight } = useTableMaxHeight(tableWrapperRef);
  const { pagination, handlePageChange, resetPagination } = usePagination();

  const credentials = ref<Credential[]>([]);
  const isLoading = ref(false);
  const searchKeyword = ref('');

  const types = ref<CredentialType[]>([]);
  const typesLoading = ref(false);

  const canManage = ref(false);

  const showForm = ref(false);
  const editing = ref<Credential | null>(null);

  const showDeleteDialog = ref(false);
  const pendingDelete = ref<Credential | null>(null);
  const deleteLoading = ref(false);

  const formatCredentialName = (row: Credential) => {
    const name = row.name || '--';
    const displayName = row.displayName?.trim();
    return displayName && displayName !== row.name ? `${displayName}（${name}）` : name;
  };

  const typeName = (code?: string) => types.value.find(item => item.code === code)?.name || code || '--';

  const statusLabel = (status?: string) => {
    const labels: Record<string, string> = {
      active: t('已启用'),
      disabled: t('已禁用'),
      expired: t('已过期'),
    };
    return labels[status || ''] || status || '--';
  };

  const formatTime = (value?: Date | string) => (value ? new Date(value).toLocaleString() : '--');

  const fetchCredentials = async () => {
    isLoading.value = true;
    const resp = await ListCredentials({
      spaceId: props.spaceId,
      keyword: searchKeyword.value.trim() || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
    }).catch(() => ({ credentials: [], total: 0 }));
    credentials.value = resp.credentials || [];
    pagination.total = resp.total || 0;
    isLoading.value = false;
  };

  const fetchTypes = async () => {
    typesLoading.value = true;
    const resp = await ListCredentialTypes({}).catch(() => ({ types: [] }));
    types.value = resp.types || [];
    typesLoading.value = false;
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

  const onPageChange = handlePageChange(fetchCredentials);

  const debouncedSearch = useDebounceFn(() => {
    resetPagination();
    fetchCredentials();
  }, 300);

  const openCreate = () => {
    editing.value = null;
    showForm.value = true;
  };

  const openEdit = (row: Credential) => {
    editing.value = row;
    showForm.value = true;
  };

  const copyCredentialId = async (row: Credential) => {
    if (!row.id) return;
    await copy(row.id);
    Message({ theme: 'success', message: t('凭证 ID 已复制') });
  };

  const toggleStatus = async (row: Credential) => {
    const request = { spaceId: props.spaceId, credentialId: row.id };
    const active = row.status === 'active';
    await (active ? DisableCredential(request) : EnableCredential(request))
      .then(() => {
        Message({ theme: 'success', message: active ? t('凭证已禁用') : t('凭证已启用') });
        fetchCredentials();
      })
      .catch(() => {});
  };

  const confirmDelete = (row: Credential) => {
    pendingDelete.value = row;
    showDeleteDialog.value = true;
  };

  const handleDelete = async () => {
    if (!pendingDelete.value) return;
    deleteLoading.value = true;
    await DeleteCredential({ spaceId: props.spaceId, credentialId: pendingDelete.value.id })
      .then(() => {
        Message({ theme: 'success', message: t('凭证已删除') });
        showDeleteDialog.value = false;
        pendingDelete.value = null;
        fetchCredentials();
      })
      .catch(() => {})
      .finally(() => {
        deleteLoading.value = false;
      });
  };

  watch(searchKeyword, () => {
    debouncedSearch();
  });

  watch(
    () => props.spaceId,
    (newId, oldId) => {
      if (newId && newId !== oldId) {
        resetPagination();
        fetchCredentials();
        checkPermission();
      }
    },
  );

  watch(
    () => user.value,
    () => {
      checkPermission();
    },
  );

  onMounted(() => {
    fetchTypes();
    if (props.spaceId) {
      fetchCredentials();
      checkPermission();
    }
  });
</script>
