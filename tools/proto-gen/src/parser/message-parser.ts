/**
 * Proto 消息解析器
 * 负责从 proto 文件中解析 message 定义
 */

import protobuf from 'protobufjs';
import type { ProtoFile } from './proto-reader.js';
import type { ProtoCommentMap } from './comment-extractor.js';

/**
 * 字段定义
 */
export interface FieldDefinition {
  /** 字段名 */
  name: string;
  /** 字段类型 */
  type: string;
  /** 字段 ID */
  id: number;
  /** 是否为重复字段 */
  repeated: boolean;
  /** 是否为可选字段 */
  optional: boolean;
  /** 是否为 Map 字段 */
  isMap: boolean;
  /** Map 键类型 (如果是 Map) */
  mapKeyType?: string;
  /** Map 值类型 (如果是 Map) */
  mapValueType?: string;
  /** 字段注释 */
  comment?: string;
  /** 原始字段对象 */
  raw: protobuf.Field;
}

/**
 * 消息定义
 */
export interface MessageDefinition {
  /** 消息名 */
  name: string;
  /** 消息的完整限定名 */
  fullName: string;
  /** 字段列表 */
  fields: FieldDefinition[];
  /** 嵌套消息 */
  nestedMessages: MessageDefinition[];
  /** 嵌套枚举 */
  nestedEnums: EnumDefinition[];
  /** 消息注释 */
  comment?: string;
  /** 是否为 Map Entry（内部类型） */
  isMapEntry: boolean;
  /** 原始消息对象 */
  raw: protobuf.Type;
}

/**
 * 枚举定义
 */
export interface EnumDefinition {
  /** 枚举名 */
  name: string;
  /** 枚举的完整限定名 */
  fullName: string;
  /** 枚举值 */
  values: Array<{ name: string; value: number; comment?: string }>;
  /** 枚举注释 */
  comment?: string;
  /** 原始枚举对象 */
  raw: protobuf.Enum;
}

/**
 * 从 proto 文件中解析所有消息
 */
export function parseMessages(protoFile: ProtoFile): MessageDefinition[] {
  const messages: MessageDefinition[] = [];
  const commentMap = protoFile.commentMap;

  function traverse(namespace: protobuf.NamespaceBase, parentPath: string = ''): void {
    if (!namespace.nested) {
      return;
    }

    for (const [name, nested] of Object.entries(namespace.nested)) {
      const currentPath = parentPath ? `${parentPath}.${name}` : name;

      if (nested instanceof protobuf.Type) {
        // 跳过 Map Entry 类型（这些是内部类型）
        if (!isMapEntry(nested)) {
          messages.push(parseMessage(nested, currentPath, commentMap));
        }
      } else if (nested instanceof protobuf.Namespace && !(nested instanceof protobuf.Service)) {
        traverse(nested, currentPath);
      }
    }
  }

  // 只遍历目标包，而不是整个 root（避免包含 google.protobuf 等导入的类型）
  const targetNamespace = protoFile.packageName
    ? protoFile.root.lookup(protoFile.packageName)
    : protoFile.root;

  if (targetNamespace && targetNamespace instanceof protobuf.Namespace) {
    traverse(targetNamespace, protoFile.packageName);
  }

  return messages;
}

/**
 * 解析单个消息
 */
function parseMessage(
  message: protobuf.Type,
  fullName: string,
  commentMap?: ProtoCommentMap,
): MessageDefinition {
  const fields: FieldDefinition[] = [];
  const nestedMessages: MessageDefinition[] = [];
  const nestedEnums: EnumDefinition[] = [];

  // 解析字段
  for (const field of message.fieldsArray) {
    fields.push(parseField(field, message.name, commentMap));
  }

  // 解析嵌套类型
  if (message.nested) {
    for (const [name, nested] of Object.entries(message.nested)) {
      const nestedFullName = `${fullName}.${name}`;

      if (nested instanceof protobuf.Type && !isMapEntry(nested)) {
        nestedMessages.push(parseMessage(nested, nestedFullName, commentMap));
      } else if (nested instanceof protobuf.Enum) {
        nestedEnums.push(parseEnum(nested, nestedFullName, commentMap));
      }
    }
  }

  const rawComment = commentMap?.messages.get(message.name);
  const comment = rawComment ?? message.comment ?? undefined;

  return {
    name: message.name,
    fullName,
    fields,
    nestedMessages,
    nestedEnums,
    comment,
    isMapEntry: isMapEntry(message),
    raw: message,
  };
}

/**
 * 解析单个字段
 */
function parseField(
  field: protobuf.Field,
  parentMessageName?: string,
  commentMap?: ProtoCommentMap,
): FieldDefinition {
  // 检查是否为 Map 字段
  const isMapField = field instanceof protobuf.MapField;

  let mapKeyType: string | undefined;
  let mapValueType: string | undefined;

  if (isMapField) {
    const mapField = field as protobuf.MapField;
    mapKeyType = mapField.keyType;
    mapValueType = mapField.type;
  }

  const rawComment = parentMessageName
    ? commentMap?.fields.get(`${parentMessageName}.${field.name}`)
    : undefined;
  const comment = rawComment ?? field.comment ?? undefined;

  return {
    name: field.name,
    type: field.type,
    id: field.id,
    repeated: field.repeated ?? false,
    optional: field.optional ?? false,
    isMap: isMapField,
    mapKeyType,
    mapValueType,
    comment,
    raw: field,
  };
}

/**
 * 从 proto 文件中解析所有枚举
 */
export function parseEnums(protoFile: ProtoFile): EnumDefinition[] {
  const enums: EnumDefinition[] = [];
  const commentMap = protoFile.commentMap;

  function traverse(namespace: protobuf.NamespaceBase, parentPath: string = ''): void {
    if (!namespace.nested) {
      return;
    }

    for (const [name, nested] of Object.entries(namespace.nested)) {
      const currentPath = parentPath ? `${parentPath}.${name}` : name;

      if (nested instanceof protobuf.Enum) {
        enums.push(parseEnum(nested, currentPath, commentMap));
      } else if (nested instanceof protobuf.Namespace && !(nested instanceof protobuf.Service)) {
        traverse(nested, currentPath);
      }
    }
  }

  // 只遍历目标包，而不是整个 root（避免包含 google.protobuf 等导入的类型）
  const targetNamespace = protoFile.packageName
    ? protoFile.root.lookup(protoFile.packageName)
    : protoFile.root;

  if (targetNamespace && targetNamespace instanceof protobuf.Namespace) {
    traverse(targetNamespace, protoFile.packageName);
  }

  return enums;
}

/**
 * 解析单个枚举
 */
function parseEnum(
  enumType: protobuf.Enum,
  fullName: string,
  commentMap?: ProtoCommentMap,
): EnumDefinition {
  const values = Object.entries(enumType.values).map(([name, value]) => {
    const rawValueComment = commentMap?.enumValues.get(`${enumType.name}.${name}`);
    return {
      name,
      value,
      comment: rawValueComment ?? enumType.comments?.[name] ?? undefined,
    };
  });

  const rawComment = commentMap?.enums.get(enumType.name);
  const comment = rawComment ?? enumType.comment ?? undefined;

  return {
    name: enumType.name,
    fullName,
    values,
    comment,
    raw: enumType,
  };
}

/**
 * 检查消息是否为 Map Entry
 */
function isMapEntry(message: protobuf.Type): boolean {
  return message.name.endsWith('Entry') && message.fields && Object.keys(message.fields).length === 2;
}

/**
 * 根据名称查找消息
 */
export function findMessage(protoFile: ProtoFile, messageName: string): MessageDefinition | null {
  const messages = parseMessages(protoFile);
  return findMessageInList(messages, messageName);
}

/**
 * 在消息列表中查找消息（递归）
 */
function findMessageInList(messages: MessageDefinition[], messageName: string): MessageDefinition | null {
  for (const message of messages) {
    if (message.name === messageName || message.fullName === messageName) {
      return message;
    }

    // 递归搜索嵌套消息
    const nested = findMessageInList(message.nestedMessages, messageName);
    if (nested) {
      return nested;
    }
  }

  return null;
}

/**
 * 获取消息的所有依赖类型
 */
export function getMessageDependencies(message: MessageDefinition): Set<string> {
  const dependencies = new Set<string>();

  for (const field of message.fields) {
    if (!field.isMap) {
      dependencies.add(field.type);
    } else {
      if (field.mapKeyType) {
        dependencies.add(field.mapKeyType);
      }
      if (field.mapValueType) {
        dependencies.add(field.mapValueType);
      }
    }
  }

  return dependencies;
}

export default {
  parseMessages,
  parseMessage,
  parseEnums,
  parseEnum,
  findMessage,
  getMessageDependencies,
};
