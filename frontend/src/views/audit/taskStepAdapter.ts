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
import { getEffectiveStepDisplayStatus } from './stepUtils';
import { autoLayout } from '@/utils/dag/autoLayout';

import type { TaskStep } from '@/api/taskservice/types';
import type { DagEdge, DagNode } from '@/components/dag-editor/types';

/** StepData is an alias for TaskStep used in adapter context. */
export type StepData = TaskStep;

const STEP_NODE_WIDTH = 200;
const STEP_NODE_HEIGHT = 76;

/** StepData.status → DagNode.status (ComponentStatus) 映射 */
const STATUS_MAP: Record<string, string> = {
  success: 'deployed',
  /** 非必需 Hook 失败：与 success 同属已完成，拓扑上仍用 deployed；节点 UI 以 stepData 为准展示告警 */
  warning: 'deployed',
  failed: 'error',
  running: 'running',
  pending: 'pending',
  init: 'undeployed',
  skipped: 'archived',
};

/** 步骤状态对应色值 */
export const STEP_STATUS_COLORS: Record<string, string> = {
  success: '#2DCB8D',
  warning: '#FF9C01',
  failed: '#EA3636',
  running: '#3A84FF',
  pending: '#3A84FF',
  init: '#979BA5',
  skipped: '#979BA5',
};

/** 将 StepData[] 映射为 DagNode[] + DagEdge[]，并执行自动布局 */
export async function mapStepsToDag(steps: StepData[]): Promise<{ edges: DagEdge[]; nodes: DagNode[] }> {
  if (steps.length === 0) return { nodes: [], edges: [] };

  const depKeyToStepId = buildDependencyKeyToStepId(steps);

  // 节点映射
  const nodes: DagNode[] = steps.map(step => ({
    id: step.stepId || step.id || '',
    templateId: 'task-step',
    refName: step.name || 'step',
    displayName: step.name || 'step',
    type: step.action || 'step',
    config: {},
    position: { x: 0, y: 0 },
    size: { width: STEP_NODE_WIDTH, height: STEP_NODE_HEIGHT },
    status: (STATUS_MAP[getEffectiveStepDisplayStatus(step)] || 'unknown') as DagNode['status'],
    topologyLevel: step.level ?? step.sequence ?? 0,
    provider: '',
    instanceType: '',
    metadata: {
      _readonly: true,
      stepData: step,
      sequence: step.sequence,
      error: step.error,
      startedAt: step.startedAt,
      finishedAt: step.finishedAt,
      durationMs: step.durationMs,
      target: step.target,
    },
  }));

  // 边映射：基于 inputParams.dependencies
  const edges: DagEdge[] = [];
  steps.forEach(step => {
    const deps = step.inputParams?.dependencies;
    if (!Array.isArray(deps) || deps.length === 0) return;
    const targetId = step.stepId || step.id || '';
    deps.forEach((dep: unknown) => {
      const depKey = typeof dep === 'string' ? dep.trim() : '';
      if (!depKey) return;
      const sourceId = depKeyToStepId.get(depKey);
      if (!sourceId || sourceId === targetId) return;
      // 避免重复边
      const edgeId = `${sourceId}-${targetId}`;
      if (!edges.some(e => e.id === edgeId)) {
        edges.push({
          id: edgeId,
          source: sourceId,
          target: targetId,
          sourcePort: `${sourceId}-out`,
          targetPort: `${targetId}-in`,
          dependencyType: 'required',
          mappings: [],
          lineStyle: 'solid',
          validated: true,
        });
      }
    });
  });

  // 自动布局
  const laidNodes = await autoLayout(nodes, edges);
  return { nodes: laidNodes, edges };
}

function buildDependencyKeyToStepId(steps: StepData[]): Map<string, string> {
  const map = new Map<string, string>();
  for (const step of steps) {
    const id = step.stepId || step.id || '';
    if (!id) continue;
    for (const key of collectDependencyLookupKeys(step)) {
      map.set(key, id);
    }
  }
  return map;
}

/**
 * FastFlow / 组件任务步骤里，`inputParams.dependencies` 引用的是拓扑上的「实例引用」
 *（与 `component_ref`、`instance_id` 一致，例如 `cluster`、`namespace`），
 * 而不是步骤展示名 `name`（例如「BCS 集群」）。索引必须覆盖这些键，否则无法生成边。
 */
function collectDependencyLookupKeys(step: StepData): string[] {
  const keys: string[] = [];
  const push = (v: unknown) => {
    if (typeof v === 'string') {
      const t = v.trim();
      if (t) keys.push(t);
    }
  };

  push(step.name);
  const p = step.inputParams;
  if (p && typeof p === 'object') {
    const params = p as Record<string, unknown>;
    push(params.component_ref);
    push(params.instance_id);
    push(params.target_name);
  }
  push(step.target?.name);
  push(step.stepId);
  push(step.id);

  return keys;
}
