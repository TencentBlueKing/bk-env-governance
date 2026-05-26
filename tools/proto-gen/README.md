# Proto API Generator

自动从 Protocol Buffer 定义生成 TypeScript API 客户端代码。

## 功能特性

- ✨ **自动生成**: 从 `.proto` 文件自动生成类型化的 TypeScript API 客户端
- 🔒 **类型安全**: 完整的 TypeScript 类型定义和编译时检查
- 🎯 **智能映射**: 自动映射 proto 类型到 TypeScript 类型
- 🌐 **HTTP 集成**: 内置蓝鲸标准 HTTP 客户端支持
- 🔄 **自动转换**: Timestamp、Duration 等特殊类型自动转换
- 📦 **模块化**: 按服务组织代码，提供桶导出
- ⚙️ **可配置**: 丰富的配置选项，支持自定义
- 📝 **文档完善**: 自动生成 JSDoc 注释

## 快速开始

### 安装

```bash
npm install --save-dev @bk-env-governance/proto-gen
```

### 基本使用

1. 创建配置文件 `protogen.config.js`:

```javascript
module.exports = {
  input: {
    protoDir: './api/proto',
  },
  output: {
    dir: './src/api',
  },
};
```

2. 构建工具:

```bash
cd tools/proto-gen
npm install
npx tsc
```

3. 运行生成器:

```bash
# 方式 1: 在 frontend 目录使用 pnpm 脚本（自动构建 + 生成）
cd frontend
pnpm gen:api

# 方式 2: 手动执行 CLI
node tools/proto-gen/dist/cli.js generate -i ./api/proto -o ./frontend/src/api
```

## 配置

### 完整配置示例

参考 [`protogen.config.example.js`](./protogen.config.example.js) 查看完整配置选项。

### 主要配置项

#### 输入输出

```javascript
{
  input: {
    protoDir: './api/proto',      // Proto 文件目录
    patterns: ['**/*.proto'],      // 包含的文件模式
    exclude: ['**/*.test.proto'],  // 排除的文件模式
  },
  output: {
    dir: './src/api',              // 输出目录
    clean: false,                  // 是否清理输出目录
    overwrite: true,               // 是否覆盖已存在文件
  },
}
```

#### 命名约定

```javascript
{
  naming: {
    strategy: 'preserve',          // 命名策略
    preserveProtoNames: true,      // 保留 proto 原始命名
    customMappings: {},            // 自定义名称映射
  },
}
```

命名策略选项:
- `preserve`: 保留原始命名（默认，推荐用于蓝鲸项目）
- `camelCase`: 转换为驼峰命名
- `PascalCase`: 转换为帕斯卡命名
- `snake_case`: 转换为下划线命名
- `kebab-case`: 转换为连字符命名

#### HTTP 客户端

```javascript
{
  httpClient: {
    adapter: 'bk-http',            // 适配器类型
    baseURL: '/api',               // API 基础 URL
    timeout: 30000,                // 超时时间（毫秒）
  },
}
```

适配器选项:
- `bk-http`: 蓝鲸标准 HTTP 客户端（默认）
- `axios`: 使用 Axios
- `fetch`: 使用原生 Fetch API
- `custom`: 自定义适配器

#### 类型生成

```javascript
{
  types: {
    generateEnums: true,           // 生成枚举
    useEnumType: true,             // 使用 TS enum
    generateTypeGuards: false,     // 生成类型守卫
    optionalFieldStrategy: 'strict', // 可选字段策略
  },
}
```

## CLI 使用

CLI 采用子命令模式，主要命令为 `generate`（别名 `gen`）和 `init`。

### 基本命令

```bash
# 生成 API 代码（指定输入输出目录）
proto-gen generate -i ./api/proto -o ./frontend/src/api

# 使用配置文件
proto-gen generate -c ./protogen.config.js

# 启用详细日志
proto-gen generate -i ./api/proto -o ./src/api -v

# 初始化配置文件
proto-gen init

# 显示帮助
proto-gen --help
proto-gen generate --help
```

### generate 命令选项

| 选项 | 描述 | 默认值 |
|------|------|--------|
| `-c, --config <path>` | 配置文件路径 | 自动查找 |
| `-i, --input <path>` | Proto 文件目录 | `./api/proto` |
| `-o, --output <path>` | 输出目录 | `./src/api` |
| `-a, --adapter <type>` | HTTP 适配器类型 | `bk-http` |
| `-n, --naming <convention>` | 命名约定 | `preserve` |
| `-l, --logging` | 启用请求/响应日志 | `false` |
| `-v, --verbose` | 详细日志 | `false` |
| `--no-jsdoc` | 禁用 JSDoc 注释 | - |
| `--no-index` | 禁用索引文件 | - |

## 生成的代码结构

```
src/api/
├── credential/
│   ├── types.ts          # 类型定义
│   ├── api.ts            # API 方法
│   └── index.ts          # 桶导出
├── space/
│   ├── types.ts
│   ├── api.ts
│   └── index.ts
├── http-adapter.ts       # HTTP 适配器接口
├── bk-http-adapter.ts    # 蓝鲸 HTTP 实现
├── error-handler.ts      # 错误处理
├── interceptors.ts       # 拦截器
├── response-transformer.ts # 响应转换
└── index.ts              # 根导出
```

## 使用示例

### 基本 API 调用

```typescript
import { createCredential } from '@/api/credential';

// 调用 API
const result = await createCredential({
  name: 'my-credential',
  type: 'password',
  value: 'secret',
});

console.log(result);
```

### 使用类型

```typescript
import type { Credential, CredentialType } from '@/api/credential';

const credential: Credential = {
  id: '123',
  name: 'test',
  type: CredentialType.PASSWORD,
  created_at: new Date(),
};
```

### 自定义 HTTP 客户端

```typescript
import { httpClient } from '@/api';

// 设置基础 URL
httpClient.setBaseURL('https://api.example.com');

// 设置默认请求头
httpClient.setDefaultHeaders({
  'X-Custom-Header': 'value',
});

// 添加请求拦截器
httpClient.interceptors.request.use((config) => {
  // 修改请求配置
  return config;
});

// 添加响应拦截器
httpClient.interceptors.response.use(
  (response) => response,
  (error) => {
    // 处理错误
    return Promise.reject(error);
  }
);
```

## 高级功能

### 自定义适配器

创建自定义 HTTP 适配器:

```typescript
// src/custom-adapter.ts
import type { HttpAdapter } from '@/api/http-adapter';

export class CustomAdapter implements HttpAdapter {
  // 实现 HttpAdapter 接口
}
```

配置使用:

```javascript
// protogen.config.js
module.exports = {
  httpClient: {
    adapter: 'custom',
    customAdapterPath: './src/custom-adapter.ts',
  },
};
```

### 自定义错误处理

创建自定义错误处理器:

```typescript
// src/custom-error-handler.ts
export function customErrorHandler(error: any) {
  return {
    status: error.status,
    message: '自定义错误消息',
    code: error.code,
  };
}
```

配置使用:

```javascript
// protogen.config.js
module.exports = {
  errorHandling: {
    customHandlerPath: './src/custom-error-handler.ts',
  },
};
```

### 生命周期钩子

```javascript
// protogen.config.js
module.exports = {
  hooks: {
    async beforeGenerate(config) {
      console.log('准备生成...');
    },
    async afterGenerate(files) {
      console.log(`已生成 ${files.length} 个文件`);
    },
    async beforeWrite(filePath, content) {
      // 可以修改内容
      return content;
    },
    async afterWrite(filePath) {
      console.log(`已写入: ${filePath}`);
    },
  },
};
```

## 类型映射

| Proto 类型 | TypeScript 类型 |
|-----------|----------------|
| `int32, int64, uint32, uint64` | `number` |
| `float, double` | `number` |
| `bool` | `boolean` |
| `string` | `string` |
| `bytes` | `Uint8Array` |
| `repeated T` | `T[]` |
| `map<K, V>` | `Record<K, V>` |
| `google.protobuf.Timestamp` | `Date` |
| `google.protobuf.Duration` | `number` (毫秒) |
| `google.protobuf.Empty` | `Record<string, never>` |
| `enum` | TypeScript `enum` 或 union type |

## 故障排除

### 常见问题

**Q: 生成的代码有 TypeScript 错误**

A: 确保安装了所有依赖，并运行 `npm install`。检查生成的导入路径是否正确。

**Q: HTTP 请求失败**

A: 检查 `baseURL` 配置是否正确，确保后端服务正在运行。

**Q: 类型不匹配**

A: 重新运行 `npm run gen:api` 重新生成代码。确保 proto 文件和生成的代码版本一致。

**Q: 找不到配置文件**

A: 确保配置文件名正确：`protogen.config.js`、`protogen.config.cjs` 或 `.protogenrc`。

## 开发

### 项目结构

```
tools/proto-gen/
├── src/
│   ├── adapters/          # HTTP 适配器
│   ├── config/            # 配置管理
│   ├── generator/         # 代码生成器
│   ├── mappers/           # 类型映射
│   ├── parser/            # Proto 解析
│   └── utils/             # 工具函数
├── tests/                 # 测试文件
├── package.json
├── tsconfig.json
└── README.md
```

### 构建

```bash
npm run build
```

### 测试

```bash
npm test
```

### 开发模式

```bash
npm run dev
```

## 贡献

欢迎贡献！请阅读 [贡献指南](../../CONTRIBUTING.md)。

## 许可证

MIT

## 相关链接

- [Protocol Buffers 文档](https://protobuf.dev/)
- [TypeScript 文档](https://www.typescriptlang.org/)
- [蓝鲸开发文档](https://bk.tencent.com/docs/)

## 更新日志

查看 [CHANGELOG.md](./CHANGELOG.md) 了解版本历史。
