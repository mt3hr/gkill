# ADR-0129: ワード検索の LIKE に LOWER() を付けない

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-21 |
| Sources | `src/server/gkill/dao/sqlite3impl/sqlite3impl_util.go` の `GenerateFindSQLCommon` / [ADR-0114](0114-word-filter-id-prefix-needs-seven-chars.md)（ID の前方一致） / [ADR-0801](0801-perf-judge-by-allocs-not-ns-op.md)（性能の判断の基準） |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `GenerateFindSQLCommon` の `lower` のコメント |

## Context

ワード検索の SQL は、大文字と小文字を区別しないために `LOWER(列) LIKE LOWER(?)` を出していた。
`LOWER()` は行ごとに列の文字列をコピーして小文字にするので、本文の長い kmemo などでは、
検索の時間の多くがこのコピーに使われていた（全文検索 FTS5 の試作で、クエリの部分ごとの時間を測って分かった）。

一方で、SQLite の `LIKE` はもともと ASCII の大文字と小文字を区別しない。`LOWER()` も、ICU の入っていない SQLite
（gkill が使う modernc.org/sqlite）では ASCII だけを小文字にする。どちらも ASCII 以外の文字（全角の英字・アクセント付きの文字・
ギリシャ文字など）はそのまま比べる。

## Decision

- ワード検索の `LIKE` には `LOWER()` を付けない。肯定語は `列 LIKE ? ESCAPE '\'`、ID の前方一致は `ID LIKE ? ESCAPE '\'`、
  除外語は `IFNULL(列,'') NOT LIKE ? ESCAPE '\'` にする。
- 完全一致（`findWordUseLike=false`。`=`・`<>`）は大小を区別する演算子なので、今までどおり `LOWER()` を付ける。
- `PRAGMA case_sensitive_like` は使わない（使うと `LIKE` が大小を区別するようになり、検索の結果が変わる）。

## Rejected alternatives

- **`LOWER()` を残し、式の索引（`LOWER(CONTENT)`）を張る** — `LIKE '%語%'` は前後にワイルドカードがあるので索引を使えず、計算が減らない。
- **`COLLATE NOCASE` の列にする** — `LIKE` の大小の扱いは照合順序では変わらない。キャッシュ表の定義を変える意味が無い。

## Consequences

- 一致する行は変わらない。`dao/sqlite3impl/like_without_lower_test.go` が、全角・アクセント付きの文字・合字・ギリシャ文字・
  `%`・`_`・`\`・改行・数値の列・NULL について、2つの形が同じ行に一致することを総当たりで確かめる。
  ICU 入りの SQLite に替える、`case_sensitive_like` を設定する、のどちらかで前提が崩れると、このテストが失敗する
  （`case_sensitive_like` を ON にすると食い違いを見つけることを確かめた）。
- 1件も一致しない語で全行を読む検索が、およそ 3 割短くなる（2万行のベンチで、同じプロセスで交互に流した時間の比が約 0.7。ベンチの値）。
  Go 側の確保の回数は変わらない（計算は SQLite の中なので allocs/op には出ない）。
- Go 側の判定（`find_word`）は変えていない。SQL と Go の規則は今までどおりそろっている。

## Evidence

`BenchmarkLikeWithoutLower`（`dao/sqlite3impl/like_without_lower_test.go`）の `plain/lower` が約 0.7（ベンチの値）。
ns/op ではなく、同じプロセスで交互に流した時間の比で見ている（ADR-0801 の追記）。

## Related tests

- `src/server/gkill/dao/sqlite3impl/like_without_lower_test.go`
- `src/server/gkill/dao/sqlite3impl/sqlite3impl_util_test.go`（SQL の形の期待値）
