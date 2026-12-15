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

const TEMPLATE_EXPR_START = '{{';
const TEMPLATE_EXPR_END = '}}';
const TEMPLATE_PLACEHOLDER_PATTERN = /\{\{[\s\S]*\}\}/;

const isPlainObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value);

const isTemplateValidatorExpression = (validator: string) => {
  const trimmed = validator.trim();
  return trimmed.startsWith(TEMPLATE_EXPR_START) && trimmed.endsWith(TEMPLATE_EXPR_END);
};

const extractTemplateExpressionBody = (validator: string) => {
  const trimmed = validator.trim();
  return trimmed.slice(TEMPLATE_EXPR_START.length, trimmed.length - TEMPLATE_EXPR_END.length).trim();
};

const REGEX_TEST_SUFFIX = '.test($self.value)';
const EMPTY_VALUE_PREFIX = '!$self.value || ';
const VALUE_LENGTH_PREFIX = '$self.value.length <= ';

const parseRegexLiteral = (expression: string) => {
  if (!expression.startsWith('/')) return null;

  let escaped = false;
  for (let index = 1; index < expression.length; index += 1) {
    const char = expression[index];
    if (escaped) {
      escaped = false;
      continue;
    }

    if (char === '\\') {
      escaped = true;
      continue;
    }

    if (char !== '/') continue;

    const pattern = expression.slice(1, index);
    const remaining = expression.slice(index + 1);
    const suffixIndex = remaining.indexOf(REGEX_TEST_SUFFIX);
    if (suffixIndex < 0) return null;

    const flags = remaining.slice(0, suffixIndex);
    if (!/^[a-z]*$/.test(flags)) return null;
    if (remaining.slice(suffixIndex) !== REGEX_TEST_SUFFIX) return null;

    return { pattern, flags };
  }

  return null;
};

const shouldBypassTemplateValidation = (value: unknown) =>
  typeof value === 'string' && TEMPLATE_PLACEHOLDER_PATTERN.test(value);

const getInstanceValue = (instance: unknown) => {
  if (isPlainObject(instance) && 'value' in instance) {
    return instance.value;
  }
  return instance;
};

// 仅重写仓库内已使用的受控 validator 子集，转换成等价的运行时 validator，保留原 message 与交互体验。
const parseTemplateValidatorConstraint = (validator: string) => {
  let body = extractTemplateExpressionBody(validator);
  let allowEmptyValue = false;
  let maxLength: null | number = null;

  if (body.startsWith(EMPTY_VALUE_PREFIX)) {
    allowEmptyValue = true;
    body = body.slice(EMPTY_VALUE_PREFIX.length).trim();
  }

  if (body.startsWith(VALUE_LENGTH_PREFIX)) {
    const lengthMatch = body.match(/^\$self\.value\.length <= (\d+)\s*&&\s*/);
    if (!lengthMatch) return null;

    maxLength = Number(lengthMatch[1]);
    body = body.slice(lengthMatch[0].length).trim();
  }

  const regexLiteral = parseRegexLiteral(body);
  if (!regexLiteral) return null;

  if (regexLiteral.flags) return null;

  const compiled = new RegExp(regexLiteral.pattern);

  return {
    validator: (instance: unknown) => {
      const value = getInstanceValue(instance);
      if (value === undefined || value === null) return allowEmptyValue;
      const normalized = String(value);

      if (!normalized) return allowEmptyValue;
      if (shouldBypassTemplateValidation(normalized)) return true;
      if (maxLength !== null && normalized.length > maxLength) return false;

      return compiled.test(normalized);
    },
  };
};

const patchRules = (node: JSONSchema) => {
  if (node.type !== 'string') return;

  const rules = node['ui:rules'];
  if (!Array.isArray(rules)) return;

  const nextRules = rules.filter(rule => {
    if (!isPlainObject(rule)) return true;

    const validator = rule.validator;
    if (typeof validator !== 'string' || !isTemplateValidatorExpression(validator)) return true;

    const constraint = parseTemplateValidatorConstraint(validator);
    if (!constraint) return true;

    rule.validator = constraint.validator;
    return true;
  });

  node['ui:rules'] = nextRules;
};

const patchArrayItemIndexTitle = (node: JSONSchema) => {
  // 默认隐藏数组下标标题（bkui-form 会把 path 末段 0/1/2 当成 label）；仅 showIndex: true 时保留。
  if (node.type !== 'array' || node.showIndex === true) return;

  const patchItem = (item: unknown) => {
    if (!isPlainObject(item)) return;

    const itemSchema = item as JSONSchema;
    const uiProps = itemSchema['ui:props'];
    itemSchema['ui:props'] = {
      ...(isPlainObject(uiProps) ? uiProps : {}),
      showTitle: false,
    };
  };

  const arrayItems = node.items;
  if (Array.isArray(arrayItems)) {
    arrayItems.forEach(patchItem);
  } else {
    patchItem(arrayItems);
  }
};

const walkSchema = (node: JSONSchema) => {
  patchRules(node);
  patchArrayItemIndexTitle(node);

  if (node.properties) {
    Object.values(node.properties).forEach(child => {
      if (isPlainObject(child)) walkSchema(child as JSONSchema);
    });
  }

  const arrayItems = node.items;
  if (Array.isArray(arrayItems)) {
    arrayItems.forEach(item => {
      if (isPlainObject(item)) walkSchema(item as JSONSchema);
    });
  } else if (isPlainObject(arrayItems)) {
    walkSchema(arrayItems as JSONSchema);
  }

  const additionalProperties = node.additionalProperties;
  if (isPlainObject(additionalProperties)) {
    walkSchema(additionalProperties as JSONSchema);
  }

  (['allOf', 'anyOf', 'oneOf'] as const).forEach(key => {
    const candidates = node[key];
    if (!Array.isArray(candidates)) return;
    candidates.forEach(item => {
      if (isPlainObject(item)) walkSchema(item as JSONSchema);
    });
  });
};

export const patchSchemaStringValidatorRules = (schema: JSONSchema): JSONSchema => {
  const cloned = JSON.parse(JSON.stringify(schema)) as JSONSchema;
  walkSchema(cloned);
  return cloned;
};

export const patchSchemaForSchemaForm = patchSchemaStringValidatorRules;
