<template>
  <div
    v-if="breadcrumbs.length"
    class="flex items-center gap-2 text-xs text-text-light bg-white shadow-[0_2px_5px_0_rgba(51,60,72,0.03)] border-b border-border h-[52px] pl-6 sticky top-0 z-10"
  >
    <!-- 返回箭头：链接到面包屑中倒数第二项（即上一级页面） -->
    <RouterLink
      v-if="backTo"
      class="inline-flex items-center text-primary no-underline hover:text-[#2B6ED4] transition-colors duration-200 mr-1"
      :to="backTo!"
    >
      <ArrowLeft
        :size="18"
        :stroke-width="2.5"
      />
    </RouterLink>
    <template
      v-for="(item, index) in breadcrumbs"
      :key="index"
    >
      <span
        v-if="index > 0"
        class="text-placeholder"
        >/</span
      >
      <!-- 终端节点（最后一项或无链接的项） -->
      <span
        v-if="index === breadcrumbs.length - 1 || !item.to"
        :class="index === breadcrumbs.length - 1 ? 'text-title font-semibold text-[14px]' : ''"
        >{{ item.label }}</span
      >
      <!-- 可点击链接 -->
      <RouterLink
        v-else
        class="text-text-light no-underline hover:text-primary"
        :to="item.to"
        >{{ item.label }}</RouterLink
      >
    </template>
  </div>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  import { ArrowLeft } from 'lucide-vue-next';
  import { RouterLink } from 'vue-router';

  import { useBreadcrumb } from '@/composables/useBreadcrumb';

  defineOptions({ name: 'AppBreadcrumb' });

  const { breadcrumbs } = useBreadcrumb();

  /** 返回目标：取面包屑中最后一个带 `to` 的项（即倒数第二级链接） */
  const backTo = computed(() => {
    for (let i = breadcrumbs.value.length - 1; i >= 0; i--) {
      const item = breadcrumbs.value[i];
      if (item.to) return item.to;
    }
    return undefined;
  });
</script>
