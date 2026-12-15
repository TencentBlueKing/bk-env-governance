import type { ReleaseExtension } from './release';
/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import type { ComponentInstance } from '@/api/componentservice/types';
import type { Environment } from '@/api/environmentservice/types';

export interface WorkbenchDrawerPayload {
  action?: 'reload' | 'restart' | 'start' | 'stop';
  env?: WorkbenchEnvRow;
  hostIndex?: 'all' | number;
  type: WorkbenchDrawerType;
}

export type WorkbenchDrawerType =
  | 'clear'
  | 'console'
  | 'create'
  | 'destroy'
  | 'edit'
  | 'edit-zone-range'
  | 'files'
  | 'process'
  | 'rebuild'
  | 'rebuild-env'
  | 'release'
  | 'resize'
  | 'script';

export interface WorkbenchEnvRow {
  activeTaskId: string;
  appId: number;
  build: string;
  components: ComponentInstance[];
  cpu: number;
  env: Environment;
  gameComponent?: ComponentInstance;
  hasGameApp: boolean;
  hasSandbox: boolean;
  hasTcaplus: boolean;
  health: WorkbenchHealthStatus;
  hosts: WorkbenchHost[];
  id: string;
  memory: number;
  name: string;
  operated: string;
  owner: string;
  packageSource: string;
  releaseStatus: string;
  releaseSyncError: string;
  releaseTarget: string;
  releaseTaskId: string;
  sandboxComponent?: ComponentInstance;
  schemaPath: string;
  setId: number;
  specLabel: string;
  tableCount: number;
  tags: string[];
  tcaplusComponent?: ComponentInstance;
  updated: string;
  version: string;
  zone: string;
}

export type WorkbenchHealthStatus = '执行中' | '运行中' | '进程异常';

export interface WorkbenchHost {
  agentStatus?: string;
  bad: boolean;
  /** 仅真实沙箱实例设置此字段，name 为插件上报的实例名。 */
  fileComponentId?: string;
  ip: string;
  name: string;
  status: string;
}

export function releaseStatusLabel(status: string) {
  const labels: Record<string, string> = {
    pending: '待执行',
    running: '执行中',
    paused: '已暂停',
    succeeded: '成功',
    failed: '失败',
    cancelled: '已取消',
  };
  return labels[status] || status;
}

export const PROC_ACTIONS: Record<'reload' | 'restart' | 'start' | 'stop', { desc: string; label: string }> = {
  reload: { label: '重载', desc: '重新加载配置，不中断连接' },
  restart: { label: '重启', desc: '停止后重新拉起进程' },
  stop: { label: '停止', desc: '停服，游戏进程不再对外服务' },
  start: { label: '启动', desc: '拉起已停止的游戏进程' },
};

export function buildWorkbenchEnvRow(
  env: Environment,
  components: ComponentInstance[],
  ext?: ReleaseExtension,
): WorkbenchEnvRow {
  const envId = env.environmentId || env.id || '';

  // 按强类型 componentType 精确识别环境内组件角色，避免基于名称的脆弱字符串匹配
  const gameComp = components.find(c => normalizeComponentType(c) === 'binary_app');
  const tcaplusComp = components.find(c => normalizeComponentType(c) === 'tcaplus');
  const computeComps = components.filter(c => {
    const t = normalizeComponentType(c);
    return t === 'sandbox' || t === 'cvm';
  });
  const sandboxComp = computeComps.find(c => normalizeComponentType(c) === 'sandbox');

  const hosts = extractHosts(env.name || envId, computeComps);

  // 读取 sandbox/cvm 真实 inputConfig.spec（如 { cpu: 4, memory: "8Gi" }），缺失不伪造默认值
  const sandboxInput = asRecord((sandboxComp ?? computeComps[0])?.inputConfig);
  const sandboxSpec = asRecord(sandboxInput?.spec);
  const cpu = readNum(sandboxSpec, 'cpu', 'cores') || readNum(sandboxInput, 'cpu', 'cores');
  const memory = parseMemoryGiB(
    sandboxSpec?.memory ?? sandboxInput?.memory ?? sandboxInput?.memoryGiB ?? sandboxInput?.mem,
  );
  const specLabel = formatSpecLabel(cpu, memory);

  // 读取 tcaplus 真实 outputValues / inputConfig
  const tcInput = asRecord(tcaplusComp?.inputConfig);
  const tcOut = asRecord(tcaplusComp?.outputValues);
  const appId = readNum(tcOut, 'app_id', 'appId') || readNum(tcInput, 'app_id', 'appId');
  const setId = readNum(tcOut, 'set_id', 'setId') || readNum(tcInput, 'set_id', 'setId');
  const zone = readStr(tcOut, 'zone_id', 'zoneId') || readStr(tcInput, 'zone_id', 'zoneId') || '-';

  const tablesState = Array.isArray(tcOut?.tables_state) ? tcOut.tables_state : [];
  const schemaResolved = asRecord(tcOut?.schema_resolved);
  const resolvedTables = Array.isArray(schemaResolved?.tables) ? schemaResolved.tables : [];
  const tableCount = tablesState.length || resolvedTables.length || readNum(tcOut, 'table_count', 'tableCount');
  const schemaPath = readStr(schemaResolved, 'full_path', 'fullPath');

  // 读取 binary_app 与 tcaplus.schema_source 的版本及制品来源
  const gameInput = asRecord(gameComp?.inputConfig);
  const gamePkg = asRecord(gameInput?.package);
  const gameOut = asRecord(gameComp?.outputValues);
  const tcSchemaSource = asRecord(tcInput?.schema_source);

  const packageSource = readStr(gameOut, 'package_source') || readStr(gamePkg, 'source');
  const lastKnownBranch =
    readStr(tcSchemaSource, 'branch') ||
    readStr(gameOut, 'package_version') ||
    readStr(gamePkg, 'version') ||
    readStr(env.labels as Record<string, unknown> | undefined, 'versionLine', 'version') ||
    '-';
  const version = ext?.currentVerLine || (ext?.releaseStatus ? '-' : lastKnownBranch);
  const build =
    ext?.currentBuild ||
    (ext?.releaseStatus ? '-' : readStr(gameOut, 'package_version') || readStr(gamePkg, 'version') || '-');

  const envStatus = String(env.status || '').toLowerCase();
  const isBusy =
    ['creating', 'deploying', 'deleting', 'updating'].includes(envStatus) ||
    ['pending', 'running', 'paused'].includes(ext?.releaseStatus || '');
  const isAbnormal =
    ['failed', 'error', 'partial_running', 'degraded'].includes(envStatus) ||
    hosts.some(h => h.bad) ||
    components.some(c => ['failed', 'degraded'].includes(String(c.status || '').toLowerCase()));
  const health: WorkbenchHealthStatus = isBusy ? '执行中' : isAbnormal ? '进程异常' : '运行中';

  const tags: string[] = [];
  if (ext?.tags?.length) {
    tags.push(...ext.tags);
  } else if (env.labels) {
    Object.entries(env.labels).forEach(([k, v]) => {
      if (k !== 'type' && v && tags.length < 3) tags.push(`${v}`);
    });
  }

  return {
    id: envId,
    name: env.displayName || env.name || envId,
    env,
    components,
    gameComponent: gameComp,
    tcaplusComponent: tcaplusComp,
    sandboxComponent: sandboxComp,
    hasGameApp: Boolean(gameComp),
    hasSandbox: computeComps.length > 0,
    hasTcaplus: Boolean(tcaplusComp),
    owner: env.createdBy || '-',
    version,
    build,
    packageSource,
    releaseTarget: ext?.targetBranch && ext.targetVersion ? `${ext.targetBranch} / ${ext.targetVersion}` : '',
    releaseStatus: ext?.releaseStatus || '',
    releaseSyncError: ext?.releaseSyncError || '',
    releaseTaskId: ext?.releaseTaskId || '',
    schemaPath,
    appId,
    setId,
    zone,
    tableCount,
    cpu,
    memory,
    specLabel,
    hosts,
    tags,
    health,
    activeTaskId: ext?.lastTaskId || '',
    updated: env.updatedAt || env.createdAt || '-',
    operated: ext?.updatedAt || env.updatedAt || env.createdAt || '-',
  };
}

export function normalizeComponentType(comp: ComponentInstance): string {
  const raw = String(comp.componentType || '')
    .trim()
    .toLowerCase();
  if (raw === 'binary-app') return 'binary_app';
  if (raw) return raw;
  // 仅当历史数据缺失 componentType 时回退 templateId 精确词段
  const tid = String(comp.templateId || '')
    .trim()
    .toLowerCase();
  if (tid.includes('binary-app') || tid.includes('binary_app')) return 'binary_app';
  if (tid.includes('tcaplus')) return 'tcaplus';
  if (tid.includes('sandbox')) return 'sandbox';
  if (tid.includes('cvm')) return 'cvm';
  return '';
}

function asRecord(val: unknown): Record<string, unknown> | undefined {
  if (val && typeof val === 'object' && !Array.isArray(val)) {
    return val as Record<string, unknown>;
  }
  return undefined;
}

function extractHosts(envLabel: string, computeComps: ComponentInstance[]): WorkbenchHost[] {
  const hosts: WorkbenchHost[] = [];
  const seenIps = new Set<string>();

  for (const comp of computeComps) {
    const out = asRecord(comp.outputValues);
    if (!out) continue;

    // 优先读取 sandbox/cvm 插件标准输出字段 hosts，兼容 instances
    const rawList = Array.isArray(out.hosts) ? out.hosts : Array.isArray(out.instances) ? out.instances : [];
    rawList.forEach((item, idx) => {
      const rec = asRecord(item);
      if (!rec) return;
      const ip = readStr(rec, 'ip', 'private_ip', 'privateIp', 'hostIp');
      if (!ip || seenIps.has(ip)) return;
      seenIps.add(ip);
      const instanceName = readStr(rec, 'name');
      const name = instanceName || readStr(rec, 'hostname', 'instanceName') || `${comp.name || envLabel}-${idx + 1}`;
      const status = readStr(rec, 'status', 'phase') || comp.status || 'running';
      const lowerStatus = status.toLowerCase();
      const readyFlag = typeof rec.ready === 'boolean' ? rec.ready : undefined;
      const agentStatus = readStr(rec, 'agent_status', 'agentStatus');
      const isBad =
        ['failed', 'error', 'unhealthy', 'stopped', 'crashloopbackoff'].includes(lowerStatus) ||
        readyFlag === false ||
        agentStatus === 'failed';
      hosts.push({
        name,
        fileComponentId: instanceName && normalizeComponentType(comp) === 'sandbox' ? comp.componentId : undefined,
        ip,
        bad: isBad,
        status,
        agentStatus: agentStatus || undefined,
      });
    });

    // 回退读取 ips 数组
    if (Array.isArray(out.ips)) {
      (out.ips as unknown[]).forEach((rawIp, idx) => {
        const ip = String(rawIp || '').trim();
        if (!ip || seenIps.has(ip)) return;
        seenIps.add(ip);
        hosts.push({
          name: `${comp.name || envLabel}-${idx + 1}`,
          ip,
          bad: comp.status === 'failed' || comp.status === 'degraded',
          status: comp.status || 'running',
        });
      });
    }

    // 回退读取单 IP 字段（如 cvm 单实例）
    const singleIp = readStr(out, 'private_ip', 'ip');
    if (singleIp && !seenIps.has(singleIp)) {
      seenIps.add(singleIp);
      hosts.push({
        name: comp.displayName || comp.name || envLabel,
        ip: singleIp,
        bad: comp.status === 'failed' || comp.status === 'degraded',
        status: comp.status || 'running',
      });
    }
  }

  return hosts;
}

function formatSpecLabel(cpu: number, memory: number): string {
  if (cpu > 0 && memory > 0) return `${cpu}C ${memory}G`;
  if (cpu > 0) return `${cpu}C`;
  if (memory > 0) return `${memory}G`;
  return '';
}

function parseMemoryGiB(val: unknown): number {
  if (typeof val === 'number' && Number.isFinite(val)) return val;
  if (typeof val !== 'string') return 0;
  const trimmed = val.trim();
  if (!trimmed) return 0;
  const match = /^(\d+(?:\.\d+)?)\s*(gi|gib|g|mi|mib|m)?$/i.exec(trimmed);
  if (!match) return 0;
  const num = Number(match[1]);
  const unit = (match[2] || 'gi').toLowerCase();
  if (unit === 'mi' || unit === 'mib' || unit === 'm') {
    return Math.round((num / 1024) * 10) / 10;
  }
  return num;
}

function readNum(obj: Record<string, unknown> | undefined, ...keys: string[]): number {
  if (!obj) return 0;
  for (const key of keys) {
    const v = obj[key];
    if (typeof v === 'number' && Number.isFinite(v)) return v;
    if (typeof v === 'string' && v.trim() !== '' && Number.isFinite(Number(v))) return Number(v);
  }
  return 0;
}

function readStr(obj: Record<string, unknown> | undefined, ...keys: string[]): string {
  if (!obj) return '';
  for (const key of keys) {
    const v = obj[key];
    if (typeof v === 'string' && v.trim() !== '') return v.trim();
    if (typeof v === 'number' && Number.isFinite(v)) return String(v);
  }
  return '';
}
