#!/bin/sh
# 兼容旧入口；请优先使用 scripts/go-cgo-env.sh。
set -eu
exec "$(cd "$(dirname "$0")" && pwd)/go-cgo-env.sh" "$@"
