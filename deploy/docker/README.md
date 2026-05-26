# Docker Compose 本地开发环境

本目录提供了基于 Docker Compose 的本地开发环境，包含所有微服务及其依赖组件。

## 目录结构

```
deploy/docker/
├── docker-compose.yaml    # Docker Compose 配置
├── configs/               # 配置文件目录（由 make docker-configs 从 configs/ 拷贝）
├── gateway/               # Gateway 服务 Dockerfile
├── environment-server/    # Environment 服务 Dockerfile
├── task-server/           # Task 服务 Dockerfile
├── audit-server/          # Audit 服务 Dockerfile
├── plugin-server/         # Plugin 服务 Dockerfile
└── platform-plugin/         # Custom Plugin 服务 Dockerfile
```

## 快速开始

### 启动服务

```bash
# 从项目根目录执行
make docker-build-up   # 构建并启动，若 configs 缺失会自动从 configs/ 拷贝
make docker-up         # 仅启动（已有镜像时）
```

### 停止服务

```bash
make docker-down
```

## 常用命令

| 命令 | 说明 |
|------|------|
| `make docker-up` | 后台启动所有服务 |
| `make docker-down` | 停止并移除所有服务 |
| `make docker-build-up` | 重新构建并启动服务 |
| `cd deploy/docker && docker compose logs -f` | 查看所有服务日志 |
| `cd deploy/docker && docker compose logs -f gateway` | 查看指定服务日志 |
| `cd deploy/docker && docker compose ps` | 查看服务运行状态 |
| `cd deploy/docker && docker compose restart gateway` | 重启指定服务 |

## 配置文件管理

### 配置文件同步机制

- **源目录**：项目根目录 `configs/`
- **目标目录**：`deploy/docker/configs/`（git 忽略）

执行 `make docker-build-up` 或 `make docker-up` 时，若 `deploy/docker/configs` 缺少某配置文件，会自动从 `configs/` 拷贝（不覆盖已存在文件）。

可单独执行 `make docker-configs` 进行配置同步。

### 修改配置

1. 修改根目录 `configs/` 下的配置文件
2. 删除 `deploy/docker/configs` 中对应文件后重新执行 `make docker-up`，或执行 `make docker-configs` 后 `make docker-up`

## 服务端口映射

| 服务 | HTTP 端口 | gRPC 端口 | 健康检查端口 |
|------|-----------|-----------|--------------|
| Gateway | 8080 | - | 8180 |
| Environment Server | 18001 | 19001 | 18101 |
| Task Server | 8002 | 9002 | 8102 |
| Audit Server | 8003 | 9003 | 8103 |
| Plugin Server | 8004 | 9004 | 8104 |
| Custom Plugin | 9090 | - | - |

### 基础设施

| 服务 | 端口 |
|------|------|
| MySQL | 13306 |
| etcd | 12379, 12380 |

## 环境变量

可通过环境变量配置部分参数：

```bash
# 设置 BCS Token
export BCS_TOKEN=your_token

# UDNS（可选）：未 export 时沿用 configs/platform-plugin.yaml；export 后覆盖同名配置项
export UDNS_APP_TOKEN=your_udns_app_token

# 设置日志级别
export LOG_LEVEL=debug

# 启动服务
make docker-up
```

## 故障排查

### 查看服务日志

```bash
# 查看所有服务日志
cd deploy/docker && docker compose logs -f

# 查看特定服务日志
cd deploy/docker && docker compose logs -f platform-plugin
```

### 重建单个服务

```bash
cd deploy/docker && docker compose up -d --build platform-plugin
```

### 清理并重新开始

```bash
# 停止并删除所有容器、网络、卷
cd deploy/docker && docker compose down -v

# 重新启动
make docker-build-up
```

### 进入容器调试

```bash
docker exec -it bk-env-governance-gateway sh
```

## 数据持久化

以下数据通过 Docker Volume 持久化：

- `mysql_data` - MySQL 数据
- `etcd_data` - etcd 数据

删除数据：

```bash
# 停止服务并删除数据卷
cd deploy/docker && docker compose down -v
```
