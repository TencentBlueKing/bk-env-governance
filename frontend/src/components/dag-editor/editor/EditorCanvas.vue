<template>
  <TopologyAlert
    :topology-error="topologyError"
    @dismiss="topologyError = null"
    @reload="$emit('reload')"
  />
  <div class="canvas-container flex-1 relative min-h-0">
    <bk-loading
      :loading="topologyLoading"
      :opacity="0.6"
    >
      <DagCanvas
        ref="canvasRef"
        :auto-render="false"
        :connection-validator="handleConnectionValidate"
        :edges="ctx.canvasEdges.value"
        :is-dnd-dragging="ctx.dnd.value?.isDndDragging.value ?? false"
        :loading="topologyLoading"
        :nodes="ctx.canvasNodes.value"
        :readonly="ctx.isReadOnly.value"
        @graph-ready="handleGraphReady"
      />
    </bk-loading>
  </div>

  <Teleport to="body">
    <div
      v-if="!ctx.isReadOnly.value && contextMenu.visible"
      class="dag-context-menu fixed z-[9999] min-w-25 py-1 bg-white border border-border rounded-sm shadow-[0_2px_8px_rgba(0,0,0,0.1)]"
      :style="contextMenuStyle"
      @click.stop
    >
      <div
        v-if="contextMenu.type === 'node'"
        class="dag-context-menu-item flex items-center gap-2 px-3 py-1.5 text-xs text-content cursor-pointer whitespace-nowrap hover:bg-bg"
        @click="handleContextConfig"
      >
        <Settings :size="14" />
        <span>{{ t('配置') }}</span>
      </div>
      <div
        v-if="contextMenu.type === 'node'"
        class="dag-context-menu-item flex items-center gap-2 px-3 py-1.5 text-xs text-content cursor-pointer whitespace-nowrap hover:bg-bg"
        @click="handleContextCopy"
      >
        <Copy :size="14" />
        <span>{{ t('复制') }}</span>
      </div>
      <div
        class="dag-context-menu-item flex items-center gap-2 px-3 py-1.5 text-xs text-danger cursor-pointer whitespace-nowrap hover:bg-[#fef0f0]"
        @click="handleContextDelete"
      >
        <Trash2 :size="14" />
        <span>{{ contextMenu.type === 'edge' ? t('删除连线') : t('删除') }}</span>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, onMounted, reactive, ref, toRef } from 'vue';

  import { Copy, Settings, Trash2 } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  import { useDagEditor } from '../composables/context';
  import { useDagDnd } from '../composables/useDagDnd';
  import { useDagEdges } from '../composables/useDagEdges';
  import { useDagGraph } from '../composables/useDagGraph';
  import { useDagNodes } from '../composables/useDagNodes';
  import DagCanvas from '../DagCanvas.vue';
  import TopologyAlert from './TopologyAlert.vue';

  import type { DagCanvasExposed } from '../composables/context';

  const { t } = useI18n();

  const props = defineProps<{
    topologyError: null | string;
    topologyLoading: boolean;
  }>();

  const topologyError = toRef(props, 'topologyError');

  defineEmits<{
    (event: 'reload'): void;
  }>();

  const canvasRef = ref<InstanceType<typeof DagCanvas> | null>(null);

  const ctx = useDagEditor();
  const dagGraph = useDagGraph(ctx);
  const dagNodes = useDagNodes(ctx);
  const dagEdges = useDagEdges(ctx);

  const handleGraphReady = () => {
    if (canvasRef.value) dagGraph.handleGraphReady(canvasRef.value as unknown as DagCanvasExposed);

    // Graph 初始化完成后，创建 Dnd 实例并挂载到 ctx
    if (ctx.graph.value && !ctx.isReadOnly.value) {
      ctx.dnd.value = useDagDnd(ctx, {
        addNode: dagNodes.addNode,
        restoreNode: dagNodes.restoreNode,
      });
    }
  };

  const contextMenu = reactive({
    visible: false,
    x: 0,
    y: 0,
    type: 'node' as 'edge' | 'node',
    targetId: '',
  });

  const dismissContextMenu = () => {
    contextMenu.visible = false;
  };

  const contextMenuStyle = computed(() => {
    const menuWidth = 120;
    const menuHeight = contextMenu.type === 'node' ? 100 : 36;
    const x = contextMenu.x + menuWidth > window.innerWidth ? contextMenu.x - menuWidth : contextMenu.x;
    const y = contextMenu.y + menuHeight > window.innerHeight ? contextMenu.y - menuHeight : contextMenu.y;
    return { left: `${x}px`, top: `${y}px` };
  });

  ctx.on('contextmenu:show', detail => {
    contextMenu.visible = true;
    contextMenu.x = detail.x;
    contextMenu.y = detail.y;
    contextMenu.type = detail.type;
    contextMenu.targetId = detail.targetId;
  });

  ctx.on('contextmenu:dismiss', dismissContextMenu);

  ctx.on('edge:connected', edge => {
    dagEdges.handleEdgeConnected(edge);
    if (ctx.editorMode.value === 'connect') {
      ctx.emit('connect:completed');
    }
  });

  ctx.on('connect:request', ({ sourceId, targetId }) => {
    const edge = dagEdges.addEdge(sourceId, targetId);
    if (edge) {
      ctx.emit('connect:completed');
    }
  });

  const handleConnectionValidate = (sourceId: string, targetId: string) =>
    dagEdges.validateConnection(sourceId, targetId);

  const handleContextConfig = () => {
    const nodeId = contextMenu.targetId;
    dismissContextMenu();
    ctx.emit('node:dblclick', nodeId);
  };

  const handleContextCopy = async () => {
    const nodeId = contextMenu.targetId;
    dismissContextMenu();
    await dagNodes.copyNode(nodeId);
  };

  const handleContextDelete = () => {
    const target = { type: contextMenu.type, id: contextMenu.targetId };
    dismissContextMenu();
    ctx.emit('delete:request', target);
  };

  const handleGlobalClick = () => {
    if (contextMenu.visible) dismissContextMenu();
  };

  const handleNodeMoreClick = (e: Event) => {
    if (ctx.isReadOnly.value) return;
    const { nodeId, x, y } = (e as CustomEvent).detail;
    contextMenu.visible = true;
    contextMenu.x = x;
    contextMenu.y = y;
    contextMenu.type = 'node';
    contextMenu.targetId = nodeId;
  };

  onMounted(() => {
    document.addEventListener('click', handleGlobalClick, true);
    window.addEventListener('dag-node-more-click', handleNodeMoreClick);
  });

  onBeforeUnmount(() => {
    document.removeEventListener('click', handleGlobalClick, true);
    window.removeEventListener('dag-node-more-click', handleNodeMoreClick);
    dagGraph.unbindMutationEvents();
    // 清理 Dnd / Snapline 资源
    ctx.dnd.value?.dispose();
    ctx.dnd.value = null;
  });
</script>

<style scoped>
  .canvas-container :deep(.bk-nested-loading) {
    width: 100%;
    height: 100%;
  }
</style>
