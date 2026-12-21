# ADR-0324: ログを読むプラグインは、取り込み元のログを自分のフォルダへコピーして残し、元が消えたらコピーを読む

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-13 |
| Sources | `.claude/skills/gkill-plugin/SKILL.md` / `.claude/skills/gkill-cli-ops/SKILL.md` / `src/plugins/README.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/plugin/sdk/source_archive.go`（`PrepareSources` / `ArchiveRule`） / `src/server/gkill/plugin/sdk/configview/form.go`（`ArchiveSourcesField`） / `src/plugins/gkill_plugin_codex/cache.go`（`pickLargestPerThread` / `keepThreadsOfRemoved`） / `src/plugins/gkill_plugin_antigravity/summaries.go`（`mergeConversationSummaries`） / `src/server/gkill/main/common/plugin_install.go`（`uninstallPlugin`） / `src/server/gkill/main/common/setup_plugin_archive.go` / `src/installer/windows/gkill.iss`（`ArchiveSourcesParams`） |

## Context

Claude Code・Codex・Antigravity・VRChat のプラグインは、それぞれのアプリが書くログを直接読んで記録にしている。
これらのアプリは古いログを期間で消す（Claude Code はデフォルトで30日、VRChat は数日。Antigravity は古い会話をフォルダごと消し、会話タイトルの DB からも行を消す）。
プラグインのキャッシュは「元のファイルが消えたら、そのファイルの記録も消す」作りなので、元が消えると gkill の一覧からも記録が消える。

作者の環境には、配置スクリプトがログを別の場所へコピーして残す仕組みが別にあるが、インストーラーで入れた利用者には無い。

## Decision

- **構築のたびに、取り込み元のログを `<プラグインのフォルダ>/source_archive/` へコピーする。** コピー先は元の絶対パスをそのまま階層にしたもの（`C:\a\b.jsonl` → `source_archive\C\a\b.jsonl`）。Antigravity の会話 ID のように祖先のフォルダ名から ID を採るプラグインが、コピーからも同じ ID を採れるようにするため。常駐ビルダーと `generate_plugin_cache`（`--gkill-build-cache`）の両方が通る構築の入口でコピーするので、「キャッシュを作るときにコピーする」になる。
- **コピーは「元と並べて」ではなく「元が消えたものだけ」読ませる**（`sdk.PrepareSources` が `src.Files` に足す）。並べると同じ会話・スレッドが2つになり、重複の扱いがプラグインごとに違う（大きいほうを採る・後から読んだほうで上書きする）うえ、片方を消すと記録ごと消える作りのプラグインがあった（下の Codex）。元が消えたあとの構築では、プラグインからは「元のパスが消え、コピーのパスが現れた」ように見えるので、どのプラグインも既存の削除と取り込みの処理で入れ替わり、記録の ID は変わらない。
- **コピーのしかたはファイルの性質で3つ**（`sdk.ArchiveRule`）:
  - 追記だけのログ（会話ログ・ロールアウト・VRChat の出力ログ）は、元が大きくなったときだけコピーし直し、**コピーを縮めない**（元が切り詰められても長いほうを残す）
  - 書き換えられる小さなファイル（Claude Code のサブエージェントの `.meta.json`）は、更新時刻か大きさが違えばコピーし直す
  - **行が消える索引**（Codex の `session_index.jsonl`、Antigravity の `conversation_summaries.db`）は、元の行をコピーへ**合わせ込む**（元から消えた行もコピーに残す）。コピーは元があっても読ませ、プラグインはコピーを先に、元を後に読む（後に読んだほうが優先される）。キャッシュを作り直した後（`clear_cache`・スキーマの更新・言語の変更）も、消えた会話のタイトルが残るようにするため
- **一時ファイルへ書いてから置き換える。** 常駐ビルダーと `generate_plugin_cache` の2つのプロセスが同時にコピーしても、読む側が書きかけを読まない。コピーできなかったファイル（Windows で相手が開いている）は次の構築でコピーし直し、理由は設定画面とログに出す。構築は止めない。
- **保管先はスキャンの対象にしない**（`ExpandedSource.ShouldSkipDir`）。取り込み元の指定が保管先を含むほど広いと、コピーを元と並べて読んでしまう。
- **設定は config.json の `archive_sources`（真偽値）。新しく作る雛形はオン、キーの無い既存の config.json はオフ**（エラーを出さずにディスクを使い始めない）。設定画面にチェックボックスを置く。**オフにしても、すでにコピーした分は読み続ける**（オフにしただけで記録が消えないように）。要らなければ保管先を消す。
- **プラグインを外しても保管先は残す**（`plugin uninstall` と setup のプラグインの選択外し。`uninstallPlugin` は `source_archive/` 以外を消す）。元のアプリが消したログの唯一のコピーになっていることがあるため。残ったフォルダには manifest.json が無いので、gkill はプラグインとして扱わない。入れ直せば続きから読む。
- **インストーラーにチェック（デフォルトオン）を置く。** 対応するプラグインのどれかを選んだときだけ出し（`[Tasks]` の `archivesources`。対応はソースの `sdk.ConfigKeyArchiveSources` で判定）、画面を見せたときだけ `setup --plugin_archive_sources on|off` を渡す。setup は置いたプラグインのうち、デフォルトの config.json（`--gkill-print-config`）にキーがあるものの `archive_sources` を上書きする。無人のインストール（`/VERYSILENT`）と、保守で「プラグインを足す・外す」以外を選んだときは渡さない（利用者が設定画面で変えた値を、更新のたびに戻さない）。
  [ADR-1004](1004-windows-installer-is-inno-setup-over-subcommands.md) の「プラグインの細かい設定はインストーラーに持たない」の例外で、前例は [ADR-0323](0323-plugins-translate-by-config-language.md) の `--plugin_language`。ディスクを使うかどうかは、入れる時点で決めたい利用者の判断なので、入れる画面で聞く。
- **Codex は同じスレッドのロールアウトが2か所にあれば、大きいほうだけを読む**（`pickLargestPerThread`）。それまでは両方を読み、片方が消えるとスレッドごと記録を消していた（残ったほうは「変わっていない」ので読み直されない）。片方を読まなくなったとき・消えたときは、残ったほうにスレッドがあれば消さずに読み直す（`keepThreadsOfRemoved`）。前のバージョンのキャッシュ（両方を読んでいた）から上がるときもこの経路を通る。

## Rejected alternatives

- **コピーを元と並べて常に読ませる** — 同じ会話が2つになり、Codex は片方を消すとスレッドが消えた。重複の扱いをプラグインごとに直すより、「元が無いものだけ」に揃えるほうが、どのプラグインも既存の処理のままで済む。
- **元の指定フォルダごとに識別名を付けてコピーする（`roots.json` で対応を持つ）** — 当初の案。フォルダの指定を変えると識別名がずれる。祖先のフォルダ名から ID を採るプラグインでは、相対パスだけでは ID のフォルダが欠けることがある。絶対パスをそのままコピーするほうが、対応表が要らず、元のパスへ戻すのも機械的にできる。
- **行が消える索引も、そのままコピーして元が消えたときだけ読む** — Antigravity は古い会話を消すとき、会話タイトルの DB からも行を消す。DB 自体は残るのでコピーは読まれず、キャッシュを作り直すと消えた会話のタイトルが最初の発言の冒頭に戻る。
- **会話タイトルの DB を `VACUUM INTO` でまるごとコピーする** — 稼働中の DB を破損させずにコピーできるが、行が消えた状態でコピーを上書きしてしまう。行の合わせ込みにした。
- **既存の config.json にもキーが無ければオンとみなす** — 更新しただけで、利用者の知らないうちにディスクを使い始める。
- **オフにしたらコピーも読まない** — オフにした瞬間に、元が消えていた記録が一覧から消える。
- **インストーラーで毎回（無人でも）値を渡す** — 本番の配置（`/VERYSILENT`）や修復のたびに、利用者が設定画面で選んだ値が上書きされる。

## Consequences

- 保管がオンのプラグインは、取り込み元のログと同じだけディスクを使う（元が消えてもコピーは消えない）。設定画面に保管先のパス・コピーの数・元が消えてコピーから読んでいる数を出す。
- コピーは元の絶対パスを含む階層になるので、保管先のフォルダ名から元の保存先（利用者名を含むパス）が分かる。保管先はプラグインのフォルダ（利用者ごと）の中にだけ置く。
- コピーするのは構築のたびなので、構築と構築の間に作られて消えたログはコピーされない（常駐ビルダーは数分おきに動く）。
- 元のドライブが外れているだけのときも、コピーがあればコピーを読む。コピーが無いものの行は残す（[ADR-0325](0325-plugins-keep-rows-of-unreachable-sources.md)）。
- gkill の外のプラグインは、SDK を上げても `PrepareSources` を呼ばなければ何も変わらない。

## Evidence

実測なし — 利用者の決定（4本・デフォルトオン・外しても残す・コピーからも読む）と、コードの読み取りによる判断。

## Related tests

- `src/server/gkill/plugin/sdk/source_archive_test.go`（追記だけコピーする・縮めない・書き換えに追う・元が消えたものだけ読ませる・保管先をコピーし直さない・失敗を次の構築へ回す・書きかけと SQLite の付随ファイルを読ませない・パスの変換と復元・合わせ込みは毎回呼んでコピーを先に読ませる）
- `src/server/gkill/plugin/sdk/configview/form_test.go`（`TestArchiveSourcesFieldAndRows`）
- `src/plugins/gkill_plugin_codex/source_archive_test.go`（元が消えても記録が残る・同じスレッドの2か所・前のバージョンのキャッシュ・スレッド名の表の合わせ込み）
- `src/plugins/gkill_plugin_claudecode/source_archive_test.go`・`src/plugins/gkill_plugin_antigravity/source_archive_test.go`・`src/plugins/gkill_plugin_vrchat/source_archive_test.go`
- `src/server/gkill/main/common/plugin_install_test.go`（`TestUninstallPluginKeepsSourceArchive`）
- `src/server/gkill/main/common/setup_plugin_archive_test.go`（対応するものにだけ上書き・渡さなければ触らない・失敗で止めない）
- `src/tools/__tests__/windows_installer.test.mjs`（画面を見せたときだけ渡す・対応の判定・[Tasks] の生成）
