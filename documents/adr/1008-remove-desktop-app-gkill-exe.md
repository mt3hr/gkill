# ADR-1008: デスクトップアプリ版（gkill.exe）を廃止し、Windows はインストーラーと gkill_server だけにする

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-22 |
| Sources | ユーザーレビュー（gkill.exe が古い Electron を取ってきて使う）/ [ADR-0716](0716-close-local-trust-gaps-and-user-controlled-destinations.md) / [ADR-0224](0224-data-migration-runs-only-by-explicit-migrate.md) / [ADR-1004](1004-windows-installer-is-inno-setup-over-subcommands.md) |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `package.json`（`build_go_all`）/ `src/tools/package_release.mjs`（`binaryZipPlan`）/ `src/tools/verify_release_artifacts.mjs`（`expectedArtifacts`）/ `resources/manual_src/ja/getting-started.html`（`desktop-app`） |

## Context

デスクトップアプリ版 `gkill.exe` は、サーバを同じプロセスで動かし、go-astilectron のウィンドウで画面を開いていた。
初めて起動したときに Electron 22（サポートの終わったバージョン）をインターネットから取ってきて `$GKILL_HOME/lib/base_directory` に置き、
そのまま使い続ける（ADR-0716 で「塞いでいないもの」として残していた）。

Windows には、ウィンドウを出さずに `gkill_server` を起動するインストーラー（ADR-1004）があり、
専用のウィンドウはブラウザの「アプリとしてインストール」（PWA）で代わりになる。
`gkill.exe` だけのために、起動前の移行（ADR-0224 の `MigrateBeforeAppStart`）、起動の失敗をメッセージボックスで見せる処理、
既定のブラウザでリンクを開く処理、配布物の zip と GOAMD64 の指定（ADR-0906）を別に持っていた。

## Decision

**`gkill.exe` を廃止する。** Windows の配布物は、インストーラー（`gkill_setup_<バージョン>.exe`）と `windows_amd64_gkill_server_<バージョン>.zip` だけにする。

- デスクトップ版の入口（下のフォルダ）を消し、`gkill.exe` だけが使っていた共通のコード（起動前の移行・起動の失敗の文・既定のブラウザで開く処理・Electron の置き場の設定）も消す。
  go.mod から go-astilectron と go-astikit を外す。

```
src/server/gkill/main/gkill/
```

- `package.json` の `install_app`・`build_windows_amd64_app`、配布物の一覧（`package_release.mjs`・`verify_release_artifacts.mjs`）から外す。
  `release_scripts.test.mjs` が、`windows_amd64_gkill_<バージョン>.zip` が配布物に戻らないことを確かめる。
- 移る人への案内を、マニュアル7言語の「はじめに」（`desktop-app` の節）と README に書く。次のリリースノートの先頭にも書く:
  - メモ帳の書きかけを保存してから `gkill.exe` を閉じる（書きかけと列の検索条件はブラウザに引き継がれない）
  - インストーラーは「カスタム」で今と同じ利用者 ID を入れる（違う ID だと記録の無いアカウントで開く。既にあるアカウントは `setup` が変えない）。
    2026-12-23 追記: 「クイック」でも今のアカウントをそのまま使うようにした（ADR-1004）ので、「クイック」を選べばよい
  - zip の `gkill_server` を使う人は、起動する前に `migrate` を自分で実行する（`gkill.exe` は起動のたびに自動で行っていた）
  - 専用のウィンドウの代わりはブラウザの「アプリとしてインストール」
  - 古い `gkill.exe` と `$GKILL_HOME/lib/base_directory` は手動で消す

## Rejected alternatives

- **Electron のバージョンを上げて残す**: 取ってくる処理と古いウィンドウの部品を持ち続けることになり、インストーラーと PWA で足りる使い方のために保守の手間が残る。
- **gkill.exe を、インストーラーを起動するだけの exe にする**: 使う人が少ない経路のために、別の exe と配布物を持ち続けることになる。

## Consequences

- `gkill.exe` を使っていた人は、上の手順で移る。記録とホームフォルダはそのまま使える。
- 起動前に自動で移行する経路は、インストーラーの `setup`・Android の APK・Termux の `gkill-start`・配布サンプルだけになる。zip の `gkill_server` は今までどおり `migrate` を自分で実行する（ADR-0224）。
- `$GKILL_HOME/lib/base_directory` は gkill のどこからも使わなくなる。gkill は消さない（利用者のフォルダを勝手に消さない）。

## Evidence

実測なし — 配布の形を減らす判断。

## Related tests

- `src/tools/__tests__/release_scripts.test.mjs` — 配布物が13件で、`windows_amd64_gkill_<バージョン>.zip` を含まないこと（テスト由来の件数）。amd64 の `go build` が `build_linux_amd64`・`build_windows_amd64` の2つだけであること
- `src/server/gkill/main/common/migrate_test.go` — `migrate` が未移行のホームを起動できる形にすること（`gkill.exe` の起動前の移行は無くなったが、同じ処理を `migrate` サブコマンドで確かめる）
