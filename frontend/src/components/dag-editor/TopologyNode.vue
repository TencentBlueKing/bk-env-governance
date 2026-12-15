<template>
  <!-- 环境实例只读拓扑节点：00009 风格 2px 圆角卡片、左侧 3px 层级细色条、右侧三行信息排版 -->
  <div
    class="w-full h-full box-border border border-l-[3px] rounded-[2px] bg-white px-2.5 flex items-center gap-2.5 overflow-hidden cursor-pointer transition-all"
    :class="[
      data._selected
        ? 'border-primary bg-primary-light shadow-[0_0_0_1px_#3A84FF]'
        : 'border-border hover:border-[#979BA5]',
      { 'opacity-30': data._dimmed },
    ]"
    :data-component-id="data.id"
    data-testid="topology-instance"
    :style="{
      width: `${data.size?.width || 200}px`,
      height: `${data.size?.height || 76}px`,
      borderLeftColor: data._selected ? '#3A84FF' : layer.color,
    }"
  >
    <div
      class="size-7 rounded-[2px] flex-center shrink-0 bg-[#F5F7FA]"
      :style="{ color: layer.color }"
    >
      <component
        :is="layer.icon"
        :size="15"
      />
    </div>
    <div class="flex flex-col flex-1 min-w-0 gap-0.5">
      <span
        class="text-sm font-semibold leading-[18px] text-title truncate"
        :title="data.displayName || data.refName"
      >
        {{ data.displayName || data.refName }}
      </span>
      <span
        class="text-xs leading-[16px] text-sub truncate"
        :title="templateLabel"
      >
        {{ templateLabel }}
      </span>
      <div
        class="flex items-center gap-1.5 text-xs leading-[16px] min-w-0"
        :title="data.metadata?.statusMessage"
      >
        <span
          class="size-1.5 rounded-full shrink-0"
          :style="{ backgroundColor: resolveStatusColor(data.status || 'unknown') }"
        />
        <span class="text-content truncate">{{ resolveStatusText(data.status, t) }}</span>
        <span
          v-if="changeLabel"
          class="ml-auto shrink-0 px-1 py-0.5 rounded-[2px] bg-[#FFF3E1] text-[11px] leading-none text-warning"
        >
          {{ t(changeLabel) }}
        </span>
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

  const { t } = useI18n();
  const { data } = useTopologyCell();
  const layer = computed(() => COMPONENT_LAYERS[resolveComponentLayer(data.value.templateData?.layer)]);
  const templateLabel = computed(
    () =>
      data.value.templateData?.displayName || data.value.metadata?.templateDisplayName || data.value.templateId || '--',
  );
  const changeLabel = computed(() => {
    const type = data.value.metadata?.pendingChangeType;
    if (type === 'add') return '待新增';
    if (type === 'remove') return '待删除';
    if (type === 'config_update') return '有草稿';
    return data.value.metadata?.hasPendingChanges ? '有草稿' : '';
  });
</script>
