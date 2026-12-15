# bkenv CLI 维护约定

本文件是 bkenv CLI 的维护契约，面向贡献者和 AI 辅助开发。命令行为的事实来源是 `internal/cli/` 下的代码和 `cmd/root_test.go` 路由测试。

## 命令风格

**标准 CRUD — verb-first**:

```
bkenv get spaces [id]
bkenv create space [flags]
bkenv delete space <id>
bkenv update env <id> [flags]
bkenv describe space <id>
```

**自定义操作 — resource-first**:

```
bkenv env deploy <id> --space space-abc123
bkenv space enable <id>
bkenv task cancel <id>
```

## 命令组成

### 顶层动词

| 动词 | 资源 Use | 说明 |
|------|---------|------|
| `get` | 复数（`spaces [id]`） | 列表或按 ID 查询 |
| `create` | 单数（`space`） | 创建资源 |
| `delete` | 单数（`space <id>`） | 删除资源 |
| `update` | 单数（`env <id>`） | 更新资源 |
| `describe` | 单数（`space <id>`） | 显示详情 |

### Aliases

get 子命令：Use 为复数，Aliases 包含单数和缩写。
create/delete/update/describe 子命令：Use 为单数，Aliases 包含复数和缩写。

### 资源清单

| 资源 | 包名 | Use (get) | Aliases | Scope | 支持的动词 | 自定义操作 |
|------|------|-----------|---------|-------|-----------|-----------|
| spaces | `spaces` | `spaces [id]` | `space`, `sp` | global | get, create, delete, describe | enable, disable, numbering (get/set/add-range/enable-range/disable-range) |
| environments | `environments` | `environments [id]` | `env`, `envs` | space-scoped | get, create (`--number-count`), delete, update, describe | deploy, stop, restart, destroy, archive |

> **环境组件聚合（Story 137024826）**：`get environments` 额外支持 `--with-components`（默认 false、无缩写），仅在 `-o json` / `-o yaml` 的列表路径生效；单条查询在 json / yaml 下无条件聚合，不读取该 flag。详见「输出风格」中的聚合与脱敏例外说明。

> **环境拆除（Story 136926743）**：完整拆除走 `bkenv delete -f <manifest>` 或 `bkenv delete env <id> --force`（调用 `DestroyEnvironment`）。`-f` **仅**表示 Manifest 文件，不等于 `--force`；无 `--force` 的 `delete env` 仍走旧 `DeleteEnvironment`（有组件则拒绝；后端 `force=true` 只删环境行不拆外部资源，完整拆除勿依赖该语义）。支持 `-y` / `--dry-run` / `--wait`（默认超时 30 分钟）。
| components | `components` | `components [id]` | `component`, `comp`, `comps` | space-scoped | get, create, update, delete, describe | deploy, action |
| component-templates | `component_templates` | `component-templates [id]` | `component-template`, `ct` | global (list 可选 --space 过滤) | get, describe | — |
| members | `members` | `members [user-id]` | `member` | space-scoped | get, create, delete, describe | — |
| tasks | `tasks` | `tasks [id]` | `task` | global | get, describe | cancel, pause, resume, retry |
| plugins | `plugins` | `plugins [id]` | `plugin` | global | get, create, delete, describe | enable, disable, deprecate |
| configsets | `configsets` | `configsets [name]` | `configset`, `cs` | space-scoped | get, delete, describe；创建 / 更新经 `apply -f`（`kind: ConfigSet`） | — |

> **暂未实现的资源**（后续按需添加）：env-templates, variables, credentials, dependencies, audit-logs

## 代码组织

- `internal/apiclient/` 为生成产物目录；严禁手动修改该目录中的任何内容，必须通过 `make cli-apiclient` 重新生成。

### apiclient 生成范围（AI / 贡献者必读）

按本次改动触及的 OpenAPI 范围生成，**禁止无必要全量**（全量会把其他服务 openapi 与 client 的漂移一并刷进 PR）。

| 改动范围 | 命令 |
|----------|------|
| `api/proto/<svc>/`（含会重生的 `openapi.yaml`） | `make cli-apiclient SERVICES=<svc>`（多个则空格分隔） |
| 仅 component | `make cli-apiclient SERVICES=component` |
| 多个服务，如 component + dependency | `make cli-apiclient SERVICES="component dependency"` |
| 未改任何 `api/proto/*/openapi.yaml`（且不会重生 openapi） | **不跑** `cli-apiclient` |
| 确需全量同步 | `make cli-apiclient`（不传 `SERVICES`） |

判定步骤：

1. 查看 diff 是否触及 `api/proto/<svc>/openapi.yaml`，或改了会触发 `make openapi` 重生该文件的 proto。
2. 抽出服务名集合，执行对应 `SERVICES=...`。
3. 只提交本次生成的 `internal/apiclient/<svc>/<svc>_client.go`，不要夹带无关服务。

```text
internal/
├── apiclient/               # OpenAPI 生成的 HTTP 客户端与 wrapper
└── cli/
    ├── cmd/
    │   ├── root.go          # rootCmd + 顶层 verb + 注册调用
    │   ├── root_test.go     # 路由集成测试
    │   ├── login.go
    │   ├── {resource}/      # 每个资源一个目录
    │   │   ├── register.go  # Register(verbs *cmdutil.VerbCommands, rootCmd *cobra.Command)
    │   │   ├── get.go       # newGetCmd
    │   │   ├── create.go    # newCreateCmd（如有）
    │   │   ├── update.go    # newUpdateCmd（如有）
    │   │   ├── delete.go    # newDeleteCmd（如有）
    │   │   ├── describe.go  # newDescribeCmd（如有）
    │   │   ├── {action}.go  # 自定义操作（如 deploy.go、enable.go）
    │   │   └── columns.go   # 表格列、wide 列、describe sections
    ├── cmdutil/             # VerbCommands 结构体 + 共享 helpers
    ├── config/              # CLI 配置加载与持久化
    ├── printer/             # 输出格式化
    └── resource/            # 通用 -f 文件/stdin 读取
```

## 参数风格

### 全局 persistent flags

| Flag | 缩写 | 说明 | 默认 |
|------|------|------|------|
| `--server` | | API 服务地址 | 配置文件/环境变量 |
| `--token` | | 认证 Token | 配置文件/环境变量 |
| `--space` | | 目标空间 ID | 配置文件/环境变量 |
| `--output` | `-o` | 输出格式 | `table` |
| `--columns` | | 自定义显示列 | |

### 配置覆盖优先级

1. 命令行 flags（最高）
2. 环境变量（`BKENV_SERVER`、`BKENV_TOKEN`、`BKENV_SPACE`）
3. 配置文件（`~/.bkenv/config.yaml`）

### 资源输入

- create/update 支持 `-f <file>` 和 `-f -`（stdin），通过 `resource.ReadFileOrFlags` 实现
- `-f` 与字段 flags 不可混用（全局 flags 如 `--space` 除外）
- space-scoped 资源强制要求 `--space`（从 flags → 环境变量 → 配置文件 fallback）

## 输出风格

| 格式 | Flag | 说明 |
|------|------|------|
| table | 默认 | 对齐文本表格，表头大写 |
| json | `-o json` | 缩进 JSON |
| yaml | `-o yaml` | YAML |
| wide | `-o wide` | 表格 + 额外列 |

- 空列表：`No resources found.`
- describe：分段 key-value（`printer.PrintDescribe`）
- 分页摘要：`Showing 1-20 of 100 spaces (page 1/5)`
- 错误：stderr `Error: ...` + exit code 1
- nil 值显示为 `<none>`

### `get env` 的 json / yaml 聚合与脱敏例外（Story 137024826）

- `bkenv get env <id>` 在 `-o json` / `-o yaml` 下自动在环境对象上挂载 `components` 数组（含 `inputConfig` / `outputValues`），组件多时按页拉全；列表路径默认不展开，需显式 `--with-components`。
- `table` / `wide` / `-o jsonpath=...` / `describe env` 一律不聚合，输出与聚合能力上线前逐字节一致；`--with-components` 在这些组合下静默忽略，不报错也不告警。
- 聚合失败一律 fail-fast：任一组件页请求失败即整条命令退出码 1，且此前不向 stdout 写入任何字节。
- **脱敏例外（waiver 边界，禁止扩大解释）**：仅 `bkenv get env` 单条与列表展开路径的 **json / yaml stdout** 打印敏感值原值，由 `printer.WithPlaintextSensitiveValues()` 显式 opt-in 传入；Printer 默认构造仍脱敏。
  - 该例外**不得**被理解为「CLI 可以不脱敏」：其他命令、其他输出格式（含本命令的 table / wide / jsonpath 与 `describe env`）、以及**全部错误信息（stderr）**一律仍经 `pkg/redact` 输出 `******`。
  - 实现方式必须保持局部：禁止删除既有 `redactForOutput` 调用、禁止修改 `pkg/redact`、禁止把该 Option 无条件传入 Printer。
  - 帮助文案与 `docs/guides/cli/cli-guide.md` 必须同步保留「输出含明文敏感值，勿写入共享日志 / CI 产物」的警示。

## 帮助文案

- Example 示例**只使用** verb-first 路径（`bkenv get spaces`），不使用旧形式（`bkenv spaces`、`bkenv create-space`）
- 所有路径参数、资源定位参数使用资源 ID 语义；仅 create/update 的 body 字段在后端要求时继续使用 `name`
- Short 为一行英文描述
- Long 可多行，说明参数互斥等约束

## 新增资源检查表

1. 在 `internal/cli/cmd/` 下创建资源目录
2. 编写 `register.go`：`func Register(verbs *cmdutil.VerbCommands, rootCmd *cobra.Command)`
3. 编写各 verb 文件（get.go、create.go 等）
4. 编写 `columns.go`：表格列 + wide 列 + describe sections
5. 在 `cmd/root.go` 的 `init()` 中添加一行注册调用
6. 在 `cmd/root_test.go` 中添加路由测试用例
7. 更新本文件的资源清单表
8. 更新 `docs/guides/cli-guide.md` 添加对应命令参考

## 组件 Hook（Story 136765505）

- create/update YAML 支持完整 `hooks` 声明（`name`/`hookEvent`/`templateRef`/`inputConfig` 等）；CLI 只透传，不做模板 schema 校验。
- 空间级 route：`--space-scoped` 走 `/spaces/{id}/space-scoped-components`；环境域走 `/spaces/{id}/environments/{env}/components`。
- 生成范围：改 component/environment openapi 后执行 `make cli-apiclient SERVICES="component environment"`，禁止无必要全量。
- 日志脱敏：输出经 `pkg/redact`；Hook `inputConfig` 中 token/operator 与 Bearer 不得明文落入 stdout/stderr/本地文件。
