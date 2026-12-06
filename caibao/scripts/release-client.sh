#!/bin/sh
# 在 macOS 或 Linux 上编译 caibao 客户端，连同安装脚本发布到 VPS 的下载目录（Windows 用 release-client.ps1）。
#
#   sh scripts/release-client.sh --server root@<VPS_IP> [--port <SSH端口>] [--key <私钥路径>]
#                                [--base-url https://<VPS_IP>:8788/dl] [--remote-dir /var/www/caibao-dl]
#                                [--proxy-command '<ssh 的 ProxyCommand>']
#   sh scripts/release-client.sh --build-only [--base-url https://<VPS_IP>:8788/dl]   # 只编译和生成文件，不上传
#
# 也可以用环境变量：CAIBAO_RELEASE_SERVER、CAIBAO_RELEASE_SSH_PORT、CAIBAO_RELEASE_SSH_KEY、CAIBAO_DL_BASE、
# CAIBAO_RELEASE_SSH_PROXY。
#
#   1. go vet、go test
#   2. 编译 caibao-windows-amd64.exe、caibao-darwin-amd64、caibao-darwin-arm64 到 dist/client/，生成 SHA256SUMS
#   3. 生成 install.sh、install.ps1，把下载地址填进去（默认 https://<服务器>:8788/dl）
#   4. 逐个文件上传到服务器的临时目录（失败重试 3 次），服务器上 sha256sum -c 核对通过后才放进下载目录：
#      先放程序，最后放 SHA256SUMS 和安装脚本
#   5. 从下载地址取回 SHA256SUMS 和本次编译的核对，打印一键安装命令
# 下载目录里没有任何密钥：relay 的 token 只出现在用户执行的安装命令参数里。
set -eu

SERVER=${CAIBAO_RELEASE_SERVER:-}
PORT=${CAIBAO_RELEASE_SSH_PORT:-22}
KEY=${CAIBAO_RELEASE_SSH_KEY:-}
BASE_URL=${CAIBAO_DL_BASE:-}
REMOTE_DIR=/var/www/caibao-dl
PROXY_CMD=${CAIBAO_RELEASE_SSH_PROXY:-}
BUILD_ONLY=0

while [ $# -gt 0 ]; do
  case "$1" in
    --server) SERVER=$2; shift 2 ;;
    --port) PORT=$2; shift 2 ;;
    --key) KEY=$2; shift 2 ;;
    --base-url) BASE_URL=$2; shift 2 ;;
    --remote-dir) REMOTE_DIR=$2; shift 2 ;;
    --proxy-command) PROXY_CMD=$2; shift 2 ;;
    --build-only) BUILD_ONLY=1; shift ;;
    -h | --help) sed -n 2,18p "$0"; exit 0 ;;
    *) echo "未知参数：$1" >&2; exit 2 ;;
  esac
done

step() { printf '\033[36m==> %s\033[0m\n' "$*"; }

[ $BUILD_ONLY = 1 ] || [ -n "$SERVER" ] || { echo "用 --server user@host（或环境变量 CAIBAO_RELEASE_SERVER）指定服务器；只编译用 --build-only" >&2; exit 2; }
if [ -z "$BASE_URL" ]; then
  [ -n "$SERVER" ] || { echo "用 --base-url 指定下载地址，例如 https://<服务器>:8788/dl" >&2; exit 2; }
  BASE_URL="https://${SERVER##*@}:8788/dl"
fi
BASE_URL=${BASE_URL%/}
case "$BASE_URL" in https://*) ;; *) echo "下载地址必须是 https：$BASE_URL" >&2; exit 2 ;; esac

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
GO=${GO:-$(command -v go || true)}
[ -n "$GO" ] || { echo "找不到 go：先安装 Go 1.23+，或用环境变量 GO 指定路径" >&2; exit 1; }

OUT="$ROOT/dist/client"
rm -rf "$OUT"
mkdir -p "$OUT"

# ---- 编译 ----
cd "$ROOT"
step "go vet / go test"
"$GO" vet .
"$GO" test .
for t in windows/amd64/caibao-windows-amd64.exe darwin/amd64/caibao-darwin-amd64 darwin/arm64/caibao-darwin-arm64; do
  os=${t%%/*}; rest=${t#*/}; arch=${rest%%/*}; name=${rest#*/}
  step "编译 $name"
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch "$GO" build -trimpath -ldflags '-s -w' -o "$OUT/$name" .
done

# ---- SHA256SUMS（sha256sum 格式）----
(cd "$OUT" && shasum -a 256 caibao-* > SHA256SUMS)
SUMS=$(cat "$OUT/SHA256SUMS")

# ---- 安装脚本：填入下载地址 ----
# 地址里不会有 # 和 \（上面要求 https，且来自参数），按字面替换
LC_ALL=C sed "s#__CAIBAO_DL_BASE__#${BASE_URL}#g" "$ROOT/scripts/install-client.sh" | tr -d '\r' > "$OUT/install.sh"
# install-client.ps1 自带 UTF-8 BOM（Windows PowerShell 5 靠它认中文），sed 原样保留
LC_ALL=C sed "s#__CAIBAO_DL_BASE__#${BASE_URL}#g" "$ROOT/scripts/install-client.ps1" > "$OUT/install.ps1"
ls -l "$OUT"
if [ $BUILD_ONLY = 1 ]; then echo "只编译，没有上传。文件在 $OUT"; exit 0; fi

# ---- 上传 ----
set -- -o ConnectTimeout=20 -o ServerAliveInterval=15
[ -z "$PROXY_CMD" ] || set -- "$@" -o "ProxyCommand=$PROXY_CMD"
[ -z "$KEY" ] || set -- "$@" -i "$KEY" -o IdentitiesOnly=yes
STAGE="/tmp/caibao-dl-$$"
step "上传到 ${SERVER}:${REMOTE_DIR}"
ssh "$@" -p "$PORT" "$SERVER" "mkdir -p $STAGE"
# 逐个文件上传、失败重试：跨境线路传大文件时连接偶尔会被重置，重传一个文件比重传全部便宜
for f in "$OUT"/*; do
  n=$(basename "$f")
  try=1
  until scp -C "$@" -P "$PORT" "$f" "${SERVER}:${STAGE}/${n}"; do
    [ $try -lt 3 ] || { echo "scp $n 失败 3 次" >&2; exit 1; }
    echo "    $n 上传失败，重试（$try/3）"
    try=$((try + 1))
  done
  echo "    $n"
done
# 服务器上先按 SHA256SUMS 核对，再发布：先放程序，最后放 SHA256SUMS 和安装脚本，下载中途不会拿到对不上的组合
ssh "$@" -p "$PORT" "$SERVER" "set -e; cd $STAGE; sha256sum -c --quiet SHA256SUMS; install -d -m 0755 $REMOTE_DIR; for f in $STAGE/caibao-*; do install -m 0644 \"\$f\" $REMOTE_DIR/; done; install -m 0644 $STAGE/SHA256SUMS $STAGE/install.sh $STAGE/install.ps1 $REMOTE_DIR/; rm -rf $STAGE; ls -l $REMOTE_DIR"

# ---- 核对 ----
step "核对 $BASE_URL/SHA256SUMS"
REMOTE_SUMS=$(curl -fsSL --retry 2 "$BASE_URL/SHA256SUMS")
[ "$REMOTE_SUMS" = "$SUMS" ] || { echo "下载地址上的 SHA256SUMS 和本次编译的不一致" >&2; exit 1; }

echo
printf '\033[32m发布完成。\033[0m\n'
echo "  Claude 出国：安装引导或账号页的“caibao 线路”里，下载地址填 $BASE_URL"
echo "  macOS 命令行：curl -fsSL $BASE_URL/install.sh | sh -s -- --relay <host:port> --token <token> --fingerprint <指纹>"
echo "  Windows（管理员 PowerShell）：见 caibao/README.md"
