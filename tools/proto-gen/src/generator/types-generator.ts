/**
 * 类型定义生成器
 * 负责生成 types.ts 文件，包含所有 proto 消息的 TypeScript 接口定义
 */

import type { MessageDefinition, EnumDefinition, FieldDefinition } from '../parser/message-parser.js';
import { mapScalarType } from '../mappers/scalar-mapper.js';
import { mapWellKnownType } from '../mappers/well-known-types.js';
import { parseMapType } from '../mappers/map-mapper.js';
import { generateEnum } from './enum-generator.js';

/**
 * 类型生成器选项
 */
export interface TypesGeneratorOptions {
  /** 是否包含注释 */
  includeComments?: boolean;
  /** 是否导出所有类型 */
  exportAll?: boolean;
  /** 是否使用 snake_case 命名 */
  useSnakeCase?: boolean;
  /** 是否生成枚举 */
  includeEnums?: boolean;
}

/**
 * 生成 types.ts 文件内容
 *
 * @param messages - 消息定义列表
 * @param enums - 枚举定义列表
 * @param options - 生成选项
 * @returns types.ts 文件内容
 */
export function generateTypesFile(
  messages: MessageDefinition[],
  enums: EnumDefinition[],
  options: TypesGeneratorOptions = {}
): string {
  const {
    includeComments = true,
    exportAll = true,
    includeEnums = true,
  } = options;

  const lines: string[] = [];

  // 文件头注释
  lines.push('/**');
  lines.push(' * Auto-generated TypeScript type definitions');
  lines.push(' * Generated from proto files');
  lines.push(' * DO NOT EDIT MANUALLY');
  lines.push(' */');
  lines.push('');

  // 生成枚举
  if (includeEnums && enums.length > 0) {
    lines.push('// ========================================');
    lines.push('// Enums');
    lines.push('// ========================================');
    lines.push('');

    for (const enumDef of enums) {
      lines.push(generateEnum(enumDef, { export: exportAll, includeComments }));
      lines.push('');
    }

    lines.push('');
  }

  // 生成消息接口
  if (messages.length > 0) {
    lines.push('// ========================================');
    lines.push('// Message Interfaces');
    lines.push('// ========================================');
    lines.push('');

    for (const message of messages) {
      lines.push(generateMessageInterface(message, messages, options));
      lines.push('');
    }
  }

  return lines.join('\n');
}

/**
 * 生成单个消息的 TypeScript 接口
 *
 * @param message - 消息定义
 * @param allMessages - 所有消息定义（用于类型解析）
 * @param options - 生成选项
 * @returns TypeScript 接口代码
 */
export function generateMessageInterface(
  message: MessageDefinition,
  allMessages: MessageDefinition[],
  options: TypesGeneratorOptions = {}
): string {
  const {
    includeComments = true,
    exportAll = true,
  } = options;

  const lines: string[] = [];

  // 添加消息注释
  if (includeComments && message.comment) {
    const commentText = message.comment.replace(/\n/g, ' ');
    lines.push(`/** ${commentText} */`);
  }

  // 接口定义开始
  const exportKeyword = exportAll ? 'export ' : '';
  lines.push(`${exportKeyword}interface ${message.name} {`);

  // 生成字段
  const allMessageNames = allMessages.map((m) => m.name);
  for (const field of message.fields) {
    const fieldCode = generateFieldDefinition(field, allMessageNames, includeComments);
    lines.push(`  ${fieldCode}`);
  }

  // 接口定义结束
  lines.push('}');

  return lines.join('\n');
}

/**
 * 生成字段定义
 *
 * @param field - 字段定义
 * @param allMessageNames - 所有消息名称列表
 * @param includeComments - 是否包含注释
 * @returns 字段定义代码
 */
export function generateFieldDefinition(
  field: FieldDefinition,
  allMessageNames: string[],
  includeComments: boolean = true
): string {
  const lines: string[] = [];

  // 添加字段注释
  if (includeComments && field.comment) {
    lines.push(`/** ${field.comment} */`);
  }

  // 解析字段类型
  const fieldType = resolveFieldType(field, allMessageNames);

  // 可选修饰符
  const optionalModifier = field.optional ? '?' : '';

  // 字段定义
  lines.push(`${field.name}${optionalModifier}: ${fieldType};`);

  return lines.join('\n  ');
}

/**
 * 解析字段的 TypeScript 类型
 *
 * @param field - 字段定义
 * @param allMessageNames - 所有消息名称列表
 * @returns TypeScript 类型字符串
 */
export function resolveFieldType(
  field: FieldDefinition,
  allMessageNames: string[]
): string {
  let baseType: string;

  // 处理 Map 类型
  if (field.isMap && field.mapKeyType && field.mapValueType) {
    const mapInfo = parseMapType(field.mapKeyType, field.mapValueType, allMessageNames);
    baseType = mapInfo.recordType;
  } else {
    // 尝试标量类型
    const scalarType = mapScalarType(field.type);
    if (scalarType) {
      baseType = scalarType;
    } else {
      // 尝试众所周知类型
      const wellKnownType = mapWellKnownType(field.type);
      if (wellKnownType) {
        baseType = wellKnownType;
      } else {
        // 自定义消息类型
        baseType = field.type;
      }
    }
  }

  // 处理重复字段（数组）
  if (field.repeated) {
    return `${baseType}[]`;
  }

  return baseType;
}

/**
 * 生成类型的导入语句
 *
 * @param messages - 消息定义列表
 * @param enums - 枚举定义列表
 * @returns 导入语句
 */
export function generateTypeImports(
  messages: MessageDefinition[],
  enums: EnumDefinition[]
): string {
  const imports = new Set<string>();

  // 检查是否使用了 Uint8Array (bytes 类型)
  for (const message of messages) {
    for (const field of message.fields) {
      if (field.type === 'bytes') {
        // Uint8Array 是内置类型，不需要导入
        break;
      }
    }
  }

  // 如果有导入，生成导入语句
  if (imports.size > 0) {
    const importList = Array.from(imports).join(', ');
    return `import { ${importList} } from './types';\n\n`;
  }

  return '';
}

/**
 * 生成类型的导出语句
 *
 * @param messages - 消息定义列表
 * @param enums - 枚举定义列表
 * @returns 导出语句
 */
export function generateTypeExports(
  messages: MessageDefinition[],
  enums: EnumDefinition[]
): string {
  const lines: string[] = [];

  const messageNames = messages.map((m) => m.name);
  const enumNames = enums.map((e) => e.name);

  if (messageNames.length > 0 || enumNames.length > 0) {
    lines.push('// Re-export all types');
    lines.push('export {');

    const allNames = [...enumNames, ...messageNames];
    for (let i = 0; i < allNames.length; i++) {
      const name = allNames[i];
      const comma = i < allNames.length - 1 ? ',' : '';
      lines.push(`  ${name}${comma}`);
    }

    lines.push('};');
  }

  return lines.join('\n');
}

/**
 * 按依赖关系排序消息（确保依赖的类型先定义）
 *
 * @param messages - 消息定义列表
 * @returns 排序后的消息列表
 */
export function sortMessagesByDependency(messages: MessageDefinition[]): MessageDefinition[] {
  const sorted: MessageDefinition[] = [];
  const visited = new Set<string>();
  const visiting = new Set<string>();

  function visit(message: MessageDefinition): void {
    if (visited.has(message.name)) {
      return;
    }

    if (visiting.has(message.name)) {
      // 检测到循环依赖，但在 TypeScript 接口中这是允许的
      return;
    }

    visiting.add(message.name);

    // 访问依赖的消息
    for (const field of message.fields) {
      const dependencyMessage = messages.find(
        (m) => m.name === field.type || m.fullName === field.type
      );
      if (dependencyMessage) {
        visit(dependencyMessage);
      }
    }

    // 访问嵌套消息
    for (const nested of message.nestedMessages) {
      visit(nested);
    }

    visiting.delete(message.name);
    visited.add(message.name);
    sorted.push(message);
  }

  for (const message of messages) {
    visit(message);
  }

  return sorted;
}

/**
 * 生成类型别名（用于向后兼容或简化复杂类型）
 *
 * @param aliasName - 别名名称
 * @param targetType - 目标类型
 * @param comment - 注释
 * @returns 类型别名代码
 */
export function generateTypeAlias(
  aliasName: string,
  targetType: string,
  comment?: string
): string {
  const lines: string[] = [];

  if (comment) {
    lines.push(`/** ${comment} */`);
  }

  lines.push(`export type ${aliasName} = ${targetType};`);

  return lines.join('\n');
}

export default {
  generateTypesFile,
  generateMessageInterface,
  generateFieldDefinition,
  resolveFieldType,
  generateTypeImports,
  generateTypeExports,
  sortMessagesByDependency,
  generateTypeAlias,
};
