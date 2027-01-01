# 主要プログラム仕様説明資料

## 1. 概要

バックエンド（Go）とフロントエンド（Vue 3 + TypeScript）の、主要な構成要素と処理の流れをまとめています。

## 2. サーバー初期化フロー

### エントリーポイント

gkillには2つのエントリーポイントがあります。

| バイナリ | ソース | 特徴 |
|---|---|---|
| `gkill_server` | `gkill/main/gkill_server/main.go` | ヘッドレスHTTPサーバー |
| `gkill_launcher` | `gkill/main/gkill_launcher/` | Windows インストーラーのログオン時タスクが使う、ウィンドウを出さずに `gkill_server` を起動する exe |

`gkill_server` は`gkill/main/common/`パッケージの共通初期化ロジックを使用します。

### 初期化シーケンス

```mermaid
sequenceDiagram
    participant Main as main()
    participant Common as common パッケージ
    participant Options as gkill_options
    participant Log as gkill_log
    participant API as GkillServerAPI
    participant DAO as GkillDAOManager

    Main->>Common: init()
    Note over Common: HOME環境変数の設定<br/>タイムゾーン修正（Android対応）

    Main->>Common: InitGkillOptions()
    Common->>Options: 各ディレクトリパス設定
    Note over Options: CacheDir, LogDir,<br/>ConfigDir, TLSファイルパス,<br/>DataDirectoryDefault, SkillsDir, ToolsDir

    Main->>Log: gkill_log.Init()
    Note over Log: slogハンドラ設定<br/>レベル別ファイル出力

    Main->>Common: InitGkillServerAPI()
    Common->>API: api.NewGkillServerAPI()
    API->>DAO: dao.NewGkillDAOManager()
    Note over DAO: ConfigDAOs初期化<br/>（8つの設定DAO）<br/>SkillStore生成<br/>（SkillsDir 配下）

    Main->>Common: LaunchGkillServerAPI()
    Common->>API: Serve(ctx)
    Note over API: HTTPサーバー起動<br/>再起動ループ対応
```

### InitGkillOptions の詳細

`gkill_options`パッケージで定義されるディレクトリ構造を`$GKILL_HOME`配下に初期化します。

```go
func InitGkillOptions() {
    os.Setenv("GKILL_HOME", filepath.Clean(os.ExpandEnv(gkill_options.GkillHomeDir)))
    gkill_options.CacheDir    = "$GKILL_HOME/caches"
    gkill_options.LogDir      = "$GKILL_HOME/logs"
    gkill_options.ConfigDir   = "$GKILL_HOME/configs"
    gkill_options.TLSCertFileDefault = "$GKILL_HOME/tls/cert.cer"
    gkill_options.TLSKeyFileDefault  = "$GKILL_HOME/tls/key.pem"
    gkill_options.DataDirectoryDefault = "$GKILL_HOME/datas"
    gkill_options.SkillsDir   = "$GKILL_HOME/skills"   // 利用者ごとのスキルの保存先（ADR-0634）
    gkill_options.ToolsDir    = "$GKILL_HOME/tools"    // install_tools が入れた外部ツールと意味検索のモデル（ADR-1006）
}
```

`SkillsDir` は `GkillDAOManager.SkillStore`（`dao/gkill_dao_manager.go`。`skills.NewStore` に展開済みパスを渡す）が
読み書きする唯一のディレクトリで、配下は `<user_id>/<name>/` に分かれます。ファイルを触るのは gkill_server だけで、
MCP も設定画面も HTTP API 経由で使います（[ADR-0634](../adr/0634-per-user-skills-for-mcp.md)）。

`ToolsDir` は `external_tools` パッケージだけが読み書きします。`install_tools` サブコマンドが `tools/ffmpeg/` と `tools/vips/` へ置き、
サムネイルと互換動画（`dao/reps`）が、画像や動画を扱うたびに「ここ → PATH」の順で探します（[ADR-1006](../adr/1006-install-tools-puts-ffmpeg-under-gkill-home.md)）。
意味検索のモデルは `tools/semantic/` と `tools/semantic_image/` に同じ仕組みで置き、意味検索（`api/semantic_search`）が使うたびに探します。
文用のモデルだけを入れたときは、検索用のデータを GPU で作るためのプログラム（`llama-server`）も `tools/llama_server/` に置きます（[ADR-0136](../adr/0136-compute-texts-on-the-fastest-device.md)）。

### サーバー再起動メカニズム

`LaunchGkillServerAPI`はサーバー設定変更時の再起動をサポートしています。

```go
func LaunchGkillServerAPI(ctx context.Context) error {
    for {
        err = gkillServerAPI.Serve(ctx)
        if errors.Is(err, http.ErrServerClosed) {
            if ctx.Err() != nil {
                return nil  // SIGINT/SIGTERM → 終了
            }
            // HandleUpdateServerConfigs → リスタート（ループ継続）
        }
        err = InitGkillServerAPI()  // 新しいインスタンスで再初期化
    }
}
```

## 3. GkillDAOManager構成

### 構造体定義

```go
type GkillDAOManager struct {
    stateMutex               sync.Mutex                           // 下の4マップ自体の読み書きを保護（構築中は保持しない）
    initializingMutex        map[string]map[string]*sync.RWMutex  // ユーザー×デバイス別初期化ロック
    gkillRepositories        map[string]map[string]*reps.GkillRepositories  // ユーザー×デバイス別リポジトリ
    gkillNotificators        map[string]map[string]*GkillNotificator        // 通知マネージャ
    fileRepWatchCacheUpdater rep_cache_updater.FileRepCacheUpdater           // ファイル監視キャッシュ更新
    pluginManagers           map[string]*PluginManager                      // ユーザーID別 PluginManager（GetRepositories 時に遅延初期化）

    ConfigDAOs    *ConfigDAOs        // 設定データベース群
    SkillStore    *skills.Store      // 利用者ごとのスキル（$GKILL_HOME/skills/<user_id>/<name>/）のストア
    router        *mux.Router        // HTTPルーター
    IDFIgnore     []string           // IDF無視パターン
    skipUpdateCache *atomic.Int64    // キャッシュ更新を止めている数（参照カウンタ）
}
```

`SkillStore` は `NewGkillDAOManager` が `ConfigDAOs` と同時に生成します（`skills.NewStore(filepath.Clean(os.ExpandEnv(gkill_options.SkillsDir)))`、
`dao/skills/` パッケージ）。設定 DAO 群とは違って SQLite ではなくディレクトリ直下のファイルを扱い、
スキル系ハンドラ6本（`get_skill_list` / `get_skill` / `download_skill` / `upload_skill` / `write_skill_file` / `delete_skill`）が
`g.GkillDAOManager.SkillStore` を通して読み書きします。

### ConfigDAOs（8つの設定DAO、6つのSQLite3ファイル）

```mermaid
graph TD
    subgraph ConfigDAOs
        SC[ServerConfigDAO<br/>server_config.db]
        AC[AccountDAO<br/>account.db]
        LS[LoginSessionDAO<br/>account_state.db]
        FU[FileUploadHistoryDAO<br/>account_state.db]
        SK[ShareKyouInfoDAO<br/>share_kyou_info.db]
        AP[ApplicationConfigDAO<br/>user_config.db]
        RP[RepositoryDAO<br/>user_config.db]
        NT[GkillNotificationTargetDAO<br/>gkill_notification_target.db]
    end

    subgraph "SQLite3ファイル"
        F1[(server_config.db)]
        F2[(account.db)]
        F3[(account_state.db)]
        F4[(share_kyou_info.db)]
        F5[(user_config.db)]
        F6[(gkill_notification_target.db)]
    end

    SC --> F1
    AC --> F2
    LS --> F3
    FU --> F3
    SK --> F4
    AP --> F5
    RP --> F5
    NT --> F6
```

| DAO | DBファイル | 管理対象 |
|---|---|---|
| ServerConfigDAO | server_config.db | サーバーアドレス、TLS設定、デバイス名 |
| AccountDAO | account.db | ユーザーアカウント、パスワードハッシュ |
| LoginSessionDAO | account_state.db | ログインセッション（30日有効） |
| FileUploadHistoryDAO | account_state.db | ファイルアップロード履歴 |
| ShareKyouInfoDAO | share_kyou_info.db | 記録の共有設定 |
| ApplicationConfigDAO | user_config.db | アプリケーション設定 |
| RepositoryDAO | user_config.db | リポジトリ定義（RepType、パス等） |
| GkillNotificationTargetDAO | gkill_notification_target.db | プッシュ通知ターゲット |

### GkillRepositories

ユーザー×デバイスの組み合わせごとに生成されるデータリポジトリの集合です。

```mermaid
graph LR
    subgraph GkillRepositories
        K[KmemoReps]
        KC[KCReps]
        U[URLogReps]
        T[TimeIsReps]
        M[MiReps]
        N[NlogReps]
        L[LantanaReps]
        TG[TagReps]
        TX[TextReps]
        NF[NotificationReps]
        RK[ReKyouReps]
        MRK[MiReKyouReps]
        ID[IDFKyouReps]
        GP[GPSLogReps]
        GC[GitCommitLogReps]
        PL[PluginReps]
    end

    subgraph "書き込み先（各1つ）"
        WK[WriteKmemoRep]
        WKC[WriteKCRep]
        WU[WriteURLogRep]
        WT[WriteTimeIsRep]
        WM[WriteMiRep]
        WN[WriteNlogRep]
        WL[WriteLantanaRep]
        WTG[WriteTagRep]
        WTX[WriteTextRep]
        WNF[WriteNotificationRep]
        WRK[WriteReKyouRep]
        WMRK[WriteMiReKyouRep]
        WID[WriteIDFKyouRep]
        WGP[WriteGPSLogRep]
    end
```

各RepTypeに対して、読み取り用は複数のリポジトリを保持可能ですが、書き込み先（`Write*Rep`）は1つだけです。同じRepTypeで複数の`UseToWrite=true`があるとエラーになります。

`PluginReps` だけは他と性質が異なります。`RepType` の switch 文では生成されず、
`PluginManager.DiscoverPlugins()` が `$GKILL_HOME/plugins/{userID}/` をスキャンして登録し、
`PluginReps` に追加されます（`gkill_dao_manager.go` の `DiscoverPlugins` 後の登録ループ）。書き込み先はありません。

**`Reps`（Kyou 検索の対象）へ入るかは `manifest.json` の `emits_kyou` 次第です。**
`emits_kyou: false`（位置情報履歴プラグインのような GPSLog 専用のもの）は `PluginReps`（設定・動作確認）と
`GPSLogReps` にだけ入り、`Reps` には入りません。Kyou を1件も返さないプラグインを
記録保管場所の一覧に出さないためです。

## 4. APIハンドラ構造

### GkillServerAPI

`gkill/api/gkill_server_api/`パッケージ（handle_*.go 144ファイル、1ハンドラ1ファイル）がAPIの中心です。旧`gkill/api/gkill_server_api.go`（約3,500行）から分割・移動されました。

#### 主な責務

- HTTPサーバーの起動・停止（`serve.go`, `close.go`）
- 全111エンドポイント（110 POST + 1 GET）のハンドリング（`handle_*.go`）。GETは `urlog_bookmarklet_page` のみ。ルート表（`gkill_server_api_address.go` の `apiRoutes()`）が定義元で、`serve.go` とテストハーネスがそのまま登録する
- GkillDAOManagerの保持・提供
- 認証ミドルウェアによるセッション検証（`auth_middleware.go`）
- レスポンス構築
- アクセスログミドルウェア（gorilla/mux `Use()` で全ルートに適用。リモートIP・メソッド・パス・ステータス・所要時間・ユーザIDを `ACCESS` レベルで記録。実装: `gkill_server_api_access_log.go`）
- gzip圧縮ミドルウェア（`gzip_middleware.go`。recover・アクセスログの次に `Use()` で登録。**`/api/` 前方一致かつリクエストの `Accept-Encoding` に gzip があるときだけ**圧縮する。Range配信する `/files/` `/zip_cache/`（既に圧縮済みのメディアが主）と静的アセットは対象外。`Content-Length` は付けず、`Flush()` は gzip バッファを書き出してから下位の Flusher へ委譲するのでストリーミング応答も正しく届く。圧縮器は `sync.Pool` で使い回す）

### 認証ミドルウェアパターン

ハンドラ登録時に3つのラッパー関数を使い分けて認証レベルを指定します。

| ラッパー関数 | 件数 | 認証レベル | AuthContextの内容 | 用途 |
|---|---|---|---|---|
| `wrapNoAuth` | 15 | ミドルウェアでの認証なし（`filterLocalOnly` は通る）。ボディを読む14本は `wrapNoAuthCapped` で経路別のボディ上限つき | — | `login`, `local_auto_login`, `logout`, `reset_password`, `set_new_password`, `get_shared_kyous`, `urlog_bookmarklet` 等 |
| `wrapAuth` | 29 | セッション認証 | Account, UserID, Device | `get_application_config`, `update_server_configs`, `add_user`, `update_account_passwordless_local_login`, `generate_tls_file`, `update_cache`, プラグイン4本 等 |
| `wrapAuthRepos` | 67 | セッション＋リポジトリ | Account, UserID, Device, Repositories | データCRUD系ハンドラ |

> **`logout` / `reset_password` / `set_new_password` は `wrapAuth` ではなく `wrapNoAuth`** です
> （ルート表では `Auth: authNone`）。セッションの検証はハンドラ内で行います。
>
> また `wrapNoAuth` は「認証を一切しない」という意味ではありません。ルータ上は未認証ですが、
> `upload_files` / `upload_gpslog_files` / `upload_skill` / `browse_zip_contents` /
> `get_idf_kyou_by_relative_path` / `get_kyous_mcp` / `get_rep_infos_mcp` の7本は
> **ハンドラ内部の `getAccountFromSessionID` でセッションを検証**します
> （MCP 向けの2本は `resolveSelfAuthContext` 経由。中で同じ関数を呼びます）。
> `/files/` と `/zip_cache/` はボディではなく **cookie**（`gkill_session_id`）で認証します。

#### AuthContext構造体

`auth_context.go`で定義。認証ミドルウェアが抽出した情報を格納し、各ハンドラに渡します。

```go
type AuthContext struct {
    Account      *account.Account
    UserID       string
    Device       string
    Repositories *reps.GkillRepositories // Auth-onlyルートではnil
}
```

`Device` は `*reps.Device` ではなく**端末名の文字列**です。

#### ミドルウェアの処理フロー

1. `authMiddleware`: リクエストからsession_idを取得 → LoginSessionDAOでセッション検証 → AccountDAO からアカウント取得 → `g.GetDevice()`（ServerConfig 参照）で端末名を取得 → `AuthContext.Account` / `UserID` / `Device` に設定
2. `authWithReposMiddleware`: 上記に加え → GkillDAOManager.GetRepositories() → `AuthContext.Repositories` に設定

DeviceDAO というDAOは存在せず、両ミドルウェアとも `g.GetDevice()` を使います。
`Device` は auth-only ルートでも設定され、`wrapAuthRepos` との差は `Repositories` の有無だけです。

`GetRepositories()` は、書き込み先ではない記録保管場所の組み立てに失敗した場合、その1本だけを切り離し、
利用可能な場所で処理を続ける。設定の `IsEnable` は書き換えない。切り離した場所は Web 検索では
`MSG000090`、MCP検索では `warnings` で通知し、利用可能な場所だけを一覧・検索対象へ載せる。
個別の切り離しと構築完了時の集約はともに Error レベルで記録する。正常時には集約エラーを出さない。
書き込み先の組み立て失敗や、切り離せない全体障害は従来どおり認証処理を失敗させ、
`ERR000018`、HTTP 500、Error ログの3経路へ同じ障害を伝播する。

### usecaseレイヤー

`gkill/usecase/`パッケージ（20ファイル）は、ハンドラから抽出されたHTTP非依存のビジネスロジックを提供します。

- DAO/リポジトリ型を直接操作する関数群
- HTTPリクエスト/レスポンスに依存しない
- ハンドラとMCPサーバーの両方から再利用可能

### エンドポイント分類（111件 = 110 POST + 1 GET。カテゴリは排他で、合計がルート表の行数と一致する）

| カテゴリ | エンドポイント数 | 内訳 |
|---|---|---|
| 認証 | 8 | login, local_auto_login, logout, reset_password, set_new_password, add_user, update_account_status, update_account_passwordless_local_login |
| データ取得 | 25 | get_kyous, get_kyou, get_kmemo, get_kc, get_urlog, get_nlog, get_timeis, get_mi, get_lantana, get_rekyou, get_mirekyou, get_rekyous_by_target_id, get_mirekyous_by_target_id, get_git_commit_log, get_idf_kyou, get_mi_board_list, get_all_tag_names, get_all_rep_names, get_tags_by_id, get_tag_histories_by_tag_id, get_texts_by_id, get_text_histories_by_text_id, get_gkill_notifications_by_id, get_gkill_notification_histories_by_notification_id, get_idf_kyou_by_relative_path |
| データ追加 | 12 | add_kmemo, add_kc, add_urlog, add_nlog, add_timeis, add_mi, add_lantana, add_tag, add_text, add_gkill_notification, add_rekyou, add_mirekyou |
| データ更新 | 13 | update_kmemo, update_kc, update_urlog, update_nlog, update_timeis, update_mi, update_lantana, update_tag, update_text, update_gkill_notification, update_rekyou, update_mirekyou, update_idf_kyou |
| 共有 | 5 | get_share_kyou_list_infos, add_share_kyou_list_info, update_share_kyou_list_info, delete_share_kyou_list_infos, get_shared_kyous |
| 出力 | 1 | export_kyou_html（rykv / mi の検索結果を単一 HTML または HTML＋同名フォルダへ埋め込んで返す。収集は共有と同じ1実装） |
| データ削除 | 2 | delete_kyou_cascade（本体と付随データをまとめて消す）, get_delete_kyou_cascade_targets（消えるものの一覧だけを返す。確認画面で使う） |
| 通知 | 2 | get_gkill_notification_public_key, register_gkill_notification |
| 設定 | 7 | get_application_config, update_application_config, get_server_configs, update_server_configs, get_repositories, update_user_reps, reload_repositories |
| KFTL | 2 | submit_kftl_text, parse_kftl_text |
| トランザクション | 2 | commit_tx, discard_tx |
| キャッシュ | 1 | update_cache |
| 意味検索 | 9 | get_semantic_pending_texts, add_semantic_vectors, get_semantic_pending_files, add_semantic_files, report_semantic_cache_run（ここまで CLI の `generate_semantic_cache` だけが使う）, get_semantic_status, start_semantic_cache, stop_semantic_cache, get_related_kyous |
| ファイル | 4 | upload_files, upload_gpslog_files, get_gps_log, browse_zip_contents |
| プラグイン | 4 | get_plugin_list, get_plugin_content_html, get_plugin_config_html, post_plugin_config |
| スキル | 6 | get_skill_list, get_skill, download_skill, upload_skill, write_skill_file, delete_skill |
| その他 | 8 | generate_tls_file, open_directory, open_file, urlog_bookmarklet, urlog_bookmarklet_page（唯一の GET）, get_updated_datas_by_time, get_kyous_mcp, get_rep_infos_mcp |

### ルーティング定義

`gkill/api/gkill_server_api/gkill_server_api_address.go` の `apiRoutes()` が返すルート表で定義されます（111件。パス・HTTPメソッド・認証区分・無認証ボディ上限・ハンドラを1行1ルート）。大半は`POST /api/{endpoint}`形式ですが、`urlog_bookmarklet_page` のみ `GET` です。`serve.go` の `registerAPIRoutes` が表の認証区分（`authNone` / `authSession` / `authSessionRepos`）から `wrapNoAuth`（capped 含む）/ `wrapAuth` / `wrapAuthRepos` を選んで登録し、テストハーネス（`gkill_server_api_test.go` の `setupTestRouter`）も同じ関数を呼びます。表・ハンドラ・doc コメント・認証区分の整合は `api_routes_test.go` が、Web クライアント（`gkill-api.ts`）との整合は `gkill-api.test.ts` が自動で検査します（[ADR-0709](../adr/0709-api-route-table-single-source.md)）。

API 以外のルートは22件（`PathPrefix` 21 + `Path` 1）で、SPA 配信・`/files/`・`/zip_cache/`・
`/resources/manual/` 等がここに含まれます。

### レスポンス構造

すべてのAPIレスポンスは以下の共通構造を持ちます。

```go
type Response struct {
    Messages []GkillMessage `json:"messages"`
    Errors   []GkillError   `json:"errors"`
    // + エンドポイント固有のフィールド
}

type GkillError struct {
    ErrorCode    string `json:"error_code"`
    ErrorMessage string `json:"error_message"`
    Cause        error  `json:"-"`   // 元の error。応答には出ない。reason の分類とログの cause に使う
}
```

`GkillError` を JSON にするとき（`MarshalJSON`）に、次の2つを足して返します（[ADR-0710](../adr/0710-error-kind-and-reason-on-the-wire.md)）。

| フィールド | 内容 | 決まり方 |
|---|---|---|
| `error_kind` | 誰の問題か（9種。必ず載る） | `error_code` から `KindOf` が表で決める（`api/message/error_kind.go`） |
| `reason` | 何が起きたか（14種。分類できたときだけ） | `Cause` から `ReasonOf` が分類する（`api/message/error_reason.go`） |

`if err != nil` の中で `GkillError` を組み立てるときは `Cause: err` を付けます（ソーススキャンテストが検査します）。
`GkillMessage` は `message_code` / `message` / `level`（`info` / `warning`）を持ちます。

- HTTP 200: 正常応答（`errors` は `[]`。古い応答・古いサーバでは `null` のことがあるので、クライアントの `?? []` ガードは残す）
- HTTP 400/401/403/404/409/413/429/500: 失敗。`error_code` から決まる
  （定義元は `src/server/gkill/api/message/http_status.go`、経緯は ADR-0706）
- ボディの形はステータスによらず同じで、`error_code` は本文にしか入っていない

## 5. リポジトリパターン（4層実装）

> **関連資料:** クラス階層の詳細は [class-diagrams.md](class-diagrams.md)（セクション2）、RepTypeごとの実装選択ロジックは [dvnf-rep-type-spec.md](dvnf-rep-type-spec.md)（セクション5）を参照。

各データ型のリポジトリは、以下の4層で実装されています。

```mermaid
graph TD
    subgraph "層1: インターフェース"
        IF["*Repository<br/>（例: KmemoRepository）"]
    end
    subgraph "層2: SQLite3実装"
        S3["*RepositorySQLite3Impl<br/>直接DB操作"]
    end
    subgraph "層3: キャッシュ付き実装"
        CA["*RepositoryCachedSQLite3Impl<br/>複数リポジトリをインメモリ統合"]
    end
    subgraph "層4: テンポラリ実装"
        TM["*RepositoryTempSQLite3Impl<br/>一時的なトランザクション用"]
    end

    IF --> S3
    IF --> CA
    IF --> TM
    CA --> S3
```

加えて、ローカルストレージキャッシュ版（`*SQLite3ImplLocalCached`）があります。

### キャッシュの適用条件

```mermaid
graph TD
    A{UseToWrite?} -->|Yes| B[SQLite3Impl<br/>通常実装]
    A -->|No| C{CacheRepsLocalStorage?}
    C -->|Yes| D[SQLite3ImplLocalCached<br/>ローカルキャッシュ]
    C -->|No| B
    B --> E{CacheInMemory?}
    D --> E
    E -->|Yes| F[CachedSQLite3Impl<br/>でラップ]
    E -->|No| G[そのまま使用]
```

## 6. KFTLパーサー

### 概要

KFTL（gkill独自のテキスト形式）は、テキストベースで複数種類の記録を一括入力するための書式です。

### kftlFactoryの構造

`gkill/api/kftl/kftl_factory.go`が中心です。

```go
type kftlFactory struct {
    // KFTLテキストからリクエストを生成するファクトリ
}
```

#### 処理フロー

1. KFTLテキストを受け取る
2. テキストをステートメントに分割（スプリッタ定数で区切り）
3. 各ステートメントを型判定
4. 型に応じたリクエスト（Add/Update）を生成
5. リクエストを実行

### ステートメント型（Go 50種類 / TypeScript 53種類）

KFTLは以下のステートメント型をサポートしています。

サーバ側の具象型は `src/server/gkill/api/kftl/*.go` の `kftl*StatementLine` 構造体（50個）。
1つのデータ型が複数行で構成されるため、行の役割ごとに型が分かれている。

| カテゴリ | ステートメント型（Go） | 説明 |
|---|---|---|
| メモ | `kftlKmemoStatementLine` | テキストメモの追加 |
| 数値 | `kftlStartKC` / `kftlKCTitle` / `kftlKCNumValue` | 開始 → タイトル → 数値 |
| 気分 | `kftlStartLantana` / `kftlLantanaMood` | 開始 → 気分値 |
| タスク | `kftlStartMi` / `kftlMiTitle` / `kftlMiBoardName` / `kftlMiEstimateStartTime` / `kftlMiEstimateEndTime` / `kftlMiLimitTime` | 開始 → タイトル → ボード名 → 見積開始 → 見積終了 → 期限 |
| 既存の記録をタスク化 | `kftlStartMiReKyou` / `kftlMiReKyouBoardName` / `kftlMiReKyouEstimateStartTime` / `kftlMiReKyouEstimateEndTime` / `kftlMiReKyouLimitTime` / `kftlMiReKyouTag` / `kftlEndMiReKyou` | 開始 → ボード名 → 見積開始 → 見積終了 → 期限 → タグ → 終了（タイトル行は無い。タグはボード名の前にも書ける） |
| 支出 | `kftlStartNlog` / `kftlNlogShopName` / `kftlNlogTitle` / `kftlNlogAmount` / `kftlNlogRelatedTime` | 開始 → 店名 →（タイトル → 金額 →（タグ / テキスト））の繰り返し。**支払い1組ごとに1リクエスト**で、金額の行のあとのタグ・テキストはその支払いに付く。関連時刻だけはブロック全体に適用される（`ーん` より前のタグ・テキストはエラー） |
| ブックマーク | `kftlStartURLog` / `kftlURLogURL` / `kftlURLogTitle` | 開始 → URL → タイトル |
| 打刻 | `kftlStartTimeIs` / `kftlTimeIsTitle` / `kftlTimeIsStartTime` / `kftlTimeIsEndTime` | 開始+終了を同時指定 |
| 打刻（開始のみ） | `kftlStartTimeIsStart` / `kftlTimeIsStartTitle` | |
| 打刻（終了） | `kftlStartTimeIsEnd` / `kftlTimeIsEndTitle` / `kftlStartTimeIsEndIfExist` | 存在する場合のみ終了する派生あり |
| 打刻（タグで終了） | `kftlStartTimeIsEndByTag` / `kftlStartTimeIsEndByTagIfExist` / `kftlTimeIsEndByTagTag` | |
| タグ | `kftlTagStatementLine` | タグ付け |
| テキスト | `kftlStartText` / `kftlText` / `kftlEndText` | 開始 → 本文 → 終了 |
| 関連時刻 | `kftlRelatedTimeStatementLine` | 関連時刻の指定 |
| 区切り | `kftlSplit` / `kftlSplitAndNextSecond` | ステートメント区切り（`、` / `、、`） |
| その他 | `kftlNoneStatementLine` | 該当なし |

> クライアント側（`src/client/classes/kftl/kftl_*/`）は同じ構成で 53 クラス（Go がフラグで共用する「存在時のみ終了」のタイトル行などを別クラスにしている）。
> ただしクライアント側は**行ラベルの分類器だけ**で、解釈（行別エラー・繰り返しの展開）と書き込みはサーバの1実装が担う
> （[ADR-0507](../adr/0507-kftl-single-implementation-on-server.md)）。Web も `POST /api/submit_kftl_text` で送り、
> 誤りのある行は `POST /api/parse_kftl_text`（`KFTLStatement.Analyze`。submit と同じ `prepareRequests`）の応答を使って色を付ける。
> 保存マーカー「！」の行は値の行に数えず、内容の無い記録（種別だけ・店名だけの支出・空の数値）、付ける相手の無いタグ・関連時刻、
> 読めない予定日時は**書く前に行別エラー**にする（[ADR-0508](../adr/0508-kftl-blank-records-are-input-errors.md)）。
> `notification` / `template` / `time_set` というステートメント型は**存在しません**。

### プレフィックスの二重対応

サーバ側パーサ（`kftl_factory.go`）とクライアント側パーサ（`src/client/classes/kftl/`）は、日本語プレフィックスと ASCII プレフィックスの**両方**を常に受け付ける。例: タグは `。tag` でも `#tag` でも受け付けられる。セーブ文字は `！` でも `!` でも受け付けられる。これにより非日本語ロケールのユーザも問題なく KFTL を使用できる。クライアント側の ASCII プレフィックス定数と判定・除去ヘルパーは `src/client/classes/kftl/kftl-prefixes.ts` に集約されている。

タグ行の複数タグ区切りは全角 `、` と半角 `,` の両方を受け付ける（例: `#tag1,tag2`、`。tag1、tag2`）。タグで打刻終了（`ーたえ`/`/endt`、`ーいたえ`/`/endt?`）のタグ名行も同様。

Mi の時間フィールド（limitTime, estimateStartTime, estimateEndTime）と TimeIs（`ーち`/`/timeis`）の開始・終了時刻行でも、全角 `？` と ASCII `?` の両方を関連時刻プレフィックスとして受け付ける。

### nowFromCtx

KFTLパーサーはコンテキストから現在時刻を計算します。

```
nowFromCtx(ctx) = ctx.BaseTime + AddSecond * second
```

テンプレート内の時刻指定により、記録時刻をオフセットできます。

## 7. キャッシュシステム

### 3種類のキャッシュ

| キャッシュ種別 | フラグ | 説明 |
|---|---|---|
| インメモリ | `--cache_in_memory` (デフォルトtrue) | 全リポジトリデータをメモリ上のSQLite3に集約 |
| ローカルストレージ | `--cache_reps_local` | ローカルファイルにキャッシュコピーを保持 |
| LatestDataRepositoryAddress | — | 各データのIDから最新リポジトリアドレスを引くキャッシュ |

### インメモリキャッシュ（CachedSQLite3Impl）

```mermaid
graph LR
    subgraph "複数のSQLite3ファイル"
        R1[(rep1.db)]
        R2[(rep2.db)]
        R3[(rep3.db)]
    end
    subgraph "CachedSQLite3Impl"
        MC[(メモリDB<br/>:memory:)]
    end
    R1 --> MC
    R2 --> MC
    R3 --> MC
    MC --> Q[検索クエリ]
```

複数のリポジトリファイルのデータを1つのインメモリSQLite3データベースに集約し、検索パフォーマンスを向上させます。
集約後のテーブルは行ごとに実リポジトリ名（`REP_NAME`）を持つので、「どのリポジトリの記録か」は
キャッシュを取り除かなくても判別できます。
gkill から記録を追加・更新したときは、元のDBに書いたあと同じ内容をこの表にも足すので、作り直しを待たずに検索に出ます
（`WriteThroughXxxCache`。[ADR-0203](../adr/0203-write-through-cache-not-reps-count.md)）。

> **`UnWrap()` するとキャッシュ層をまったく通らない。**
> キャッシュrepの `UnWrap()` は配下のディスク上の元のrepを返します。返ってきたrepをそのまま検索に使うと、
> インメモリキャッシュも `--cache_reps_local` のローカルコピー層も外れ、元のDBファイルを直接読むことになります。
> 実データの一例では十数個のキャッシュrepが数百個の元のrep（大半が端末別の重複登録）に展開され、
> git リポジトリだけで1つの検索期間あたり十数秒（実質CPUの過半）を使っていました。
>
> `UnWrap()` を使ってよいのは「そのラッパに該当する実repが1つでもあるか」を判定する**事前の絞り込み**と、
> rep名の一覧（`GetAllRepNames`）だけです。検索対象には**ラッパのまま**入れ、
> 絞り込みは結果側（`Kyou.RepName`）で行います。詳細は
> [sequence-diagrams.md](sequence-diagrams.md) の「7. Kyou 検索」を参照。

### キャッシュ制御パラメータ

| パラメータ | デフォルト | 説明 |
|---|---|---|
| `--cache_clear_count_limit` | 3000 | ブラウザに残した応答を1件ずつ消す上限。更新された記録がこれより多ければ、まとめて全部消す |
| `--cache_update_duration` | 1m | 「更新を監視」を有効にしたリポジトリ（デフォルトは無効）のDBファイルが外から書き換わったときに、読み直す間隔 |

### ファイル監視によるキャッシュ更新

`FileRepCacheUpdater`が、「更新を監視」（`IsWatchTargetForUpdateRep`。**デフォルトは無効**）を有効にしたリポジトリのDBファイルを`fsnotify`で監視します。
directoryで監視するのは`.gkill/gkill_id.db`だけで、フォルダへ置いたファイルは対象外です。git_commit_logとgpslogは、有効にしても監視しません。
変更を検出すると更新を予約し（`UpdateCacheNextTick`）、`--cache_update_duration`（デフォルト1分）ごとの確認で、予約があればキャッシュを更新します。

監視を有効にしたリポジトリが無ければ、キャッシュは自動では更新されません。更新されるのは、画面の「検索」の長押し（`update_cache`付きの検索）・
`/api/update_cache`と、リポジトリの組み直し（`/api/reload_repositories`・`close_database`付きのログアウト・サーバーの再起動）のときです。

## 8. セッション・認証

### 認証フロー

```mermaid
sequenceDiagram
    participant Client
    participant API as GkillServerAPI
    participant DAO as AccountDAO
    participant Session as LoginSessionDAO

    Client->>API: POST /api/login<br/>{user_id, password_sha256}
    API->>DAO: パスワード検証（Argon2id）
    DAO-->>API: OK
    API->>Session: セッション作成（30日有効）
    Session-->>API: session_id
    API-->>Client: {session_id}

    Note over Client,API: 以降のリクエストにはsession_idを付与

    Client->>API: POST /api/get_kyous<br/>{session_id, ...}
    API->>Session: セッション検証
    Session-->>API: OK（有効期限内）
    API-->>Client: レスポンス
```

### セッション仕様

| 項目 | 値 |
|---|---|
| パスワードハッシュ | Argon2id（クライアントが送るSHA256 hexに対して適用） |
| セッション有効期限 | 30日 |
| セッションのその他の失効契機 | パスワードを設定しなおすと、そのユーザの全セッションを削除する（`DeleteLoginSessionsByUserID`）。他端末のログインも切れる |
| リセットトークン有効期限 | 72時間（`account.PasswordResetTokenTTL`）。単回使用 |
| 初期ユーザー | `admin`（パスワードなし） |
| セッションストレージ | account_state.db（SQLite3） |

## 9. フロントエンド構造

### 技術スタック

| 技術 | バージョン | 用途 |
|---|---|---|
| Vue 3 | ^3.5.48 | UIフレームワーク |
| Vuetify 4 | ^4.4.2 | UIコンポーネントライブラリ |
| Vue Router 5 | ^5.7.7 | ルーティング |
| vue-i18n 11 | ^11.6.0 | 国際化（7言語） |
| Vite 8 | ^8.4.6 | ビルドツール |
| TypeScript 6 | ~6.0.0 | 型安全性 |
| vite-plugin-pwa | ^2.0.0 | PWA対応 |

バージョンは `package.json` を基準とする。詳細な依存一覧は [frontend-architecture.md](frontend-architecture.md) を参照。

### ルート構成（14ルート）

全14ルートの定義一覧は [screen-transition.md](screen-transition.md) を、各画面の項目定義は [screen-specs.md](screen-specs.md) を参照。

主要ルート: `/`（ログイン）, `/kftl`（KFTL入力）, `/mi`（タスクボード）, `/rykv`（履歴閲覧）, `/kyou`（記録詳細）, `/mkfl`（打刻メモ帳）, `/playing`（打刻一覧）, `/dashboard`（日次サマリー）, `/rudbeckia`（ポート）, `/simple_record_view`（記録ビュー）, `/saihate`（記録特化）, `/set_new_password`（パスワード変更）, `/register_first_account`（初回登録）, `/shared_page`（共有）

この14ルートに加えて、コンポーネントを持たないリダイレクト専用ルートが2つある:

| 旧パス | 行き先 | 備考 |
|---|---|---|
| `/regist_first_account` | `/register_first_account` | `reset_token` クエリを引き継ぐ |
| `/shared_mi` | `/shared_page` | `share_id` クエリを引き継ぐ |

サーバ側（`serve.go`）も旧パスの PathPrefix を残しており、SPA を配信して vue-router に任せる。

> **旧パスの転送はルータの `redirect` で行うこと。** 空のページを置いて setup から
> `router.replace` してはいけない。共有ページは `<script setup>` に top-level await のある
> 非同期コンポーネントで、初回ナビゲーションの解決中にその中から新しいナビゲーションを始めると
> **遷移が完了しなくなる**（`page.goto` が60秒待っても返らない）。

### GkillAPI シングルトン

`src/client/classes/api/gkill-api.ts`（約4,500行）は、バックエンドAPIとの通信を一元管理するシングルトンクラスです。

#### 主な責務

- 100アドレス / 98メソッドによる HTTP リクエスト送信
- セッションIDの管理
- リクエスト/レスポンスの型変換
- エラーハンドリング

### 状態管理

gkillはPiniaやVuexを使用せず、**Props/Emit**パターンのみで状態を管理しています。

- 親→子: Propsでデータ渡し
- 子→親: Emitでイベント通知
- API通信: `GkillAPI`シングルトン経由

### Kyou削除の連鎖削除

Kyou の削除は Kyou 単体の論理削除ではなく連鎖削除です。処理はサーバの1実装（`/api/delete_kyou_cascade` → `usecase.DeleteKyouCascade`）で、`src/client/classes/cascade-delete-kyou.ts` はそれを1回呼ぶだけです。MCP の `gkill_delete_kyou`（デフォルトで連鎖）も同じ実装を使います（[ADR-0636](../adr/0636-cascade-delete-on-the-server.md)）。

1. **探索（readのみ）** — 幅優先でたどります。1件のidにつき付随する Tag / Text / Notification と、そのidを参照する ReKyou / MiReKyou を逆引きし、見つかった ReKyou / MiReKyou をさらにたどります。訪問済みid集合で循環参照を止め、深さ上限は32（`usecase.MaxCascadeDeleteDepth`）。探索が1つでも失敗したら何も書きません。
2. **削除（write）** — Tag/Text/Notification → ReKyou（深い方から）→ MiReKyou → **最後に Kyou 自身**の順で、全件に同じ `update_time`（現在のバージョンと同じ秒なら1秒進める）と `is_deleted=true` を付けて追加します。
3. **全件を1つの tx に追加し、`CommitTx` で確定します**（[ADR-0410](../adr/0410-bundle-multi-write-operations-in-tx.md)）。1つの SQLite トランザクション（[ADR-0219](../adr/0219-commit-tx-is-one-sqlite-transaction.md)）なので、全部消えるか何も消えないかのどちらかです。応答の `deleted` に消した全件の `{id, data_type}` が返り、画面はそのぶんの Service Worker キャッシュを破棄して、行になる種別のぶんだけ一覧から取り除きます。
4. 共有画面（`application_config.for_share_kyou`）では削除自体を行いません。

サーバのエラーコードは `ERR000445`〜`ERR000451`（起点が無い 448・削除済み 449・起点にできない種別 450・深さ超過 451・積み込みや確定の失敗 447）、画面側の想定外の失敗は `ERR900094`（`cascade_delete_failed`）です。文言は `FAILED_DELETE_KYOU_NOTHING_DELETED_MESSAGE` / `CASCADE_DELETE_DEPTH_EXCEEDED_MESSAGE` です。呼び出し元の `use-confirm-delete-kyou-view.ts` はダイアログのクローズを `finally` に置き、例外が出ても「消えているのに閉じない」状態にならないようにしています。

### コンポーネント構成

| 種別 | 数 | 配置 |
|---|---|---|
| ページ | 17 | `pages/*.vue` |
| ビュー | 226 | `pages/views/*.vue` |
| ダイアログ | 125 | `pages/dialogs/*.vue` |

### テーマ

Vuetifyで2つのテーマを定義しています。

| テーマ名 | 種類 |
|---|---|
| `gkill_theme` | ライトテーマ |
| `gkill_dark_theme` | ダークテーマ |

### PWA対応

- `vite-plugin-pwa`と`Workbox`によるプレキャッシュ
- POSTリクエストのオフラインキャッシュ
- プッシュ通知（VAPID）
- Web Share Target（他アプリからの共有受け取り）

## 10. CLIサブコマンド

`cobra`ライブラリで定義されているCLIサブコマンド一覧です。`gkill_server` に20本を登録しています（`main/gkill_server/main.go`）。

| コマンド | 説明 |
|---|---|
| `version` | バージョン情報表示（バージョン、ビルド日時、コミットハッシュ、ビルドした作業ツリーの tree hash。`tree:` 行は E2E の attestation が読む） |
| `idf` | 指定ディレクトリのIDF（IDファイル）生成。`-i`/`--ignore` で除外ファイル名を指定 |
| `dvnf` | DVNFファイル操作（`get [dvnfPath]` / `copy src target` / `move src target`）。共通フラグ `--new`/`-n`、`--auto_create`、`--device`。詳細は [dvnf-rep-type-spec.md](dvnf-rep-type-spec.md) |
| `generate_thumb_cache` | サムネイルキャッシュ生成 |
| `generate_video_cache` | 動画キャッシュ生成 |
| `optimize` | リポジトリ最適化 |
| `update_cache` | キャッシュ更新（稼働中サーバーにHTTPリクエスト。認証情報の指定は不要で、管理者名義の短命セッションをローカルDBへ自己発行して使う） |
| `clear_cache` | ディスク上の派生キャッシュ削除（`<thumb\|video\|zip\|plugin\|semantic\|all> <all\|user_id...>`。`all`で全体、user_id指定で該当ユーザー分のみ） |
| `remove_unused_cache` | 元のデータが無くなって30日たったキャッシュだけを消す（`<thumb\|video\|zip\|plugin\|local_rep\|all> <all\|user_id...>`。`--dry_run` は件数だけ）。サーバも1日に1回同じ整理をする（`api/gkill_server_api/unused_cache_schedule.go`）。`main/common/remove_unused_cache.go`。[ADR-0232](../adr/0232-remove-unused-caches-after-30-days.md) |
| `generate_plugin_cache` | プラグインのキャッシュを稼働中サーバ無しで同期構築（`<plugin_name\|all> <user_id...>`。各プラグインバイナリを `--gkill-build-cache` で単独起動して終わるまで待つ。stdout の結果行 `built` / `no_cache` 以外は失敗。`main/common/generate_plugin_cache.go`） |
| `generate_semantic_cache` | 意味検索用のデータ（記録の文・ファイルの中・プラグインの本文・画像と動画と録音のベクトル）を作る（`<all\|user_id...>`。`--rules_file` で対象を絞り、`--kinds` で種類を選び、`--max_minutes` で時間を区切り、`--remeasure` で一番速い計算のしかたを測り直す）。稼働中サーバの HTTP クライアントで、計算はこのプロセス、書くのはサーバ。途中で止めても次は続きから。設定画面の「意味検索の状態」からも、自分の分だけ始めたり止めたりできる（[ADR-0137](../adr/0137-start-and-stop-semantic-cache-from-screen.md)）。モデル（`install_tools semantic` で入れる）が `$GKILL_HOME/tools/semantic/` に無ければ失敗する（`main/common/generate_semantic_cache.go`。[ADR-0118](../adr/0118-semantic-search-runs-in-process.md)） |
| `add_tag` | 検索条件 JSON（FindKyouQuery）に一致する Kyou へタグを付与（`<user_id...> --rules_file <path>`。稼働中サーバの HTTP クライアント。`main/common/add_tag.go`） |
| `reset_password` | 指定アカウントのパスワードを無効化し、リセットトークンを再発行してURLを表示（`ユーザーID...`）。account.db を直接開く。管理者がパスワードを忘れたときの唯一の復帰経路 |
| `migrate` | データの形をこのバイナリのバージョンへ移行する（`--dry_run` でやることを並べるだけ）。**サーバを止めて実行する**（稼働中なら止まる）。先に `$GKILL_HOME/backups/` へ設定 DB をコピー、終わったらデータのバージョンを記録する。やることが無ければ何もしない。サーバは移行が済んでいないデータでは起動しない。Android の APK は、サーバを起動する前に自分でこのコマンドを実行する（[ADR-0224](../adr/0224-data-migration-runs-only-by-explicit-migrate.md)。`main/common/migrate.go`） |
| `install_tools` | 動画のサムネイルと変換に使う ffmpeg / ffprobe、写真のサムネイルを速く作る vips、文用と画像用の意味検索のモデルを `$GKILL_HOME/tools` へ入れる（`[all\|ffmpeg\|vips\|semantic\|semantic_image]`。引数なしは全部で、その環境で使えないものは理由を出して飛ばす。`--list` で状態、`--remove` で消す、`--ignore_path` で PATH にあっても gkill 専用に入れる）。配布元から直接取り、大きさと SHA-256 を確認し、動くことを確かめてから切り替える。サーバは動いていてもよく、再起動は要らない（[ADR-1006](../adr/1006-install-tools-puts-ffmpeg-under-gkill-home.md)・[ADR-1009](../adr/1009-install-tools-all-installs-everything.md)。`main/common/install_tools.go`） |
| `setup` | Windows インストーラーが、ファイルをコピーした後に呼ぶ（止める → 移行 → タスクの登録 → 同梱プラグイン → 起動 → 待つ → アカウント → AI 連携。[ADR-1004](../adr/1004-windows-installer-is-inno-setup-over-subcommands.md)。`main/common/setup.go`）。`setup detect` は、今ある有効な一般の利用者を `user_id=<ID>` の形で1行ずつ出すだけで、何も変えない |
| `plugin` | 同梱プラグインを利用者のフォルダへ入れる・外す（`install <user_id> <plugin_name...>` / `uninstall <user_id> <plugin_name...>` / `list <user_id>`。`--from` で同梱プラグインのフォルダを指定）。入れ替えるのは exe と `manifest.json` だけで、利用者の `config.json` には触らない。Windows では動いているサーバのプラグインを上書きできないので、先に `autostart stop` する（`main/common/plugin_install.go`） |
| `ai_clients` | AI アプリ（Claude Desktop・Claude Code・ChatGPT/Codex・Antigravity）へ gkill の MCP サーバを登録する・外す（`detect` / `add` / `remove` / `stop`。[ADR-1005](../adr/1005-installer-registers-gkill-to-ai-clients.md)。`main/common/ai_clients.go`）。`remove` が消すのは gkill が書いたままの項目だけ。`stop` は AI アプリが起動した `gkill_server mcp` を止める |
| `autostart` | Windows のタスクを扱う（`main/common/autostart.go`）。`register` / `start` はログオン時に gkill を起動するタスク、`register_semantic_cache` / `unregister_semantic_cache` は意味検索用のデータを毎日作るタスク（午前3時から、無くなるまで。電池では動かさない）、`stop` / `unregister` は両方、`status` は登録の状態を1行ずつ出す。毎日のタスクは `gkill_launcher --background_job semantic_cache generate_semantic_cache all` を動かし、ログは `logs/gkill_semantic_cache_console.log`（[ADR-1007](../adr/1007-daily-task-prepares-semantic-cache.md)） |
| `mcp` | MCP サーバを起動（`--kind read\|write\|readwrite`、`--transport stdio\|http`、`--config <path>`。起動中の gkill_server への HTTP クライアント。`main/common/mcp.go`） |
| `mcp schema-budget` | tools/list のバイト量を上限のファイルと比べる（`--update` で書き直す）。`mcp` のサブコマンド |

### パーシステントフラグ

`gkill_server` に定義されるフラグです（`main/gkill_server/main.go` の `init`）。

| フラグ | デフォルト値 | 説明 |
|---|---|---|
| `--gkill_home_dir` | `$HOME/gkill` | データ/設定/ログのホームディレクトリ |
| `--address` | （なし） | リッスンアドレスを上書き（例: `:19999`）。設定DBの `ADDRESS` は書き換えない実行時オーバーライド |
| `--disable_tls` | `false` | TLS強制を無効化 |
| `--disable_semantic` | `false` | 意味検索を使わない（サーバ設定の「意味検索を使わない」より優先。ADR-0122） |
| `--cache_in_memory` | `true` | リポジトリデータをメモリにキャッシュ |
| `--cache_reps_local` | `false` | リポジトリをローカルにキャッシュ |
| `--goroutine_pool` | `runtime.NumCPU()` | ゴルーチンプールサイズ |
| `--cache_clear_count_limit` | `3000` | ブラウザに残した応答を1件ずつ消す上限（超えたらまとめて全部消す） |
| `--cache_update_duration` | `1m` | 「更新を監視」を有効にしたリポジトリ（デフォルトは無効）のDBファイルが外から書き換わったときに、読み直す間隔 |
| `--pre_load_users` | （なし） | 起動時にリポジトリを先読みするユーザ（複数指定可）。`PreLoadRepositories` が処理する |
| `--log` | `error` | ログレベル: `none`, `error`, `warn`, `info`, `access`, `debug`, `trace`, `trace_sql` |
| `--log_rotate_max_bytes` | `33554432`（32 MiB） | ログファイル1本の上限。超える直前に回転する。0以下で回転を無効化 |
| `--log_rotate_keep` | `5` | 回転した旧ファイルの保持世代数（`.1`〜`.5`）。0以下で旧ファイルを保持しない |

## 11. プラグインリポジトリシステム

`pluginRepositoryImpl` (`src/server/gkill/dao/reps/plugin_repository_impl.go`) がプラグインバイナリをサブプロセスとして管理する。

### 並行制御設計

| 設計判断 | 内容 |
|---|---|
| 排他スロットの位置 | `pluginRepositoryImpl` struct に容量1チャネル `callSlot chan struct{}` を保持（待つのをやめられる排他制御）。`pluginProcess` struct には置かない |
| 1件ずつ順に実行する範囲 | `callCommand()` が `acquireCallSlot()` → `ensureStarted()` → `sendRequest()` → `release()` を1件ずつ順に実行 |
| プロセス起動 | `exec.CommandContext(context.Background(), ...)` — HTTP リクエストキャンセルによる強制終了を防ぐ |
| 呼び出しタイムアウト | `callCommand()` は呼び出し側 ctx からキャンセルを切り離し（`context.WithoutCancel`）、Deadline だけを引き継ぐ。期限が無ければ**デフォルトの 30 秒**を設定する。超過時は `Process.Kill()` でサブプロセスを回収し `started=false` にする |
| 呼び出し元のキャンセル | HTTP クライアントの切断などでは待つのをやめるだけで、**プロセスには触らない**。遅れて届く応答は `resp.ID` の不一致で読み捨てる |
| stdout の読み取り | プロセスごとに常駐リーダー goroutine 1本。`bufio.Scanner` を触るのはリーダーだけ |
| クラッシュ復旧 | `sendRequest()` 失敗時に回収 → `ensureStarted()` → `sendRequest()` を1回リトライ。ただし **打ち切りが原因のときはリトライしない** |

プロセス起動自体は `context.Background()` なので HTTP リクエストのキャンセルでは終了しません。
個々の呼び出しも、呼び出し元のキャンセルではプロセスに手を出しません。
順番待ち（実行スロット待ち、デフォルト10秒 `maxPluginQueueWait`）を打ち切った場合も同様で、
`ErrPluginBusy` を返すだけです。
プロセスごと終了させられるのは gkill 自身のデッドライン（デフォルト30秒 / `IsAlive` の5秒）を
超えたときだけです。このデッドラインは**実行スロットを取ってから**設定します。
先に設定すると順番待ちをしているだけで期限を使い切り、正常なプラグインを強制終了してしまいます。

### bufio.Scanner バッファ

大きな HTML レスポンス（会話コンテンツ等）に対応するため、**親側は** 32MB バッファを設定:

```go
scanner.Buffer(make([]byte, 32*1024*1024), 32*1024*1024)
```

プラグイン SDK 側（`plugin/sdk/sdk.go` の `maxRequestLineBytes`）は 16MB です。リクエストの `find_query` に
ID の指定（本体が4000件ずつに分けて送る）が入るので、それより十分大きくしてあります（1.1.11 までは 1MB）。

詳細は [plugin-system.md](plugin-system.md) を参照。

---

## 関連資料

- [folder-structure.md](folder-structure.md) — ディレクトリ構成
- [dvnf-rep-type-spec.md](dvnf-rep-type-spec.md) — DVNF/RepType仕様
- [class-diagrams.md](class-diagrams.md) — クラス階層図
- [sequence-diagrams.md](sequence-diagrams.md) — シーケンス図
- [api-endpoints.md](api-endpoints.md) — APIエンドポイント一覧
- [frontend-architecture.md](frontend-architecture.md) — フロントエンド設計ガイド
- [plugin-system.md](plugin-system.md) — プラグインシステム仕様
