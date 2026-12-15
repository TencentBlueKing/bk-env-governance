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
import type { SuggestionItem } from '../composables/useUpstreamHints';

export interface SchemaFormContext {
  bcsProjectCode?: string;
  bkBizId?: number;
  /** 同画布可作为部署载体的候选组件列表（供 carrier.name 下拉联动） */
  carrierOptions?: SelectOptionItem[];
  /** 当前表单已添加的部署脚本名列表（供 deploy.sequences.* 下拉联动） */
  deployScriptOptions?: SelectOptionItem[];
  environmentId: string;
  spaceId: string;
  /** 提示选项模板字符串，如 "${label} = ${desc}" */
  suggestionTemplate?: string;
  /** 上游节点变量提示列表，供 bkui-form InputWidget suggestions 引用 */
  upstreamSuggestions?: SuggestionItem[];
}

export interface SelectOptionItem {
  label: string;
  value: string;
}

export function buildSchemaFormContext(input: {
  bcsProjectCode?: string;
  bkBizId?: null | number;
  carrierOptions?: SelectOptionItem[];
  deployScriptOptions?: SelectOptionItem[];
  environmentId?: string;
  spaceId?: string;
  suggestionTemplate?: string;
  upstreamSuggestions?: SuggestionItem[];
}): SchemaFormContext {
  const context: SchemaFormContext = {
    environmentId: input.environmentId || '',
    spaceId: input.spaceId || '',
    carrierOptions: input.carrierOptions || [],
    deployScriptOptions: input.deployScriptOptions || [],
  };

  if (typeof input.bkBizId === 'number' && Number.isFinite(input.bkBizId)) {
    context.bkBizId = input.bkBizId;
  }

  if (input.bcsProjectCode) {
    context.bcsProjectCode = input.bcsProjectCode;
  }

  if (input.upstreamSuggestions && input.upstreamSuggestions.length > 0) {
    context.upstreamSuggestions = input.upstreamSuggestions;
  }

  if (input.suggestionTemplate) {
    context.suggestionTemplate = input.suggestionTemplate;
  }

  return context;
}
