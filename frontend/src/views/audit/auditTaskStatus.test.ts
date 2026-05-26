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

import { collectAuditTaskIds, getAuditTaskEntries, getPrimaryAuditTaskId } from './auditTaskStatus';

import type { AuditLog } from '@/api/auditservice/types';

describe('auditTaskStatus', () => {
  it('returns both primary and delete task entries in stable order', () => {
    const log: AuditLog = {
      labels: {
        task_id: 'task-sync-1',
        delete_task_id: 'task-delete-1',
      },
    };

    expect(getAuditTaskEntries(log)).toEqual([
      { kind: 'primary', label: '主任务', taskId: 'task-sync-1' },
      { kind: 'delete', label: '删除任务', taskId: 'task-delete-1' },
    ]);
  });

  it('falls back to delete task when primary task is absent', () => {
    const log: AuditLog = {
      labels: {
        delete_task_id: 'task-delete-1',
      },
    };

    expect(getPrimaryAuditTaskId(log)).toBe('task-delete-1');
  });

  it('collects unique task ids from both task labels', () => {
    const logs: AuditLog[] = [
      {
        labels: {
          task_id: 'task-sync-1',
          delete_task_id: 'task-delete-1',
        },
      },
      {
        labels: {
          delete_task_id: 'task-delete-1',
        },
      },
      {
        labels: {
          task_id: 'task-sync-2',
        },
      },
    ];

    expect(collectAuditTaskIds(logs)).toEqual(['task-sync-1', 'task-delete-1', 'task-sync-2']);
  });
});
