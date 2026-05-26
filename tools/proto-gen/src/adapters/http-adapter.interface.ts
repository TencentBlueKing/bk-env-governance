/**
 * HTTP 客户端适配器接口
 * 定义标准的 HTTP 客户端接口，用于生成的 API 代码
 */

/**
 * HTTP 请求方法
 */
export type HttpMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';

/**
 * HTTP 请求配置
 */
export interface HttpRequestConfig {
  /** 请求 URL（相对路径或完整 URL） */
  url: string;
  /** HTTP 方法 */
  method: HttpMethod;
  /** 请求头 */
  headers?: Record<string, string>;
  /** 查询参数 */
  params?: Record<string, any>;
  /** 请求体 */
  data?: any;
  /** 超时时间（毫秒） */
  timeout?: number;
  /** 是否携带凭证 */
  withCredentials?: boolean;
  /** 响应类型 */
  responseType?: 'json' | 'text' | 'blob' | 'arraybuffer';
}

/**
 * HTTP 响应
 */
export interface HttpResponse<T = any> {
  /** 响应数据 */
  data: T;
  /** HTTP 状态码 */
  status: number;
  /** 状态文本 */
  statusText: string;
  /** 响应头 */
  headers: Record<string, string>;
  /** 原始请求配置 */
  config: HttpRequestConfig;
}

/**
 * HTTP 错误
 */
export interface HttpError extends Error {
  /** HTTP 状态码 */
  status?: number;
  /** 状态文本 */
  statusText?: string;
  /** 错误响应数据 */
  data?: any;
  /** 原始请求配置 */
  config?: HttpRequestConfig;
  /** 原始响应对象 */
  response?: HttpResponse;
}

/**
 * 请求拦截器
 */
export type RequestInterceptor = (
  config: HttpRequestConfig
) => HttpRequestConfig | Promise<HttpRequestConfig>;

/**
 * 响应拦截器
 */
export type ResponseInterceptor = <T = any>(
  response: HttpResponse<T>
) => HttpResponse<T> | Promise<HttpResponse<T>>;

/**
 * 错误拦截器
 */
export type ErrorInterceptor = (error: HttpError) => Promise<HttpError>;

/**
 * 拦截器管理器
 */
export interface InterceptorManager {
  /** 添加请求拦截器 */
  request: {
    use: (interceptor: RequestInterceptor) => number;
    eject: (id: number) => void;
  };
  /** 添加响应拦截器 */
  response: {
    use: (interceptor: ResponseInterceptor, errorHandler?: ErrorInterceptor) => number;
    eject: (id: number) => void;
  };
}

/**
 * HTTP 客户端适配器接口
 */
export interface HttpAdapter {
  /**
   * 发送 HTTP 请求
   *
   * @param config - 请求配置
   * @returns 响应 Promise
   */
  request<T = any>(config: HttpRequestConfig): Promise<HttpResponse<T>>;

  /**
   * GET 请求
   *
   * @param url - 请求 URL
   * @param params - 查询参数
   * @param config - 额外配置
   * @returns 响应 Promise
   */
  get<T = any>(
    url: string,
    params?: Record<string, any>,
    config?: Partial<HttpRequestConfig>
  ): Promise<HttpResponse<T>>;

  /**
   * POST 请求
   *
   * @param url - 请求 URL
   * @param data - 请求体
   * @param config - 额外配置
   * @returns 响应 Promise
   */
  post<T = any>(
    url: string,
    data?: any,
    config?: Partial<HttpRequestConfig>
  ): Promise<HttpResponse<T>>;

  /**
   * PUT 请求
   *
   * @param url - 请求 URL
   * @param data - 请求体
   * @param config - 额外配置
   * @returns 响应 Promise
   */
  put<T = any>(
    url: string,
    data?: any,
    config?: Partial<HttpRequestConfig>
  ): Promise<HttpResponse<T>>;

  /**
   * PATCH 请求
   *
   * @param url - 请求 URL
   * @param data - 请求体
   * @param config - 额外配置
   * @returns 响应 Promise
   */
  patch<T = any>(
    url: string,
    data?: any,
    config?: Partial<HttpRequestConfig>
  ): Promise<HttpResponse<T>>;

  /**
   * DELETE 请求
   *
   * @param url - 请求 URL
   * @param config - 额外配置
   * @returns 响应 Promise
   */
  delete<T = any>(
    url: string,
    config?: Partial<HttpRequestConfig>
  ): Promise<HttpResponse<T>>;

  /**
   * 拦截器管理
   */
  interceptors: InterceptorManager;

  /**
   * 设置基础 URL
   *
   * @param baseURL - 基础 URL
   */
  setBaseURL(baseURL: string): void;

  /**
   * 设置默认请求头
   *
   * @param headers - 请求头
   */
  setDefaultHeaders(headers: Record<string, string>): void;

  /**
   * 设置超时时间
   *
   * @param timeout - 超时时间（毫秒）
   */
  setTimeout(timeout: number): void;
}

/**
 * HTTP 客户端工厂配置
 */
export interface HttpAdapterConfig {
  /** 基础 URL */
  baseURL?: string;
  /** 默认超时时间 */
  timeout?: number;
  /** 默认请求头 */
  headers?: Record<string, string>;
  /** 是否携带凭证 */
  withCredentials?: boolean;
}

/**
 * HTTP 客户端工厂函数类型
 */
export type HttpAdapterFactory = (config?: HttpAdapterConfig) => HttpAdapter;

export default HttpAdapter;
