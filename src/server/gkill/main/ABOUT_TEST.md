# main テスト仕様

## 概要

CLI エントリポイントとユーティリティのテスト。共有 CLI ロジック、オプションフラグ、スキルの置き場の派生、Android が拾う起動行、ログルーティング、ゴルーチンプール、各バイナリのエントリポイント、バッチ処理を検証する。

## テストフレームワーク

Go `testing` パッケージ

## テストファイル一覧

### 共有ユーティリティ (common/)

| ファイル | テスト内容 |
|---------|-----------|
| `common/common_test.go` | 共有 CLI ロジック（16テスト）。サブコマンド登録（idf / dvnf / version / generate_thumb_cache / generate_video_cache / clear_cache / generate_plugin_cache / generate_semantic_cache / optimize / update_cache / reset_password / add_tag / mcp / migrate / install_tools / setup / plugin の3本 / autostart の7本が全部 RunE + SilenceUsage/SilenceErrors であること）の確認と、`clear_cache` の挙動固定 — `all` で全キャッシュディレクトリを消す / 単一モードで他を残す / `plugin` モードは plugin_cache だけ消す / `ClearPluginCache` が対象ユーザ以外を消さない / 危険な user_id を弾く |
| `common/generate_plugin_cache_test.go` | `generate_plugin_cache` サブコマンド（10テスト + 偽プラグイン用の `TestMain`）。引数が2つ未満なら usage を出すだけで `InitGkillServerAPI`（利用者の configs DB を開く）へ進まないこと、子プロセスの結果分類（stdout 全体が `built` / `no_cache` に完全一致するときだけ成功。exit 0 で空 stdout・余計な出力・exit 2・exit 1 は失敗）、テストバイナリ自身を偽プラグインとして起動して `--gkill-build-cache` の受け渡し・stdout の捕捉・stdin nil（フラグを無視する旧バイナリでもハングしない）・終了コードの分類が繋がること、対象の選択（`all` は発見順に全部・名前指定は完全一致1本・無い名前は利用可能名を列挙してエラー・0本は成功）、存在しない user_id と危険な user_id をプラグインの走査より前に弾くこと（`plugins/<typo>/` を作らない）、1本失敗しても残りを続けて `errors.Join` で返すこと |
| `common/install_tools_test.go` | `install_tools` サブコマンド（5テスト。ADR-1006）。ホームを環境変数 `GKILL_HOME` からは採らずサーバと同じに決めること（採るとサーバの見ない場所へ入れる）、`--list` がホームに何も作らないこと（インストーラーがインストールの前に呼ぶ）、何も入っていないときの `--remove` が成功すること、知らない名前を拒むこと、`--list` / `--remove` / `--ignore_path` を同時に指定できないこと。ffmpeg と意味検索のモデルの取得・照合・展開・切り替えは `gkill/external_tools` のテストが持つ |
| `common/generate_semantic_cache_test.go` | `generate_semantic_cache` サブコマンド（7テスト。ADR-0118）。偽のサーバを相手に、未作成の文が無くなるまで作ること、ルールの条件をサーバへ渡すこと、時間切れと Ctrl+C では計算し終えた分を送ってから終わること（時間切れは成功）、送ったのに未作成のままの文を計算し続けないこと、サーバのエラーを失敗として返すこと、ルールの検証を `add_tag` と共有し違うのはタグ名と「絞り込み無し」だけであること |
| `common/add_tag_test.go` | `add_tag` サブコマンド（34テスト）。ルール JSON の厳格復号（BOM・旧 `use_*` 形式・未知キー・末尾の余分な内容）、拒否する指定（絞り込み無し / `semantic_text` / 常に0件の空配列 / `keywords` / `update_cache` / 揃っていない地図3値 など）と通す指定の網羅表、クライアントの `FindKyouQuery` の全キーを受けること（TS ソース走査）、`rep_types_in_sidebar` の展開（dvnf 名の3分割・端末絞り・重複除去）、付与予定の重複排除、タグ行が呼ぶたびに違うランダム UUID で出所が `gkill_add_tag` であること（決定的 ID へ戻すと消したタグが付け直されない）、付与済み照会のクエリが `tags_and` を立ててタグ以外の条件を残すこと、httptest モックでの HTTP 応答判定（本文優先・409+ERR000056 も失敗・上限超過・警告メッセージの印字） |
| `common/fix_timezone_test.go` | Android で libc（SQLite の `'localtime'`）へ端末のゾーンを教える経路（8テスト）。`InitGkillOptions` が libc へ渡すホームが環境変数展開済みの絶対パスであること（8339bd1b の回帰点。`GKILL_HOME` にも同じ値が入る）、`loadAndroidTZif` が候補パスを順に試し全部だめなら理由を `errors.Join` で1つにすること、`checkSQLiteLocaltime` が不一致のとき両方の壁時計と `hint` を Error 1行で残し（一致は Debug・検査失敗は Warn）起動を止めないこと、packed tzdata（AOSP の索引形式）から名前完全一致で TZif を切り出し、壊れたヘッダ・範囲外・TZif でない中身を拒むこと、TZif が取れたら `$GKILL_HOME/tz/localtime` に置いて `TZ=:<パス>` を入れ同じ中身なら書き直さないこと、取れなければ POSIX 固定オフセット（`JST-9` / `IST-5:30` / `UTC0` / `<-05>+5`）へ落ちること、未展開の `$VAR/gkill`（既定の `--gkill_home_dir` の形）や相対パスを渡しても展開済みの絶対パスが `TZ` に入り CWD に文字どおり `$VAR` というディレクトリを掘らないこと（空に展開されるなら POSIX へ落ちる。Termux で0件が続いた穴）、Android 以外では `TZ` を触らないこと。Android そのものは CI に無いので合成データで固定する |
| `common/pprof_addr_test.go` | `GKILL_PPROF_ADDR` の待受がループバック（`localhost` / `127.0.0.1` / `[::1]`）のときだけ通り、`:6060`・`0.0.0.0`・LAN のアドレスでは pprof を起動しないこと（ADR-0716） |
| `common/gkill_options/option_test.go` | CLI フラグのデフォルト値（`--gkill_home_dir`, `--cache_in_memory`, `--goroutine_pool` 等）。`TestDefaultSkillsDir` は `SkillsDir` の既定 `$HOME/gkill/skills` を固定する（未展開の文字列だけ。`GkillHomeDir` からの派生は `common/skills_dir_test.go`） |
| `common/mcp_test.go` | `mcp` サブコマンドの配線（4テスト）。`--kind` / `--transport` / `--config` と `schema-budget --update` の存在、`--kind` の必須と検証、設定ファイルが初回に生成されること、親の `--log` は**明示されたときだけ** `MCP_LOG` / 設定より優先すること、`--gkill_home_dir` 未指定時だけ `GKILL_HOME` を採ること、OAuth の状態ファイルが環境変数展開済みの `$GKILL_HOME/configs/mcp_oauth_<kind>_state.json` に置かれること。サーバ本体の振る舞いは `gkill/mcp` のテストが持つ |
| `common/migrate_test.go` | `migrate` サブコマンドと起動時の照合（8テスト。ADR-0224）。サーバの稼働中は移行せず止めるよう案内すること、`--dry_run` は稼働を確かめずに動くこと、止まっていれば移行すること、待受アドレスを繋ぐ宛先へ直す規則（全インターフェースはループバックへ）、起動を拒否するとき打つコマンドを stderr に出すこと。デスクトップ版の起動前の移行（`MigrateBeforeAppStart`）が migrate サブコマンドと同じホームの configs / backups を使い、書く前にサーバの稼働を確かめること、未移行のホームを起動できる形にすること、起動の失敗を窓で見せる文（`StartupFailureMessage`）がデータの版での拒否なら打つコマンドまで言い、関係ない失敗では migrate を案内しないこと |
| `common/setup_test.go` | `setup` サブコマンド（14テスト。ADR-1004）。起動待ちは server_config.db を読み取り専用で開き、サーバが作り始めたばかりの DB に1バイトも書かず、設定が揃えば宛先を返すこと（書くとサーバの版の確認と競合し、新規のホームでサーバが落ちた。ADR-0225）。本物の account.db を書き換える偽のサーバ（httptest）を相手に、新規のクイックの手順の順序（止める → 移行 → タスクの登録 → 起動 → 待つ → admin のパスワード → 利用者を作る → 利用者のパスワード → 印）、2回目はアカウントへの書き込みが1本も無く管理者が外した印を戻さないこと、カスタムで admin が設定済みなら管理者パスワードを無視し印も作った利用者にだけ付けること、保守（keep）はアカウントの API を呼ばずプラグインの入れ替え先を一般の利用者（1人）から決めること、入力の誤りでは何も変えずに入力ファイルも消すこと、カスタムでもパスワードなしの印を付けるならパスワードを空にでき乱数のパスワードが入ること（印を付けないのに空なら何も変えずに止まること）、Windows の利用者名から利用者 ID を作る規則、入力ファイルの拒否する形、パスワードの SHA-256 がクライアントと同じ形であること。AI 連携の段がアカウントの後に来ること、AI 連携の失敗でほかの手順を止めず最後に返すこと、知らないアプリ名・種別を最初に止めること（ADR-1005） |
| `common/setup_plugin_language_test.go` | `setup --plugin_language`（3テスト。ADR-0323）。置いた同梱プラグインの config.json に、雛形を作らせてから language を書き足すこと、再インストールでは利用者の選んだ言語（空文字＝OS に合わせる、も含む）を戻さないこと、言語を渡さなければプラグインを起動せず config.json も作らないこと、雛形を作れなければ language だけの config.json を書かず setup も止めないこと |
| `common/ai_clients_stop_windows_test.go` | `ai_clients stop`（1テスト + 子プロセス用の1つ。Windows だけ。ADR-1005）。実際に子プロセスを起こし、同じ exe で `mcp` を動かしているものだけを止め、待ち受けるサーバ（`mcp` の無いコマンドライン）と場所の違う exe は止めないこと。AI アプリが起こした gkill が exe を掴んだままだと、インストーラーが上書きもアンインストールもできない |
| `common/ai_clients_test.go` | `ai_clients` サブコマンド（15テスト。ADR-1005）。一時ディレクトリを利用者のホームに見立て、本物の AI アプリの設定には触れない。JSON の既存のキーの並び・ほかの項・BOM を保ち2回目は書かないこと、gkill が書いたままの項だけを消し利用者が書き換えた項と gkill 以外の項に触れないこと、起動中の Claude Desktop には書かないこと、候補の場所が複数あれば全部に書くこと、TOML の塊の追加・置き換え・削除で元に戻り壊れる書き込みをしないこと、ChatGPT・Codex が塊の中に書き足すツールの許可では書き換えと見ず塊ごと消せること、TOML の文字列の往復、Claude Code は CLI で名前を `-e` より前に置き CLI が足す既定値を書いたままと見なすこと、入っていないアプリを並べないこと、setup の同期で外したアプリから消すこと、接続先の環境変数、Claude Desktop の実行ファイルの見分け方、`stop` が止めるのは `mcp` のコマンドラインだけであること |
| `common/setup_plugin_archive_test.go` | `setup --plugin_archive_sources`（4テスト。ADR-0324）。既定の config.json（`--gkill-print-config`）に `archive_sources` があるプラグインにだけ on / off を書き、無いものと置いていないものには触らないこと、フラグを渡さなければプラグインを起動しないこと、既定の設定を取れなくても setup を止めないこと、`on` / `off` 以外の値を拒むこと |
| `common/plugin_install_test.go` | `plugin` サブコマンドとプラグインの揃え方（9テスト）。入れ替えで exe と manifest だけを書き換え利用者の設定（config.json）を残すこと、選択に揃える（挙げたものを入れ、挙げなかった同梱のものを外し、同梱でないものに触らない）、keep は入っているものだけを入れ替えること、知らない名前が1つでもあれば何も入れないこと、壊れた置き場（name とフォルダ名の不一致・実行ファイル無し）を拒むこと、無いプラグインの解除が成功し危険な名前を拒むこと、解除で `source_archive/`（写した取り込み元のログ。ADR-0324）だけを残し、それが無ければフォルダごと消すこと、インストーラーのコンポーネントの並びから名前を拾うこと |
| `common/autostart_test.go` | `autostart` サブコマンド（13テスト。ADR-1004・ADR-1007）。ログオン時タスクの XML の要点（ログオン時のトリガ・対話トークン・最小権限・時間の上限なし・電池の条件なし・多重起動の無視・パスと引数の引用）、作業ディレクトリを動いている OS に依らず出すこと（CI の Linux でもドライブ直下や UNC のパスを Windows と同じに切る）、UTF-16 の BOM 付きで書くこと、Windows の引数の引用の規則、XML を書いてから /Create して一時ファイルを消すこと、無いタスクの解除が成功すること、止めて待ち受けが閉じてから消す順序、待ち受けたままなら黙って戻らず失敗すること。意味検索用のデータを毎日作るタスク: 午前3時・電池では動かさない・時間の上限が無いこと・最初の日時が登録時より後であることと起動用 exe へ渡す引数、`stop` と `unregister` が2つのタスクの両方に、データを作る側から順に効くこと（片方だけ残ると更新で exe を上書きできない）、登録がログオン時タスクに触らないこと、`status` の出力の形（インストーラーが読む）、どのコマンドラインをデータの作成中と見るか |
| `common/mcp_local_session_test.go` | stdio の MCP の自己発行セッション（ADR-0638。6テスト）。使う条件（stdio・資格情報なし・接続先がループバック。HTTP・パスワードあり・外のホストでは使わない）、利用者の選び方と拒否（印なし・無効・リセット待ち・不明・候補が2人）、発行したセッションの端末欄 `mcp`・最小権限・期間と、終了時に全部消えること、印を外したら次の発行で拒否されること、利用者を決められなくても起動は止めずツール呼び出しで理由を返すこと |
| `common/password_admin_test.go` | `reset_password`（4テスト）。複数ユーザの途中で失敗しても成功したぶんの URL はその場で出すこと、表示言語が日本語でなければ見出しと有効期限を英語で出すこと（`cli_lang`）、全部失敗なら見出しを出さないこと、`issueLocalSession` が最小権限の短命セッションを発行し `refresh` で期限を延ばせること |
| `common/skills_dir_test.go` | `InitGkillOptions` が `SkillsDir` を `GkillHomeDir` から `<GkillHomeDir>/skills` へ派生させること。`--gkill_home_dir` で別の場所へ向けたとき・環境変数を含むホームのとき・`--gkill_home_dir` 無しで `GKILL_HOME` を採る MCP の経路の 3 つとも、`NewGkillDAOManager` が `skills.NewStore` へ渡すのと同じ式（`filepath.Clean(os.ExpandEnv(...))`）で展開した先が `<home>/skills` になり、既定の `$HOME/gkill/skills` に落ちないこと（プラグインへ継ぐ `GKILL_HOME` とも同じ場所を指す）。**派生の 1 行を消してもビルドも vet も通り、`--gkill_home_dir` を別の場所へ向けた起動（Android の APK は必ず渡す）でスキルだけがエラーも警告も出さずに `$HOME/gkill/skills` へ置かれる** |
| `common/print_started_message_test.go` | `PrintStartedMessage` が標準出力へ出す起動行 `Access your record space at : <URL>`。Android の `MainActivity`（`SERVER_URL_LINE_PREFIX`）が同梱 gkill_server の標準出力から拾って WebView で開く URL なので、その行が 1 行だけ出ること、TLS 無効なら `http`・有効なら `https`（ホスト部は落としてポートだけ使う）・設定で有効でも `--disable_tls` なら実際の待ち受けと同じ `http` になること、`--address` の上書きは設定 DB ではなく実際に bind するポートを出すこと、Android の `parseServerUrlLine` と同じ受け付け方（`http` / `https` で `localhost:<port>`）で読めること。**プロトコルが実際の待ち受けと食い違っても Go 側にはエラーが出ず、Android だけが繋がらない画面になる** |
| `common/gkill_log/log_level_source_scan_test.go` | ログレベルの規約のソース走査（4テスト。ADR-1001）。メッセージが `"error"` だけの `slog.Log` が無いこと、`defer` の `Close` のレベルが対象別に振り分けられていること、握り潰し（if ブロック末尾のログ）が Debug でないこと、その許可リストが実際に使われていること |
| `common/gkill_log/no_eager_sql_format_test.go` | TRACE_SQL の引数を先行評価していないこと（`gkill_log.LogSQL` / `LogSQLQuery` 以外で SQL を整形して渡すと、レベルが低くても毎回文字列を組み立てる） |
| `common/gkill_log/child_env_test.go` | プラグインの子プロセスへ継ぐログ設定（5テスト）。レベル語彙 `ParseLevel`、ディレクトリを作れないときに panic せず error を返し既定ロガーも router も差し替えない `InitNamedWith`、`ExportEnvForChildProcesses` → `ChildSettingsFromEnv` の往復、未設定は既定・壊れた値は Warnings で既定へ倒す、`Init()` が3変数を書き出すこと（ADR-0313） |
| `common/gkill_log/gkill_log_named_test.go` | `InitNamed`（2テスト）。接頭辞で統合 + レベル別 7 本の全部を開き静的フィールド `app` / 追加欄が全行に付くこと（本体の `gkill*.log` を1つも作らない = MCP の行が本体の error ログへ混ざらない）、`Init` 前の `Close` が無害なこと |
| `common/gkill_log/gkill_log_test.go` | ログレベル別ルーティング（error, warn, info, debug, trace, trace_sql）、統合ログとレベル別ログへの同時出力、静的 `app` フィールド、サイズ超過時の世代回転、回転無効化。Windowsで開いたファイルをrenameしない順序も実ファイルで固定する |
| `common/threads/threads_test.go` | ゴルーチンプールの生成・タスク実行・プールサイズ管理 |

### エントリポイント

| ファイル | テスト内容 |
|---------|-----------|
| `gkill_launcher/launcher_args_test.go` | 窓なしの起動用 exe（5テスト）。渡された `--gkill_home_dir` からログの置き場を決めること（試験用のホームでも本番のログへ書かない）、利用者のホームを gkill_server と同じ順（HOME → HOMEDRIVE+HOMEPATH → USERPROFILE）で決めること、ログの場所（`--background_job` の仕事はサーバと別のファイルにする。同じだと、動いているサーバのログを消す）、`--background_job` の取り除き方と受け付けない名前、失敗時に見せる末尾の行 |
| `gkill/main_test.go` | デスクトップアプリ（go-astilectron）エントリポイント。登録するサブコマンドの集合を固定し、サーバ版だけの `idf` / `mcp` が無いこと。起動の前に `MigrateBeforeAppStart` を `InitGkillServerAPI` より先に呼ぶこと、起動の失敗が `gkill_log.Fatal` を直接呼ばず `exitWithStartupError`（Windows ではメッセージボックス）を通ること（ソース走査。gkill.exe はコンソールを持たず、直接呼ぶと「何も起きない」に見える） |
| `gkill_server/main_test.go` | HTTP サーバエントリポイント。登録するサブコマンドの集合（`mcp` / `generate_plugin_cache` / インストーラーが呼ぶ `setup` / `plugin` / `autostart` / `install_tools` / `generate_semantic_cache` を含む19本）を固定する。「1つでもあれば緑」ではなく集合で見るので、`AddCommand` を1行落としても気付ける |

## テスト内容

- **CLI オプション**: 各フラグのデフォルト値検証、フラグ解析
- **ログ**: レベル別（none/error/warn/info/debug/trace/trace_sql）のファイルルーティング、統合+分割出力、JSON静的フィールド、サイズ/世代数による回転
- **ゴルーチンプール**: プール生成、並行タスク実行、`runtime.NumCPU()` 準拠のプールサイズ
- **エントリポイント**: cobra コマンド登録。登録するサブコマンドの集合（gkill_server は `idf` / `mcp` を含む19本、gkill は含まない13本）を固定する
- **タイムゾーン**: Android で libc へ端末のゾーンを教える経路。展開済み絶対パスを渡すこと、tzdata の候補順、SQLite と Go の壁時計が食い違ったときの Error 1行（時間帯検索が黙って0件になる唯一の痕跡）
- **タグ付け**: `add_tag` のルール JSON の復号と検証・`rep_types_in_sidebar` の展開・差分計算・タグ行の組み立て（ランダム UUID）。稼働中サーバへの HTTP 部分は httptest のモックで応答判定（本文の `errors` 優先・非2xx の扱い・上限超過）を固定する
- **プラグインキャッシュ構築**: `generate_plugin_cache` の対象選択・利用者の実在確認の順序・子プロセスの結果分類。プラグインバイナリの代わりにテストバイナリ自身を再exec して（`dao/reps` のプラグインテストと同じ方式）、フラグの受け渡しと stdout / 終了コードの扱いを実プロセスで固定する
- **スキルの置き場**: `SkillsDir` の既定値（`$HOME/gkill/skills`）と、`--gkill_home_dir` / `GKILL_HOME` から `<home>/skills` へ派生すること（消えても何も言わずに既定へ落ちる 1 行の回帰点）
- **起動行**: Android が標準出力から拾う `Access your record space at : <URL>` の 1 行。プロトコルとポートは設定 DB ではなく実際の待ち受け（`--disable_tls` / `--address` 込み）に従う

## 実行方法

```bash
cd src/server && go test ./gkill/main/...
```

または:

```bash
npm run test_server
```
