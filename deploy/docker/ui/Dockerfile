# Build stage
FROM node:22-alpine AS builder

RUN corepack enable && corepack prepare pnpm@10 --activate

WORKDIR /app

COPY frontend/package.json frontend/pnpm-lock.yaml frontend/.npmrc ./
COPY frontend/patches ./patches
RUN pnpm install --frozen-lockfile

COPY frontend/ .
RUN pnpm run build

# Runtime stage
FROM node:22-alpine

RUN npm install -g serve
RUN addgroup -S appgroup && adduser -S appuser -G appgroup

WORKDIR /app

COPY --from=builder /app/dist ./dist
COPY deploy/docker/ui/entrypoint.sh /app/entrypoint.sh

RUN chmod +x /app/entrypoint.sh && chown -R appuser:appgroup /app

USER appuser

EXPOSE 3000

ENTRYPOINT ["/app/entrypoint.sh"]
