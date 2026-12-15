<template>
  <div class="flex h-full min-h-0 flex-col text-xs">
    <div class="gov-toolbar shrink-0">
      <bk-button
        theme="primary"
        @click="openForm()"
        >{{ t('新建模板') }}</bk-button
      >
      <div class="flex flex-wrap items-center gap-2">
        <bk-select
          v-model="enabledFilter"
          :aria-label="t('启用状态')"
          class="w-28"
          :clearable="false"
        >
          <bk-option
            id="all"
            :name="t('全部状态')"
          />
          <bk-option
            id="enabled"
            :name="t('已启用')"
          />
          <bk-option
            id="disabled"
            :name="t('已停用')"
          />
        </bk-select>
        <bk-input
          v-model="keyword"
          class="!w-[260px] max-w-full"
          clearable
          :placeholder="t('搜索名称、标识或描述')"
        />
      </div>
    </div>

    <div
      ref="wrapper"
      class="min-h-0 flex-1 overflow-auto"
    >
      <Table
        :data="templates"
        disable-data-page
        hover
        :loading="loading"
        :max-height="maxHeight"
        :need-custom-scroll="false"
        :pagination="pagination"
        row-key="templateId"
        size="small"
        @page-change="onPageChange"
      >
        <TableColumn
          col-key="name"
          min-width="210"
          :title="t('模板名称')"
        >
          <template #default="{ row }">
            <div class="flex flex-col gap-1 py-1">
              <strong class="text-title">{{ row.displayName || row.name }}</strong>
              <div class="flex items-center gap-2">
                <span class="font-mono text-content">{{ row.name }}</span>
                <bk-tag size="small">{{ row.version }}</bk-tag>
              </div>
            </div>
          </template>
        </TableColumn>
        <TableColumn
          col-key="description"
          ellipsis
          min-width="160"
          :title="t('描述')"
        />
        <TableColumn
          col-key="componentCount"
          :title="t('组件数')"
          width="75"
        >
          <template #default="{ row }">{{ row.componentCount ?? 0 }}</template>
        </TableColumn>
        <TableColumn
          col-key="usageCount"
          :title="t('使用次数')"
          width="85"
        >
          <template #default="{ row }">{{ row.usageCount ?? 0 }}</template>
        </TableColumn>
        <TableColumn
          col-key="enabled"
          :title="t('启用')"
          width="77"
        >
          <template #default="{ row }">
            <bk-switcher
              :aria-label="t('启用')"
              :disabled="busy.has(row.templateId)"
              :model-value="!!row.enabled"
              size="small"
              @change="toggle(row, $event)"
            />
          </template>
        </TableColumn>
        <TableColumn
          col-key="updatedBy"
          :title="t('更新人')"
          width="94"
        >
          <template #default="{ row }">{{ row.updatedBy || '—' }}</template>
        </TableColumn>
        <TableColumn
          col-key="updatedAt"
          :title="t('更新时间')"
          width="153"
        >
          <template #default="{ row }">{{ row.updatedAt ? formatTime(row.updatedAt) : '—' }}</template>
        </TableColumn>
        <TableColumn
          col-key="operations"
          :title="t('操作')"
          width="190"
        >
          <template #default="{ row }">
            <div class="flex items-center gap-2">
              <bk-button
                :disabled="!row.enabled"
                text
                theme="primary"
                @click="openCreate(row)"
              >
                {{ t('创建环境') }}
              </bk-button>
              <bk-button
                text
                theme="primary"
                @click="openForm(row.templateId)"
                >{{ t('编辑') }}</bk-button
              >
              <bk-button
                v-bk-tooltips="{ content: t('已使用的模板不能删除'), disabled: !row.usageCount }"
                :disabled="!!row.usageCount"
                text
                theme="danger"
                @click="pendingDelete = row"
                >{{ t('删除') }}</bk-button
              >
            </div>
          </template>
        </TableColumn>
        <template #empty>
          <div
            v-if="!loading"
            class="py-10 text-center text-content"
          >
            <p
              v-if="error"
              class="mb-2"
            >
              {{ error }}
            </p>
            <bk-button
              v-if="error"
              text
              theme="primary"
              @click="load"
              >{{ t('重试') }}</bk-button
            >
            <p v-else>{{ t('暂无环境模板') }}</p>
          </div>
        </template>
      </Table>
    </div>

    <TemplateFormSideSlider
      v-model:is-show="showForm"
      :space-id="spaceId"
      :template-id="editing"
      @saved="handleSaved"
    />
    <AvatarTemplateFormSideSlider
      v-if="avatarView"
      v-model:is-show="showAvatarForm"
      :space-id="spaceId"
      :template-id="editing"
      @saved="handleSaved"
      @use-yaml="openYamlForm"
    />
    <CreateEnvironmentFromTemplateSideSlider
      v-model:is-show="showCreate"
      :space-id="spaceId"
      :template-id="selectedTemplate"
      @created="load"
    />
    <bk-dialog
      :confirm-loading="deleting"
      :is-show="!!pendingDelete"
      theme="danger"
      :title="t('删除模板')"
      @closed="pendingDelete = undefined"
      @confirm="remove"
    >
      {{ t('确认删除环境模板') }} {{ pendingDelete?.displayName || pendingDelete?.name }}？
    </bk-dialog>
  </div>
</template>

<script setup lang="ts">
  import { onBeforeUnmount, ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/tdesign-ui';
  import { useDebounceFn } from '@vueuse/core';
  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';

  import CreateEnvironmentFromTemplateSideSlider from './CreateEnvironmentFromTemplateSideSlider.vue';
  import TemplateFormSideSlider from './TemplateFormSideSlider.vue';
  import { DeleteTemplate, ListTemplates, SetTemplateEnabled } from '@/api/environmentservice/api';
  import { extractErrorMessage } from '@/api/errors';
  import { usePagination } from '@/composables/usePagination';
  import { useTableMaxHeight } from '@/composables/useTableMaxHeight';
  import { formatTime } from '@/utils/time';
  import AvatarTemplateFormSideSlider from '@/views/workbench/components/AvatarTemplateFormSideSlider.vue';

  import type { EnvironmentTemplate } from '@/api/environmentservice/types';

  const props = defineProps<{ avatarView?: boolean; spaceId: string }>();
  const { t } = useI18n();
  const wrapper = ref<HTMLElement>();
  const { maxHeight } = useTableMaxHeight(wrapper);
  const { pagination, handlePageChange, resetPagination } = usePagination();
  const templates = ref<EnvironmentTemplate[]>([]);
  const keyword = ref('');
  const enabledFilter = ref('all');
  const loading = ref(false);
  const error = ref('');
  const showForm = ref(false);
  const showAvatarForm = ref(false);
  const showCreate = ref(false);
  const editing = ref<string>();
  const selectedTemplate = ref<string>();
  const pendingDelete = ref<EnvironmentTemplate>();
  const deleting = ref(false);
  const busy = ref(new Set<string>());
  let loadVersion = 0;
  let disposed = false;

  async function load() {
    if (disposed || !props.spaceId) return;
    const version = ++loadVersion;
    loading.value = true;
    error.value = '';
    try {
      const result = await ListTemplates({
        spaceId: props.spaceId,
        keyword: keyword.value.trim(),
        page: pagination.current,
        pageSize: pagination.pageSize,
        enabled: enabledFilter.value === 'all' ? undefined : enabledFilter.value === 'enabled',
      });
      if (version !== loadVersion) return;
      pagination.total = result.total ?? 0;
      templates.value = result.templates || [];
    } catch (err) {
      if (version !== loadVersion) return;
      templates.value = [];
      pagination.total = 0;
      error.value = extractErrorMessage(err);
    } finally {
      if (version === loadVersion) loading.value = false;
    }
  }

  const search = useDebounceFn(() => {
    resetPagination();
    void load();
  }, 250);

  watch(keyword, () => search());
  watch(
    () => props.avatarView,
    enabled => {
      if (!enabled) showAvatarForm.value = false;
    },
  );
  watch(
    [enabledFilter, () => props.spaceId],
    () => {
      resetPagination();
      void load();
    },
    { immediate: true },
  );
  onBeforeUnmount(() => {
    disposed = true;
    loadVersion++;
  });

  function handleSaved() {
    Message({ theme: 'success', message: t('模板已保存') });
    void load();
  }
  const onPageChange = handlePageChange(load);
  function openCreate(row: EnvironmentTemplate) {
    selectedTemplate.value = row.templateId;
    showCreate.value = true;
  }
  function openForm(id?: string) {
    editing.value = id;
    if (props.avatarView) {
      showAvatarForm.value = true;
    } else {
      showForm.value = true;
    }
  }
  function openYamlForm() {
    showAvatarForm.value = false;
    showForm.value = true;
  }
  async function remove() {
    const templateId = pendingDelete.value?.templateId;
    if (!templateId || deleting.value) return;
    deleting.value = true;
    try {
      await DeleteTemplate({ spaceId: props.spaceId, templateId });
      pendingDelete.value = undefined;
      if (templates.value.length === 1 && pagination.current > 1) pagination.current--;
      await load();
    } catch (err) {
      Message({ theme: 'error', message: extractErrorMessage(err) });
    } finally {
      deleting.value = false;
    }
  }
  async function toggle(row: EnvironmentTemplate, enabled: boolean) {
    const templateId = row.templateId;
    if (!templateId || busy.value.has(templateId)) return;
    busy.value.add(templateId);
    const previous = row.enabled;
    row.enabled = enabled;
    try {
      await SetTemplateEnabled({ spaceId: props.spaceId, templateId, enabled });
      await load();
    } catch (err) {
      row.enabled = previous;
      Message({ theme: 'error', message: extractErrorMessage(err) });
    } finally {
      busy.value.delete(templateId);
    }
  }
</script>
