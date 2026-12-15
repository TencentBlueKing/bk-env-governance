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

import { type ComputedRef, type InjectionKey, type Ref, type ShallowRef, computed, inject, ref, shallowRef } from 'vue';

import type {
  ComponentTemplate,
  DagCanvasExposed,
  DagEdge,
  DagEditorEventMap,
  DagEditorEventName,
  DagNode,
  EditorMode,
  ViewportState,
} from '../types';
import type { UseDagDndReturn } from './useDagDnd';
import type { Graph } from '@antv/x6';

export type { DagCanvasExposed };

export interface DagEditorContext {
  allNodes: Ref<DagNode[]>;
  bcsProjectCode: Ref<string>;
  bkBizId: Ref<null | number>;
  canvas: ShallowRef<DagCanvasExposed | null>;
  canvasEdges: ComputedRef<DagEdge[]>;
  canvasNodes: ComputedRef<DagNode[]>;
  connectSourceNodeId: Ref<null | string>;
  /** X6 Dnd 拖拽实例及方法（graph-ready 后初始化） */
  dnd: ShallowRef<null | UseDagDndReturn>;
  edges: Ref<DagEdge[]>;
  editorMode: Ref<EditorMode>;

  environmentId: Ref<string>;
  graph: ShallowRef<Graph | null>;
  historyVersion: Ref<number>;
  isDirty: Ref<boolean>;
  isReadOnly: Ref<boolean>;
  nodes: Ref<DagNode[]>;

  recycledNodes: Ref<DagNode[]>;
  selectedEdgeId: Ref<null | string>;
  selectedNodeId: Ref<null | string>;

  spaceId: Ref<string>;
  templateMap: ComputedRef<Map<string, ComponentTemplate>>;
  templates: Ref<ComponentTemplate[]>;

  version: Ref<number>;
  viewport: Ref<ViewportState>;

  emit: <K extends DagEditorEventName>(event: K, ...args: DagEditorEventMap[K]) => void;
  off: <K extends DagEditorEventName>(event: K, handler: (...args: DagEditorEventMap[K]) => void) => void;
  on: <K extends DagEditorEventName>(event: K, handler: (...args: DagEditorEventMap[K]) => void) => void;
}

export const DAG_EDITOR_KEY: InjectionKey<DagEditorContext> = Symbol('dag-editor');

export function createDagEditorContext(
  spaceId: Ref<string>,
  environmentId: Ref<string>,
  isReadOnly: Ref<boolean>,
  bkBizId?: Ref<null | number>,
  bcsProjectCode?: Ref<string>,
): DagEditorContext {
  const allNodes = ref<DagNode[]>([]);
  const nodes = ref<DagNode[]>([]);
  const edges = ref<DagEdge[]>([]);
  const recycledNodes = ref<DagNode[]>([]);
  const graph = shallowRef<Graph | null>(null);
  const canvas = shallowRef<DagCanvasExposed | null>(null);
  const dnd = shallowRef<null | UseDagDndReturn>(null);
  const historyVersion = ref(0);
  const isDirty = ref(false);
  const version = ref(0);
  const viewport = ref<ViewportState>({ zoom: 1, panX: 0, panY: 0 });
  const templates = ref<ComponentTemplate[]>([]);
  const editorMode = ref<EditorMode>('select');
  const connectSourceNodeId = ref<null | string>(null);
  const selectedNodeId = ref<null | string>(null);
  const selectedEdgeId = ref<null | string>(null);

  const templateMap = computed(() => new Map(templates.value.map(tpl => [tpl.id, tpl])));

  const canvasNodes = computed(() => nodes.value);
  const canvasNodeIdSet = computed(() => new Set(canvasNodes.value.map(node => node.id)));
  const canvasEdges = computed(() =>
    edges.value.filter(edge => canvasNodeIdSet.value.has(edge.source) && canvasNodeIdSet.value.has(edge.target)),
  );

  const eventHandlers = new Map<string, Set<(...args: unknown[]) => void>>();

  const on = <K extends DagEditorEventName>(event: K, handler: (...args: DagEditorEventMap[K]) => void) => {
    if (!eventHandlers.has(event)) eventHandlers.set(event, new Set());
    eventHandlers.get(event)!.add(handler);
  };

  const off = <K extends DagEditorEventName>(event: K, handler: (...args: DagEditorEventMap[K]) => void) => {
    eventHandlers.get(event)?.delete(handler);
  };

  const emit = <K extends DagEditorEventName>(event: K, ...args: DagEditorEventMap[K]) => {
    const handlers = eventHandlers.get(event);
    if (handlers) {
      for (const handler of handlers) handler(...args);
    }
  };

  return {
    allNodes,
    bcsProjectCode: bcsProjectCode ?? ref(''),
    bkBizId,
    spaceId,
    environmentId,
    isReadOnly,
    nodes,
    edges,
    recycledNodes,
    graph,
    canvas,
    dnd,
    historyVersion,
    isDirty,
    version,
    viewport,
    templates,
    editorMode,
    connectSourceNodeId,
    templateMap,
    canvasNodes,
    canvasEdges,
    selectedNodeId,
    selectedEdgeId,
    on,
    off,
    emit,
  };
}

export function useDagEditor(): DagEditorContext {
  const ctx = inject(DAG_EDITOR_KEY);
  if (!ctx) throw new Error('useDagEditor() must be used within a <DagEditorSection> component');
  return ctx;
}
