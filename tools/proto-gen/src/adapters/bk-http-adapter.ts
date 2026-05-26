/**
 * 蓝鲸 HTTP 适配器
 * 基于 Axios 的 HTTP 客户端实现，符合蓝鲸标准
 *
 * 注意：此文件为生成器使用的模板代码，会被生成到目标项目中
 */

import type {
  HttpAdapter,
  HttpRequestConfig,
  HttpResponse,
  HttpError,
  HttpAdapterConfig,
  RequestInterceptor,
  ResponseInterceptor,
  ErrorInterceptor,
} from './http-adapter.interface';

/**
 * 拦截器项
 */
interface InterceptorItem<T> {
  id: number;
  handler: T;
}

/**
 * 蓝鲸 HTTP 适配器实现
 *
 * 注意：此实现假设项目中已安装 axios
 * 如果没有安装，需要运行：npm install axios
 */
export class BkHttpAdapter implements HttpAdapter {
  private baseURL: string = '';
  private timeout: number = 30000;
  private defaultHeaders: Record<string, string> = {
    'Content-Type': 'application/json',
  };
  private withCredentials: boolean = true;

  private requestInterceptors: InterceptorItem<RequestInterceptor>[] = [];
  private responseInterceptors: InterceptorItem<ResponseInterceptor>[] = [];
  private errorInterceptors: InterceptorItem<ErrorInterceptor>[] = [];
  private interceptorIdCounter: number = 0;

  constructor(config?: HttpAdapterConfig) {
    if (config) {
      if (config.baseURL) this.baseURL = config.baseURL;
      if (config.timeout) this.timeout = config.timeout;
      if (config.headers) this.defaultHeaders = { ...this.defaultHeaders, ...config.headers };
      if (config.withCredentials !== undefined) this.withCredentials = config.withCredentials;
    }

    // 添加默认拦截器
    this.setupDefaultInterceptors();
  }

  /**
   * 设置默认拦截器
   */
  private setupDefaultInterceptors(): void {
    // 请求拦截器：添加认证头
    this.interceptors.request.use((config) => {
      // 可以在这里添加认证令牌
      // const token = localStorage.getItem('bk_token');
      // if (token) {
      //   config.headers = config.headers || {};
      //   config.headers['X-Bk-Token'] = token;
      // }
      return config;
    });

    // 响应拦截器：处理蓝鲸标准响应格式
    this.interceptors.response.use(
      (response) => {
        // 蓝鲸标准响应格式通常为：{ code: 0, data: {}, message: '' }
        // 这里可以根据实际情况调整
        return response;
      },
      async (error: HttpError) => {
        // 统一错误处理
        return Promise.reject(this.normalizeError(error));
      }
    );
  }

  /**
   * 标准化错误对象
   */
  private normalizeError(error: any): HttpError {
    const httpError: HttpError = new Error(error.message || 'HTTP request failed') as HttpError;

    if (error.response) {
      // 服务器返回错误响应
      httpError.status = error.response.status;
      httpError.statusText = error.response.statusText;
      httpError.data = error.response.data;
      httpError.response = error.response;
    } else if (error.request) {
      // 请求已发送但没有收到响应
      httpError.message = 'No response received from server';
    } else {
      // 请求配置错误
      httpError.message = error.message || 'Request configuration error';
    }

    httpError.config = error.config;
    return httpError;
  }

  /**
   * 应用拦截器
   */
  private async applyRequestInterceptors(
    config: HttpRequestConfig
  ): Promise<HttpRequestConfig> {
    let processedConfig = config;

    for (const interceptor of this.requestInterceptors) {
      processedConfig = await interceptor.handler(processedConfig);
    }

    return processedConfig;
  }

  /**
   * 应用响应拦截器
   */
  private async applyResponseInterceptors<T>(
    response: HttpResponse<T>
  ): Promise<HttpResponse<T>> {
    let processedResponse = response;

    for (const interceptor of this.responseInterceptors) {
      processedResponse = await interceptor.handler(processedResponse);
    }

    return processedResponse;
  }

  /**
   * 应用错误拦截器
   */
  private async applyErrorInterceptors(error: HttpError): Promise<HttpError> {
    let processedError = error;

    for (const interceptor of this.errorInterceptors) {
      processedError = await interceptor.handler(processedError);
    }

    return processedError;
  }

  /**
   * 构建完整 URL
   */
  private buildURL(url: string): string {
    if (url.startsWith('http://') || url.startsWith('https://')) {
      return url;
    }

    const baseURL = this.baseURL.endsWith('/') ? this.baseURL.slice(0, -1) : this.baseURL;
    const path = url.startsWith('/') ? url : `/${url}`;

    return `${baseURL}${path}`;
  }

  /**
   * 发送 HTTP 请求
   */
  async request<T = any>(config: HttpRequestConfig): Promise<HttpResponse<T>> {
    try {
      // 应用请求拦截器
      const processedConfig = await this.applyRequestInterceptors({
        ...config,
        headers: {
          ...this.defaultHeaders,
          ...config.headers,
        },
        timeout: config.timeout || this.timeout,
        withCredentials: config.withCredentials ?? this.withCredentials,
      });

      // 构建完整 URL
      const fullURL = this.buildURL(processedConfig.url);

      // 这里使用 fetch API 作为示例
      // 在实际项目中，应该使用 axios 或项目已有的 HTTP 客户端
      const response = await this.fetchRequest<T>({
        ...processedConfig,
        url: fullURL,
      });

      // 应用响应拦截器
      return await this.applyResponseInterceptors(response);
    } catch (error: any) {
      const httpError = this.normalizeError(error);
      const processedError = await this.applyErrorInterceptors(httpError);
      throw processedError;
    }
  }

  /**
   * 使用 fetch API 发送请求
   * 注意：实际项目中应替换为 axios 或项目已有的 HTTP 客户端
   */
  private async fetchRequest<T>(config: HttpRequestConfig): Promise<HttpResponse<T>> {
    const { url, method, headers, params, data, timeout } = config;

    // 构建查询字符串
    let fullURL = url;
    if (params && Object.keys(params).length > 0) {
      const queryString = new URLSearchParams(params).toString();
      fullURL = `${url}${url.includes('?') ? '&' : '?'}${queryString}`;
    }

    // 创建 AbortController 用于超时控制
    const controller = new AbortController();
    const timeoutId = setTimeout(() => controller.abort(), timeout);

    try {
      const response = await fetch(fullURL, {
        method,
        headers,
        body: data ? JSON.stringify(data) : undefined,
        signal: controller.signal,
        credentials: config.withCredentials ? 'include' : 'same-origin',
      });

      clearTimeout(timeoutId);

      const responseData = await response.json();

      return {
        data: responseData as T,
        status: response.status,
        statusText: response.statusText,
        headers: Object.fromEntries(response.headers.entries()),
        config,
      };
    } catch (error: any) {
      clearTimeout(timeoutId);
      throw error;
    }
  }

  /**
   * GET 请求
   */
  async get<T = any>(
    url: string,
    params?: Record<string, any>,
    config?: Partial<HttpRequestConfig>
  ): Promise<HttpResponse<T>> {
    return this.request<T>({
      url,
      method: 'GET',
      params,
      ...config,
    });
  }

  /**
   * POST 请求
   */
  async post<T = any>(
    url: string,
    data?: any,
    config?: Partial<HttpRequestConfig>
  ): Promise<HttpResponse<T>> {
    return this.request<T>({
      url,
      method: 'POST',
      data,
      ...config,
    });
  }

  /**
   * PUT 请求
   */
  async put<T = any>(
    url: string,
    data?: any,
    config?: Partial<HttpRequestConfig>
  ): Promise<HttpResponse<T>> {
    return this.request<T>({
      url,
      method: 'PUT',
      data,
      ...config,
    });
  }

  /**
   * PATCH 请求
   */
  async patch<T = any>(
    url: string,
    data?: any,
    config?: Partial<HttpRequestConfig>
  ): Promise<HttpResponse<T>> {
    return this.request<T>({
      url,
      method: 'PATCH',
      data,
      ...config,
    });
  }

  /**
   * DELETE 请求
   */
  async delete<T = any>(
    url: string,
    config?: Partial<HttpRequestConfig>
  ): Promise<HttpResponse<T>> {
    return this.request<T>({
      url,
      method: 'DELETE',
      ...config,
    });
  }

  /**
   * 拦截器管理
   */
  interceptors = {
    request: {
      use: (interceptor: RequestInterceptor): number => {
        const id = this.interceptorIdCounter++;
        this.requestInterceptors.push({ id, handler: interceptor });
        return id;
      },
      eject: (id: number): void => {
        const index = this.requestInterceptors.findIndex((item) => item.id === id);
        if (index !== -1) {
          this.requestInterceptors.splice(index, 1);
        }
      },
    },
    response: {
      use: (interceptor: ResponseInterceptor, errorHandler?: ErrorInterceptor): number => {
        const id = this.interceptorIdCounter++;
        this.responseInterceptors.push({ id, handler: interceptor });
        if (errorHandler) {
          this.errorInterceptors.push({ id, handler: errorHandler });
        }
        return id;
      },
      eject: (id: number): void => {
        const responseIndex = this.responseInterceptors.findIndex((item) => item.id === id);
        if (responseIndex !== -1) {
          this.responseInterceptors.splice(responseIndex, 1);
        }
        const errorIndex = this.errorInterceptors.findIndex((item) => item.id === id);
        if (errorIndex !== -1) {
          this.errorInterceptors.splice(errorIndex, 1);
        }
      },
    },
  };

  /**
   * 设置基础 URL
   */
  setBaseURL(baseURL: string): void {
    this.baseURL = baseURL;
  }

  /**
   * 设置默认请求头
   */
  setDefaultHeaders(headers: Record<string, string>): void {
    this.defaultHeaders = { ...this.defaultHeaders, ...headers };
  }

  /**
   * 设置超时时间
   */
  setTimeout(timeout: number): void {
    this.timeout = timeout;
  }
}

/**
 * 创建蓝鲸 HTTP 客户端实例
 */
export function createBkHttpClient(config?: HttpAdapterConfig): HttpAdapter {
  return new BkHttpAdapter(config);
}

export default BkHttpAdapter;
