# ADR-0225: 新規の DB のバージョンの行は、同時に開いた別の接続と競合しても失敗しないように書き、起動を待つ側は書かない

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-04 |
| Sources | [ADR-1004](1004-windows-installer-is-inno-setup-over-subcommands.md) / [ADR-0224](0224-data-migration-runs-only-by-explicit-migrate.md) / [ADR-0204](0204-keep-journal-mode-delete.md) / [ADR-0216](0216-detach-a-broken-rep-but-never-silently.md) |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/server_config/server_config_dao_sqlite3_impl.go`（バージョンの確認と `OpenServerConfigDAOReadOnly`）/ `src/server/gkill/main/common/setup.go`（`waitLocalServer`）/ `src/server/gkill/main/common/common.go`（`localServerEndpointFromServerConfigs`） |

## Context

各 DAO のコンストラクタ（`checkAndResolveDataSchema*`。DAO ごとにコピーされている）は、
`GKILL_META_INFO` を作り、バージョンの行を読み、無ければ現行のバージョンを条件なしの `INSERT` で書いていた。読みと書きのあいだにロックは無い。
同じ新規の DB を2つの接続が同時に開くと、どちらも「行が無い」と読んで書きに来て、後から書いた側が
`UNIQUE constraint failed: GKILL_META_INFO.KEY` で失敗する。

Windows インストーラーの `setup`（ADR-1004）は、タスクからサーバを起動したあと、`server_config.db` ができたのを見るとすぐに
`ResolveLocalServerEndpoint` で開いていた。これはサーバと同じ書き込みのコンストラクタを通るので、新規のホームでは、
作られた直後の `server_config.db` をサーバと setup が同時に初期化することになる。

別の PC で新規インストールしたとき、サーバのほうが負けて `error at create gkill dao manager` で終了した。
setup は、サーバがデフォルトの設定（有効な端末の行）を書く前に止まった DB を読み続け、`no enabled device found in server configs` のまま
`setupServerWaitTimeout`（2分。コードの定数）待って失敗した。サーバはこの失敗をログファイルにしか書かないので、
setup が案内した `gkill_server_console.log` は空だった。

開発機で起きなかったのは、競合が起きうる時間が「表を作ってからバージョンの行を書くまで」と短く、setup の確認が0.5秒おき（コードの値）だったから。
設定 DB は1文ごとに fsync する（journal_mode=DELETE + synchronous=FULL。ADR-0204）ので、ディスクが遅い環境や、
新しいファイルをウイルス対策が検査する環境ほど、その時間が長くなる。修復・更新ではバージョンの行が既にあるので起きない。

## Decision

- バージョンの行は `INSERT ... ON CONFLICT(KEY) DO NOTHING` で書き、そのあと読み直す（読み直しは元からある）。先に書かれていれば、その行をそのまま使う。
  コピーされたコンストラクタすべてに入れ、dao 配下に条件なしの `INSERT` が戻ったらソーススキャンのテストが失敗するようにする
- 起動中のサーバの DB を外から待つ側は書かない。setup の起動待ち（`waitLocalServer`）は `server_config.OpenServerConfigDAOReadOnly`
  （`mode=ro`。バージョンの確認も表の作成もしない）で開き、ファイルが無い・表が無い・設定の行が無いは、どれも「起動の途中」として待ち直す

## Rejected alternatives

- **バージョンの確認を `BEGIN IMMEDIATE` のトランザクションで包む。** 読みと書きを1つの書き込みロックの中に入れれば競合は起きないが、
  コピーのそれぞれで、表と索引の作成・読み・書きをトランザクションへ移し替えることになる（今は `*sql.DB` の自動コミットで1文ずつ実行している）。
  ON CONFLICT なら1文の差し替えで同じ結果になる
- **UNIQUE 違反のエラーを見たときだけ読み直して続ける。** ドライバが返すエラーの形（拡張コード）に依存する。ADR-0216 の
  「失敗の理由で分岐しない」と同じ罠で、衝突を SQL の中で扱えるならそちらが確実
- **DO UPDATE にして、後から来た側のバージョンで上書きする。** バージョンの違うバイナリが同時に開いたとき、先に書かれたバージョンをエラーを出さずに書き換えることになる。
  DO NOTHING なら、読み直したバージョンが自分の現行バージョンと違えば今までどおりのバージョンの確認（移行が要る・未対応のバージョン）で止まる
- **setup 側だけ直す（待ち始める前に TCP の待ち受けを見る、最初に数秒寝る）。** 待受アドレスは server_config.db を読むまで分からない
  （`--address` の上書きもある）し、寝る時間で競合を避ける方法は遅い PC ほど外れる。サーバの初期化は setup 以外
  （同時に起動した CLI や2つ目のプロセス）とも同じ形で競合しうるので、根はコンストラクタで断つ。setup を読み取り専用にするのはそれとは別に、
  「待つ側は、待っている相手の DB を書き換えない」ためで、両方を入れる
- **`ResolveLocalServerEndpoint` そのものを読み取り専用にする。** 呼び出し元の `update_cache` / `add_tag` / MCP は、バージョンの行も設定も揃った稼働中の
  サーバに向けて呼ぶので競合しない。挙動を変える範囲を setup の待機に絞った（宛先の組み立ては共有の `localServerEndpointFromServerConfigs` へ出した）

## Consequences

- バージョンの行を書く DAO を新しく足すときは ON CONFLICT を付ける。条件なしの `INSERT` に戻しても、同時に開かない限り失敗しないので
  単体のテストは通る。`meta_info_insert_scan_test.go` がソーススキャンで検出する
- `OpenServerConfigDAOReadOnly` で開いた DAO の書き込みのメソッドは失敗する。読み取り専用で開いたものを書き込みに使い回さない
- エラーの出ない問題: setup の待機を書き込みのコンストラクタへ戻しても、ON CONFLICT がある限りサーバは終了しない。
  ただし待つ側が新規のホームの server_config.db に表を作り、サーバの初期化と書き込みロックを取り合う（`busy_timeout` で待つだけで、失敗はしない）。
  `setup_test.go` が「起動待ちは server_config.db に1バイトも書かない」を固定する
- サーバの初期化の失敗が `gkill_server_console.log` に出ない（`gkill_log.Fatal` はログファイルにしか書かない）のは、この ADR では変えていない。
  原因はインストール先の `logs/gkill_error.log` を見る

## Evidence

- 実障害: 別の PC で新規インストールしたとき、`gkill_error.log` にサーバの UNIQUE 違反が1行、続いて setup の
  「2m0s 待っても応答しません: error: no enabled device found in server configs」が1行出た。`gkill_server_console.log` は空だった
- 再現: 新規の `server_config.db` を2つの接続から同時に開く確認用プログラム（コミットしていない）を数十回実行すると、修正前は数回、
  ログと一字一句同じエラー文で失敗した。修正後は同じ回数で一度も失敗しなかった
- `TestNewServerConfigDAOToleratesSchemaVersionRowWrittenConcurrently` は、INSERT の直前に同じ行を書くトリガーで割り込みを必ず起こす。
  修正前のコードではログと同じエラー文で失敗することを確かめた

## Related tests

- `src/server/gkill/dao/sqlite3impl/meta_info_insert_scan_test.go`（dao 配下の `GKILL_META_INFO` への INSERT がすべて衝突時の扱いを持つこと。ソーススキャン）
- `src/server/gkill/dao/server_config/server_config_dao_sqlite3_impl_test.go`（`TestNewServerConfigDAOToleratesSchemaVersionRowWrittenConcurrently`：
  先にバージョンの行が書かれても開けること／`TestOpenServerConfigDAOReadOnlyWritesNothing`：読み取り専用の開き方では、何も作らず、書かないこと）
- `src/server/gkill/main/common/setup_test.go`（`TestWaitLocalServerWritesNothingToServerConfigDB`：起動待ちが作り始めの DB に書かないこと／
  `TestWaitLocalServerReturnsEndpointFromServerConfigDB`：設定が揃えば宛先を返し DB を変えないこと）
