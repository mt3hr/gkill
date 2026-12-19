# ADR-0207: URLog のサムネイルはインメモリキャッシュに載せない

| | |
|---|---|
| Status | Accepted |
| Date | 2026-08-04 |
| Sources | `688bf0e0` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/reps/ur_log_repository_cached_sqlite3_impl.go` |

## Context

URLog の `THUMBNAIL_IMAGE` は base64 で **1行あたり平均数百KB・最大10MB**あり、実データ数百行の合計が **数十MB** ある。これがキャッシュ表に入っていたため、`--cache_in_memory`（デフォルト true）でそのままメモリに常駐していた。

## Decision

キャッシュ表から `THUMBNAIL_IMAGE` 列を外す。`UpdateCache` が下層repを読む段階でも除外する（除外しないと全件を `[]URLog` に載せる時点で Go のヒープに数十MBが乗る）。

サムネイルが要る経路は扱いを分ける。

- `GetURLog` / `GetURLogHistories`（URLogカード表示ごとに呼ばれる）… キャッシュから引いたうえで、**`REP_NAME` からそのバージョンを持つrepを特定してそこだけ読み直す**
- `FindURLog`（共有ページのみ。頻度が低い）… サムネイル要求時は下層repへ委譲する
- `FindKyous` / `GetKyou` / `GetKyouHistories` … 無変更（Kyou はメタデータのみでサムネイルを触らない）

## Rejected alternatives

- **集約（`u.urlogRep`）へ丸ごと委譲する** — 配下rep数ぶんのクエリが実行される。実データ十数repで**カード1枚あたり十数ms**。そのバージョンを持つrepだけなら1ms前後。

- **丸ごと委譲する（もう1つの理由）** — cached の `AddURLogInfo` は**キャッシュにしか書かない**（本番では `handle_commit_tx` がディスクとキャッシュの両方に書いて辻褄を合わせている）。委譲すると**キャッシュにしか無い行が引けなくなる**。

- **`FAVICON_IMAGE` も一緒に外す** — 対象外にした。合計1MB未満・平均1KB未満しかなく、外す意味がないうえ経路が増える。

- **サムネイルを別テーブルへ切り出す** — 実データDB側のスキーマ変更になる（端末の間でコピーして使う `.db`）。キャッシュ表から外すだけで目的を達する。

## Consequences

フラグ名を `ExcludeBinaryData` から **`ExcludeURLogThumbnailImage`** に変えた。意味をサムネイル限定にして、「バイナリ全般を外す」と読み違えて favicon まで外されるのを防ぐ。

「キャッシュから引いて、必要な列だけ、そのバージョンを持つrepから読み直す」という形が1つ増えた。そのrepの特定に `REP_NAME` を使うので、`REP_NAME` の意味（→ ADR-0101）に依存している。

## Evidence

- 本番相当（数百行×数百KB）で実測: キャッシュDB **数十MB相当 → 1MB未満**
- 集約への丸ごとの委譲: 実データ十数repでカード1枚あたり十数ms / そのバージョンを持つrepだけなら1ms前後
- `FAVICON_IMAGE` は合計1MB未満・平均1KB未満

## Related tests

- `src/server/gkill/dao/reps/cache_find_bench_test.go`
