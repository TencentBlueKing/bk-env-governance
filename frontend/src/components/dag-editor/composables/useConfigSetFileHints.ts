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
import { type Ref, ref, watch } from 'vue';

import { GetConfigSet, ListConfigSets } from '@/api/configsetservice/api';

import type { ConfigSetFile } from '@/api/environmentservice/types';

const PAGE_SIZE = 20;

export function useConfigSetFileHints(spaceId: Ref<string>, enabled: Ref<boolean>) {
  const page = ref(1);
  const total = ref(0);
  const configSets = ref<string[]>([]);
  const configSet = ref('');
  const files = ref<ConfigSetFile[]>([]);
  const loading = ref(false);

  watch([spaceId, enabled], () => {
    page.value = 1;
    total.value = 0;
  });

  watch(
    [spaceId, enabled, page],
    async ([space, active, currentPage], _, onCleanup) => {
      let current = true;
      onCleanup(() => {
        current = false;
      });
      configSet.value = '';
      configSets.value = [];
      if (!space || !active) return;
      try {
        const list = await ListConfigSets({ spaceId: space, page: currentPage, pageSize: PAGE_SIZE });
        if (current) {
          configSets.value = (list.configSets || []).flatMap(item => (item.name ? [item.name] : []));
          total.value = Number(list.total || 0);
        }
      } catch {
        // 请求错误由统一客户端提示。
      }
    },
    { immediate: true },
  );

  watch([spaceId, enabled, configSet], async ([space, active, name], _, onCleanup) => {
    let current = true;
    onCleanup(() => {
      current = false;
    });
    files.value = [];
    loading.value = false;
    if (!space || !active || !name) return;
    loading.value = true;
    try {
      const detail = await GetConfigSet({ spaceId: space, name });
      if (current) files.value = detail.configSet?.files || [];
    } catch {
      // 请求错误由统一客户端提示。
    } finally {
      if (current) loading.value = false;
    }
  });
  return { page, pageSize: PAGE_SIZE, total, configSets, configSet, files, loading };
}
