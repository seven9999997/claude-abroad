<#
.SYNOPSIS
  安装 caibao 客户端（Windows），可重复运行。

.DESCRIPTION
  两种用法：
  - 一键安装（下载预编译程序，不需要 Go，管理员 PowerShell）：
      [Net.ServicePointManager]::SecurityProtocol = 'Tls12'; $u = '<下载地址>/install.ps1'
      & ([scriptblock]::Create([Text.Encoding]::UTF8.GetString((New-Object Net.WebClient).DownloadData($u)).TrimStart([char]0xFEFF))) -Relay <host:port> -Token <token> -Fingerprint <sha256> -InitEnv -Dns
    （按字节下载再按 UTF-8 解码，不依赖服务器返回的字符集）
  - 在仓库里运行（现场用 Go 编译）：.\scripts\install-client.ps1 ...

  1. 得到 caibao.exe：仓库里运行时用 Go 编译；否则从下载地址取 caibao-windows-amd64.exe 并校验 SHA256SUMS
  2. 安装到 %USERPROFILE%\.claude-proxy，并复制出 caibaorun.exe
     正在运行的旧 exe 会先改名为 *.old-<时间>，不需要先关掉编辑器里的 Claude 会话
  3. 把安装目录加入用户级 PATH
  4. 传了 -Relay/-Token/-Fingerprint 时执行 caibao init
  5. 已有配置时：安装/更新 Windows 服务 caibao-agent（开机自启、异常自动拉起），
     按参数执行 initenv、dns on，最后显示 caibao status

  需要“以管理员身份运行”PowerShell，并且用平时使用 Claude 的那个 Windows 账号。
  装好后日常使用 caibao（包括 restart/stop）不需要管理员。

.EXAMPLE
  .\scripts\install-client.ps1
  .\scripts\install-client.ps1 -Relay <VPS_IP>:8444 -Token <token> -Fingerprint <sha256>
  .\scripts\install-client.ps1 -InitEnv     # 同时写入 ~/.claude/settings.json 代理 env
  .\scripts\install-client.ps1 -Dns         # 同时让 Claude 域名的 DNS 经 VPS 解析（caibao dns on）
  .\scripts\install-client.ps1 -NoService   # 不装服务，Agent 由 caibao 命令按需后台启动
  .\scripts\install-client.ps1 -Download    # 在仓库里也改为下载预编译程序
#>
[CmdletBinding()]
param(
    [string]$Relay,
    [string]$Token,
    [string]$Fingerprint,
    [string]$InstallDir = (Join-Path $env:USERPROFILE '.claude-proxy'),
    # 发布时由 scripts/release-client.ps1 替换成真实地址；也可以用 -DownloadBase 或环境变量 CAIBAO_DL_BASE 指定
    [string]$DownloadBase = $(if ($env:CAIBAO_DL_BASE) { $env:CAIBAO_DL_BASE } else { '__CAIBAO_DL_BASE__' }),
    [switch]$Download,
    [string]$GoExe,
    [switch]$InitEnv,
    [switch]$Dns,
    [switch]$NoService,
    [switch]$SkipVet
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'   # PowerShell 5.1 的下载进度条会让下载慢很多
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

function Step($msg) { Write-Host "==> $msg" -ForegroundColor Cyan }

# ---- 参数和权限检查 ----
$initArgs = @($Relay, $Token, $Fingerprint) | Where-Object { $_ }
if ($initArgs.Count -ne 0 -and $initArgs.Count -ne 3) {
    throw '-Relay、-Token、-Fingerprint 要么都给，要么都不给'
}
$principal = [Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw '需要管理员权限：右键开始菜单 →“Windows PowerShell (管理员)”，再运行一次'
}

# 仓库里运行（脚本旁边有 go.mod）就现场编译，否则下载
$root = if ($PSScriptRoot) { Split-Path -Parent $PSScriptRoot } else { $null }
$fromSource = (-not $Download) -and $root -and (Test-Path (Join-Path $root 'go.mod'))
$tmp = Join-Path $env:TEMP "caibao-install-$PID.exe"

if ($fromSource) {
    # ---- 找 Go ----
    if (-not $GoExe) {
        $cmd = Get-Command go -ErrorAction SilentlyContinue
        if (-not $cmd) { throw '找不到 go，用 -GoExe 指定 go.exe 路径，或加 -Download 下载预编译程序' }
        $GoExe = $cmd.Source
    }
    # GOROOT 和 go.exe 不一致会报 "version does not match"，以 go.exe 所在目录为准
    $env:GOROOT = Split-Path -Parent (Split-Path -Parent $GoExe)
    Step "使用 $GoExe（$(& $GoExe version)）"

    # ---- 编译 ----
    Push-Location $root
    try {
        if (-not $SkipVet) {
            Step 'go vet'
            & $GoExe vet . ; if ($LASTEXITCODE) { throw 'go vet 失败' }
        }
        Step '编译 caibao.exe'
        $env:GOOS = 'windows'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
        & $GoExe build -trimpath -ldflags '-s -w' -o $tmp . ; if ($LASTEXITCODE) { throw '编译失败' }
    } finally {
        Pop-Location
    }
} else {
    # ---- 下载并校验 ----
    # 占位符拆开写，发布时的替换不会改到这里
    if ($DownloadBase -like ('*__CAIBAO_DL_' + 'BASE__*')) {
        throw '没有下载地址：用 -DownloadBase https://<服务器>/dl 或环境变量 CAIBAO_DL_BASE 指定'
    }
    $base = $DownloadBase.TrimEnd('/')
    $name = 'caibao-windows-amd64.exe'
    Step "下载 $base/$name"
    Invoke-WebRequest -UseBasicParsing "$base/$name" -OutFile $tmp
    $sums = (Invoke-WebRequest -UseBasicParsing "$base/SHA256SUMS").Content
    if ($sums -is [byte[]]) { $sums = [Text.Encoding]::UTF8.GetString($sums) }
    $want = ($sums -split "`n" | Where-Object { $_ -match "\s\*?$([regex]::Escape($name))\s*$" } | ForEach-Object { ($_ -split '\s+')[0] } | Select-Object -First 1)
    if (-not $want) { Remove-Item $tmp -Force; throw "SHA256SUMS 里没有 $name" }
    $got = (Get-FileHash $tmp -Algorithm SHA256).Hash.ToLower()
    if ($got -ne $want.ToLower()) { Remove-Item $tmp -Force; throw "SHA-256 不匹配（期望 $want，实际 $got），已删除下载的文件" }
    Step "SHA-256 校验通过：$got"
}

# ---- 安装 ----
New-Item -ItemType Directory -Force $InstallDir | Out-Null
$stamp = Get-Date -Format 'yyyyMMdd-HHmmss'

function Install-Exe($src, $name) {
    $dst = Join-Path $InstallDir $name
    if (Test-Path $dst) {
        try {
            Copy-Item $src $dst -Force
            return
        } catch {
            # 文件被占用：运行中的 exe 可以改名，不能覆盖
            $old = "$dst.old-$stamp"
            Rename-Item $dst $old
            Write-Host "    $name 正在使用，旧文件改名为 $(Split-Path -Leaf $old)" -ForegroundColor Yellow
        }
    }
    Copy-Item $src $dst -Force
}

Step "安装到 $InstallDir"
Install-Exe $tmp 'caibao.exe'
Install-Exe $tmp 'caibaorun.exe'
Remove-Item $tmp -Force

# 清理不再被占用的旧文件
Get-ChildItem $InstallDir -Filter '*.exe.old-*' -ErrorAction SilentlyContinue | ForEach-Object {
    try { Remove-Item $_.FullName -Force -ErrorAction Stop } catch {}
}

# ---- PATH ----
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
$parts = @($userPath -split ';' | Where-Object { $_ })
if ($parts -notcontains $InstallDir) {
    Step '加入用户 PATH'
    [Environment]::SetEnvironmentVariable('Path', (($parts + $InstallDir) -join ';'), 'User')
    Write-Host '    新开的终端才能直接用 caibao；编辑器要完全退出再打开' -ForegroundColor Yellow
}
$env:Path = "$InstallDir;$env:Path"
$caibao = Join-Path $InstallDir 'caibao.exe'

# ---- 配置 ----
$cfgFile = Join-Path $InstallDir 'caibao.json'
if ($initArgs.Count -eq 3) {
    Step 'caibao init'
    & $caibao init $Relay $Token $Fingerprint.ToLower() ; if ($LASTEXITCODE) { throw 'caibao init 失败' }
}

if (Test-Path $cfgFile) {
    if ($NoService) {
        Step '重启 Agent'
        & $caibao restart
    } else {
        Step '安装/更新服务 caibao-agent（开机自启）'
        & $caibao service install ; if ($LASTEXITCODE) { throw 'caibao service install 失败' }
    }
    if ($InitEnv) {
        Step 'caibao initenv'
        & $caibao initenv
    }
    if ($Dns) {
        Step 'caibao dns on'
        & $caibao dns on ; if ($LASTEXITCODE) { throw 'caibao dns on 失败' }
    }
    Step 'caibao status'
    & $caibao status
} else {
    Write-Host ''
    Write-Host '还没有 relay 配置。在 VPS 上运行 install-relay.sh 拿到地址、token、指纹后执行：' -ForegroundColor Yellow
    Write-Host '    caibao init <relay地址:端口> <token> <证书指纹>'
    Write-Host '    然后重新运行本脚本（会安装开机自启服务），或手动：caibao service install; caibao initenv; caibao test'
}

Write-Host ''
Write-Host '安装完成。' -ForegroundColor Green
