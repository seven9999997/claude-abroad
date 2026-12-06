<#
.SYNOPSIS
  在 Windows 上交叉编译服务端：dist\caibao-relay（linux）。

.EXAMPLE
  .\scripts\build-server.ps1                 # linux/amd64
  .\scripts\build-server.ps1 -Arch arm64
  然后：scp -P <SSH端口> dist\caibao-relay scripts\install-relay.sh root@<VPS>:/root/
#>
[CmdletBinding()]
param(
    [ValidateSet('amd64', 'arm64')][string]$Arch = 'amd64',
    [string]$GoExe
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot

if (-not $GoExe) { $GoExe = (Get-Command go -ErrorAction Stop).Source }
$env:GOROOT = Split-Path -Parent (Split-Path -Parent $GoExe)
$env:GOOS = 'linux'; $env:GOARCH = $Arch; $env:CGO_ENABLED = '0'

$dist = Join-Path $root 'dist'
New-Item -ItemType Directory -Force $dist | Out-Null

Push-Location $root
try {
    foreach ($t in @(@('caibao-relay', './relay'))) {
        Write-Host "==> $($t[0]) (linux/$Arch)" -ForegroundColor Cyan
        & $GoExe build -trimpath -ldflags '-s -w' -o (Join-Path $dist $t[0]) $t[1]
        if ($LASTEXITCODE) { throw "$($t[0]) 编译失败" }
    }
} finally {
    Pop-Location
    Remove-Item Env:GOOS, Env:GOARCH -ErrorAction SilentlyContinue
}
Get-ChildItem $dist | Format-Table Name, Length -AutoSize
