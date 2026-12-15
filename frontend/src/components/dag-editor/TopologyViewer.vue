<template>
  <div class="topology-viewer relative w-full h-full flex flex-col min-h-0">
    <!-- 错误提示 -->
    <TopologyAlert
      :topology-error="topologyError"
      @dismiss="topologyError = null"
      @reload="loadData"
    />

    <div class="h-12 shrink-0 flex items-center justify-between px-4 bg-white border-b border-border gap-3">
      <span
        v-if="!loading && !topologyError"
        class="text-xs text-sub"
        >{{ t('{n} 个实例', { n: instanceCount }) }}</span
      >
      <span v-else />
      <div class="flex items-center gap-1 shrink-0">
        <bk-input
          v-model="searchQuery"
          :aria-label="t('搜索实例或模板')"
          class="!w-[240px] mr-2"
          clearable
          data-testid="topology-search"
          :disabled="!instanceCount"
          :placeholder="t('搜索实例或模板，回车定位')"
          size="small"
          type="search"
          @enter="locateNextMatch"
        />
        <bk-button
          v-if="topologyGroups.length"
          class="mr-2"
          data-testid="topology-toggle-groups"
          size="small"
          text
          theme="primary"
          @click="toggleAllGroups"
          >{{ allGroupsExpanded ? t('全部折叠') : t('全部展开') }}</bk-button
        >
        <bk-button
          v-bk-tooltips="t('缩小')"
          :aria-label="t('缩小')"
          :disabled="!ctx.nodes.value.length || view.scale <= TOPOLOGY_MIN_SCALE"
          text
          @click="zoomBy(-TOPOLOGY_SCALE_STEP)"
          ><Minus :size="16"
        /></bk-button>
        <span class="text-xs w-12 text-center">{{ zoomPercent }}%</span>
        <bk-button
          v-bk-tooltips="t('放大')"
          :aria-label="t('放大')"
          :disabled="!ctx.nodes.value.length || view.scale >= TOPOLOGY_MAX_SCALE"
          text
          @click="zoomBy(TOPOLOGY_SCALE_STEP)"
          ><Plus :size="16"
        /></bk-button>
        <bk-button
          v-bk-tooltips="t('适配画布')"
          :aria-label="t('适配画布')"
          :disabled="!ctx.nodes.value.length"
          text
          @click="fitView()"
          ><Maximize :size="16"
        /></bk-button>
        <bk-button
          v-bk-tooltips="t('重置缩放')"
          :aria-label="t('重置缩放')"
          :disabled="!ctx.nodes.value.length"
          text
          @click="fitView(1)"
          ><RotateCcw :size="16"
        /></bk-button>
      </div>
    </div>
    <!-- 主区域 -->
    <div
      v-bkloading="{ loading }"
      class="relative flex-1 min-h-[570px] overflow-hidden"
    >
      <!-- 泳道背景：横向铺满视口，仅随画布纵向平移与缩放 -->
      <div
        v-if="laneViews.length"
        class="topology-lanes-bg absolute inset-[1px] z-0 pointer-events-none overflow-hidden"
        data-testid="topology-lanes"
      >
        <div
          v-for="lane in laneViews"
          :key="lane.layer"
          class="absolute left-0 right-0 border-b border-[#EAEBF0]"
          :data-layer="lane.layer"
          :style="{ top: `${lane.top}px`, height: `${lane.height}px` }"
        >
          <span
            v-if="lane.empty"
            class="absolute top-1/2 -translate-y-1/2 text-xs text-sub"
            :style="{ left: `${LANE_GUTTER + 16}px` }"
            >{{ t('暂无实例') }}</span
          >
        </div>
      </div>

      <!-- 空态：nodes 为空且不在加载中 -->
      <div
        v-if="!loading && !topologyError && ctx.nodes.value.length === 0"
        class="absolute inset-0 flex-center text-content z-10"
      >
        <bk-exception type="empty"
          ><span>{{ t('暂无组件') }}</span></bk-exception
        >
      </div>

      <!-- 画布（传入空数组避免 DagCanvas 内置 EmptyState） -->
      <DagCanvas
        ref="canvasRef"
        :auto-render="false"
        disable-drop
        disable-interaction
        :edges="ctx.edges.value"
        hide-ports
        :nodes="ctx.nodes.value.length ? ctx.nodes.value : []"
        readonly
        :shape-registry="SHAPE_REGISTRY"
        transparent
        :wheel-zoom="false"
        @graph-ready="handleGraphReady"
      />

      <!-- 层名栏：固定在左侧，不随横向平移 -->
      <div
        v-if="laneViews.length"
        class="absolute left-[1px] top-[1px] bottom-[1px] z-[1] pointer-events-none overflow-hidden bg-[#FAFBFD] border-r border-[#DCDEE5]"
        data-testid="topology-lane-gutter"
        :style="{ width: `${LANE_GUTTER}px` }"
      >
        <div
          v-for="lane in laneViews"
          :key="lane.layer"
          class="absolute left-0 right-0 border-b border-[#EAEBF0]"
          :style="{ top: `${lane.top}px`, height: `${lane.height}px` }"
        >
          <span
            class="absolute left-0 right-0 flex items-center gap-1.5 px-3 text-[12px] font-semibold text-title"
            :style="{ top: `${lane.labelOffset}px`, height: `${LANE_LABEL_HEIGHT}px` }"
          >
            <component
              :is="lane.definition.icon"
              class="shrink-0"
              :size="14"
              :style="{ color: lane.definition.color }"
            />
            {{ t(lane.definition.label) }}
          </span>
        </div>
      </div>

      <!-- 只读 ConfigForm（通过 provide 的 DagEditorContext 自动获取） -->
      <ConfigForm :key="configKey" />
    </div>
    <div class="h-10 px-4 shrink-0 border-t border-border bg-white flex items-center gap-6 text-xs text-content">
      <span
        v-for="item in EDGE_LEGEND"
        :key="item.label"
        class="inline-flex items-center gap-2"
      >
        <svg
          aria-hidden="true"
          height="8"
          viewBox="0 0 24 8"
          width="24"
        >
          <line
            :stroke="item.color"
            stroke-width="1.5"
            x1="0"
            x2="19"
            y1="4"
            y2="4"
          />
          <path
            d="M24 4 L16 0.5 L18 4 L16 7.5 Z"
            :fill="item.color"
          />
        </svg>
        {{ t(item.label) }}
      </span>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { type Ref, computed, onBeforeUnmount, onMounted, provide, ref, toRef, watch } from 'vue';

  import { Maximize, Minus, Plus, RotateCcw } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  import { createDagEditorContext, DAG_EDITOR_KEY } from './composables/context';
  import {
    type TopologyAnchorSpec,
    type TopologyBounds,
    type TopologyLane,
    assignEdgeTerminalAnchors,
    buildDeclaredEdges,
    clampLaneTranslate,
    fitLaneScale,
    layoutLayeredNodes,
    snapTopologyScale,
    stretchLaneLayout,
    TOPOLOGY_FRAME_SHAPE,
    TOPOLOGY_GROUP_SHAPE,
    TOPOLOGY_MAX_SCALE,
    TOPOLOGY_MIN_SCALE,
    TOPOLOGY_NODE_SIZE,
    TOPOLOGY_SCALE_STEP,
    topologyFrameId,
  } from './composables/layeredTopology';
  import {
    type TopologyEdge,
    type TopologyGroup,
    aggregateTopologyEdges,
    collectTopologyGroups,
    matchesTopologyQuery,
    TOPOLOGY_GROUP_TOGGLE_KEY,
  } from './composables/topologyGroups';
  import { useDagGraph } from './composables/useDagGraph';
  import { useDagNodes } from './composables/useDagNodes';
  import { loadTopologyFromApi } from './composables/useDagTopology';
  import DagCanvas from './DagCanvas.vue';
  import ConfigForm from './editor/ConfigForm.vue';
  import TopologyAlert from './editor/TopologyAlert.vue';
  import TopologyGroupFrame from './TopologyGroupFrame.vue';
  import TopologyGroupNode from './TopologyGroupNode.vue';
  import TopologyNode from './TopologyNode.vue';
  import { COMPONENT_LAYERS, resolveComponentLayer } from '@/constants/componentLayers';

  import type { TopologyCellData } from './composables/useTopologyCell';
  import type { DagCanvasExposed, DagEdge, DagNode, ShapeRegistryItem } from './types';
  import type { EdgeLabel, TerminalData } from '@antv/x6';

  const LANE_GUTTER = 96;
  const LANE_LABEL_HEIGHT = 20;
  const LANE_LABEL_INSET = 12;
  const VIEW_PADDING = 24;
  // 触控板捏合会产生大量小幅 wheel 事件，累计到阈值才缩放一档
  const WHEEL_ZOOM_THRESHOLD = 40;
  const EDGE_COLORS = { carrier: '#087F8C', reference: '#979BA5' } as const;
  const EDGE_LEGEND = [
    { label: '部署载体', color: EDGE_COLORS.carrier },
    { label: '引用', color: EDGE_COLORS.reference },
  ];
  const DIMMED_OPACITY = 0.15;
  const LAYER_KEYS = Object.keys(COMPONENT_LAYERS);
  const SHAPE_REGISTRY: ShapeRegistryItem[] = [
    { shape: 'layered-topology-node', component: TopologyNode, ...TOPOLOGY_NODE_SIZE },
    { shape: TOPOLOGY_GROUP_SHAPE, component: TopologyGroupNode, ...TOPOLOGY_NODE_SIZE },
    { shape: TOPOLOGY_FRAME_SHAPE, component: TopologyGroupFrame },
  ];

  // ─── Props ───

  const props = defineProps<{
    bcsProjectCode?: string;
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
  const bcsProjectCodeRef = toRef(props, 'bcsProjectCode') as Ref<string>;

  const ctx = createDagEditorContext(spaceIdRef, environmentIdRef, isReadOnlyRef, bkBizIdRef, bcsProjectCodeRef);

  // provide 给 ConfigForm（通过 useDagEditor() 注入）
  provide(DAG_EDITOR_KEY, ctx);

  // useDagNodes 用于 enrichNodesWithTemplates
  const dagNodes = useDagNodes(ctx);

  // useDagGraph 用于画布事件绑定；拓扑 Tab 隐藏挂载，首次可见时按泳道适配
  const dagGraph = useDagGraph(ctx, {
    // 聚合卡片单击展开，展开框只作容器；二者都不是实例，不参与选中与打开配置
    interceptNodeEvent: (type, nodeId) => {
      const shape = ctx.nodes.value.find(node => node.id === nodeId)?.metadata?.nodeShape;
      if (shape === TOPOLOGY_GROUP_SHAPE) {
        if (type === 'click') toggleGroup(nodeId);
        return true;
      }
      return shape === TOPOLOGY_FRAME_SHAPE;
    },
    onFirstVisible: () => {
      if (!hasFitted) fitView();
    },
  });

  // ─── Refs ───

  const canvasRef = ref<InstanceType<typeof DagCanvas> | null>(null);
  const loading = ref(false);
  const topologyError = ref<null | string>(null);
  const configEpoch = ref(0);
  const configKey = computed(
    () =>
      `${props.spaceId}:${props.environmentId}:${configEpoch.value}:${ctx.allNodes.value
        .map(node => node.id)
        .sort()
        .join(',')}`,
  );
  let abortController: AbortController | null = null;

  // ─── 泳道 ───

  /** 未拉伸的自然布局；视口高度或比例变化时据此重新拉伸泳道 */
  let naturalLayout: null | ReturnType<typeof layoutLayeredNodes> = null;
  let hasFitted = false;
  let clamping = false;
  let wheelZoomDelta = 0;
  const lanes = ref<TopologyLane[]>([]);
  const bounds = ref<TopologyBounds>({ x: 0, y: 0, width: 0, height: 0 });
  const view = ref({ tx: 0, ty: 0, scale: 1 });
  const zoomPercent = computed(() => Math.round(view.value.scale * 100));

  // ─── 模板聚合与搜索 ───

  /** 环境的全部实例与声明连线；ctx.nodes / ctx.edges 为聚合后实际渲染的节点与连线 */
  let instances: DagNode[] = [];
  let instanceEdges: DagEdge[] = [];
  let matchCursor = -1;
  const instanceCount = ref(0);
  const topologyGroups = ref<TopologyGroup[]>([]);
  const expandedGroups = ref<ReadonlySet<string>>(new Set());
  const searchQuery = ref('');
  const allGroupsExpanded = computed(
    () => topologyGroups.value.length > 0 && topologyGroups.value.every(group => expandedGroups.value.has(group.id)),
  );
  provide(TOPOLOGY_GROUP_TOGGLE_KEY, groupId => toggleGroup(groupId));

  const laneViews = computed(() =>
    lanes.value.map(lane => {
      const top = view.value.ty + lane.y * view.value.scale;
      const height = lane.height * view.value.scale;
      const definition = COMPONENT_LAYERS[lane.layer];
      const inset = Math.max(0, Math.min(LANE_LABEL_INSET, (height - LANE_LABEL_HEIGHT) / 2));
      return {
        ...lane,
        top,
        height,
        definition,
        fill: `${definition.background}80`,
        // 泳道上沿移出视口时层名下移，保持可见
        labelOffset: Math.max(inset, Math.min(-top + inset, height - LANE_LABEL_HEIGHT - inset)),
      };
    }),
  );

  const syncView = () => {
    const graph = ctx.graph.value;
    if (!graph) return;
    const { tx, ty } = graph.translate();
    view.value = { tx, ty, scale: graph.zoom() };
  };

  const viewArea = () => {
    const container = ctx.graph.value?.container as HTMLElement | undefined;
    const width = container?.clientWidth || 0;
    const height = container?.clientHeight || 0;
    return width && height ? { width, height, gutter: LANE_GUTTER, padding: VIEW_PADDING } : null;
  };

  const positionNodes = () => {
    const graph = ctx.graph.value;
    if (!graph) return;
    for (const node of ctx.nodes.value) {
      const cell = graph.getCellById(node.id);
      if (cell?.isNode()) cell.position(node.position.x, node.position.y);
    }
  };

  type ViewPosition = 'keep' | 'start' | { anchorId: string; screenY: number } | { x: number; y: number };

  /**
   * 以指定比例重新拉伸泳道铺满画布并约束平移。
   * position：start 从内容起点展示；keep 保持当前位置；坐标表示以该画布点为中心缩放；
   * anchorId 表示让该节点上沿保持在 screenY 处（展开 / 收起分组时视口不跳动）。
   */
  const applyView = (scale: number, position: ViewPosition) => {
    const graph = ctx.graph.value;
    const area = viewArea();
    if (!graph || !area || !naturalLayout) return false;
    const previous = view.value;
    const layout = stretchLaneLayout(naturalLayout, area.height / scale);
    ctx.nodes.value = layout.nodes;
    lanes.value = layout.lanes;
    bounds.value = layout.bounds;
    positionNodes();
    let { tx, ty } = previous;
    if (position === 'start') {
      tx = Number.MAX_SAFE_INTEGER;
      ty = Number.MAX_SAFE_INTEGER;
    } else if (typeof position === 'object' && 'anchorId' in position) {
      const anchor = layout.nodes.find(node => node.id === position.anchorId);
      if (anchor) ty = position.screenY - anchor.position.y * scale;
    } else if (position !== 'keep') {
      tx = position.x - ((position.x - previous.tx) / previous.scale) * scale;
      ty = position.y - ((position.y - previous.ty) / previous.scale) * scale;
    }
    const next = clampLaneTranslate({ ...area, bounds: layout.bounds, scale, tx, ty });
    clamping = true;
    try {
      if (graph.zoom() !== scale) graph.zoomTo(scale);
      graph.translate(next.tx, next.ty);
    } finally {
      clamping = false;
    }
    if (ctx.canvas.value) ctx.viewport.value = ctx.canvas.value.syncViewport();
    syncView();
    return true;
  };

  /** 适配画布：按 10% 档位选择能完整展示的最大比例；指定 scale 时按该比例从起点展示。 */
  const fitView = (scale?: number) => {
    const area = viewArea();
    if (!area || !naturalLayout || !ctx.nodes.value.length) return;
    const next = scale ?? fitLaneScale({ ...area, bounds: naturalLayout.bounds });
    if (applyView(next, 'start')) hasFitted = true;
  };

  const zoomBy = (delta: number, center?: { x: number; y: number }) => {
    const area = viewArea();
    const next = snapTopologyScale(view.value.scale + delta);
    if (!area || next === view.value.scale) return;
    applyView(next, center ?? { x: area.width / 2, y: area.height / 2 });
  };

  /** 拖拽平移时把视口约束在内容范围内 */
  const handleTranslate = () => {
    const graph = ctx.graph.value;
    const area = viewArea();
    if (clamping || !graph || !area || !naturalLayout) {
      syncView();
      return;
    }
    const current = graph.translate();
    const next = clampLaneTranslate({ ...area, bounds: bounds.value, scale: graph.zoom(), ...current });
    if (Math.abs(next.tx - current.tx) > 0.5 || Math.abs(next.ty - current.ty) > 0.5) {
      clamping = true;
      try {
        graph.translate(next.tx, next.ty);
      } finally {
        clamping = false;
      }
    }
    syncView();
  };

  const handleResize = () => {
    if (!hasFitted) fitView();
    else applyView(view.value.scale, 'keep');
  };

  /** 滚轮平移画布；按住 Ctrl / ⌘（含触控板捏合）时按 10% 档位缩放 */
  const handleWheel = (event: WheelEvent) => {
    const graph = ctx.graph.value;
    const area = viewArea();
    if (!graph || !area || !naturalLayout) return;
    const container = graph.container as HTMLElement;
    if (event.ctrlKey || event.metaKey) {
      event.preventDefault();
      wheelZoomDelta += event.deltaY;
      if (Math.abs(wheelZoomDelta) < WHEEL_ZOOM_THRESHOLD) return;
      const rect = container.getBoundingClientRect();
      zoomBy(wheelZoomDelta > 0 ? -TOPOLOGY_SCALE_STEP : TOPOLOGY_SCALE_STEP, {
        x: event.clientX - rect.left,
        y: event.clientY - rect.top,
      });
      wheelZoomDelta = 0;
      return;
    }
    const scale = graph.zoom();
    const overflow =
      bounds.value.width * scale > area.width - area.gutter - area.padding * 2 ||
      bounds.value.height * scale > area.height;
    if (!overflow) return;
    event.preventDefault();
    const { tx, ty } = graph.translate();
    graph.translate(tx - event.deltaX, ty - event.deltaY);
  };

  const isSameTerminal = (terminal: TerminalData, cell: string, anchor: TopologyAnchorSpec) => {
    const current = terminal as {
      anchor?: { args?: { dx?: number; dy?: number }; name?: string };
      cell?: string;
      port?: string;
    };
    return (
      current.cell === cell &&
      !current.port &&
      current.anchor?.name === anchor.name &&
      (current.anchor?.args?.dx ?? 0) === (anchor.args?.dx ?? 0) &&
      (current.anchor?.args?.dy ?? 0) === (anchor.args?.dy ?? 0)
    );
  };

  const decorateGraph = () => {
    const graph = ctx.graph.value;
    if (!graph) return;
    const nodesById = new Map(ctx.nodes.value.map(node => [node.id, node]));
    const edgeAnchors = assignEdgeTerminalAnchors(ctx.nodes.value, ctx.edges.value);
    graph.startBatch('layered-topology');
    try {
      positionNodes();
      // 展开框垫在连线与成员节点之下
      for (const node of graph.getNodes()) {
        node.setZIndex(nodesById.get(node.id)?.metadata?.nodeShape === TOPOLOGY_FRAME_SHAPE ? 0 : 2);
      }
      for (const edge of ctx.edges.value as TopologyEdge[]) {
        const cell = graph.getCellById(edge.id);
        const source = nodesById.get(edge.source);
        const target = nodesById.get(edge.target);
        const anchors = edgeAnchors.get(edge.id);
        if (!cell?.isEdge() || !source || !target || !anchors) continue;
        if (!isSameTerminal(cell.getSource(), source.id, anchors.source)) {
          cell.setSource({ cell: source.id, anchor: anchors.source });
        }
        if (!isSameTerminal(cell.getTarget(), target.id, anchors.target)) {
          cell.setTarget({ cell: target.id, anchor: anchors.target });
        }
        // 以源节点的实际中心坐标作为对端排序参考：当两个节点对齐在同一条轴线上时，
        // 若锚点在另一侧被散开（如 sbx_game 顶边 dx=+11），仍可与对端目标锚点（dx=0）保持对齐或按需采用直线路由。
        const color = edge.relationType === 'carrier' ? EDGE_COLORS.carrier : EDGE_COLORS.reference;
        cell.setAttrs({
          line: {
            stroke: color,
            strokeWidth: 1.5,
            strokeDasharray: '',
            targetMarker: { name: 'classic', width: 8, height: 7, fill: color, stroke: color },
          },
        });
        cell.setRouter({
          name: 'manhattan',
          args: {
            padding: 16,
            step: 8,
            snapToGrid: false,
            excludeShapes: [TOPOLOGY_FRAME_SHAPE],
            startDirections: [anchors.source.name],
            endDirections: [anchors.target.name],
          },
        });
        cell.setConnector({ name: 'rounded', args: { radius: 6 } });
        cell.setLabels(edgeLabels(edge, 1));
        cell.setZIndex(1);
      }
      // 只读拓扑不展示连接桩，连线改为直接锚定节点边缘
      for (const node of graph.getNodes()) {
        if (node.getPorts().length) node.removePorts();
      }
    } finally {
      graph.stopBatch('layered-topology');
    }
    applyHighlight();
  };

  /** 合并连线在中点标注数量 */
  const edgeLabels = (edge: TopologyEdge, opacity: number): EdgeLabel[] => {
    if (!edge.count || edge.count < 2) return [];
    const color = edge.relationType === 'carrier' ? EDGE_COLORS.carrier : EDGE_COLORS.reference;
    return [
      {
        position: 0.5,
        attrs: {
          label: { text: `×${edge.count}`, fill: color, fontSize: 11, opacity },
          body: { fill: '#FFFFFF', stroke: color, strokeWidth: 1, rx: 8, ry: 8, opacity },
        },
      },
    ];
  };

  /**
   * 搜索时只高亮命中的实例与包含命中成员的聚合卡片；无搜索词且选中实例时高亮其直接上下游；
   * 其余节点与连线淡化。展开框始终不淡化。
   */
  const applyHighlight = () => {
    const graph = ctx.graph.value;
    if (!graph) return;
    const query = searchQuery.value.trim();
    const selectedId = ctx.selectedNodeId.value;
    const lit = new Set<string>();
    const matchCounts = new Map<string, number>();
    const active = Boolean(query) || Boolean(selectedId);
    if (query) {
      const instanceById = new Map(instances.map(node => [node.id, node]));
      for (const node of ctx.nodes.value) {
        const group = node.metadata?.topologyGroup;
        if (group?.expanded) continue;
        const count = group
          ? group.memberIds.filter(id => matchesTopologyQuery(instanceById.get(id)!, query)).length
          : Number(matchesTopologyQuery(node, query));
        if (!count) continue;
        lit.add(node.id);
        if (group) matchCounts.set(node.id, count);
      }
    } else if (selectedId) {
      lit.add(selectedId);
      for (const edge of ctx.edges.value) {
        if (edge.source === selectedId) lit.add(edge.target);
        if (edge.target === selectedId) lit.add(edge.source);
      }
    }
    for (const cell of graph.getNodes()) {
      const data = cell.getData() as TopologyCellData | undefined;
      if (data?.metadata?.topologyGroup?.expanded) continue;
      const dimmed = active && !lit.has(cell.id);
      const matchCount = matchCounts.get(cell.id) ?? 0;
      if (Boolean(data?._dimmed) !== dimmed || (data?._matchCount ?? 0) !== matchCount) {
        cell.setData({ _dimmed: dimmed, _matchCount: matchCount });
      }
    }
    const edgesById = new Map((ctx.edges.value as TopologyEdge[]).map(edge => [edge.id, edge]));
    for (const cell of graph.getEdges()) {
      const edge = edgesById.get(cell.id);
      if (!edge) continue;
      const opacity =
        !active ||
        (query ? lit.has(edge.source) && lit.has(edge.target) : [edge.source, edge.target].includes(selectedId!))
          ? 1
          : DIMMED_OPACITY;
      if (cell.attr('line/opacity') !== opacity) cell.attr('line/opacity', opacity);
      if (edge.count && edge.count > 1) cell.setLabels(edgeLabels(edge, opacity));
    }
  };

  /** 按当前展开状态生成渲染节点、聚合连线与自然布局；不触碰画布 */
  const rebuildLayout = () => {
    naturalLayout = layoutLayeredNodes(instances, instanceEdges, {
      groups: topologyGroups.value,
      expanded: expandedGroups.value,
    });
    ctx.nodes.value = naturalLayout.nodes;
    ctx.edges.value = aggregateTopologyEdges(instanceEdges, topologyGroups.value, expandedGroups.value);
    lanes.value = naturalLayout.lanes;
    bounds.value = naturalLayout.bounds;
    if (ctx.selectedNodeId.value && !ctx.nodes.value.some(node => node.id === ctx.selectedNodeId.value)) {
      ctx.selectedNodeId.value = null;
    }
  };

  const refreshGraph = (position: ViewPosition) => {
    rebuildLayout();
    if (!ctx.graph.value) return;
    const area = viewArea();
    if (area && naturalLayout) {
      const stretched = stretchLaneLayout(naturalLayout, area.height / view.value.scale);
      ctx.nodes.value = stretched.nodes;
      lanes.value = stretched.lanes;
      bounds.value = stretched.bounds;
    }
    dagGraph.patchGraph();
    decorateGraph();
    applyView(view.value.scale, position);
  };

  const setExpandedGroups = (next: ReadonlySet<string>, position: ViewPosition = 'keep') => {
    expandedGroups.value = next;
    refreshGraph(position);
  };

  const toggleGroup = (groupId: string) => {
    const expanded = expandedGroups.value.has(groupId);
    const next = new Set(expandedGroups.value);
    if (expanded) next.delete(groupId);
    else next.add(groupId);
    const current = ctx.nodes.value.find(node => node.id === (expanded ? topologyFrameId(groupId) : groupId));
    setExpandedGroups(
      next,
      current
        ? {
            anchorId: expanded ? groupId : topologyFrameId(groupId),
            screenY: view.value.ty + current.position.y * view.value.scale,
          }
        : 'keep',
    );
  };

  const toggleAllGroups = () => {
    setExpandedGroups(allGroupsExpanded.value ? new Set() : new Set(topologyGroups.value.map(group => group.id)));
  };

  const selectNode = (nodeId: string) => {
    const graph = ctx.graph.value;
    const previous = ctx.selectedNodeId.value;
    if (previous && previous !== nodeId) graph?.getCellById(previous)?.setData({ _selected: false });
    graph?.getCellById(nodeId)?.setData({ _selected: true });
    ctx.selectedNodeId.value = nodeId;
    ctx.selectedEdgeId.value = null;
  };

  /** 把实例移到视口中央（受平移约束）并选中 */
  const focusNode = (nodeId: string) => {
    const graph = ctx.graph.value;
    const area = viewArea();
    const node = ctx.nodes.value.find(item => item.id === nodeId);
    if (!graph || !area || !node) return;
    const { scale } = view.value;
    const next = clampLaneTranslate({
      ...area,
      bounds: bounds.value,
      scale,
      tx: area.width / 2 - (node.position.x + node.size.width / 2) * scale,
      ty: area.height / 2 - (node.position.y + node.size.height / 2) * scale,
    });
    clamping = true;
    try {
      graph.translate(next.tx, next.ty);
    } finally {
      clamping = false;
    }
    syncView();
    selectNode(nodeId);
  };

  /** 回车依次定位命中的实例，命中成员所在的折叠组会先展开 */
  const locateNextMatch = () => {
    const query = searchQuery.value.trim();
    if (!query) return;
    const layerIndex = (node: DagNode) => LAYER_KEYS.indexOf(resolveComponentLayer(node.templateData?.layer));
    const matches = instances
      .filter(node => matchesTopologyQuery(node, query))
      .sort((left, right) => layerIndex(left) - layerIndex(right) || left.refName.localeCompare(right.refName));
    if (!matches.length) return;
    matchCursor = (matchCursor + 1) % matches.length;
    const target = matches[matchCursor];
    const group = topologyGroups.value.find(item => item.members.some(member => member.id === target.id));
    if (group && !expandedGroups.value.has(group.id)) setExpandedGroups(new Set([...expandedGroups.value, group.id]));
    focusNode(target.id);
  };

  const resetInstances = () => {
    instances = [];
    instanceEdges = [];
    instanceCount.value = 0;
    topologyGroups.value = [];
  };

  watch(searchQuery, () => {
    matchCursor = -1;
    applyHighlight();
  });
  watch(() => ctx.selectedNodeId.value, applyHighlight);

  // ─── 数据加载 ───

  let initialLoaded = false;
  let requestVersion = 0;

  const loadData = async (options?: { silent?: boolean }) => {
    const silent = options?.silent ?? false;
    if (silent && loading.value) return;
    if (!props.environmentId) return;
    const version = ++requestVersion;
    abortController?.abort();
    abortController = new AbortController();
    const environmentId = props.environmentId;
    const spaceId = props.spaceId;

    if (!silent) {
      loading.value = true;
      topologyError.value = null;
    }

    try {
      const topologyResult = await loadTopologyFromApi(spaceId, environmentId, {
        declaredView: true,
        signal: abortController.signal,
      });
      if (version !== requestVersion || environmentId !== props.environmentId || spaceId !== props.spaceId) return;

      topologyError.value = null;
      ctx.nodes.value = topologyResult.nodes;
      ctx.allNodes.value = topologyResult.allNodes;
      ctx.edges.value = buildDeclaredEdges(ctx.nodes.value, topologyResult.edges);
      ctx.templates.value = topologyResult.nodes
        .map(node => node.templateData)
        .filter((template): template is NonNullable<typeof template> => !!template);

      // 为节点补充模板数据（同时处理 allNodes 中被过滤掉的节点）
      dagNodes.enrichNodesWithTemplates();
      instances = ctx.nodes.value;
      instanceEdges = ctx.edges.value;
      instanceCount.value = instances.length;
      topologyGroups.value = collectTopologyGroups(instances);
      const groupIds = new Set(topologyGroups.value.map(group => group.id));
      expandedGroups.value = new Set([...expandedGroups.value].filter(id => groupIds.has(id)));
      if (ctx.selectedNodeId.value && !instances.some(node => node.id === ctx.selectedNodeId.value)) {
        ctx.selectedNodeId.value = null;
        configEpoch.value++;
      }
      rebuildLayout();

      if (silent && hasFitted) {
        // 增量更新，保留选中状态、tooltip 与当前视口
        dagGraph.patchGraph();
        decorateGraph();
        applyView(view.value.scale, 'keep');
      } else if (silent) {
        dagGraph.patchGraph();
        decorateGraph();
        fitView();
      } else {
        dagGraph.renderGraph();
        decorateGraph();
        fitView();
      }

      initialLoaded = true;
    } catch (error) {
      if (version === requestVersion) {
        topologyError.value =
          error instanceof Error && error.message === '环境实例超过拓扑展示上限'
            ? t('环境实例超过拓扑展示上限')
            : t('加载拓扑数据失败，请稍后重试');
        resetInstances();
        ctx.nodes.value = [];
        ctx.allNodes.value = [];
        ctx.edges.value = [];
        naturalLayout = null;
        lanes.value = [];
        ctx.selectedNodeId.value = null;
        ctx.selectedEdgeId.value = null;
        configEpoch.value++;
        dagGraph.renderGraph();
      }
    } finally {
      if (version === requestVersion) {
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
    const graph = ctx.graph.value;
    if (!graph) return;
    graph.on('translate', handleTranslate);
    graph.on('scale', syncView);
    graph.on('resize', handleResize);
    (graph.container as HTMLElement).addEventListener('wheel', handleWheel, { passive: false });
    if (ctx.nodes.value.length) {
      decorateGraph();
      fitView();
    }
  };

  // ─── 生命周期 ───

  onMounted(() => {
    loadData();
  });
  watch(
    () => [props.spaceId, props.environmentId],
    () => {
      initialLoaded = false;
      resetInstances();
      expandedGroups.value = new Set();
      searchQuery.value = '';
      ctx.nodes.value = [];
      ctx.allNodes.value = [];
      ctx.edges.value = [];
      ctx.templates.value = [];
      naturalLayout = null;
      hasFitted = false;
      lanes.value = [];
      ctx.selectedNodeId.value = null;
      ctx.selectedEdgeId.value = null;
      configEpoch.value++;
      dagGraph.renderGraph();
      loadData();
    },
  );
  onBeforeUnmount(() => {
    requestVersion++;
    abortController?.abort();
    dagGraph.unbindMutationEvents();
    const graph = ctx.graph.value;
    graph?.off('translate', handleTranslate);
    graph?.off('scale', syncView);
    graph?.off('resize', handleResize);
    (graph?.container as HTMLElement | undefined)?.removeEventListener('wheel', handleWheel);
    ctx.graph.value = null;
    ctx.canvas.value = null;
  });

  // ─── 暴露方法 ───

  defineExpose({
    reloadTopology,
  });
</script>

<style scoped>
  .topology-viewer {
    background: #fcfdfe;
  }
  .topology-lanes-bg {
    background-color: #fcfdfe;
    background-image: radial-gradient(#dce2ec 1px, transparent 1px);
    background-size: 16px 16px;
  }
</style>
