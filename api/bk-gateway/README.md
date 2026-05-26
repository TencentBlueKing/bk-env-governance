# bk-gateway MCP API 划分说明

本文档说明 `api/bk-gateway/` 目录下基于 bk-env-governance 生成的网关可读 API，以及它们与 MCP/tool 的映射关系。

## 设计原则

- 目录结构按模块划分，不按 MCP 或读写目录拆分
- `tool` 和接口资源严格 `1:1`
- 多个 `tool` 组成一个 MCP
- MCP 按读写分离
- 所有资源均为非公开资源
- 所有资源均不可申请权限
- 网关前台路径直接复用 proto 中已有 HTTP 路径，降低映射歧义

## 文件结构

```text
api/bk-gateway/
├── README.md
├── space.yaml
├── environment.yaml
├── component.yaml
└── task.yaml
```

## 模块与接口覆盖

### `space.yaml`

- `space_search` -> `GET /api/v1/spaces`
- `space_get` -> `GET /api/v1/spaces/{space_id}`

### `environment.yaml`

- `env_search` -> `GET /api/v1/spaces/{space_id}/environments`
- `env_get` -> `GET /api/v1/spaces/{space_id}/environments/{environment_id}`
- `env_create` -> `POST /api/v1/spaces/{space_id}/environments`
- `env_update` -> `PUT /api/v1/spaces/{space_id}/environments/{environment_id}`
- `env_canvas_save` -> `POST /api/v1/spaces/{space_id}/environments/{environment_id}/save-canvas`
- `env_pending_changes` -> `GET /api/v1/spaces/{space_id}/environments/{environment_id}/pending-changes`
- `env_deploy_preview` -> `POST /api/v1/spaces/{space_id}/environments/{environment_id}/preview-deploy`
- `env_deploy` -> `POST /api/v1/spaces/{space_id}/environments/{environment_id}/deploy`

### `component.yaml`

- `component_template_search` -> `GET /api/v1/spaces/{space_id}/component-templates`
- `component_template_get` -> `GET /api/v1/component-templates/{template_id}`
- `env_component_search` -> `GET /api/v1/spaces/{space_id}/environments/{environment_id}/components`

### `task.yaml`

- `deploy_task_get` -> `GET /api/v1/tasks/{task_id}`

## MCP 划分

### 读 MCP

以下 tool 归属于读 MCP：

- `space_search`
- `space_get`
- `env_search`
- `env_get`
- `component_template_search`
- `component_template_get`
- `env_component_search`
- `deploy_task_get`
- `env_pending_changes`
- `env_deploy_preview`

说明：
- `env_deploy_preview` 虽然使用 `POST`，但其语义为“预览”，不直接落地变更，因此归入读 MCP
- `env_pending_changes` 用于确认草稿与待发布状态，也归入读 MCP

### 写 MCP

以下 tool 归属于写 MCP：

- `env_create`
- `env_update`
- `env_canvas_save`
- `env_deploy`

说明：
- `env_canvas_save` 是组件新增、修改、删除和依赖编排的主入口
- `env_deploy` 是真正触发生效动作的发布入口

## 底层来源

本目录 API 基于以下 proto HTTP 注解生成：

- [space.proto](/Users/lemonlluo/code/bk-env-governance.worktrees/bk-env-governance2/api/proto/space/space.proto)
- [environment.proto](/Users/lemonlluo/code/bk-env-governance.worktrees/bk-env-governance2/api/proto/environment/environment.proto)
- [component.proto](/Users/lemonlluo/code/bk-env-governance.worktrees/bk-env-governance2/api/proto/component/component.proto)
- [task.proto](/Users/lemonlluo/code/bk-env-governance.worktrees/bk-env-governance2/api/proto/task/task.proto)

## 安全约束

所有资源统一采用以下网关策略：

- `isPublic: false`
- `allowApplyPermission: false`
- `userVerifiedRequired: true`
- `appVerifiedRequired: true`
- `resourcePermissionRequired: true`

这样可以满足“不可申请权限、非公开”的要求。

## 当前最小覆盖集

当前共覆盖 15 个核心 tool，对应 15 个网关资源，满足以下闭环：

- 空间查询
- 环境查询、创建、编辑
- 组件模板查询
- 环境组件状态查询
- 环境画布保存
- 待部署变更查看
- 部署预览
- 部署任务状态查询
- 部署执行
