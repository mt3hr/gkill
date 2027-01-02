# reps - メインリポジトリ層

## 概要

gkill の全データ型に対する Repository インタフェースと実装を提供するパッケージ。
SQLite3 をバックエンドとし、4層のアーキテクチャで構成されている。
フロントエンド側の対応データモデル: `src/client/classes/datas/`

## 設計思想

### 4層リポジトリアーキテクチャ

各データ型に対して以下の4層（+エンティティ定義）でファイルが構成される:

```
1. エンティティ定義:        xxx.go               — データ構造体
2. リポジトリインタフェース:  xxx_repository.go    — Go interface
3. SQLite3 実装:            xxx_repository_sqlite3_impl.go — DB 直接操作
4. キャッシュ付き実装:       xxx_repository_cached_sqlite3_impl.go — キャッシュラッパー
                           xxx_repository_sqlite3_impl_local_cached.go — ローカルキャッシュ
5. 一時リポジトリ:           xxx_temp_repository.go — トランザクション用インタフェース
                           xxx_repository_temp_sqlite3_impl.go — トランザクション用実装
```

加えて、複数リポジトリの集約型:
```
6. 集約リポジトリ:           xxx_repositories.go  — 複数リポジトリをまとめるインタフェース
```

### Append-Only 方式

データの更新は既存レコードの上書きではなく、**新しいレコードの追加**で表現される。
最新のレコードが有効なデータとなり、履歴が自然に保持される。

### GkillRepositories

`gkill_repositories.go` で定義される `GkillRepositories` 構造体が、
全リポジトリの集約アクセスポイントとして機能する。
ユースケース層（`usecase/`）からはこの構造体を経由して各リポジトリにアクセスする。

### 集約の並列処理の実装と逐次処理の実装

集約型（`Repositories` / `XxxRepositories`）は各リポジトリを `threads.Go` で**並列**に呼ぶ。
`threads.Go` は `runtime.NumCPU()` 個の有界セマフォを**呼び出し元goroutine上で同期取得**するため、
スロットを保持したまま内側でもスロットを取ろうとすると枯渇して恒久ハングする。

そのため「リポジトリ実装の中から集約を呼ぶ」経路には**逐次処理の実装**を用意してある。

| 集約 | 逐次処理の実装 | 使う場面 |
|---|---|---|
| `Repositories` | `FindKyousSequential` | ReKyou / MiReKyou がワード検索をターゲットへ委譲するとき |
| `GitCommitLogRepositories` | `FindKyousSequential` / `FindGitCommitLogSequential` / `GetGitCommitLogSequential` / `GetKyouSequential` / `GetKyouHistoriesSequential` / `FindGitCommitLogByIDsSequential` / `GetLatestDataRepositoryAddressSequential` | キャッシュのバックグラウンド初回ビルド中に下層へフォールバックするとき |

逐次処理の実装はインターフェースには載せず具象型のみに持たせ、呼ぶ側は型アサーションで分岐する。
新しく「rep の中から全rep横断」を足すときも同じ形にすること。
回帰テストは `re_kyou_cached_deadlock_test.go` と `git_commit_log_cached_nested_pool_test.go`。

`Close` は並列にしない。集約の `Close` はどれも `closeAllReps`（`repositories.go`）で先頭から順に閉じる
（キャッシュ rep が共有のロックを取ったまま呼ぶため。`close_reps_test.go` が検査する）。

### doc コメントの方針

`*_repository.go` のインターフェースメソッド（461件）と `gkill_server_api` の `HandleXxx`（110件）は
**doc コメント 100% を維持**する（`verify_docs` が網羅率を自動でチェックする）。
共通仕様の全文は基底 `repository.go` に1回だけ書き、型別ファイルは
「仕様は `Repository.Xxx` を参照。」の1行参照＋型固有の差分のみにする。

## データ型別ファイル一覧

### 基底エンティティ

| ファイル | 説明 |
|---------|------|
| `kyou.go` | **Kyou** — 全データ型の基底エンティティ。ID, CreateTime, UpdateTime 等の共通フィールド |
| `repository.go` | `Repository` インタフェース — 全リポジトリの基底インタフェース |
| `repositories.go` | `Repositories` — 複数リポジトリ集約の基底インタフェース |
| `gkill_repositories.go` | `GkillRepositories` — 全データ型のリポジトリを統合管理する構造体 |
| `temp_reps.go` | `TempReps` — トランザクション用一時リポジトリの集約 |
| `commit_tx.go` | `GkillRepositories.CommitTx` / `DiscardTx` — 一時リポジトリに積んだ全種別を、書き込み rep のファイルを ATTACH した1接続の SQLite トランザクションで確定する（失敗したら何も書かない。ADR-0219） |

### Kmemo（テキストメモ）— 8ファイル

| ファイル | 層 |
|---------|---|
| `kmemo.go` | エンティティ定義 |
| `kmemo_repository.go` | インタフェース |
| `kmemo_repositories.go` | 集約インタフェース |
| `kmemo_repository_sqlite3_impl.go` | SQLite3 実装 |
| `kmemo_repository_cached_sqlite3_impl.go` | キャッシュ付き実装 |
| `kmemo_repository_sqlite3_impl_local_cached.go` | ローカルキャッシュ実装 |
| `kmemo_temp_repository.go` | 一時リポジトリインタフェース |
| `kmemo_repository_temp_sqlite3_impl.go` | 一時リポジトリ実装 |

### KC（数値記録）— 8ファイル

| ファイル | 層 |
|---------|---|
| `kc.go` | エンティティ定義 |
| `kc_repository.go` | インタフェース |
| `kc_repositories.go` | 集約インタフェース |
| `kc_repository_sqlite3_impl.go` | SQLite3 実装 |
| `kc_repository_cached_sqlite3_impl.go` | キャッシュ付き実装 |
| `kc_repository_sqlite3_impl_local_cached.go` | ローカルキャッシュ実装 |
| `kc_temp_repository.go` | 一時リポジトリインタフェース |
| `kc_repository_temp_sqlite3_impl.go` | 一時リポジトリ実装 |

### Lantana（気分値）— 8ファイル

| ファイル | 層 |
|---------|---|
| `lantana.go` | エンティティ定義 |
| `lantana_repository.go` | インタフェース |
| `lantana_repositories.go` | 集約インタフェース |
| `lantana_repository_sqlite3_impl.go` | SQLite3 実装 |
| `lantana_repository_cached_sqlite3_impl.go` | キャッシュ付き実装 |
| `lantana_repository_sqlite3_impl_local_cached.go` | ローカルキャッシュ実装 |
| `lantana_temp_repository.go` | 一時リポジトリインタフェース |
| `lantana_repository_temp_sqlite3_impl.go` | 一時リポジトリ実装 |

### Mi（タスク）— 8ファイル

| ファイル | 層 |
|---------|---|
| `mi.go` | エンティティ定義 |
| `mi_repository.go` | インタフェース |
| `mi_repositories.go` | 集約インタフェース |
| `mi_repository_sqlite3_impl.go` | SQLite3 実装 |
| `mi_repository_cached_sqlite3_impl.go` | キャッシュ付き実装 |
| `mi_repository_sqlite3_impl_local_cached.go` | ローカルキャッシュ実装 |
| `mi_temp_repository.go` | 一時リポジトリインタフェース |
| `mi_repository_temp_sqlite3_impl.go` | 一時リポジトリ実装 |

### Nlog（支出記録）— 8ファイル

| ファイル | 層 |
|---------|---|
| `nlog.go` | エンティティ定義 |
| `nlog_repository.go` | インタフェース |
| `nlog_repositories.go` | 集約インタフェース |
| `nlog_repository_sqlite3_impl.go` | SQLite3 実装 |
| `nlog_repository_cached_sqlite3_impl.go` | キャッシュ付き実装 |
| `nlog_repository_sqlite3_impl_local_cached.go` | ローカルキャッシュ実装 |
| `nlog_temp_repository.go` | 一時リポジトリインタフェース |
| `nlog_repository_temp_sqlite3_impl.go` | 一時リポジトリ実装 |

### URLog（ブックマーク）— 8ファイル

| ファイル | 層 |
|---------|---|
| `ur_log.go` | エンティティ定義 |
| `ur_log_repository.go` | インタフェース |
| `ur_log_repositories.go` | 集約インタフェース |
| `ur_log_repository_sqlite3_impl.go` | SQLite3 実装 |
| `ur_log_repository_cached_sqlite3_impl.go` | キャッシュ付き実装 |
| `ur_log_repository_sqlite3_impl_local_cached.go` | ローカルキャッシュ実装 |
| `ur_log_temp_repository.go` | 一時リポジトリインタフェース |
| `ur_log_repository_temp_sqlite3_impl.go` | 一時リポジトリ実装 |

### TimeIs（タイムスタンプ）— 8ファイル

| ファイル | 層 |
|---------|---|
| `time_is.go` | エンティティ定義 |
| `time_is_repository.go` | インタフェース |
| `time_is_repositories.go` | 集約インタフェース |
| `time_is_repository_sqlite3_impl.go` | SQLite3 実装 |
| `time_is_repository_cached_sqlite3_impl.go` | キャッシュ付き実装 |
| `time_is_repository_sqlite3_impl_local_cached.go` | ローカルキャッシュ実装 |
| `time_is_temp_repository.go` | 一時リポジトリインタフェース |
| `time_is_repository_temp_sqlite3_impl.go` | 一時リポジトリ実装 |

### Tag — 8ファイル

| ファイル | 層 |
|---------|---|
| `tag.go` | エンティティ定義 |
| `tag_repository.go` | インタフェース |
| `tag_repositories.go` | 集約インタフェース |
| `tag_repository_sqlite3_impl.go` | SQLite3 実装 |
| `tag_repository_cached_sqlite3_impl.go` | キャッシュ付き実装 |
| `tag_repository_sqlite3_impl_local_cached.go` | ローカルキャッシュ実装 |
| `tag_temp_repository.go` | 一時リポジトリインタフェース |
| `tag_repository_temp_sqlite3_impl.go` | 一時リポジトリ実装 |

### Text — 8ファイル

| ファイル | 層 |
|---------|---|
| `text.go` | エンティティ定義 |
| `text_repository.go` | インタフェース |
| `text_repositories.go` | 集約インタフェース |
| `text_repository_sqlite3_impl.go` | SQLite3 実装 |
| `text_repository_cached_sqlite3_impl.go` | キャッシュ付き実装 |
| `text_repository_sqlite3_impl_local_cached.go` | ローカルキャッシュ実装 |
| `text_temp_repository.go` | 一時リポジトリインタフェース |
| `text_repository_temp_sqlite3_impl.go` | 一時リポジトリ実装 |

### Notification — 8ファイル

| ファイル | 層 |
|---------|---|
| `notification.go` | エンティティ定義 |
| `notification_repository.go` | インタフェース |
| `notification_repositories.go` | 集約インタフェース |
| `notification_repository_sqlite3_impl.go` | SQLite3 実装 |
| `notification_repository_cached_sqlite3_impl.go` | キャッシュ付き実装 |
| `notification_repository_sqlite3_impl_local_cached.go` | ローカルキャッシュ実装 |
| `notification_temp_repository.go` | 一時リポジトリインタフェース |
| `notification_repository_temp_sqlite3_impl.go` | 一時リポジトリ実装 |

### ReKyou（リポスト）— 8ファイル

| ファイル | 層 |
|---------|---|
| `re_kyou.go` | エンティティ定義 |
| `re_kyou_repository.go` | インタフェース |
| `re_kyou_repositories.go` | 集約インタフェース |
| `re_kyou_repository_sqlite3_impl.go` | SQLite3 実装 |
| `re_kyou_repository_cached_sqlite3_impl.go` | キャッシュ付き実装 |
| `re_kyou_repository_sqlite3_impl_local_cached.go` | ローカルキャッシュ実装 |
| `re_kyou_temp_repository.go` | 一時リポジトリインタフェース |
| `re_kyou_repository_temp_sqlite3_impl.go` | 一時リポジトリ実装 |

### MiReKyou（既存記録のタスク化）— 9ファイル

タイトルを持たず `target_id` で元の Kyou を指す Mi。表示内容は常に元の Kyou から解決する。
`data_type` は `mirekyou_create` / `_check` / `_limit` / `_start` / `_end` の5種類の行に分かれるため、
前方一致で判定するコードは **`mirekyou` を `mi` より先に**評価すること。

| ファイル | 層 |
|---------|---|
| `mi_re_kyou.go` | エンティティ定義 |
| `mi_re_kyou_sql.go` | SQL 定義（5種類の行の生成を含む） |
| `mi_re_kyou_repository.go` | インタフェース |
| `mi_re_kyou_repositories.go` | 集約インタフェース |
| `mi_re_kyou_repository_sqlite3_impl.go` | SQLite3 実装 |
| `mi_re_kyou_repository_cached_sqlite3_impl.go` | キャッシュ付き実装 |
| `mi_re_kyou_repository_sqlite3_impl_local_cached.go` | ローカルキャッシュ実装 |
| `mi_re_kyou_temp_repository.go` | 一時リポジトリインタフェース |
| `mi_re_kyou_repository_temp_sqlite3_impl.go` | 一時リポジトリ実装 |

### IDFKyou（ファイル）— 10ファイル

| ファイル | 層 |
|---------|---|
| `idf_kyou.go` | エンティティ定義 |
| `idf_kyou_repository.go` | インタフェース |
| `idf_kyou_repositories.go` | 集約インタフェース |
| `idf_kyou_repository_sqlite3_impl.go` | SQLite3 実装 |
| `idf_kyou_repository_cached_sqlite3_impl.go` | キャッシュ付き実装 |
| `idf_kyou_repository_sqlite3_impl_local_cached.go` | ローカルキャッシュ実装 |
| `idf_kyou_temp_repository.go` | 一時リポジトリインタフェース |
| `idf_kyou_temp_repository_sqlite3_impl.go` | 一時リポジトリ実装 |
| `idf_file_url.go` | IDF ファイル URL 生成ユーティリティ |
| `idf_media_frames.go` | 意味検索のために、画像と動画を縮めた JPEG にする |

### Git Commit Log — 6ファイル

| ファイル | 層 |
|---------|---|
| `git_commit_log.go` | エンティティ定義 |
| `git_commit_log_repository.go` | インタフェース |
| `git_commit_log_repositories.go` | 集約インタフェース |
| `git_commit_log_repository_cached_sqlite3_impl.go` | キャッシュ付き実装 |
| `git_commit_log_repository_local_dir_impl.go` | ローカルディレクトリからの読み取り実装 |
| `git_commit_log_worktree_config.go` | `extensions.worktreeConfig` が有効な git リポジトリを開くための回避 |

### GPS Log — 4ファイル

| ファイル | 層 |
|---------|---|
| `gps_log.go` | エンティティ定義 |
| `gps_log_repository.go` | インタフェース |
| `gps_log_repositories.go` | 集約インタフェース |
| `gps_log_repository_gpx_dir_impl.go` | GPX ディレクトリからの読み取り実装 |

### Plugin（プラグイン Kyou）— 2ファイル

| ファイル | 説明 |
|---------|------|
| `plugin_repository.go` | プラグインリポジトリのインタフェース |
| `plugin_repository_impl.go` | プラグインサブプロセスのライフサイクル管理実装（起動、容量1のチャネル `callSlot` によるスロット制御付き stdio 通信、クラッシュ時の自動再起動）。stdio の改行区切り JSON でプラグインバイナリと通信する。1件ずつ順に処理するための制御は mutex ではなくチャネルで行い、**デッドラインはスロットを取ってから設定する**。順番待ちの上限は別枠（`maxPluginQueueWait`、デフォルト10秒）で、待ちきれなければ `ErrPluginBusy` を返すだけでプロセスには手を出さない |

### ファイルサーバ — 3ファイル

| ファイル | 説明 |
|---------|------|
| `idf_thumb_file_server.go` | サムネイル画像のファイルサーバ |
| `idf_video_file_server.go` | 動画ファイルのファイルサーバ |
| `idf_external_tools.go` | 上の2つが使う外部ツール（ffmpeg / ffprobe / vips）の入口。場所は `gkill/external_tools` が決める（`$GKILL_HOME/tools` → PATH）。ffmpeg（サムネイルは vips も）を入れた日時より古い「失敗」のマークを無効にするのもここ（ADR-1006・ADR-1009） |

### ワード検索の索引（SQLite FTS5）— 2ファイル

| ファイル | 説明 |
|---------|------|
| `word_search_fts.go` | キャッシュの表1つに対する索引（作る・引く・捨てる）と、検索の SQL へ足す候補の条件 |
| `word_search_fts_attach.go` | キャッシュを持つ8種類（Kmemo / URLog / Nlog / TimeIs / KC / Mi / Text / Notification）のリポジトリに索引を付け、裏で作り始める |

キャッシュの表の文を、FTS5 の trigram（3文字ずつ区切った索引）に入れ、ワード検索で調べる行を減らす
（[ADR-0231](../../../../../documents/adr/0231-word-search-fts5-candidates-by-rowid.md)）。必ず守る条件:

- 今のワード検索の SQL に、候補の条件を AND で足すだけにする。元の LIKE・除外語・期間などの条件は残すので、**候補が「一致する行」を全部含んでいれば結果は変わらない**
- 索引に入れ終わった行より新しい行は、必ず候補に入れる（書き込みのたびに索引を足さなくても、足した記録が検索に出る）
- キャッシュの表の行を1つでも消したら（一部の行だけを消す更新も、全件の入れ直しも）索引を捨て、作り直しが終わるまでは索引を使わずに検索する。行を足しただけなら捨てない
- 7文字以上の語は ID の前方一致でも見つかるので、索引に入れた行の ID に無い文字を含むとき（日本語の語など）だけ索引で絞る
- 3文字未満の語・NUL 文字を含む語・ID で一致しうる7文字以上の語・候補が多すぎる語・索引を引けなかったときは、索引を使わない。git のコミットログは対象外

索引の DB はキャッシュの DB と別に持つ。サーバ設定 `is_fts_cache_in_memory` が有効（デフォルト）ならメモリに、無効なら `$GKILL_HOME/caches/word_search_fts/<利用者>` に置く。

### 共通ユーティリティ・横断ヘルパ — 22ファイル

| ファイル | 説明 |
|---------|------|
| `local_rep_cache_path.go` | ローカルキャッシュ実装のキャッシュ DB パス解決。パス要素として使える値かを検証してからパスを組み立てる |
| `unused_derived_cache.go` | サムネイル・互換動画・ZIP のキャッシュのうち、元のファイルが無くなったものを見分ける。ZIP の展開先の名前（`ZipCacheFolderName`）もここで決める（ADR-0232） |
| `local_rep_cache_copy.go` | 元 DB ファイルをローカルキャッシュへコピーし直す必要があるかの判定（mtime + サイズ） |
| `db_file_change_detector.go` | rep の実 DB ファイルが前回のキャッシュ再構築から変わったかの検知（フルリビルドの抑止） |
| `cache_table.go` | キャッシュ rep の表の中身を、元の DB とそろえる。違う行だけを書き、同じ中身になると言い切れなければ全行を入れ直す（13種類で共通。ADR-0237） |
| `write_through_during_rebuild.go` | キャッシュ rep を更新しているあいだに足された行を覚えておき、入れ直しに足す（13種類で共通。ADR-0203 の追記） |
| `update_cache_stat.go` | `UpdateCache` の rep 単位の所要時間の集計と遅い rep のログ出し |
| `rep_load_failures.go` | 構築時に読み込めなかった rep の記録（警告メッセージへ載る。パスは入れない） |
| `find_warnings.go` | 検索中に起きた「致命的ではない欠落」（プラグイン失敗等）を context 経由で集める |
| `find_word_match.go` | キーワード検索の対象テキストの組み立て（IDF の本文・git のコミットメッセージ。判定本体は `api/find_word`）。IDF は、本文を読まなくても答えが決まるときはファイルを開かない（`idfKyouMatchesWords`） |
| `find_kyous_stat.go` | 検索の rep 単位の所要時間の集計と、遅い rep のログ出し |
| `latest_data_address_generation.go` | 最新版アドレス表への書き込みの回数（世代）を数える |
| `latest_data_address_collection.go` | `UpdateCache` で最新版アドレスを集め直す rep を、中身が変わったものだけに絞る（ADR-0235） |
| `row_string_interner.go` | 1回の検索で読む行の、同じ値の文字列を1つにまとめる（メモリの節約） |
| `tag_ref.go` | 全部のタグを、名前と付け先だけで読む。その名前のタグがあることを、全部を読まずに索引で確かめる |
| `tag_ref_by_target.go` | 決まった記録に付いたタグだけを、付け先の索引で読む（ADR-0138） |
| `live_tag_names.go` | タグ名の一覧を、全部のタグを読まず、名前ごとに、消していないタグが1つ見つかるまでだけ読んで作る（ADR-0112 の追記） |
| `time_is_overlap.go` | ある時刻や期間に動いていた打刻だけを読む |
| `target_resolution_memo.go` | ReKyou / MiReKyou のワード委譲検索で参照先の解決をメモ化する（ADR-0107） |
| `gps_log_period.go` | `GetGPSLogs` の期間指定の正規化 |
| `gps_log_repository_plugin_impl.go` | GPS ログを提供するプラグインを `GPSLogRepository` として見せるアダプタ |
| `plugin_typed_index.go` | プラグインが返した型別データ・付随データのインメモリ索引（provides の実体。常駐ビルダ + WAL） |
| `plugin_typed_adapters.go` | 型別データ（Kmemo / KC / Nlog / … / GitCommitLog）を既存のリポジトリのインターフェースに合わせるアダプタ。索引から即答し、プラグインへは問い合わせない |
| `plugin_attached_adapters.go` | 付随データ（タグ・テキスト・通知）を既存のリポジトリのインターフェースに合わせるアダプタ |
| `plugin_stderr_ring.go` | プラグインの stderr の直近分を保持するリングバッファ（`last_error` の材料） |

## サブディレクトリ

### `cache/`（3ファイル）

リポジトリアドレスの最新データキャッシュ管理。

| ファイル | 説明 |
|---------|------|
| `latest_data_repository_address.go` | 最新データリポジトリアドレスのエンティティ |
| `latest_data_repository_address_dao.go` | DAO インタフェース |
| `latest_data_repository_address_dao_sqlite3_impl.go` | SQLite3 実装 |

### `rep_cache_updater/`（5ファイル）

監視を有効にした rep（`IsWatchTargetForUpdateRep`。デフォルトは無効）のファイルが変わったときに、キャッシュを更新する。

| ファイル | 説明 |
|---------|------|
| `cache_updatable.go` | キャッシュ更新可能インタフェース |
| `latest_repository_address_cache_updater.go` | 最新リポジトリアドレスのキャッシュ更新 |
| `rep_cache_updater.go` | キャッシュ更新メインロジックのインタフェース |
| `rep_cache_updater_impl.go` | キャッシュ更新メインロジックの実装 |
| `watch_target_entry.go` | 監視対象エントリ定義 |

## 開発ガイドライン

### 新しいデータ型を追加する場合

1. `xxx.go` でエンティティ構造体を定義（`Kyou` を埋め込む）
2. `xxx_repository.go` で Repository インタフェースを定義
3. `xxx_repositories.go` で集約インタフェースを定義
4. `xxx_repository_sqlite3_impl.go` で SQLite3 実装を作成
5. `xxx_repository_cached_sqlite3_impl.go` でキャッシュ付き実装を作成
6. `xxx_repository_sqlite3_impl_local_cached.go` でローカルキャッシュ実装を作成
7. `xxx_temp_repository.go` で一時リポジトリインタフェースを定義
8. `xxx_repository_temp_sqlite3_impl.go` で一時リポジトリ実装を作成
9. `gkill_repositories.go` に新しいリポジトリフィールドを追加
10. `temp_reps.go` に一時リポジトリフィールドを追加

### 命名規則

- エンティティ名: PascalCase（例: `Kmemo`, `TimeIs`, `URLog`）
- ファイル名: snake_case（例: `kmemo_repository.go`, `time_is_repository.go`）
- 集約型: `XxxRepositories`（複数形）
- 実装型: `XxxRepositorySqlite3Impl`, `XxxRepositoryCachedSqlite3Impl` 等

### Git Commit Log / GPS Log の特殊性

これらは SQLite3 を直接使わず、ローカルディレクトリや GPX ファイルから読み取る実装:
- `git_commit_log_repository_local_dir_impl.go` — git リポジトリから直接読み取り
- `gps_log_repository_gpx_dir_impl.go` — GPX ファイルディレクトリから読み取り
