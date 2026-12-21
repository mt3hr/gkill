# ADR-0230: 検索の行の読み出しで同じ値の文字列を1つにまとめ、後処理は入力の map をその場で書き換える

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-21 |
| Sources | `.claude/skills/gkill-go-backend/SKILL.md`「検索の行の読み出しと後処理で、作って捨てるメモリを減らす」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/reps/row_string_interner.go` / `src/server/gkill/api/find_filter.go`（`sortAndTrimKyousMap`・`replaceLatestKyouInfos`） |

## Context

検索は CPU の多くを GC に使っている（ADR-0801）。キャッシュ rep の行の読み出しと、SQL の外側の後処理に、まだ減らせるメモリが2つあった。

1. **作成・更新の欄と rep 名。** アプリ名・端末名・利用者・rep 名は、何万行あっても値の種類が少ない。
   それでも SQLite のドライバは行ごとに新しい文字列を作るので、同じ中身の文字列が行の数だけ検索結果に残っていた。
2. **後処理の map。** `sortAndTrimKyousMap` と `replaceLatestKyouInfos` は、それぞれ入力と同じ大きさの map を新しく作っていた。
   入力の map はその後使われないので、作り直す必要が無い。

## Decision

- キャッシュ rep の、件数の多い検索の行ループ（`Find*` と、全件を引く `GetReKyousAllLatest`・`GetAllTags`・`GetTagsByTagName`・
  `GetNotificationsBetweenNotificationTime`）で、読んだ直後に作成・更新の欄6つと rep 名を `rowStringInterner` に通し、
  先に出てきた同じ値の文字列へ差し替える。覚える値は 1024 種類まで。1件だけ引く Get 系と履歴には入れない。
- `sortAndTrimKyousMap` と `replaceLatestKyouInfos` は、新しい map を作らずに入力の map（`MatchKyousCurrent`）を書き換える。
  残さないキーは delete し、作り直したスライスは既にあるキーへ代入する（Go は range 中のこの2つを許す）。
  `filterTagsKyous` の OR 分岐（delete で削る）と同じ書き方で、`MatchKyousCurrent` は検索ごとに作り直した map なので、ほかから使われていない。

## Rejected alternatives

- **作成・更新の欄を `sql.RawBytes` で受ける** — 確保は減らない。今の Go 1.26 では、ドライバが `driver.Value` を作る時点で文字列の確保は済んでいる。
  そのうえ NULL がエラーにならず空文字になり、読み方が変わる。string で受けて差し替える形と効果は同じ。
  確保そのものを減らすには Go 1.27 の `driver.RowsColumnScanner`（modernc.org/sqlite が対応済み）が要る。go.mod を上げるときに見直す。
- **行ループの `ctx.Done()` の確認を 256 行に1回にする** — 見送った。select の default 分岐は確保を伴わず、
  変わるのは ns/op だけで、このマシンでは判断できない（ADR-0801）。
- **1件だけ引く Get 系にも入れる** — 損。行が1〜数行なので、map を作るぶん確保が増える。

## Consequences

- 文字列をまとめても **allocs/op・B/op は変わらない**（ドライバの確保は残る）。減るのは検索結果を持っているあいだのメモリで、
  GC の後の HeapAlloc の差（ベンチの `retained-B`）で測る。GC の後の値なので ns/op と違ってぶれず、判断に使える。
- 入れ忘れても結果は変わらずテストも失敗しないので、`row_string_interner_test.go` がソースを調べて、件数の多い検索には必ず入っていること、
  1件だけ引く関数には入っていないことを確かめる。
- 後処理のベンチは、入力を回ごとに `maps.Clone` して渡す（同じ入力を使い回すと、2回目から削られた後の map を測る）。
  並列のベンチはゴルーチンごとにコピーする。同じ map を同時に書き換えると Go のランタイムがプロセスを止める。
- 後処理の map を書き換える形は、`MatchKyousCurrent` を後で別の目的に使い回す処理を足すと成り立たなくなる。足すときはコピーを取る。

## Evidence

合成データのベンチ（`go test -run '^$' -bench ... -benchmem`）:

| ベンチ | 変更前 | 変更後 |
|---|---|---|
| `BenchmarkCachedKmemoFindKyousRetained`（2万行、結果を持っているあいだのメモリ） | 約 8.9MB | 約 6.7MB（約 25% 減） |
| `BenchmarkCachedKmemoFindKyous`（確保。ベンチの値） | 1 行あたり 20 回余り・十数 MB | 変わらず |
| `BenchmarkFindKyousPostPipeline`（20万ID） | 1,063 回・159.4MB | 292 回・140.5MB |
| `BenchmarkSortAndTrimKyousMap_SingleEntryBuckets` | 514 回・12.6MB | 1 回・48B |
| `BenchmarkReplaceLatestKyouInfos` | 515 回・12.6MB | 1 回・60B |

## Related tests

- `src/server/gkill/dao/reps/row_string_interner_test.go`（同じ値の文字列が1つにまとまる・値は変わらない・入れ忘れのソース検査）
- `src/server/gkill/dao/reps/cache_find_bench_test.go`（`BenchmarkCachedKmemoFindKyousRetained`）
- `src/server/gkill/api/find_filter_sort_trim_test.go`（`TestSortAndTrimKyousMap_InPlaceRemovesFilteredIDs`）
- `src/server/gkill/api/find_filter_test.go`・`find_filter_mi_test.go`（`replaceLatestKyouInfos` の結果）
- `src/server/gkill/api/find_filter_pipeline_bench_test.go`
