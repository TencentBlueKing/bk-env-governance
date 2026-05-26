# Proto-Gen 使用指南

## 概述

proto-gen 是一个基于 Protocol Buffers 定义自动生成前端 API 客户端代码的工具。

## 快速开始

### 1. 生成 API 客户端代码

```bash
# 方式 1: 在 frontend 目录使用 pnpm 脚本（推荐，自动构建 proto-gen 后生成）
cd frontend
pnpm gen:api

# 方式 2: 使用便捷脚本（Docker 容器内执行）
./scripts/gen-api-client.sh

# 方式 3: 手动执行
cd tools/proto-gen
npm install
npx tsc
cd ../..
node tools/proto-gen/dist/cli.js generate -i ./api/proto -o ./frontend/src/api
```

### 2. 生成的文件结构

```
frontend/src/api/
├── spaceservice/
│   └── api.ts              # Space 服务的 API 方法
├── environmentservice/
│   └── api.ts              # Environment 服务的 API 方法
├── componentservice/
│   └── api.ts              # Component 服务的 API 方法
└── ...（其他服务）
```

### 3. 使用生成的 API

```typescript
import { CreateSpace, ListSpaces } from '@/api/spaceservice/api';

// 创建空间
const response = await CreateSpace({
  name: 'my-space',
  display_name: '我的空间',
  description: '测试空间',
  owner: 'user123',
});

// 列表查询
const spaces = await ListSpaces({
  page: 1,
  page_size: 20,
});
```

## 配置文件

配置文件位于项目根目录：`protogen.config.js`

### 主要配置项

- **input.protoDir**: Proto 文件目录（默认: `./api/proto`）
- **output.dir**: 输出目录（默认: `./frontend/src/api`）
- **httpClient.adapter**: HTTP 客户端类型（默认: `bk-http`）
- **httpClient.baseURL**: API 基础路径（默认: `/api`）
- **naming.strategy**: 命名策略（`preserve`, `camelCase`, `snake_case` 等）

## 已知问题

### 当前版本限制

1. **HTTP 注解解析**: 目前生成的 URL 使用默认路径，尚未完全提取 proto 文件中的 `google.api.http` 注解
2. **类型定义**: 缺少 `types.ts` 文件，需要手动创建或等待后续版本支持
3. **HTTP 客户端**: 需要手动创建 `http-client.ts` 适配器

### 临时解决方案

#### 创建 HTTP 客户端

在 `frontend/src/api/` 目录下创建 `http-client.ts`:

```typescript
import axios, { AxiosInstance } from 'axios';

export const httpClient = axios.create({
  baseURL: '/api',
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

// 请求拦截器
httpClient.interceptors.request.use(
  (config) => {
    // 添加认证 token
    const token = document.cookie
      .split('; ')
      .find(row => row.startsWith('bk_token='))
      ?.split('=')[1];

    if (token) {
      config.headers['X-Bkapi-Authorization'] = token;
    }

    return config;
  },
  (error) => Promise.reject(error)
);

// 响应拦截器
httpClient.interceptors.response.use(
  (response) => response,
  (error) => {
    // 统一错误处理
    console.error('API Error:', error);
    return Promise.reject(error);
  }
);
```

## 开发指南

### 修改 Proto 文件后

1. 编辑 `api/proto/` 下的 `.proto` 文件
2. 运行 `./scripts/gen-api-client.sh` 重新生成代码
3. 生成的代码会覆盖现有文件

### 自定义配置

编辑 `protogen.config.js` 文件，根据需要调整配置项。

## 后续改进计划

- [ ] 修复 HTTP 注解提取功能
- [ ] 自动生成 TypeScript 类型定义
- [ ] 生成统一的索引文件
- [ ] 支持多种 HTTP 客户端适配器
- [ ] 添加请求/响应拦截器生成
- [ ] 支持自定义模板

## 相关文档

- [Proto 文件规范](../../docs/01-backend-architecture.md)
- [前端开发规范](../../.cursor/rules/)
