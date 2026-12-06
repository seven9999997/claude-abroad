<#
.SYNOPSIS
  编译 caibao 客户端（Windows、macOS Intel/Apple Silicon），连同一键安装脚本发布到服务器的下载目录。

.DESCRIPTION
  1. 交叉编译到 dist\client\：caibao-windows-amd64.exe、caibao-darwin-amd64、caibao-darwin-arm64
  2. 生成 SHA256SUMS
  3. 生成 install.ps1 / install.sh（把安装脚本里的 __CAIBAO_DL_BASE__ 换成 -BaseUrl）
  4. scp 到服务器，放进 /var/www/caibao-dl（Caddy 以 <BaseUrl> 对外提供），再从 BaseUrl 下载 SHA256SUMS 核对

  服务器地址、SSH 端口和密钥不写在仓库里：用参数或环境变量
  CAIBAO_RELEASE_SERVER / CAIBAO_RELEASE_SSH_PORT / CAIBAO_RELEASE_SSH_KEY / CAIBAO_DL_BASE 提供。

.EXAMPLE
  .\scripts\release-client.ps1 -Server root@<VPS_IP> -Port <SSH端口> -Key <私钥路径>
  .\scripts\release-client.ps1 -Server root@<VPS_IP> -BaseUrl https://<VPS_IP>:8788/dl
  .\scripts\release-client.ps1 -BuildOnly      # 只编译和生成文件，不上传
  # 直连 VPS 传大文件很慢或被重置时，经本机的 HTTP 代理上传（例子里是 127.0.0.1:<代理端口>）：
  .\scripts\release-client.ps1 -Server root@<VPS_IP> -Port <SSH端口> -Key <私钥路径> `
      -ProxyCommand '"C:\Program Files\Git\mingw64\bin\connect.exe" -H 127.0.0.1:<代理端口> %h %p'
#>
[CmdletBinding()]
param(
    [string]$Server = $env:CAIBAO_RELEASE_SERVER,
    [string]$Port = $(if ($env:CAIBAO_RELEASE_SSH_PORT) { $env:CAIBAO_RELEASE_SSH_PORT } else { '22' }),
    [string]$Key = $env:CAIBAO_RELEASE_SSH_KEY,
    [string]$BaseUrl = $env:CAIBAO_DL_BASE,
    [string]$RemoteDir = '/var/www/caibao-dl',
    # 传给 ssh/scp 的 ProxyCommand（例如经本机的 HTTP 代理上传），也可以用环境变量 CAIBAO_RELEASE_SSH_PROXY
    [string]$ProxyCommand = $env:CAIBAO_RELEASE_SSH_PROXY,
    [string]$GoExe,
    [switch]$BuildOnly
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
function Step($msg) { Write-Host "==> $msg" -ForegroundColor Cyan }

if (-not $BuildOnly -and -not $Server) { throw '用 -Server user@host（或环境变量 CAIBAO_RELEASE_SERVER）指定服务器；只编译用 -BuildOnly' }
if (-not $BaseUrl) {
    if (-not $Server) { throw '用 -BaseUrl 指定下载地址，例如 https://<服务器>:8788/dl' }
    $BaseUrl = "https://$(($Server -split '@')[-1]):8788/dl"
}
$BaseUrl = $BaseUrl.TrimEnd('/')

if (-not $GoExe) { $GoExe = (Get-Command go -ErrorAction Stop).Source }
$env:GOROOT = Split-Path -Parent (Split-Path -Parent $GoExe)

$out = Join-Path $root 'dist\client'
if (Test-Path $out) { Remove-Item -Recurse -Force $out }
New-Item -ItemType Directory -Force $out | Out-Null

# ---- 编译 ----
Push-Location $root
try {
    Step 'go vet / go test'
    & $GoExe vet . ; if ($LASTEXITCODE) { throw 'go vet 失败' }
    & $GoExe test . ; if ($LASTEXITCODE) { throw 'go test 失败' }
    $env:CGO_ENABLED = '0'
    foreach ($t in @(@('windows', 'amd64', 'caibao-windows-amd64.exe'), @('darwin', 'amd64', 'caibao-darwin-amd64'), @('darwin', 'arm64', 'caibao-darwin-arm64'))) {
        Step "编译 $($t[2])"
        $env:GOOS = $t[0]; $env:GOARCH = $t[1]
        & $GoExe build -trimpath -ldflags '-s -w' -o (Join-Path $out $t[2]) . ; if ($LASTEXITCODE) { throw "$($t[2]) 编译失败" }
    }
} finally {
    Remove-Item Env:GOOS, Env:GOARCH -ErrorAction SilentlyContinue
    Pop-Location
}

# ---- SHA256SUMS（sha256sum 格式，LF 换行）----
$bins = Get-ChildItem $out -File | Where-Object Name -like 'caibao-*' | Sort-Object Name
$sums = ($bins | ForEach-Object { "$((Get-FileHash $_.FullName -Algorithm SHA256).Hash.ToLower())  $($_.Name)" }) -join "`n"
[IO.File]::WriteAllText((Join-Path $out 'SHA256SUMS'), "$sums`n", [Text.UTF8Encoding]::new($false))

# ---- 安装脚本：填入下载地址 ----
$ps1 = [IO.File]::ReadAllText((Join-Path $PSScriptRoot 'install-client.ps1'), [Text.UTF8Encoding]::new($false)).TrimStart([char]0xFEFF)
[IO.File]::WriteAllText((Join-Path $out 'install.ps1'), $ps1.Replace('__CAIBAO_DL_BASE__', $BaseUrl), [Text.UTF8Encoding]::new($true))
$sh = [IO.File]::ReadAllText((Join-Path $PSScriptRoot 'install-client.sh'), [Text.UTF8Encoding]::new($false)).Replace("`r`n", "`n")
[IO.File]::WriteAllText((Join-Path $out 'install.sh'), $sh.Replace('__CAIBAO_DL_BASE__', $BaseUrl), [Text.UTF8Encoding]::new($false))

Get-ChildItem $out | Format-Table Name, Length -AutoSize
if ($BuildOnly) { Write-Host "只编译，没有上传。文件在 $out"; return }

# ---- 上传 ----
$sshOpts = @('-o', 'ConnectTimeout=20', '-o', 'ServerAliveInterval=15')
if ($ProxyCommand) { $sshOpts += @('-o', "ProxyCommand=$ProxyCommand") }
$keyCopy = $null
if ($Key) {
    # Windows 自带的 OpenSSH 要求私钥只有当前用户能读，否则报 Bad permissions。
    # 不改原文件的权限：复制一份到临时目录，只给当前用户读权限，用完删除。
    $keyCopy = Join-Path $env:TEMP "caibao-release-key-$PID"
    Copy-Item $Key $keyCopy -Force
    & icacls $keyCopy /inheritance:r /grant:r "$($env:USERNAME):(R)" | Out-Null
    if ($LASTEXITCODE) { Remove-Item $keyCopy -Force; throw '设置临时私钥权限失败' }
    $sshOpts += @('-i', $keyCopy, '-o', 'IdentitiesOnly=yes')
}
$stage = "/tmp/caibao-dl-$PID"
try {
Step "上传到 ${Server}:$RemoteDir"
& ssh @sshOpts -p $Port $Server "mkdir -p $stage" ; if ($LASTEXITCODE) { throw 'ssh 失败' }
# 逐个文件上传，失败重试：跨境线路传大文件时连接偶尔会被重置，重传一个文件比重传全部便宜
foreach ($f in Get-ChildItem $out -File) {
    for ($try = 1; ; $try++) {
        $t0 = Get-Date
        & scp -C @sshOpts -P $Port $f.FullName "${Server}:$stage/$($f.Name)"
        if (-not $LASTEXITCODE) { Write-Host ("    {0}  {1:N0}s" -f $f.Name, ((Get-Date) - $t0).TotalSeconds); break }
        if ($try -ge 3) { throw "scp $($f.Name) 失败 3 次" }
        Write-Host "    $($f.Name) 上传失败，重试（$try/3）" -ForegroundColor Yellow
    }
}
# 服务器上先按 SHA256SUMS 核对，再发布：先放程序，最后放 SHA256SUMS 和安装脚本，下载中途不会拿到对不上的组合
$remote = "set -e; cd $stage; sha256sum -c --quiet SHA256SUMS; install -d -m 0755 $RemoteDir; " +
    "for f in $stage/caibao-*; do install -m 0644 `"`$f`" $RemoteDir/; done; " +
    "install -m 0644 $stage/SHA256SUMS $stage/install.sh $stage/install.ps1 $RemoteDir/; rm -rf $stage; ls -l $RemoteDir"
& ssh @sshOpts -p $Port $Server $remote ; if ($LASTEXITCODE) { throw '服务器上安装文件失败' }
} finally {
    if ($keyCopy) { Remove-Item $keyCopy -Force -ErrorAction SilentlyContinue }
}

# ---- 核对 ----
Step "核对 $BaseUrl/SHA256SUMS"
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
$remoteSums = (Invoke-WebRequest -UseBasicParsing "$BaseUrl/SHA256SUMS").Content
if ($remoteSums -is [byte[]]) { $remoteSums = [Text.Encoding]::UTF8.GetString($remoteSums) }
if ($remoteSums.Trim() -ne $sums.Trim()) { throw '下载地址上的 SHA256SUMS 和本次编译的不一致' }

Write-Host ''
Write-Host '发布完成。一键安装命令：' -ForegroundColor Green
Write-Host "  macOS：  curl -fsSL $BaseUrl/install.sh | sh -s -- --relay <host:port> --token <token> --fingerprint <指纹> --initenv --dns"
Write-Host "  Windows（管理员 PowerShell）："
Write-Host "    [Net.ServicePointManager]::SecurityProtocol='Tls12'; `$u='$BaseUrl/install.ps1'; & ([scriptblock]::Create([Text.Encoding]::UTF8.GetString((New-Object Net.WebClient).DownloadData(`$u)).TrimStart([char]0xFEFF))) -Relay <host:port> -Token <token> -Fingerprint <指纹> -InitEnv -Dns"
