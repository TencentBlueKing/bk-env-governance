import type { InjectionKey } from 'vue';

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
import { resolveComponentLayer } from '@/constants/componentLayers';

import type { ComponentStatus, DagEdge, DagNode, TopologyGroupInfo } from '../types';
import type { ComponentLayer } from '@/constants/componentLayers';

/** 环境实例数超过该值才按模板聚合，小环境保持逐个展示 */
export const TOPOLOGY_GROUP_THRESHOLD = 30;
/** 同层同模板的实例数达到该值才成组 */
export const TOPOLOGY_GROUP_MIN_SIZE = 3;

export const TOPOLOGY_GROUP_TOGGLE_KEY: InjectionKey<(groupId: string) => void> = Symbol('topology-group-toggle');

/** 聚合后的展示连线，count 为合并的原始连线数 */
export type TopologyEdge = DagEdge & { count?: number };

export interface TopologyGroup {
  id: string;
  label: string;
  layer: ComponentLayer;
  members: DagNode[];
}

const FAILED_STATUSES = new Set<ComponentStatus>(['error', 'failed']);

const templateKeyOf = (node: DagNode) => node.templateId || node.type;

export const templateLabelOf = (node: DagNode) =>
  node.templateData?.displayName || node.metadata?.templateDisplayName || templateKeyOf(node) || '--';

const hasPendingChange = (node: DagNode) =>
  Boolean(node.metadata?.pendingChangeType || node.metadata?.hasPendingChanges);

/**
 * 折叠组的成员连线改连到聚合卡片，同一对端点的多条连线合并为一条并累计数量；
 * 组内成员之间的连线在折叠时不展示。
 */
export function aggregateTopologyEdges(
  edges: DagEdge[],
  groups: TopologyGroup[],
  expanded: ReadonlySet<string>,
): TopologyEdge[] {
  const visibleIdOf = new Map<string, string>();
  for (const group of groups) {
    if (expanded.has(group.id)) continue;
    for (const member of group.members) visibleIdOf.set(member.id, group.id);
  }
  const merged = new Map<string, TopologyEdge>();
  for (const edge of edges) {
    const source = visibleIdOf.get(edge.source) ?? edge.source;
    const target = visibleIdOf.get(edge.target) ?? edge.target;
    if (source === target) continue;
    const id = `${source}-${target}`;
    const previous = merged.get(id);
    if (!previous) {
      merged.set(id, { ...edge, id, source, target, count: 1 });
      continue;
    }
    previous.count = (previous.count ?? 1) + 1;
    if (edge.relationType === 'carrier') previous.relationType = 'carrier';
  }
  return [...merged.values()];
}

export function collectTopologyGroups(nodes: DagNode[]): TopologyGroup[] {
  if (nodes.length <= TOPOLOGY_GROUP_THRESHOLD) return [];
  const buckets = new Map<string, TopologyGroup>();
  for (const node of nodes) {
    const key = templateKeyOf(node);
    if (!key) continue;
    const layer = resolveComponentLayer(node.templateData?.layer);
    const id = `group:${layer}:${key}`;
    const group = buckets.get(id) ?? { id, layer, label: templateLabelOf(node), members: [] };
    group.members.push(node);
    buckets.set(id, group);
  }
  return [...buckets.values()]
    .filter(group => group.members.length >= TOPOLOGY_GROUP_MIN_SIZE)
    .map(group => ({
      ...group,
      members: [...group.members].sort(
        (left, right) => left.refName.localeCompare(right.refName) || left.id.localeCompare(right.id),
      ),
    }));
}

export function matchesTopologyQuery(node: DagNode, query: string): boolean {
  const keyword = query.trim().toLowerCase();
  if (!keyword) return false;
  return [node.displayName, node.refName, templateLabelOf(node), node.templateId].some(value =>
    value?.toLowerCase().includes(keyword),
  );
}

export function summarizeTopologyGroup(group: TopologyGroup, expanded: boolean): TopologyGroupInfo {
  const counts = new Map<ComponentStatus, number>();
  for (const member of group.members) {
    const status = member.status || 'unknown';
    counts.set(status, (counts.get(status) ?? 0) + 1);
  }
  return {
    id: group.id,
    count: group.members.length,
    expanded,
    memberIds: group.members.map(member => member.id),
    failedCount: group.members.filter(member => FAILED_STATUSES.has(member.status)).length,
    changedCount: group.members.filter(hasPendingChange).length,
    statusCounts: [...counts.entries()]
      .map(([status, count]) => ({ status, count }))
      .sort((left, right) => right.count - left.count || left.status.localeCompare(right.status)),
  };
}
