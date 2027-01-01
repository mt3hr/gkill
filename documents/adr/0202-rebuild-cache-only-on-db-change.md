# ADR-0202: キャッシュのフルリビルドは実DBが変わったときだけ

| | |
|---|---|
| Status | Accepted |
| Date | 2026-08-12 |
| Sources | `44b2be68` / `69e14f48` / `94bdb13b` / `.claude/skills/gkill-go-backend/SKILL.md`「キャッシュのフルリビルドは『実DBが変わったときだけ』」節 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/reps/local_rep_cache_copy.go` |

## Context

cached rep の `UpdateCache` は `DELETE FROM` ＋ 全行再INSERT である。変わっていない rep まで作り直すと、**共有の書き込みロックを保持したまま全種類の検索が止まる**。`UpdateCache` はデフォルト1分周期で回るので、これは常に影響する。

## Decision

再構築の抑止を `dbFileChangeDetector`（mtime ＋ サイズ）で行い、**基準を進めるのは再構築成功後の `CommitCacheRebuild` だけ**にする。

`--cache_reps_local=true` のときに挟まる `*_local_cached.go` も同じ約束を守る。**「コピーが要るか」の判定は必ず `os.Remove` より前に置く。**

## Rejected alternatives

- **毎回フルリビルドする（改修前）** — 共有ロックを保持するので全検索が止まる。実データで phase1 が数分。

- **判定の基準を「再構築を試みた時点」で進める** — 失敗した回を取りこぼす。失敗したのに基準だけ進むと、その変更は**次に別の変更が来るまで永久に反映されない**。

- **ローカルコピー層で `os.Remove` してから `os.Stat` で判定する（実際にそうなっていた）** — 消してから見るので**常に「要コピー」**になる。毎回GB級のコピーをし直したうえ、`LastUpdateCacheChanged()` が常に true を返して**抑止が丸ごと無効化**される。実データで phase1 が 1秒未満 → 数分（2026-08-12 修正）。順序を1つ間違えるだけで機能全体が無効になる形なので、共通ヘルパ `local_rep_cache_copy.go` にまとめた。

- **ReKyou / MiReKyou も変更検知に載せる** — **載せてはいけない。** この2つはターゲット解決のため**アドレス確定後にもう一度更新される**仕様で、mtime判定を入れると2回目が飛んで**ターゲット未解決の中身が残る**。コピーの省略だけなら可。

- **内容ハッシュで判定する** — repは実データでGB級。毎周期ハッシュを取ると抑止の意味がない。mtime ＋ サイズで実用上足りている（Takeout の ZIP のように mtime が動かないケースは別問題で、そちらは CRC32 を使う → ADR-0303）。

## Consequences

`LastUpdateCacheChanged()` の値は「本当に再構築したか」を表す。ここが常に true を返す実装を作ると、上位の抑止が全部無効になる（実際にそうなっていた）。

判定の順序（`os.Stat` → `os.Remove`）は**コードを読んでも「なぜこの順序なのか」が分からない**種類の制約なので、`local_rep_cache_copy.go` にコメントを置いてある。

## Evidence

- `--cache_reps_local=true` の本番構成で phase1 が **1秒未満 → 数分**（毎回GB級のコピー ＋ 抑止の無効化）。2026-08-12 に修正して1秒未満へ戻した

## 追記（2026-12-31）

上の Context の「`UpdateCache` はデフォルト1分周期で回る」は正しくない。1分ごと（`--cache_update_duration`）に行うのは、
更新の予約があるかの確認だけで、予約が無ければ何もしない。予約するのは、「更新を監視」（`IsWatchTargetForUpdateRep`）を
有効にした rep のファイルが変わったときだけで、監視はデフォルトで無効になっている。

- 監視を有効にした場合: その rep の DB ファイルが変わってから、最大1分後に `UpdateCache` が1回実行される
  （directory で見るのは `.gkill/gkill_id.db` だけで、フォルダへ置いたファイルは対象外。git_commit_log と gpslog は、有効にしても監視しない）
- デフォルトの場合: 自動では実行されない。実行されるのは rep の構築・読み直しと、「検索」の長押し（`update_cache` 付きの検索）・`/api/update_cache` のときだけ

決定は変わらない。手動の更新でも、変わっていない rep まで作り直せば、その間は全種類の検索が止まる。
Rejected alternatives の「毎周期ハッシュを取ると」は「更新のたびにハッシュを取ると」と読む。

## 追記（2027-01-01）

Rejected alternatives の「ReKyou / MiReKyou も変更検知に載せる」は、[ADR-0236](0236-reposts-use-the-same-change-detection.md) で採用に変えた。
却下した理由は、キャッシュに参照先を解決した後の行を入れていたことだった。今は解決する前の行を入れているので、当てはまらない。

DB が変わった回に行う「全行の入れ直し」は、[ADR-0237](0237-write-only-different-rows-to-cache.md) で、違う行だけを書く形に変えた。
「変わっていない rep は更新しない」という決定は、そのまま要る。違う行が1つも無くても、元の DB を全部読んで比べる時間がかかるためである。

## Related tests

- `src/server/gkill/dao/reps/db_file_change_detector_test.go`
- `src/server/gkill/dao/reps/local_rep_cache_granular_test.go`
- `src/server/gkill/dao/reps/idf_granular_cache_test.go`
- `src/server/gkill/dao/reps/re_kyou_granular_cache_test.go`
- `src/server/gkill/dao/reps/cache_table_test.go`
