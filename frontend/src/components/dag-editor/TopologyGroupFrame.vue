<template>
  <div
    class="box-border border border-dashed rounded-[4px] bg-white/70 overflow-hidden"
    :data-group-id="info?.id"
    data-testid="topology-group-frame"
    :style="{
      width: `${data.size?.width || 0}px`,
      height: `${data.size?.height || 0}px`,
      borderColor: layer.color,
    }"
  >
    <!-- 整条标题栏都是收起热区，避免缩小后只能点右上角的小按钮 -->
    <div
      class="flex items-center gap-2 px-3 min-w-0 cursor-pointer select-none hover:bg-[#F0F5FF] group"
      data-testid="topology-group-collapse"
      :style="{ height: `${TOPOLOGY_FRAME_HEADER_HEIGHT}px` }"
      :title="t('收起')"
      @click.stop="collapse"
    >
      <ChevronDown
        class="shrink-0 text-sub group-hover:text-primary"
        :size="16"
      />
      <component
        :is="layer.icon"
        class="shrink-0"
        :size="16"
        :style="{ color: layer.color }"
      />
      <span class="text-sm font-semibold text-title truncate">{{ data.displayName }}</span>
      <span class="text-xs text-sub shrink-0">×{{ info?.count ?? 0 }}</span>
      <span class="ml-auto shrink-0 text-xs text-primary">{{ t('收起') }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed, inject } from 'vue';

  import { ChevronDown } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  import { TOPOLOGY_FRAME_HEADER_HEIGHT } from './composables/layeredTopology';
  import { TOPOLOGY_GROUP_TOGGLE_KEY } from './composables/topologyGroups';
  import { useTopologyCell } from './composables/useTopologyCell';
  import { COMPONENT_LAYERS, resolveComponentLayer } from '@/constants/componentLayers';

  const { t } = useI18n();
  const { data } = useTopologyCell();
  const toggle = inject(TOPOLOGY_GROUP_TOGGLE_KEY, undefined);
  const layer = computed(() => COMPONENT_LAYERS[resolveComponentLayer(data.value.templateData?.layer)]);
  const info = computed(() => data.value.metadata?.topologyGroup);
  const collapse = () => {
    if (info.value) toggle?.(info.value.id);
  };
</script>
