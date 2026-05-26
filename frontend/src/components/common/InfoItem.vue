<template>
  <div class="flex items-baseline gap-2 text-xs leading-[22px]">
    <span class="text-text-light shrink-0 min-w-12">{{ label }}</span>
    <slot>
      <span
        class="truncate"
        :class="valueClass"
        >{{ value }}</span
      >
    </slot>
  </div>
</template>

<script setup lang="ts">
  withDefaults(
    defineProps<{
      label: string;
      value?: string;
      valueClass?: string;
    }>(),
    {
      value: '',
      valueClass: '',
    },
  );
</script>
