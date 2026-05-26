<template>
  <div class="flex items-start text-[14px]">
    <span class="mr-2 shrink-0 text-[#979BA5]">{{ label }}:</span>
    <div class="flex-1 break-all text-title">
      <slot>
        <div class="flex items-center gap-1">
          <span :class="[{ 'text-primary font-medium': highlight }, { 'font-medium': bold }]">
            {{ value ?? '-' }}
          </span>
        </div>
      </slot>
    </div>
  </div>
</template>

<script setup lang="ts">
  defineProps<{
    /** 是否加粗 */
    bold?: boolean;
    /** 是否高亮显示数值 */
    highlight?: boolean;
    /** 字段键名/标签 */
    label: string;
    /** 字段值 */
    value?: number | string;
  }>();
</script>
