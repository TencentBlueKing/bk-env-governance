<template>
  <div class="mb-2">
    <button
      class="w-full h-9 flex items-center gap-1.5 px-4 border-none bg-transparent text-[13px] text-title cursor-pointer"
      type="button"
      @click="toggle"
    >
      <ChevronDown
        class="size-3.5 transition-transform duration-200"
        :class="{ 'rotate-180': expanded }"
      />
      <div class="category-icon size-4 inline-flex-center text-text-light">
        <component :is="categoryIcon" />
      </div>
      <span>{{ title }}</span>
    </button>
    <div
      v-show="expanded"
      class="pb-1"
    >
      <div
        v-for="item in items"
        :key="item.id"
        class="flex items-center gap-2 h-10 pl-10 pr-4 cursor-grab text-xs text-content hover:bg-bg"
        draggable="true"
        @dragstart="handleDragStart(item, $event)"
      >
        <div class="item-icon size-5 inline-flex-center text-primary">
          <component :is="getIcon(item)" />
        </div>
        <span>{{ item.displayName }}</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { ref } from 'vue';
  import type { Component } from 'vue';

  import { Boxes, ChevronDown, Database, HardDrive, Network, Server } from 'lucide-vue-next';

  import type { ComponentTemplate } from '../types';

  interface Props {
    categoryIcon?: Component;
    defaultExpanded?: boolean;
    items: ComponentTemplate[];
    title: string;
  }

  const props = withDefaults(defineProps<Props>(), {
    categoryIcon: () => Boxes,
    defaultExpanded: true,
  });

  const emit = defineEmits<{
    (event: 'dragstart', payload: { event: MouseEvent; item: ComponentTemplate }): void;
  }>();

  const expanded = ref(props.defaultExpanded);

  const toggle = () => {
    expanded.value = !expanded.value;
  };

  const itemIconMap: Record<string, Component> = {
    database: Database,
    cache: HardDrive,
    service: Server,
    gateway: Network,
  };

  const getIcon = (item: ComponentTemplate) => {
    const key = (item.type || item.category || '').toLowerCase();
    return itemIconMap[key] || Boxes;
  };

  const handleDragStart = (item: ComponentTemplate, event: MouseEvent) => {
    emit('dragstart', { item, event });
  };
</script>

<style scoped>
  .category-icon :deep(svg) {
    width: 14px;
    height: 14px;
  }
  .item-icon :deep(svg) {
    width: 16px;
    height: 16px;
  }
</style>
