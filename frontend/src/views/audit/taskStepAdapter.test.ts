/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import { describe, expect, it } from 'vitest';

import { mapStepsToDag } from './taskStepAdapter';

import type { TaskStep } from '@/api/taskservice/types';

describe('mapStepsToDag', () => {
  it('resolves edges when dependencies use component_ref / instance_id, not display name', async () => {
    const steps: TaskStep[] = [
      {
        id: '1',
        stepId: 'before-hook',
        name: 'deletea-update-hook-hook-abc',
        sequence: 1,
        level: 1,
        action: 'update',
        status: 'failed',
        inputParams: {
          component_ref: 'before-hook',
          instance_id: 'before-hook',
          dependencies: ['cluster'],
        },
      },
      {
        id: '2',
        stepId: 'namespace',
        name: 'Kubernetes 命名空间',
        sequence: 2,
        level: 1,
        action: 'update',
        status: 'init',
        inputParams: {
          component_ref: 'namespace',
          instance_id: 'namespace',
          dependencies: ['cluster'],
        },
      },
      {
        id: '3',
        stepId: 'after-hook',
        name: 'deletea-update-hook-hook-def',
        sequence: 3,
        level: 2,
        action: 'update',
        status: 'init',
        inputParams: {
          component_ref: 'after-hook',
          instance_id: 'after-hook',
          dependencies: ['namespace'],
        },
      },
      {
        id: '4',
        stepId: 'cluster',
        name: 'BCS 集群',
        sequence: 0,
        level: 0,
        action: 'get',
        status: 'success',
        inputParams: {
          component_ref: 'cluster',
          instance_id: 'cluster',
          dependencies: null,
        },
      },
    ];

    const { edges } = await mapStepsToDag(steps);

    const edgePairs = edges.map(e => [e.source, e.target]).sort((a, b) => a[0].localeCompare(b[0]));

    expect(edgePairs).toEqual(
      expect.arrayContaining([
        ['cluster', 'before-hook'],
        ['cluster', 'namespace'],
        ['namespace', 'after-hook'],
      ]),
    );
    expect(edges).toHaveLength(3);
  });

  it('still resolves edges when dependencies use legacy display name only', async () => {
    const steps: TaskStep[] = [
      {
        id: '1',
        stepId: 'step-b',
        name: 'Step B',
        inputParams: { dependencies: ['Step A'] },
      },
      {
        id: '2',
        stepId: 'step-a',
        name: 'Step A',
        inputParams: {},
      },
    ];

    const { edges } = await mapStepsToDag(steps);
    expect(edges).toHaveLength(1);
    expect(edges[0]).toMatchObject({ source: 'step-a', target: 'step-b' });
  });

  it('maps optional hook failure + success to deployed DagNode status', async () => {
    const steps: TaskStep[] = [
      {
        id: 'h1',
        stepId: 'update#before#hook-1',
        name: 'hook-step',
        status: 'success',
        outputResult: { bk_hook_failed: true },
      },
    ];
    const { nodes } = await mapStepsToDag(steps);
    expect(nodes[0]?.status).toBe('deployed');
  });
});
