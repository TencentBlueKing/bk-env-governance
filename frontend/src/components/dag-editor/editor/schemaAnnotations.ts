/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */

import type { DagNode, JSONSchema } from '../types';

export interface SchemaAnnotationOptions {
  /** 同画布可作为部署载体的候选实例名列表（如 cvm / sandbox） */
  carrierCandidates?: { label: string; value: string }[];
  /** 当前节点是否已提交/部署（true 时启用 x-update: immutable 锁灰与 recreate 提示） */
  isCommitted: boolean;
  /** 是否处于只读模式 */
  isReadonly: boolean;
}

const IMMUTABLE_HINT = '已部署后不可修改';
const RECREATE_HINT = '⚠ 修改此字段将触发资源重建';

/**
 * 递归消费组件 Schema 语义注解（x-update / carrier 候选），就地增强已克隆的 JSON Schema。
 * - x-update: immutable（已提交实例）：禁用控件并补充不可修改说明
 * - x-update: recreate（已提交实例）：补充重建风险提示
 * - carrier.properties.name（编辑态且存在候选载体）：注入同画布载体下拉/输入提示
 */
export function applySchemaAnnotations(
  schema: JSONSchema,
  options: SchemaAnnotationOptions,
  parentKey = '',
): JSONSchema {
  if (!schema || typeof schema !== 'object' || !schema.properties) return schema;

  for (const [fieldName, rawFieldDef] of Object.entries(schema.properties)) {
    if (!rawFieldDef || typeof rawFieldDef !== 'object') continue;
    const fieldDef = rawFieldDef as Record<string, unknown>;
    const updateMode = fieldDef['x-update'];

    if (options.isCommitted && !options.isReadonly) {
      if (updateMode === 'immutable') {
        const uiComp = (fieldDef['ui:component'] as Record<string, unknown> | undefined) || {};
        fieldDef['ui:component'] = { ...uiComp, disabled: true };
        fieldDef.description = appendDescription(fieldDef.description, IMMUTABLE_HINT);
      } else if (updateMode === 'recreate') {
        fieldDef.description = appendDescription(fieldDef.description, RECREATE_HINT);
      }
    }

    // 应用层组件 carrier.name：通过 InputWidget suggestions 动态联动同画布 cvm/sandbox 节点（支持下拉选择与手动输入）
    if (
      parentKey === 'carrier' &&
      fieldName === 'name' &&
      !options.isReadonly &&
      !(options.isCommitted && updateMode === 'immutable')
    ) {
      const uiComp = (fieldDef['ui:component'] as Record<string, unknown> | undefined) || {};
      if (!uiComp.name && !uiComp.suggestions) {
        fieldDef['ui:component'] = {
          ...uiComp,
          suggestions: '{{$context.carrierOptions}}',
          placeholder: uiComp.placeholder || '请选择画布中的载体组件或输入组件名',
        };
      }
    }

    // 部署脚本执行顺序 deploy.sequences.*：通过 InputWidget suggestions 动态联动已添加脚本名称下拉提示
    if (
      parentKey === 'sequences' &&
      fieldDef.type === 'array' &&
      !options.isReadonly &&
      fieldDef.items &&
      typeof fieldDef.items === 'object'
    ) {
      const itemsDef = fieldDef.items as Record<string, unknown>;
      if (itemsDef.type === 'string') {
        const itemUiComp = (itemsDef['ui:component'] as Record<string, unknown> | undefined) || {};
        if (!itemUiComp.name && !itemUiComp.suggestions) {
          itemsDef['ui:component'] = {
            ...itemUiComp,
            suggestions: '{{$context.deployScriptOptions}}',
            placeholder: itemUiComp.placeholder || '请选择已添加的部署脚本名称',
          };
        }
      }
    }

    if (fieldDef.properties && typeof fieldDef.properties === 'object') {
      applySchemaAnnotations(fieldDef as unknown as JSONSchema, options, fieldName);
    }
  }

  return schema;
}

/**
 * 收集当前画布中可作为应用部署载体的候选实例名（默认匹配 cvm / sandbox 资源节点）。
 */
export function collectCarrierCandidates(
  nodes: DagNode[],
  excludeNodeId: null | string,
  allowedTypes: string[] = ['cvm', 'sandbox'],
): { label: string; value: string }[] {
  const typeSet = new Set(allowedTypes.map(item => item.toLowerCase()));
  const seen = new Set<string>();
  const result: { label: string; value: string }[] = [];

  for (const node of nodes) {
    if (node.id === excludeNodeId) continue;
    const nodeType = String(node.type || node.templateData?.type || '').toLowerCase();
    if (typeSet.size > 0 && !typeSet.has(nodeType)) continue;
    const name = String(node.metadata?.instanceName || node.refName || '').trim();
    if (!name || seen.has(name)) continue;
    seen.add(name);
    const display = node.displayName && node.displayName !== name ? `${node.displayName} (${name})` : name;
    result.push({ label: display, value: name });
  }
  return result;
}

/**
 * 从表单配置中提取 deploy.scripts 已添加的脚本名称选项（去重保序），供执行顺序下拉联动使用。
 */
export function collectDeployScriptOptions(
  formConfig: null | Record<string, unknown> | undefined,
): { label: string; value: string }[] {
  const deploy = formConfig?.deploy as Record<string, unknown> | undefined;
  const scripts = Array.isArray(deploy?.scripts) ? deploy.scripts : [];
  const seen = new Set<string>();
  const result: { label: string; value: string }[] = [];
  for (const item of scripts) {
    if (!item || typeof item !== 'object') continue;
    const rawName = (item as Record<string, unknown>).name;
    const name = typeof rawName === 'string' ? rawName.trim() : '';
    if (!name || seen.has(name)) continue;
    seen.add(name);
    result.push({ label: name, value: name });
  }
  return result;
}

/**
 * 在画布节点中按实例名查找载体节点（用于保存配置后自动生成载体依赖连线）。
 */
export function findCarrierNodeByName(
  nodes: DagNode[],
  excludeNodeId: null | string,
  carrierName: string,
  allowedTypes: string[] = ['cvm', 'sandbox'],
): DagNode | null {
  const target = carrierName.trim();
  if (!target) return null;
  const typeSet = new Set(allowedTypes.map(item => item.toLowerCase()));
  for (const node of nodes) {
    if (node.id === excludeNodeId) continue;
    const nodeType = String(node.type || node.templateData?.type || '').toLowerCase();
    if (typeSet.size > 0 && !typeSet.has(nodeType)) continue;
    const instanceName = String(node.metadata?.instanceName || node.refName || '').trim();
    if (instanceName === target) {
      return node;
    }
  }
  return null;
}

/**
 * 判断字段是否声明了 x-ref: forbid（禁止填模板变量引用表达式）。
 */
export function isRefForbidden(fieldDef: Record<string, unknown> | undefined): boolean {
  return fieldDef?.['x-ref'] === 'forbid';
}

function appendDescription(raw: unknown, note: string): string {
  const existing = typeof raw === 'string' ? raw.trim() : '';
  if (!existing) return note;
  if (existing.includes(note)) return existing;
  return `${existing}（${note}）`;
}
