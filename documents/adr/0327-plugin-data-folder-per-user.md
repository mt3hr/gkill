# ADR-0327: 同梱プラグインのデフォルトの取り込み元は、利用者ごとのデータのフォルダの下に置き、無ければ作る

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-30 |
| Sources | [ADR-0323](0323-plugins-translate-by-config-language.md) / [ADR-0324](0324-plugins-keep-source-logs-in-plugin-folder.md) / [ADR-1004](1004-windows-installer-is-inno-setup-over-subcommands.md) / `.claude/skills/gkill-plugin/SKILL.md` / `.claude/skills/gkill-cli-ops/SKILL.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/plugin/sdk/user_data.go`（`GKILL_USER_DATA`・フォルダの作成）/ `src/server/gkill/dao/reps/plugin_process_env.go`・`src/server/gkill/dao/user_data_dir.go`（環境変数を渡す側）/ `src/server/gkill/main/common/setup_plugin_data_folder.go`（インストーラーから呼ぶ手順）/ `src/installer/windows/gkill.iss`（最後のページ） |

## Context

同梱プラグインのデフォルトの取り込み元は、`~/Kyou/…`・プラグインのフォルダ・空（自分で決める）と、ばらばらだった。

- `~` はパソコンの利用者のフォルダなので、1つの gkill を何人かで使うと、**全員のプラグインが同じ場所を読む**
- そのフォルダは誰も作らないので、入れたばかりの人には、どこへ何を置けばいいのかが分からない

## Decision

**デフォルトの取り込み元を、全部の同梱プラグインで `$GKILL_USER_DATA/〈名前〉` と `$GKILL_USER_DATA/〈名前〉_*` にする。**

- `$GKILL_USER_DATA` は、その利用者の記録があるフォルダ（デフォルトでは `$GKILL_HOME/datas/〈利用者ID〉`）。**gkill がプラグインを起動するときに、そのプラグインの環境変数として渡す**
- **`〈名前〉` のフォルダは、プラグインの起動時とインストーラーが、無ければ作る。** `〈名前〉_*` は、日付などを付けて分けたい人のための指定で、作らない。無くても警告しない
- 取り込み元を別の場所に決めている利用者には、フォルダを作らない
- fitbit・位置情報・Gemini は同じ書き出しを読むので、フォルダも同じ（`GoogleTakeout`）
- ログを読む4本（antigravity・claudecode・codex・vrchat）は、アプリの書き出し先と両方を読む
- **すでにある config.json は書き換えない**
- **データの入れ方の説明は、プラグインが持つ**（`locales/` の `DATA_GUIDE`。7言語）。
  `gkill_server setup --plugin_guide_file <ファイル>` が、入れたプラグインの説明を1つのファイルにまとめ、インストーラーは最後のページにそのまま出す

## Rejected alternatives

- **`$GKILL_USER_DATA` を gkill 本体の環境変数に入れる** — 1つの gkill に利用者が何人もいるので、値が1つに決まらない

- **起動フラグで渡す** — SDK を使わないプラグインが、知らないフラグで起動に失敗する。設定に書くパスの展開も、環境変数ならそのまま使える

- **`〈名前〉_*` だけにする** — 名前が決まっていないフォルダは作れない。最初の1つを人に作ってもらうことになる

- **すでにある config.json のデフォルト値も新しくする** — 利用者が決めた値と見分けられない。読む場所が、更新しただけで変わる

- **フォルダを `--gkill-init-config`（ひな形を置く手順）で作る** — setup ではアカウントを作る前に実行される。利用者のフォルダが先にあると、新しい利用者の用意（`initializeNewUserReps`）がエラーで止まる

- **説明を `gkill.iss` に書く** — プラグインの数 × 7言語の文が、プラグインから離れた場所に増える。取り込み元の名前を変えたときに食い違う

## Consequences

- **`source_dirs` を空のまま使っている利用者は、更新すると新しいデフォルトの場所も読む。** chatgpt・claudeai・gemini は、これまで見ていたプラグインのフォルダも引き続き読む
- `$GKILL_USER_DATA` を渡さない古い gkill や、手動で起動したときは、SDK が `$GKILL_HOME/datas/〈利用者ID〉` とみなす。
  それも分からなければ展開しない（空にすると、ドライブの直下を読みに行ってしまう）
- フォルダを作れなくても、setup もプラグインも止めない。理由はログと setup の出力に出す
- インストーラーの最後のページは、プラグインを入れたときだけ出る。更新・修復と、無人実行では出ない
- 新しい同梱プラグインを足すときは、`data_folder.go` と `DATA_GUIDE` が要る。忘れると `TestBundledPluginsHaveDataFolder` が失敗する

## Evidence

実測なし — 速さや量の問題ではなく、どこを読むかの決まり。同梱プラグインの `source_dirs` のデフォルトをコードで並べて決めた。
利用者ごとに違うフォルダが渡ることは、テスト用のプラグインを起動して確かめた（下のテスト）。

## Related tests

- `src/server/gkill/plugin/sdk/user_data_test.go` — 展開・作成・警告の要否・同梱プラグインがそろっていること
- `src/server/gkill/dao/user_data_dir_test.go`・`src/server/gkill/dao/reps/plugin_repository_impl_test.go` — 利用者ごとのフォルダを渡すこと
- `src/server/gkill/main/common/setup_plugin_data_folder_test.go` — setup の手順と、説明のファイル
- `src/tools/__tests__/windows_installer.test.mjs` — 最後のページの呼び出し
