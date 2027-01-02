# ADR-0131: 全タグの読み取りは要る列だけにし、記録に付ける打刻は期間に重なるものだけを読む

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-22 |
| Sources | `.claude/skills/gkill-go-backend/SKILL.md`「全部のタグを読む処理は要る列だけを読み、記録に付ける打刻は期間に重なるものだけを読む:」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/reps/tag_ref.go` / `src/server/gkill/dao/reps/time_is_overlap.go` |

## Context

返す記録に関係の無いものを読んでいる処理が2つ残っていた。

- **全部のタグを読む処理。** 「タグなし」を含む検索、名前の合計が 32 個（`maxTagNamesForSQLFilter`。コード由来）を超える検索、
  タグ名の一覧は、毎回すべてのタグを読む。使うのは ID・付け先・名前・更新時刻・削除の5列だけなのに、
  15 列の `reps.Tag` を行数ぶん作っていて、その時間とメモリがほとんどを占めていた。
- **記録に「その時刻に動いていた打刻」を付ける処理。** MCP の記録取得と関連する記録は、毎回、全期間の打刻を開始と終了の
  2行ずつ読んでいた。使うのは、返す記録の時刻に重なる打刻だけで、終了の行は ID ごとのまとめで捨てていた。

## Decision

ADR-0117 と同じ方針で、**返す結果を1件も変えずに、読む量だけを減らす。**

1. **全部のタグを読む処理は `TagRef`（5列）で読む**（`tag_ref.go` の `FindLatestTagRefs`）。
   キャッシュ rep だけが任意インタフェース `latestTagRefsFinder` を実装し、ほか（キャッシュを使わない設定・プラグイン）は
   今までの関数で読んで変換する。`TagRepository` は変えない。
   - **WHERE と `ORDER BY` は `FindTags` と同じままにする。** 更新時刻は秒までなので、同じ秒に2つのバージョンがあると両方が返り、
     受け取る側は先に来たほうを残す。並びが変わると、選ばれる名前が変わる。
   - キャッシュを使わない rep では `FindTags` と `GetAllTags` の並びが違うので、検索は `FindTags`、タグ名の一覧は `GetAllTags` のまま読む。
   - 削除済みのバージョンも返し、rep をまたいで最新版を決めてから除外する（今までどおり）。
2. **記録に付ける打刻は、返す記録の時刻の最小から最大までに重なるものだけを読む**
   （`time_is_overlap.go` の `TimeIsRepositories.FindLatestTimeIsOverlapping`）。
   キャッシュ rep だけが SQL で絞り、ほかは全部読んで Go で絞る。終了の行は読まない。
   - SQL は「どれかのバージョンが期間に重なる ID」の最新版を返す。期間の外のものも混ざるので、最後に Go で判定する。
     1件ずつの判定（`timeIsCoversMoment`）と削除済みの除外（`livePlayingTimeIsCandidates`）も、使う側に残す。
   - **絞って読んだ rep が返さなかった ID は、その rep へ ID で聞き直す。** 絞った rep は、期間の外にある新しいバージョンを返さない。
     プラグインの打刻を gkill 側で編集して期間の外へ動かすと、プラグインにある編集前の打刻だけが残ってしまう。
     聞き直すのは結果に残りそうな ID だけなので、普通は0件で、SQL は増えない。
   - 終了済みと未終了を `UNION ALL` で分ける。`OR` で1つの条件にすると開始時刻の索引が選ばれ、最近の期間で過去のほぼ全部の行を調べる。

## Rejected alternatives

- **タグの読み取り結果をメモリに持って使い回す** — 一番速いが、捨て忘れると追加したタグが見えなくなり、エラーも出ない。
  先に読む量を減らし、足りなければ別に考える。

- **タグの並べ替えを外し、Go で同じ行を選ぶ** — 確保の回数は同じで、時間の差も小さい。並びを `FindTags` とそろえておけば、
  同じ秒の2つのバージョンの選び方が今と同じだと言い切れる。

- **`TagRepository` / `TimeIsRepository` にメソッドを足す** — 実装は型ごとに5つ以上あり、速くなるのはキャッシュ rep だけ。
  足し忘れても結果が変わらない処理なので、実装した rep だけが使う任意インタフェースにした（`cacheRebuildCommitter` と同じ形）。

- **`FindQuery` に「期間に重なる打刻」の条件を足す** — 通信・保存・プラグインでも使う型なので、受け取る側の全部に影響する。

- **新しいバージョンがあるかを最新版アドレス表で見て除く** — 表に載るのが遅れたときや、プラグインのように載らない rep で、
  全部読んだときと結果が違いうる。ID で聞き直せば、全部読んだときと同じ行を比べることになる。

- **境目の 32 を動かす** — 2つの経路の大文字小文字の比べ方が違うので、結果が変わりうる（ADR-0103 の追記）。

## Consequences

- 使う列を増やすときは `TagRef` と SQL の両方に足す。絞り込みの後段へ渡る `reps.Tag` のうち、この経路で作ったものには、
  作成者などの欄が入っていない（`find_filter.go` の `tagFromRef`）。
- MCP の1ページに何年も離れた記録が混ざると、期間が広がり、打刻を絞る効果は小さくなる。その場合も終了の行は読まない。
- キャッシュを使わない設定（`--cache_in_memory=false`）では、タグの読み方は変わらない。打刻は終了の行を読まない分だけ減る。

## Evidence

合成データのベンチ（`tag_find_bench_test.go` の2万タグ、`cache_find_bench_test.go` の打刻。どちらもキャッシュ rep、`-benchtime 5x`）。
判断は確保の回数と量で行う（ADR-0801）。

| 読み方（ベンチ） | 時間 | 量 | 確保 |
|---|---|---|---|
| 全タグ・以前の `FindTags`（15列） | 360ms | 38.6MB | 580,076 |
| 全タグ・`FindLatestTagRefs`（5列） | 209ms | 12.0MB | 180,071 |
| 打刻・以前の読み方（全期間、開始と終了の2行ずつ） | 2.59s | 115MB | 1,220,272 |
| 打刻・最近の期間だけ | 2.7ms | 0.23MB | 3,068 |
| 打刻・途中の1時刻だけ | 88ms | 3.9KB | 71 |
| 打刻・全期間に重なる | 2.69s | 73.7MB | 601,677 |

途中の1時刻だけの読み取りは、確保は少ないが、索引の片側の行を調べる時間が残る。全期間に重なるときは、確保は半分になるが時間は変わらない。

- 開発用の検証環境（実データのコピー）で、同じ検索の一式（タグの絞り込み・MCP の記録取得・関連する記録）を変更の前後の exe に送り、結果はすべて一致した
  （同じ日時の記録どうしの並びは変更前から実行のたびに変わりうるので、中身は順序によらず、日時の列は順序つきで比べた）。時間は概数で:
  - MCP の1か月分・1000件の取得は3秒弱 → 1秒強、1年以上前の200件は1秒半 → 半秒ほど
  - タグ名の一覧は2秒弱 → 1秒ほど。「タグなし」や多くの名前での検索は1〜3割短い
  - 関連する記録は、ほかの処理が大半なので1割ほど。何年にも散らばる記録の取得は、ほとんど変わらない
- 判定を1つずつ外したコード（最後の期間判定・聞き直し・両端を含む比較・未終了の打刻・並び順・削除済みの除外・付け先のコピー・
  期間の最小と最大）では、どれも下のテストが失敗する。
  SQL の「最新版だけ」の条件は、外しても Go が最新版を選ぶので結果は変わらない（読む行を減らすだけ）。

## 追記（2027-01-01）

検索では、残った記録が少なければ全部のタグを読まず、その記録に付いたタグだけを付け先の索引で読む
（[ADR-0138](0138-narrow-tags-and-main-search-by-each-other.md)）。多いときと、打刻の条件があるときは、今までどおり全部を読む。

タグ名の一覧も、全部は読まず、名前ごとに1つ見つかるまでだけ読む（[ADR-0112](0112-tag-vocabulary-drops-dead-targets.md) の追記）。

## 追記（2027-01-02）

**検索条件の「状況」も、期間に重なる打刻を全部選ぶ。** `find_filter.go` の `findTimeIs` は、記録を絞る期間をそのまま打刻の検索にも渡していた。
打刻の検索（`FindTimeIs`）の期間は、始まりか終わりが期間に入るものだけを返すので、期間の前から後まで続く打刻と、
期間の前に始まってまだ終わっていない打刻が抜けた。「状況 X」ではその間の記録が出ず、「状況 X ではない」では、
除いたはずの記録と位置が残った（共有ページと HTML 出力では、相手に渡る）。

- 語（除外語を含む）があるときは、期間を渡さずに探す。無いときは全部の打刻が対象になるので、`FindLatestTimeIsOverlapping` で読む
- 期間は秒の単位で見る（`timeIsSearchPeriod`）。キャッシュの表の時刻は秒に切り捨ててあるので、始まりに1秒未満の端数があると、同じ秒に終わった打刻が外れる
- どちらも、**最新のバージョンを決めて削除済みを除いた後で**、期間に重ならない打刻を外す。先に外すと、期間の外へ動かした打刻の
  編集前のバージョンが残る
- `FindTimeIs` の期間の意味は変えない。打刻を記録として一覧に出すときは、始まりか終わりの時刻が期間に入る行だけを出すのが正しい
- **却下: 語の条件を `FindLatestTimeIsOverlapping` に足す** — 語の判定は SQL の生成（`GenerateFindSQLCommon`）にあり、2か所に書くと食い違う
- 合成データのベンチ（`BenchmarkCachedTimeIsStatusInPeriod`、2万打刻、過去の1日）では、少しの打刻に当たる語は 4ms → 13ms、
  語なしは 24ms → 28ms、除外語だけは 18ms → 144ms。除外語だけのときは、合う打刻がほぼ全部になるため。使う場面が少ないので、これ以上は減らしていない

## Related tests

- `src/server/gkill/api/find_filter_timeis_test.go`（`TestFindTimeIs_SelectsEveryTimeIsOverlappingPeriod`）
- `src/server/gkill/api/gkill_server_api/get_kyous_regressions_test.go`（`TestHandleGetKyous_TimeIsCoveringWholePeriod`）

- `src/server/gkill/dao/reps/tag_ref_test.go`
- `src/server/gkill/dao/reps/time_is_overlap_test.go`
- `src/server/gkill/api/find_filter_tag_ref_test.go`
- `src/server/gkill/api/gkill_server_api/attached_timeis_overlap_test.go`
- `src/server/gkill/dao/reps/tag_find_bench_test.go`（`BenchmarkTagReadAll`）
- `src/server/gkill/dao/reps/cache_find_bench_test.go`（`BenchmarkCachedTimeIsOverlapping`・`BenchmarkCachedTimeIsStatusInPeriod`）
