<template>
  <div
    v-if="configSets.length || total"
    class="flex flex-wrap items-center gap-2 mb-3 text-xs"
    data-testid="configset-ref-picker"
  >
    <span class="text-content shrink-0">{{ t('引用配置集文件') }}</span>
    <bk-select
      v-model="configSet"
      class="!w-[160px]"
      filterable
      :placeholder="t('选择配置集')"
    >
      <bk-option
        v-for="name in configSets"
        :id="name"
        :key="name"
        :name="name"
      />
    </bk-select>
    <bk-pagination
      v-if="total > pageSize"
      v-model="page"
      :count="total"
      :layout="['list']"
      :limit="pageSize"
      small
    />
    <bk-select
      v-model="selected"
      class="!w-[160px]"
      filterable
      :loading="loading"
      :placeholder="t('选择配置集文件')"
    >
      <bk-option
        v-for="file in files"
        :id="file.name"
        :key="file.name"
        :name="file.group ? `${file.group} / ${file.name}` : file.name"
      />
    </bk-select>
    <bk-button
      :disabled="!selected"
      text
      theme="primary"
      @click="copyRef"
    >
      {{ t('复制引用') }}
    </bk-button>
    <span class="text-sub truncate">{{ t('将引用粘贴到脚本、配置文件等长文本字段，发布时整体替换为文件正文') }}</span>
  </div>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';

  import { useClipboard } from '@vueuse/core';
  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';

  import { useConfigSetFileHints } from '../composables/useConfigSetFileHints';
  import { configSetFileExpression } from '@/views/space/components/configSetForm';

  const props = defineProps<{ active: boolean; spaceId: string }>();
  const { t } = useI18n();
  const { copy } = useClipboard({ legacy: true });
  const selected = ref('');
  const { page, pageSize, total, configSets, configSet, files, loading } = useConfigSetFileHints(
    computed(() => props.spaceId),
    computed(() => props.active),
  );

  watch(files, () => {
    selected.value = '';
  });

  const copyRef = async () => {
    if (!selected.value) return;
    await copy(configSetFileExpression(configSet.value, selected.value));
    Message({ theme: 'success', message: t('引用已复制') });
  };
</script>
