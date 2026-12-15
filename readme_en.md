<h1 align="center">BK-ENV-GOVERNANCE</h1>

---

[![license](https://img.shields.io/badge/license-mit-brightgreen.svg?style=flat)](LICENSE.txt)
[![Release Version](https://img.shields.io/badge/release-v1.0.0-brightgreen.svg)](https://github.com/Tencent/bk-env-governance/releases)
[![BK-Pipelines](https://img.shields.io/badge/BK%20Pipelines-succeeded-brightgreen.svg)](build.yml)
[![PRs Welcome](https://img.shields.io/badge/PRs-welcome-brightgreen.svg)](https://github.com/Tencent/bk-env-governance/pulls)

[(中文文档)](readme.md)

> **Important**
> This project is under active development. Before deployment, use the latest configuration in `configs/`, `deploy/docker/`, and `deploy/k8s/`.

BlueKing Environment Governance is a unified resource management platform designed around a three-layer Space, Environment, and Component model. It standardizes infrastructure, middleware, and application resources through a common component abstraction, and provides governance capabilities such as permission control, audit, tasks, variables, and plugin extension.

## Overview

### Design Philosophy

BlueKing Environment Governance targets governance scenarios with multiple teams, environments, and resource types. A space represents the tenant boundary, an environment represents the runtime context, and a component provides a unified abstraction for infrastructure, middleware, and application resources. The platform brings resource definitions, instance management, dependencies, task execution, and audit tracking into one consistent model.

### Architecture Design

The project uses Go microservices on the backend and Vue 3 on the frontend. API Gateway provides a unified external entry point. Core services include environment, task, audit, plugin, and platform plugin capabilities. Service contracts are defined with gRPC/Proto and exposed as HTTP APIs through the gateway.

| Module | Description | Default port |
| --- | --- | --- |
| environment-server | Core governance for spaces, members, environments, components, dependencies, variables, and credentials | 9001 |
| task-server | Task orchestration, execution, and status management | 9002 |
| audit-server | Audit event recording and query | 9003 |
| plugin-server | Plugin metadata, actions, and extension management | 9004 |
| gateway | HTTP API gateway and unified access entry | 8080 |
| frontend | User interface based on Vue 3 and bkui-vue | 3000 |

### Code Directory

```text
bk-env-governance/
├── api/                    # gRPC Proto, gateway, and OpenAPI definitions
├── cmd/                    # Backend services, CLI, migration tools, and plugin entries
├── configs/                # Local and service runtime configuration
├── deploy/                 # Docker, Kubernetes, and database migration resources
├── frontend/               # Vue 3 frontend project
├── internal/               # Internal implementation by business domain
├── pkg/                    # Shared packages for config, log, registry, middleware, and more
├── scripts/                # Code generation and helper scripts
├── tests/                  # End-to-end tests
├── third_party/            # Third-party Proto dependencies
└── tools/                  # Development tools such as the Proto client generator
```

### Project Overview

The platform is organized around the Space, Environment, and Component model. Users access API Gateway through the frontend or CLI. The gateway routes requests to backend services such as environment, task, audit, and plugin services. The environment service owns the core resource model, the task service executes workflows, the audit service records key operations, and the plugin service extends component actions and platform capabilities.

## Features

- Resource isolation: isolate tenants and environments through the space and environment models.
- Unified abstraction: manage infrastructure, middleware, and applications as components across their lifecycle.
- Standardized definitions: describe resource specifications, parameters, actions, and outputs with component templates.
- Flexible orchestration: support environment templates, component dependencies, and derived component instances.
- Unified governance: integrate permissions, audit, tasks, variables, credentials, and plugin extensions.
- Multiple deployment modes: support local startup, Docker Compose, and local Kubernetes deployment.

For details, see [BlueKing documentation](https://bk.tencent.com/docs/).

## Experience

Online trial capability is not available yet. You can start the platform locally with Docker Compose or local Kubernetes. See Getting started.

## Dependencies

- Go 1.25+
- Node.js 18+
- Docker and Docker Compose
- protoc or the build tools image provided by this project
- MySQL 8.0
- etcd 3.5
- BlueKing dependencies: BlueKing Login, BlueKing IAM, and BlueKing CMDB are recommended for complete authentication, authorization, and business resource management.

## Getting started

### Download and Build

```bash
git clone https://github.com/Tencent/bk-env-governance.git
cd bk-env-governance

go mod tidy
make ui-install
make gen-all
make build
make ui-build
```

### Installation and Deployment

For local development, start dependencies and services directly:

```bash
make docker-up
make run-environment
make run-task
make run-audit
make run-plugin
make run-gateway
make ui-dev
```

Deploy with Docker Compose:

```bash
make docker-build-up
```

Deploy to local Kubernetes:

```bash
make k8s-up
make k8s-status
```

After startup, the frontend is available at `http://localhost:3000`, and the API gateway is available at `http://localhost:8080`. For more details, see [deploy/k8s/README.md](deploy/k8s/README.md) and [deploy/docker/README.md](deploy/docker/README.md).

### API Documentation

- Proto API definitions: [api/proto](api/proto)
- Gateway notes: [api/bk-gateway/README.md](api/bk-gateway/README.md)
- Frontend API client generator: [tools/proto-gen/README.md](tools/proto-gen/README.md)

### Replace the Community Edition with the Open Source Edition

1. Confirm the BlueKing Login, IAM, CMDB, and gateway configuration used by the Community Edition, and configure the corresponding addresses, authentication parameters, and database connections in `configs/`.
2. Initialize or upgrade the database schema with migration scripts in `deploy/migrations/`, and make sure the service version matches the database schema.
3. Start the open source services with `make docker-build-up` or `make k8s-up`, then gradually switch traffic from the Community Edition entry to the open source `gateway`.
4. Verify core flows including spaces, environments, components, tasks, audit, and plugins before switching the production entry.

## Roadmap

### Version Plan

- v1.0.x: complete the basic governance loop for spaces, environments, components, dependencies, tasks, and audit.
- v1.1.x: enhance component templates, plugin actions, variables, credentials, and environment templates.
- v1.2.x: add more BlueKing integrations and improve deployment, observability, and operations experience.

### Release Notes

- v1.0.0: provides the core Space-Environment-Component model, microservice framework, basic frontend UI, Docker/Kubernetes deployment, and API generation tools.

## Support

- [wiki](https://github.com/Tencent/bk-env-governance/wiki)
- [White paper](https://bk.tencent.com/docs/)
- [BlueKing forum](https://bk.tencent.com/s-mart/community)
- [BlueKing DevOps online video tutorials](https://bk.tencent.com/s-mart/video/)
- [BlueKing Community QQ Group 1](https://jq.qq.com/?_wv=1027&k=5zk8F7G)

## BlueKing Community

- [BK-CMDB](https://github.com/Tencent/bk-cmdb): BlueKing CMDB is an enterprise-level management platform designed for assets and applications.
- [BK-CI](https://github.com/Tencent/bk-ci): BlueKing Continuous Integration platform is a free, open source CI service, which allows developers to automatically create, test, and release workflows, and continuously deliver high-quality products.
- [BK-BCS](https://github.com/Tencent/bk-bcs): BlueKing Container Service is a container-based basic service platform that provides management service to microservice businesses.
- [BK-PaaS](https://github.com/Tencent/bk-paas): BlueKing PaaS is an open development platform that allows developers to efficiently create, develop, set up, and manage SaaS apps.
- [BK-SOPS](https://github.com/Tencent/bk-sops): BlueKing SOPS is a system that features workflow arrangement and execution using a graphical interface. It is a lightweight task scheduling and arrangement SaaS product of the BlueKing system.
- [BK-JOB](https://github.com/Tencent/bk-job): BlueKing JOB is an operation and maintenance script management platform with the ability to handle a large number of tasks concurrently.

## Contributing

If you have suggestions or ideas, feel free to submit Issues or Pull Requests and contribute to the BlueKing open source community. Before submitting a PR, make sure `make lint` and `make test` pass, and describe the background, impact, and verification method in the PR description. Tencent Open Source Incentive Program encourages developer participation and contribution. We look forward to your involvement.

## Others

### Common Development Commands

```bash
make help
make fmt
make lint
make test
make test-e2e
make test-coverage
```

### Git Workflow

- Branch naming format: `YYYYMMDD-<module>-<description>`.
- Commit format: `<prefix>(<module>): <summary> issue #[123]`.
- Common prefixes: `feat`, `fix`, `refactor`, `perf`, `test`, `docs`, `format`, `chore`, `depend`.

## License

This project is based on the MIT License. See [LICENSE](LICENSE.txt) for details.
