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

import { onBeforeUnmount, ref } from 'vue';

import { mergeEdgesWithRuntime } from './helpers';

import type { ComponentTemplate, DagEdge, DagNode } from '../types';
import type { DagEditorContext } from './context';

interface NodeDependencyStatus {
  configStatus: { filled: number; hasSelectionGap: boolean; total: number };
}

const computeNodeDependencyStatus = (
  node: DagNode,
  _allNodes: DagNode[],
  _edges: DagEdge[],
  templateMap: Map<string, ComponentTemplate>,
  _allTemplates: ComponentTemplate[],
): NodeDependencyStatus => {
  const template = node.templateData || templateMap.get(node.templateId);
  const required = template?.inputSchema?.required || [];
  const hasProviderOptions = (() => {
    if (!template) return false;
    const nodeType = template.type;
    return _allTemplates.some(tpl => tpl.type === nodeType && tpl.provider);
  })();
  const hasInstanceTypeOptions = (() => {
    if (!template) return false;
    return (template.instanceTypes || []).length > 0;
  })();
  const providerFilled = !hasProviderOptions || !!node.provider;
  const instanceTypeFilled = !hasInstanceTypeOptions || !!node.instanceType;
  const hasSelectionGap = (!providerFilled && hasProviderOptions) || (!instanceTypeFilled && hasInstanceTypeOptions);
  const schemaTotal = Array.isArray(required) ? required.length : 0;
  const schemaFilled = Array.isArray(required)
    ? required.filter((key: string) => {
        const value = node.config?.[key];
        return value !== undefined && value !== null && value !== '';
      }).length
    : 0;
  const configStatus = {
    total: schemaTotal,
    filled: schemaFilled,
    hasSelectionGap,
  };

  return {
    configStatus,
  };
};

export function useDagDependency(
  ctx: DagEditorContext,
  deps: {
    updateNodeMeta: (nodeId: string, metaPatch: Record<string, unknown>) => void;
  },
) {
  let refreshTimer: null | number = null;

  const scheduleRefresh = () => {
    if (refreshTimer !== null) return;
    refreshTimer = window.setTimeout(() => {
      refreshTimer = null;
      refreshMissingDependencies();
    }, 0);
  };

  const refreshMissingDependencies = () => {
    const activeNodes = ctx.canvasNodes.value;
    const runtimeEdges = mergeEdgesWithRuntime(activeNodes, ctx.canvasEdges.value, ctx.graph.value);
    activeNodes.forEach(node => {
      const status = computeNodeDependencyStatus(
        node,
        activeNodes,
        runtimeEdges,
        ctx.templateMap.value,
        ctx.templates.value,
      );
      const metadata = node.metadata || {};
      if (
        metadata.configStatus?.filled !== status.configStatus.filled ||
        metadata.configStatus?.total !== status.configStatus.total ||
        !!metadata.configStatus?.hasSelectionGap !== status.configStatus.hasSelectionGap
      ) {
        deps.updateNodeMeta(node.id, {
          configStatus: status.configStatus,
        });
      }
    });
  };

  const suppressHint = ref(false);

  const startMonitoring = () => {
    ctx.on('graph:mutation', scheduleRefresh);
  };

  const stopMonitoring = () => {
    ctx.off('graph:mutation', scheduleRefresh);
    if (refreshTimer !== null) {
      window.clearTimeout(refreshTimer);
      refreshTimer = null;
    }
  };

  onBeforeUnmount(() => {
    stopMonitoring();
  });

  return {
    suppressHint,
    refreshMissingDependencies,
    startMonitoring,
    stopMonitoring,
    scheduleRefresh,
  };
}
