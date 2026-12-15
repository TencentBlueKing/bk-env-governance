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
import { computed, inject, onBeforeUnmount, onMounted, ref } from 'vue';

import type { DagNode } from '../types';
import type { Cell } from '@antv/x6';

/** 拓扑节点挂在 X6 Cell 上的渲染数据，下划线字段为只读拓扑的交互状态 */
export type TopologyCellData = DagNode & { _dimmed?: boolean; _matchCount?: number; _selected?: boolean };

/** 读取 x6-vue-shape 注入的 Cell 数据，并在 change:data 时刷新 */
export function useTopologyCell() {
  const getNode = inject<() => Cell>('getNode');
  const version = ref(0);
  const cell = computed(() => getNode?.());
  const data = computed(() => {
    void version.value;
    return (cell.value?.getData() || {}) as TopologyCellData;
  });
  const changed = () => {
    version.value++;
  };
  onMounted(() => cell.value?.on('change:data', changed));
  onBeforeUnmount(() => cell.value?.off('change:data', changed));
  return { data };
}
