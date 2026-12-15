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
/**
 * Utilities for detecting lifecycle hook step types from task step data.
 *
 * Step key format (FastFlow stepId):
 *   - Host step:         "mysql"  (component ref)
 *   - Before hook:       "create#before#hook-abc"
 *   - After hook:        "create#after#hook-abc"
 *   - Row cleanup:       "row_cleanup#mysql"
 */

export interface HookStepParams {
  hook_event?: string;
  idempotent_skip?: boolean;
  /** Hook 稳定名称（任务 params.name） */
  name?: string;
  noop?: boolean;
  row_cleanup?: boolean;
  template_ref?: string;
}

/** 与 TaskStep 兼容的最小形状，用于推导展示用状态 */
export interface StepLikeForDisplayStatus {
  id?: string;
  outputResult?: null | Record<string, unknown>;
  status?: string;
  stepId?: string;
}

/**
 * 任务步骤的展示状态：当步骤仍为 success 且为 Hook 步骤、输出标记非必需 Hook 失败时，归为 warning（告警、不阻断）。
 * 宿主/主步骤的 output 有时会被管线带上与前一 Hook 相同的字段，仅 Hook 步骤才按 bk_hook_failed 升告警。
 * 底层存储的 status 不变，仅用于前端展示与拓扑着色。
 */
export function getEffectiveStepDisplayStatus(step: StepLikeForDisplayStatus): string {
  const raw = step.status || 'init';
  const stepKey = step.stepId || step.id;
  if (raw === 'success' && isHookStep(stepKey) && isOptionalHookFailureOutput(step.outputResult ?? null)) {
    return 'warning';
  }
  return raw;
}

/** Extracts hook-specific fields from step inputParams. */
export function getHookParams(params?: Record<string, unknown>): HookStepParams {
  const p = (params ?? {}) as HookStepParams;
  return {
    name: p.name,
    hook_event: p.hook_event,
    template_ref: p.template_ref,
    noop: p.noop,
    idempotent_skip: p.idempotent_skip,
    row_cleanup: p.row_cleanup,
  };
}

/** 非必需 Hook 失败时的 bk_hook_error 文案。 */
export function getOptionalHookFailureMessage(output?: null | Record<string, unknown>): string {
  if (!output || typeof output !== 'object') {
    return '';
  }
  const msg = output.bk_hook_error;
  return typeof msg === 'string' ? msg : '';
}

/** Returns true when the stepId indicates an after-event hook step. */
export function isAfterHookStep(stepId?: string): boolean {
  return !!stepId && stepId.includes('#after#');
}

/** Returns true when the stepId indicates a before-event hook step. */
export function isBeforeHookStep(stepId?: string): boolean {
  return !!stepId && stepId.includes('#before#');
}

/** Returns true when the stepId indicates any lifecycle hook step. */
export function isHookStep(stepId?: string): boolean {
  return isBeforeHookStep(stepId) || isAfterHookStep(stepId);
}

/**
 * Returns true when the step is an idempotent_skip delete host step.
 * Used when retrying afterDelete but the external resource was already deleted.
 */
export function isIdempotentSkipStep(params?: Record<string, unknown>): boolean {
  return !!(params as HookStepParams | undefined)?.idempotent_skip;
}

/**
 * Returns true when the step params indicate a noop host step.
 * Noop = the host component has no changes but hooks differ.
 */
export function isNoopStep(params?: Record<string, unknown>): boolean {
  return !!(params as HookStepParams | undefined)?.noop;
}

/** 输出中含 bk_hook_failed 时表示非必需 Hook 执行失败（部署未阻断）。 */
export function isOptionalHookFailureOutput(output?: null | Record<string, unknown>): boolean {
  if (!output || typeof output !== 'object') {
    return false;
  }
  return output.bk_hook_failed === true;
}

/** Returns true when the stepId indicates a row_cleanup step. */
export function isRowCleanupStep(stepId?: string): boolean {
  return !!stepId && stepId.startsWith('row_cleanup#');
}

/** Human-readable event labels for hook events. */
export const HOOK_EVENT_LABELS: Record<string, string> = {
  beforeCreate: 'Before Create',
  afterCreate: 'After Create',
  beforeUpdate: 'Before Update',
  afterUpdate: 'After Update',
  beforeDelete: 'Before Delete',
  afterDelete: 'After Delete',
};
