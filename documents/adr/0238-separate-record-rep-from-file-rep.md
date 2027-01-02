# ADR-0238: ファイルの記録では、記録の入っている rep とファイルのある rep を別々に持つ

| | |
|---|---|
| Status | Accepted |
| Date | 2027-01-02 |
| Sources | [ADR-0209](0209-write-through-normalizes-rep-name.md) / [ADR-0219](0219-commit-tx-is-one-sqlite-transaction.md) / [ADR-0703](0703-shared-file-authz-by-query.md) / `.claude/skills/gkill-go-backend/SKILL.md`「commit_tx は1つの SQLite トランザクション」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/reps/idf_kyou.go` / `src/server/gkill/dao/reps/idf_kyou_repository_sqlite3_impl.go`（`newFileRepLocator`・`targetRepNameForDB`） / `src/server/gkill/dao/reps/gkill_repositories.go`（`findIDFContentDir`・`FindUnloadedIDFFileRepName`） / `src/server/gkill/usecase/idf_kyou.go`（`findFileRepNameToStore`） |

## Context

記録の編集は、いつも書き込み先の rep へ新しいバージョンを足す。ファイルは元のフォルダから動かさない。
そのため、書き込み先ではない rep にあるファイルの記録を編集すると、**記録の入っている rep とファイルのある rep が別になる**。
DB にはこのための列（`TARGET_REP_NAME`。空なら記録と同じ rep）が前からある。

ところが Go のコードは、どちらの意味でも `IDFKyou.RepName` を使っていた。

- 保存するときは `RepName` を `TARGET_REP_NAME` へ入れる。読むときの `RepName` は記録の入っている rep なので、
  2回目の編集では書き込み先の名前になり、ファイルの場所が消える
- トランザクションで保存するとき（編集の画面）は、一時テーブルから読んだファイルの rep を捨てていて、1回目の編集で消える
- キャッシュが有効だと、`IDFKyouReps` は集約のキャッシュ rep 1個になる。その名前は個々の rep と一致しないので、
  キャッシュを作り直すときにファイルの rep が見つからず、正しく保存できた記録も書き込み先のファイルとして扱われる
- 共有ページの許可・ZIP の展開・Markdown の相対リンク・MCP も `RepName` をファイルの rep として使っていた

結果として、編集しただけでファイルが開けなくなる。**書き込み先に同じ名前の別のファイルがあると、エラーも出ずにそちらが表示される。**

## Decision

**`RepName` は記録の入っている rep、`TargetRepName` はファイルのある rep** と決め、混ぜない。DB の列・通信の形・画面は変えない。

- rep から読んだ記録には、`TargetRepName`・`FileURL`・`ContentPath` を必ず同じ rep でそろえて入れる（`newFileRepLocator`）。
  rep は `IDFKyouReps.UnWrapTyped()` で元の rep まで開いてから名前で探す。読み込んでいない名前は、今までどおり記録と同じ rep として扱う
- 保存するときは `TargetRepName` だけを `TARGET_REP_NAME` へ入れる（`targetRepNameForDB`）。自分の rep なら空にする
- 更新では、ファイルの rep を**保存済みのバージョンから決める**（`findFileRepNameToStore`）。
  要求の `file_url` とファイル名が一致するバージョンを基にし、無ければ最新のバージョンを基にする
- 基にしたバージョンが、**読み込んでいない rep を指しているなら、DB に保存されている名前をそのまま残す**（`FindUnloadedIDFFileRepName`）。
  読み取りの結果は読み替え済みなので、それを保存すると、外付けドライブを外している間の編集で場所を失う。
  名前は、そのバージョンの入っている rep の DB から読む。書き込み先とは限らない（書き込み先を変えた後や、ほかの端末で編集して同期した後）
- 基にしたバージョンが記録と同じ rep を指していて、そこにファイルが無いときだけ、別の rep にある同じ名前のファイルを指すバージョンを使う。
  **古いバージョンから探す。** 取り込んだときのバージョンは必ず正しいが、途中のバージョンは、以前の gkill の編集で、同じ名前の別のファイルがある rep を指していることがある。
  以前のバージョンの gkill で場所を失った記録は、これでもう一度編集すれば直る

## Rejected alternatives

- **編集のとき、ファイルも書き込み先へコピーする** — 2つの rep は別になりえなくなる。しかし、大きいファイルの複製が編集のたびにでき、
  外部のアプリで元のファイルを直しても記録に反映されなくなる。

- **記録を、ファイルのある rep へ書き戻す** — 書き込み先に選ばれていない rep は読み取り専用で開いていることがあり、同期で上書きされることもある。

- **要求の `rep_name` を、ファイルの rep として信用する** — 画面と MCP が送るのは取得元の rep で、2回目からはファイルの rep と違う。
  `file_url` も、確かめずに使うと、その記録と関係のない rep のファイルを指せてしまう。

- **場所を失った記録を、起動時や `migrate` で自動で直す** — 書き込み先に同じ名前の別のファイルがあると、どちらが正しいか決められない。
  ファイルも編集前のバージョンも残っているので、履歴から編集前のバージョンを開いて保存すれば、利用者が選んで直せる。

## Consequences

- **`RepName` からファイルの場所を組み立てない。** 取り違えても、ふだんは2つの rep が同じなので動いて見える
- 共有ページで許可するファイルは、共有の一覧が返す `file_url` と同じになる。以前は、書き込み先にある同じ名前の別のファイルを許可していた
- MCP の `payload.rep_name` はファイルのある rep、記録の `rep_name` は記録の入っている rep で、違うことがある
- 履歴から編集前のバージョンを保存すると、関連日時などもそのバージョンの値に戻る
- 場所を失った記録は、同じ名前のファイルが書き込み先にあると、編集しただけでは直らない（履歴から選ぶ必要がある）

## Evidence

書き込み先ではない rep にファイルを1つ置くテスト（`file_in_other_rep_test.go`）で再現した。修正前は、キャッシュの有無とトランザクションの有無の4通りすべてで、
2回編集して `/api/reload_repositories` を呼ぶまでに、元のファイルが開けないか、同じ名前の別のファイルが返る。修正後は4通りとも元のファイルが返る。

## Related tests

- `src/server/gkill/api/gkill_server_api/file_in_other_rep_test.go`
- `src/server/gkill/dao/reps/idf_kyou_repository_sqlite3_impl_test.go` の `TestIDFKyouAddPersistsTargetRepName`
- `src/server/gkill/dao/reps/find_word_match_skip_body_test.go` の `TestIDFWordSearchReadsBodyFromFileRep`
- `src/server/gkill/usecase/source_conventions_scan_test.go` の `TestIDFTargetRepNameColumnDoesNotUseRecordRepName`
