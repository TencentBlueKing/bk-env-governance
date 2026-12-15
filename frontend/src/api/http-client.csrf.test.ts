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
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('bkui-vue', () => ({ Message: vi.fn() }));
vi.mock('@/i18n', () => ({ default: { global: { t: (k: string) => k } } }));
vi.mock('@/router', () => ({ default: { push: vi.fn() } }));
vi.mock('@/router/constants', () => ({ ROUTE_NAMES: { HOME: 'home' } }));
vi.mock('@/utils/auth', () => ({ handleUnauthorized: vi.fn() }));

/**
 * 最小 XMLHttpRequest 替身：记录 axios xhr 适配器实际写入的请求头，并返回空 JSON。
 * CSRF 头由 axios 在适配器内部（resolveConfig）添加，必须走真实适配器才能验证。
 */
class FakeXHR {
  static last: FakeXHR | null = null;
  headers: Record<string, string> = {};
  status = 0;
  statusText = '';
  responseText = '';
  timeout = 0;
  withCredentials = false;
  onloadend: (() => void) | null = null;
  onabort: (() => void) | null = null;
  onerror: (() => void) | null = null;
  ontimeout: (() => void) | null = null;

  constructor() {
    FakeXHR.last = this;
  }

  open() {}

  setRequestHeader(name: string, value: string) {
    this.headers[name] = value;
  }

  getAllResponseHeaders() {
    return 'content-type: application/json';
  }

  abort() {}

  send() {
    this.status = 200;
    this.statusText = 'OK';
    this.responseText = '{}';
    queueMicrotask(() => this.onloadend?.());
  }
}

function setCookie(name: string, value: string) {
  document.cookie = `${name}=${value}; path=/`;
}

function clearCookie(name: string) {
  document.cookie = `${name}=; path=/; expires=Thu, 01 Jan 1970 00:00:00 GMT`;
}

async function loadHttpClient() {
  vi.resetModules();
  const mod = await import('./http-client');
  return mod.httpClient;
}

async function sentHeaders(request: () => Promise<unknown>) {
  await request();
  return FakeXHR.last?.headers ?? {};
}

describe('httpClient CSRF 令牌', () => {
  beforeEach(() => {
    vi.stubGlobal('XMLHttpRequest', FakeXHR);
    FakeXHR.last = null;
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    clearCookie('bkenv_csrftoken');
    clearCookie('custom_csrf');
    delete window.__ENV__;
  });

  it('同源写请求读取默认 Cookie 并写入 X-CSRFToken', async () => {
    setCookie('bkenv_csrftoken', 'token-123');
    const client = await loadHttpClient();

    const headers = await sentHeaders(() => client.post('/api/v1/spaces', {}, { adapter: 'xhr' }));

    expect(headers['X-CSRFToken']).toBe('token-123');
  });

  it('使用 /__env.js 下发的 Cookie 名与请求头名', async () => {
    window.__ENV__ = { BK_CSRF_COOKIE_NAME: 'custom_csrf', BK_CSRF_HEADER_NAME: 'X-Custom-CSRF' };
    setCookie('custom_csrf', 'token-456');
    const client = await loadHttpClient();

    const headers = await sentHeaders(() => client.delete('/saas-api/v1/x', { adapter: 'xhr' }));

    expect(headers['X-Custom-CSRF']).toBe('token-456');
    expect(headers['X-CSRFToken']).toBeUndefined();
  });

  it('没有令牌 Cookie 时不写入请求头（CSRF 未开启的场景）', async () => {
    const client = await loadHttpClient();

    const headers = await sentHeaders(() => client.post('/api/v1/spaces', {}, { adapter: 'xhr' }));

    expect(headers['X-CSRFToken']).toBeUndefined();
  });

  it('跨域请求不携带令牌，避免泄露给第三方', async () => {
    setCookie('bkenv_csrftoken', 'token-123');
    const client = await loadHttpClient();

    const headers = await sentHeaders(() =>
      client.post('https://other.example.com/api/v1/spaces', {}, { adapter: 'xhr' }),
    );

    expect(headers['X-CSRFToken']).toBeUndefined();
  });
});
