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
import type { AuditLog } from '@/api/auditservice/types';

export interface AuditTaskEntry {
  kind: AuditTaskKind;
  label: string;
  taskId: string;
}

export type AuditTaskKind = 'delete' | 'primary';

export function collectAuditTaskIds(logs: AuditLog[]): string[] {
  const ids = new Set<string>();
  for (const log of logs) {
    for (const entry of getAuditTaskEntries(log)) {
      ids.add(entry.taskId);
    }
  }
  return [...ids];
}

export function getAuditTaskEntries(log: AuditLog): AuditTaskEntry[] {
  const labels = log.labels || {};
  const entries: AuditTaskEntry[] = [];

  if (labels.task_id) {
    entries.push({
      kind: 'primary',
      label: '主任务',
      taskId: labels.task_id,
    });
  }

  if (labels.delete_task_id) {
    entries.push({
      kind: 'delete',
      label: '删除任务',
      taskId: labels.delete_task_id,
    });
  }

  return entries;
}

export function getPrimaryAuditTaskId(log: AuditLog): string | undefined {
  return getAuditTaskEntries(log)[0]?.taskId;
}
