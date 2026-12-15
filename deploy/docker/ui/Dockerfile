# Stage 1: Frontend build
# 锁定 Alpine 小版本：node:22-alpine，兼容部分 CI 构建机的旧 Docker/libseccomp，否则 pnpm install 可能会报 EPERM
FROM node:22-alpine3.21 AS frontend-builder

RUN corepack enable && corepack prepare pnpm@10 --activate

WORKDIR /app

COPY frontend/package.json frontend/pnpm-lock.yaml frontend/.npmrc ./
COPY frontend/patches ./patches
RUN pnpm install --frozen-lockfile

COPY frontend/ .
RUN pnpm run build

# Stage 2: UI dedicated backend (saas-server) build
FROM golang:1.25-alpine AS backend-builder

RUN apk add --no-cache ca-certificates tzdata git

WORKDIR /app

COPY go.mod go.sum ./
ENV GOPROXY=https://proxy.golang.org,direct
RUN go mod download

COPY cmd/saas-server ./cmd/saas-server
COPY internal/saas ./internal/saas
COPY pkg ./pkg

ARG TARGETOS=linux
ARG TARGETARCH
ARG VERSION=dev
ARG BUILD_TIME=unknown
ARG GIT_HASH=unknown
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build \
    -ldflags="-w -s -X main.Version=${VERSION} -X main.BuildTime=${BUILD_TIME} -X main.GitHash=${GIT_HASH}" \
    -o /app/saas-server \
    ./cmd/saas-server

# Stage 3: Lightweight runtime (UI static assets + dedicated Go backend)
FROM alpine:3.19

RUN apk add --no-cache ca-certificates tzdata
RUN addgroup -S appgroup && adduser -S appuser -G appgroup

WORKDIR /app

COPY --from=frontend-builder /app/dist ./dist
COPY --from=backend-builder /app/saas-server /app/saas-server
COPY configs/saas-server.yaml /app/configs/saas-server.yaml

RUN chown -R appuser:appgroup /app

USER appuser

# 默认监听 3000 兼容原 UI 容器；上蓝鲸开发者中心（BkApp）时可通过环境变量 PORT=5000 覆盖
EXPOSE 3000

ENTRYPOINT ["/app/saas-server"]
CMD ["-config", "/app/configs/saas-server.yaml"]
