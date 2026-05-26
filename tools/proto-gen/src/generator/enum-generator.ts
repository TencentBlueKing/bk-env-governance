/**
 * 枚举类型生成器
 * 负责生成 TypeScript 枚举定义
 */

import type { EnumDefinition } from '../parser/message-parser.js';

/**
 * 生成枚举代码选项
 */
export interface EnumGeneratorOptions {
  /** 使用 TypeScript enum 还是 union type */
  useEnumType?: boolean;
  /** 是否导出枚举 */
  export?: boolean;
  /** 是否生成注释 */
  includeComments?: boolean;
  /** 是否生成 const enum */
  useConstEnum?: boolean;
}

/**
 * 生成单个枚举的 TypeScript 代码
 *
 * @param enumDef - 枚举定义
 * @param options - 生成选项
 * @returns TypeScript 枚举代码
 */
export function generateEnum(
  enumDef: EnumDefinition,
  options: EnumGeneratorOptions = {}
): string {
  const {
    useEnumType = true,
    export: shouldExport = true,
    includeComments = true,
    useConstEnum = false,
  } = options;

  const lines: string[] = [];

  // 添加枚举注释
  if (includeComments && enumDef.comment) {
    const commentText = enumDef.comment.replace(/\n/g, ' ');
    lines.push(`/** ${commentText} */`);
  }

  if (useEnumType) {
    // 生成 TypeScript enum
    const exportKeyword = shouldExport ? 'export ' : '';
    const constKeyword = useConstEnum ? 'const ' : '';
    lines.push(`${exportKeyword}${constKeyword}enum ${enumDef.name} {`);

    for (let i = 0; i < enumDef.values.length; i++) {
      const value = enumDef.values[i];
      if (!value) continue;
      const comma = i < enumDef.values.length - 1 ? ',' : '';

      // 添加枚举值注释
      if (includeComments && value.comment) {
        lines.push(`  /** ${value.comment} */`);
      }

      lines.push(`  ${value.name} = ${value.value}${comma}`);
    }

    lines.push('}');
  } else {
    // 生成 union type
    const exportKeyword = shouldExport ? 'export ' : '';
    const valueNames = enumDef.values.map((v) => `'${v.name}'`).join(' | ');
    lines.push(`${exportKeyword}type ${enumDef.name} = ${valueNames};`);

    // 添加值到数字的映射常量
    lines.push('');
    lines.push(`${exportKeyword}const ${enumDef.name}Values = {`);

    for (let i = 0; i < enumDef.values.length; i++) {
      const value = enumDef.values[i];
      if (!value) continue;
      const comma = i < enumDef.values.length - 1 ? ',' : '';
      lines.push(`  ${value.name}: ${value.value}${comma}`);
    }

    lines.push('} as const;');
  }

  return lines.join('\n');
}

/**
 * 生成多个枚举的 TypeScript 代码
 *
 * @param enums - 枚举定义列表
 * @param options - 生成选项
 * @returns TypeScript 枚举代码
 */
export function generateEnums(
  enums: EnumDefinition[],
  options: EnumGeneratorOptions = {}
): string {
  if (enums.length === 0) {
    return '';
  }

  const enumCodes = enums.map((enumDef) => generateEnum(enumDef, options));
  return enumCodes.join('\n\n');
}

/**
 * 生成枚举的类型守卫函数
 *
 * @param enumDef - 枚举定义
 * @returns 类型守卫函数代码
 */
export function generateEnumTypeGuard(enumDef: EnumDefinition): string {
  const lines: string[] = [];

  lines.push(`/**`);
  lines.push(` * Type guard for ${enumDef.name}`);
  lines.push(` */`);
  lines.push(`export function is${enumDef.name}(value: unknown): value is ${enumDef.name} {`);
  lines.push(`  return typeof value === 'number' && [`);

  const values = enumDef.values.map((v) => `    ${v.value}`).join(',\n');
  lines.push(values);

  lines.push(`  ].includes(value);`);
  lines.push(`}`);

  return lines.join('\n');
}

/**
 * 生成枚举的字符串转换函数
 *
 * @param enumDef - 枚举定义
 * @returns 字符串转换函数代码
 */
export function generateEnumToStringFunction(enumDef: EnumDefinition): string {
  const lines: string[] = [];

  lines.push(`/**`);
  lines.push(` * Convert ${enumDef.name} to string`);
  lines.push(` */`);
  lines.push(`export function ${enumDef.name}ToString(value: ${enumDef.name}): string {`);
  lines.push(`  switch (value) {`);

  for (const value of enumDef.values) {
    lines.push(`    case ${value.value}:`);
    lines.push(`      return '${value.name}';`);
  }

  lines.push(`    default:`);
  lines.push(`      return 'UNKNOWN';`);
  lines.push(`  }`);
  lines.push(`}`);

  return lines.join('\n');
}

/**
 * 生成枚举的完整辅助代码（包括类型守卫和转换函数）
 *
 * @param enumDef - 枚举定义
 * @param options - 生成选项
 * @returns 完整的枚举代码
 */
export function generateEnumWithHelpers(
  enumDef: EnumDefinition,
  options: EnumGeneratorOptions = {}
): string {
  const parts: string[] = [];

  // 生成枚举定义
  parts.push(generateEnum(enumDef, options));

  // 生成辅助函数
  parts.push('');
  parts.push(generateEnumTypeGuard(enumDef));
  parts.push('');
  parts.push(generateEnumToStringFunction(enumDef));

  return parts.join('\n');
}

export default {
  generateEnum,
  generateEnums,
  generateEnumTypeGuard,
  generateEnumToStringFunction,
  generateEnumWithHelpers,
};
