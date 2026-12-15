import { describe, expect, it } from 'vitest';

import {
  assignEdgeTerminalAnchors,
  buildDeclaredEdges,
  clampLaneTranslate,
  fitLaneScale,
  layoutLayeredNodes,
  resolveDeclaredConfig,
  resolveEdgeEndpoints,
  stretchLaneLayout,
  MAX_TOPOLOGY_NODES,
  TOPOLOGY_NODE_SIZE,
  TOPOLOGY_ROW_LIMIT,
} from '@/components/dag-editor/composables/layeredTopology';
import type { DagEdge, DagNode } from '@/components/dag-editor/types';

const node = (id: string, layer?: string, config: Record<string, unknown> = {}): DagNode => ({
  id, refName: id, displayName: id, templateId: id, type: id, config,
  status: 'running', position: { x: 0, y: 0 }, size: { ...TOPOLOGY_NODE_SIZE }, topologyLevel: 0,
  templateData: { id, layer, name: id, displayName: id, description: '', category: '', icon: '', type: id,
    defaultConfig: {}, inputSchema: {}, inputs: [], outputs: [] },
});

describe('只读三泳道拓扑', () => {
  it('保留七条完整引用，包括应用指向组件的端点引用，兼容 carrier.name 与 carrier.ref', () => {
    const nodes = [
      node('ns_app', 'resource'), node('cvm_group', 'resource'),
      node('mysql_main', 'component'), node('etcd_main', 'component'),
      node('clb_main', 'component', { policies: { rules: [{ backends: '{{ .app_svr.instance_ids }}' }] } }),
      node('app_web', 'application', { carrier: { ref: 'ns_app' }, db: '{{ .mysql_main.host }}', discovery: '{{ .etcd_main.host }}' }),
      node('app_svr', 'application', { carrier: { type: 'cvm', name: 'cvm_group' }, db: '{{ .mysql_main.__policies.accounts.main.password }}', discovery: '{{ .etcd_main.host }}' }),
    ];
    const edges = buildDeclaredEdges(nodes, []);
    expect(edges).toHaveLength(7);
    expect(edges.filter(edge => edge.relationType === 'carrier').map(edge => edge.source).sort()).toEqual(['cvm_group', 'ns_app']);
    expect(edges).toContainEqual(expect.objectContaining({ source: 'app_svr', target: 'clb_main', relationType: 'reference' }));
  });

  it('同时存在显式依赖与 carrier.name 时合并为一条 carrier 连线', () => {
    const nodes = [
      node('sbx_game', 'resource'),
      node('game_svr', 'application', { carrier: { type: 'sandbox', name: 'sbx_game' } }),
    ];
    const explicit: DagEdge[] = [{ id: 'sbx_game-game_svr', source: 'sbx_game', target: 'game_svr', dependencyType: 'required', lineStyle: 'solid', validated: true, mappings: [] }];
    const edges = buildDeclaredEdges(nodes, explicit);
    expect(edges).toEqual([expect.objectContaining({ id: 'sbx_game-game_svr', source: 'sbx_game', target: 'game_svr', relationType: 'carrier' })]);
  });

  it('显式直接边不被传递裁剪，重复声明只生成一条边', () => {
    const nodes = [node('a'), node('b', undefined, { value: '{{ .a.host }}' }), node('c', undefined, { value: '{{ .a.host }} {{ .b.host }}' })];
    expect(buildDeclaredEdges(nodes, [{ id: 'a-c', source: 'a', target: 'c', dependencyType: 'optional', lineStyle: 'dashed', validated: true, mappings: [] }])).toHaveLength(3);
  });

  it('只扫描有效配置，不扫描Hook或输出，不按层级猜载体', () => {
    const a = node('a', 'resource');
    const b = node('b', 'application', { hooks: [{ inputConfig: { value: '{{ .a.host }}' } }] });
    b.metadata = { outputValues: { value: '{{ .a.host }}' } };
    expect(buildDeclaredEdges([a, b], [])).toEqual([]);
  });

  it('草稿使用的节点配置优先且不保留旧配置引用', () => {
    const b = node('b', 'application', { carrier: { ref: 'new' } });
    b.metadata = { inputConfig: { carrier: { ref: 'old' } } };
    expect(buildDeclaredEdges([node('old'), node('new'), b], []).map(edge => edge.source)).toEqual(['new']);
  });

  it('未知模板保留在待分类区，三泳道不被当作执行顺序', () => {
    const { nodes, lanes } = layoutLayeredNodes([node('a', 'application'), node('r', 'resource'), node('unknown')]);
    expect(lanes.map(lane => lane.layer)).toEqual(['application', 'component', 'resource', 'unclassified']);
    expect(nodes.find(item => item.id === 'a')?.position.y).toBeLessThan(nodes.find(item => item.id === 'r')!.position.y);
    expect(nodes.find(item => item.id === 'unknown')?.position.y).toBeGreaterThan(nodes.find(item => item.id === 'r')!.position.y);
  });

  it('刷新顺序变化不会移动同一组节点', () => {
    const nodes = [node('b', 'resource'), node('a', 'resource'), node('c', 'application')];
    const first = layoutLayeredNodes(nodes).nodes;
    const second = layoutLayeredNodes([...nodes].reverse()).nodes;
    for (const item of first) expect(second.find(other => other.id === item.id)?.position).toEqual(item.position);
  });

  it('删除标记没有草稿时沿用已部署配置，显式空草稿保持为空', () => {
    const input = { carrier: { ref: 'cvm_group' } };
    expect(resolveDeclaredConfig({ hasPendingChanges: true, pendingChangeType: 'remove', desiredConfig: null, inputConfig: input })).toEqual(input);
    expect(resolveDeclaredConfig({ hasPendingChanges: true, pendingChangeType: 'config_update', desiredConfig: {}, inputConfig: input })).toEqual({});
    expect(resolveDeclaredConfig({ hasPendingChanges: false, desiredConfig: { old: true }, inputConfig: input })).toEqual(input);
  });

  it('超过显示上限不渲染截断图', () => {
    expect(() => layoutLayeredNodes(Array.from({length: MAX_TOPOLOGY_NODES + 1}, (_, i) => node(`n${i}`)))).toThrow();
  });
});

const edge = (source: string, target: string): DagEdge => ({
  id: `${source}-${target}`, source, target, dependencyType: 'required', lineStyle: 'solid', validated: true, mappings: [],
});

describe('泳道布局', () => {
  it('泳道上下相接，节点完整落在所属泳道内', () => {
    const { nodes, lanes } = layoutLayeredNodes([node('r', 'resource'), node('c', 'component'), node('a', 'application')]);
    lanes.slice(1).forEach((lane, index) => expect(lane.y).toBe(lanes[index].y + lanes[index].height));
    for (const item of nodes) {
      const lane = lanes.find(entry => entry.layer === item.templateData?.layer)!;
      expect(item.position.y).toBeGreaterThanOrEqual(lane.y);
      expect(item.position.y + item.size.height).toBeLessThanOrEqual(lane.y + lane.height);
    }
  });

  it('空泳道压缩高度但保留', () => {
    const { lanes } = layoutLayeredNodes([node('r', 'resource')]);
    expect(lanes.map(lane => lane.layer)).toEqual(['application', 'component', 'resource']);
    const occupied = lanes.find(lane => lane.layer === 'resource')!;
    const empty = lanes.filter(lane => lane.empty);
    expect(empty).toHaveLength(2);
    for (const lane of empty) expect(lane.height).toBeLessThan(occupied.height);
  });

  it('同层节点超过单行上限时换行，泳道随之增高', () => {
    const many = Array.from({ length: TOPOLOGY_ROW_LIMIT + 1 }, (_, i) => node(`c${String(i).padStart(2, '0')}`, 'component'));
    const single = layoutLayeredNodes([node('c', 'component')]).lanes[1].height;
    const { nodes, lanes } = layoutLayeredNodes(many);
    expect(new Set(nodes.map(item => item.position.y)).size).toBe(2);
    expect(lanes[1].height).toBeGreaterThan(single);
  });

  it('单节点泳道上下对齐，跨层载体可竖直连线', () => {
    const { nodes } = layoutLayeredNodes([node('r', 'resource'), node('a', 'application')], [edge('r', 'a')]);
    expect(nodes[0].position.x).toBe(nodes[1].position.x);
  });

  it('按关联关系排序以减少交叉', () => {
    const nodes = [node('r1', 'resource'), node('r2', 'resource'), node('a1', 'application'), node('a2', 'application')];
    const { nodes: placed } = layoutLayeredNodes(nodes, [edge('r1', 'a2'), edge('r2', 'a1')]);
    const x = (id: string) => placed.find(item => item.id === id)!.position.x;
    expect(Math.sign(x('r1') - x('r2'))).toBe(Math.sign(x('a2') - x('a1')));
  });

  it('输入与边顺序变化不影响布局', () => {
    const nodes = [node('r1', 'resource'), node('r2', 'resource'), node('a1', 'application'), node('a2', 'application'), node('c', 'component')];
    const edges = [edge('r1', 'a2'), edge('r2', 'a1'), edge('c', 'a1')];
    const first = layoutLayeredNodes(nodes, edges).nodes;
    const second = layoutLayeredNodes([...nodes].reverse(), [...edges].reverse()).nodes;
    for (const item of first) expect(second.find(other => other.id === item.id)?.position).toEqual(item.position);
  });

  it('返回包含全部泳道的内容范围', () => {
    const { nodes, lanes, bounds } = layoutLayeredNodes([node('r1', 'resource'), node('r2', 'resource')]);
    expect(bounds.y).toBe(0);
    expect(bounds.height).toBe(lanes.reduce((sum, lane) => sum + lane.height, 0));
    for (const item of nodes) {
      expect(item.position.x).toBeGreaterThanOrEqual(bounds.x);
      expect(item.position.x + item.size.width).toBeLessThanOrEqual(bounds.x + bounds.width);
    }
  });
});

describe('连线锚点', () => {
  const placed = (id: string, layer: string, x: number) => ({ ...node(id, layer), position: { x, y: 0 } });

  it('向下层连线从底部出、顶部进', () => {
    expect(resolveEdgeEndpoints(placed('a', 'application', 0), placed('r', 'resource', 0))).toEqual({ source: 'bottom', target: 'top' });
  });

  it('向上层连线从顶部出、底部进', () => {
    expect(resolveEdgeEndpoints(placed('r', 'resource', 0), placed('c', 'component', 0))).toEqual({ source: 'top', target: 'bottom' });
  });

  it('同层连线按左右位置走侧边', () => {
    expect(resolveEdgeEndpoints(placed('a', 'component', 0), placed('b', 'component', 300))).toEqual({ source: 'right', target: 'left' });
    expect(resolveEdgeEndpoints(placed('a', 'component', 300), placed('b', 'component', 0))).toEqual({ source: 'left', target: 'right' });
  });

  it('同层不同行的连线走上下边', () => {
    const upper = placed('a', 'component', 0);
    const lower = { ...placed('b', 'component', 300), position: { x: 300, y: upper.size.height + 32 } };
    expect(resolveEdgeEndpoints(upper, lower)).toEqual({ source: 'bottom', target: 'top' });
    expect(resolveEdgeEndpoints(lower, upper)).toEqual({ source: 'top', target: 'bottom' });
  });

  it('同一节点同一侧有多条连线时按对端位置均匀分散锚点偏移，消除箭头重叠', () => {
    const app = { ...node('game_svr', 'application'), position: { x: 0, y: 28 }, size: { width: 200, height: 76 } };
    const leftComp = { ...node('clb_pub', 'component'), position: { x: -250, y: 180 }, size: { width: 200, height: 76 } };
    const midRes = { ...node('sbx_game', 'resource'), position: { x: 0, y: 340 }, size: { width: 200, height: 76 } };
    const rightComp = { ...node('tcaplus_zone', 'component'), position: { x: 250, y: 180 }, size: { width: 200, height: 76 } };
    const edges: DagEdge[] = [
      edge('tcaplus_zone', 'game_svr'),
      edge('clb_pub', 'game_svr'),
      edge('sbx_game', 'game_svr'),
    ];
    const terminals = assignEdgeTerminalAnchors([app, leftComp, midRes, rightComp], edges);
    const dxOf = (edgeId: string) => terminals.get(edgeId)!.target.args?.dx ?? 0;
    // 左 < 中 < 右，三条边在 game_svr 底边分散且互不重叠
    expect(dxOf('clb_pub-game_svr')).toBeLessThan(dxOf('sbx_game-game_svr'));
    expect(dxOf('sbx_game-game_svr')).toBe(0);
    expect(dxOf('tcaplus_zone-game_svr')).toBeGreaterThan(dxOf('sbx_game-game_svr'));
  });

  it('成对反向连线在同一侧边获得不同偏移，避免双向线段完全重合', () => {
    const app = { ...node('app', 'application'), position: { x: 0, y: 28 }, size: { width: 200, height: 76 } };
    const clb = { ...node('clb', 'component'), position: { x: 0, y: 180 }, size: { width: 200, height: 76 } };
    const terminals = assignEdgeTerminalAnchors([app, clb], [edge('app', 'clb'), edge('clb', 'app')]);
    const forward = terminals.get('app-clb')!;
    const backward = terminals.get('clb-app')!;
    expect(forward.source.args?.dx).not.toBe(backward.target.args?.dx);
    expect(forward.target.args?.dx).not.toBe(backward.source.args?.dx);
  });
});

describe('泳道撑满画布', () => {
  it('补足高度后泳道上下相接、总高等于目标，空泳道少分', () => {
    const natural = layoutLayeredNodes([node('r', 'resource'), node('c', 'component')]);
    const { lanes, bounds } = stretchLaneLayout(natural, natural.bounds.height + 300);
    expect(bounds.height).toBeCloseTo(natural.bounds.height + 300);
    lanes.slice(1).forEach((lane, index) => expect(lane.y).toBeCloseTo(lanes[index].y + lanes[index].height));
    const grow = (layer: string) => {
      const index = lanes.findIndex(lane => lane.layer === layer);
      return lanes[index].height - natural.lanes[index].height;
    };
    expect(grow('component')).toBeCloseTo(grow('application') * 2);
    expect(grow('resource')).toBeCloseTo(grow('application') * 2);
  });

  it('节点在拉高后的泳道内垂直居中', () => {
    const natural = layoutLayeredNodes([node('r', 'resource')]);
    const { lanes, nodes } = stretchLaneLayout(natural, 900);
    const lane = lanes.find(item => item.layer === 'resource')!;
    const top = nodes[0].position.y - lane.y;
    const bottom = lane.y + lane.height - nodes[0].position.y - nodes[0].size.height;
    expect(top).toBeCloseTo(bottom);
  });

  it('内容已超过目标高度时保持原布局', () => {
    const natural = layoutLayeredNodes([node('r', 'resource')]);
    expect(stretchLaneLayout(natural, 10)).toEqual(natural);
  });
});

describe('泳道视口约束', () => {
  const base = { width: 1000, height: 600, gutter: 100, padding: 20 };

  it('内容能放下时横向居中、纵向贴满，拖动无效', () => {
    const bounds = { x: -100, y: 0, width: 200, height: 600 };
    const view = clampLaneTranslate({ ...base, bounds, scale: 1, tx: 9999, ty: -9999 });
    expect(view.tx + bounds.x).toBe(100 + 20 + (860 - 200) / 2);
    expect(view.ty).toBe(0);
  });

  it('内容超宽时只能在内容范围内横向拖动', () => {
    const bounds = { x: 0, y: 0, width: 2000, height: 600 };
    expect(clampLaneTranslate({ ...base, bounds, scale: 1, tx: 500, ty: 0 }).tx).toBe(120);
    expect(clampLaneTranslate({ ...base, bounds, scale: 1, tx: -5000, ty: 0 }).tx).toBe(1000 - 20 - 2000);
    expect(clampLaneTranslate({ ...base, bounds, scale: 1, tx: -300, ty: 0 }).tx).toBe(-300);
  });

  it('内容超高时纵向不露出泳道外留白', () => {
    const bounds = { x: -100, y: 0, width: 200, height: 1000 };
    expect(clampLaneTranslate({ ...base, bounds, scale: 1, tx: 0, ty: 50 }).ty).toBe(0);
    expect(clampLaneTranslate({ ...base, bounds, scale: 1, tx: 0, ty: -900 }).ty).toBe(600 - 1000);
  });

  it('适配比例不放大、不低于 50%', () => {
    expect(fitLaneScale({ ...base, bounds: { x: 0, y: 0, width: 200, height: 300 } })).toBe(1);
    expect(fitLaneScale({ ...base, bounds: { x: 0, y: 0, width: 8000, height: 300 } })).toBe(0.5);
    expect(fitLaneScale({ ...base, bounds: { x: 0, y: 0, width: 1290, height: 300 } })).toBe(0.6);
  });
});
