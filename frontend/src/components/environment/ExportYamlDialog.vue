<template>
  <bk-dialog
    v-model:is-show="visible"
    :title="t('导出 YAML')"
    :width="760"
    @closed="reset"
  >
    <div class="export-yaml-body">
      <p class="export-yaml-hint">
        {{ t('导出 version 2 声明式 YAML，敏感字段已脱敏；策略与外部依赖请通过 CLI 维护。') }}
      </p>
      <div
        v-if="error"
        class="export-yaml-error"
        role="alert"
      >
        {{ error }}
        <bk-button
          text
          theme="primary"
          @click="load"
        >
          {{ t('重试') }}
        </bk-button>
      </div>
      <bk-input
        v-else
        v-model="yaml"
        :loading="loading"
        :readonly="true"
        :rows="18"
        type="textarea"
      />
    </div>
    <template #footer>
      <div class="export-yaml-footer">
        <bk-button
          :disabled="!yaml || loading"
          @click="handleCopy"
        >
          {{ t('复制') }}
        </bk-button>
        <bk-button
          :disabled="!yaml || loading"
          theme="primary"
          @click="handleDownload"
        >
          {{ t('下载') }}
        </bk-button>
      </div>
    </template>
  </bk-dialog>
</template>

<script setup lang="ts">
  import { ref, watch } from 'vue';

  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';

  import { copyToClipboard, downloadYaml, fetchEnvironmentYaml, yamlFileName } from '@/services/environmentYaml';

  const props = defineProps<{
    environmentId: string;
    environmentName?: string;
    isShow: boolean;
    spaceId: string;
  }>();

  const emit = defineEmits<{ (event: 'update:isShow', value: boolean): void }>();
  const { t } = useI18n();

  const visible = ref(props.isShow);
  const yaml = ref('');
  const loading = ref(false);
  const error = ref('');

  watch(
    () => props.isShow,
    value => {
      visible.value = value;
      if (value) load();
    },
  );
  watch(visible, value => emit('update:isShow', value));

  const reset = () => {
    yaml.value = '';
    error.value = '';
  };

  const load = async () => {
    if (!props.spaceId || !props.environmentId) return;
    loading.value = true;
    error.value = '';
    try {
      yaml.value = await fetchEnvironmentYaml(props.spaceId, props.environmentId);
    } catch (e: unknown) {
      error.value = e instanceof Error ? e.message : t('导出失败，请重试');
    } finally {
      loading.value = false;
    }
  };

  const handleCopy = async () => {
    try {
      await copyToClipboard(yaml.value);
      Message({ theme: 'success', message: t('已复制到剪贴板') });
    } catch (e: unknown) {
      Message({ theme: 'error', message: e instanceof Error ? e.message : t('复制失败') });
    }
  };

  const handleDownload = () => {
    downloadYaml(yaml.value, yamlFileName(props.environmentName || props.environmentId));
  };
</script>

<style scoped>
  .export-yaml-body {
    padding: 8px 4px;
  }

  .export-yaml-hint {
    margin: 0 0 12px;
    color: #979ba5;
    font-size: 12px;
  }

  .export-yaml-error {
    padding: 16px;
    color: #ea3636;
    font-size: 12px;
  }

  .export-yaml-footer {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
</style>
