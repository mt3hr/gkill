# ADR-0233: ホームの中を指す保存先は `$GKILL_HOME/...` の形で保存する

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-21 |
| Sources | [ADR-0224](0224-data-migration-runs-only-by-explicit-migrate.md)（移行の仕組み）。`.claude/skills/gkill-go-backend/SKILL.md`「DAO は開いた瞬間に移行しない」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/main/common/gkill_options/home_path.go` / `src/server/gkill/api/gkill_server_api/utils.go`（`initializeNewUserReps`）/ `src/server/gkill/dao/migration/step_0003_home_relative_paths.go` / `src/server/gkill/main/common/warn_outside_home.go` / `src/server/gkill/dao/migration/write_files_outside_home.go` |

## Context

アカウントを作ると、記録の保存先が環境変数を展開した絶対パスで設定 DB に入っていた。
バックアップを別のフォルダへ復元して `--gkill_home_dir` で起動すると、設定 DB だけが復元したものになり、
記録は元のホームのファイルを読み書きする。試しに書いた記録が元のデータへ入る。

運用ガイドは、この手順を「本番に影響しない」と案内していた。画面には元の記録が普通に出るので、復元が成功したように見える。

## Decision

- 新しいアカウントの保存先・ユーザーデータのフォルダ・TLS の証明書のうち、ホームの中にあるものは `$GKILL_HOME/...` の形で保存する。使うときに展開する。
- 既にある設定は `migrate` の手順 2→3 で書き直す。直すのは、この端末の設定で、今のホームの中を指しているものだけ。
- ホームの外を指すものは書き直さない。利用者が選んだ保存先か、復元した設定が指す元のホームかを、設定からは見分けられない。
- 起動したとき、書き込み先がホームの外にあれば標準エラーとログに出す。起動は止めない。
  ホームと書き込み先は、絶対パスにしてから比べる。ホームは相対パスのこともあり（サンプルデータの起動バッチは `--gkill_home_dir .`）、
  文字列のまま比べると、ホームの中の書き込み先まで「外にある」と出る。
- `migrate` も、終わったときに同じ条件で数え、件数とパスを標準出力に出す。「データは最新です」と `--dry_run` のときも出し、`migrate` の成否は変えない。
  `migrate` をすれば復元した設定も直ると思われやすいのに、書き直さなかったことが表示から分からなかった。
- この手順は、記録されたデータのバージョンが 3 以上なら「やることなし」と答える。ほかの手順は毎回データを見て決める（ADR-0224）が、
  絶対パスのままでも gkill は動くので、移行後に利用者が設定画面で絶対パスを書いても起動を拒否しない。

## Rejected alternatives

- **資料だけを直す** — 手順どおりに確かめた人のデータが変わる。気づくのは後になる。
- **起動のたびに絶対パスを読み替える** — 「元のホーム」がどこかは設定に書かれておらず、わざと外に置いた保存先まで動かしてしまう。
- **書き込み先がホームの外なら起動を止める** — 外のディスクや同期フォルダに置く使い方があり、その人が起動できなくなる。
- **復元用のコマンドを足す** — コピーして起動するだけで試せることのほうが大事で、コマンドを知らない人には届かない。

## Consequences

- 更新したあと、起動の前に `migrate` が要る（ホームの中を指す絶対パスが1つでもあるとき）。
- 更新より前に取ったバックアップは、別の場所で `migrate` しても元のホームを指したまま。運用ガイドに確かめ方を書いた。
- `$GKILL_HOME` は展開できるが、設定画面で見える保存先は `$GKILL_HOME/...` の表示になる。

## Evidence

`TestRestoredHomeDoesNotWriteToOriginalHome` で、アカウントを作ったホームを別のフォルダへコピーして起動し、
書いた記録が元のホームに入らないことを確かめた（テスト）。

## Related tests

- `src/server/gkill/api/gkill_server_api/restored_home_test.go`
- `src/server/gkill/dao/migration/step_0003_home_relative_paths_test.go`
- `src/server/gkill/dao/migration/write_files_outside_home_test.go`
- `src/server/gkill/main/common/migrate_test.go`
- `src/server/gkill/main/common/gkill_options/home_path_test.go`
- `src/server/gkill/main/common/warn_outside_home_test.go`
