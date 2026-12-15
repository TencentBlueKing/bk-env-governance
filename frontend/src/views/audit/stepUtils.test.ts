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
import { describe, expect, it } from 'vitest';

import {
  getEffectiveStepDisplayStatus,
  getHookParams,
  getOptionalHookFailureMessage,
  isOptionalHookFailureOutput,
} from './stepUtils';

describe('getHookParams', () => {
  it('读取任务 params.name，且不从 hook_id 回退', () => {
    expect(getHookParams({ name: 'notify-a', hook_event: 'afterCreate', template_ref: 'http-hook' })).toEqual({
      name: 'notify-a',
      hook_event: 'afterCreate',
      template_ref: 'http-hook',
      noop: undefined,
      idempotent_skip: undefined,
      row_cleanup: undefined,
    });
    expect(getHookParams({ hook_id: 'legacy', hook_event: 'afterCreate' }).name).toBeUndefined();
    expect(getHookParams({ hook_id: 'legacy' })).not.toHaveProperty('hook_id');
  });
});

describe('stepUtils optional hook output', () => {
  it('isOptionalHookFailureOutput detects bk_hook_failed', () => {
    expect(isOptionalHookFailureOutput({ bk_hook_failed: true })).toBe(true);
    expect(isOptionalHookFailureOutput({ bk_hook_failed: false })).toBe(false);
    expect(isOptionalHookFailureOutput({})).toBe(false);
    expect(isOptionalHookFailureOutput(undefined)).toBe(false);
  });

  it('getOptionalHookFailureMessage reads bk_hook_error', () => {
    expect(getOptionalHookFailureMessage({ bk_hook_error: 'timeout' })).toBe('timeout');
    expect(getOptionalHookFailureMessage({})).toBe('');
  });
});

describe('getEffectiveStepDisplayStatus', () => {
  it('maps success + optional hook failure to warning on hook steps only', () => {
    expect(
      getEffectiveStepDisplayStatus({
        status: 'success',
        stepId: 'create#before#hook-abc',
        outputResult: { bk_hook_failed: true, bk_hook_error: 'EOF' },
      }),
    ).toBe('warning');
  });

  it('keeps success when bk_hook_failed appears on a host step (non-hook stepId)', () => {
    expect(
      getEffectiveStepDisplayStatus({
        status: 'success',
        stepId: 'cluster_a',
        outputResult: { bk_hook_failed: true, bk_hook_error: 'EOF' },
      }),
    ).toBe('success');
  });

  it('keeps success when no bk_hook_failed', () => {
    expect(getEffectiveStepDisplayStatus({ status: 'success', outputResult: {} })).toBe('success');
    expect(getEffectiveStepDisplayStatus({ status: 'success' })).toBe('success');
  });

  it('does not warn when stepId is missing even with bk_hook_failed', () => {
    expect(getEffectiveStepDisplayStatus({ status: 'success', outputResult: { bk_hook_failed: true } })).toBe(
      'success',
    );
  });

  it('does not upgrade failed steps to warning', () => {
    expect(
      getEffectiveStepDisplayStatus({
        status: 'failed',
        stepId: 'update#after#hook-1',
        outputResult: { bk_hook_failed: true },
      }),
    ).toBe('failed');
  });
});
