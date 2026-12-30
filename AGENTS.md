# AGENTS.md

This file provides guidance to coding agents (Claude Code など) when working with code in this repository.

## Project Overview

**egov** is a desktop VR video player built with [Wails3](https://v3.wails.io/) — a framework that pairs a Go backend with a React (JavaScript / JSX) frontend compiled into a single native binary. The app focuses on split-screen VR video playback with zoom support.
It also opens still images (normal/free modes only) and plays animated images
(WebP / GIF / APNG / AVIF) with the same controls as video.

## Commands

All commands are run from `_cmd/egov/` using [Task](https://taskfile.dev/).

```bash
task dev             # Development (hot-reload for both Go and frontend)
task build           # Production build
task run             # Run the built binary
task windows:build   # / darwin:build / linux:build
```

Go のテスト（ルートで実行）: `go test ./...`。テストと動作確認は手元で済ませてからリリースする。
**CI にテスト用のワークフローは置かない**（wails3 のビルドが重いわりに、走る回数が重複し、
一部の OS しか確かめられず、リリースを止める関門にもならないため）。

Frontend commands (from `_cmd/egov/frontend/`): `npm run dev` / `npm run build` / `npm run build:dev`

Regenerate Go→JavaScript bindings (`frontend/bindings/`, Git 管理外) after changing the `API` struct
(`wails3 build` / `wails3 dev` always regenerate them; run this when you need them without building):

```bash
wails3 generate bindings -f '' -clean=true
```

### 版上げ・インストール・配布物（`_cmd/build.go`）

リポジトリルートで動かす。詳しくは [`_docs/build-and-release.md`](_docs/build-and-release.md)。

```bash
go run ./_cmd/build.go version -all   # 今の版・タグの有無・versionup で上がる先
go run ./_cmd/build.go versionup      # 版上げ → ビルド情報の反映 → そのファイルだけコミット（minor・major・1.2.3 も）
go run ./_cmd/build.go install        # ビルドして常用の場所へコピー（版上げ・コミットはしない）
go run ./_cmd/build.go dist           # 配布物を dist/ に作る（CI と同じ手順）
```

- 版は**手元の `versionup` だけ**が上げる（`v`+今の版のタグがあるときだけ patch +1）。CI は上げない
- タグは CI（`release.yml`）だけが打つ。main への PR のマージで打ち、`release` のラベルがある PR だけ
  ビルドしてリリースの下書きを作る（PR の本文がリリースノートになる）。手元で打たない
- コピー先は Git 管理外の `_cmd/local.env` に `DEPLOY_DEST=<フォルダ>` と書く
- `install`・`dist`・`audit` はワークツリーでは動かない。ビルドの確認は `_cmd/egov` で `wails3 build LOCAL=true`
- `wails3` CLI は `.github/variables` の `WAILS_VERSION` に揃える。ずれると `update build-assets` が違う中身を生成する
- 表示する版（`0.9.1+DEV` / `0.9.1+Local`）は `build/<OS>/Taskfile.yml` の `LDFLAGS` で埋め込む。
  `-ldflags` を `BUILD_FLAGS` に戻さない（2回渡すと後ろだけが効く）

## Architecture

- **Two Go modules**: root `egov`（`API` struct と共有ライブラリ、`internal/` 配下に
  `animimage` / `isobmff` / `mp4cut` / `mp4info` / `vrformat`、配布するロケールの JSON は `locales/`）と `_cmd/egov`（Wails3 のエントリポイント・ビルドアセット・
  フロントエンド）。`_cmd/egov/go.mod` はルートを `replace` で参照する
- **Binding**: `api.go` の `API` にメソッドを足す → bindings を再生成 → フロントで
  `_cmd/egov/frontend/bindings/` から import
- **Events**: Go は `app.Event.Emit(name, payload)`、フロントは `@wailsio/runtime` の `Events.On`
- **Embedding**: Vite の出力 `frontend/dist/` を `//go:embed` している。本番バイナリに
  フロントの変更を入れるにはビルドし直す
- **Frontend**: `src/Player.jsx` は状態・設定・入力処理をつなぐ役。処理の塊は `src/player/` の
  カスタムフック（`useMediaLoader`・`useVrView`・`usePointerSeek`・`useKeyboardShortcuts`・
  `useDropWatchdog`・`useThreeScene`・`useAudioOutput`）に、描画は同じ場所のコンポーネントに置く。
  高頻度で更新する部分（シークバー・時間表示）は `memo` で切り離してある
- Three.js（`r0.184`）＋ MUI。表示モードは `normal` / `free` / `vr`（設定の旧名 `fit` は
  `Settings.normalize()` が `normal` へ移す）
- マウス割り当ては free と vr で揃えてある: **右ドラッグ＝平行移動、ホイール＝寄る/引く、
  中ドラッグ＝VRの首振り**。左ボタンは全モードで再生・シークが使う
- 小窓ズーム（normal / free）も同じ割り当て: 小窓の上で右ドラッグ＝範囲の平行移動、ホイール＝寄る/引く。
  左ドラッグは小窓の移動（四隅でリサイズ）

- **設定**: 起動中の設定は `SettingsStore` だけが持つ。変更は `API.update()`（`SettingsStore.update`）を
  通し、正規化（`normalize()`）と保存を1つのロックの中で行う。`*Settings` を直接書き換えない
- **ローカル HTTP サーバ**: `fileserver.go` の `NewFileHandler`（ロケール・許可済みファイル・アニメーションの
  フレーム）。`main` はポートを開いて渡すだけ

## 詳細ドキュメント（`_docs/`）

該当箇所を触る前に読むこと。

| ファイル | 内容 |
|---|---|
| [`_docs/rendering.md`](_docs/rendering.md) | Three.js で動画を描く仕組み（小窓ズーム、レンダーオンデマンド、rVFC が動かない環境、テクスチャ） |
| [`_docs/vr-projection.md`](_docs/vr-projection.md) | VR投影シェーダ、素材形式の推定、色空間、視点の保存とリセット |
| [`_docs/images-and-animations.md`](_docs/images-and-animations.md) | 静止画、アニメーション画像（WebP/GIF/APNG）の展開と再生、アニメーション AVIF |
| [`_docs/range-extract.md`](_docs/range-extract.md) | MP4 の無劣化切り出し（`internal/mp4cut`）と UI |
| [`_docs/development.md`](_docs/development.md) | 開発の概要（README から分けた。フォルダの構成、wails3 の版、開発のコマンド、リリースの流れ） |
| [`_docs/build-and-release.md`](_docs/build-and-release.md) | `_cmd/build.go`（版上げ・インストール・配布物）、表示する版の埋め込み、`release.yml` との分担 |
| [`_docs/player-structure.md`](_docs/player-structure.md) | `Player.jsx` とフックの分担、一度だけ登録するリスナーと ref の決まり、触ったあとの確認項目（Player やフックを触る前に読む） |

## 守ること

### 描画・VR
- `texture.repeat/offset` は平面モードと共有しているので触らない。VR の左右／上下の切り出しは
  シェーダの `uSrcOffset` / `uSrcRepeat` で行う
- VR シェーダは `VideoTexture` 前提で sRGB を自前で復号している。画像（`THREE.Texture`）を
  そのまま通すと暗くなるので、**画像・アニメーション画像では VR を無効にしている**
- 最初のフレームは `loadeddata` で描く。`play` イベントだけを描画のきっかけにしない
  （Linux では自動再生が拒否される）
- VR 視点はディスクへ書かない。保存は「既定として保存」（`onCommit`）だけ。
  **`onChangeCommitted` などから `onCommit` を呼ばない**（Reset の戻り先が壊れる）
- VR 視点の保存とリセットは `currentVrView()` の1オブジェクトで対称に扱う。個別の ref に分けない
- 小窓ズームは同じ `scene` / `VideoTexture` を2つ目のカメラで描き、縁を透かして合成する（`planePassRef`）。
  `<video>`・`VideoTexture`・`WebGLRenderer` を2つ目に作らない（デコードや転送が倍になる）
- 表示画角の上限 180° を「歪むから」で手前に切らない（`projScaleFor()` が発散を潰している）
- 素材形式の推定結果はセッション中だけの上書き。ディスクへ書かない

### メディアの種類
- 画像の拡張子はフロント `utils.IMAGE_EXTS` と Go `imageExts` を揃える。これを含め、Go とフロントで
  同じ値を別々に持つ定数（VR の平行移動・画角の範囲、素材の画角、小窓の透かし幅、投影方式）は
  `frontend_consts_test.go` が照合する。片方だけ変えたらテストが落ちる
- 画像のときは video の `src` を `removeAttribute('src')` + `load()` で外す（`src = ''` は error を出す）
- アニメーションかどうかは拡張子ではなく中身で判定する（`.png` の APNG があるため）
- WebP の fork（`github.com/secondarykey/image`）の `replace` はルートと `_cmd/egov` の
  **両方の go.mod** にある。更新するときは両方を上げる

### 音声の出力先
- 出力先の切り替えは **Windows だけ**（WebView2 の `setSinkId`）。macOS の WKWebView は `mediaDevices` が無く、
  Linux の WebKitGTK は `setSinkId` が無い（2026-12 に診断オーバーレイで確認）
- 出力先の名前と ID はマイクの許可を得るまで返らず、許可を得るには一瞬マイクを開く（OS の「マイク使用中」表示が出る）。
  開くのは一覧を開いたときと、既定以外を保存しているときの起動時だけにする

### 切り出し
- 開始点は直前のキーフレームにスナップされる。読み込み中の元ファイルへの上書きは必ず弾く

### Wails / プラットフォーム
- **`--wails-draggable: drag` はタイトルバーだけに付ける。** canvas に付けると右ドラッグが壊れる
- `main.jsx` の `import '@wailsio/runtime'`（ベア import）を消さない。ドラッグが効かなくなる
- 映像側の mousedown / click は `utils.isResizeEdge()` でリサイズ域を先に弾く
  （リサイズに入ると mouseup が届かない）
- ファイルドロップは Go の `WindowFilesDropped` に一本化する。DOM の `drop` は
  Linux/macOS では届かず、両方で処理すると二重に読み込む。`relatedTarget=null` の
  `dragleave` は無視する
- ファイルを開くのは `Dialogs.OpenFile` ＋ `API.OpenLocalFile`。**`<input type="file">` は使わない**
  （パスが取れない）。フロントが読めるのはユーザーが明示的に開いたファイルだけ
  （`egov.LocalFiles` の許可リスト）
- 閉じるボタンは `Window.Close()` ではなく `Quit()` binding を呼ぶ（終了時にウィンドウ位置を保存するため）。
  ウィンドウの復元は `WindowRuntimeReady` で行う
- Linux では `webkitenv_linux.go` が `WEBKIT_DISABLE_DMABUF_RENDERER=1` を既定にしている
  （DMA-BUF による映像化け対策、`application.New()` より前に設定）
- Linux（Ubuntu 23.10 以降）は AppArmor が非特権ユーザー名前空間を禁じていて、WebKitGTK 6.0 の
  サンドボックス（bubblewrap）が起動できない。egov に `userns,` だけを許す AppArmor プロファイルで通す。
  .deb は `build/linux/nfpm/scripts/postinstall.sh` が書き込む（`nfpm.yaml` は `update build-assets` で
  作り直されるので、そこに同梱しない）。zip 版は `build/linux/egov-apparmor.sh`（`build.go dist` が zip に入れる）。
  名前は .deb が `egov`、zip 版が `egov-zip`（同じ名前だと上書きし合う）。
  プロファイルの中身は postinstall とスクリプトの2か所にあるので、変えるときは両方を直す。
  `build.go dist` は Linux で `wails3 task linux:create:deb` を実行し、.deb を zip とは別に `dist/` へ置く。
  **`WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS` をアプリ側で既定にしない**（開いた動画・画像を解釈する
  プロセスの隔離が外れる）
- Linux では `-tags production,devtools` がビルドできない。本番ビルドの切り分けには
  `Ctrl+Shift+D` の診断オーバーレイ（`player/DiagnosticsOverlay.jsx`）を使う

### Worktree
- ワークツリーでは `_cmd/egov/frontend/node_modules` をメインリポジトリから
  ジャンクションで張る。**ワークツリー側で `npm install` しない**（ジャンクションが壊れる）

  ```powershell
  New-Item -ItemType Junction -Path "_cmd\egov\frontend\node_modules" -Target "D:\Go\Projects\egov\_cmd\egov\frontend\node_modules"
  New-Item -ItemType Directory -Path "_cmd\egov\frontend\dist" -Force   # go:embed 用
  ```
- `build/Taskfile.yml` は3か所を手で直してある。`wails3 update build-assets` で上書きされたら
  直し直す（v3.0.0 では上書きされないことを確認。`build.go versionup` / `sync` は実行後に自動で戻す。コミットしていない変更は戻せない）
  - `install:frontend:deps` は `status: test -d node_modules`
  - `generate:bindings` は `sources` / `generates` を書かず毎回作り直す（`sources` はルートの Go の変更を見落とし、
    古い bindings のままビルドされる）
  - `generate:icons` は `appicon.png` からだけ作る（`-iconcomposerinput appicon.icon` を渡さない）。
    `build/appicon.icon` はテンプレートの Wails ロゴのままで、macOS 26 以上ではそれが Mac 版のアイコンになる

## Key Configuration Files

- `_cmd/egov/build/config.yml` — Wails3 app metadata and dev server settings
- `_cmd/egov/Taskfile.yml` + `_cmd/egov/build/Taskfile.yml` — all build tasks
- `_cmd/egov/frontend/vite.config.js` — Vite + Wails plugin configuration
