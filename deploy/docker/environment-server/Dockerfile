# Build stage
FROM golang:1.25-alpine AS builder

# crypto-golang-sdk (SM4) needs CGO + OpenSSL headers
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
    -o /app/environment-server \
    ./cmd/environment-server
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build \
    -ldflags="-w -s" \
    -o /app/migrate \
    ./cmd/migrate

# Runtime stage
FROM alpine:3.19

RUN apk add --no-cache ca-certificates tzdata libssl3

# Create non-root user
RUN addgroup -S appgroup && adduser -S appuser -G appgroup

WORKDIR /app

# Copy binaries from builder
COPY --from=builder /app/environment-server /app/environment-server
COPY --from=builder /app/migrate /app/migrate

# Copy default config
COPY configs/environment-server.yaml /app/configs/environment-server.yaml

# Set ownership
RUN chown -R appuser:appgroup /app

USER appuser

EXPOSE 8080 8081 8082

ENTRYPOINT ["/app/environment-server"]
CMD ["-config", "/app/configs/environment-server.yaml"]
