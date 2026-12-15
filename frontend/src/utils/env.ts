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
interface EnvConfig {
  BK_API_URL: string;
  BK_CSRF_COOKIE_NAME: string;
  BK_CSRF_HEADER_NAME: string;
  BK_ENABLE_LOGIN: string;
  BK_LOGIN_CALLBACK_URL: string;
  BK_LOGIN_URL: string;
  BK_USER_WEB_URL: string;
}

declare global {
  interface Window {
    __ENV__?: Partial<EnvConfig>;
  }
}

const windowEnv = window.__ENV__;

export const env = {
  /** 后端 API 网关地址，留空表示同源访问 */
  apiUrl: windowEnv?.BK_API_URL || import.meta.env.VITE_API_URL || '',
  loginUrl: windowEnv?.BK_LOGIN_URL || import.meta.env.VITE_BK_LOGIN_URL || '',
  loginCallbackUrl: windowEnv?.BK_LOGIN_CALLBACK_URL || import.meta.env.VITE_LOGIN_CALLBACK_URL || '',
  /** 是否启用登录，支持运行时注入和构建时配置 */
  enableLogin: windowEnv?.BK_ENABLE_LOGIN || import.meta.env.VITE_ENABLE_LOGIN || '',
  /** 用户管理平台地址 */
  userWebUrl: windowEnv?.BK_USER_WEB_URL || import.meta.env.VITE_BK_USER_WEB_URL || '',
  /** CSRF 令牌 Cookie 名，由 saas-server 经 /__env.js 下发，需与后端 auth.csrf_cookie_name 一致 */
  csrfCookieName: windowEnv?.BK_CSRF_COOKIE_NAME || 'bkenv_csrftoken',
  /** CSRF 令牌请求头名，需与后端 auth.csrf_header_name 一致 */
  csrfHeaderName: windowEnv?.BK_CSRF_HEADER_NAME || 'X-CSRFToken',
};
