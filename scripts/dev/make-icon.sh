#!/usr/bin/env bash
# 生成 app/Resources/AppIcon.icns（改了图标源文件后手动执行一次，生成物入库）。
# 源文件：有 app/Resources/AppIcon.png（插画，自动裁成圆角方块）就用它，否则用 app/Resources/AppIcon.svg。
# 也可以直接指定：scripts/dev/make-icon.sh <图片路径>。
# 只在仓库里读写：临时的 .iconset 放在 mktemp 目录，用完删掉。不改系统。
set -euo pipefail
cd "$(dirname "$0")/../.."
SRC=${1:-}
if [ -z "$SRC" ]; then
  if [ -f app/Resources/AppIcon.png ]; then SRC=app/Resources/AppIcon.png; else SRC=app/Resources/AppIcon.svg; fi
fi
T=$(mktemp -d "${TMPDIR:-/tmp}/appicon.XXXXXX"); trap 'rm -rf "${T:?}"' EXIT
mkdir "$T/AppIcon.iconset"
swift scripts/dev/make-icon.swift "$SRC" "$T/AppIcon.iconset"
iconutil -c icns "$T/AppIcon.iconset" -o app/Resources/AppIcon.icns
echo "已由 $SRC 生成 app/Resources/AppIcon.icns"
