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
import { env } from './env';

/**
 * 认证相关工具函数
 */

const parseBoolean = (raw: unknown): boolean | undefined => {
  if (raw === undefined || raw === null) {
    return undefined;
  }
  const normalized = String(raw).trim().toLowerCase();
  if (!normalized) {
    return undefined;
  }
  if (normalized === '1' || normalized === 'true' || normalized === 'yes') {
    return true;
  }
  if (normalized === '0' || normalized === 'false' || normalized === 'no') {
    return false;
  }
  return undefined;
};

const isLoginEnabled = (): boolean => {
  const enabled = parseBoolean(env.enableLogin);
  if (enabled !== undefined) {
    return enabled;
  }
  return true;
};

const resolveCallbackUrl = (callbackUrl?: string): string => {
  if (callbackUrl) {
    return callbackUrl;
  }
  const configured = env.loginCallbackUrl;
  if (configured) {
    return configured;
  }
  return window.location.href;
};

/**
 * 获取登录跳转 URL（用于 401 Cookie 过期场景）
 * 格式：${loginUrl}?c_url=${encodedCallbackUrl}
 */
export const getLoginUrl = (callbackUrl?: string): string => {
  if (!isLoginEnabled()) {
    return '';
  }
  const loginHost = env.loginUrl;
  if (!loginHost) {
    return '';
  }
  const callback = resolveCallbackUrl(callbackUrl);
  const encoded = encodeURIComponent(callback);
  return `${loginHost}?c_url=${encoded}`;
};

/**
 * 获取退出登录跳转 URL
 * 注销登录只注销当前登录态，清除 bk_token，不做登录弹窗
 * 格式：${loginUrl}?is_from_logout=1&c_url=${encodedCallbackUrl}
 */
export const getLogoutUrl = (callbackUrl?: string): string => {
  const loginHost = env.loginUrl;
  if (!loginHost) {
    return '';
  }
  const callback = resolveCallbackUrl(callbackUrl);
  const encoded = encodeURIComponent(callback);
  return `${loginHost}?is_from_logout=1&c_url=${encoded}`;
};

/**
 * 处理 401 未授权响应，直接跳转到登录页
 * 仅由 HTTP 拦截器在收到 401 时调用
 */
export const handleUnauthorized = (_message?: string) => {
  if (!isLoginEnabled()) {
    if (_message) {
      console.warn('登录已关闭，忽略未授权响应：', _message);
    }
    return;
  }

  const loginUrl = getLoginUrl();
  if (loginUrl) {
    window.location.href = loginUrl;
  }
};

export { isLoginEnabled };
