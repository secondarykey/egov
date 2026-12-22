# TODO

## 既知の制限・改善

- アニメーション AVIF は video 要素で再生するため、透過（アルファの補助トラック）が反映されない
- アニメーション AVIF の Linux（WebKitGTK）/ macOS（WKWebView）での再生は未確認
- 情報パネルのフレームレートは、MP4 / MOV 以外の動画だと再生中に実測するしかないため、
  一時停止のまま開くと「—」になる。等速以外で再生している間も測らない（倍速では間引きで低く出るため）
- 再生速度: Linux（WebKitGTK）で倍速時に音程が保たれるかは未確認（GStreamer の `scaletempo` が要る）。
  高倍速のアニメーション画像は、表示時間が画面の更新周期より短いコマが飛ぶ

## 依存

- i18next を 26.3.4 以上に上げる: `npm audit` が moderate の脆弱性（GHSA-6jcc-5g8w-32mx、deepExtend が組み込みオブジェクトを壊す DoS）を出す。入っているのは 26.0.8（`package.json` は `^26.0.8` だが lock で止まっている）

## CI

- `.github/variables` に `GO_VERSION`・`NODE_VERSION` を足す（2026-12-19）: 今は `WAILS_VERSION` だけで、`release.yml`・`versionup.yml` の `go-version: '1.27'` と
  `release.yml` の `node-version: '22'` は直書き。どちらのワークフローも Load variables が Setup Go の後ろにあるので、checkout の直後へ移してから
  `${{ env.GO_VERSION }}`（パッチまで。ローカルの `go version` に合わせる）・`${{ env.NODE_VERSION }}` にする（wails3 スキルの `references/versioning.md`）。
  Node は特に理由が無ければ最新の LTS にする（2026-12-19 時点で 26。22 にした理由はコミットにも workflow にも見当たらない）
- 版上げ・ビルド・リリースを wails3 スキルの標準に移す（2026-12-20）: `_cmd/version.go`・`Taskfile.local.yml`・`versionup.yml`・タグの push で動く `release.yml` を、
  `_cmd/build.go` と PR の `release` のラベルで動く release.yml に置き換える（wails3 スキルの `references/build-go.md`(ひな形は `templates/`。実例は brender)）。
  README の macOS・Linux の注意は `INSTALL.md` に移し、リリースノートからリンクする。上の `.github/variables` の件もひな形に合わせれば片付く。
  今の版 0.9.0 はタグ（v0.8.2 まで）より先なので、移したあとの最初のリリースで 0.9.0 を出す
