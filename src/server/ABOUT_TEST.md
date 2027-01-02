# server テスト仕様

## 概要

Go バックエンドのテスト。2458テスト関数、398テストファイル、45パッケージで構成される。API ハンドラ統合テスト、DAO 層テスト、プラグインのサブプロセス管理テスト、プラグインSDKテスト、KFTL パーサテスト、CLI テストを網羅する。

## テストフレームワーク

Go `testing` パッケージ（インメモリ SQLite3 使用）

## パッケージ構成

```
src/server/gkill/
├── api/                     # API ハンドラ層
│   ├── gkill_server_api/         # 統合テスト（全エンドポイント。88ファイル）
│   ├── find_filter_test.go       # 検索フィルタ
│   ├── gkill_sample_data_test.go # 配布サンプルデータの現行コード互換性
│   ├── find/                     # クエリビルダー
│   ├── gpslogs/                  # GPS ログ解析
│   ├── message/                  # メッセージフォーマット・HTTPステータス表
│   ├── kftl/                     # KFTL パーサ (10ファイル)
│   ├── req_res/                  # 通信データの形式（JSONタグ名 / omitempty）
│   ├── safefetch/                # SSRF 対策の共有フェッチ
│   └── semantic_search/          # 意味検索のデータの保存と、並べ方・進み具合・件数を変えたベンチ (6ファイル)
├── usecase/                 # ユースケース層 (4ファイル。重い検索の順番待ち・write-through 反映・INSERT列ずれ・規約のソーススキャン)
├── mcp/                     # MCP サーバ（gkill_server mcp。51ファイル / 1222 の t.Run。別枠で数える → mcp/ABOUT_TEST.md）
├── plugin/                  # プラグイン作者向け SDK
│   └── sdk/                      # Run() の stdio ループ + 単独モード + EnsureConfig + ZIPスキャン + キャッシュDBパス + ワード判定 + ログ + chatview + configview + 多言語 (20ファイル / 147テスト)
├── dao/                     # データアクセス層
│   ├── gkill_dao_manager_test.go # DAO マネージャ
│   ├── account/                  # アカウント管理
│   ├── account_state/            # セッション・アップロード履歴
│   ├── server_config/            # サーバ設定
│   ├── user_config/              # ユーザ設定・リポジトリ定義
│   ├── share_kyou_info/          # 共有設定
│   ├── gkill_notification/       # 通知ターゲット
│   ├── hide_files/               # ファイル非表示
│   ├── migration/                # データを新しい形へ直す migrate の手順（ADR-0224）
│   ├── skills/                   # スキルのファイルストア（rep ではない普通のフォルダ。ADR-0634）
│   ├── sqlite3impl/              # SQLite3 ユーティリティ
│   ├── unused_cache/             # 使われなくなったキャッシュを30日後に消す共通処理（ADR-0232）
│   └── reps/                     # リポジトリ実装 (100ファイル)
├── dvnf/                    # DVNF ファイル管理 (3ファイル)
├── cli_lang/                # CLI の文言を日本語か英語から選ぶ (1ファイル)
├── external_tools/          # 外部ツール（ffmpeg / ffprobe / vips）と意味検索のモデルを探す・入れる (4ファイル)
├── semantic/                # 意味検索のモデルの計算 (1ファイル)
├── semantic_engine/         # 画像検索のモデルを動かす子プロセス (1ファイル)
├── content_extractor/       # ファイルの中身と、プラグインの本文の取り出し (2ファイル)
├── kyou_cursor/             # 検索結果のページの続きの位置 (1ファイル)
├── child_process/           # gkill が終わったら起動した子プロセスも終わらせる (1ファイル。Windows だけ)
└── main/                    # CLI エントリポイント (33ファイル)
    ├── common/                   # 共有ロジック・オプション・ログ・スレッド
    ├── gkill_launcher/           # Windows でウィンドウを出さずに起動する exe
    ├── gkill_server/             # HTTP サーバ
```

## テスト内容

| カテゴリ | テストファイル数 | 内容 |
|---------|----------------|------|
| API 統合 | 104 | 全データ型 CRUD、セッション管理、複合クエリ、特殊エンドポイント、HTML 出力（マージ・リポスト参照先・メディア・プラグイン本文・設定ツリーの絞り込み・レンダリング・同名フォルダ）、SSRF・レート制限、デバイス名キャッシュ、プラグイン本文HTMLキャッシュ、rep名絞り込み（キャッシュON/OFF・tx確定後）、タグ絞り込み、時間帯フィルタ、MCP用取得（cursor ページの Mi 再検証が失敗してもページ全体を失敗させず warnings を足すこと）、読めないrepのWeb/MCP警告、rep を閉じる2経路（reload_repositories・close_database 付きログアウト）がキャッシュONでも通ること、付随テキストに一致した記録の再取得が期間を守ること・地図条件の結果（キャッシュON/OFF）、認証時rep取得失敗のHTTP 500とErrorログ、無認証経路のボディ上限・読み取り期限（wrapNoAuthCapped）、ルート表（apiRoutes）とハンドラ・doc コメント・認証区分の比較、URLog登録の取得抑止フラグの受け渡しのソーススキャン、`if err != nil` の中の `GkillError` に `Cause` が付いていることのソーススキャン（usecase も対象。reason とログの cause の元）、失敗応答の1行に `reasons` / `causes` が載り中断だけの 5xx は Debug になること |
| 検索フィルタ・クエリ | 27 | `api/` 直下の検索フィルタ・タグ絞り込み・タグ名の比較・対象リポジトリ選択キャッシュ・rep名での結果絞り込み・MCP の data_types による rep の絞り込み・付随テキストの ID による再取得に渡す期間・地図条件の GPS を本検索と並行に読むこと・処理ごとの所要時間・並び替え（`sort_type` を含む）・rep種別の一覧の網羅 + `api/find/` のクエリビルダー・時間帯の秒解釈・検索語の正規化 + `api/find_word/` のワード判定（SQL とプラグイン SDK と揃える規則） |
| 埋め込み配信 | 1 | `embed.go` の `init()` が登録する `.webmanifest` のMIME型（登録を消すと `http.FileServer` が中身を見て `text/plain` で配ってしまい、PWAのmanifestが仕様どおりのMIMEでなくなる。ビルドもvetも通るのでここでしか気付けない） |
| サンプルデータ | 1 | 配布サンプル `resources/gkill_sample_data` の現行コード互換性（アカウント認証・自動ログインの対象が gkill_sample_data の1人だけ・rep定義14件のパス実在と種別・全件検索で主要repから記録が返る・秘密鍵が空で配布されている） |
| KFTL パーサ | 10 | Factory、Statement、Request Map、MiReKyou、NLog、時刻、ブックマークの URL のスキーム（ADR-0716） |
| req_res | 2 | 通信データの形式の検証5本（JSONタグ名・MCP DTO の omitempty・プラグインpayload）。旧「JSON変換テスト」は削除済み |
| safefetch | 1 | SSRF 対策の共有フェッチ11本（接続直前の実IP検査（リダイレクト先も）・スキーム/サイズ上限・画像寸法・2xx判定） |
| メッセージ・GPS | 8 | メッセージコード体系、`EnsureNotEmpty`、通信データの形（成功時 `[]`・`error_kind`・`reason`・`Cause` が漏れない）、エラーコード→HTTPステータス対応表、エラーコード→`error_kind`（全コード網羅・上書き表の実在・件数）、Go の error→`reason` の分類（modernc.org/sqlite が実際に返す CANTOPEN / NOTADB / READONLY / BUSY で確認・コードからのデフォルト・使う値の一覧）、端末固有情報の隠す処理、GPS ログ解析、地図の経路のために点を減らす処理（ADR-0433） |
| プラグインプロトコル | 1 | `gkill_plugin` の stdio メッセージ型 |
| ユースケース | 4 | 重い検索の順番待ち（ADR-0139）、write-through のキャッシュ反映、キャッシュ実装の INSERT 列と引数の対応、規約のソーススキャン（下記） |
| DAO 管理 | 16 | 閉じ始めた後に利用者の DB を開き直さないこと、プラグインへ渡す利用者のデータのフォルダの組み立て（ADR-0327）、使われなくなったキャッシュの整理（ADR-0232）、通知配信が配信済みのバージョンに書く更新の欄、通知の定期更新を閉じるとき goroutine が抜けるまで待つこと、GkillDAOManager ライフサイクル、rep を閉じるとき・構築に失敗したときにファイル監視を登録したとおりに外すこと（キャッシュON の MiReKyou を含む）、破損した索引DBを持つrepの扱い（切り離し、書き込み先のfail-closed、`IsEnable`が変わらないこと、失敗時のClose、rep名予測、個別/集約Errorログ、正常時の集約ログ抑止）、Git rep のディレクトリ限定 glob（非リポジトリの混入で全体を失敗させない）、IDF rep だけの読み込み経路（ADR-0307）、読むだけのディレクトリ rep に ID 表を作らないこと（ADR-0223）、manifest の data_type と provides の食い違いの警告（ADR-0317）、リポジトリ定義のパターン展開（rep_file_glob）、`-`・空白・`.`・日本語を含む利用者 ID でもキャッシュ ON の構築・検索・ボード名一覧が通ること、ホームと利用者 ID に `#`・`%41` が入っていても設定 DB・rep の DB をちょうどそのパスに作って開くこと |
| アカウント | 5 | アカウント CRUD、セッション、アップロード履歴 |
| 設定 | 4 | サーバ設定、「フォルダを開く」「ファイルを開く」のコマンドの初期値、アプリ設定、リポジトリ定義 |
| 共有・通知 | 4 | 共有情報 CRUD、通知ターゲット、Web Push の送り先の検査（https の公開されたホストだけ。ADR-0716） |
| スキル | 1 | 利用者が AI 向けに書くスキルのファイルストア `skills.Store`（rep ではない普通のフォルダ。ADR-0634）。名前の検証、パスの正規化、`joinWithin` で決めたフォルダの外へ出ないこと、zip の取り込みと dry_run の計画、削除 |
| データの移行 | 3 | `migrate` の手順と起動時の確認（`dao/migration`。ADR-0224）。バージョンを飛ばさない並び、未移行・ダウングレードの拒否、バックアップを取ってから移行すること、何度実行しても同じ結果になること、`--dry_run` |
| ユーティリティ | 16 | キャッシュを30日の猶予を置いて消す共通処理 `dao/unused_cache`（ADR-0232）、SQLite3 ユーティリティ（無いDBファイルを作らないこと・DB のパスを file: URI 用にエスケープして埋め込むこと（本体とプラグインのソーススキャンを含む）・バージョンの行の INSERT が同時に開いた別の接続と競合しても失敗しないことのソーススキャンを含む・ワード検索の LIKE から LOWER を外しても一致する行が変わらないこと）、ファイル非表示 |
| リポジトリ | 103 | `reps/` 直下100（13データ型の SQLite3 実装 + キャッシュ + 一時 + 作成・更新の欄を全層で書いて読み戻すことと SQL 列順のソーススキャン + プラグイン + プラグイン診断 + プラグインの GitCommitLog 型別アダプタ + デッドロック/ネスト並列回帰 + gitキャッシュUNIQUE + gitキャッシュが構築済みなら外れた ID で下層へ問い合わせないこと + extensions.worktreeConfig が有効な git リポジトリを開けること + GPS集約dedup + 最新版アドレスのrep名スキャン + URLog取得抑止フラグ + URLog の URL のスキーム（ADR-0716） + URLog のタイトル取得が og:title・twitter:title を代わりに使うこと + get_kyou のバージョン履歴がキャッシュrepを順に調べること + リポストタスクではない ID で元の DB を開かないこと + キャッシュ表に違う行だけを書くこと（ADR-0237） + 全部のタグを読まずに作るタグ名の一覧 + 検索中の rep 別所要時間 + gitの永続キャッシュの期間索引 + GPX のパース結果の表 + サムネイルの vips 経路・EXIF 回転・外部ツール引数・ベンチ + 互換動画の「変換不要」のマーク + ffmpeg が後から入ったときの振る舞い（ADR-1006） + 利用者 ID を含む表名の引用 + 動画のコマをまとめて取っても1コマずつと同じこと（ADR-0132））+ `reps/cache/`・`reps/rep_cache_updater/` の3 |
| ページの続きの位置 | 1 | `kyou_cursor`（`kyou_cursor_test.go`）。並び順ごとの cursor の読み書きと、条件が変わるとハッシュ値が変わること（ADR-0121） |
| DVNF | 3 | ファイル管理、CLI コマンドの引数解析、copy/move 共用 `copyFile` の実ファイル操作（内容一致・copyLastMod の mtime 保存） |
| CLI の表示言語 | 1 | `cli_lang`。表示言語の判定（いちばん好む言語だけを見る・`ja-JP` / `ja_JP.UTF-8` は日本語・`ja` で始まるだけの別の名前は日本語にしない）、判定は最初の1回だけ、判定用のエラーが `Error()` のときの言語で出て `errors.Is` で比べられること |
| 外部ツール | 6 | `external_tools`（`external_tools_test.go`・`semantic_model_test.go`・`install_all_test.go`・`semantic_image_device_test.go`・`semantic_text_device_test.go`・`compute_threads_test.go`。ADR-1006・ADR-1009・ADR-0130・ADR-0132・ADR-0136）。`all` の中身と飛ばすもの・vips・モデルの使い回しと、モックの https の配布サーバを相手に ffmpeg / ffprobe を入れる: 検証・やり直し・打ち切り・切り替えと後片付け・PATH との優先順・Termux・入れられない環境（glibc の古い Linux を含む）・削除・別のプロセスが入れたことに気付くこと・配布物の表の形。意味検索のモデルも同じ仕組みで入れる（どの環境でも同じもの・読めないモデルでは今までのバージョンが残る）。画像と文の計算に使う装置（GPU か CPU）と、使う CPU の数の選び方 |
| 意味検索 | 13 | モデルの計算 `semantic`（`model_test.go`。PyTorch の出力と一致すること・並行に使えること・破損したモデルを読まないこと。`gguf_test.go`。`llama-server` 用の形式への変換）と、データの保存 `api/semantic_search`（`vector_store_test.go`。追記・破損したファイルからの回復・使わなくなった分の片付け）・複数の対象の並べ方（`select_matches_test.go`）・付随テキストの文のキーを覚える処理（`attached_key_cache_test.go`）・ファイルごとの取り出し結果の索引（`file_index_test.go`）・データ作成の進み具合（`cache_status_test.go`）・いま動いているデータ作成の一覧（`runs_test.go`）、画像検索のモデルを動かす子プロセス `semantic_engine`（`semantic_engine_test.go`。テストの exe 自身を相手に、起動・GPU の一覧・やり取りの形・止まったときの区別）、ファイルの中身の取り出し `content_extractor`（`content_extractor_test.go`。形式ごとの場所の形・上限・破損したファイル・暗号化・展開すると巨大になる ZIP）と、プラグインの本文の HTML から見えている文字の取り出し（`html_test.go`）。検索としての動きは `gkill_server_api/semantic_search_test.go`・`semantic_files_test.go`・`semantic_similar_test.go`・`semantic_plugin_test.go`（API 統合に数える）。ADR-0118・0123・0125・0126・0133・0136・0137 |
| 子プロセスの後始末 | 1 | `child_process`（`child_process_windows_test.go`。Windows だけ）。gkill が強制終了されても、起動した子プロセスが残らないこと |
| CLI/Main | 37 | pprof の待受をループバックに限ること（ADR-0716）、共有ロジック（`clear_cache` の各モード・サブコマンド登録・`migrate` サブコマンドと起動時の確認を含む）、書き込み先がホームの外にあるときの注意とホームの中かどうかの判定（ADR-0233）、Windows インストーラーが呼ぶ `setup`（手順の順序と、何度実行しても同じ結果になること）・`plugin`（利用者の設定と保管したログを残す）・`setup --plugin_language`（言語は無いときだけ書く。ADR-0323）・`setup --plugin_archive_sources`（対応するプラグインにだけ書く。ADR-0324）・`autostart`（ログオン時と、意味検索用のデータを毎日作るタスクの XML・両方を止める順序。ADR-1007）とウィンドウなしの起動用 exe、オプション、ログ（子プロセスへ引き継ぐ環境変数と panic しない `InitNamedWith`、ログレベルの規約のソーススキャンを含む）、スレッド、エントリポイント（登録するサブコマンドの集合）、パスワード管理、add_tag バッチ（ルール JSON の検証・HTTP投稿と応答判定を含む）、generate_plugin_cache（テスト用プラグインをテストバイナリ自身で起動し、結果行の分類・stdin nil・利用者確認の順序・引数不足で usage だけを返すことを固定）、`generate_semantic_cache` が文を CPU と GPU のどちらで計算するかの切り替え（ADR-0136）、`install_tools` の引数とホームの決まり方（ADR-1006）、Android のタイムゾーン適用（展開済み絶対パスを渡すこと・packed tzdata の候補順・SQLite と Go の壁時計が食い違ったときの Error 1行）、MCP サブコマンドのつなぎ込み（OAuth 状態ファイルの保存先を含む）、stdio の MCP の自己発行セッション（ADR-0638）、AI アプリへの MCP 登録 `ai_clients`（gkill が書いたままの設定項目だけ消す・AI アプリが起動した gkill を止める。ADR-1005） |
| プラグイン SDK | 25 | `Run()` の stdio ループ（23本）+ `--gkill-build-cache` の単独モードと言語の書き足し・同梱プラグインのつなぎ込みのスキャン（8本）+ `EnsureConfig`（4本）+ ZIPスキャン（20本）+ 多言語（7本。ADR-0323）+ 取り込み元のログの保管（9本。ADR-0324）+ 見つからない取り込み元が消えたのか確かめられないのかの判定（10本。ADR-0325）+ 取り込み元のワイルドカードの展開（4本。ADR-0211）+ 裏の取り込みの間隔と設定を保存した後の取り込み（4本。ADR-0330）+ キャッシュDBパス（5本）+ ワード判定 `Query.MatchText`（3本）+ 検索条件の全体 `find_query` の受け取りと `MatchID` / `IDMatcher` / `MatchRep`（5本）+ Android で `time.Local` を端末のゾーンへ直すこと（2本。ADR-0319）+ gkill_log へのログ（8本。`LogDebug` がファイルだけへ出ること・`closeLogging` が何度呼んでも安全なことを含む）+ `chatview/` の本文 HTML（15本。head の決まりと postMessage キー集合・エスケープ・チップ・作業の経過・コードフェンス）+ `configview/` の設定画面 HTML（26本。head の決まりと CSS 変数の定義・postMessage キー集合・エスケープ・進捗の出し分け・フォームと保存スクリプト・Prose 記法） |

**合計 398 ファイル**（上表の合計。`node src/tools/verify_docs.mjs --list` が出す `goTestFiles` と一致する。
ずれたら `checkCounts` がエラーにする）。

## 規約のソーススキャン（`usecase/source_conventions_scan_test.go`）

製品コードを1行も実行しない、**ソースの書き方を検査するだけ**のテスト群。
どれも「外れても `go build` も `go vet` も通り、実行時にエラーも出ずに間違った結果を返す」
種類のズレなので、自動の検査でしか気付けない。

| テスト | 検査している規約 |
|-------|----------------|
| `TestWriteThroughCacheErrorIsNotDiscarded` | キャッシュ反映のエラーを `_ =` で捨てない |
| `TestPeriodOfTimeWeekOfDaysHasNilGuard` | `PeriodOfTimeWeekOfDays` を nil ガード無しで `len()` しない（nil を「7曜日ではない」と判定すると全件消える） |
| `TestNoUnreachablePackages` | どこからも import されないパッケージを残さない（バイト単位の複製が2重管理されていた） |
| `TestAggregateFindChunksIDs` | 集約リポジトリの Find 入口が `findChunkedByIDs` を通る（IDリストがSQLのバインド上限を超えると**エラーも出ないまま0件**になる） |
| `TestNoRepNameFilterInDaoReps` | `dao/reps` で `FindQuery.Reps` による絞り込みをしない（ReKyou/MiReKyou のワード委譲が利用者のクエリをそのまま渡すので、ここで絞ると未チェックrepに参照先を持つリポストが語句検索に当たらなくなる） |
| `TestCommitTxSetsRealRepNameBeforeWriteThrough` | `commit_tx` の13型すべてが、キャッシュへ書き戻す直前に実rep名を入れる（一時リポジトリ用の仮の名前が入ると、確定した記録が rep絞り込みから漏れる） |
| `TestCommitTxRestoresIDFTargetRepNameBeforeRealWrite` | IDF だけは `TargetRepName` を**実DBへ書く前に**戻す（一時リポジトリ用の仮の名前が入ると、実データに入っているファイルの所在が間違った値になり、`UpdateCache` でも直らない） |
| `TestWriteThroughSetsWriteRepName` | write-through の13型すべてが、キャッシュへ INSERT する直前に書き込み先repの実名を入れる（IDFKyou はリクエストが書き込み先を選ぶため除外。漏れた型は追加直後だけ rep絞り込みから消える） |
| `TestUsecaseAddUpdateGuardsWriteRepMissing` | `UsecaseContext` の `Add*` / `Update*` が本体で `writeRepMissingError(` を呼ぶ（書き込み先 rep が nil のまま `AddXxxInfo` を呼ぶと nil ポインタ参照で panic し、利用者には「内部エラー」しか出ない。新しい種別を足すときに忘れてもコンパイルもハンドラ経由のテストも通る） |

## 実行方法

```bash
npm run test_server
```

手動実行:
```bash
cd src/server && go test ./...
```

ベンチマーク（`go test` のデフォルトでは実行されない）:
```bash
cd src/server && go test -run '^$' -bench . ./gkill/api/
```
`api/` の `BenchmarkInclusiveTimeIntervalIndex` だけが対象。
TimeIs・位置情報の区間判定を総当たりから二分探索へ変えたときの効果を測るためのもので、
実装を戻したくなったときに数字で比べられるように残してある。

## 関連ドキュメント

| サブディレクトリ | テスト仕様 |
|----------------|-----------|
| `gkill/api/` | [gkill/api/ABOUT_TEST.md](gkill/api/ABOUT_TEST.md) |
| `gkill/api/gkill_server_api/` | [gkill/api/gkill_server_api/ABOUT_TEST.md](gkill/api/gkill_server_api/ABOUT_TEST.md) |
| `gkill/api/kftl/` | [gkill/api/kftl/ABOUT_TEST.md](gkill/api/kftl/ABOUT_TEST.md) |
| `gkill/api/req_res/` | [gkill/api/req_res/ABOUT_TEST.md](gkill/api/req_res/ABOUT_TEST.md) |
| `gkill/dao/` | [gkill/dao/ABOUT_TEST.md](gkill/dao/ABOUT_TEST.md) |
| `gkill/dao/reps/` | [gkill/dao/reps/ABOUT_TEST.md](gkill/dao/reps/ABOUT_TEST.md) |
| `gkill/usecase/` | [gkill/usecase/ABOUT_TEST.md](gkill/usecase/ABOUT_TEST.md) |
| `gkill/plugin/sdk/` | [gkill/plugin/sdk/ABOUT_TEST.md](gkill/plugin/sdk/ABOUT_TEST.md) |
| `gkill/dvnf/` | [gkill/dvnf/ABOUT_TEST.md](gkill/dvnf/ABOUT_TEST.md) |
| `gkill/cli_lang/` | [gkill/cli_lang/ABOUT_TEST.md](gkill/cli_lang/ABOUT_TEST.md) |
| `gkill/external_tools/` | [gkill/external_tools/ABOUT_TEST.md](gkill/external_tools/ABOUT_TEST.md) |
| `gkill/semantic/` | [gkill/semantic/ABOUT_TEST.md](gkill/semantic/ABOUT_TEST.md)（`api/semantic_search` も） |
| `gkill/main/` | [gkill/main/ABOUT_TEST.md](gkill/main/ABOUT_TEST.md) |
| `gkill/mcp/` | [gkill/mcp/ABOUT_TEST.md](gkill/mcp/ABOUT_TEST.md)（この表の件数には含めない。`verify_docs` が別枠で数える） |
