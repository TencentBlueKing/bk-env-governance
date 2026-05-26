#!/bin/bash
# gen-openapi.sh - 从 protobuf 文件生成 OpenAPI 3.0.1 规范
# 使用 Google gnostic/protoc-gen-openapi 工具

set -e

# 如果不在构建工具容器内，则通过 Docker 运行
if [ -z "$BUILD_TOOLS_CONTAINER" ]; then
    PROJECT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
    echo "==> 通过 Docker 容器 (bkenv/build-tools:latest) 执行..."
    exec docker run --rm \
        -v "${PROJECT_ROOT}:/workspace" \
        -w /workspace \
        -e BUILD_TOOLS_CONTAINER=1 \
        bkenv/build-tools:latest \
        bash scripts/gen-openapi.sh
fi

PROJECT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
API_DIR="${PROJECT_ROOT}/api/proto"
THIRD_PARTY_DIR="${PROJECT_ROOT}/third_party"

echo "==> 检查 protoc 编译器..."
if ! command -v protoc &> /dev/null; then
    echo "错误: protoc 未安装"
    echo "请访问 https://grpc.io/docs/protoc-installation/ 安装 protoc"
    exit 1
fi

echo "==> 检查 protoc-gen-openapi 插件..."
if ! command -v protoc-gen-openapi &> /dev/null; then
    echo "错误: protoc-gen-openapi 未安装"
    echo "请运行: make openapi-tools"
    echo "工具来源: github.com/google/gnostic/cmd/protoc-gen-openapi"
    exit 1
fi

# 定义所有服务
SERVICES=(
    "space"
    "member"
    "environment"
    "component"
    "dependency"
    "variable"
    "credential"
    "task"
    "audit"
    "plugin"
)

echo "==> 开始生成 OpenAPI 规范..."

# 为每个服务生成独立的 OpenAPI 文件
for service in "${SERVICES[@]}"; do
    PROTO_FILE="${API_DIR}/${service}/${service}.proto"
    SERVICE_DIR="${API_DIR}/${service}"
    
    if [ ! -f "$PROTO_FILE" ]; then
        echo "跳过: $PROTO_FILE 不存在"
        continue
    fi
    
    echo "==> 生成 ${service} OpenAPI 3.0.1 规范..."
    
    # 使用 Google gnostic protoc-gen-openapi 生成 OpenAPI 3.0
    # gnostic 默认生成 YAML 格式
    protoc --proto_path="${API_DIR}" \
        --proto_path="${THIRD_PARTY_DIR}" \
        --openapi_out="${SERVICE_DIR}" \
        "${service}/${service}.proto" 2>&1 | grep -v "level=info" || true
done

echo ""
echo "==> OpenAPI 3.0.1 规范生成完成!"
echo "    工具: Google gnostic/protoc-gen-openapi"
echo ""

echo ""
echo "==> 所有文件生成完成!"
find "${API_DIR}" -name "openapi.yaml" -o -name "openapi.json" -type f | sort
