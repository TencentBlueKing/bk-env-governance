<template>
  <div class="flex items-center gap-2 color-[#979BA5] text-sm">
    <MousePointerClick />
    <span>{{ $t('从左侧拖拽组件开始编排') }}</span>
  </div>
</template>

<script setup lang="ts">
  import { MousePointerClick } from 'lucide-vue-next';
</script>
