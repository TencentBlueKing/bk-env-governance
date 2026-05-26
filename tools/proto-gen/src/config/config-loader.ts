/**
 * 配置文件加载器
 * 负责加载和验证生成器配置
 */

import * as fs from 'node:fs';
import * as path from 'node:path';
import type { ProtoGenConfig } from './schema.js';
import { defaultConfig, mergeConfig as mergeConfigSchema, validateConfig as validateConfigSchema } from './schema.js';

/**
 * HTTP 客户端适配器类型
 */
export type HttpAdapterType = 'bk-http' | 'axios' | 'fetch' | 'custom';

/**
 * 命名约定类型
 */
export type NamingConvention = 'snake_case' | 'camelCase';

/**
 * 生成器配置接口
 */
export interface GeneratorConfig {
  /** 输入 proto 文件目录 */
  inputDir: string;
  /** 输出目录 */
  outputDir: string;
  /** HTTP 客户端适配器类型 */
  httpAdapter: HttpAdapterType;
  /** 自定义 HTTP 适配器路径（当 httpAdapter 为 'custom' 时） */
  customAdapterPath?: string;
  /** 字段命名约定 */
  namingConvention: NamingConvention;
  /** 是否生成 JSDoc 注释 */
  generateJsDoc: boolean;
  /** 是否生成索引文件（桶导出） */
  generateIndex: boolean;
  /** 是否启用请求/响应日志（仅开发模式） */
  enableLogging: boolean;
  /** 包含的文件模式 */
  include: string[];
  /** 排除的文件模式 */
  exclude: string[];
  /** Timestamp 转换策略 */
  timestampStrategy: 'date' | 'string' | 'number';
  /** 是否使用严格的可选字段处理 */
  strictOptional: boolean;
  /** 自定义错误处理器路径 */
  customErrorHandlerPath?: string;
  /** 基础 URL 配置键名 */
  baseUrlConfigKey: string;
}

/**
 * 默认配置
 */
export const DEFAULT_CONFIG: GeneratorConfig = {
  inputDir: './api/proto',
  outputDir: './frontend/src/api',
  httpAdapter: 'bk-http',
  namingConvention: 'snake_case',
  generateJsDoc: true,
  generateIndex: true,
  enableLogging: false,
  include: ['**/*.proto'],
  exclude: [],
  timestampStrategy: 'string',
  strictOptional: true,
  baseUrlConfigKey: 'API_BASE_URL',
};

/**
 * 配置文件名列表（按优先级排序）
 */
const CONFIG_FILE_NAMES = [
  'protogen.config.js',
  'protogen.config.cjs',
  'protogen.config.json',
  '.protogenrc',
  '.protogenrc.json',
];

/**
 * 加载配置文件
 * @param configPath 指定的配置文件路径（可选）
 * @param cwd 工作目录
 * @returns 合并后的配置
 */
export async function loadConfig(
  configPath?: string,
  cwd: string = process.cwd()
): Promise<GeneratorConfig> {
  let userConfig: Partial<GeneratorConfig> = {};

  if (configPath) {
    // 使用指定的配置文件
    userConfig = await loadConfigFile(path.resolve(cwd, configPath));
  } else {
    // 自动查找配置文件
    for (const fileName of CONFIG_FILE_NAMES) {
      const filePath = path.resolve(cwd, fileName);
      if (fs.existsSync(filePath)) {
        userConfig = await loadConfigFile(filePath);
        break;
      }
    }
  }

  // 合并默认配置和用户配置
  const config = mergeConfig(DEFAULT_CONFIG, userConfig);

  // 验证配置
  validateConfig(config);

  return config;
}

/**
 * 加载单个配置文件
 */
async function loadConfigFile(filePath: string): Promise<Partial<GeneratorConfig>> {
  if (!fs.existsSync(filePath)) {
    throw new Error(`Config file not found: ${filePath}`);
  }

  const ext = path.extname(filePath);

  if (ext === '.json' || filePath.endsWith('.protogenrc')) {
    const content = fs.readFileSync(filePath, 'utf-8');
    return JSON.parse(content) as Partial<GeneratorConfig>;
  }

  if (ext === '.js' || ext === '.cjs') {
    // 动态导入 JS 配置文件
    const configModule = await import(filePath);
    return (configModule.default ?? configModule) as Partial<GeneratorConfig>;
  }

  throw new Error(`Unsupported config file format: ${ext}`);
}

/**
 * 合并配置
 */
function mergeConfig(
  defaultConfig: GeneratorConfig,
  userConfig: Partial<GeneratorConfig>
): GeneratorConfig {
  return {
    ...defaultConfig,
    ...userConfig,
    // 数组类型需要特殊处理
    include: userConfig.include ?? defaultConfig.include,
    exclude: userConfig.exclude ?? defaultConfig.exclude,
  };
}

/**
 * 验证配置
 */
function validateConfig(config: GeneratorConfig): void {
  const errors: string[] = [];

  if (!config.inputDir) {
    errors.push('inputDir is required');
  }

  if (!config.outputDir) {
    errors.push('outputDir is required');
  }

  if (config.httpAdapter === 'custom' && !config.customAdapterPath) {
    errors.push('customAdapterPath is required when httpAdapter is "custom"');
  }

  if (!['snake_case', 'camelCase'].includes(config.namingConvention)) {
    errors.push(`Invalid namingConvention: ${config.namingConvention}`);
  }

  if (!['date', 'string', 'number'].includes(config.timestampStrategy)) {
    errors.push(`Invalid timestampStrategy: ${config.timestampStrategy}`);
  }

  if (errors.length > 0) {
    throw new Error(`Invalid configuration:\n${errors.map(e => `  - ${e}`).join('\n')}`);
  }
}

/**
 * 从命令行参数创建配置
 */
export function createConfigFromArgs(args: {
  input?: string;
  output?: string;
  config?: string;
  adapter?: string;
  naming?: string;
  logging?: boolean;
}): Partial<GeneratorConfig> {
  const config: Partial<GeneratorConfig> = {};

  if (args.input) {
    config.inputDir = args.input;
  }

  if (args.output) {
    config.outputDir = args.output;
  }

  if (args.adapter) {
    config.httpAdapter = args.adapter as HttpAdapterType;
  }

  if (args.naming) {
    config.namingConvention = args.naming as NamingConvention;
  }

  if (args.logging !== undefined) {
    config.enableLogging = args.logging;
  }

  return config;
}

export default {
  loadConfig,
  createConfigFromArgs,
  DEFAULT_CONFIG,
};
