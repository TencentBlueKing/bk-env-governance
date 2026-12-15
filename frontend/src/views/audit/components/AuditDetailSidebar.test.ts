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
import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';

import AuditDetailSidebar from './AuditDetailSidebar.vue';

vi.mock('vue-i18n', async importOriginal => {
  const actual = (await importOriginal()) as Record<string, unknown>;
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
    }),
  };
});

describe('AuditDetailSidebar', () => {
  it('renders localized action/category/result, sensitive badge, trace/request IDs and metadata', () => {
    const wrapper = mount(AuditDetailSidebar, {
      props: {
        isShow: true,
        taskStatusMap: {},
        log: {
          id: '1001',
          spaceId: 'sp-1',
          requestId: 'req-file-001',
          traceId: 'trace-file-001',
          category: 'component',
          action: 'file_upload',
          resourceType: 'component',
          resourceId: 'cmp-sbx-1',
          resourceName: 'sbx-0',
          result: 'success',
          isSensitive: true,
          operator: {
            userId: 'u-1',
            username: 'sheenwang',
            displayName: 'sheenwang',
            ipAddress: '10.0.0.1',
            userAgent: 'Mozilla/5.0',
          },
          metadata: {
            path: '/workspace/app.tar.gz',
            overwrite: true,
          },
          labels: {
            environment_id: 'env-1',
          },
        },
      },
      global: {
        stubs: {
          'bk-sideslider': { template: '<div><slot /></div>' },
          'bk-tag': { template: '<span class="bk-tag-stub"><slot /></span>' },
          'bk-button': { template: '<button><slot /></button>' },
        },
      },
    });

    const text = wrapper.text();
    expect(text).toContain('组件');
    expect(text).toContain('文件上传');
    expect(text).toContain('敏感操作');
    expect(text).toContain('成功');
    expect(text).toContain('req-file-001');
    expect(text).toContain('trace-file-001');
    expect(text).toContain('Mozilla/5.0');
    expect(text).toContain('操作上下文');
    expect(text).toContain('文件路径');
    expect(text).toContain('/workspace/app.tar.gz');
    expect(text).toContain('覆盖写入');
    expect(text).toContain('是');
  });
});
