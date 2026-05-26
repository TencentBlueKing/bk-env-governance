import { ref } from 'vue';
import { describe, expect, it, vi } from 'vitest';

import { createDagEditorContext } from '@/components/dag-editor/composables/context';
import { useDagGraph } from '@/components/dag-editor/composables/useDagGraph';

import type { DagCanvasExposed, GraphEventCallbacks } from '@/components/dag-editor/types';

const createCanvasStub = () => {
  let callbacks: GraphEventCallbacks | null = null;
  const cellStub = { setData: vi.fn() };

  const canvas = {
    bindEvents: vi.fn((nextCallbacks: GraphEventCallbacks) => {
      callbacks = nextCallbacks;
    }),
    bindMutationEvents: vi.fn(),
    getGraph: vi.fn(() => ({ container: { clientWidth: 1200, clientHeight: 700 } })),
    getCellById: vi.fn(() => cellStub),
    canUndo: vi.fn(() => false),
    canRedo: vi.fn(() => false),
    zoomIn: vi.fn(),
    zoomOut: vi.fn(),
    zoomToFit: vi.fn(),
    resetViewport: vi.fn(() => ({ zoom: 1, panX: 0, panY: 0 })),
    syncViewport: vi.fn(() => ({ zoom: 1, panX: 0, panY: 0 })),
    render: vi.fn(),
    patchData: vi.fn(),
    cleanHistory: vi.fn(),
    applyViewport: vi.fn(),
    unbindMutationEvents: vi.fn(),
    undo: vi.fn(),
    redo: vi.fn(),
    getZoom: vi.fn(() => 1),
    startConnectionPreview: vi.fn(() => true),
  } as unknown as DagCanvasExposed;

  return {
    canvas,
    cellStub,
    getCallbacks: () => callbacks,
  };
};

describe('useDagGraph', () => {
  it('点击连线按钮后应启动跟随鼠标的临时箭头', () => {
    const ctx = createDagEditorContext(ref('space-1'), ref('env-1'), ref(false));
    const graph = useDagGraph(ctx);
    const canvasStub = createCanvasStub();

    ctx.selectedNodeId.value = 'node-a';
    graph.handleGraphReady(canvasStub.canvas);
    graph.toggleConnectMode();

    expect(canvasStub.canvas.startConnectionPreview).toHaveBeenCalledWith('node-a');
    expect(ctx.editorMode.value).toBe('connect');
    expect(ctx.connectSourceNodeId.value).toBe('node-a');
  });

  it('连线模式下点击其他节点应发起建边请求', () => {
    const ctx = createDagEditorContext(ref('space-1'), ref('env-1'), ref(false));
    const graph = useDagGraph(ctx);
    const canvasStub = createCanvasStub();
    const connectSpy = vi.fn();

    ctx.selectedNodeId.value = 'node-a';
    ctx.editorMode.value = 'connect';
    ctx.connectSourceNodeId.value = 'node-a';
    ctx.on('connect:request', connectSpy);

    graph.handleGraphReady(canvasStub.canvas);
    canvasStub.getCallbacks()?.onNodeClick?.('node-b');

    expect(connectSpy).toHaveBeenCalledWith({ sourceId: 'node-a', targetId: 'node-b' });
  });
});
