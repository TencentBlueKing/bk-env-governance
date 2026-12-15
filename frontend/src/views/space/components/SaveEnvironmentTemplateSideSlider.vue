<template>
  <bk-sideslider
    :is-show="isShow"
    :quick-close="false"
    :title="t('保存为模板')"
    :width="720"
    @update:is-show="isShow = $event"
  >
    <div class="p-6">
      <bk-form
        form-type="vertical"
        :model="form"
      >
        <bk-form-item
          :label="t('来源环境')"
          required
        >
          <bk-select
            v-model="form.environmentId"
            :clearable="false"
            filterable
            :loading="loading"
          >
            <bk-option
              v-for="env in environments"
              :id="env.environmentId"
              :key="env.environmentId"
              :name="env.displayName || env.name"
            />
          </bk-select>
        </bk-form-item>
        <div class="grid grid-cols-2 gap-x-4">
          <bk-form-item
            :label="t('模板标识')"
            required
            ><bk-input v-model="form.name"
          /></bk-form-item>
          <bk-form-item
            :label="t('显示名称')"
            required
            ><bk-input v-model="form.displayName"
          /></bk-form-item>
          <bk-form-item
            :label="t('版本')"
            required
            ><bk-input
              v-model="form.version"
              :maxlength="32"
          /></bk-form-item>
        </div>
        <bk-form-item :label="t('描述')"
          ><bk-input
            v-model="form.description"
            type="textarea"
        /></bk-form-item>
        <bk-form-item>
          <bk-checkbox v-model="form.extractVariables">{{ t('提取模板参数定义') }}</bk-checkbox>
        </bk-form-item>
      </bk-form>
      <bk-button
        :disabled="!form.environmentId || saving"
        :loading="previewLoading"
        @click="loadPreview"
      >
        {{ t('预览导出 YAML') }}
      </bk-button>
      <pre
        v-if="previewYaml"
        class="mt-3 max-h-80 overflow-auto rounded-sm bg-[#f5f7fa] p-3 text-xs"
        >{{ previewYaml }}</pre
      >
      <p
        v-if="error"
        class="mt-3 text-danger"
        role="alert"
      >
        {{ error }}
      </p>
    </div>
    <template #footer>
      <bk-button
        :disabled="!valid"
        :loading="saving"
        theme="primary"
        @click="save"
        >{{ t('保存') }}</bk-button
      >
      <bk-button
        class="ml-2"
        :disabled="saving"
        @click="isShow = false"
        >{{ t('取消') }}</bk-button
      >
    </template>
  </bk-sideslider>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';

  import { useI18n } from 'vue-i18n';

  import { ListEnvironments, SaveEnvironmentAsTemplate } from '@/api/environmentservice/api';
  import { extractErrorMessage } from '@/api/errors';

  import type { Environment } from '@/api/environmentservice/types';

  const props = defineProps<{ environmentId?: string; spaceId: string }>();
  const emit = defineEmits<{ saved: [] }>();
  const isShow = defineModel<boolean>('isShow', { required: true });
  const { t } = useI18n();
  const newForm = () => ({
    environmentId: props.environmentId || '',
    name: '',
    displayName: '',
    version: '1.0.0',
    description: '',
    extractVariables: false,
  });
  const form = ref(newForm());
  const environments = ref<Environment[]>([]);
  const loading = ref(false);
  const saving = ref(false);
  const previewLoading = ref(false);
  const previewYaml = ref('');
  const error = ref('');
  let previewVersion = 0;
  const valid = computed(
    () =>
      !!(
        form.value.environmentId &&
        form.value.name.trim() &&
        form.value.displayName.trim() &&
        form.value.version.trim()
      ),
  );

  watch([() => form.value.environmentId, () => form.value.extractVariables, isShow], () => {
    previewVersion++;
    previewYaml.value = '';
    previewLoading.value = false;
  });
  watch(isShow, async (open, _, onCleanup) => {
    let cancelled = false;
    onCleanup(() => {
      cancelled = true;
    });
    if (!open) return;
    form.value = newForm();
    environments.value = [];
    error.value = '';
    loading.value = true;
    try {
      const rows: Environment[] = [];
      const size = 100;
      let loaded = 0;
      for (let page = 1; !cancelled; page++) {
        const result = await ListEnvironments({ spaceId: props.spaceId, page, pageSize: size });
        const batch = result.environments || [];
        rows.push(...batch);
        loaded += batch.length;
        if (!batch.length || loaded >= (result.total ?? loaded)) break;
      }
      if (cancelled) return;
      environments.value = rows;
    } catch (err) {
      if (!cancelled) error.value = extractErrorMessage(err);
    } finally {
      if (!cancelled) loading.value = false;
    }
  });

  async function loadPreview() {
    if (!form.value.environmentId) return;
    const version = ++previewVersion;
    previewLoading.value = true;
    error.value = '';
    try {
      const { template } = await SaveEnvironmentAsTemplate({ ...form.value, spaceId: props.spaceId, dryRun: true });
      if (version === previewVersion) previewYaml.value = template?.manifestYaml || '';
    } catch (err) {
      if (version === previewVersion) error.value = extractErrorMessage(err);
    } finally {
      if (version === previewVersion) previewLoading.value = false;
    }
  }
  async function save() {
    if (!valid.value || saving.value) return;
    saving.value = true;
    error.value = '';
    try {
      await SaveEnvironmentAsTemplate({ ...form.value, spaceId: props.spaceId });
      isShow.value = false;
      emit('saved');
    } catch (err) {
      error.value = extractErrorMessage(err);
    } finally {
      saving.value = false;
    }
  }
</script>
