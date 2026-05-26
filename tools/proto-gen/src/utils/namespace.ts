/**
 * 命名空间处理工具
 * 负责处理服务命名空间，避免命名冲突
 */

import type { ServiceDefinition } from '../parser/service-parser.js';
import type { MessageDefinition, EnumDefinition } from '../parser/message-parser.js';

/**
 * 命名空间信息
 */
export interface NamespaceInfo {
  /** 完整命名空间 */
  fullName: string;
  /** 短名称 */
  shortName: string;
  /** 包名部分 */
  packageParts: string[];
  /** 是否有冲突 */
  hasConflict: boolean;
  /** 唯一标识符 */
  uniqueId: string;
}

/**
 * 解析完整限定名
 *
 * @param fullName - 完整限定名（如 "api.v1.credential.CredentialService"）
 * @returns 命名空间信息
 */
export function parseFullyQualifiedName(fullName: string): {
  packageName: string;
  typeName: string;
} {
  const parts = fullName.split('.');
  const typeName = parts[parts.length - 1] || '';
  const packageName = parts.slice(0, -1).join('.');

  return {
    packageName,
    typeName,
  };
}

/**
 * 构建命名空间信息
 *
 * @param service - 服务定义
 * @returns 命名空间信息
 */
export function buildNamespaceInfo(service: ServiceDefinition): NamespaceInfo {
  const packageParts = (service.packageName || '')
    .split('.')
    .filter((part: string) => part.length > 0);

  const fullName = [...packageParts, service.name].join('.');
  const shortName = service.name;

  // 生成唯一标识符
  const uniqueId = fullName.toLowerCase().replace(/\./g, '_');

  return {
    fullName,
    shortName,
    packageParts,
    hasConflict: false,
    uniqueId,
  };
}

/**
 * 检测命名冲突
 *
 * @param services - 服务列表
 * @returns 冲突的服务名称集合
 */
export function detectNameConflicts(services: ServiceDefinition[]): Set<string> {
  const conflicts = new Set<string>();
  const nameCount = new Map<string, number>();

  for (const service of services) {
    const count = nameCount.get(service.name) || 0;
    nameCount.set(service.name, count + 1);

    if (count > 0) {
      conflicts.add(service.name);
    }
  }

  return conflicts;
}

/**
 * 解决命名冲突
 *
 * @param services - 服务列表
 * @returns 服务到唯一名称的映射
 */
export function resolveNameConflicts(
  services: ServiceDefinition[]
): Map<ServiceDefinition, string> {
  const conflicts = detectNameConflicts(services);
  const uniqueNames = new Map<ServiceDefinition, string>();

  for (const service of services) {
    if (conflicts.has(service.name)) {
      // 有冲突，使用包名作为前缀
      const prefix = (service.packageName || '').split('.').pop() || '';
      const uniqueName = prefix ? `${prefix}_${service.name}` : service.name;
      uniqueNames.set(service, uniqueName);
    } else {
      // 无冲突，使用原始名称
      uniqueNames.set(service, service.name);
    }
  }

  return uniqueNames;
}

/**
 * 生成命名空间别名
 *
 * @param service - 服务定义
 * @param includePackage - 是否包含包名
 * @returns 命名空间别名
 */
export function generateNamespaceAlias(
  service: ServiceDefinition,
  includePackage: boolean = true
): string {
  if (!includePackage) {
    return service.name;
  }

  const packageParts = (service.packageName || '').split('.').filter((p: string) => p.length > 0);

  if (packageParts.length === 0) {
    return service.name;
  }

  // 使用最后一个包名部分作为前缀
  const prefix = packageParts[packageParts.length - 1];
  return `${prefix}_${service.name}`;
}

/**
 * 构建命名空间层级
 *
 * @param services - 服务列表
 * @returns 命名空间层级结构
 */
export function buildNamespaceHierarchy(
  services: ServiceDefinition[]
): Map<string, ServiceDefinition[]> {
  const hierarchy = new Map<string, ServiceDefinition[]>();

  for (const service of services) {
    const packageName = service.packageName || 'root';
    const existing = hierarchy.get(packageName) || [];
    existing.push(service);
    hierarchy.set(packageName, existing);
  }

  return hierarchy;
}

/**
 * 获取命名空间路径
 *
 * @param namespace - 命名空间
 * @returns 路径数组
 */
export function getNamespacePath(namespace: string): string[] {
  return namespace.split('.').filter(part => part.length > 0);
}

/**
 * 连接命名空间
 *
 * @param parts - 命名空间部分
 * @returns 完整命名空间
 */
export function joinNamespace(...parts: string[]): string {
  return parts.filter(part => part && part.length > 0).join('.');
}

/**
 * 检查命名空间是否为子命名空间
 *
 * @param child - 子命名空间
 * @param parent - 父命名空间
 * @returns 是否为子命名空间
 */
export function isSubNamespace(child: string, parent: string): boolean {
  if (child === parent) {
    return false;
  }

  return child.startsWith(`${parent}.`);
}

/**
 * 获取相对命名空间
 *
 * @param from - 起始命名空间
 * @param to - 目标命名空间
 * @returns 相对命名空间
 */
export function getRelativeNamespace(from: string, to: string): string {
  const fromParts = getNamespacePath(from);
  const toParts = getNamespacePath(to);

  // 找到公共前缀
  let commonPrefixLength = 0;
  while (
    commonPrefixLength < fromParts.length &&
    commonPrefixLength < toParts.length &&
    fromParts[commonPrefixLength] === toParts[commonPrefixLength]
  ) {
    commonPrefixLength++;
  }

  // 构建相对路径
  const upLevels = fromParts.length - commonPrefixLength;
  const downParts = toParts.slice(commonPrefixLength);

  if (upLevels === 0 && downParts.length === 0) {
    return '.';
  }

  const upPath = Array(upLevels).fill('..').join('.');
  const downPath = downParts.join('.');

  if (upPath && downPath) {
    return `${upPath}.${downPath}`;
  }

  return upPath || downPath;
}

/**
 * 验证命名空间
 *
 * @param namespace - 命名空间
 * @returns 是否有效
 */
export function validateNamespace(namespace: string): boolean {
  if (!namespace || namespace.length === 0) {
    return false;
  }

  const parts = namespace.split('.');

  for (const part of parts) {
    // 检查是否为有效的标识符
    if (!/^[a-zA-Z_][a-zA-Z0-9_]*$/.test(part)) {
      return false;
    }
  }

  return true;
}

/**
 * 标准化命名空间
 *
 * @param namespace - 命名空间
 * @returns 标准化后的命名空间
 */
export function normalizeNamespace(namespace: string): string {
  return namespace
    .split('.')
    .filter(part => part && part.length > 0)
    .map(part => part.trim())
    .join('.');
}

/**
 * 生成命名空间导入路径
 *
 * @param namespace - 命名空间
 * @param baseUrl - 基础 URL
 * @returns 导入路径
 */
export function generateNamespaceImportPath(
  namespace: string,
  baseUrl: string = '@/api'
): string {
  const parts = getNamespacePath(namespace);
  return `${baseUrl}/${parts.join('/')}`;
}

/**
 * 创建命名空间别名映射
 *
 * @param messages - 消息定义列表
 * @param enums - 枚举定义列表
 * @returns 类型名到别名的映射
 */
export function createTypeAliasMap(
  messages: MessageDefinition[],
  enums: EnumDefinition[]
): Map<string, string> {
  const aliasMap = new Map<string, string>();
  const nameCount = new Map<string, number>();

  // 统计名称出现次数
  for (const message of messages) {
    const count = nameCount.get(message.name) || 0;
    nameCount.set(message.name, count + 1);
  }

  for (const enumDef of enums) {
    const count = nameCount.get(enumDef.name) || 0;
    nameCount.set(enumDef.name, count + 1);
  }

  // 为冲突的名称生成别名
  for (const message of messages) {
    if ((nameCount.get(message.name) || 0) > 1) {
      const packagePrefix = message.fullName.split('.').slice(0, -1).pop() || '';
      const alias = packagePrefix ? `${packagePrefix}_${message.name}` : message.name;
      aliasMap.set(message.fullName, alias);
    }
  }

  for (const enumDef of enums) {
    if ((nameCount.get(enumDef.name) || 0) > 1) {
      const packagePrefix = enumDef.fullName.split('.').slice(0, -1).pop() || '';
      const alias = packagePrefix ? `${packagePrefix}_${enumDef.name}` : enumDef.name;
      aliasMap.set(enumDef.fullName, alias);
    }
  }

  return aliasMap;
}

export default {
  parseFullyQualifiedName,
  buildNamespaceInfo,
  detectNameConflicts,
  resolveNameConflicts,
  generateNamespaceAlias,
  buildNamespaceHierarchy,
  getNamespacePath,
  joinNamespace,
  isSubNamespace,
  getRelativeNamespace,
  validateNamespace,
  normalizeNamespace,
  generateNamespaceImportPath,
  createTypeAliasMap,
};
