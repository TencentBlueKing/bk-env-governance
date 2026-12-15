#!/bin/sh
# go-cgo-env.sh — 为依赖 OpenSSL CGO 的 Go 命令注入编译/链接环境。
# 供 make build / run / lint / test / e2e 等入口共用（crypto-golang-sdk → libssl/libcrypto）。
#   Darwin：探测 Homebrew OpenSSL，注入 -I/-L 与 -lssl -lcrypto。
#   Linux：crypto-golang-sdk 无 #cgo LDFLAGS，缺失时追加 -lssl -lcrypto（已存在则不重复）。
# 以下情况原样透传、不注入：显式 CGO_ENABLED=0；GOOS 与宿主系统不一致（交叉编译）。
set -eu

# 测试可注入 GO_CGO_TEST_UNAME；兼容旧名 E2E_TEST_UNAME。
os_name=${GO_CGO_TEST_UNAME:-${E2E_TEST_UNAME:-$(uname -s)}}
host_goos=$(printf '%s' "$os_name" | tr '[:upper:]' '[:lower:]')

if [ "${CGO_ENABLED:-}" = "0" ]; then
	exec "$@"
fi
if [ -n "${GOOS:-}" ] && [ "$GOOS" != "$host_goos" ]; then
	exec "$@"
fi

if [ "$os_name" = "Darwin" ]; then
	openssl_root=${OPENSSL_ROOT_DIR:-}
	if [ -z "$openssl_root" ] && command -v brew >/dev/null 2>&1; then
		openssl_root=$(brew --prefix openssl@3 2>/dev/null || brew --prefix openssl 2>/dev/null || true)
	fi
	if [ -z "$openssl_root" ]; then
		for candidate in /opt/homebrew/opt/openssl@3 /usr/local/opt/openssl@3 /usr/local/opt/openssl; do
			if [ -d "$candidate/include/openssl" ] && [ -d "$candidate/lib" ]; then
				openssl_root=$candidate
				break
			fi
		done
	fi
	if [ -n "$openssl_root" ] && [ -d "$openssl_root/include/openssl" ] && [ -d "$openssl_root/lib" ]; then
		export CGO_ENABLED=1
		export CGO_CFLAGS="${CGO_CFLAGS:+$CGO_CFLAGS }-I$openssl_root/include"
		export CGO_LDFLAGS="${CGO_LDFLAGS:+$CGO_LDFLAGS }-L$openssl_root/lib -lssl -lcrypto"
	fi
elif [ "$os_name" = "Linux" ]; then
	case " ${CGO_LDFLAGS:-} " in
		*" -lssl "*) ;;
		*)
			export CGO_ENABLED=1
			export CGO_LDFLAGS="${CGO_LDFLAGS:+$CGO_LDFLAGS }-lssl -lcrypto"
			;;
	esac
fi

exec "$@"
