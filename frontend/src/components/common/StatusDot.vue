<template>
  <bk-tag
    v-bk-tooltips="tooltipConfig"
    :class="['status-dot-tag', status]"
    :theme="resolvedTheme"
  >
    <i
      class="block size-2 rounded-full shrink-0"
      :style="{ background: dotColor }"
    />
    <span>{{ label || resolvedLabel }}</span>
  </bk-tag>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  import { useI18n } from 'vue-i18n';

  import { resolveStatusColor, STATUS_TEXT_KEYS, STATUS_THEME_MAP } from './status';

  import type { StatusTheme } from './status';

  interface Props {
    colorMap?: Record<string, string>;
    label?: string;
    message?: string;
    status?: string;
    textColor?: string;
    textMap?: Record<string, string>;
    theme?: StatusTheme;
    themeMap?: Record<string, StatusTheme>;
  }

  const props = withDefaults(defineProps<Props>(), {
    status: 'unknown',
    label: '',
    theme: undefined,
    colorMap: undefined,
    textColor: undefined,
    textMap: undefined,
    themeMap: undefined,
    message: undefined,
  });
  const { t } = useI18n();

  const dotColor = computed(() => resolveStatusColor(props.status, props.colorMap, props.theme));
  const resolvedTheme = computed(() => {
    const map = props.themeMap ?? STATUS_THEME_MAP;
    const key = (props.status || '').toLowerCase();
    return map[key] ?? 'info';
  });
  const resolvedLabel = computed(() => {
    const map = props.textMap ?? STATUS_TEXT_KEYS;
    const key = (props.status || 'unknown').toLowerCase();
    return map[key] ?? t('未知');
  });

  const tooltipConfig = computed(() => {
    if (!props.message) return { disabled: true };
    return { content: props.message, placement: 'top', extCls: 'max-w-250 whitespace-pre-wrap break-all' };
  });
</script>

<style scoped>
  .status-dot-tag :deep(.bk-tag-text) {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
</style>
