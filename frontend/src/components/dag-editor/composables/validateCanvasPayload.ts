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

import Ajv, { type ErrorObject } from 'ajv';

import i18n from '@/i18n';

import type { JSONSchema } from '../types';
import type { CanvasComponentSpec } from '@/api/environmentservice/types';

const ajv = new Ajv({ allErrors: true, verbose: true, strict: false });

export interface CanvasValidationError {
  componentIndex: number;
  componentName: string;
  field: string;
  fieldTitle: string;
  message: string;
}

export interface CanvasValidationResult {
  errorMap: Record<string, string>;
  errors: CanvasValidationError[];
  valid: boolean;
}

/**
 * 校验画布保存的请求参数
 *
 * schema 规则完全由外部传入（componentSchemas），来源于组件模板接口返回的 inputSchema。
 * 本函数不硬编码任何业务 schema，仅使用 ajv 对每个组件的 input_config 执行动态校验。
 *
 * @param components - 待保存的组件列表
 * @param componentSchemas - 按组件索引对应的 inputSchema 数组，与 components 一一对应
 * @returns 校验结果
 */
export function validateCanvasPayload(
  components: CanvasComponentSpec[],
  componentSchemas: Array<JSONSchema | undefined>,
): CanvasValidationResult {
  const allErrors: CanvasValidationError[] = [];

  components.forEach((comp, index) => {
    const componentName = comp.name || comp.displayName || `${i18n.global.t('组件')}[${index}]`;
    const schema = componentSchemas[index];

    if (!schema?.properties) return;

    const inputConfig = comp.inputConfig ?? {};
    const validate = ajv.compile(schema);
    const valid = validate(inputConfig);

    if (!valid && validate.errors?.length) {
      allErrors.push(...formatAjvErrors(validate.errors, index, componentName, schema));
    }
  });

  if (allErrors.length === 0) {
    return { valid: true, errors: [], errorMap: {} };
  }

  const errorMap: Record<string, string> = {};
  for (const err of allErrors) {
    const label = err.fieldTitle || err.field;
    const prev = errorMap[err.componentName];
    errorMap[err.componentName] = prev ? `${prev}，${label}` : label;
  }

  return { valid: false, errors: allErrors, errorMap };
}

/**
 * 将 ajv ErrorObject[] 转换为结构化的校验错误列表
 */
function formatAjvErrors(
  ajvErrors: ErrorObject[],
  componentIndex: number,
  componentName: string,
  schema: JSONSchema,
): CanvasValidationError[] {
  return ajvErrors.map(err => {
    const field = (err.instancePath || '').replace(/^\//, '').replace(/\//g, '.') || err.params?.missingProperty || '';
    const fieldTitle = (field && schema.properties?.[field]?.title) || field;

    let message = err.message || i18n.global.t('校验失败');
    if (err.keyword === 'required') {
      const missingField = err.params?.missingProperty || '';
      const missingTitle = (missingField && schema.properties?.[missingField]?.title) || missingField;
      message = i18n.global.t('缺少必填字段') + `: ${missingTitle}`;
    } else if (err.keyword === 'minLength') {
      message = i18n.global.t('字段不能为空', { field: fieldTitle });
    } else if (err.keyword === 'type') {
      message = i18n.global.t('字段类型错误', { field: fieldTitle, type: err.params?.type });
    } else if (err.keyword === 'enum') {
      message = i18n.global.t('字段值不在允许范围内', { field: fieldTitle });
    } else if (err.keyword === 'pattern') {
      message = `${fieldTitle}: ${i18n.global.t('格式不正确')}`;
    } else if (err.keyword === 'format') {
      const fmt = String(err.params?.format || '');
      const fmtLabel = fmt === 'ipv4' ? 'IPv4 地址' : fmt === 'uri' ? '合法 URL' : fmt;
      message = `${fieldTitle}: ${i18n.global.t('格式不正确')}（需为 ${fmtLabel}）`;
    } else if (err.keyword === 'minimum' || err.keyword === 'maximum') {
      message = `${fieldTitle}: ${i18n.global.t('数值超出允许范围')}`;
    }

    return { componentIndex, componentName, field, fieldTitle, message };
  });
}
