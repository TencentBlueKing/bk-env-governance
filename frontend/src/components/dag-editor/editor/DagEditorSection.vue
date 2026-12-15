<template>
  <bk-alert
    v-if="hasCache"
    class="shrink-0"
    closable
    theme="warning"
    @close="cache.discardCache()"
  >
    <div class="flex-between gap-3">
      <span>{{ $t('有未保存的本地更改') }}</span>
      <div class="inline-flex items-center gap-2 shrink-0">
        <bk-button
          text
          theme="primary"
          @click="cache.restoreCache(dagGraph.renderGraph)"
          >{{ $t('恢复') }}</bk-button
        >
        <bk-button
          text
          theme="primary"
          @click="cache.discardCache()"
          >{{ $t('忽略') }}</bk-button
        >
      </div>
    </div>
  </bk-alert>
  <div class="flex flex-1 bg-white overflow-hidden">
    <ComponentPanel
      v-if="!readonly"
      :show-recycle-bin="showRecycleBin"
      :templates="ctx.templates.value"
      @restore-recycle-node="handleRecycleQuickRestore"
    />
    <div class="flex-1 flex flex-col min-w-0 relative">
      <EditorCanvas
        :topology-error="topology.error.value"
        :topology-loading="topology.loading.value"
        @reload="topology.reloadTopology"
      />
      <EditorToolbar
        :can-connect="!!ctx.selectedNodeId.value"
        :can-redo="dagGraph.canRedo.value"
        :can-undo="dagGraph.canUndo.value"
        :canvas-ref="ctx.canvas.value"
        :has-nodes="ctx.nodes.value.length > 0"
        :is-arranging="dagGraph.isArranging.value"
        :is-connecting="dagGraph.isConnecting.value"
        :mode="readonly ? 'readonly' : 'editor'"
        :zoom-percent="dagGraph.zoomPercent.value"
        @auto-arrange="dagGraph.autoArrange"
        @clear-canvas="dagGraph.clearCanvas"
        @connect-toggle="dagGraph.toggleConnectMode"
        @redo="dagGraph.redo"
        @undo="dagGraph.undo"
        @zoom-change="onZoomChange"
      />
    </div>
  </div>

  <ConfigForm />
  <DeleteConfirm v-if="!readonly" />
</template>

<script setup lang="ts">
  import { type Ref, computed, onActivated, onBeforeUnmount, onMounted, provide, toRef, watch } from 'vue';

  import { createDagEditorContext, DAG_EDITOR_KEY } from '../composables/context';
  import { useDagCache } from '../composables/useDagCache';
  import { useDagDependency } from '../composables/useDagDependency';
  import { useDagGraph } from '../composables/useDagGraph';
  import { useDagNodes } from '../composables/useDagNodes';
  import { useDagTopology } from '../composables/useDagTopology';
  import ComponentPanel from './ComponentPanel.vue';
  import ConfigForm from './ConfigForm.vue';
  import DeleteConfirm from './DeleteConfirm.vue';
  import EditorCanvas from './EditorCanvas.vue';
  import EditorToolbar from './EditorToolbar.vue';

  type Props = {
    bcsProjectCode?: string;
    bkBizId?: null | number;
    environmentId: string;
    readonly?: boolean;
    showRecycleBin?: boolean;
    spaceId: string;
  };

  const props = withDefaults(defineProps<Props>(), {
    bcsProjectCode: '',
    readonly: false,
    showRecycleBin: false,
  });

  const emit = defineEmits<{
    (event: 'dirty-change', isDirty: boolean): void;
    (event: 'save-success'): void;
    (event: 'save-conflict'): void;
  }>();

  const ctx = createDagEditorContext(
    toRef(props, 'spaceId'),
    toRef(props, 'environmentId'),
    toRef(props, 'readonly') as Ref<boolean>,
    toRef(props, 'bkBizId') as Ref<null | number>,
    toRef(props, 'bcsProjectCode') as Ref<string>,
  );
  provide(DAG_EDITOR_KEY, ctx);

  const readonly = toRef(props, 'readonly');

  const dagGraph = useDagGraph(ctx);
  const dagNodes = useDagNodes(ctx);
  const cache = useDagCache(ctx);
  const hasCache = computed(() => !readonly.value && cache.hasCache.value);
  const noop = () => {};

  const onZoomChange = (percent: number) => {
    // EditorToolbar zoom-change 仅用于同步外部状态，编辑器场景通过 viewport sync 自动更新
    void percent;
  };
  const topology = useDagTopology(ctx, {
    cleanHistory: readonly.value ? noop : dagGraph.cleanHistory,
    patchGraph: dagGraph.patchGraph,
    renderGraph: dagGraph.renderGraph,
    resetViewport: dagGraph.resetViewport,
    checkCacheState: readonly.value ? noop : cache.checkCacheState,
  });
  const dependency = readonly.value ? null : useDagDependency(ctx, { updateNodeMeta: dagNodes.updateNodeMeta });

  if (!readonly.value) {
    ctx.on('save:success', () => emit('save-success'));
    ctx.on('save:conflict', () => emit('save-conflict'));

    watch(
      () => ctx.isDirty.value,
      value => emit('dirty-change', value),
    );
  }

  watch([() => ctx.templates.value, () => ctx.nodes.value], () => dagNodes.enrichNodesWithTemplates(), {
    immediate: true,
  });

  if (!readonly.value) {
    watch(
      [() => ctx.nodes.value, () => ctx.edges.value, () => ctx.templates.value, () => dagGraph.historyVersion.value],
      () => dependency!.scheduleRefresh(),
      { deep: true, immediate: true },
    );
  }

  onMounted(() => {
    topology.loadTemplates();
    topology.loadTopology();
    if (!readonly.value) {
      cache.startAutoSave();
      dependency!.startMonitoring();
    }
  });

  onActivated(() => void topology.reloadTopology());

  watch(
    () => `${props.spaceId}:${props.environmentId}`,
    (next, prev) => {
      if (!next || next === prev) return;
      void topology.reloadTopology();
    },
  );

  onBeforeUnmount(() => {
    if (!readonly.value) {
      cache.stopAutoSave();
      cache.flushCache();
      dependency!.stopMonitoring();
    }
  });

  const handleRecycleQuickRestore = (node: import('../types').DagNode) => {
    const existingNodes = ctx.nodes.value;
    const maxY = existingNodes.reduce(
      (acc, item) => Math.max(acc, (item.position?.y || 0) + (item.size?.height || 76)),
      80,
    );
    const position = existingNodes.length > 0 ? { x: 120, y: maxY + 48 } : { x: 120, y: 120 };
    const restoredNode = dagNodes.restoreNode(node, position);
    if (restoredNode) {
      ctx.emit('node:added', restoredNode);
    }
  };

  const discardCacheAndResetDirty = () => {
    ctx.isDirty.value = false;
    cache.discardCache();
  };

  defineExpose({
    saveCanvas: topology.saveCanvas,
    reloadTopology: topology.reloadTopology,
    nodes: ctx.nodes,
    edges: ctx.edges,
    isDirty: ctx.isDirty,
    flushCache: readonly.value ? noop : cache.flushCache,
    discardCache: readonly.value ? noop : discardCacheAndResetDirty,
  });
</script>
<style scoped>
  :deep(.bk-alert-close-icon) {
    display: flex;
  }
</style>
