<template>
  <div
    v-bkloading="{ loading }"
    :class="[
      'relative w-full h-full border border-border',
      { 'bg-table-header': !transparent, '!border-[#3A84FF]': isDndDragging },
    ]"
  >
    <div
      ref="containerRef"
      :class="['w-full h-full transition-[border-color] duration-200 ease-in-out', containerClass]"
    />
    <EmptyState
      v-if="showEmpty"
      class="absolute inset-0 flex-center pointer-events-none"
    />
    <slot
      name="toolbar"
      :reset-viewport="resetViewport"
      :zoom-in="zoomIn"
      :zoom-out="zoomOut"
      :zoom-percent="zoomPercent"
      :zoom-to-fit="zoomToFit"
    />
    <DagVueNodeHostItem
      v-for="entry in mountedVueEntries"
      :key="entry.mountKey"
      :entry="entry"
    />
  </div>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue';

  import { type Dom, type EdgeConfig, Graph, History } from '@antv/x6';
  import { register } from '@antv/x6-vue-shape';

  import ComponentNode from './ComponentNode.vue';
  import {
    buildEdgeAttrs,
    buildPorts,
    DEFAULT_EDGE_CONNECTOR,
    DEFAULT_EDGE_ROUTER,
    DEFAULT_EDGE_SHAPE,
    DEFAULT_NODE_SHAPE,
    NODE_HEIGHT,
    NODE_HOOK_STRIP_HEIGHT,
    NODE_WIDTH,
  } from './composables/helpers';
  import EmptyState from './EmptyState.vue';
  import {
    cleanupGraphVueNodes,
    DAG_VUE_SHAPE_VIEW,
    DagVueNodeHostItem,
    ensureDagVueShapeViewRegistered,
    useGraphVueEntries,
  } from './x6VueNodeView';

  import type {
    DagCanvasExposed,
    DagEdge,
    DagNode,
    EdgeShapeRegistryItem,
    GraphEventCallbacks,
    ShapeRegistryItem,
    ViewportState,
  } from './types';

  const FIT_VIEW_RETRY_TIMES = 6;

  // ─── Props ───

  interface Props {
    /** 是否自动监听 nodes/edges 变化并渲染（默认 true，编辑器场景建议 false 以手动控制） */
    autoRender?: boolean;
    /** 容器额外 class */
    containerClass?: string;
    /** 是否禁用拖拽放置 */
    disableDrop?: boolean;
    /** 是否禁用节点移动（只读场景通常禁用） */
    disableInteraction?: boolean;
    /** 边数据 */
    edges?: DagEdge[];

    /** 边 Shape 注册配置（可选，默认使用 dag-dependency-edge） */
    edgeShapeRegistry?: EdgeShapeRegistryItem[];

    /** 是否隐藏节点两侧的连接桩（只读流程图/拓扑图连线直接锚定节点边缘时开启） */
    hidePorts?: boolean;
    /** 是否正在拖拽（由 Dnd 插件驱动，控制蓝色边框高亮） */
    isDndDragging?: boolean;

    /** 加载状态 */
    loading?: boolean;

    /** 节点数据 */
    nodes: DagNode[];
    /** 只读模式 */
    readonly?: boolean;

    /** Shape 插件化注册：由外部传入节点/边的注册配置 */
    shapeRegistry?: ShapeRegistryItem[];
    /** 画布不绘制背景色，用于在画布下方叠加背景层 */
    transparent?: boolean;
    /** 是否启用图引擎内置的滚轮缩放（默认 true，自行处理滚轮时关闭） */
    wheelZoom?: boolean;
    /** 连接校验器（编辑模式用） */
    connectionValidator?: (sourceId: string, targetId: string) => boolean;
  }

  const props = withDefaults(defineProps<Props>(), {
    autoRender: true,
    edges: () => [],
    loading: false,
    readonly: false,
    shapeRegistry: () => [],
    edgeShapeRegistry: () => [],
    connectionValidator: undefined,
    containerClass: '',
    disableDrop: false,
    disableInteraction: false,
    hidePorts: false,
    isDndDragging: false,
    transparent: false,
    wheelZoom: true,
  });

  const emit = defineEmits<{
    (event: 'graph-ready', graph: Graph): void;
    (event: 'node-click', nodeId: string): void;
    (event: 'node-dblclick', nodeId: string): void;
    (event: 'edge-click', edgeId: string): void;
    (event: 'viewport-change'): void;
  }>();

  // ─── Internal State ───

  const containerRef = ref<HTMLDivElement | null>(null);
  const graphRef = shallowRef<Graph | null>(null);
  const graphViewCid = ref('');
  const getMountedEntries = useGraphVueEntries(() => graphViewCid.value);
  const mountedVueEntries = computed(() => getMountedEntries());

  const showEmpty = computed(() => !props.loading && props.nodes.length === 0 && !props.readonly);

  // 缩放百分比（供工具栏使用）
  const zoomPercent = ref(100);

  const syncZoomPercent = () => {
    const graph = graphRef.value;
    if (!graph) return;
    zoomPercent.value = Math.round(graph.zoom() * 100);
  };

  // ─── Shape Registration ───

  const registeredShapes = new Set<string>();

  /** 解析实际使用的节点 shapeRegistry：如果外部未传入则回退到默认的 ComponentNode */
  const resolvedShapeRegistry = computed<ShapeRegistryItem[]>(() => {
    if (props.shapeRegistry.length > 0) return props.shapeRegistry;
    // 编辑器场景默认配置：使用 ComponentNode
    return [
      {
        shape: DEFAULT_NODE_SHAPE,
        component: ComponentNode,
        width: NODE_WIDTH,
        height: NODE_HEIGHT + NODE_HOOK_STRIP_HEIGHT,
      },
    ];
  });

  /** 注册节点和边的 Shape（幂等，全局只注册一次） */
  const registerShapes = () => {
    ensureDagVueShapeViewRegistered();
    // 注册节点 Shape
    resolvedShapeRegistry.value.forEach(item => {
      if (registeredShapes.has(item.shape)) return;
      register({
        shape: item.shape,
        view: DAG_VUE_SHAPE_VIEW,
        primer: 'rect',
        width: item.width ?? 200,
        height: item.height ?? NODE_HEIGHT + NODE_HOOK_STRIP_HEIGHT,
        component: item.component,
      });
      registeredShapes.add(item.shape);
    });

    // 注册边 Shape（默认提供 dag-dependency-edge）
    if (!registeredShapes.has(DEFAULT_EDGE_SHAPE)) {
      Graph.registerEdge(
        DEFAULT_EDGE_SHAPE,
        {
          inherit: 'edge',
          attrs: {
            line: {
              stroke: '#3A84FF',
              strokeWidth: 1.5,
              targetMarker: { name: 'classic', width: 8, height: 7 },
            },
          },
        },
        true,
      );
      registeredShapes.add(DEFAULT_EDGE_SHAPE);
    }

    // 注册自定义边 Shape
    props.edgeShapeRegistry.forEach(item => {
      if (registeredShapes.has(item.shape)) return;
      const defaultAttrs = {
        line: {
          stroke: '#3A84FF',
          strokeWidth: 1.5,
          targetMarker: { name: 'classic', width: 8, height: 7 },
        },
      };
      Graph.registerEdge(
        item.shape,
        {
          inherit: item.inherit || 'edge',
          attrs: item.attrs ?? defaultAttrs,
        } as EdgeConfig,
        true,
      );
      registeredShapes.add(item.shape);
    });
  };

  // ─── Graph Initialization ───

  const initGraph = (container: HTMLDivElement): Graph => {
    const isReadonly = props.readonly;
    const disableInteraction = props.disableInteraction;

    const graph = new Graph({
      container,
      autoResize: true,
      async: false,
      ...(props.transparent ? {} : { background: { color: '#FAFBFD' } }),
      grid: {
        visible: true,
        type: 'dot',
        size: 10,
        args: { color: '#DCDEE5', thickness: 1 },
      },
      panning: { enabled: true, eventTypes: ['leftMouseDown'] },
      mousewheel: { enabled: props.wheelZoom, minScale: 0.5, maxScale: 2 },
      // 只读场景禁用所有交互
      ...(disableInteraction
        ? {
            interacting: {
              nodeMovable: false,
              edgeMovable: false,
              edgeLabelMovable: false,
              arrowheadMovable: false,
              vertexMovable: false,
              vertexAddable: false,
              vertexDeletable: false,
            },
          }
        : {}),
      connecting: {
        router: DEFAULT_EDGE_ROUTER,
        connector: DEFAULT_EDGE_CONNECTOR,
        allowBlank: false,
        allowLoop: false,
        allowMulti: false,
        snap: { radius: 12 },
        validateMagnet({ magnet }) {
          if (isReadonly) return false;
          return magnet.getAttribute('magnet') !== 'passive';
        },
        validateConnection({ sourceCell, targetCell, targetMagnet }) {
          if (!targetMagnet || !sourceCell || !targetCell) return false;
          if (isReadonly) return false;
          if (props.connectionValidator) {
            return props.connectionValidator(sourceCell.id, targetCell.id);
          }
          return true;
        },
      },
    });

    // 编辑模式才启用 History
    if (!isReadonly) {
      graph.use(
        new History({
          enabled: true,
          beforeAddCommand(event, args) {
            // 仅界面状态变化（选中态 data、样式 attrs、层级 zIndex、工具 tools）不进入撤销栈
            if (
              event === 'cell:change:data' ||
              event === 'cell:change:attrs' ||
              event === 'cell:change:zIndex' ||
              event === 'cell:change:tools'
            ) {
              return false;
            }
            if (
              args &&
              'key' in args &&
              (args.key === 'data' || args.key === 'attrs' || args.key === 'zIndex' || args.key === 'tools')
            ) {
              return false;
            }
            if (event === 'cell:change:position' && args && 'previous' in args && 'current' in args) {
              const prev = args.previous as undefined | { x?: number; y?: number };
              const curr = args.current as undefined | { x?: number; y?: number };
              if (prev && curr && prev.x === curr.x && prev.y === curr.y) {
                return false;
              }
            }
          },
        }),
      );
    }

    // 缩放同步
    graph.on('scale', syncZoomPercent);

    // 内置事件转发
    graph.on('node:click', ({ node }) => emit('node-click', node.id));
    graph.on('node:dblclick', ({ node }) => emit('node-dblclick', node.id));
    graph.on('edge:click', ({ edge }) => emit('edge-click', edge.id));
    graph.on('scale', () => emit('viewport-change'));
    graph.on('translate', () => emit('viewport-change'));

    container.__x6_graph__ = graph;
    if (props.nodes.length > 0 || !window.__x6_graph__) {
      window.__x6_graph__ = graph;
    }

    return graph;
  };

  // ─── Render ───

  /** 确定节点使用的 Shape 名称 */
  const resolveNodeShape = (node: DagNode): string => {
    // 优先使用节点自身的 shape 标记（通过 metadata 传递）
    const meta = node.metadata as Record<string, unknown> | undefined;
    if (meta?.nodeShape && typeof meta.nodeShape === 'string') return meta.nodeShape;
    // 回退到 shapeRegistry 中的第一个 Shape
    if (resolvedShapeRegistry.value.length > 0) return resolvedShapeRegistry.value[0].shape;
    return DEFAULT_NODE_SHAPE;
  };

  /** 确定边使用的 Shape 名称 */
  const resolveEdgeShape = (edge: DagEdge): string => {
    const meta = edge as unknown as Record<string, unknown>;
    if (meta.edgeShape && typeof meta.edgeShape === 'string') return meta.edgeShape as string;
    if (props.edgeShapeRegistry.length > 0) return props.edgeShapeRegistry[0].shape;
    return DEFAULT_EDGE_SHAPE;
  };

  /**
   * 为无端口（hidePorts）从左至右排布的流程图分配侧边垂直偏移 dy，
   * 避免多条边在目标节点左侧中点扎堆重叠。
   */
  const buildHorizontalFlowAnchors = (nodes: DagNode[], edges: DagEdge[]) => {
    const nodesById = new Map(nodes.map(node => [node.id, node]));
    const result = new Map<
      string,
      {
        source: { args?: { dy?: number }; name: 'right' };
        target: { args?: { dy?: number }; name: 'left' };
      }
    >();
    const incoming = new Map<string, Array<{ edgeId: string; otherY: number }>>();
    const outgoing = new Map<string, Array<{ edgeId: string; otherY: number }>>();

    for (const edge of edges) {
      const source = nodesById.get(edge.source);
      const target = nodesById.get(edge.target);
      if (!source || !target) continue;
      result.set(edge.id, { source: { name: 'right' }, target: { name: 'left' } });
      const sourceY = source.position.y + source.size.height / 2;
      const targetY = target.position.y + target.size.height / 2;
      outgoing.set(source.id, [...(outgoing.get(source.id) ?? []), { edgeId: edge.id, otherY: targetY }]);
      incoming.set(target.id, [...(incoming.get(target.id) ?? []), { edgeId: edge.id, otherY: sourceY }]);
    }

    const scatter = (
      buckets: Map<string, Array<{ edgeId: string; otherY: number }>>,
      role: 'source' | 'target',
      side: 'left' | 'right',
    ) => {
      for (const [nodeId, list] of buckets) {
        if (list.length <= 1) continue;
        const node = nodesById.get(nodeId);
        if (!node) continue;
        const midY = node.position.y + node.size.height / 2;
        const usableSpan = Math.max(node.size.height - 28, 12);
        const step = Math.min(14, usableSpan / (list.length - 1));
        list.sort((a, b) => a.otherY - b.otherY || a.edgeId.localeCompare(b.edgeId));
        const aligned = list.map((item, idx) => (Math.abs(item.otherY - midY) <= 1 ? idx : -1)).filter(idx => idx >= 0);
        const pivot = aligned.length === 1 ? aligned[0] : (list.length - 1) / 2;
        list.forEach((item, index) => {
          const raw = (index - pivot) * step;
          const dy = Number(Math.max(-usableSpan / 2, Math.min(usableSpan / 2, raw)).toFixed(1));
          if (dy === 0) return;
          const current = result.get(item.edgeId);
          if (current) current[role] = { name: side, args: { dy } };
        });
      }
    };
    scatter(outgoing, 'source', 'right');
    scatter(incoming, 'target', 'left');
    return result;
  };

  const render = (nodes?: DagNode[], edges?: DagEdge[], isReadOnly?: boolean) => {
    const graph = graphRef.value;
    if (!graph) return;
    const resolvedNodes = nodes ?? props.nodes;
    const resolvedEdges = edges ?? props.edges ?? [];
    const readonly = isReadOnly ?? props.readonly ?? false;
    const hidePortAnchors = props.hidePorts ? buildHorizontalFlowAnchors(resolvedNodes, resolvedEdges) : new Map();

    graph.clearCells();
    // x6-vue-shape 卸载 Vue 组件后，X6 View 层创建的 <g data-cell-id=""> 包装容器
    // 可能未被同步移除，留下"空壳 ghost 节点"（有端口圆圈/边但无节点内容）。
    // 这里作为安全网：遍历 SVG stage 中所有带 data-cell-id 的元素，将不在 graph model
    // 中的孤立 DOM 物理移除。
    const svgStage = (graph.container as HTMLElement | undefined)?.querySelector('.x6-graph-svg-stage');
    if (svgStage) {
      const activeCellIds = new Set<string>();
      resolvedNodes.forEach(node => activeCellIds.add(node.id));
      resolvedEdges.forEach(edge => activeCellIds.add(edge.id));
      const staleEls = svgStage.querySelectorAll<HTMLElement>('[data-cell-id]');
      staleEls.forEach(el => {
        if (!activeCellIds.has(el.getAttribute('data-cell-id') || '')) return;
        // 该 id 即将被 addNode/addEdge 重新使用，先移除旧的空壳 DOM 防止重复
        el.remove();
      });
    }

    const activeNodeIdSet = new Set(resolvedNodes.map(node => node.id));

    resolvedNodes.forEach(node => {
      const shape = resolveNodeShape(node);
      graph.addNode({
        id: node.id,
        shape,
        x: node.position.x,
        y: node.position.y,
        width: node.size.width,
        height: node.size.height,
        ...(props.hidePorts ? {} : { ports: buildPorts(node.id, readonly) }),
        data: { ...node, metadata: { ...(node.metadata || {}), _readonly: readonly } },
      });
    });

    resolvedEdges.forEach(edge => {
      if (!activeNodeIdSet.has(edge.source) || !activeNodeIdSet.has(edge.target)) return;
      const edgeShape = resolveEdgeShape(edge);
      const terminals = props.hidePorts ? hidePortAnchors.get(edge.id) : undefined;
      graph.addEdge({
        id: edge.id,
        shape: edgeShape,
        source: terminals
          ? { cell: edge.source, anchor: terminals.source }
          : props.hidePorts
            ? { cell: edge.source, anchor: { name: 'right' } }
            : { cell: edge.source, port: edge.sourcePort || `${edge.source}-out` },
        target: terminals
          ? { cell: edge.target, anchor: terminals.target }
          : props.hidePorts
            ? { cell: edge.target, anchor: { name: 'left' } }
            : { cell: edge.target, port: edge.targetPort || `${edge.target}-in` },
        ...(props.hidePorts
          ? {
              router: {
                name: DEFAULT_EDGE_ROUTER,
                args: {
                  padding: 18,
                  step: 8,
                  snapToGrid: false,
                  startDirections: [terminals?.source.name || 'right'],
                  endDirections: [terminals?.target.name || 'left'],
                },
              },
              connector: { name: DEFAULT_EDGE_CONNECTOR, args: { radius: 6 } },
            }
          : {}),
        attrs: buildEdgeAttrs(edge),
        data: edge,
      });
    });
  };

  // ─── Patch (incremental update) ───

  const patchData = (nodes?: DagNode[], edges?: DagEdge[], isReadOnly?: boolean) => {
    const graph = graphRef.value;
    if (!graph) return;
    const resolvedNodes = nodes ?? props.nodes;
    const resolvedEdges = edges ?? props.edges ?? [];
    const readonly = isReadOnly ?? props.readonly ?? false;

    const existingCellIds = new Set(
      graph
        .getCells()
        .filter(c => c.isNode())
        .map(c => c.id),
    );

    if (existingCellIds.size === 0) {
      render(resolvedNodes, resolvedEdges, isReadOnly);
      return;
    }

    // ── Node diff ──
    const newNodeMap = new Map(resolvedNodes.map(n => [n.id, n]));
    const activeNodeIdSet = new Set(resolvedNodes.map(n => n.id));

    for (const cellId of existingCellIds) {
      const newNode = newNodeMap.get(cellId);
      if (newNode) {
        const cell = graph.getCellById(cellId);
        const prevData = cell?.getData() as Record<string, unknown> | undefined;
        const preserved = { _selected: prevData?._selected ?? false };
        cell?.setData(
          { ...newNode, ...preserved, metadata: { ...(newNode.metadata || {}), _readonly: readonly } },
          { overwrite: true },
        );
        if (cell?.isNode()) {
          if (newNode.position) {
            const currPos = cell.getPosition();
            if (currPos.x !== newNode.position.x || currPos.y !== newNode.position.y) {
              cell.position(newNode.position.x, newNode.position.y);
            }
          }
          if (newNode.size) {
            const { width, height } = newNode.size;
            const curr = cell.getSize();
            if (curr.width !== width || curr.height !== height) {
              cell.resize(width, height);
            }
          }
        }
      } else {
        const cell = graph.getCellById(cellId);
        if (cell) graph.removeCell(cell);
      }
    }

    for (const node of resolvedNodes) {
      if (existingCellIds.has(node.id)) continue;
      const shape = resolveNodeShape(node);
      graph.addNode({
        id: node.id,
        shape,
        x: node.position.x,
        y: node.position.y,
        width: node.size.width,
        height: node.size.height,
        ...(props.hidePorts ? {} : { ports: buildPorts(node.id, readonly) }),
        data: { ...node, metadata: { ...(node.metadata || {}), _readonly: readonly } },
      });
    }

    // ── Edge diff ──
    const existingEdgeIds = new Set(
      graph
        .getCells()
        .filter(c => c.isEdge())
        .map(c => c.id),
    );
    const newEdgeMap = new Map(resolvedEdges.map(e => [e.id, e]));

    for (const edgeId of existingEdgeIds) {
      const newEdge = newEdgeMap.get(edgeId);
      if (newEdge) {
        const cell = graph.getCellById(edgeId);
        if (cell) {
          const oldData = cell.getData() as DagEdge | undefined;
          if (oldData?.dependencyType !== newEdge.dependencyType) {
            cell.setAttrs(buildEdgeAttrs(newEdge));
            cell.setData(newEdge, { overwrite: true });
          }
        }
      } else {
        const cell = graph.getCellById(edgeId);
        if (cell) graph.removeCell(cell);
      }
    }

    const hidePortAnchors = props.hidePorts ? buildHorizontalFlowAnchors(resolvedNodes, resolvedEdges) : new Map();

    for (const edge of resolvedEdges) {
      if (existingEdgeIds.has(edge.id)) continue;
      if (!activeNodeIdSet.has(edge.source) || !activeNodeIdSet.has(edge.target)) continue;
      const edgeShape = resolveEdgeShape(edge);
      const terminals = props.hidePorts ? hidePortAnchors.get(edge.id) : undefined;
      graph.addEdge({
        id: edge.id,
        shape: edgeShape,
        source: terminals
          ? { cell: edge.source, anchor: terminals.source }
          : props.hidePorts
            ? { cell: edge.source, anchor: { name: 'right' } }
            : { cell: edge.source, port: edge.sourcePort || `${edge.source}-out` },
        target: terminals
          ? { cell: edge.target, anchor: terminals.target }
          : props.hidePorts
            ? { cell: edge.target, anchor: { name: 'left' } }
            : { cell: edge.target, port: edge.targetPort || `${edge.target}-in` },
        ...(props.hidePorts
          ? {
              router: {
                name: DEFAULT_EDGE_ROUTER,
                args: {
                  padding: 18,
                  step: 8,
                  snapToGrid: false,
                  startDirections: [terminals?.source.name || 'right'],
                  endDirections: [terminals?.target.name || 'left'],
                },
              },
              connector: { name: DEFAULT_EDGE_CONNECTOR, args: { radius: 6 } },
            }
          : {}),
        attrs: buildEdgeAttrs(edge),
        data: edge,
      });
    }
  };

  // ─── Viewport ───

  const syncViewport = (): ViewportState => {
    const graph = graphRef.value;
    if (!graph) return { zoom: 1, panX: 0, panY: 0 };
    const zoom = typeof graph.zoom === 'function' ? graph.zoom() : 1;
    const translation = typeof graph.translate === 'function' ? graph.translate() : { tx: 0, ty: 0 };
    return {
      zoom: typeof zoom === 'number' ? zoom : 1,
      panX: translation?.tx || 0,
      panY: translation?.ty || 0,
    };
  };

  const applyViewport = (viewport: ViewportState) => {
    const graph = graphRef.value;
    if (!graph) return;
    const currentZoom = graph.zoom();
    const nextZoom = Math.min(2, Math.max(0.5, viewport.zoom || 1));
    if (graph.zoomTo) {
      graph.zoomTo(nextZoom);
    } else if (currentZoom) {
      graph.zoom(nextZoom / currentZoom);
    }
    graph.translate(viewport.panX || 0, viewport.panY || 0);
  };

  const resetViewport = (nodes?: DagNode[], retry = 0): null | ViewportState => {
    const graph = graphRef.value;
    if (!graph) return null;
    const resolvedNodes = nodes ?? props.nodes;
    if (resolvedNodes.length === 0) return null;
    const container = graph.container as HTMLElement | undefined;
    const width = container?.clientWidth || 0;
    const height = container?.clientHeight || 0;

    if ((width <= 0 || height <= 0) && retry < FIT_VIEW_RETRY_TIMES) {
      window.setTimeout(() => {
        resetViewport(nodes, retry + 1);
      }, 16);
      return null;
    }

    graph.zoomTo(1);
    graph.centerContent?.();
    syncZoomPercent();
    return syncViewport();
  };

  const zoomIn = () => {
    if (!graphRef.value) return;
    graphRef.value.zoomTo(Math.min(2, graphRef.value.zoom() + 0.1));
    syncZoomPercent();
  };

  const zoomOut = () => {
    if (!graphRef.value) return;
    graphRef.value.zoomTo(Math.max(0.5, graphRef.value.zoom() - 0.1));
    syncZoomPercent();
  };

  const zoomToFit = (options?: { maxScale?: number; padding?: number }) => {
    graphRef.value?.zoomToFit({ padding: options?.padding ?? 40, maxScale: options?.maxScale ?? 1.5 });
    syncZoomPercent();
  };

  const getZoom = () => (graphRef.value ? graphRef.value.zoom() : 1);

  // X6 NodeView 中 startConnectting 是 protected 方法，
  // 通过接口声明绕过 TS 访问限制（cSpell:ignore Connectting — X6 库内部拼写）
  type ConnectableNodeView = {
    findPortElem: (portId?: string, selector?: string) => Element | null;
    setEventData: (e: Dom.MouseDownEvent, data: Record<string, unknown>) => void;
    // cSpell:ignore Connectting
    startConnectting: (
      e: Dom.MouseDownEvent & { currentTarget: Element; data?: Record<string, unknown> },
      magnet: Element,
      x: number,
      y: number,
    ) => void;
  };

  const startConnectionPreview = (sourceNodeId: string) => {
    const graph = graphRef.value;
    if (!graph) return false;

    const nodeView = graph.findViewByCell(sourceNodeId) as unknown as ConnectableNodeView | null;
    if (!nodeView) return false;

    const portId = `${sourceNodeId}-out`;
    const magnet = nodeView.findPortElem(portId, 'circle') || nodeView.findPortElem(portId);
    if (!magnet) return false;

    const rect = magnet.getBoundingClientRect();
    const clientX = rect.left + rect.width / 2;
    const clientY = rect.top + rect.height / 2;
    const localPoint = graph.clientToLocal(clientX, clientY);

    const syntheticEvent = {
      button: 0,
      buttons: 1,
      clientX,
      clientY,
      currentTarget: magnet,
      target: magnet,
      type: 'mousedown',
      data: {},
      preventDefault() {},
      stopPropagation() {},
    } as Dom.MouseDownEvent & { currentTarget: Element; data?: Record<string, unknown> };

    nodeView.setEventData(syntheticEvent, {
      action: 'magnet',
      targetMagnet: magnet,
    });
    nodeView.startConnectting(syntheticEvent, magnet, localPoint.x, localPoint.y);
    graph.view.delegateDragEvents(syntheticEvent, nodeView as never);

    return true;
  };

  // ─── History ───

  const canUndo = () => graphRef.value?.canUndo?.() ?? false;
  const canRedo = () => graphRef.value?.canRedo?.() ?? false;
  const undo = () => graphRef.value?.undo?.();
  const redo = () => graphRef.value?.redo?.();
  const cleanHistory = () => graphRef.value?.cleanHistory?.();

  // ─── Cell access ───

  const getCellById = (id: string) => graphRef.value?.getCellById(id) ?? null;

  // ─── Event binding ───

  const bindEvents = (callbacks: GraphEventCallbacks) => {
    const graph = graphRef.value;
    if (!graph) return;

    graph.on('node:click', ({ node }) => callbacks.onNodeClick?.(node.id));
    graph.on('edge:click', ({ edge }) => callbacks.onEdgeClick?.(edge.id));
    graph.on('node:contextmenu', ({ node, e }) => {
      if (e?.originalEvent) (e.originalEvent as MouseEvent).preventDefault();
      if (!callbacks.isReadOnly?.() && e?.originalEvent) {
        const evt = e.originalEvent as MouseEvent;
        callbacks.onNodeContextMenu?.(node.id, evt.clientX, evt.clientY);
      }
    });
    graph.on('edge:contextmenu', ({ edge, e }) => {
      if (e?.originalEvent) (e.originalEvent as MouseEvent).preventDefault();
      if (!callbacks.isReadOnly?.() && e?.originalEvent) {
        const evt = e.originalEvent as MouseEvent;
        callbacks.onEdgeContextMenu?.(edge.id, evt.clientX, evt.clientY);
      }
    });
    graph.on('node:dblclick', ({ node }) => callbacks.onNodeDblclick?.(node.id));
    graph.on('edge:dblclick', ({ edge }) => callbacks.onEdgeDblclick?.(edge.id));
    graph.on('blank:click', () => callbacks.onBlankClick?.());
    graph.on('edge:connected', ({ edge }) => callbacks.onEdgeConnected?.(edge));
    graph.on('scale', () => callbacks.onViewportChange?.());
    graph.on('translate', () => callbacks.onViewportChange?.());
    graph.on('resize', () => callbacks.onResize?.());
  };

  const MUTATION_EVENTS = [
    'history:change',
    'node:added',
    'node:removed',
    'edge:added',
    'edge:removed',
    'edge:connected',
    'node:change:position',
    'edge:change:source',
    'edge:change:target',
  ];

  let boundMutationHandler: (() => void) | null = null;

  const unbindMutationEvents = () => {
    const graph = graphRef.value;
    if (!graph || !boundMutationHandler) return;
    MUTATION_EVENTS.forEach(event => graph.off(event, boundMutationHandler!));
    boundMutationHandler = null;
  };

  const bindMutationEvents = (onMutation: () => void) => {
    const graph = graphRef.value;
    if (!graph?.on) return;
    unbindMutationEvents();
    MUTATION_EVENTS.forEach(event => graph.on(event, onMutation));
    boundMutationHandler = onMutation;
  };

  // ─── Watch: 数据变化时自动渲染（可通过 autoRender=false 禁用） ───

  watch(
    () => [props.nodes, props.edges] as const,
    ([newNodes, newEdges]) => {
      if (!props.autoRender) return;
      if (!graphRef.value) return;
      if (newNodes.length === 0) {
        graphRef.value.clearCells();
        return;
      }
      render(newNodes, newEdges, props.readonly);
      // 首次渲染后适配视口
      requestAnimationFrame(() => {
        zoomToFit({ padding: 40, maxScale: 1.2 });
      });
    },
  );

  // ─── Lifecycle ───

  onMounted(() => {
    if (!containerRef.value) return;
    registerShapes();
    const graph = initGraph(containerRef.value);
    graphRef.value = graph;
    graphViewCid.value = graph.view?.cid || '';
    emit('graph-ready', graph);

    // 初始渲染
    if (props.nodes.length > 0) {
      render(props.nodes, props.edges, props.readonly);
      if (props.autoRender) {
        requestAnimationFrame(() => {
          zoomToFit({ padding: 40, maxScale: 1.2 });
        });
      }
    }
  });

  onBeforeUnmount(() => {
    unbindMutationEvents();
    const graph = graphRef.value;
    const cid = graphViewCid.value || graph?.view?.cid;
    if (graph) {
      graph.off('scale', syncZoomPercent);
      graph.off('node:click');
      graph.off('node:dblclick');
      graph.off('edge:click');
      graph.off('scale');
      graph.off('translate');
      graph.dispose();
      if (window.__x6_graph__ === graph) {
        const remaining = document.querySelector<HTMLElement & { __x6_graph__?: Graph }>('.x6-graph')?.parentElement as
          | (HTMLElement & { __x6_graph__?: Graph })
          | null;
        window.__x6_graph__ = remaining?.__x6_graph__;
      }
    }
    cleanupGraphVueNodes(cid);
    graphViewCid.value = '';
    graphRef.value = null;
  });

  // ─── Public API ───

  defineExpose<DagCanvasExposed>({
    getGraph: () => graphRef.value,
    render,
    patchData,
    syncViewport,
    startConnectionPreview,
    applyViewport,
    resetViewport,
    zoomIn,
    zoomOut,
    zoomToFit,
    getZoom,
    canUndo,
    canRedo,
    undo,
    redo,
    cleanHistory,
    getCellById,
    bindEvents,
    bindMutationEvents,
    unbindMutationEvents,
  });
</script>
