<template>
  <div
    ref="toolbarRef"
    class="canvas-toolbar absolute z-10 flex items-center gap-0.5 h-10 px-2 bg-white/95 border border-border rounded-lg shadow-[0_2px_12px_rgba(0,0,0,0.08)] backdrop-blur-sm select-none"
    :class="{ 'transition-[right,bottom] duration-200': !isDragging }"
    :style="positionStyle"
  >
    <div
      class="drag-handle shrink-0 mr-1 cursor-grab active:cursor-grabbing"
      :title="t('拖动工具栏')"
      @pointerdown="onDragStart"
    >
      <GripVertical class="size-4 text-placeholder" />
    </div>

    <!-- 编辑模式按钮组 -->
    <template v-if="mode === 'editor'">
      <button
        class="tool-btn"
        :class="{ 'opacity-40 cursor-not-allowed!': !canUndo }"
        :disabled="!canUndo"
        :title="t('撤销')"
        type="button"
        @click="emit('undo')"
      >
        <Undo2 class="size-4" />
      </button>
      <button
        class="tool-btn"
        :class="{ 'opacity-40 cursor-not-allowed!': !canRedo }"
        :disabled="!canRedo"
        :title="t('重做')"
        type="button"
        @click="emit('redo')"
      >
        <Redo2 class="size-4" />
      </button>

      <span class="w-px h-4 mx-1 bg-border" />

      <bk-popover
        :arrow="false"
        data-testid="connect-button-tooltip"
        ext-cls="max-w-80 break-words"
        placement="bottom"
        theme="light"
        trigger="hover"
      >
        <span class="inline-flex">
          <button
            class="tool-btn"
            :class="{
              'opacity-40 cursor-not-allowed! text-[#C4C6CC]!': !canConnect,
              'text-title! bg-btn-secondary': isConnecting,
            }"
            data-testid="connect-button"
            :disabled="!canConnect"
            type="button"
            @click="emit('connect-toggle')"
          >
            <ArrowRight class="size-4" />
          </button>
        </span>
        <template #content>
          <div data-testid="connect-button-content">
            {{ connectHintTitle }}
          </div>
        </template>
      </bk-popover>

      <button
        class="tool-btn"
        :class="{ 'opacity-40 cursor-not-allowed!': !hasNodes }"
        :disabled="!hasNodes"
        :title="t('清空画布')"
        type="button"
        @click="emit('clear-canvas')"
      >
        <Trash2 class="size-4" />
      </button>
      <button
        class="tool-btn"
        :class="{ 'opacity-40 cursor-not-allowed!': !hasNodes || isArranging }"
        :disabled="!hasNodes || isArranging"
        :title="t('一键整理')"
        type="button"
        @click="emit('auto-arrange')"
      >
        <AlignVerticalSpaceAround class="size-4" />
      </button>

      <span class="w-px h-4 mx-1 bg-border" />
    </template>

    <!-- 通用缩放按钮组 -->
    <button
      class="tool-btn"
      :title="t('适配画布')"
      type="button"
      @click="handleZoomToFit"
    >
      <Maximize class="size-4" />
    </button>
    <button
      class="tool-btn"
      :class="{ 'text-primary!': zoomPercent !== 100 }"
      :title="t('重置缩放')"
      type="button"
      @click="handleResetViewport"
    >
      <RotateCcw class="size-4" />
    </button>

    <span class="w-px h-4 mx-1 bg-border" />

    <button
      class="tool-btn"
      :title="t('缩小')"
      type="button"
      @click="handleZoomOut"
    >
      <Minus class="size-4" />
    </button>
    <div class="flex items-center w-25 px-1">
      <input
        class="zoom-slider"
        :max="200"
        :min="50"
        :step="5"
        :style="{ '--progress': sliderProgress }"
        type="range"
        :value="zoomPercent"
        @input="handleSliderInput"
      />
    </div>
    <button
      class="tool-btn"
      :title="t('放大')"
      type="button"
      @click="handleZoomIn"
    >
      <Plus class="size-4" />
    </button>
  </div>
</template>

<script setup lang="ts">
  import { computed, ref } from 'vue';

  import {
    AlignVerticalSpaceAround,
    ArrowRight,
    GripVertical,
    Maximize,
    Minus,
    Plus,
    Redo2,
    RotateCcw,
    Trash2,
    Undo2,
  } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  import { useDraggable } from '@/composables/useDraggable';

  import type { DagCanvasExposed } from '../types';

  // ─── Props ───

  interface Props {
    /** 当前是否有选中组件，可进入连线模式 */
    canConnect?: boolean;
    /** 重做是否可用（editor 模式） */
    canRedo?: boolean;
    /** 撤销是否可用（editor 模式） */
    canUndo?: boolean;
    /** 画布实例 ref，用于操作视口 */
    canvasRef?: DagCanvasExposed | null;
    /** 是否有节点（控制编辑按钮禁用态） */
    hasNodes?: boolean;
    /** 是否正在自动整理中（editor 模式，禁用整理按钮） */
    isArranging?: boolean;
    /** 当前是否已进入连线模式 */
    isConnecting?: boolean;
    /** 工具栏模式：readonly = 仅缩放；editor = 缩放 + 撤销/重做/清空/整理 */
    mode?: 'editor' | 'readonly';
    /** 当前缩放百分比（由外部传入或从 canvas 读取） */
    zoomPercent?: number;
  }

  const props = withDefaults(defineProps<Props>(), {
    mode: 'readonly',
    canvasRef: null,
    zoomPercent: 100,
    canConnect: false,
    hasNodes: false,
    isArranging: false,
    isConnecting: false,
    canUndo: false,
    canRedo: false,
  });

  const emit = defineEmits<{
    (e: 'auto-arrange'): void;
    (e: 'clear-canvas'): void;
    (e: 'connect-toggle'): void;
    (e: 'redo'): void;
    (e: 'undo'): void;
    (e: 'zoom-change', percent: number): void;
  }>();

  const { t } = useI18n();

  // ─── Draggable ───

  const toolbarRef = ref<HTMLDivElement | null>(null);
  const {
    onPointerDown: onDragStart,
    isDragging,
    style: positionStyle,
  } = useDraggable(toolbarRef, { initialStyle: { top: '16px', left: '16px' } });

  // ─── Zoom Control ───

  const sliderProgress = computed(() => {
    const pct = ((props.zoomPercent - 50) / (200 - 50)) * 100;
    return `${Math.max(0, Math.min(100, pct))}%`;
  });

  const connectHintTitle = computed(() =>
    t('组件连线提示', {
      placeholder: '{{output}}',
    }),
  );

  const handleZoomIn = () => {
    props.canvasRef?.zoomIn();
    syncZoomPercent();
  };

  const handleZoomOut = () => {
    props.canvasRef?.zoomOut();
    syncZoomPercent();
  };

  const handleZoomToFit = () => {
    props.canvasRef?.zoomToFit();
    syncZoomPercent();
  };

  const handleResetViewport = () => {
    props.canvasRef?.resetViewport();
    emit('zoom-change', 100);
  };

  const handleSliderInput = (e: Event) => {
    const value = Number((e.target as HTMLInputElement).value);
    const graph = props.canvasRef?.getGraph();
    if (graph) {
      graph.zoomTo?.(value / 100);
    }
    emit('zoom-change', value);
  };

  const syncZoomPercent = () => {
    const zoom = props.canvasRef?.getZoom();
    emit('zoom-change', zoom ? Math.round(zoom * 100) : 100);
  };
</script>

<style scoped>
  .drag-handle {
    @apply size-7 rounded-md inline-flex items-center justify-center
      transition-[background,color] duration-150
      hover:bg-btn-secondary;
  }

  .tool-btn {
    @apply size-7 border-none rounded-md bg-transparent text-content
      inline-flex items-center justify-center cursor-pointer
      transition-[background,color] duration-150
      hover:bg-btn-secondary hover:text-title
      active:bg-border;
  }

  .tool-btn:disabled:hover {
    @apply bg-transparent text-content;
  }

  .zoom-slider {
    @apply appearance-none w-full h-1 rounded-sm outline-none cursor-pointer;
    background: linear-gradient(
      to right,
      theme('colors.primary') 0%,
      theme('colors.primary') var(--progress, 33%),
      theme('colors.border') var(--progress, 33%),
      theme('colors.border') 100%
    );
  }

  .zoom-slider::-webkit-slider-thumb {
    @apply appearance-none size-3.5 rounded-full bg-white border-2 border-solid border-primary
      cursor-pointer shadow-[0_1px_3px_rgba(0,0,0,0.12)] transition-shadow duration-150;
  }
  .zoom-slider::-webkit-slider-thumb:hover {
    @apply shadow-[0_0_0_4px_rgba(58,132,255,0.15)];
  }

  .zoom-slider::-moz-range-thumb {
    @apply size-3.5 rounded-full bg-white border-2 border-solid border-primary cursor-pointer;
  }
  .zoom-slider::-moz-range-track {
    @apply h-1 rounded-sm bg-border;
  }
</style>
