/**
 * 响应转换器生成器
 * 生成响应数据转换代码，处理 Timestamp 等特殊类型
 */

/**
 * 转换器配置选项
 */
export interface TransformerOptions {
  /** 是否转换 Timestamp */
  convertTimestamp?: boolean;
  /** 是否转换 Duration */
  convertDuration?: boolean;
  /** 是否转换 Empty */
  convertEmpty?: boolean;
  /** 是否递归转换嵌套对象 */
  recursive?: boolean;
}

/**
 * 生成 Timestamp 转换函数
 *
 * @returns Timestamp 转换函数代码
 */
export function generateTimestampConverter(): string {
  const lines: string[] = [];

  lines.push('/**');
  lines.push(' * 将 Timestamp 对象转换为 Date');
  lines.push(' * @param timestamp - Timestamp 对象或 ISO 8601 字符串');
  lines.push(' * @returns Date 对象');
  lines.push(' */');
  lines.push('export function convertTimestamp(timestamp: any): Date {');
  lines.push('  if (!timestamp) {');
  lines.push('    return new Date();');
  lines.push('  }');
  lines.push('');
  lines.push('  // 如果已经是 Date 对象');
  lines.push('  if (timestamp instanceof Date) {');
  lines.push('    return timestamp;');
  lines.push('  }');
  lines.push('');
  lines.push('  // 如果是字符串（ISO 8601 格式）');
  lines.push('  if (typeof timestamp === "string") {');
  lines.push('    return new Date(timestamp);');
  lines.push('  }');
  lines.push('');
  lines.push('  // 如果是 protobuf Timestamp 格式 { seconds: number, nanos: number }');
  lines.push('  if (typeof timestamp === "object" && "seconds" in timestamp) {');
  lines.push('    const seconds = Number(timestamp.seconds) || 0;');
  lines.push('    const nanos = Number(timestamp.nanos) || 0;');
  lines.push('    const milliseconds = seconds * 1000 + nanos / 1000000;');
  lines.push('    return new Date(milliseconds);');
  lines.push('  }');
  lines.push('');
  lines.push('  // 如果是 Unix 时间戳（数字）');
  lines.push('  if (typeof timestamp === "number") {');
  lines.push('    // 判断是秒还是毫秒');
  lines.push('    const isMilliseconds = timestamp > 10000000000;');
  lines.push('    return new Date(isMilliseconds ? timestamp : timestamp * 1000);');
  lines.push('  }');
  lines.push('');
  lines.push('  return new Date();');
  lines.push('}');

  return lines.join('\n');
}

/**
 * 生成 Duration 转换函数
 *
 * @returns Duration 转换函数代码
 */
export function generateDurationConverter(): string {
  const lines: string[] = [];

  lines.push('/**');
  lines.push(' * 将 Duration 对象转换为毫秒数');
  lines.push(' * @param duration - Duration 对象或字符串');
  lines.push(' * @returns 毫秒数');
  lines.push(' */');
  lines.push('export function convertDuration(duration: any): number {');
  lines.push('  if (!duration) {');
  lines.push('    return 0;');
  lines.push('  }');
  lines.push('');
  lines.push('  // 如果已经是数字');
  lines.push('  if (typeof duration === "number") {');
  lines.push('    return duration;');
  lines.push('  }');
  lines.push('');
  lines.push('  // 如果是字符串格式 "3.000000000s"');
  lines.push('  if (typeof duration === "string") {');
  lines.push('    const match = duration.match(/^(\\d+)(?:\\.(\\d+))?s$/);');
  lines.push('    if (match) {');
  lines.push('      const seconds = parseInt(match[1], 10);');
  lines.push('      const nanos = match[2] ? parseInt(match[2].padEnd(9, "0"), 10) : 0;');
  lines.push('      return seconds * 1000 + nanos / 1000000;');
  lines.push('    }');
  lines.push('    return 0;');
  lines.push('  }');
  lines.push('');
  lines.push('  // 如果是对象格式 { seconds: number, nanos: number }');
  lines.push('  if (typeof duration === "object" && "seconds" in duration) {');
  lines.push('    const seconds = Number(duration.seconds) || 0;');
  lines.push('    const nanos = Number(duration.nanos) || 0;');
  lines.push('    return seconds * 1000 + nanos / 1000000;');
  lines.push('  }');
  lines.push('');
  lines.push('  return 0;');
  lines.push('}');

  return lines.join('\n');
}

/**
 * 生成递归转换函数
 *
 * @param options - 转换选项
 * @returns 递归转换函数代码
 */
export function generateRecursiveTransformer(options: TransformerOptions = {}): string {
  const {
    convertTimestamp = true,
    convertDuration = true,
    convertEmpty = true,
  } = options;

  const lines: string[] = [];

  lines.push('/**');
  lines.push(' * 递归转换响应数据中的特殊类型');
  lines.push(' * @param data - 响应数据');
  lines.push(' * @returns 转换后的数据');
  lines.push(' */');
  lines.push('export function transformResponse<T = any>(data: any): T {');
  lines.push('  if (data === null || data === undefined) {');
  lines.push('    return data;');
  lines.push('  }');
  lines.push('');
  lines.push('  // 处理数组');
  lines.push('  if (Array.isArray(data)) {');
  lines.push('    return data.map((item) => transformResponse(item)) as any;');
  lines.push('  }');
  lines.push('');
  lines.push('  // 处理对象');
  lines.push('  if (typeof data === "object") {');
  lines.push('    const transformed: any = {};');
  lines.push('');
  lines.push('    for (const [key, value] of Object.entries(data)) {');

  if (convertTimestamp) {
    lines.push('      // 检测 Timestamp 字段（通常以 _at, _time 结尾，或包含 timestamp）');
    lines.push('      const isTimestampField =');
    lines.push('        key.endsWith("_at") ||');
    lines.push('        key.endsWith("_time") ||');
    lines.push('        key.includes("timestamp") ||');
    lines.push('        key === "createdAt" ||');
    lines.push('        key === "updatedAt";');
    lines.push('');
    lines.push('      if (isTimestampField && value !== null && value !== undefined) {');
    lines.push('        transformed[key] = convertTimestamp(value);');
    lines.push('        continue;');
    lines.push('      }');
    lines.push('');
  }

  if (convertDuration) {
    lines.push('      // 检测 Duration 字段');
    lines.push('      const isDurationField = key.includes("duration") || key.includes("timeout");');
    lines.push('');
    lines.push('      if (isDurationField && value !== null && value !== undefined) {');
    lines.push('        transformed[key] = convertDuration(value);');
    lines.push('        continue;');
    lines.push('      }');
    lines.push('');
  }

  if (convertEmpty) {
    lines.push('      // 处理 Empty 类型（空对象）');
    lines.push('      if (typeof value === "object" && value !== null && Object.keys(value).length === 0) {');
    lines.push('        transformed[key] = null;');
    lines.push('        continue;');
    lines.push('      }');
    lines.push('');
  }

  lines.push('      // 递归处理嵌套对象');
  lines.push('      transformed[key] = transformResponse(value);');
  lines.push('    }');
  lines.push('');
  lines.push('    return transformed as T;');
  lines.push('  }');
  lines.push('');
  lines.push('  return data;');
  lines.push('}');

  return lines.join('\n');
}

/**
 * 生成响应转换器设置函数
 *
 * @param options - 转换选项
 * @returns 设置响应转换器的代码
 */
export function generateResponseTransformerSetup(options: TransformerOptions = {}): string {
  const lines: string[] = [];

  lines.push('/**');
  lines.push(' * 设置响应转换器');
  lines.push(' * 在 HTTP 客户端的响应拦截器中使用');
  lines.push(' */');
  lines.push('export function setupResponseTransformer(httpClient: HttpAdapter): void {');
  lines.push('  httpClient.interceptors.response.use(');
  lines.push('    (response) => {');
  lines.push('      // 转换响应数据');
  lines.push('      if (response.data) {');
  lines.push('        response.data = transformResponse(response.data);');
  lines.push('      }');
  lines.push('      return response;');
  lines.push('    },');
  lines.push('    (error) => {');
  lines.push('      // 错误情况下也尝试转换错误数据');
  lines.push('      if (error.response?.data) {');
  lines.push('        error.response.data = transformResponse(error.response.data);');
  lines.push('      }');
  lines.push('      return Promise.reject(error);');
  lines.push('    }');
  lines.push('  );');
  lines.push('}');

  return lines.join('\n');
}

/**
 * 生成完整的响应转换器模块
 *
 * @param options - 转换选项
 * @returns 完整的响应转换器模块代码
 */
export function generateResponseTransformerModule(options: TransformerOptions = {}): string {
  const parts: string[] = [];

  // 文件头注释
  parts.push('/**');
  parts.push(' * 响应转换器模块');
  parts.push(' * Auto-generated by proto-gen');
  parts.push(' * DO NOT EDIT MANUALLY');
  parts.push(' */');
  parts.push('');
  parts.push('import type { HttpAdapter } from "./http-adapter.interface";');
  parts.push('');

  // 生成 Timestamp 转换函数
  if (options.convertTimestamp !== false) {
    parts.push(generateTimestampConverter());
    parts.push('');
  }

  // 生成 Duration 转换函数
  if (options.convertDuration !== false) {
    parts.push(generateDurationConverter());
    parts.push('');
  }

  // 生成递归转换函数
  parts.push(generateRecursiveTransformer(options));
  parts.push('');

  // 生成设置函数
  parts.push(generateResponseTransformerSetup(options));
  parts.push('');

  // 导出
  parts.push('export default {');
  if (options.convertTimestamp !== false) {
    parts.push('  convertTimestamp,');
  }
  if (options.convertDuration !== false) {
    parts.push('  convertDuration,');
  }
  parts.push('  transformResponse,');
  parts.push('  setupResponseTransformer,');
  parts.push('};');

  return parts.join('\n');
}

export default {
  generateTimestampConverter,
  generateDurationConverter,
  generateRecursiveTransformer,
  generateResponseTransformerSetup,
  generateResponseTransformerModule,
};
