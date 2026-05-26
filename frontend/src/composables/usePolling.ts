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
import { onBeforeUnmount, ref, watch } from 'vue';
import type { Ref, WatchSource } from 'vue';

export interface UsePollingOptions {
  /**
   * 可选的激活条件。当提供时，仅在值为 true 时轮询，false 时自动暂停。
   * 典型用法：传入 `computed(() => activeTab.value === 'components')` 实现按 tab 切换启停。
   */
  enabled?: Ref<boolean> | WatchSource<boolean>;
  /** 是否在创建时立即执行一次，默认 false */
  immediate?: boolean;
  /** 轮询间隔（毫秒），默认 10000 */
  interval?: number;
}

export interface UsePollingReturn {
  /** 当前是否正在轮询 */
  isPolling: Ref<boolean>;
  /** 手动暂停轮询 */
  pause: () => void;
  /** 手动恢复轮询（会立即执行一次） */
  resume: () => void;
}

/**
 * 通用轮询 composable。
 *
 * @example
 * ```ts
 * // 基础用法
 * usePolling(fetchComponents, { interval: 15000 });
 *
 * // 按 tab 条件轮询
 * usePolling(fetchComponents, {
 *   interval: 10000,
 *   enabled: computed(() => activeTab.value === 'components'),
 * });
 * ```
 */
export function usePolling(fn: () => Promise<unknown> | unknown, options: UsePollingOptions = {}): UsePollingReturn {
  const { interval = 10000, immediate = false, enabled } = options;

  const isPolling = ref(false);
  let timerId: null | ReturnType<typeof setTimeout> = null;
  let stopped = false; // 组件卸载后永久停止
  let isPending = false; // fn() 是否正在执行中，防止并发调用

  const clearTimer = () => {
    if (timerId !== null) {
      clearTimeout(timerId);
      timerId = null;
    }
  };

  /** 执行 fn，同一时刻只允许一个在执行 */
  const executeFn = async () => {
    if (isPending) return;
    isPending = true;
    try {
      await fn();
    } catch (e) {
      console.error('[usePolling] Error:', e);
    } finally {
      isPending = false;
    }
  };

  const schedule = () => {
    clearTimer();
    if (stopped || !isPolling.value) return;
    timerId = setTimeout(() => {
      if (stopped || !isPolling.value) return;
      executeFn().then(() => {
        schedule();
      });
    }, interval);
  };

  const start = async () => {
    if (stopped) return;
    isPolling.value = true;
    if (!isPending) {
      await executeFn();
    }
    schedule();
  };

  const pause = () => {
    isPolling.value = false;
    clearTimer();
  };

  const resume = () => {
    if (stopped) return;
    if (isPolling.value) return; // 已在运行
    start();
  };

  // 页面可见性：切换到后台时暂停，回到前台时恢复
  let pausedByVisibility = false;
  const handleVisibilityChange = () => {
    if (document.hidden) {
      if (isPolling.value) {
        pausedByVisibility = true;
        clearTimer(); // 仅停计时器，不改 isPolling（保留恢复意图）
      }
    } else if (pausedByVisibility) {
      pausedByVisibility = false;
      if (isPolling.value) {
        schedule(); // 恢复调度
      }
    }
  };
  document.addEventListener('visibilitychange', handleVisibilityChange);

  // 如果提供了 enabled 条件，watch 它来自动启停
  if (enabled !== undefined) {
    watch(
      typeof enabled === 'function' ? (enabled as WatchSource<boolean>) : () => (enabled as Ref<boolean>).value,
      active => {
        if (active) {
          resume();
        } else {
          pause();
        }
      },
      { immediate: true },
    );
  } else if (immediate) {
    start();
  }

  onBeforeUnmount(() => {
    stopped = true;
    pause();
    document.removeEventListener('visibilitychange', handleVisibilityChange);
  });

  return { isPolling, pause, resume };
}
