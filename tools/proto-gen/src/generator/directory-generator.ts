/**
 * 目录结构生成器
 * 负责生成镜像 proto 包结构的目录结构
 */

import type { ProtoFile } from '../parser/proto-reader.js';
import type { ServiceDefinition } from '../parser/service-parser.js';

/**
 * 目录结构节点
 */
export interface DirectoryNode {
  /** 目录名称 */
  name: string;
  /** 完整路径 */
  path: string;
  /** 子目录 */
  children: DirectoryNode[];
  /** 该目录下的服务 */
  services: ServiceDefinition[];
  /** 是否为叶子节点 */
  isLeaf: boolean;
}

/**
 * 从 proto 包名构建目录结构
 *
 * @param packageName - proto 包名（如 "api.v1.credential"）
 * @returns 目录路径数组（如 ["api", "v1", "credential"]）
 */
export function buildDirectoryPath(packageName: string): string[] {
  if (!packageName) {
    return [];
  }

  return packageName.split('.').filter(part => part.length > 0);
}

/**
 * 从服务定义构建目录树
 *
 * @param services - 服务定义列表
 * @returns 目录树根节点
 */
export function buildDirectoryTree(services: ServiceDefinition[]): DirectoryNode {
  const root: DirectoryNode = {
    name: '',
    path: '',
    children: [],
    services: [],
    isLeaf: false,
  };

  for (const service of services) {
    const parts = buildDirectoryPath(service.packageName);

    insertServiceIntoTree(root, parts, service, 0);
  }

  return root;
}

/**
 * 将服务插入目录树
 *
 * @param node - 当前节点
 * @param parts - 路径部分
 * @param service - 服务定义
 * @param depth - 当前深度
 */
function insertServiceIntoTree(
  node: DirectoryNode,
  parts: string[],
  service: ServiceDefinition,
  depth: number
): void {
  if (depth >= parts.length) {
    // 已到达目标深度，添加服务
    node.services.push(service);
    node.isLeaf = true;
    return;
  }

  const currentPart = parts[depth];

  // 查找或创建子节点
  let child = node.children.find(c => c.name === currentPart);

  if (!child) {
    const childPath = node.path ? `${node.path}/${currentPart}` : currentPart;
    child = {
      name: currentPart,
      path: childPath,
      children: [],
      services: [],
      isLeaf: false,
    };
    node.children.push(child);
  }

  // 递归插入
  insertServiceIntoTree(child, parts, service, depth + 1);
}

/**
 * 获取所有叶子节点（包含服务的目录）
 *
 * @param node - 根节点
 * @returns 叶子节点列表
 */
export function getLeafNodes(node: DirectoryNode): DirectoryNode[] {
  const leaves: DirectoryNode[] = [];

  function traverse(n: DirectoryNode): void {
    if (n.isLeaf && n.services.length > 0) {
      leaves.push(n);
    }

    for (const child of n.children) {
      traverse(child);
    }
  }

  traverse(node);
  return leaves;
}

/**
 * 获取所有目录路径
 *
 * @param node - 根节点
 * @returns 目录路径列表
 */
export function getAllDirectoryPaths(node: DirectoryNode): string[] {
  const paths: string[] = [];

  function traverse(n: DirectoryNode): void {
    if (n.path) {
      paths.push(n.path);
    }

    for (const child of n.children) {
      traverse(child);
    }
  }

  traverse(node);
  return paths;
}

/**
 * 生成目录创建命令
 *
 * @param basePath - 基础路径
 * @param node - 目录树根节点
 * @returns 目录创建命令列表
 */
export function generateDirectoryCommands(
  basePath: string,
  node: DirectoryNode
): string[] {
  const paths = getAllDirectoryPaths(node);

  return paths.map(path => {
    const fullPath = `${basePath}/${path}`;
    return `mkdir -p ${fullPath}`;
  });
}

/**
 * 按服务名组织服务
 *
 * @param services - 服务定义列表
 * @returns 服务名到服务的映射
 */
export function organizeServicesByName(
  services: ServiceDefinition[]
): Map<string, ServiceDefinition> {
  const map = new Map<string, ServiceDefinition>();

  for (const service of services) {
    const serviceName = service.name.toLowerCase();
    map.set(serviceName, service);
  }

  return map;
}

/**
 * 生成目录结构描述
 *
 * @param node - 目录树根节点
 * @param indent - 缩进级别
 * @returns 目录结构描述
 */
export function describeDirectoryStructure(
  node: DirectoryNode,
  indent: number = 0
): string {
  const lines: string[] = [];
  const prefix = '  '.repeat(indent);

  if (node.name) {
    const serviceCount = node.services.length;
    const suffix = serviceCount > 0 ? ` (${serviceCount} services)` : '';
    lines.push(`${prefix}${node.name}/${suffix}`);
  }

  for (const child of node.children) {
    lines.push(describeDirectoryStructure(child, indent + 1));
  }

  return lines.join('\n');
}

/**
 * 验证目录结构
 *
 * @param node - 目录树根节点
 * @returns 验证结果
 */
export function validateDirectoryStructure(node: DirectoryNode): {
  valid: boolean;
  errors: string[];
} {
  const errors: string[] = [];

  function traverse(n: DirectoryNode): void {
    // 检查名称
    if (n.name && !/^[a-zA-Z0-9_-]+$/.test(n.name)) {
      errors.push(`Invalid directory name: ${n.name}`);
    }

    // 检查路径
    if (n.path && n.path.includes('..')) {
      errors.push(`Invalid directory path: ${n.path}`);
    }

    // 检查服务
    if (n.isLeaf && n.services.length === 0) {
      errors.push(`Leaf node ${n.path} has no services`);
    }

    for (const child of n.children) {
      traverse(child);
    }
  }

  traverse(node);

  return {
    valid: errors.length === 0,
    errors,
  };
}

export default {
  buildDirectoryPath,
  buildDirectoryTree,
  getLeafNodes,
  getAllDirectoryPaths,
  generateDirectoryCommands,
  organizeServicesByName,
  describeDirectoryStructure,
  validateDirectoryStructure,
};
