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
import type { ComponentHookSpec } from '@/api/environmentservice/types';

// ========================================
// 枚举 & 常量
// ========================================

export const HOOK_EVENTS = [
  'beforeCreate',
  'afterCreate',
  'beforeUpdate',
  'afterUpdate',
  'beforeDelete',
  'afterDelete',
] as const;

export type HookEvent = (typeof HOOK_EVENTS)[number];

export const HOOK_EVENT_LABELS: Record<HookEvent, string> = {
  beforeCreate: '创建前',
  afterCreate: '创建后',
  beforeUpdate: '更新前',
  afterUpdate: '更新后',
  beforeDelete: '删除前',
  afterDelete: '删除后',
};

export type HookBadgeSeverity = 'blue' | 'gray' | 'none' | 'red' | 'yellow';

export interface HookBadgeSummary {
  count: number;
  message: string;
  severity: HookBadgeSeverity;
}

export interface HookExecutionRecord {
  errorMessage?: string;
  hookName: string;
  lastRunAt?: string;
  status: HookStatus;
}

export type HookStatus = 'failed' | 'pending' | 'running' | 'success' | 'unknown';

// ========================================
// 工具函数
// ========================================

/**
 * 按触发点分组，同组内按 orderIndex 升序排列
 */
export function groupHooksByEvent(hooks: ComponentHookSpec[]): Record<HookEvent, ComponentHookSpec[]> {
  const result: Record<HookEvent, ComponentHookSpec[]> = {
    beforeCreate: [],
    afterCreate: [],
    beforeUpdate: [],
    afterUpdate: [],
    beforeDelete: [],
    afterDelete: [],
  };

  for (const hook of hooks) {
    const event = hook.hookEvent as HookEvent;
    if (result[event]) {
      result[event].push(hook);
    }
  }

  for (const event of HOOK_EVENTS) {
    result[event].sort((a, b) => (a.orderIndex ?? 0) - (b.orderIndex ?? 0));
  }

  return result;
}

/**
 * 重新按数组下标分配 orderIndex（拖拽重排后调用）；保留既有 name。
 */
export function normalizeHookOrder(hooks: ComponentHookSpec[]): ComponentHookSpec[] {
  return hooks.map((hook, index) => ({ ...hook, orderIndex: index }));
}

/**
 * 从多个兼容来源解析 hooks：本地草稿 metadata 优先，其次 desiredConfig，最后 inputConfig。
 */
export function resolveHooksFromSources(
  metadata?: null | Record<string, unknown>,
  desiredConfig?: null | Record<string, unknown>,
  inputConfig?: null | Record<string, unknown>,
): ComponentHookSpec[] {
  const sources = [metadata, desiredConfig, inputConfig];
  for (const source of sources) {
    const hooks = source?.hooks;
    if (Array.isArray(hooks)) {
      return hooks.map(hook => normalizeHookSpec(hook as ComponentHookSpec | Record<string, unknown>));
    }
  }
  return [];
}

/**
 * 计算节点徽章汇总信息
 * 优先级：red > yellow > blue > gray
 */
export function summarizeHookBadge(
  hooks: ComponentHookSpec[],
  statuses?: Record<string, HookStatus>,
  componentStatus?: string,
): HookBadgeSummary {
  const count = hooks.length;

  if (count === 0) {
    return { count: 0, severity: 'none', message: '' };
  }

  // deleted_with_hook_failure → red + afterDelete 失败提示
  if (componentStatus === 'deleted_with_hook_failure') {
    return { count, severity: 'red', message: 'afterDelete Hook 失败，组件已删除' };
  }

  if (!statuses || Object.keys(statuses).length === 0) {
    return { count, severity: 'gray', message: `已配置 ${count} 个 Hook` };
  }

  // 必需失败 → red（最高优先级）
  const requiredFailed = hooks.filter(h => {
    const status = statuses[h.name ?? ''];
    return h.required && status === 'failed';
  });
  if (requiredFailed.length > 0) {
    const names = requiredFailed.map(h => h.displayName || h.name || 'Hook').join(', ');
    return { count, severity: 'red', message: `Hook ${names} 失败` };
  }

  // 非必需失败 → yellow
  const nonRequiredFailed = hooks.filter(h => {
    const status = statuses[h.name ?? ''];
    return !h.required && status === 'failed';
  });
  if (nonRequiredFailed.length > 0) {
    return { count, severity: 'yellow', message: `${nonRequiredFailed.length} 个非必需 Hook 失败` };
  }

  // 有 running → blue
  const running = hooks.filter(h => {
    const status = statuses[h.name ?? ''];
    return status === 'running';
  });
  if (running.length > 0) {
    const names = running.map(h => h.displayName || h.name || 'Hook').join(', ');
    return { count, severity: 'blue', message: `Hook 执行中：${names}` };
  }

  return { count, severity: 'gray', message: `已配置 ${count} 个 Hook` };
}

/**
 * 规范化 Hook 为契约 camelCase 模型。
 * 仅接受 `name`；旧 `hookId`/`hook_id` 不得填充 name，也不保留在结果中。
 */
function normalizeHookSpec(raw: ComponentHookSpec | Record<string, unknown>): ComponentHookSpec {
  const r = raw as Record<string, unknown>;
  return {
    name: typeof r.name === 'string' ? r.name : undefined,
    hookEvent: (r.hookEvent ?? r.hook_event) as string | undefined,
    orderIndex: (r.orderIndex ?? r.order_index) as number | undefined,
    templateRef: (r.templateRef ?? r.template_ref) as string | undefined,
    templateVersion: (r.templateVersion ?? r.template_version) as string | undefined,
    displayName: (r.displayName ?? r.display_name) as string | undefined,
    inputConfig: (r.inputConfig ?? r.input_config) as Record<string, unknown> | undefined,
    required: r.required as boolean | undefined,
    timeoutSeconds: (r.timeoutSeconds ?? r.timeout_seconds) as number | undefined,
    retryCount: (r.retryCount ?? r.retry_count) as number | undefined,
  };
}

/** Hook 不再支持早期 .self.* 语法，统一使用组件模板语法 */
const DEPRECATED_SELF_REFERENCE_PATTERN = /\.self(?:\.|$)/;

/**
 * 生成新的临时 Hook 稳定名称（前端草稿用，仅创建时调用一次）。
 * 符合 `^[a-z0-9][a-z0-9._-]{0,63}$`。
 */
export function generateHookName(): string {
  return `hook-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
}

/**
 * @deprecated Hook 语法已统一为组件模板语法，保留旧函数名兼容现有调用。
 */
export function validateBeforeCreateBindings(inputConfig: Record<string, unknown>): string[] {
  return validateHookTemplateBindings(inputConfig);
}

/**
 * 校验 Hook 输入中的模板语法。
 */
export function validateHookTemplateBindings(inputConfig: Record<string, unknown>): string[] {
  const json = JSON.stringify(inputConfig);
  const errors: string[] = [];

  if (DEPRECATED_SELF_REFERENCE_PATTERN.test(json)) {
    errors.push('Hook 模板语法请使用 {{ .组件名.变量名 }}，例如 {{ .cluster.cluster_id }}；');
  }

  return errors;
}
