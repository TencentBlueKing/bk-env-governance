/**
 * 错误处理生成器
 * 生成标准化的错误处理代码
 */

/**
 * 标准化错误对象接口（工具内部使用）
 */
export interface StandardError {
  /** HTTP 状态码 */
  status: number;
  /** 错误消息 */
  message: string;
  /** 蓝鲸统一错误大类枚举（如 INVALID_ARGUMENT, NOT_FOUND） */
  code?: string;
  /** 产生错误的系统标识 */
  system?: string;
  /** 详细错误信息（可选） */
  details?: any;
  /** 原始错误对象 */
  raw?: any;
}

/**
 * 错误处理选项
 */
export interface ErrorHandlerOptions {
  /** 是否包含详细错误信息 */
  includeDetails?: boolean;
  /** 是否记录错误到控制台 */
  logErrors?: boolean;
  /** 自定义错误消息映射 */
  customMessages?: Record<number, string>;
  /** 是否抛出原始错误 */
  throwRawError?: boolean;
}

/**
 * 生成错误处理函数代码
 *
 * @param options - 错误处理选项
 * @returns 错误处理函数代码
 */
export function generateErrorHandler(options: ErrorHandlerOptions = {}): string {
  const {
    includeDetails = true,
    logErrors = true,
    customMessages = {},
    throwRawError = false,
  } = options;

  const lines: string[] = [];

  // 生成标准化错误接口（适配蓝鲸新版 HTTP API 协议）
  lines.push('/**');
  lines.push(' * 标准化错误对象');
  lines.push(' * 适配蓝鲸新版 HTTP API 协议: {"error": {"code", "message", "system", "details"}}');
  lines.push(' */');
  lines.push('export interface ApiError {');
  lines.push('  /** HTTP 状态码 */');
  lines.push('  status: number;');
  lines.push('  /** 错误消息 */');
  lines.push('  message: string;');
  lines.push('  /** 蓝鲸统一错误大类枚举 */');
  lines.push('  code?: string;');
  lines.push('  /** 产生错误的系统标识 */');
  lines.push('  system?: string;');
  if (includeDetails) {
    lines.push('  /** 错误详情列表，包含服务级错误码 */');
    lines.push('  details?: Array<{ code: string; message: string }>;');
  }
  lines.push('  raw?: any;');
  lines.push('}');
  lines.push('');

  // 生成错误处理函数
  lines.push('/**');
  lines.push(' * 处理 HTTP 错误并标准化为统一格式');
  lines.push(' * @param error - 原始错误对象');
  lines.push(' * @returns 标准化错误对象');
  lines.push(' */');
  lines.push('export function handleHttpError(error: any): ApiError {');

  if (logErrors) {
    lines.push('  // 记录错误到控制台（仅开发环境）');
    lines.push('  if (process.env.NODE_ENV === "development") {');
    lines.push('    console.error("[API Error]", error);');
    lines.push('  }');
    lines.push('');
  }

  lines.push('  // 提取蓝鲸协议错误信息: {"error": {"code", "message", "system", "details"}}');
  lines.push('  const status = error?.response?.status || error?.status || 500;');
  lines.push('  const errorInfo = error?.response?.data?.error;');
  lines.push('  let message = errorInfo?.message || error?.response?.data?.message || error?.message || "Unknown error";');
  lines.push('');

  // 添加自定义消息映射
  if (Object.keys(customMessages).length > 0) {
    lines.push('  // 应用自定义错误消息');
    lines.push('  const customMessages: Record<number, string> = {');
    for (const [code, msg] of Object.entries(customMessages)) {
      lines.push(`    ${code}: "${msg}",`);
    }
    lines.push('  };');
    lines.push('');
    lines.push('  if (status in customMessages) {');
    lines.push('    message = customMessages[status];');
    lines.push('  }');
    lines.push('');
  }

  // 生成标准化错误对象
  lines.push('  const apiError: ApiError = {');
  lines.push('    status,');
  lines.push('    message,');
  lines.push('    code: errorInfo?.code || error?.code,');
  lines.push('    system: errorInfo?.system,');
  if (includeDetails) {
    lines.push('    details: errorInfo?.details,');
  }
  if (throwRawError) {
    lines.push('    raw: error,');
  }
  lines.push('  };');
  lines.push('');
  lines.push('  return apiError;');
  lines.push('}');

  return lines.join('\n');
}

/**
 * 生成错误类型守卫函数
 *
 * @returns 类型守卫代码
 */
export function generateErrorTypeGuards(): string {
  const lines: string[] = [];

  lines.push('/**');
  lines.push(' * 检查错误是否为网络错误');
  lines.push(' */');
  lines.push('export function isNetworkError(error: ApiError): boolean {');
  lines.push('  return error.status === 0 || error.message.includes("Network");');
  lines.push('}');
  lines.push('');

  lines.push('/**');
  lines.push(' * 检查错误是否为超时错误');
  lines.push(' */');
  lines.push('export function isTimeoutError(error: ApiError): boolean {');
  lines.push('  return error.status === 408 || error.message.includes("timeout");');
  lines.push('}');
  lines.push('');

  lines.push('/**');
  lines.push(' * 检查错误是否为认证错误');
  lines.push(' */');
  lines.push('export function isAuthError(error: ApiError): boolean {');
  lines.push('  return error.status === 401 || error.status === 403;');
  lines.push('}');
  lines.push('');

  lines.push('/**');
  lines.push(' * 检查错误是否为服务器错误');
  lines.push(' */');
  lines.push('export function isServerError(error: ApiError): boolean {');
  lines.push('  return error.status >= 500 && error.status < 600;');
  lines.push('}');
  lines.push('');

  lines.push('/**');
  lines.push(' * 检查错误是否为客户端错误');
  lines.push(' */');
  lines.push('export function isClientError(error: ApiError): boolean {');
  lines.push('  return error.status >= 400 && error.status < 500;');
  lines.push('}');

  return lines.join('\n');
}

/**
 * 生成完整的错误处理模块
 *
 * @param options - 错误处理选项
 * @returns 完整的错误处理模块代码
 */
export function generateErrorHandlerModule(options: ErrorHandlerOptions = {}): string {
  const parts: string[] = [];

  // 文件头注释
  parts.push('/**');
  parts.push(' * API 错误处理模块');
  parts.push(' * Auto-generated by proto-gen');
  parts.push(' * DO NOT EDIT MANUALLY');
  parts.push(' */');
  parts.push('');

  // 生成错误处理函数
  parts.push(generateErrorHandler(options));
  parts.push('');

  // 生成类型守卫
  parts.push(generateErrorTypeGuards());
  parts.push('');

  // 导出所有函数
  parts.push('export default {');
  parts.push('  handleHttpError,');
  parts.push('  isNetworkError,');
  parts.push('  isTimeoutError,');
  parts.push('  isAuthError,');
  parts.push('  isServerError,');
  parts.push('  isClientError,');
  parts.push('};');

  return parts.join('\n');
}

/**
 * 生成错误处理的使用示例
 *
 * @returns 使用示例代码
 */
export function generateErrorHandlerUsageExample(): string {
  const lines: string[] = [];

  lines.push('/**');
  lines.push(' * 错误处理使用示例：');
  lines.push(' *');
  lines.push(' * ```typescript');
  lines.push(' * import { handleHttpError, isAuthError } from "./error-handler";');
  lines.push(' *');
  lines.push(' * try {');
  lines.push(' *   const response = await apiClient.get("/users");');
  lines.push(' *   return response.data;');
  lines.push(' * } catch (error) {');
  lines.push(' *   const apiError = handleHttpError(error);');
  lines.push(' *');
  lines.push(' *   if (isAuthError(apiError)) {');
  lines.push(' *     // 处理认证错误');
  lines.push(' *     router.push("/login");');
  lines.push(' *   }');
  lines.push(' *');
  lines.push(' *   throw apiError;');
  lines.push(' * }');
  lines.push(' * ```');
  lines.push(' */');

  return lines.join('\n');
}

export default {
  generateErrorHandler,
  generateErrorTypeGuards,
  generateErrorHandlerModule,
  generateErrorHandlerUsageExample,
};
