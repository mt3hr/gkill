# gkill_server_api テスト仕様

## 概要

`gkill/api/gkill_server_api/` パッケージのテスト。`gkill/api/` から移動された HTTP API ハンドラ層（handle_*.go 実装112ファイル）に対する統合テストを含む。テストファイルは全101本（うち handle_*_test.go は32本）。

## テストフレームワーク

Go `testing` パッケージ

## テストファイル一覧

| ファイル | テスト内容 |
|---------|-----------|
| `gkill_server_api_test.go` | API ハンドラ統合テスト（全エンドポイント。ルート表 `apiRoutes` を本番と同じ `registerAPIRoutes` で登録するので、本番と同じ認証ラッパーを通る）。`TestAuthMiddleware_RejectsInvalidSession` は表から機械的に対象を組み、認証つき全経路とハンドラ内で自己認証する7経路が不正セッションを 401 で拒むこと。初回起動で自動生成されるサーバ設定が `127.0.0.1:9999` + ローカルアクセスのみ許可であること（`TestNewGkillServerAPI_FirstRunDefaultsAreLocalOnly`）を含む |
| `handle_get_shared_kyous_test.go` | 共有ページ（認証なしの公開エンドポイント）の共有スコープ検証。共有条件に一致するKyouが0件のとき、実体データまで含めて1件も返さないこと（キーワード以外の条件で0件になった場合も含む。ID絞り込みを外すと実体取得は条件を解釈しないため全件返ってしまう）。画面が保存した形の条件（語は `keywords` にだけある）でも、一覧と共有ファイルの許可の両方がワードで絞られること（ADR-0119） |
| `handle_get_shared_kyous_time_only_test.go` | 「タスク時間のみ」の共有が、題名・ボード名・ほかの記録・タグ・位置情報・済みかどうかを応答に入れず、ファイルも配信しないこと。期間の無い共有の位置情報が、記録の期間に絞られること。共有の設定が保存・取得まで残ること |
| `handle_export_kyou_html_test.go` | rykv / mi の HTML 出力。**利用者の Google Maps の API キーが出力 HTML に一度も現れないこと**（漏れても画面は普通に出るので、気づけるのはこのテストだけ）。列が1本も無い / null の列 / 未知の画面 / 未知のメディアの指定 / 未知の出力の形 / メディア無し＋同名フォルダの組み合わせを、収集を始める前に弾くこと。セッション無しでは出力できないこと。出力用のひな形 HTML が embed に無いビルドでは、この API だけがひな形が無い旨のエラーを返すこと。`screen` の値の埋め込み、Mi 出力時の `mi_board_struct` の絞り込み、付随データフラグの制御、同名フォルダの ZIP 出力。ワードで絞った列を出力したとき、条件から外れた記録がファイルに入らないこと（ADR-0119）。「タグ」を含めない出力に、選んでいたタグ名が条件にも設定のツリーにも残らず、集まる記録は変わらないこと。チェックを外した検索語が、埋め込みにも HTML・ZIP の全文にも残らないこと |
| `export_bundle_merge_test.go` | 複数列の収集結果を重複なく1つにまとめる `exportMerger`（同一 ID+UpdateTime の重複除去、更新時刻が違う複数バージョンの保持、GPSLog の時刻＋座標による重複除去、空スライス維持） |
| `export_rekyou_targets_test.go` | リポスト（ReKyou / MiReKyou）の参照先を多段（最大3段）まで埋め込み、循環参照で無限ループしないこと |
| `export_plugin_html_test.go` | 出力 HTML へのプラグイン本文の埋め込み（`IncludePluginContent=false` で問い合わせないこと、通常 rep や埋め込み済みのキーのスキップ） |
| `export_html_render_test.go` | 出力 HTML の組み立て。記録の本文に `</script>` があっても埋め込みの script が割れないこと（encoding/json のデフォルトの HTML エスケープ `\u003c/script\u003e` に依存している）、表題が `<title>` でエスケープされること、ja 以外のときだけ i18n が差し込まれること、差し込み先の無いひな形を弾くこと、保存できないファイル名を作らないこと |
| `export_media_test.go` | 出力 HTML のメディアと本文の埋め込み。**サムネイルのキーがクライアントの `build_media_url` と一字一句同じであること**（外れても例外は出ず、出力 HTML がその画像を取りに通信する）。`/files/{rep}/{rel}` の分け方、本文を埋め込む対象の判定がクライアントの `is_text` / `is_markdown` と同じであること、`data:` URI に書く種別、`collectExportMedia` のモード別動作・容量の上限を超えたときの `dropped` の記録と警告・同名フォルダ（sidecar）・欠損ファイル警告 |
| `export_config_struct_test.go` | 出力 HTML へ埋め込む ApplicationConfig の木（タグ・記録保管場所・端末・記録種別・Mi ボードツリー）から、**チェックされていなかったノード・出力対象外のボードを取り除くこと**。表示を止めるだけでは足りず、木に残っていれば出力に含めなかったタグ名・rep 名・ボード名が渡した相手に読まれる。親ノードは中身が残らなければ一緒に消えること、絞っていない列（nil）が1つでもあれば取り除かないこと、非 nil の空配列は「0件指定」であること、端末は rep 名から導く規則がクライアントと同じであること。埋め込む条件からタグの条件だけを外すこと（Not で裏返る条件は0件指定にする・画面だけが持つ項目を残す）。使っていない検索語だけが、組み合わせた条件の中も含めて空になること |
| `export_sidecar_test.go` | 「HTML ＋ 同名フォルダ」の出力。フォルダの中のファイル名は内容ハッシュ＋元の拡張子で、**元のファイル名をそのまま使わない**（Windows のパス長・使えない文字・ZIP の中の文字化け・実ファイル名そのものが個人情報になりうること。ADR-0713）。同じ内容が1エントリになること、ZIP を開き直してエントリ名が ASCII の英数字だけであること、並びが安定していること |
| `get_kyous_word_filter_test.go` | ワード検索の型別の判定規則と除外語の適用経路。Lantana は気分値・Nlog は金額・KC は数値・Mi はボード名でも当たること、ID は7文字以上の語の前方一致だけ（途中の部分一致では当たらない）で除外語は ID を見ないこと、除外語が付随テキスト経由にも適用されること、語なし・除外語だけは「絞り込まない全体から引く」（参照先に除外語がある ReKyou も消える）こと、空文字・空白だけの語では絞り込まないこと |
| `nlog_amount_integer_test.go` | 支出の金額は整数だけ。`add_nlog` / `update_nlog` が小数（`1.5`・`-2.5`）や指数表記（`1e3`）の金額を書き込みの手前で 400 の要求の不備（ERR000035 / ERR000074）として返し、何も書かない・バージョンを増やさないこと、負の整数（返金）は書けること |
| `get_kyous_regressions_test.go` | 記録取得の回帰。プラグイン検索失敗が警告として返ること（エラーにしない）、実行中の指定が無いときは実行中で絞らないこと、打刻タグでの絞り込みが記録側のタグ指定なしでも働くこと、期間の前から後まで続く打刻の間の記録が「状況」で出て「ではない」で出ないこと |
| `gzip_middleware_test.go` | API応答のgzip圧縮。`Accept-Encoding` を見て圧縮すること、対象外パスや非対応クライアントには圧縮をかけないこと、ストリーミング応答がそのまま届くこと。圧縮器を使い回しても、同時に来た要求の本文が混ざらず（途中の panic・切断を混ぜる。CI は `-race` でも実行する）、応答を返し終えたあとの書き込みがエラーになること。`BenchmarkGzipSmallResponse` は毎回作る形と確保量を比べる |
| `gkill_server_api_rate_limit_test.go` | ログインレート制限テスト（IP別カウント、ウィンドウ期限、IP抽出） |
| `filter_local_only_test.go` | 「この PC から直接か」の判定（`isTrustedLocalRequest`。接続元と、各転送ヘッダの値あり・空・複数）、ローカル限定のときトンネル越しの画面は 403 で `POST /api/login` の中継だけ通ること、HTTP の MCP の OAuth ログインがデフォルトの設定で通ること、ブックマークレット用のフラグが付いたセッションでもトンネル越しは `open_file` を使えないこと、ブックマークレット用セッションのフラグを付け直すこと（ADR-0717） |
| `local_only_access_cache_test.go` | 「ローカルアクセスのみ許可」の値を覚えて使い回す仕組み（ADR-0726）。2回目からは DB を読まないこと、「ローカルのみ」に変えた直後の外からの要求が必ず断られること（このプロセスからの変更。値を読んでいる途中の変更と、ファイルの更新時刻もサイズも変わらない変更を含む。同じファイルを別に開いた DAO からの変更は、更新時刻かサイズが変わる場合だけ）、30 秒で読み直すこと、読めなかった結果は覚えないこと、包んでいない DAO では覚えないこと。判定1回あたりの確保が減ることも数えてログに出す |
| `first_registration_redirect_test.go` | 初回登録の画面への転送（ADR-0725）。期限内のトークンは変えないこと、期限切れなら出し直して新しいトークンでパスワードを決められること、別の端末・転送ヘッダ付きの要求では送らず出し直しもしないこと、並んで開いても全員が同じ使えるトークンを受け取ること、登録が済んだ後は触らないこと |
| `close_bind_address_test.go` | `isLoopbackOnlyBindAddress` の待受アドレス判定（ホスト部が空・`0.0.0.0`・`[::]`・LAN は全インターフェース扱い、`127.0.0.0/8`・`[::1]`・`localhost` はループバック）と、`server_config.DefaultListenAddress` / `DefaultIsLocalOnlyAccess` がループバック限定であること（ADR-0708） |
| `handle_get_idf_kyou_by_relative_path_test.go` | Markdown 相対リンクの IDFKyou 解決ハンドラ（同一 Rep 内解決、パストラバーサル防止） |
| `handle_zip_cache_file_serve_test.go` | `/zip_cache/` の利用者分離（他人のキャッシュを読めないこと、ユーザーごとに分かれていない旧レイアウトを配信しないこと、`../` / `..%2F` で抜けられないこと、セッション無し・不正セッションの拒否）と、利用者ファイル配信のセキュリティヘッダ（後述）、ZIP展開物一覧の種別フラグ（`TestBuildZipEntriesMediaFlags`、後述） |
| `handle_browse_zip_contents_replaced_test.go` | 同じ名前のまま ZIP を差し替えると、新しい中身と新しい URL が返ること（展開先の名前がパスだけで決まっていたときは、古い中身が出続けた）。キャッシュの管理ファイルを `/zip_cache/` から配信しないこと（ADR-0232） |
| `unused_cache_schedule_test.go` | 使われなくなったキャッシュの定期的な整理（ADR-0232）。記録先を読み込んでいない利用者のサムネイルには触らないこと・30日目に消えること・サーバの停止と一緒に終わること・画面からキャッシュを消した後に前の日付を引き継がないこと・切り離された rep があるときに意味検索のデータを消さないこと・意味検索の使わなくなった分は頼まれたときだけ消すこと |
| `handle_reset_password_test.go` | パスワードリセットのセッション検証（後述） |
| `handle_set_new_password_test.go` | リセットトークンの期限切れを汎用の失敗と区別して返すこと（後述） |
| `handle_update_account_status_test.go` | ログイン中のアカウント自身を無効化させないこと（後述） |
| `handle_update_server_configs_test.go` | サーバ設定の更新でサーバを起動し直すのは、設定を書き込めたときだけであること。管理者でない利用者・形の違う JSON・証明書が無い TLS の設定・書き込みの失敗では止まらない（要求を読む前に停止を予約していたので、管理者でない利用者が失敗する要求を送るだけで全員の接続が切れていた） |
| `handle_update_account_passwordless_local_login_test.go` | 「同じ PC ならパスワード不要」のフラグの付け外し（3テスト。ADR-0715）。管理者は付け外しでき、付けたフラグは有効・無効の切り替え（update_account_status）でも消えないこと、管理者でなければ弾くこと、存在しない利用者は TargetAccountNotFoundError |
| `auth_session_cache_test.go` | 認証の結果を覚えて使い回す仕組み（ADR-0718）。2回目からは DB を引かないこと、ログアウト・利用者の全セッションの削除・アカウントの無効化（このプロセス）と、別のプロセスに見立てて同じファイルを別に開いた DAO からのセッションの削除・アカウントの無効化の直後の要求が必ず拒まれること、期限の判定は覚えた値で毎回かかること、30 秒で引き直すこと、包んでいない DAO では覚えないこと、見つからなかった結果は覚えないこと。認証1回あたりの確保が減ることも数えてログに出す |
| `same_pc_login_test.go` | 同じ PC からのパスワードなしログインと自動ログイン（ADR-0715）。「同じ PC」の条件（ループバック・転送ヘッダなし・Host がループバック名・Sec-Fetch-Site が same-origin・Origin の一致）を1つずつ欠いた要求が通らないこと、パスワード不要のフラグがある利用者は同じ PC から空のパスワードで入れて、フラグが無い・Sec-Fetch-Site が無い（MCP の中継と同じ形）・転送ヘッダ付き・別サイトの Origin では入れないこと、リセット待ちはフラグがあっても入れないこと、自動ログインはフラグがあって管理者でない利用者がちょうど1人のときだけセッションを出し、0人・2人・同じ PC でない要求には出さない（エラーにもしない）こと、自動ログインの回数制限が手動のログインと別枠であること |
| `account_flag_preserved_test.go` | 製品コードで `account.Account{...}` を項目ごとに組み直している箇所がすべて `AllowPasswordlessLocalLogin` を書いていることのソーススキャン（1テスト）。書き忘れると、パスワードの再発行・設定や有効・無効の切り替えのたびに、エラーも出ずにフラグが消える |
| `get_device_cache_test.go` | デバイス名キャッシュ（`sync.Once` による `GetAllServerConfigs` 呼び出し削減）の検証 |
| `plugin_content_html_cache_test.go` | プラグイン本文HTMLキャッシュ（TTL・件数上限・singleflight による同時要求の集約）の検証 |
| `plugin_attachments_test.go` | プラグインの写真・動画（ADR-0328）。実際に起動したプラグインから分けて受け取った中身が元どおりになること、認証（403 / 401）と無いもの（404）、形式の判定とダウンロード扱い、途中で失敗・変化した中身をつなぎ合わせないこと、HTML 出力の本文への埋め込み。縮小（ADR-0329）: `thumb` の大きさと合わせ方、縮小できない写真は元のまま・動画は 500、一時ファイルが残らないこと |
| `utils_ssrf_test.go` | `httpGetBase64Data` の SSRF 対策（スキーム制限、内部アドレス拒否、サイズ上限、タイムアウト） |
| `get_kyous_tag_filter_test.go` | タグ絞り込み（AND / 「タグ無し」仮想タグ、強制非表示タグを2経路のどちらで取っても同じ結果になること。強制非表示タグはキャッシュ ON / OFF の両方で確かめる） |
| `get_kyous_tags_of_remaining_kyous_test.go` | タグの読み方（全部読む・名前で絞る・残った記録に付いたタグだけ読む）と、本検索をタグの付け先に狭めるかによらず、「タグの条件を外して検索し、決まりどおりに1件ずつ選んだ結果」と記録も並びも同じこと（ADR-0138）。キャッシュON/OFF、期間・語・mi・ID の指定、AND / OR、「タグなし」、非表示タグ、名前や付け先を変えたタグ、削除したタグ、リポストを、種を固定した乱数で組み合わせる。あわせて、後からのタグの読み取りに失敗したら検索もエラーになること、記録と打刻の両方が全部のタグを使うときも読むのは1回だけなこと、本検索がタグの付いた記録だけを調べること |
| `get_kyous_rep_filter_test.go` | rep名での絞り込みを**キャッシュ有無の両方**で。`UpdateCache` の**前後で2回**見るのが要点で、追加直後はキャッシュ表の `REP_NAME` が空のため「空の行は残す」分岐で全部残り、そこだけでは許可リスト側の分岐を一度も検証できない |
| `handle_commit_tx_atomic_test.go` | `/api/commit_tx` が「全部書くか、何も書かないか」であること（キャッシュON/OFF）。kc と本文が空の kmemo を同じ tx に積んで commit すると ERR000419 で返り kc も残らないこと、成功時に `committed[]` が全件を返し temp を消費すること（同じ tx_id の再 commit でバージョンが増えない）、既存 TimeIs を tx で更新して discard しても検索に出続けること（tx 中に最新バージョンのアドレス表を進めると消えていた） |
| `handle_delete_kyou_cascade_test.go` | `/api/delete_kyou_cascade`（ADR-0636。画面と MCP の連鎖削除の共通実装）。付随するタグ・テキスト・通知と、参照するリポスト・タスク化（とそれに付いたタグ）をまとめて消し `deleted[]` に全部返すこと、追加と同じ秒に消しても新しいバージョンが最新になること、多段の参照をたどり、削除済みのリポストはたどらないこと、循環参照・自己参照で止まること、深さの上限を超えたら何も消さずに ERR000451、起点にできない種別・無い記録・削除済みをそれぞれ ERR000450 / ERR000448 / ERR000449 で断ること、検索結果での data_type 名（`mirekyou_create`）で起点を取り違えないこと、通知の履歴に削除済みのバージョンが出ること。キャッシュ ON / OFF の両方。確認画面用の `/api/get_delete_kyou_cascade_targets` が返す一覧と、実際に消えるものが同じであること、呼んでも何も消えないこと（ADR-0721） |
| `restored_home_test.go` | バックアップを別のフォルダへ復元して起動し、書いた記録が元のホームへ入らないこと（ADR-0233） |
| `notification_service_test.go` | 新しいホームでは通知サービスがオンで公開鍵が返ること、オフにすると公開鍵が空になること（画面はこれを見てブラウザの通知の許可を求めない） |
| `get_kyous_tx_rep_filter_test.go` | `commit_tx` で確定した記録が rep絞り込みを通ること（キャッシュON/OFF）。一時リポジトリの合成rep名がキャッシュへ入ると、メモ帳構文で書いた記録だけが一覧から丸ごと消える |
| `handle_get_kyous_mcp_test.go` | MCP用の記録取得（大量IDでの分割、応答形状、日付のみのカーソルがその日の 00:00 として扱われること） |
| `get_kyous_mcp_revalidate_test.go` | cursor で取る2ページ目以降の Mi 再検証（ADR-0621）が失敗したとき、ページ全体を失敗にせず warnings を1行足して batch をそのまま返すこと。期間の条件に依存する種別（Mi / MiReKyou）が無いページは検索しないこと |
| `handle_get_kyous_mcp_v2_test.go` | get_kyous_mcp v2 の回帰（複合カーソルの書き出しと読み戻し、受け付けと拒否、count_only / group_by、データ型・数値・作成/更新アプリのリクエストレベルフィルタ、未知値の警告、残件数の意味）。プラグインIDは任意文字列なので「ID側に `::` が含まれる」ケースを必ず含める。付随 TimeIs から削除済みを除外すること（`livePlayingTimeIsCandidates`）と、「その瞬間に走っていたか」の判定が `playing_time` の SQL と同じ意味であること（`timeIsCoversMoment`）、tag / text / notification が自分自身のIDを返すこと |
| `handle_get_kyous_mcp_data_types_prune_test.go` | data_types による rep の絞り込みで返る記録が変わらないこと（絞り込みの有無で、キャッシュ ON/OFF・語・除外語ごとに順序込みで一致）と、`query.ids` があるときは絞り込まず実在する ID を「一致なし」と警告しないこと（ADR-0116） |
| `handle_get_rep_infos_mcp_test.go` | `/api/get_rep_infos_mcp` の回帰。rep_types に使える値の一覧が API から取れること、付随データ rep の列挙、索引をいつ更新したか（`indexed_at`） が載ること、セッション必須であること |
| `get_kyous_text_id_calendar_test.go` | 付随テキストに当たった記録の ID 引き直しが利用者の期間を守ること（ADR-0117。キャッシュON/OFF）。期間内の kmemo と Mi は出て期間外は出ない、期間なしなら全部出る、本文の除外語で消える |
| `attached_timeis_overlap_test.go` | 記録に付く「その時刻に動いていた打刻」（ADR-0131。キャッシュON/OFF）。MCP の記録取得を新しい順・古い順、1件ずつ・まとめて取っても同じ打刻が付くこと、開始と終了の時刻ちょうどを含むこと、終了していない打刻、関連する記録でも件数が同じこと |
| `get_gps_log_all_period_test.go` | `/api/get_gps_log` の `is_all_period`（日付を見ずに全部返す）と `max_points`（両端を残して減らす）。どちらも省略したら日付の範囲の点をそのまま返すこと（ADR-0433） |
| `get_gps_log_find_query_test.go` | 位置情報を検索条件で絞ること（ADR-0436）。`/api/get_gps_log` の `find_query`（状況・時間帯・曜日・場所・組み合わせと Not。点から決められない条件では除かない）、続けて合った範囲 `matched_ranges`、`ignores_calendar`、不正な条件のエラー、省略したときは今までどおりの応答。共有ページと HTML 出力で、条件の外の点を渡さないこと、判定を作れなければエラーにすること |
| `shared_attached_timeis_scope_test.go` | 共有ページと HTML 出力に付ける打刻の範囲（ADR-0727）。選んでいないタグ・非表示のタグの付いた打刻と、一覧のどの記録とも時刻が重ならない打刻の題名が、応答のどこにも入らないこと。組み合わせ・期間のある Not・期間ごとに違うタグでも同じこと。リポストの参照先の打刻を、ほかの記録に付けないこと。期間の前から後まで続く打刻を「状況」で選んだとき・除いたときに渡る記録と打刻 |
| `handle_upload_gps_log_files_test.go` | `/api/upload_gpslog_files`。base64 の末尾の `=` が0・1・2個のどれでも、`=` を付けない形でも、拡張子が大文字でも取り込めること、読めないファイルを 400（ERR000149）で断ること |
| `get_kyous_map_filter_test.go` | 地図条件（`map_latitude` / `map_longitude` / `map_radius`）の結果を実際の GPX フォルダの rep で固定する（キャッシュON/OFF）。期間あり・開始だけ・期間なし（GPX を全部読む）で同じ記録が残り、半径0は絞り込まない。GPS を本検索と並行に読む変更（ADR-0117）で結果が変わらないことの基準 |
| `get_kyous_period_of_time_test.go` | 時間帯フィルタの狭い範囲（09:00〜10:00）。「その日の何秒目か」の指定（MCPの仕様）と epoch の指定（Webの仕様）が同じ結果になること、SQL 経路と Go 経路（`--cache_in_memory` の ON/OFF）で結果が一致すること |
| `response_status_test.go` | エラーコード別 HTTP ステータス（`message.HTTPStatusOf`）が実応答に出ることの end-to-end 確認。401/403/400/409、成功時は 200 のまま、panic は 500+gzip、認証本文の過大は 413・読み取り失敗は 500 で、いずれも JSON 本文が返ること |
| `broken_rep_warning_test.go` | 読み込めない書き込み先以外の rep があるとき、Web検索は既存の警告メッセージ、MCP検索は `warnings` を返し、利用可能な rep の結果は維持すること。MCPの通常・`count_only`・`group_by` の全経路で警告が消えず、`partial` は警告と独立して false のままであること |
| `response_status_guard_test.go` | ソーススキャンによる検査。JSON ハンドラのエンコード行の直前に `writeErrorStatus` があること（既存ハンドラのコピペでこの1行が抜けると、そのエンドポイントだけ異常時も 200 へ戻る）、免除リストのファイルが実在すること、ミドルウェアがステータスと JSON 本文を書くこと |
| `response_status_log_test.go` | 失敗した応答の1行ログ（`writeErrorStatus`）。ステータス→ログレベルの対応（5xx=Error / 401・403 を Error にしない）、成功時は1行も出さないこと、エラーコード・メソッド・パス・ユーザIDが載ること。深部のエラーは Debug 側にあり、デフォルトログレベルではこの1行が障害を知る唯一の手がかりになる |
| `auth_middleware_capped_test.go` | 無認証経路のボディ上限（±1バイト境界・413 の JSON 本文）、スローボディの読み取り期限、ルート表の無認証経路がすべて上限つき（`bodyAuth` / `bodyUpload`）で、上限の無い `wrapNoAuth` 相当が GET の配信1本だけであることを名前で確かめる（F-002）。加えて accessLog の `responseRecorder` と gzip の `gzipResponseWriter` が `Unwrap` を持つこと —— どちらかが欠けると `http.ResponseController` が元の接続に届かず、読み取り期限が本番の経路でだけ、エラーも出ずに無効になる（コンパイル時アサーションも両ファイルに常設） |
| `auth_middleware_upload_test.go` | アップロード経路の本文の読み方（ADR-0722）: 先の上限までの本文はそのまま渡る、超える本文はログインできないと続きを読まずに断る（セッションが無い・知らない・先頭に無い）、ヘッダか本文の先頭のセッションなら全体を読む、全体の上限は 413、セッション ID は JSON の最上位のキーだけから取る |
| `tls_self_signed_cert_test.go` | 「オレオレTLSファイル生成」の証明書（`selfSignedCertTemplate`。ADR-0723）: 名前が `localhost`・`127.0.0.1`・`::1` で CA のフラグと critical な名前の制約が付くこと、その鍵でほかの名前（ほかのサイト・LAN のアドレス）を署名しても信頼されないこと |
| `private_ipv4_test.go` / `private_ipv4_windows_test.go` | 共有のリンクに使う LAN のアドレス。プライベート IPv4 だけを並びを変えずに選ぶこと、動いていないインタフェースとループバックを使わないこと、Windows への1回の問い合わせで集めたものが、標準ライブラリで集めたものと並びまで同じこと、受け取る領域が足りないときに取り直すこと |
| `open_command_exec_test.go` | 「フォルダを開く」「ファイルを開く」のコマンドの組み立て（`newOpenCommand`）。先に空白で分けてから名前を入れるので、空白を含む名前も1つの引数のまま届く（このテストのバイナリを起動して確かめる）。Windows は値だけを引用符で囲む（`explorer /select,"…"`、ルートの末尾の `\` は重ねる） |
| `api_routes_test.go` | ルート表（`gkill_server_api_address.go` の `apiRoutes`）が唯一の定義元であることを確かめる4本。`validateAPIRoutes` が重複・`/api/` 以外・無認証 POST で上限なし・認証つきに上限指定を拒むこと、`HandleXxx` をリフレクションで列挙した結果と表の双方向の比較（免除は PathPrefix 配信の `HandleFileServe` / `HandleZipCacheFileServe`）、各 `handle_*.go` の doc コメント `// POST /api/xxx（wrapXxx）` が表のパス・メソッド・認証区分と一致すること、100 ルートの認証区分とボディ上限を1件ずつ書いた golden（表だけ直すと失敗する。ADR-0709） |
| `handle_add_urlog_skip_wiring_test.go` | ソーススキャンによる検査。`handle_add_urlog.go` が `FillURLogFieldSkipping` へ `request.SkipFetchMetadata, request.SkipFetchFavicon` をこの順で渡すこと。両方 bool なので入れ替えてもコンパイルも既存テストも通り、MCP の「両方 false なら外向き通信なし」という仕様が、エラーも出ずに守られなくなる（reps 層のテストはハンドラを通らない。実HTTP取得のテストは safefetch の SSRF 対策と干渉するため置けない） |
| `urlog_page_not_fetched_test.go` | ブックマークのページを取得できなかったときの警告に付ける理由。時間切れ・状態コード・接続できないを分け、分からないエラーでは理由を足さない |
| `handle_urlog_bookmarklet_page_test.go` | ブックマークレットの中継ページの言語。設定画面で選んだ言語の Cookie → ブラウザの `Accept-Language`（地域を外した言語名・訳の無い言語は飛ばす）→ en の順で選び、`<html lang>` と3つの文言（保存中・保存した・失敗した）をその言語のロケールから出すこと。文言を script へ置くときに `</script>` を閉じさせないこと |
| `handle_browse_zip_contents_test.go` | ZIP 展開（`extractZip`）の正常系と、圧縮爆弾の拒否、展開後の総量の上限（10GB）の境界 |
| `handle_submit_kftl_text_test.go` | KFTL の再送の重複を防ぐキー、作成された記録の `created[]` 返却（途中失敗では何も残らず空）、利用者の書き間違い（ERR000416）が不正行ごとに行番号・行テキスト付きで積まれ HTTP 400 になること（解釈フェーズの失敗では正しい行も保存されない）、繰り返し「？？」で**書き込まれた**打刻の開始・終了が起点からの日付で年が変わらないこと、支出の `？`行の時刻がタグにも乗ること（Wear / MCP が通る Go 経路の年チェック）、要求の `create_app` が書き込まれた記録の `create_app` / `update_app` に載り、無指定と空白は `gkill_kftl` になること（Wear の `gkill_wear`）、打刻終了（`ーえ` / `ーたえ` 系）が同じ題名・タグの実行中のうち開始時刻が最新の1件だけを終え、削除済みを触らず、検索タグを Tag 行として書かず、`？時刻` を前に書くとその時刻で終わること（cache_in_memory の両方。ADR-0509）、要求の `time_zone` の時間帯で書いた日時を読み、送らない・読めない名前ならサーバの時間帯で読むこと（ADR-0512） |
| `new_account_dnote_test.go` | 新しいアカウントの集計ビューの最初の定義（支出・収入・気分・支出の店ごとの内訳）。作った人の言語で題名が入ること、項目の ID を毎回発行すること、使う型の名前が画面の集計の実装にあること（ADR-0234） |
| `upload_photo_taken_time_test.go` | 上げたファイルの記録の日時。写真に撮影日時（EXIF）があればそれ、無い・ありえない日時・写真でないときはファイルの更新日時 |
| `handle_parse_kftl_text_test.go` | `/api/parse_kftl_text`。書き間違いが HTTP 200 のまま `invalid_lines`（行番号・行テキスト・文面）に載ること、タグ・ボード名・件数の列挙と記録ごとのタグの組 `tag_groups`（タグの無い記録は入れない）、何も書かれないこと、空が `null` ではなく `[]` で返ること、繰り返しブロックの書き間違いも載ること |
| `kftl_idempotency_test.go` | 再送の重複を防ぐキーの処理済み一覧（`markDone` 後の処理済み判定、TTL が切れたら再び実行できること、`markDone` 時の GC） |
| `file_in_other_rep_test.go` | 書き込み先ではない rep にあるファイルの記録を編集しても、元のファイルが開けること。編集・削除・復元・キャッシュの作り直し・再読込、書き込み先に同じ名前の別のファイルがある場合、共有ページの許可、ZIP、相対リンク、MCP、HTML 出力、rep を読み込めない間の編集、場所を失った記録の回復（[ADR-0238](../../../../../documents/adr/0238-separate-record-rep-from-file-rep.md)） |
| `file_outside_rep_test.go` | ファイルの記録の名前が rep のフォルダの外（`../`・`..\`・絶対パス・展開すると `..` になる環境変数）を指していても、ZIP の中身・本文の検索・意味検索・MCP・配信・HTML 出力・「ファイルを開く」が外のファイルを読まないこと。その記録があってもほかの記録の検索と共有がエラーにならず、その記録を削除できること。外を指す名前への変更は 400 で断ること。サブフォルダのファイルは今までどおり読めること（[ADR-0728](../../../../../documents/adr/0728-never-read-files-outside-the-rep-folder.md)） |
| `shared_file_authz_test.go` | 共有経路のファイル配信の認可。共有クエリの結果に含まれるファイルだけを許可し、同一 rep 内のほかのファイルは 403 にすること（許可一覧との比較と URL パスの正規化） |
| `web_push_test.go` | WebPush 送信失敗（`webpush.SendNotification` が nil resp を返す）で panic しないこと |
| `handle_file_serve_test.go` | `/files/` 配信で `GetRepositories` 失敗が 500 になること。req_res を使わずファイル本体を返す経路で `response_status_guard_test.go` の免除対象のため、ここで直に固定する（403 を返すと、認可の失敗とサーバ障害をステータスから区別できない）。セッションが無効・期限切れなら 401、クッキーが無ければ 403 になること、実際のハンドラに MCP の `FetchFile` をつなぐとセッション切れを見分けられること（ADR-0639）。加えて `/files/` の利用者ファイル配信のセキュリティヘッダ（`TestFileServeSetsSecurityHeaders`、後述） |
| `web_manifest_theme_test.go` | PWA の manifest（`/manifest.webmanifest`）が、同じ URL のまま Cookie のテーマに合った色の中身になること。テーマを切り替えたあとの確認で 304 にならず、新しい色が返ること |
| `embed_static_server_test.go` | embed した画面のファイルの配信（`embedStaticServer`。ADR-0905）。返す中身・状態コード・リダイレクト先が `http.FileServer` と同じこと（index.html の無いディレクトリの一覧だけは返さず 404）、ハッシュ付きの `/assets/` だけ `immutable` でほかは `no-cache`、`ETag` に 304、テキストだけ gzip で展開すると元と同じこと（画像・小さいファイル・Range 付き・gzip を受け付けない要求は圧縮しない）、HEAD |
| `handle_get_plugin_list_test.go` | `/api/get_plugin_list` が provides 宣言のあるプラグインに型別索引の統計（typed_index）と State / LastBuildError / LastAttemptAt を返すこと（「is_alive=true なのに0件」の理由を API から診断できるようにするため） |
| `handle_plugin_config_target_user_test.go` | プラグイン設定の認可（ADR-0714）。`/api/get_plugin_config_html` と `/api/post_plugin_config` は自分自身を対象にしても管理者でなければ `AccountNotHasAdminError` + HTTP 403 で弾くこと（設定の中身は取り込み元のフォルダ指定なので、画面を隠すだけでは API を直接呼び出せば通る）。`/api/get_plugin_list` は一般利用者も呼ぶので `target_user_id` が空なら通し、他人を指したときだけ弾くこと。実在しない `target_user_id` はエラーにすること（通すと `GetPluginManager` がその名前でマネージャを作り、それが残り続ける） |
| `handle_update_user_reps_test.go` | 存在しないユーザIDへのリポジトリ一覧更新が `TargetAccountNotFoundError`（ERR000413）+ HTTP 404 になること。認証経路の `AccountNotFoundError`（ERR000002）を混ぜるとクライアントの check_auth が操作した管理者をログアウトさせるため、コードを分けている |
| `close_user_repositories_test.go` | rep を閉じる2経路（`/api/reload_repositories` と、`close_database` 付きの `/api/logout`）がキャッシュ ON（本番のデフォルト）でも通り、閉じた後に開き直した rep で読み書きできること（キャッシュ ON/OFF の両方）。キャッシュ ON の MiReKyou は `UnWrap()` が自分自身を返すので、閉じるときに leaf のパスを `GetPath(ctx, "")` で求め直すと必ず失敗し、両方とも ERR000018 / 500 で止まっていた（ログアウトはセッションを消す前に戻っていた）。監視の付け外しが対になっていることは `dao/gkill_dao_manager_close_user_repositories_test.go`。再読込の後も、先に足してあった通知と後から足した通知が配信されること |
| `gkill_error_cause_scan_test.go` | ソーススキャンによる検査。`if err != nil` の中で組み立てる `message.GkillError` に `Cause` が付いていること（このパッケージと usecase）。`err != nil` を OR / AND で他の条件と繋いだ複合条件も対象（単体の `err != nil` しか見ないと、OR で繋いだ箇所の Cause 漏れを見逃す）。Cause が無いとそのエラーだけ reason が出ず、`gkill_error.log` の1行に cause が載らない |
| `success_message_scan_test.go` | ソーススキャンによる検査。成功の通知（`message.GkillMessage`）に、失敗の文言（`FAILED_` で始まるキー）を使っていないこと |
| `handle_add_without_write_rep_test.go` | 書き込み先 rep が無いまま `add_kmemo` すると、panic の 500 ではなく `WriteRepMissingError`（ERR000422）+ `error_kind=config` / `reason=write_rep_missing` で返ること（設定→保存先で直せると伝わる）。設定 DAO は「種別ごとに書き込み先1つ」を検査するので、DB ファイルを消して glob が何も見つけない状態を再現する |
| `handle_discard_tx_test.go` | `discard_tx` の失敗コードへの変換（`discardTxErrorCode`）。`errors.Join` でまとめたエラーから先頭の種別のコードを取り出すこと、`DiscardTxError` でない失敗と未知の種別は idf_kyou のコードになること、`reps.DiscardTx` が報告しうる13種別が表に載っていること |
| `handle_commit_tx_error_code_test.go` | `commit_tx` の失敗コードへの変換（`commitTxGkillError`）。temp rep の読み出し失敗が種別別のコード（ERR000320〜331・401）で返り `Cause` に元の error を持つこと、読み出し以外の失敗・未知の種別・書き込み先の未設定は ERR000419 にまとめ、書き込み先の未設定は reason `write_rep_missing` になること。表の13種別の網羅 |
| `security_headers_middleware_test.go` | `securityHeadersMiddleware`（`Serve()` のルータにしか掛からず、ハンドラのテストハーネスは通らない）。`X-Content-Type-Options` / `X-Frame-Options` / `Referrer-Policy` の3つが付くこと、ミドルウェアが**先**にデフォルトを置き経路側（`withUserContentSecurityHeaders`）の `Set` が最終値になること、外側で先に付いた値はデフォルトで上書きしないこと |
| `handle_skill_mcp_test.go` | MCP の Skills 拡張でスキルを受け取るクライアントの検証処理を、実物の gkill_server のルータと MCP をつないで再現する（`TestSkillsOverMCPPassClientVerification`。ADR-0640）。`skills/list` が返した digest・size・frontmatter が、`resources/read` で取った全ファイルの中身と一致すること。片方だけのテストでは、どこかで値を整形したときのずれが見えない |
| `handle_skill_test.go` | スキル API（ADR-0634）の一連の流れ（`TestSkillAPI_Flow`）。md 単体のアップロードが付属ファイルを残すことと、`include_manifest` で digest と frontmatter が返る（省けば欄ごと無い）ことも見る（ADR-0640）。画面の「zip をアップロード → `dry_run` で計画だけ → 置き換え → 表示 → ダウンロード → 削除」と MCP の「読む → `revision` 付きで書く」を、HTTP ステータスとエラーコードまで確かめる。`dry_run` が書かないこと、`zip_base64` は data URI のプレフィックスが無くてもよく空は 400、`path` を省くと SKILL.md とファイル一覧、テキストは `content`・バイナリは `content_base64`・`max_bytes` 超えは省くこと、無いファイルの `get_skill` は 404 / ERR000431、ダウンロードした zip をそのまま上げ直すと変更なし、`write_skill_file` が `revision` で意図しない上書きを防ぐこと、置き換えの計画に追加・削除・変更が出ること、不正な zip は理由とパスつきで 400、他の利用者からは見えないこと、削除は SKILL.md 単独は不可でファイル単位とスキル丸ごとができること、不正なスキル名は 400 |
| `semantic_search_test.go` | 意味検索と並び順（ADR-0118・0120・0121）を HTTP で一通り確かめる（22テスト）。`testdata/tiny` のモデルを使い、近さは登録するベクトルで決める。近さが下限以上の記録が全部残ること、下限の境界と優先順位（検索条件 → 利用者の設定 → 標準の値）、`semantic_top_k`・`semantic_max_per_text`、期間・タグなど他の条件が先に適用されること、型ごとの対象の文とリポストの元の文、編集・削除・付随テキストの変更で未作成に戻ること、条件で絞った未作成の文、モデルが無い・読めないときは0件と警告、モデルのバージョンが違う登録は 409・形式が不正な登録は 400 で1件も保存しないこと、付随打刻の検索に条件を渡さないこと、MCP のページ送りで順位を振り直さず重複も抜けも無いこと、`create_apps` などの絞り込みが先に適用されること、一致した文、検索の状態の各値、全部の並び順、条件の違う cursor と範囲外の値を断ること、共有の拒否、利用者ごとの分離 |
| `semantic_plugin_test.go` | プラグインの本文を意味で探す（4テスト。ADR-0133）。テストの exe 自身を、本物と同じ手順（manifest.json と標準入出力）でプラグインとして起動する。画像のモデルが無くても一覧に出ること、組み込みの種類の記録は出ないこと、意味検索・類似検索・MCP で見つかること、更新時刻の変わった記録だけを作り直すこと、応答しない間はデータを消さないこと、種類に合わない区切りを断ること、`no_cache` が画面用のキャッシュを読まず書かないこと |
| `semantic_similar_test.go` | 似た記録（`similar_kyou_id`。ADR-0126）。条件を起点には使わず結果だけに適用すること、起点を除き同じ文の別の記録は残すこと、部分の多いファイル、文と画像を比べないこと、ほかの利用者の記録・消した記録・空の ID が同じ「見つからない」になること、モデルを読み込まないこと、無効のとき、ページの途中で起点が変わったとき |
| `semantic_cache_run_test.go` | 画面からの意味検索用のデータの作成（6テスト。ADR-0137）。子プロセスを起動する関数を差し替えて、開始・停止・報告を API ごしに確かめる。ログイン中の利用者の分だけに効くこと、ほかで始まった作成も止められること、二重に始めたとき・ほかの利用者の分を作成中・モデルが無いときのエラーコード、`-` で始まる利用者 ID をオプションと読ませない引数、前回のログを1つ残すこと |
| `get_kyous_combination_test.go` | 条件の組み合わせ（ADR-0134）を HTTP で一通り確かめる。1条件ずつ検索して合わせた結果と同じになること（キャッシュ ON/OFF）・形の誤りは400で、初めの文が条件の組み合わせの誤りだと分かること・MCP のページ分けと場所の付いた警告・意味検索・共有の範囲が広がらないこと。Not の付け外しと、残る記録 |
| `get_kyous_in_turn_test.go` | 重い検索・軽い検索・組み合わせの検索を同時に送っても、1本ずつ送ったときと同じ記録が同じ並びで返ること（ADR-0139）。順番と待ち時間は `usecase/kyou_search_queue_test.go` が確かめる |
| `get_kyous_mcp_unknown_tags_test.go` | MCP の記録取得でタグを指定したときの「そんな名前のタグは無い」の警告。変更前の判定（全部のタグの一覧と比べる）をテストの中に残し、警告の文・並び・件数が同じことを、大文字と小文字の違い（全角・İ・ſ を含む）・綴り違い・タグの ID・消したタグ・名前を変えたタグ・プラグインのタグ・同じ秒の2つのバージョン・「タグなし」・条件の組み合わせ・乱数のデータで比べる。実在する名前だけなら全部のタグを読まないこと、33個以上・キャッシュ無効・読み取りの失敗では一覧で確かめること |
| `skill_errors_test.go` | `skillStoreGkillError`（dao/skills の判定用のエラー → エラーコード）の対応表。9種類の判定用のエラーそれぞれが、そのまま・`DetailError` で包んだもの・`fmt.Errorf("%w")` でさらに包んだもの（ハンドラが渡す形）の3通りで同じ 4xx のコードに変換され、`message.HTTPStatusOf` のステータスと `error_kind` が期待どおりで、`Cause` に元の error が残り、`reason` が付かないこと（判定用のエラーは `fs.ErrNotExist` を包まない決まり）。補足（どのパスが悪いか）は判定用のエラーのときだけ文言に添え、ハンドラの前置き（利用者ID等）は漏らさないこと。判定用でないエラー（`errors.New`・変換先の無い `ErrInvalidUserID`・単独の `fs.ErrNotExist`）は 6 本の API ぶん操作ごとの失敗コード（500・`error_kind=server`）になり、補足を添えないこと。switch の case を1行消しても build も vet も通り、その判定用のエラーだけが 500 になる（目立たない）ので1つずつ確かめる |

`response_status_test.go` は認証中の `GetRepositories` 失敗も対象にする。既存の `ERR000018` を本文に残し、
HTTP 500 と Error ログへ同じ失敗が伝播することを、DAOを意図的に閉じた状態で検証する。

## テスト内容

### `gkill_server_api_test.go`（統合テスト）

- **データ型別 CRUD**: 全12データ型（Kmemo, Mi, TimeIs, URLog, Nlog, Lantana, KC, Tag, Text, Notification, ReKyou, MiReKyou）の Add / Update / Delete / Get
- **MiReKyou（既存Kyouのタスク化）**: Add / Get / Update に加えて、
  ターゲットのKyouを論理削除するとMi画面の検索から除外されること
  (`TestHandleGetKyous_MiReKyouResolvesTarget`)、
  MiReKyouだけのボードもボード一覧に出ること
  (`TestHandleGetMiBoardList_IncludesMiReKyouOnlyBoard`)
- **存在しないIDへの更新**: 全13型とも `NotFound*Error` を返す
  (`TestHandleUpdate*_Nonexistent_ReturnsError`)。
  ユースケース側の存在チェックを書き込みの後ろに置くと到達できず、
  更新のつもりが新規レコードを作って成功を返す
- **通知の更新・削除**: `TestHandleUpdateNotification_ChangesContent` /
  `TestHandleUpdateNotification_MarksDeleted` は `--cache_in_memory` の
  **true / false 両方**で回す（`useCacheInMemory(t)`）。
  本番のデフォルトは true でRepsがキャッシュ実装に差し替わるため、
  片方だけ通る不具合が実際にあった（キャッシュ実装の `GetNotification` の
  バインドのずれで `ERR000280`、および集約マップのキー誤りで更新前のバージョンが残る）。
  データ層を触るハンドラテストは両モードで回すこと。
- **セッション管理**: ログイン、セッション検証、アカウント管理、セッション有効期限切れ検出（ERR000373）
- **認証ミドルウェア**: `TestAuthMiddleware_RejectsInvalidSession` が
  ルート表（`apiRoutes`）から機械的に対象を組み立て、セッションを要求する全認証経路
  （`wrapAuth` / `wrapAuthRepos` およびハンドラ内で自己認証する7経路）について
  空セッション / 不正セッションを1つのフィクスチャで検証する。
  いずれも `AccountSessionNotFoundError`（HTTP 401）を返すことまで確認する。

  > エンドポイントごとに `Test*_InvalidSession` / `Test*_RequiresSession` を分けると、
  > 1本ごとにサーバとDAO一式をグローバルmutex下で起動するため、テスト時間が大きく延びる。
  > 検証対象は全て同じ認証経路なので、フィクスチャを1回だけ作る形に集約している。
  > エンドポイント単位の粒度は `t.Run` のサブテスト名で維持している。
- **トランザクション**: 複数操作の一括処理
- **GetKyous 複合クエリ**: ワード検索、タグフィルタ、リポジトリフィルタ、カレンダー範囲、Mi チェック状態、複合条件
- **特殊エンドポイント**: GetKyousMCP, SubmitKFTLText, UpdateCache, BrowseZipContents
- **ZIPブラウズ**: BrowseZipContents エンドポイントのセキュリティテスト（パストラバーサル防止、Shift_JISエントリ名デコード、アトミック展開、zip_cache ファイルサーブ）
- **名前リスト**: ボード名一覧、タグ名一覧、リポジトリ名一覧
- **履歴**: タグ履歴、テキスト履歴、通知履歴
- **設定**: サーバ設定読み書き、アプリケーション設定更新、ユーザリポジトリ更新

### `handle_get_shared_kyous_test.go`（共有ページ）

`/api/get_shared_kyous` は `wrapNoAuth` で登録された **セッション不要の公開エンドポイント**。
共有IDさえ知っていれば誰でも呼び出せるので、「共有対象として保存した検索条件に一致する
Kyou だけが返る」ことが唯一の防御になる。これが守られないと共有していないライフログが
第三者に見えるため、漏洩側を重点的に確認している。

- **共有スコープ**: 共有条件に一致するKyouだけが返り、一致しないKyouが混ざらないこと
- **未知の共有ID**: 空文字 / でたらめな文字列 / 未登録UUID でエラーになり、Kyouが0件であること
- **共有の取り消し**: 共有情報を削除したあと、同じ共有IDで取得できなくなること

加えて、共有情報そのものの **所有者の扱い** を3本で固定している。
閲覧側は保存されたレコードの `user_id` をそのまま使って対象ユーザーのリポジトリを開くため、
「誰の共有として保存されるか」がそのままアクセス範囲になる。
作成・更新・削除の3経路すべてで、セッションの利用者以外の共有に触れないことを確認する
（`addSecondAccount` で admin とは別の一般アカウントを作って検証する）。

- **作成時の所有者**: リクエスト本文の `user_id` に他人を指定しても、保存される所有者は
  セッション側になり、他人のライフログが共有ページに出ないこと
  (`TestHandleAddShareKyouListInfo_IgnoresRequestUserID`)
- **他人の共有の更新拒否**: 共有IDを知っているだけの別ユーザーが検索条件を広げられないこと
  (`TestHandleUpdateShareKyouListInfo_OtherUsersShareIsRejected`)
- **他人の共有の削除拒否**: 同じく別ユーザーが共有を取り消せないこと
  (`TestHandleDeleteShareKyouListInfos_OtherUsersShareIsRejected`)

更新・削除は「存在しない」と「所有者が違う」を同じエラーコードで返す。
区別すると共有IDの存在有無を問い合わせるオラクルになるため、意図的に揃えている。

### 利用者ファイル配信のセキュリティヘッダ

`/files/` と `/zip_cache/` は、取り込んだファイルやZIPの展開物を
拡張子から決めた Content-Type で同一オリジンから配信する。
展開時に拡張子の許可リストは無いので、受け取った `.cbz` にHTMLやSVGが
入っていればブラウザはそれをHTMLとして解釈する。
セッションクッキーはクライアント側のJSが `document.cookie` で書いており
`HttpOnly` を付けられないため、同一オリジンでスクリプトが動くと読み出せてしまう。

`withUserContentSecurityHeaders`（`utils.go`）がルート側で
`X-Content-Type-Options: nosniff` を全部に付け、`Content-Security-Policy` を拡張子で3通りに付ける
（判定は `userContentSecurityPolicy`）。`sandbox` はドキュメントとして読み込まれたときにだけ働くため、
`<img>` や `<video>` のサブリソースとしての表示には影響しない。

- `.html` / `.htm` / `.xhtml`: `sandbox allow-scripts allow-downloads allow-modals`。スクリプトは動くが、
  `allow-same-origin` が無いので文書は opaque origin になり、gkill のクッキーにも localStorage にも触れない（ADR-0711）
- それ以外（`.svg` を含む）: `sandbox`。中のスクリプトは実行されない
- `.pdf`: 付けない。付けると opaque origin になり Chrome の内蔵PDFビューワが無効化されて、
  新しいタブでの表示がダウンロードになってしまうため。`nosniff` は `.pdf` にも付き Content-Type は `application/pdf` に
  固定されるので、HTMLを `.pdf` にリネームして持ち込んでもHTMLとしては解釈されない

`TestZipCacheFileServeSetsSecurityHeaders`（`/zip_cache/`）と `TestFileServeSetsSecurityHeaders`（`/files/`、
`handle_file_serve_test.go`）が同じ表（`userContentHeaderCases`）でこれを固定する。HTML の CSP は文字列の完全一致で、
`allow-same-origin` を含まないことは別に見る。期待値は `utils.go` の定数を参照せず文字列で書く（定数を書き換えると期待値も動き、
緩めたことに気付けないため）。拡張子の大小（`upper.HTML` / `upper.PDF`）と `%2E` の表記（`encoded%2Ehtml`）も同じ判定になること。
実ブラウザで「スクリプトは動き、`document.cookie` と `localStorage` は例外になる」ことは
`src/client/__tests__/e2e/user-content-sandbox.spec.ts` が見る。
**ルート登録を `serve.go` と同じ形（ラッパー経由）にしないと検査されない**ので注意。
また `index.html` という名前は `http.FileServer` がディレクトリへ
リダイレクトしてしまうため、テストでは別名を使っている。

`TestBuildZipEntriesMediaFlags` は、ZIP展開物一覧の種別フラグ
（`is_image` / `is_text` / `is_video` / `is_audio` / `is_pdf`）が拡張子どおりに
立つことをテーブルテストで固定する。`.ts` が TypeScript（is_text）と
MPEG-TS（is_video）の両方に該当する既知の重複もここで文書化している
（クライアントはテンプレートの分岐順で is_text を優先する）。

### `handle_reset_password_test.go`（パスワードリセットのセッション検証）

`/api/reset_password` は `wrapNoAuth` で登録されており、認証をハンドラ自身が行う。
管理者権限があれば任意アカウントのリセットトークンを発行できるエンドポイントなので、
セッション検証が緩いと失効済みセッションや別用途のセッションから全アカウントを奪える。

`LoginSessionDAO.GetLoginSession` は「セッションIDがDBに存在するか」しか見ないので、
直接は呼ばず、他エンドポイントと同じ `getAccountFromSessionID` を通す。以下を固定している。

- **有効期限切れのセッション**: 期限を過ぎたセッションでリセットできないこと
- **ブックマークレット用セッション**: `ApplicationName` が `urlog_bookmarklet` の
  セッションでリセットできないこと。この値はブックマークレットのURLのクエリ文字列に
  載るため、ブラウザ履歴やブックマーク同期から漏れうる
- **無効化済み管理者**: セッションは生きたままアカウントだけ `IsEnable = false` に
  したとき、リセットできないこと
- **通常のセッションは成功する**: 上記3件が「そもそも常に失敗する」だけでないことを担保する
- **存在しない対象ユーザ**: 存在しないユーザIDへのリセットが `TargetAccountNotFoundError`（ERR000413）+ HTTP 404 になること

### `handle_set_new_password_test.go`（リセットトークンの期限切れ）

リセットトークンは発行から72時間で切れる。期限切れであることが伝わらないと、
利用者にはリンクが無効になったようにしか見えず、管理者に再発行を頼めばよいことに
気づけない。一方で「期限切れである」と答えてよいのはトークンが一致したときだけで、
総当たりに対してトークンの存在をもらしてはいけない。

- **期限切れ**: 一致するトークンが期限切れなら `ERR000408` を返し、パスワードは設定しないこと
- **不一致**: トークンが一致しないときは期限切れと返さないこと（従来どおり `ERR000247`）
- **期限内**: 期限内のトークンならパスワードが設定され、使い終わったトークンが消えること
  （上の2件が「そもそも常に失敗する」だけでないことの担保）
- **存在しない対象ユーザ**: 存在しないユーザIDへのパスワード設定が `TargetAccountNotFoundError`（ERR000413）+ HTTP 404 になること

### `handle_update_account_status_test.go`（自分自身の無効化）

管理者アカウントが1つしかない構成が普通なので、自分を無効化すると誰も管理画面に
入れなくなり、復帰手段がサーバと同じマシンでのCLI操作だけになる。
画面側でもチェックボックスを操作できなくしてあるが、APIを直接呼び出されても弾く。

- **自分の無効化**: `ERR000409` で弾き、アカウントが有効なままであること
- **自分の有効化**: 禁止しているのが無効化だけで、有効化まで禁止していないこと
- **存在しないユーザ**: `GetAccount` が「見つからない」をnilで返すため、
  nilチェックを消すとnilポインタ参照になる経路がエラーとして返ること。
  あわせて `TargetAccountNotFoundError`（ERR000413）+ HTTP 404 で返ること

### `gkill_server_api_rate_limit_test.go`（レート制限テスト）

- **レート制限**: 10回/15分のログイン試行制限、IP別独立カウント、ウィンドウ期限経過後のリセット
- **IP抽出**: IPv4/IPv6アドレスからのポート番号除去

## 実行方法

```bash
cd src/server && go test ./gkill/api/gkill_server_api/...
```

または:

```bash
npm run test_server
```
