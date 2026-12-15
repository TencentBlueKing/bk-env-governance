#!/bin/bash
# gen-proto.sh - 生成 Go-Micro v5 服务代码和 gRPC-Gateway 代码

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
        bash scripts/gen-proto.sh
fi

PROJECT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
API_DIR="${PROJECT_ROOT}/api/proto"
THIRD_PARTY_DIR="${PROJECT_ROOT}/third_party"

echo "==> 检查 protoc 编译器..."
if ! command -v protoc &> /dev/null; then
    echo "错误: protoc 未安装"
    exit 1
fi

echo "==> 检查 protoc 插件..."
for plugin in protoc-gen-go protoc-gen-micro; do
    if ! command -v "$plugin" &> /dev/null; then
        echo "错误: $plugin 未安装"
        exit 1
    fi
done

# 检查 grpc-gateway 插件
GATEWAY_ENABLED=false
if command -v protoc-gen-grpc-gateway &> /dev/null; then
    GATEWAY_ENABLED=true
    echo "==> grpc-gateway 插件已安装"
else
    echo "==> 警告: protoc-gen-grpc-gateway 未安装，跳过 gateway 代码生成"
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
    "usertoken"
)

echo "==> 开始生成代码..."

for service in "${SERVICES[@]}"; do
    PROTO_FILE="${API_DIR}/${service}/${service}.proto"
    OUTPUT_DIR="${API_DIR}/${service}"
    
    if [ ! -f "$PROTO_FILE" ]; then
        echo "跳过: $PROTO_FILE 不存在"
        continue
    fi
    
    echo "==> 生成 ${service} 服务代码..."
    
    # 清理旧的生成文件
    rm -f "${OUTPUT_DIR}"/*.pb.go "${OUTPUT_DIR}"/*_grpc.pb.go "${OUTPUT_DIR}"/*.pb.micro.go "${OUTPUT_DIR}"/*.pb.gw.go 2>/dev/null || true
    
    # 生成 Go 代码、gRPC 代码和 Micro 代码
    protoc --proto_path="${API_DIR}" \
        --proto_path="${THIRD_PARTY_DIR}" \
        --go_out="${API_DIR}" --go_opt=paths=source_relative \
        --go-grpc_out="${API_DIR}" --go-grpc_opt=paths=source_relative \
        --micro_out="${API_DIR}" --micro_opt=paths=source_relative \
        "${service}/${service}.proto"
    
    # 生成 grpc-gateway 代码（带 Gw 后缀）
    if [ "$GATEWAY_ENABLED" = true ]; then
        protoc --proto_path="${API_DIR}" \
            --proto_path="${THIRD_PARTY_DIR}" \
            --grpc-gateway_out="${API_DIR}" \
            --grpc-gateway_opt=paths=source_relative \
            --grpc-gateway_opt=allow_delete_body=true \
            --grpc-gateway_opt=register_func_suffix=Gw \
            "${service}/${service}.proto" 2>/dev/null || echo "  (grpc-gateway 跳过)"
    fi
    
    echo "  完成: ${service}"
done

echo "==> 代码生成完成!"
echo ""
echo "生成的文件:"
find "${API_DIR}" -name "*.pb.go" -o -name "*.pb.micro.go" -o -name "*.pb.gw.go" 2>/dev/null | sort
