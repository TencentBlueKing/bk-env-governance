/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import { describe, expect, it } from 'vitest';

import {
  extractComponentHostIPs,
  getActionMeta,
  getActiveActionTaskId,
  getComponentCustomActions,
  getCustomActionDisabledReason,
  hasActionInputSchema,
  isSafeHttpUrl,
  parseStepScriptResult,
  validateEnvVarKey,
} from './customActions';

import type { ComponentInstance, ComponentTemplate } from '@/api/componentservice/types';

describe('customActions helpers', () => {
  const tpl: ComponentTemplate = {
    templateId: 'tpl-1',
    instanceTypes: {
      managed: {
        lifecycle: {
          customActions: [
            {
              name: 'run_script',
              description: '执行配置集脚本',
              applicableStatus: ['running'],
              inputSchema: { type: 'object', required: ['configset', 'file'] },
            },
          ],
        },
      },
    },
  };

  it('extracts custom actions for component instanceType', () => {
    const row: ComponentInstance = { componentId: 'cmp-1', instanceType: 'managed' };
    const actions = getComponentCustomActions(row, tpl);
    expect(actions).toHaveLength(1);
    expect(actions[0].name).toBe('run_script');
    expect(hasActionInputSchema(actions[0])).toBe(true);
    expect(getActionMeta(actions[0]).label).toBe('执行脚本');
  });

  it('validates applicableStatus and output status.ready', () => {
    const action = { name: 'truncate', applicableStatus: ['running'] };
    expect(getCustomActionDisabledReason({ status: 'deploying' }, action)).toContain('running');
    expect(
      getCustomActionDisabledReason(
        { status: 'running', outputValues: { status: { ready: false, phase: 'awaiting' } } },
        action,
      ),
    ).toContain('进行中');
    expect(
      getCustomActionDisabledReason(
        { status: 'running', outputValues: { status: { ready: false, phase: 'failed' } } },
        action,
      ),
    ).toBe('');
    expect(
      getCustomActionDisabledReason(
        { status: 'running', outputValues: { instances: [{ ip: '10.0.0.1' }] } },
        { name: 'run_script', applicableStatus: ['running'] },
      ),
    ).toBe('');
  });

  it('extracts active action task id and host IPs', () => {
    const row: ComponentInstance = {
      outputValues: {
        _active_action: { task_id: 'task-99' },
        instances: [{ ip: '10.0.0.1' }, { ip: '10.0.0.2' }, { ip: '10.0.0.1' }],
      },
    };
    expect(getActiveActionTaskId(row)).toBe('task-99');
    expect(extractComponentHostIPs(row)).toEqual(['10.0.0.1', '10.0.0.2']);
  });

  it('validates env var keys and safe URLs', () => {
    expect(validateEnvVarKey('DRY_RUN')).toBe('');
    expect(validateEnvVarKey('BKENV_APP_NAME')).toContain('BKENV_');
    expect(validateEnvVarKey('PATH')).toContain('保留');
    expect(validateEnvVarKey('bad-key')).toContain('大写字母');

    expect(isSafeHttpUrl('https://job.example.com/123')).toBe(true);
    expect(isSafeHttpUrl('http://job.internal/1')).toBe(true);
    expect(isSafeHttpUrl('javascript:alert(1)')).toBe(false);
  });

  it('parses _step_result cleanly', () => {
    const parsed = parseStepScriptResult({
      _step_result: {
        configset: 'game-ops',
        configset_version: 3,
        file: 'reload.sh',
        job_link: 'https://job.example.com/1',
        hosts: [{ ip: '10.0.0.1', exit_code: 0, log_tail: 'ok' }],
      },
    });
    expect(parsed).toEqual({
      configset: 'game-ops',
      configsetVersion: 3,
      file: 'reload.sh',
      jobLink: 'https://job.example.com/1',
      hosts: [{ ip: '10.0.0.1', name: undefined, exitCode: 0, logTail: 'ok' }],
    });
  });

  it('只提取脚本展示字段，保留缺失的退出码', () => {
    expect(parseStepScriptResult({ password: 'secret' })).toBeNull();
    const result = parseStepScriptResult({
      _step_result: { token: 'secret', hosts: [{ ip: 'host', password: 'secret' }] },
    });
    expect(result?.hosts).toEqual([{ ip: 'host', logTail: '', name: undefined, exitCode: undefined }]);
    expect(JSON.stringify(result)).not.toContain('secret');
  });
});
