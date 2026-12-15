/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';

const { createConsoleSessionMock, messageMock } = vi.hoisted(() => ({
  createConsoleSessionMock: vi.fn(),
  messageMock: vi.fn(),
}));

vi.mock('bkui-vue', () => ({
  Message: messageMock,
}));

vi.mock('@/api/componentservice/api', () => ({
  CreateConsoleSession: createConsoleSessionMock,
}));

import { isSafeConsoleUrl, openSandboxConsole, openWorkbenchEnvConsole } from './console';

function makeEnv(hostCount: number, withSandbox = true) {
  const hosts = Array.from({ length: hostCount }, (_, i) => ({
    name: `sbx-game-1-${i}`,
    ip: `10.0.0.${i + 1}`,
    bad: false,
    status: 'Running',
  }));
  return {
    id: 'env-1',
    name: '测试服',
    hosts,
    sandboxComponent: withSandbox ? { componentId: 'cmp-sbx-1', name: 'sandbox' } : undefined,
  };
}

describe('workbench sandbox console helper', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('validates console URL protocol safely', () => {
    expect(isSafeConsoleUrl('https://bcs.example.com/backend/web_console/?session_id=1')).toBe(true);
    expect(isSafeConsoleUrl('http://bcs.example.com/backend/web_console/?session_id=1')).toBe(true);
    expect(isSafeConsoleUrl('javascript:alert(1)')).toBe(false);
    expect(isSafeConsoleUrl('')).toBe(false);
  });

  it('opens placeholder popup synchronously, clears opener, and replaces location on success', async () => {
    const replaceMock = vi.fn();
    const closeMock = vi.fn();
    const openerRef = {} as unknown as Window;
    const fakeWin = {
      closed: false,
      opener: openerRef,
      document: { title: '', body: { textContent: '' } },
      location: { replace: replaceMock },
      close: closeMock,
    } as unknown as Window;
    const openSpy = vi.spyOn(window, 'open').mockReturnValue(fakeWin);
    createConsoleSessionMock.mockResolvedValue({
      consoleUrl: 'https://bcs.example.com/backend/web_console/?session_id=ok',
      expiresInSeconds: 300,
      instanceName: 'sbx-game-1-0',
      instanceIp: '10.0.0.1',
    });

    const ok = await openSandboxConsole({
      spaceId: 'space-1',
      componentId: 'cmp-sbx-1',
      environmentId: 'env-1',
      instanceName: 'sbx-game-1-0',
    });

    expect(ok).toBe(true);
    expect(openSpy).toHaveBeenCalledWith('about:blank', '_blank');
    expect(fakeWin.opener).toBeNull();
    expect(createConsoleSessionMock).toHaveBeenCalledWith({
      spaceId: 'space-1',
      componentId: 'cmp-sbx-1',
      environmentId: 'env-1',
      instanceName: 'sbx-game-1-0',
    });
    expect(replaceMock).toHaveBeenCalledWith('https://bcs.example.com/backend/web_console/?session_id=ok');
    expect(closeMock).not.toHaveBeenCalled();
  });

  it('closes placeholder popup and displays error message when API fails', async () => {
    const closeMock = vi.fn();
    const openerRef = {} as unknown as Window;
    const fakeWin = {
      closed: false,
      opener: openerRef,
      document: { title: '', body: { textContent: '' } },
      location: { replace: vi.fn() },
      close: closeMock,
    } as unknown as Window;
    vi.spyOn(window, 'open').mockReturnValue(fakeWin);
    createConsoleSessionMock.mockRejectedValue(new Error('权限不足'));

    const ok = await openSandboxConsole({
      spaceId: 'space-1',
      componentId: 'cmp-sbx-1',
      instanceName: 'sbx-game-1-0',
    });

    expect(ok).toBe(false);
    expect(closeMock).toHaveBeenCalledTimes(1);
    expect(messageMock).toHaveBeenCalledWith({ theme: 'error', message: '权限不足' });
  });

  it('routes multi-instance bar click to instance selector drawer and opens directly for specific host', async () => {
    const fakeWin = {
      closed: false,
      opener: null,
      document: { title: '', body: { textContent: '' } },
      location: { replace: vi.fn() },
      close: vi.fn(),
    } as unknown as Window;
    vi.spyOn(window, 'open').mockReturnValue(fakeWin);
    createConsoleSessionMock.mockResolvedValue({
      consoleUrl: 'https://bcs.example.com/backend/web_console/?session_id=host1',
    });

    // 无沙箱组件提示告警
    const resNoSbx = await openWorkbenchEnvConsole('space-1', makeEnv(1, false));
    expect(resNoSbx).toBe('unavailable');
    expect(createConsoleSessionMock).not.toHaveBeenCalled();

    // 多实例环境未指定实例时返回 select_instance
    const resMulti = await openWorkbenchEnvConsole('space-1', makeEnv(2));
    expect(resMulti).toBe('select_instance');
    expect(createConsoleSessionMock).not.toHaveBeenCalled();

    // 指定具体实例行直接打开对应实例终端
    const resDirect = await openWorkbenchEnvConsole('space-1', makeEnv(2), 1);
    expect(resDirect).toBe('opened');
    expect(createConsoleSessionMock).toHaveBeenCalledWith({
      spaceId: 'space-1',
      componentId: 'cmp-sbx-1',
      environmentId: 'env-1',
      instanceName: 'sbx-game-1-1',
    });

    expect(await openWorkbenchEnvConsole('space-1', makeEnv(1), 'all')).toBe('opened');
    expect(createConsoleSessionMock).toHaveBeenLastCalledWith({
      spaceId: 'space-1',
      componentId: 'cmp-sbx-1',
      environmentId: 'env-1',
      instanceName: 'sbx-game-1-0',
    });
  });
});
