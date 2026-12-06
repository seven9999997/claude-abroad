#!/bin/sh
# 安装 caibao 客户端（macOS），可重复运行。
#
# 一键安装（下载预编译程序，不需要 Go）：
#   curl -fsSL <下载地址>/install.sh | sh -s -- --relay <host:port> --token <token> --fingerprint <sha256> --initenv --dns
# 在仓库里运行（现场用 Go 编译）：
#   sh scripts/install-client.sh [--relay <host:port> --token <token> --fingerprint <sha256>]
#                                [--initenv] [--dns] [--no-service] [--download] [--skip-vet] [--go <go路径>]
#
#   1. 得到 caibao：仓库里运行时用 Go 编译；否则下载 caibao-darwin-<arch> 并校验 SHA256SUMS；
#      安装到 ~/.claude-proxy/（caibao、caibaorun）
#   2. 把 ~/.claude-proxy 加入 PATH（写进 ~/.zshrc / ~/.bash_profile）
#   3. 给了 --relay/--token/--fingerprint 时执行 caibao init
#   4. 已有配置时：安装/更新 LaunchAgent com.caibao.agent（登录自启、异常自动拉起），
#      按参数执行 initenv、dns on（dns 需要 sudo，会提示输入密码），最后显示 caibao status
#
# 用平时使用 Claude 的账号直接运行，不要 sudo 整个脚本。
set -eu

RELAY= TOKEN= FP= INITENV=0 DNS=0 NOSERVICE=0 SKIPVET=0 DOWNLOAD=0 GO=${GO:-}
INSTALL_DIR="$HOME/.claude-proxy"
# 发布时由 scripts/release-client.sh（或 .ps1）替换成真实地址；也可以用 --download-base 或环境变量 CAIBAO_DL_BASE 指定
DL_BASE=${CAIBAO_DL_BASE:-__CAIBAO_DL_BASE__}

while [ $# -gt 0 ]; do
  case "$1" in
    --relay) RELAY=$2; shift 2 ;;
    --token) TOKEN=$2; shift 2 ;;
    --fingerprint) FP=$2; shift 2 ;;
    --initenv) INITENV=1; shift ;;
    --dns) DNS=1; shift ;;
    --no-service) NOSERVICE=1; shift ;;
    --skip-vet) SKIPVET=1; shift ;;
    --download) DOWNLOAD=1; shift ;;
    --download-base) DL_BASE=$2; shift 2 ;;
    --go) GO=$2; shift 2 ;;
    -h|--help) sed -n 2,18p "$0" 2>/dev/null || echo "参数见脚本开头注释"; exit 0 ;;
    *) echo "未知参数：$1" >&2; exit 2 ;;
  esac
done

step() { printf '\033[36m==> %s\033[0m\n' "$*"; }
warn() { printf '\033[33m    %s\033[0m\n' "$*"; }

[ "$(uname -s)" = Darwin ] || { echo "这个脚本只用于 macOS；Windows 用 scripts/install-client.ps1" >&2; exit 1; }
[ "$(id -u)" != 0 ] || { echo "不要用 sudo 运行整个脚本（需要时会单独提示输入密码）" >&2; exit 1; }

n=0
for v in "$RELAY" "$TOKEN" "$FP"; do [ -n "$v" ] && n=$((n+1)); done
[ $n = 0 ] || [ $n = 3 ] || { echo "--relay、--token、--fingerprint 要么都给，要么都不给" >&2; exit 2; }

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

# 仓库里运行（脚本旁边有 go.mod）就现场编译；curl | sh 时 $0 是 sh，没有仓库，就下载
ROOT=
case "$0" in
  */install-client.sh) ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." 2>/dev/null && pwd) || ROOT= ;;
esac
if [ $DOWNLOAD = 0 ] && [ -n "$ROOT" ] && [ -f "$ROOT/go.mod" ]; then
  # ---- 找 Go ----
  if [ -z "$GO" ]; then
    for c in "$(command -v go 2>/dev/null || true)" /opt/homebrew/bin/go /usr/local/go/bin/go /usr/local/bin/go; do
      [ -n "$c" ] && [ -x "$c" ] && { GO=$c; break; }
    done
  fi
  [ -n "$GO" ] || { echo "找不到 go：先安装 Go 1.23+（brew install go），或用 --go 指定路径，或加 --download 下载预编译程序" >&2; exit 1; }
  step "使用 ${GO}（$("$GO" version)）"

  # ---- 编译 ----
  cd "$ROOT"
  if [ $SKIPVET = 0 ]; then
    step "go vet"
    "$GO" vet .
  fi
  step "编译 caibao"
  CGO_ENABLED=0 "$GO" build -trimpath -ldflags '-s -w' -o "$TMP/caibao" .
  cd - >/dev/null
else
  # ---- 下载并校验 ----
  case "$DL_BASE" in
    *__CAIBAO_DL_BASE_""_*) echo "没有下载地址：用 --download-base https://<服务器>/dl 或环境变量 CAIBAO_DL_BASE 指定" >&2; exit 1 ;;
  esac
  DL_BASE=${DL_BASE%/}
  case "$(uname -m)" in
    arm64) ARCH=arm64 ;;
    x86_64) ARCH=amd64 ;;
    *) echo "不支持的 CPU 架构：$(uname -m)" >&2; exit 1 ;;
  esac
  NAME="caibao-darwin-$ARCH"
  step "下载 $DL_BASE/$NAME"
  curl -fsSL --retry 2 "$DL_BASE/$NAME" -o "$TMP/caibao"
  curl -fsSL --retry 2 "$DL_BASE/SHA256SUMS" -o "$TMP/SHA256SUMS"
  WANT=$(awk -v n="$NAME" '$2 == n || $2 == "*" n {print $1; exit}' "$TMP/SHA256SUMS")
  [ -n "$WANT" ] || { echo "SHA256SUMS 里没有 $NAME" >&2; exit 1; }
  GOT=$(shasum -a 256 "$TMP/caibao" | awk '{print $1}')
  [ "$GOT" = "$WANT" ] || { echo "SHA-256 不匹配（期望 ${WANT}，实际 ${GOT}），已放弃安装" >&2; exit 1; }
  step "SHA-256 校验通过：$GOT"
fi

# ---- 安装：写临时文件再改名，正在运行的旧版本不受影响 ----
step "安装到 $INSTALL_DIR"
mkdir -p "$INSTALL_DIR"
chmod 700 "$INSTALL_DIR"
for name in caibao caibaorun; do
  cp "$TMP/caibao" "$INSTALL_DIR/.$name.new"
  chmod 755 "$INSTALL_DIR/.$name.new"
  mv -f "$INSTALL_DIR/.$name.new" "$INSTALL_DIR/$name"
done

# ---- PATH ----
LINE='export PATH="$HOME/.claude-proxy:$PATH"  # caibao'
for rc in "$HOME/.zshrc" "$HOME/.bash_profile"; do
  case "$rc" in
    */.bash_profile) [ -f "$rc" ] && [ -w "$rc" ] || continue ;;  # 只在已经有、而且自己能写的 bash_profile 里写（属主是 root 时跳过）
  esac
  if ! grep -qs '\.claude-proxy' "$rc"; then
    step "把 ~/.claude-proxy 加入 PATH（${rc}）"
    printf '\n%s\n' "$LINE" >> "$rc"
    warn "新开的终端才能直接用 caibao；编辑器要完全退出再打开"
  fi
done
PATH="$INSTALL_DIR:$PATH"
CAIBAO="$INSTALL_DIR/caibao"

# ---- 配置 ----
if [ $n = 3 ]; then
  step "caibao init"
  "$CAIBAO" init "$RELAY" "$TOKEN" "$(printf '%s' "$FP" | tr 'A-F' 'a-f')"
fi

if [ -f "$INSTALL_DIR/caibao.json" ]; then
  if [ $NOSERVICE = 1 ]; then
    step "重启 Agent"
    "$CAIBAO" restart
  else
    step "安装/更新 LaunchAgent com.caibao.agent（登录自启）"
    "$CAIBAO" service install
  fi
  if [ $INITENV = 1 ]; then
    step "caibao initenv"
    "$CAIBAO" initenv
  fi
  if [ $DNS = 1 ]; then
    step "caibao dns on（需要管理员密码）"
    sudo "$CAIBAO" dns on
  fi
  step "caibao status"
  "$CAIBAO" status || true
else
  echo
  warn "还没有 relay 配置。在 VPS 上运行 install-relay.sh 拿到地址、token、指纹后执行："
  echo "    重新运行安装命令，并带上 --relay <地址:端口> --token <token> --fingerprint <指纹> --initenv"
fi

echo
printf '\033[32m安装完成。\033[0m\n'
