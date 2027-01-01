# ADR-0236: リポストとリポストタスクのキャッシュも、DB が変わった回に1度だけ作り直す

| | |
|---|---|
| Status | Accepted |
| Date | 2027-01-01 |
| Sources | [ADR-0202](0202-rebuild-cache-only-on-db-change.md) / [ADR-0235](0235-collect-latest-data-addresses-only-from-changed-reps.md) / `.claude/skills/gkill-go-backend/SKILL.md`「キャッシュのフルリビルドは『実DBが変わったときだけ』」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/reps/gkill_repositories.go`（`UpdateCache`） / `src/server/gkill/dao/reps/re_kyou_repository_cached_sqlite3_impl.go` / `src/server/gkill/dao/reps/mi_re_kyou_repository_cached_sqlite3_impl.go` |

## Context

キャッシュ rep を作り直すのは DB ファイルが変わった回だけにしてある（ADR-0202）。ただしリポスト（ReKyou）とリポストタスク（MiReKyou）は例外で、
記録が1件も変わっていない更新でも、毎回2度ずつ全部を入れ直していた。

例外にしていたのは、リポストのキャッシュに「参照先を解決した後の行」を入れていたためだった。参照先が削除されているかどうかは、
ほかの rep の最新版アドレスで決まる。そのため、ほかの rep の更新が終わってアドレスが決まった後に、もう1度作り直す必要があった。

その後、どちらのキャッシュも「参照先を解決する前の行」（`GetReKyousAllLatest` / `GetMiReKyousAllLatest`。削除のバージョンも含む）を入れるように変わった。
解決した後の行を入れると、削除したリポストが、作り直すたびに削除前のバージョンに戻って見えたためである。
今は、参照先があるかどうかは読み出しのたびに確かめている。キャッシュの中身は自分の DB だけで決まるので、例外にする理由は無くなっていた。

## Decision

ADR-0202 の却下案の1つ「ReKyou / MiReKyou も変更検知に載せる」を、採用に変える。ADR-0202 のほかの決定はそのまま。

- **リポストとリポストタスクも、ほかの型と同じ変更検知（`dbFileChangeDetector`）を使う。** `--cache_reps_local=true` のローカルコピーの rep も同じ。
- **`UpdateCache` の最後にあった、2度目の更新をやめる。** キャッシュ rep は `Reps` に入っているので、ほかの型と一緒に1度だけ更新され、
  最新版アドレスも一緒に集められる（ADR-0235）。最新版アドレス表への書き込みも、1回の更新につき1回になる。
- ローカルコピーを更新できなかった回は、ほかの rep が変わってキャッシュが作り直されても、取り込み済みにしない（`CommitCacheRebuild` で何もしない）。

## Rejected alternatives

- **2度目の更新だけをやめ、毎回1度は作り直す** — 変更の無い更新でも、作り直すあいだ共有の書き込みロックを持ち、全種類の検索が待つ。
  作り直した rep は「中身が変わった」と数えるので、リポストの最新版アドレスの収集・表の全件読み・`ANALYZE` も毎回行うことになり、ADR-0235 の効果が減る。

- **参照先を解決した後の行をキャッシュに入れ、読み出しを速くする** — 参照先を消した・戻したことが、リポストの DB が変わるまで一覧に出ない。
  削除したリポストも、削除前のバージョンに戻って見える。

## Consequences

- **リポストのキャッシュに、ほかの rep の状態で変わる値を入れてはいけない。** 入れると、参照先だけが変わった回に古いまま残る。エラーは出ない。
- 変更の無い更新では、リポストも含めて、どのキャッシュも作り直さない。
- **同じ利用者の別の端末分を同じプロセスで開くと、リポストも、ほかの型と同じように、次の更新では元に戻らない。** キャッシュ表は利用者ごとに1つで、
  端末名を含まない。端末名を変えた後に、変える前に作った共有リンクを開くと、表の中身が前の端末名の rep の行に入れ替わる。
  以前はリポストとリポストタスクだけが次の更新で戻っていたが、今は、DB ファイルが変わるか rep を読み直すまで戻らない。
  起きるのは、端末ごとに登録した rep が違うときだけ。原因は表を共有していることで、全部の型に関わるので、この変更では直さない。

## Evidence

変更の無い `update_cache` の時間は [ADR-0235](0235-collect-latest-data-addresses-only-from-changed-reps.md) の Evidence にまとめて書いた。

テストでは、変更なし・参照先だけの変更の回にキャッシュを1度も作り直さないことと、リポストを足した・消した回に1度だけ作り直すことを、
入れ直した回数で確かめている。

## Related tests

- `src/server/gkill/dao/reps/re_kyou_granular_cache_test.go`（作り直した回数と、参照先を消した・戻した・リポストを足した・消した後の一覧）
- `src/server/gkill/dao/reps/local_rep_cache_granular_test.go`（ローカルコピーの rep の変更検知と、コピーを更新できなかった回）
