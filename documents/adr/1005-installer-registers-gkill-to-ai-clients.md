# ADR-1005: AI アプリへの MCP 登録は gkill_server ai_clients が行い、gkill が書いたままの項だけを外す

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-06 |
| Sources | [ADR-1004](1004-windows-installer-is-inno-setup-over-subcommands.md) / [ADR-0638](0638-stdio-mcp-self-issues-a-session-for-passwordless-accounts.md) / [ADR-0631](0631-mcp-lives-in-gkill-server.md) / [ADR-0715](0715-passwordless-login-from-the-same-pc.md) / `.claude/skills/gkill-cli-ops/SKILL.md` / `.claude/skills/gkill-mcp/SKILL.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/main/common/ai_clients.go`（検出・登録・解除・記録）/ `src/server/gkill/main/common/ai_clients_files.go`（JSON と TOML の編集）/ `src/server/gkill/main/common/ai_clients_windows.go`（Claude Desktop の起動中の判定・Store アプリの一覧）/ `src/server/gkill/main/common/setup.go`（AI 連携の段）/ `src/installer/windows/gkill.iss`（AI 連携のページ） |

## Context

gkill の記録を AI アプリから読む手段として、stdio の MCP サーバ（`gkill_server mcp`）がある。ところが、AI アプリの設定は利用者が手で書くしかなかった。

- マニュアルの例は `"command": "gkill_server"` で、PATH に通っていることが前提だった。インストーラーは `%LOCALAPPDATA%\Programs\gkill` に置くだけで PATH を通さないので、インストーラーで入れた人はそのままでは動かない
- 設定ファイルの場所と形がアプリごとに違う。Claude Desktop と Antigravity は JSON の `mcpServers`、ChatGPT デスクトップと Codex は同じ `~/.codex/config.toml` の `[mcp_servers.<名前>]`、Claude Code は `~/.claude.json`
- 手で書くと間違えやすい。TOML の二重引用符の中に Windows のパスをそのまま書くと `\` が逃がし文字として読まれ、アプリが起動しなくなる

利用者の要望は次のとおり。
- インストーラーのオプションで、インストール済みの AI アプリ（Claude Desktop・Claude Code・ChatGPT・Codex・Antigravity）をチェックボックスで選べる。入っているものだけを並べる
- インストール済みの gkill に対しても、インストーラーから設定・解除できる
- AI に許す操作は「読み取り／読み書き」から選ぶ。既定は読み取り
- アンインストールでは、gkill が書いたままの項だけを消す
- サンプルデータにも「AI とつなぐ」「つないだ設定を消す」バッチを付ける

## Decision

**登録と解除は `gkill_server ai_clients detect|add|remove` が行う。インストーラーは detect の結果を並べ、選ばれたものを `setup --ai_clients` に渡すだけにする（ADR-1004 の形を守る）。**

- **書く項**: `command` は gkill_server.exe のフルパス、`args` は `--gkill_home_dir <絶対パス> mcp --kind <read|readwrite>`
  - 資格情報は書かない。パスワードなしの印がある利用者なら、stdio の MCP が手元でセッションを発行する（ADR-0638）。クイックインストールの利用者もサンプルデータの利用者も印がある
  - 接続先は `server_config.db` から組み立て、既定（`http://127.0.0.1:9999`）と違うときだけ `GKILL_BASE_URL` で渡す。TLS なら `GKILL_INSECURE` も渡す（手元の自己署名証明書）
  - PATH を通す必要がなくなる
- **gkill が書いた項を記録する**: `$GKILL_HOME/configs/ai_clients.json` に、アプリ・項の名前・ファイル・項の指紋（中身の SHA-256）を残す
  - 消すのは「今の指紋 = 記録した指紋」の項だけ。利用者が書き換えた項・gkill 以外が書いた同じ名前の項は残し、その旨を出す
  - 指紋はキーの順と、アプリが足す既定値（`"type": "stdio"`・空の `env`）に左右されないように正規化して取る
  - 2026-12-10 追記: **ツールごとの許可（`tools`）も指紋に入れない。** ChatGPT・Codex は、利用者がツールの使用を許可すると、gkill の塊の中に `[mcp_servers.<名前>.tools.<ツール>]` と `approval_mode = "approve"` を書き足す（リリース前の VM の検証で見つかった）。これを書き換えと見ると、一度でも許可した利用者の項は、保守でもアンインストールでも消せず、同じ内容を足すことも断る。塊ごと消せば許可の表も一緒に消えるので、外に残る表は無い。アプリが表を塊の外へ書いたときは、これまでどおり「塊の外にもある」と見て消さない
- **書き方**
  - **Claude Code は公式 CLI**（`claude mcp add <名前> --scope user -e … -- <コマンド> <引数…>`）。`~/.claude.json` は動いている Claude Code のセッションも書くので、直接は書かない。読むのは指紋を取るときだけ
  - **ほかは設定ファイルを直接編集する。** 書く前に `<元の名前>.gkill-backup` を取り、一時ファイルに書いてから差し替え、読み直して書いた内容と同じかを確かめる
  - JSON は、既存のキーの並びとほかの値を変えず、`mcpServers.<名前>` だけを足す・消す。BOM があれば残す。読めない JSON には書かない
  - TOML は目印のコメントで囲んだ塊として末尾に足し、消すときはその塊だけを消す。パスはリテラル文字列（`'…'`）で書く。書く前に全体を解析し、壊すなら書かない（インライン表の `mcp_servers = { … }` に足すと壊れる）
- **Claude Desktop**
  - **起動中は書かない。** 起動中のアプリが `mcpServers` を消して書き戻すため。`claude.exe` は Claude Code にもあるので、実行ファイルの場所（`WindowsApps\Claude_*` / `AnthropicClaude\`）で見分ける
  - 書く先は、候補（`%APPDATA%\Claude\` と、Store 版の `%LOCALAPPDATA%\Packages\Claude_*\LocalCache\Roaming\Claude\`）のうち、フォルダがあるもの全部。どれも無ければ `%APPDATA%\Claude\`。Store 版がどちらを読むかが版によって違うため
  - 2026-12-08 追記: 公式サイトのインストーラーで入る新しい MSIX 版は `%LOCALAPPDATA%\Claude-Data\claude_<発行元 ID>\claude_desktop_config.json` を読み、`LocalCache\Roaming\Claude\` には移ったことを示す目印のファイルだけが残る（導入動画の VM で確かめた）。候補にこの場所（`Claude-Data\claude_*`）を足した。決め方（フォルダがあるもの全部）は変えない
- **ChatGPT と Codex は1つの選択肢「ChatGPT・Codex」にまとめる。** 同じファイルを読むので、片方だけ選ぶことができない（分けると、片方を外したときに消せなくなる）
- **入っているかの判定**: Store アプリはこの利用者のパッケージ一覧（HKCU のレジストリ）、ほかは CLI が PATH にあるか・既定の置き場があるか。`%LOCALAPPDATA%\Packages` は初回起動まで作られないので、パッケージ一覧を先に見る
- **setup の段**: アカウントの後に置く（MCP が入る利用者ができてから）。`--ai_clients` を渡されたときだけ動き、選んだものには足し、選ばなかったものからは gkill が書いたままの項を消す。失敗しても gkill 自体は使えるので、ほかの手順を終えてから失敗を返し、インストーラーが画面に出す
- **インストーラー**
  - 「AI 連携」ページを、アカウントの後に置く。クイックでもカスタムでも出し、入っている AI アプリが無ければ飛ばす
  - 検出は、これから入れる版の `gkill_server.exe` を `{tmp}` に取り出して `ai_clients detect` を呼ぶ。新規インストールでは `{app}` にまだ何も無く、保守では古い版に `ai_clients` が無いことがあるため
  - `detect` はホームに何も作らない（親の前処理のログの初期化を通さない）。インストールを取りやめても、ホームにフォルダが残らない
  - 保守の選択肢に「AI 連携の設定を変える」を足す。いまの登録（`registered=managed`）と種別（`kind=`）をチェックに反映して出す
  - アンインストールでは `ai_clients remove --managed` を呼ぶ
  - 2026-12-10 追記: **上書きとアンインストールの前に `ai_clients stop` を呼ぶ。** AI アプリは登録された gkill（`gkill_server.exe … mcp`）を自分の子として起動し、アプリを閉じるまで動かし続ける。それが exe を掴んでいるので、AI アプリを開いたまま更新・保守・アンインストールをすると、上書きも削除も「使用中」で止まる（画面なら「中止・再試行・無視」、無人実行なら中止で終了コード 5。リリース前の VM の検証で見つかった）。`stop` は同じ exe で `mcp` を動かしているプロセスだけを止め、ログオン時タスクのサーバは止めない（`autostart stop` が待ち受けを閉じるまで待って止める）。上書きの前は、これから入れる版（`{tmp}`）の exe に `--exe` で `{app}` の exe を渡す（前の版には `stop` が無い）。止めたものがあれば、終わりの画面で AI アプリを開き直すよう案内する。AI アプリの側では gkill のツールが切れるが、開き直せば新しい版で動く。閉じるよう利用者に求める案は、無人実行で必ず止まり、どのアプリが掴んでいるかを利用者は知りようがないので採らない
- **呼び出しの数が増えた**: ADR-1004 の「呼び出しは3つだけ」に、`ai_clients detect`（ページを出す直前）・`ai_clients stop`（上書きとアンインストールの前）・`ai_clients remove --managed`（アンインストール時）の3つが加わる
  - どちらも判定は Go 側が持つ。Pascal は detect の行から `client=` などの値を拾って並べるだけで、入っているか・消してよいかを決めない
  - `{tmp}` の exe を呼ぶのは detect と stop だけで、設定は何も書かない（テストで固定）

## Rejected alternatives

- **Pascal で各アプリの設定ファイルを書く** — JSON と TOML を Pascal で扱うことになり、テストできない場所に処理が増える。ADR-1004 に反する

- **すべて公式 CLI に任せる（`codex mcp add`・`agy mcp add`）** — ChatGPT デスクトップには CLI が無く、Codex の CLI も入っているとは限らない。CLI の引数は版で変わる。
  CLI が要るのは、動いているセッションと同じファイルを奪い合う Claude Code だけにした

- **PATH に gkill を通し、項は `gkill_server` の名前だけにする** — PATH の変更は再ログインまで効かないアプリがあり、アンインストールで戻すのも面倒。フルパスなら変わらない

- **gkill 以外が書いた同じ名前の項も上書きする** — 利用者が手で書いた設定（マニュアルの例どおりの `gkill`）を、チェックを入れただけで消してしまう。止めて理由を出す

- **ChatGPT と Codex を別の選択肢にする** — 同じファイルの同じ項なので、片方を外すともう片方も消える。画面の選択と結果が食い違う

- **Claude Desktop の起動中も書く** — 起動中のアプリに書き戻されて消え、利用者からは「設定したのに出ない」に見える

## Consequences

**AI アプリを開き直さないと効かない。** どのアプリも設定を起動時に読む。インストーラーの文言とマニュアルで案内する。

**Claude Desktop が起動中だと、setup の AI 連携の段だけが失敗する。** gkill のインストールそのものは済んでいるので、終了してから保守の「AI 連携の設定を変える」でやり直す。
アンインストール時に起動中だと項が残る（指す exe が無いので、AI アプリ側でエラーになる）。

**Store 版 Claude Desktop が実際に読む場所、ChatGPT デスクトップの MCP の扱い、Antigravity の設定ファイルの場所は、版で変わりうる。** 変わったら `ai_clients.go` の定義だけを直す。

**記録はホームごと。** インストールした gkill（`$HOME/gkill`）とサンプルデータ（同梱のフォルダ）は別々の記録を持ち、項の名前も別（`gkill` / `gkill_sample_data`）なので、片方の解除がもう片方に触れない。

**インストーラーの AI 連携のページは数秒遅れて出る。** 検出の前に、インストーラーの中の gkill_server.exe を一時フォルダへ取り出すため。

## Evidence

実測なし — 設定の形と判断は、各アプリの公開資料とコードによる。

コード由来:
- stdio の MCP は、資格情報が無く接続先がループバックなら、パスワードなしの印がある利用者でセッションを手元で発行する（`src/server/gkill/main/common/mcp_local_session.go`。ADR-0638）
- MCP の接続先の既定は `http://127.0.0.1:9999`、優先順はフラグ > 環境変数 > 設定ファイル（`src/server/gkill/mcp/config.go`・`src/server/gkill/mcp/gkill_client.go`）
- インストーラーは PATH を変えない（`src/installer/windows/gkill.iss`）

## Related tests

- `src/server/gkill/main/common/ai_clients_test.go` — ChatGPT・Codex が塊の中に書き足したツールの許可では書き換えと見ず、塊ごと消せること、JSON の既存のキーの並び・ほかの項・BOM を保つこと、2回目は書かないこと、利用者が書き換えた項と gkill 以外の項に触れないこと、Claude Desktop の起動中は書かないこと、候補の場所が複数あれば全部に書くこと、新しい MSIX 版の `Claude-Data\claude_*` にも書くこと、TOML の塊の追加・置き換え・削除で元に戻ること、壊れる TOML には書かないこと、Claude Code は CLI で名前を `-e` より前に置くこと、入っていないアプリを並べないこと、setup の同期で外したアプリから消すこと、接続先の環境変数、Claude Desktop の実行ファイルの見分け方
- `src/server/gkill/main/common/setup_test.go` — AI 連携の段がアカウントの後に来ること、AI 連携の失敗でほかの手順を止めないこと、知らないアプリ名・種別を最初に止めること
- `src/tools/__tests__/windows_installer.test.mjs` — `ai_clients` が gkill_server に登録されていること、`{tmp}` の exe は detect にだけ使うこと、空の選択も値として渡すこと、無人実行の `/GKILLAI` をページを通った印より先に見ること（`/VERYSILENT` でも Inno はページを通って CurPageChanged を呼ぶ）、上書きの前（`autostart stop` の後）とアンインストールの前（`remove --managed` の前）に `ai_clients stop` を呼ぶこと
- `src/server/gkill/main/common/ai_clients_stop_windows_test.go` — 同じ exe で `mcp` を動かしているプロセスだけを止め、待ち受けるサーバ（`mcp` の無いコマンドライン）と自分と、場所の違う exe は止めないこと（実際に子プロセスを起こして確かめる。Windows だけ）
