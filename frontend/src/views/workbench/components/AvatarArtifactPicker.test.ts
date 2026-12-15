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
import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import AvatarArtifactPicker from './AvatarArtifactPicker.vue';

import type { ArtifactBindings, AvatarManifest } from '../release';

const { get } = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('@/api/saas-client', () => ({ saasClient: { get } }));
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));

const config: ArtifactBindings = {
  bkrepo: { credentialId: 'credential', project: 'proj', repo: 'repo', bkBizId: 639 },
};
function render(cfg: ArtifactBindings | null) {
  return mount(AvatarArtifactPicker, {
    props: { config: cfg, spaceId: 'test' },
    global: {
      stubs: {
        BkButton: true,
        BkSelect: {
          props: ['modelValue'],
          emits: ['update:modelValue'],
          template: `<select :value="modelValue" @change="$emit('update:modelValue', $event.target.value)"><option value=""/><slot/></select>`,
        },
        BkOption: { props: ['value', 'label'], template: '<option :value="value">{{ label }}</option>' },
        RouterLink: { template: '<a><slot/></a>' },
      },
    },
  });
}

describe('Avatar 制品选择', () => {
  beforeEach(() => {
    get.mockReset();
  });

  it('尚未配置 BKRepo 时提供凭证和绑定入口，不请求制品', () => {
    const wrapper = render(null);
    expect(wrapper.text()).toContain('凭证管理');
    expect(wrapper.text()).toContain('空间设置');
    expect(get).not.toHaveBeenCalled();
  });

  it('翻页加载分支，切换后忽略上一分支的延迟响应，仅提交当前版本清单', async () => {
    let finishOld!: (result: { data: Partial<AvatarManifest> }) => void;
    get.mockImplementation(async (path: string, { params }) => {
      if (path.endsWith('/branches'))
        return { data: { pageSize: 1, total: 2, nodes: [{ name: params.pageNumber === 1 ? 'old' : 'new' }] } };
      if (path.endsWith('/versions')) return { data: { pageSize: 1, total: 1, nodes: [{ name: 'v1' }] } };
      if (params.branch === 'old')
        return new Promise(resolve => {
          finishOld = resolve;
        });
      return {
        data: {
          branch: 'new',
          version: 'v1',
          bk_biz_id: 639,
          git_commit: 'git1',
          remark: '修正配置',
          image: { url: 'registry/game:v1' },
        },
      };
    });
    const wrapper = render(config);
    await flushPromises();
    const [branches, versions] = wrapper.findAll('select');
    expect(branches.text()).toContain('new');
    await branches.setValue('old');
    await flushPromises();
    await versions.setValue('v1');
    await flushPromises();
    await branches.setValue('new');
    await flushPromises();
    await versions.setValue('v1');
    await flushPromises();
    finishOld({ data: { branch: 'old', version: 'v1' } });
    await flushPromises();
    expect(wrapper.text()).toContain('/packages/639/new/v1/manifest.json');
    expect(wrapper.text()).toContain('registry/game:v1');
    expect(wrapper.text()).toContain('git1');
    expect(wrapper.emitted('selected')?.at(-1)).toEqual([expect.objectContaining({ branch: 'new', version: 'v1' })]);
  });
});
