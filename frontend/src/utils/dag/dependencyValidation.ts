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

import type { ComponentTemplate, DagEdge, DagNode } from '@/components/dag-editor/types';

type TemplateMap = Map<string, ComponentTemplate>;

/**
 * 校验两个节点之间的连线是否合法。
 * 类型约束已移除，始终放行所有连线。
 */
export const validateConnection = (
  _sourceNode: DagNode,
  _targetNode: DagNode,
  _templateMap?: TemplateMap,
  _allNodes?: DagNode[],
  _allEdges?: DagEdge[],
) => {
  return { valid: true as const };
};

// 类型约束已移除，缺失依赖检测保留空实现以兼容历史调用方。
export const getMissingDependencies = (
  _node: DagNode,
  _nodes: DagNode[],
  _edges: DagEdge[] = [],
  _templateMap?: TemplateMap,
) => {
  return [] as string[];
};

// 类型约束已移除，自动推荐保留空实现以兼容历史调用方。
export const suggestDependencies = (_missingTypes: string[], _templates: ComponentTemplate[]) => {
  return new Map<string, ComponentTemplate[]>();
};

// 类型约束已移除，保存时不再补全隐式依赖。
export const resolveTypeDependencies = (
  _node: DagNode,
  _allNodes: DagNode[],
  _edges: DagEdge[],
  _templateMap?: TemplateMap,
) => {
  return [] as DagNode[];
};

// 类型约束已移除，自动依赖规划保留空实现以兼容历史单测与调用方。
export const buildAutoDependencyPlan = (
  _targetNode: DagNode,
  _selectedDependencyTypes: string[],
  _templates: ComponentTemplate[],
) => {
  return {
    nodes: [] as Array<{ level: number; type: string }>,
    edges: [] as Array<{ sourceType: string; targetType: string }>,
  };
};
