# Build tools image for bk-env-governance
# 包含 scripts/ 目录所需的全部构建工具：protoc、Go protoc 插件、Node.js 等
#
# 构建: make build-tools-image
# 使用: make gen-all-docker

FROM golang:1.25-alpine

# ---- 系统依赖 ----
RUN apk add --no-cache \
    ca-certificates \
    tzdata \
    git \
    make \
    bash \
    curl \
    unzip \
    nodejs \
    npm

# ---- protoc v33.5 (从 GitHub 发布页下载) ----
ARG PROTOC_VERSION=33.5
RUN curl -fsSL "https://github.com/protocolbuffers/protobuf/releases/download/v${PROTOC_VERSION}/protoc-${PROTOC_VERSION}-linux-x86_64.zip" \
    -o /tmp/protoc.zip && \
    unzip -o /tmp/protoc.zip -d /usr/local && \
    rm -f /tmp/protoc.zip && \
    chmod +x /usr/local/bin/protoc

# ---- Go protoc 插件 (版本与 Makefile proto-tools 保持一致) ----
RUN go install github.com/golang/protobuf/protoc-gen-go@v1.5.2 && \
    go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.1 && \
    go install go-micro.dev/v5/cmd/protoc-gen-micro@v5.12.0 && \
    go install github.com/grpc-ecosystem/grpc-gateway/v2/protoc-gen-grpc-gateway@v2.27.5 && \
    go install github.com/google/gnostic/cmd/protoc-gen-openapi@latest

# ---- golangci-lint (用于代码检查) ----
RUN go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest

# ---- 清理 Go 构建缓存 ----
RUN go clean -cache -modcache

WORKDIR /workspace
