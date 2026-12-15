/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import { describe, expect, it } from 'vitest';

import { buildWorkbenchEnvRow } from './types';

describe('buildWorkbenchEnvRow', () => {
  it('只有上报真实实例名的沙箱可以浏览文件', () => {
    const row = buildWorkbenchEnvRow({}, [
      { componentType: 'cvm', componentId: 'cvm', outputValues: { hosts: [{ ip: '192.0.2.1', name: 'host' }] } },
      {
        componentType: 'sandbox',
        componentId: 'sb',
        outputValues: { hosts: [{ ip: '192.0.2.2', name: 'sandbox-a' }], ips: ['192.0.2.3'] },
      },
    ]);
    expect(row.hosts.map(host => host.fileComponentId)).toEqual([undefined, 'sb', undefined]);
  });
  it('发布失败时展示上次生效构建与本次目标，避免把部分更新显示为成功', () => {
    const row = buildWorkbenchEnvRow({}, [{ componentType: 'binary_app', outputValues: { package_version: 'v2' } }], {
      spaceId: 'space',
      envId: 'env',
      packId: 'pack',
      bizEnvKey: 'game',
      tags: [],
      updatedAt: '',
      updatedBy: '',
      currentVerLine: 'main',
      currentBuild: 'v1',
      targetBranch: 'next',
      targetVersion: 'v2',
      releaseStatus: 'failed',
      releaseSyncError: '发布任务状态暂未同步，请刷新或查看任务详情',
      releaseTaskId: 'release-42',
      lastTaskId: 'ops-43',
    });
    expect(row.version).toBe('main');
    expect(row.build).toBe('v1');
    expect(row.releaseTarget).toBe('next / v2');
    expect(row.releaseStatus).toBe('failed');
    expect(row.releaseSyncError).toBe('发布任务状态暂未同步，请刷新或查看任务详情');
    expect(row.releaseTaskId).toBe('release-42');
  });
  it('按 componentType 精确识别 sandbox / tcaplus / binary_app 并解析真实 hosts 与 inputConfig', () => {
    const row = buildWorkbenchEnvRow(
      {
        environmentId: 'env-qz-017',
        name: 'env-qz-017',
        displayName: '轻舟测试服 A',
        status: 'running',
        createdBy: 'sheenwang',
      },
      [
        {
          componentId: 'comp-sb',
          name: '测试机器组',
          componentType: 'sandbox',
          status: 'running',
          inputConfig: {
            replicas: 2,
            spec: { cpu: 8, memory: '16Gi' },
          },
          outputValues: {
            hosts: [
              { name: 'qz-017-1', ip: '192.0.2.17', status: 'Running', ready: true, agent_status: 'installed' },
              { name: 'qz-017-2', ip: '192.0.2.18', status: 'Running', ready: false, agent_status: 'failed' },
            ],
          },
        },
        {
          componentId: 'comp-tc',
          name: '主区表',
          componentType: 'tcaplus',
          status: 'running',
          inputConfig: {
            schema_source: { branch: 'feature_ciyuan' },
          },
          outputValues: {
            app_id: 2001,
            set_id: 3001,
            zone_id: 2017,
            tables_state: [{ table_name: 'player' }, { table_name: 'guild' }],
            schema_resolved: {
              full_path: '/tcaplus/639/feature_ciyuan/20261204-a1b2/tcaplus-schema.tgz',
            },
          },
        },
        {
          componentId: 'comp-app',
          name: '业务主服',
          componentType: 'binary_app',
          status: 'running',
          inputConfig: {
            package: { source: 'bkrepo', version: '20261204-a1b2' },
          },
          outputValues: {
            package_source: 'bkrepo',
            package_version: '20261204-a1b2',
          },
        },
      ],
      {
        spaceId: 'space-qz',
        envId: 'env-qz-017',
        packId: 'scene-game-sandbox',
        bizEnvKey: '轻舟测试服 A',
        currentVerLine: 'feature_ciyuan',
        lastTaskId: 'task-88',
        tags: ['版本验证'],
        updatedAt: '2026-12-04T10:00:00Z',
        updatedBy: 'sheenwang',
      },
    );

    expect(row.name).toBe('轻舟测试服 A');
    expect(row.hasSandbox).toBe(true);
    expect(row.hasTcaplus).toBe(true);
    expect(row.hasGameApp).toBe(true);
    expect(row.hosts).toHaveLength(2);
    expect(row.hosts[0].ip).toBe('192.0.2.17');
    expect(row.hosts[0].bad).toBe(false);
    expect(row.hosts[1].bad).toBe(true);
    expect(row.health).toBe('进程异常');
    expect(row.cpu).toBe(8);
    expect(row.memory).toBe(16);
    expect(row.specLabel).toBe('8C 16G');
    expect(row.appId).toBe(2001);
    expect(row.setId).toBe(3001);
    expect(row.zone).toBe('2017');
    expect(row.tableCount).toBe(2);
    expect(row.schemaPath).toBe('/tcaplus/639/feature_ciyuan/20261204-a1b2/tcaplus-schema.tgz');
    expect(row.version).toBe('feature_ciyuan');
    expect(row.build).toBe('20261204-a1b2');
    expect(row.packageSource).toBe('bkrepo');
    expect(row.tags).toEqual(['版本验证']);
  });

  it('仅有沙箱组件且无 spec/tcaplus/binary_app 时正确展示主机且不伪造规格', () => {
    const row = buildWorkbenchEnvRow(
      {
        environmentId: 'env-sb-only',
        name: 'env-sb-only',
        status: 'running',
        createdBy: 'alice',
      },
      [
        {
          componentId: 'comp-sb-1',
          name: 'my-box',
          componentType: 'sandbox',
          status: 'running',
          outputValues: {
            ips: ['10.0.0.5'],
          },
        },
      ],
    );

    expect(row.hasSandbox).toBe(true);
    expect(row.hasTcaplus).toBe(false);
    expect(row.hasGameApp).toBe(false);
    expect(row.hosts).toHaveLength(1);
    expect(row.hosts[0].ip).toBe('10.0.0.5');
    expect(row.specLabel).toBe('');
    expect(row.zone).toBe('-');
    expect(row.version).toBe('-');
    expect(row.build).toBe('-');
  });
});
