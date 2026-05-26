import { describe, expect, it } from 'vitest';

import type { DagEdge, DagNode } from '@/components/dag-editor/types';
import {
  buildAutoDependencyPlan,
  getMissingDependencies,
  resolveTypeDependencies,
  suggestDependencies,
  validateConnection,
} from '@/utils/dag/dependencyValidation';

const createNode = (id: string, type: string, overrides: Partial<DagNode> = {}): DagNode => ({
  id,
  templateId: `${id}-tpl`,
  refName: id,
  displayName: id,
  type,
  config: {},
  position: { x: 0, y: 0 },
  size: { width: 180, height: 80 },
  status: 'unknown',
  topologyLevel: 0,
  ...overrides,
});

const createEdge = (source: string, target: string): DagEdge => ({
  id: `${source}-${target}`,
  source,
  target,
  dependencyType: 'required',
  mappings: [],
  lineStyle: 'solid',
  validated: true,
});

describe('dependencyValidation', () => {
  it('连线校验应始终放行，不再检查组件类型', () => {
    const sourceNode = createNode('mysql', 'mysql');
    const targetNode = createNode('etcd', 'etcd', {
      templateData: {
        id: 'etcd-tpl',
        name: 'etcd',
        displayName: 'Etcd',
        description: '',
        type: 'etcd',
        category: 'middleware',
        icon: '',
        inputSchema: {},
        outputSchema: {},
        defaultConfig: {},
        outputs: [],
        inputs: [],
      },
    });

    expect(validateConnection(sourceNode, targetNode)).toEqual({ valid: true });
  });

  it('缺失依赖检测应返回空数组', () => {
    const appNode = createNode('app', 'application');
    const mysqlNode = createNode('mysql', 'mysql');

    expect(getMissingDependencies(appNode, [appNode, mysqlNode], [createEdge(mysqlNode.id, appNode.id)])).toEqual([]);
  });

  it('依赖推荐与自动规划应返回空结果', () => {
    const appNode = createNode('app', 'application');

    expect(suggestDependencies(['mysql'], [])).toEqual(new Map());
    expect(resolveTypeDependencies(appNode, [appNode], [])).toEqual([]);
    expect(buildAutoDependencyPlan(appNode, ['mysql'], [])).toEqual({ edges: [], nodes: [] });
  });
});
