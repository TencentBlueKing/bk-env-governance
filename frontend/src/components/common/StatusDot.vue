<template>
  <bk-tag
    v-bk-tooltips="tooltipConfig"
    :class="['status-dot-tag', status, `is-theme-${resolvedTheme || 'info'}`, { 'is-busy': isBusy }]"
    :theme="resolvedTheme"
  >
    <i
      class="status-dot-circle block size-[7px] rounded-full shrink-0"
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

  const BUSY_STATUSES = new Set(['creating', 'deploying', 'deleting', 'pending']);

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
  const isBusy = computed(() => BUSY_STATUSES.has((props.status || '').toLowerCase()));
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
  .status-dot-tag {
    margin: 0;
    border-radius: 2px;
    padding: 0 8px;
    height: 22px;
    line-height: 22px;
    font-size: 12px;
    font-weight: 500;
    border: 0;
  }
  .status-dot-tag.is-theme-success {
    background-color: #e4faf0;
    color: #14a568;
  }
  .status-dot-tag.is-theme-info {
    background-color: #e1ecff;
    color: #3a84ff;
  }
  .status-dot-tag.is-theme-warning {
    background-color: #fff3e1;
    color: #cc7a00;
  }
  .status-dot-tag.is-theme-danger {
    background-color: #feeeee;
    color: #ea3636;
  }
  .status-dot-tag.is-theme-default {
    background-color: #f0f1f5;
    color: #63656e;
  }
  .status-dot-tag :deep(.bk-tag-text) {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .status-dot-tag.is-busy .status-dot-circle {
    animation: status-dot-pulse 1.2s infinite;
  }
  @keyframes status-dot-pulse {
    0%,
    100% {
      opacity: 1;
    }
    50% {
      opacity: 0.35;
    }
  }
</style>
