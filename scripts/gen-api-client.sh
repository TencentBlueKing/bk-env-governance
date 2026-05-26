#!/bin/bash
# 生成前端 API 客户端代码脚本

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
        bash scripts/gen-api-client.sh
fi

# 项目根目录
PROJECT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PROTO_GEN_DIR="$PROJECT_ROOT/tools/proto-gen"

echo "==> 切换到 proto-gen 目录: $PROTO_GEN_DIR"
cd "$PROTO_GEN_DIR"

# 安装依赖（容器内 node_modules 可能不存在）
if [ ! -d "node_modules" ]; then
    echo "==> 安装 proto-gen 依赖..."
    npm install
fi

echo "==> 构建 proto-gen 工具..."
npm run build

echo "==> 切换到项目根目录: $PROJECT_ROOT"
cd "$PROJECT_ROOT"

echo "==> 生成前端 API 客户端代码..."
node "$PROTO_GEN_DIR/dist/cli.js" generate -c "$PROTO_GEN_DIR/protogen.config.js"

echo "==> ✓ API 客户端代码生成完成！"
echo "    输出目录: frontend/src/api/"
