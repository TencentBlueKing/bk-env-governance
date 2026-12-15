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

import { ref } from 'vue';

import { Message } from 'bkui-vue';
import { useI18n } from 'vue-i18n';

import {
  type ApiRecord,
  asRecord,
  canUseCreateSchema,
  computeNodeHeightForHooks,
  generateId,
  hasConfigDifference,
  hasServerId,
  NODE_WIDTH,
  normalizePendingChangeType,
  readCustomAttributesFromInstance,
  resolveInstanceName,
  resolveNodeId,
} from './helpers';
import { MAX_TOPOLOGY_NODES, resolveDeclaredConfig } from './layeredTopology';
import { clearCacheStorage } from './useDagCache';
import { validateCanvasPayload } from './validateCanvasPayload';
import { GetTemplate, ListTemplates as ListComponentTemplates } from '@/api/componentservice/api';
import { SaveCanvas } from '@/api/environmentservice/api';
import { resolveHooksFromSources } from '@/components/dag-editor/editor/lifecycleHook';
import i18n from '@/i18n';
import { loadEnvironmentInstances, loadInstanceTemplates } from '@/services/componentCatalog';
import { autoLayout } from '@/utils/dag/autoLayout';

import type { ComponentTemplate, DagEdge, DagNode, JSONSchema } from '../types';
import type { DagEditorContext } from './context';
import type { CanvasComponentSpec, CanvasDependency } from '@/api/environmentservice/types';

const getInstanceTypeLabel = (key: string): string => {
  const labels: Record<string, () => string> = {
    managed: () => i18n.global.t('托管部署'),
    imported: () => i18n.global.t('导入纳管'),
    derived: () => i18n.global.t('派生'),
  };
  return labels[key]?.() || key;
};

const toInstanceTypeEntries = (rawInstanceTypes: unknown): Array<[string, unknown]> => {
  if (!rawInstanceTypes) return [];
  if (rawInstanceTypes instanceof Map) {
    return Array.from(rawInstanceTypes.entries()) as Array<[string, unknown]>;
  }
  if (Array.isArray(rawInstanceTypes)) {
    if (rawInstanceTypes.every(item => Array.isArray(item) && item.length >= 2)) {
      return rawInstanceTypes as Array<[string, unknown]>;
    }
    return rawInstanceTypes
      .map((item: unknown) => {
        const rec = asRecord(item);
        const key = rec.key ?? rec.name ?? rec.id;
        const value = rec.value !== undefined ? rec.value : item;
        return key !== undefined && key !== null ? ([String(key), value] as [string, unknown]) : null;
      })
      .filter((entry): entry is [string, unknown] => entry !== null);
  }
  if (typeof rawInstanceTypes === 'object') {
    return Object.entries(rawInstanceTypes as ApiRecord);
  }
  return [];
};

/**
 * 将API模板映射为组件模板
 * @param tpl - API模板
 * @returns 组件模板
 */
const mapApiTemplate = (tpl: unknown): ComponentTemplate => {
  const t = asRecord(tpl);
  const inputSchema = asRecord(t.inputSchema ?? t.input_schema);
  const outputSchema = asRecord(t.outputSchema ?? t.output_schema);
  const templateId = String(t.templateId || t.template_id || t.name || '');
  const displayName = String(t.displayName || t.display_name || t.name || templateId);
  const componentType = String(
    t.componentType || t.component_type || t.name || t.templateId || t.template_id || t.category || '',
  );
  const provider = String(t.provider || t.plugin_type || '');

  const rawInstanceTypes = t.instance_types ?? t.instanceTypes ?? {};
  const instanceTypes = toInstanceTypeEntries(rawInstanceTypes).map(([key, value]) => {
    const v = asRecord(value);
    const lifecycle = asRecord(v.lifecycle);
    const createAction = asRecord(lifecycle.create);
    const updateAction = asRecord(lifecycle.update);
    const getAction = asRecord(lifecycle.get);
    const inSch = createAction.inputSchema || createAction.input_schema;
    const outSch = createAction.outputSchema || createAction.output_schema;
    const updateInSch = updateAction.inputSchema || updateAction.input_schema;
    const updateOutSch = updateAction.outputSchema || updateAction.output_schema;
    const getInSch = getAction.inputSchema || getAction.input_schema;
    const getOutSch = getAction.outputSchema || getAction.output_schema;
    return {
      key,
      templateId,
      title: String(v.title || getInstanceTypeLabel(key) || key),
      description: String(v.description || ''),
      inputSchema: typeof inSch === 'object' && inSch !== null ? (inSch as JSONSchema) : undefined,
      outputSchema: typeof outSch === 'object' && outSch !== null ? (outSch as JSONSchema) : undefined,
      updateInputSchema:
        typeof updateInSch === 'object' && updateInSch !== null ? (updateInSch as JSONSchema) : undefined,
      updateOutputSchema:
        typeof updateOutSch === 'object' && updateOutSch !== null ? (updateOutSch as JSONSchema) : undefined,
      getInputSchema: typeof getInSch === 'object' && getInSch !== null ? (getInSch as JSONSchema) : undefined,
      getOutputSchema: typeof getOutSch === 'object' && getOutSch !== null ? (getOutSch as JSONSchema) : undefined,
    };
  });

  const propsOut = asRecord(outputSchema.properties);
  const propsIn = asRecord(inputSchema.properties);
  const requiredRaw = inputSchema.required;
  const requiredList = Array.isArray(requiredRaw) ? requiredRaw.filter((x): x is string => typeof x === 'string') : [];

  return {
    id: templateId,
    name: String(t.name || ''),
    displayName,
    description: String(t.description || ''),
    type: componentType,
    category: String(t.category || ''),
    layer: typeof t.layer === 'string' ? t.layer : undefined,
    status: String(t.status || ''),
    enabled: t.enabled !== false,
    icon: String(t.icon || ''),
    provider,
    inputSchema,
    outputSchema,
    defaultConfig: {},
    outputs: Object.entries(propsOut).map(([key, value]) => {
      const val = asRecord(value);
      return {
        name: key,
        type: String(val.type || 'string'),
        description: String(val.title || key),
      };
    }),
    inputs: Object.entries(propsIn).map(([key, value]) => {
      const val = asRecord(value);
      return {
        name: key,
        type: String(val.type || 'string'),
        description: String(val.title || key),
        required: requiredList.includes(key),
      };
    }),
    instanceTypes,
  };
};

export const fetchTemplates = async (spaceId: string): Promise<ComponentTemplate[]> => {
  const response = await ListComponentTemplates({
    spaceId: spaceId,
    status: 'published',
    enabled: true,
    pageSize: 100,
  });
  return (response.templates || []).map(mapApiTemplate);
};

export const buildCanvasPayload = (
  nodes: DagNode[],
  edges: DagEdge[],
  _templateMap?: Map<string, ComponentTemplate>,
): CanvasComponentSpec[] => {
  // 回收站 remove 节点不得进入保存载荷；与 loadTopology 的 activeNodes 过滤保持一致。
  const activeNodes = nodes.filter(node => {
    const pct = normalizePendingChangeType(node.metadata?.pendingChangeType ?? node.metadata?.pending_change_type);
    return pct !== 'remove';
  });
  const activeNodeIdSet = new Set(activeNodes.map(node => node.id));
  const activeEdges = edges.filter(edge => activeNodeIdSet.has(edge.source) && activeNodeIdSet.has(edge.target));
  const activeNodeMap = new Map(activeNodes.map(node => [node.id, node]));

  return activeNodes.map(node => {
    const nodeEdges = activeEdges.filter(edge => edge.target === node.id);
    const serverId = hasServerId(node) ? resolveNodeId(node) : undefined;
    const edgeDeps: CanvasDependency[] = nodeEdges.map(edge => {
      const srcNode = activeNodeMap.get(edge.source);
      const srcServerId = srcNode && hasServerId(srcNode) ? resolveNodeId(srcNode) : undefined;
      return {
        componentId: srcServerId,
        componentRef: srcNode ? resolveInstanceName(srcNode) : '',
        isRequired: edge.dependencyType === 'required',
      };
    });
    // 画布表达不了的外部依赖（指向空间公共组件）原样保留，避免页面保存静默删除。
    const externalDeps = (node.metadata?.externalDependencies ?? []) as CanvasDependency[];
    const seenDeps = new Set(edgeDeps.map(dep => `${dep.componentId ?? ''}|${dep.componentRef ?? ''}`));
    for (const dep of externalDeps) {
      const key = `${dep.componentId ?? ''}|${dep.componentRef ?? ''}`;
      if (!key.replace('|', '') || seenDeps.has(key)) continue;
      seenDeps.add(key);
      edgeDeps.push(dep);
    }

    const hooks = node.metadata?.hooks;
    const { hooks: _dropped, ...cleanConfig } = node.config || {};
    const customAttributes = node.metadata?.customAttributes;
    return {
      componentId: serverId,
      templateId: node.templateId,
      name: resolveInstanceName(node),
      displayName: node.displayName || '',
      provider: node.provider || '',
      instanceType: node.instanceType || '',
      inputConfig: cleanConfig,
      dependencies: edgeDeps,
      ...(hooks && hooks.length > 0 ? { hooks } : {}),
      // undefined = 未编辑，省略字段；{} = 显式清空；非空 = 全量替换
      ...(customAttributes !== undefined ? { customAttributes } : {}),
    };
  });
};

/**
 * 用保存响应里的组件列表回填节点的 serverId。
 * 后端按 component_id 匹配画布节点：新建节点保存后若不回填，再次保存时仍会被当成新组件，
 * 上一次创建出来的实例则会被判为「画布中已删除」而标记待删除。
 */
export const applySavedComponentIds = (nodes: DagNode[], savedComponents: ApiRecord[] = []): DagNode[] => {
  const idByName = new Map<string, string>();
  savedComponents.forEach(component => {
    const name = String(component.name || '');
    const componentId = String(component.component_id || component.componentId || '');
    if (name && componentId) idByName.set(name, componentId);
  });
  if (idByName.size === 0) return nodes;

  return nodes.map(node => {
    if (hasServerId(node)) return node;
    const componentId = idByName.get(resolveInstanceName(node));
    if (!componentId) return node;
    return {
      ...node,
      metadata: { ...(node.metadata || {}), serverId: componentId },
    };
  });
};

interface LoadTopologyResult {
  allNodes: DagNode[];
  edges: DagEdge[];
  nodes: DagNode[];
}

export const loadTopologyFromApi = async (
  spaceId: string,
  environmentId: string,
  options?: { declaredView?: boolean; signal?: AbortSignal },
): Promise<LoadTopologyResult> => {
  // 编辑与只读模式统一采用全量翻页加载，避免超 200 实例时因截断导致保存画布误删组件。
  const rawInstances = await loadEnvironmentInstances(spaceId, environmentId, options?.signal);
  const instances = (rawInstances || []) as ApiRecord[];
  if (options?.declaredView && instances.length > MAX_TOPOLOGY_NODES) throw new Error('环境实例超过拓扑展示上限');
  const templateIds = [
    ...new Set(instances.map(inst => String(inst.template_id || inst.templateId || '')).filter(Boolean)),
  ];

  const templateMap = new Map<string, ComponentTemplate>();
  if (options?.declaredView) {
    const templates = await loadInstanceTemplates(rawInstances || [], options.signal);
    for (const [id, template] of templates) templateMap.set(id, mapApiTemplate(template));
  } else if (templateIds.length > 0) {
    const templateResponses = await Promise.all(
      templateIds.map(templateId => GetTemplate({ templateId: templateId }).catch(() => null)),
    );
    templateResponses.forEach((response, index) => {
      const template = (response as ApiRecord | null)?.template;
      if (!template) return;
      templateMap.set(templateIds[index], mapApiTemplate(template));
    });
  }

  const allNodes: DagNode[] = instances.map(instance => {
    const compId = String(instance.component_id || instance.componentId || generateId());
    const resolvedTemplateId = String(instance.template_id || instance.templateId || compId);
    const rawComponentType = String(instance.component_type || instance.componentType || '');
    const inputConfig = (instance.input_config ?? instance.inputConfig ?? {}) as Record<string, unknown>;
    const rawDesiredConfig = (instance.desired_config ?? instance.desiredConfig ?? {}) as Record<string, unknown>;
    // protobuf Struct 的 nil/空值经网关后都可能表现为 {}。空 desiredConfig 不代表用户明确
    // 清空组件参数；无有效草稿时必须回退到已部署 inputConfig，否则仅编辑 Hook 再保存画布
    // 会把组件参数当成空对象回写。hooks 独立存放在 metadata，不能混入组件 config。
    const effectiveConfig = options?.declaredView
      ? resolveDeclaredConfig(instance)
      : Object.keys(rawDesiredConfig).length > 0
        ? rawDesiredConfig
        : inputConfig;
    const { hooks: _desiredHooks, ...desiredConfig } = effectiveConfig;
    const { hooks: _inputHooks, ...componentInputConfig } = inputConfig;
    const templateData = templateMap.get(resolvedTemplateId);
    const templateInstanceTypes = templateData?.instanceTypes || [];
    const instanceTypeFromServer = String(instance.instance_type || instance.instanceType || '');
    const resolvedInstanceType = templateInstanceTypes.some(item => item.key === instanceTypeFromServer)
      ? instanceTypeFromServer
      : templateInstanceTypes[0]?.key || instanceTypeFromServer || '';
    const pendingChangeType = normalizePendingChangeType(
      instance.pending_change_type || instance.pendingChangeType || '',
    );
    const hasPendingChanges = Boolean(instance.has_pending_changes ?? instance.hasPendingChanges ?? pendingChangeType);
    const metadata = asRecord(instance.metadata);
    const retryControl = asRecord(metadata.retry_control);
    const createCommitted = Boolean(retryControl.create_committed);
    // 兼容旧服务：顶层 hooks 可能固定返回 []。无待部署草稿时，空投影不能遮蔽
    // inputConfig.hooks；有待部署草稿时则以 desiredConfig 为准（缺省即表示清空）。
    const projectedHooks = Array.isArray(instance.hooks) && instance.hooks.length > 0 ? instance.hooks : undefined;
    const hooks = hasPendingChanges
      ? resolveHooksFromSources({ hooks: projectedHooks }, rawDesiredConfig, null)
      : resolveHooksFromSources({ hooks: projectedHooks }, rawDesiredConfig, inputConfig);
    const customAttributes = readCustomAttributesFromInstance(instance);
    const policies = asRecord(instance.policies);
    return {
      id: compId,
      templateId: resolvedTemplateId,
      templateData,
      refName: String(instance.name || instance.component_ref || instance.componentRef || ''),
      displayName: String(instance.display_name || instance.displayName || instance.name || 'unnamed'),
      type: rawComponentType || templateData?.type || String(instance.category || '') || 'unknown',
      config: options?.declaredView ? { ...desiredConfig, policies } : desiredConfig,
      position: { x: 0, y: 0 },
      size: { width: NODE_WIDTH, height: computeNodeHeightForHooks(hooks.length) },
      status: (String(instance.status || '') || 'unknown') as DagNode['status'],
      topologyLevel: 0,
      provider: String(instance.provider || instance.plugin_type || templateData?.provider || ''),
      instanceType: resolvedInstanceType,
      metadata: {
        serverId: compId,
        instanceName: String(instance.name || ''),
        outputValues: asRecord(instance.output_values ?? instance.outputValues),
        templateDisplayName: templateData?.displayName || '',
        componentTypeRaw: rawComponentType,
        updatedAt: String(instance.updated_at || instance.updatedAt || ''),
        desiredConfig,
        createCommitted,
        inputConfig: componentInputConfig,
        hasConfigUpdates: hasConfigDifference(desiredConfig, componentInputConfig),
        pendingChangeType,
        hasPendingChanges,
        statusMessage: String(instance.status_message || instance.statusMessage || ''),
        hooks: hooks.length > 0 ? hooks : undefined,
        ...(Object.keys(policies).length > 0 ? { policies } : {}),
        ...(customAttributes !== undefined ? { customAttributes } : {}),
      },
    };
  });

  const activeNodes = options?.declaredView
    ? allNodes
    : allNodes.filter(node => {
        const pct = normalizePendingChangeType(node.metadata?.pendingChangeType ?? node.metadata?.pending_change_type);
        return pct !== 'remove';
      });
  const nodeIdSet = new Set(activeNodes.map(n => n.id));
  const refToNodeId = new Map<string, string>();
  activeNodes.forEach(node => {
    const instanceName = resolveInstanceName(node);
    if (instanceName) refToNodeId.set(instanceName, node.id);
  });

  const nextEdges: DagEdge[] = [];
  const edgeIdSet = new Set<string>();
  // 画布之外的依赖（公共组件）保存到节点元数据，随 payload 原样回传。
  const externalDepsByTarget = new Map<string, CanvasDependency[]>();
  const addEdge = (sourceId: string, targetId: string, required?: boolean) => {
    if (!sourceId || !targetId || sourceId === targetId) return;
    if (!nodeIdSet.has(sourceId) || !nodeIdSet.has(targetId)) return;
    const edgeId = `${sourceId}-${targetId}`;
    if (edgeIdSet.has(edgeId)) return;
    edgeIdSet.add(edgeId);
    const isRequired = required ?? true;
    nextEdges.push({
      id: edgeId,
      source: sourceId,
      target: targetId,
      dependencyType: isRequired ? 'required' : 'optional',
      mappings: [],
      lineStyle: isRequired ? 'solid' : 'dashed',
      validated: true,
    });
  };

  instances.forEach(instance => {
    const targetId = String(instance.component_id || instance.componentId || '');
    const deps = (instance.dependencies || []) as ApiRecord[];
    deps.forEach(dep => {
      const sourceRef = String(dep.component_ref || dep.componentRef || dep.ref_name || dep.refName || '');
      const sourceId = String(dep.component_id || dep.componentId || refToNodeId.get(sourceRef) || '');
      const isRequired = dep.is_required ?? dep.isRequired ?? dep.required ?? true;
      // 两端都在画布上才连线；指向环境外公共组件的依赖单独保留，不做丢弃也不做约简。
      if (sourceId && nodeIdSet.has(sourceId) && nodeIdSet.has(targetId)) {
        addEdge(sourceId, targetId, Boolean(isRequired));
        return;
      }
      const list = externalDepsByTarget.get(targetId) ?? [];
      list.push({
        componentId: String(dep.component_id || dep.componentId || ''),
        componentRef: sourceRef,
        isRequired: Boolean(isRequired),
      });
      externalDepsByTarget.set(targetId, list);
    });
  });

  externalDepsByTarget.forEach((deps, targetId) => {
    const node = allNodes.find(item => item.id === targetId);
    if (!node) return;
    node.metadata = { ...node.metadata, externalDependencies: deps };
  });

  if (options?.declaredView) return { allNodes, nodes: allNodes, edges: nextEdges };
  const layoutNodes = await autoLayout(activeNodes, nextEdges);
  const layoutNodeMap = new Map(layoutNodes.map(node => [node.id, node]));
  const resultNodes = activeNodes.map(node => {
    const layoutNode = layoutNodeMap.get(node.id);
    return layoutNode
      ? {
          ...node,
          position: layoutNode.position,
          size: layoutNode.size,
          topologyLevel: layoutNode.topologyLevel,
        }
      : node;
  });

  return { allNodes, nodes: resultNodes, edges: nextEdges };
};

export function useDagTopology(
  ctx: DagEditorContext,
  deps: {
    checkCacheState: () => void;
    cleanHistory: () => void;
    patchGraph: () => void;
    renderGraph: () => void;
    resetViewport: () => void;
  },
) {
  const { t } = useI18n();
  const loading = ref(false);
  const error = ref<null | string>(null);

  const loadTemplates = async () => {
    try {
      ctx.templates.value = await fetchTemplates(ctx.spaceId.value);
    } catch (err: unknown) {
      console.error(t('加载组件模板失败'), err);
    }
  };

  let initialLoaded = false;

  const loadTopology = async (options?: { silent?: boolean }) => {
    if (!ctx.environmentId.value) return;
    const silent = options?.silent ?? false;
    if (!silent) {
      loading.value = true;
      error.value = null;
    }
    try {
      const result: LoadTopologyResult = await loadTopologyFromApi(ctx.spaceId.value, ctx.environmentId.value);
      ctx.nodes.value = result.nodes;
      ctx.allNodes.value = result.allNodes;
      ctx.edges.value = result.edges;
      // 初始化回收站：从 allNodes 中筛选 pendingChangeType='remove' 的节点（保留 failed，避免销毁失败的存量组件隐身无法恢复）
      ctx.recycledNodes.value = result.allNodes.filter(
        node => node.metadata?.pendingChangeType === 'remove' && node.status !== 'deleting',
      );
      if (silent) {
        deps.patchGraph();
      } else {
        deps.renderGraph();
      }
      if (!silent) {
        deps.cleanHistory();
        deps.resetViewport();
        deps.checkCacheState();
      }
      ctx.version.value = Date.now();
      initialLoaded = true;
    } catch {
      if (!silent) {
        error.value = t('加载拓扑数据失败，请稍后重试');
      }
    } finally {
      if (!silent) {
        loading.value = false;
      }
    }
  };

  const reloadTopology = async () => {
    if (!ctx.environmentId.value) return;
    await loadTopology({ silent: initialLoaded });
  };

  const saveCanvas = async (): Promise<boolean> => {
    if (!ctx.environmentId.value || !ctx.spaceId.value) {
      Message({ theme: 'error', message: t('缺少环境信息，无法保存画布') });
      return false;
    }
    loading.value = true;
    try {
      const components = buildCanvasPayload(ctx.nodes.value, ctx.edges.value, ctx.templateMap.value);

      const componentSchemas = components.map(comp => {
        const templateId = comp.templateId || '';
        const instanceType = comp.instanceType || '';
        if (!templateId) return undefined;
        const tpl = ctx.templateMap.value.get(templateId);
        if (!tpl) return undefined;

        const matched = instanceType && tpl.instanceTypes?.find(it => it.key === instanceType);
        const matchedNode =
          (comp.componentId
            ? ctx.nodes.value.find(node => resolveNodeId(node) === comp.componentId || node.id === comp.componentId)
            : ctx.nodes.value.find(node => resolveInstanceName(node) === comp.name)) || null;
        const schema = canUseCreateSchema(matchedNode)
          ? (matched?.inputSchema ?? tpl.inputSchema)
          : matched?.updateInputSchema;
        return schema?.properties ? schema : undefined;
      });
      const validation = validateCanvasPayload(components, componentSchemas);

      if (!validation.valid) {
        Message({
          theme: 'error',
          delay: 8000,
          actions: [
            {
              id: 'assistant',
              disabled: true,
            },
          ],
          message: {
            overview: t('以下组件必填参数缺失'),
            suggestion: '',
            type: 'json',
            details: JSON.stringify(validation.errorMap, null, 2),
          },
        });
        return false;
      }

      const res = await SaveCanvas(
        {
          spaceId: ctx.spaceId.value,
          environmentId: ctx.environmentId.value,
          components,
        },
        { interceptorErr: false },
      );
      const notSuccessComArr = res.results.filter(result => !result.success);
      if (notSuccessComArr.length > 0) {
        Message({
          theme: 'warning',
          actions: [
            {
              id: 'assistant',
              disabled: true,
            },
          ],
          message: {
            overview: t('部分组件添加失败'),
            suggestion: '',
            type: 'json',
            details: JSON.stringify(notSuccessComArr, null, 2),
          },
        });
        return false;
      }
      const savedComponents = (res.components || []) as ApiRecord[];
      ctx.nodes.value = applySavedComponentIds(ctx.nodes.value, savedComponents);
      ctx.allNodes.value = applySavedComponentIds(ctx.allNodes.value, savedComponents);
      ctx.isDirty.value = false;
      ctx.version.value = Date.now();
      clearCacheStorage(ctx.spaceId.value, ctx.environmentId.value);
      ctx.emit('save:success');
      return true;
    } catch (err: unknown) {
      const axiosErr = err as {
        message?: string;
        response?: { data?: { error?: { message?: string }; message?: string } };
      };
      const msg =
        axiosErr?.response?.data?.error?.message ||
        axiosErr?.response?.data?.message ||
        (err instanceof Error ? err.message : '') ||
        t('保存画布失败，请稍后重试');
      Message({ theme: 'error', message: msg, delay: 8000 });
      // ctx.emit('save:conflict');
      return false;
    } finally {
      loading.value = false;
    }
  };

  return {
    loading,
    error,
    loadTemplates,
    loadTopology,
    reloadTopology,
    saveCanvas,
  };
}
