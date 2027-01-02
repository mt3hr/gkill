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
| `notification_repository_sqlite3_impl_test.go` | Notification（通知）リポジトリ。送る通知を、rep をまたいだ最新のバージョンだけで決めること（配信済み・削除・時刻の変更） |
| `re_kyou_repository_sqlite3_impl_test.go` | ReKyou（リポスト）リポジトリ |
| `mi_re_kyou_repository_sqlite3_impl_test.go` | MiReKyou（リポストタスク）リポジトリ。5種類の行・ボード名フィルタ・履歴・最新データ位置 |
| `idf_kyou_repository_sqlite3_impl_test.go` | IDFKyou（ファイル）リポジトリ |

### 外部ソースを直接読むリポジトリ実装テスト（2ファイル）

SQLite3 を持たず、ローカルの git リポジトリや GPX ファイルをその場で読む実装。4層（interface → sqlite3 → cached → temp）の型に当てはまらない。

| ファイル | テスト対象 |
|---------|-----------|
| `git_commit_log_repository_local_dir_impl_test.go` | git コミットログ（ローカルディレクトリ直読み）。削除フラグ付きなら該当なし、ID 指定の扱い（未指定=全件 / 非nil空=0件 / 実ハッシュ=1件）、どのブランチからもたどれないコミットを ID の指定でだけ返すこと（ADR-0138）、期間の両端を含むこと、`FindGitCommitLog` でも ID 指定の扱いが同じこと（空の指定で全件を返すと、共有ページに共有していないコミットが出る）、**git リポジトリでないパスなら `ErrNotGitRepository` を包んだエラーを返すこと**（呼び出し側がその rep だけスキップできるようにするため）、ワード検索が SQL 側と同じ規則であること（対象はコミットメッセージだけ・ハッシュは肯定語の前方一致だけ（7文字以上の語。`find_word.MinIDPrefixMatchLength`）・除外語はハッシュを見ない・`WordsSkipIDMatch`。`FindKyous` と `FindGitCommitLog` の両方） |
| `gps_log_repository_gpx_dir_impl_test.go` | GPS ログ（GPX ディレクトリ直読み）。日付ごとのファイル解決、期間の両端を含むこと、開始と終了が逆なら入れ替えること、該当日のファイルが無ければ読み飛ばすこと |
| `gps_log_repository_gpx_dir_cache_test.go` | GPX のパース結果の表（ADR-0117）。2回目はパースしない（全件読みと期間読みで同じ表）、サイズか更新時刻が変われば読み直す、消したファイルの点は出ず表からも捨てる、ファイルが破損したら古い点を返さない、上限を超えても返る点は同じ（超えた分は毎回パース）、返した列を書き換えても次の結果が変わらない、並行に読んでも同じ点 |

### キャッシュ・一時・ユーティリティテスト

| ファイル | テスト内容 |
|---------|-----------|
| `commit_tx_test.go` | `CommitTx` / `DiscardTx`（ADR-0219）。書き込み rep のファイルを ATTACH した1接続のトランザクションで確定し、1行でも失敗したら前に書いた種別も含めて何も残らないこと・temp が失敗時は残り成功時は消えること・既存 ID の新しいバージョンは `Updated=true`・書き込み rep 未設定は書く前に返すこと・13 型の leaf テーブル名が重複しないこと（非修飾名の解決の前提。ソーススキャン） |
| `audit_fields_all_layers_test.go` | 作成・更新の欄8つ（アプリ・端末・利用者・時刻 × 作成/更新）を全部違う値で書き、11型（Kmemo・KC・Lantana・Mi・MiReKyou・Nlog・TimeIs・URLog・IDF・Tag・Text）の実 rep・キャッシュ実装（ライトスルー直後と UpdateCache の再構築後）・temp rep（GetXxxByTXID と CommitTx 後の実 rep）の読み取りの関数すべてで、入れ替わらずに同じ値が返ること。**SELECT と Scan、INSERT の列と引数の順がずれても SQLite はエラーを出さない**ので、ファイルの記録の temp rep が作成者と作成端末を入れ替えて確定していたのをここで確かめる（通知・リポストは各 `*_repository_sqlite3_impl_test.go`） |
| `cached_and_temp_test.go` | キャッシュ層 / 一時リポジトリ層の動作検証（MiReKyou のキャッシュ再構築・TX分離を含む）。各 `TestCached*_AddAndGet` は **Add した直後に Get で取り直せること**を確認する（後述） |
| `re_kyou_granular_cache_test.go` | ReKyou のグラニュラーキャッシュ動作検証。リポストとリポストタスクのキャッシュを、自分の DB が変わった回に1度だけ作り直すことと、参照先だけを消した・戻した回も一覧に正しく出ること（ADR-0236） |
| `idf_granular_cache_test.go` | IDFKyou のグラニュラーキャッシュ動作検証（`re_kyou_granular_cache_test.go` の IDFKyou 版） |
| `re_kyou_cached_deadlock_test.go` | 共有RWMutexの再帰RLockによる検索恒久ハングの回帰テスト |
| `git_commit_log_cached_nested_pool_test.go` | gitキャッシュビルド中フォールバックのネスト並列プール枯渇と isCacheBuilding データ競合の回帰テスト |
| `mi_re_kyou_absent_id_test.go` | リポストタスクではない ID の履歴を聞かれたとき、元の DB を開かずに0件を返すこと（[ADR-0218](../../../../../documents/adr/0218-get-kyou-histories-via-cached-reps.md) の追記）。元の DB が、取り込んだときから変わっているとき（保存した・同期で届いた・取り込みの途中で書かれた・更新に失敗した）と、元の DB のファイルが見えないときは、今までどおり元の DB に聞くことも確かめる。同じキャッシュ表を別の rep（端末名が違う rep）が入れ替えても、答えが変わらないことも見る |
| `mi_re_kyou_cached_nested_pool_test.go` | MiReKyou キャッシュのネスト並列プール枯渇の回帰テスト（`git_commit_log_cached_nested_pool_test.go` と同種） |
| `close_reps_test.go` | rep を閉じる処理が並列処理の枠を使わないこと（ADR-0206 の追記）。枠が空いていなくても MiReKyou のキャッシュ rep を閉じ終えること、1つ失敗しても・待つのをやめていても残りを順に閉じること、全部の `Close` のソースの検査 |
| `nested_lock_scan_test.go` | ロックを持ったまま、同じロックを取る自分のメソッドを呼ばないこと（ソースの検査）、閉じる処理が待っている間もタスクの rep の名前を読めること |
| `gkill_repositories_test.go` | 最新版アドレスキャッシュの排他制御（後述）と、`GetAllRepNames` が `RepNamesProvider` の申告名を全部並べること（1リーフが複数の名前を返しても集約が詰まらない）・プラグインの返事を待つあいだ共有の処理枠を使わないこと |
| `repositories_get_kyou_histories_cache_test.go` | `/api/get_kyou`（update_time 指定なし）の実体 `GetKyouHistoriesByRepName` の回帰。rep 名の指定が無いときは `UnWrap()` せずキャッシュ rep の `GetKyouHistories` を呼ぶこと（取り除くと leaf 数百本に毎回問い合わせて、取り直しが十数秒になる。ADR-0218）。最新版アドレス表に載っている ID では、ほかの rep で見つからなかったときだけプラグインへ聞くこと |
| `target_resolution_memo_test.go` | ReKyou/MiReKyou ワード委譲検索のターゲット解決。実データrepへの委譲が参照先IDに絞られること（利用者の IDs とは共通部分を取る・参照先0件なら委譲しない）、ReKyou → MiReKyou の経路は絞らずメモで1回にまとめること、メモの集合を書き換えないこと（ADR-0115） |
| `reps/find_kyous_stat_test.go` | 検索中の rep ごとの所要時間の集計（`FindKyousStat`）。外側の集計を使い回すこと、遅い順に上限つきで並べること、閾値未満と集計の無い context では何もしないこと |
| `git_commit_log_cached_period_index_test.go` | git の永続キャッシュ（`NewGitRepCachedSQLite3ImplPersistent`）がディスクに保存しない実装と同じ索引を持ち、期間＋語の検索が `RELATED_TIME_UNIX` の単独索引を使うこと |
| `db_file_change_detector_test.go` | DBファイル変更検出（キャッシュ無効化トリガ） |
| `cache_table_test.go` | キャッシュ表を元の DB とそろえる共通の処理（[ADR-0237](../../../../../documents/adr/0237-write-only-different-rows-to-cache.md)）。小さい表で、違う行だけを書く場合と全行を入れ直す場合（空の表・違う行が多い・比べているあいだの保存や書き換え・同じ秒の2つのバージョン・行の並びの違い）の分かれ方、失敗と中断で表が変わらないこと、行のハッシュ値が表へ渡す値と表から読んだ値で同じになること、複数の rep から読んだ結果を rep の並び順でまとめること |
| `write_through_during_rebuild_test.go` | キャッシュ rep の更新の途中で保存された記録が、キャッシュから消えないこと（[ADR-0203](../../../../../documents/adr/0203-write-through-cache-not-reps-count.md) の追記）。元の DB を全件読む関数が返った直後に保存を割り込ませ、13種類のキャッシュ rep で、最初の更新と2回目からの更新の両方について、追加した記録が残る・消した記録が戻らない・同じ秒の編集は新しい側だけが残る・同じ行が2行にならないことを表の行で確かめる。作り直しが失敗・中断しても覚えた行が残らないこと、作り直しが重なっても必要な行を捨てないこと、保存と作り直しの同時実行（`-race` 用）、`UpdateCache` が集めた古いアドレスで、集めているあいだに保存された新しいアドレスを上書きしないことも確かめる。あわせて、入れ直した回数を数えること（数え忘れると、最新版アドレスが集められない。ADR-0235）と、更新が違う行だけを書き、書いた後の表が空の表へ全行を入れたものと同じになること・どの列の違いも見落とさないこと（ADR-0237）。ファイルの記録（IDF）だけは、最初の更新には保存が割り込めないので確かめず、同じ秒の編集は元の DB と同じく2行とも残る。IDF では、元の DB のローカルコピーを読む rep へ更新の途中で上げたファイルが残ること、同じ秒の保存と削除の並びが、全行を入れ直したときと同じになることも確かめる |
| `derived_cache_path_test.go` | 派生キャッシュ（サムネ/動画/ZIP）のユーザ別パス解決 |
| `unused_derived_cache_test.go` | サムネイル・互換動画・ZIP のうち、元のファイルが無くなったものだけを30日後に消すこと（[ADR-0232](../../../../../documents/adr/0232-remove-unused-caches-after-30-days.md)）。削除・移動・サイズの変更、失敗と変換不要のマーク、同じ名前のフォルダの rep の共有、利用者の分離。記録先が見えない・空に見える・索引を読めない・切り離された rep・リンク先が無いときは何も消さないこと。キャッシュを作る側の名前と、見分ける側の形が合っていること |
| `idf_thumb_batch_test.go` | サムネイル一括生成が、生成済みを作り直さず・索引にあって実体の無い行で失敗せず・ファイルが差し替わったら別名で作り直すこと（[ADR-0212](../../../../../documents/adr/0212-derived-cache-scan-lists-directories.md)） |
| `idf_generate_cache_nested_pool_test.go` | 派生キャッシュの一括生成が `threads.Go` を入れ子にしていないことの回帰テスト（`git_commit_log_cached_nested_pool_test.go` と同種） |
| `idf_video_probe_test.go` | 互換動画へ変換するかどうかの判定表。ffprobe を実行せずテーブル駆動で回す（[ADR-0213](../../../../../documents/adr/0213-transcode-only-what-the-browser-cannot-play.md)） |
| `idf_video_nocompat_marker_test.go` | 互換動画の「変換不要」のマーク（ファイル）。1回目の一括生成でマークができ、別のプロセス（メモリの判定が空）の2回目では ffprobe を起動しないこと、配信の経路もディスクのマークを見ること、サイズの変わった原本は判定し直すこと、判定の4つの表のハッシュ値（変えたらマークの世代を上げる）（[ADR-0227](../../../../../documents/adr/0227-persist-no-compat-video-verdict-on-disk.md)） |
| `idf_thumb_content_decode_test.go` | サムネイルを拡張子ではなく中身で作ること。デコーダの無い形式と拡張子の誤りを ffmpeg で処理し、失敗はマークに記録して再試行しない（[ADR-0214](../../../../../documents/adr/0214-thumbnail-decodes-by-content-not-extension.md)） |
| `idf_thumb_vips_test.go` | 静止画のサムネイルを vips（libvips の CLI）で作る経路。EXIF の向きに合わせて回転し Orientation タグを除くこと、入力の隣に書かないこと、vips が失敗したら Go 経路で作ってマークを残さないこと、3経路とも失敗したときのマークに vips のエラーが包まれること、Go で読めて小さい画像は vips を飛ばす振り分け（形式別の画素数上限）。vips が無い環境は vips を要する検査を Skip（[ADR-0222](../../../../../documents/adr/0222-thumbnail-prefers-vips-cli-then-native-then-ffmpeg.md)） |
| `idf_thumb_orientation_test.go` | EXIF Orientation 1/3/6/8 × 正方形・横長・縦長の要求サイズで、Go 経路のサムネイルが正しい向き・寸法になること（手組みの APP1 セグメント）。回転で軸が入れ替わる向きの寸法も確かめる |
| `idf_thumb_external_args_test.go` | ffmpeg / vips に渡す引数列。`-nostdin`、静止画の ffmpeg はデコード・フィルタ・エンコードとも1スレッドで動画はデコードのスレッドを絞らないこと、vips の出力が絶対パス・`.jpg` 終端・`[Q=<品質>,strip]` であること |
| `idf_thumb_fit_test.go` | 縦横比を保つ `thumb_mode=fit`。指定の枠に収めて拡大しない寸法（向き 5〜8 の入れ替えを含む）、ffmpeg / vips の引数に切り抜きが入らないこと、キャッシュ名が fit のときだけ `_fit.jpg` でデフォルト（切り抜き）の名前が変わらないこと、配信で切り抜きと fit の寸法・ETag が分かれ、未対応の `thumb_mode` は原本を返すこと（[ADR-0226](../../../../../documents/adr/0226-thumbnail-fit-mode-keeps-aspect-ratio.md)） |
| `idf_external_tools_test.go` | ffmpeg が後から入ったときの振る舞い（[ADR-1006](../../../../../documents/adr/1006-install-tools-puts-ffmpeg-under-gkill-home.md)）。無い間は静止画にも失敗のマークを付けず、入れたら再起動なしでサムネイルができること、入れた日時より古いマークを無視して1回だけやり直すこと（互換動画のマークも同じ）、探した直後に消えた ffmpeg でマークを付けないこと、ffmpeg が入れ替わったら使えるエンコーダなどを調べ直すこと、変換の引数に ffmpeg 9 で無くなった `-vsync` が無いこと |
| `idf_thumb_scale_bench_test.go` | ベンチマーク（テストは無い）。縮小カーネル（CatmullRom / BiLinear / ApproxBiLinear）・EXIF 回転の位置・vips と Go の端から端までの比率。`go test -run '^$' -bench Thumb -benchmem ./gkill/dao/reps/` |
| `idf_kyou_repository_batch_test.go` | IDFKyou のバッチ処理 |
| `ur_log_cache_thumbnail_test.go` | URLog サムネイルキャッシュ |
| `shared_find_query_mutation_test.go` | 共有 FindQuery の変更検証 |
| `plugin_repository_impl_test.go` | プラグインのサブプロセス管理（後述）と、検索失敗をエラーではなく警告として返す処理。`GetRepNames`（`get_rep_name` の `rep_names`）が null なら manifest の1つ、申告名は空と重複を除いて TTL 内はキャッシュから答え、失敗してもエラーにせず前回値か manifest 名を代わりに使うこと |
| `find_warnings_test.go` | 検索中の警告コレクタ（収集、コレクタ未設定時の無害さ、並行追加） |
| `find_word_match_test.go` | キーワード検索の対象テキスト組み立て（判定本体は `api/find_word/match_words_test.go`）。IDF のファイル本文のスキャンと絶対パスを検索対象に含めないこと、git のコミットIDをテキストに連結せず ID 前方一致で引くこと（7文字以上の語だけ。7文字未満の語はコミットIDを見ない。[ADR-0114](../../../../../documents/adr/0114-word-filter-id-prefix-needs-seven-chars.md)）、`WordsSkipIDMatch` で ID の一致判定をしないこと |
| `find_word_match_skip_body_test.go` | IDF のワード検索で、答えが先に決まるときはファイルの本文（.md / .txt）を読まないこと（`idfKyouMatchesWords`）と、それで結果が変わらないこと。必ず本文まで読む以前の判定をテストに残し、語・除外語・AND/OR・ID を見るか・nil と `[]` の全組み合わせで、元の rep とキャッシュ rep の `FindKyous` / `FindIDFKyou` の4つを比べる（名前だけ・本文だけ・名前と本文の境目をまたぐ語・読めないファイルを含む）。語が空の検索と、除外語だけの検索の本検索では1つも開かず、開くファイルも1回の検索で1度だけ。場所が空の行は本文なしとして名前だけで判定すること。別の rep を指す記録でどちらのフォルダの本文を読むかが前と同じこと。git の作業フォルダを直接読む rep も、以前の判定と全組み合わせで比べる |
| `cached_find_only_latest_test.go` | 「最新版のみ」指定がキャッシュ実装でも非キャッシュ実装と同じように働くこと（Nlog / KC / TimeIs） |
| `get_kyou_latest_version_test.go` | 単体取得が最新版を返すこと |
| `repositories_id_chunk_test.go` | IDリストの分割（`findChunkedByIDs`）。SQLite のバインド変数上限を超えると**エラーが立たないまま0件**になるので、上限またぎを実データ寸法で確かめる |
| `local_rep_cache_granular_test.go` | ローカルキャッシュのコピー省略判定。**「コピーが要るか」の判定を `os.Remove` より後に置くと常に「要コピー」になり**、毎回 GB 級の DB をコピーし直したうえで変更検知が丸ごと無効化される。リポストの rep は、元 DB の変更に気づくことと、コピーを更新できなかった回に取り込み済みにならず、次の回に取り込むこと（ADR-0236） |
| `missing_rep_db_test.go` | **消えた rep のDBファイルを空のDBとして作り直さない**こと。12種のコンストラクタは読むだけ（`fullConnect=false`）では無いファイルを作らずに `os.ErrNotExist` を包んだエラーを返し、書き込み rep は初めて置くときに作れる。読むだけのディレクトリ rep は `.gkill/gkill_id.db` を作らない。読み込んだあとに消えたファイルの検索はエラーになり、ファイルは作り直されない。ローカルキャッシュ実装は元が消えていれば `UpdateCache` をエラーにして、使えていたキャッシュを残す。作り直すと、その空のDBが同期で全保存側の中身のあるファイルを上書きする（[ADR-0223](../../../../../documents/adr/0223-never-recreate-a-missing-rep-db.md)） |
| `plugin_typed_adapters_test.go` | プラグインの型別/付随データのアダプタ。読み取りが索引から即答し、**プラグインへ問い合わせない**こと（1件ずつ聞きに行くと一覧の行数ぶんのstdio 呼び出しが1件ずつ順に走ることになる）。1本のプラグインが TimeIs・URLog・Kmemo を混ぜて返しても Kyou ごとの `data_type` で各アダプタへ振り分けられること（`TestPluginTypedAdapters_MixedKindsAreRoutedPerKyou`）、プラグインの TimeIs も `playing_time` で「その時刻に実行中」だけに絞ること（`TestPluginTimeIsAdapter_FindKyousFiltersByPlayingTime`。絞らないと全件が実行中に見え、どの Kyou にもその時刻の TimeIs として付く。[ADR-0317](../../../../../documents/adr/0317-plugin-mixed-typed-kinds-and-playing-time.md)）、終了の Kyou（`timeis_end`）は索引に持ちつつ IncludeEndTimeIs のときだけ返すこと（`TestPluginTimeIsAdapter_FindKyousIncludesEndOnlyWhenAsked`。[ADR-0318](../../../../../documents/adr/0318-pass-find-query-to-plugins.md)） |
| `plugin_adapter_matching_test.go` | プラグインの型別8種・付随データ3種・`FindKyous` の絞り込みが、語・除外語・IDs（nil と `[]`）・期間・実行中・ボード名のどの組み合わせでも、1件ずつ順に比べる前の書き方と同じ結果になること。`FindMi` が期間を見ないこと。ID で絞った検索で、ほかの記録の本文を読まないこと |
| `plugin_git_commit_log_adapter_test.go` | `provides: ["git_commit_log"]` の型別アダプタ。native の `GitCommitLog` と同じ列（Kyou ごとの rep 名を保つ）で `GetGitCommitLog` / `FindGitCommitLog` / `FindGitCommitLogByIDs` が引け、ワードの対象列はコミットメッセージだけ、`RepNamesOf` が申告名を返すこと。採用順の末尾が GitCommitLog であること |
| `plugin_kyou_rep_name_test.go` | プラグイン Kyou の `RepName`。空なら manifest の `rep_name` で埋め、空でない不一致は上書きせず**組み合わせごとに1回だけ**警告すること。`get_rep_name` で申告済みの名前は警告しないこと |
| `gps_log_repository_plugin_impl_test.go` | GPSLog 専用プラグイン（`emits_kyou: false`）のリポジトリ実装 |
| `cache_find_bench_test.go` / `tag_find_bench_test.go` / `kyou_json_bench_test.go` | ベンチマーク（`go test` のデフォルトでは走らない）。タグ絞り込みの2経路の速さが逆転する点や、応答JSONの組み立てを実測するためのもの |
| `mi_find_kyous_parity_test.go` | Mi のキャッシュ実装と非キャッシュ実装で、大小無視と「最新版のみ」の扱いが一致すること |
| `mi_projection_preference_test.go` | Mi の5種類の行（mi_create 等）から代表を決める規則。5種類は同じ1行から SQL が合成するラベルで UPDATE_TIME が同着のため、`slices.MaxFunc` をそのまま使うと SELECT の列並びで選ばれる種類が変わっていた（SQL 込みの `GetKyou` / `GetMi` 経由の回帰。比較関数単体は `gkill_repositories_test.go` 側） |
| `row_string_interner_test.go` | 検索の行の読み出しで同じ値の文字列を1つにまとめる `rowStringInterner`。同じ中身なら先に覚えた文字列が返ること、上限を超えても値は変わらないこと、kmemo の検索で作成・更新の欄と rep 名が行をまたいで1つの文字列になり値は変わらないこと、件数の多い検索の行ループには必ず入っていて1件だけ引く関数には入っていないこと（ソースを調べる。入れ忘れても結果は変わらないため。ADR-0230） |
| `tag_lower_index_test.go` | キャッシュのタグ表の式の索引 `LOWER(TAG)`・`LOWER(ID)`。`GetTagsByTagName` の SQL の実行計画が2つの索引を使い全行を調べないこと、索引の有無で返る行が同じこと（大小違い・全角の英字・ID での一致・該当なし）。索引の式と SQL の式がずれると、エラーも出ずに全行の走査に戻るため（ADR-0103 の追記） |
| `live_tag_names_test.go` | 全部のタグを読まずに、名前ごとに1つ見つかるまでだけ読んで作るタグ名の一覧（[ADR-0112](../../../../../documents/adr/0112-tag-vocabulary-drops-dead-targets.md) の追記）。全部のタグを読んで作った一覧と同じこと（名前の変更・削除・同じ秒の2つのバージョン・大文字と小文字だけが違う名前・2つの rep にまたがる編集・付け先の削除・プラグインのタグ）、1つ見つかったら読むのをやめること、後ろにある1つまで読むこと、読めなかったらエラーにすること、名前の索引を使うこと |
| `tag_ref_test.go` | 全部のタグを要る列だけで読む処理（ADR-0131）。`FindTags` と行も並びも同じこと、タグ名の一覧が `GetAllTags` から作ったものと同じこと（名前の変更・削除・同じ秒の2つのバージョン・rep をまたぐ編集）、プラグインのタグ。名前が実在することを索引だけで確かめる処理（`HasLiveTagNamed`）が、一覧に無い名前を「ある」と答えないこと、名前の索引を使い件数を限ること |
| `tag_ref_by_target_test.go` | 決まった記録に付いたタグだけを読む処理（ADR-0138）。全部のタグを読んだときと同じタグになること（名前・付け先の変更、削除、同じ秒の2つのバージョン、2つの rep、プラグインのタグを gkill で書き換えたとき）、記録が多いときと付け先から引けない rep が混ざるときは読まずに戻ること、ID を分けて渡すこと（SQLite の変数の上限を超える数で確かめる）、読み取りに失敗したらエラーを返すこと、索引を使うこと |
| `time_is_overlap_test.go` | 期間に重なる打刻だけを読む処理（ADR-0131）。全部読んでから絞った結果と同じこと（未終了・削除済み・編集・同じ秒の2つのバージョン）、期間の両端と秒未満、プラグインの打刻を gkill 側で動かしたとき編集前のものが残らないこと、1つの rep の失敗をエラーで返すこと、終了時刻の索引を使う実行計画 |
| `latest_data_address_rep_name_scan_test.go` | キャッシュrepの `GetLatestDataRepositoryAddress` が行ごとの `REP_NAME` 列を最新版アドレスへ入れること。集約の `GetRepName()` をバインドすると実在しない名前（`KmemoReps` 等）が書き込まれ、`GetKyou` の比較が一致することがなくなり「エラーも出ずに nil」になる |
| `get_typed_latest_version_test.go` | 型別の単体取得 `GetXxx(id, nil)` が最新版を返すこと（`get_kyou_latest_version_test.go` の型別 GetXxx への水平展開。kmemo/kc/lantana/nlog/urlog/timeis/mi の raw・cached と idf の raw をカバー） |
| `git_commit_log_cached_unique_test.go` | git キャッシュの重複行。開き直しでの自己修復と、並行 `UpdateCache`（TOCTOU）で重複が入らないこと |
| `git_commit_log_cached_miss_test.go` | 構築済みの git キャッシュで見つからない ID を検索しても下層の実リポジトリへ問い合わせないこと（構築前・バックグラウンド構築中だけ問い合わせる。ADR-0221）、同期・バックグラウンドの構築が失敗した回は `cacheBuilt` を true にせず従来のフォールバックを保つこと |
| `git_commit_log_worktree_config_test.go` | `.git/config` に `extensions.worktreeConfig` が設定された git リポジトリ（worktree ごとの設定を使うツールが足す）を `NewGitRep` が開けてコミットを読めること、他の未知の拡張は今までどおり開けないこと、go-git 単体ではまだ開けないこと（go-git が直ったら回避を外してよいという合図） |
| `latest_data_address_generation_test.go` | 最新版アドレス表の読み直しを書き込みの世代で省く仕組み。書き込みが無ければ SQL を実行しないこと、書き込み5種のどれでも世代が進むこと、世代を返さない DAO では毎回読み直すこと、書き込みと読み直しが並行しても書き終えた後の読み直しで全行が見えること（`-race` でも回す）。ベンチ `BenchmarkRefreshLatestDataRepositoryAddresses_NoWrite` を含む（ADR-0229） |
| `latest_data_address_collection_test.go` | `UpdateCache` が、中身が変わった rep だけから最新版アドレスを集めること（ADR-0235）。何も変わっていない2回目と3回目は、変わったかを答えられる rep からの収集も、表の全件読みも、`ANALYZE` もしないこと、1件足した回はその1件だけを書くこと、中断された `ANALYZE` を次の回に行うこと、集めている途中に取り込まれた記録を次の回に集めること、コミットの増えた git リポジトリだけを選ぶこと、表への書き込みに失敗した次の回に集め直すこと、記録の保存で表への書き込みだけが失敗しても次の回に入ること、git のコミットのオブジェクトが ref より後や、集めている途中に届いても入ること、ref からたどれる git のコミットを1回で全部集めること（指す先の無い ref・注釈付きタグ・浅いクローンなどを毎回集め直さないことも）。画面からの保存・ほかの端末からの同期・削除・プラグインのタグ・書き込みの失敗を乱数で混ぜ、毎回全部を集めたときと、表もメモリも同じになること。表が先に埋まっている状態（表をファイルに置く設定での起動・同じ利用者の2つ目）で開いても、前からある記録のアドレスがメモリに入ること |
| `word_search_fts_test.go` / `word_search_fts_bench_test.go` | ワード検索の候補を絞る FTS5 の索引（ADR-0231）。8種類のキャッシュ rep で、合成データと28通りの検索条件（テストの定義）を「索引なし・メモリの索引・ディスクの索引」で流して結果が同じこと（索引が実際に使われたことも数える）。索引に入る前に足した行・作り直しの直後・`UpdateCache` のあと・索引の DB が使えないとき・壊れたファイル・同時の検索と書き込みでも結果が欠けないこと。MATCH の式の作り方、末尾の ORDER BY の前に条件を入れること、候補を足した SQL がキャッシュ表を rowid で引くこと（EXPLAIN QUERY PLAN）、設定は最初の値だけが効くこと、8種類の検索関数に1行が入っていて行を消す関数が索引を無効にし VACUUM しないことをソースで確かめる。索引を待つ時間の上限と候補の件数の上限を超えたら索引を使わずに探し、結果は変わらないこと。ID の前方一致も見る7文字以上の語は、ID に無い文字を含むときだけ索引で絞り、大文字の ID・日本語の ID・UUID の形でない ID で見つかる行を落とさないこと（索引に入る前とあと・キャッシュを入れ直したあと。ID では一致しないという判断は、2万組（テストの定義）を SQLite の LIKE と比べる）。長い語や多くの語の AND でも使う3文字の並びの数に上限があること、NUL 文字を含む語では索引を使わないこと、索引の状態を1回だけ読むこと（ソースの検査）。ベンチは件数を環境変数で変え、索引の有無の時間の比を出す |
| `gkill_repositories_get_kyou_test.go` | `GkillRepositories.GetKyou` が最新版アドレス表に載っていないID（プラグインKyou・追加直後〜次回UpdateCacheまでのネイティブ記録）を updateTime 付きで取得しても panic せず解決すること |
| `gps_log_repositories_test.go` | GPSLog 集約の rep 横断の重複排除 |
| `plugin_diagnostics_test.go` | プラグイン診断情報。stderr リングバッファ（末尾保持・一周時の行境界・過大書き込み）と型別索引の統計。「is_alive=true なのに0件」の理由が診断できなかった件の回帰 |
| `ur_log_favicon_test.go` | favicon 取得の ur_log 側からの呼び出し。取れたバイト列が画像であることを確かめてから保存すること（エラーページを200で返すサイトのHTMLが混入した件の回帰）、デコード前の寸法検査、空ホスト名では取得に行かないこと |
| `ur_log_title_test.go` | ブックマークのタイトル取得（`getTitle`）。`<title>` が空・無いページでは `og:title`、次に `twitter:title` を使うこと、前後の空白を除くこと、どれも無ければ空文字（タイトルが空のまま保存されて一覧に URL しか出なかった件の回帰） |
| `ur_log_fill_skip_test.go` | `FillURLogFieldSkipping` の抑止フラグ。両方 skip なら外向き取得が1回も走らず ID・RelatedTime だけ補完されること、favicon だけ skip してもメタデータ補完は動くこと（引数順の非対称呼び出しで入れ替わりを検出）、互換ラッパ `FillURLogField` は従来どおり両方取得すること |
| `ur_log_to_utf8_test.go` | 題名取得で UTF-8 でないページを読んだときの変換（`toUTF8`、x/text）。Shift_JIS・EUC-JP の本文が元の文に戻る。UTF-8 として正しい本文はそのまま |
| `ur_log_refetch_test.go` | ブックマークの再取得（`RefetchURLogField`）。取れなかった項目には前の値が残り、取れた項目は置き換わること。LAN の中を指す URL の名前や住所を、外部の favicon サービスへ送らないこと |
| `idf_ffmpeg_input_formats_test.go` | ffmpeg / ffprobe に読ませる形式の制限（`ffmpegInputFormats`）。動画と画像の拡張子ごとに実ファイルを作ってサムネイルが作れること、動画の名前を付けた HLS・DASH・concat の一覧から別のファイルの絵を取り出せないこと、入力のある呼び出しすべてにプロトコルと形式の制限が対で付くこと、外部ツールを名前ではなく `external_tools` の返した場所で起動していること（ADR-0717・ADR-1006。ffmpeg が無い環境では実ファイルの分をスキップ） |
| `idf_media_frames_test.go` | 動画のコマをまとめて取る処理（[ADR-0132](../../../../../documents/adr/0132-prepare-media-while-computing.md)）。1コマずつ取ったものと同じ絵になること、取れないコマが混ざっていても残りが取れること、途中のファイルが残らないこと。プラグインの添付にも使う縮小の入口（`ThumbRequest`。[ADR-0329](../../../../../documents/adr/0329-plugin-attachments-use-idf-thumbnails.md)）は、外部ツールが無くても写真を縮小し、動く WebP と動画では「ツールが無い」と分かるエラーになること |
| `ur_log_url_scheme_test.go` | ブックマークの URL として保存してよいかの判定 `IsAllowedURLogURL`。空・スキーム無し・http / https は通し、`javascript:`（大文字小文字・先頭の空白・途中のタブ・制御文字を含む）・`data:`・`vbscript:`・`file:`・`ftp:` は拒むこと（ADR-0716） |
| `attached_cached_unwrap_test.go` | 付随データ（タグ・テキスト）のキャッシュrepの `UnWrapTyped` が leaf まで降りること。1階層しか取り除かないと集約自身が leaf として返り、`GetRepName()` が実在しない "TagReps" / "TextReps" を返して `get_rep_infos_mcp` の書き込み先案内が実際の書き込み先と食い違う（実際に使ったときのレビューで見つかった件の回帰） |
| `sql_column_order_scan_test.go` | ソースコードをスキャンする検査。`reps/` と `reps/cache/` の SQL を go/ast でまとめ、SELECT の列と `rows.Scan`、INSERT の列と引数（構築関数でプリペアして別の関数で実行する文も欄名で対応を調べる）の順が作成・更新の欄や ID などの位置で食い違えば失敗させる。比較した件数の下限と、入れ替えた合成ソースを見つけることも確かめる |
| `table_name_quote_test.go` | 引用が要る利用者 ID（`-`・空白・`.`・日本語・`"`）を含む表名で全キャッシュ rep（14型）と最新版アドレス表を作り、`UpdateCache`・`GetLatestDataRepositoryAddress`・型ごとの検索・1件取得・履歴・ボード名一覧がエラー無しで書いた記録を返すこと。あわせてソーススキャンで、`tableName` / `tableNameAlias` へは文字列リテラルか `sqlite3impl.QuoteIdent(...)` しか入れず、`fmt.Sprintf` / `Fprintf` へ `dbName` を引用せずに渡さないことを確かめる（`GenerateFindSQLCommon` は受け取った名前をそのまま相関サブクエリへ埋める） |
| `rows_err_check_test.go` | ソースコードをスキャンする検査。`rows.Next()` ループの後に `rows.Err()` を確認しない関数がまた現れたら失敗させる（見ないと反復途中のエラーで「部分的な結果」を成功として返す） |
| `secure_join_test.go` | `SecureJoin` が rootDir の真下だけを許可すること（rootDir がドライブの直下・`/`・現在のフォルダでも）。rootDir 自身を返すと、呼び出し元（アップロード保存先・サムネ/動画配信元・ZIP展開先）がディレクトリをファイルとして扱うことになる |
| `testhelper_test.go` | テストヘルパーユーティリティ |
| `cache/latest_data_repository_address_dao_sqlite3_impl_test.go` | キャッシュアドレス DAO |
| `cache/latest_data_repository_address_upsert_test.go` | 最新版アドレス表への書き込み（INSERT … ON CONFLICT DO UPDATE の1文）が、以前の DELETE と INSERT の2文と同じ結果になること。1件ずつ書く関数と複数件を書く関数を、メモリ DB とファイル DB の両方で、全列の値と型・行数・索引を使う読み取りの結果まで比べる（付いている先の ID が NULL に戻る、同じ ID が1回に2つあれば後のものが残る、更新時刻が古い行でも上書きする）。書き込みに失敗したら元の行が残ること。ベンチ `BenchmarkAddOrUpdateLatestDataRepositoryAddresses` / `BenchmarkAddOrUpdateLatestDataRepositoryAddress`（同じプロセスで交互に実行した時間の比と確保回数）を含む |
| `rep_cache_updater/rep_cache_updater_test.go` | キャッシュ更新処理 |

## テスト内容

- **CRUD 操作**: 各データ型の Create / Read / Update / Delete
- **検索・フィルタ**: ID 検索、日付範囲検索、全件取得
- **IDFKyou**: 追加・取得・カレンダーフィルタ・論理削除・履歴・OnlyLatestData・IsZip検出・Rep名取得の11テストケース
- **4層リポジトリパターン**: interface → SQLite3 実装 → キャッシュ実装 → 一時実装の各層
- **キャッシュ管理**: キャッシュアドレスの解決、キャッシュの更新とクリア

### キャッシュ実装は「Addした直後にGetで取り直せる」まで見る

`TestCachedNotification_AddAndGet` は以前
「キャッシュ実装は直接 Add して Get しても書いた記録を返さない」と書いて `GetRepName` が
空でないことだけを確認していたが、返らなかったのは仕様ではなく
`GetNotification` のバインドずれ（キャッシュ側のSELECTは `REP_NAME` を列から読むので
プレースホルダは1つしかないのに `queryArgs` に `repName` を積んでいて、
`WHERE ID` に `"notification"` が入っていた）が原因だった。
本番のデフォルトは `--cache_in_memory=true` なので、この経路が正しく動かないと
通知の編集・削除が `ERR000280` で必ず失敗する。

キャッシュ実装を足す・直すときは、`TestCachedReKyou_AddAndGet` と同じく
**取り直した中身**まで確認すること。書いた中身が返らないなら実装側を疑う。

### `plugin_repository_impl_test.go`（プラグインのサブプロセス管理）

`plugin_repository_impl.go` はプラグインバイナリをサブプロセスとして起動し、
stdio の改行区切りJSONで会話する。ここが正しく動かないと
「プラグインの記録だけ出ない」「1つのプラグインが固まって画面全体の読み込みが終わらない」
といった形で表面化する。

外部バイナリをビルドせずに検証するため、標準ライブラリ `os/exec` のテストで使われている
**テストバイナリ自身を再exec する方式**をとっている。`TestMain` が環境変数
`GKILL_TEST_PLUGIN_MODE` を見て、テスト用プラグインとして通信仕様に従って応答する。
`pluginRepositoryImpl` は実行ファイルを `filepath.Join(pluginDir, Executable[+".exe"])`
で解決するので、`pluginDir` にテストバイナリのあるディレクトリ、`Executable` に
テストバイナリ名を渡すと自分自身が起動する。

- **遅延起動**: リポジトリを作っただけではプロセスが起動せず、最初のクエリで起動する。
  2回目以降のクエリではプロセスを使い回す
- **やり取り**: `FindKyous` / `GetKyou` / `GetKyouHistories` / `GetContentHTML` /
  `GetConfigHTML` / `PostConfig` / `IsAlive` が stdio 越しに送って正しく返ってくる。
  テスト用プラグインはクエリの Words をそのまま Kyou のIDに詰めて返すので、
  `FindQuery` → `PluginQuery` の変換が働いているかも同時に見える
- **検索条件の全体**: `find_query`（IDs・Reps・IncludeEndTimeIs。UpdateCache は除く）と `words_skip_id_match` が
  プラグインに届き、呼び出し元の FindQuery は書き換えないこと。型別索引の問い合わせ（`indexFetchAll`）は
  IncludeEndTimeIs だけを立てた絞り込みなし（IDs・Reps は nil）であること。テスト用プラグイン `echo_find_query` が
  受け取った中身を Kyou の ID に詰めて返す（`TestPluginRepository_FindQueryReachesPlugin` /
  `TestPluginRepository_IndexFetchAllSendsUnfilteredFindQuery`。[ADR-0318](../../../../../documents/adr/0318-pass-find-query-to-plugins.md)）
- **IDフィルタ**: `IDs` は `find_query` でプラグインへ渡すが、従わないプラグインもある（テスト用プラグインも見ない）ので、
  gkill側で補完しないとID指定検索にプラグインの全件が混入する
- **終了の TimeIs**: 頼まれていない `timeis_end` をプラグインが返しても IncludeEndTimeIs が false なら除外し、
  true なら返して期間は終了時刻で判定すること（`TestPluginRepository_FindKyousFiltersTimeIsEndByIncludeEndTimeIs`）
- **自動再起動**: プラグインが異常終了しても次のリクエストで再起動され、呼び出し側にはエラーが見えない
- **デッドライン**: 応答しないプラグインが Deadline で打ち切られ、かつリトライ対象外
  （起動は1回きり）であること。あわせて Deadline 超過ではプロセスが**回収**され、
  次の呼び出しで起動し直されること
- **呼び出し元のキャンセル**: HTTPクライアントの切断（＝ context のキャンセル）では
  プラグインプロセスまで一緒に終了させないこと。フロントは全リクエストに `AbortController` を
  付けているので、ここを混同すると画面を操作するだけでプラグインが終了してしまう。
  起動回数だけでは kill を検出できないため、キャンセル後にもう一度呼び出して
  同じプロセスで応答が返ることまで確認する
- **古い応答の読み捨て**: 打ち切った呼び出しの応答が遅れて届いても、レスポンスIDの
  確認で読み捨てられ、後続の呼び出しに混入しないこと
- **1件ずつ順に処理**: stdio は1本しかないので、並行リクエストが容量1のチャネル（`callSlot`）で1件ずつ順に処理され
  レスポンスが取り違わらないこと（テスト用プラグインが KyouID をそのまま返すので検出できる）。
  順番待ちが `maxPluginQueueWait`（デフォルト10秒）を超えた呼び出しは `ErrPluginBusy` になるだけで、
  プロセスは回収されないこと
- **順番待ちが呼び出し元の期限で終わってもビジー**（`TestAcquireCallSlot_DeadlineWhileQueuedIsBusy`）:
  待ちの上限は呼び出し元の残り時間にそろえるので、上限タイマーと期限がほぼ同時に切れる。
  期限の側が選ばれても `ErrPluginBusy` になり、キャンセルは `context.Canceled` のまま返ること。
  ここで通常の期限切れを返すと、負荷が高いとき（フルスイートの中など）だけ上の順番待ちのテストが失敗する

### `gkill_repositories_test.go`（最新版アドレスキャッシュの排他制御）

`GkillRepositories` はユーザ+デバイス単位で共有され、検索（`FindKyous`）と
追加/更新（`usecase`, `handle_commit_tx`）の両方から同時に触られる。
最新版アドレスの map をロックなしでそのまま公開すると、
「rykv の自動更新中に KFTL で投稿する」「タブを2枚開く」だけで
`concurrent map read and map write` が起き、recover できない fatal error で
サーバプロセスごと異常終了する。

**`go test -race` で検出させることを狙ったテスト**なので、
通常実行で問題なく通ったことは正常性の証明にならない。

- **1件ずつの並行読み書き**: `SetLatestDataRepositoryAddress` と
  `GetLatestDataRepositoryAddress` が同時に走っても異常終了せず、書いた分がすべて読めること
- **map全体の差し替えとの並行**: 検索開始時のキャッシュ再取得
  （`SetLatestDataRepositoryAddresses`）は map のヘッダごと入れ替わるため、
  読み手が旧 map を見ている最中の切り替えで特に問題が起きやすい
- **nil map からの初期化**: 一度も検索を通していない状態で追加操作が来ても
  panic しないこと（「初回検索前に KFTL で投稿する」経路で実際に起きる）

## 実行方法

```bash
cd src/server && go test ./gkill/dao/reps/...
```

または:

```bash
npm run test_server
```
