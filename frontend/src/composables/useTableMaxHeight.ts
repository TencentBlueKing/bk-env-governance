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
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue';
import type { Ref } from 'vue';

import { useResizeObserver } from '@vueuse/core';

export interface UseTableMaxHeightOptions {
  /** 表格是否带分页器，默认 true */
  hasPagination?: boolean;
  /** 额外减去的像素（间距/border 等） */
  offset?: number;
}

/** TDesign Table 表头默认高度（small 模式） */
const DEFAULT_HEADER_HEIGHT = 40;
/** TDesign Table 分页器默认高度 */
const DEFAULT_PAGINATION_HEIGHT = 56;
/** 最小表格体高度，防止极端情况 */
const MIN_TABLE_BODY_HEIGHT = 100;

/**
 * 动态计算 TDesign Table 的 max-height，实现表格内部滚动。
 *
 * 用法：
 * ```html
 * <div ref="tableWrapperRef" class="flex-1 min-h-0">
 *   <Table :max-height="maxHeight" ... />
 * </div>
 * ```
 *
 * ```ts
 * const tableWrapperRef = ref<HTMLElement>();
 * const { maxHeight } = useTableMaxHeight(tableWrapperRef);
 * ```
 */
export function useTableMaxHeight(containerRef: Ref<HTMLElement | undefined>, options: UseTableMaxHeightOptions = {}) {
  const { hasPagination = true, offset = 0 } = options;

  const maxHeight = ref<number | undefined>(undefined);

  /** 测量 TDesign Table 内部各部分高度 */
  const measureTableParts = (container: HTMLElement) => {
    const table = container.querySelector('.t-table') as HTMLElement | null;
    if (!table) return null;

    const header = table.querySelector('.t-table__header') as HTMLElement | null;
    const pagination = table.querySelector('.t-table__pagination-wrap') as HTMLElement | null;

    return {
      headerHeight: header?.offsetHeight ?? DEFAULT_HEADER_HEIGHT,
      paginationHeight: hasPagination ? (pagination?.offsetHeight ?? DEFAULT_PAGINATION_HEIGHT) : 0,
    };
  };

  /** 根据容器高度计算 Table max-height */
  const calculate = async () => {
    const container = containerRef.value;
    if (!container) return;

    await nextTick();

    const containerHeight = container.clientHeight;
    if (containerHeight <= 0) return;

    const parts = measureTableParts(container);
    const paginationH = parts?.paginationHeight ?? (hasPagination ? DEFAULT_PAGINATION_HEIGHT : 0);

    const result = containerHeight - paginationH - offset;

    maxHeight.value = result >= MIN_TABLE_BODY_HEIGHT ? result : undefined;
  };

  // 用 ResizeObserver 监听容器尺寸变化
  useResizeObserver(containerRef, () => {
    calculate();
  });

  // 初次挂载后计算
  const stopWatch = watch(
    () => containerRef.value,
    el => {
      if (el) {
        calculate();
      }
    },
    { immediate: true },
  );

  onBeforeUnmount(() => {
    stopWatch();
  });

  return {
    maxHeight: computed(() => maxHeight.value),
  };
}
