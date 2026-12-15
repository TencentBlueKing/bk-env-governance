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

import type { ComponentTemplate, DagEdge, DagNode, DependencyType } from '../types';

export const MAX_NODE_COUNT = 100;
export const WARN_NODE_COUNT = 90;

export const NODE_WIDTH = 200;
export const NODE_HEIGHT = 76;
/** 节点底部 Hook 说明条高度（有 Hook 时在基础高度上叠加） */
export const NODE_HOOK_STRIP_HEIGHT = 18;

/** 根据已配置 Hook 数量计算节点总高度（用于画布布局与端口区域） */
export function computeNodeHeightForHooks(hookCount: number): number {
  const n = Math.max(0, Math.floor(hookCount));
  return NODE_HEIGHT + (n > 0 ? NODE_HOOK_STRIP_HEIGHT : 0);
}

/** 按 metadata.hooks 校正节点 size，避免缓存或旧数据与展示不一致 */
export function normalizeDagNodeSizeForHooks(node: DagNode): DagNode {
  const hooks = node.metadata?.hooks;
  const count = Array.isArray(hooks) ? hooks.length : 0;
  const h = computeNodeHeightForHooks(count);
  const w = NODE_WIDTH;
  if (node.size?.height === h && node.size?.width === w) return node;
  return { ...node, size: { ...node.size, width: w, height: h } };
}

export const DEFAULT_NODE_SHAPE = 'dag-component-node';
export const DEFAULT_EDGE_SHAPE = 'dag-dependency-edge';

/** 边路由算法：曼哈顿折线 */
export const DEFAULT_EDGE_ROUTER = 'manhattan';
/** 边连接器：圆角 */
export const DEFAULT_EDGE_CONNECTOR = 'rounded';

export type ApiRecord = Record<string, unknown>;

export const asRecord = (value: unknown): ApiRecord =>
  value !== null && typeof value === 'object' && !Array.isArray(value) ? (value as ApiRecord) : {};

/**
 * 从实例 API 读取自定义属性。
 * 字段缺失保持 undefined（禁止 `?? {}`，否则整图保存会把未编辑节点当成清空）；
 * 空对象保留为 {}，与「0 条」的显式清空区分于「未返回」。
 */
export function readCustomAttributesFromInstance(instance: {
  custom_attributes?: unknown;
  customAttributes?: unknown;
}): Record<string, string> | undefined {
  const raw = instance.customAttributes ?? instance.custom_attributes;
  if (raw == null) return undefined;
  // 契约保证属性是「属性名 → 文本」的对象；不符合说明响应异常。
  // 此处必须留痕：静默丢弃会让界面把「数据异常」显示成「暂无自定义属性」，且下次保存会连带删除这些属性。
  if (typeof raw !== 'object' || Array.isArray(raw)) {
    console.warn('自定义属性不是对象，已按未返回处理', raw);
    return undefined;
  }
  const result: Record<string, string> = {};
  for (const [key, value] of Object.entries(raw as Record<string, unknown>)) {
    if (typeof value === 'string') {
      result[key] = value;
    } else {
      console.warn(`自定义属性 ${key} 的值不是文本，已丢弃`, value);
    }
  }
  return result;
}

export const generateId = () => {
  if (typeof crypto !== 'undefined' && crypto.randomUUID) {
    return crypto.randomUUID();
  }
  return `dag_${Date.now()}_${Math.random().toString(16).slice(2)}`;
};

export const normalizePendingChangeType = (value: unknown) => (typeof value === 'string' ? value.toLowerCase() : '');

export const resolveNodeId = (node: DagNode) => node.metadata?.serverId || node.id;

export const hasServerId = (node: DagNode | null | undefined) => !!node?.metadata?.serverId;

/** 实例名称不允许中划线，统一转为下划线以符合校验规则 */
export const sanitizeInstanceName = (name: string): string => name.replace(/-/g, '_');

/** 与后端 CMP-VAL-010 一致：名称须作为模板变量命名空间使用（{{ .mysql_01.host }}） */
export const INSTANCE_NAME_PATTERN = /^[A-Za-z][A-Za-z0-9_]*$/;

/** 空值交给 required 规则处理，此处只判断格式 */
export const isValidInstanceName = (name: string): boolean => !name || INSTANCE_NAME_PATTERN.test(name);

export const resolveInstanceName = (node: DagNode | null | undefined): string => {
  const instanceName = node?.metadata?.instanceName;
  return typeof instanceName === 'string' && instanceName ? instanceName : node?.refName || node?.displayName || '';
};

export const withInstanceName = (node: DagNode, name: string): DagNode => ({
  ...node,
  refName: name,
  metadata: {
    ...(node.metadata || {}),
    instanceName: name,
  },
});

export const canUseCreateSchema = (node: DagNode | null | undefined) => !node?.metadata?.createCommitted;

const isUnconfirmedNewNode = (node: DagNode | null | undefined) =>
  !!node && canUseCreateSchema(node) && !node.metadata?.identityConfirmed && !hasServerId(node);

export const resolveConfigFormIdentity = (
  node: DagNode | null | undefined,
  placeholders: { genericDisplayNamePlaceholder: string; genericNamePlaceholder: string },
): {
  displayName: string;
  displayNamePlaceholder: string;
  name: string;
  namePlaceholder: string;
} => {
  const { genericDisplayNamePlaceholder, genericNamePlaceholder } = placeholders;
  if (!node) {
    return {
      name: '',
      displayName: '',
      namePlaceholder: genericNamePlaceholder,
      displayNamePlaceholder: genericDisplayNamePlaceholder,
    };
  }
  const suggestedName = sanitizeInstanceName(resolveInstanceName(node));
  const suggestedDisplayName = node.displayName || '';
  if (isUnconfirmedNewNode(node)) {
    return {
      name: '',
      displayName: '',
      namePlaceholder: suggestedName || genericNamePlaceholder,
      displayNamePlaceholder: suggestedDisplayName || genericDisplayNamePlaceholder,
    };
  }
  return {
    name: resolveInstanceName(node),
    displayName: node.displayName || '',
    namePlaceholder: genericNamePlaceholder,
    displayNamePlaceholder: genericDisplayNamePlaceholder,
  };
};

export const buildConfigStatus = (template: ComponentTemplate | undefined, config: Record<string, unknown>) => {
  const required = template?.inputSchema?.required || [];
  if (!Array.isArray(required) || required.length === 0) {
    return { filled: 0, total: 0 };
  }
  let filled = 0;
  required.forEach((key: string) => {
    const value = config?.[key];
    if (value !== undefined && value !== null && value !== '') {
      filled += 1;
    }
  });
  return { filled, total: required.length };
};

const normalizeConfigForCompare = (value: unknown): unknown => {
  if (Array.isArray(value)) {
    return value.map(item => normalizeConfigForCompare(item));
  }
  if (value && typeof value === 'object') {
    const objectValue = value as Record<string, unknown>;
    const result: Record<string, unknown> = {};
    Object.keys(objectValue)
      .sort()
      .forEach(key => {
        if (objectValue[key] === undefined) return;
        result[key] = normalizeConfigForCompare(objectValue[key]);
      });
    return result;
  }
  return value;
};

export const buildConfigSignature = (value: unknown) => JSON.stringify(normalizeConfigForCompare(value ?? {}));

export const hasConfigDifference = (desiredConfig: unknown, inputConfig: unknown) =>
  buildConfigSignature(desiredConfig) !== buildConfigSignature(inputConfig);

export const buildAdjacency = (edgeList: DagEdge[]) => {
  const adjacency = new Map<string, string[]>();
  edgeList.forEach(edge => {
    const list = adjacency.get(edge.source) || [];
    list.push(edge.target);
    adjacency.set(edge.source, list);
  });
  return adjacency;
};

interface GraphLike {
  getEdges?: () => Array<{
    getSourceCellId?: () => string;
    getSourcePortId?: () => string;
    getTargetCellId?: () => string;
    getTargetPortId?: () => string;
    id: string;
  }>;
}

export const mergeEdgesWithRuntime = (nodes: DagNode[], edges: DagEdge[], graph?: GraphLike | null): DagEdge[] => {
  const activeNodeIdSet = new Set(nodes.map(node => node.id));
  const edgeMap = new Map<string, DagEdge>();
  edges.forEach(edge => {
    if (!activeNodeIdSet.has(edge.source) || !activeNodeIdSet.has(edge.target)) return;
    edgeMap.set(edge.id, edge);
  });

  const runtimeEdges = graph?.getEdges?.() || [];
  runtimeEdges.forEach(runtimeEdge => {
    const source = runtimeEdge.getSourceCellId?.();
    const target = runtimeEdge.getTargetCellId?.();
    if (!source || !target) return;
    if (!activeNodeIdSet.has(source) || !activeNodeIdSet.has(target)) return;
    const edgeId = runtimeEdge.id || `${source}-${target}`;
    const fallbackId = `${source}-${target}`;
    const existing = edgeMap.get(edgeId) || edgeMap.get(fallbackId);
    edgeMap.set(
      edgeId,
      existing || {
        id: edgeId,
        source,
        target,
        sourcePort: runtimeEdge.getSourcePortId?.() || `${source}-out`,
        targetPort: runtimeEdge.getTargetPortId?.() || `${target}-in`,
        dependencyType: 'required',
        mappings: [],
        lineStyle: 'solid',
        validated: true,
      },
    );
  });

  return Array.from(edgeMap.values());
};

/**
 * 根据基础名称和已有节点列表，生成不重复的 displayName。
 * 规则：如果 baseName 已被占用，依次尝试 baseName2、baseName3 ...
 */
export const generateUniqueDisplayName = (baseName: string, existingNodes: DagNode[]): string => {
  const usedNames = new Set(existingNodes.map(node => node.displayName));
  if (!usedNames.has(baseName)) return baseName;

  let suffix = 2;
  while (usedNames.has(`${baseName}${suffix}`)) {
    suffix++;
  }
  return `${baseName}${suffix}`;
};

const toAlphabetSuffix = (index: number): string => {
  let current = index;
  let result = '';
  while (current > 0) {
    current -= 1;
    result = String.fromCharCode(97 + (current % 26)) + result;
    current = Math.floor(current / 26);
  }
  return result;
};

export const generateUniqueInstanceName = (baseName: string, existingNodes: DagNode[]): string => {
  const sanitizedBase = sanitizeInstanceName(baseName);
  const usedNames = new Set(existingNodes.map(node => resolveInstanceName(node)));
  if (!usedNames.has(sanitizedBase)) return sanitizedBase;

  let suffix = 1;
  while (usedNames.has(`${sanitizedBase}_${toAlphabetSuffix(suffix)}`)) {
    suffix++;
  }
  return `${sanitizedBase}_${toAlphabetSuffix(suffix)}`;
};

export const createDagNode = (template: ComponentTemplate, position: { x: number; y: number }): DagNode => {
  const instanceName = sanitizeInstanceName(template.name);
  return {
    id: generateId(),
    templateId: template.id,
    templateData: template,
    refName: instanceName,
    displayName: template.displayName || template.name,
    type: template.type,
    config: { ...template.defaultConfig },
    position,
    size: { width: NODE_WIDTH, height: NODE_HEIGHT },
    status: 'pending',
    topologyLevel: 0,
    provider: template.provider || '',
    instanceType: template.instanceTypes?.[0]?.key || '',
    metadata: {
      instanceName,
      componentTypeRaw: template.type,
      configStatus: buildConfigStatus(template, template.defaultConfig || {}),
      desiredConfig: { ...template.defaultConfig },
      inputConfig: { ...template.defaultConfig },
      hasConfigUpdates: false,
    },
  };
};

export const createDagEdge = (sourceId: string, targetId: string, type: DependencyType = 'required'): DagEdge => ({
  id: `${sourceId}-${targetId}`,
  source: sourceId,
  target: targetId,
  sourcePort: `${sourceId}-out`,
  targetPort: `${targetId}-in`,
  dependencyType: type,
  mappings: [],
  lineStyle: type === 'required' ? 'solid' : 'dashed',
  validated: true,
});

/**
 * 构建节点引脚（端口）
 */
export const buildPorts = (nodeId: string, readonly = false) => ({
  groups: {
    in: {
      position: 'left',
      attrs: {
        circle: {
          r: 5,
          magnet: 'passive',
          stroke: '#DCDEE5',
          strokeWidth: 1,
          fill: '#FFFFFF',
        },
      },
    },
    out: {
      position: 'right',
      attrs: {
        circle: {
          r: 5,
          magnet: readonly ? 'passive' : true,
          stroke: '#DCDEE5',
          strokeWidth: 1,
          fill: '#FFFFFF',
        },
      },
    },
  },
  items: [
    { id: `${nodeId}-in`, group: 'in' },
    { id: `${nodeId}-out`, group: 'out' },
  ],
});

/**
 * 构建边属性
 */
export const buildEdgeAttrs = (edge: DagEdge) => {
  const isOptional = edge.dependencyType === 'optional' || edge.lineStyle === 'dashed';
  return {
    line: {
      stroke: isOptional ? '#979BA5' : '#3A84FF',
      strokeDasharray: isOptional ? '6 4' : '',
      strokeWidth: 1.5,
      targetMarker: {
        name: 'classic',
        width: 8,
        height: 7,
        fill: isOptional ? '#979BA5' : '#3A84FF',
        stroke: isOptional ? '#979BA5' : '#3A84FF',
      },
    },
  };
};
