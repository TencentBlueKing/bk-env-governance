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
  formatMetadataEntries,
  getAuditActionLabel,
  getAuditActionOptions,
  getAuditActionTheme,
  getAuditCategoryLabel,
  getAuditResourceTypeLabel,
  getAuditResourceTypeOptions,
  getAuditResultLabel,
  getAuditResultTheme,
  normalizeEndOfDay,
} from './auditMeta';

const identityT = (key: string) => key;

describe('auditMeta', () => {
  it('maps webconsole and sandbox file actions with expected labels and themes', () => {
    expect(getAuditActionLabel('console_login', identityT)).toBe('终端登录');
    expect(getAuditActionTheme('console_login')).toBe('warning');
    expect(getAuditActionLabel('file_upload', identityT)).toBe('文件上传');
    expect(getAuditActionTheme('file_upload')).toBe('warning');
    expect(getAuditActionLabel('file_download', identityT)).toBe('文件下载');
    expect(getAuditActionTheme('file_download')).toBe('info');
    expect(getAuditActionLabel('unknown_action', identityT)).toBe('unknown_action');
  });

  it('includes component and file/console actions in options for both space and env pages', () => {
    const spaceActions = getAuditActionOptions(identityT, true).map(o => o.value);
    const envActions = getAuditActionOptions(identityT, false).map(o => o.value);
    expect(spaceActions).toContain('console_login');
    expect(spaceActions).toContain('file_upload');
    expect(spaceActions).toContain('file_download');
    expect(envActions).toContain('console_login');
    expect(envActions).toContain('file_upload');

    const envResourceTypes = getAuditResourceTypeOptions(identityT, false).map(o => o.value);
    expect(envResourceTypes).toEqual(['environment', 'component']);
    expect(getAuditResourceTypeLabel('component', identityT)).toBe('组件');
    expect(getAuditCategoryLabel('component', identityT)).toBe('组件');
  });

  it('maps started result and normalizes end-of-day timestamp', () => {
    expect(getAuditResultLabel('started', identityT)).toBe('已开始');
    expect(getAuditResultTheme('started')).toBe('info');

    const raw = new Date(2026, 11, 9, 0, 0, 0, 0);
    const end = normalizeEndOfDay(raw);
    expect(end.getHours()).toBe(23);
    expect(end.getMinutes()).toBe(59);
    expect(end.getSeconds()).toBe(59);
    expect(end.getMilliseconds()).toBe(999);
    // 不修改原始 Date 对象
    expect(raw.getHours()).toBe(0);
  });

  it('formats metadata entries for console login and file transfer', () => {
    const entries = formatMetadataEntries(
      {
        instance_name: 'sbx-01',
        instance_ip: '198.51.100.25',
        path: '/app/config.yaml',
        overwrite: true,
        empty: '',
      },
      identityT,
    );
    expect(entries).toEqual([
      { key: 'instance_name', label: '实例名称', value: 'sbx-01' },
      { key: 'instance_ip', label: '实例 IP', value: '198.51.100.25' },
      { key: 'path', label: '文件路径', value: '/app/config.yaml' },
      { key: 'overwrite', label: '覆盖写入', value: '是' },
    ]);
  });
});
