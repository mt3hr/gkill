# ADR-0904: リリースはプラグインとインストーラーも、テスト済みゲートの中で同じ tree からビルドする

| | |
|---|---|
| Status | Accepted |
| Date | 2026-11-29 |
| Sources | [ADR-0901](0901-release-requires-tested-attestation.md) / [ADR-1004](1004-windows-installer-is-inno-setup-over-subcommands.md) |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `package.json` の `release`（ゲート → `prepare_install` → クロスビルド → インストーラーの段 → 出力物の検査）/ `src/tools/build_windows_installer.mjs`（`--release`）/ `src/tools/verify_release_artifacts.mjs`（インストーラーとプラグインの zip の欠け） |

## Context

Windows 用インストーラー（ADR-1004）は、gkill_server とプラグインを1つの `gkill_setup_<バージョン>.exe` に入れて配る。
ところが今の `npm run release` は gkill / gkill_server の zip と APK しか作らず、**プラグインはビルドも同梱もしていない**。
プラグインは `src/plugins/` の各モジュールで個別に `go build` するもので、自分の本番へは、リポジトリの外の配置手順で別に入れている。

リリースには ADR-0901 のゲートがある。作業ツリーがクリーンで、全スイートのテスト済み記録が HEAD の tree と一致し、CI / Nightly が成功していなければ止まる。
インストーラーとプラグインをこのゲートの外で作ると、**テストしていない tree から作った exe が配られる**抜け道ができる。

Inno Setup のコンパイラ（`ISCC.exe`）は Windows 専用で、リリースは WSL で作っている。

## Decision

**`npm run release` が、プラグインとインストーラーも ADR-0901 のゲートの後ろで、同じ tree からビルドする。**

- `src/plugins/` の同梱プラグイン（`gkill_plugin_*`。`examples/` は除く）を Windows 向けにビルドし、インストーラーに入れる
- インストーラー `gkill_setup_<バージョン>.exe` は、WSL から Windows 連携で Windows 側の `ISCC.exe` を呼んで作る
- インストーラーとプラグインも、リリースの SHA256SUMS と出力物の検査（`verify_release_artifacts`）の対象にする
- 別リポジトリのプラグイン（予算管理の uguisu など）は同梱しない

### 実装で決めたこと（2026-11-30）

- **インストーラーを作るステップは `node src/tools/build_windows_installer.mjs --skip-prepare --release`。** `release` の中で、クロスビルドの後・zip 化と出力物の検査の前に走る。
  embed は `release` の先頭の `prepare_install`（MINIFY 付き）で作ったものをそのまま使い、作り直さない（同じ tree・同じ embed から作るため）
- **同梱プラグインは、インストーラーに入れたのと同じビルド物を `windows_amd64_gkill_plugins_<バージョン>.zip`（`plugins/<名前>/` の exe と manifest.json）にもして出す。**
  インストーラーの exe の中身は 7za で一覧できないので、zip の側で「`src/plugins/gkill_plugin_*` の全モジュールが入っているか」を検査し、SHA256SUMS にも載せる。
  下の却下案（インストーラーの代わりにプラグインを zip で配る）とは違い、インストーラーは今までどおりプラグインを含む。zip は検査の対象と、既にあるサーバへプラグインだけを入れ直すときの配布物を兼ねる
- **WSL では Windows 側の環境変数が見えないので、`cmd.exe` に `ProgramFiles` と `LOCALAPPDATA` を聞いて `wslpath` で直してから `ISCC.exe` を探す。**
  Inno Setup の利用者単位のインストール（winget のデフォルト）は `%LOCALAPPDATA%\Programs` の下で、WSL の PATH にも入らないため。`cmd.exe` を呼べなければ（Windows 連携が無効）止める

## Rejected alternatives

- **インストーラーをリリースとは別のスクリプトで作る** — ゲートを通らないので、作業ツリーが汚れていても、テストしていない tree からでも作れてしまう。
  ADR-0901 が防いだ「テスト未実施のコミットが配布される」抜け道が、インストーラーの経路だけ開いたままになる

- **GitHub Actions の Windows ランナーでインストーラーを作る** — Windows 専用のコンパイラをそのまま使える利点はあった。
  採らなかったのは、ローカルのテスト済み記録（tree hash に結び付けたもの）とは別の経路で配布物ができるため。
  どちらの経路の exe が正式なのかを決める仕組みを、もう1つ持つことになる

- **wine で Linux 上の `ISCC.exe` を動かす** — WSL では Windows 本体の `ISCC.exe` を直接呼べるので、wine を挟む理由が無い。依存が1つ増えるだけ

- **プラグインを別の zip で配る** — 友人が `$GKILL_HOME/plugins/<利用者>/<名前>/` へ手動で置くことになり、インストーラーを作る目的（初回の導線）と逆を向く

## Consequences

**リリースする PC に Inno Setup が要り、WSL の Windows 連携（WSL から `.exe` を呼べること）が有効である必要がある。**
どちらかが無ければ、リリースはインストーラーを作るステップで止まる。何も知らせずに飛ばしてはいけない（飛ばすとインストーラーの無いリリースが出る）。

**リリースの所要時間が延びる。** プラグインのビルド（モジュールごとの `go build`）とインストーラーのコンパイルが足される。

**プラグインのテストはゲートに含まれている必要がある。** `npm test` はプラグインのテスト（`test_plugins`）を含むので、テスト済み記録の対象にも入っていることを実装時に確かめる。

**出力物の検査は、インストーラーとプラグインの zip の欠け、zip の中のプラグイン1本の欠けで失敗する。** Related tests が固定する。

## Evidence

実測なし — 配布物の構成の判断。WSL からインストーラーを作るステップ（`--skip-prepare --release`）だけを実行し、`ISCC.exe` が見つかってインストーラーとプラグインの zip が `release/` にでき、zip の中身が検査を通ることは確かめた。`npm run release` の完走は、次の本当のリリースで確かめる。

今のリリースの構成（コード由来）:
- 決める前の `package.json` の `release` は `verify_release_gate` → `prepare_install` → `build_x_compile`（gkill / gkill_server のクロスビルドと APK）→ zip 化 → `verify_release_artifacts`
- 同梱候補のプラグインは `src/plugins/gkill_plugin_*` の 10 モジュール（ディレクトリ数。コード由来）。`src/plugins/examples/` は見本で配らない
- ゲートは `src/tools/verify_release_gate.mjs`、出力物の検査は `src/tools/verify_release_artifacts.mjs`

## Related tests

- `src/tools/__tests__/release_scripts.test.mjs` — 成果物の一覧にインストーラーとプラグインの zip が載ること、zip が `src/plugins/gkill_plugin_*` の全モジュールの exe と manifest.json を要求し、1本の欠けでも失敗すること
- `src/tools/__tests__/windows_installer.test.mjs` — `release` の中でインストーラーを作るステップがゲートと `prepare_install` の後・出力物の検査の前にあること、WSL での `ISCC.exe` の探し方、`--release` が置く名前
