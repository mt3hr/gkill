# ADR-0203: 書き込み後のキャッシュ反映は要素数ではなく構築時に保存した CachedReps で判定する

| | |
|---|---|
| Status | Accepted |
| Date | 2026-08-12 |
| Sources | `5afbd408` / `.claude/skills/gkill-go-backend/SKILL.md`「`len(XxxReps) == 1` でキャッシュrepを判定してはいけない」節 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/gkill_dao_manager.go` |

## Context

書き込み後にメモリキャッシュrepへ反映する処理が `len(repositories.TagReps) == 1 && *gkill_options.CacheTagReps` という**要素数による代用判定**で守られていた。

これは「キャッシュONなら `XxxReps` はキャッシュrep1個に差し替えられている」という観察に基づく。ところが `GkillDAOManager` は、キャッシュrepで `XxxReps` を1個に差し替えた**あとに**プラグインの型別アダプタを append する（→ ADR-0302）。`provides` を持つプラグインが1つ入るだけで長さが2になり、判定が常に false になる。

読み取りはキャッシュrepしか見ず下層repへフォールバックしないため、**付けたタグが次の `UpdateCache` まで最大1分間見えなくなっていた**。

さらに悪いことに、その1分の間に PWA が古い応答をキャッシュし直すと、最新版アドレス表の `UpdatedTime` は前進しないぶん検索直前の `get_updated_datas_by_time` から**二度と通知されず、古い一覧がずっとキャッシュに残る**。「別のブラウザで付けたタグが、検索し直しても反映されない」の原因はこれで、PWA 側のキャッシュ削除機構そのものは正しく動いていた。

## Decision

個数判定を全廃し、**構築時に保存した `GkillRepositories.CachedReps`** を見る `repositories.WriteThroughXxxCache(ctx, ...)` に集約する（54箇所）。

## Rejected alternatives

- **アダプタの append を差し替えより前に移す** — 先に append すると型別アダプタが差し替えで消えるか、キャッシュrepと二重に登録されて**二重検索**になる。登録順は「`KCReps`→`Reps` コピーループより後」でなければならない別の理由がある（→ ADR-0302）。順序で辻褄を合わせると、両方の制約を同時に満たす順序が無くなる。

- **個数判定を `len(XxxReps) <= 2` のように緩める** — `provides` を持つプラグインの数だけ増えるので、次にプラグインが増えたときにまた正しく動かなくなる。しかも同じくエラーは出ない。

- **読み取り側で下層repへフォールバックする** — キャッシュの意味が無くなる（キャッシュに無い＝下層を見る、では毎回下層をスキャンする）。

- **書き込み後に `UpdateCache` を即座に回す** — `UpdateCache` は `DELETE` ＋ 全行再INSERT で共有ロックを保持する（→ ADR-0202）。タグを1つ付けるたびに全検索が止まる。

## Consequences

**`len(XxxReps) == 1` でキャッシュrepを判定してはいけない**、が規約として残った。再発は `usecase/write_through_cache_test.go` の `TestNoRepsCountCacheGuard` がソーススキャンで検出する。

反映を飛ばしたときの症状は2段階あり、**1段階目（最大1分見えない）は目立たないが、2段階目（PWAのキャッシュにずっと残る）は利用者が自力で回復できない**。すでにキャッシュに残った古い一覧は更新IDの再通知が来ないので個別削除では回収できず、ServiceWorker の `activate` で `gkill-post-kyou-cache` を丸ごと破棄する必要があった。

## Evidence

実測なし — 構造からの判断（`provides` を持つプラグインが1つでも入れば必ず破れる）。

症状は実機で再現している（「別のブラウザで付けたタグが、検索し直しても反映されない」）。Goテスト4ケースと Vitest 6ケースは、いずれも修正前の実装に戻すと失敗することを確認済み。

## 追記（2026-12-31）

上の「最大1分間見えなくなっていた」「最大1分見えない」は、監視を有効にした rep のファイルが変わった場合の時間になる。
監視はデフォルトで無効なので、デフォルトの設定では、反映を飛ばした記録は次に利用者がキャッシュを更新するまで見えない
（[ADR-0202](0202-rebuild-cache-only-on-db-change.md) の同じ日の追記）。放っておいても直らないぶん、書き込み後の反映は上に書いたより重要になる。

## Related tests

- `src/server/gkill/usecase/write_through_cache_test.go`（`TestNoRepsCountCacheGuard` を含む）
- `src/server/gkill/usecase/cached_rep_insert_alignment_test.go`
- `src/client/__tests__/unit/classes/delete-gkill-cache.test.ts`

## 追記（2026-12-31）

反映を書き込み直後に行っても、`UpdateCache` が作り直している途中だと消えることがあった。キャッシュ rep の `UpdateCache` は「元の DB を全件読む（ロックの外）→ ロックを取る → 全行を消して読んだ行を入れる」の順に進むので、読み終わってから入れ直すまでに `AddXxxInfo` が足した行は、読んだ行に入っていない。次の更新まで追加した記録が一覧に出ず、消した記録は戻って見える。エラーは出ない。

作り直しているあいだに足された行を覚えておき、入れ直しに足すようにした（`src/server/gkill/dao/reps/write_through_during_rebuild.go`。12種類のキャッシュ rep で共通）。ID と更新時刻（秒）が同じ行は、覚えた側を1行だけ残す。

採らなかった案:

- **ロックを先に取ってから元の DB を読む** — 読むあいだ、共有のロックを待つ全種類の検索が止まる（ADR-0202 で避けたことと同じ）。
- **読み始めの rowid の最大値を覚えて、それより後の行を残す** — キャッシュ表の行には「どの読み取りに間に合ったか」が無く、元の DB の読み取りに間に合った行が2行になる。
- **入れ直しが終わってから、もう一度作り直す** — 1件の保存のたびに全行の入れ直しが2回になる。

同じ理由で、`GkillRepositories.UpdateCache` が集めたアドレスは、集めているあいだに保存された新しいバージョンのアドレスを上書きしない。

- `src/server/gkill/dao/reps/write_through_during_rebuild_test.go`

## 追記（2027-01-01）

[ADR-0237](0237-write-only-different-rows-to-cache.md) で、更新が違う行だけを書くようになった。作り直しのあいだに足された行があるときは、
違う行だけを書くのをやめて、上の方法（全行の入れ直しに足す）で書く。

先にロックを取っていた IDF も、比べるあいだはロックを取らなくなり、この方法を使うキャッシュ rep は13種類になった。全行を入れ直す回だけは、今までどおりロックを持ったまま元の DB を読み直す
（件数が多く、全部の行をメモリに持てないため）。元の DB のローカルコピーを読む設定（`--cache_reps_local=true`）では、読み直してもコピーの後に保存された
行が入っていないので、覚えておいた行のうち、読み直した中に無いものを足す。
