/**
 * 配置文件 Schema
 * 定义 protogen.config.js 的结构和类型
 */

import type { NamingStrategy } from '../utils/naming.js';

/**
 * 生成器配置
 */
export interface ProtoGenConfig {
  /**
   * 输入配置
   */
  input: {
    /** Proto 文件目录 */
    protoDir: string;
    /** Proto 文件glob 模式 */
    patterns?: string[];
    /** 要排除的文件 */
    exclude?: string[];
  };

  /**
   * 输出配置
   */
  output: {
    /** 输出目录 */
    dir: string;
    /** 是否清理输出目录 */
    clean?: boolean;
    /** 是否覆盖已存在的文件 */
    overwrite?: boolean;
  };

  /**
   * 命名约定
   */
  naming?: {
    /** 命名策略 */
    strategy?: NamingStrategy;
    /** 是否保留 proto 原始命名 */
    preserveProtoNames?: boolean;
    /** 自定义命名映射 */
    customMappings?: Record<string, string>;
  };

  /**
   * HTTP 客户端配置
   */
  httpClient?: {
    /** 适配器类型 */
    adapter?: 'bk-http' | 'axios' | 'fetch' | 'custom';
    /** 基础 URL */
    baseURL?: string;
    /** 超时时间（毫秒） */
    timeout?: number;
    /** 自定义适配器路径 */
    customAdapterPath?: string;
  };

  /**
   * 错误处理配置
   */
  errorHandling?: {
    /** 是否包含详细错误信息 */
    includeDetails?: boolean;
    /** 是否记录错误到控制台 */
    logErrors?: boolean;
    /** 自定义错误消息映射 */
    customMessages?: Record<number, string>;
    /** 自定义错误处理器路径 */
    customHandlerPath?: string;
  };

  /**
   * 拦截器配置
   */
  interceptors?: {
    /** 是否添加认证头 */
    includeAuth?: boolean;
    /** 认证头名称 */
    authHeaderName?: string;
    /** 认证令牌来源 */
    authTokenSource?: 'localStorage' | 'sessionStorage' | 'cookie';
    /** 认证令牌键名 */
    authTokenKey?: string;
    /** 是否添加请求 ID */
    includeRequestId?: boolean;
    /** 是否添加时间戳 */
    includeTimestamp?: boolean;
  };

  /**
   * 响应转换配置
   */
  transform?: {
    /** 是否转换 Timestamp */
    convertTimestamp?: boolean;
    /** 是否转换 Duration */
    convertDuration?: boolean;
    /** 是否递归转换 */
    recursive?: boolean;
  };

  /**
   * 类型生成配置
   */
  types?: {
    /** 是否生成枚举 */
    generateEnums?: boolean;
    /** 使用 TypeScript enum 还是 union type */
    useEnumType?: boolean;
    /** 是否生成类型守卫 */
    generateTypeGuards?: boolean;
    /** 可选字段策略 */
    optionalFieldStrategy?: 'strict' | 'proto3' | 'lenient';
  };

  /**
   * 代码生成选项
   */
  generation?: {
    /** 是否生成 JSDoc 注释 */
    generateJsDoc?: boolean;
    /** 是否格式化生成的代码 */
    format?: boolean;
    /** 是否生成 index.ts 文件 */
    generateIndexFiles?: boolean;
    /** 是否生成服务目录结构 */
    generateDirectoryStructure?: boolean;
  };

  /**
   * 日志配置
   */
  logging?: {
    /** 日志级别 */
    level?: 'silent' | 'error' | 'warn' | 'info' | 'debug';
    /** 是否显示详细日志 */
    verbose?: boolean;
    /** 是否显示进度 */
    showProgress?: boolean;
  };

  /**
   * 插件配置
   */
  plugins?: Array<ProtoGenPlugin | string>;

  /**
   * 钩子函数
   */
  hooks?: {
    /** 生成前钩子 */
    beforeGenerate?: (config: ProtoGenConfig) => void | Promise<void>;
    /** 生成后钩子 */
    afterGenerate?: (files: string[]) => void | Promise<void>;
    /** 文件写入前钩子 */
    beforeWrite?: (filePath: string, content: string) => string | Promise<string>;
    /** 文件写入后钩子 */
    afterWrite?: (filePath: string) => void | Promise<void>;
  };
}

/**
 * 插件接口
 */
export interface ProtoGenPlugin {
  /** 插件名称 */
  name: string;
  /** 插件版本 */
  version?: string;
  /** 插件应用函数 */
  apply: (config: ProtoGenConfig) => void | Promise<void>;
}

/**
 * 默认配置
 */
export const defaultConfig: Required<ProtoGenConfig> = {
  input: {
    protoDir: './api/proto',
    patterns: ['**/*.proto'],
    exclude: [],
  },
  output: {
    dir: './src/api',
    clean: false,
    overwrite: true,
  },
  naming: {
    strategy: 'preserve' as NamingStrategy,
    preserveProtoNames: true,
    customMappings: {},
  },
  httpClient: {
    adapter: 'bk-http',
    baseURL: '/api',
    timeout: 30000,
    customAdapterPath: undefined,
  },
  errorHandling: {
    includeDetails: true,
    logErrors: true,
    customMessages: {},
    customHandlerPath: undefined,
  },
  interceptors: {
    includeAuth: true,
    authHeaderName: 'X-Bk-Token',
    authTokenSource: 'localStorage',
    authTokenKey: 'bk_token',
    includeRequestId: true,
    includeTimestamp: false,
  },
  transform: {
    convertTimestamp: true,
    convertDuration: true,
    recursive: true,
  },
  types: {
    generateEnums: true,
    useEnumType: true,
    generateTypeGuards: false,
    optionalFieldStrategy: 'strict',
  },
  generation: {
    generateJsDoc: true,
    format: true,
    generateIndexFiles: true,
    generateDirectoryStructure: true,
  },
  logging: {
    level: 'info',
    verbose: false,
    showProgress: true,
  },
  plugins: [],
  hooks: {},
};

/**
 * 合并配置
 *
 * @param userConfig - 用户配置
 * @param defaultConf - 默认配置
 * @returns 合并后的配置
 */
export function mergeConfig(
  userConfig: Partial<ProtoGenConfig>,
  defaultConf: ProtoGenConfig = defaultConfig
): ProtoGenConfig {
  return {
    input: { ...defaultConf.input, ...userConfig.input },
    output: { ...defaultConf.output, ...userConfig.output },
    naming: { ...defaultConf.naming, ...userConfig.naming },
    httpClient: { ...defaultConf.httpClient, ...userConfig.httpClient },
    errorHandling: { ...defaultConf.errorHandling, ...userConfig.errorHandling },
    interceptors: { ...defaultConf.interceptors, ...userConfig.interceptors },
    transform: { ...defaultConf.transform, ...userConfig.transform },
    types: { ...defaultConf.types, ...userConfig.types },
    generation: { ...defaultConf.generation, ...userConfig.generation },
    logging: { ...defaultConf.logging, ...userConfig.logging },
    plugins: userConfig.plugins || defaultConf.plugins,
    hooks: { ...defaultConf.hooks, ...userConfig.hooks },
  };
}

/**
 * 验证配置
 *
 * @param config - 配置对象
 * @returns 验证结果
 */
export function validateConfig(config: ProtoGenConfig): {
  valid: boolean;
  errors: string[];
} {
  const errors: string[] = [];

  // 验证输入目录
  if (!config.input?.protoDir) {
    errors.push('input.protoDir is required');
  }

  // 验证输出目录
  if (!config.output?.dir) {
    errors.push('output.dir is required');
  }

  // 验证 HTTP 客户端适配器
  if (config.httpClient?.adapter === 'custom' && !config.httpClient.customAdapterPath) {
    errors.push('httpClient.customAdapterPath is required when adapter is "custom"');
  }

  // 验证日志级别
  const validLevels = ['silent', 'error', 'warn', 'info', 'debug'];
  if (config.logging?.level && !validLevels.includes(config.logging.level)) {
    errors.push(`Invalid logging level: ${config.logging.level}`);
  }

  return {
    valid: errors.length === 0,
    errors,
  };
}

/**
 * 从文件加载配置
 *
 * @param configPath - 配置文件路径
 * @returns 配置对象
 */
export async function loadConfigFromFile(configPath: string): Promise<ProtoGenConfig> {
  try {
    // 动态导入配置文件
    const userConfig = await import(configPath);
    const config = userConfig.default || userConfig;

    // 合并配置
    return mergeConfig(config);
  } catch (error) {
    throw new Error(`Failed to load config from ${configPath}: ${error}`);
  }
}

export default {
  defaultConfig,
  mergeConfig,
  validateConfig,
  loadConfigFromFile,
};
