/**
 * 路径参数解析器
 * 负责处理 HTTP 路径中的参数替换逻辑
 */

import type { HttpAnnotation } from '../parser/annotation-parser.js';
import { extractPathParams } from '../parser/annotation-parser.js';

/**
 * 路径参数信息
 */
export interface PathParam {
  /** 参数名 */
  name: string;
  /** 参数在路径中的位置 */
  index: number;
  /** 是否为嵌套字段（例如 user.id） */
  isNested: boolean;
  /** 嵌套路径（如果是嵌套字段） */
  nestedPath?: string[];
}

/**
 * 解析路径中的所有参数
 */
export function parsePathParams(path: string): PathParam[] {
  const params: PathParam[] = [];
  const regex = /\{([^}]+)\}/g;
  let match: RegExpExecArray | null;
  let index = 0;

  while ((match = regex.exec(path)) !== null) {
    const fullParam = match[1];
    const isNested = fullParam.includes('.');

    params.push({
      name: fullParam,
      index: index++,
      isNested,
      nestedPath: isNested ? fullParam.split('.') : undefined,
    });
  }

  return params;
}

/**
 * 生成路径参数替换代码
 * 将 "/api/v1/spaces/{space_id}/credentials" 转换为参数化代码
 */
export function generatePathReplacementCode(
  path: string,
  requestParamName: string = 'request'
): string {
  const params = parsePathParams(path);

  if (params.length === 0) {
    return `'${path}'`;
  }

  // 使用模板字符串生成替换代码
  let code = '`' + path;

  for (const param of params) {
    const placeholder = `{${param.name}}`;
    const accessor = generateParamAccessor(param, requestParamName);
    code = code.replace(placeholder, `\${${accessor}}`);
  }

  code += '`';

  return code;
}

/**
 * 生成参数访问器代码
 */
function generateParamAccessor(param: PathParam, requestParamName: string): string {
  if (param.isNested && param.nestedPath) {
    // 嵌套字段：request.user.id
    return `${requestParamName}.${param.nestedPath.join('.')}`;
  }
  // 简单字段：request.space_id
  return `${requestParamName}.${param.name}`;
}

/**
 * 验证请求对象是否包含所有必需的路径参数
 */
export function generatePathParamsValidation(
  path: string,
  requestParamName: string = 'request'
): string[] {
  const params = parsePathParams(path);
  const validations: string[] = [];

  for (const param of params) {
    const accessor = generateParamAccessor(param, requestParamName);
    validations.push(
      `if (${accessor} === undefined || ${accessor} === null) {
  throw new Error('Missing required path parameter: ${param.name}');
}`
    );
  }

  return validations;
}

/**
 * 提取路径的静态部分和动态部分
 */
export function splitPathSegments(path: string): Array<{ type: 'static' | 'param'; value: string }> {
  const segments: Array<{ type: 'static' | 'param'; value: string }> = [];
  const regex = /\{([^}]+)\}|([^{]+)/g;
  let match: RegExpExecArray | null;

  while ((match = regex.exec(path)) !== null) {
    if (match[1]) {
      // 动态参数
      segments.push({ type: 'param', value: match[1] });
    } else if (match[2]) {
      // 静态部分
      segments.push({ type: 'static', value: match[2] });
    }
  }

  return segments;
}

/**
 * 构建 URL 路径（运行时函数）
 * 这个函数会被包含在生成的代码中
 */
export function buildUrlPath(template: string, params: Record<string, unknown>): string {
  let path = template;

  for (const [key, value] of Object.entries(params)) {
    const placeholder = `{${key}}`;
    if (path.includes(placeholder)) {
      path = path.replace(placeholder, encodeURIComponent(String(value)));
    }
  }

  return path;
}

/**
 * 生成 buildUrlPath 辅助函数的代码
 */
export function generateBuildUrlPathHelper(): string {
  return `
/**
 * 构建 URL 路径，替换路径参数
 * @param template - 路径模板
 * @param params - 参数对象
 * @returns 替换后的路径
 */
function buildUrlPath(template: string, params: Record<string, unknown>): string {
  let path = template;

  for (const [key, value] of Object.entries(params)) {
    const placeholder = \`{\${key}}\`;
    if (path.includes(placeholder)) {
      path = path.replace(placeholder, encodeURIComponent(String(value)));
    }
  }

  return path;
}
`.trim();
}

/**
 * 检查路径是否需要参数替换
 */
export function needsPathReplacement(path: string): boolean {
  return /\{[^}]+\}/.test(path);
}

/**
 * 获取路径中的所有参数名
 */
export function getPathParamNames(path: string): string[] {
  return extractPathParams(path);
}

/**
 * 生成路径参数类型定义
 */
export function generatePathParamsType(path: string): string | null {
  const params = parsePathParams(path);

  if (params.length === 0) {
    return null;
  }

  const properties = params.map(param => {
    const fieldName = param.isNested ? param.nestedPath![0] : param.name;
    return `${fieldName}: string | number`;
  });

  return `{ ${properties.join('; ')} }`;
}

/**
 * 转换路径为 OpenAPI 风格
 * /api/v1/spaces/{space_id} => /api/v1/spaces/:space_id
 */
export function toOpenApiPath(path: string): string {
  return path.replace(/\{([^}]+)\}/g, ':$1');
}

/**
 * 转换路径为 Express 风格
 * /api/v1/spaces/{space_id} => /api/v1/spaces/:space_id
 */
export function toExpressPath(path: string): string {
  return toOpenApiPath(path);
}

/**
 * 提取路径的基础路径（不含参数）
 */
export function getBasePath(path: string): string {
  // 移除所有参数后的部分
  return path.split('{')[0];
}

/**
 * 合并基础 URL 和路径
 */
export function joinUrl(baseUrl: string, path: string): string {
  // 移除 baseUrl 末尾的斜杠
  const cleanBaseUrl = baseUrl.replace(/\/$/, '');
  // 确保 path 以斜杠开头
  const cleanPath = path.startsWith('/') ? path : `/${path}`;

  return `${cleanBaseUrl}${cleanPath}`;
}

export default {
  parsePathParams,
  generatePathReplacementCode,
  generatePathParamsValidation,
  splitPathSegments,
  buildUrlPath,
  generateBuildUrlPathHelper,
  needsPathReplacement,
  getPathParamNames,
  generatePathParamsType,
  toOpenApiPath,
  toExpressPath,
  getBasePath,
  joinUrl,
};
