/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 *
 * License for 蓝鲸智云PaaS平台 (BlueKing PaaS):
 *
 * ---------------------------------------------------
 * Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated
 * documentation files (the "Software"), to deal in the Software without restriction, including without limitation
 * the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and
 * to permit persons to whom the Software is furnished to do so, subject to the following conditions:
 *
 * The above copyright notice and this permission notice shall be included in all copies or substantial portions of
 * the Software.
 *
 * THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO
 * THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
 * AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF
 * CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS
 * IN THE SOFTWARE.
 */

import { computed, onBeforeUnmount, ref } from 'vue';

import { DEFAULT_EDGE_CONNECTOR, DEFAULT_EDGE_ROUTER, hasServerId } from './helpers';
import { autoLayout } from '@/utils/dag/autoLayout';

import type { DagEdge, DagNode, X6EdgeLike } from '../types';
import type { DagCanvasExposed, DagEditorContext } from './context';
import type { Graph } from '@antv/x6';

/**
 * 使用DAG图编辑器的图相关功能
 * @param ctx - DAG图编辑器的上下文
 * @returns - DAG图编辑器的图相关功能
 * @historyVersion - 图的历史版本号
 * @zoomPercent - 图的缩放比例
 * @canUndo - 是否可以撤销
 * @canRedo - 是否可以重做
 * @zoomIn - 缩放图
 * @zoomOut - 缩小图
 * @undo - 撤销
 * @redo - 重做
 * @renderGraph - 渲染图
 * @resetViewport - 重置图的视图
 * @handleGraphReady - 处理图的初始化
 * @unbindMutationEvents - 取消图的监听
 */
const RESIZE_DEBOUNCE_MS = 200;

export function useDagGraph(
  ctx: DagEditorContext,
  options: {
    /** 返回 true 表示已处理该节点事件，跳过默认的选中 / 打开配置 */
    interceptNodeEvent?: (type: 'click' | 'dblclick', nodeId: string) => boolean;
    onFirstVisible?: () => void;
  } = {},
) {
  let resizeTimer: null | ReturnType<typeof setTimeout> = null;
  let hadVisibleSize = false;
  onBeforeUnmount(() => {
    if (resizeTimer) clearTimeout(resizeTimer);
  });

  const zoomPercent = computed(() => Math.round(ctx.viewport.value.zoom * 100));

  const canUndo = computed(() => {
    void ctx.historyVersion.value;
    return ctx.canvas.value?.canUndo() ?? false;
  });

  const canRedo = computed(() => {
    void ctx.historyVersion.value;
    return ctx.canvas.value?.canRedo() ?? false;
  });

  const zoomIn = () => ctx.canvas.value?.zoomIn();
  const zoomOut = () => ctx.canvas.value?.zoomOut();
  const zoomToFit = () => ctx.canvas.value?.zoomToFit();
  const zoomTo = (scale: number) => {
    const graph = ctx.graph.value;
    if (!graph) return;
    const clamped = Math.min(2, Math.max(0.5, scale));
    graph.zoomTo(clamped);
    const vp = ctx.canvas.value?.syncViewport();
    if (vp) ctx.viewport.value = vp;
  };
  /** 从 X6 Graph 中同步回 ctx.nodes / ctx.edges（undo/redo 后 Graph 恢复了 cell，但 Vue 响应式数据未同步） */
  const syncStateFromGraph = () => {
    const graph = ctx.graph.value;
    if (!graph) return;

    const cells = graph.getCells();
    const newNodes: DagNode[] = [];
    const newEdges: DagEdge[] = [];

    for (const cell of cells) {
      if (cell.isNode()) {
        const data = cell.getData() as DagNode | undefined;
        if (data) {
          const position = cell.getProp('position') ?? data.position;
          const size = cell.getProp('size') ?? data.size;
          newNodes.push({ ...data, position, size });
        }
      } else if (cell.isEdge()) {
        const data = cell.getData() as DagEdge | undefined;
        if (data) {
          newEdges.push(data);
        }
      }
    }

    // 计算画布上消失的节点（redo 删除）：有 serverId 的应加入回收站
    const newCanvasIds = new Set(newNodes.map(n => n.id));
    const removedFromCanvas = ctx.nodes.value.filter(n => !newCanvasIds.has(n.id));
    const recycledToAdd = removedFromCanvas.filter(
      n => hasServerId(n) && !ctx.recycledNodes.value.some(r => r.id === n.id),
    );

    // 画布上恢复的节点（undo 恢复）：从回收站移除
    const updatedRecycled = ctx.recycledNodes.value.filter(n => !newCanvasIds.has(n.id));

    ctx.nodes.value = newNodes;
    ctx.edges.value = newEdges;
    ctx.recycledNodes.value = [...updatedRecycled, ...recycledToAdd];
    ctx.allNodes.value = [...ctx.nodes.value, ...ctx.recycledNodes.value];
  };

  const undo = () => {
    ctx.canvas.value?.undo();
    syncStateFromGraph();
  };
  const redo = () => {
    ctx.canvas.value?.redo();
    syncStateFromGraph();
  };
  const cleanHistory = () => ctx.canvas.value?.cleanHistory();

  const renderGraph = () => {
    ctx.canvas.value?.render(ctx.nodes.value, ctx.edges.value, ctx.isReadOnly.value);
  };

  const patchGraph = () => {
    ctx.canvas.value?.patchData(ctx.nodes.value, ctx.edges.value, ctx.isReadOnly.value);
  };

  const clearCanvas = () => {
    if (ctx.isReadOnly.value) return;
    ctx.emit('clear:request');
  };

  const resetViewport = () => {
    const canvas = ctx.canvas.value;
    if (!canvas) return;
    if (ctx.nodes.value.length > 0) {
      const newViewport = canvas.resetViewport(ctx.nodes.value);
      if (newViewport) ctx.viewport.value = newViewport;
    } else {
      canvas.applyViewport(ctx.viewport.value);
    }
  };

  const isArranging = ref(false);
  const isConnecting = computed(() => ctx.editorMode.value === 'connect');

  const exitConnectMode = () => {
    ctx.editorMode.value = 'select';
    ctx.connectSourceNodeId.value = null;
  };

  const toggleConnectMode = () => {
    if (ctx.isReadOnly.value || !ctx.selectedNodeId.value) return;
    if (ctx.editorMode.value === 'connect') {
      exitConnectMode();
      return;
    }
    const previewStarted = ctx.canvas.value?.startConnectionPreview(ctx.selectedNodeId.value) ?? false;
    if (!previewStarted) return;
    ctx.editorMode.value = 'connect';
    ctx.connectSourceNodeId.value = ctx.selectedNodeId.value;
  };

  const autoArrange = async () => {
    const graph = ctx.graph.value;
    if (!graph || ctx.nodes.value.length === 0) return;

    isArranging.value = true;
    try {
      const layoutNodes = await autoLayout(ctx.nodes.value, ctx.edges.value);
      const posMap = new Map(layoutNodes.map(n => [n.id, n.position]));

      for (const node of ctx.nodes.value) {
        const pos = posMap.get(node.id);
        if (pos) {
          node.position = pos;
          const cell = graph.getCellById(node.id);
          cell?.setProp('position', pos, { silent: false });
        }
      }

      for (const edge of graph.getEdges()) {
        edge.setRouter(DEFAULT_EDGE_ROUTER);
        edge.setConnector(DEFAULT_EDGE_CONNECTOR);
      }

      ctx.isDirty.value = true;
      ctx.emit('cache:schedule');

      ctx.canvas.value?.zoomToFit({ padding: 40, maxScale: 1.5 });
      const vp = ctx.canvas.value?.syncViewport();
      if (vp) ctx.viewport.value = vp;
    } finally {
      isArranging.value = false;
    }
  };

  const handleGraphReady = (canvasRef: DagCanvasExposed) => {
    ctx.canvas.value = canvasRef;
    ctx.graph.value = canvasRef.getGraph() as Graph | null;

    canvasRef.bindEvents({
      isReadOnly: () => ctx.isReadOnly.value,
      onNodeClick: (nodeId: string) => {
        if (options.interceptNodeEvent?.('click', nodeId)) return;
        if (
          !ctx.isReadOnly.value &&
          ctx.editorMode.value === 'connect' &&
          ctx.connectSourceNodeId.value &&
          ctx.connectSourceNodeId.value !== nodeId
        ) {
          ctx.emit('connect:request', { sourceId: ctx.connectSourceNodeId.value, targetId: nodeId });
          return;
        }
        if (ctx.selectedNodeId.value && ctx.selectedNodeId.value !== nodeId) {
          canvasRef.getCellById(ctx.selectedNodeId.value)?.setData({ _selected: false }, { silent: false });
        }
        canvasRef.getCellById(nodeId)?.setData({ _selected: true }, { silent: false });
        ctx.selectedNodeId.value = nodeId;
        ctx.selectedEdgeId.value = null;
        ctx.emit('contextmenu:dismiss');
      },
      onEdgeClick: (edgeId: string) => {
        if (ctx.selectedNodeId.value) {
          canvasRef.getCellById(ctx.selectedNodeId.value)?.setData({ _selected: false }, { silent: false });
        }
        ctx.selectedEdgeId.value = edgeId;
        ctx.selectedNodeId.value = null;
        exitConnectMode();
        ctx.emit('contextmenu:dismiss');
      },
      onBlankClick: () => {
        if (ctx.selectedNodeId.value) {
          canvasRef.getCellById(ctx.selectedNodeId.value)?.setData({ _selected: false }, { silent: false });
        }
        ctx.selectedNodeId.value = null;
        ctx.selectedEdgeId.value = null;
        exitConnectMode();
        ctx.emit('contextmenu:dismiss');
      },
      onNodeContextMenu: (nodeId: string, x: number, y: number) => {
        ctx.emit('contextmenu:show', { type: 'node', targetId: nodeId, x, y });
      },
      onEdgeContextMenu: (edgeId: string, x: number, y: number) => {
        ctx.emit('contextmenu:show', { type: 'edge', targetId: edgeId, x, y });
      },
      onNodeDblclick: (nodeId: string) => {
        if (options.interceptNodeEvent?.('dblclick', nodeId)) return;
        ctx.emit('node:dblclick', nodeId);
      },
      onEdgeDblclick: (edgeId: string) => {
        if (!ctx.isReadOnly.value) ctx.emit('edge:dblclick', edgeId);
      },
      onEdgeConnected: edge => {
        ctx.emit('edge:connected', edge as X6EdgeLike);
      },
      onResize: () => {
        if (resizeTimer) clearTimeout(resizeTimer);
        resizeTimer = setTimeout(() => {
          if (ctx.nodes.value.length === 0) return;
          const container = (canvasRef.getGraph() as Graph | null)?.container as HTMLElement | undefined;
          const w = container?.clientWidth || 0;
          const h = container?.clientHeight || 0;
          const nowVisible = w > 0 && h > 0;
          if (nowVisible && !hadVisibleSize) {
            hadVisibleSize = true;
            if (options.onFirstVisible) options.onFirstVisible();
            else canvasRef.zoomToFit({ padding: 40, maxScale: 1.5 });
          }
          const vp = canvasRef.syncViewport();
          ctx.viewport.value = vp;
          ctx.emit('viewport:change');
        }, RESIZE_DEBOUNCE_MS);
      },
      onViewportChange: () => {
        const vp = canvasRef.syncViewport();
        ctx.viewport.value = vp;
        ctx.emit('viewport:change');
      },
    });

    canvasRef.bindMutationEvents(() => {
      ctx.historyVersion.value++;
      ctx.emit('graph:mutation');
    });

    const container = (canvasRef.getGraph() as Graph | null)?.container as HTMLElement | undefined;
    hadVisibleSize = (container?.clientWidth || 0) > 0 && (container?.clientHeight || 0) > 0;

    if (ctx.nodes.value.length > 0 || ctx.edges.value.length > 0) {
      renderGraph();
      resetViewport();
    }
  };

  ctx.on('connect:completed', exitConnectMode);

  return {
    historyVersion: ctx.historyVersion,
    zoomPercent,
    canUndo,
    canRedo,
    isArranging,
    isConnecting,
    zoomIn,
    zoomOut,
    zoomToFit,
    zoomTo,
    undo,
    redo,
    cleanHistory,
    clearCanvas,
    autoArrange,
    toggleConnectMode,
    exitConnectMode,
    renderGraph,
    patchGraph,
    resetViewport,
    handleGraphReady,
    unbindMutationEvents: () => ctx.canvas.value?.unbindMutationEvents(),
  };
}
