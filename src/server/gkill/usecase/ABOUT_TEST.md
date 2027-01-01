# usecase テスト仕様

## 概要

`gkill/usecase/` パッケージのテスト仕様。HTTP 非依存のビジネスロジック層（20ファイル）。

## テストファイル

| ファイル | 内容 |
|---|---|
| `write_through_cache_test.go` | 書き込み後のキャッシュrepへの反映（`WriteThroughXxxCache`）と、個数判定の再発防止 |
| `cached_rep_insert_alignment_test.go` | キャッシュ実装の `INSERT` の**列並びと引数の並びが一致している**こと。ずれてもコンパイルは通り、SQLもエラーにならず、値が隣の列へ入るだけなので気づかないうちに誤ったデータになる |
| `kyou_search_queue_test.go` | 重い検索を届いた順に1本ずつ始めること。軽い検索とほかの利用者は待たないこと、1本がほかを待たせる時間の上限、1本が待つ時間の合計の上限、メモリ上のキャッシュを使わない設定では待たないこと、上限を過ぎて次へ渡した検索が後で終わっても、実行中の検索の順番を空けないこと、中断・panic の後に次が始まること、軽い検索の見分け方。時刻は `testing/synctest` の仮の時計で確かめるので、PC の混み具合で結果が変わらない |
| `source_conventions_scan_test.go` | 規約のソーススキャン（下記） |

## テスト状態

ビジネスロジックそのものは
`gkill/api/gkill_server_api/gkill_server_api_test.go` のハンドラ統合テストを通して
実行されており、**HTTPレイヤ込みで実際の経路が通っている**。
このパッケージに置いてあるのは、そのやり方では捕まえられない4種類だけ。

## 規約のソーススキャン（`source_conventions_scan_test.go`）

製品コードを1行も実行しない、**ソースの書き方を確認するだけ**のテスト群。
どれも「外れても `go build` も `go vet` も通り、実行時にエラーも出ずに間違った結果を返す」
種類のズレで、ハンドラ統合テストでは再現できない。

| テスト | 確認している規約 | 破ったときの症状 |
|-------|----------------|----------------|
| `TestWriteThroughCacheErrorIsNotDiscarded` | キャッシュ反映のエラーを `_ =` で捨てない | 反映が失敗しても呼び出し元に何も伝わらず、次の `UpdateCache` まで古い応答が見える |
| `TestUsecaseAddUpdateGuardsWriteRepMissing` | `UsecaseContext` の `Add*` / `Update*`（25本）が本体で `writeRepMissingError(` を呼ぶ | 書き込み先 rep が nil のまま `AddXxxInfo` を呼んで nil ポインタ参照で panic し、利用者には「内部エラー」しか出ない |
| `TestPeriodOfTimeWeekOfDaysHasNilGuard` | `PeriodOfTimeWeekOfDays` を nil ガード無しで `len()` しない | nil が「7曜日ではない」と判定され、許可曜日が1つも立たず**全件消える** |
| `TestNoUnreachablePackages` | どこからも import されないパッケージを残さない | バイト単位の複製が2重管理され、片方だけテストが薄いまま放置される |
| `TestAggregateFindChunksIDs` | 集約リポジトリの Find 入口が `findChunkedByIDs` を通る | IDリストがSQLのバインド上限(32766)を超えたとき、**GkillError が立たないまま「HTTP 200・errors:null・0件」**で返る |
| `TestNoRepNameFilterInDaoReps` | `dao/reps` で `FindQuery.Reps` による絞り込みをしない | ReKyou / MiReKyou のワード委譲が利用者のクエリをそのまま `FindKyousSequential` へ渡すので、チェックしていないrepに参照先を持つリポストが**エラーも出ずに語句検索に当たらなくなる** |
| `TestCommitTxSetsRealRepNameBeforeWriteThrough` | `dao/reps/commit_tx.go` の共通関数 `commitTxAfterRows` が `setRepName` を `writeThrough` より前に呼び、13型すべてが `WriteThroughXxxCache` を渡してそこを通る | 一時リポジトリの合成名（`"KmemoTemp"` 等）がキャッシュへ入り、確定した記録が rep絞り込みから漏れて**一覧から丸ごと消える** |
| `TestCommitTxRestoresIDFTargetRepNameBeforeRealWrite` | IDF だけは `TargetRepName` を**実DBへ書く前に**（`writeStagedTxAtomically` より前で）戻す | leaf の `AddIDFKyouInfo` が `TARGET_REP_NAME` として保存するので、合成名が入るとファイルの場所が実データごと失われる。キャッシュではないので `UpdateCache` でも直らない |

> 13型・461メソッドのようにコピペで増える形は、**1つだけ抜けても他のテストは成功したまま通る**。
> 型ごとに振る舞いのテストを書くより、書き方をソースで確認するほうが確実で速い。

## `cached_rep_insert_alignment_test.go`

`*_repository_cached_sqlite3_impl.go` を `go/parser` で読み、`INSERT INTO ... (列, 列, ...)` の
列並びと、対応する `queryArgs []any{...}` の並びを比較する。
とくに `CreateUser` / `CreateDevice` / `CreateApp` / `UpdateUser` / `UpdateDevice` / `UpdateApp` の
6つは**どれも文字列で型が同じ**なので、入れ替わってもSQLは成功し、値だけが隣の列へ入る。
比較できた `INSERT` が10件を下回ったらパーサがずれたとみなして失敗させる（何も検証せずに成功するのを防ぐ）。

### `write_through_cache_test.go` を例外として置いている理由

キャッシュrepへの書き戻しを
`len(repositories.TagReps) == 1 && *gkill_options.CacheTagReps` のような
**要素数による代用判定**で守ってはいけない。プラグインの型別アダプタは
キャッシュrepでの差し替えより後に `XxxReps` へ append されるので、
`provides` を持つプラグイン（Fitbitの `["kc","tag"]`）が1つ入るだけで
長さが2になり、判定が常に false になって書き戻しが丸ごと飛ぶ。
読み取りはキャッシュrepしか見ない（下層repへフォールバックしない）ため、
付けたタグが次の `UpdateCache` まで見えず（デフォルトでは自動で実行されない）、
その間にPWAが古い応答をキャッシュし直すとずっと古いまま残る。

ハンドラ統合テストの `setupTestRouterWithRepos` はプラグインを積まないので
`len(XxxReps)` が1のままになり、**この不具合を再現できない**。
そのため「アダプタ相当のrepを1つ足した `GkillRepositories`」を
このテストだけが自前で組み立てている。

`TestNoRepsCountCacheGuard` は `gkill/` 配下のソースをスキャンし、
個数判定が復活したら失敗する。

デフォルトの `go test -cover` は「テスト対象パッケージ自身」しか計測しないため、
このパッケージ単体で測ると 0.0% と出るが、これは実測値ではない。
`-coverpkg` を付けて計測すると、主要な関数（Add/Update/Get系）は
**33〜50% のステートメントに到達している**（残りはDB障害時などのエラー分岐）。

```bash
cd src/server && go test ./gkill/api/gkill_server_api/... \
  -coverpkg=./gkill/usecase/... -coverprofile=/tmp/c.out
go tool cover -func=/tmp/c.out | grep usecase/
```

### 関数ごとの専用テストを置いていない理由

usecase の各関数はリポジトリ群（`*reps.GkillRepositories`）を引数に取るため、
単体テストを書くにも結局リポジトリ一式を組み立てることになる。
それは既にハンドラ統合テストの `setupTestRouterWithRepos` がやっていることで、
同じ準備を二重に持つと保守コストだけが増える。

そのため「usecase の振る舞いを確認したい」場合は
`gkill_server_api_test.go` にハンドラ経由のテストを足す方針を取っている。
例: MiReKyou（`usecase/mirekyou.go`）は
`TestHandleAddMiReKyou_AndGetMiReKyou` / `TestHandleUpdateMiReKyou` /
`TestHandleUpdateMiReKyou_Nonexistent_ReturnsError` /
`TestHandleGetKyous_MiReKyouResolvesTarget` /
`TestHandleGetMiBoardList_IncludesMiReKyouOnlyBoard` /
`TestHandleGetKyous_WordFilter_ReKyouTargetingMiReKyou` でカバーしている。

## 実行方法

```bash
cd src/server && go test ./gkill/usecase/...
```

または:

```bash
npm run test_server
```
