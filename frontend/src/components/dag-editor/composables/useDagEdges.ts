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

import { Message } from 'bkui-vue';
import { useI18n } from 'vue-i18n';

import { buildAdjacency, buildEdgeAttrs, createDagEdge, mergeEdgesWithRuntime } from './helpers';
import { detectCycle } from '@/utils/dag/cycleDetection';
import { validateConnection } from '@/utils/dag/dependencyValidation';

import type { DagEdge, DependencyType, X6EdgeLike } from '../types';
import type { DagEditorContext } from './context';

export function useDagEdges(ctx: DagEditorContext) {
  const { t } = useI18n();

  const getValidationEdges = () => mergeEdgesWithRuntime(ctx.canvasNodes.value, ctx.canvasEdges.value, ctx.graph.value);

  const isConnectionValid = (sourceId: string, targetId: string): boolean => {
    const sourceNode = ctx.canvasNodes.value.find(item => item.id === sourceId);
    const targetNode = ctx.canvasNodes.value.find(item => item.id === targetId);
    if (!sourceNode || !targetNode) return true;
    const validation = validateConnection(
      sourceNode,
      targetNode,
      ctx.templateMap.value,
      ctx.canvasNodes.value,
      getValidationEdges(),
    );
    return validation.valid;
  };

  const addEdge = (sourceId: string, targetId: string, type: DependencyType = 'required'): DagEdge | null => {
    if (ctx.isReadOnly.value) return null;
    const activeNodes = ctx.nodes.value;
    const sourceNode = ctx.nodes.value.find(item => item.id === sourceId);
    const targetNode = ctx.nodes.value.find(item => item.id === targetId);
    if (sourceNode && targetNode) {
      const validationEdges = getValidationEdges();
      const validation = validateConnection(sourceNode, targetNode, undefined, activeNodes, validationEdges);
      if (!validation.valid) {
        Message({ theme: 'warning', message: validation.reason || t('该组件不允许该依赖类型') });
        return null;
      }
    }
    const edge = createDagEdge(sourceId, targetId, type);
    const adjacency = buildAdjacency([...ctx.edges.value, edge]);
    const cycle = detectCycle(
      activeNodes.map(item => item.id),
      adjacency,
    );
    if (cycle.hasCycle) {
      Message({ theme: 'error', message: t('检测到循环依赖，请检查组件连线') });
      return null;
    }
    ctx.edges.value.push(edge);
    ctx.graph.value?.addEdge({
      id: edge.id,
      shape: 'dag-dependency-edge',
      source: { cell: edge.source, port: edge.sourcePort },
      target: { cell: edge.target, port: edge.targetPort },
      attrs: buildEdgeAttrs(edge),
      data: edge,
    });
    ctx.isDirty.value = true;
    ctx.emit('cache:schedule');
    ctx.emit('edge:created', edge.source, edge.target);
    return edge;
  };

  const removeEdge = (edgeId: string) => {
    if (ctx.isReadOnly.value) return;
    ctx.edges.value = ctx.edges.value.filter(edge => edge.id !== edgeId);
    ctx.graph.value?.removeEdge(edgeId);
    ctx.isDirty.value = true;
    ctx.emit('cache:schedule');
  };

  const updateEdgeMappings = (edgeId: string, mappings: DagEdge['mappings']) => {
    if (ctx.isReadOnly.value) return;
    const index = ctx.edges.value.findIndex(edge => edge.id === edgeId);
    if (index === -1) return;
    const nextEdge = { ...ctx.edges.value[index], mappings };
    ctx.edges.value.splice(index, 1, nextEdge);
    ctx.graph.value?.getCellById(edgeId)?.setData(nextEdge, { overwrite: true, deep: false });
    ctx.isDirty.value = true;
    ctx.emit('cache:schedule');
  };

  const handleEdgeConnected = (edge: X6EdgeLike) => {
    if (ctx.isReadOnly.value) {
      ctx.graph.value?.removeEdge(edge.id);
      return;
    }
    const source = edge.getSourceCellId();
    const target = edge.getTargetCellId();
    if (!source || !target) return;

    const sourceNode = ctx.canvasNodes.value.find(item => item.id === source);
    const targetNode = ctx.canvasNodes.value.find(item => item.id === target);
    if (sourceNode && targetNode) {
      const validation = validateConnection(
        sourceNode,
        targetNode,
        ctx.templateMap.value,
        ctx.canvasNodes.value,
        getValidationEdges(),
      );
      if (!validation.valid) {
        ctx.graph.value?.removeEdge(edge.id);
        Message({ theme: 'warning', message: validation.reason || t('该组件不允许该依赖类型') });
        return;
      }
    }

    const sourcePortId = edge.getSourcePortId() || `${source}-out`;
    const targetPortId = edge.getTargetPortId() || `${target}-in`;
    const nextEdge: DagEdge = {
      id: `${source}-${target}`,
      source,
      target,
      sourcePort: sourcePortId,
      targetPort: targetPortId,
      dependencyType: 'required',
      mappings: [],
      lineStyle: 'solid',
      validated: true,
    };
    if (ctx.edges.value.some(item => item.id === nextEdge.id)) return;
    const adjacency = buildAdjacency([...ctx.edges.value, nextEdge]);
    const cycle = detectCycle(
      ctx.nodes.value.map(item => item.id),
      adjacency,
    );
    if (cycle.hasCycle) {
      ctx.graph.value?.removeEdge(edge.id);
      Message({ theme: 'error', message: t('检测到循环依赖，请检查组件连线') });
      return;
    }
    ctx.edges.value.push(nextEdge);
    edge.setAttrs(buildEdgeAttrs(nextEdge));
    edge.setData(nextEdge, { overwrite: true, deep: false });
    edge.prop('id', nextEdge.id);
    ctx.isDirty.value = true;
    ctx.emit('cache:schedule');
    ctx.emit('edge:created', nextEdge.source, nextEdge.target);
  };

  return {
    getValidationEdges,
    validateConnection: isConnectionValid,
    addEdge,
    removeEdge,
    updateEdgeMappings,
    handleEdgeConnected,
  };
}
