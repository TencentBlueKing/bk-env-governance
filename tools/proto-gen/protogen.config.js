/**
 * Proto API Generator Configuration
 * 蓝鲸环境治理平台 - Proto 代码生成配置
 *
 * @type {import('./tools/proto-gen/src/config/schema').ProtoGenConfig}
 */

module.exports = {
  /**
   * Input configuration
   */
  input: {
    // Directory containing proto files
    protoDir: './api/proto',

    // Glob patterns to include
    patterns: ['**/*.proto'],

    // Patterns to exclude (不包含 Google 标准库文件)
    exclude: ['**/google/**/*.proto'],
  },

  /**
   * Output configuration
   */
  output: {
    // Output directory for generated files
    dir: './frontend/src/api',

    // Clean output directory before generating
    clean: false,

    // Overwrite existing files
    overwrite: true,
  },

  /**
   * Naming conventions
   */
  naming: {
    // Naming strategy: 'preserve' | 'camelCase' | 'PascalCase' | 'snake_case' | 'kebab-case'
    // 保持 snake_case，符合蓝鲸前端规范
    strategy: 'preserve',

    // Preserve proto original names
    preserveProtoNames: true,
  },

  /**
   * HTTP Client configuration
   */
  httpClient: {
    // Adapter type: 'bk-http' | 'axios' | 'fetch' | 'custom'
    adapter: 'bk-http',

    // Base URL for API requests
    baseURL: '/api',

    // Request timeout in milliseconds
    timeout: 30000,
  },

  /**
   * Error handling configuration
   */
  errorHandling: {
    // Include detailed error information
    includeDetails: true,

    // Log errors to console
    logErrors: true,

    // Custom error messages by HTTP status code
    customMessages: {
      400: '请求参数错误',
      401: '未授权，请重新登录',
      403: '权限不足',
      404: '资源不存在',
      500: '服务器内部错误',
      502: '网关错误',
      503: '服务暂时不可用',
    },
  },

  /**
   * Interceptor configuration
   */
  interceptors: {
    // Add authentication headers
    includeAuth: true,

    // Authentication header name (蓝鲸标准)
    authHeaderName: 'X-Bkapi-Authorization',

    // Token source: 'localStorage' | 'sessionStorage' | 'cookie'
    authTokenSource: 'cookie',

    // Token key name
    authTokenKey: 'bk_token',

    // Add request ID
    includeRequestId: true,

    // Add timestamp
    includeTimestamp: false,
  },

  /**
   * Response transformation
   */
  transform: {
    // Convert proto Timestamp to Date
    convertTimestamp: true,

    // Convert proto Duration to milliseconds
    convertDuration: true,

    // Recursively transform nested objects
    recursive: true,
  },

  /**
   * Type generation
   */
  types: {
    // Generate enum definitions
    generateEnums: true,

    // Use TypeScript enum (true) or union type (false)
    useEnumType: true,

    // Generate type guard functions
    generateTypeGuards: false,

    // Optional field strategy: 'strict' | 'proto3' | 'lenient'
    optionalFieldStrategy: 'proto3',
  },

  /**
   * Code generation options
   */
  generation: {
    // Generate JSDoc comments
    generateJsDoc: true,

    // Format generated code with Prettier
    format: true,

    // Generate index.ts barrel exports
    generateIndexFiles: true,

    // Generate directory structure matching proto packages
    generateDirectoryStructure: true,
  },

  /**
   * Logging configuration
   */
  logging: {
    // Log level: 'silent' | 'error' | 'warn' | 'info' | 'debug'
    level: 'info',

    // Show verbose logs
    verbose: false,

    // Show progress bar
    showProgress: true,
  },
};
