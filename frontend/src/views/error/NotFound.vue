<template>
  <bk-exception
    class="flex items-center justify-center h-full"
    :description="t('抱歉，您访问的页面不存在或已被移除')"
    scene="page"
    :title="t('页面未找到')"
    type="404"
  >
    <bk-button
      theme="primary"
      @click="goHome"
    >
      {{ t('返回首页') }}
    </bk-button>
  </bk-exception>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';

  import { ROUTE_NAMES } from '@/router/constants';

  const router = useRouter();
  const { t } = useI18n();

  const goHome = () => {
    router.push({ name: ROUTE_NAMES.HOME });
  };
</script>
