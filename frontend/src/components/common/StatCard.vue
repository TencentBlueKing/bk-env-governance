<template>
  <div
    class="flex flex-col gap-3 rounded-sm border border-border bg-white p-5 transition-shadow duration-200 hover:shadow-md"
  >
    <div class="text-sm text-content">{{ label }}</div>
    <slot>
      <div class="flex items-baseline gap-1">
        <span
          class="text-7 font-semibold leading-none text-title"
          :class="{ 'text-primary!': highlight }"
        >
          {{ value }}
        </span>
        <span
          v-if="unit"
          class="text-xs text-content"
        >
          {{ unit }}
        </span>
      </div>
    </slot>
  </div>
</template>

<script setup lang="ts">
  defineProps<{
    /** 是否高亮显示数值 */
    highlight?: boolean;
    /** 卡片标题 */
    label: string;
    /** 数值单位（如 "个"、"人"） */
    unit?: string;
    /** 简单数值（未使用默认插槽时显示） */
    value?: number | string;
  }>();
</script>
