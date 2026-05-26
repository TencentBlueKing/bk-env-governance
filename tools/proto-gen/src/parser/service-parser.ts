/**
 * Proto 服务解析器
 * 负责从 proto 文件中提取服务定义和 RPC 方法
 */

import protobuf from 'protobufjs';
import type { ProtoFile } from './proto-reader.js';
import type { ProtoCommentMap } from './comment-extractor.js';

/**
 * RPC 方法定义
 */
export interface RpcMethod {
  /** 方法名 */
  name: string;
  /** 请求类型 */
  requestType: string;
  /** 响应类型 */
  responseType: string;
  /** 方法注释 */
  comment?: string;
  /** 是否为客户端流 */
  requestStream: boolean;
  /** 是否为服务端流 */
  responseStream: boolean;
  /** 原始方法对象 */
  raw: protobuf.Method;
}

/**
 * 服务定义
 */
export interface ServiceDefinition {
  /** 服务名 */
  name: string;
  /** 服务的完整限定名（包括包名） */
  fullName: string;
  /** 包名（从 fullName 提取） */
  packageName: string;
  /** 服务注释 */
  comment?: string;
  /** RPC 方法列表 */
  methods: RpcMethod[];
  /** 原始服务对象 */
  raw: protobuf.Service;
}

/**
 * 从 proto 文件中解析所有服务
 */
export function parseServices(protoFile: ProtoFile): ServiceDefinition[] {
  const services: ServiceDefinition[] = [];
  const commentMap = protoFile.commentMap;

  // 递归遍历 proto root 查找服务
  function traverse(namespace: protobuf.NamespaceBase, parentPath: string = ''): void {
    if (!namespace.nested) {
      return;
    }

    for (const [name, nested] of Object.entries(namespace.nested)) {
      const currentPath = parentPath ? `${parentPath}.${name}` : name;

      if (nested instanceof protobuf.Service) {
        services.push(parseService(nested, currentPath, commentMap));
      } else if (nested instanceof protobuf.Namespace) {
        traverse(nested, currentPath);
      }
    }
  }

  traverse(protoFile.root, protoFile.packageName);

  return services;
}

/**
 * 解析单个服务
 */
function parseService(
  service: protobuf.Service,
  fullName: string,
  commentMap?: ProtoCommentMap,
): ServiceDefinition {
  const methods: RpcMethod[] = [];

  // 解析所有方法
  for (const method of service.methodsArray) {
    methods.push(parseMethod(method, service.name, commentMap));
  }

  // 从 fullName 提取 packageName
  const packageName = extractPackageName(fullName, service.name);

  const rawComment = commentMap?.services.get(service.name);
  const comment = rawComment ?? service.comment ?? undefined;

  return {
    name: service.name,
    fullName,
    packageName,
    comment,
    methods,
    raw: service,
  };
}

/**
 * 从完整名称中提取包名
 */
function extractPackageName(fullName: string, serviceName: string): string {
  if (!fullName.includes('.')) {
    return '';
  }

  const parts = fullName.split('.');
  // 移除最后的服务名部分
  const packageParts = parts.slice(0, -1);
  return packageParts.join('.');
}

/**
 * 解析单个 RPC 方法
 */
function parseMethod(
  method: protobuf.Method,
  serviceName?: string,
  commentMap?: ProtoCommentMap,
): RpcMethod {
  const rawComment = serviceName
    ? commentMap?.rpcs.get(`${serviceName}.${method.name}`)
    : undefined;
  const comment = rawComment ?? method.comment ?? undefined;

  return {
    name: method.name,
    requestType: method.requestType,
    responseType: method.responseType,
    comment,
    requestStream: method.requestStream ?? false,
    responseStream: method.responseStream ?? false,
    raw: method,
  };
}

/**
 * 根据服务名查找服务
 */
export function findService(protoFile: ProtoFile, serviceName: string): ServiceDefinition | null {
  const services = parseServices(protoFile);
  return services.find(s => s.name === serviceName || s.fullName === serviceName) ?? null;
}

/**
 * 检查服务是否包含指定方法
 */
export function hasMethod(service: ServiceDefinition, methodName: string): boolean {
  return service.methods.some(m => m.name === methodName);
}

/**
 * 获取服务的所有请求/响应类型
 */
export function getServiceTypes(service: ServiceDefinition): Set<string> {
  const types = new Set<string>();

  for (const method of service.methods) {
    types.add(method.requestType);
    types.add(method.responseType);
  }

  return types;
}

/**
 * 检查服务是否包含流式方法
 */
export function hasStreamingMethods(service: ServiceDefinition): boolean {
  return service.methods.some(m => m.requestStream || m.responseStream);
}

/**
 * 过滤出非流式方法
 */
export function getNonStreamingMethods(service: ServiceDefinition): RpcMethod[] {
  return service.methods.filter(m => !m.requestStream && !m.responseStream);
}

/**
 * 根据方法名查找方法
 */
export function findMethod(service: ServiceDefinition, methodName: string): RpcMethod | null {
  return service.methods.find(m => m.name === methodName) ?? null;
}

export default {
  parseServices,
  parseService,
  findService,
  hasMethod,
  getServiceTypes,
  hasStreamingMethods,
  getNonStreamingMethods,
  findMethod,
};
