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
/** 空间列表展示方式：表格为默认视图，卡片为可选视图 */
export type SpaceListViewMode = 'card' | 'table';

export const DEFAULT_SPACE_LIST_VIEW_MODE: SpaceListViewMode = 'table';
export const SPACE_LIST_VIEW_STORAGE_KEY = 'bkenv:home:space-list-view';

type ViewModeStorage = Pick<Storage, 'getItem' | 'setItem'>;

const resolveStorage = (storage?: ViewModeStorage): undefined | ViewModeStorage => {
  if (storage) return storage;
  try {
    return typeof window === 'undefined' ? undefined : window.localStorage;
  } catch {
    // 浏览器禁用存储时访问 localStorage 会抛错
    return undefined;
  }
};

export function isSpaceListViewMode(value: unknown): value is SpaceListViewMode {
  return value === 'card' || value === 'table';
}

/** 读取用户上次选择的视图；无记录、非法值或存储不可用时回落到表格视图 */
export function loadSpaceListViewMode(storage?: ViewModeStorage): SpaceListViewMode {
  try {
    const value = resolveStorage(storage)?.getItem(SPACE_LIST_VIEW_STORAGE_KEY);
    return isSpaceListViewMode(value) ? value : DEFAULT_SPACE_LIST_VIEW_MODE;
  } catch {
    return DEFAULT_SPACE_LIST_VIEW_MODE;
  }
}

/** 记住视图偏好；存储不可用时静默降级，仅影响下次进入页面时的默认视图 */
export function saveSpaceListViewMode(mode: SpaceListViewMode, storage?: ViewModeStorage): void {
  try {
    resolveStorage(storage)?.setItem(SPACE_LIST_VIEW_STORAGE_KEY, mode);
  } catch {
    // 忽略存储写入失败
  }
}
