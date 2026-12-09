#!/bin/sh
# Ubuntu 23.10 以降で egov を起動できるようにする。
#
# WebKitGTK 6.0 は Web プロセスを bubblewrap のサンドボックスで動かし、それには
# 非特権ユーザー名前空間が要る。Ubuntu 23.10 以降は AppArmor がそれを許可された
# プロファイルにしか認めないので、egov に userns だけを許すプロファイルを入れる
# （それ以外は何も縛らない）。プロファイルは実行ファイルのパスに結び付くので、
# egov を移したらやり直す。
#
# .deb は nfpm/scripts/postinstall.sh が /usr/local/bin/egov 向けに同じものを入れる。
# 中身を変えるときは両方を直す。.deb のプロファイル（egov）を上書きしないよう、
# こちらはファイル名・プロファイル名を egov-zip にしている。
#
# 使い方:
#   ./egov-apparmor.sh [egov のパス]   入れる（省略時はこのスクリプトと同じ場所の egov）
#   ./egov-apparmor.sh --remove        外す
# root でなければ sudo で実行し直す（実行権限が無くても sh egov-apparmor.sh で動く）。
set -eu

PROFILE=/etc/apparmor.d/egov-zip

if [ "${1:-}" = "--remove" ]; then
  if [ ! -f "$PROFILE" ]; then
    echo "No AppArmor profile $PROFILE is installed."
    exit 0
  fi
  if [ "$(id -u)" -ne 0 ]; then
    exec sudo sh "$0" --remove
  fi
  apparmor_parser -R "$PROFILE" 2>/dev/null || true
  rm -f "$PROFILE"
  echo "Removed $PROFILE"
  exit 0
fi

dir=$(cd "$(dirname "$0")" && pwd)
target=$(realpath "${1:-$dir/egov}")
if [ ! -x "$target" ]; then
  echo "egov not found: $target" >&2
  echo "usage: $0 [path to egov]" >&2
  exit 1
fi

# abi 4.0 が無い環境（Ubuntu 22.04 以前・AppArmor の無いディストリ）にはこの制限が無い
if [ ! -f /etc/apparmor.d/abi/4.0 ] || ! command -v apparmor_parser >/dev/null 2>&1; then
  echo "AppArmor 4 is not available here; nothing to do. egov should start as is."
  exit 0
fi

if [ "$(id -u)" -ne 0 ]; then
  echo "Root privileges are needed to install $PROFILE"
  exec sudo sh "$0" "$target"
fi

cat > "$PROFILE" <<EOF
# egov ($target) に非特権ユーザー名前空間を許す。
# WebKitGTK のサンドボックス（bubblewrap）を動かすためだけのもので、他は縛らない。
abi <abi/4.0>,
include <tunables/global>

profile egov-zip "$target" flags=(unconfined) {
  userns,

  include if exists <local/egov-zip>
}
EOF
apparmor_parser -r "$PROFILE"
echo "Installed $PROFILE for $target"
