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
 * 全局 HTTP 请求异常类型
 *
 * 统一封装网络请求失败的错误信息，适配蓝鲸 API 网关 { error: { code, message, system, details } } 格式。
 * 所有 Axios 响应错误在拦截器中被转换为此类型，下游视图层可通过
 * `isHttpRequestError(e)` 类型守卫安全访问结构化字段。
 */

import i18n from '@/i18n';

/** 蓝鲸 API 网关标准错误详情 */
export interface BkApiErrorDetail {
  /** 错误码（蓝鲸网关协议） */
  code: string;
  /** 详情列表 */
  details: unknown[];
  /** 用户可读错误消息 */
  message: string;
  /** 来源系统标识 */
  system: string;
}

/** 请求上下文摘要（用于日志/排查） */
export interface HttpRequestContext {
  /** 请求头中的 X-Request-Id */
  requestId?: string;
  /** 请求 URL（不含 baseURL） */
  url: string;
  /** HTTP 方法 */
  method: string;
}

/**
 * 自定义 HTTP 请求异常
 *
 * 继承原生 Error，可被 throw / catch 正常使用，
 * 同时携带结构化的 HTTP 错误信息，便于全局统一处理。
 *
 * @example
 * ```ts
 * try {
 *   await CreateSpace(params);
 * } catch (e) {
 *   if (isHttpRequestError(e)) {
 *     console.log(e.status);    // 400
 *     console.log(e.code);      // "INVALID_ARGUMENT"
 *     console.log(e.message);   // "空间名称已存在"
 *     console.log(e.request);   // { method: "POST", url: "/api/v1/spaces", requestId: "..." }
 *   }
 * }
 * ```
 */
export class HttpRequestError extends Error {
  /** 固定标识，用于 instanceof 失效时的降级判断 */
  readonly __isHttpRequestError = true;

  /** HTTP 状态码，网络不可达时为 0 */
  readonly status: number;

  /** 蓝鲸网关错误码（如 "INVALID_ARGUMENT"），无则为空字符串 */
  readonly code: string;

  /** 来源系统标识（如 "bk-env-governance"），无则为空字符串 */
  readonly system: string;

  /** 蓝鲸网关 details 数组，默认空数组 */
  readonly details: unknown[];

  /** 请求上下文摘要 */
  readonly request: HttpRequestContext;

  /** 原始 Axios 错误（调试用，不建议在业务逻辑中直接访问） */
  readonly cause?: Error;

  constructor(options: {
    /** HTTP 状态码 */
    status: number;
    /** 用户可读错误消息 */
    message: string;
    /** 蓝鲸网关错误码 */
    code?: string;
    /** 来源系统标识 */
    system?: string;
    /** 蓝鲸网关 details */
    details?: unknown[];
    /** 请求上下文 */
    request: HttpRequestContext;
    /** 原始错误 */
    cause?: Error;
  }) {
    super(options.message);

    // 确保 prototype 链正确（TypeScript 编译到 ES5 时需要）
    Object.setPrototypeOf(this, HttpRequestError.prototype);

    this.name = 'HttpRequestError';
    this.status = options.status;
    this.code = options.code || '';
    this.system = options.system || '';
    this.details = options.details || [];
    this.request = options.request;
    this.cause = options.cause;
  }

  /** 是否为客户端错误（4xx） */
  get isClientError(): boolean {
    return this.status >= 400 && this.status < 500;
  }

  /** 是否为服务端错误（5xx） */
  get isServerError(): boolean {
    return this.status >= 500 && this.status < 600;
  }

  /** 是否为网络不可达（status === 0） */
  get isNetworkError(): boolean {
    return this.status === 0;
  }

  /** 是否为未授权（401） */
  get isUnauthorized(): boolean {
    return this.status === 401;
  }

  /** 是否为权限不足（403） */
  get isForbidden(): boolean {
    return this.status === 403;
  }

  /** 是否为资源不存在（404） */
  get isNotFound(): boolean {
    return this.status === 404;
  }

  /** 格式化输出，便于日志记录 */
  toJSON(): Record<string, unknown> {
    return {
      name: this.name,
      message: this.message,
      status: this.status,
      code: this.code,
      system: this.system,
      details: this.details,
      request: this.request,
    };
  }
}

/**
 * 类型守卫：判断一个 unknown 值是否为 HttpRequestError
 *
 * 同时处理 instanceof 正常场景和跨 iframe / 多 bundle 导致 instanceof 失效的场景。
 *
 * @example
 * ```ts
 * catch (e: unknown) {
 *   if (isHttpRequestError(e)) {
 *     // e 已被收窄为 HttpRequestError
 *     Message({ theme: 'error', message: e.message });
 *   }
 * }
 * ```
 */
export function isHttpRequestError(error: unknown): error is HttpRequestError {
  if (error instanceof HttpRequestError) return true;
  return (
    typeof error === 'object' &&
    error !== null &&
    (error as Record<string, unknown>).__isHttpRequestError === true
  );
}

/**
 * 从 unknown 错误中提取用户友好的错误消息
 *
 * 优先使用 HttpRequestError 的 message，
 * 其次尝试原生 Error.message，最终回退到默认文案。
 *
 * @param error - catch 块中的 unknown 错误
 * @param fallback - 兜底消息，默认使用 i18n 翻译的 '请求失败，请稍后重试'
 */
export function extractErrorMessage(error: unknown, fallback?: string): string {
  const defaultFallback = fallback ?? i18n.global.t('请求失败，请稍后重试');
  if (isHttpRequestError(error)) {
    return error.message || defaultFallback;
  }
  if (error instanceof Error) {
    return error.message || defaultFallback;
  }
  if (typeof error === 'string') {
    return error || defaultFallback;
  }
  return defaultFallback;
}
