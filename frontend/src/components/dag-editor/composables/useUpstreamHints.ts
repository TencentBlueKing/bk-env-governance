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

import { type ComputedRef, type Ref, computed } from 'vue';

import type { DagNode, JSONSchema, JSONSchemaProperty } from '../types';
import type { DagEditorContext } from './context';

/**
 * bkui-form InputWidget suggestions 数据格式
 * @see https://bkui-form docs - ISuggestionItem
 */
export interface SuggestionItem {
  [key: string]: unknown;
  /** 字段的实际值，选中后替换输入框内容 */
  desc: string;
  /** 展示值（默认渲染用） */
  label: string;
  /** 变量引用表达式，如 "{{ .namespace.name }}"，用于模板展示 */
  refExpr: string;
  /** 实际插入值（选中后替换输入框内容） */
  value: string;
}

/**
 * 单条上游提示信息
 */
export interface UpstreamHint {
  /** 字段描述（来自 outputSchema 中的 description） */
  description: string;
  /** 上游字段名 */
  fieldName: string;
  /** 上游节点 displayName（用于 label 展示，如 "节点名.字段名"） */
  nodeDisplayName: string;
  /** 变量引用表达式，如 "{{ .namespace.name }}" */
  refExpr: string;
  /** 字段的实际值（字符串化） */
  value: string;
}

/** 提示列表选项展示模板：变量引用表达式 = 实际值 */
export const SUGGESTION_TEMPLATE = '${refExpr} ${desc}';

/**
 * 收集当前节点整条上游链路（所有祖先节点）的字段提示列表
 *
 * 与仅收集直接上游不同，本函数会递归遍历整个依赖图，
 * 从源头到当前节点，捕获所有中间步骤产生的数据。
 *
 * 返回值：
 * - upstreamHints: 原始 UpstreamHint[] 数组
 * - suggestions: 适配 bkui-form InputWidget 的 ISuggestionItem[] 数组
 */
export function useUpstreamHints(
  ctx: DagEditorContext,
  activeNodeId: Ref<null | string>,
): {
  suggestions: ComputedRef<SuggestionItem[]>;
  upstreamHints: ComputedRef<UpstreamHint[]>;
} {
  const upstreamHints = computed<UpstreamHint[]>(() => {
    const nodeId = activeNodeId.value;
    if (!nodeId) return [];

    const allHints: UpstreamHint[] = [];

    // BFS 遍历所有祖先节点（整条上游链路），而不仅是直接上游
    const visited = new Set<string>();
    const queue: string[] = [nodeId];

    while (queue.length > 0) {
      const currentId = queue.shift()!;
      // 找到所有指向当前节点的入边
      const inEdges = ctx.edges.value.filter(e => e.target === currentId);

      for (const edge of inEdges) {
        if (visited.has(edge.source)) continue;
        visited.add(edge.source);
        queue.push(edge.source);

        const sourceNode = ctx.nodes.value.find(n => n.id === edge.source);
        if (!sourceNode) continue;

        const nodeHints = collectNodeHints(sourceNode);
        allHints.push(...nodeHints);
      }
    }

    return allHints;
  });

  /** 将 UpstreamHint[] 转换为 bkui-form InputWidget 所需的 ISuggestionItem[] */
  const suggestions = computed<SuggestionItem[]>(() =>
    upstreamHints.value.map(hint => ({
      label: `${hint.nodeDisplayName}.${hint.fieldName}`,
      value: hint.refExpr,
      refExpr: hint.refExpr,
      desc: hint.description || hint.value,
    })),
  );

  return { upstreamHints, suggestions };
}

/**
 * 从节点的 outputSchema 中收集字段提示。
 *
 * 优先级：
 * 1. 根据 node.instanceType 从 templateData.instanceTypes 匹配对应的 outputSchema
 * 2. 兜底使用 templateData 顶层 outputSchema
 * 3. 最后从 metadata.outputValues 和 config 补充实际值
 */
function collectNodeHints(node: DagNode): UpstreamHint[] {
  const nodeDisplayName = node.displayName || node.refName;
  const nodeRefName = node.metadata?.instanceName || node.displayName || node.refName;
  const instanceType = node.instanceType;
  const instanceTypes = node.templateData?.instanceTypes;

  // 根据 instanceType 匹配 outputSchema
  let outputSchema: JSONSchema | undefined;
  if (instanceType && instanceTypes?.length) {
    const matched = instanceTypes.find(it => it.key === instanceType);
    outputSchema = matched?.outputSchema;
  }
  // 兜底：使用模板顶层 outputSchema
  if (!outputSchema) {
    outputSchema = node.templateData?.outputSchema;
  }

  const properties = outputSchema?.properties;
  if (!properties) return [];

  // 从 outputSchema.properties 生成 hints
  const hints: UpstreamHint[] = collectSchemaHints(nodeDisplayName, nodeRefName, properties);

  // 用 outputValues / config 的实际值补充 value 字段
  const outputValues = node.metadata?.outputValues;
  const config = node.config || {};
  for (const hint of hints) {
    const actualVal = outputValues?.[hint.fieldName] ?? config[hint.fieldName];
    if (actualVal !== undefined && actualVal !== null && actualVal !== '') {
      hint.value = formatValue(actualVal);
    }
  }

  return hints;
}

/**
 * 从 JSONSchema properties 收集第一层属性提示（不递归嵌套 object）
 */
function collectSchemaHints(
  nodeDisplayName: string,
  nodeRefName: string,
  properties: Record<string, JSONSchemaProperty>,
): UpstreamHint[] {
  const hints: UpstreamHint[] = [];

  for (const [fieldName, fieldSchema] of Object.entries(properties)) {
    const description = fieldSchema.description || fieldSchema.title || '';
    const refExpr = `{{ .${nodeRefName}.${fieldName} }}`;

    hints.push({
      fieldName,
      nodeDisplayName,
      refExpr,
      description,
      value: '',
    });
  }

  return hints;
}

/**
 * 将任意值转为展示用字符串
 */
function formatValue(val: unknown): string {
  if (val === undefined || val === null || val === '') return '';
  if (typeof val === 'object') return JSON.stringify(val);
  return String(val);
}
