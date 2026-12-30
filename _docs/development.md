# 開発

## 構成

[Wails3](https://v3.wails.io/)（Go バックエンド + React（JavaScript）フロントエンド）製のデスクトップアプリです。

| パス | 内容 |
|------|------|
| `/`（ルート） | 共有ライブラリ（Go モジュール `egov`）。`API` 構造体・設定・ロケール・ローカルファイル配信 |
| `internal/` | 画像アニメーションの展開（`animimage`）、MP4 切り出し（`mp4cut`）、VR 形式推定（`vrformat`） |
| `_cmd/egov/` | アプリ本体（Wails3 エントリポイント、ビルド設定、フロントエンド） |
| `_cmd/egov/frontend/` | React + Three.js + MUI のフロントエンド |
| `_cmd/build.go` | 版上げ・インストール・配布物づくりのスクリプト |
| `.github/variables` | CI が使う Go・wails3 CLI・Node.js のバージョンのピン留め |

## 開発

```bash
cd _cmd/egov
task dev      # ホットリロード付き開発
task build    # プロダクションビルド
task run      # ビルド済みバイナリの実行
```

## wails3 のバージョン

CI がインストールする wails3 CLI のバージョンは `.github/variables` の
`WAILS_VERSION` 1箇所で決まります（`release.yml` が参照）。
`@latest` は使いません（alpha/beta の破壊的変更を意図せず取り込むため）。

CI 固定値・ローカルの CLI・`_cmd/egov/go.mod` の整合は、リポジトリ横断の
チェックコマンド `check-wails3` をリポジトリルートで実行すると確認できます
（`.github/variables` を上位方向に探索して CI 固定値を正とします）。

```bash
check-wails3
```

バージョンを上げるときは `.github/variables` と `_cmd/egov/go.mod`、
ローカルの `go install ...@<version>` の3つを同じ値に揃えてください。

## リリース

1. 手元で `go run ./_cmd/build.go versionup` を実行して版を上げます（ビルド情報の反映とコミットまで行います）。
2. `main` への PR に `release` のラベルを付けてマージすると、[release.yml](../.github/workflows/release.yml) が `vx.y.z` タグを打ち、
   Windows / macOS / Linux 向けにビルドして GitHub Release の下書きを作ります。ラベルが無ければタグだけを打ちます。

```bash
go run ./_cmd/build.go version -all      # 今の版・タグの有無・上がる先
go run ./_cmd/build.go versionup         # patch を上げる（今の版が未リリースならそのまま）
go run ./_cmd/build.go versionup minor   # minor を上げる（major・1.2.3 も可）
go run ./_cmd/build.go install           # ビルドして手元の常用の場所に入れる
```

詳しくは [build-and-release.md](build-and-release.md) を見てください。
