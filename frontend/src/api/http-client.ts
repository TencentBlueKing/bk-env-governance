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
/**
 * HTTP 客户端适配器
 * 基于 Axios 封装，提供统一的 HTTP 请求接口
 */

/**
 * 基于 Axios 封装的 HTTP 客户端适配器
 */
import axios, {
  type AxiosError,
  type AxiosInstance,
  type AxiosResponse,
} from 'axios';
import { Message } from 'bkui-vue';

import { handleUnauthorized } from '@/utils/auth';
import { env } from '@/utils/env';
import i18n from '@/i18n';
import router from '@/router';
import { ROUTE_NAMES } from '@/router/constants';

import { HttpRequestError, type HttpRequestContext } from './errors';

const t = i18n.global.t;

/**
 * HTTP 客户端全局默认配置
 *
 * 业务层可通过修改此对象来调整全局默认行为，
 * 单个请求仍可通过 AxiosRequestConfig 中的同名字段覆盖全局默认值。
 *
 * @example
 * ```ts
 * import { httpClientDefaults } from '@/api/http-client';
 * // 全局关闭路由跳转取消
 * httpClientDefaults.cancelOnRouteChange = false;
 * ```
 */
export const httpClientDefaults = {
  /** 路由跳转时是否自动取消请求，默认 true */
  cancelOnRouteChange: true,
  /** 是否在拦截器中自动弹出错误 Message，默认 true */
  interceptorErr: true,
};

/**
 * 路由跳转时的请求取消管理
 *
 * 当路由发生变化时，自动取消所有标记了 cancelOnRouteChange 的进行中请求，
 * 避免旧页面的请求干扰新页面的数据状态。
 * 使用每个请求唯一的 X-Request-Id 作为 key，支持并发相同 URL 请求互不干扰。
 */
const pendingRequests = new Map<string, AbortController>();

/** 取消指定 key 对应的进行中请求，不传 keys 则取消全部 */
export function cancelPendingRequests(keys?: string[]): void {
  if (keys) {
    for (const key of keys) {
      const controller = pendingRequests.get(key);
      if (controller) {
        controller.abort();
        pendingRequests.delete(key);
      }
    }
    return;
  }
  for (const [key, controller] of pendingRequests) {
    controller.abort();
    pendingRequests.delete(key);
  }
}

/** 获取当前所有进行中请求的 key 快照 */
export function getPendingRequestKeys(): string[] {
  return [...pendingRequests.keys()];
}

export const httpClient: AxiosInstance = axios.create({
  baseURL: env.apiUrl,
  timeout: 30000,
  withCredentials: true,
  // CSRF 双重提交：由 axios 读取 saas-server 下发的令牌 Cookie 并写入请求头。
  // 不设置 withXSRFToken，保持 axios 默认的“仅同源请求携带”，避免令牌发往跨域地址。
  xsrfCookieName: env.csrfCookieName,
  xsrfHeaderName: env.csrfHeaderName,
  headers: {
    'Content-Type': 'application/json',
  },
});

/**
 * 请求拦截器 - 添加认证信息
 */
httpClient.interceptors.request.use(
  config => {
    (config as unknown as { _requestStartAt?: number })._requestStartAt = Date.now();
    if (config.headers) {
      config.headers['X-Request-Id'] = generateRequestId();
    }

    // 路由跳转取消机制：请求级配置优先，否则取全局默认值
    const shouldCancelOnRouteChange =
      config.cancelOnRouteChange ?? httpClientDefaults.cancelOnRouteChange;
    if (shouldCancelOnRouteChange) {
      const requestId = config.headers!['X-Request-Id'] as string;
      const controller = new AbortController();
      config.signal = controller.signal;
      pendingRequests.set(requestId, controller);
    }

    return config;
  },
  error => {
    console.error('Request Error:', error);
    return Promise.reject(error);
  },
);

/**
 * 响应拦截器 - 统一错误处理
 * 成功响应自动解包 data 字段，错误响应适配蓝鲸新版 error 格式
 */
httpClient.interceptors.response.use(
  (response: AxiosResponse) => {
    // 清理已完成请求的 AbortController
    if (response.config?.cancelOnRouteChange ?? httpClientDefaults.cancelOnRouteChange) {
      const requestId = response.config?.headers?.['X-Request-Id'] as string;
      if (requestId) {
        pendingRequests.delete(requestId);
      }
    }

    // 自动解包 {"data": ...} 包装，使现有 API 调用代码无需改动
    if (response.data?.data !== undefined) {
      response.data = response.data.data;
    }
    return response;
  },
  (error: AxiosError) => {
    // 路由跳转取消的请求：以 CANCELLED 错误码 reject，不弹 Message
    if (axios.isCancel(error)) {
      console.warn(`请求已取消：${error.config?.url || ''}`);
      return Promise.reject(error);
    }

    // 清理失败请求的 AbortController
    if (error.config?.cancelOnRouteChange ?? httpClientDefaults.cancelOnRouteChange) {
      const requestId = error.config?.headers?.['X-Request-Id'] as string;
      if (requestId) {
        pendingRequests.delete(requestId);
      }
    }

    // 是否自动弹出错误 Message：请求级配置优先，否则取全局默认值
    const interceptorErr = error.config?.interceptorErr ?? httpClientDefaults.interceptorErr;

    // 构建请求上下文摘要
    const requestContext: HttpRequestContext = {
      url: error.config?.url || '',
      method: (error.config?.method || 'UNKNOWN').toUpperCase(),
      requestId: (error.config?.headers?.['X-Request-Id'] as string) || undefined,
    };

    let status = 0;
    let message = t('网络错误，请检查网络连接');
    let code = '';
    let system = '';
    let details: unknown[] = [];
    // 保留原始 error 对象，用于 Message 结构化展示
    let rawError: Record<string, unknown> | undefined;

    if (error.response) {
      status = error.response.status;
      const data = error.response.data as Record<string, unknown> | undefined;
      const errorInfo = data?.error as Record<string, unknown> | undefined;

      // 适配蓝鲸新版 {"error": {...}} 格式
      if (errorInfo) {
        code = (errorInfo.code as string) || '';
        message = (errorInfo.message as string) || '';
        system = (errorInfo.system as string) || '';
        details = (errorInfo.details as unknown[]) || [];
        rawError = errorInfo;

        // 向后兼容：扁平化到 response.data 上
        error.response.data = { code, message, system, details };
      } else if (status === 504) {
        message = t('服务网关超时（504），上游处理耗时过长，请稍后刷新查看结果');
      } else if (status === 502) {
        message = t('服务网关上游异常（502），请稍后重试');
      } else {
        message = (data?.message as string) || t('请求失败（{status}）', { status });
      }

      // 401 特殊处理：跳转登录页，不弹 Message
      if (status === 401) {
        handleUnauthorized(message);
      }

      // 空间不存在：跳转首页
      if (code === 'NOT_FOUND' && /\/api\/v1\/spaces\/[^/]+/.test(error.config?.url || '')) {
        router.push({ name: ROUTE_NAMES.HOME });
      }
    } else if (error.request) {
      // 区分客户端/网关超时（含网关 504 缺少 CORS 头导致浏览器屏蔽响应）与真实网络异常
      const startAt = (error.config as unknown as { _requestStartAt?: number } | undefined)?._requestStartAt;
      const elapsedMs = startAt ? Date.now() - startAt : 0;
      const isTimeoutError =
        error.code === 'ECONNABORTED' || /timeout/i.test(error.message || '') || elapsedMs >= 30_000;
      message = isTimeoutError
        ? t('请求超时或网关无响应，上游可能仍在处理中，请稍后刷新确认结果')
        : t('网络错误，请检查网络连接');
    } else {
      // 请求配置错误
      message = error.message || t('请求配置错误');
    }

    const httpError = new HttpRequestError({
      status,
      message,
      code,
      system,
      details,
      request: requestContext,
      cause: error,
    });

    // 自动 Message 弹窗（旁路操作，不影响 reject 链）
    if (interceptorErr && status !== 401) {
      showErrorMessage(status, message, rawError);
    }

    return Promise.reject(httpError);
  },
);

/**
 * 分层展示错误 Message
 * 参考 bkms-govern fetch.ts 的结构化错误展示逻辑
 */
function showErrorMessage(status: number, message: string, rawError?: Record<string, unknown>): void {
  // 403 无权限：展示后端返回的详细权限信息
  if (status === 403) {
    Message({
      theme: 'error',
      message: message || t('无权限'),
    });
    return;
  }

  // 400 / 其他 HTTP 错误（4xx/5xx）：结构化详情展示
  if (status >= 400) {
    Message({
      theme: 'error',
      actions: [
        {
          id: 'assistant',
          disabled: true,
        },
      ],
      message: {
        code: status,
        overview: message || t('请求异常'),
        suggestion: '',
        type: 'json',
        details: rawError ? JSON.stringify(rawError, null, 2) : '',
      },
    });
    return;
  }

  // 网络不可达（status=0）或其他未知错误：简单提示
  Message({
    theme: 'error',
    message: message || t('请求异常'),
  });
}

/**
 * 生成请求 ID
 */
function generateRequestId(): string {
  return `${Date.now()}-${Math.random().toString(36).substr(2, 9)}`;
}

export default httpClient;
