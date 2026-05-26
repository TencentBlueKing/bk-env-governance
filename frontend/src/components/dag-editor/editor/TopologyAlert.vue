<template>
  <div
    v-if="topologyError"
    class="p-2 shrink-0"
  >
    <bk-alert
      closable
      type="error"
      @close="$emit('dismiss')"
    >
      <span>{{ topologyError }}</span>
      <template #action>
        <bk-button
          text
          theme="primary"
          @click="$emit('reload')"
          >{{ t('重试') }}</bk-button
        >
      </template>
    </bk-alert>
  </div>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';

  defineProps<{
    topologyError: null | string;
  }>();

  defineEmits<{
    (event: 'dismiss'): void;
    (event: 'reload'): void;
  }>();

  const { t } = useI18n();
</script>
