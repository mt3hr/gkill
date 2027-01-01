# dao - データアクセス層

## 概要

gkill のデータアクセス層。SQLite3 をバックエンドとし、`GkillDAOManager` が全リポジトリの初期化・管理を統括する。
Repository パターンを採用し、各データ型に対して複数の実装層を提供する。

## ディレクトリ構造

```
dao/
├── gkill_dao_manager.go         # DAO 全体の管理・初期化
├── gkill_notificater.go         # Web Push 通知送信
├── plugin_manager.go            # プラグインの検出・起動管理
├── rep_file_glob.go             # リポジトリ定義のファイルパターンの展開
├── user_data_dir.go             # 利用者のデータのフォルダ（プラグインへ GKILL_USER_DATA で渡す。ADR-0327）
├── unused_cache_remover.go      # 使われなくなったキャッシュの整理（利用者1人ぶん。ADR-0232）
├── config_da_os.go              # 設定 DB の DAO をまとめた ConfigDAOs 構造体
├── auth_write_generation.go     # アカウント・ログインセッションの DAO の包み（書き込みの世代を数える。ADR-0718）
├── server_config_write_generation.go # サーバ設定の DAO の包み（書き込みの世代を数える。ADR-0726）
├── account/                     # ユーザアカウント
├── account_state/               # ログインセッション・ファイルアップロード履歴
├── gkill_notification/          # 通知対象管理
├── hide_files/                  # ファイル隠蔽（OS 別実装）
├── migration/                   # データの形の移行の手順（実行するのは migrate サブコマンドだけ。ADR-0224）
├── reps/                        # メインリポジトリ → reps/README.md 参照
├── server_config/               # サーバ設定
├── share_kyou_info/             # Kyou 共有情報
├── skills/                      # AI 向けスキル（SKILL.md と付属ファイル）のファイルストア。rep ではない
├── unused_cache/                # 使われなくなったキャッシュを30日後に消す共通処理（ADR-0232）
├── sqlite3impl/                 # SQLite3 ユーティリティ
└── user_config/                 # ユーザ設定（アプリ設定、リポジトリ）
```

## 設計思想

### Repository パターン（4層実装）

各データ型に対して以下の層で実装:

```
1. エンティティ定義     xxx.go                — データ構造体
2. DAO インタフェース   xxx_dao.go             — Go interface
3. SQLite3 実装         xxx_dao_sqlite3_impl.go — DB 直接操作
```

メインデータ型（reps/ 配下）はさらに:
```
4. キャッシュ付き実装   xxx_cached_sqlite3_impl.go
5. ローカルキャッシュ   xxx_sqlite3_impl_local_cached.go
6. 一時リポジトリ       xxx_temp_repository.go + xxx_temp_sqlite3_impl.go
```

詳細は [reps/README.md](reps/README.md) を参照。

### Append-Only 方式

データの更新は既存レコードの上書きではなく、新しいレコードの追加で表現。
最新レコードが有効データとなり、変更履歴が自然に保持される。

### GkillDAOManager

全リポジトリの初期化・接続管理・ライフサイクルを統括する中心的な構造体。
ユースケース層（`usecase/`）および API ハンドラ層は `GkillDAOManager` 経由でリポジトリにアクセスする。

書き込み先ではないリポジトリの組み立てに失敗した場合は、その1本だけを切り離し、利用可能なものだけで続行する。
設定の `IsEnable` は変更しない。切り離した各リポジトリと構築全体の集約を Error レベルで記録し、
呼び出し側が利用者向け警告へ変換できるよう `BrokenReps` を保持する。書き込み先の失敗は切り離さず全体を失敗させる。

`SkillStore`（`skills.Store`）も `GkillDAOManager` が持つ。利用者が AI 向けに書くスキル（`SKILL.md` と付属ファイル）を
`$GKILL_HOME/skills/<user_id>/<skill-name>/` に置く、ただのファイルの保存先で、記録（rep）ではないので 4 層構成にも `GkillRepositories` にも含まれない。
`NewGkillDAOManager` が `gkill_options.SkillsDir` を環境変数展開して `skills.NewStore` へ渡す。ファイルを触るのは gkill_server だけで、
MCP も画面も HTTP API 経由で使う（[ADR-0634](../../../../documents/adr/0634-per-user-skills-for-mcp.md)）。

## ルートファイル（テストと資料を除く）

テストの内容は [ABOUT_TEST.md](ABOUT_TEST.md) にある。

| ファイル | 役割 |
|---------|------|
| `config_da_os.go` | 設定 DB の DAO（アカウント・ログインセッション・サーバ設定・アプリ設定・rep 定義など）をまとめた `ConfigDAOs` 構造体 |
| `auth_write_generation.go` | アカウントとログインセッションの DAO の包み。書き込みのたびに世代を進め、DB ファイル名を返す。認証が結果を覚えて使い回してよいかの判定に使う（ADR-0718） |
| `server_config_write_generation.go` | サーバ設定の DAO の包み。書き込みのたびに世代を進め、DB ファイル名を返す。「ローカルアクセスのみ許可」の値を覚えて使い回してよいかの判定に使う（ADR-0726） |
| `gkill_dao_manager.go` | `GkillDAOManager` 本体。全リポジトリの初期化・接続管理・ライフサイクル統括 |
| `gkill_notificater.go` | Web Push 通知の送信ロジック。VAPID 鍵を使用したブラウザ通知 |
| `plugin_manager.go` | プラグインバイナリの検出・起動管理。userID をパス要素として使用する前に検証する |
| `rep_file_glob.go` | リポジトリ定義のファイルパターンを、不要なツリースキャンを避けて展開する |
| `unused_cache_remover.go` | 使われなくなったキャッシュの整理（利用者1人ぶん）。記録先の設定とプラグインのフォルダを見て、参照元が残っているかを答える（ADR-0232） |

## サブディレクトリ一覧

### `account/`（4ファイル）— ユーザアカウント

| ファイル | 説明 |
|---------|------|
| `account.go` | `Account` エンティティ（user_id, password_hash 等）。パスワードの確認とリセットトークン検証のメソッドを持つ |
| `password_hash.go` | Argon2id によるパスワードのハッシュ化・検証（PHC文字列）、資格情報とユーザIDの形式検証 |
| `account_dao.go` | `AccountDAO` インタフェース |
| `account_dao_sqlite3_impl.go` | SQLite3 実装（スキーマ 1.2.0）。古いスキーマの DB は `ErrMigrationRequired` で開かない。移行の SQL もここにあり、`dao/migration` の手順が呼び出す |

### `account_state/`（6ファイル）— セッション・アップロード履歴

| ファイル | 説明 |
|---------|------|
| `login_session.go` | `LoginSession` エンティティ |
| `login_session_dao.go` | `LoginSessionDAO` インタフェース |
| `login_session_dao_sqlite3_impl.go` | SQLite3 実装 |
| `file_upload_history.go` | `FileUploadHistory` エンティティ |
| `file_upload_history_dao.go` | `FileUploadHistoryDAO` インタフェース |
| `file_upload_history_dao_sqlite3_impl.go` | SQLite3 実装 |

### `gkill_notification/`（4ファイル）— 通知対象管理

| ファイル | 説明 |
|---------|------|
| `gkill_notificate_target.go` | `GkillNotificateTarget` エンティティ（Web Push 登録情報） |
| `gkill_notificate_target_dao.go` | `GkillNotificateTargetDAO` インタフェース |
| `gkill_notificate_target_dao_sqlite3_impl.go` | SQLite3 実装 |
| `web_push_endpoint.go` | 登録してよい送り先かの判定（https の公開されたホストだけ）と、1人が登録できる数の上限（ADR-0716） |

### `hide_files/`（3ファイル）— ファイル隠蔽

| ファイル | 説明 |
|---------|------|
| `file_hider.go` | `FileHider` インタフェース |
| `file_hider_windows.go` | Windows 実装（ファイル属性で隠し設定） |
| `file_hider_other.go` | その他 OS 実装（`.` プレフィックスで隠し設定） |

### `server_config/`（4ファイル）— サーバ設定

| ファイル | 説明 |
|---------|------|
| `server_config.go` | `ServerConfig` エンティティ（ポート、パス等） |
| `server_config_dao.go` | `ServerConfigDAO` インタフェース |
| `server_config_dao_sqlite3_impl.go` | SQLite3 実装 |
| `open_command.go` | 「フォルダを開く」「ファイルを開く」で起動するコマンドの、OS ごとの初期値 |

### `migration/`（5ファイル）— データの形の移行

データの形を今のバージョンに直す手順。実行するのは `migrate` サブコマンドだけで、サーバは起動時に `CheckBeforeStart` で確かめ、
済んでいなければ起動しない（[ADR-0224](../../../../documents/adr/0224-data-migration-runs-only-by-explicit-migrate.md)）。DAO は開いたときに移行しない。

| ファイル | 説明 |
|---------|------|
| `migration.go` | 手順の一覧・今のデータのバージョン（`CurrentDataVersion`）・移行の要否の確認・バックアップと実行 |
| `step_0001_move_dao_auto_migrations.go` | `account.db` と `share_kyou_info.db` のスキーマを直す |
| `step_0002_account_passwordless_local_login.go` | `account.db` に「同じ PC ならパスワード不要」の列を足す（ADR-0715） |
| `step_0003_home_relative_paths.go` | 設定 DB の、ホームの中を指すパスを `$GKILL_HOME` からの書き方にする |
| `write_files_outside_home.go` | 記録の書き込み先のうち、ホームの外を指すものの一覧（移行のあとに知らせる。ADR-0233） |

### `share_kyou_info/`（3ファイル）— Kyou 共有情報

| ファイル | 説明 |
|---------|------|
| `share_kyou_info.go` | `ShareKyouInfo` エンティティ |
| `share_kyou_info_dao.go` | `ShareKyouInfoDAO` インタフェース |
| `share_kyou_info_dao_sqlite3_impl.go` | SQLite3 実装 |

### `skills/`（6ファイル）— AI 向けスキルのファイルストア

利用者が AI 向けに書くスキル（`SKILL.md` と付属ファイル）を `$GKILL_HOME/skills/<user_id>/<skill-name>/` に置く。
記録（rep）ではないので、下の「エンティティ / DAO インタフェース / SQLite3 実装」の 3 ファイル構成にも `reps/` の 4 層にも乗らず、履歴も持たない
（[ADR-0634](../../../../documents/adr/0634-per-user-skills-for-mcp.md)）。フォルダは実体として扱わず、ファイルのパスの一部とみなす
（書けばできて、中身が無くなれば消える）。

| ファイル | 説明 |
|---------|------|
| `store.go` | `Store` 本体（一覧・取得・読み出し・書き込み・削除・zip の組み立てと置き換え）。書き込みは一時ファイルへ書いてから rename で置く。置き換えは `_tmp-*` へ展開 → 既存を `_old-*` へ移動 → rename の順で、途中で失敗したら元へ戻して既存のスキルに手を付けない（前回の中断で残った `_tmp-*` / `_old-*` は次の置き換えで掃除する）。利用者ごとの `RWMutex` で書き込み・置き換えと読み取りを1件ずつ順に処理する。利用者ディレクトリは大文字小文字まで一致で引き、大小だけ違う利用者 ID は `ErrInvalidName` で拒否する（Windows では別の大小の名前が同じディレクトリ = 他人のスキルへ届くため） |
| `path.go` | スキル名（英小文字・数字・ハイフン、先頭と末尾は英数字）とスキル内パス（ASCII のみ、各要素の先頭は英数字、Windows の予約名は拒否）の規則、`joinWithin`（ルートの下だけを許す結合。`..` を含む正しい名前は別名にしない）、大小衝突とファイル/フォルダ衝突の検出 |
| `frontmatter.go` | `SKILL.md` の frontmatter（`name` / `description`）の解釈。両方必須で、`name` はディレクトリ名と一致していること |
| `zip.go` | アップロードされた zip の検査（1 階層の包みフォルダの除去、OS の管理ファイルとドット始まりの無視、規則外の名前・絶対パス・`..`・シンボリックリンクの拒否、CRC の食い違いの拒否）と、ダウンロード用 zip の組み立て |
| `inspect.go` | ファイルの revision（内容のハッシュ）とテキスト判定。チャンク境界で UTF-8 の多バイト文字を割らない |
| `errors.go` | 種別エラー（`ErrSkillNotFound` / `ErrInvalidUserID` / `ErrInvalidName` / `ErrInvalidPath` / `ErrInvalidZip` / `ErrRevisionConflict` 等）と、詳細を添える `DetailError` |

### `sqlite3impl/`（3ファイル + `sqliteuri/`）— SQLite3 ユーティリティ

| ファイル | 説明 |
|---------|------|
| `localtime_check.go` | SQLite の `'localtime'` と Go の `time.Local` が同じ現地時刻を返すかの自己検査（`LocaltimeAgreement`）。食い違うと時間帯フィルタの SQL の絞り込みと Go の絞り込みが別の現地時刻で判定し、検索がエラーを出さずに0件になる |
| `sqlite3impl_util.go` | SQLite3 共通ユーティリティ関数（DB 接続、テーブル作成、検索 SQL の組み立て等） |
| `schema_migration.go` | DAO が古いスキーマを開いたときのエラー `ErrMigrationRequired` と、移行のときに設定 DB を開く関数 |
| `sqliteuri/sqliteuri.go` | ファイルのパスを SQLite の `file:` URI にする（`#`・`%`・`?` をエスケープする）。プラグイン SDK も使うので、標準ライブラリだけに依存する |

### `unused_cache/`（5ファイル）— 使われなくなったキャッシュの削除

元データが無くなったキャッシュを、30日の猶予を置いて消す（[ADR-0232](../../../../documents/adr/0232-remove-unused-caches-after-30-days.md)）。
「元データが無い」と「今は確かめられない」を分け、確かめられないときは日付も付けず、消しもしない。

| ファイル | 説明 |
|---------|------|
| `unused_cache.go` | 本体。キャッシュフォルダ1つと「この名前は使用中か」を答える関数を受け取り、猶予が過ぎたものを消す |
| `ledger.go` | 未使用になった日の記録 |
| `lock.go` / `lock_windows.go` / `lock_other.go` | 2つのプロセスが同時に整理しないためのロック（OS 別） |

### `user_config/`（6ファイル）— ユーザ設定

| ファイル | 説明 |
|---------|------|
| `application_config.go` | `ApplicationConfig` エンティティ（KFTL テンプレート、表示設定等） |
| `application_config_dao.go` | `ApplicationConfigDAO` インタフェース |
| `application_config_dao_sqlite3_impl.go` | SQLite3 実装 |
| `repository.go` | `Repository` エンティティ（データ保存先定義） |
| `repository_dao.go` | `RepositoryDAO` インタフェース |
| `repository_dao_sqlite3_impl.go` | SQLite3 実装 |

### `reps/`（155ファイル。テストを含めると252）— メインリポジトリ

全 Kyou データ型のリポジトリ。詳細は [reps/README.md](reps/README.md) を参照。

## 開発ガイドライン

### DAO の共通パターン

各サブディレクトリは以下の3ファイル構成が基本:
1. `xxx.go` — エンティティ構造体定義
2. `xxx_dao.go` — DAO インタフェース定義
3. `xxx_dao_sqlite3_impl.go` — SQLite3 実装

### OS 別実装

`hide_files/` のように OS 別の実装が必要な場合は、Go のビルドタグ/ファイル名規約を使用:
- `*_windows.go` — Windows 用
- `*_other.go` — その他 OS 用

### SQLite3 接続

`sqlite3impl/sqlite3impl_util.go` の共通ユーティリティを使用して DB 接続を管理する。
`modernc.org/sqlite`（pure Go）を使用しており、CGO は不要。
