<template>
  <div
    v-bk-tooltips="noopTooltip"
    class="audit-step-node relative rounded-[4px] border bg-white flex items-center px-3 box-border gap-2.5 cursor-pointer transition-all"
    :class="[
      stepStatus === 'failed'
        ? 'border-[#EA3636]'
        : stepStatus === 'warning'
          ? 'border-[#FF9C01]'
          : isSelected
            ? 'border-primary shadow-[0_0_0_1px_#3A84FF]'
            : 'border-border hover:border-[#C4C6CC]',
      isDimmedStep ? 'opacity-50' : '',
      isHookStepComputed ? 'border-dashed' : '',
      isRowCleanupStepComputed ? 'bg-[#F5F7FA]' : '',
    ]"
    :style="{ width: `${NODE_WIDTH}px`, height: `${NODE_HEIGHT}px` }"
    @mouseenter="handleMouseEnter"
    @mouseleave="handleMouseLeave"
  >
    <!-- 图标区域：按步骤状态着色，与环境拓扑节点保持统一的 4px 圆角底座 -->
    <div
      class="size-8 rounded-[4px] flex-center [&_svg]:size-[18px] shrink-0"
      :style="{ backgroundColor: stepIconBg, color: stepIconFg }"
    >
      <component :is="resolveIcon(nodeData.type)" />
    </div>
    <div class="flex flex-col flex-1 min-w-0 gap-0.5">
      <div class="flex items-center gap-1.5 min-w-0">
        <span
          class="color-[#313238] text-[14px] font-weight-600 leading-[18px] truncate"
          :title="nodeData.displayName"
        >
          {{ nodeData.displayName }}
        </span>
        <!-- Hook 徽章 -->
        <span
          v-if="isHookStepComputed"
          class="text-[10px] px-1 py-0.5 rounded-[2px] bg-[#E1ECFF] text-[#3A84FF] leading-none shrink-0"
          >Hook</span
        >
      </div>
      <!-- 第二行：操作类型 -->
      <span class="color-[#979BA5] text-[12px] truncate leading-[16px]">{{ rowCleanupLabel || actionLabel }}</span>
      <!-- 第三行：状态图标 + 状态文字 + 时长 -->
      <span class="inline-flex items-center gap-[4px] h-[16px]">
        <CheckCircle
          v-if="stepStatus === 'success'"
          class="size-3 text-[#2DCB8D] inline-flex shrink-0"
        />
        <AlertTriangle
          v-else-if="stepStatus === 'warning'"
          class="size-3 text-[#FF9C01] inline-flex shrink-0"
        />
        <XCircle
          v-else-if="stepStatus === 'failed'"
          class="size-3 text-[#EA3636] inline-flex shrink-0"
        />
        <LoaderCircle
          v-else-if="stepStatus === 'running'"
          class="size-3 text-[#3A84FF] inline-flex animate-spin shrink-0"
        />
        <Clock
          v-else
          class="size-3 text-[#979BA5] inline-flex shrink-0"
        />
        <span
          class="text-[12px] leading-none"
          :class="stepStatusTextClass"
          >{{ stepStatusLabel }}</span
        >
        <span
          v-if="durationText"
          class="ml-auto text-[11px] leading-none color-[#979BA5] shrink-0"
          >{{ durationText }}</span
        >
      </span>
    </div>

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
      <div
        v-if="optionalHookFailureMessage"
        class="mt-1.5 pt-1.5 border-t border-[#eaebf0]"
      >
        <div class="issue-row issue-row--warn">
          <AlertTriangle class="issue-icon-warn" />
          <span class="issue-text-warn break-all">{{ optionalHookFailureMessage }}</span>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed, inject, onBeforeUnmount, onMounted, ref } from 'vue';
  import type { Component } from 'vue';

  import {
    AlertTriangle,
    Boxes,
    CheckCircle,
    Clock,
    Database,
    HardDrive,
    LoaderCircle,
    Server,
    XCircle,
  } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  import {
    getEffectiveStepDisplayStatus,
    getOptionalHookFailureMessage,
    isHookStep,
    isIdempotentSkipStep,
    isNoopStep,
    isRowCleanupStep,
  } from '../stepUtils';
  import { STEP_STATUS_COLORS } from '../taskStepAdapter';
  import InfoItem from '@/components/common/InfoItem.vue';

  import type { DagNode } from '@/components/dag-editor/types';
  import type { Cell } from '@antv/x6';

  const NODE_WIDTH = 200;
  const NODE_HEIGHT = 76;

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

  // ─── Hook 步骤判断 ───

  const stepData = computed(() => stepMeta.value.stepData as Record<string, unknown> | undefined);
  const stepInputParams = computed(() => (stepData.value?.inputParams as Record<string, unknown>) ?? {});

  const isHookStepComputed = computed(() =>
    isHookStep((stepData.value?.stepId as string | undefined) ?? (stepData.value?.id as string | undefined)),
  );

  const isRowCleanupStepComputed = computed(() =>
    isRowCleanupStep((stepData.value?.stepId as string | undefined) ?? (stepData.value?.id as string | undefined)),
  );

  const isNoopStepComputed = computed(() => isNoopStep(stepInputParams.value));
  const isIdempotentSkipStepComputed = computed(() => isIdempotentSkipStep(stepInputParams.value));

  /** Noop or idempotentSkip steps are visually dimmed. */
  const isDimmedStep = computed(() => isNoopStepComputed.value || isIdempotentSkipStepComputed.value);

  /** Tooltip content for noop / idempotentSkip steps. */
  const noopTooltip = computed(() => {
    if (isNoopStepComputed.value) {
      return { content: t('此次部署仅 Hook 配置变更，宿主未实际更新'), disabled: false };
    }
    if (isIdempotentSkipStepComputed.value) {
      return { content: t('此次重试跳过外部资源删除（上一轮已成功），仅重跑 afterDelete Hook'), disabled: false };
    }
    return { disabled: true };
  });

  /** Label override for row_cleanup steps. */
  const rowCleanupLabel = computed(() => {
    if (!isRowCleanupStepComputed.value) return '';
    const status = (stepData.value?.status as string) || '';
    if (status === 'success') return t('宿主记录已清理');
    return t('等待 afterDelete 重试');
  });

  const stepStatus = computed(() => {
    const raw = stepMeta.value.stepData as Record<string, unknown> | undefined;
    if (!raw) return 'init';
    return getEffectiveStepDisplayStatus({
      status: raw.status as string | undefined,
      outputResult: raw.outputResult as Record<string, unknown> | undefined,
      stepId: raw.stepId as string | undefined,
      id: raw.id as string | undefined,
    });
  });

  const optionalHookFailureMessage = computed(() => {
    if (stepStatus.value !== 'warning') return '';
    const raw = stepMeta.value.stepData as Record<string, unknown> | undefined;
    return getOptionalHookFailureMessage(raw?.outputResult as Record<string, unknown> | undefined);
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
      warning: t('告警'),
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
      warning: 'text-[#FF9C01]',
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
  .issue-row--warn {
    align-items: flex-start;
  }
  .issue-icon-warn {
    width: 12px;
    height: 12px;
    flex-shrink: 0;
    margin-top: 3px;
    color: #ff9c01;
  }
  .issue-text-warn {
    flex: 1;
    min-width: 0;
    color: #d97900;
    font-size: 12px;
    line-height: 20px;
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
