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

import { hasConfigDifference } from '../composables/helpers';
import { type AttributeRow, rowsToRecord } from './customAttributesValidator';

import type { DagNode, JSONSchema } from '../types';
import type { ComponentHookSpec } from '@/api/environmentservice/types';

const deepCloneRecord = <T>(value: T): T => {
  if (value === undefined || value === null) return value;
  return JSON.parse(JSON.stringify(value)) as T;
};

const isValueEqual = (left: unknown, right: unknown): boolean =>
  !hasConfigDifference({ value: left }, { value: right });

/**
 * 判断配置抽屉提交是否相对原节点产生了真实变更，避免“未改任何内容点保存”触发误标更新与冗余接口调用。
 */
export function hasNodeSubmissionChanges(params: {
  nextConfig: Record<string, unknown>;
  nextCustomAttributes: Record<string, string> | undefined;
  nextDisplayName: string;
  nextHooks: ComponentHookSpec[];
  nextInstanceType: string;
  nextName: string;
  nextProvider: string;
  nextTemplateId: string;
  originalHooks: ComponentHookSpec[];
  originalNode: DagNode;
  prevName: string;
}): boolean {
  const {
    nextConfig,
    nextCustomAttributes,
    nextDisplayName,
    nextHooks,
    nextInstanceType,
    nextName,
    nextProvider,
    nextTemplateId,
    originalHooks,
    originalNode,
    prevName,
  } = params;

  if (nextName !== prevName) return true;
  if (nextDisplayName !== (originalNode.displayName || '')) return true;
  if (nextProvider !== (originalNode.provider || '')) return true;
  if (nextInstanceType !== (originalNode.instanceType || '')) return true;
  if (nextTemplateId !== originalNode.templateId) return true;
  if (hasConfigDifference(nextConfig, originalNode.config || {})) return true;

  const prevAttrs = originalNode.metadata?.customAttributes;
  if (prevAttrs === undefined && nextCustomAttributes !== undefined) return true;
  if (prevAttrs !== undefined && nextCustomAttributes === undefined) return true;
  if (
    prevAttrs !== undefined &&
    nextCustomAttributes !== undefined &&
    hasConfigDifference(prevAttrs, nextCustomAttributes)
  ) {
    return true;
  }

  if (!isValueEqual(originalHooks, nextHooks)) return true;

  return false;
}

const isPlainObject = (val: unknown): val is Record<string, unknown> =>
  typeof val === 'object' && val !== null && !Array.isArray(val);

const isSchemaEmptyOrDefault = (value: unknown, fieldSchema: JSONSchema | undefined): boolean => {
  if (value === undefined || value === null || value === '') return true;
  if (fieldSchema && Object.prototype.hasOwnProperty.call(fieldSchema, 'default') && value === fieldSchema.default) {
    return true;
  }
  if (isPlainObject(value)) {
    const entries = Object.entries(value);
    if (entries.length === 0) return true;
    const props = (fieldSchema?.properties || {}) as Record<string, JSONSchema>;
    return entries.every(([k, v]) => isSchemaEmptyOrDefault(v, props[k]));
  }
  return false;
};

/**
 * 合并表单提交的输入参数：
 * - 新建节点：按当前 schema 过滤提交字段，并清理非必填空字符串与全空/仅默认值的隐藏子对象；
 * - 已部署存量节点：保留原节点中不在 updateInputSchema 内的只读/创建期字段（如 zone_range），
 *   并跳过 BkSchemaForm 初始化自动注入但用户未编辑且原配置本不存在的幽灵默认值字段。
 */
export function mergeSubmittedFormConfig(params: {
  initialRenderedConfig: Record<string, unknown>;
  isNewNode: boolean;
  originalConfig: Record<string, unknown>;
  schema: JSONSchema | null;
  submittedConfig: Record<string, unknown>;
}): Record<string, unknown> {
  const { initialRenderedConfig, isNewNode, originalConfig, schema, submittedConfig } = params;
  const allowedKeys = new Set(Object.keys(schema?.properties || {}));

  if (isNewNode) {
    if (allowedKeys.size === 0) return deepCloneRecord(submittedConfig);
    const filtered = deepCloneRecord(
      Object.fromEntries(Object.entries(submittedConfig).filter(([key]) => allowedKeys.has(key))),
    );
    return pruneEmptyOptionalSchemaValues(filtered, schema);
  }

  if (allowedKeys.size === 0) {
    return deepCloneRecord(originalConfig);
  }

  const merged: Record<string, unknown> = deepCloneRecord(originalConfig);
  for (const key of allowedKeys) {
    const hasOriginal = Object.prototype.hasOwnProperty.call(originalConfig, key);
    const hasSubmitted = Object.prototype.hasOwnProperty.call(submittedConfig, key);
    const submittedValue = submittedConfig[key];
    const baselineValue = initialRenderedConfig[key];

    if (!isValueEqual(submittedValue, baselineValue)) {
      if (hasSubmitted && submittedValue !== undefined) {
        merged[key] = deepCloneRecord(submittedValue);
      } else {
        delete merged[key];
      }
      continue;
    }

    // 用户未改动该字段：原配置有则保持原值，原配置没有则丢弃 BkSchemaForm 自动注入的默认空值
    if (!hasOriginal) {
      delete merged[key];
    }
  }

  return pruneEmptyOptionalSchemaValues(merged, schema);
}

/**
 * 递归清理表单框架（bkui-form）为可选/条件隐藏字段自动初始化的空值：
 * - 非 required 且值为空字符串（""）或 null/undefined 的字段；
 * - 非 required 且所有子属性均为空或等于 schema default 的子对象（如 binary_app 中隐藏的 bkrepo/host/cfs）。
 */
export function pruneEmptyOptionalSchemaValues(
  config: Record<string, unknown>,
  schema: JSONSchema | null | undefined,
): Record<string, unknown> {
  if (!schema?.properties || !isPlainObject(config)) return config;

  const requiredSet = new Set(Array.isArray(schema.required) ? schema.required : []);
  const props = schema.properties as Record<string, JSONSchema>;
  const result: Record<string, unknown> = {};

  for (const [key, rawVal] of Object.entries(config)) {
    const fieldSchema = props[key];
    const isRequired = requiredSet.has(key);

    if (!fieldSchema) {
      result[key] = rawVal;
      continue;
    }

    if (isPlainObject(rawVal) && fieldSchema.properties) {
      const prunedChild = pruneEmptyOptionalSchemaValues(rawVal, fieldSchema);
      if (!isRequired && isSchemaEmptyOrDefault(prunedChild, fieldSchema)) {
        continue;
      }
      result[key] = prunedChild;
      continue;
    }

    if (!isRequired && (rawVal === '' || rawVal === null || rawVal === undefined)) {
      continue;
    }

    result[key] = rawVal;
  }

  return result;
}

/**
 * 解析提交时的自定义属性：
 * 原节点未返回/未编辑过自定义属性（undefined）且用户本次也未添加任何属性行时，
 * 保持 undefined 而非返回 {}，避免 UpdateInstance / SaveCanvas 将其视为显式清空。
 */
export function resolveSubmittedCustomAttributes(
  originalCustomAttributes: Record<string, string> | undefined,
  rows: AttributeRow[],
): Record<string, string> | undefined {
  const nextRecord = rowsToRecord(rows);
  if (originalCustomAttributes === undefined && Object.keys(nextRecord).length === 0) {
    return undefined;
  }
  return nextRecord;
}
