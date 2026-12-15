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
import { asRecord } from './helpers';
import { type TopologyGroup, aggregateTopologyEdges, summarizeTopologyGroup } from './topologyGroups';
import { resolveComponentLayer } from '@/constants/componentLayers';

import type { DagEdge, DagNode } from '../types';
import type { ComponentLayer } from '@/constants/componentLayers';

export type TopologyAnchor = 'bottom' | 'left' | 'right' | 'top';

export interface TopologyAnchorSpec {
  args?: { dx?: number; dy?: number };
  name: TopologyAnchor;
}

export interface TopologyBounds {
  height: number;
  width: number;
  x: number;
  y: number;
}

export interface TopologyLane {
  empty: boolean;
  height: number;
  layer: ComponentLayer;
  y: number;
}

export const MAX_TOPOLOGY_NODES = 200;
export const TOPOLOGY_NODE_SIZE = { width: 200, height: 76 } as const;
export const TOPOLOGY_ROW_LIMIT = 8;
export const TOPOLOGY_GROUP_SHAPE = 'layered-topology-group';
export const TOPOLOGY_FRAME_SHAPE = 'layered-topology-frame';
export const TOPOLOGY_FRAME_HEADER_HEIGHT = 40;

const COLUMN_GAP = 56;
const ROW_GAP = 32;
const LANE_PADDING = 28;
const EMPTY_LANE_HEIGHT = 64;
const FRAME_PADDING = 16;
const ORDER_SWEEPS = 4;
const ANCHOR_EDGE_INSET = 24;
const ANCHOR_MAX_STEP = 22;
const ALIGN_TOLERANCE = 1;
/** 自上而下：应用、组件、资源；未分类层仅在存在时追加在最下方。 */
const LAYER_ORDER: ComponentLayer[] = ['application', 'component', 'resource', 'unclassified'];

const layerOf = (node: DagNode) => resolveComponentLayer(node.templateData?.layer);
const compareNodes = (left: DagNode, right: DagNode) =>
  left.refName.localeCompare(right.refName) || left.id.localeCompare(right.id);

export function buildDeclaredEdges(nodes: DagNode[], explicitEdges: DagEdge[]): DagEdge[] {
  const ids = new Set(nodes.map(node => node.id));
  const idsByName = new Map(nodes.map(node => [node.refName, node.id]));
  const edges = new Map<string, DagEdge>();
  const add = (source: string, target: string, relationType: 'carrier' | 'reference') => {
    if (source === target || !ids.has(source) || !ids.has(target)) return;
    const id = `${source}-${target}`;
    const previous = edges.get(id);
    edges.set(id, {
      id,
      source,
      target,
      dependencyType: 'required',
      lineStyle: 'solid',
      mappings: [],
      validated: true,
      relationType: previous?.relationType === 'carrier' ? 'carrier' : relationType,
    });
  };
  for (const edge of explicitEdges) add(edge.source, edge.target, 'reference');
  for (const node of nodes) {
    const config = node.config;
    const carrier = asRecord(config.carrier);
    const carrierRef =
      typeof carrier.name === 'string' && carrier.name.trim()
        ? carrier.name.trim()
        : typeof carrier.ref === 'string' && carrier.ref.trim()
          ? carrier.ref.trim()
          : '';
    if (carrierRef) add(idsByName.get(carrierRef) || '', node.id, 'carrier');
    // 与 internal/subresource 的声明引用格式一致；不扫描 Hook、输出或状态。
    const walk = (value: unknown) => {
      if (typeof value === 'string') {
        const pattern = /\{\{[^}]*?\.([A-Za-z_][A-Za-z0-9_]*)((?:\.[A-Za-z0-9_]+)*)[^}]*\}\}/g;
        for (const match of value.matchAll(pattern)) add(idsByName.get(match[1]) || '', node.id, 'reference');
      } else if (Array.isArray(value)) {
        value.forEach(walk);
      } else if (value && typeof value === 'object') {
        for (const [key, child] of Object.entries(value)) if (key !== 'hooks') walk(child);
      }
    };
    walk(config);
  }
  return [...edges.values()];
}

export const TOPOLOGY_MIN_SCALE = 0.5;
export const TOPOLOGY_MAX_SCALE = 1;
export const TOPOLOGY_SCALE_STEP = 0.1;

interface LaneViewportArea {
  gutter: number;
  height: number;
  padding: number;
  width: number;
}

/**
 * 约束平移：内容能放下的方向居中且不可拖动；超出的方向只能在内容范围内拖动，
 * 横向不越过左侧层名栏，纵向不露出泳道之外的留白。
 */
export function clampLaneTranslate(
  options: LaneViewportArea & { bounds: TopologyBounds; scale: number; tx: number; ty: number },
): { tx: number; ty: number } {
  const { bounds, gutter, padding, width, height, scale } = options;
  const contentWidth = bounds.width * scale;
  const contentHeight = bounds.height * scale;
  const minLeft = gutter + padding;
  const availableWidth = width - minLeft - padding;
  const left =
    contentWidth <= availableWidth
      ? minLeft + (availableWidth - contentWidth) / 2
      : Math.min(minLeft, Math.max(width - padding - contentWidth, options.tx + bounds.x * scale));
  const top =
    contentHeight <= height
      ? (height - contentHeight) / 2
      : Math.min(0, Math.max(height - contentHeight, options.ty + bounds.y * scale));
  return { tx: left - bounds.x * scale, ty: top - bounds.y * scale };
}

/** 适配比例：完整放下自然布局所需的最大比例，按 10% 档位向下取整，不放大、不低于 50%。 */
export function fitLaneScale(options: LaneViewportArea & { bounds: TopologyBounds }): number {
  const { bounds, gutter, padding, width, height } = options;
  const availableWidth = Math.max(width - gutter - padding * 2, 1);
  const fitted = Math.min(availableWidth / bounds.width, height / bounds.height);
  const stepped = Math.floor(Number((fitted / TOPOLOGY_SCALE_STEP).toFixed(6))) * TOPOLOGY_SCALE_STEP;
  return Math.min(TOPOLOGY_MAX_SCALE, Math.max(TOPOLOGY_MIN_SCALE, Number(stepped.toFixed(1))));
}

export const topologyFrameId = (groupId: string) => `frame:${groupId}`;

/**
 * 为拓扑连线在节点四条边上分配不重叠的锚点偏移（dx / dy）。
 * 同一节点同一条边有多条进出线时，按对端节点的横坐标（上下边）或纵坐标（左右边）排序后居中散开，
 * 避免多条边扎在同一个像素点造成箭头叠死，同时让双向成对连线自然分居两侧平行通道。
 */
export function assignEdgeTerminalAnchors(
  nodes: DagNode[],
  edges: DagEdge[],
): Map<string, { source: TopologyAnchorSpec; target: TopologyAnchorSpec }> {
  const nodesById = new Map(nodes.map(node => [node.id, node]));
  const result = new Map<string, { source: TopologyAnchorSpec; target: TopologyAnchorSpec }>();
  type SlotEntry = {
    edgeId: string;
    otherCoord: number;
    role: 'source' | 'target';
    side: TopologyAnchor;
  };
  const buckets = new Map<string, SlotEntry[]>();
  const pushSlot = (nodeId: string, entry: SlotEntry) => {
    const key = `${nodeId}:${entry.side}`;
    const list = buckets.get(key) ?? [];
    list.push(entry);
    buckets.set(key, list);
  };

  for (const edge of edges) {
    const source = nodesById.get(edge.source);
    const target = nodesById.get(edge.target);
    if (!source || !target) continue;
    const sides = resolveEdgeEndpoints(source, target);
    result.set(edge.id, { source: { name: sides.source }, target: { name: sides.target } });
    const sourceCenter = {
      x: source.position.x + source.size.width / 2,
      y: source.position.y + source.size.height / 2,
    };
    const targetCenter = {
      x: target.position.x + target.size.width / 2,
      y: target.position.y + target.size.height / 2,
    };
    pushSlot(source.id, {
      edgeId: edge.id,
      role: 'source',
      side: sides.source,
      otherCoord: sides.source === 'top' || sides.source === 'bottom' ? targetCenter.x : targetCenter.y,
    });
    pushSlot(target.id, {
      edgeId: edge.id,
      role: 'target',
      side: sides.target,
      otherCoord: sides.target === 'top' || sides.target === 'bottom' ? sourceCenter.x : sourceCenter.y,
    });
  }

  for (const [key, list] of buckets) {
    if (list.length <= 1) continue;
    const nodeId = key.slice(0, key.lastIndexOf(':'));
    const node = nodesById.get(nodeId);
    if (!node) continue;
    const isHorizontalSide = list[0].side === 'top' || list[0].side === 'bottom';
    const length = isHorizontalSide ? node.size.width : node.size.height;
    const nodeMid = isHorizontalSide ? node.position.x + node.size.width / 2 : node.position.y + node.size.height / 2;
    const usableSpan = Math.max(length - ANCHOR_EDGE_INSET * 2, 16);
    const step = Math.min(ANCHOR_MAX_STEP, usableSpan / (list.length - 1));
    list.sort(
      (left, right) =>
        left.otherCoord - right.otherCoord ||
        (left.role === right.role ? left.edgeId.localeCompare(right.edgeId) : left.role === 'source' ? -1 : 1),
    );
    // 若恰好有一条边与对端节点中轴线重合（且不存在同中轴的反向成对边），优先让该边锚定在正中心 0，
    // 其余边分居左右/上下，避免正对的跨层载体连线出现无意义的微折弯。
    const alignedIndices = list
      .map((entry, index) => (Math.abs(entry.otherCoord - nodeMid) <= ALIGN_TOLERANCE ? index : -1))
      .filter(index => index >= 0);
    const pivot = alignedIndices.length === 1 ? alignedIndices[0] : (list.length - 1) / 2;
    list.forEach((entry, index) => {
      const rawOffset = (index - pivot) * step;
      const maxAbs = usableSpan / 2;
      const offset = Number(Math.max(-maxAbs, Math.min(maxAbs, rawOffset)).toFixed(1));
      if (offset === 0) return;
      const current = result.get(entry.edgeId);
      if (!current) return;
      current[entry.role] = {
        name: entry.side,
        args: isHorizontalSide ? { dx: offset } : { dy: offset },
      };
    });
  }
  return result;
}

/**
 * 分层布局：同层节点每行最多 8 个并居中。传入分组时，折叠组以一张聚合卡片参与排布；
 * 展开组另起一行渲染为带标题的框，成员在框内同样每行最多 8 个，框后的节点另起一行继续。
 */
export function layoutLayeredNodes(
  sourceNodes: DagNode[],
  edges: DagEdge[] = [],
  options: { expanded?: ReadonlySet<string>; groups?: TopologyGroup[] } = {},
): { bounds: TopologyBounds; lanes: TopologyLane[]; nodes: DagNode[] } {
  if (sourceNodes.length > MAX_TOPOLOGY_NODES) throw new Error('环境实例超过拓扑展示上限');
  const topologyGroups = options.groups ?? [];
  const expanded = options.expanded ?? new Set<string>();
  const groupByMember = new Map<string, TopologyGroup>();
  for (const group of topologyGroups) for (const member of group.members) groupByMember.set(member.id, group);
  const units: DagNode[] = [];
  const groupByUnit = new Map<string, TopologyGroup>();
  for (const node of sourceNodes) {
    const group = groupByMember.get(node.id);
    if (!group) units.push(node);
    else if (!groupByUnit.has(group.id)) {
      groupByUnit.set(group.id, group);
      units.push(createGroupNode(group, false));
    }
  }

  const layers = LAYER_ORDER.filter(layer => layer !== 'unclassified' || units.some(node => layerOf(node) === layer));
  const groups = new Map(
    layers.map(layer => [layer, units.filter(node => layerOf(node) === layer).sort(compareNodes)]),
  );
  orderLayerGroups(groups, aggregateTopologyEdges(edges, topologyGroups, new Set()));

  const { width: nodeWidth, height: nodeHeight } = TOPOLOGY_NODE_SIZE;
  const rowWidth = (count: number) => count * nodeWidth + (count - 1) * COLUMN_GAP;
  const positions = new Map<string, { x: number; y: number }>();
  const frames = new Map<string, DagNode>();
  let maxWidth = 0;
  /** 以 x = 0 为中线按行排布，返回占用高度 */
  const placeRows = (nodes: DagNode[], top: number) => {
    nodes.forEach((node, index) => {
      const row = Math.floor(index / TOPOLOGY_ROW_LIMIT);
      const column = index % TOPOLOGY_ROW_LIMIT;
      const width = rowWidth(Math.min(TOPOLOGY_ROW_LIMIT, nodes.length - row * TOPOLOGY_ROW_LIMIT));
      maxWidth = Math.max(maxWidth, width);
      positions.set(node.id, {
        x: -width / 2 + column * (nodeWidth + COLUMN_GAP),
        y: top + row * (nodeHeight + ROW_GAP),
      });
    });
    const rows = Math.ceil(nodes.length / TOPOLOGY_ROW_LIMIT);
    return rows * nodeHeight + (rows - 1) * ROW_GAP;
  };

  let y = 0;
  const lanes = layers.map(layer => {
    const laneUnits = groups.get(layer)!;
    let cursor = y + LANE_PADDING;
    let pending: DagNode[] = [];
    const flush = () => {
      if (pending.length) cursor += placeRows(pending, cursor) + ROW_GAP;
      pending = [];
    };
    for (const unit of laneUnits) {
      const group = groupByUnit.get(unit.id);
      if (!group || !expanded.has(group.id)) {
        pending.push(unit);
        continue;
      }
      flush();
      const membersHeight = placeRows(group.members, cursor + TOPOLOGY_FRAME_HEADER_HEIGHT);
      const width = rowWidth(Math.min(TOPOLOGY_ROW_LIMIT, group.members.length)) + FRAME_PADDING * 2;
      const height = TOPOLOGY_FRAME_HEADER_HEIGHT + membersHeight + FRAME_PADDING;
      maxWidth = Math.max(maxWidth, width);
      frames.set(group.id, {
        ...createGroupNode(group, true),
        position: { x: -width / 2, y: cursor },
        size: { width, height },
      });
      cursor += height + ROW_GAP;
    }
    flush();
    const empty = laneUnits.length === 0;
    const height = empty ? EMPTY_LANE_HEIGHT : cursor - ROW_GAP + LANE_PADDING - y;
    const lane = { layer, y, height, empty };
    y += height;
    return lane;
  });

  const placed = (node: DagNode) => ({ ...node, position: positions.get(node.id)!, size: { ...TOPOLOGY_NODE_SIZE } });
  const nodes: DagNode[] = [];
  for (const node of sourceNodes) {
    const group = groupByMember.get(node.id);
    if (!group) nodes.push(placed(node));
    else if (group.members[0].id === node.id) {
      const frame = frames.get(group.id);
      if (frame) nodes.push(frame, ...group.members.map(placed));
      else nodes.push(placed(units.find(unit => unit.id === group.id)!));
    }
  }
  return { nodes, lanes, bounds: { x: -maxWidth / 2, y: 0, width: maxWidth, height: y } };
}

export function resolveDeclaredConfig(instance: Record<string, unknown>): Record<string, unknown> {
  const desired = instance.desiredConfig ?? instance.desired_config;
  const hasDraft = Boolean(instance.hasPendingChanges ?? instance.has_pending_changes);
  if (hasDraft && desired !== null && desired !== undefined && typeof desired === 'object' && !Array.isArray(desired)) {
    return asRecord(desired);
  }
  return asRecord(instance.inputConfig ?? instance.input_config);
}

/**
 * 跨层连线走上下边（被引用方在上则自底部出）；同层不同行的连线同样走上下边，
 * 同一行内才走相对的左右侧边，避免横穿同层其他节点。
 */
export function resolveEdgeEndpoints(
  source: DagNode,
  target: DagNode,
): { source: TopologyAnchor; target: TopologyAnchor } {
  const sourceOrder = LAYER_ORDER.indexOf(layerOf(source));
  const targetOrder = LAYER_ORDER.indexOf(layerOf(target));
  if (sourceOrder < targetOrder) return { source: 'bottom', target: 'top' };
  if (sourceOrder > targetOrder) return { source: 'top', target: 'bottom' };
  if (source.position.y + source.size.height <= target.position.y) return { source: 'bottom', target: 'top' };
  if (target.position.y + target.size.height <= source.position.y) return { source: 'top', target: 'bottom' };
  return source.position.x <= target.position.x
    ? { source: 'right', target: 'left' }
    : { source: 'left', target: 'right' };
}

/** 将缩放比例对齐到 10% 档位并限制在 [50%, 100%]。 */
export function snapTopologyScale(scale: number): number {
  const stepped = Math.round(scale / TOPOLOGY_SCALE_STEP) * TOPOLOGY_SCALE_STEP;
  return Math.min(TOPOLOGY_MAX_SCALE, Math.max(TOPOLOGY_MIN_SCALE, Number(stepped.toFixed(1))));
}

/** 内容不足目标高度时按权重拉高泳道（空泳道权重减半），节点随泳道下移并保持垂直居中。 */
export function stretchLaneLayout<T extends { bounds: TopologyBounds; lanes: TopologyLane[]; nodes: DagNode[] }>(
  layout: T,
  targetHeight: number,
): T {
  const extra = targetHeight - layout.bounds.height;
  if (extra <= 0) return layout;
  const weights = layout.lanes.map(lane => (lane.empty ? 1 : 2));
  const totalWeight = weights.reduce((sum, weight) => sum + weight, 0);
  const shifts = new Map<ComponentLayer, number>();
  let y = 0;
  const lanes = layout.lanes.map((lane, index) => {
    const grow = (extra * weights[index]) / totalWeight;
    shifts.set(lane.layer, y - lane.y + grow / 2);
    const next = { ...lane, y, height: lane.height + grow };
    y += next.height;
    return next;
  });
  const nodes = layout.nodes.map(node => ({
    ...node,
    position: { x: node.position.x, y: node.position.y + (shifts.get(layerOf(node)) ?? 0) },
  }));
  return { ...layout, lanes, nodes, bounds: { ...layout.bounds, height: y } };
}

function createGroupNode(group: TopologyGroup, expanded: boolean): DagNode {
  const sample = group.members[0];
  return {
    id: expanded ? topologyFrameId(group.id) : group.id,
    refName: group.label,
    displayName: group.label,
    templateId: sample.templateId,
    templateData: sample.templateData,
    type: sample.type,
    status: 'unknown',
    config: {},
    topologyLevel: 0,
    position: { x: 0, y: 0 },
    size: { ...TOPOLOGY_NODE_SIZE },
    metadata: {
      nodeShape: expanded ? TOPOLOGY_FRAME_SHAPE : TOPOLOGY_GROUP_SHAPE,
      templateDisplayName: group.label,
      topologyGroup: summarizeTopologyGroup(group, expanded),
    },
  };
}

/**
 * 同层节点按跨层关联的重心排序（多轮上下扫描）以减少连线交叉；
 * 初始顺序与并列时都按名称排序，保证刷新时布局稳定。
 */
function orderLayerGroups(groups: Map<ComponentLayer, DagNode[]>, edges: DagEdge[]) {
  const layerById = new Map<string, ComponentLayer>();
  for (const [layer, nodes] of groups) for (const node of nodes) layerById.set(node.id, layer);
  const neighbors = new Map<string, string[]>();
  for (const edge of edges) {
    const sourceLayer = layerById.get(edge.source);
    const targetLayer = layerById.get(edge.target);
    if (!sourceLayer || !targetLayer || sourceLayer === targetLayer) continue;
    neighbors.set(edge.source, [...(neighbors.get(edge.source) ?? []), edge.target]);
    neighbors.set(edge.target, [...(neighbors.get(edge.target) ?? []), edge.source]);
  }
  const slots = new Map<string, number>();
  const assignSlots = (nodes: DagNode[]) =>
    nodes.forEach((node, index) => slots.set(node.id, index - (nodes.length - 1) / 2));
  groups.forEach(assignSlots);
  const sweep = (layers: ComponentLayer[]) => {
    for (const layer of layers) {
      const nodes = groups.get(layer)!;
      const barycenter = new Map(
        nodes.map(node => {
          const linked = neighbors.get(node.id) ?? [];
          const value = linked.length
            ? linked.reduce((sum, id) => sum + slots.get(id)!, 0) / linked.length
            : slots.get(node.id)!;
          return [node.id, value];
        }),
      );
      nodes.sort((left, right) => barycenter.get(left.id)! - barycenter.get(right.id)! || compareNodes(left, right));
      assignSlots(nodes);
    }
  };
  const layers = [...groups.keys()];
  for (let round = 0; round < ORDER_SWEEPS; round++) {
    sweep(layers);
    sweep([...layers].reverse());
  }
}
