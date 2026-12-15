# Build stage
FROM golang:1.25-alpine AS builder

# crypto-golang-sdk (SM4) 依赖 CGO 与 OpenSSL
RUN apk add --no-cache ca-certificates tzdata git gcc musl-dev pkgconfig openssl-dev

WORKDIR /app

COPY go.mod go.sum ./
ENV GOPROXY=https://proxy.golang.org,direct
RUN go mod download
COPY . .

ARG TARGETOS=linux
ARG TARGETARCH
# crypto-golang-sdk 在 Linux 无 #cgo LDFLAGS，需显式 -lssl -lcrypto
RUN CGO_ENABLED=1 CGO_LDFLAGS="-lssl -lcrypto" \
    GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build \
    -ldflags="-w -s" \
    -o /app/task-server \
    ./cmd/task-server

# Runtime stage
FROM alpine:3.19

RUN apk add --no-cache ca-certificates tzdata libssl3

# Create non-root user
RUN addgroup -S appgroup && adduser -S appuser -G appgroup

WORKDIR /app

# Copy binary from builder
COPY --from=builder /app/task-server /app/task-server

# Copy default config
COPY configs/task-server.yaml /app/configs/task-server.yaml

# Set ownership
RUN chown -R appuser:appgroup /app

USER appuser

EXPOSE 8080 8081 8082

ENTRYPOINT ["/app/task-server"]
CMD ["-config", "/app/configs/task-server.yaml"]
