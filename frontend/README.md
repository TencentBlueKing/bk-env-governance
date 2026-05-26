# 环境治理平台前端

基于 Vue 3 + Vite + bkui-vue（蓝鲸 MagicBox 3.0）构建的环境治理平台前端项目。

## 技术栈

- **框架**: Vue 3.4 (Composition API + `<script setup>`)
- **UI 组件库**: bkui-vue（蓝鲸 MagicBox 3.0）
- **构建工具**: Vite 5
- **路由**: Vue Router 4
- **国际化**: vue-i18n
- **原子化 CSS**: UnoCSS
- **图标**: Lucide Vue Next
- **图编辑**: AntV X6

## 项目结构

```
frontend/
├── public/                     # 静态资源
├── src/
│   ├── api/                    # API 客户端（由 proto-gen 自动生成）
│   │   ├── http-client.ts      # HTTP 客户端适配器
│   │   ├── spaceservice/       # 空间服务 API
│   │   ├── environmentservice/ # 环境服务 API
│   │   ├── componentservice/   # 组件服务 API
│   │   ├── taskservice/        # 任务服务 API
│   │   ├── auditservice/       # 审计服务 API
│   │   └── ...                 # 其他服务
│   ├── assets/
│   │   └── styles/
│   │       └── overrides.css   # 组件库样式覆盖
│   ├── components/
│   │   ├── common/             # 通用组件
│   │   ├── layout/             # 布局组件
│   │   ├── dag-editor/         # DAG 编辑器组件
│   │   └── space/              # 空间管理组件
│   ├── i18n/                   # 国际化配置
│   ├── layouts/                # 页面布局
│   │   └── MainLayout.vue
│   ├── router/                 # 路由配置
│   │   ├── index.ts
│   │   ├── constants.ts
│   │   ├── guards.ts
│   │   └── routes/
│   ├── views/                  # 页面视图
│   │   ├── home/               # 首页
│   │   ├── space/              # 空间管理
│   │   ├── environment/        # 环境管理
│   │   ├── market/             # 组件市场
│   │   ├── task/               # 任务管理
│   │   ├── audit/              # 审计日志
│   │   └── error/              # 错误页面
│   ├── App.vue                 # 根组件
│   └── main.ts                 # 入口文件
├── index.html
├── package.json
├── uno.config.ts               # UnoCSS 配置
└── vite.config.js              # Vite 配置
```

## 快速开始
Node.js ^20.19.0 || >=22.12.0

### 安装依赖

```bash
cd frontend
pnpm install
```

### 启动开发服务器

```bash
pnpm dev
```

访问 http://localhost:3000

### 构建生产版本

```bash
pnpm build
```

### 生成 API 客户端

从 proto 定义自动生成 TypeScript API 客户端代码：

```bash
pnpm gen:api
```

> 该命令会自动构建 `tools/proto-gen` 工具，然后从 `api/proto/` 读取 proto 文件生成到 `src/api/`。
> 详见 [Proto-Gen 工具文档](../tools/proto-gen/README.md)。

## 可用脚本

| 命令 | 说明 |
|------|------|
| `pnpm dev` | 启动开发服务器 |
| `pnpm build` | 构建生产版本 |
| `pnpm preview` | 预览构建产物 |
| `pnpm gen:api` | 从 proto 生成 API 客户端 |
| `pnpm gen:api:watch` | 监听 proto 变化自动生成 |
| `pnpm test` | 运行单元测试 |
| `pnpm test:watch` | 监听模式运行测试 |
| `pnpm e2e` | 运行 E2E 测试 |
| `pnpm lint` | 代码检查 |
