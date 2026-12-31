# main テスト仕様

## 概要

CLI エントリポイントとユーティリティのテスト。共有 CLI ロジック、オプションフラグ、スキルの保存先の決まり方、Android が読み取る起動行、ログルーティング、ゴルーチンプール、各バイナリのエントリポイント、バッチ処理を検証する。

## テストフレームワーク

Go `testing` パッケージ

## テストファイル一覧

### 共有ユーティリティ (common/)

| ファイル | テスト内容 |
|---------|-----------|
| `common/common_test.go` | 共有 CLI ロジック（8テスト）。サブコマンド登録（idf / dvnf / version / generate_thumb_cache / generate_video_cache / clear_cache / remove_unused_cache / generate_plugin_cache / generate_semantic_cache / optimize / update_cache / reset_password / add_tag / mcp / migrate / install_tools / setup / plugin の3本 / autostart の7本 / ai_clients の4本が、決まった名前で、全部 RunE + SilenceUsage/SilenceErrors であること）の確認と、`clear_cache` の挙動固定 — `all` で全キャッシュディレクトリを消す / 単一モードで他を残す / `plugin` モードは plugin_cache だけ消す / `ClearPluginCache` が対象ユーザ以外を消さない / 危険な user_id を弾く |
| `common/generate_plugin_cache_test.go` | `generate_plugin_cache` サブコマンド（10テスト + ダミープラグイン用の `TestMain`）。引数が2つ未満なら usage を出すだけで `InitGkillServerAPI`（利用者の configs DB を開く）へ進まないこと、子プロセスの結果の分類（stdout 全体が `built` / `no_cache` に完全一致するときだけ成功。exit 0 で空 stdout・余計な出力・exit 2・exit 1 は失敗）、テストバイナリ自身をダミープラグインとして起動して `--gkill-build-cache` の受け渡し・stdout の受け取り・stdin nil（フラグを無視する旧バイナリでもハングしない）・終了コードの分類が通しで動くこと、対象の選択（`all` は発見順に全部・名前指定は完全一致1本・無い名前は利用可能名を列挙してエラー・0本は成功）、存在しない user_id と危険な user_id をプラグインのスキャンより前に拒否すること（`plugins/<typo>/` を作らない）、1本失敗しても残りを続けて `errors.Join` で返すこと |
| `common/remove_unused_cache_test.go` | `remove_unused_cache` サブコマンド（ADR-0232）。引数が足りない・未対応の種類なら初期化せずに使い方を出すこと、件数の出力、整理中でも `clear_cache` が終わること、1人が失敗しても残りの利用者を続けること、`--dry_run` で消さないこと、整理中のロックで `generate_plugin_cache` を失敗にしないこと |
| `common/install_tools_test.go` | `install_tools` サブコマンド（5テスト。ADR-1006）。ホームを環境変数 `GKILL_HOME` からは読まずサーバと同じに決めること（読むとサーバの見ない場所へ入れる）、`--list` がホームに何も作らないこと（インストーラーがインストールの前に呼ぶ）、何も入っていないときの `--remove` が成功すること、未対応の名前を拒むこと、`--list` / `--remove` / `--ignore_path` を同時に指定できないこと。ffmpeg と意味検索のモデルの取得・ハッシュの確認・展開・切り替えは `gkill/external_tools` のテストで確かめる |
| `common/generate_semantic_cache_test.go` | `generate_semantic_cache` サブコマンド（12テスト。ADR-0118）。モックのサーバを相手に、未作成の文が無くなるまで作ること、ルールの条件をサーバへ渡すこと、時間切れと Ctrl+C では計算が終わった分を送ってから終わること（時間切れは成功）、送ったのに未作成のままの文を計算し続けないこと、サーバのエラーを失敗として返すこと、ルールの検証を `add_tag` と共有し違うのはタグ名と「絞り込み無し」だけであること、サーバに断られた文だけを飛ばして続けること、引数の誤りとモデルが無いときの案内、無効なアカウントを対象にしないこと |
| `common/generate_semantic_files_test.go` | `generate_semantic_cache` のうち、ファイルの中・プラグインの本文・画像・録音を作る部分（15テスト。ADR-0123・ADR-0130・ADR-0133・ADR-0329）。残りの数をいつも種類ごとの全部の数と一緒に出すこと、種類を順番に少しずつ進めること、`--kinds` で選べること、開けないファイルとモデル側の失敗を分けて記録すること、画像は少しずつ送ること、時間切れで続きから再開できること、GPU が動かなくなったら同じ画像から CPU で続けること、プラグインの本文は画像のモデルが無くても作れること、続けて受け取れないプラグインだけを飛ばすこと、大きな添付の写真も縮小して計算し、受け取れない写真があっても文は作ること |
| `common/generate_semantic_prepare_test.go` | `generate_semantic_cache` のうち、計算している間に次のファイルを準備する部分（6テスト。ADR-0132）。GPU のときだけ、速さに合わせた数を同時に準備すること、計算する順と登録する内容が1件ずつのときと同じこと、同時のときだけの失敗を「開けなかった」と記録しないこと、それが続いたら1件ずつに戻すこと、本当に開けないファイルは記録すること、途中で止めても動いているものと一時フォルダーが残らないこと |
| `common/generate_semantic_text_test.go` | `generate_semantic_cache` のうち、文を CPU と GPU のどちらで計算するかの切り替え（6テスト。ADR-0136）。大量に作るときだけ GPU を使うこと、GPU が途中で失敗しても全部の文を1回ずつ送り「計算できない」と記録しないこと、Ctrl+C で止まること、画像の番で文用のプログラムを止めること |
| `common/generate_semantic_report_test.go` | `generate_semantic_cache` のうち、動いていることをサーバへ知らせる部分（7テスト。ADR-0137）。画面から止められたら計算し終えた分を送って失敗にせず終わり、`all` なら次の利用者へ進むこと、ほかで作成中の利用者を飛ばすこと、報告に失敗しても作り続けること、終わったことを Ctrl+C のときも知らせること、対象を選んだ実行は並べて動かせること |
| `common/add_tag_test.go` | `add_tag` サブコマンド（34テスト）。ルール JSON の厳格デコード（BOM・旧 `use_*` 形式・未定義のキー・末尾の余分な内容）、拒否する指定（絞り込み無し / `semantic_text` / 常に0件の空配列 / `keywords` / `update_cache` / 揃っていない地図3値 など）と通す指定を網羅した表、クライアントの `FindKyouQuery` の全キーを受けること（TS ソーススキャン）、`rep_types_in_sidebar` の展開（dvnf 名の3分割・端末での絞り込み・重複除去）、付与予定の重複排除、タグ行が呼ぶたびに違うランダム UUID で書き込んだアプリ名が `gkill_add_tag` であること（同じ入力から常に同じ ID を作る方式へ戻すと消したタグが付け直されない）、付与済み照会のクエリが `tags_and` を立ててタグ以外の条件はそのままにすること、httptest モックでの HTTP 応答判定（本文優先・409+ERR000056 も失敗・上限超過・警告メッセージの表示） |
| `common/fix_timezone_test.go` | Android で libc（SQLite の `'localtime'`）へ端末のタイムゾーンを教える経路（8テスト）。`InitGkillOptions` が libc へ渡すホームが環境変数展開済みの絶対パスであること（8339bd1b で直した不具合の再発防止。`GKILL_HOME` にも同じ値が入る）、`loadAndroidTZif` が候補パスを順に試し全部失敗なら理由を `errors.Join` で1つにすること、`checkSQLiteLocaltime` が不一致のとき両方の時刻表示と `hint` を Error 1行で残し（一致は Debug・検査失敗は Warn）起動を止めないこと、packed tzdata（AOSP の索引形式）から名前完全一致で TZif を取り出し、不正なヘッダ・範囲外・TZif でない中身を拒むこと、TZif が取れたら `$GKILL_HOME/tz/localtime` に置いて `TZ=:<パス>` を入れ同じ中身なら書き直さないこと、取れなければ POSIX 固定オフセット（`JST-9` / `IST-5:30` / `UTC0` / `<-05>+5`）を使うこと、未展開の `$VAR/gkill`（デフォルトの `--gkill_home_dir` の形）や相対パスを渡しても展開済みの絶対パスが `TZ` に入り CWD に文字どおり `$VAR` というディレクトリを作らないこと（空に展開されるなら POSIX の固定オフセットを使う。Termux で0件が続いた原因）、Android 以外では `TZ` を変えないこと。Android そのものは CI に無いので合成データで確かめる |
| `common/pprof_addr_test.go` | `GKILL_PPROF_ADDR` の待受がループバック（`localhost` / `127.0.0.1` / `[::1]`）のときだけ通り、`:6060`・`0.0.0.0`・LAN のアドレスでは pprof を起動しないこと（ADR-0716） |
| `common/gkill_options/option_test.go` | CLI フラグのデフォルト値（`--gkill_home_dir`, `--cache_in_memory`, `--goroutine_pool` 等）。1つの表 `TestDefaults` で全部を比べる。`SkillsDir` は `$HOME/gkill/skills`（未展開の文字列だけ。`GkillHomeDir` から決まる値は `common/skills_dir_test.go`） |
| `common/mcp_test.go` | `mcp` サブコマンドの登録とフラグの受け渡し（5テスト）。`--kind` / `--transport` / `--config` と `schema-budget --update` の存在、`--kind` の必須と検証、設定ファイルが初回に生成されること、選べる並び順がサーバの一覧と同じであること、親の `--log` は**明示されたときだけ** `MCP_LOG` / 設定より優先すること、`--gkill_home_dir` 未指定時だけ `GKILL_HOME` を使うこと、OAuth の状態ファイルが環境変数展開済みの `$GKILL_HOME/configs/mcp_oauth_<kind>_state.json` に置かれること。サーバ本体の動作は `gkill/mcp` のテストで確かめる |
| `common/migrate_test.go` | `migrate` サブコマンドと起動時のデータのバージョンの確認（8テスト。ADR-0224）。サーバの稼働中は移行せず止めるよう案内すること、`--dry_run` は稼働を確かめずに動くこと、止まっていれば移行すること、待受アドレスを接続先へ直す規則（全インターフェースはループバックへ）、起動を拒否するとき実行するコマンドを stderr に出すこと。migrate がこのホームの configs / backups を使い、書く前にサーバの稼働を確かめること、未移行のホームを起動できる状態にすること。書き込み先がホームの外を指していれば、「最新です」と `--dry_run` のときも件数とパスを知らせること（ADR-0233） |
| `common/warn_outside_home_test.go` | 起動時に「書き込み先がホームの外にある」と知らせる対象の選び方（ADR-0233）。この端末の、有効な書き込み先だけを、重複なしで名前順に返すこと |
| `common/gkill_options/home_path_test.go` | ホームの中かどうかの判定と `$GKILL_HOME/...` への変換（ADR-0233）。名前の前半が同じだけの隣のフォルダを中と見なさないこと、外のパスと変換済みのパスを変えないこと |
| `common/setup_test.go` | `setup` サブコマンド（23テスト。ADR-1004）。起動待ちは server_config.db を読み取り専用で開き、サーバが作り始めたばかりの DB に何も書き込まず、設定が揃えば接続先を返すこと（書くとサーバのバージョンの確認と競合し、新規のホームでサーバが異常終了した。ADR-0225）。実物の account.db を書き換えるモックのサーバ（httptest）を相手に、新規のクイックの手順の順序（止める → 移行 → タスクの登録 → 起動 → 待つ → admin のパスワード → 利用者を作る → フラグ → 利用者のパスワード）、新規のクイックのアカウントの用意が、本物のサーバを一時フォルダで起動して相手にしても最後まで通ること（モックだけでは、パスワードの設定でセッションが消えることを見落とした）、途中で止まった後にやり直しても誰も入れない利用者が残らないこと、2回目はアカウントへの書き込みが1回も無く管理者が外したフラグを戻さないこと、カスタムで admin が設定済みなら管理者パスワードを無視しフラグも作った利用者にだけ付けること、保守（keep）はアカウントの API を呼ばずプラグインの入れ替え先を一般の利用者（1人）から決めること、入力の誤りでは何も変えずに入力ファイルも消すこと、カスタムでもパスワードなしのフラグを付けるならパスワードを空にでき乱数のパスワードが入ること（フラグを付けないのに空なら何も変えずに止まること）、Windows の利用者名から利用者 ID を作る規則、入力ファイルの拒否する形、パスワードの SHA-256 がクライアントと同じ形であること。一般の利用者がもういるホームでは、クイックでもアカウントを作らず、パスワードもフラグも管理者も変えないこと（1人・2人・Windows の利用者名と同じ ID。無効な利用者だけなら今までどおり作る）、移行の前の古い account.db からも今いる利用者を見つけること、確かめられなければ何も変えずに止まること、初めてのインストールが今いる利用者のプラグインと config.json を消さないこと、`setup detect` の行の形と新規のホームで何も作らないこと。AI 連携の手順がアカウントの後に来ること、AI 連携の失敗でほかの手順を止めず最後に返すこと、未対応のアプリ名・種別を最初に止めること（ADR-1005） |
| `common/setup_plugin_language_test.go` | `setup --plugin_language`（3テスト。ADR-0323）。置いた同梱プラグインの config.json に、雛形を作らせてから language を書き足すこと、再インストールでは利用者の選んだ言語（空文字＝OS に合わせる、も含む）を戻さないこと、言語を渡さなければプラグインを起動せず config.json も作らないこと、雛形を作れなければ language だけの config.json を書かず setup も止めないこと |
| `common/ai_clients_stop_windows_test.go` | `ai_clients stop`（2テスト。うち1つは子プロセスとして動かすためのもの。Windows だけ。ADR-1005）。実際に子プロセスを起動し、同じ exe で `mcp` を動かしているものだけを止め、待ち受けるサーバ（`mcp` の無いコマンドライン）と場所の違う exe は止めないこと。AI アプリが起動した gkill が exe を使用中のままだと、インストーラーが上書きもアンインストールもできない |
| `common/ai_clients_test.go` | `ai_clients` サブコマンド（17テスト。ADR-1005）。一時ディレクトリを利用者のホームに見立て、実際の AI アプリの設定には触れない。JSON の既存のキーの並び・ほかの項目・BOM を保ち2回目は書かないこと、gkill が書いた内容のままの項目だけを消し利用者が書き換えた項目と gkill 以外の項目に触れないこと、起動中の Claude Desktop には書かないこと、候補の場所が複数あれば全部に書くこと、TOML のブロックの追加・置き換え・削除で元に戻り、TOML として読めなくなる書き込みをしないこと、ChatGPT・Codex がブロックの中に書き足すツールの許可を書き換えとは見なさずブロックごと消せること、TOML の文字列を書いて読み直しても同じ値になること、Claude Code は CLI で名前を `-e` より前に置き CLI が足すデフォルト値があっても書いた内容のままと見なすこと、入っていないアプリを並べないこと、setup の同期で外したアプリから消すこと、接続先の環境変数、Claude Desktop の実行ファイルの見分け方、`stop` が止めるのは `mcp` のコマンドラインだけであること |
| `common/setup_plugin_data_folder_test.go` | 取り込み元のフォルダとデータの入れ方（1テスト。ADR-0327）。置いた同梱プラグインにだけ用意させること、失敗したプラグインがあっても続けること、説明を画面の言語で受け取って1つのファイルに書くこと、アカウントを作り終えてから用意すること、プラグインを置かなかったときは書かないこと |
| `common/setup_plugin_archive_test.go` | `setup --plugin_archive_sources`（4テスト。ADR-0324）。デフォルトの config.json（`--gkill-print-config`）に `archive_sources` があるプラグインにだけ on / off を書き、無いものと置いていないものには触らないこと、フラグを渡さなければプラグインを起動しないこと、デフォルトの設定を取れなくても setup を止めないこと、`on` / `off` 以外の値を拒むこと |
| `common/plugin_install_test.go` | `plugin` サブコマンドとどのプラグインを入れておくかの決め方（9テスト）。入れ替えで exe と manifest だけを書き換え利用者の設定（config.json）を残すこと、選択どおりにする（挙げたものを入れ、挙げなかった同梱のものを外し、同梱でないものに触らない）、keep は入っているものだけを入れ替えること、未対応の名前が1つでもあれば何も入れないこと、形の正しくない同梱プラグインのフォルダ（name とフォルダ名の不一致・実行ファイル無し）を拒むこと、無いプラグインの解除が成功し危険な名前を拒むこと、解除で `source_archive/`（コピーした取り込み元のログ。ADR-0324）だけを残し、それが無ければフォルダごと消すこと、インストーラーのコンポーネントの一覧から名前を取り出すこと |
| `common/autostart_test.go` | `autostart` サブコマンド（13テスト。ADR-1004・ADR-1007）。ログオン時タスクの XML の要点（ログオン時のトリガ・対話トークン・最小権限・時間の上限なし・バッテリー駆動の条件なし・多重起動の無視・パスと引数を引用符で囲むこと）、作業ディレクトリを動いている OS に関係なく同じ結果で出すこと（CI の Linux でもドライブ直下や UNC のパスを Windows と同じように区切る）、UTF-16 の BOM 付きで書くこと、Windows の引数を引用符で囲む規則、XML を書いてから /Create して一時ファイルを消すこと、無いタスクの解除が成功すること、止めて待ち受けが閉じてから消す順序、待ち受けたままなら成功扱いにせず失敗すること。意味検索用のデータを毎日作るタスク: 午前3時・バッテリー駆動では動かさない・時間の上限が無いこと・最初の日時が登録時より後であることと起動用 exe へ渡す引数、`stop` と `unregister` が2つのタスクの両方に、データを作る側から順に働くこと（片方だけ残ると更新で exe を上書きできない）、登録がログオン時タスクに触らないこと、`status` の出力の形（インストーラーが読む）、どのコマンドラインをデータの作成中と判断するか |
| `common/mcp_local_session_test.go` | stdio の MCP の自己発行セッション（ADR-0638。7テスト）。使う条件（stdio・資格情報なし・接続先がループバック。HTTP・パスワードあり・ほかのホストでは使わない）、利用者の選び方と拒否（フラグなし・無効・リセット待ち・不明・候補が2人）、発行したセッションの端末欄 `mcp`・最小権限・期間と、終了時に全部消えること、フラグを外したら次の発行で拒否されること、利用者を決められなくても起動は止めずツール呼び出しで理由を返すこと |
| `common/password_admin_test.go` | `reset_password`（4テスト）。複数ユーザの途中で失敗しても成功したぶんの URL はその場で出すこと、表示言語が日本語でなければ見出しと有効期限を英語で出すこと（`cli_lang`）、全部失敗なら見出しを出さないこと、`issueLocalSession` が最小権限の短命セッションを発行し `refresh` で期限を延ばせること |
| `common/skills_dir_test.go` | `InitGkillOptions` が `SkillsDir` を `GkillHomeDir` から `<GkillHomeDir>/skills` に設定すること。`--gkill_home_dir` で別の場所へ向けたとき・環境変数を含むホームのとき・`--gkill_home_dir` 無しで `GKILL_HOME` を使う MCP の経路の 3 つとも、`NewGkillDAOManager` が `skills.NewStore` へ渡すのと同じ式（`filepath.Clean(os.ExpandEnv(...))`）で展開した先が `<home>/skills` になり、デフォルトの `$HOME/gkill/skills` にならないこと（プラグインへ渡す `GKILL_HOME` とも同じ場所を指す）。**この設定の 1 行を消してもビルドも vet も通り、`--gkill_home_dir` を別の場所へ向けた起動（Android の APK は必ず渡す）でスキルだけがエラーも警告も出さずに `$HOME/gkill/skills` へ置かれる** |
| `common/print_started_message_test.go` | `PrintStartedMessage` が標準出力へ出す起動行 `Access your record space at : <URL>`。Android の `MainActivity`（`SERVER_URL_LINE_PREFIX`）が同梱 gkill_server の標準出力から読み取って WebView で開く URL なので、その行が 1 行だけ出ること、TLS 無効なら `http`・有効なら `https`（ホスト部は捨ててポートだけ使う）・設定で有効でも `--disable_tls` なら実際の待ち受けと同じく `http` になること、`--address` の上書きは設定 DB ではなく実際に bind するポートを出すこと、パスワードが未設定の利用者の一覧（見出し・期限内の URL・期限切れの行・罫線）が Android の `PasswordSetupLines.kt` の読む形で出ること（ADR-1106）、Android の `parseServerUrlLine` と同じ受け付け方（`http` / `https` で `localhost:<port>`）で読めること。**プロトコルが実際の待ち受けと食い違っても Go 側にはエラーが出ず、Android だけがサーバに接続できない画面になる** |
| `common/gkill_log/log_level_source_scan_test.go` | ログレベルの規約のソーススキャン（4テスト。ADR-1001）。メッセージが `"error"` だけの `slog.Log` が無いこと、`defer` の `Close` のレベルが対象別に振り分けられていること、無視（if ブロック末尾のログ）が Debug でないこと、その許可リストが実際に使われていること |
| `common/gkill_log/no_eager_sql_format_test.go` | TRACE_SQL の引数を先行評価していないこと（`gkill_log.LogSQL` / `LogSQLQuery` 以外で SQL を整形して渡すと、レベルが低くても毎回文字列を組み立てる） |
| `common/gkill_log/child_env_test.go` | プラグインの子プロセスへ渡すログ設定（5テスト）。レベル名の解釈 `ParseLevel`、ディレクトリを作れないときに panic せず error を返しデフォルトロガーも router も差し替えない `InitNamedWith`、`ExportEnvForChildProcesses` → `ChildSettingsFromEnv` で同じ設定が渡ること、未設定はデフォルト・不正な値は Warnings に記録してデフォルト値を使う、`Init()` が3変数を書き出すこと（ADR-0313） |
| `common/gkill_log/gkill_log_named_test.go` | `InitNamed`（2テスト）。プレフィックスで統合 + レベル別 7 本の全部を開き静的フィールド `app` / 追加欄が全行に付くこと（本体の `gkill*.log` を1つも作らない = MCP の行が本体の error ログへ混ざらない）、`Init` 前の `Close` が無害なこと |
| `common/gkill_log/gkill_log_test.go` | ログレベル別ルーティング（error, warn, info, debug, trace, trace_sql）、統合ログとレベル別ログへの同時出力、静的 `app` フィールド、サイズ超過時の世代回転、回転無効化。Windowsで開いたファイルをrenameしない順序も実ファイルで固定する |
| `common/threads/threads_test.go` | ゴルーチンプールの生成・タスク実行・プールサイズ管理 |

### エントリポイント

| ファイル | テスト内容 |
|---------|-----------|
| `gkill_launcher/launcher_args_test.go` | ウィンドウを表示しない起動用 exe（5テスト）。渡された `--gkill_home_dir` からログの保存先を決めること（試験用のホームでも本番のログへ書かない）、利用者のホームを gkill_server と同じ順（HOME → HOMEDRIVE+HOMEPATH → USERPROFILE）で決めること、ログの場所（`--background_job` の仕事はサーバと別のファイルにする。同じだと、動いているサーバのログを消す）、`--background_job` の取り除き方と受け付けない名前、失敗時に見せる末尾の行 |
| `gkill_server/main_test.go` | HTTP サーバエントリポイント。登録するサブコマンドの集合（`mcp` / `generate_plugin_cache` / インストーラーが呼ぶ `setup` / `plugin` / `autostart` / `install_tools` / `generate_semantic_cache` を含む19本）を固定する。「1つでもあれば成功」ではなく集合全体を比べるので、`AddCommand` を1行消しても気付ける |

## テスト内容

- **CLI オプション**: 各フラグのデフォルト値検証、フラグ解析
- **ログ**: レベル別（none/error/warn/info/debug/trace/trace_sql）のファイルルーティング、統合+分割出力、JSON静的フィールド、サイズ/世代数による回転
- **ゴルーチンプール**: プール生成、並行タスク実行、`runtime.NumCPU()` 準拠のプールサイズ
- **エントリポイント**: cobra コマンド登録。登録するサブコマンドの集合（`idf` / `mcp` を含む20本）を固定する
- **タイムゾーン**: Android で libc へ端末のタイムゾーンを教える経路。展開済み絶対パスを渡すこと、tzdata の候補順、SQLite と Go の時刻表示が食い違ったときの Error 1行（時間帯検索が0件になるとき、原因が分かる唯一の記録）
- **タグ付け**: `add_tag` のルール JSON のデコードと検証・`rep_types_in_sidebar` の展開・差分計算・タグ行の組み立て（ランダム UUID）。稼働中サーバへの HTTP 部分は httptest のモックで応答判定（本文の `errors` 優先・非2xx の扱い・上限超過）を固定する
- **プラグインキャッシュ構築**: `generate_plugin_cache` の対象選択・利用者の実在確認の順序・子プロセスの結果分類。プラグインバイナリの代わりにテストバイナリ自身を再exec して（`dao/reps` のプラグインテストと同じ方式）、フラグの受け渡しと stdout / 終了コードの扱いを実プロセスで固定する
- **スキルの保存先**: `SkillsDir` のデフォルト値（`$HOME/gkill/skills`）と、`--gkill_home_dir` / `GKILL_HOME` から `<home>/skills` へ決まること（この 1 行が消えても、エラーも警告も出ずにデフォルトの場所が使われる）
- **起動行**: Android が標準出力から読み取る `Access your record space at : <URL>` の 1 行。プロトコルとポートは設定 DB ではなく実際の待ち受け（`--disable_tls` / `--address` 込み）に従う

## 実行方法

```bash
cd src/server && go test ./gkill/main/...
```

または:

```bash
npm run test_server
```
