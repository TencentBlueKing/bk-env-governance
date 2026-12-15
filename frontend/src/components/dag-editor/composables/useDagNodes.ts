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

import {
  buildConfigStatus,
  buildPorts,
  computeNodeHeightForHooks,
  createDagNode,
  generateUniqueDisplayName,
  generateUniqueInstanceName,
  hasConfigDifference,
  hasServerId,
  MAX_NODE_COUNT,
  NODE_WIDTH,
  resolveInstanceName,
  resolveNodeId,
  WARN_NODE_COUNT,
  withInstanceName,
} from './helpers';
import { UpdateInstance } from '@/api/componentservice/api';

import type { ComponentTemplate, DagNode, DagNodeMetadata } from '../types';
import type { DagEditorContext } from './context';

/**
 * 使用DAG图编辑器的节点相关功能
 * @param ctx - DAG图编辑器的上下文
 * @returns - DAG图编辑器的节点相关功能
 * @addNode - 添加节点
 * @removeNode - 删除节点
 * @updateNode - 更新节点
 * @updateNodeMeta - 更新节点元数据
 * @copyNode - 复制节点
 * @enrichNodesWithTemplates - 为节点添加模板数据
 */
export function useDagNodes(ctx: DagEditorContext) {
  const { t } = useI18n();

  const addNode = (template: ComponentTemplate, position: { x: number; y: number }): DagNode | null => {
    if (ctx.isReadOnly.value) return null;
    const currentCount = ctx.nodes.value.length;
    if (currentCount >= MAX_NODE_COUNT) {
      Message({ theme: 'warning', message: `${t('已达到组件数量上限')}（${MAX_NODE_COUNT}）` });
      return null;
    }
    if (currentCount >= WARN_NODE_COUNT) {
      Message({ theme: 'warning', message: `${t('组件数量已接近上限')}（${MAX_NODE_COUNT}）` });
    }
    const node = createDagNode(template, position);
    const uniqueDisplayName = generateUniqueDisplayName(node.displayName, ctx.nodes.value);
    if (uniqueDisplayName !== node.displayName) {
      node.displayName = uniqueDisplayName;
    }
    const uniqueInstanceName = generateUniqueInstanceName(resolveInstanceName(node), ctx.nodes.value);
    if (uniqueInstanceName !== resolveInstanceName(node)) {
      Object.assign(node, withInstanceName(node, uniqueInstanceName));
    }
    ctx.nodes.value.push(node);
    ctx.allNodes.value.push(node);
    ctx.graph.value?.addNode({
      id: node.id,
      shape: 'dag-component-node',
      x: node.position.x,
      y: node.position.y,
      width: node.size.width,
      height: node.size.height,
      ports: buildPorts(node.id),
      data: node,
    });
    ctx.isDirty.value = true;
    ctx.emit('cache:schedule');
    return node;
  };

  const removeNode = (nodeId: string) => {
    if (ctx.isReadOnly.value) return;
    const targetNode = ctx.nodes.value.find(node => node.id === nodeId);
    if (!targetNode) return;
    const relatedEdgeIds = ctx.edges.value
      .filter(edge => edge.source === nodeId || edge.target === nodeId)
      .map(edge => edge.id);
    ctx.nodes.value = ctx.nodes.value.filter(node => node.id !== nodeId);
    ctx.allNodes.value = ctx.allNodes.value.filter(node => node.id !== nodeId);
    ctx.edges.value = ctx.edges.value.filter(edge => edge.source !== nodeId && edge.target !== nodeId);
    for (const edgeId of relatedEdgeIds) ctx.graph.value?.removeEdge(edgeId);
    ctx.graph.value?.removeNode(nodeId);
    if (ctx.selectedNodeId.value === nodeId) ctx.selectedNodeId.value = null;
    if (ctx.selectedEdgeId.value && relatedEdgeIds.includes(ctx.selectedEdgeId.value)) ctx.selectedEdgeId.value = null;
    // 有 serverId 的节点移入回收站（独立列表），新节点直接从 allNodes 移除
    if (hasServerId(targetNode)) {
      ctx.recycledNodes.value = [...ctx.recycledNodes.value, targetNode];
    }
    ctx.allNodes.value = ctx.allNodes.value.filter(n => n.id !== nodeId);
    ctx.isDirty.value = true;
    ctx.emit('cache:schedule');
  };

  const updateNode = async (
    nodeId: string,
    updates: {
      config?: Record<string, unknown>;
      customAttributes?: Record<string, string>;
      displayName?: string;
      identityConfirmed?: boolean;
      instanceType?: string;
      name?: string;
      provider?: string;
      templateData?: ComponentTemplate;
      templateId?: string;
    },
  ) => {
    if (ctx.isReadOnly.value) return;
    const index = ctx.nodes.value.findIndex(node => node.id === nodeId);
    if (index === -1) return;
    const prevNode = ctx.nodes.value[index];
    const oldRefName = prevNode.refName;
    const newName = updates.name ?? resolveInstanceName(prevNode);
    const newDisplayName = updates.displayName ?? prevNode.displayName;
    const refNameChanged = updates.name !== undefined && newName !== oldRefName;

    const nextNode = {
      ...prevNode,
      displayName: newDisplayName,
      config: updates.config !== undefined ? updates.config : prevNode.config,
      ...(updates.provider !== undefined ? { provider: updates.provider } : {}),
      ...(updates.instanceType !== undefined ? { instanceType: updates.instanceType } : {}),
      ...(updates.templateId !== undefined ? { templateId: updates.templateId } : {}),
      ...(updates.templateData !== undefined ? { templateData: updates.templateData } : {}),
    };
    const nextNodeWithName = updates.name !== undefined ? withInstanceName(nextNode, newName) : nextNode;
    const configStatus = nextNodeWithName.templateData
      ? buildConfigStatus(nextNodeWithName.templateData, nextNodeWithName.config)
      : nextNodeWithName.metadata?.configStatus;
    const inputConfig = nextNodeWithName.metadata?.inputConfig || {};
    const hasConfigUpdates = hasConfigDifference(nextNodeWithName.config, inputConfig);
    nextNodeWithName.metadata = {
      ...(nextNodeWithName.metadata || {}),
      ...(configStatus ? { configStatus } : {}),
      desiredConfig: nextNodeWithName.config,
      hasConfigUpdates,
      ...(updates.customAttributes !== undefined ? { customAttributes: updates.customAttributes } : {}),
      ...(updates.identityConfirmed ? { identityConfirmed: true } : {}),
    };
    ctx.nodes.value.splice(index, 1, nextNodeWithName);
    // 同步更新 allNodes，确保 ConfigForm 等从 allNodes 查找节点时能获取最新 config
    const allIndex = ctx.allNodes.value.findIndex(n => n.id === nodeId);
    if (allIndex !== -1) {
      ctx.allNodes.value.splice(allIndex, 1, nextNodeWithName);
    }
    ctx.graph.value?.getCellById(nodeId)?.setData(nextNodeWithName, { overwrite: true, deep: false });
    ctx.isDirty.value = true;

    if (refNameChanged) {
      ctx.edges.value.forEach((edge, edgeIndex) => {
        if (edge.source !== nodeId) return;
        const updatedMappings = edge.mappings.map(mapping => {
          const updatedExpression = mapping.sourceExpression.replace(`\${${oldRefName}.`, `\${${newName}.`);
          return {
            ...mapping,
            sourceExpression: updatedExpression,
            sourceComponent: mapping.sourceComponent === oldRefName ? newName : mapping.sourceComponent,
          };
        });
        const nextEdge = { ...edge, mappings: updatedMappings };
        ctx.edges.value.splice(edgeIndex, 1, nextEdge);
        ctx.graph.value?.getCellById(edge.id)?.setData(nextEdge, { overwrite: true, deep: false });
      });
    }

    // if (updates.config) {
    //   // 同名字段隐式传播：将上游非空字段注入到下游同名空字段
    //   propagateByFieldName(nodeId, nextNodeWithName);
    // }

    ctx.emit('cache:schedule');

    if (ctx.environmentId.value && hasServerId(nextNodeWithName)) {
      try {
        // hooks 字段由 SaveCanvas 统一管理，UpdateInstance 的 inputConfig 不应含 hooks，
        // 否则会被后端 JSON Schema 校验拒绝（hooks 不在组件模板 schema 中）。
        const { hooks: _dropped, ...cleanInputConfig } = nextNodeWithName.config || {};
        const customAttributes = nextNodeWithName.metadata?.customAttributes;
        await UpdateInstance({
          componentId: resolveNodeId(nextNodeWithName),
          displayName: nextNodeWithName.displayName,
          inputConfig: cleanInputConfig,
          ...(customAttributes !== undefined ? { customAttributes } : {}),
        });
      } catch {
        // 必须给出可见反馈：此处失败意味着本次 input 与自定义属性都没落库，
        // 而侧滑已关闭且本地节点已更新，只打 console 会让用户以为保存成功。
        Message({ theme: 'error', message: t('更新组件配置失败') });
      }
    }
  };

  const updateNodeMeta = (nodeId: string, metaPatch: Record<string, unknown>) => {
    const index = ctx.nodes.value.findIndex(node => node.id === nodeId);
    if (index === -1) return;
    const nextNode = {
      ...ctx.nodes.value[index],
      metadata: { ...(ctx.nodes.value[index].metadata || {}), ...metaPatch },
    };
    ctx.nodes.value.splice(index, 1, nextNode);
    const allIndex = ctx.allNodes.value.findIndex(n => n.id === nodeId);
    if (allIndex !== -1) {
      ctx.allNodes.value.splice(allIndex, 1, nextNode);
    }
    ctx.graph.value?.getCellById(nodeId)?.setData(nextNode, { overwrite: true, deep: false });
  };

  /**
   * 更新节点的生命周期 Hook 草稿（随 SaveCanvas 提交到服务端）
   */
  const updateNodeHooks = (nodeId: string, hooks: DagNodeMetadata['hooks']) => {
    const index = ctx.nodes.value.findIndex(node => node.id === nodeId);
    if (index === -1) return;
    const hookList = Array.isArray(hooks) ? hooks : [];
    const nextHeight = computeNodeHeightForHooks(hookList.length);
    const prev = ctx.nodes.value[index];
    const nextNode = {
      ...prev,
      metadata: { ...(prev.metadata || {}), hooks },
      size: { ...(prev.size || { width: NODE_WIDTH, height: nextHeight }), width: NODE_WIDTH, height: nextHeight },
    };
    ctx.nodes.value.splice(index, 1, nextNode);
    const allIndex = ctx.allNodes.value.findIndex(n => n.id === nodeId);
    if (allIndex !== -1) {
      ctx.allNodes.value.splice(allIndex, 1, nextNode);
    }
    const cell = ctx.graph.value?.getCellById(nodeId);
    if (cell?.isNode()) {
      cell.resize(NODE_WIDTH, nextHeight);
    }
    cell?.setData(nextNode, { overwrite: true, deep: false });
    ctx.isDirty.value = true;
    ctx.emit('cache:schedule');
  };

  const copyNode = async (nodeId: string): Promise<DagNode | null> => {
    const sourceNode = ctx.nodes.value.find(node => node.id === nodeId);
    if (!sourceNode) return null;
    const template = sourceNode.templateData || ctx.templateMap.value.get(sourceNode.templateId);
    if (!template) {
      Message({ theme: 'warning', message: t('未找到组件模板，无法复制') });
      return null;
    }
    const position = { x: (sourceNode.position?.x || 0) + 40, y: (sourceNode.position?.y || 0) + 40 };
    const newNode = addNode(template, position);
    if (newNode && sourceNode.config) {
      const copyBaseName = `${sourceNode.displayName || template.displayName}_copy`;
      const uniqueCopyName = generateUniqueDisplayName(copyBaseName, ctx.nodes.value);
      await updateNode(newNode.id, {
        displayName: uniqueCopyName,
        config: { ...sourceNode.config },
        identityConfirmed: true,
      });
    }
    return newNode;
  };

  /**
   * 为节点添加模板数据
   */
  const enrichNodesWithTemplates = () => {
    if (!ctx.templates.value.length) return;
    const tplMap = new Map(ctx.templates.value.map(tpl => [tpl.id, tpl]));

    const enrich = (node: DagNode): DagNode => {
      const tpl = tplMap.get(node.templateId);
      if (!tpl || node.templateData) return node;
      const hasDisplayName = !!node.displayName && node.displayName !== 'unnamed';
      const hasType = !!node.type && node.type !== 'unknown';
      return {
        ...node,
        templateData: tpl,
        displayName: hasDisplayName ? node.displayName : tpl.displayName || tpl.name || node.displayName,
        type: hasType ? node.type : tpl.type || node.type,
      };
    };

    if (ctx.nodes.value.length) {
      ctx.nodes.value.forEach((node, index) => {
        const enrichedNode = enrich(node);
        if (enrichedNode !== node) {
          ctx.nodes.value.splice(index, 1, enrichedNode);
          ctx.graph.value?.getCellById(node.id)?.setData(enrichedNode, { overwrite: true, deep: false });
        }
      });
    }

    // 为 allNodes 中未在 nodes 中出现的节点补充模板数据（ConfigForm 回显用）
    if (ctx.allNodes.value.length > ctx.nodes.value.length) {
      const enrichedNodeIds = new Set(ctx.nodes.value.map(n => n.id));
      ctx.allNodes.value = ctx.allNodes.value.map(node => {
        if (enrichedNodeIds.has(node.id)) return node;
        return enrich(node);
      });
    }
  };

  const restoreNode = (node: DagNode, position: { x: number; y: number }): DagNode | null => {
    if (ctx.isReadOnly.value) return null;
    const currentCount = ctx.nodes.value.length;
    if (currentCount >= MAX_NODE_COUNT) {
      Message({ theme: 'warning', message: `${t('已达到组件数量上限')}（${MAX_NODE_COUNT}）` });
      return null;
    }
    const nextMetadata = { ...(node.metadata || {}) };
    if (String(nextMetadata.pendingChangeType || '').toLowerCase() === 'remove') {
      nextMetadata.pendingChangeType = '';
    }
    if (String(nextMetadata.pending_change_type || '').toLowerCase() === 'remove') {
      nextMetadata.pending_change_type = '';
    }
    const restoredNode: DagNode = {
      ...node,
      position,
      metadata: nextMetadata,
    };
    const uniqueDisplayName = generateUniqueDisplayName(restoredNode.displayName, ctx.nodes.value);
    if (uniqueDisplayName !== restoredNode.displayName) {
      restoredNode.displayName = uniqueDisplayName;
    }
    const uniqueInstanceName = generateUniqueInstanceName(resolveInstanceName(restoredNode), ctx.nodes.value);
    if (uniqueInstanceName !== resolveInstanceName(restoredNode)) {
      Object.assign(restoredNode, withInstanceName(restoredNode, uniqueInstanceName));
    }
    ctx.nodes.value.push(restoredNode);
    ctx.allNodes.value = [...ctx.allNodes.value.filter(n => n.id !== restoredNode.id), restoredNode];
    ctx.graph.value?.addNode({
      id: restoredNode.id,
      shape: 'dag-component-node',
      x: restoredNode.position.x,
      y: restoredNode.position.y,
      width: restoredNode.size.width,
      height: restoredNode.size.height,
      ports: buildPorts(restoredNode.id),
      data: restoredNode,
    });
    // 从回收站列表中移除
    ctx.recycledNodes.value = ctx.recycledNodes.value.filter(n => n.id !== node.id);
    ctx.isDirty.value = true;
    ctx.emit('cache:schedule');
    return restoredNode;
  };

  return {
    addNode,
    removeNode,
    restoreNode,
    updateNode,
    updateNodeHooks,
    updateNodeMeta,
    copyNode,
    enrichNodesWithTemplates,
  };
}
