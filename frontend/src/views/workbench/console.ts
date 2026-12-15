/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import { Message } from 'bkui-vue';

import { CreateConsoleSession } from '@/api/componentservice/api';

import type { WorkbenchEnvRow } from './types';

export interface OpenSandboxConsoleOptions {
  componentId: string;
  environmentId?: string;
  instanceName?: string;
  spaceId: string;
}

export function isSafeConsoleUrl(raw: string): boolean {
  try {
    const parsed = new URL(raw);
    return parsed.protocol === 'http:' || parsed.protocol === 'https:';
  } catch {
    return false;
  }
}

/**
 * 申请沙箱实例 WebConsole 短效会话并在新标签页打开交互终端。
 *
 * 在点击事件同步阶段先打开空白占位页并切断 opener 引用（防异步弹窗拦截与 reverse tabnabbing），
 * 申请成功后通过 location.replace 跳转；失败时自动关闭占位页并弹出错误提示。
 */
export async function openSandboxConsole(options: OpenSandboxConsoleOptions): Promise<boolean> {
  if (!options.spaceId || !options.componentId) {
    Message({ theme: 'warning', message: '缺少空间或沙箱组件标识，无法打开终端' });
    return false;
  }

  const popup = window.open('about:blank', '_blank');
  if (popup) {
    try {
      popup.opener = null;
      popup.document.title = '正在连接沙箱终端...';
      if (popup.document.body) {
        popup.document.body.textContent = '正在申请 WebConsole 会话，请稍候...';
      }
    } catch {
      // 忽略浏览器沙盒或跨源策略限制
    }
  }

  try {
    const resp = await CreateConsoleSession({
      spaceId: options.spaceId,
      componentId: options.componentId,
      environmentId: options.environmentId,
      instanceName: options.instanceName,
    });
    const url = (resp.consoleUrl || '').trim();
    if (!url || !isSafeConsoleUrl(url)) {
      closePopupSafely(popup);
      Message({ theme: 'error', message: '后端未返回有效的终端地址，请联系管理员检查配置' });
      return false;
    }

    if (popup && !popup.closed) {
      popup.location.replace(url);
      return true;
    }

    // 同步占位页被浏览器拦截时，尝试降级直接打开；仍被拦截则提示用户放行弹窗
    const fallback = window.open(url, '_blank', 'noopener,noreferrer');
    if (!fallback) {
      Message({ theme: 'warning', message: '浏览器拦截了终端新标签页，请允许本站弹窗后重试' });
      return false;
    }
    return true;
  } catch (error: unknown) {
    closePopupSafely(popup);
    const msg = error instanceof Error && error.message ? error.message : '申请 WebConsole 会话失败';
    Message({ theme: 'error', message: msg });
    return false;
  }
}

/**
 * 从工作台环境行发起沙箱 WebConsole 登录：
 * - 指定具体实例（hostIndex 为数字）或单实例环境：直接在新标签页打开终端；
 * - 未绑定托管沙箱组件：提示告警；
 * - 多实例且未指定实例：返回 select_instance，由调用方打开实例选择抽屉。
 */
export async function openWorkbenchEnvConsole(
  spaceId: string,
  env: Pick<WorkbenchEnvRow, 'hosts' | 'id' | 'sandboxComponent'>,
  hostIndex?: 'all' | number,
): Promise<'opened' | 'select_instance' | 'unavailable'> {
  const componentId = env.sandboxComponent?.componentId;
  if (!componentId) {
    Message({ theme: 'warning', message: '当前环境未绑定托管沙箱组件，无法直连 WebConsole' });
    return 'unavailable';
  }

  if (typeof hostIndex !== 'number' && env.hosts.length > 1) {
    return 'select_instance';
  }

  const ok = await openSandboxConsole({
    spaceId,
    componentId,
    environmentId: env.id,
    instanceName: env.hosts[typeof hostIndex === 'number' ? hostIndex : 0]?.name,
  });
  return ok ? 'opened' : 'unavailable';
}

function closePopupSafely(popup: null | Window) {
  if (!popup) return;
  try {
    if (!popup.closed) popup.close();
  } catch {
    // 忽略关闭失败
  }
}
