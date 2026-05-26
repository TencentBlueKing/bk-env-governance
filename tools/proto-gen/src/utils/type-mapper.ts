/**
 * 类型映射工具函数
 * 将 Proto 类型映射到 TypeScript 类型
 */

import type { GeneratorConfig } from '../config/config-loader.js';

/**
 * Proto 标量类型到 TypeScript 类型的映射
 */
const SCALAR_TYPE_MAP: Record<string, string> = {
  // 整数类型
  int32: 'number',
  int64: 'number',
  uint32: 'number',
  uint64: 'number',
  sint32: 'number',
  sint64: 'number',
  fixed32: 'number',
  fixed64: 'number',
  sfixed32: 'number',
  sfixed64: 'number',

  // 浮点类型
  float: 'number',
  double: 'number',

  // 布尔类型
  bool: 'boolean',

  // 字符串类型
  string: 'string',

  // 字节类型
  bytes: 'Uint8Array',
};

/**
 * Google 众所周知类型到 TypeScript 类型的映射
 */
const WELL_KNOWN_TYPE_MAP: Record<string, (config: GeneratorConfig) => string> = {
  'google.protobuf.Timestamp': config => {
    switch (config.timestampStrategy) {
      case 'date':
        return 'Date';
      case 'number':
        return 'number';
      case 'string':
      default:
        return 'string';
    }
  },
  'google.protobuf.Duration': () => 'string',
  'google.protobuf.Empty': () => 'Record<string, never>',
  'google.protobuf.Any': () => '{ type_url: string; value: Uint8Array }',
  'google.protobuf.Struct': () => 'Record<string, unknown>',
  'google.protobuf.Value': () => 'unknown',
  'google.protobuf.ListValue': () => 'unknown[]',
  'google.protobuf.NullValue': () => 'null',
  'google.protobuf.BoolValue': () => 'boolean | null',
  'google.protobuf.Int32Value': () => 'number | null',
  'google.protobuf.Int64Value': () => 'number | null',
  'google.protobuf.UInt32Value': () => 'number | null',
  'google.protobuf.UInt64Value': () => 'number | null',
  'google.protobuf.FloatValue': () => 'number | null',
  'google.protobuf.DoubleValue': () => 'number | null',
  'google.protobuf.StringValue': () => 'string | null',
  'google.protobuf.BytesValue': () => 'Uint8Array | null',
  'google.protobuf.FieldMask': () => 'string',
};

/**
 * JavaScript 保留字列表
 */
const JS_RESERVED_WORDS = new Set([
  'break',
  'case',
  'catch',
  'class',
  'const',
  'continue',
  'debugger',
  'default',
  'delete',
  'do',
  'else',
  'enum',
  'export',
  'extends',
  'false',
  'finally',
  'for',
  'function',
  'if',
  'import',
  'in',
  'instanceof',
  'new',
  'null',
  'return',
  'super',
  'switch',
  'this',
  'throw',
  'true',
  'try',
  'typeof',
  'var',
  'void',
  'while',
  'with',
  'yield',
  'let',
  'static',
  'implements',
  'interface',
  'package',
  'private',
  'protected',
  'public',
]);

/**
 * 映射 Proto 标量类型到 TypeScript 类型
 */
export function mapScalarType(protoType: string): string | undefined {
  return SCALAR_TYPE_MAP[protoType];
}

/**
 * 检查是否为 Proto 标量类型
 */
export function isScalarType(protoType: string): boolean {
  return protoType in SCALAR_TYPE_MAP;
}

/**
 * 映射 Google 众所周知类型到 TypeScript 类型
 */
export function mapWellKnownType(
  protoType: string,
  config: GeneratorConfig
): string | undefined {
  const mapper = WELL_KNOWN_TYPE_MAP[protoType];
  return mapper ? mapper(config) : undefined;
}

/**
 * 检查是否为 Google 众所周知类型
 */
export function isWellKnownType(protoType: string): boolean {
  return protoType in WELL_KNOWN_TYPE_MAP;
}

/**
 * 映射 Proto Map 类型到 TypeScript Record 类型
 */
export function mapMapType(keyType: string, valueType: string, config: GeneratorConfig): string {
  const tsKeyType = mapScalarType(keyType) ?? keyType;
  const tsValueType =
    mapScalarType(valueType) ?? mapWellKnownType(valueType, config) ?? valueType;

  // Map 的键只能是字符串或数字
  const finalKeyType = tsKeyType === 'number' ? 'number' : 'string';

  return `Record<${finalKeyType}, ${tsValueType}>`;
}

/**
 * 映射 Proto 重复字段到 TypeScript 数组类型
 */
export function mapRepeatedType(elementType: string, config: GeneratorConfig): string {
  const tsType = mapScalarType(elementType) ?? mapWellKnownType(elementType, config) ?? elementType;
  return `${tsType}[]`;
}

/**
 * 检查是否为 JavaScript 保留字
 */
export function isReservedWord(name: string): boolean {
  return JS_RESERVED_WORDS.has(name);
}

/**
 * 安全化字段名（处理保留字冲突）
 */
export function safeFieldName(name: string): string {
  if (isReservedWord(name)) {
    return `${name}_`;
  }
  return name;
}

/**
 * 转换 Proto 类型到 TypeScript 类型
 * 综合处理所有类型情况
 */
export function mapProtoTypeToTs(
  protoType: string,
  config: GeneratorConfig,
  options?: {
    isRepeated?: boolean;
    isOptional?: boolean;
    mapKeyType?: string;
  }
): string {
  const { isRepeated = false, mapKeyType } = options ?? {};

  // 处理 Map 类型
  if (mapKeyType) {
    return mapMapType(mapKeyType, protoType, config);
  }

  // 处理标量类型
  const scalarType = mapScalarType(protoType);
  if (scalarType) {
    return isRepeated ? `${scalarType}[]` : scalarType;
  }

  // 处理众所周知类型
  const wellKnownType = mapWellKnownType(protoType, config);
  if (wellKnownType) {
    return isRepeated ? `${wellKnownType}[]` : wellKnownType;
  }

  // 处理自定义消息类型
  // 移除包名前缀，只保留类型名
  const typeName = protoType.split('.').pop() ?? protoType;
  return isRepeated ? `${typeName}[]` : typeName;
}

/**
 * 获取类型的导入信息
 * 用于生成 import 语句
 */
export function getTypeImportInfo(protoType: string): {
  needsImport: boolean;
  importPath?: string;
  importName?: string;
} {
  // 标量类型不需要导入
  if (isScalarType(protoType)) {
    return { needsImport: false };
  }

  // 众所周知类型不需要导入（内置处理）
  if (isWellKnownType(protoType)) {
    return { needsImport: false };
  }

  // 自定义类型可能需要导入
  const typeName = protoType.split('.').pop() ?? protoType;
  return {
    needsImport: true,
    importName: typeName,
  };
}

export default {
  mapScalarType,
  isScalarType,
  mapWellKnownType,
  isWellKnownType,
  mapMapType,
  mapRepeatedType,
  isReservedWord,
  safeFieldName,
  mapProtoTypeToTs,
  getTypeImportInfo,
};
