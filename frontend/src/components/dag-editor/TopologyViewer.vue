<template>
  <div class="topology-viewer relative w-full h-full flex flex-col min-h-0">
    <!-- 错误提示 -->
    <TopologyAlert
      :topology-error="topologyError"
      @dismiss="topologyError = null"
      @reload="loadData"
    />

    <!-- 主区域 -->
    <div
      v-bkloading="{ loading }"
      class="relative flex-1 min-h-0"
    >
      <!-- 空态：nodes 为空且不在加载中 -->
      <div
        v-if="!loading && !topologyError && ctx.nodes.value.length === 0"
        class="absolute inset-0 flex-center text-content z-10"
      >
        <p class="color-[#979BA5] text-sm">{{ t('暂无组件') }}</p>
      </div>

      <!-- 画布（传入空数组避免 DagCanvas 内置 EmptyState） -->
      <DagCanvas
        ref="canvasRef"
        :auto-render="false"
        disable-drop
        disable-interaction
        :edges="ctx.edges.value"
        :nodes="ctx.nodes.value.length ? ctx.nodes.value : []"
        readonly
        @graph-ready="handleGraphReady"
      />

      <!-- 只读工具栏 -->
      <EditorToolbar
        :canvas-ref="ctx.canvas.value ?? undefined"
        :has-nodes="ctx.nodes.value.length > 0"
        :mode="'readonly'"
        :zoom-percent="zoomPercent"
      />

      <!-- 只读 ConfigForm（通过 provide 的 DagEditorContext 自动获取） -->
      <ConfigForm />
    </div>
  </div>
</template>

<script setup lang="ts">
  import { type Ref, computed, onMounted, provide, ref, toRef } from 'vue';

  import { useI18n } from 'vue-i18n';

  import { createDagEditorContext, DAG_EDITOR_KEY } from './composables/context';
  import { useDagGraph } from './composables/useDagGraph';
  import { useDagNodes } from './composables/useDagNodes';
  import { fetchTemplates, loadTopologyFromApi } from './composables/useDagTopology';
  import DagCanvas from './DagCanvas.vue';
  import ConfigForm from './editor/ConfigForm.vue';
  import EditorToolbar from './editor/EditorToolbar.vue';
  import TopologyAlert from './editor/TopologyAlert.vue';

  import type { DagCanvasExposed } from './types';

  // ─── Props ───

  const props = defineProps<{
    bkBizId?: null | number;
    environmentId: string;
    spaceId: string;
  }>();

  const { t } = useI18n();

  // ─── 最小化 DagEditorContext ───

  const spaceIdRef = toRef(props, 'spaceId');
  const environmentIdRef = toRef(props, 'environmentId');
  const isReadOnlyRef = ref(true);
  const bkBizIdRef = toRef(props, 'bkBizId') as Ref<null | number>;

  const ctx = createDagEditorContext(spaceIdRef, environmentIdRef, isReadOnlyRef, bkBizIdRef);

  // provide 给 ConfigForm（通过 useDagEditor() 注入）
  provide(DAG_EDITOR_KEY, ctx);

  // useDagNodes 用于 enrichNodesWithTemplates
  const dagNodes = useDagNodes(ctx);

  // useDagGraph 用于画布事件绑定和视口控制
  const dagGraph = useDagGraph(ctx);

  // ─── Refs ───

  const canvasRef = ref<InstanceType<typeof DagCanvas> | null>(null);
  const loading = ref(false);
  const topologyError = ref<null | string>(null);

  const zoomPercent = computed(() => dagGraph.zoomPercent.value);

  // ─── 数据加载 ───

  let initialLoaded = false;

  const loadData = async (options?: { silent?: boolean }) => {
    const silent = options?.silent ?? false;
    if (!props.environmentId) return;

    if (!silent) {
      loading.value = true;
      topologyError.value = null;
    }

    try {
      // 并行加载拓扑和模板
      const [topologyResult, templates] = await Promise.all([
        loadTopologyFromApi(props.spaceId, props.environmentId),
        fetchTemplates(props.spaceId),
      ]);

      ctx.nodes.value = topologyResult.nodes;
      ctx.allNodes.value = topologyResult.allNodes;
      ctx.edges.value = topologyResult.edges;
      ctx.templates.value = templates;

      // 为节点补充模板数据（同时处理 allNodes 中被过滤掉的节点）
      dagNodes.enrichNodesWithTemplates();

      if (silent) {
        // 增量更新，保留选中状态和 tooltip
        dagGraph.patchGraph();
      } else {
        // 全量渲染 + 重置视口
        dagGraph.renderGraph();
        dagGraph.resetViewport();
      }

      initialLoaded = true;
    } catch {
      if (!silent) {
        topologyError.value = t('加载拓扑数据失败，请稍后重试');
      }
    } finally {
      if (!silent) {
        loading.value = false;
      }
    }
  };

  const reloadTopology = async () => {
    if (!props.environmentId) return;
    await loadData({ silent: initialLoaded });
  };

  // ─── 画布事件 ───

  const handleGraphReady = () => {
    if (!canvasRef.value) return;

    // 使用 canvasRef（DagCanvas 组件实例，暴露 DagCanvasExposed 接口）
    dagGraph.handleGraphReady(canvasRef.value as unknown as DagCanvasExposed);
  };

  // ─── 生命周期 ───

  onMounted(() => {
    loadData();
  });

  // ─── 暴露方法 ───

  defineExpose({
    reloadTopology,
  });
</script>

<style scoped>
  .topology-viewer {
    background: #fafbfd;
  }
</style>
