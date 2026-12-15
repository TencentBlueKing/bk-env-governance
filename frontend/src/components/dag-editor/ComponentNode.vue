<template>
  <div
    class="component-node relative flex flex-col rounded-[4px] border bg-white box-border overflow-hidden transition-all"
    :class="[
      isSelected ? 'is-selected border-primary shadow-[0_0_0_1px_#3A84FF]' : 'border-border hover:border-[#C4C6CC]',
    ]"
    :style="nodeBoxStyle"
    @mouseenter="handleMouseEnter"
    @mouseleave="handleMouseLeave"
  >
    <!-- 三层架构色边条：资源青 / 组件蓝 / 应用紫 -->
    <span
      class="node-layer-bar"
      :style="{ backgroundColor: layerMeta.color }"
    />
    <div class="relative flex flex-1 min-h-0 items-center px-3 gap-2.5">
      <div
        class="size-8 rounded-[4px] flex-center [&_svg]:size-[18px] shrink-0"
        :style="{ backgroundColor: layerMeta.background, color: layerMeta.color }"
      >
        <component :is="resolveIcon(nodeData.type)" />
      </div>
      <div class="flex flex-col flex-1 min-w-0 gap-0.5">
        <span class="mr-[16px] color-[#313238] text-[14px] font-weight-600 leading-[18px] truncate">{{
          nodeData.displayName
        }}</span>
        <span class="color-[#979BA5] text-[12px] truncate leading-[16px]">{{ templateLabel }}</span>
        <span
          v-if="hasPolicies || hasExternalDeps || isDeprecated"
          class="node-meta-badges"
        >
          <span
            v-if="hasPolicies"
            class="node-meta-badge"
            :title="t('包含 YAML 策略配置，画布保存时自动保留')"
          >
            {{ t('策略') }}
          </span>
          <span
            v-if="hasExternalDeps"
            class="node-meta-badge"
            :title="t('依赖空间公共组件，画布保存时自动保留')"
          >
            {{ t('外部依赖') }}
          </span>
          <span
            v-if="isDeprecated"
            class="node-meta-badge is-deprecated"
            :title="t('存量实例仍可查看、修改与删除')"
          >
            {{ t('已停止新建') }}
          </span>
        </span>
        <span class="inline-flex items-center gap-[4px] h-[16px]">
          <XCircle
            v-if="isAbnormalStatus"
            class="size-3 text-[#ea3636] inline-flex"
          />
          <Settings
            v-if="hasConfigIssue"
            class="size-3 text-[#ea3636] inline-flex"
          />
          <RefreshCw
            v-if="hasConfigUpdates"
            class="size-3 text-[#ea3636] inline-flex"
          />
          <AlertTriangle
            v-if="hasMissingDeps"
            class="size-3 text-[#ea3636] inline-flex"
          />
        </span>
      </div>
      <span
        v-if="updatedAtLabel"
        class="absolute right-[8px] bottom-[4px] text-[10px] leading-none color-[#C4C6CC]"
      >
        {{ updatedAtLabel }}
      </span>
      <span
        v-if="!isReadonly"
        class="absolute right-[6px] top-[6px] flex items-center justify-center cursor-pointer rotate-90 hover:bg-[#f0f5ff] rounded-full p-1"
        @click.stop="handleMoreClick"
      >
        <MoreHorizontal class="size-4 text-[#979BA5]" />
      </span>
    </div>
    <div
      v-if="hookBadge.severity !== 'none'"
      class="dag-node-hook-footer shrink-0 border-t border-border bg-[#fafbfd] px-2 py-0.5 flex items-center gap-1 cursor-default select-none"
      :title="hookBadge.message"
      @click.stop
    >
      <span
        v-if="hookBadge.severity === 'red' && normalizedStatus === 'deleted_with_hook_failure'"
        class="text-[10px] shrink-0"
        >⚠</span
      >
      <span
        class="text-[10px] leading-tight truncate"
        :class="hookFooterTextClass"
        >{{ hookCountLabel }}</span
      >
    </div>
    <!-- 节点tooltip -->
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
        :label="t('类型')"
        :value="typeLabel"
      />
      <InfoItem
        :label="t('模板')"
        :value="templateLabel"
      />

      <!-- 问题清单区 -->
      <div
        v-if="hasAnyIssue"
        class="mt-1.5 pt-1.5 border-t border-[#eaebf0] flex flex-col gap-0.5"
      >
        <div
          v-if="isAbnormalStatus"
          class="issue-row"
        >
          <XCircle class="issue-icon" />
          <span class="issue-text break-all">{{ statusIssueText }}</span>
        </div>
        <div
          v-if="hasConfigIssue"
          class="issue-row"
        >
          <Settings class="issue-icon" />
          <span class="issue-text">
            {{ configIssueText }}
            <span
              v-if="!isReadonly"
              class="issue-action"
              @click.stop="openNodeConfig"
              >{{ t('去配置') }}</span
            >
          </span>
        </div>
        <div
          v-if="hasConfigUpdates"
          class="issue-row"
        >
          <RefreshCw class="issue-icon" />
          <span class="issue-text">
            {{ t('配置已变更，需重新部署') }}
            <span
              v-if="!isReadonly"
              class="issue-action"
              @click.stop="openNodeConfig"
              >{{ t('查看配置') }}</span
            >
          </span>
        </div>
        <div
          v-if="hasMissingDeps"
          class="issue-row"
        >
          <AlertTriangle class="issue-icon" />
          <span class="issue-text">{{ t('缺失依赖') }}：{{ missingDeps.join(', ') }}</span>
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
    Database,
    HardDrive,
    MoreHorizontal,
    RefreshCw,
    Server,
    Settings,
    XCircle,
  } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  import { hasConfigDifference, NODE_HEIGHT, NODE_WIDTH } from './composables/helpers';
  import { summarizeHookBadge } from './editor/lifecycleHook';
  import InfoItem from '@/components/common/InfoItem.vue';
  import { resolveStatusText } from '@/components/common/status';
  import { COMPONENT_LAYERS, resolveComponentLayer } from '@/constants/componentLayers';
  import { formatTimeAgo } from '@/utils/time';

  import type { DagNode } from './types';
  import type { Cell } from '@antv/x6';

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

  const nodeBoxStyle = computed(() => {
    void dataVersion.value;
    const sz = cell.value?.getSize();
    const w = typeof sz?.width === 'number' ? sz.width : NODE_WIDTH;
    const h = typeof sz?.height === 'number' ? sz.height : NODE_HEIGHT;
    return { width: `${w}px`, height: `${h}px` };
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

  const isReadonly = computed(() => Boolean(nodeData.value.metadata?._readonly));

  const layerMeta = computed(() => COMPONENT_LAYERS[resolveComponentLayer(nodeData.value.templateData?.layer)]);
  const hasPolicies = computed(() => {
    const policies =
      nodeData.value.metadata?.policies ?? (nodeData.value.config as Record<string, unknown> | undefined)?.policies;
    return !!policies && typeof policies === 'object' && Object.keys(policies as object).length > 0;
  });
  const hasExternalDeps = computed(() => {
    const deps = nodeData.value.metadata?.externalDependencies;
    return Array.isArray(deps) && deps.length > 0;
  });
  const isDeprecated = computed(() => nodeData.value.templateData?.status === 'deprecated');

  const HEALTHY_STATUSES = new Set(['running', 'deployed']);

  const normalizedStatus = computed(() => String(nodeData.value.status || 'unknown').toLowerCase());
  const isAbnormalStatus = computed(() => !HEALTHY_STATUSES.has(normalizedStatus.value));
  const statusLabel = computed(() => resolveStatusText(normalizedStatus.value, t));
  const typeLabel = computed(() => nodeData.value.type || t('组件'));
  const templateLabel = computed(() => {
    const metadata = nodeData.value.metadata;
    const templateDisplayName = nodeData.value.templateData?.displayName || metadata?.templateDisplayName;
    return templateDisplayName || nodeData.value.templateId || '-';
  });
  const missingDeps = computed(() => nodeData.value.metadata?.missingDependencies || []);
  const hasMissingDeps = computed(() => missingDeps.value.length > 0);
  const configStatus = computed(() => nodeData.value.metadata?.configStatus || null);

  const hasConfigUpdates = computed(() => {
    const metadata = nodeData.value.metadata;
    if (typeof metadata?.hasConfigUpdates === 'boolean') {
      return metadata.hasConfigUpdates;
    }
    const desiredConfig = metadata?.desiredConfig ?? nodeData.value.config ?? {};
    const inputConfig = metadata?.inputConfig ?? {};
    return hasConfigDifference(desiredConfig, inputConfig);
  });

  const updatedAtLabel = computed(() => {
    const raw = nodeData.value.metadata?.updatedAt;
    return raw ? formatTimeAgo(raw) : '';
  });

  const hasConfigIssue = computed(() => {
    if (!configStatus.value) return false;
    if (configStatus.value.hasSelectionGap) return true;
    if (configStatus.value.total > 0 && configStatus.value.filled < configStatus.value.total) return true;
    return false;
  });

  const statusIssueText = computed(() => {
    const msg = nodeData.value.metadata?.statusMessage;
    return msg ? `${statusLabel.value}：${msg}` : statusLabel.value;
  });

  const configIssueText = computed(() => {
    if (configStatus.value?.hasSelectionGap) return t('未配置');
    if (configStatus.value && configStatus.value.total > 0) {
      return `${configStatus.value.filled}/${configStatus.value.total} ${t('已配置')}`;
    }
    return t('未配置');
  });

  const arrowLeftPx = computed(() => `${NODE_WIDTH / 2}px`);

  const hasAnyIssue = computed(
    () => isAbnormalStatus.value || hasConfigIssue.value || hasConfigUpdates.value || hasMissingDeps.value,
  );

  // Hook 汇总（底部文案条）
  const hookBadge = computed(() => {
    const hooks = nodeData.value.metadata?.hooks || [];
    return summarizeHookBadge(hooks, undefined, normalizedStatus.value);
  });

  const hookCountLabel = computed(() => t('Hook 数量：{n}', { n: hookBadge.value.count }));

  const hookFooterTextClass = computed(() => {
    const s = hookBadge.value.severity;
    if (s === 'red') return 'text-[#ea3636] font-semibold';
    if (s === 'yellow') return 'text-[#d97900] font-semibold';
    if (s === 'blue') return 'text-[#3a84ff] font-semibold';
    return 'text-[#63656e] font-medium';
  });

  const openNodeConfig = () => {
    const nodeId = nodeData.value.id;
    if (!nodeId) return;
    window.dispatchEvent(new CustomEvent('dag-node-open-config', { detail: { nodeId } }));
  };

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

  const handleMoreClick = (e: MouseEvent) => {
    if (isReadonly.value) return;
    const nodeId = nodeData.value.id;
    if (!nodeId) return;
    window.dispatchEvent(
      new CustomEvent('dag-node-more-click', {
        detail: { nodeId, x: e.clientX, y: e.clientY },
      }),
    );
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
  .issue-action {
    color: #3a84ff;
    cursor: pointer;
    margin-left: 4px;
    white-space: nowrap;
  }
  .issue-action:hover {
    text-decoration: underline;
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

  .node-layer-bar {
    position: absolute;
    top: 0;
    bottom: 0;
    left: 0;
    z-index: 1;
    width: 3px;
  }

  .node-meta-badges {
    display: inline-flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 3px;
  }

  .node-meta-badge {
    padding: 0 4px;
    border-radius: 2px;
    background: #f0f1f5;
    color: #979ba5;
    font-size: 10px;
    line-height: 14px;
    white-space: nowrap;
  }

  .node-meta-badge.is-deprecated {
    background: #fef0f0;
    color: #ea3636;
  }
</style>
