# 版上げ・ビルド・インストール・リリース（`_cmd/build.go`）

版上げ・ビルド情報の反映・手元へのインストール・配布物づくりは `_cmd/build.go` 1本でやる。
`//go:build ignore` を付けた標準ライブラリだけのスクリプトで、`wails3`・`npm`・`git` をここから呼ぶ。
どこから呼んでもリポジトリルートに移ってから動く。

## 役目の分け方

| やること | どこで | 道具 |
|---|---|---|
| 版を上げる（ビルド情報の反映・コミット） | 手元 | `go run ./_cmd/build.go versionup` |
| タグを打つ | CI（main への PR のマージ） | `release.yml` の `tag` |
| リリースするか決める | PR | `release` のラベル |
| 配布物を作る | CI（手元でも同じ） | `go run ./_cmd/build.go dist` |
| 常用の場所に入れる | 手元 | `go run ./_cmd/build.go install` |
| exe に版・印・コミットを埋め込む | ビルドのたび | `build/<OS>/Taskfile.yml` → `build.go ldflags` |

- **CI では版を上げない。** 版上げには `wails3 update build-assets` が要り、CI で wails3 を入れる時間と、
  版上げのコミットを main に入れるための2つ目の PR がかかる
- **タグは CI だけが打つ。** 手元でも打つと、同じ名前のタグが別のコミットにでき、ぶつかる。
  そのため「`v`+今の版のタグがある」は「その版は出した」を意味する

## コマンド

```bash
go run ./_cmd/build.go version -all      # 今の版・タグの有無・versionup で上がる先
go run ./_cmd/build.go versionup         # 版上げ → ビルド情報の反映 → そのファイルだけコミット
go run ./_cmd/build.go versionup minor   # minor を上げる（major・1.2.3 も書ける）
go run ./_cmd/build.go sync              # 版を上げずにビルド情報を反映（コミットしない）
go run ./_cmd/build.go check             # ビルド情報が version にそろっているか（CI がタグの前に使う）
go run ./_cmd/build.go install           # ビルド → 起動中の egov を止める → コピー（-dest でコピー先を変える）
go run ./_cmd/build.go dist              # 配布物を dist/ に作る
go run ./_cmd/build.go audit             # npm audit fix → package.json・lock だけコミット（-check は見るだけ）
```

- `versionup` は引数なしなら、`v`+今の版のタグがあるときだけ patch +1、無ければ今の版のまま。
  先に `git fetch --tags` して CI が打ったタグを取る。タグは打たない
- `minor`・`major` は最後に出した版（タグのある版）から数える。まだ出していない版がもうそこまで上がっていれば
  今の版のままなので、やり直しても2回上がらない（0.9.0 を出したあと `versionup minor` を2回動かしても 0.10.0）。
  さらに先の版にしたいときは `1.2.3` の形で書く
- `versionup` は途中で失敗したら（`update build-assets` の失敗・コミットのフックなど）、書き換えたビルド情報を元に戻す。
  直してから同じ引数でやり直せる。コミットまで済んだ版上げは取り消さない
- `deploy` は CI の無いリポジトリ用で、egov では使わない（`ciTags = true` なのでエラーになる）
- 版の正は `_cmd/egov/version`。`versionup` / `sync` が `config.yml`・`package.json`・`package-lock.json` に写し、
  `wails3 update build-assets` で各 OS のファイルを作り直す
- `update build-assets` が手直しした `build/Taskfile.yml` などを書き換えたら、`build.go` が元に戻す
  （以前の wails3 は上書きした。v3.0.0 では書き換わらないことを確認）。
  **コミットしていない変更は戻せない**ので、触っているときは先にコミットする
- **`wails3` CLI の版を `.github/variables` の `WAILS_VERSION` に揃える。** CLI が違うと
  `update build-assets` の出力が変わる（例: v3.0.0 は `info.json` の言語キーを `0409`、beta.26 は `0000` にする）
- `package-lock.json` がビルドで書き換わっていたら `versionup`・`audit` が止まる。意図した変更ならコミットし、
  そうでなければ `git checkout -- <パス>` で戻す
- `install`・`dist`・`audit` はワークツリーでは動かない（npm が `node_modules` のジャンクションを壊しうるため）。
  ビルドを確かめるだけなら `_cmd/egov` で `wails3 build LOCAL=true`

### インストール先（`_cmd/local.env`）

コピー先は人によって違うので、Git 管理外の `_cmd/local.env` に書く。

```
DEPLOY_DEST=D:/Program Files/egov
```

## 表示する版

設定画面とログに出す版は、ビルドのときに `-ldflags -X` で埋め込む（`main.go` の `displayVersion()`）。
`version` ファイルは変えない。

| ビルド | 呼び方 | 表示（`version` 0.9.0、`v0.9.0` あり） |
|---|---|---|
| 開発 | `wails3 dev` | `0.9.1+DEV` |
| ローカル | `build.go install`（`wails3 build LOCAL=true`） | `0.9.1+Local` |
| リリース | 素の `wails3 build`・`build.go dist`・CI | `0.9.0` |

- 実行中には git のタグを見られず、`install` の exe はリリースと同じ `production` 付きなので、ビルドのときに決める
- `-ldflags` は `BUILD_FLAGS` に入れず `LDFLAGS` として `go build` にだけ渡す。2回渡すと後ろだけが効き、
  `-H windowsgui` か版のどちらかが黙って消える。`BUILD_FLAGS` は bindings の生成にも渡るので、
  コミットを入れるとコミットのたびに作り直しになる
- Docker でのクロスビルド（`build:docker`）には埋め込まれない（`version` の値がそのまま出る）

## リリース（`.github/workflows/release.yml`）

1. 手元で `go run ./_cmd/build.go versionup`（minor なら `versionup minor`）
2. main への PR を作る。リリースするなら **`release` のラベル**を付け、本文を利用者向けに書く
   （リリースノートの先頭にそのまま入る）
3. マージすると CI が `build.go check` のあと `v`+版のタグを打つ。ラベルがあれば続けて Windows / macOS / Linux で
   `build.go dist` を動かし、GitHub Release の**下書き**を作る。見てから公開する

- 版が上がっていない PR（docs だけなど）はマージしても何も起きない。そこに `release` のラベルが付いているとエラーになる
- ラベル無しで打ったタグをあとからリリースするときは、Actions の画面で Release を選び、タグを指定して動かす
- タグもリリースも `GITHUB_TOKEN` で作る（PAT は要らない）
- `.github/variables` には `KEY=VALUE` の行だけを書く（コメントを書くと `$GITHUB_ENV` への読み込みで CI が落ちる）。
  `GO_VERSION` は手元の `go version` に、`NODE_VERSION` は最新の LTS に合わせる

### 配布物

| ファイル | 中身 |
|---|---|
| `egov-<版>_windows_amd64.zip` | `egov.exe` |
| `egov-<版>_darwin_arm64.zip` | `egov.app`（`ditto` で固める。`zip` では署名やリンクが壊れる） |
| `egov-<版>_linux_amd64.zip` | `egov` と `egov-apparmor.sh` |
| `egov-<版>_linux_amd64.deb` | postinstall が AppArmor のプロファイルを入れる |

OS ごとのインストールと初回起動の注意は [`INSTALL.md`](../INSTALL.md) にまとめ、リリースノートからリンクする。
