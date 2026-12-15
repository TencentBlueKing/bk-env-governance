# 后端 E2E 测试

## 设计目标

- 覆盖核心业务流程：空间、环境、组件、任务等关键链路
- 使用 Gateway HTTP 测试真实请求链路
- 保证用例可维护、可复用、可扩展

## 架构概述

```mermaid
flowchart TB
    subgraph TestRunner[TestRunner]
        MakeTarget["make test-e2e"]
        SupportTests["go test (support)"]
        GinkgoSuite["Ginkgo Suite"]
    end

    subgraph Infra[TestContainers / Shared Infra]
        MySQL[(MySQL)]
        etcd[(etcd)]
    end

    subgraph Services[BackendServices]
        Gateway[Gateway:HTTP]
        EnvServer[EnvironmentServer]
        TaskServer[TaskServer]
        AuditServer[AuditServer]
        PluginServer[PluginServer]
        PlatformPlugin[PlatformPlugin]
    end

    subgraph Mocks[External Mocks]
        MockDBM[Mock DBM API]
        MockHelm[Mock Helm Manager]
    end

    MakeTarget --> SupportTests
    SupportTests -->|通过后| GinkgoSuite
    GinkgoSuite --> Gateway
    Gateway --> EnvServer
    Gateway --> TaskServer
    Gateway --> AuditServer
    Gateway --> PluginServer
    PluginServer <--> PlatformPlugin
    PlatformPlugin --> EnvServer
    PlatformPlugin --> MockDBM
    PlatformPlugin --> MockHelm

    EnvServer --> MySQL
    TaskServer --> MySQL
    AuditServer --> MySQL
    PluginServer --> MySQL

    Gateway --> etcd
    EnvServer --> etcd
    TaskServer --> etcd
    AuditServer --> etcd
    PluginServer --> etcd
```

说明：

- `environment-server`、`task-server`、`audit-server`、`plugin-server` 在 E2E 启动时都会写入同一组 MySQL 与 etcd 配置。
- `gateway` 通过 etcd 做服务发现并转发 HTTP 请求，不直接访问 MySQL。
- `platform-plugin` 由 E2E 启动为本地进程，通过 gRPC 向 `plugin-server` 注册插件、向 `environment-server` 注册组件模板，并使用 Mock DBM / Mock Helm Manager 代替外部系统。

## 技术选型

- 测试框架：`Ginkgo v2` + `Gomega`
- support 自测：Go `testing`
- 容器管理：`testcontainers-go`
- HTTP 调用：标准 `net/http` 客户端
- 数据工厂：Builder 模式

## 快速开始

```bash
make test-e2e
```

### 环境要求

- Go 1.24+
- Docker（用于 testcontainers 自动启动依赖服务）

## 目录结构

```
tests/e2e/
├── client/      # HTTP / gRPC 客户端封装
├── config.go    # 统一配置加载（配置文件 + 环境变量）
├── e2e.go       # 显式生命周期 API：StartEnv / StopEnv / NewClient
├── fixtures/    # 测试数据工厂（support tests 继续用 go test）
├── setup/       # 容器与服务启动（support tests 继续用 go test）
└── specs/       # 统一 Ginkgo suite
    ├── suite_test.go
    ├── imports_test.go
    ├── internal/ # Ginkgo 测试上下文 + Gomega 断言兼容层
    ├── audit/
    ├── boundary/
    ├── component/
    ├── credential/
    ├── dependency/
    ├── etcd/
    ├── environment/
    ├── helmrelease/
    ├── member/
    ├── mysql/
    ├── plugin/
    ├── scenario/
    ├── security/
    ├── space/
    ├── task/
    └── variable/
```

## 配置

E2E 默认配置直接写在 `tests/e2e/config.go` 中管理，不再依赖单独的 `e2e-test.yaml` 文件。

当前代码默认值：

```text
base_url: ""
platform_plugin_grpc: ""
bcs.cluster_id: "BCS-K8S-00000"
helm.project_code: "testprojectliu"
helm.repository: "testprojectliu"
helm.chart: "mysql"
helm.version: "9.6.0"
```

### 配置加载优先级

1. **环境变量**（`E2E_` 前缀，下划线分隔）— 最高优先级，适合 CI
2. **代码默认值** — 兜底

环境变量映射规则（`E2E_` 前缀 + 下划线替换点号）：

| 配置项 | 环境变量 |
|--------|----------|
| `base_url` | `E2E_BASE_URL` |
| `platform_plugin_grpc` | `E2E_PLATFORM_PLUGIN_GRPC` |
| `bcs.cluster_id` | `E2E_BCS_CLUSTER_ID` |
| `helm.project_code` | `E2E_HELM_PROJECT_CODE` |

## 运行模式

### 模式一：自动启动（Docker）

无需额外配置，自动通过 testcontainers 拉起 MySQL、etcd 等依赖并启动后端服务：

```bash
make test-e2e
```

### 模式二：连接已有网关（HTTP）

设置 `E2E_BASE_URL` 为已运行的网关地址，跳过容器启动：

```bash
E2E_BASE_URL=http://127.0.0.1:8080 make test-e2e
```

### 模式三：gRPC 直连 platform-plugin（本地开发推荐）

设置 `E2E_PLATFORM_PLUGIN_GRPC` 为本地 platform-plugin 的 gRPC 地址：

```bash
E2E_PLATFORM_PLUGIN_GRPC=[::1]:8081 make test-e2e-service SERVICE=helmrelease
```

> 本地 platform-plugin 默认监听 IPv6，推荐地址 `[::1]:8081`。

## 编写规范

### Ginkgo 组织规范

业务 E2E 规格使用 Ginkgo 作为执行器。新增或重构用例应使用 Ginkgo 原生结构表达场景，不要再新增 `It("TestXXX") { TestXXX(testctx.New()) }` 这种仅包一层的迁移写法。

```go
var _ = Describe("space", Label("service:space"), func() {
    var (
        c *client.Client
        t testctx.T
    )

    BeforeEach(func() {
        c = e2e.NewClient()
        t = testctx.New()
    })

    AfterEach(func() {
        t = nil
    })

    When("用户已经创建了一个空间", Label("type:scenario"), func() {
        var spaceID string

        BeforeEach(func(ctx SpecContext) {
            resp, err := c.Space.Create(ctx, fixtures.NewSpacePayload())
            Expect(err).NotTo(HaveOccurred())

            spaceID = getSpaceID(resp.JSON)
            DeferCleanup(func(ctx SpecContext) {
                _, _ = c.Space.Delete(ctx, spaceID, true)
            })
        })

        It("可以查询、更新、列表和删除该空间", func(ctx SpecContext) {
            resp, err := c.Space.Get(ctx, spaceID)
            Expect(err).NotTo(HaveOccurred())
            Expect(resp.JSON).NotTo(BeNil())
        }, SpecTimeout(10*time.Second))
    })
})
```

约定：

- `Describe` 使用领域名，例如 `space`、`environment`、`task`
- `BeforeEach` 准备 client、测试资源和共享上下文；过渡期 legacy helper 统一在领域级 `BeforeEach` 创建 `testctx.T`
- `AfterEach` 用于释放不应跨 spec 共享的内存状态，不要在其中清空仍会被 `DeferCleanup` 闭包引用的资源
- `When` 表达前置条件、业务动作或分支条件；register 层统一保持 `Describe -> When -> It`
- `It` 使用业务可读的期望描述，并接收 `SpecContext`
- 入口层不要暴露旧 `TestXXX` 函数名；尚未完全内联的旧测试体只能作为过渡 helper 放在语义化容器内
- 断言优先使用 Gomega `Expect`
- 新写法清理资源使用 `DeferCleanup`；过渡 helper 中的 `t.Cleanup()` 已桥接到 Ginkgo `DeferCleanup`
- 单用例按风险补充 `SpecTimeout`
- 异步状态使用 `Eventually` 或轮询 helper，不要回退到固定 `sleep`
- 不要把 `BeforeEach(func(ctx SpecContext))` 中的 `ctx` 保存后传给 `It` 使用；需要请求上下文时在当前 `It` 中使用其 `SpecContext`

### Label 规范

- `service:<domain>`：按领域筛选，例如 `service:space`
- `type:<category>`：按测试类别筛选，例如 `type:scenario`、`type:security`、`type:boundary`、`type:dbm`

### Table-Driven

通过表驱动减少重复代码，清晰表达场景。

### AAA 模式

- Arrange：准备数据
- Act：调用接口
- Assert：断言结果与副作用

### 数据隔离策略

- 使用随机后缀生成资源
- 在 Ginkgo 原生用例中用 `DeferCleanup()` 进行清理
- 旧迁移函数中可以继续保留 `t.Cleanup()`，后续重构时逐步替换

### 客户端使用

```go
client := e2e.NewClient()
resp, err := client.Space.Create(ctx, payload)
```

## 常用命令

```bash
# 运行 support 自测 + 全量 Ginkgo E2E
make test-e2e

# 运行指定服务
make test-e2e-service SERVICE=space
make test-e2e-service SERVICE=helmrelease

# 运行指定类别
make test-e2e-scenario
make test-e2e-security

# 用 label 过滤规格
E2E_LABEL_FILTER='service:space && !type:boundary' make test-e2e

# CI 中通过环境变量覆盖配置
E2E_BCS_CLUSTER_ID=BCS-K8S-99999 make test-e2e
```

### Avatar 环境模板闭环

```bash
make test-e2e-service SERVICE=saas E2E_LABEL_FILTER='service:saas && feature:avatar-template'
```

用例经过真实 SaaS 路由和平台网关，验证模板新建、平台可见、蓝图反解编辑和标准接口一键部署。用例也验证标准视图新增的第二套沙箱不会被 Avatar 更新覆盖，以及多行配置在预检和部署时均保留换行。部署任务使用套件注入的 Mock 沙箱与 Mock JOB，并校验任务成功、环境运行和实际下发的脚本及配置文件。仅在自动启动的隔离套件中运行，不在 `E2E_BASE_URL` 指定的外部环境提交部署任务。

此闭环使用镜像制品。Tcaplus、CLB、BKRepo 和 CFS 的场景翻译由 SaaS 单测覆盖，此用例不连接这些外部服务。

## 新增用例

1. 在 `tests/e2e/specs/<domain>/` 中新增规格文件，并在同目录 `register.go` 中注册到对应 `Describe`
2. 为规格补充 `service:*` / `type:*` label，保证 `make` 入口可筛选
3. 如果需要新配置项，在 `e2e.TestConfig` 和 `tests/e2e/config.go` 的代码默认值中同步添加
4. 使用 `e2e.Config()` 读取配置，`fixtures` 生成测试数据，`client` 调用 API
5. 优先复用 `tests/e2e/specs/internal/` 中的测试上下文和断言适配层

## 常见问题

- **启动慢**：首次运行需拉取 Docker 镜像
- **端口冲突**：testcontainers 自动分配随机端口
- **Docker 不可用**：设置 `base_url` 或 `platform_plugin_grpc` 使用已有环境
- **gRPC 连接到错误服务**：本地 8081 端口可能同时被 SSH 隧道和 platform-plugin 占用，使用 `[::1]:8081`（IPv6）确保连接到本地进程

## 相关文档

- [主测试计划](TEST_PLAN.md) — 整体测试策略、场景设计、验收标准
