/**
 * 自定义错误处理器支持
 * 允许用户提供自己的错误处理逻辑
 */

import type { StandardError } from '../generator/error-handler-generator.js';

/**
 * 错误处理器函数类型
 */
export type ErrorHandler = (error: any) => StandardError | Promise<StandardError>;

/**
 * 错误过滤器函数类型
 */
export type ErrorFilter = (error: StandardError) => boolean;

/**
 * 错误转换器函数类型
 */
export type ErrorTransformer = (error: StandardError) => StandardError | Promise<StandardError>;

/**
 * 自定义错误处理器管理器
 */
export class CustomErrorHandlerManager {
  private handlers: ErrorHandler[] = [];
  private filters: ErrorFilter[] = [];
  private transformers: ErrorTransformer[] = [];

  /**
   * 添加错误处理器
   *
   * @param handler - 错误处理器函数
   */
  addHandler(handler: ErrorHandler): void {
    this.handlers.push(handler);
  }

  /**
   * 添加错误过滤器
   *
   * @param filter - 错误过滤器函数
   */
  addFilter(filter: ErrorFilter): void {
    this.filters.push(filter);
  }

  /**
   * 添加错误转换器
   *
   * @param transformer - 错误转换器函数
   */
  addTransformer(transformer: ErrorTransformer): void {
    this.transformers.push(transformer);
  }

  /**
   * 处理错误
   *
   * @param error - 原始错误
   * @returns 标准化错误
   */
  async handleError(error: any): Promise<StandardError> {
    // 如果有自定义处理器，依次调用
    let processedError: StandardError | null = null;

    for (const handler of this.handlers) {
      try {
        processedError = await handler(error);
        if (processedError) {
          break;
        }
      } catch (handlerError) {
        console.error('Error handler failed:', handlerError);
      }
    }

    // 如果没有处理器处理，使用默认转换
    if (!processedError) {
      processedError = this.defaultHandler(error);
    }

    // 应用过滤器
    for (const filter of this.filters) {
      if (!filter(processedError)) {
        // 过滤掉此错误
        throw new Error('Error filtered out');
      }
    }

    // 应用转换器
    for (const transformer of this.transformers) {
      processedError = await transformer(processedError);
    }

    return processedError;
  }

  /**
   * 默认错误处理器
   */
  private defaultHandler(error: any): StandardError {
    return {
      status: error?.response?.status || error?.status || 500,
      message: error?.response?.data?.message || error?.message || 'Unknown error',
      code: error?.response?.data?.code || error?.code,
      details: error?.response?.data,
      raw: error,
    };
  }

  /**
   * 清空所有处理器
   */
  clear(): void {
    this.handlers = [];
    this.filters = [];
    this.transformers = [];
  }
}

/**
 * 预定义的错误处理器
 */
export const errorHandlers = {
  /**
   * 网络错误处理器
   */
  networkError: (error: any): StandardError | null => {
    if (!error.response && error.request) {
      return {
        status: 0,
        message: 'Network error: Unable to reach server',
        code: 'NETWORK_ERROR',
        raw: error,
      };
    }
    return null;
  },

  /**
   * 超时错误处理器
   */
  timeoutError: (error: any): StandardError | null => {
    if (error.code === 'ECONNABORTED' || error.message?.includes('timeout')) {
      return {
        status: 408,
        message: 'Request timeout',
        code: 'TIMEOUT_ERROR',
        raw: error,
      };
    }
    return null;
  },

  /**
   * 认证错误处理器
   */
  authError: (error: any): StandardError | null => {
    const status = error?.response?.status;
    if (status === 401 || status === 403) {
      return {
        status,
        message: status === 401 ? 'Authentication required' : 'Access denied',
        code: status === 401 ? 'AUTH_REQUIRED' : 'ACCESS_DENIED',
        raw: error,
      };
    }
    return null;
  },

  /**
   * 验证错误处理器
   */
  validationError: (error: any): StandardError | null => {
    if (error?.response?.status === 422) {
      return {
        status: 422,
        message: 'Validation failed',
        code: 'VALIDATION_ERROR',
        details: error?.response?.data?.errors || error?.response?.data,
        raw: error,
      };
    }
    return null;
  },
};

/**
 * 预定义的错误过滤器
 */
export const errorFilters = {
  /**
   * 忽略已取消的请求
   */
  ignoreCancelled: (error: StandardError): boolean => {
    return error.code !== 'CANCELLED' && error.message !== 'Request cancelled';
  },

  /**
   * 只处理客户端错误
   */
  clientErrorsOnly: (error: StandardError): boolean => {
    return error.status >= 400 && error.status < 500;
  },

  /**
   * 只处理服务器错误
   */
  serverErrorsOnly: (error: StandardError): boolean => {
    return error.status >= 500 && error.status < 600;
  },
};

/**
 * 预定义的错误转换器
 */
export const errorTransformers = {
  /**
   * 添加时间戳
   */
  addTimestamp: (error: StandardError): StandardError => {
    return {
      ...error,
      details: {
        ...error.details,
        timestamp: new Date().toISOString(),
      },
    };
  },

  /**
   * 添加请求 ID
   */
  addRequestId: (error: StandardError): StandardError => {
    const requestId = `${Date.now()}-${Math.random().toString(36).substr(2, 9)}`;
    return {
      ...error,
      details: {
        ...error.details,
        requestId,
      },
    };
  },

  /**
   * 本地化错误消息
   */
  localizeMessage: (locale: string = 'zh-CN') => (error: StandardError): StandardError => {
    // 这里可以根据 locale 转换错误消息
    // 简化示例
    const messageMap: Record<string, Record<string, string>> = {
      'zh-CN': {
        'Network error: Unable to reach server': '网络错误：无法连接到服务器',
        'Request timeout': '请求超时',
        'Authentication required': '需要认证',
        'Access denied': '访问被拒绝',
      },
    };

    const localizedMessage = messageMap[locale]?.[error.message] || error.message;

    return {
      ...error,
      message: localizedMessage,
    };
  },
};

/**
 * 从配置文件加载自定义错误处理器
 *
 * @param handlerPath - 处理器模块路径
 * @returns 错误处理器函数
 */
export async function loadCustomErrorHandler(handlerPath: string): Promise<ErrorHandler> {
  try {
    const module = await import(handlerPath);
    const handler = module.default || module.errorHandler || module.handler;

    if (typeof handler !== 'function') {
      throw new Error('Error handler module must export a function');
    }

    return handler;
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error);
    throw new Error(`Failed to load custom error handler from ${handlerPath}: ${message}`);
  }
}

export default {
  CustomErrorHandlerManager,
  errorHandlers,
  errorFilters,
  errorTransformers,
  loadCustomErrorHandler,
};
