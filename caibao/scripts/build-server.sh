#!/bin/sh
# 在 macOS 或 Linux 上交叉编译服务端：dist/caibao-relay（linux）。Windows 用 build-server.ps1。
#
#   sh scripts/build-server.sh            # linux/amd64
#   sh scripts/build-server.sh arm64      # ARM 的 VPS
#   然后：scp -P <SSH端口> dist/caibao-relay scripts/install-relay.sh root@<VPS_IP>:/root/
set -eu
ARCH=${1:-amd64}
case "$ARCH" in amd64 | arm64) ;; *) echo "用法：$0 [amd64|arm64]" >&2; exit 2 ;; esac
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
GO=${GO:-$(command -v go || true)}
[ -n "$GO" ] || { echo "找不到 go：先安装 Go 1.23+，或用环境变量 GO 指定路径" >&2; exit 1; }
mkdir -p "$ROOT/dist"
cd "$ROOT"
printf '==> caibao-relay (linux/%s)\n' "$ARCH"
CGO_ENABLED=0 GOOS=linux GOARCH=$ARCH "$GO" build -trimpath -ldflags '-s -w' -o dist/caibao-relay ./relay
ls -l dist/caibao-relay
