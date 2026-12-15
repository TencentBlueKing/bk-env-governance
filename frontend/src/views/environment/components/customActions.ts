/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import type { ComponentInstance, ComponentTemplate, CustomAction } from '@/api/componentservice/types';

export interface CustomActionMeta {
  confirmText?: string;
  dangerous?: boolean;
  label: string;
  theme?: 'danger' | 'primary' | 'warning';
}

export interface StepScriptHostResult {
  exitCode?: number;
  ip: string;
  logTail: string;
  name?: string;
}

export interface StepScriptResult {
  configset: string;
  configsetVersion?: number;
  file: string;
  hosts: StepScriptHostResult[];
  jobLink: string;
}

const ACTION_META_MAP: Record<string, CustomActionMeta> = {
  run_script: {
    label: '执行脚本',
    theme: 'primary',
  },
  truncate: {
    label: '清档',
    dangerous: true,
    theme: 'danger',
    confirmText: '将清空该 Tcaplus 组件全部 Zone 内已生效表的数据，操作不可撤销。',
  },
  rebuild: {
    label: '重建表',
    dangerous: true,
    theme: 'danger',
    confirmText: '将按已生效表结构包对全部 Zone 删表重建，重建后等待并清档，现有表数据将丢失。',
  },
};

const ENV_KEY_PATTERN = /^[A-Z_][A-Z0-9_]{0,63}$/;
const RESERVED_ENV_KEYS = new Set([
  'PATH',
  'HOME',
  'USER',
  'SHELL',
  'PWD',
  'IFS',
  'TERM',
  'LD_PRELOAD',
  'LD_LIBRARY_PATH',
  'BASH_ENV',
  'ENV',
  'CDPATH',
]);

export function extractComponentHostIPs(row?: ComponentInstance | null): string[] {
  const instances = row?.outputValues?.instances;
  if (!Array.isArray(instances)) return [];
  const seen = new Set<string>();
  const ips: string[] = [];
  for (const item of instances) {
    if (!item || typeof item !== 'object') continue;
    const ip = String((item as Record<string, unknown>).ip || '').trim();
    if (!ip || seen.has(ip)) continue;
    seen.add(ip);
    ips.push(ip);
  }
  return ips;
}

export function getActionMeta(action: CustomAction): CustomActionMeta {
  const name = action.name || '';
  return ACTION_META_MAP[name] ?? { label: name || '--', theme: 'primary' };
}

export function getActiveActionTaskId(row: ComponentInstance): string {
  const active = row.outputValues?._active_action;
  if (!active || typeof active !== 'object') return '';
  const taskId = (active as Record<string, unknown>).task_id;
  return typeof taskId === 'string' ? taskId.trim() : '';
}

export function getComponentCustomActions(row: ComponentInstance, template?: ComponentTemplate): CustomAction[] {
  const instanceType = row.instanceType || 'managed';
  const raw = template?.instanceTypes?.[instanceType]?.lifecycle?.customActions;
  return Array.isArray(raw) ? raw.filter((item): item is CustomAction => Boolean(item?.name)) : [];
}

export function getCustomActionDisabledReason(row: ComponentInstance, action: CustomAction): string {
  const allowed = action.applicableStatus;
  if (Array.isArray(allowed) && allowed.length > 0 && !allowed.includes(row.status || '')) {
    return `仅允许在 ${allowed.join(' / ')} 状态下执行`;
  }
  const statusObj = row.outputValues?.status;
  if (statusObj && typeof statusObj === 'object') {
    const ready = Boolean((statusObj as Record<string, unknown>).ready);
    const phase = String((statusObj as Record<string, unknown>).phase || '');
    if (!ready && phase !== 'failed') {
      return '组件存在进行中的操作，请等待完成';
    }
  }
  return '';
}

export function hasActionInputSchema(action: CustomAction): boolean {
  return Boolean(action.inputSchema && Object.keys(action.inputSchema).length > 0);
}

export function isSafeHttpUrl(url?: string): boolean {
  if (!url) return false;
  return /^https?:\/\//i.test(url.trim());
}

export function parseStepScriptResult(outputResult?: Record<string, unknown>): null | StepScriptResult {
  if (!outputResult || typeof outputResult !== 'object') return null;
  const raw = outputResult._step_result;
  if (!raw || typeof raw !== 'object') return null;
  const obj = raw as Record<string, unknown>;
  const hostsRaw = Array.isArray(obj.hosts) ? obj.hosts : [];
  const hosts: StepScriptHostResult[] = hostsRaw
    .filter((item): item is Record<string, unknown> => Boolean(item && typeof item === 'object'))
    .map(item => ({
      ip: String(item.ip || '-'),
      name: typeof item.name === 'string' && item.name ? item.name : undefined,
      exitCode: item.exit_code != null && String(item.exit_code).trim() && Number.isInteger(Number(item.exit_code))
        ? Number(item.exit_code)
        : undefined,
      logTail: String(item.log_tail || ''),
    }));
  return {
    configset: String(obj.configset || ''),
    configsetVersion: obj.configset_version !== undefined ? Number(obj.configset_version) : undefined,
    file: String(obj.file || ''),
    jobLink: typeof obj.job_link === 'string' ? obj.job_link.trim() : '',
    hosts,
  };
}

export function validateEnvVarKey(key: string): string {
  if (!ENV_KEY_PATTERN.test(key)) {
    return '变量名须以大写字母或下划线开头，仅含大写字母、数字与下划线（最长 64 字符）';
  }
  if (key.startsWith('BKENV_')) {
    return '不允许使用 BKENV_ 保留前缀';
  }
  if (RESERVED_ENV_KEYS.has(key)) {
    return `不允许覆盖系统保留环境变量 ${key}`;
  }
  return '';
}
