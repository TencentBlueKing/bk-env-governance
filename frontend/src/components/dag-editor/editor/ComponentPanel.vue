<template>
  <div class="flex flex-col w-[260px]">
    <div class="px-4 py-[14px] text-sm font-medium text-title">{{ t('组件库') }}</div>
    <div class="mx-4 mb-3">
      <bk-input
        v-model="keyword"
        clearable
        :left-icon="'bk-icon icon-search'"
        :placeholder="t('搜索组件名称')"
      />
    </div>
    <div class="flex-1 overflow-y-auto">
      <ComponentCategory
        v-for="group in groupedCategories"
        :key="group.categoryId"
        :category-icon="group.icon"
        :items="group.items"
        :title="group.title"
        @dragstart="handleDragStart"
      />
      <div
        v-if="groupedCategories.length === 0"
        class="flex-center h-full px-4 py-8"
      >
        <span class="text-xs text-text-light text-center">{{
          keyword ? t('未找到匹配的组件') : t('暂无可用组件')
        }}</span>
      </div>
    </div>
    <!-- 回收站区域 -->
    <div
      v-if="showRecycleBin"
      class="border-t border-border mt-1"
    >
      <button
        class="w-full h-9 flex items-center gap-1.5 px-4 border-none bg-transparent text-[13px] text-title cursor-pointer"
        type="button"
        @click="recycleBinExpanded = !recycleBinExpanded"
      >
        <ChevronDown
          class="size-3.5 transition-transform duration-200"
          :class="{ 'rotate-180': recycleBinExpanded }"
        />
        <Trash2 class="size-4 text-text-light" />
        <span>{{ t('回收站') }}</span>
        <span class="ml-auto text-xs text-text-light">({{ recycledNodes.length }})</span>
      </button>
      <div v-show="recycleBinExpanded">
        <div
          v-for="node in recycledNodes"
          :key="node.id"
          class="flex items-center gap-2 h-10 pl-10 pr-4 cursor-grab text-xs text-content hover:bg-bg"
          @mousedown="handleRecycleDragStart(node, $event)"
        >
          <Boxes class="size-4 text-text-light shrink-0" />
          <span class="truncate flex-1">{{ node.displayName }}</span>
          <StatusDot
            class="shrink-0"
            :status="node.status"
          />
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed, ref } from 'vue';
  import type { Component } from 'vue';

  import { Boxes, ChevronDown, Trash2 } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  import { useDagEditor } from '../composables/context';
  import ComponentCategory from './ComponentCategory.vue';
  import StatusDot from '@/components/common/StatusDot.vue';
  import { COMPONENT_CATEGORIES, getCategoryDef } from '@/constants/componentCategories';

  import type { ComponentTemplate, DagNode } from '../types';

  const { t } = useI18n();
  const ctx = useDagEditor();

  interface Props {
    showRecycleBin?: boolean;
    templates: ComponentTemplate[];
  }

  const props = withDefaults(defineProps<Props>(), {
    showRecycleBin: false,
  });

  const keyword = ref('');
  const recycleBinExpanded = ref(true);

  const recycledNodes = computed(() => ctx.recycledNodes.value);

  /**
   * 过滤组件
   */
  const filteredTemplates = computed(() => {
    if (!keyword.value) return props.templates;
    const kw = keyword.value.toLowerCase();
    return props.templates.filter(
      item => item.displayName.toLowerCase().includes(kw) || item.name.toLowerCase().includes(kw),
    );
  });

  /**
   * 分组组件
   */
  const groupedCategories = computed(() => {
    const byCategory = new Map<string, ComponentTemplate[]>();
    filteredTemplates.value.forEach(item => {
      const cat = item.category || 'other';
      const list = byCategory.get(cat) || [];
      list.push(item);
      byCategory.set(cat, list);
    });

    const result: { categoryId: string; icon: Component; items: ComponentTemplate[]; title: string }[] = [];

    for (const cat of COMPONENT_CATEGORIES) {
      const items = byCategory.get(cat.id);
      if (items && items.length > 0) {
        result.push({ categoryId: cat.id, title: cat.name, icon: cat.icon, items });
        byCategory.delete(cat.id);
      }
    }

    for (const [catId, items] of byCategory.entries()) {
      if (items.length > 0) {
        const def = getCategoryDef(catId);
        result.push({ categoryId: catId, title: def.name, icon: def.icon, items });
      }
    }

    return result;
  });

  const handleDragStart = (payload: { event: MouseEvent; item: ComponentTemplate }) => {
    ctx.dnd.value?.startDragTemplate(payload.item, payload.event);
  };

  const handleRecycleDragStart = (node: DagNode, event: MouseEvent) => {
    ctx.dnd.value?.startDragRecycleNode(node, event);
  };
</script>
