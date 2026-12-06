#!/bin/sh
# 在 VPS（Linux + systemd）上安装/升级 caibao-relay，可重复运行。
#
#   sudo sh install-relay.sh [--bin ./caibao-relay] [--port 8444] [--allow anthropic.com,claude.ai]
#                            [--rotate-token] [--public-ip 1.2.3.4]
#
# 首次安装：生成 token（只打印这一次，服务器只存 SHA-256）和自签证书，打印客户端 caibao init 命令。
# 再次运行：只替换二进制并重启；--rotate-token 换新 token；--allow 会改写白名单。
set -eu

BIN=./caibao-relay
PORT=8444
ALLOW=
ALLOW_SET=0
ROTATE=0
PUBLIC_IP=
CONF_DIR=/etc/caibao-relay
CONF=$CONF_DIR/config.json
UNIT=/etc/systemd/system/caibao-relay.service
SVC_USER=caibao-relay

while [ $# -gt 0 ]; do
  case "$1" in
    --bin) BIN=$2; shift 2 ;;
    --port) PORT=$2; shift 2 ;;
    --allow) ALLOW=$2; ALLOW_SET=1; shift 2 ;;
    --rotate-token) ROTATE=1; shift ;;
    --public-ip) PUBLIC_IP=$2; shift 2 ;;
    -h|--help) sed -n 2,8p "$0"; exit 0 ;;
    *) echo "未知参数：$1" >&2; exit 2 ;;
  esac
done

[ "$(id -u)" = 0 ] || { echo "需要 root 运行" >&2; exit 1; }
[ -f "$BIN" ] || { echo "找不到 ${BIN}（先在本机运行 scripts/build-server.sh 或 build-server.ps1 再上传）" >&2; exit 1; }
command -v systemctl >/dev/null || { echo "需要 systemd" >&2; exit 1; }

step() { printf '\033[36m==> %s\033[0m\n' "$*"; }
rand_hex() {
  if command -v openssl >/dev/null; then openssl rand -hex 32
  else head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n'; fi
}
json_list() { # a,b → ["a","b"]
  [ -n "$1" ] || { printf '[]'; return; }
  printf '%s' "$1" | awk -F, '{printf "["; for(i=1;i<=NF;i++){gsub(/ /,"",$i); printf "%s\"%s\"", (i>1?",":""), $i} printf "]"}'
}

# ---- 用户和二进制 ----
if ! id "$SVC_USER" >/dev/null 2>&1; then
  step "创建系统用户 $SVC_USER"
  useradd --system --no-create-home --shell /usr/sbin/nologin "$SVC_USER"
fi
step "安装 /usr/local/bin/caibao-relay"
install -o root -g root -m 0755 "$BIN" /usr/local/bin/caibao-relay.new
mv -f /usr/local/bin/caibao-relay.new /usr/local/bin/caibao-relay

# ---- 配置、token、证书 ----
install -d -o root -g "$SVC_USER" -m 0750 "$CONF_DIR"
TOKEN=
if [ ! -f "$CONF" ] || [ "$ROTATE" = 1 ] || [ "$ALLOW_SET" = 1 ]; then
  if [ -f "$CONF" ] && [ "$ROTATE" = 0 ]; then
    # 保留现有 token 哈希，只改端口/白名单
    HASH=$(sed -n 's/.*"token_sha256"[[:space:]]*:[[:space:]]*"\([0-9a-f]*\)".*/\1/p' "$CONF")
    [ -n "$HASH" ] || { echo "读不到 $CONF 里的 token_sha256" >&2; exit 1; }
  else
    TOKEN=$(rand_hex)
    HASH=$(printf '%s' "$TOKEN" | sha256sum | cut -d' ' -f1)
  fi
  # 另外放行的客户端 token（token_sha256_list，一行的 JSON 数组）：改端口、白名单、换主 token 时都原样保留
  LIST='[]'
  if [ -f "$CONF" ]; then
    L=$(sed -n 's/.*"token_sha256_list"[[:space:]]*:[[:space:]]*\(\[[^]]*\]\).*/\1/p' "$CONF")
    [ -n "$L" ] && LIST=$L
  fi
  [ -f "$CONF" ] && cp -p "$CONF" "$CONF.bak-$(date +%Y%m%d-%H%M%S)"
  step "写入 $CONF"
  umask 077
  cat > "$CONF.tmp" <<EOF
{
  "listen": ":$PORT",
  "token_sha256": "$HASH",
  "token_sha256_list": $LIST,
  "cert": "$CONF_DIR/cert.pem",
  "key": "$CONF_DIR/key.pem",
  "allow": $(json_list "$ALLOW")
}
EOF
  mv -f "$CONF.tmp" "$CONF"
fi
PORT=$(sed -n 's/.*"listen"[[:space:]]*:[[:space:]]*"[^"]*:\([0-9]*\)".*/\1/p' "$CONF")

if [ ! -f "$CONF_DIR/cert.pem" ]; then
  step "生成自签证书"
fi
FP=$(/usr/local/bin/caibao-relay -config "$CONF" -gen-cert) # 已存在则不覆盖，只打印指纹
chown root:"$SVC_USER" "$CONF" "$CONF_DIR/cert.pem" "$CONF_DIR/key.pem"
chmod 0640 "$CONF" "$CONF_DIR/key.pem"
chmod 0644 "$CONF_DIR/cert.pem"

# ---- systemd ----
step "写入 $UNIT"
cat > "$UNIT" <<EOF
[Unit]
Description=caibao relay (Claude dedicated egress)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=$SVC_USER
Group=$SVC_USER
ExecStart=/usr/local/bin/caibao-relay -config $CONF
Restart=on-failure
RestartSec=3
LimitNOFILE=65536
NoNewPrivileges=true
PrivateTmp=true
ProtectHome=true
ProtectSystem=strict
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectControlGroups=true
CapabilityBoundingSet=
LockPersonality=true
RestrictSUIDSGID=true

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable caibao-relay >/dev/null 2>&1
systemctl restart caibao-relay
sleep 1
if ! systemctl is-active --quiet caibao-relay; then
  journalctl -u caibao-relay -n 30 --no-pager
  echo "caibao-relay 没有启动成功" >&2
  exit 1
fi

# ---- 防火墙提示 ----
if command -v ufw >/dev/null && ufw status 2>/dev/null | grep -q 'Status: active'; then
  ufw allow "$PORT/tcp" >/dev/null && step "ufw 已放行 $PORT/tcp"
elif command -v firewall-cmd >/dev/null && firewall-cmd --state >/dev/null 2>&1; then
  firewall-cmd --permanent --add-port="$PORT/tcp" >/dev/null && firewall-cmd --reload >/dev/null && step "firewalld 已放行 $PORT/tcp"
fi

if [ -z "$PUBLIC_IP" ]; then
  PUBLIC_IP=$(curl -fsS --max-time 5 https://api.ipify.org 2>/dev/null || hostname -I | awk '{print $1}')
fi

echo
printf '\033[32m caibao-relay 运行中\033[0m  %s:%s\n' "$PUBLIC_IP" "$PORT"
echo " 证书指纹：$FP"
if [ -n "$TOKEN" ]; then
  echo " token（只显示这一次，服务器不保存明文）：$TOKEN"
  echo
  echo " 在 Windows 客户端执行："
  echo "   caibao init $PUBLIC_IP:$PORT $TOKEN $FP"
  echo "   caibao restart; caibao initenv; caibao test"
else
  echo " token 未改动（要换新 token：--rotate-token）"
fi
echo " 云厂商安全组也要放行 $PORT/tcp。日志：journalctl -u caibao-relay -f"
