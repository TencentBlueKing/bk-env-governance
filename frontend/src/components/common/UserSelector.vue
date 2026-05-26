<template>
  <BkUserSelector
    v-model="internalValue"
    :api-base-url="bkUserApiUrl"
    :current-user-id="currentUserId"
    :multiple="false"
    :tenant-id="tenantId"
    v-bind="$attrs"
  />
</template>

<script lang="ts" setup>
  import { computed } from 'vue';

  import BkUserSelector from '@blueking/bk-user-selector';

  import { env } from '@/utils/env';

  import '@blueking/bk-user-selector/vue3/vue3.css';

  defineOptions({ inheritAttrs: false });

  interface Props {
    /** 快捷选中"我"时需要填写 */
    currentUserId?: string;
    // 租户 ID
    tenantId?: string;
  }

  withDefaults(defineProps<Props>(), {
    currentUserId: '',
    tenantId: 'default',
  });

  const isDev = import.meta.env.DEV;

  /** API 基础地址：开发环境走 vite 代理避免跨域，生产环境直接拼接网关域名 */
  const bkUserApiUrl = computed(() => {
    if (isDev) {
      return '/bk-user-api';
    }
    const template = env.userWebUrl || '';
    if (!template) return '';
    return template.endsWith('/') ? template.slice(0, -1) : template;
  });

  const modelValue = defineModel<string>('modelValue', { default: '' });

  const internalValue = computed({
    get: () => modelValue.value,
    set: (val: string) => {
      modelValue.value = val;
    },
  });
</script>
<style scoped>
  .bk-user-selector :deep(span) {
    flex: 1;
  }
  :deep(.bk-tag-close) {
    flex: 0 !important;
  }
</style>
