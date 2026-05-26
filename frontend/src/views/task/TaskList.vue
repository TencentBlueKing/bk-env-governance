<template>
  <div class="p-6">
    <div class="mb-6">
      <h2 class="text-4 font-600 color-title m-0 mb-2">{{ t('任务列表') }}</h2>
      <p class="text-3.5 color-text-light m-0">{{ t('查看环境部署任务及执行状态') }}</p>
    </div>
    <div class="flex-center h-75 bg-bg rounded-sm">
      <span class="text-3.5 color-text-light">{{ t('功能开发中...') }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';

  const { t } = useI18n();
</script>
