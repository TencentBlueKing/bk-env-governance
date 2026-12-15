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
 * Permission is hereby granted, free of charge, to any person obtaining a copy of this software
 * and associated documentation files (the "Software"), to deal in the Software without restriction,
 * including without limitation the rights to use, copy, modify, merge, publish, distribute,
 * sublicense, and/or sell copies of the Software, and to permit persons to whom the Software is
 * furnished to do so, subject to the following conditions:
 *
 * The above copyright notice and this permission notice shall be included in all copies or
 * substantial portions of the Software.
 *
 * THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING
 * BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND
 * NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM,
 * DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
 * OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
 */

import i18n from '@/i18n';

const t = i18n.global.t;

/**
 * 以下三个上限与后端 internal/component/custom_attributes.go 的 CMP-VAL-014 保持一致。
 * 前端提前拦截的原因：整图保存与 UpdateInstance 被服务端拒绝时会连同本次 input 修改一起回滚，
 * 用户却看不到失败原因（画布保存失败仅提示概要）。
 */
export const MAX_ATTRIBUTE_COUNT = 20;
export const MAX_NAME_LENGTH = 64;
export const MAX_VALUE_LENGTH = 512;

/** 按 Unicode 字符（code point）计数，与后端 utf8.RuneCountInString 口径一致 */
const runeLength = (text: string): number => [...text].length;

/** 自定义属性的单行数据（名称 + 值） */
export interface AttributeRow {
  name: string;
  value: string;
}

/** 校验结果 */
export interface AttributeValidationResult {
  error?: string;
  valid: boolean;
}

/** 将 Record<string, string> 转换为编辑器行数组 */
export function recordToRows(record: null | Record<string, string> | undefined): AttributeRow[] {
  if (!record) return [];
  return Object.entries(record).map(([name, value]) => ({ name, value }));
}

/** 将编辑器行数组转换为 Record<string, string>（提交时使用），name trim、value 不 trim */
export function rowsToRecord(rows: AttributeRow[]): Record<string, string> {
  const result: Record<string, string> = {};
  for (const row of rows) {
    const trimmedName = row.name.trim();
    if (trimmedName) {
      result[trimmedName] = row.value;
    }
  }
  return result;
}

/**
 * 返回数据无自定义属性时隐藏整块（含「自定义属性」标题）。
 * 编辑态 0 条仍展示，否则无法添加第一条。
 */
export function shouldShowCustomAttributesSection(readonly: boolean, rowCount: number): boolean {
  return !readonly || rowCount > 0;
}

/**
 * 校验自定义属性列表。
 *
 * 规则：
 * - 空名 + 非空值 → 非法（必须填写属性名）
 * - 属性名（trim 后）或属性值超过长度上限 → 非法
 * - trim 后属性名重复 → 非法
 * - 有效条目数超过上限 → 非法
 * - 空名 + 空值的行视为未填写占位行，跳过校验
 * - 0 条 → 合法
 */
export function validateCustomAttributes(rows: AttributeRow[]): AttributeValidationResult {
  const seen = new Set<string>();

  for (const row of rows) {
    const trimmedName = row.name.trim();

    if (!trimmedName) {
      if (row.value !== '') {
        return { valid: false, error: t('属性名不能为空，请填写属性名或清空该行的属性值') };
      }
      continue;
    }

    if (runeLength(trimmedName) > MAX_NAME_LENGTH) {
      return {
        valid: false,
        error: t('属性名「{name}」超过 {max} 个字符', { name: trimmedName, max: MAX_NAME_LENGTH }),
      };
    }

    if (runeLength(row.value) > MAX_VALUE_LENGTH) {
      return {
        valid: false,
        error: t('属性「{name}」的值超过 {max} 个字符', { name: trimmedName, max: MAX_VALUE_LENGTH }),
      };
    }

    if (seen.has(trimmedName)) {
      return { valid: false, error: t('属性名「{name}」重复，请使用不同的名称', { name: trimmedName }) };
    }
    seen.add(trimmedName);
  }

  if (seen.size > MAX_ATTRIBUTE_COUNT) {
    return { valid: false, error: t('自定义属性最多 {max} 条', { max: MAX_ATTRIBUTE_COUNT }) };
  }

  return { valid: true };
}
