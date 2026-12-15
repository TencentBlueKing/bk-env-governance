/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */

/**
 * 表单远程数据源的失败提示合并器。
 *
 * 联动字段（如 Tcaplus app_id）逐位输入时会连续触发数据源查询，中间值必然失败；
 * 同一数据源只在停顿 delayMs 后提示最后一次请求的失败原因，新请求开始即丢弃未提示的旧失败。
 */
export interface RemoteSourceErrorNotifier {
  /** 记录一次数据源请求开始，返回本次请求的序号 */
  begin: (key: string) => number;
  /** 清理全部未触发的提示 */
  dispose: () => void;
  /** 记录请求失败；序号不是该数据源最新请求时忽略 */
  fail: (key: string, token: number, message: string) => void;
}

export function createRemoteSourceErrorNotifier(
  notify: (message: string) => void,
  delayMs: number,
): RemoteSourceErrorNotifier {
  const latest = new Map<string, number>();
  const timers = new Map<string, ReturnType<typeof setTimeout>>();

  const cancel = (key: string) => {
    const timer = timers.get(key);
    if (timer !== undefined) {
      clearTimeout(timer);
      timers.delete(key);
    }
  };

  return {
    begin(key) {
      cancel(key);
      const token = (latest.get(key) ?? 0) + 1;
      latest.set(key, token);
      return token;
    },
    fail(key, token, message) {
      if (latest.get(key) !== token) {
        return;
      }
      cancel(key);
      timers.set(
        key,
        setTimeout(() => {
          timers.delete(key);
          notify(message);
        }, delayMs),
      );
    },
    dispose() {
      for (const key of [...timers.keys()]) {
        cancel(key);
      }
    },
  };
}

/** 数据源按接口路径区分，忽略域名与查询参数 */
export function remoteSourceKey(url: string): string {
  const path = url.replace(/^[a-z]+:\/\/[^/]+/i, '');
  return path.split('?')[0];
}
