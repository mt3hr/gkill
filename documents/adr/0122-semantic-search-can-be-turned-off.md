# ADR-0122: 意味検索は、サーバ設定と起動オプションで使わないようにできる

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-19 |
| Sources | [ADR-0118](0118-semantic-search-runs-in-process.md) / [ADR-0120](0120-semantic-search-threshold-and-visibility.md) / [ADR-1007](1007-daily-task-prepares-semantic-cache.md) / `.claude/skills/gkill-go-backend/SKILL.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/semantic_search/enabled.go`（判定）/ `src/server/gkill/dao/server_config/server_config.go`（`DisableSemantic`）/ `src/server/gkill/main/common/generate_semantic_cache.go` / `src/client/pages/views/server-config-view.vue` |

## Context

意味検索は、モデルが置いてあれば必ず有効だった。メモリの少ない端末や、意味検索を使わない人が止めるには、モデルを消すしかなかった。

## Decision

- サーバ設定に `disable_semantic` を足し、設定画面で変えられるようにする。起動オプション `--disable_semantic` があれば、サーバ設定より優先し、画面では変更できない表示にする
- 判定は `semantic_search.IsEnabled` の1か所。検索・データの作成用 API・画面へ「使える」と伝える所の全部がここを通る
- 使わない設定のときは、モデルもベクトルも読まない。動いている途中で変えたときは、読み込んでいたものを解放する。**作ったデータは消さない**（戻せばそのまま使える）
- 意味で探す条件が来たら、0 件と状態 `disabled`（MCP）・警告 `MSG000101`（Web）を返す。キーワード検索の結果に置き換えない
- データの作成用 API は `ERR000476`（409）で断る。`generate_semantic_cache` はそれを失敗にせず、理由を1行出して終わる

## Rejected alternatives

- **「使う」（`enable_semantic`）で持つ** — この項目を知らない既存の DB・古い画面からの保存・初回起動では値が無く、false と読まれて、使っていた人の意味検索が気づかないうちに止まる。「使わない」で持てば、値が無いときは今までどおり使える
- **状態を `model_unavailable` にまとめる** — AI が「モデルを入れてください」と案内してしまう。入れても直らない
- **使わない設定にしたらデータも消す** — 作るのに長い時間がかかる。消したい人には `clear_cache semantic` がある
- **毎日のタスクを失敗にする** — 意図して止めている人の画面に、毎日失敗が出る

## Consequences

サーバだけに `--disable_semantic` を付けたとき、`generate_semantic_cache` は設定を読むだけでは分からず、モデルを読み込んだ後に API の応答で気づく。計算はしない。

## Evidence

実測なし — 性能や精度の判断ではなく、止める手段を足しただけなので、動きは下のテストで確かめている。

## Related tests

- `src/server/gkill/api/gkill_server_api/semantic_search_test.go` — どちらの方法でも探さずに理由を返すこと、戻せばそのまま探せること、サーバの作り直しで設定が反映されること
- `src/server/gkill/dao/server_config/server_config_dao_sqlite3_impl_test.go` — 保存と、行が無い DB で「使う」になること
- `src/server/gkill/main/common/generate_semantic_cache_test.go` — 途中で使わない設定に変わっても失敗にならないこと
- `src/client/__tests__/unit/composables/server-config-view.test.ts` — 設定の複製と適用で値が消えないこと
