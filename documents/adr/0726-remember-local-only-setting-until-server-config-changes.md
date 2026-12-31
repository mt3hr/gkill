# ADR-0726: 「ローカルアクセスのみ許可」の値は、サーバ設定の DB が変わるまで覚えて使い回す

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-31 |
| Sources | `.claude/skills/gkill-go-backend/SKILL.md`「認証の結果は DB が変わるまで覚えて使い回す」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/gkill_server_api/local_only_access_cache.go` / `src/server/gkill/dao/server_config_write_generation.go` / `src/server/gkill/api/gkill_server_api/filter_local_only.go` |

## Context

`filterLocalOnly` は、画像1枚・API 1本ごとに「ローカルアクセスのみ許可」の値を `server_config.db` から読んでいた。
設定は項目ごとに1行の表なので、1回の読み取りで全項目を組み立てる SQL が実行される。
件数の多い集計ビューや画像の一覧では、この読み取りが要求の数だけ積み重なる。

この値は、このプロセスの外からも変わる。同じホームを使う別の gkill_server の設定画面での保存、バックアップからの
`server_config.db` の復元、SQLite のツールでの直接の編集などである。覚えた値を使い続けると、「ローカルのみ」に変えたのに
外からの要求を通し続ける。

## Decision

ADR-0718 の認証と同じ決め方で、値を覚えて使い回す。次の3つを全部満たすときだけ、覚えた値を使う。

1. このプロセスの書き込みの世代が、覚えたときと同じ。`NewGkillDAOManager` が ServerConfigDAO を包み、
   書き込みが返ったあとで世代を進める。
2. `server_config.db` があり、更新時刻とサイズが覚えたときと同じ（このプロセスの外からの変更を見分ける）。
3. 覚えてから 30 秒以内（更新時刻の粒度が粗いファイルシステムへの備え。`localOnlyAccessCacheMaxAge`、仕様値）。

世代とファイルの状態は DB を読む**前**に取る。覚えるのは真偽値だけにする。設定には通知用の秘密鍵も入っているので、
設定全体は持たない。読めなかったときは何も覚えず、今までどおり要求を断る。

## Rejected alternatives

- **起動してから1回だけ読む（`sync.Once`）** — 端末名（`GetDevice`）と同じ形で最も軽いが、別のプロセスの変更が
  再起動まで効かない。端末名と違い、外からの要求を通すかどうかを決める値なので採らない。
- **期限（例: 30 秒）だけで捨てる** — 「ローカルのみ」に変えた直後の要求が、最大 30 秒通る。
- **サーバ設定全体を覚える** — ほかの項目を読む処理も速くなるが、秘密鍵をメモリに残し続けることになる。
  要求ごとに読んでいるのはこの値だけなので、覚える範囲を広げない。
- **読めなかった結果も覚える** — 一時的に読めなかっただけで、期限まで全部の要求を断り続ける。

## Consequences

- 2回目以降の要求は、DB を読まずにファイルの状態を1つ確かめるだけになる。
- ServerConfigDAO に書き込みのメソッドを足したら、包みにも足す。忘れてもコンパイルは通り、変更を見分ける手段が
  ファイルの状態だけになる。更新時刻もサイズも同じだったときは、「ローカルのみ」に変えた後も外からの要求を
  最長 30 秒通す。`server_config_write_generation_test.go` がインタフェースのメソッドを全部呼んで確かめる。
- このプロセスの外からの変更は、世代では見分けられない。更新時刻の粒度が粗いファイルシステムで、値を覚える前と後の
  書き込みが同じ更新時刻・同じサイズになると、最長 30 秒は前の値で判定する。期限を延ばすと、この時間もそのまま延びる。

## Evidence

`local_only_access_cache_test.go` の `TestLocalOnlyAccessCache_FewerAllocsThanReading` で、判定1回あたりの確保は
毎回 DB を読むと 82 回、覚えた値を使うと 2 回だった（テストの値）。

## Related tests

- `src/server/gkill/api/gkill_server_api/local_only_access_cache_test.go`
- `src/server/gkill/dao/server_config_write_generation_test.go`
