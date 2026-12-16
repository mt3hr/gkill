# reps テスト仕様

## 概要

全13データ型のリポジトリ SQLite3 実装テスト。CRUD 操作、キャッシュ層、一時リポジトリ層、キャッシュ更新処理を網羅する。

## テストフレームワーク

Go `testing` パッケージ（インメモリ SQLite3 使用）

## テストファイル一覧

### SQLite3 リポジトリ実装テスト（13ファイル）

| ファイル | テスト対象 |
|---------|-----------|
| `kmemo_repository_sqlite3_impl_test.go` | Kmemo（テキストメモ）リポジトリ |
| `mi_repository_sqlite3_impl_test.go` | Mi（タスク）リポジトリ |
| `lantana_repository_sqlite3_impl_test.go` | Lantana（気分値）リポジトリ |
| `time_is_repository_sqlite3_impl_test.go` | TimeIs（タイムスタンプ）リポジトリ |
| `ur_log_repository_sqlite3_impl_test.go` | URLog（ブックマーク）リポジトリ |
| `nlog_repository_sqlite3_impl_test.go` | Nlog（支出記録）リポジトリ |
| `kc_repository_sqlite3_impl_test.go` | KC（数値記録）リポジトリ |
| `tag_repository_sqlite3_impl_test.go` | Tag（タグ）リポジトリ |
| `text_repository_sqlite3_impl_test.go` | Text（テキスト注釈）リポジトリ |
| `notification_repository_sqlite3_impl_test.go` | Notification（通知）リポジトリ |
| `re_kyou_repository_sqlite3_impl_test.go` | ReKyou（リポスト）リポジトリ |
| `mi_re_kyou_repository_sqlite3_impl_test.go` | MiReKyou（リポストタスク）リポジトリ。5射影・板名フィルタ・履歴・最新データ位置 |
| `idf_kyou_repository_sqlite3_impl_test.go` | IDFKyou（ファイル）リポジトリ |

### 外部ソースを直接読むリポジトリ実装テスト（2ファイル）

SQLite3 を持たず、ローカルの git リポジトリや GPX ファイルをその場で読む実装。4層（interface → sqlite3 → cached → temp）の型に当てはまらない。

| ファイル | テスト対象 |
|---------|-----------|
| `git_commit_log_repository_local_dir_impl_test.go` | git コミットログ（ローカルディレクトリ直読み）。削除フラグ付きなら該当なし、ID 指定の意味論（未指定=全件 / 非nil空=0件 / 実ハッシュ=1件）、期間の両端を含むこと、**git リポジトリでないパスなら `ErrNotGitRepository` を包んだエラーを返すこと**（呼び出し側がその rep だけスキップできるようにするため）、ワード検索が SQL 側と同じ規則であること（対象はコミットメッセージだけ・ハッシュは肯定語の前方一致だけ（7文字以上の語。`find_word.MinIDPrefixMatchLength`）・除外語はハッシュを見ない・`WordsSkipIDMatch`。`FindKyous` と `FindGitCommitLog` の両方） |
| `gps_log_repository_gpx_dir_impl_test.go` | GPS ログ（GPX ディレクトリ直読み）。日付ごとのファイル解決、期間の両端を含むこと、開始と終了が逆なら入れ替えること、該当日のファイルが無ければ読み飛ばすこと |
| `gps_log_repository_gpx_dir_cache_test.go` | GPX のパース結果の表（ADR-0117）。2回目はパースしない（全件読みと期間読みで同じ表）、サイズか更新時刻が変われば読み直す、消したファイルの点は出ず表からも捨てる、壊れたら古い点を返さない、上限を超えても返る点は同じ（超えた分は毎回パース）、返した列を書き換えても次の結果が変わらない、並行に読んでも同じ点 |

### キャッシュ・一時・ユーティリティテスト

| ファイル | テスト内容 |
|---------|-----------|
| `commit_tx_test.go` | `CommitTx` / `DiscardTx`（ADR-0219）。書き込み rep のファイルを ATTACH した1接続のトランザクションで確定し、1行でも失敗したら前に書いた種別も含めて何も残らないこと・temp が失敗時は残り成功時は消えること・既存 ID の新しい版は `Updated=true`・書き込み rep 未設定は書く前に返すこと・13 型の leaf テーブル名が重複しないこと（非修飾名の解決の前提。ソース走査） |
| `audit_fields_all_layers_test.go` | 作成・更新の欄8つ（アプリ・端末・利用者・時刻 × 作成/更新）を全部違う値で書き、11型（Kmemo・KC・Lantana・Mi・MiReKyou・Nlog・TimeIs・URLog・IDF・Tag・Text）の実 rep・キャッシュ版（ライトスルー直後と UpdateCache の再構築後）・temp rep（GetXxxByTXID と CommitTx 後の実 rep）の読み取り口すべてで同じ向きに戻ること。**SELECT と Scan、INSERT の列と引数の順がずれても SQLite は何も言わない**ので、ファイルの記録の temp rep が作成者と作成端末を入れ替えて確定していたのをここで固定する（通知・リポストは各 `*_repository_sqlite3_impl_test.go`） |
| `cached_and_temp_test.go` | キャッシュ層 / 一時リポジトリ層の動作検証（MiReKyou のキャッシュ再構築・TX分離を含む）。各 `TestCached*_AddAndGet` は **Add した直後に Get で取り直せること**を確認する（後述） |
| `re_kyou_granular_cache_test.go` | ReKyou のグラニュラーキャッシュ動作検証 |
| `idf_granular_cache_test.go` | IDFKyou のグラニュラーキャッシュ動作検証（`re_kyou_granular_cache_test.go` の IDFKyou 版） |
| `re_kyou_cached_deadlock_test.go` | 共有RWMutexの再帰RLockによる検索恒久ハングの回帰テスト |
| `git_commit_log_cached_nested_pool_test.go` | gitキャッシュビルド中フォールバックのネスト並列プール枯渇と isCacheBuilding データ競合の回帰テスト |
| `mi_re_kyou_cached_nested_pool_test.go` | MiReKyou キャッシュのネスト並列プール枯渇の回帰テスト（`git_commit_log_cached_nested_pool_test.go` と同種） |
| `gkill_repositories_test.go` | 最新版アドレスキャッシュの排他制御（後述）と、`GetAllRepNames` が `RepNamesProvider` の申告名を全部並べること（1リーフが複数の名前を返しても集約が詰まらない） |
| `repositories_get_kyou_histories_cache_test.go` | `/api/get_kyou`（update_time 指定なし）の実体 `GetKyouHistoriesByRepName` の回帰。rep 名の指定が無いときは `UnWrap()` せずキャッシュ rep の `GetKyouHistories` を回すこと（剥がすと leaf 数百本を毎回なめて引き直しが十数秒になる。ADR-0218） |
| `target_resolution_memo_test.go` | ReKyou/MiReKyou ワード委譲検索のターゲット解決。実データrepへの委譲が参照先IDに絞られること（利用者の IDs とは積・参照先0件なら委譲しない）、ReKyou → MiReKyou の脚は絞らずメモで1回に畳むこと、メモの集合を書き換えないこと（ADR-0115） |
| `reps/find_kyous_stat_test.go` | 検索中の rep ごとの所要時間の集計（`FindKyousStat`）。外側の集計を使い回すこと、遅い順に上限つきで並べること、閾値未満と集計の無い context では何もしないこと |
| `git_commit_log_cached_period_index_test.go` | git の永続キャッシュ（`NewGitRepCachedSQLite3ImplPersistent`）が非永続版と同じ索引を持ち、期間＋語の検索が `RELATED_TIME_UNIX` の単独索引を使うこと |
| `db_file_change_detector_test.go` | DBファイル変更検出（キャッシュ無効化トリガ） |
| `derived_cache_path_test.go` | 派生キャッシュ（サムネ/動画/ZIP）のユーザ別パス解決 |
| `idf_thumb_batch_test.go` | サムネイル一括生成が、生成済みを作り直さず・索引にあって実体の無い行で落ちず・ファイルが差し替わったら別名で作り直すこと（[ADR-0212](../../../../../documents/adr/0212-derived-cache-scan-lists-directories.md)） |
| `idf_generate_cache_nested_pool_test.go` | 派生キャッシュの一括生成が `threads.Go` を入れ子にしていないことの回帰テスト（`git_commit_log_cached_nested_pool_test.go` と同種） |
| `idf_video_probe_test.go` | 互換動画へ変換するかどうかの判定表。ffprobe を実行せずテーブル駆動で回す（[ADR-0213](../../../../../documents/adr/0213-transcode-only-what-the-browser-cannot-play.md)） |
| `idf_video_nocompat_marker_test.go` | 互換動画の「変換不要」の印。1回目の一括生成で印ができ、別のプロセス（メモリの判定が空）の2回目では ffprobe を起動しないこと、配信の経路もディスクの印を見ること、サイズの変わった原本は判定し直すこと、判定の4つの表の指紋（変えたら印の世代を上げる）（[ADR-0227](../../../../../documents/adr/0227-persist-no-compat-video-verdict-on-disk.md)） |
| `idf_thumb_content_decode_test.go` | サムネイルを拡張子ではなく中身で作ること。デコーダの無い形式と拡張子の誤りを ffmpeg で拾い、失敗は印に焼いて再試行しない（[ADR-0214](../../../../../documents/adr/0214-thumbnail-decodes-by-content-not-extension.md)） |
| `idf_thumb_vips_test.go` | 静止画のサムネイルを vips（libvips の CLI）で作る経路。EXIF の向きで起こし Orientation タグを落とすこと、入力の隣に書かないこと、vips が失敗したら Go 経路で作って印を残さないこと、3経路とも失敗したときの印に vips のエラーが包まれること、Go で読めて小さい画像は vips を飛ばす振り分け（形式別の画素数上限）。vips が無い環境は vips を要する検査を Skip（[ADR-0222](../../../../../documents/adr/0222-thumbnail-prefers-vips-cli-then-native-then-ffmpeg.md)） |
| `idf_thumb_orientation_test.go` | EXIF Orientation 1/3/6/8 × 正方形・横長・縦長の要求サイズで、Go 経路のサムネイルが正しい向き・寸法になること（手組みの APP1 セグメント）。回転で軸が入れ替わる向きの寸法も固定 |
| `idf_thumb_external_args_test.go` | ffmpeg / vips に渡す引数列。`-nostdin`、静止画の ffmpeg は復号・フィルタ・符号化とも1スレッドで動画は復号スレッドを絞らないこと、vips の出力が絶対パス・`.jpg` 終端・`[Q=<品質>,strip]` であること |
| `idf_thumb_fit_test.go` | 縦横比を保つ `thumb_mode=fit`。箱に収めて拡大しない寸法（向き 5〜8 の入れ替えを含む）、ffmpeg / vips の引数に切り抜きが入らないこと、キャッシュ名が fit のときだけ `_fit.jpg` で既定（切り抜き）の名前が変わらないこと、配信で切り抜きと fit の寸法・ETag が分かれ、知らない `thumb_mode` は原本を返すこと（[ADR-0226](../../../../../documents/adr/0226-thumbnail-fit-mode-keeps-aspect-ratio.md)） |
| `idf_external_tools_test.go` | ffmpeg が後から入ったときの振る舞い（[ADR-1006](../../../../../documents/adr/1006-install-tools-puts-ffmpeg-under-gkill-home.md)）。無い間は静止画にも失敗の印を付けず、入れたら再起動なしでサムネイルができること、入れた日時より古い印を無視して1回だけやり直すこと（互換動画の印も同じ）、探した直後に消えた ffmpeg で印を付けないこと、ffmpeg が入れ替わったら使えるエンコーダなどを調べ直すこと、変換の引数に ffmpeg 9 で無くなった `-vsync` が無いこと |
| `idf_thumb_scale_bench_test.go` | ベンチマーク（テストは無い）。縮小カーネル（CatmullRom / BiLinear / ApproxBiLinear）・EXIF 回転の位置・vips と Go の端から端までの比率。`go test -run '^$' -bench Thumb -benchmem ./gkill/dao/reps/` |
| `idf_kyou_repository_batch_test.go` | IDFKyou のバッチ処理 |
| `ur_log_cache_thumbnail_test.go` | URLog サムネイルキャッシュ |
| `shared_find_query_mutation_test.go` | 共有 FindQuery の変更検証 |
| `plugin_repository_impl_test.go` | プラグインのサブプロセス管理（後述）と、検索失敗をエラーではなく警告として返す結線。`GetRepNames`（`get_rep_name` の `rep_names`）が null なら manifest の1つ、申告名は空と重複を除いて TTL 内はキャッシュから答え、失敗してもエラーにせず前回値か manifest 名に落ちること |
| `find_warnings_test.go` | 検索中の警告コレクタ（収集、コレクタ未設定時の無害さ、並行追加） |
| `find_word_match_test.go` | キーワード検索の対象テキスト組み立て（判定本体は `api/find_word/match_words_test.go`）。IDF のファイル本文の走査と絶対パスを検索対象に含めないこと、git のコミットIDをテキストに連結せず ID 前方一致で引くこと（7文字以上の語だけ。7文字未満の語はコミットIDを見ない。[ADR-0114](../../../../../documents/adr/0114-word-filter-id-prefix-needs-seven-chars.md)）、`WordsSkipIDMatch` で ID 照合を切ること |
| `cached_find_only_latest_test.go` | 「最新版のみ」指定がキャッシュ実装でも非キャッシュ実装と同じに効くこと（Nlog / KC / TimeIs） |
| `get_kyou_latest_version_test.go` | 単体取得が最新版を返すこと |
| `repositories_id_chunk_test.go` | IDリストの分割（`findChunkedByIDs`）。SQLite のバインド変数上限を超えると**エラーが立たないまま0件**になるので、上限またぎを実データ寸法で固定する |
| `local_rep_cache_granular_test.go` | ローカルキャッシュのコピー省略判定。**「コピーが要るか」の判定を `os.Remove` より後に置くと常に「要コピー」になり**、毎回 GB 級の DB をコピーし直したうえで変更検知が丸ごと無効化される |
| `missing_rep_db_test.go` | **消えた rep のDBファイルを空のDBとして作り直さない**こと。12種のコンストラクタは読むだけ（`fullConnect=false`）では無いファイルを作らずに `os.ErrNotExist` を包んだエラーを返し、書き込み rep は初めて置くときに作れる。読むだけのディレクトリ rep は `.gkill/gkill_id.db` を作らない。読み込んだあとに消えたファイルの検索はエラーになり、ファイルは作り直されない。ローカルキャッシュ版は元が消えていれば `UpdateCache` をエラーにして、使えていたキャッシュを残す。作り直すと、その空のDBが同期で全保存側の中身のある版を上書きする（[ADR-0223](../../../../../documents/adr/0223-never-recreate-a-missing-rep-db.md)） |
| `plugin_typed_adapters_test.go` | プラグインの型別/付随データのアダプタ。読み取りが索引から即答し、**プラグインへ往復しない**こと（1件ずつ聞きに行くと一覧の行数ぶんの直列 stdio 呼び出しになる）。1本のプラグインが TimeIs・URLog・Kmemo を混ぜて返しても Kyou ごとの `data_type` で各アダプタへ振り分けられること（`TestPluginTypedAdapters_MixedKindsAreRoutedPerKyou`）、プラグインの TimeIs も `playing_time` で「その時刻に実行中」だけに絞ること（`TestPluginTimeIsAdapter_FindKyousFiltersByPlayingTime`。絞らないと全件が実行中に見え、どの Kyou にもその時刻の TimeIs として付く。[ADR-0317](../../../../../documents/adr/0317-plugin-mixed-typed-kinds-and-playing-time.md)）、終了の Kyou（`timeis_end`）は索引に持ちつつ IncludeEndTimeIs のときだけ返すこと（`TestPluginTimeIsAdapter_FindKyousIncludesEndOnlyWhenAsked`。[ADR-0318](../../../../../documents/adr/0318-pass-find-query-to-plugins.md)） |
| `plugin_git_commit_log_adapter_test.go` | `provides: ["git_commit_log"]` の型別アダプタ。native の `GitCommitLog` と同じ列（Kyou ごとの rep 名を保つ）で `GetGitCommitLog` / `FindGitCommitLog` / `FindGitCommitLogByIDs` が引け、ワードの対象列はコミットメッセージだけ、`RepNamesOf` が申告名を返すこと。採用順の末尾が GitCommitLog であること |
| `plugin_kyou_rep_name_test.go` | プラグイン Kyou の `RepName`。空なら manifest の `rep_name` で埋め、空でない不一致は上書きせず**組み合わせごとに1回だけ**警告すること。`get_rep_name` で申告済みの名前は警告しないこと |
| `gps_log_repository_plugin_impl_test.go` | GPSLog 専用プラグイン（`emits_kyou: false`）のリポジトリ実装 |
| `cache_find_bench_test.go` / `tag_find_bench_test.go` / `kyou_json_bench_test.go` | ベンチマーク（`go test` の既定では走らない）。タグ絞り込みの2経路の交差点や、応答JSONの組み立てを実測するためのもの |
| `mi_find_kyous_parity_test.go` | Mi のキャッシュ実装と非キャッシュ実装で、大小無視と「最新版のみ」の扱いが一致すること |
| `mi_projection_preference_test.go` | Mi の5射影（mi_create 等）の正準化。5射影は同じ1行から SQL が合成するラベルで UPDATE_TIME が同着のため、素の `slices.MaxFunc` では SELECT の列並びで勝つ射影が変わっていた（SQL 込みの `GetKyou` / `GetMi` 経由の回帰。比較関数単体は `gkill_repositories_test.go` 側） |
| `latest_data_address_rep_name_scan_test.go` | キャッシュrepの `GetLatestDataRepositoryAddress` が行ごとの `REP_NAME` 列を最新版アドレスへ射影すること。集約の `GetRepName()` をバインドすると実在しない名前（`KmemoReps` 等）が焼かれ、`GetKyou` の突き合わせが永遠に外れて「エラーも立たず nil」になる |
| `get_typed_latest_version_test.go` | 型別の単体取得 `GetXxx(id, nil)` が最新版を返すこと（`get_kyou_latest_version_test.go` の型別 GetXxx への水平展開。kmemo/kc/lantana/nlog/urlog/timeis/mi の raw・cached と idf の raw をカバー） |
| `git_commit_log_cached_unique_test.go` | git キャッシュの重複行。開き直しでの自己修復と、並行 `UpdateCache`（TOCTOU）で重複が入らないこと |
| `git_commit_log_cached_miss_test.go` | 構築済みの git キャッシュで外れた ID を引いても下層の生リポジトリへ落ちないこと（構築前・バックグラウンド構築中だけ落ちる。ADR-0221）、同期・バックグラウンドの構築が失敗した回は `cacheBuilt` を立てず従来のフォールバックを保つこと |
| `git_commit_log_worktree_config_test.go` | `.git/config` に `extensions.worktreeConfig` が立った git リポジトリ（worktree ごとの設定を使う道具が足す）を `NewGitRep` が開けてコミットを読めること、他の未知の拡張は今までどおり開けないこと、go-git 単体ではまだ開けないこと（go-git が直ったら回避を外す合図） |
| `gkill_repositories_get_kyou_test.go` | `GkillRepositories.GetKyou` が最新版アドレス表に載っていないID（プラグインKyou・追加直後〜次回UpdateCacheまでのネイティブ記録）を updateTime 付きで取得しても panic せず解決すること |
| `gps_log_repositories_test.go` | GPSLog 集約の rep 横断の重複排除 |
| `plugin_diagnostics_test.go` | プラグイン診断情報。stderr リングバッファ（末尾保持・一周時の行境界・過大書き込み）と型別索引の統計。「is_alive=true なのに0件」の理由が診断できなかった件の回帰 |
| `ur_log_favicon_test.go` | favicon 取得の ur_log 側の配線。取れたバイト列が画像であることを確かめてから保存すること（エラーページを200で返すサイトのHTMLが混入した件の回帰）、復号前の寸法検査、空ホスト名では取得に行かないこと |
| `ur_log_title_test.go` | ブックマークのタイトル取得（`getTitle`）。`<title>` が空・無いページでは `og:title`、次に `twitter:title` へ退くこと、前後の空白を落とすこと、どれも無ければ空文字（タイトルが空のまま保存されて一覧に URL しか出なかった件の回帰） |
| `ur_log_fill_skip_test.go` | `FillURLogFieldSkipping` の抑止フラグ。両方 skip なら外向き取得が1回も走らず ID・RelatedTime だけ補完されること、favicon だけ skip してもメタデータ補完は動くこと（引数順の非対称呼び出しで入れ替わりを検出）、互換ラッパ `FillURLogField` は従来どおり両方取得すること |
| `idf_ffmpeg_input_formats_test.go` | ffmpeg / ffprobe に読ませる形式の制限（`ffmpegInputFormats`）。動画と画像の拡張子ごとに実ファイルを作ってサムネイルが作れること、動画の名前を付けた HLS・DASH・concat の一覧から別のファイルの絵を取り出せないこと、入力のある呼び出しすべてにプロトコルと形式の制限が対で付くこと、外部ツールを名前ではなく `external_tools` の返した場所で起動していること（ADR-0717・ADR-1006。ffmpeg が無い環境では実ファイルの分をスキップ） |
| `ur_log_url_scheme_test.go` | ブックマークの URL として保存してよいかの判定 `IsAllowedURLogURL`。空・スキーム無し・http / https は通し、`javascript:`（大文字小文字・先頭の空白・途中のタブ・制御文字を含む）・`data:`・`vbscript:`・`file:`・`ftp:` は拒むこと（ADR-0716） |
| `attached_cached_unwrap_test.go` | 付随データ（タグ・テキスト）のキャッシュrepの `UnWrapTyped` が leaf まで降りること。1段しか剥がさないと集約自身が leaf として返り、`GetRepName()` が実在しない "TagReps" / "TextReps" を返して `get_rep_infos_mcp` の書き込み先案内が実際の書き込み先と食い違う（実利用レビューの回帰） |
| `sql_column_order_scan_test.go` | ソース走査ガード。`reps/` と `reps/cache/` の SQL を go/ast で畳み、SELECT の射影と `rows.Scan`、INSERT の列と引数（構築関数でプリペアして別の関数で実行する文も欄名で辿る）の順が作成・更新の欄や ID などの位置で食い違えば落とす。照合件数の下限と、入れ替えた合成ソースを見つけることも固定する |
| `table_name_quote_test.go` | 引用が要る利用者 ID（`-`・空白・`.`・日本語・`"`）を含む表名で全キャッシュ rep（14型）と最新版アドレス表を作り、`UpdateCache`・`GetLatestDataRepositoryAddress`・型ごとの検索・1件取得・履歴・板名一覧がエラー無しで書いた記録を返すこと。あわせてソース走査で、`tableName` / `tableNameAlias` へは文字列リテラルか `sqlite3impl.QuoteIdent(...)` しか入れず、`fmt.Sprintf` / `Fprintf` へ `dbName` を生のまま渡さないことを固定する（`GenerateFindSQLCommon` は受け取った名前をそのまま相関サブクエリへ埋める） |
| `rows_err_check_test.go` | ソース走査ガード。`rows.Next()` ループの後に `rows.Err()` を確認しない関数が復活したら落とす（見ないと反復途中のエラーで「部分的な結果」を成功として返す） |
| `secure_join_test.go` | `SecureJoin` が rootDir の真下だけを許可すること。rootDir 自身を返すと、呼び出し元（アップロード保存先・サムネ/動画配信元・ZIP展開先）がディレクトリをファイルとして扱うことになる |
| `testhelper_test.go` | テストヘルパーユーティリティ |
| `cache/latest_data_repository_address_dao_sqlite3_impl_test.go` | キャッシュアドレス DAO |
| `rep_cache_updater/rep_cache_updater_test.go` | キャッシュ更新処理 |

## テスト内容

- **CRUD 操作**: 各データ型の Create / Read / Update / Delete
- **検索・フィルタ**: ID 検索、日付範囲検索、全件取得
- **IDFKyou**: 追加・取得・カレンダーフィルタ・論理削除・履歴・OnlyLatestData・IsZip検出・Rep名取得の11テストケース
- **4層リポジトリパターン**: interface → SQLite3 実装 → キャッシュ実装 → 一時実装の各層
- **キャッシュ管理**: キャッシュアドレスの解決、キャッシュの更新とクリア

### キャッシュ実装は「Addした直後にGetで取り直せる」まで見る

`TestCachedNotification_AddAndGet` は以前
「キャッシュ実装は直接の Add+Get では往復しない」と書いて `GetRepName` が
空でないことだけを確認していたが、往復しなかったのは仕様ではなく
`GetNotification` のバインドずれ（キャッシュ側のSELECTは `REP_NAME` を列から読むので
プレースホルダは1つしかないのに `queryArgs` に `repName` を積んでいて、
`WHERE ID` に `"notification"` が入っていた）が原因だった。
本番の既定は `--cache_in_memory=true` なので、この経路が壊れると
通知の編集・削除が `ERR000280` で必ず失敗する。

キャッシュ実装を足す・直すときは、`TestCachedReKyou_AddAndGet` と同じく
**取り直した中身**まで確認すること。往復しないなら実装側を疑う。

### `plugin_repository_impl_test.go`（プラグインのサブプロセス管理）

`plugin_repository_impl.go` はプラグインバイナリをサブプロセスとして起動し、
stdio の改行区切りJSONで会話する。ここが壊れると
「プラグインの記録だけ出ない」「1つのプラグインが固まって画面全体の読み込みが終わらない」
といった形で表面化する。

外部バイナリをビルドせずに検証するため、標準ライブラリ `os/exec` のテストで使われている
**テストバイナリ自身を再exec する方式**をとっている。`TestMain` が環境変数
`GKILL_TEST_PLUGIN_MODE` を見て、偽プラグインとしてプロトコルを喋る。
`pluginRepositoryImpl` は実行ファイルを `filepath.Join(pluginDir, Executable[+".exe"])`
で解決するので、`pluginDir` にテストバイナリのあるディレクトリ、`Executable` に
テストバイナリ名を渡すと自分自身が起動する。

- **遅延起動**: リポジトリを作っただけではプロセスが起動せず、最初のクエリで起動する。
  2回目以降のクエリではプロセスを使い回す
- **往復**: `FindKyous` / `GetKyou` / `GetKyouHistories` / `GetContentHTML` /
  `GetConfigHTML` / `PostConfig` / `IsAlive` が stdio 越しに往復する。
  偽プラグインはクエリの Words をそのまま Kyou のIDに詰めて返すので、
  `FindQuery` → `PluginQuery` の変換が効いているかも同時に見える
- **検索条件の全体**: `find_query`（IDs・Reps・IncludeEndTimeIs。UpdateCache は落とす）と `words_skip_id_match` が
  プラグインに届き、呼び出し元の FindQuery は書き換えないこと。型別索引の問い合わせ（`indexFetchAll`）は
  IncludeEndTimeIs だけを立てた絞り込みなし（IDs・Reps は nil）であること。偽プラグイン `echo_find_query` が
  受け取った中身を Kyou の ID に詰めて返す（`TestPluginRepository_FindQueryReachesPlugin` /
  `TestPluginRepository_IndexFetchAllSendsUnfilteredFindQuery`。[ADR-0318](../../../../../documents/adr/0318-pass-find-query-to-plugins.md)）
- **IDフィルタ**: `IDs` は `find_query` でプラグインへ渡すが、尊重しないプラグインもある（偽プラグインも見ない）ので、
  gkill側で補完しないとID指定検索にプラグインの全件が混入する
- **終了の TimeIs**: 頼まれていない `timeis_end` をプラグインが返しても IncludeEndTimeIs が false なら落とし、
  true なら返して期間は終了時刻で判定すること（`TestPluginRepository_FindKyousFiltersTimeIsEndByIncludeEndTimeIs`）
- **自動再起動**: プラグインが落ちても次のリクエストで再起動され、呼び出し側にはエラーが見えない
- **デッドライン**: 応答しないプラグインが Deadline で打ち切られ、かつリトライ対象外
  （起動は1回きり）であること。あわせて Deadline 超過ではプロセスが**回収**され、
  次の呼び出しで起動し直されること
- **呼び出し元のキャンセル**: HTTPクライアントの切断（＝ context のキャンセル）では
  プラグインプロセスを道連れにしないこと。フロントは全リクエストに `AbortController` を
  張っているので、ここを混同すると画面を操作するだけでプラグインが落ちる。
  起動回数だけでは kill を検出できないため、キャンセル後にもう一度呼び出して
  同じプロセスで応答が返ることまで確認する
- **古い応答の読み捨て**: 打ち切った呼び出しの応答が遅れて届いても、レスポンスIDの
  突き合わせで読み捨てられ、後続の呼び出しに混入しないこと
- **直列化**: stdio は1本しかないので、並行リクエストが容量1のチャネル（`callSlot`）で直列化され
  レスポンスが取り違わらないこと（偽プラグインが KyouID をそのまま返すので検出できる）。
  順番待ちが `maxPluginQueueWait`（既定10秒）を超えた呼び出しは `ErrPluginBusy` になるだけで、
  プロセスは回収されないこと
- **順番待ちが呼び出し元の期限で終わってもビジー**（`TestAcquireCallSlot_DeadlineWhileQueuedIsBusy`）:
  待ちの上限は呼び出し元の残り時間にそろえるので、上限タイマーと期限がほぼ同時に切れる。
  期限の側が選ばれても `ErrPluginBusy` になり、キャンセルは `context.Canceled` のまま返ること。
  以前は負荷が高いときだけ素の期限切れが返り、フルスイートの中でだけ上の順番待ちのテストが落ちていた

### `gkill_repositories_test.go`（最新版アドレスキャッシュの排他制御）

`GkillRepositories` はユーザ+デバイス単位で共有され、検索（`FindKyous`）と
追加/更新（`usecase`, `handle_commit_tx`）の両方から同時に触られる。
最新版アドレスの map を素のまま公開していたころは、
「rykv の自動更新中に KFTL で投稿する」「タブを2枚開く」だけで
`concurrent map read and map write` に当たり、recover できない fatal error で
サーバプロセスごと落ちていた。

**`go test -race` で検出させることを狙ったテスト**なので、
通常実行で素通りしたことは正常性の証明にならない。

- **1件ずつの並行読み書き**: `SetLatestDataRepositoryAddress` と
  `GetLatestDataRepositoryAddress` が同時に走っても壊れず、書いた分がすべて読めること
- **map全体の差し替えとの並行**: 検索開始時のキャッシュ再取得
  （`SetLatestDataRepositoryAddresses`）は map のヘッダごと入れ替わるため、
  読み手が旧 map を見ている最中の切り替えで特に壊れやすい
- **nil map からの初期化**: 一度も検索を通していない状態で追加操作が来ても
  panic しないこと（「初回検索前に KFTL で投稿する」経路で実際に踏む）

## 実行方法

```bash
cd src/server && go test ./gkill/dao/reps/...
```

または:

```bash
npm run test_server
```
