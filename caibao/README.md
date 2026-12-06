# caibao 线路

caibao 让 Claude Code 走一条你自己的独立线路：本机的 Agent 经 TLS 隧道连到你 VPS 上的 relay，由 VPS 去连 Anthropic，Anthropic 看到的出口固定是这台 VPS 的 IP。

```
claude ──HTTPS_PROXY──▶ caibao Agent 127.0.0.1:7891 ──TLS 1.3 + token + 证书指纹──▶ VPS 上的 caibao-relay :8444 ──▶ Anthropic
```

- 只有经 caibao 启动、或配置了它的进程才走这条线，系统代理和其他程序不受影响。
- relay 连不上时直接报错，不会退回直连或别的代理，出口 IP 不会忽变。
- Agent 和 relay 之间是逐连接的 CONNECT 隧道，Claude 和 Anthropic 之间的 TLS 是端到端的，Agent 和 relay 都看不到内容。

**和 Claude 出国的关系**：这是 Claude 出国的“第四道”（[设计文档](../docs/design.md) 10.2、10.5）。Claude 出国负责把客户端装上，并让你按账号选“经 caibao 联网”（只改那个账号目录里的 `settings.json`）；服务端要你自己部署在一台 VPS 上，步骤见下面。不用 caibao 也完全不影响 Claude 出国。

caibao 也可以单独用，不装 Claude 出国。

## 组成

| 目录 / 文件 | 是什么 | 跑在哪 |
|---|---|---|
| `*.go`（本目录） | 客户端 `caibao`：命令行、本地 Agent、DNS 设置 | macOS、Windows |
| `relay/` | 服务端 `caibao-relay`：隧道终点，在 VPS 上解析域名、拒绝内网目标 | Linux（systemd） |
| `scripts/install-relay.sh` | 在 VPS 上安装、升级 relay | VPS |
| `scripts/build-server.sh`（`.ps1`） | 交叉编译 relay | 你的电脑 |
| `scripts/release-client.sh`（`.ps1`） | 编译客户端，连同安装脚本发布到 VPS 的下载目录 | 你的电脑 |
| `scripts/install-client.sh`（`.ps1`） | 客户端安装脚本（发布时填好下载地址） | macOS（Windows） |

这是一个独立的 Go 模块（需要 Go 1.23+），仓库根目录的 `go build ./...` 不会编译它，要在本目录里构建。

## 部署

整体顺序：在 VPS 上装 relay → 在 VPS 上开一个 HTTPS 下载目录 → 在你的电脑上编译并发布客户端 → 在要用的 Mac 上装客户端。下文的 `<VPS_IP>`、`<SSH端口>` 换成你自己的值。

### 1. 准备

- **VPS**：Linux + systemd（在 Ubuntu 22.04 上验证过），amd64 或 arm64，有 root 权限，内存 1G 以上。
- **你的电脑**：Go 1.23+，能用 SSH/SCP 登录 VPS。
- **放行端口**（云厂商的安全组要在控制台里手动放行；VPS 本机的 ufw/firewalld 由 `install-relay.sh` 放行 relay 端口，其他端口自己放行）：

| 端口 | 用途 |
|---|---|
| `8444/tcp` | relay |
| `80/tcp` | Caddy 申请证书（HTTP-01） |
| `443/tcp`，或别的 HTTPS 端口如 `8788/tcp` | 客户端下载目录 |

### 2. 编译 relay 并传到 VPS

在本目录里运行：

```sh
sh scripts/build-server.sh            # linux/amd64；ARM 的 VPS 用 sh scripts/build-server.sh arm64
scp -P <SSH端口> dist/caibao-relay scripts/install-relay.sh root@<VPS_IP>:/root/
```

Windows 上用 `.\scripts\build-server.ps1`（ARM 加 `-Arch arm64`）。

### 3. 在 VPS 上安装 relay

```sh
cd /root
sh install-relay.sh
```

| 参数 | 说明 |
|---|---|
| `--port 8444` | 监听端口 |
| `--allow anthropic.com,claude.ai,claude.com` | 目标域名后缀白名单，不给表示不限制。客户端开了 `caibao dns on` 时，要把 DNS 上游的 IP（默认 `1.1.1.1`）也加进去 |
| `--public-ip <IP>` | 打印出的 `caibao init` 命令里用的地址，不给就自动探测 |
| `--rotate-token` | 换一个新的主 token，旧的立刻失效 |

脚本会：创建系统用户 `caibao-relay`，把程序装到 `/usr/local/bin/caibao-relay`；生成 `/etc/caibao-relay/config.json`（只存 token 的 SHA-256）和自签证书（ECDSA P-256，10 年）；写入加固过的 `caibao-relay.service`，设开机自启并启动。可以重复运行，再次运行只替换程序并重启，token、证书、白名单不变。

第一次安装会打印：

```
 caibao-relay 运行中  <VPS_IP>:8444
 证书指纹：<64 位十六进制>
 token（只显示这一次，服务器不保存明文）：<64 位十六进制>
```

**token 只显示这一次，马上存进密码管理器。** 地址、token、证书指纹这三样是装客户端时要填的。证书指纹以后还能查：`caibao-relay -config /etc/caibao-relay/config.json -fingerprint`。

检查：

```sh
systemctl status caibao-relay
journalctl -u caibao-relay -f      # 客户端连上后能看到目标、字节数、用时，不记录内容
```

**给某台客户端单独发一个 token**（撤掉时只删它那一项，主 token 和别的客户端不受影响）：在客户端本机生成 token，只把它的 SHA-256 交给服务器——

```sh
TOKEN=$(openssl rand -hex 32)                       # 留在客户端，装客户端时用
printf '%s' "$TOKEN" | shasum -a 256 | cut -c1-64   # 这一串交给服务器（Linux 上用 sha256sum）
```

在 VPS 上把哈希加进 `/etc/caibao-relay/config.json` 的 `token_sha256_list`（**写在一行里**，安装脚本重写配置时按行保留它），再 `systemctl restart caibao-relay`：

```json
  "token_sha256_list": ["<哈希1>", "<哈希2>"],
```

### 4. 在 VPS 上开 HTTPS 下载目录（一次性）

客户端的一键安装（包括 Claude 出国里的安装）从你的 VPS 下载程序，下载地址必须是 https。用 Caddy 提供（需要 2.10 以上，`caddy version` 查看）：

```sh
apt install -y debian-keyring debian-archive-keyring apt-transport-https curl
curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' | gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' > /etc/apt/sources.list.d/caddy-stable.list
apt update && apt install -y caddy
install -d -m 0755 /var/www/caibao-dl
```

编辑 `/etc/caddy/Caddyfile`，按情况选一种。

**有域名、443 空闲：**

```caddyfile
dl.example.com {
    handle_path /dl/* {
        root * /var/www/caibao-dl
        @scripts path *.sh *.ps1
        header @scripts Content-Type "text/plain; charset=utf-8"
        header Cache-Control "no-cache"
        file_server
    }
}
```

**没有域名，或 443 已被占用**：直接给 IP 申请 Let's Encrypt 证书，换一个端口（例如 8788）：

```caddyfile
{
    auto_https disable_redirects
    # 客户端用 IP 访问时不带 SNI，默认按 IP 选证书
    default_sni <VPS_IP>
}

<VPS_IP>:8788, <VPS_IP>.sslip.io:8788 {
    tls {
        issuer acme {
            profile shortlived
            disable_tlsalpn_challenge
        }
    }
    handle_path /dl/* {
        root * /var/www/caibao-dl
        @scripts path *.sh *.ps1
        header @scripts Content-Type "text/plain; charset=utf-8"
        header Cache-Control "no-cache"
        file_server
    }
}
```

- IP 证书只用 `shortlived` 签发，有效期 6 天，Caddy 自动续期。
- 证书走 HTTP-01 验证，**80 端口必须对公网开放**，而且不能被别的程序占用。
- `<VPS_IP>.sslip.io` 是备用的域名写法，会解析回这个 IP，不用自己买域名。

```sh
caddy validate --config /etc/caddy/Caddyfile && systemctl reload caddy
journalctl -u caddy -n 50 --no-pager      # 看证书有没有签发成功
```

下载目录里**没有任何密钥**：relay 的 token 只出现在安装时填的参数里。

### 5. 编译并发布客户端

在你的电脑上、本目录里运行：

```sh
sh scripts/release-client.sh --server root@<VPS_IP> --port <SSH端口> --key <私钥路径>
# 下载地址不是默认的 https://<VPS_IP>:8788/dl 时加 --base-url https://dl.example.com/dl
```

它会：跑 `go vet`、`go test`；编译 Apple Silicon Mac、Intel Mac、Windows 三个版本到 `dist/client/`，生成 `SHA256SUMS`；生成填好下载地址的 `install.sh`、`install.ps1`；逐个上传（失败重试 3 次），服务器上 `sha256sum -c` 核对通过后才放进 `/var/www/caibao-dl`；最后从下载地址取回 `SHA256SUMS` 核对。加 `--build-only` 只编译不上传。直连 VPS 传文件很慢或被重置时，可以用 `--proxy-command` 让 ssh/scp 走本机的代理。

Windows 上用 `.\scripts\release-client.ps1 -Server root@<VPS_IP> -Port <SSH端口> -Key <私钥路径>`。

发布后下载目录里是：

```
https://<VPS_IP>:8788/dl/install.sh            macOS 安装脚本
https://<VPS_IP>:8788/dl/install.ps1           Windows 安装脚本
https://<VPS_IP>:8788/dl/caibao-darwin-arm64   Apple Silicon Mac
https://<VPS_IP>:8788/dl/caibao-darwin-amd64   Intel Mac
https://<VPS_IP>:8788/dl/caibao-windows-amd64.exe
https://<VPS_IP>:8788/dl/SHA256SUMS            安装脚本下载后按它校验
```

### 6. 安装客户端

**在 Claude 出国里装（推荐）**：安装引导里“后台服务”装好之后的 caibao 卡片，或“Claude Code 账号”页的“caibao 线路”，填下载地址（`https://<VPS_IP>:8788/dl`）、relay（`<VPS_IP>:8444`）、token、证书指纹。应用在终端里运行安装脚本：装到 `~/.claude-proxy/`，装好登录自启的 Agent；不改默认账号的 `settings.json`、不改 DNS、不用 sudo。装好后在账号卡片上对要用的账号打开“经 caibao 联网”。

**macOS 命令行**（用平时用 Claude 的账号，不要 sudo）：

```sh
curl -fsSL https://<VPS_IP>:8788/dl/install.sh | sh -s -- --relay <VPS_IP>:8444 --token <token> --fingerprint <指纹>
```

可选 `--initenv`（把代理写进默认账号的 `~/.claude/settings.json`）、`--dns`（Claude 域名的 DNS 经 relay 解析，会单独要管理员密码）。和 Claude 出国一起用时不要加这两个：账号走不走 caibao 由 Claude 出国按账号设置。

**Windows**（管理员 PowerShell）：

```powershell
[Net.ServicePointManager]::SecurityProtocol='Tls12'; $u='https://<VPS_IP>:8788/dl/install.ps1'; & ([scriptblock]::Create([Text.Encoding]::UTF8.GetString((New-Object Net.WebClient).DownloadData($u)).TrimStart([char]0xFEFF))) -Relay <VPS_IP:8444> -Token <token> -Fingerprint <指纹> -InitEnv -Dns
```

升级客户端：重新发布一次，再执行一遍安装（配置会保留）。

## 常用命令

```
caibao | caibao status | caibao test   查看状态：Agent、出口 IP、Anthropic API 能不能通
caibao run claude [参数...]             经 caibao 启动 claude（短命令 caibaorun）
caibao run curl                        经 caibao 查出口 IP
caibao start | stop | restart          管理本地 Agent（127.0.0.1:7891）
caibao service install | uninstall     登录自启的 Agent
caibao init <relay:端口> <token> <指纹>  改 relay 配置
caibao initenv [--remove]              把代理写进 ~/.claude/settings.json（或删掉，原文件先备份）
caibao dns [on|off]                    Claude 域名的 DNS 经 relay 解析（要管理员）
```

客户端配置在 `~/.claude-proxy/caibao.json`（Windows 是 `%USERPROFILE%\.claude-proxy\`），里面有 token，不要发给别人。

## 维护

**升级 relay**：本机重新编译、上传，在 VPS 上再跑一次 `sh install-relay.sh`（只替换程序并重启）。relay 重启时正在进行的请求会断一下，客户端会自动重连。

**迁移到新 VPS**：新机器按第 1–5 节装一遍。想沿用旧的 token 和证书，就先把旧机器的 `/etc/caibao-relay/` 整个复制到新机器同一路径再运行 `install-relay.sh`（脚本发现配置已存在就不重新生成），客户端只要用新地址重新 `caibao init`；否则全部重新生成，客户端用新的地址、token、指纹重新装。下载地址里的 IP 变了，要重新发布一次客户端。

**卸载 relay**：

```sh
systemctl disable --now caibao-relay
rm -f /etc/systemd/system/caibao-relay.service && systemctl daemon-reload
rm -f /usr/local/bin/caibao-relay
rm -rf /etc/caibao-relay
userdel caibao-relay
```

**VPS 上的文件**：

| 路径 | 内容 | 敏感 |
|---|---|---|
| `/usr/local/bin/caibao-relay` | 程序 | 否 |
| `/etc/caibao-relay/config.json` | 端口、token 哈希、白名单 | 是 |
| `/etc/caibao-relay/key.pem` | relay 证书私钥 | **是** |
| `/etc/systemd/system/caibao-relay.service` | systemd 单元 | 否 |

## 常见问题

| 现象 | 检查 |
|---|---|
| `caibao test` 提示 relay 连不上 | 安全组是否放行 8444；VPS 上 `ss -ltnp \| grep 8444`；看 `journalctl -u caibao-relay` |
| relay 日志里什么都没有 | token 不对或首行格式不对时，relay 直接断开、什么都不回。核对客户端的 token |
| 客户端报证书指纹不匹配 | 证书重新生成过：用 `-fingerprint` 查新指纹，重新 `caibao init` |
| Caddy 申请不到 IP 证书 | 80 端口是否对公网开放、是否被占用；Caddy 是否 ≥ 2.10 |
| SSH 在 banner 之前就断开 | 先看 VPS 内存是不是耗尽了 |

## 许可证

和本仓库一样，以 [MIT 许可证](../LICENSE) 发布。
