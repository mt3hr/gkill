# ADR-0228: IDF だけの CLI では、構築時の UpdateCache を実行しない

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-14 |
| Sources | [ADR-0307](0307-skip-plugin-discovery-when-only-idf-is-needed.md) / `.claude/skills/gkill-cli-ops/SKILL.md`「`LoadIDFRepOnly` のときは、構築の最後の UpdateCache も実行しない。」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/gkill_dao_manager.go`（`GetRepositories`） |

## Context

`generate_thumb_cache` / `generate_video_cache` / `clear_cache` は `gkill_options.LoadIDFRepOnly` を立て、IDF の rep だけを組み立てる。
[ADR-0307](0307-skip-plugin-discovery-when-only-idf-is-needed.md) でプラグインの探索は外したが、`GetRepositories` の最後の
`repositories.UpdateCache` は残っていた。その中身は2つある。

- 自動 IDF が有効な rep で、取り込み対象のフォルダを `filepath.WalkDir` で全部たどり、索引に無いファイルをID を発行する
- メモリ上の IDF キャッシュを全件作り直す（新しいプロセスなので毎回まるごと）

ところがこの3つのサブコマンドは、`UnWrapTyped()` で leaf の索引 DB を直接読む（一括生成の対象一覧は `SELECT DISTINCT TARGET_FILE FROM IDF`）。
メモリ上のキャッシュは1度も読まない。スキャンのほうも、同期スクリプトは一括生成の直前に起動中サーバの `update_cache` を呼んでいて、
同じスキャンがもう済んでいる。外付けストレージの rep では、この使われないスキャンと作り直しを、サムネイルと動画の2回の実行のたびに払っていた。

## Decision

`LoadIDFRepOnly` が有効なときは、`GetRepositories` の最後の `UpdateCache` を実行しない。
索引を新しくするのは起動中サーバの `update_cache` の役割とし、一括生成はその時点の索引に載っているファイルを対象にする。

## Rejected alternatives

- **実行し続ける（現状維持）** — 使わないキャッシュを毎回作り直し、直前に済んだスキャンをもう一度する。
  加えて、CLI とサーバが同じ `gkill_id.db` へ別々に IDF をかけると、ファイル名が DUID でないファイルは両方が別の ID を発行しうる
  （IDF は「索引に無いものを足す」で、2つのプロセスの間で排他していない）。
- **IDF のスキャンだけ残し、キャッシュの作り直しだけ飛ばす** — 時間の大半は外付けストレージのスキャンなので、効果が小さい。
  ID が二重に発行される危険もそのまま残る。
- **サブコマンドごとに「UpdateCache を飛ばす」フラグを設ける** — `LoadIDFRepOnly` と同じ意図に2つ目のフラグを設けることになり、
  片方だけ立て忘れる余地を作る（ADR-0307 と同じ理由）。

## Consequences

- **一括生成は索引を新しくしない。** まだ索引に入っていないファイルは、次の `update_cache` の後に対象になる。
  画面から開けば、そのときにサムネイルと互換動画が作られる。同期スクリプトでは `update_cache` を一括生成より前に置く
  （この PC の同期スクリプトと Termux の同期は、どれもすでにそうなっている）。
- `LoadIDFRepOnly` の CLI では、メモリ上の IDF キャッシュ rep は空のまま。この経路でキャッシュ rep を通して読む処理を書くと、0件になる。
  今の3つのサブコマンドは leaf を直接読むので影響しない。
- 最新版アドレス表の保存も `UpdateCache` の中にあるので、この経路では実行されない。IDF だけで組み立てた不完全な表を書かなくなるので、むしろ安全な向き。

## Evidence

実測は無い。コードを読んで、一括生成の各処理（`collectDerivedCacheTargets` → `findTargetFilesForDerivedCache` →
`eachExistingTargetFile`）がメモリ上のキャッシュを通らないこと、`UpdateCache` の IDF の処理が `filepath.WalkDir` で
取り込み対象のフォルダ全体をたどることを確かめた。

## Related tests

- `src/server/gkill/dao/gkill_dao_manager_load_idf_rep_only_test.go`
