import { patchSchemaStringValidatorRules } from './schemaValidatorBypass';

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
import type { JSONSchema } from '../types';
import type { LifecycleHookTemplateItem } from '@/api/environmentservice/types';

const isPlainObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value);

/**
 * 按 allowUserEditFields 将未列出的属性标为只读（空数组表示全部可编辑）。
 */
export function applyAllowUserEditFields(schema: JSONSchema, allowUserEditFields?: string[]): JSONSchema {
  if (!allowUserEditFields || allowUserEditFields.length === 0) {
    return schema;
  }
  const allowed = new Set(allowUserEditFields);
  const clone = JSON.parse(JSON.stringify(schema)) as JSONSchema;
  if (!clone.properties) {
    return clone;
  }
  for (const key of Object.keys(clone.properties)) {
    if (allowed.has(key)) {
      continue;
    }
    const p = clone.properties[key] as Record<string, unknown>;
    clone.properties[key] = { ...p, readOnly: true };
  }
  return clone;
}

const CONTEXT_EXPR_RE = /^\{\{\s*\$context\.([\w.]+)\s*\}\}$/;

/**
 * 从 Hook 模板项构建 bkui-form 可用的 JSON Schema（深拷贝 + 校验器兼容 + 只读策略）。
 */
export function buildHookInputFormSchema(
  tpl: LifecycleHookTemplateItem | null | undefined,
  injectSuggestionSchema: boolean,
): JSONSchema | null {
  const raw = coerceRecord(tpl?.inputSchema);
  if (!raw) {
    return null;
  }
  if (raw.type !== 'object' || !raw.properties || typeof raw.properties !== 'object') {
    return null;
  }
  const patched = patchSchemaStringValidatorRules(JSON.parse(JSON.stringify(raw)) as JSONSchema);
  omitHiddenProperties(patched);
  if (injectSuggestionSchema) {
    injectRootUpstreamSuggestions(patched);
  }
  return applyAllowUserEditFields(patched, tpl?.allowUserEditFields);
}

/**
 * 将已持久化的 input_config 对齐为当前模板 JSON Schema 的表单形态。
 * 例如：某字段为 type=array + items(object) 且含 key/value，而存库为 object 时，转为行列表（兼容历史数据）。
 */
export function coerceHookInputForSchema(
  schema: JSONSchema | null,
  input: Record<string, unknown>,
): Record<string, unknown> {
  if (!schema?.properties) {
    return { ...input };
  }
  const out: Record<string, unknown> = { ...input };
  for (const [propName, propSchema] of Object.entries(schema.properties)) {
    if (!isPlainObject(propSchema)) {
      continue;
    }
    const ps = propSchema as JSONSchema & Record<string, unknown>;
    if (ps.type !== 'array') {
      continue;
    }
    const items = ps.items;
    if (!isPlainObject(items)) {
      continue;
    }
    const itemProps = (items as JSONSchema).properties;
    if (!itemProps?.key || !itemProps?.value) {
      continue;
    }
    const cur = out[propName];
    if (Array.isArray(cur)) {
      continue;
    }
    if (cur && typeof cur === 'object') {
      out[propName] = Object.entries(cur as Record<string, unknown>).map(([key, value]) => ({
        key,
        value: value === undefined || value === null ? '' : String(value),
      }));
    } else if (cur === undefined || cur === null) {
      out[propName] = [];
    }
  }
  return out;
}

/**
 * 将后端 protobuf Struct 或空值规范为普通对象（axios 通常已解为 Record）。
 */
export function coerceRecord(val: unknown): null | Record<string, unknown> {
  if (!val || typeof val !== 'object' || Array.isArray(val)) {
    return null;
  }
  return val as Record<string, unknown>;
}

/**
 * 将数组 items 子树内的 {{ $context.X }} 表达式预解析为具体值。
 *
 * bkui-form 在渲染数组行（array item）时会对字段的 {{ }} 表达式调用 executeExpression，
 * 其内部无条件读取 widget 实例的 validate 属性，而数组行内的子 widget 不具备该属性，
 * 会在开发模式下持续抛出 "Property validate was accessed during render" 告警。
 * 预先把 items 内的 $context 表达式替换为真实值（无对应值则置 null 以消除表达式），
 * 既保留 suggestions 等能力，又避免渲染期表达式求值触发告警。
 * 注意：仅处理 items 子树，不触碰 remoteRows.params 等由前端自行解析的声明。
 */
export function resolveContextExpressionsInArrayItems(
  schema: JSONSchema | null,
  context: Record<string, unknown>,
): JSONSchema | null {
  if (!schema) {
    return schema;
  }
  const clone = JSON.parse(JSON.stringify(schema)) as JSONSchema;

  const resolveDeep = (node: unknown): unknown => {
    if (typeof node === 'string') {
      const match = node.match(CONTEXT_EXPR_RE);
      if (match) {
        const value = getByPath(context, match[1]);
        return value === undefined ? null : value;
      }
      return node;
    }
    if (Array.isArray(node)) {
      return node.map(resolveDeep);
    }
    if (isPlainObject(node)) {
      const out: Record<string, unknown> = {};
      for (const [key, value] of Object.entries(node)) {
        out[key] = resolveDeep(value);
      }
      return out;
    }
    return node;
  };

  const walk = (node: JSONSchema) => {
    if (node.type === 'array' && isPlainObject(node.items)) {
      node.items = resolveDeep(node.items) as JSONSchema;
    }
    if (isPlainObject(node.properties)) {
      for (const child of Object.values(node.properties)) {
        if (isPlainObject(child)) {
          walk(child as JSONSchema);
        }
      }
    }
  };

  walk(clone);
  return clone;
}

function getByPath(source: Record<string, unknown>, path: string): unknown {
  return path.split('.').reduce<unknown>((acc, key) => {
    if (acc && typeof acc === 'object') {
      return (acc as Record<string, unknown>)[key];
    }
    return undefined;
  }, source);
}

/**
 * 根级 string 且模板未声明 suggestions 时，注入与组件配置表单一致的上游变量建议（不递归改写嵌套 schema）。
 */
function injectRootUpstreamSuggestions(schema: JSONSchema): void {
  if (!schema.properties) {
    return;
  }
  for (const fieldDef of Object.values(schema.properties)) {
    if (!fieldDef || typeof fieldDef !== 'object' || Array.isArray(fieldDef)) {
      continue;
    }
    if (fieldDef.type !== 'string') {
      continue;
    }
    const fd = fieldDef as Record<string, unknown>;
    if (Array.isArray(fd.enum) && fd.enum.length > 0) {
      continue;
    }
    const uiComp = fd['ui:component'] as Record<string, unknown> | undefined;
    if (uiComp?.name) {
      continue;
    }
    if (uiComp?.suggestions || uiComp?.suggestionsLoader) {
      continue;
    }
    fd['ui:component'] = {
      ...(uiComp || {}),
      suggestions: '{{$context.upstreamSuggestions}}',
      suggestionTemplate: '{{$context.suggestionTemplate}}',
    };
  }
}

/**
 * bkui-form 1.0.3 不识别 `ui:hidden`，且会在 `ui:order` 未覆盖全部 properties 时
 * 直接中断整个对象表单渲染。隐藏字段只用于提交注入或内部数据传递，不应生成控件，
 * 因此从渲染 schema 中递归移除；modelValue 中的原值仍由 coerce/merge 保留。
 */
function omitHiddenProperties(schema: JSONSchema): void {
  if (schema.properties) {
    for (const [key, property] of Object.entries(schema.properties)) {
      if (!isPlainObject(property)) {
        continue;
      }
      if (property['ui:hidden'] === true) {
        delete schema.properties[key];
        if (Array.isArray(schema.required)) {
          schema.required = schema.required.filter(name => name !== key);
        }
        if (Array.isArray(schema['ui:order'])) {
          schema['ui:order'] = schema['ui:order'].filter(name => name !== key);
        }
        continue;
      }
      omitHiddenProperties(property as JSONSchema);
    }
  }

  if (isPlainObject(schema.items)) {
    omitHiddenProperties(schema.items as JSONSchema);
  } else if (Array.isArray(schema.items)) {
    schema.items.forEach(item => {
      if (isPlainObject(item)) {
        omitHiddenProperties(item as JSONSchema);
      }
    });
  }
}
