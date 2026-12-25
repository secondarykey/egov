# インストールと初回起動

egov は [GitHub の Releases](https://github.com/secondarykey/egov/releases) から、OS ごとの zip（Linux は `.deb` も）で配布しています。
zip にインストーラはありません。展開した場所からそのまま起動します。

どの OS 版も、OS の発行元の署名（Windows のコード署名、macOS の Developer ID と公証）をしていません。
そのため Windows と macOS では初回の起動で OS に止められます。下の手順で一度許可すれば、次からはそのまま起動できます。

## Windows

画面の表示に WebView2 ランタイムを使います。Windows 11 には最初から入っています。
Windows 10 で起動しないときは、[Microsoft の WebView2 のページ](https://developer.microsoft.com/microsoft-edge/webview2/)から「Evergreen Bootstrapper」を入れてください。

**初回起動の警告（SmartScreen）**

初めて起動すると「Windows によって PC が保護されました」と出ることがあります。発行元の署名が無いためで、ファイルは壊れていません。

1. 「詳細情報」を押す
2. 「実行」を押す

zip を展開する前に、zip のプロパティの「全般」の下にある「許可する」にチェックを入れて「OK」を押しておくと、この警告は出ません。
PowerShell なら `Unblock-File .\egov-*.zip` でも同じです。

Windows 11 の「スマート アプリ コントロール」がオンのときは、署名の無いアプリは警告ではなくブロックされ、上の手順では起動できません。

## macOS

Apple Silicon（arm64）専用です。Intel Mac では動作しません。

**初回起動の警告（Gatekeeper）**

ダウンロードしたファイルには隔離属性（`com.apple.quarantine`）が付きます。
そのまま起動すると「"egov" は壊れているため開けません。ゴミ箱に入れる必要があります。」と出ます。**ファイルは壊れていません。**

`egov.app` を「アプリケーション」フォルダに移してから、ターミナルで隔離属性を外してください。

```bash
xattr -dr com.apple.quarantine /Applications/egov.app
```

## Linux

x86_64 の Ubuntu 24.04 / Debian 13 以降で動きます（Ubuntu 24.04 でビルドしているため、それより古い glibc では起動しません）。

### .deb（Ubuntu / Debian）

```bash
sudo apt install ./egov-<版>_linux_amd64.deb
```

必要なパッケージと、下の AppArmor のプロファイル（`/etc/apparmor.d/egov`）も一緒に入るので、そのまま起動できます。

### zip

画面の表示に GTK 4 と WebKitGTK 6.0 を使います。

```bash
# Debian / Ubuntu
sudo apt install libgtk-4-1 libwebkitgtk-6.0-4
```

Fedora・RHEL 系は `gtk4` / `webkitgtk6.0`、Arch は `gtk4` / `webkitgtk-6.0` です。

**Ubuntu 23.10 以降（AppArmor）**

そのままだと起動時にエラーになります。
egov が使う WebKitGTK は、開いた動画や画像を解釈するプロセスをサンドボックス（bubblewrap）で隔離します。
そのためには非特権ユーザー名前空間が要りますが、Ubuntu は AppArmor で許可されたアプリにしかそれを認めていません。

展開した場所で同梱の `egov-apparmor.sh` を一度だけ実行してください（途中で `sudo` のパスワードを聞かれます）。
プロファイルは `/etc/apparmor.d/egov-zip` に入ります（`.deb` のものとは別）。
プロファイルは egov の場所に結び付くので、egov を移したら実行し直してください。

```bash
./egov-apparmor.sh                 # 同じ場所の egov 向けに入れる
./egov-apparmor.sh /path/to/egov   # 別の場所の egov を指定する
./egov-apparmor.sh --remove        # 外す
```

スクリプトが同梱されていない版（0.8.1 以前）では、
[`_cmd/egov/build/linux/egov-apparmor.sh`](_cmd/egov/build/linux/egov-apparmor.sh) をダウンロードし、
`sh egov-apparmor.sh /path/to/egov` で実行してください。

このプロファイルは egov にユーザー名前空間を許すだけで、それ以外は何も制限しません。
環境変数 `WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS=1` でも起動はできますが、サンドボックスが外れるのでおすすめしません。
