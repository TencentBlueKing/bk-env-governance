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

/** 凭证类型 schema 中的单个数据字段 */
export interface CredentialField {
  description: string;
  key: string;
  required: boolean;
  /** 敏感字段以密码框输入 */
  sensitive: boolean;
  title: string;
}

interface SchemaProperty {
  description?: string;
  sensitive?: boolean;
  title?: string;
}

/** 按凭证类型的 JSON Schema 解析表单字段，保持 properties 声明顺序 */
export const parseCredentialFields = (schema?: Record<string, unknown>): CredentialField[] => {
  const properties = (schema?.properties ?? {}) as Record<string, SchemaProperty>;
  const required = new Set<string>(Array.isArray(schema?.required) ? (schema.required as string[]) : []);
  return Object.entries(properties).map(([key, prop]) => ({
    key,
    title: prop?.title || key,
    description: prop?.description || '',
    required: required.has(key),
    sensitive: !!prop?.sensitive,
  }));
};

/** 组装提交给凭证服务的 data：只取 schema 内字段，去除首尾空白，丢弃空值 */
export const buildCredentialData = (
  fields: CredentialField[],
  values: Record<string, string>,
): Record<string, string> => {
  const data: Record<string, string> = {};
  for (const field of fields) {
    const value = (values[field.key] ?? '').trim();
    if (value) {
      data[field.key] = value;
    }
  }
  return data;
};
