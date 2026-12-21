# ADR-0801: 性能判断は ns/op ではなく allocs/op・B/op・EXPLAIN QUERY PLAN で行う

| | |
|---|---|
| Status | Accepted |
| Date | 2026-08-18 |
| Sources | `43aed843` / `6665591a` / `5edfa431` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/find_filter_pipeline_bench_test.go` |

## Context

検索が重い理由を測ったところ、**CPUの約4割がGC**だった。SQLが遅いのではなく「1回の検索で作って捨てるオブジェクトが多すぎる」のが実体。

そして**このマシンは同じコードでも `ns/op` が倍近くぶれる**。速くなったつもりの変更が実際には遅くなっていた、という誤りが起こりうる状態だった。

## Decision

性能の判断基準を固定する。

- **`allocs/op` と `B/op`** で判断する（GCが支配的なので、確保を減らすことが速さに直結する）
- SQLは **`EXPLAIN QUERY PLAN`** で `SEARCH` になっていることを見る
- **`ns/op` は判断に使わない**

そして**否決した最適化を、否決した理由とともに記録に残す**。もっともらしい高速化案は繰り返し提案されるため。

## Rejected alternatives

実測して**否決した**手を残す。どれも「速くなりそう」に見えるが、測ると遅いか、結果の意味が変わる。

- **multi-row INSERT（`INSERT INTO ... VALUES (?,?),(?,?),...`）** — 単純なループより **17倍遅い**。バインド変数が増えるほど Prepare のコストが急に増える。

- **手書きの `MarshalJSON`** — 標準の `encoding/json` より **1.6倍遅い**。`json.Compact` 相当の再スキャンが入るため。

- **Mi の UNION を UNION ALL にする** — **不可。** TimeIs 4箇所・MiReKyou 2箇所は各 SELECT で `DATA_TYPE` リテラルが違うのでSELECT をまたぐ重複が原理的に出ず `UNION ALL` にできるが、**Mi では重複の除去に意味がある**（1行が、作成・更新・期限など複数の時刻の行として出ることがある）。まとめると結果が変わる。

- **取得列の絞り込み** — 効果が出なかった。行数ぶんの構造体確保が支配的で、列を減らしても確保の回数が変わらない。

- **`onlyLatestData` の相関サブクエリを JOIN へ書き換える** — 実測で**遅くなった**。

- **`ORDER BY` を残したまま後の処理で並べ直す** — 捨てられる `ORDER BY` は SQLite 側に一時ソートを作らせるだけなので外した（`6665591a`）。これは採用したほう。

## Consequences

効果があった方法は「確保を減らす」系に集中した。後の処理（`api/find_filter.go`）は20万IDで **329MB / 503,202確保 → 156MB / 1,062確保**。

- `sortAndTrimKyousMap` に `len==1` の高速路（121MB/401,045確保 → 12.6MB/514確保）
- `replaceLatestKyouInfos` は入力スライスを再利用（73MB/201,045確保 → 12.6MB/515確保）
- `AllTags`（`Tag` 構造体240B×全件）を48バイトの中間表現へ
- 結果ソートを32バイトのキー配列＋その場でのサイクル置換へ

**索引の追加はトレードオフを明記して採る。** TIMEIS キャッシュの `START_TIME_UNIX` / `END_TIME_UNIX` 索引は期間絞り込みを `SCAN` → `SEARCH` にする一方、playing 判定は逆に悪化する。期間絞り込みは検索のたび、playing は `show_attached_timeis` が true の画面だけなので採用した。

新しい最適化を提案するときは、この一覧に対して「なぜ今回は違うのか」を示すこと。

## Evidence

- 検索CPUの約4割がGC
- 後の処理: 20万IDで 329MB/503,202確保 → 156MB/1,062確保
- `BeginLatestDataRepositoryAddressRead()` 新設で並列ベンチ 3.44ms → 1.84ms
- multi-row INSERT は単純なループの **17倍遅い**、手書き `MarshalJSON` は標準の **1.6倍遅い**
- `ns/op` はこのマシンで倍近くぶれる

## 追記（2026-12-21）

GC の後の HeapAlloc の差（検索結果を持っているあいだのメモリ。ベンチでは `retained-B` として出す）も判断に使ってよい。
GC を実行してから測るので、ns/op と違って実行のたびにほぼ同じ値になる。
allocs/op・B/op が変わらず、持っているあいだのメモリだけが減る変更（同じ値の文字列を1つにまとめるなど）は、これで判断する（→ ADR-0230）。

計算が SQLite の中で起きる変更（SQL の式を変えるなど）は、allocs/op にも retained-B にも出ない。
これは、変更前と変更後の SQL を**同じプロセスで交互に**流し、それぞれの合計時間の比で判断してよい
（ベンチでは `b.ReportMetric` で比を出す）。マシンのぶれは両方に同じようにかかるので、別々に測った ns/op よりずっと安定する（→ ADR-0129）。

## Related tests

- `src/server/gkill/api/find_filter_pipeline_bench_test.go`
- `src/server/gkill/dao/sqlite3impl/bulk_insert_bench_test.go`
- `src/server/gkill/dao/reps/mi_find_kyous_parity_test.go`（Mi の UNION をまとめられないことを確かめる）
- `src/server/gkill/dao/reps/kyou_json_bench_test.go`
- `src/server/gkill/main/common/gkill_log/no_eager_sql_format_test.go`
- `src/server/gkill/api/sort_result_kyous_test.go`
