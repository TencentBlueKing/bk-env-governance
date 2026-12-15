<template>
  <div
    class="relative box-border cursor-pointer group transition-opacity"
    :class="{ 'opacity-30': data._dimmed }"
    :data-group-id="data.id"
    data-testid="topology-group"
    :style="{ width: `${data.size?.width || 200}px`, height: `${data.size?.height || 76}px` }"
    :title="t('点击展开')"
  >
    <!-- 背后两层错位卡片形成叠放效果，整体保持在节点尺寸内避免被 foreignObject 裁切 -->
    <div
      class="absolute border border-border rounded-[4px] bg-white"
      :style="stackStyle(2)"
    />
    <div
      class="absolute border border-border rounded-[4px] bg-white"
      :style="stackStyle(1)"
    />
    <div
      class="absolute box-border border rounded-[4px] bg-white px-2.5 flex items-center gap-2.5 overflow-hidden group-hover:border-primary"
      :class="data._matchCount ? 'border-primary shadow-[0_0_0_1px_#3A84FF]' : 'border-border'"
      :style="stackStyle(0)"
    >
      <div
        class="size-8 rounded-[4px] flex-center shrink-0"
        :style="{ backgroundColor: layer.background, color: layer.color }"
      >
        <component
          :is="layer.icon"
          :size="18"
        />
      </div>
      <div class="flex flex-col flex-1 min-w-0 gap-1">
        <div class="flex items-center gap-1.5 min-w-0">
          <span
            class="text-sm font-semibold leading-[18px] text-title truncate"
            :title="data.displayName"
            >{{ data.displayName }}</span
          >
          <span class="text-xs text-sub shrink-0">×{{ info.count }}</span>
          <span
            v-if="info.failedCount"
            class="ml-auto shrink-0 px-1 rounded-[2px] text-[11px] leading-4 bg-[#FFEEEE] text-[#EA3636]"
            data-testid="topology-group-failed"
            >{{ t('{n} 失败', { n: info.failedCount }) }}</span
          >
        </div>
        <div class="flex h-1 gap-px rounded-full overflow-hidden">
          <span
            v-for="item in info.statusCounts"
            :key="item.status"
            :style="{ flexGrow: item.count, backgroundColor: resolveStatusColor(item.status) }"
          />
        </div>
        <div class="flex items-center gap-1.5 min-w-0 text-xs leading-[14px]">
          <span
            class="text-content truncate"
            :title="statusSummary"
            >{{ statusSummary }}</span
          >
          <span
            v-if="data._matchCount"
            class="ml-auto shrink-0 text-primary"
            >{{ t('命中 {n}', { n: data._matchCount }) }}</span
          >
          <span
            v-else-if="info.changedCount"
            class="ml-auto shrink-0 text-warning"
            >{{ t('{n} 个待生效', { n: info.changedCount }) }}</span
          >
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  import { useI18n } from 'vue-i18n';

  import { useTopologyCell } from './composables/useTopologyCell';
  import { resolveStatusColor, resolveStatusText } from '@/components/common/status';
  import { COMPONENT_LAYERS, resolveComponentLayer } from '@/constants/componentLayers';

  import type { TopologyGroupInfo } from './types';

  const STACK_OFFSET = 3;

  const { t } = useI18n();
  const { data } = useTopologyCell();
  const layer = computed(() => COMPONENT_LAYERS[resolveComponentLayer(data.value.templateData?.layer)]);
  const info = computed<TopologyGroupInfo>(
    () =>
      data.value.metadata?.topologyGroup ?? {
        id: data.value.id,
        count: 0,
        expanded: false,
        failedCount: 0,
        changedCount: 0,
        memberIds: [],
        statusCounts: [],
      },
  );
  const statusSummary = computed(() =>
    info.value.statusCounts.map(item => `${resolveStatusText(item.status, t)} ${item.count}`).join(' · '),
  );
  /** depth 0 为最前层卡片，越深越向右下错位 */
  const stackStyle = (depth: number) => {
    const offset = depth * STACK_OFFSET;
    const inset = STACK_OFFSET * 2 - offset;
    return { left: `${offset}px`, top: `${offset}px`, right: `${inset}px`, bottom: `${inset}px` };
  };
</script>
