# Build stage
FROM golang:1.25-alpine AS builder

RUN apk add --no-cache ca-certificates tzdata git

WORKDIR /app

COPY go.mod go.sum ./
ENV GOPROXY=https://proxy.golang.org,direct
RUN go mod download
COPY . .

ARG TARGETOS=linux
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build \
    -ldflags="-w -s" \
    -o /app/audit-server \
    ./cmd/audit-server

# Runtime stage
FROM alpine:3.19

RUN apk add --no-cache ca-certificates tzdata

# Create non-root user
RUN addgroup -S appgroup && adduser -S appuser -G appgroup

WORKDIR /app

# Copy binary from builder
COPY --from=builder /app/audit-server /app/audit-server

# Copy default config
COPY configs/audit-server.yaml /app/configs/audit-server.yaml

# Set ownership
RUN chown -R appuser:appgroup /app

USER appuser

EXPOSE 8080 8081 8082

ENTRYPOINT ["/app/audit-server"]
CMD ["-config", "/app/configs/audit-server.yaml"]
