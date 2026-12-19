# ADR-0638: stdio の MCP は、パスワードなしで入れる利用者のセッションを手元の configs に自分で書いて入る

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-06 |
| Sources | [ADR-0715](0715-passwordless-login-from-the-same-pc.md) / [ADR-1004](1004-windows-installer-is-inno-setup-over-subcommands.md) / [ADR-0631](0631-mcp-lives-in-gkill-server.md) / [ADR-0707](0707-redact-environment-specific-strings.md) / 利用者の判断（導入動画の AI 連携の章を設計する中で、クイックインストールの利用者が MCP を設定できないと分かり、自己発行セッションで直すと決めた） |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/main/common/mcp_local_session.go`（`mcpLocalSessionApplies` / `resolveMCPLocalUser`）/ `src/server/gkill/mcp/gkill_client.go`（`GkillClient.LocalSessionIssuer`）/ `src/server/gkill/main/common/password_admin.go`（`newLocalLoginSession`） |

## Context

Windows のインストーラーのクイックインストール（ADR-1004）は、利用者に「誰も知らないパスワード」を設定して捨て、
「同じ PC からならパスワードなし」のフラグを付ける（ADR-0715）。利用者はパスワードを知らない。

一方、MCP（`gkill_server mcp`）は gkill の `/api/login` へ利用者 ID とパスワードのハッシュを送ってセッションを得る。
ハッシュが空だと、リクエストを送る前に「資格情報が足りない」で止まる。
つまり、マニュアルどおりに Claude Desktop へ設定しても、クイックインストールの利用者は AI 連携を使えなかった。

空のパスワードを送るだけでは解決しない。gkill のパスワードなしログインは、ブラウザが gkill の画面から送った要求
（`Sec-Fetch-Site: same-origin`）にだけ許す（`same_pc_request.go`）。ADR-0715 はこれを、MCP の HTTP OAuth が
外から来たログインを 127.0.0.1 から中継しても通らないようにする2枚目の防御として使っている（1枚目は中継に付ける `X-Forwarded-For`）。

## Decision

**stdio の MCP は、パスワードを与えられていなければ、手元の `configs/account_state.db` にその利用者のセッションを自分で書いて使う。**
`update_cache` / `add_tag` が管理者や利用者のセッションを自分で書くのと同じ仕組みで、信頼の根拠も同じ
（サーバと同じ PC で configs を読み書きできること）。

- **使う条件**（`mcpLocalSessionApplies`）: stdio であること／パスワード・パスワードのハッシュ・セッション ID のどれも与えられていないこと／
  接続先（`GKILL_BASE_URL`）のホストがループバックであること。どれかを欠けば従来どおり `/api/login` へパスワードを送る
- **入れる利用者**（`resolveMCPLocalUser`）: ログイン画面のパスワードなしログインと同じく、有効・フラグあり・リセット待ちでない利用者だけ。
  `GKILL_USER` を省略したときは、自動ログインと同じ規則（`gkill_server_api.LocalAutoLoginTarget`。フラグのある管理者でない利用者がちょうど1人）で選ぶ。
  選んだ利用者は、書き込みに記録する名前（`create_user`）にも使う
- **セッション**: 端末欄は `mcp`、有効期間は1時間、`IsLocalAppUser` は立てない（最小権限）。切れたら gkill が認証エラーを返し、
  `CallApi` の「1回だけログインし直す」が新しいセッションを発行する。発行のたびに利用者の状態を確かめ直すので、フラグを外す・無効にする変更は次の発行から反映される
- **後始末**: プロセスの終わりに、発行したセッションをすべて消す。発行し直したときに古いものは消さない
  （並行したツール呼び出しが同時にログインし直したとき、互いのセッションを消し合わないため。古いものは期限で切れる）
- **AI へ返すエラー文に端末の情報を書かない**（ADR-0707）。DB のパスや開けなかった理由はログにだけ残す

## Rejected alternatives

- **パスワードが空なら、MCP の HTTP クライアントに `Sec-Fetch-Site: same-origin` と `Origin` を付けて、空のパスワードでログインする** —
  変更は最も小さい。採らなかったのは、「このヘッダはブラウザだけが付ける」という ADR-0715 の前提を MCP 自身が崩すため。
  同じ `GkillClient` が OAuth の中継にも使われるので、付ける条件を1つ誤ると、中継を止める2つ目の防御が、エラーも出ずになくなる
- **gkill の起動時に、本人だけが読める鍵を configs に書き、MCP はその鍵を添えて `/api/login` する** — 「手元のファイルを読める」を証拠にする点は採用案と同じだが、
  鍵の発行・保存先・定期的な交換・ログイン API の分岐という新しい仕組みが要る。同じ証拠で既に動いている自己発行セッション（`update_cache` / `add_tag`）があるので、そちらを使う
- **1章（導入動画）だけカスタムインストールにしてパスワードを決めさせる** — 動画は撮れるが、クイックインストールした実際の利用者は同じところで行き詰まったままになる
- **HTTP モードにも同じ仕組みを入れる** — HTTP の利用者は OAuth のログイン画面で自分のパスワードを入れる。手元の利用者のセッションを渡すと、外から来た誰でも手元の利用者として動ける

## Consequences

**インストーラーとサンプルデータのバッチは、資格情報を書かずに AI アプリへ登録する（[ADR-1005](1005-installer-registers-gkill-to-ai-clients.md)）。** この自己発行セッションが前提で、登録内容に書くのは exe のフルパス・ホーム・種別だけ。

**MCP（stdio）が account_state.db の書き手になる。** これまで MCP は gkill の HTTP クライアントで、DB を直接読み書きしなかった。
書くのはセッションの行だけで、`update_cache` / `add_tag` と同じ DAO を使う。gkill が動いている間に別のプロセスが同じ SQLite に書くのは、それらと同じ前提である。

**MCP と gkill が同じホームを向いている必要がある。** 手元の configs に書いたセッションは、そのホームで動いている gkill にしか通用しない。
デフォルトのホーム（`$HOME/gkill`）はインストーラーのデフォルトと同じなので、クイックインストールでは何も設定しなくてよい。
別のホームで動かしているなら `GKILL_HOME` か `--gkill_home_dir` を MCP にも渡す（エラー文がそう案内する）。

**同じ PC の同じ Windows 利用者として動くプロセスは、フラグのある利用者として MCP を使える。** ADR-0715 が「フラグのあるアカウントには同じ PC の誰でも入れる」として受け入れた範囲の中にある。
configs を読み書きできるプロセスは、セッションを書かなくても DB を直接読める。

**Android の同梱サーバには関係しない。** フラグを付けないので（ADR-0715）、利用者が決まらず、従来どおりパスワードが要る。

## Evidence

実測なし — 仕組みの判断。動作は、配布のサンプルデータ（パスワードなしのフラグつき）をホームにしたテスト用サーバに、資格情報なしの stdio の MCP をつないで確かめた。
記録の件数の取得が通り、パスワードを誤って与えたときは従来どおり拒否され、終了後に自己発行のセッションは残らなかった。

## Related tests

- `src/server/gkill/main/common/mcp_local_session_test.go` — 使う条件（stdio・資格情報なし・ループバック。HTTP・パスワードあり・外のホストでは使わない）、利用者の選び方と拒否（フラグなし・無効・リセット待ち・不明・候補が2人）、発行したセッションの中身（端末欄・最小権限・期間）と後始末、フラグを外したら次の発行で拒否されること、利用者を決められなくても起動は止めずツール呼び出しで理由を返すこと
- `src/server/gkill/mcp/client_test.go`（`TestLogin`）— パスワードが無ければ `/api/login` を呼び出さず発行処理を使うこと、パスワードがあれば発行処理を使わないこと、セッション切れで発行し直すこと
