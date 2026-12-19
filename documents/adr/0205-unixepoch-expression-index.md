# ADR-0205: 時刻列は unixepoch の式インデックスで引く

| | |
|---|---|
| Status | Accepted |
| Date | 2026-08-04 |
| Sources | `e5d294d4` / `306f4288` / `43aed843` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/sqlite3impl/sqlite3impl_util.go` |

## Context

`WHERE` と `ORDER BY` が `datetime(列, 'localtime')` で**列を関数に通しており**、どんな索引を足しても `SEARCH` にならず毎回全件スキャン＋一時ソートになっていた。

## Decision

比較と整列を `unixepoch(列)` に統一し、各テーブルに `CREATE INDEX ... (unixepoch(列) DESC)` を作る。比較の両辺に同じ変換をかけるので順序関係は変わらない。

索引が使われていることを **`EXPLAIN QUERY PLAN` に `SEARCH` が出ること**として回帰テストで固定する。

## Rejected alternatives

- **`datetime()` を外して単純な文字列比較にする** — **誤り。** 実データの `RELATED_TIME` は**オフセットが混在している**（TAG は `+00:00` が数千行 / `+09:00` が数百行）。文字列順は時系列にならない。

- **`datetime(列, 'localtime')` のまま索引を工夫する** — `'localtime'` は**いつも同じ結果になるとは限らない**（プロセスのタイムゾーンに依存する）なので、SQLite は式インデックスに使わせない。仕様上どうやっても索引は使われない。

- **時刻を整数列として別に持つ** — キャッシュ側では実際にそうしている（`_UNIX` 整数列）。実データDB側は端末の間でコピーして使う `.db` のスキーマを変えることになるので採らない。なおキャッシュ側にも、**先頭が時刻列の索引**を追加した（既存の `(ID, RELATED_TIME_UNIX, UPDATE_TIME_UNIX)` は ID が先頭で、範囲にも並び替えにも使えない）。

## Consequences

**生成SQLと索引の式は完全に一致していないと、エラーを出さずに全件スキャンに戻る。** これがこの決定のいちばん危険なところで、だから `EXPLAIN QUERY PLAN` の検査をテストにしてある。

時刻列まわりのSQLを触るときは、`SEARCH` が消えていないかを必ず見ること。

## Evidence

- 実測（TAG 数千行、1か月範囲）: **数ms → 1ms未満**。`SCAN + TEMP B-TREE` から `SEARCH` のみへ
- オフセット混在の実データ: TAG の `RELATED_TIME` は `+00:00` と `+09:00` が混在（前者が大半）

## Related tests

- `src/server/gkill/dao/sqlite3impl/unixepoch_index_test.go`
- `src/server/gkill/dao/sqlite3impl/index_usage_test.go`
- `src/server/gkill/dao/sqlite3impl/latest_data_index_test.go`
- `src/server/gkill/dao/sqlite3impl/timeis_range_index_test.go`
