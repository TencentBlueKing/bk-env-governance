/**
 * Proto API Generator Configuration
 *
 * This is an example configuration file for the proto-gen tool.
 * Copy this file to your project root and rename it to:
 * - protogen.config.js (recommended)
 * - protogen.config.cjs
 * - protogen.config.json
 * - .protogenrc
 *
 * @type {import('./src/config/schema').ProtoGenConfig}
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

    // Patterns to exclude
    exclude: ['**/*.test.proto', '**/internal/**'],
  },

  /**
   * Output configuration
   */
  output: {
    // Output directory for generated files
    dir: './src/api',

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
    strategy: 'preserve',

    // Preserve proto original names
    preserveProtoNames: true,

    // Custom name mappings
    customMappings: {
      // 'original_name': 'customName',
    },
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

    // Path to custom adapter (when adapter is 'custom')
    // customAdapterPath: './src/custom-adapter.ts',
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
      404: '资源不存在',
      500: '服务器内部错误',
    },

    // Path to custom error handler
    // customHandlerPath: './src/custom-error-handler.ts',
  },

  /**
   * Interceptor configuration
   */
  interceptors: {
    // Add authentication headers
    includeAuth: true,

    // Authentication header name
    authHeaderName: 'X-Bk-Token',

    // Token source: 'localStorage' | 'sessionStorage' | 'cookie'
    authTokenSource: 'localStorage',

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
    optionalFieldStrategy: 'strict',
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

  /**
   * Plugins
   * Array of plugin names or plugin objects
   */
  plugins: [
    // Example: 'proto-gen-plugin-validation',
    // Example: { name: 'platform-plugin', options: {} },
  ],

  /**
   * Lifecycle hooks
   */
  hooks: {
    // Before generation starts
    async beforeGenerate(config) {
      console.log('Starting proto generation...');
    },

    // After generation completes
    async afterGenerate(files) {
      console.log(`Generated ${files.length} files`);
    },

    // Before writing each file
    async beforeWrite(filePath, content) {
      // Transform content if needed
      return content;
    },

    // After writing each file
    async afterWrite(filePath) {
      console.log(`Written: ${filePath}`);
    },
  },
};
