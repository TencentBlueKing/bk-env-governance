/**
 * HTTP 注解提取器
 * 负责解析 google.api.http 注解
 */

import protobuf from 'protobufjs';
import type { RpcMethod } from './service-parser.js';

/**
 * HTTP 方法类型
 */
export type HttpMethod = 'GET' | 'POST' | 'PUT' | 'DELETE' | 'PATCH';

/**
 * HTTP 注解信息
 */
export interface HttpAnnotation {
  /** HTTP 方法 */
  method: HttpMethod;
  /** URL 路径模板 */
  path: string;
  /** 请求体字段（body 参数） */
  body?: string;
  /** 响应体字段 */
  responseBody?: string;
  /** 额外绑定（additional_bindings） */
  additionalBindings?: HttpAnnotation[];
}

/**
 * 从 RPC 方法中提取 HTTP 注解
 */
export function extractHttpAnnotation(method: RpcMethod): HttpAnnotation | null {
  // 首先尝试从 parsedOptions 中获取（这是 protobufjs 解析后的结构化选项）
  if (method.raw.parsedOptions) {
    for (const optionObj of method.raw.parsedOptions) {
      if (optionObj['(google.api.http)']) {
        const httpOption = optionObj['(google.api.http)'];
        if (typeof httpOption === 'object') {
          return parseHttpOption(httpOption as Record<string, unknown>);
        }
      }
    }
  }

  // 回退到旧的解析方式（兼容性）
  const options = method.raw.options;

  if (!options || typeof options !== 'object') {
    return null;
  }

  // 查找 google.api.http 选项
  const httpOption = (options as Record<string, unknown>)['(google.api.http)'];

  if (!httpOption || typeof httpOption !== 'object') {
    return null;
  }

  return parseHttpOption(httpOption as Record<string, unknown>);
}

/**
 * 解析 HTTP 选项对象
 */
function parseHttpOption(httpOption: Record<string, unknown>): HttpAnnotation | null {
  // HTTP 方法和路径可能以不同形式存在
  const methodMappings: [HttpMethod, string][] = [
    ['GET', 'get'],
    ['POST', 'post'],
    ['PUT', 'put'],
    ['DELETE', 'delete'],
    ['PATCH', 'patch'],
  ];

  for (const [method, key] of methodMappings) {
    const path = httpOption[key];
    if (typeof path === 'string') {
      return {
        method,
        path,
        body: parseBody(httpOption['body']),
        responseBody: parseBody(httpOption['response_body']),
        additionalBindings: parseAdditionalBindings(httpOption['additional_bindings']),
      };
    }
  }

  return null;
}

/**
 * 解析 body 参数
 */
function parseBody(body: unknown): string | undefined {
  if (typeof body === 'string') {
    return body === '*' ? '*' : body;
  }
  return undefined;
}

/**
 * 解析额外绑定
 */
function parseAdditionalBindings(bindings: unknown): HttpAnnotation[] | undefined {
  if (!Array.isArray(bindings)) {
    return undefined;
  }

  const parsed: HttpAnnotation[] = [];
  for (const binding of bindings) {
    if (typeof binding === 'object' && binding !== null) {
      const annotation = parseHttpOption(binding as Record<string, unknown>);
      if (annotation) {
        parsed.push(annotation);
      }
    }
  }

  return parsed.length > 0 ? parsed : undefined;
}

/**
 * 提取路径参数
 * 例如："/api/v1/spaces/{space_id}/credentials/{id}" => ["space_id", "id"]
 */
export function extractPathParams(path: string): string[] {
  const params: string[] = [];
  const regex = /\{([^}]+)\}/g;
  let match: RegExpExecArray | null;

  while ((match = regex.exec(path)) !== null) {
    params.push(match[1]);
  }

  return params;
}

/**
 * 检查路径是否包含参数
 */
export function hasPathParams(path: string): boolean {
  return /\{[^}]+\}/.test(path);
}

/**
 * 验证 HTTP 注解的完整性
 */
export function validateHttpAnnotation(annotation: HttpAnnotation): {
  valid: boolean;
  errors: string[];
} {
  const errors: string[] = [];

  if (!annotation.method) {
    errors.push('HTTP method is required');
  }

  if (!annotation.path) {
    errors.push('HTTP path is required');
  }

  if (annotation.path && !annotation.path.startsWith('/')) {
    errors.push('HTTP path must start with /');
  }

  // 验证 GET/DELETE 方法不应该有 body
  if ((annotation.method === 'GET' || annotation.method === 'DELETE') && annotation.body) {
    errors.push(`${annotation.method} method should not have a body`);
  }

  return {
    valid: errors.length === 0,
    errors,
  };
}

/**
 * 从方法中提取所有 HTTP 注解（包括额外绑定）
 */
export function extractAllHttpAnnotations(method: RpcMethod): HttpAnnotation[] {
  const primary = extractHttpAnnotation(method);

  if (!primary) {
    return [];
  }

  const annotations = [primary];

  if (primary.additionalBindings) {
    annotations.push(...primary.additionalBindings);
  }

  return annotations;
}

/**
 * 获取默认的 HTTP 注解（如果 proto 中未定义）
 */
export function getDefaultHttpAnnotation(method: RpcMethod): HttpAnnotation {
  // 根据方法名推断 HTTP 方法
  const methodName = method.name.toLowerCase();

  let httpMethod: HttpMethod = 'POST';
  if (methodName.startsWith('get') || methodName.startsWith('list')) {
    httpMethod = 'GET';
  } else if (methodName.startsWith('update') || methodName.startsWith('edit')) {
    httpMethod = 'PUT';
  } else if (methodName.startsWith('delete') || methodName.startsWith('remove')) {
    httpMethod = 'DELETE';
  } else if (methodName.startsWith('create') || methodName.startsWith('add')) {
    httpMethod = 'POST';
  }

  // 生成默认路径
  const path = `/${method.name}`;

  return {
    method: httpMethod,
    path,
    body: (httpMethod === 'POST' || httpMethod === 'PUT') ? '*' : undefined,
  };
}

/**
 * 检查是否应该将请求参数放在 URL 中
 */
export function shouldUseQueryParams(annotation: HttpAnnotation): boolean {
  return annotation.method === 'GET' || annotation.method === 'DELETE';
}

/**
 * 检查是否应该将请求参数放在请求体中
 */
export function shouldUseBody(annotation: HttpAnnotation): boolean {
  return (
    (annotation.method === 'POST' ||
      annotation.method === 'PUT' ||
      annotation.method === 'PATCH') &&
    annotation.body !== undefined
  );
}

export default {
  extractHttpAnnotation,
  extractPathParams,
  hasPathParams,
  validateHttpAnnotation,
  extractAllHttpAnnotations,
  getDefaultHttpAnnotation,
  shouldUseQueryParams,
  shouldUseBody,
};
