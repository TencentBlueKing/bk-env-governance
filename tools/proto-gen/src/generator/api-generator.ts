/**
 * API 方法生成器
 * 负责生成 API 客户端代码（api.ts 文件）
 */

import { BaseGenerator, type GeneratorContext, type GeneratedFile } from './base-generator.js';
import { parseServices, type ServiceDefinition, type RpcMethod } from '../parser/service-parser.js';
import {
  extractHttpAnnotation,
  extractPathParams,
  getDefaultHttpAnnotation,
  type HttpAnnotation,
} from '../parser/annotation-parser.js';
import { generatePathReplacementCode, needsPathReplacement } from '../utils/path-resolver.js';
import { generateMethodJsDoc } from './jsdoc-generator.js';

/** 返回 void 的 protobuf 类型 */
const EMPTY_RESPONSE_TYPES = ['google.protobuf.Empty'];

/**
 * API 方法生成器
 */
export class ApiGenerator extends BaseGenerator {
  getName(): string {
    return 'API Generator';
  }

  generate(context: GeneratorContext): GeneratedFile[] {
    const services = parseServices(context.protoFile);

    if (services.length === 0) {
      return [];
    }

    const files: GeneratedFile[] = [];

    for (const service of services) {
      const file = this.generateServiceApiFile(service, context);
      files.push(file);
    }

    return files;
  }

  /**
   * 为单个服务生成 API 文件
   */
  private generateServiceApiFile(
    service: ServiceDefinition,
    context: GeneratorContext
  ): GeneratedFile {
    const { protoFile, config } = context;

    // 生成文件头部
    const header = this.generateFileHeader(protoFile);

    // 生成导入语句
    const typesDir = protoFile.fileName.toLowerCase() + 'service';
    const typesPath = typesDir === service.name.toLowerCase() ? './types' : `../${typesDir}/types`;
    const imports = this.generateApiImports(service, typesPath);

    // 生成 API 方法
    const methods = service.methods
      .map(method => this.generateApiMethod(method, service))
      .join('\n\n');

    // 生成 API 对象导出
    const apiExport = this.generateApiExport(service);

    // 组合内容
    const content = [header, imports, methods, apiExport].filter(Boolean).join('\n\n');

    // 确定输出路径
    const serviceName = service.name.toLowerCase();
    const relativePath = `${serviceName}/api.ts`;

    return {
      relativePath,
      content,
      type: 'api',
    };
  }

  /**
   * 生成 API 导入语句
   */
  private generateApiImports(service: ServiceDefinition, typesPath: string): string {
    const imports = [];

    // 导入请求配置类型，供调用方按需覆盖超时、取消策略等
    imports.push({
      names: ['AxiosRequestConfig'],
      from: 'axios',
      isType: true,
    });

    // 导入 HTTP 客户端
    imports.push({
      names: ['httpClient'],
      from: '../http-client',
      isType: false,
    });

    // 导入类型定义（排除 Empty 类型，因为这些方法返回 void）
    const types = new Set<string>();
    for (const method of service.methods) {
      types.add(method.requestType);
      if (!isEmptyResponse(method.responseType)) {
        types.add(method.responseType);
      }
    }

    if (types.size > 0) {
      imports.push({
        names: Array.from(types),
        from: typesPath,
        isType: true,
      });
    }

    return this.generateImports(imports);
  }

  /**
   * 生成单个 API 方法
   */
  private generateApiMethod(method: RpcMethod, service: ServiceDefinition): string {
    // 提取或生成 HTTP 注解
    const httpAnnotation = extractHttpAnnotation(method) ?? getDefaultHttpAnnotation(method);

    // 生成 JSDoc
    const jsDoc = this.config.generateJsDoc
      ? generateMethodJsDoc(method, httpAnnotation, { async: true })
      : '';

    // 生成方法签名
    const methodName = this.config.namingConvention === 'camelCase'
      ? toCamelCase(method.name)
      : method.name;

    // Empty 响应类型映射为 void（对应 HTTP 204 No Content）
    const returnType = isEmptyResponse(method.responseType) ? 'void' : method.responseType;

    const signature = `export async function ${methodName}(
  request: ${method.requestType},
  options?: AxiosRequestConfig
): Promise<${returnType}>`;

    // 生成方法体
    const body = this.generateMethodBody(method, httpAnnotation);

    // 组合
    const parts = [jsDoc, `${signature} {`, this.indent(body), '}'].filter(Boolean);

    return parts.join('\n');
  }

  /**
   * 生成方法体
   */
  private generateMethodBody(method: RpcMethod, httpAnnotation: HttpAnnotation): string {
    const lines: string[] = [];
    const httpMethod = httpAnnotation.method.toLowerCase();
    const voidReturn = isEmptyResponse(method.responseType);
    const returnType = voidReturn ? 'void' : method.responseType;

    // 提取路径参数名，用于从 request 中排除
    const pathParams = extractPathParams(httpAnnotation.path);

    // 生成 URL
    const urlCode = this.generateUrlCode(httpAnnotation);
    lines.push(`const url = ${urlCode};`);

    // 发起请求 - 根据 HTTP 方法生成不同的调用方式
    lines.push('');
    if (httpMethod === 'get' || httpMethod === 'delete') {
      // GET/DELETE: 排除路径参数后作为 query params
      if (pathParams.length > 0) {
        // eslint-disable-next-line @typescript-eslint/no-unused-vars
        lines.push(`const { ${pathParams.join(', ')}, ...params } = request;`);
        lines.push('const config = {');
        lines.push('  ...options,');
        lines.push('  params,');
        lines.push('};');
      } else {
        lines.push('const config = {');
        lines.push('  ...options,');
        lines.push('  params: request,');
        lines.push('};');
      }
      lines.push('');
      if (voidReturn) {
        lines.push(`await httpClient.${httpMethod}(url, config);`);
      } else {
        lines.push(`const response = await httpClient.${httpMethod}<${returnType}>(url, config);`);
      }
    } else {
      // POST/PUT/PATCH: 排除路径参数后作为 body
      const bodyVar = pathParams.length > 0 ? 'body' : 'request';
      if (pathParams.length > 0) {
        // eslint-disable-next-line @typescript-eslint/no-unused-vars
        lines.push(`const { ${pathParams.join(', ')}, ...body } = request;`);
      }

      if (httpAnnotation.body === '*' || !httpAnnotation.body) {
        // 整个请求对象作为 body（排除路径参数后）
        if (voidReturn) {
          lines.push(`await httpClient.${httpMethod}(url, ${bodyVar}, options);`);
        } else {
          lines.push(`const response = await httpClient.${httpMethod}<${returnType}>(url, ${bodyVar}, options);`);
        }
      } else {
        // 特定字段作为 body
        if (voidReturn) {
          lines.push(`await httpClient.${httpMethod}(url, request.${httpAnnotation.body}, options);`);
        } else {
          lines.push(`const response = await httpClient.${httpMethod}<${returnType}>(url, request.${httpAnnotation.body}, options);`);
        }
      }
    }

    // 返回响应（void 方法无需返回）
    if (!voidReturn) {
      lines.push('return response.data;');
    }

    return lines.join('\n');
  }

  /**
   * 生成 URL 代码
   */
  private generateUrlCode(httpAnnotation: HttpAnnotation): string {
    const path = httpAnnotation.path;

    if (needsPathReplacement(path)) {
      return generatePathReplacementCode(path, 'request');
    }

    return `'${path}'`;
  }

  /**
   * 生成 API 对象导出
   */
  private generateApiExport(service: ServiceDefinition): string {
    const serviceName = service.name.toLowerCase();
    const methods = service.methods.map(m => {
      const methodName = this.config.namingConvention === 'camelCase'
        ? toCamelCase(m.name)
        : m.name;
      return `  ${methodName}`;
    });

    return `
/**
 * ${service.name} API 客户端
 */
export const ${serviceName}Api = {
${methods.join(',\n')},
};

export default ${serviceName}Api;
`.trim();
  }
}

/**
 * 检查响应类型是否为 Empty（对应 HTTP 204 No Content，应返回 void）
 */
function isEmptyResponse(responseType: string): boolean {
  return EMPTY_RESPONSE_TYPES.includes(responseType);
}

/**
 * 将 snake_case 转换为 camelCase
 */
function toCamelCase(str: string): string {
  return str.replace(/_([a-z])/g, (_, letter) => letter.toUpperCase());
}

/**
 * 创建 API 生成器实例
 */
export function createApiGenerator(context: GeneratorContext): ApiGenerator {
  return new ApiGenerator(context.config);
}

export default ApiGenerator;
