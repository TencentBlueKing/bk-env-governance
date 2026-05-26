/**
 * Map 类型处理器
 * 负责将 proto map 类型转换为 TypeScript Record 类型
 */

import { isScalarType, mapScalarType } from './scalar-mapper.js';
import { isWellKnownType, mapWellKnownType } from './well-known-types.js';

/**
 * Map 类型信息
 */
export interface MapTypeInfo {
  /** Map 键类型（TypeScript） */
  keyType: string;
  /** Map 值类型（TypeScript） */
  valueType: string;
  /** 是否为有效的 Map */
  isValid: boolean;
  /** TypeScript Record 类型字符串 */
  recordType: string;
}

/**
 * Proto Map 允许的键类型
 * 参考：https://protobuf.dev/programming-guides/proto3/#maps
 */
const VALID_MAP_KEY_TYPES = new Set([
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
  'bool',
  'string',
]);

/**
 * 判断类型是否为有效的 proto map 键类型
 *
 * @param protoType - Proto 类型名称
 * @returns 是否为有效的 map 键类型
 */
export function isValidMapKeyType(protoType: string): boolean {
  return VALID_MAP_KEY_TYPES.has(protoType);
}

/**
 * 映射 proto map 键类型到 TypeScript
 *
 * @param protoKeyType - Proto 键类型
 * @returns TypeScript 键类型
 */
export function mapMapKeyType(protoKeyType: string): string {
  if (!isValidMapKeyType(protoKeyType)) {
    throw new Error(
      `Invalid map key type: ${protoKeyType}. ` +
        `Valid types are: ${Array.from(VALID_MAP_KEY_TYPES).join(', ')}`
    );
  }

  // 对于数字类型和布尔类型，TypeScript Record 只支持 string | number | symbol
  // 因此我们需要将它们映射到 string 或 number
  if (protoKeyType === 'bool') {
    return 'string'; // boolean 键在 TypeScript 中表示为 string
  }

  if (protoKeyType === 'string') {
    return 'string';
  }

  // 所有数字类型映射为 number
  return 'number';
}

/**
 * 映射 proto map 值类型到 TypeScript
 *
 * @param protoValueType - Proto 值类型
 * @param allMessageTypes - 所有消息类型名称列表（用于检测自定义消息类型）
 * @returns TypeScript 值类型
 */
export function mapMapValueType(
  protoValueType: string,
  allMessageTypes: string[] = []
): string {
  // 尝试标量类型
  const scalarType = mapScalarType(protoValueType);
  if (scalarType) {
    return scalarType;
  }

  // 尝试众所周知类型
  const wellKnownType = mapWellKnownType(protoValueType);
  if (wellKnownType) {
    return wellKnownType;
  }

  // 检查是否为自定义消息类型
  if (allMessageTypes.includes(protoValueType)) {
    return protoValueType;
  }

  // 如果类型未识别，返回原始类型名（可能是自定义消息）
  return protoValueType;
}

/**
 * 解析 proto map 类型信息
 *
 * @param protoKeyType - Proto 键类型
 * @param protoValueType - Proto 值类型
 * @param allMessageTypes - 所有消息类型名称列表
 * @returns Map 类型信息
 */
export function parseMapType(
  protoKeyType: string,
  protoValueType: string,
  allMessageTypes: string[] = []
): MapTypeInfo {
  const isValid = isValidMapKeyType(protoKeyType);

  let keyType: string;
  let valueType: string;

  try {
    keyType = mapMapKeyType(protoKeyType);
    valueType = mapMapValueType(protoValueType, allMessageTypes);
  } catch (error) {
    // 如果映射失败，使用 any
    keyType = 'any';
    valueType = 'any';
  }

  const recordType = `Record<${keyType}, ${valueType}>`;

  return {
    keyType,
    valueType,
    isValid,
    recordType,
  };
}

/**
 * 生成 Map 类型的 TypeScript 类型定义
 *
 * @param fieldName - 字段名称
 * @param protoKeyType - Proto 键类型
 * @param protoValueType - Proto 值类型
 * @param allMessageTypes - 所有消息类型名称列表
 * @param optional - 是否为可选字段
 * @returns TypeScript 类型定义
 */
export function generateMapTypeDefinition(
  fieldName: string,
  protoKeyType: string,
  protoValueType: string,
  allMessageTypes: string[] = [],
  optional: boolean = false
): string {
  const mapInfo = parseMapType(protoKeyType, protoValueType, allMessageTypes);
  const optionalModifier = optional ? '?' : '';

  if (!mapInfo.isValid) {
    console.warn(
      `⚠️  Warning: Field "${fieldName}" has invalid map key type "${protoKeyType}". ` +
        `Using Record<any, any> as fallback.`
    );
    return `${fieldName}${optionalModifier}: Record<any, any>`;
  }

  return `${fieldName}${optionalModifier}: ${mapInfo.recordType}`;
}

/**
 * 生成 Map 类型的 JSDoc 注释
 *
 * @param protoKeyType - Proto 键类型
 * @param protoValueType - Proto 值类型
 * @returns JSDoc 注释
 */
export function generateMapTypeJSDoc(protoKeyType: string, protoValueType: string): string {
  const lines: string[] = [];
  lines.push('/**');
  lines.push(` * Map type: map<${protoKeyType}, ${protoValueType}>`);
  lines.push(` * Proto key type: ${protoKeyType}`);
  lines.push(` * Proto value type: ${protoValueType}`);
  lines.push(' */');
  return lines.join('\n');
}

/**
 * 生成 Map 类型的初始化代码
 *
 * @param fieldName - 字段名称
 * @returns 初始化代码
 */
export function generateMapInitializer(fieldName: string): string {
  return `${fieldName}: {}`;
}

/**
 * 验证 Map 类型
 *
 * @param protoKeyType - Proto 键类型
 * @param protoValueType - Proto 值类型
 * @throws Error 如果 Map 类型无效
 */
export function validateMapType(protoKeyType: string, protoValueType: string): void {
  if (!isValidMapKeyType(protoKeyType)) {
    throw new Error(
      `Invalid map key type: ${protoKeyType}. ` +
        `Map keys must be one of: ${Array.from(VALID_MAP_KEY_TYPES).join(', ')}`
    );
  }

  // 值类型可以是任何类型，所以不需要验证
}

/**
 * 获取所有支持的 Map 键类型
 */
export function getSupportedMapKeyTypes(): string[] {
  return Array.from(VALID_MAP_KEY_TYPES);
}

/**
 * 将 proto map 类型转换为索引签名形式
 *
 * @param protoKeyType - Proto 键类型
 * @param protoValueType - Proto 值类型
 * @param allMessageTypes - 所有消息类型名称列表
 * @returns 索引签名类型定义
 */
export function generateMapAsIndexSignature(
  protoKeyType: string,
  protoValueType: string,
  allMessageTypes: string[] = []
): string {
  const mapInfo = parseMapType(protoKeyType, protoValueType, allMessageTypes);
  return `{ [key: ${mapInfo.keyType}]: ${mapInfo.valueType} }`;
}

export default {
  isValidMapKeyType,
  mapMapKeyType,
  mapMapValueType,
  parseMapType,
  generateMapTypeDefinition,
  generateMapTypeJSDoc,
  generateMapInitializer,
  validateMapType,
  getSupportedMapKeyTypes,
  generateMapAsIndexSignature,
  VALID_MAP_KEY_TYPES,
};
