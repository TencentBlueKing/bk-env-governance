/**
 * 可选字段处理器
 * 负责处理 proto 可选字段并添加 TypeScript ? 修饰符
 */

import type { FieldDefinition } from '../parser/message-parser.js';

/**
 * 可选字段策略
 */
export enum OptionalFieldStrategy {
  /** Proto3 风格：所有字段都是可选的（除非标记为 required） */
  PROTO3 = 'proto3',
  /** 严格模式：只有明确标记为 optional 的字段才是可选的 */
  STRICT = 'strict',
  /** 宽松模式：所有非重复字段都是可选的 */
  LENIENT = 'lenient',
}

/**
 * 判断字段是否应该是可选的
 *
 * @param field - 字段定义
 * @param strategy - 可选字段策略
 * @returns 是否应该是可选的
 */
export function isOptionalField(
  field: FieldDefinition,
  strategy: OptionalFieldStrategy = OptionalFieldStrategy.STRICT
): boolean {
  // 重复字段永远不是可选的（它们是数组，可以是空数组）
  if (field.repeated) {
    return false;
  }

  // Map 字段永远不是可选的（它们是对象，可以是空对象）
  if (field.isMap) {
    return false;
  }

  switch (strategy) {
    case OptionalFieldStrategy.PROTO3:
      // Proto3 中，所有字段都是可选的（没有 required 关键字）
      return true;

    case OptionalFieldStrategy.STRICT:
      // 只有明确标记为 optional 的字段才是可选的
      return field.optional;

    case OptionalFieldStrategy.LENIENT:
      // 所有非重复字段都是可选的
      return true;

    default:
      return field.optional;
  }
}

/**
 * 生成字段的 TypeScript 类型定义，包含可选修饰符
 *
 * @param fieldName - 字段名称
 * @param fieldType - 字段类型
 * @param field - 字段定义
 * @param strategy - 可选字段策略
 * @returns TypeScript 字段定义
 */
export function generateFieldWithOptional(
  fieldName: string,
  fieldType: string,
  field: FieldDefinition,
  strategy: OptionalFieldStrategy = OptionalFieldStrategy.STRICT
): string {
  const isOptional = isOptionalField(field, strategy);
  const optionalModifier = isOptional ? '?' : '';
  return `${fieldName}${optionalModifier}: ${fieldType}`;
}

/**
 * 批量处理字段的可选性
 *
 * @param fields - 字段定义列表
 * @param strategy - 可选字段策略
 * @returns 字段名到是否可选的映射
 */
export function processFieldsOptionality(
  fields: FieldDefinition[],
  strategy: OptionalFieldStrategy = OptionalFieldStrategy.STRICT
): Map<string, boolean> {
  const optionalityMap = new Map<string, boolean>();

  for (const field of fields) {
    optionalityMap.set(field.name, isOptionalField(field, strategy));
  }

  return optionalityMap;
}

/**
 * 判断字段是否有默认值
 *
 * @param field - 字段定义
 * @returns 是否有默认值
 */
export function hasDefaultValue(field: FieldDefinition): boolean {
  // Proto3 中，所有标量类型都有默认值
  const scalarTypesWithDefaults = new Set([
    'int32',
    'int64',
    'uint32',
    'uint64',
    'sint32',
    'sint64',
    'fixed32',
    'fixed64',
    'sfixed32',
    'sfixed64',
    'float',
    'double',
    'bool',
    'string',
    'bytes',
  ]);

  return scalarTypesWithDefaults.has(field.type);
}

/**
 * 获取字段的默认值
 *
 * @param field - 字段定义
 * @returns 默认值的字符串表示
 */
export function getDefaultValue(field: FieldDefinition): string {
  // 重复字段的默认值是空数组
  if (field.repeated) {
    return '[]';
  }

  // Map 字段的默认值是空对象
  if (field.isMap) {
    return '{}';
  }

  // 根据类型返回默认值
  switch (field.type) {
    case 'int32':
    case 'int64':
    case 'uint32':
    case 'uint64':
    case 'sint32':
    case 'sint64':
    case 'fixed32':
    case 'fixed64':
    case 'sfixed32':
    case 'sfixed64':
    case 'float':
    case 'double':
      return '0';

    case 'bool':
      return 'false';

    case 'string':
      return "''";

    case 'bytes':
      return 'new Uint8Array()';

    default:
      // 消息类型的默认值是 undefined
      return 'undefined';
  }
}

/**
 * 生成字段的初始化代码
 *
 * @param field - 字段定义
 * @param strategy - 可选字段策略
 * @returns 初始化代码
 */
export function generateFieldInitializer(
  field: FieldDefinition,
  strategy: OptionalFieldStrategy = OptionalFieldStrategy.STRICT
): string {
  const isOptional = isOptionalField(field, strategy);

  // 可选字段不需要初始化（可以是 undefined）
  if (isOptional) {
    return '';
  }

  const defaultValue = getDefaultValue(field);
  return `${field.name}: ${defaultValue}`;
}

/**
 * 生成对象初始化器
 *
 * @param fields - 字段定义列表
 * @param strategy - 可选字段策略
 * @returns 对象初始化器代码
 */
export function generateObjectInitializer(
  fields: FieldDefinition[],
  strategy: OptionalFieldStrategy = OptionalFieldStrategy.STRICT
): string {
  const initializers: string[] = [];

  for (const field of fields) {
    const initializer = generateFieldInitializer(field, strategy);
    if (initializer) {
      initializers.push(initializer);
    }
  }

  if (initializers.length === 0) {
    return '{}';
  }

  return `{\n  ${initializers.join(',\n  ')}\n}`;
}

/**
 * 检查字段是否需要空值检查
 *
 * @param field - 字段定义
 * @param strategy - 可选字段策略
 * @returns 是否需要空值检查
 */
export function requiresNullCheck(
  field: FieldDefinition,
  strategy: OptionalFieldStrategy = OptionalFieldStrategy.STRICT
): boolean {
  // 可选字段需要空值检查
  return isOptionalField(field, strategy);
}

/**
 * 生成字段的空值检查代码
 *
 * @param fieldName - 字段名称
 * @param field - 字段定义
 * @param strategy - 可选字段策略
 * @returns 空值检查代码
 */
export function generateNullCheck(
  fieldName: string,
  field: FieldDefinition,
  strategy: OptionalFieldStrategy = OptionalFieldStrategy.STRICT
): string {
  if (!requiresNullCheck(field, strategy)) {
    return '';
  }

  return `if (${fieldName} !== undefined && ${fieldName} !== null)`;
}

/**
 * 生成类型守卫函数用于检查可选字段
 *
 * @param fieldName - 字段名称
 * @param fieldType - 字段类型
 * @returns 类型守卫函数代码
 */
export function generateOptionalTypeGuard(
  fieldName: string,
  fieldType: string
): string {
  return `
/**
 * Type guard for optional field ${fieldName}
 */
function is${fieldName}Defined(value: ${fieldType} | undefined): value is ${fieldType} {
  return value !== undefined && value !== null;
}
`.trim();
}

/**
 * 生成可选字段的注释
 *
 * @param field - 字段定义
 * @param strategy - 可选字段策略
 * @returns 注释字符串
 */
export function generateOptionalFieldComment(
  field: FieldDefinition,
  strategy: OptionalFieldStrategy = OptionalFieldStrategy.STRICT
): string {
  const isOptional = isOptionalField(field, strategy);

  if (!isOptional) {
    return '';
  }

  const hasDefault = hasDefaultValue(field);
  const defaultValue = hasDefault ? getDefaultValue(field) : 'undefined';

  return `Optional field. Default: ${defaultValue}`;
}

export default {
  isOptionalField,
  generateFieldWithOptional,
  processFieldsOptionality,
  hasDefaultValue,
  getDefaultValue,
  generateFieldInitializer,
  generateObjectInitializer,
  requiresNullCheck,
  generateNullCheck,
  generateOptionalTypeGuard,
  generateOptionalFieldComment,
  OptionalFieldStrategy,
};
