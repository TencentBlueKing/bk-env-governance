/**
 * 命名工具函数
 * 负责处理命名转换、保留字处理和命名约定
 */

/**
 * JavaScript/TypeScript 保留字列表
 */
const JS_RESERVED_WORDS = new Set([
  // JavaScript 关键字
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
  'export',
  'extends',
  'finally',
  'for',
  'function',
  'if',
  'import',
  'in',
  'instanceof',
  'let',
  'new',
  'return',
  'super',
  'switch',
  'this',
  'throw',
  'try',
  'typeof',
  'var',
  'void',
  'while',
  'with',
  'yield',

  // TypeScript 关键字
  'as',
  'async',
  'await',
  'constructor',
  'declare',
  'from',
  'get',
  'is',
  'keyof',
  'module',
  'namespace',
  'of',
  'readonly',
  'require',
  'set',
  'static',
  'type',

  // 未来保留字
  'enum',
  'implements',
  'interface',
  'package',
  'private',
  'protected',
  'public',

  // 严格模式保留字
  'arguments',
  'eval',

  // 其他可能引起问题的标识符
  'undefined',
  'null',
  'true',
  'false',
  'NaN',
  'Infinity',
]);

/**
 * 命名策略枚举
 */
export enum NamingStrategy {
  /** 保持原始命名（默认） */
  PRESERVE = 'preserve',
  /** 转换为 camelCase */
  CAMEL_CASE = 'camelCase',
  /** 转换为 PascalCase */
  PASCAL_CASE = 'PascalCase',
  /** 转换为 snake_case */
  SNAKE_CASE = 'snake_case',
  /** 转换为 kebab-case */
  KEBAB_CASE = 'kebab-case',
}

/**
 * 判断字符串是否为保留字
 *
 * @param name - 待检查的名称
 * @returns 是否为保留字
 */
export function isReservedWord(name: string): boolean {
  return JS_RESERVED_WORDS.has(name.toLowerCase());
}

/**
 * 处理保留字冲突
 *
 * @param name - 可能冲突的名称
 * @returns 处理后的名称
 */
export function handleReservedWord(name: string): string {
  if (isReservedWord(name)) {
    // 添加下划线后缀
    return `${name}_`;
  }
  return name;
}

/**
 * 转换为 camelCase
 *
 * @param str - 输入字符串
 * @returns camelCase 格式的字符串
 */
export function toCamelCase(str: string): string {
  // 处理已经是 camelCase 的情况
  if (/^[a-z][a-zA-Z0-9]*$/.test(str)) {
    return str;
  }

  // 分割字符串（按下划线或大写字母）
  const words = str
    .replace(/([A-Z])/g, '_$1') // 在大写字母前添加下划线
    .toLowerCase()
    .split(/[_-]/) // 按下划线或连字符分割
    .filter((word) => word.length > 0);

  if (words.length === 0) {
    return str;
  }

  // 第一个单词小写，其余单词首字母大写
  return words
    .map((word, index) => {
      if (index === 0) {
        return word.toLowerCase();
      }
      return word.charAt(0).toUpperCase() + word.slice(1).toLowerCase();
    })
    .join('');
}

/**
 * 转换为 PascalCase
 *
 * @param str - 输入字符串
 * @returns PascalCase 格式的字符串
 */
export function toPascalCase(str: string): string {
  const camelCase = toCamelCase(str);
  return camelCase.charAt(0).toUpperCase() + camelCase.slice(1);
}

/**
 * 转换为 snake_case
 *
 * @param str - 输入字符串
 * @returns snake_case 格式的字符串
 */
export function toSnakeCase(str: string): string {
  // 处理已经是 snake_case 的情况
  if (/^[a-z][a-z0-9_]*$/.test(str)) {
    return str;
  }

  return str
    .replace(/([A-Z])/g, '_$1') // 在大写字母前添加下划线
    .replace(/[-\s]/g, '_') // 将连字符和空格替换为下划线
    .replace(/__+/g, '_') // 去除多余的下划线
    .toLowerCase()
    .replace(/^_/, ''); // 移除开头的下划线
}

/**
 * 转换为 kebab-case
 *
 * @param str - 输入字符串
 * @returns kebab-case 格式的字符串
 */
export function toKebabCase(str: string): string {
  return toSnakeCase(str).replace(/_/g, '-');
}

/**
 * 根据策略转换命名
 *
 * @param name - 原始名称
 * @param strategy - 命名策略
 * @returns 转换后的名称
 */
export function convertNaming(name: string, strategy: NamingStrategy): string {
  let converted: string;

  switch (strategy) {
    case NamingStrategy.CAMEL_CASE:
      converted = toCamelCase(name);
      break;
    case NamingStrategy.PASCAL_CASE:
      converted = toPascalCase(name);
      break;
    case NamingStrategy.SNAKE_CASE:
      converted = toSnakeCase(name);
      break;
    case NamingStrategy.KEBAB_CASE:
      converted = toKebabCase(name);
      break;
    case NamingStrategy.PRESERVE:
    default:
      converted = name;
      break;
  }

  // 处理保留字
  return handleReservedWord(converted);
}

/**
 * 批量转换命名
 *
 * @param names - 名称列表
 * @param strategy - 命名策略
 * @returns 转换后的名称列表
 */
export function convertNamingBatch(
  names: string[],
  strategy: NamingStrategy
): string[] {
  return names.map((name) => convertNaming(name, strategy));
}

/**
 * 检测字符串的命名风格
 *
 * @param str - 输入字符串
 * @returns 检测到的命名策略
 */
export function detectNamingStrategy(str: string): NamingStrategy {
  if (/^[a-z][a-z0-9_]*$/.test(str) && str.includes('_')) {
    return NamingStrategy.SNAKE_CASE;
  }

  if (/^[a-z][a-z0-9-]*$/.test(str) && str.includes('-')) {
    return NamingStrategy.KEBAB_CASE;
  }

  if (/^[a-z][a-zA-Z0-9]*$/.test(str)) {
    return NamingStrategy.CAMEL_CASE;
  }

  if (/^[A-Z][a-zA-Z0-9]*$/.test(str)) {
    return NamingStrategy.PASCAL_CASE;
  }

  return NamingStrategy.PRESERVE;
}

/**
 * 验证标识符是否合法
 *
 * @param identifier - 标识符
 * @returns 是否合法
 */
export function isValidIdentifier(identifier: string): boolean {
  // JavaScript 标识符规则：
  // - 必须以字母、$、或 _ 开头
  // - 后续字符可以是字母、数字、$、或 _
  // - 不能是保留字
  const validPattern = /^[a-zA-Z_$][a-zA-Z0-9_$]*$/;

  if (!validPattern.test(identifier)) {
    return false;
  }

  if (isReservedWord(identifier)) {
    return false;
  }

  return true;
}

/**
 * 使非法标识符合法化
 *
 * @param identifier - 可能非法的标识符
 * @returns 合法的标识符
 */
export function sanitizeIdentifier(identifier: string): string {
  // 移除非法字符
  let sanitized = identifier.replace(/[^a-zA-Z0-9_$]/g, '_');

  // 确保以字母或下划线开头
  if (/^[0-9]/.test(sanitized)) {
    sanitized = `_${sanitized}`;
  }

  // 处理保留字
  sanitized = handleReservedWord(sanitized);

  // 如果仍然非法，添加前缀
  if (!isValidIdentifier(sanitized)) {
    sanitized = `field_${sanitized}`;
  }

  return sanitized;
}

/**
 * 生成唯一标识符
 *
 * @param baseName - 基础名称
 * @param existingNames - 已存在的名称集合
 * @returns 唯一的标识符
 */
export function generateUniqueIdentifier(
  baseName: string,
  existingNames: Set<string>
): string {
  let identifier = sanitizeIdentifier(baseName);
  let counter = 1;

  while (existingNames.has(identifier)) {
    identifier = `${sanitizeIdentifier(baseName)}_${counter}`;
    counter++;
  }

  return identifier;
}

/**
 * 获取所有保留字
 */
export function getReservedWords(): string[] {
  return Array.from(JS_RESERVED_WORDS);
}

export default {
  isReservedWord,
  handleReservedWord,
  toCamelCase,
  toPascalCase,
  toSnakeCase,
  toKebabCase,
  convertNaming,
  convertNamingBatch,
  detectNamingStrategy,
  isValidIdentifier,
  sanitizeIdentifier,
  generateUniqueIdentifier,
  getReservedWords,
  NamingStrategy,
  JS_RESERVED_WORDS,
};
