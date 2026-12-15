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
import type { Component } from 'vue';

import type { ComponentHookSpec } from '@/api/environmentservice/types';
import type { Cell, Graph } from '@antv/x6';

export type ComponentStatus =
  | 'archived'
  | 'creating'
  | 'deleting'
  | 'deployed'
  | 'error'
  | 'failed'
  | 'out_of_sync'
  | 'partial_running'
  | 'pending'
  | 'running'
  | 'stopped'
  | 'undeployed'
  | 'unknown';

export interface ComponentTemplate {
  category: string;
  /** @deprecated 类型约束已移除，不再使用 */
  componentTypeDependencies?: string[];
  defaultConfig: Record<string, unknown>;
  description: string;
  displayName: string;
  /** 是否启用，停用模板不作为新建入口 */
  enabled?: boolean;
  icon: string;
  id: string;
  inputs: InputField[];
  inputSchema: JSONSchema;
  instanceTypes?: InstanceTypeOption[];
  /** 模板声明的展示层级，缺失时不按类别推断。 */
  layer?: string;
  name: string;
  outputs: OutputField[];
  outputSchema?: JSONSchema;
  provider?: string;
  /** 模板状态（published/deprecated），deprecated 不作为新建入口 */
  status?: string;
  type: string;
}

export interface ContextMenuDetail {
  targetId: string;
  type: 'edge' | 'node';
  x: number;
  y: number;
}

export interface DagCanvasExposed {
  applyViewport: (viewport: ViewportState) => void;
  /** 事件绑定 */
  bindEvents: (callbacks: GraphEventCallbacks) => void;
  bindMutationEvents: (onMutation: () => void) => void;
  canRedo: () => boolean;
  /** 历史（编辑模式用） */
  canUndo: () => boolean;
  cleanHistory: () => void;
  /** Cell 访问 */
  getCellById: (id: string) => Cell | null;
  /** 获取 X6 Graph 实例 */
  getGraph: () => Graph;
  getZoom: () => number;
  /** 增量更新（差异合并） */
  patchData: (nodes?: DagNode[], edges?: DagEdge[], isReadOnly?: boolean) => void;
  redo: () => void;
  /** 完整渲染（清空后重建） */
  render: (nodes?: DagNode[], edges?: DagEdge[], isReadOnly?: boolean) => void;
  resetViewport: (nodes?: DagNode[], retry?: number) => null | ViewportState;
  /** 从指定节点启动一条跟随鼠标的临时连线 */
  startConnectionPreview: (sourceNodeId: string) => boolean;
  /** 视口 — 状态同步 */
  syncViewport: () => ViewportState;
  unbindMutationEvents: () => void;
  undo: () => void;
  /** 视口 — 缩放 */
  zoomIn: () => void;
  zoomOut: () => void;
  zoomToFit: (options?: { maxScale?: number; padding?: number }) => void;
}

export interface DagEdge {
  dependencyType: DependencyType;
  id: string;
  lineStyle: 'dashed' | 'solid';
  mappings: OutputMapping[];
  /** 只读拓扑的声明关系，不等同于必需 / 可选依赖。 */
  relationType?: 'carrier' | 'reference';
  source: string;
  sourcePort?: string;
  target: string;
  targetPort?: string;
  validated: boolean;
}

export interface DagEditorCache {
  allNodes: DagNode[];
  edges: DagEdge[];
  environmentId: string;
  expiresAt: number;
  formatVersion?: number;
  lastModified: number;
  nodes: DagNode[];
  recycledNodes?: DagNode[];
  spaceId: string;
  version: number;
  viewport: ViewportState;
}

export interface DagEditorEventMap {
  'cache:schedule': [];
  'clear:request': [];
  'connect:completed': [];
  'connect:request': [detail: { sourceId: string; targetId: string }];
  'contextmenu:dismiss': [];
  'contextmenu:show': [detail: ContextMenuDetail];
  'delete:request': [target: DeleteRequestPayload];
  'edge:connected': [edge: X6EdgeLike];
  'edge:created': [sourceId: string, targetId: string];
  'edge:dblclick': [edgeId: string];
  'graph:mutation': [];
  'node:added': [node: DagNode];
  'node:dblclick': [nodeId: string];
  'save:conflict': [];
  'save:success': [];
  'viewport:change': [];
}

export type DagEditorEventName = keyof DagEditorEventMap;

export interface DagEditorState {
  connectSourceNodeId: null | string;
  edges: DagEdge[];
  editorMode: EditorMode;
  environmentId: string;
  error: null | string;
  isDirty: boolean;
  isReadOnly: boolean;
  loading: boolean;
  mode: EditorMode;
  nodes: DagNode[];
  selectedEdgeId: null | string;
  selectedNodeId: null | string;
  spaceId: string;
  version: number;
  viewport: ViewportState;
}

export interface DagNode {
  config: Record<string, unknown>;
  displayName: string;
  id: string;
  instanceType?: string;
  metadata?: DagNodeMetadata;
  position: DagNodePosition;
  provider?: string;
  refName: string;
  size: DagNodeSize;
  status: ComponentStatus;
  templateData?: ComponentTemplate;
  templateId: string;
  topologyLevel: number;
  type: string;
}

export interface DagNodeMetadata {
  _readonly?: boolean;
  componentTypeRaw?: string;
  configStatus?: { filled: number; hasSelectionGap?: boolean; total: number };
  createCommitted?: boolean;
  /**
   * 自定义属性键值对（undefined 表示「从未加载或从未编辑」，与空对象语义不同）。
   * - undefined：节点未打开过属性区块，SaveCanvas 时省略该字段，不清空服务端已有属性
   * - {}：用户主动清空了所有属性
   */
  customAttributes?: Record<string, string>;
  /** @deprecated 依赖提示监控文案已废弃，不再写入 */
  dependencyMonitorSignature?: string;
  /** @deprecated 依赖提示监控文案已废弃，不再写入 */
  dependencyMonitorText?: string;
  desired_config?: Record<string, unknown>;
  desiredConfig?: Record<string, unknown>;
  /** 指向空间公共组件的外部依赖（画布不可表达，保存时原样回传） */
  externalDependencies?: { componentId?: string; componentRef?: string; isRequired?: boolean }[];
  hasConfigUpdates?: boolean;
  hasPendingChanges?: boolean;
  /** 生命周期 Hook 配置（本地草稿，随 SaveCanvas 提交） */
  hooks?: ComponentHookSpec[];
  /**
   * 用户是否已在配置表单中确认过名称/显示名称。
   * 首次从面板拖入时为 false，表单用建议值作 placeholder 而不预填。
   */
  identityConfirmed?: boolean;
  input_config?: Record<string, unknown>;
  inputConfig?: Record<string, unknown>;
  /** 组件实例名称（用于变量引用表达式，如 {{ .bkenv-test.host }}） */
  instanceName?: string;
  /** @deprecated 当前未写入，保留只读兼容 */
  missingDependencies?: string[];
  /** 渲染使用的 X6 Shape，缺省时取 shapeRegistry 第一项 */
  nodeShape?: string;
  outputValues?: Record<string, unknown>;
  pending_change_type?: string;
  pendingChangeType?: string;
  /** 组件策略（后端从 inputConfig/desiredConfig 剥离后在顶层返回，编辑模式只读展示、保存时后端自动保留） */
  policies?: Record<string, unknown>;
  serverId?: string;
  statusMessage?: string;
  template_display_name?: string;
  templateDisplayName?: string;
  /** 只读拓扑中按模板聚合的分组卡片 / 展开框 */
  topologyGroup?: TopologyGroupInfo;
  updatedAt?: string;
}

export interface DagNodePosition {
  x: number;
  y: number;
}

export interface DagNodeSize {
  height: number;
  width: number;
}

export interface DeleteRequestPayload {
  id: string;
  type: 'edge' | 'node';
}

export type DependencyType = 'optional' | 'required';

/** 边 Shape 注册项 */
export interface EdgeShapeRegistryItem {
  /** 边的默认属性（嵌套对象结构，如 { line: { stroke: '#3A84FF' } }） */
  attrs?: Record<string, Record<string, unknown>>;
  /** 边的继承类型，默认 'edge' */
  inherit?: string;
  /** X6 Edge Shape 名称，如 'dag-dependency-edge' */
  shape: string;
}

export type EditorMode = 'connect' | 'pan' | 'select';

export interface GraphEventCallbacks {
  isReadOnly?: () => boolean;
  onBlankClick?: () => void;
  onEdgeClick?: (edgeId: string) => void;
  onEdgeConnected?: (edge: X6EdgeLike) => void;
  onEdgeContextMenu?: (edgeId: string, x: number, y: number) => void;
  onEdgeDblclick?: (edgeId: string) => void;
  onNodeClick?: (nodeId: string) => void;
  onNodeContextMenu?: (nodeId: string, x: number, y: number) => void;
  onNodeDblclick?: (nodeId: string) => void;
  onResize?: () => void;
  onViewportChange?: () => void;
}

export interface InputField {
  description: string;
  name: string;
  required: boolean;
  type: string;
}

export interface InstanceTypeOption {
  description: string;
  getInputSchema?: JSONSchema;
  getOutputSchema?: JSONSchema;
  inputSchema?: JSONSchema;
  key: string;
  outputSchema?: JSONSchema;
  templateId?: string;
  title: string;
  updateInputSchema?: JSONSchema;
  updateOutputSchema?: JSONSchema;
}

export interface JSONSchema {
  [key: string]: unknown;
  properties?: Record<string, JSONSchemaProperty>;
  required?: string[];
  type?: string;
}

export interface JSONSchemaProperty {
  [key: string]: unknown;
  default?: unknown;
  description?: string;
  enum?: unknown[];
  title?: string;
  type?: string;
}

export interface OutputField {
  description: string;
  name: string;
  type: string;
}

export interface OutputMapping {
  defaultValue?: unknown;
  sourceComponent?: string;
  sourceExpression: string;
  sourceField?: string;
  targetField: string;
}

/** 节点 Shape 注册项 */
export interface ShapeRegistryItem {
  /** Vue 组件 */
  component: Component;
  /** 节点默认高度 */
  height?: number;
  /** X6 Vue Shape 名称，如 'dag-component-node'、'task-step-node' */
  shape: string;
  /** 节点默认宽度 */
  width?: number;
}

export interface TopologyGroupInfo {
  changedCount: number;
  count: number;
  expanded: boolean;
  failedCount: number;
  id: string;
  memberIds: string[];
  statusCounts: Array<{ count: number; status: ComponentStatus }>;
}

export interface ViewportState {
  panX: number;
  panY: number;
  zoom: number;
}

export interface X6EdgeLike {
  id: string;
  getSourceCellId(): string;
  getSourcePortId(): string;
  getTargetCellId(): string;
  getTargetPortId(): string;
  prop(key: string, value: unknown): void;
  setAttrs(attrs: Record<string, unknown>): void;
  setData(data: unknown, options?: { deep?: boolean; overwrite?: boolean }): void;
}
