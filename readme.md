<h1 align="center">BK-ENV-GOVERNANCE</h1>

---

[![license](https://img.shields.io/badge/license-mit-brightgreen.svg?style=flat)](LICENSE.txt)
[![Release Version](https://img.shields.io/badge/release-v1.0.0-brightgreen.svg)](https://github.com/Tencent/bk-env-governance/releases)
[![BK-Pipelines](https://img.shields.io/badge/BK%20Pipelines-succeeded-brightgreen.svg)](build.yml)
[![PRs Welcome](https://img.shields.io/badge/PRs-welcome-brightgreen.svg)](https://github.com/Tencent/bk-env-governance/pulls)

[(English Documents Available)](readme_en.md)

> **重要提示**
> 当前项目处于持续迭代阶段，部署前请以 `configs/`、`deploy/docker/` 和 `deploy/k8s/` 中的配置为准。

蓝鲸环境治理平台是一个基于“空间-环境-组件”三层模型设计的统一资源管理平台，通过统一的组件抽象实现基础设施、中间件和应用的标准化管理，并提供权限、审计、任务、变量与插件扩展等治理能力。

## Overview

### 设计理念

蓝鲸环境治理平台面向多团队、多环境、多资源类型的治理场景，使用空间承载租户边界，使用环境承载运行上下文，使用组件统一抽象基础设施、中间件与应用资源。平台将资源定义、实例管理、依赖关系、任务执行和审计追踪纳入同一套模型，降低资源交付与后续运维的复杂度。

### 架构设计

项目采用 Go 微服务后端与 Vue 3 前端架构，通过 API Gateway 对外提供统一入口。核心服务包括环境服务、任务服务、审计服务、插件服务和平台插件能力，服务间接口基于 gRPC/Proto 定义，并通过网关暴露 HTTP API。

| 模块 | 说明 | 默认端口 |
| --- | --- | --- |
| environment-server | 空间、成员、环境、组件、依赖、变量、凭证等核心环境治理能力 | 9001 |
| task-server | 任务编排、任务执行与任务状态管理 | 9002 |
| audit-server | 审计事件记录与查询 | 9003 |
| plugin-server | 插件元数据、插件动作与扩展能力管理 | 9004 |
| gateway | HTTP API 网关与统一访问入口 | 8080 |
| frontend | 基于 Vue 3 和 bkui-vue 的用户界面 | 3000 |

### 代码目录

```text
bk-env-governance/
├── api/                    # gRPC Proto、网关与 OpenAPI 相关定义
├── cmd/                    # 后端服务、CLI、迁移工具和插件入口
├── configs/                # 本地和服务运行配置
├── deploy/                 # Docker、Kubernetes 和数据库迁移部署资源
├── frontend/               # Vue 3 前端工程
├── internal/               # 各业务域的内部实现
├── pkg/                    # 配置、日志、注册发现、中间件等公共包
├── scripts/                # 代码生成和辅助脚本
├── tests/                  # 端到端测试
├── third_party/            # 第三方 Proto 依赖
└── tools/                  # Proto 客户端生成等开发工具
```

### 项目整体视图

平台整体围绕空间、环境、组件三层模型展开：用户通过前端或 CLI 访问 API Gateway，网关将请求转发到环境、任务、审计和插件等后端服务；环境服务负责核心资源模型，任务服务负责执行流程，审计服务记录关键操作，插件服务扩展组件动作与平台能力。

## Features

- 资源隔离：通过空间与环境模型实现多租户隔离和环境隔离。
- 统一抽象：将基础设施、中间件和应用统一抽象为组件并纳入生命周期管理。
- 标准化定义：使用组件模板沉淀资源规格、参数、动作和输出。
- 灵活编排：支持环境模板、组件依赖和派生实例等资源编排能力。
- 统一治理：集成权限、审计、任务、变量、凭证和插件扩展能力。
- 多形态部署：支持本地直启、Docker Compose 和本地 Kubernetes 部署。

详细介绍请参考[蓝鲸产品文档](https://bk.tencent.com/docs/)。

## Experience

在线体验能力暂未开放。你可以通过本地 Docker Compose 或本地 Kubernetes 快速启动平台进行体验，详见 Getting started。

## Dependencies

- Go 1.25+
- Node.js 18+
- Docker 和 Docker Compose
- protoc 或项目提供的构建工具镜像
- MySQL 8.0
- etcd 3.5
- 蓝鲸体系依赖：建议接入蓝鲸统一登录、蓝鲸权限中心和蓝鲸配置平台，以获得完整的认证、授权和业务资源管理能力。

## Getting started

### 下载与编译

```bash
git clone https://github.com/Tencent/bk-env-governance.git
cd bk-env-governance

go mod tidy
make ui-install
make gen-all
make build
make ui-build
```

### 安装部署

本地开发可以直接启动依赖和服务：

```bash
make docker-up
make run-environment
make run-task
make run-audit
make run-plugin
make run-gateway
make ui-dev
```

Docker Compose 部署：

```bash
make docker-build-up
```

本地 Kubernetes 部署：

```bash
make k8s-up
make k8s-status
```

服务启动后，前端默认访问地址为 `http://localhost:3000`，API 网关默认访问地址为 `http://localhost:8080`。更多 Kubernetes 部署说明请参考 [deploy/k8s/README.md](deploy/k8s/README.md)，Docker 部署说明请参考 [deploy/docker/README.md](deploy/docker/README.md)。

### 接口文档

- Proto 接口定义：[api/proto](api/proto)
- 网关说明：[api/bk-gateway/README.md](api/bk-gateway/README.md)
- 前端 API 客户端生成工具：[tools/proto-gen/README.md](tools/proto-gen/README.md)

### 用开源版替换社区版

1. 确认社区版中依赖的蓝鲸统一登录、权限中心、配置平台和网关配置，并在开源版 `configs/` 中配置对应地址、鉴权参数和数据库连接。
2. 使用 `deploy/migrations/` 中的迁移脚本初始化或升级数据库结构，确保开源版服务版本与数据库结构一致。
3. 使用 `make docker-build-up` 或 `make k8s-up` 启动开源版服务，并将原社区版入口流量逐步切换到开源版 `gateway`。
4. 验证空间、环境、组件、任务、审计、插件等核心流程后，再替换生产入口。

## Roadmap

### 版本规划

- v1.0.x：完善空间、环境、组件、依赖、任务和审计的基础治理闭环。
- v1.1.x：增强组件模板、插件动作、变量凭证和环境模板能力。
- v1.2.x：补充更多蓝鲸体系集成能力，完善部署、观测和运维体验。

### 版本日志

- v1.0.0：提供空间-环境-组件核心模型、微服务框架、前端基础界面、Docker/Kubernetes 部署和 API 生成工具。

## Support

- [wiki](https://github.com/Tencent/bk-env-governance/wiki)
- [白皮书](https://bk.tencent.com/docs/)
- [蓝鲸论坛](https://bk.tencent.com/s-mart/community)
- [蓝鲸 DevOps 在线视频教程](https://bk.tencent.com/s-mart/video/)
- [蓝鲸社区版交流1群](https://jq.qq.com/?_wv=1027&k=5zk8F7G)

## BlueKing Community

- [BK-CMDB](https://github.com/Tencent/bk-cmdb)：蓝鲸配置平台（蓝鲸 CMDB）是一个面向资产及应用的企业级配置管理平台。
- [BK-CI](https://github.com/Tencent/bk-ci)：蓝鲸持续集成平台是一个开源的持续集成和持续交付系统，可以轻松将你的研发流程呈现到你面前。
- [BK-BCS](https://github.com/Tencent/bk-bcs)：蓝鲸容器管理平台是以容器技术为基础，为微服务业务提供编排管理的基础服务平台。
- [BK-PaaS](https://github.com/Tencent/bk-paas)：蓝鲸 PaaS 平台是一个开放式的开发平台，让开发者可以方便快捷地创建、开发、部署和管理 SaaS 应用。
- [BK-SOPS](https://github.com/Tencent/bk-sops)：标准运维（SOPS）是通过可视化的图形界面进行任务流程编排和执行的系统，是蓝鲸体系中一款轻量级的调度编排类 SaaS 产品。
- [BK-JOB](https://github.com/Tencent/bk-job)：蓝鲸作业平台（Job）是一套运维脚本管理系统，具备海量任务并发处理能力。

## Contributing

如果你有好的意见或建议，欢迎给我们提 Issues 或 Pull Requests，为蓝鲸开源社区贡献力量。提交 PR 前请确保代码通过 `make lint` 和 `make test`，并在 PR 描述中说明变更背景、影响范围和验证方式。腾讯开源激励计划鼓励开发者的参与和贡献，期待你的加入。

## Others

### 常用开发命令

```bash
make help
make fmt
make lint
make test
make test-e2e
make test-coverage
```

### Git 工作流

- 分支命名格式：`YYYYMMDD-<module>-<description>`。
- Commit 格式：`<prefix>(<module>): <summary> issue #[123]`。
- 常用 prefix：`feat`、`fix`、`refactor`、`perf`、`test`、`docs`、`format`、`chore`、`depend`。

## License

项目基于 MIT 协议，详细请参考 [LICENSE](LICENSE.txt)。
