# 本地 K8s 部署

本目录包含在本地 Kubernetes 集群上部署蓝鲸环境治理平台的所有资源清单。

## 前置条件

- Docker 已安装并运行
- kubectl 已安装并配置连接到本地 K8s 集群
- 本地 K8s 集群已启动（单节点）
- Go 1.21+ 已安装（用于编译服务）

## 快速开始

### 一键部署

```bash
make k8s-up
```

此命令会自动完成以下步骤：
1. 构建所有服务的 Docker 镜像
2. 创建 K8s 命名空间和 ConfigMap
3. 部署 MySQL 和 etcd
4. 等待依赖服务就绪
5. 部署所有微服务

### 验证部署

```bash
make k8s-status
```

### 访问服务

Gateway 通过 NodePort 暴露，可通过以下地址访问：

```bash
curl http://localhost:30080/healthz
```

## 常用命令

| 命令 | 说明 |
|------|------|
| `make k8s-up` | 一键构建并部署所有服务 |
| `make k8s-down` | 删除所有 K8s 资源（保留 PVC） |
| `make k8s-clean` | 删除所有 K8s 资源（包括 PVC） |
| `make k8s-status` | 显示所有服务状态 |
| `make k8s-logs SERVICE=gateway` | 查看指定服务日志 |
| `make k8s-rebuild-gateway` | 重建并部署单个服务 |

## 目录结构

```
deploy/k8s/
├── namespace.yaml           # 命名空间
├── configmap.yaml           # 所有服务配置
├── mysql/
│   ├── pvc.yaml             # MySQL 持久化存储
│   ├── service.yaml         # MySQL Service
│   └── statefulset.yaml     # MySQL StatefulSet
├── etcd/
│   ├── pvc.yaml             # etcd 持久化存储
│   ├── service.yaml         # etcd Service
│   └── statefulset.yaml     # etcd StatefulSet
├── environment-server/
│   ├── service.yaml
│   └── deployment.yaml
├── task-server/
│   ├── service.yaml
│   └── deployment.yaml
├── audit-server/
│   ├── service.yaml
│   └── deployment.yaml
├── plugin-server/
│   ├── service.yaml
│   └── deployment.yaml
└── gateway/
    ├── service.yaml         # NodePort Service
    └── deployment.yaml
```

## 服务端口

| 服务 | ClusterIP 端口 | NodePort |
|------|----------------|----------|
| MySQL | 3306 | - |
| etcd | 2379, 2380 | - |
| environment-server | 8001 (HTTP), 9001 (gRPC), 8101 (Metrics) | - |
| task-server | 8002 (HTTP), 9002 (gRPC), 8102 (Metrics) | - |
| audit-server | 8003 (HTTP), 9003 (gRPC), 8103 (Metrics) | - |
| plugin-server | 8004 (HTTP), 9004 (gRPC), 8104 (Metrics) | - |
| gateway | 8080 (HTTP), 8180 (Metrics) | 30080 |

## 设计说明

### 为什么使用 imagePullPolicy: Never？

本部署方案面向单节点本地 K8s 集群开发环境。使用 `imagePullPolicy: Never` 可以：
- 直接使用本地构建的 Docker 镜像
- 无需搭建私有镜像仓库
- 简化开发流程

### 为什么使用 StatefulSet 部署 MySQL/etcd？

- 需要稳定的网络标识（Pod 名称）
- 需要有序的启动和关闭
- 需要持久化存储（PVC）

### 为什么使用 ConfigMap 而非 Secret？

这是开发环境配置，不需要加密敏感信息。生产环境部署时应切换为 Secret。

### 服务依赖等待

所有微服务的 Deployment 都配置了 initContainer，使用 busybox 的 `nc` 命令等待 MySQL 和 etcd 就绪后再启动主容器。

## 故障排查

### Pod 一直处于 Pending 状态

检查 PVC 是否绑定成功：

```bash
kubectl get pvc -n bk-env-governance
```

如果 PVC 处于 Pending 状态，可能是集群没有默认的 StorageClass。

### ImagePullBackOff 错误

确保已先执行 `make k8s-build` 构建镜像，且使用的是单节点集群。

### CrashLoopBackOff 错误

查看 Pod 日志：

```bash
make k8s-logs SERVICE=<service-name>
```

### 清理后重新部署

如果需要完全清理后重新部署：

```bash
make k8s-clean
make k8s-up
```

## 与 Docker Compose 对比

| 特性 | Docker Compose | K8s |
|------|----------------|-----|
| 启动命令 | `make docker-up` | `make k8s-up` |
| 停止命令 | `make docker-down` | `make k8s-down` |
| 服务发现 | 容器名称 | K8s Service 名称 |
| 数据持久化 | Docker Volume | PVC |
| 外部访问 | 端口映射 | NodePort |
| 健康检查 | Docker healthcheck | K8s readiness/liveness probe |
