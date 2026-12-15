import { describe, expect, it } from 'vitest';

import {
  layoutLayeredNodes,
  stretchLaneLayout,
  TOPOLOGY_FRAME_HEADER_HEIGHT,
  TOPOLOGY_FRAME_SHAPE,
  TOPOLOGY_GROUP_SHAPE,
  TOPOLOGY_NODE_SIZE,
  topologyFrameId,
} from '@/components/dag-editor/composables/layeredTopology';
import {
  aggregateTopologyEdges,
  collectTopologyGroups,
  matchesTopologyQuery,
  summarizeTopologyGroup,
  TOPOLOGY_GROUP_THRESHOLD,
} from '@/components/dag-editor/composables/topologyGroups';
import type { ComponentStatus, DagEdge, DagNode } from '@/components/dag-editor/types';

const instance = (id: string, template: string, layer = 'component', status: ComponentStatus = 'running'): DagNode => ({
  id, refName: id, displayName: id, templateId: template, type: template, config: {}, status,
  position: { x: 0, y: 0 }, size: { width: 190, height: 100 }, topologyLevel: 0,
  templateData: { id: template, layer, name: template, displayName: template.toUpperCase(), description: '', category: '',
    icon: '', type: template, defaultConfig: {}, inputSchema: {}, inputs: [], outputs: [] },
});
const many = (template: string, count: number, layer?: string) =>
  Array.from({ length: count }, (_, index) => instance(`${template}-${String(index + 1).padStart(2, '0')}`, template, layer));
const edge = (source: string, target: string, relationType: 'carrier' | 'reference' = 'reference'): DagEdge => ({
  id: `${source}-${target}`, source, target, dependencyType: 'required', lineStyle: 'solid', mappings: [], validated: true, relationType,
});
/** 31 个实例：10 mysql、10 redis、2 etcd、9 个各不相同的组件 */
const largeEnv = () => [
  ...many('mysql', 10), ...many('redis', 10), ...many('etcd', 2),
  ...Array.from({ length: 9 }, (_, index) => instance(`misc-${index}`, `misc-${index}`)),
];

describe('拓扑按模板聚合', () => {
  it('实例数不超过阈值时不聚合', () => {
    expect(collectTopologyGroups([...many('mysql', 10), ...many('redis', TOPOLOGY_GROUP_THRESHOLD - 10)])).toEqual([]);
  });

  it('超过阈值时同层同模板至少 3 个才成组，成员按名称排序', () => {
    const groups = collectTopologyGroups(largeEnv().reverse());
    expect(groups.map(group => group.id).sort()).toEqual(['group:component:mysql', 'group:component:redis']);
    const mysql = groups.find(group => group.id === 'group:component:mysql')!;
    expect(mysql.label).toBe('MYSQL');
    expect(mysql.members.map(member => member.id).slice(0, 2)).toEqual(['mysql-01', 'mysql-02']);
  });

  it('汇总组内状态分布、失败数与待生效数', () => {
    const members = [instance('a', 'mysql'), instance('b', 'mysql', 'component', 'failed'), instance('c', 'mysql', 'component', 'error'), instance('d', 'mysql')];
    members[0].metadata = { hasPendingChanges: true };
    const info = summarizeTopologyGroup({ id: 'g', label: 'MYSQL', layer: 'component', members }, false);
    expect(info).toMatchObject({ count: 4, failedCount: 2, changedCount: 1, expanded: false, memberIds: ['a', 'b', 'c', 'd'] });
    expect(info.statusCounts[0]).toEqual({ status: 'running', count: 2 });
  });

  it('折叠组的连线改连聚合卡片并合并计数，组内连线隐藏，展开后还原', () => {
    const nodes = largeEnv();
    const groups = collectTopologyGroups(nodes);
    const edges = [edge('mysql-01', 'misc-0'), edge('mysql-02', 'misc-0', 'carrier'), edge('mysql-01', 'mysql-02'), edge('misc-1', 'misc-2')];
    const collapsed = aggregateTopologyEdges(edges, groups, new Set());
    expect(collapsed).toHaveLength(2);
    expect(collapsed).toContainEqual(expect.objectContaining({ id: 'group:component:mysql-misc-0', count: 2, relationType: 'carrier' }));
    const expanded = aggregateTopologyEdges(edges, groups, new Set(['group:component:mysql']));
    expect(expanded.map(item => item.id).sort()).toEqual(edges.map(item => item.id).sort());
  });

  it('按实例名、显示名或模板名搜索，忽略大小写与空白', () => {
    const target = instance('order-db', 'mysql');
    expect(matchesTopologyQuery(target, ' Order ')).toBe(true);
    expect(matchesTopologyQuery(target, 'MySQL')).toBe(true);
    expect(matchesTopologyQuery(target, 'redis')).toBe(false);
    expect(matchesTopologyQuery(target, '  ')).toBe(false);
  });
});

describe('聚合后的分层布局', () => {
  it('折叠时每组只占一张卡片，组件层从 31 个节点收敛为 13 个', () => {
    const nodes = largeEnv();
    const layout = layoutLayeredNodes(nodes, [], { groups: collectTopologyGroups(nodes) });
    expect(layout.nodes).toHaveLength(13);
    const card = layout.nodes.find(node => node.id === 'group:component:mysql')!;
    expect(card.metadata?.nodeShape).toBe(TOPOLOGY_GROUP_SHAPE);
    expect(card.metadata?.topologyGroup?.count).toBe(10);
    expect(card.size).toEqual(TOPOLOGY_NODE_SIZE);
    const lane = layout.lanes.find(item => item.layer === 'component')!;
    expect(lane.height).toBe(28 * 2 + 2 * TOPOLOGY_NODE_SIZE.height + 32);
  });

  it('展开组另起一行渲染为框，成员排在框内，框后的节点另起一行', () => {
    const nodes = largeEnv();
    const groups = collectTopologyGroups(nodes);
    const layout = layoutLayeredNodes(nodes, [], { groups, expanded: new Set(['group:component:mysql']) });
    const frame = layout.nodes.find(node => node.id === topologyFrameId('group:component:mysql'))!;
    expect(frame.metadata?.nodeShape).toBe(TOPOLOGY_FRAME_SHAPE);
    expect(frame.metadata?.topologyGroup?.expanded).toBe(true);
    const members = layout.nodes.filter(node => node.id.startsWith('mysql-'));
    expect(members).toHaveLength(10);
    for (const member of members) {
      expect(member.position.x).toBeGreaterThanOrEqual(frame.position.x);
      expect(member.position.x + member.size.width).toBeLessThanOrEqual(frame.position.x + frame.size.width);
      expect(member.position.y).toBeGreaterThanOrEqual(frame.position.y + TOPOLOGY_FRAME_HEADER_HEIGHT);
      expect(member.position.y + member.size.height).toBeLessThanOrEqual(frame.position.y + frame.size.height);
    }
    const others = layout.nodes.filter(node => !node.id.startsWith('mysql-') && node.id !== frame.id);
    for (const other of others) {
      const overlaps = other.position.y < frame.position.y + frame.size.height && other.position.y + other.size.height > frame.position.y;
      expect(overlaps).toBe(false);
    }
    expect(layout.bounds.width).toBeGreaterThanOrEqual(frame.size.width);
  });

  it('拉伸泳道时展开框与成员一起下移', () => {
    const nodes = largeEnv();
    const layout = layoutLayeredNodes(nodes, [], { groups: collectTopologyGroups(nodes), expanded: new Set(['group:component:mysql']) });
    const stretched = stretchLaneLayout(layout, layout.bounds.height + 600);
    const frameId = topologyFrameId('group:component:mysql');
    const shift = (id: string) =>
      stretched.nodes.find(node => node.id === id)!.position.y - layout.nodes.find(node => node.id === id)!.position.y;
    expect(shift(frameId)).toBeGreaterThan(0);
    expect(shift('mysql-01')).toBe(shift(frameId));
  });
});
