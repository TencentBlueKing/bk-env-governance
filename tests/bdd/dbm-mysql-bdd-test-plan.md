# DBM MySQL BDD 测试计划

## 测试范围

使用 `bkenv` CLI 对 DBM MySQL 组件进行端到端 BDD 测试，覆盖从空间创建到资源清理的完整生命周期。

## 核心设计理念

本平台采用**声明式 + 部署驱动**架构：
- `create component` = 在环境上**声明**组件配置（draft 状态）
- `env deploy` = 触发**实际执行**（调用 DBM 工单 API）
- `delete component` + `env deploy` = 声明删除 + 实际执行删除

## CLI 命令风格说明

> **重构说明**: bkenv CLI 已从 resource-first 风格重构为 **verb-first CRUD + resource-first 自定义操作**。
>
> - **CRUD 操作**（verb-first）：`bkenv create space`、`bkenv get components`、`bkenv delete env`、`bkenv describe task`
> - **生命周期操作**（resource-first）：`bkenv env deploy`、`bkenv space enable`、`bkenv task cancel`
> - **组件不再有 `instance` 子资源层级**：旧 `component instance create` → 新 `create component`
> - **资源标识统一使用 ID**（如 `space-k7x9m2ab`、`env-abc12345`），从 create 响应中获取

## 前置条件

```bash
# 1. 配置 CLI 指向测试环境
bkenv config set-server http://localhost:8080
bkenv config set-output json

# 2. 确认服务可用
bkenv version
```

### 测试变量（执行过程中填充）

```bash
SPACE_ID=""                  # Step 1 创建后从响应获取（格式: space-xxxxxxxx）
ENV_ID=""                    # Step 2 创建后从响应获取
COMP_ID=""                   # Step 3 创建后从响应获取
DEPLOY_TASK_ID=""            # Step 4 部署后从响应获取
CLUSTER_ID=""                # Step 5 部署完成后从 outputValues 获取
DELETE_DEPLOY_TASK_ID=""     # Step 7 删除部署后从响应获取
CLUSTER_NAME="bkenv-test1"  # 集群名称（域名关键字），每次测试可修改避免冲突
```

---

## 异步审批等待说明

> **重要**: DBM MySQL managed 组件的创建和删除都会提交 DBM 工单，工单可能需要**人工审批**才能继续。

### 如何处理审批等待

当测试执行到 Step 4.2 / Step 7.3 的轮询阶段，如果任务长时间处于 `running` / `pending` 状态：

1. **查看 task 详情**: task 的 message 字段通常包含工单信息
   ```bash
   bkenv describe task $DEPLOY_TASK_ID
   # → 查看 message 字段中的 ticket_id 和 ticket_url
   ```

2. **查看组件详情**: describe 输出中包含 outputValues
   ```bash
   bkenv describe component $COMP_ID
   # → 查看 outputValues 中的 ticket_url
   ```

3. **去 DBM 控制台审批**: 打开 `ticket_url` 链接，在 DBM 平台完成审批
   - 创建工单: 审批通过后集群开始创建
   - DISABLE 工单: 审批通过后集群被禁用
   - DESTROY 工单: 审批通过后集群被销毁

4. **审批通过后**: 轮询会自动检测到工单状态变更，任务继续执行

> **注意**: `output-values-get`、`health-check`、`sync-status` 命令在当前 CLI 中**尚未实现**（API 层存在），通过 `describe component` 查看 outputValues 作为替代。

### Mock 模式

本地开发环境默认使用 **Mock DBM Client**（`stubDBMClient`），工单会**自动秒级通过**，无需人工审批。

如果连接的是**真实 DBM API**（通过 `deploy/docker/configs/` 中的 `dbm` 配置），则需要真实审批。

### 跳过审批步骤

如果不想等待审批，可以使用自动化脚本的 `--skip-async` 参数：
```bash
bash .agents/skills/bkenv-bdd-test/scripts/bdd-test.sh --only component --skip-async
```
这会跳过 Step 4.2（部署轮询）和 Step 5~8（依赖部署完成的验证），只测试声明阶段。

---

## 关键路径

```
Step 1: 创建空间 → 获取 SPACE_ID
Step 2: 创建环境 → 获取 ENV_ID
Step 3: 给环境增加组件（声明 draft）→ 获取 COMP_ID
Step 4: 环境部署（触发实际创建）
  4a: 执行 deploy → 获取 DEPLOY_TASK_ID
  4b: 轮询 task 状态直到完成 ← ⚠️ 可能需要审批
Step 5: 查看环境组件状态
Step 6: 验证组件状态正常
Step 7: 测试清理逻辑
  7a: 删除组件（声明删除）
  7b: 执行环境部署（触发实际删除）→ 获取 DELETE_DEPLOY_TASK_ID
  7c: 轮询 task 直到完成 ← ⚠️ 可能需要审批（DISABLE + DESTROY 两张工单）
Step 8: 检查实例被正确删除
Step 9: 清理测试资源（删除环境、删除空间）
```

---

## Step 1: 创建空间

### Scenario 1.1: 创建测试空间

**Given** 服务已启动且 CLI 已配置
**When** 创建一个测试空间
**Then** 空间创建成功，返回 space 对象（含 spaceId）

```bash
bkenv create space \
  --name "dbm-mysql-test" \
  --display-name "DBM MySQL 测试空间" \
  --description "BDD 测试用空间"
```

**验收标准**:
- [ ] 返回成功
- [ ] 返回的 space 包含 spaceId（格式: `space-xxxxxxxx`）→ 记录 `SPACE_ID`
- [ ] name == "dbm-mysql-test"

---

## Step 2: 创建环境

### Scenario 2.1: 在空间下创建测试环境

**Given** 测试空间已创建（SPACE_ID）
**When** 在空间下创建一个环境
**Then** 环境创建成功

```bash
bkenv create env \
  --space $SPACE_ID \
  --name "dbm-mysql-test-env" \
  --display-name "DBM MySQL 测试环境"
```

**验收标准**:
- [ ] 返回成功
- [ ] 返回的环境包含 environmentId → 记录 `ENV_ID`
- [ ] name == "dbm-mysql-test-env"

---

## Step 3: 给环境增加组件（声明 draft）

### Scenario 3.1: 添加 managed DBM MySQL 组件

**Given** 测试环境已创建
**When** 在环境上声明一个 managed DBM MySQL 组件
**Then** 组件配置以 draft 状态保存，未触发实际创建

```bash
cat <<'EOF' | bkenv create component --space $SPACE_ID --env $ENV_ID -f -
templateId: tpl-e3ke65j8
name: test-dbm-mysql-managed
displayName: test-dbm-mysql-managed
inputConfig:
  bk_biz_id: 2000000037
  deployment_mode: ha
  db_module_id: 16
  cluster_name: bkenv-test1
  spec: standard
EOF
```

> **InputSchema 说明（方案 C：用户友好层 + 服务端翻译）**:
>
> DBM MySQL managed 的 InputSchema 仅暴露 **7 个字段**（4 必填 + 3 可选），
> 服务端翻译层自动将用户输入转换为 DBM API 原始参数。
>
> | 字段 | 类型 | 必填 | 说明 |
> |------|------|------|------|
> | `bk_biz_id` | integer | 是 | 蓝鲸业务 ID |
> | `deployment_mode` | string | 是 | `single`（单节点）/ `ha`（高可用） |
> | `db_module_id` | integer | 是 | DBM 数据库模块 ID |
> | `cluster_name` | string | 是 | 集群名称（域名关键字），需唯一 |
> | `spec` | string | 否 | 规格预设：`standard` / `medium` / `large`，默认 `standard` |
> | `city` | string | 否 | 地域编码，默认 `default` |
> | `bk_cloud_id` | integer | 否 | 云区域 ID，默认 `0` |
>
> **翻译层映射**:
> - `deployment_mode` → `ticket_type`（`ha` → `MYSQL_HA_APPLY`，`single` → `MYSQL_SINGLE_APPLY`）
> - `cluster_name` → `domains: [{key: cluster_name}]`
> - `spec` → 查配置文件 `spec_presets[spec][deployment_mode]` 得到 `resource_spec`
> - 其余字段（`ip_source`、`cluster_count`、`inst_num`、`charset` 等）由配置文件 `defaults` 段自动补齐
>
> **组件创建支持两种方式**:
> - **文件模式**：`-f component.yaml`（推荐）
> - **Flags 模式**：`--template-id tpl-xxx --name xxx`（仅支持基础字段）
>
> 模板 `tpl-e3ke65j8` 对应 DBM MySQL，instance_type 由模板自动决定为 `managed`。

**验收标准**:
- [ ] 返回成功
- [ ] 返回组件包含 id → 记录 `COMP_ID`
- [ ] provider == "dbm"
- [ ] component_type == "mysql"
- [ ] instance_type == "managed"
- [ ] status 为 draft 或 pending（尚未部署）

---

### Scenario 3.2: 使用无效 template_id 应失败

**Given** 测试环境已创建
**When** 使用不存在的 template_id 创建组件
**Then** 返回 404 错误

```bash
bkenv create component \
  --space $SPACE_ID \
  --env $ENV_ID \
  --template-id tpl-nonexistent \
  --name test-bad-template
```

**验收标准**:
- [ ] 返回错误
- [ ] 错误码 CMP-NF-001: 组件模板不存在

---

### Scenario 3.3: 缺少 name 字段应失败

**Given** 测试环境已创建
**When** 创建组件但不提供 name 字段
**Then** 返回参数校验错误

```bash
bkenv create component \
  --space $SPACE_ID \
  --env $ENV_ID \
  --template-id tpl-e3ke65j8
```

**验收标准**:
- [ ] CLI 报错提示 `--name is required`

---

### Scenario 3.4: 缺少必填 inputConfig 字段应在部署阶段失败

**Given** 测试环境已创建
**When** 创建组件但 inputConfig 缺少必填字段（如 bk_biz_id）
**Then** 声明阶段成功（draft），部署阶段由 plugin 校验失败

```bash
cat <<'EOF' | bkenv create component --space $SPACE_ID --env $ENV_ID -f -
templateId: tpl-e3ke65j8
name: test-missing-biz-id
displayName: test-missing-biz-id
inputConfig:
  deployment_mode: ha
  db_module_id: 16
  cluster_name: test-no-biz
EOF
```

> **说明**: `create component` 是声明式操作（写入 draft），不校验 inputConfig 字段有效性。
> 校验发生在 `env deploy` 阶段由 plugin 执行，此时会返回 `VALIDATION_ERROR`。

**验收标准**:
- [ ] 声明阶段（create component）返回成功
- [ ] 部署阶段（env deploy）task 最终 failed，message 包含 `bk_biz_id is required`

---

### Scenario 3.5: 无效 deployment_mode 应在部署阶段失败

**Given** 测试环境已创建
**When** inputConfig 中 deployment_mode 为无效值
**Then** 部署阶段 plugin 校验失败

```bash
cat <<'EOF' | bkenv create component --space $SPACE_ID --env $ENV_ID -f -
templateId: tpl-e3ke65j8
name: test-bad-mode
displayName: test-bad-mode
inputConfig:
  bk_biz_id: 2000000037
  deployment_mode: cluster
  db_module_id: 16
  cluster_name: test-bad-mode
EOF
```

**验收标准**:
- [ ] 声明阶段成功
- [ ] 部署阶段 task failed，message 包含 `deployment_mode`

---

### Scenario 3.6: 无效 spec 应在部署阶段失败

**Given** 测试环境已创建
**When** inputConfig 中 spec 为无效值（不在 spec_presets 中）
**Then** 部署阶段 plugin 校验失败

```bash
cat <<'EOF' | bkenv create component --space $SPACE_ID --env $ENV_ID -f -
templateId: tpl-e3ke65j8
name: test-bad-spec
displayName: test-bad-spec
inputConfig:
  bk_biz_id: 2000000037
  deployment_mode: ha
  db_module_id: 16
  cluster_name: test-bad-spec
  spec: xlarge
EOF
```

**验收标准**:
- [ ] 声明阶段成功
- [ ] 部署阶段 task failed，message 包含 `unknown spec`

---

### Scenario 3.7: 最简 single 模式配置

**Given** 测试环境已创建
**When** 使用 single 模式创建组件，仅填必填字段
**Then** 声明成功，部署时翻译层自动补齐所有 DBM 参数

```bash
cat <<'EOF' | bkenv create component --space $SPACE_ID --env $ENV_ID -f -
templateId: tpl-e3ke65j8
name: test-dbm-mysql-single
displayName: test-dbm-mysql-single
inputConfig:
  bk_biz_id: 2000000037
  deployment_mode: single
  db_module_id: 16
  cluster_name: bkenv-single-test1
EOF
```

**验收标准**:
- [ ] 声明阶段成功
- [ ] 部署阶段 plugin 自动使用 `spec: standard`、`city: default`、`bk_cloud_id: 0` 默认值
- [ ] DBM 建单接口收到 `ticket_type: MYSQL_SINGLE_APPLY` 和对应的 single resource_spec

---

## Step 4: 环境部署（触发实际创建）

### Scenario 4.1: 执行环境部署

> **注意**: `preview-deploy` 命令在当前 CLI 中尚未实现，跳过预览步骤直接部署。

**Given** 环境上已声明组件
**When** 执行 deploy 命令
**Then** 触发异步部署任务，返回 task 信息

```bash
bkenv env deploy $ENV_ID --space $SPACE_ID -o json
```

**验收标准**:
- [ ] 返回成功
- [ ] 返回中包含 task 相关信息 → 记录 `DEPLOY_TASK_ID`

---

### Scenario 4.2: 轮询部署任务直到完成

> ⚠️ **审批等待点**: 如果使用真实 DBM API，此步骤需要到 DBM 控制台审批工单。

**Given** 部署任务已触发
**When** 轮询 task 状态
**Then** 任务最终到达 success 状态

```bash
# 轮询（每 10 秒查一次，最长等待 600 秒）
bkenv describe task $DEPLOY_TASK_ID

# 也可查看环境状态
bkenv get env $ENV_ID --space $SPACE_ID -o json
```

**如果任务长时间 pending/running**:
```bash
# 1. 查看 task 详情中的工单链接
bkenv describe task $DEPLOY_TASK_ID

# 2. 查看组件详情中的 outputValues
bkenv describe component $COMP_ID

# 3. 打开 ticket_url，在 DBM 控制台审批
# 4. 审批通过后继续轮询，任务会自动变为 success
```

**验收标准**:
- [ ] task status 最终为 "success"（非 failed/timeout）
- [ ] 环境 status 变为 "running" 或类似正常状态

---

## Step 5: 查看环境组件状态

### Scenario 5.1: 查看环境下的组件列表

**Given** 环境部署已完成
**When** 查询环境下的组件列表
**Then** 包含已部署的 DBM MySQL 组件

```bash
bkenv get components --space $SPACE_ID --env $ENV_ID -o json
```

**验收标准**:
- [ ] 返回成功
- [ ] 列表包含 COMP_ID 对应的组件
- [ ] 该组件 status 为 "running"（部署完成）
- [ ] 该组件 provider == "dbm"

---

### Scenario 5.2: 查看 managed 组件详情

**Given** managed 组件已部署成功
**When** 查询组件详情
**Then** 返回完整的连接信息

```bash
bkenv describe component $COMP_ID
```

**验收标准**:
- [ ] 返回成功
- [ ] status == "running"
- [ ] outputValues 包含:
  - [ ] cluster_id 非空 → 记录 `CLUSTER_ID`
  - [ ] domain 非空
  - [ ] port > 0
  - [ ] version 非空
  - [ ] ticket_id 非空（managed 有工单）
  - [ ] ticket_url 非空（工单链接，格式: `{ticketHost}/ticket/{ticketID}`）

---

## Step 6: 验证组件状态正常

> **注意**: `health-check`、`sync-status`、`output-values-get` 命令在当前 CLI 中尚未实现。
> 通过 `describe component` 查看 outputValues 和状态信息作为替代。

### Scenario 6.1: 通过 describe 验证组件运行状态

**Given** managed 组件状态为 running
**When** 查询组件详情
**Then** 状态和输出值完整

```bash
bkenv describe component $COMP_ID
```

**验收标准**:
- [ ] status == "running"
- [ ] outputValues 包含 cluster_id, domain, port, version, bk_biz_id
- [ ] outputValues 包含 ticket_id（managed 特有）
- [ ] outputValues 包含 ticket_url（工单链接）

---

### Scenario 6.2: 对不存在的组件查询应报错

**Given** 使用一个不存在的 component id
**When** 执行 describe
**Then** 返回 404

```bash
bkenv describe component non-existent-id
```

**验收标准**:
- [ ] 返回 404 错误

---

## Step 7: 测试清理逻辑（删除组件 + 部署）

### Scenario 7.1: 删除 managed 组件（声明删除）

**Given** managed 组件状态为 running
**When** 执行 delete 命令
**Then** 组件被标记为待删除

```bash
bkenv delete component $COMP_ID --force
```

> `--force` 跳过确认提示，便于脚本化执行。

**验收标准**:
- [ ] 输出 `component "xxx" deleted.`
- [ ] 组件状态变为 deleting / pending_delete 或类似标记

---

### Scenario 7.2: 执行部署使删除生效

**Given** 组件已被标记删除
**When** 执行 env deploy
**Then** 触发实际删除（DBM 删除工单）

```bash
bkenv env deploy $ENV_ID --space $SPACE_ID -o json
```

**验收标准**:
- [ ] 返回成功
- [ ] 返回 task 信息 → 记录 `DELETE_DEPLOY_TASK_ID`

---

### Scenario 7.3: 轮询删除部署任务直到完成

> ⚠️ **审批等待点**: DBM 删除流程分两步 — 先 DISABLE 再 DESTROY，每步各一张工单。
>
> **删除流程**:
> 1. 平台提交 **DISABLE 工单** → 需审批 → 集群被禁用
> 2. 平台提交 **DESTROY 工单** → 需审批 → 集群被销毁
>
> 如果使用真实 DBM API，需要**审批两次**。

**Given** 删除部署任务已触发
**When** 轮询 task 状态
**Then** 任务最终成功

```bash
bkenv describe task $DELETE_DEPLOY_TASK_ID

# 如果长时间 pending，查看 task 详情获取工单链接
# 先审批 DISABLE 工单，再审批 DESTROY 工单
```

**验收标准**:
- [ ] task status 最终为 "success"

---

## Step 8: 检查实例被正确删除

### Scenario 8.1: 已删除的组件不可查询

**Given** 删除部署已完成
**When** 查询已删除的 managed 组件
**Then** 返回 404 或空

```bash
bkenv describe component $COMP_ID
```

**验收标准**:
- [ ] 返回 404（组件不存在）
- [ ] 或返回 status == "deleted"

---

### Scenario 8.2: 环境组件列表不再包含已删除组件

**Given** 删除部署已完成
**When** 查询环境组件列表
**Then** 列表中不包含已删除的组件

```bash
bkenv get components --space $SPACE_ID --env $ENV_ID -o json
```

**验收标准**:
- [ ] 返回成功
- [ ] 列表中不含 COMP_ID 对应的组件

---

## Step 9: 清理测试资源

### Scenario 9.1: 删除测试环境

**Given** 环境中所有组件已清理
**When** 删除环境
**Then** 环境删除成功

```bash
bkenv delete env $ENV_ID --space $SPACE_ID --force
```

**验收标准**:
- [ ] 输出 `env "xxx" deleted.`
- [ ] 环境不再可查询

---

### Scenario 9.2: 删除测试空间

**Given** 空间下所有环境已删除
**When** 删除空间
**Then** 空间删除成功

```bash
bkenv delete space $SPACE_ID --force
```

**验收标准**:
- [ ] 输出 `space "xxx" deleted.`
- [ ] 空间不再可查询

---

### Scenario 9.3: 确认清理彻底

**Given** 已删除空间和环境
**When** 尝试查询已删除的资源
**Then** 全部返回 404

```bash
# 验证空间已删除
bkenv describe space $SPACE_ID
# 期望: 404

# 验证环境已删除
bkenv describe env $ENV_ID --space $SPACE_ID
# 期望: 404
```

**验收标准**:
- [ ] 空间查询返回 404
- [ ] 环境查询返回 404

---

## 测试执行顺序总表

| 步骤 | Scenario | CLI 命令 | 期望结果 | 状态 |
|------|----------|----------|----------|------|
| **Step 1** | 1.1 创建空间 | `create space` | 成功 + spaceId | ⬜ |
| **Step 2** | 2.1 创建环境 | `create env` | 成功 + envId | ⬜ |
| **Step 3** | 3.1 添加 managed HA 组件 | `create component -f` | 成功 + compId | ⬜ |
| | 3.2 无效 template_id | `create component` | 错误 | ⬜ |
| | 3.3 缺少 name | `create component` | CLI 报错 | ⬜ |
| | 3.4 缺少 bk_biz_id | `create + deploy` | 部署 task failed | ⬜ |
| | 3.5 无效 deployment_mode | `create + deploy` | 部署 task failed | ⬜ |
| | 3.6 无效 spec | `create + deploy` | 部署 task failed | ⬜ |
| | 3.7 最简 single 模式 | `create component -f` | 成功 + 默认值补齐 | ⬜ |
| **Step 4** | 4.1 执行部署 | `env deploy` | task 信息 | ⬜ |
| | 4.2 轮询任务 ⚠️ | `describe task` | success | ⬜ |
| **Step 5** | 5.1 组件列表 | `get components` | 含 running 组件 | ⬜ |
| | 5.2 组件详情 | `describe component` | running + outputValues | ⬜ |
| **Step 6** | 6.1 验证状态 | `describe component` | running + 完整输出 | ⬜ |
| | 6.2 不存在组件查询 | `describe component` | 404 | ⬜ |
| **Step 7** | 7.1 删除组件 | `delete component` | 文本确认 | ⬜ |
| | 7.2 部署使删除生效 | `env deploy` | task 信息 | ⬜ |
| | 7.3 轮询删除任务 ⚠️ | `describe task` | success (DISABLE→DESTROY) | ⬜ |
| **Step 8** | 8.1 组件不可查 | `describe component` | 404 | ⬜ |
| | 8.2 列表无已删除组件 | `get components` | 不含已删除 | ⬜ |
| **Step 9** | 9.1 删除环境 | `delete env` | 文本确认 | ⬜ |
| | 9.2 删除空间 | `delete space` | 文本确认 | ⬜ |
| | 9.3 确认清理彻底 | `describe space/env` | 404 | ⬜ |

> ⚠️ 标记的步骤在使用真实 DBM API 时可能需要到 DBM 控制台审批工单。

---

## CLI 命令尚未实现清单

以下操作在 API 层存在但 CLI 尚无对应命令：

| 功能 | 旧命令 | 当前替代方案 |
|------|--------|-------------|
| 部署预览 | `env preview-deploy` | 直接调用 REST API |
| 组件输出值 | `component instance output-values-get` | `describe component` 查看 outputValues |
| 组件健康检查 | `component instance health-check` | 直接调用 REST API |
| 组件状态同步 | `component instance sync-status` | 直接调用 REST API |

---

## 轮询策略

部署是异步操作，需要轮询等待完成：

```bash
# 通过 describe task 查看任务状态
bkenv describe task $TASK_ID
# 检查 status 字段: pending → running → success / failed

# 通过 get env 查看环境状态（JSON 格式）
bkenv get env $ENV_ID --space $SPACE_ID -o json
# 检查环境 status 字段

# 轮询参数
# - 间隔: 10 秒
# - 超时: 600 秒（10 分钟）
# - 终态: success / failed / timeout

# 如果需要审批，查看组件详情中的工单链接：
bkenv describe component $COMP_ID
# → outputValues.ticket_url 字段包含 DBM 工单链接
```

---

## 输出格式说明

| 命令类型 | 输出方式 | `-o json` 支持 |
|----------|----------|----------------|
| `create` | 自动打印创建结果 | 不需要 |
| `delete` | 文本消息（`xxx "id" deleted.`） | 不支持 |
| `get` | 表格（默认）或 JSON/YAML | ✅ `-o json` |
| `describe` | 分段 key-value 格式 | ✅ `-o json` |
| `env deploy` | 自动打印结果 | ✅ `-o json` |

---

## 说明

- **状态标记**: ⬜ 未测 / ✅ 通过 / ❌ 失败 / ⏭️ 跳过
- **资源标识使用 ID**：所有 get/describe/delete/deploy 的位置参数和 `--space`/`--env` 使用 create 返回的 ID（如 `space-k7x9m2ab`），不支持用名称
- 本测试计划默认基于 **Mock DBM Client** 运行，不依赖真实 DBM API
- 核心路径：**声明 → 部署 → 验证 → 删除声明 → 部署删除 → 验证删除 → 清理**
- **审批场景**：使用真实 DBM API 时，Step 4.2 和 Step 7.3 需要在 DBM 控制台审批工单
- **task 状态值为 `success`**（非 `succeeded`），轮询时需注意
- **Delete 需要 DISABLE + DESTROY 两步**: DBM 平台要求 online 状态的集群先 DISABLE，DISABLE 成功后才能 DESTROY

---

## 历史测试执行记录

### 执行环境（2026-03-23）

- **执行日期**: 2026-03-23
- **测试环境**: 本地 Docker Compose + 真实 DBM API（stag 环境）
- **DBM API**: `https://bkdbm.apigw.example.com/stag`（非 Mock，需工单审批）
- **API 接口**: 使用 `template_id` + `input_config` 格式
- **轮询超时**: 默认 15min
- **DBM 工单**: 创建 #6201, 删除 DISABLE #6205 + DESTROY #6206

> **注意**: 以下记录基于重构前的旧 CLI 命令执行，命令语法已更新（见上方），测试结果仍有效。

### 发现的 BUG 及修复状态

| BUG ID | 描述 | 根因 | 修复状态 | 影响文件 |
|--------|------|------|----------|----------|
| BUG-3 | health-check / sync-status 返回空 | component service 的 HealthCheck/SyncInstanceStatus 是空 stub 实现 | ✅ 已修复 | `internal/component/service.go` |
| BUG-4 | 不存在组件健康检查返回空而非 404 | HealthCheck handler 未校验组件是否存在 | ✅ 已修复 | `internal/component/service.go` |
| BUG-8 | 幂等机制仅内存缓存，进程重启后重复提单 | `createByKey` 使用 `sync.Map` 内存缓存 | ✅ 已修复 | `internal/platformplugin/plugins/mysqldbm/plugin.go` |
| BUG-9 | 删除 managed 集群未先 disable 再 destroy | deleteManaged 直接提交 DESTROY 工单 | ✅ 已修复 | `plugin.go`, `client.go`, `http.go` |
| BUG-10 | 部署成功后 outputValues 为 null | plugin 不支持 update action 时直接跳过，未存储输出到 ShareData | ✅ 已修复 | `internal/task/action/component_instance.go` |
| BUG-11 | 空间 stats_component_count 不随组件软删除更新 | DeleteSpace 依赖 stale 的 stats 缓存字段 | ✅ 已修复 | `internal/space/service.go`, `handler.go`, `main.go` |
| BUG-12 | 已删除空间查询返回 500 而非 404 | gateway auth middleware 对软删除资源返回 PERMISSION_DENIED | 📝 已记录 | gateway auth 层，低优先级 |

### 关键发现

1. **API 使用 template_id 模式**: 组件创建使用 `template_id` + `input_config`，不再直接传 `component_type`/`provider`/`instance_type`。模板 `tpl-e3ke65j8` = DBM MySQL。

2. **声明阶段不校验 input_config**: `create component` 是声明式操作（写入 draft），不校验 input_config 字段有效性。校验发生在 `env deploy` 阶段由 plugin 执行。

3. **task 状态值为 `success`**: 非 `succeeded`，轮询时需注意。

4. **Delete 需要 DISABLE + DESTROY 两步**: DBM 平台要求 online 状态的集群先 DISABLE（禁用访问），DISABLE 成功后才能 DESTROY（销毁资源）。

5. **空间统计缓存不一致**: 组件软删除后，空间的 stats_component_count 未更新，导致空间删除时报依赖冲突。（已修复）

6. **`--env-type` 参数不支持**: env create 的 `--env-type` flag 在当前 API proto 中无对应字段。

7. **InputSchema 重构为方案 C（2026-03-26）**: 用户 inputConfig 从 18+ 字段精简为 7 字段（4 必填 + 3 可选），由服务端翻译层将 `deployment_mode`/`cluster_name`/`spec` 等映射为 DBM API 原始参数（`ticket_type`/`domains`/`resource_spec` 等）。`spec` 字段通过配置文件 `spec_presets` 映射不同规格，`ip_source`/`cluster_count`/`inst_num`/`charset` 等运维参数由 `defaults` 段自动补齐。
