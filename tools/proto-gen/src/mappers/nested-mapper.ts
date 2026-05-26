/**
 * 嵌套消息处理器
 * 负责处理 proto 消息中的嵌套类型结构
 */

import type { MessageDefinition, FieldDefinition } from '../parser/message-parser.js';

/**
 * 嵌套类型信息
 */
export interface NestedTypeInfo {
  /** TypeScript 类型名称 */
  typeName: string;
  /** 是否为嵌套类型 */
  isNested: boolean;
  /** 嵌套深度 */
  depth: number;
  /** 父消息路径 */
  parentPath: string[];
  /** 是否为数组类型 */
  isArray: boolean;
}

/**
 * 最大嵌套深度警告阈值
 */
const MAX_NESTED_DEPTH_WARNING = 5;

/**
 * 解析嵌套类型信息
 *
 * @param field - 字段定义
 * @param parentMessage - 父消息定义
 * @param allMessages - 所有消息定义
 * @returns 嵌套类型信息
 */
export function parseNestedType(
  field: FieldDefinition,
  parentMessage: MessageDefinition,
  allMessages: MessageDefinition[]
): NestedTypeInfo {
  const typeName = resolveNestedTypeName(field.type, parentMessage, allMessages);
  const depth = calculateNestedDepth(field.type, allMessages);

  // 发出深度警告
  if (depth > MAX_NESTED_DEPTH_WARNING) {
    console.warn(
      `⚠️  Warning: Field "${field.name}" in message "${parentMessage.name}" ` +
        `has nested depth of ${depth}, which exceeds the recommended maximum of ${MAX_NESTED_DEPTH_WARNING}. ` +
        `This may indicate overly complex data structures.`
    );
  }

  return {
    typeName,
    isNested: isNestedMessage(field.type, allMessages),
    depth,
    parentPath: getParentPath(parentMessage),
    isArray: field.repeated,
  };
}

/**
 * 解析嵌套类型名称
 *
 * @param typeName - 原始类型名称
 * @param parentMessage - 父消息定义
 * @param allMessages - 所有消息定义
 * @returns 解析后的 TypeScript 类型名称
 */
export function resolveNestedTypeName(
  typeName: string,
  parentMessage: MessageDefinition,
  allMessages: MessageDefinition[]
): string {
  // 首先尝试在父消息的嵌套类型中查找
  for (const nested of parentMessage.nestedMessages) {
    if (nested.name === typeName || nested.fullName === typeName) {
      return nested.name;
    }
  }

  // 然后在所有消息中查找
  for (const message of allMessages) {
    if (message.name === typeName || message.fullName === typeName) {
      return message.name;
    }
  }

  // 如果找不到，返回原始类型名
  return typeName;
}

/**
 * 判断类型是否为嵌套消息
 *
 * @param typeName - 类型名称
 * @param allMessages - 所有消息定义
 * @returns 是否为嵌套消息
 */
export function isNestedMessage(typeName: string, allMessages: MessageDefinition[]): boolean {
  return allMessages.some(
    (message) => message.name === typeName || message.fullName === typeName
  );
}

/**
 * 计算嵌套深度
 *
 * @param typeName - 类型名称
 * @param allMessages - 所有消息定义
 * @param visited - 已访问的类型集合（用于检测循环引用）
 * @returns 嵌套深度
 */
export function calculateNestedDepth(
  typeName: string,
  allMessages: MessageDefinition[],
  visited: Set<string> = new Set()
): number {
  // 防止循环引用导致无限递归
  if (visited.has(typeName)) {
    return 0;
  }

  // 查找消息定义
  const message = allMessages.find(
    (m) => m.name === typeName || m.fullName === typeName
  );

  if (!message) {
    return 0;
  }

  visited.add(typeName);

  // 计算所有字段的最大嵌套深度
  let maxDepth = 0;
  for (const field of message.fields) {
    const fieldMessage = allMessages.find(
      (m) => m.name === field.type || m.fullName === field.type
    );

    if (fieldMessage) {
      const fieldDepth = calculateNestedDepth(field.type, allMessages, new Set(visited));
      maxDepth = Math.max(maxDepth, fieldDepth);
    }
  }

  return maxDepth + 1;
}

/**
 * 获取父消息路径
 *
 * @param message - 消息定义
 * @returns 父消息路径数组
 */
export function getParentPath(message: MessageDefinition): string[] {
  return message.fullName.split('.');
}

/**
 * 收集消息的所有嵌套类型
 *
 * @param message - 消息定义
 * @param allMessages - 所有消息定义
 * @returns 嵌套类型集合
 */
export function collectNestedTypes(
  message: MessageDefinition,
  allMessages: MessageDefinition[]
): Set<string> {
  const nestedTypes = new Set<string>();

  function traverse(msg: MessageDefinition): void {
    for (const field of msg.fields) {
      if (isNestedMessage(field.type, allMessages)) {
        nestedTypes.add(field.type);

        // 递归处理嵌套类型
        const nestedMessage = allMessages.find(
          (m) => m.name === field.type || m.fullName === field.type
        );
        if (nestedMessage && !nestedTypes.has(field.type)) {
          traverse(nestedMessage);
        }
      }
    }

    // 处理消息内部的嵌套消息
    for (const nested of msg.nestedMessages) {
      nestedTypes.add(nested.name);
      traverse(nested);
    }
  }

  traverse(message);
  return nestedTypes;
}

/**
 * 扁平化嵌套消息结构
 *
 * @param message - 消息定义
 * @returns 扁平化的消息列表
 */
export function flattenNestedMessages(message: MessageDefinition): MessageDefinition[] {
  const flattened: MessageDefinition[] = [message];

  function traverse(msg: MessageDefinition): void {
    for (const nested of msg.nestedMessages) {
      flattened.push(nested);
      traverse(nested);
    }
  }

  traverse(message);
  return flattened;
}

export default {
  parseNestedType,
  resolveNestedTypeName,
  isNestedMessage,
  calculateNestedDepth,
  getParentPath,
  collectNestedTypes,
  flattenNestedMessages,
  MAX_NESTED_DEPTH_WARNING,
};
