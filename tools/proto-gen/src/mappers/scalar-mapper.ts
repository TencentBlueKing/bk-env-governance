/**
 * 标量类型映射器
 * 负责将 proto 标量类型映射到 TypeScript 类型
 */

/**
 * Proto 标量类型到 TypeScript 类型的映射
 *
 * 参考：https://protobuf.dev/programming-guides/proto3/#scalar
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
 * 判断类型是否为 proto 标量类型
 */
export function isScalarType(type: string): boolean {
  return type in SCALAR_TYPE_MAP;
}

/**
 * 将 proto 标量类型映射到 TypeScript 类型
 *
 * @param protoType - Proto 类型名称
 * @returns TypeScript 类型字符串，如果不是标量类型则返回 null
 */
export function mapScalarType(protoType: string): string | null {
  return SCALAR_TYPE_MAP[protoType] ?? null;
}

/**
 * 获取所有支持的标量类型
 */
export function getSupportedScalarTypes(): string[] {
  return Object.keys(SCALAR_TYPE_MAP);
}

/**
 * 验证类型是否为有效的 proto 标量类型
 *
 * @param type - 待验证的类型
 * @throws Error 如果类型无效
 */
export function validateScalarType(type: string): void {
  if (!isScalarType(type)) {
    throw new Error(
      `Invalid scalar type: ${type}. Supported types: ${getSupportedScalarTypes().join(', ')}`
    );
  }
}

export default {
  isScalarType,
  mapScalarType,
  getSupportedScalarTypes,
  validateScalarType,
  SCALAR_TYPE_MAP,
};
