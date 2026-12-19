# ADR-0717: 「ローカルアクセスのみ許可」も転送ヘッダを見て拒み、例外は HTTP の MCP のログインの中継だけにする

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-15 |
| Sources | [ADR-0716](0716-close-local-trust-gaps-and-user-controlled-destinations.md) / [ADR-0708](0708-local-only-listen-by-default.md) / [ADR-0715](0715-passwordless-login-from-the-same-pc.md) / [ADR-0704](0704-safefetch-for-user-urls.md) / [ADR-0633](0633-oauth-redirect-uri-rejects-script-capable-schemes.md) |
| Supersedes | [ADR-0716](0716-close-local-trust-gaps-and-user-controlled-destinations.md) のうち「「ローカルアクセスのみ許可」は接続元だけで決める」「ffmpeg の入力は `-protocol_whitelist file,pipe`」の2点 |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/gkill_server_api/filter_local_only.go`（`filterLocalOnly` / `isRelayedLoginRequest`）/ `src/server/gkill/api/gkill_server_api/gkill_server_api_rate_limit.go`（`isLocalAppRequest`）/ `src/server/gkill/usecase/urlog.go`（`UpdateURLog`）/ `src/server/gkill/dao/gkill_notification/web_push_endpoint.go`（`TargetsToSend` / `NewPushClient`）/ `src/server/gkill/api/safefetch/safefetch.go`（`IsDisallowedFetchIP`）/ `src/server/gkill/mcp/oauth_register_limit.go` / `src/server/gkill/dao/reps/idf_thumb_file_server.go`（`ffmpegInputFormats`）|

## Context

ADR-0716 の変更を見直したところ、主な目的は達していたが、抜け道がいくつか残り、新しい不便も1つ生んでいた。

| 箇所 | 残っていたこと |
|---|---|
| 「ローカルアクセスのみ許可」 | 接続元だけで決めていたので、同じ PC の上のトンネルやリバースプロキシ越しなら、チェックを入れたままでも外から画面を開けた |
| 「この PC の利用者」のフラグ | フラグはログインしたときに1度だけ付く。前のバージョンが付けたフラグは残り、ブックマークレット用のセッションは期限を延ばすだけでフラグを見直さないので、フラグだけを見る `open_file` はトンネル越しでも通った |
| 転送ヘッダの見分け | 先頭の値だけを見ていて、値が空だったり同じ名前が複数あったりすると見落とした。一覧に無いヘッダもあった |
| ブックマークの URL | **ADR-0716 の検査が、前に保存された `javascript:` などの記録の題名の編集も削除も断っていた。** 消せない記録が残る。また、検査より前に favicon などを取りに行っていた |
| Web Push | 数えてから足すまでの間に別の登録が入ると上限を超えた。前に重複して登録された行には、同じ通知が何度も届いた。送り先の応答のリダイレクトに従っていた |
| 外へ取りに行く前の IP の判定 | 予約済みのアドレス範囲のいくつかと、IPv4 を埋め込んだ IPv6 の書き方が抜けていた |
| MCP の動的クライアント登録 | 満杯のとき、登録したばかりでまだログインの途中のクライアントから消えた。登録の速さに制限が無かった |
| 同意画面の戻り先 | http と https が同じに見え、別の文字体系のよく似た文字のホストを見分けられなかった。`https:example.com` のような、ホストが無いように読める URL は戻り先そのものが出なかった |
| ffmpeg / ffprobe | プロトコルをファイルだけに絞っても、動画の名前を付けた DASH や concat の一覧を置けば、記録保管場所の外の動画の絵を取り出せた |
| CI | プラグインの go.mod が1つも見つからなくても成功した。Windows でだけ組み込まれるコードは見ていなかった |

## Decision

- **「ローカルアクセスのみ許可」は、ログインのフラグと同じ `isTrustedLocalRequest`（ループバック かつ 転送ヘッダが無い）で判定する。** 例外は `POST /api/login` だけで、接続元がループバックなら転送ヘッダがあっても通す（`isRelayedLoginRequest`）。HTTP の MCP が OAuth のログインを `X-Forwarded-For` 付きで中継する唯一のリクエストがこれだからで、パスは完全一致で見る。
- **PC の上の操作（`open_file` / `open_directory`）は、セッションのフラグと、そのリクエスト自身の判定の両方が要る（`isLocalAppRequest`）。** 既にあるセッションは無効にしない。MCP 用の応答に載せるファイルの絶対パスも同じ判定にする。
- **転送ヘッダは「あるかどうか」だけを見る。** 値が空でも、1つでもあれば転送されたものとして扱う。
- **ブックマークの更新は、URL を変えるときだけスキームを確かめる。** 変えなければ編集・削除・復元のどれも通る。削除と一緒に URL を書き換える要求は確かめる。外へ取りに行く側（`FillURLogFieldSkipping`）でも同じ検査をし、許されない URL なら1度も通信しない。
- **Web Push の登録は1件ずつ順に処理し、上限は今の公開鍵の行だけで数える。** 送るときは送り先の重複を除いて上限の件数まで（`TargetsToSend`）、リダイレクトには従わない（`NewPushClient`）。
- **`IsDisallowedFetchIP` に予約済みのアドレス範囲を足し、IPv4 を埋め込んだ IPv6（NAT64・6to4・IPv4 互換）は取り出した IPv4 で判定する。** 通信事業者の共有のアドレス範囲（`100.64.0.0/10`）はプライベートと同じに扱う。
- **MCP の動的クライアント登録は、接続元ごとに 10 分で 30 回、全体で 300 回まで（`registerLimitPerSource` / `registerLimitTotal`）。** 登録から 10 分（`registerGracePeriod`）は満杯でも消さない。HTTP モードの待受がループバックでないときは、起動時に警告を1行出す。値は書き換えず、起動も止めない。
- **同意画面の戻り先は、http なら `http://` を付け、ASCII でないホストは Punycode で出す。** http / https でホストの読めない redirect_uri は登録でも認可でも拒む。
- **ffmpeg / ffprobe の入力は、プロトコルをファイルだけに、形式を「1つのファイルで閉じているもの」の一覧（`ffmpegInputFormats`）に絞る。**
- **CI:** govulncheck を `GOOS=windows` でも回し、プラグインの go.mod が0個なら失敗させる。

## Rejected alternatives

- **「ローカルアクセスのみ許可」は接続元だけで決めるまま残し、画面の名前や説明を直す（ADR-0716 の決定）。** 名前どおりに読めば「この PC からだけ」なので、トンネルを設定した人が外に開いたことに気付けない。トンネル越しに画面を使いたい人は、この設定を外せば使える。
- **全部のリクエストで転送ヘッダを拒む。** デフォルトの設定で HTTP の MCP にログインできなくなる。ログインの後のリクエストには MCP はヘッダを付けないので、例外はログインだけで足りる。
- **MCP の中継にだけ秘密の文字列を入れたヘッダを付けて見分ける。** 外から真似られないことを別に保証する必要がある。ログインは資格情報の検査と回数の制限が別にあるので、ログインだけを通しても、外から画面や記録が見えることにはならない。
- **フラグの付いた既存のセッションを全部無効にする。** リクエストごとの判定で同じ効果が得られ、全員をログアウトさせなくて済む。
- **前に保存された `javascript:` などの記録は、削除だけを通す。** 題名やタグの編集、消したものの復元が断られ続ける。URL を変えないかぎり、危ない値が新しく増えることはない。画面はリンクにしない（ADR-0716）。
- **`198.18.0.0/15`（性能試験用のアドレス範囲）も拒む。** 通信を全部この範囲の仮の IP へ向ける VPN やプロキシがあり、拒むと favicon の取得と通知がエラーも出ずに動かなくなる。
- **NAT64 などのアドレス範囲を全部拒む。** IPv6 だけの回線では、ふつうのサイトがこの範囲の IP で返るので、何も取りに行けなくなる。
- **LAN の中に自分で立てた通知サービスを許す設定を足す。** ログインできる人が LAN へのリクエストを出させられる入口を、設定の数だけ増やす。要る人が出てから考える。
- **動的登録を接続元ごとだけで数える。** トンネルの後ろでは接続元を `X-Forwarded-For` で分けるしかなく、値を変え続ければ分け目を増やせる。全体の上限と両方で止める。
- **満杯のとき、長く使われていない登録も残す。** 認証の無い口なので、残すと表が埋まったまま正規のアプリが登録できなくなる。消えた登録は、つなぎ直せば作られる。
- **ffmpeg の形式を「危ないものの一覧」で止める。** ffmpeg の対応形式はバージョンごとに増え、別のファイルを指す形式（HLS・DASH・concat・IMF・AviSynth など）を数え漏らすとエラーも出ずに読まれる。読んでよい形式を並べるほうは、漏れてもサムネイルが作れないだけで済む。
- **新しい ffmpeg に任せる。** HLS を「拡張子が合わない」として自分で弾くバージョンもあるが、DASH と concat は読む。

## Consequences

- **トンネルやリバースプロキシ越しに gkill の画面を使っている人は、「ローカルアクセスのみ許可」を外さないと開けなくなる。** `ERR000414` の案内が出る。HTTP の MCP だけを外へ出している人は変わらない。
- **転送ヘッダを付けない TCP のトンネル（`ssh -R`、TCP のままの転送など）は見分けられない。** gkill からは同じ PC のプログラムと区別がつかない。「ローカルアクセスのみ許可」が守るのは、この PC から直接つないだ要求と、ヘッダを付ける中継を分けるところまでとする。
- **`ffmpegInputFormats` から漏れた形式は、エラーが画面に出ないまま、その動画や画像のサムネイルが作れなくなる。** 動画や画像の拡張子を足したら、この一覧も見直す。
- ブックマークの URL の前後の空白は保存の前に取り除かれる。
- Nightly の govulncheck は、本体とプラグインを Linux と Windows の2通りで見るので、その分だけ長くなる。`govulncheck@latest` は固定しない（見つけられる脆弱性を増やし続けるため）。

## Evidence

- 形式を絞らない ffmpeg（`-protocol_whitelist file` だけ）に、記録保管場所の外の動画を指す DASH の一覧と、隣の動画を指す concat の一覧を `.mp4` の名前で渡すと、どちらも指した先の動画の絵を書き出した。`ffmpegInputFormats` を付けると読めない（テスト由来。`TestFFmpegDoesNotFollowPlaylistsToOtherFiles` は、制限を外すと読めることも同時に確かめる）。
- `ffmpegInputFormats` を付けたまま、動画として扱う拡張子と、Go で読めず ffmpeg へ回る画像の拡張子で実ファイルを作り、サムネイルを作れることを確かめた（テスト由来）。
- 「ローカルアクセスのみ許可」が有効なまま、HTTP の MCP の OAuth のログインが最後まで通ることをテストで確かめた。

## Related tests

- `src/server/gkill/api/gkill_server_api/filter_local_only_test.go` — 転送ヘッダの見分け（値あり・空・複数）、トンネル越しの画面が 403 でログインの中継だけが通ること、フラグの付いたセッションでもトンネル越しは `open_file` を使えないこと
- `src/server/gkill/api/gkill_server_api/same_pc_login_test.go` — 自動ログインが、デフォルトの設定でも設定を外しても、転送ヘッダ付きでは入れないこと
- `src/server/gkill/api/gkill_server_api/gkill_server_api_test.go`（`TestHandleUpdateURLog_AllowsEditingLegacyNonHTTPRecord` / `TestHandleAddURLog_TrimsURL` / `TestHandleRegisterGkillNotification_ConcurrentAndOldKeys`）
- `src/server/gkill/dao/reps/ur_log_fill_skip_test.go`（`TestURLogFillSkipping_DoesNotFetchForDisallowedURL`）
- `src/server/gkill/dao/gkill_notification/web_push_endpoint_test.go` / `src/server/gkill/api/safefetch/safefetch_test.go`
- `src/server/gkill/mcp/oauth_register_limit_test.go` / `src/server/gkill/mcp/oauth_store_test.go`（`TestPutClientWithinLimit_KeepsClientsRegisteredRecently`）/ `src/server/gkill/mcp/oauth_html_test.go` / `src/server/gkill/mcp/oauth_server_test.go`
- `src/server/gkill/dao/reps/idf_ffmpeg_input_formats_test.go`
