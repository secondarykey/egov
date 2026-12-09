#!/bin/sh

# Update desktop database for .desktop file changes
# This makes the application appear in application menus and registers its capabilities.
if command -v update-desktop-database >/dev/null 2>&1; then
  echo "Updating desktop database..."
  update-desktop-database -q /usr/share/applications
else
  echo "Warning: update-desktop-database command not found. Desktop file may not be immediately recognized." >&2
fi

# Update MIME database for custom URL schemes (x-scheme-handler)
# This ensures the system knows how to handle your custom protocols.
if command -v update-mime-database >/dev/null 2>&1; then
  echo "Updating MIME database..."
  update-mime-database -n /usr/share/mime
else
  echo "Warning: update-mime-database command not found. Custom URL schemes may not be immediately recognized." >&2
fi

# WebKitGTK 6.0 は Web プロセスを bubblewrap のサンドボックスで動かし、それには
# 非特権ユーザー名前空間が要る。Ubuntu 23.10 以降は AppArmor がそれを許可された
# プロファイルにしか認めないので、egov に userns だけを許すプロファイルを入れる
# （それ以外は何も縛らない。Ubuntu が epiphany などに入れているものと同じ形）。
# abi 4.0 が無い環境（Ubuntu 22.04 以前・AppArmor の無いディストリ）にはこの制限が無い。
# nfpm.yaml は wails3 update build-assets で作り直されるので、ファイルは同梱せずここで書く。
# zip 版向けの build/linux/egov-apparmor.sh も同じ中身を書く（名前は egov-zip）。変えるときは両方を直す。
if [ -f /etc/apparmor.d/abi/4.0 ] && command -v apparmor_parser >/dev/null 2>&1; then
  echo "Installing AppArmor profile..."
  cat > /etc/apparmor.d/egov <<'EOF'
# egov（/usr/local/bin/egov）に非特権ユーザー名前空間を許す。
# WebKitGTK のサンドボックス（bubblewrap）を動かすためだけのもので、他は縛らない。
abi <abi/4.0>,
include <tunables/global>

profile egov /usr/local/bin/egov flags=(unconfined) {
  userns,

  include if exists <local/egov>
}
EOF
  apparmor_parser -r /etc/apparmor.d/egov ||
    echo "Warning: failed to load AppArmor profile /etc/apparmor.d/egov. egov may fail to start." >&2
fi

exit 0
