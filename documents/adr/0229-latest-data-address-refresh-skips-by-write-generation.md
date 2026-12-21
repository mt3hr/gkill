# ADR-0229: 最新版アドレス表の読み直しは、表への書き込みの世代が変わったときだけ行う

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-21 |
| Sources | `.claude/skills/gkill-go-backend/SKILL.md`「最新版アドレス表の読み直しは書き込みの世代で省く」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/reps/latest_data_address_generation.go` / `src/server/gkill/dao/reps/gkill_repositories.go`（`RefreshLatestDataRepositoryAddresses`） |

## Context

`find_filter.go` は検索のたびに先頭で `RefreshLatestDataRepositoryAddresses` を呼ぶ。この関数は排他ロックを取り、
前回の読み取り以降に更新された行を SQL で読んで、メモリ上の表へ足していた。

ところが表へ書く経路（usecase の追加・更新、commit_tx、UpdateCache の保存、アップロード、通知、ブックマークレット）は、
どれも DB へ書くのと同時に `SetLatestDataRepositoryAddress` でメモリ上の表も更新している。
書き込みが無いあいだの読み直しは毎回0行を返すだけで、それでも検索のたびに排他ロックで他の検索の読み取りを待たせ、
SQL を1回実行していた（同時に検索が来ると、ここで1本ずつ順に処理される）。

## Decision

表への書き込みの回数（世代）を数え、前回反映したときと同じ世代なら、ロックも SQL も省いて返る。

- `NewGkillRepositories` が、メモリ上のキャッシュ DB（`--cache_in_memory=true`）のときだけ DAO を
  `generationCountingLatestDataRepositoryAddressDAO` で包む。書き込み5種（1件・まとめて・1件削除・全削除・rep ごとの削除）が
  返ったあとで世代を進める。失敗しても進める（一部が書かれている可能性があり、余分な読み直しは害が無い）。
- 世代は利用者ごとにプロセス全体で1つ（`latestDataAddressWriteGenerations`）。同じ利用者のメモリ DB は `cache=shared` で
  `GkillRepositories` を作り直しても共有されるので、作り直した前後のインスタンスが同じ数を見る必要がある。
- `RefreshLatestDataRepositoryAddresses` は、ロックを取る前に世代を読み、読み直しが終わったらその世代を反映済みとして記録する。
  世代を読んだあとで終わった書き込みは世代を進めるので、次の呼び出しで読み直す。書き込みは「書いてから世代を進める」ので、
  読んだ世代に含まれる書き込みは必ず SQL から見える。
- あわせて、次回の差分の起点を「読み取りを始める前の時刻」にした。以前は読み終えた後の時刻で、読み取りの最中に書かれた行を
  次回の差分から外すことがあった（メモリ上の表には書き手が入れているので、実害は出ていなかった）。

## Rejected alternatives

- **読み直しをやめる（メモリ上の表だけを信じる）** — いまの書き手は全部メモリ上の表を更新しているが、
  DAO へだけ書く経路を将来足したときに、エラーも出ずに古いアドレスで検索するようになる。世代で数えれば、DAO へ書く限り漏れない。
- **ファイルの DB（`--cache_in_memory=false`）でも世代で省く** — ファイルの DB は別のプロセスが開ける。
  このプロセスの書き込みしか数えられないので、別のプロセスの書き込みを読み落とす可能性を否定できない。
  この構成では包まず、今までどおり検索のたびに読み直す。
- **読み取りロックで確かめてから排他ロックへ** — 世代は atomic で読めるので、確かめるだけならロックは要らない。

## Consequences

- 書き込みの無いあいだの検索は、この関数でロックも SQL も実行しない。
- DAO を別の型で包み直すと（テストの差し替えなど）世代を返せなくなり、毎回読み直す動きに戻る。結果は変わらない。
- 表へ書く新しい経路は、必ず `GkillRepositories.LatestDataRepositoryAddressDAO` を通すこと。DAO を別に作って書くと世代が進まず、
  メモリ上の表を更新し忘れたときに、次の書き込みまでその行が検索に反映されない。

## Evidence

ベンチ `BenchmarkRefreshLatestDataRepositoryAddresses_NoWrite`（`latest_data_address_generation_test.go`、合成データ 1000 行、並列）で、
書き込みの無いときの1回あたりが 31 allocs/op・約 1.9 KB/op から 0 allocs/op・0 B/op になった（ベンチの値）。

## Related tests

- `src/server/gkill/dao/reps/latest_data_address_generation_test.go`
