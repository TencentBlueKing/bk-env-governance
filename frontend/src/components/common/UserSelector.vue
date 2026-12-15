<template>
  <div
    class="user-selector-host"
    :class="hostClass"
    :style="hostStyle"
  >
    <BkUserSelector
      v-model="internalValue"
      :api-base-url="bkUserApiUrl"
      :current-user-id="currentUserId"
      :multiple="multiple"
      :tenant-id="tenantId"
      v-bind="innerAttrs"
    />
  </div>
</template>

<script lang="ts" setup>
  import { computed, useAttrs } from 'vue';

  import BkUserSelector from '@blueking/bk-user-selector';

  import { env } from '@/utils/env';

  import '@blueking/bk-user-selector/vue3/vue3.css';

  defineOptions({ inheritAttrs: false });

  interface Props {
    /** 快捷选中"我"时需要填写 */
    currentUserId?: string;
    multiple?: boolean;
    // 租户 ID
    tenantId?: string;
  }

  withDefaults(defineProps<Props>(), {
    currentUserId: '',
    tenantId: 'default',
    multiple: false,
  });

  const attrs = useAttrs();
  const hostClass = computed(() => attrs.class);
  const hostStyle = computed(() => attrs.style);
  const innerAttrs = computed(() => {
    const { class: _className, style: _style, ...rest } = attrs;
    return rest;
  });

  /** 用户管理 Web 网关，需含环境前缀，例如 https://bk-user-web.apigw.example.com/prod */
  const bkUserApiUrl = computed(() => {
    const template = env.userWebUrl || '';
    if (!template) return '';
    return template.endsWith('/') ? template.slice(0, -1) : template;
  });

  const modelValue = defineModel<string | string[]>('modelValue', { default: '' });

  const internalValue = computed({
    get: () => modelValue.value,
    set: (val: string | string[]) => {
      modelValue.value = val;
    },
  });
</script>
<style scoped>
  .user-selector-host {
    display: block;
    width: 100%;
  }
  .user-selector-host :deep(.bk-user-selector),
  .user-selector-host :deep(.bk-user-selector > span),
  .user-selector-host :deep(.tags-container) {
    display: block;
    width: 100%;
    box-sizing: border-box;
  }
  .user-selector-host :deep(.search-input.input-last),
  .user-selector-host :deep(.search-input.search-input-collapsed) {
    min-width: 160px;
  }
  .user-selector-host :deep(.bk-tag-close) {
    flex: 0 !important;
  }
</style>
