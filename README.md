# egov

動画プレイヤーです。
２分割画面のVR動画を見ることが可能です。
画像ビューアとしても使え、アニメーション画像は動画と同じ操作（シーク・ループ・コマ送り・再生速度の変更など）で再生できます。

## 対応形式

| 種類 | 形式 | 備考 |
|------|------|------|
| 動画 | mp4 / m4v / mov / mkv / webm / avi / wmv / flv / mpg / mpeg / m2ts / mts / ts / ogv / 3gp | 再生できるかは WebView（OS）のコーデック対応による。無劣化切り出しは mp4 / m4v / mov のみ |
| 静止画 | jpg / jpeg / png / gif / webp / bmp / avif | 通常・フリーモードのみ（VR 不可） |
| アニメーション画像 | webp / gif / png（APNG）/ apng | 動画として再生（VR・サムネイル・音量は無し）。展開後の合計が 1GB を超えるものは静止画で表示 |
| アニメーション AVIF | avif | 動画として再生（VR・サムネイルも使える）。透過は反映されない |

ファイルはドラッグ&ドロップ、メニューの「ファイルを開く」、起動時の引数で開けます。

## 構成

[Wails3](https://v3.wails.io/)（Go バックエンド + React（JavaScript）フロントエンド）製のデスクトップアプリです。

| パス | 内容 |
|------|------|
| `/`（ルート） | 共有ライブラリ（Go モジュール `egov`）。`API` 構造体・設定・ロケール・ローカルファイル配信 |
| `internal/` | 画像アニメーションの展開（`animimage`）、MP4 切り出し（`mp4cut`）、VR 形式推定（`vrformat`） |
| `_cmd/egov/` | アプリ本体（Wails3 エントリポイント、ビルド設定、フロントエンド） |
| `_cmd/egov/frontend/` | React + Three.js + MUI のフロントエンド |
| `_cmd/version.go` | バージョン同期ツール（`version` ファイル → `config.yml` / `package.json`） |
| `.github/variables` | CI がインストールする wails3 CLI バージョン（`WAILS_VERSION`）のピン留め |

### wails3 のバージョン

CI がインストールする wails3 CLI のバージョンは `.github/variables` の
`WAILS_VERSION` 1箇所で決まります（`release.yml` / `versionup.yml` の両方が参照）。
`@latest` は使いません（alpha/beta の破壊的変更を意図せず取り込むため）。

CI 固定値・ローカルの CLI・`_cmd/egov/go.mod` の整合は、リポジトリ横断の
チェックコマンド `check-wails3` をリポジトリルートで実行すると確認できます
（`.github/variables` を上位方向に探索して CI 固定値を正とします）。

```bash
check-wails3
```

バージョンを上げるときは `.github/variables` と `_cmd/egov/go.mod`、
ローカルの `go install ...@<version>` の3つを同じ値に揃えてください。

### 開発

```bash
cd _cmd/egov
task dev      # ホットリロード付き開発
task build    # プロダクションビルド
task run      # ビルド済みバイナリの実行
```

## macOS 版の実行について

macOS 版はまだ Apple の Developer ID 署名・notarization を行っていません。
そのため GitHub Release からダウンロードすると `com.apple.quarantine` 属性が付き、
Gatekeeper に「"egov" は壊れているため開けません。ゴミ箱に入れる必要があります。」と拒否されます。

**ファイルは壊れていません。** 以下のコマンドで隔離属性を外してから起動してください。

```bash
xattr -dr com.apple.quarantine /Applications/egov.app
```

また現在の macOS 版は Apple Silicon (arm64) 専用ビルドのため、Intel Mac では動作しません。

## Linux 版の実行について

Ubuntu 23.10 以降では、そのままだと起動時にエラーになります。
egov が使う WebKitGTK は、開いた動画や画像を解釈するプロセスをサンドボックス（bubblewrap）で隔離します。
そのためには非特権ユーザー名前空間が要りますが、Ubuntu は AppArmor で許可されたアプリにしかそれを認めていません。

GitHub Release の `.deb` を `sudo apt install ./egov_<版>-1_amd64.deb` でインストールした場合は、
インストール時に egov 用の AppArmor プロファイル（`/etc/apparmor.d/egov`）が入るので、何もしなくて動きます。

zip 版は、展開した場所で同梱の `egov-apparmor.sh` を一度だけ実行してください（途中で `sudo` のパスワードを聞かれます）。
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

## リリース

1. PR が `main` にマージされると [versionup.yml](.github/workflows/versionup.yml) がパッチバージョンを自動更新し、`chore: version x.y.z` の PR を作成・マージして `vx.y.z` タグを push します。
2. `v*` タグの push で [release.yml](.github/workflows/release.yml) が Windows / macOS / Linux 向けにビルドし、draft の GitHub Release にアップロードします。

バージョンを手動で変更する場合は `_cmd/egov/version` を編集後、以下で各ファイルへ同期します。

```bash
go run _cmd/version.go          # version ファイルの値で同期
go run _cmd/version.go 1.2.3    # 指定バージョンを設定
go run _cmd/version.go -bump    # 対話的に選択
```
