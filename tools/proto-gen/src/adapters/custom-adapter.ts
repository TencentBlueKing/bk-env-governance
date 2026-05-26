/**
 * 自定义 HTTP 适配器支持
 * 允许用户提供自己的 HTTP 客户端实现
 */

import type { HttpAdapter, HttpAdapterConfig } from './http-adapter.interface.js';

/**
 * 自定义适配器加载器
 */
export class CustomAdapterLoader {
  /**
   * 从路径加载自定义适配器
   *
   * @param adapterPath - 适配器模块路径
   * @param config - 适配器配置
   * @returns HTTP 适配器实例
   */
  static async loadFromPath(
    adapterPath: string,
    config?: HttpAdapterConfig
  ): Promise<HttpAdapter> {
    try {
      // 动态导入适配器模块
      const module = await import(adapterPath);

      // 尝试不同的导出方式
      const AdapterClass = module.default || module.HttpAdapter || module.Adapter;

      if (!AdapterClass) {
        throw new Error('Adapter module must export a default class or named HttpAdapter/Adapter class');
      }

      // 创建适配器实例
      if (typeof AdapterClass === 'function') {
        return new AdapterClass(config);
      }

      // 如果是工厂函数
      if (typeof AdapterClass === 'object' && typeof AdapterClass.create === 'function') {
        return AdapterClass.create(config);
      }

      throw new Error('Invalid adapter export format');
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      throw new Error(`Failed to load custom adapter from ${adapterPath}: ${message}`);
    }
  }

  /**
   * 验证适配器是否实现了必需的接口
   *
   * @param adapter - 适配器实例
   * @returns 是否有效
   */
  static validateAdapter(adapter: any): adapter is HttpAdapter {
    const requiredMethods = [
      'request',
      'get',
      'post',
      'put',
      'patch',
      'delete',
      'setBaseURL',
      'setDefaultHeaders',
      'setTimeout',
    ];

    for (const method of requiredMethods) {
      if (typeof adapter[method] !== 'function') {
        console.warn(`Adapter is missing required method: ${method}`);
        return false;
      }
    }

    if (!adapter.interceptors) {
      console.warn('Adapter is missing interceptors property');
      return false;
    }

    return true;
  }

  /**
   * 包装适配器以添加额外功能
   *
   * @param adapter - 原始适配器
   * @param wrappers - 包装函数列表
   * @returns 包装后的适配器
   */
  static wrapAdapter(
    adapter: HttpAdapter,
    wrappers: Array<(adapter: HttpAdapter) => HttpAdapter>
  ): HttpAdapter {
    let wrapped = adapter;

    for (const wrapper of wrappers) {
      wrapped = wrapper(wrapped);
    }

    return wrapped;
  }
}

/**
 * 适配器工厂
 */
export class AdapterFactory {
  private static adapters = new Map<string, HttpAdapter | ((config?: HttpAdapterConfig) => HttpAdapter)>();

  /**
   * 注册适配器
   *
   * @param name - 适配器名称
   * @param adapter - 适配器实例或工厂函数
   */
  static register(
    name: string,
    adapter: HttpAdapter | ((config?: HttpAdapterConfig) => HttpAdapter)
  ): void {
    if (typeof adapter === 'function') {
      // 工厂函数，暂不创建实例
      this.adapters.set(name, adapter as any);
    } else {
      this.adapters.set(name, adapter);
    }
  }

  /**
   * 获取适配器
   *
   * @param name - 适配器名称
   * @param config - 配置
   * @returns 适配器实例
   */
  static get(name: string, config?: HttpAdapterConfig): HttpAdapter | null {
    const adapter = this.adapters.get(name);

    if (!adapter) {
      return null;
    }

    if (typeof adapter === 'function') {
      return adapter(config);
    }

    return adapter;
  }

  /**
   * 检查适配器是否已注册
   *
   * @param name - 适配器名称
   * @returns 是否已注册
   */
  static has(name: string): boolean {
    return this.adapters.has(name);
  }

  /**
   * 获取所有已注册的适配器名称
   *
   * @returns 适配器名称列表
   */
  static list(): string[] {
    return Array.from(this.adapters.keys());
  }

  /**
   * 清空所有适配器
   */
  static clear(): void {
    this.adapters.clear();
  }
}

/**
 * 适配器包装器示例
 */
export const adapterWrappers = {
  /**
   * 添加请求日志
   */
  withLogging: (adapter: HttpAdapter): HttpAdapter => {
    adapter.interceptors.request.use((config) => {
      console.log('[HTTP Request]', config.method, config.url);
      return config;
    });

    adapter.interceptors.response.use(
      (response) => {
        console.log('[HTTP Response]', response.status, response.config.url);
        return response;
      },
      async (error) => {
        console.error('[HTTP Error]', error);
        return Promise.reject(error);
      }
    );

    return adapter;
  },

  /**
   * 添加请求重试
   */
  withRetry: (maxRetries: number = 3) => (adapter: HttpAdapter): HttpAdapter => {
    adapter.interceptors.response.use(
      (response) => response,
      async (error) => {
        const config = error.config as any;

        if (!config || config.retryCount >= maxRetries) {
          throw error;
        }

        config.retryCount = (config.retryCount || 0) + 1;

        // 延迟后重试
        await new Promise((resolve) => setTimeout(resolve, 1000));

        // 重新发起请求（会抛出新的错误或返回成功响应）
        try {
          await adapter.request(config);
        } catch (retryError: any) {
          throw retryError;
        }

        throw error;
      }
    );

    return adapter;
  },

  /**
   * 添加请求缓存
   */
  withCache: (cacheTime: number = 60000) => (adapter: HttpAdapter): HttpAdapter => {
    const cache = new Map<string, { data: any; timestamp: number }>();

    adapter.interceptors.request.use((config) => {
      if (config.method === 'GET') {
        const cacheKey = `${config.url}?${JSON.stringify(config.params)}`;
        const cached = cache.get(cacheKey);

        if (cached && Date.now() - cached.timestamp < cacheTime) {
          // 返回缓存数据（这需要特殊处理）
          (config as any).useCached = cached.data;
        }
      }

      return config;
    });

    return adapter;
  },
};

export default {
  CustomAdapterLoader,
  AdapterFactory,
  adapterWrappers,
};
