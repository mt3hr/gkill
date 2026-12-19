# ADR-0107: ReKyou / MiReKyou のターゲット解決はリクエスト単位でメモ化する

| | |
|---|---|
| Status | Accepted |
| Date | 2026-08-04 |
| Sources | `ce9578b6` / `f80ff665` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/reps/target_resolution_memo.go` |

## Context

ReKyou も MiReKyou もタイトルを持たないので、ワード検索を**ターゲット Kyou を持つ実データrepへ委譲する**。この委譲が入れ子になっていて、デフォルト構成の1検索で

```
ReKyou   → 実データrep + MiReKyou  （MiReKyou はさらに実データrepへ）
MiReKyou → 実データrep
```

と、**まったく同じ query で実データrepを3回スキャンしていた**。委譲先には query がそのまま渡っているので3回とも結果は同一。

## Decision

リクエスト単位のメモを `context` に載せ、同じ query・同じrep集合の解決を1回にまとめる。ReKyou の委譲先は「実データrep + MiReKyou」なので、実データrepぶんは MiReKyou 側と共有し、MiReKyou ぶんだけ追加で引く。

メモが無い経路（repの直接呼び出し・単体テスト）は今までどおり自前で解決する。

> 実データrepぶんの共有は [ADR-0115](0115-narrow-repost-word-delegation-to-target-ids.md) でやめた（実データrepへの委譲を
> 参照先IDに絞って引くようになり、共有する同じ条件が無くなった）。MiReKyou ぶんのメモは今も使われている。

## Rejected alternatives

- **委譲クエリを1つにそろえる** — **結果が変わる。** 委譲先の絞り込み（カレンダー・IDs・期間）が適用されなくなる。例: 今日作った、2020年の Kmemo を指す ReKyou が、カレンダー範囲＝今日の検索から外れるようになる。速さのために結果を変えることになるので採らない。

- **委譲そのものをやめて、ReKyou 側にターゲットのタイトルをコピーして持つ** — 追記専用DAO（→ ADR-0201）では、ターゲットが更新されても ReKyou のバージョンは増えないので、コピーした値が古いまま残る。ターゲットの本文を編集したら参照側の検索結果も変わってほしい、が要件。

- **メモをプロセス全体のキャッシュにする** — 追記専用なのでデータは増え続け、無効化の条件が「どのrepのどのIDが更新されたか」に依存する。1リクエストの中でだけ同一性が保証されればこの問題は解けるので、リクエスト単位に閉じる。

## Consequences

最新版アドレスも共有キャッシュから引くようにした。`find_filter` が検索の最初で `RefreshLatestDataRepositoryAddresses` を呼んで `GkillRepositories` に載せているのに、ReKyou / MiReKyou はそれを使わず `GetAllLatestDataRepositoryAddresses` で全件を map にコピーし直していた。検索経路以外から呼ばれたときのために `EnsureLatestDataRepositoryAddresses`（未取得なら読み込む）を通す。

メモは**リクエストの中だけで使う**。`context` から取れなければ自前で解決する経路を残しておくこと（repの直接呼び出しと単体テストがそこを通る）。

## Evidence

- デフォルト構成の1検索で、同一 query による実データrepのスキャンが **3回 → 1回**

## Related tests

- `src/server/gkill/dao/reps/re_kyou_repository_sqlite3_impl_test.go`
- `src/server/gkill/dao/reps/mi_re_kyou_repository_sqlite3_impl_test.go`
- `src/server/gkill/dao/reps/gkill_repositories_test.go`
