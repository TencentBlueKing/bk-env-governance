<template>
  <div
    class="audit-step-node relative rounded-lg border bg-white flex items-center px-3 pl-3.5 box-border gap-2 cursor-pointer"
    :class="stepStatus === 'failed' ? 'border-[#EA3636]' : isSelected ? 'border-2 border-primary' : 'border-border'"
    :style="{ width: `${NODE_WIDTH}px`, height: `${NODE_HEIGHT}px` }"
    @mouseenter="handleMouseEnter"
    @mouseleave="handleMouseLeave"
  >
    <!-- 图标区域：按步骤状态着色 -->
    <div
      class="size-8 rounded-[6px] flex-center [&_svg]:size-[18px] shrink-0"
      :style="{ backgroundColor: stepIconBg, color: stepIconFg }"
    >
      <component :is="resolveIcon(nodeData.type)" />
    </div>
    <div class="flex flex-col flex-1 min-w-0">
      <span class="mr-[16px] color-[#313238] text-[14px] font-weight-600 leading-[18px] truncate capitalize">{{
        nodeData.displayName
      }}</span>
      <!-- 第二行：操作类型 -->
      <span class="color-[#979BA5] text-[10px] truncate leading-[18px]">{{ actionLabel }}</span>
      <!-- 第三行：状态图标 + 状态文字 + 时长 -->
      <span class="inline-flex items-center gap-[4px] h-[18px]">
        <CheckCircle
          v-if="stepStatus === 'success'"
          class="size-3 text-[#2DCB8D] inline-flex"
        />
        <XCircle
          v-else-if="stepStatus === 'failed'"
          class="size-3 text-[#EA3636] inline-flex"
        />
        <LoaderCircle
          v-else-if="stepStatus === 'running'"
          class="size-3 text-[#3A84FF] inline-flex animate-spin"
        />
        <Clock
          v-else
          class="size-3 text-[#979BA5] inline-flex"
        />
        <span
          class="text-[10px] leading-none"
          :class="stepStatusTextClass"
          >{{ stepStatusLabel }}</span
        >
        <span
          v-if="durationText"
          class="text-[10px] leading-none color-[#979BA5]"
          >{{ durationText }}</span
        >
      </span>
    </div>
    <!-- 右下角时长 -->
    <span
      v-if="durationText"
      class="absolute right-[8px] bottom-[4px] text-[10px] leading-none color-[#C4C6CC]"
    >
      {{ durationText }}
    </span>

    <!-- Tooltip -->
    <div
      v-show="showTooltip"
      class="node-tooltip"
      @mouseenter="handleTooltipEnter"
      @mouseleave="handleMouseLeave"
    >
      <InfoItem
        :label="t('名称')"
        :value="nodeData.displayName || 'unnamed'"
      />
      <InfoItem
        :label="t('操作')"
        :value="actionLabel"
      />
      <InfoItem
        :label="t('状态')"
        :value="stepStatusLabel"
      />
      <InfoItem
        v-if="timeRange"
        :label="t('时间')"
        :value="timeRange"
      />
      <div
        v-if="errorMessage"
        class="mt-1.5 pt-1.5 border-t border-[#eaebf0]"
      >
        <div class="issue-row">
          <XCircle class="issue-icon" />
          <span class="issue-text break-all">{{ errorMessage }}</span>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed, inject, onBeforeUnmount, onMounted, ref } from 'vue';
  import type { Component } from 'vue';

  import { Boxes, CheckCircle, Clock, Database, HardDrive, LoaderCircle, Server, XCircle } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  import { STEP_STATUS_COLORS } from '../taskStepAdapter';
  import InfoItem from '@/components/common/InfoItem.vue';

  import type { DagNode } from '@/components/dag-editor/types';
  import type { Cell } from '@antv/x6';

  const NODE_WIDTH = 200;
  const NODE_HEIGHT = 70;

  const { t } = useI18n();

  const ICON_RULES: [pattern: string, icon: Component][] = [
    ['db', Database],
    ['database', Database],
    ['cache', HardDrive],
    ['service', Server],
  ];

  const resolveIcon = (type?: string): Component => {
    if (!type) return Boxes;
    const lower = type.toLowerCase();
    return ICON_RULES.find(([p]) => lower.includes(p))?.[1] ?? Boxes;
  };

  const getNode = inject<() => Cell>('getNode');

  const dataVersion = ref(0);
  const showTooltip = ref(false);
  let hideTimer: null | ReturnType<typeof setTimeout> = null;
  let showTimer: null | ReturnType<typeof setTimeout> = null;

  const cell = computed(() => getNode?.());

  const nodeData = computed<DagNode>(() => {
    void dataVersion.value;
    return (cell.value?.getData() ?? {}) as DagNode;
  });

  const handleDataChange = () => {
    dataVersion.value += 1;
  };

  onMounted(() => {
    cell.value?.on('change:data', handleDataChange);
  });

  onBeforeUnmount(() => {
    cell.value?.off('change:data', handleDataChange);
    cancelHide();
    cancelShow();
  });

  const isSelected = computed(() => {
    void dataVersion.value;
    return !!(cell.value?.getData() as Record<string, unknown>)?._selected;
  });

  // ─── 步骤状态 ───

  const stepMeta = computed(() => (nodeData.value.metadata as Record<string, unknown>) || {});

  const stepStatus = computed(() => {
    const raw = stepMeta.value.stepData as Record<string, unknown> | undefined;
    return (raw?.status as string) || 'init';
  });

  const stepIconBg = computed(() => {
    const color = STEP_STATUS_COLORS[stepStatus.value] || '#979BA5';
    return `${color}1A`; // 10% opacity
  });

  const stepIconFg = computed(() => STEP_STATUS_COLORS[stepStatus.value] || '#979BA5');

  const actionLabel = computed(() => nodeData.value.type || t('步骤'));

  const stepStatusLabel = computed(() => {
    const map: Record<string, string> = {
      success: t('成功'),
      failed: t('失败'),
      running: t('执行中'),
      pending: t('排队中'),
      init: t('未开始'),
      skipped: t('已跳过'),
    };
    return map[stepStatus.value] || stepStatus.value || '-';
  });

  const stepStatusTextClass = computed(() => {
    const map: Record<string, string> = {
      success: 'text-[#2DCB8D]',
      failed: 'text-[#EA3636]',
      running: 'text-[#3A84FF]',
      pending: 'text-[#3A84FF]',
      init: 'text-[#979BA5]',
      skipped: 'text-[#979BA5]',
    };
    return map[stepStatus.value] || 'text-[#979BA5]';
  });

  const durationText = computed(() => {
    const ms = stepMeta.value.durationMs;
    if (!ms) return '';
    const n = Number(ms);
    if (Number.isNaN(n) || n <= 0) return '';
    if (n < 1000) return `${n}ms`;
    if (n < 60000) return `${(n / 1000).toFixed(1)}s`;
    return `${Math.floor(n / 60000)}m${Math.round((n % 60000) / 1000)}s`;
  });

  const timeRange = computed(() => {
    const started = stepMeta.value.startedAt as string | undefined;
    const finished = stepMeta.value.finishedAt as string | undefined;
    if (!started) return '';
    const fmt = (date: string) => {
      const d = new Date(date);
      if (Number.isNaN(d.getTime())) return '-';
      const pad = (n: number) => String(n).padStart(2, '0');
      return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
    };
    if (!finished) return `${fmt(started)} - ${t('进行中')}`;
    return `${fmt(started)} - ${fmt(finished)}`;
  });

  const errorMessage = computed(() => {
    const error = stepMeta.value.error as undefined | { message?: string };
    return error?.message || '';
  });

  // ─── Tooltip 控制 ───

  const arrowLeftPx = computed(() => `${NODE_WIDTH / 2}px`);

  const cancelHide = () => {
    if (hideTimer) {
      clearTimeout(hideTimer);
      hideTimer = null;
    }
  };

  const cancelShow = () => {
    if (showTimer) {
      clearTimeout(showTimer);
      showTimer = null;
    }
  };

  const handleTooltipEnter = () => {
    cancelHide();
    cancelShow();
  };

  const handleMouseEnter = () => {
    cancelHide();
    cancelShow();
    if (!showTooltip.value) {
      showTimer = setTimeout(() => {
        showTooltip.value = true;
        cell.value?.toFront();
      }, 200);
    }
  };

  const handleMouseLeave = () => {
    cancelShow();
    cancelHide();
    hideTimer = setTimeout(() => {
      showTooltip.value = false;
    }, 200);
  };
</script>

<style scoped>
  .issue-row {
    display: flex;
    align-items: flex-start;
    gap: 6px;
    font-size: 12px;
    line-height: 20px;
  }
  .issue-icon {
    width: 12px;
    height: 12px;
    flex-shrink: 0;
    margin-top: 3px;
    color: #ea3636;
  }
  .issue-text {
    flex: 1;
    min-width: 0;
    color: #ea3636;
  }
  .node-tooltip {
    position: absolute;
    bottom: calc(100% + 8px);
    left: 0;
    min-width: 100%;
    max-width: 360px;
    width: max-content;
    padding: 10px 12px;
    background: #fff;
    border: 1px solid #dcdee5;
    border-radius: 4px;
    box-shadow: 0 2px 12px rgba(0, 0, 0, 0.12);
    z-index: 2;
  }
  .node-tooltip::after {
    content: '';
    position: absolute;
    top: 100%;
    left: v-bind(arrowLeftPx);
    transform: translateX(-50%);
    border: 6px solid transparent;
    border-top-color: #fff;
    filter: drop-shadow(0 1px 0 #dcdee5);
  }
  .node-tooltip::before {
    content: '';
    position: absolute;
    top: 100%;
    left: 0;
    width: 100%;
    height: 16px;
  }
</style>
