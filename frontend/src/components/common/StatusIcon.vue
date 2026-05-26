<template>
  <span class="status-icon inline-flex items-center gap-1">
    <component
      :is="iconComponent"
      class="shrink-0"
      :class="[sizeClass, spinning && 'animate-spin']"
      :style="{ color: iconColor }"
    />
    <span
      v-if="label"
      class="text-xs leading-none"
      :style="{ color: iconColor }"
      >{{ label }}</span
    >
  </span>
</template>

<script setup lang="ts">
  import { computed } from 'vue';
  import type { Component } from 'vue';

  import { Circle, Done, Error as ErrorIcon, ExclamationCircleShape, Info, Spinner } from 'bkui-vue/lib/icon';

  import { DEFAULT_STATUS_COLORS, FALLBACK_COLOR } from './status';

  interface Props {
    label?: string;
    size?: 'lg' | 'md' | 'sm';
    status?: string;
  }

  const props = withDefaults(defineProps<Props>(), {
    status: 'unknown',
    label: '',
    size: 'sm',
  });

  const SIZE_CLASS_MAP: Record<string, string> = {
    sm: 'size-3',
    md: 'size-4',
    lg: 'size-5',
  };

  type StatusCategory = 'default' | 'error' | 'info' | 'progress' | 'success' | 'warning';

  const STATUS_CATEGORY: Record<string, StatusCategory> = {
    running: 'success',
    deployed: 'success',
    creating: 'progress',
    deploying: 'progress',
    deleting: 'progress',
    partial_running: 'warning',
    out_of_sync: 'warning',
    pending: 'info',
    undeployed: 'info',
    failed: 'error',
    error: 'error',
    stopped: 'default',
    archived: 'default',
    unknown: 'default',
  };

  const CATEGORY_ICON: Record<StatusCategory, Component> = {
    success: Done,
    progress: Spinner,
    warning: ExclamationCircleShape,
    info: Info,
    error: ErrorIcon,
    default: Circle,
  };

  const normalizedStatus = computed(() => (props.status || 'unknown').toLowerCase());
  const category = computed<StatusCategory>(() => STATUS_CATEGORY[normalizedStatus.value] ?? 'default');
  const iconComponent = computed(() => CATEGORY_ICON[category.value]);
  const spinning = computed(() => category.value === 'progress');
  const iconColor = computed(() => DEFAULT_STATUS_COLORS[normalizedStatus.value] ?? FALLBACK_COLOR);
  const sizeClass = computed(() => SIZE_CLASS_MAP[props.size] ?? SIZE_CLASS_MAP.sm);
</script>
