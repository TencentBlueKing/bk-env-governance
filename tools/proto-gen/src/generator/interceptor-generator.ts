/**
 * 拦截器生成器
 * 生成请求和响应拦截器代码
 */

/**
 * 拦截器配置选项
 */
export interface InterceptorOptions {
  /** 是否添加认证头 */
  includeAuth?: boolean;
  /** 认证头名称 */
  authHeaderName?: string;
  /** 认证令牌来源（localStorage、sessionStorage、cookie） */
  authTokenSource?: 'localStorage' | 'sessionStorage' | 'cookie';
  /** 认证令牌键名 */
  authTokenKey?: string;
  /** 是否添加请求 ID */
  includeRequestId?: boolean;
  /** 是否添加时间戳 */
  includeTimestamp?: boolean;
  /** 自定义请求头 */
  customHeaders?: Record<string, string>;
}

/**
 * 生成请求拦截器代码
 *
 * @param options - 拦截器选项
 * @returns 请求拦截器代码
 */
export function generateRequestInterceptor(options: InterceptorOptions = {}): string {
  const {
    includeAuth = true,
    authHeaderName = 'X-Bk-Token',
    authTokenSource = 'localStorage',
    authTokenKey = 'bk_token',
    includeRequestId = true,
    includeTimestamp = false,
    customHeaders = {},
  } = options;

  const lines: string[] = [];

  lines.push('/**');
  lines.push(' * 请求拦截器');
  lines.push(' * 在请求发送前添加必要的头信息');
  lines.push(' */');
  lines.push('export function setupRequestInterceptor(httpClient: HttpAdapter): void {');
  lines.push('  httpClient.interceptors.request.use((config) => {');
  lines.push('    config.headers = config.headers || {};');
  lines.push('');

  // 添加认证头
  if (includeAuth) {
    lines.push('    // 添加认证头');
    switch (authTokenSource) {
      case 'localStorage':
        lines.push(`    const token = localStorage.getItem("${authTokenKey}");`);
        break;
      case 'sessionStorage':
        lines.push(`    const token = sessionStorage.getItem("${authTokenKey}");`);
        break;
      case 'cookie':
        lines.push(`    const token = document.cookie`);
        lines.push(`      .split("; ")`);
        lines.push(`      .find((row) => row.startsWith("${authTokenKey}="))`);
        lines.push(`      ?.split("=")[1];`);
        break;
    }
    lines.push('    if (token) {');
    lines.push(`      config.headers["${authHeaderName}"] = token;`);
    lines.push('    }');
    lines.push('');
  }

  // 添加请求 ID
  if (includeRequestId) {
    lines.push('    // 添加请求 ID（用于追踪）');
    lines.push('    const requestId = `${Date.now()}-${Math.random().toString(36).substr(2, 9)}`;');
    lines.push('    config.headers["X-Request-Id"] = requestId;');
    lines.push('');
  }

  // 添加时间戳
  if (includeTimestamp) {
    lines.push('    // 添加时间戳');
    lines.push('    config.headers["X-Request-Time"] = Date.now().toString();');
    lines.push('');
  }

  // 添加自定义请求头
  if (Object.keys(customHeaders).length > 0) {
    lines.push('    // 添加自定义请求头');
    for (const [key, value] of Object.entries(customHeaders)) {
      lines.push(`    config.headers["${key}"] = "${value}";`);
    }
    lines.push('');
  }

  lines.push('    return config;');
  lines.push('  });');
  lines.push('}');

  return lines.join('\n');
}

/**
 * 生成响应拦截器代码
 *
 * @param options - 拦截器选项
 * @returns 响应拦截器代码
 */
export function generateResponseInterceptor(options: InterceptorOptions = {}): string {
  const lines: string[] = [];

  lines.push('/**');
  lines.push(' * 响应拦截器');
  lines.push(' * 适配蓝鲸新版 HTTP API 协议:');
  lines.push(' * - 成功: {"data": {...}} → 自动解包为 response.data = data.data');
  lines.push(' * - 错误: {"error": {"code", "message", "system", "details"}} → 由错误拦截器处理');
  lines.push(' */');
  lines.push('export function setupResponseInterceptor(httpClient: HttpAdapter): void {');
  lines.push('  httpClient.interceptors.response.use(');
  lines.push('    (response) => {');
  lines.push('      const data = response.data;');
  lines.push('');
  lines.push('      // 自动解包 {"data": ...} 成功响应');
  lines.push('      if (typeof data === "object" && data !== null && "data" in data) {');
  lines.push('        return {');
  lines.push('          ...response,');
  lines.push('          data: data.data,');
  lines.push('        };');
  lines.push('      }');
  lines.push('');
  lines.push('      return response;');
  lines.push('    },');
  lines.push('    async (error) => {');
  lines.push('      // 标准化蓝鲸协议错误信息: {"error": {"code", "message", "system", "details"}}');
  lines.push('      if (error.response?.data?.error) {');
  lines.push('        const errorInfo = error.response.data.error;');
  lines.push('        error.response.data = {');
  lines.push('          code: errorInfo.code || "",');
  lines.push('          message: errorInfo.message || "",');
  lines.push('          system: errorInfo.system || "",');
  lines.push('          details: errorInfo.details || [],');
  lines.push('        };');
  lines.push('      }');
  lines.push('      return Promise.reject(error);');
  lines.push('    }');
  lines.push('  );');
  lines.push('}');

  return lines.join('\n');
}

/**
 * 生成认证错误处理拦截器
 *
 * @returns 认证错误处理拦截器代码
 */
export function generateAuthErrorInterceptor(): string {
  const lines: string[] = [];

  lines.push('/**');
  lines.push(' * 认证错误拦截器');
  lines.push(' * 处理 401/403 错误');
  lines.push(' */');
  lines.push('export function setupAuthErrorInterceptor(httpClient: HttpAdapter): void {');
  lines.push('  httpClient.interceptors.response.use(');
  lines.push('    (response) => response,');
  lines.push('    async (error) => {');
  lines.push('      const status = error?.status || error?.response?.status;');
  lines.push('');
  lines.push('      if (status === 401) {');
  lines.push('        // 未认证：清除令牌，跳转到登录页');
  lines.push('        localStorage.removeItem("bk_token");');
  lines.push('        sessionStorage.removeItem("bk_token");');
  lines.push('');
  lines.push('        // 如果使用 Vue Router');
  lines.push('        // router.push("/login");');
  lines.push('');
  lines.push('        // 或者重定向到登录页');
  lines.push('        // window.location.href = "/login";');
  lines.push('      } else if (status === 403) {');
  lines.push('        // 无权限：显示错误提示');
  lines.push('        console.error("Access denied: insufficient permissions");');
  lines.push('      }');
  lines.push('');
  lines.push('      return Promise.reject(error);');
  lines.push('    }');
  lines.push('  );');
  lines.push('}');

  return lines.join('\n');
}

/**
 * 生成重试拦截器
 *
 * @param maxRetries - 最大重试次数
 * @param retryDelay - 重试延迟（毫秒）
 * @returns 重试拦截器代码
 */
export function generateRetryInterceptor(maxRetries: number = 3, retryDelay: number = 1000): string {
  const lines: string[] = [];

  lines.push('/**');
  lines.push(' * 请求重试拦截器');
  lines.push(' * 对失败的请求进行重试');
  lines.push(' */');
  lines.push('export function setupRetryInterceptor(httpClient: HttpAdapter): void {');
  lines.push('  httpClient.interceptors.response.use(');
  lines.push('    (response) => response,');
  lines.push('    async (error) => {');
  lines.push('      const config = error.config;');
  lines.push('');
  lines.push('      // 检查是否应该重试');
  lines.push('      if (!config || config.retryCount >= ' + maxRetries + ') {');
  lines.push('        return Promise.reject(error);');
  lines.push('      }');
  lines.push('');
  lines.push('      // 只对特定错误重试（网络错误、超时、5xx 错误）');
  lines.push('      const status = error?.status || error?.response?.status;');
  lines.push('      const shouldRetry =');
  lines.push('        !status || // 网络错误');
  lines.push('        status === 408 || // 超时');
  lines.push('        (status >= 500 && status < 600); // 服务器错误');
  lines.push('');
  lines.push('      if (!shouldRetry) {');
  lines.push('        return Promise.reject(error);');
  lines.push('      }');
  lines.push('');
  lines.push('      // 增加重试计数');
  lines.push('      config.retryCount = (config.retryCount || 0) + 1;');
  lines.push('');
  lines.push('      // 延迟后重试');
  lines.push('      await new Promise((resolve) => setTimeout(resolve, ' + retryDelay + '));');
  lines.push('');
  lines.push('      // 重新发送请求');
  lines.push('      return httpClient.request(config);');
  lines.push('    }');
  lines.push('  );');
  lines.push('}');

  return lines.join('\n');
}

/**
 * 生成完整的拦截器模块
 *
 * @param options - 拦截器选项
 * @returns 完整的拦截器模块代码
 */
export function generateInterceptorModule(options: InterceptorOptions = {}): string {
  const parts: string[] = [];

  // 文件头注释
  parts.push('/**');
  parts.push(' * HTTP 拦截器模块');
  parts.push(' * Auto-generated by proto-gen');
  parts.push(' * DO NOT EDIT MANUALLY');
  parts.push(' */');
  parts.push('');
  parts.push('import type { HttpAdapter } from "./http-adapter.interface";');
  parts.push('');

  // 生成请求拦截器
  parts.push(generateRequestInterceptor(options));
  parts.push('');

  // 生成响应拦截器
  parts.push(generateResponseInterceptor(options));
  parts.push('');

  // 生成认证错误拦截器
  parts.push(generateAuthErrorInterceptor());
  parts.push('');

  // 生成重试拦截器
  parts.push(generateRetryInterceptor());
  parts.push('');

  // 生成设置所有拦截器的函数
  parts.push('/**');
  parts.push(' * 设置所有拦截器');
  parts.push(' */');
  parts.push('export function setupAllInterceptors(httpClient: HttpAdapter): void {');
  parts.push('  setupRequestInterceptor(httpClient);');
  parts.push('  setupResponseInterceptor(httpClient);');
  parts.push('  setupAuthErrorInterceptor(httpClient);');
  parts.push('  // setupRetryInterceptor(httpClient); // 可选：启用重试');
  parts.push('}');
  parts.push('');

  // 导出
  parts.push('export default {');
  parts.push('  setupRequestInterceptor,');
  parts.push('  setupResponseInterceptor,');
  parts.push('  setupAuthErrorInterceptor,');
  parts.push('  setupRetryInterceptor,');
  parts.push('  setupAllInterceptors,');
  parts.push('};');

  return parts.join('\n');
}

export default {
  generateRequestInterceptor,
  generateResponseInterceptor,
  generateAuthErrorInterceptor,
  generateRetryInterceptor,
  generateInterceptorModule,
};
