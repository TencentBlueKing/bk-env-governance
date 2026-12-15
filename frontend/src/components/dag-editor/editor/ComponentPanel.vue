<template>
  <div class="component-panel flex flex-col w-[260px]">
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
        v-for="group in groups"
        :key="group.layer"
        :category-icon="group.icon"
        :items="group.items"
        :title="t(group.label)"
        @dragstart="handleDragStart"
      />
      <div
        v-if="groups.length === 0"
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
          v-if="recycledNodes.length > 0"
          class="px-4 pb-1.5 text-[11px] text-text-light"
        >
          {{ t('拖拽到画布恢复') }}
        </div>
        <div
          v-for="node in recycledNodes"
          :key="node.id"
          class="group flex items-center gap-2 h-10 pl-10 pr-3 cursor-grab text-xs text-content hover:bg-bg"
          :title="t('拖拽到画布恢复')"
          @mousedown="handleRecycleDragStart(node, $event)"
        >
          <Boxes class="size-4 text-text-light shrink-0" />
          <span class="truncate flex-1">{{ node.displayName }}</span>
          <StatusDot
            class="shrink-0"
            :status="node.status"
          />
          <button
            class="shrink-0 px-1.5 py-0.5 text-[11px] text-primary hover:underline bg-transparent border-none cursor-pointer"
            type="button"
            @click.stop="handleRecycleQuickRestore(node)"
            @mousedown.stop
          >
            {{ t('恢复') }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed, ref } from 'vue';

  import { Boxes, ChevronDown, Trash2 } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  import { useDagEditor } from '../composables/context';
  import ComponentCategory from './ComponentCategory.vue';
  import StatusDot from '@/components/common/StatusDot.vue';
  import { COMPONENT_LAYERS, resolveComponentLayer } from '@/constants/componentLayers';

  import type { ComponentTemplate, DagNode } from '../types';

  const { t } = useI18n();
  const ctx = useDagEditor();

  const emit = defineEmits<{
    (event: 'restore-recycle-node', node: DagNode): void;
  }>();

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
   * 过滤组件：排除已停止新建（deprecated）或已停用模板，仅保留可新建项；
   * 若存在同类型/同名多条历史模板（例如一条含有效 layer、另一条未分类），按 type/name 去重并优先保留已分类项，
   * 避免同一组件同时出现在「资源」与「待分类」分组。
   */
  const filteredTemplates = computed(() => {
    const creatable = props.templates.filter(item => item.status !== 'deprecated' && item.enabled !== false);
    const deduped = new Map<string, ComponentTemplate>();
    for (const item of creatable) {
      const key = (item.type || item.name || item.id || '').toLowerCase();
      if (!key) continue;
      const existing = deduped.get(key);
      if (!existing) {
        deduped.set(key, item);
        continue;
      }
      const existingClassified = resolveComponentLayer(existing.layer) !== 'unclassified';
      const nextClassified = resolveComponentLayer(item.layer) !== 'unclassified';
      if (!existingClassified && nextClassified) {
        deduped.set(key, item);
      }
    }
    const list = Array.from(deduped.values());
    if (!keyword.value) return list;
    const kw = keyword.value.toLowerCase();
    return list.filter(item => item.displayName.toLowerCase().includes(kw) || item.name.toLowerCase().includes(kw));
  });

  const groups = computed(() =>
    Object.entries(COMPONENT_LAYERS)
      .map(([layer, definition]) => ({
        layer,
        label: definition.label,
        icon: definition.icon,
        items: filteredTemplates.value.filter(item => resolveComponentLayer(item.layer) === layer),
      }))
      .filter(group => group.items.length),
  );

  const handleDragStart = (payload: { event: MouseEvent; item: ComponentTemplate }) => {
    ctx.dnd.value?.startDragTemplate(payload.item, payload.event);
  };

  const handleRecycleDragStart = (node: DagNode, event: MouseEvent) => {
    ctx.dnd.value?.startDragRecycleNode(node, event);
  };

  /** 点击快捷恢复回收站节点到画布空白位置，避免用户仅靠拖拽才可恢复 */
  const handleRecycleQuickRestore = (node: DagNode) => {
    emit('restore-recycle-node', node);
  };
</script>
