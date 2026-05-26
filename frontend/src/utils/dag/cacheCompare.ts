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
import type { DagEdge, DagEditorCache, DagNode } from '@/components/dag-editor/types';

const stableStringify = (value: unknown): string => {
  if (value === null || typeof value !== 'object') {
    return JSON.stringify(value);
  }
  if (Array.isArray(value)) {
    return `[${value.map(item => stableStringify(item)).join(',')}]`;
  }
  const objectValue = value as Record<string, unknown>;
  const keys = Object.keys(objectValue).sort();
  const entries = keys
    .filter(key => objectValue[key] !== undefined)
    .map(key => `${JSON.stringify(key)}:${stableStringify(objectValue[key])}`);
  return `{${entries.join(',')}}`;
};

const getNodeServerId = (node: DagNode): string => {
  const metadata = (node.metadata || {}) as Record<string, unknown>;
  const serverId = metadata.serverId;
  return typeof serverId === 'string' ? serverId : '';
};

const buildNodeIdentity = (node: DagNode): string => {
  const serverId = getNodeServerId(node);
  if (serverId) return `server:${serverId}`;
  if (node.refName) return `ref:${node.refName}`;
  if (node.displayName) return `name:${node.displayName}|tpl:${node.templateId}`;
  return `id:${node.id}`;
};

const buildNodeSemanticSignature = (node: DagNode): string =>
  stableStringify({
    identity: buildNodeIdentity(node),
    templateId: node.templateId,
    refName: node.refName || '',
    displayName: node.displayName || '',
    config: node.config || {},
  });

const buildEdgeSemanticSignature = (edge: DagEdge, nodeIdentityById: Map<string, string>): string =>
  stableStringify({
    source: nodeIdentityById.get(edge.source) || `id:${edge.source}`,
    target: nodeIdentityById.get(edge.target) || `id:${edge.target}`,
    dependencyType: edge.dependencyType,
    mappings: edge.mappings || [],
  });

export const hasDagTopologyDifference = (
  cache: Pick<DagEditorCache, 'edges' | 'nodes'>,
  current: { allNodes: DagNode[]; edges: DagEdge[]; nodes: DagNode[] },
): boolean => {
  const cacheNodeSignatures = (cache.nodes || []).map(buildNodeSemanticSignature).sort();
  const currentNodeSignatures = current.nodes.map(buildNodeSemanticSignature).sort();
  if (cacheNodeSignatures.length !== currentNodeSignatures.length) {
    return true;
  }
  if (cacheNodeSignatures.some((signature, index) => signature !== currentNodeSignatures[index])) {
    return true;
  }

  const cacheNodeIdentityById = new Map((cache.nodes || []).map(node => [node.id, buildNodeIdentity(node)]));
  const currentNodeIdentityById = new Map(current.nodes.map(node => [node.id, buildNodeIdentity(node)]));

  const cacheEdgeSignatures = (cache.edges || [])
    .map(edge => buildEdgeSemanticSignature(edge, cacheNodeIdentityById))
    .sort();
  const currentEdgeSignatures = current.edges
    .map(edge => buildEdgeSemanticSignature(edge, currentNodeIdentityById))
    .sort();
  if (cacheEdgeSignatures.length !== currentEdgeSignatures.length) {
    return true;
  }
  return cacheEdgeSignatures.some((signature, index) => signature !== currentEdgeSignatures[index]);
};
