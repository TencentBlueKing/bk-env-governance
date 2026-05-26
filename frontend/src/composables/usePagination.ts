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
import { reactive } from 'vue';

export interface PaginationState {
  current: number;
  pageSize: number;
  total: number;
}

export interface UsePaginationOptions {
  /** 初始页码，默认 1 */
  defaultCurrent?: number;
  /** 初始每页条数，默认 10 */
  defaultPageSize?: number;
}

/**
 * TDesign 表格分页逻辑 hook
 *
 * 封装 TDesign Table 组件的分页状态管理与 page-change 事件处理，
 * 切换 pageSize 时自动重置到第一页。
 *
 * @example
 * ```ts
 * const { pagination, handlePageChange, resetPagination } = usePagination();
 *
 * // 模板中
 * // <Table :pagination="pagination" @page-change="handlePageChange(fetchData)" />
 *
 * // 搜索/筛选时重置分页
 * const handleSearch = () => {
 *   resetPagination();
 *   fetchData();
 * };
 * ```
 */
export function usePagination(options: UsePaginationOptions = {}) {
  const { defaultCurrent = 1, defaultPageSize = 10 } = options;

  const pagination = reactive<PaginationState>({
    current: defaultCurrent,
    pageSize: defaultPageSize,
    total: 0,
  });

  /**
   * 生成 page-change 事件处理器
   * 切换 pageSize 时重置到第一页，否则更新 current，然后执行回调
   */
  const handlePageChange = (onPageChange: () => void) => (pageInfo: Omit<PaginationState, 'total'>) => {
    if (pageInfo.pageSize !== pagination.pageSize) {
      pagination.pageSize = pageInfo.pageSize;
      pagination.current = 1;
    } else {
      pagination.current = pageInfo.current;
    }
    onPageChange();
  };

  /** 重置分页到初始状态（current=1, total=0） */
  const resetPagination = () => {
    pagination.current = defaultCurrent;
  };

  return {
    pagination,
    handlePageChange,
    resetPagination,
  };
}
