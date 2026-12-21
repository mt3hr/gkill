# ADR-0718: 認証のセッションとアカウントの引き当ては、DB が変わるまで覚えて使い回す

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-21 |
| Sources | `.claude/skills/gkill-go-backend/SKILL.md`「認証の結果は DB が変わるまで覚えて使い回す」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/gkill_server_api/auth_session_cache.go` / `src/server/gkill/dao/auth_write_generation.go` / `src/server/gkill/dao/sqlite3impl/sqlite3impl_util.go`（`KeepConfigDBConnections`） |

## Context

認証の付いた API は、要求のたびに `getAccountFromSessionID` で `account_state.db` からセッションを、`account.db` からアカウントを
SQL で引いていた。画像の一覧や自動更新では要求が並行して数多く来るので、この2回の SQL とその確保が要求ごとに積み重なる。
加えて設定 DB は database/sql のデフォルト（返却後に残す接続は2本）のままで、3本目以降の接続は返却のたびに閉じ、
次の要求で開き直して PRAGMA を実行し直していた。

一方で、セッションとアカウントを書き換えるのはこのサーバだけではない。CLI のパスワードの再設定・setup、stdio の MCP は、
別のプロセスから同じファイルへ書く。覚えた結果を使い続けると、ログアウト・パスワードの再設定・アカウントの無効化のあとも
API が通ってしまう。

## Decision

セッション ID からセッションとアカウントを引いた結果を覚え、次の4つを全部満たすときだけ使う。

1. このプロセスの書き込みの世代が、覚えたときと同じ。`NewGkillDAOManager` が LoginSessionDAO と AccountDAO を包み、
   書き込み（追加・更新・削除・利用者の全セッションの削除）が返ったあとで、2つで共有する世代を進める。
2. `account_state.db` と `account.db` の更新時刻とサイズが、覚えたときと同じ（別のプロセスの書き込みを見分ける。
   設定 DB は journal_mode=DELETE なので、書き込みは本体のファイルを変える）。
3. 覚えてから 30 秒以内（更新時刻の粒度が粗いファイルシステムへの備え。`authSessionCacheMaxAge`、仕様値）。
4. 期限・アプリ名・アカウントの有効/無効の判定は、覚えた値に毎回かける（判定は省かない）。

世代とファイルの状態は DB を引く**前**に読み、その値と一緒に覚える。引いた後に読むと、そのあいだに終わった変更を
「覚えた結果に含まれている」と取り違える。覚えるのはセッションもアカウントも見つかった結果だけにする。
包んでいない DAO（テストの差し替えなど）では覚えない。

あわせて、設定 DB を開く8か所で `KeepConfigDBConnections` を呼び、返却後も CPU 数まで接続を残す。開ける本数の上限は変えない
（行を読みながら同じ DB へもう1本問い合わせる処理が、上限で待ち続けないように）。

## Rejected alternatives

- **期限（例: 30 秒）だけで覚えた結果を捨てる** — ログアウトや無効化が最大 30 秒効かない。
  このプロセスでの変更は世代で、別のプロセスでの変更はファイルの状態で、次の要求から効かせる。
- **このプロセスの世代だけを見る** — CLI のパスワードの再設定（全セッションの削除）が、覚えた結果の期限まで効かない。
- **見つからなかったセッションも覚える** — 別のプロセス（stdio の MCP・CLI の自己発行セッション）が作った直後のセッションを
  拒み続ける。
- **設定 DB の `SetMaxOpenConns` も CPU 数にする** — 今は上限が無く、行を読みながら同じ DB へもう1本問い合わせる処理があっても待たない。
  上限を付けると、その形の処理が並行したときに互いの接続の返却を待ち続ける可能性がある。

## Consequences

- 同じセッションの2回目以降の認証は、DB を引かずにファイルの状態を2つ確かめるだけになる。
- 書き込みで世代が進むのは包んだ DAO だけ。**このプロセスで設定 DB のセッションやアカウントを書くときは、
  `ConfigDAOs` の DAO を通すこと。** 別に DAO を開いて書いた場合も、ファイルの状態で見分けるので結果は変わらないが、
  更新時刻の粒度が粗いファイルシステムでは最大 30 秒効かない。
- アップロードの履歴も `account_state.db` に書くので、アップロードのたびに覚えた結果は使えなくなる（引き直すだけで害は無い）。

## Evidence

`auth_session_cache_test.go` の `TestAuthSessionCache_FewerAllocsThanQuerying` で、認証1回あたりの確保は
毎回 DB を引くと 110 回、覚えた結果を使うと 6 回だった（テストの値）。

## Related tests

- `src/server/gkill/api/gkill_server_api/auth_session_cache_test.go`
- `src/server/gkill/dao/sqlite3impl/config_db_connections_scan_test.go`
