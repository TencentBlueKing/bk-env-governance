/**
 * 众所周知类型处理器
 * 负责处理 Protocol Buffers 的众所周知类型（Well-Known Types）
 *
 * 参考：https://protobuf.dev/reference/protobuf/google.protobuf/
 */

/**
 * 众所周知类型映射
 */
const WELL_KNOWN_TYPE_MAP: Record<string, string> = {
  // Timestamp - 时间戳
  'google.protobuf.Timestamp': 'Date',

  // Duration - 持续时间
  'google.protobuf.Duration': 'string',

  // Empty - 空消息
  'google.protobuf.Empty': 'Record<string, never>',

  // Struct - 动态结构
  'google.protobuf.Struct': 'Record<string, any>',

  // Value - 动态值
  'google.protobuf.Value': 'any',

  // ListValue - 动态数组
  'google.protobuf.ListValue': 'any[]',

  // NullValue - Null 值
  'google.protobuf.NullValue': 'null',

  // Wrappers - 包装类型
  'google.protobuf.DoubleValue': 'number',
  'google.protobuf.FloatValue': 'number',
  'google.protobuf.Int64Value': 'number',
  'google.protobuf.UInt64Value': 'number',
  'google.protobuf.Int32Value': 'number',
  'google.protobuf.UInt32Value': 'number',
  'google.protobuf.BoolValue': 'boolean',
  'google.protobuf.StringValue': 'string',
  'google.protobuf.BytesValue': 'Uint8Array',

  // Any - 任意类型
  'google.protobuf.Any': 'any',

  // FieldMask - 字段掩码
  'google.protobuf.FieldMask': 'string[]',
};

/**
 * 简短类型名到完整类型名的映射
 */
const SHORT_NAME_MAP: Record<string, string> = {
  Timestamp: 'google.protobuf.Timestamp',
  Duration: 'google.protobuf.Duration',
  Empty: 'google.protobuf.Empty',
  Struct: 'google.protobuf.Struct',
  Value: 'google.protobuf.Value',
  ListValue: 'google.protobuf.ListValue',
  NullValue: 'google.protobuf.NullValue',
  DoubleValue: 'google.protobuf.DoubleValue',
  FloatValue: 'google.protobuf.FloatValue',
  Int64Value: 'google.protobuf.Int64Value',
  UInt64Value: 'google.protobuf.UInt64Value',
  Int32Value: 'google.protobuf.Int32Value',
  UInt32Value: 'google.protobuf.UInt32Value',
  BoolValue: 'google.protobuf.BoolValue',
  StringValue: 'google.protobuf.StringValue',
  BytesValue: 'google.protobuf.BytesValue',
  Any: 'google.protobuf.Any',
  FieldMask: 'google.protobuf.FieldMask',
};

/**
 * 判断类型是否为众所周知类型
 *
 * @param typeName - 类型名称（可以是完整名或简短名）
 * @returns 是否为众所周知类型
 */
export function isWellKnownType(typeName: string): boolean {
  return typeName in WELL_KNOWN_TYPE_MAP || typeName in SHORT_NAME_MAP;
}

/**
 * 映射众所周知类型到 TypeScript 类型
 *
 * @param typeName - 类型名称（可以是完整名或简短名）
 * @returns TypeScript 类型字符串，如果不是众所周知类型则返回 null
 */
export function mapWellKnownType(typeName: string): string | null {
  // 首先尝试完整名称
  if (typeName in WELL_KNOWN_TYPE_MAP) {
    return WELL_KNOWN_TYPE_MAP[typeName] ?? null;
  }

  // 尝试简短名称
  const fullName = SHORT_NAME_MAP[typeName];
  if (fullName && fullName in WELL_KNOWN_TYPE_MAP) {
    return WELL_KNOWN_TYPE_MAP[fullName] ?? null;
  }

  return null;
}

/**
 * 获取众所周知类型的完整名称
 *
 * @param typeName - 类型名称（可以是完整名或简短名）
 * @returns 完整类型名称
 */
export function getFullTypeName(typeName: string): string {
  if (typeName in WELL_KNOWN_TYPE_MAP) {
    return typeName;
  }
  return SHORT_NAME_MAP[typeName] ?? typeName;
}

/**
 * 获取众所周知类型的转换策略说明
 *
 * @param typeName - 类型名称
 * @returns 转换策略说明
 */
export function getConversionStrategy(typeName: string): string {
  const fullName = getFullTypeName(typeName);

  switch (fullName) {
    case 'google.protobuf.Timestamp':
      return 'Timestamp will be converted to JavaScript Date object. Format: ISO 8601 string on the wire.';

    case 'google.protobuf.Duration':
      return 'Duration will be represented as string in the format "3.000000000s" (seconds with nanoseconds).';

    case 'google.protobuf.Empty':
      return 'Empty message represented as an empty object {}.';

    case 'google.protobuf.Struct':
      return 'Struct will be converted to a JavaScript object with dynamic keys.';

    case 'google.protobuf.Value':
      return 'Value can be any JSON-compatible value (string, number, boolean, null, object, or array).';

    case 'google.protobuf.ListValue':
      return 'ListValue will be converted to a JavaScript array.';

    case 'google.protobuf.FieldMask':
      return 'FieldMask will be represented as an array of field path strings.';

    case 'google.protobuf.Any':
      return 'Any type can contain any message type. Type information is preserved via @type field.';

    default:
      if (fullName.includes('Value')) {
        return `${fullName} will be unwrapped to its primitive value.`;
      }
      return 'No special conversion needed.';
  }
}

/**
 * 生成众所周知类型的运行时转换函数
 *
 * @param typeName - 类型名称
 * @returns 转换函数代码
 */
export function generateConversionFunction(typeName: string): string | null {
  const fullName = getFullTypeName(typeName);

  switch (fullName) {
    case 'google.protobuf.Timestamp':
      return `
/**
 * Convert Timestamp to Date
 */
function convertTimestamp(timestamp: { seconds: number; nanos: number } | string): Date {
  if (typeof timestamp === 'string') {
    return new Date(timestamp);
  }
  const ms = timestamp.seconds * 1000 + timestamp.nanos / 1000000;
  return new Date(ms);
}
`.trim();

    case 'google.protobuf.Duration':
      return `
/**
 * Convert Duration to milliseconds
 */
function convertDuration(duration: { seconds: number; nanos: number } | string): number {
  if (typeof duration === 'string') {
    const match = duration.match(/^(\\d+)(?:\\.(\\d+))?s$/);
    if (!match) {
      throw new Error('Invalid duration format');
    }
    const seconds = parseInt(match[1], 10);
    const nanos = match[2] ? parseInt(match[2].padEnd(9, '0'), 10) : 0;
    return seconds * 1000 + nanos / 1000000;
  }
  return duration.seconds * 1000 + duration.nanos / 1000000;
}
`.trim();

    default:
      return null;
  }
}

/**
 * 获取所有支持的众所周知类型
 */
export function getSupportedWellKnownTypes(): string[] {
  return Object.keys(WELL_KNOWN_TYPE_MAP);
}

/**
 * 检查是否需要导入众所周知类型
 *
 * @param types - 使用的类型列表
 * @returns 需要导入的类型列表
 */
export function getRequiredImports(types: string[]): string[] {
  const imports = new Set<string>();

  for (const type of types) {
    if (isWellKnownType(type)) {
      const fullName = getFullTypeName(type);
      if (fullName.startsWith('google.protobuf.')) {
        imports.add(fullName);
      }
    }
  }

  return Array.from(imports);
}

/**
 * 生成众所周知类型的 JSDoc 注释
 *
 * @param typeName - 类型名称
 * @returns JSDoc 注释
 */
export function generateWellKnownTypeJSDoc(typeName: string): string {
  const fullName = getFullTypeName(typeName);
  const tsType = mapWellKnownType(typeName);
  const strategy = getConversionStrategy(typeName);

  const lines: string[] = [];
  lines.push('/**');
  lines.push(` * Well-Known Type: ${fullName}`);
  lines.push(` * TypeScript Type: ${tsType}`);
  lines.push(` * Conversion: ${strategy}`);
  lines.push(' */');

  return lines.join('\n');
}

export default {
  isWellKnownType,
  mapWellKnownType,
  getFullTypeName,
  getConversionStrategy,
  generateConversionFunction,
  getSupportedWellKnownTypes,
  getRequiredImports,
  generateWellKnownTypeJSDoc,
  WELL_KNOWN_TYPE_MAP,
  SHORT_NAME_MAP,
};
