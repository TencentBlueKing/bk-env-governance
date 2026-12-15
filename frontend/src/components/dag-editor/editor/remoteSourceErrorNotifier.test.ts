/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { createRemoteSourceErrorNotifier, remoteSourceKey } from './remoteSourceErrorNotifier';

const SETS_KEY = '/api/v1/plugin-resources/select/tcaplus-sets';
const DELAY_MS = 800;

describe('createRemoteSourceErrorNotifier', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it('停顿后只提示最后一次请求的失败原因', () => {
    const notify = vi.fn();
    const notifier = createRemoteSourceErrorNotifier(notify, DELAY_MS);

    const first = notifier.begin(SETS_KEY);
    notifier.fail(SETS_KEY, first, 'App 4 不存在');
    const second = notifier.begin(SETS_KEY);
    notifier.fail(SETS_KEY, second, 'App 40 无权限');
    vi.advanceTimersByTime(DELAY_MS);

    expect(notify).toHaveBeenCalledTimes(1);
    expect(notify).toHaveBeenCalledWith('App 40 无权限');
  });

  it('后续请求开始后丢弃此前尚未提示的失败', () => {
    const notify = vi.fn();
    const notifier = createRemoteSourceErrorNotifier(notify, DELAY_MS);

    const first = notifier.begin(SETS_KEY);
    notifier.fail(SETS_KEY, first, 'App 40 无权限');
    notifier.begin(SETS_KEY);
    vi.advanceTimersByTime(DELAY_MS);

    expect(notify).not.toHaveBeenCalled();
  });

  it('过期请求晚到的失败不提示', () => {
    const notify = vi.fn();
    const notifier = createRemoteSourceErrorNotifier(notify, DELAY_MS);

    const stale = notifier.begin(SETS_KEY);
    notifier.begin(SETS_KEY);
    notifier.fail(SETS_KEY, stale, 'App 4 不存在');
    vi.advanceTimersByTime(DELAY_MS);

    expect(notify).not.toHaveBeenCalled();
  });

  it('不同数据源互不影响', () => {
    const notify = vi.fn();
    const notifier = createRemoteSourceErrorNotifier(notify, DELAY_MS);

    const sets = notifier.begin(SETS_KEY);
    const vpcs = notifier.begin('/api/v1/plugin-resources/select/vpcs');
    notifier.fail(SETS_KEY, sets, 'App 40 无权限');
    notifier.fail('/api/v1/plugin-resources/select/vpcs', vpcs, 'VPC 查询失败');
    vi.advanceTimersByTime(DELAY_MS);

    expect(notify).toHaveBeenCalledTimes(2);
  });

  it('销毁后不再提示', () => {
    const notify = vi.fn();
    const notifier = createRemoteSourceErrorNotifier(notify, DELAY_MS);

    const token = notifier.begin(SETS_KEY);
    notifier.fail(SETS_KEY, token, 'App 40 无权限');
    notifier.dispose();
    vi.advanceTimersByTime(DELAY_MS);

    expect(notify).not.toHaveBeenCalled();
  });
});

describe('remoteSourceKey', () => {
  it('按路径区分数据源，忽略查询参数与域名', () => {
    expect(remoteSourceKey('https://bkenv.example.com/api/v1/plugin-resources/select/tcaplus-sets?app_id=407')).toBe(
      SETS_KEY,
    );
    expect(remoteSourceKey('/api/v1/plugin-resources/select/tcaplus-sets?app_id=4')).toBe(SETS_KEY);
  });
});
