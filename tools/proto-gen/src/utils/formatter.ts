/**
 * 代码格式化工具
 * 使用 Prettier 格式化生成的代码
 */

import prettier from 'prettier';
import * as path from 'node:path';

/**
 * 格式化选项
 */
export interface FormatOptions {
  /** 解析器类型 */
  parser?: 'typescript' | 'babel' | 'json';
  /** 配置文件路径 */
  configPath?: string;
  /** 是否使用项目配置 */
  useProjectConfig?: boolean;
}

/**
 * 格式化 TypeScript 代码
 */
export async function formatTypeScript(
  code: string,
  options: FormatOptions = {}
): Promise<string> {
  const { parser = 'typescript', configPath, useProjectConfig = true } = options;

  try {
    // 查找 prettier 配置
    let config: prettier.Options | null = null;

    if (useProjectConfig) {
      const searchPath = configPath ?? process.cwd();
      config = await prettier.resolveConfig(searchPath);
    }

    // 合并默认配置
    const finalOptions: prettier.Options = {
      parser,
      ...getDefaultPrettierConfig(),
      ...config,
    };

    // 格式化代码
    return await prettier.format(code, finalOptions);
  } catch (error) {
    // 如果格式化失败，返回原始代码
    console.warn('Failed to format code, returning unformatted:', error);
    return code;
  }
}

/**
 * 格式化 JSON 代码
 */
export async function formatJson(json: string, options: FormatOptions = {}): Promise<string> {
  return formatTypeScript(json, {
    ...options,
    parser: 'json',
  });
}

/**
 * 批量格式化代码
 */
export async function formatFiles(
  files: Array<{ content: string; type?: string }>,
  options: FormatOptions = {}
): Promise<Array<{ content: string; formatted: boolean }>> {
  const results: Array<{ content: string; formatted: boolean }> = [];

  for (const file of files) {
    try {
      const formatted = await formatTypeScript(file.content, options);
      results.push({ content: formatted, formatted: true });
    } catch (error) {
      console.warn('Failed to format file:', error);
      results.push({ content: file.content, formatted: false });
    }
  }

  return results;
}

/**
 * 获取默认的 Prettier 配置
 */
function getDefaultPrettierConfig(): prettier.Options {
  return {
    semi: true,
    singleQuote: true,
    trailingComma: 'all',
    printWidth: 100,
    tabWidth: 2,
    useTabs: false,
    arrowParens: 'avoid',
    endOfLine: 'lf',
  };
}

/**
 * 检查代码是否需要格式化
 */
export async function needsFormatting(code: string, options: FormatOptions = {}): Promise<boolean> {
  try {
    const formatted = await formatTypeScript(code, options);
    return code !== formatted;
  } catch (error) {
    return false;
  }
}

/**
 * 获取格式化差异
 */
export async function getFormattingDiff(
  code: string,
  options: FormatOptions = {}
): Promise<{ original: string; formatted: string; diff: string[] }> {
  const formatted = await formatTypeScript(code, options);

  const originalLines = code.split('\n');
  const formattedLines = formatted.split('\n');

  const diff: string[] = [];
  const maxLines = Math.max(originalLines.length, formattedLines.length);

  for (let i = 0; i < maxLines; i++) {
    const original = originalLines[i] ?? '';
    const formattedLine = formattedLines[i] ?? '';

    if (original !== formattedLine) {
      diff.push(`Line ${i + 1}:`);
      diff.push(`- ${original}`);
      diff.push(`+ ${formattedLine}`);
    }
  }

  return {
    original: code,
    formatted,
    diff,
  };
}

/**
 * 验证代码格式
 */
export async function validateFormat(code: string, options: FormatOptions = {}): Promise<boolean> {
  try {
    const formatted = await formatTypeScript(code, options);
    return code === formatted;
  } catch (error) {
    return false;
  }
}

/**
 * 格式化并验证代码
 */
export async function formatAndValidate(
  code: string,
  options: FormatOptions = {}
): Promise<{ formatted: string; valid: boolean; error?: string }> {
  try {
    const formatted = await formatTypeScript(code, options);
    const valid = await validateFormat(formatted, options);

    return {
      formatted,
      valid,
    };
  } catch (error) {
    return {
      formatted: code,
      valid: false,
      error: error instanceof Error ? error.message : String(error),
    };
  }
}

/**
 * 创建格式化器实例
 */
export function createFormatter(options: FormatOptions = {}) {
  return {
    format: (code: string) => formatTypeScript(code, options),
    formatJson: (json: string) => formatJson(json, options),
    needsFormatting: (code: string) => needsFormatting(code, options),
    validate: (code: string) => validateFormat(code, options),
  };
}

export default {
  formatTypeScript,
  formatJson,
  formatFiles,
  needsFormatting,
  getFormattingDiff,
  validateFormat,
  formatAndValidate,
  createFormatter,
};
