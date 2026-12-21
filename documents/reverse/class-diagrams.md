# gkill クラス図

コードの struct/interface 定義から抽出したクラス図。

## 1. Kyou エンティティ階層（Go バックエンド）

全データ型は共通フィールドを持つ。Go には継承がないため、各構造体が独立して同一フィールドを定義する設計。

```mermaid
classDiagram
    class Kyou {
        +bool IsDeleted
        +string ID
        +string RepName
        +time.Time RelatedTime
        +string DataType
        +time.Time CreateTime
        +string CreateApp
        +string CreateDevice
        +string CreateUser
        +time.Time UpdateTime
        +string UpdateApp
        +string UpdateUser
        +string UpdateDevice
        +bool IsImage
        +bool IsVideo
    }

    class Kmemo {
        +bool IsDeleted
        +string ID
        +string RepName
        +time.Time RelatedTime
        +string DataType
        +string Content
        +time.Time CreateTime
        +time.Time UpdateTime
        %% 共通メタフィールド省略
    }

    class KC {
        +bool IsDeleted
        +string ID
        +string Title
        +json.Number NumValue
        +time.Time RelatedTime
        %% 共通メタフィールド省略
    }

    class Lantana {
        +bool IsDeleted
        +string ID
        +int Mood
        +time.Time RelatedTime
        %% 共通メタフィールド省略
    }

    class Mi {
        +bool IsDeleted
        +string ID
        +string Title
        +bool IsChecked
        +string BoardName
        +*time.Time LimitTime
        +*time.Time EstimateStartTime
        +*time.Time EstimateEndTime
        %% 共通メタフィールド省略
    }

    class Nlog {
        +bool IsDeleted
        +string ID
        +string Shop
        +string Title
        +json.Number Amount
        +time.Time RelatedTime
        %% 共通メタフィールド省略
    }

    class URLog {
        +bool IsDeleted
        +string ID
        +string URL
        +string Title
        +string Description
        +string FaviconImage
        +string ThumbnailImage
        +time.Time RelatedTime
        %% 共通メタフィールド省略
    }

    class TimeIs {
        +bool IsDeleted
        +string ID
        +string Title
        +time.Time StartTime
        +*time.Time EndTime
        %% 共通メタフィールド省略
    }

    class Tag {
        +bool IsDeleted
        +string ID
        +string TargetID
        +string Tag
        +time.Time RelatedTime
        %% 共通メタフィールド省略
    }

    class Text {
        +bool IsDeleted
        +string ID
        +string TargetID
        +string Text
        +time.Time RelatedTime
        %% 共通メタフィールド省略
    }

    class Notification {
        +bool IsDeleted
        +string ID
        +string TargetID
        +time.Time NotificationTime
        +string Content
        +bool IsNotificated
        %% 共通メタフィールド省略
    }

    class ReKyou {
        +bool IsDeleted
        +string ID
        +string TargetID
        +time.Time RelatedTime
        %% 共通メタフィールド省略
    }

    class MiReKyou {
        +bool IsDeleted
        +string ID
        +string TargetID
        +bool IsChecked
        +string BoardName
        +*time.Time LimitTime
        +*time.Time EstimateStartTime
        +*time.Time EstimateEndTime
        %% タイトルは持たない。表示は対象Kyouを描画する
        %% RelatedTime も持たない。SELECT ごとに mi_re_kyou_sql.go で導出する
        %% 共通メタフィールド省略
    }

    class IDFKyou {
        +bool IsDeleted
        +string ID
        +string TargetRepName
        +string TargetFile
        +bool IsZip
        +time.Time RelatedTime
        %% 共通メタフィールド省略
    }

    Tag --> Kyou : TARGET_ID で紐づく
    Text --> Kyou : TARGET_ID で紐づく
    Notification --> Kyou : TARGET_ID で紐づく
    ReKyou --> Kyou : TARGET_ID でリポスト
    MiReKyou --> Kyou : TARGET_ID でタスク化

    note for Kyou "全データ型の集約ビュー表現\nDataType フィールドで型を識別\nAPI レスポンスで統一的に返却"
```

### 共通フィールドの説明

全エンティティが持つ共通フィールド（`Kyou` の DataType/IsImage/IsVideo 以外）:

| フィールド | 型 | 説明 |
|-----------|---|------|
| `IsDeleted` | bool | 論理削除フラグ |
| `ID` | string | UUID（主キーではない） |
| `RepName` | string | 所属リポジトリ名 |
| `RelatedTime` | time.Time | 関連日時（時系列表示用）。Mi/TimeIs/Notification/MiReKyou ではDBカラムとして存在せず動的導出（MiReKyou は `mi_re_kyou_sql.go` の SELECT ごとに導出） |
| `CreateTime` | time.Time | 作成日時 |
| `CreateApp` | string | 作成アプリケーション名 |
| `CreateDevice` | string | 作成デバイス名 |
| `CreateUser` | string | 作成ユーザ名 |
| `UpdateTime` | time.Time | 更新日時（Append-Only のバージョン識別子） |
| `UpdateApp` | string | 更新アプリケーション名 |
| `UpdateDevice` | string | 更新デバイス名 |
| `UpdateUser` | string | 更新ユーザ名 |

## 2. Repository 4層パターン

Kmemo を例に4層の実装構造を示す。他のデータ型（KC, Lantana, Mi, Nlog, URLog, TimeIs, Tag, Text, Notification, ReKyou, IDFKyou）も同一パターン。

```mermaid
classDiagram
    class Repository {
        <<interface>>
        +FindKyous(ctx, query) map~string, []Kyou~
        +GetKyou(ctx, id, updateTime) *Kyou
        +GetKyouHistories(ctx, id) []Kyou
        +GetPath(ctx, id) string
        +GetRepName(ctx) string
        +UpdateCache(ctx) error
        +GetLatestDataRepositoryAddress(ctx, updateCache) []LatestDataRepositoryAddress
        +Close(ctx) error
        +UnWrap() []Repository
    }

    class KmemoRepository {
        <<interface>>
        +FindKmemo(ctx, query) []Kmemo
        +GetKmemo(ctx, id, updateTime) *Kmemo
        +GetKmemoHistories(ctx, id) []Kmemo
        +AddKmemoInfo(ctx, kmemo) error
        +LastUpdateCacheChanged() bool
        +UnWrapTyped() []KmemoRepository
    }

    class KmemoRepositorySqlite3Impl {
        -filename string
        -tableName string
        -db *sql.DB
        +FindKmemo(ctx, query) []Kmemo
        +GetKmemo(ctx, id, updateTime) *Kmemo
        +GetKmemoHistories(ctx, id) []Kmemo
        +AddKmemoInfo(ctx, kmemo) error
    }

    class KmemoRepositoryCachedSqlite3Impl {
        -reps []KmemoRepository
        -lastUpdateCacheChanged bool
        +FindKmemo(ctx, query) []Kmemo
        +GetKmemo(ctx, id, updateTime) *Kmemo
        +AddKmemoInfo(ctx, kmemo) error
    }

    class KmemoRepositorySqlite3ImplLocalCached {
        -impl *KmemoRepositorySqlite3Impl
        -cache map~string~Kmemo
        +FindKmemo(ctx, query) []Kmemo
        +GetKmemo(ctx, id, updateTime) *Kmemo
        +AddKmemoInfo(ctx, kmemo) error
    }

    class KmemoTempRepository {
        <<interface>>
        +AddKmemoInfo(ctx, kmemo) error
        +GetKmemos(ctx) []Kmemo
        +Clear(ctx) error
    }

    class KmemoRepositoryTempSqlite3Impl {
        -db *sql.DB
        +AddKmemoInfo(ctx, kmemo) error
        +GetKmemos(ctx) []Kmemo
        +Clear(ctx) error
    }

    class KmemoRepositories {
        <<typeAlias>>
        +FindKmemo(ctx, query) []Kmemo
        +GetKmemo(ctx, id, updateTime) *Kmemo
    }

    Repository <|.. KmemoRepository : extends
    KmemoRepository <|.. KmemoRepositorySqlite3Impl : implements
    KmemoRepository <|.. KmemoRepositoryCachedSqlite3Impl : implements
    KmemoRepository <|.. KmemoRepositorySqlite3ImplLocalCached : implements
    KmemoTempRepository <|.. KmemoRepositoryTempSqlite3Impl : implements
    KmemoRepositories o-- KmemoRepository : aggregates

    note for Repository "全データ型の基底インタフェース\nKyou としてのアクセスを提供"
    note for KmemoRepository "Kmemo 固有のメソッドを追加\n他データ型も同一パターン"
    note for KmemoRepositoryCachedSqlite3Impl "複数リポジトリをまとめて\nキャッシュ付きで検索"
```

### 他データ型のリポジトリ（同一パターン）

| データ型 | Repository Interface | SQLite3 Impl | Cached Impl | Temp Repository |
|---------|---------------------|-------------|-------------|-----------------|
| KC | KCRepository | KCRepositorySqlite3Impl | KCRepositoryCachedSqlite3Impl | KCTempRepository |
| Lantana | LantanaRepository | LantanaRepositorySqlite3Impl | LantanaRepositoryCachedSqlite3Impl | LantanaTempRepository |
| Mi | MiRepository | MiRepositorySqlite3Impl | MiRepositoryCachedSqlite3Impl | MiTempRepository |
| Nlog | NlogRepository | NlogRepositorySqlite3Impl | NlogRepositoryCachedSqlite3Impl | NlogTempRepository |
| URLog | URLogRepository | URLogRepositorySqlite3Impl | URLogRepositoryCachedSqlite3Impl | URLogTempRepository |
| TimeIs | TimeIsRepository | TimeIsRepositorySqlite3Impl | TimeIsRepositoryCachedSqlite3Impl | TimeIsTempRepository |
| Tag | TagRepository | TagRepositorySqlite3Impl | TagRepositoryCachedSqlite3Impl | TagTempRepository |
| Text | TextRepository | TextRepositorySqlite3Impl | TextRepositoryCachedSqlite3Impl | TextTempRepository |
| Notification | NotificationRepository | NotificationRepositorySqlite3Impl | NotificationRepositoryCachedSqlite3Impl | NotificationTempRepository |
| ReKyou | ReKyouRepository | ReKyouRepositorySqlite3Impl | ReKyouRepositoryCachedSqlite3Impl | ReKyouTempRepository |
| MiReKyou | MiReKyouRepository | MiReKyouRepositorySqlite3Impl | MiReKyouRepositoryCachedSqlite3Impl | MiReKyouTempRepository |
| IDFKyou | IDFKyouRepository | IDFKyouRepositorySqlite3Impl | IDFKyouRepositoryCachedSqlite3Impl | IDFKyouTempRepository |
| GitCommitLog | GitCommitLogRepository | GitCommitLogRepositoryLocalDirImpl | GitCommitLogRepositoryCachedSqlite3Impl | — |
| GPSLog | GPSLogRepository | GPSLogRepositoryGpxDirImpl | — | — |
| Plugin | PluginRepository | PluginRepositoryImpl（外部プロセス） | — | — |

> **注意:** GitCommitLog / GPSLog / Plugin は他のデータ型と異なるパターンです。
> - **GitCommitLog**: SQLite3ではなくローカルGitリポジトリから直接読み取る実装（`LocalDirImpl`）。キャッシュ層あり、Tempリポジトリなし（KFTL経由の追加がないため）。
> - **GPSLog**: GPXファイルから直接読み取る実装（`GpxDirImpl`）。キャッシュ層・Tempリポジトリともになし（読み取り専用）。
> - **Plugin**: 4層パターンを持ちません。外部プロセスと stdio の JSON でやりとりする `PluginRepositoryImpl`（`dao/reps/plugin_repository_impl.go`）のみで構成されます。`RepType` の switch 文（`gkill_dao_manager.go`）では生成されず、`PluginManager.DiscoverPlugins()` が `$GKILL_HOME/plugins/{userID}/` をスキャンして登録します。詳細は [plugin-system.md](plugin-system.md) を参照。

## 3. GkillRepositories 集約構造

```mermaid
classDiagram
    class GkillRepositories {
        -string userID
        +Repositories Reps
        +TagRepositories TagReps
        +TagRepositories TagRepsWatchTarget
        +TextRepositories TextReps
        +TextRepositories TextRepsWatchTarget
        +NotificationRepositories NotificationReps
        +KmemoRepositories KmemoReps
        +KCRepositories KCReps
        +URLogRepositories URLogReps
        +NlogRepositories NlogReps
        +TimeIsRepositories TimeIsReps
        +MiRepositories MiReps
        +LantanaRepositories LantanaReps
        +IDFKyouRepositories IDFKyouReps
        +ReKyouRepositories ReKyouReps
        +MiReKyouRepositories MiReKyouReps
        +GitCommitLogRepositories GitCommitLogReps
        +GPSLogRepositories GPSLogReps
        +Array~PluginRepository~ PluginReps
        +TagRepository WriteTagRep
        +TextRepository WriteTextRep
        +NotificationRepository WriteNotificationRep
        +KmemoRepository WriteKmemoRep
        +KCRepository WriteKCRep
        +URLogRepository WriteURLogRep
        +NlogRepository WriteNlogRep
        +TimeIsRepository WriteTimeIsRep
        +MiRepository WriteMiRep
        +LantanaRepository WriteLantanaRep
        +IDFKyouRepository WriteIDFKyouRep
        +ReKyouRepository WriteReKyouRep
        +MiReKyouRepository WriteMiReKyouRep
        +*TempReps TempReps
    }

    class TempReps {
        +IDFKyouTempRepository IDFKyouTempRep
        +KCTempRepository KCTempRep
        +KmemoTempRepository KmemoTempRep
        +LantanaTempRepository LantanaTempRep
        +MiTempRepository MiTempRep
        +NlogTempRepository NlogTempRep
        +NotificationTempRepository NotificationTempRep
        +ReKyouTempRepository ReKyouTempRep
        +MiReKyouTempRepository MiReKyouTempRep
        +TagTempRepository TagTempRep
        +TextTempRepository TextTempRep
        +TimeIsTempRepository TimeIsTempRep
        +URLogTempRepository URLogTempRep
    }

    class GkillDAOManager {
        +*ConfigDAOs ConfigDAOs
        +*skills.Store SkillStore
        +GetRepositories(userID, device) *GkillRepositories
        +GetPluginManager(userID) *PluginManager
        +GetNotificator(userID, device) *GkillNotificator
        +CloseUserRepositories(userID, device) bool
    }

    class SkillStore {
        -string root
        +Root() string
        +List(userID) []*SkillSummary
        +Get(userID, name) *Skill
        +ReadFile(userID, name, path, maxBytes) *FileContent
        +WriteFile(ctx, userID, name, path, content, revision) string
        +DeleteFile(ctx, userID, name, path, revision) error
        +DeleteSkill(ctx, userID, name) error
        +BuildZip(userID, name) fileName, []byte
        +PlanReplace(userID, zipBytes) *ReplacePlan
        +Replace(ctx, userID, zipBytes) *ReplacePlan
    }

    class GkillServerAPI {
        +*GkillDAOManager GkillDAOManager
        +HandleLogin(w, r)
        +HandleAddKmemo(w, r)
        +HandleUpdateKmemo(w, r)
        +HandleGetKyous(w, r)
        %% 残り104エンドポイント省略（合計108登録）
    }

    GkillServerAPI --> GkillDAOManager : uses
    GkillDAOManager --> GkillRepositories : creates/manages
    GkillDAOManager *-- SkillStore : holds (dao/skills.Store)
    GkillRepositories *-- TempReps : NewGkillRepositories で生成
    GkillRepositories *-- KmemoRepositories : Read用
    GkillRepositories *-- KmemoRepository : Write用 (WriteKmemoRep)

    note for GkillRepositories "XxxReps: 読み取り用（複数リポジトリ集約）\nWriteXxxRep: 書き込み用（単一リポジトリ）\nPluginReps: プラグイン（Reps にも含まれる）"
    note for TempReps "KFTL パース時のトランザクション用\nCommitTX で本リポジトリに反映"
    note for SkillStore "利用者が AI 向けに書くスキルの保存先\n$GKILL_HOME/skills/〈ユーザID〉/〈スキル名〉/\nファイルを触るのは gkill_server だけ（ADR-0634）"
```

## 4. KFTL パーサ クラス構造

```mermaid
classDiagram
    class KFTLStatement {
        +string StatementText
        +GenerateAndExecuteRequests(ctx, repos, config, ...) error
    }

    class kftlFactory {
        -bool prevLineIsMetaInfo
        +reset()
        +generateKmemoConstructor(nextLineText) StatementLineConstructorFunc
        +generateKCConstructor(nextLineText) StatementLineConstructorFunc
        +generateLantanaConstructor(nextLineText) StatementLineConstructorFunc
        +generateMiConstructor(nextLineText) StatementLineConstructorFunc
        +generateNlogConstructor(nextLineText) StatementLineConstructorFunc
        +generateTimeIsConstructor(nextLineText) StatementLineConstructorFunc
        +generateURLogConstructor(nextLineText) StatementLineConstructorFunc
    }

    class KFTLStatementLine {
        <<interface>>
        +ApplyThisLineToRequestMap(ctx, requestMap) error
        +GetLabelName() string
        +GetContext() *KFTLStatementLineContext
        +GetStatementLineText() string
    }

    class KFTLStatementLineContext {
        +time.Time BaseTime
        +int AddSecond
        +string UserID
        +string Device
        +string AppName
        +*GkillRepositories Repos
    }

    class KFTLRequest {
        <<interface>>
        +DoRequest(ctx) error
        +GetRequestID() string
        +GetTags() []string
        +GetTextsMap() map~string,string~
        +GetRelatedTime() time.Time
        +SetRelatedTime(t)
        +AddTag(tag)
        +AddTextLine(textID, line)
    }

    class KFTLRequestBase {
        +string RequestID
        +[]string Tags
        +map~string,string~ TextsMap
        +*string CurrentTextID
        +*time.Time relatedTime
        +*KFTLStatementLineContext Ctx
        +time.Time CreateTime
    }

    class KFTLRequestMap {
        -map~string~KFTLRequest requestMap
        +GetOrCreateRequest(id, factory) KFTLRequest
        +ExecuteAll(ctx) error
    }

    class KFTLKmemoStatementLine {
        +ApplyThisLineToRequestMap(ctx, requestMap) error
    }
    class KFTLKCStatementLine {
        +ApplyThisLineToRequestMap(ctx, requestMap) error
    }
    class KFTLMiStatementLine {
        +ApplyThisLineToRequestMap(ctx, requestMap) error
    }
    class KFTLTagStatementLine {
        +ApplyThisLineToRequestMap(ctx, requestMap) error
    }
    class KFTLTextStatementLine {
        +ApplyThisLineToRequestMap(ctx, requestMap) error
    }
    class KFTLSplitStatementLine {
        +ApplyThisLineToRequestMap(ctx, requestMap) error
    }

    class KFTLKmemoRequest {
        +DoRequest(ctx) error
    }
    class KFTLKCRequest {
        +DoRequest(ctx) error
    }
    class KFTLTimeIsRequest {
        +DoRequest(ctx) error
    }
    class KFTLTimeIsStartRequest {
        +DoRequest(ctx) error
    }
    class KFTLTimeIsEndByTagRequest {
        +DoRequest(ctx) error
    }

    KFTLStatement --> kftlFactory : uses
    KFTLStatement --> KFTLRequestMap : builds
    kftlFactory --> KFTLStatementLine : creates
    KFTLStatementLine <|.. KFTLKmemoStatementLine : implements
    KFTLStatementLine <|.. KFTLKCStatementLine : implements
    KFTLStatementLine <|.. KFTLMiStatementLine : implements
    KFTLStatementLine <|.. KFTLTagStatementLine : implements
    KFTLStatementLine <|.. KFTLTextStatementLine : implements
    KFTLStatementLine <|.. KFTLSplitStatementLine : implements
    KFTLRequest <|.. KFTLRequestBase : base impl
    KFTLRequestBase <|-- KFTLKmemoRequest : extends
    KFTLRequestBase <|-- KFTLKCRequest : extends
    KFTLRequestBase <|-- KFTLTimeIsRequest : extends
    KFTLRequestBase <|-- KFTLTimeIsStartRequest : extends
    KFTLRequestBase <|-- KFTLTimeIsEndByTagRequest : extends
    KFTLRequestMap o-- KFTLRequest : manages
    KFTLStatementLine --> KFTLStatementLineContext : uses

    note for kftlFactory "行頭プレフィックスで\nStatementLine型を決定\nprevLineIsMetaInfo で状態管理"
```

## 5. フロントエンド データモデル（TypeScript）

```mermaid
classDiagram
    class InfoBase {
        +string id
        +string rep_name
        +Date related_time
        +string data_type
        +Date create_time
        +string create_app
        +string create_device
        +string create_user
        +Date update_time
        +string update_app
        +string update_user
        +string update_device
    }

    class Kyou {
        +boolean is_deleted
        +string image_source
        +Array~Kyou~ attached_histories
        +Kmemo? typed_kmemo
        +KC? typed_kc
        +URLog? typed_urlog
        +Nlog? typed_nlog
        +TimeIs? typed_timeis
        +Mi? typed_mi
        +Lantana? typed_lantana
        +IDFKyou? typed_idf_kyou
        +GitCommitLog? typed_git_commit_log
        +ReKyou? typed_rekyou
        +MiReKyou? typed_mirekyou
        +PluginKyouRef? typed_plugin
        +boolean is_typed_data_loaded
        +load_attached_histories(query?) Promise
        +load_all(query?) Promise
    }

    class MetaInfoBase {
        <<abstract>>
        +boolean is_deleted
        +string id
        +string target_id
        +Date related_time
        +Date create_time
        +string create_app
        +string create_device
        +string create_user
        +Date update_time
        +string update_app
        +string update_device
        +string update_user
        +load_attached_histories() Promise
        +load_attached_datas() Promise
        +clear_attached_histories() Promise
        +clear_attached_datas() Promise
        +clone() MetaInfoBase
    }

    class PluginKyouRef {
        +string rep_name
    }

    class Kmemo {
        +string content
        +Array~Kmemo~ attached_histories
        +load_attached_histories() Promise
        +load_attached_datas() Promise
        +clone() Kmemo
        +generate_info_identifier() InfoIdentifier
    }

    class KC {
        +string title
        +number num_value
    }

    class Lantana {
        +Number mood
    }

    class Mi {
        +string title
        +boolean is_checked
        +string board_name
        +Date? limit_time
        +Date? estimate_start_time
        +Date? estimate_end_time
    }

    class Nlog {
        +string shop
        +string title
        +number amount
    }

    class URLog {
        +string url
        +string title
        +string description
        +string favicon_image
        +string thumbnail_image
    }

    class TimeIs {
        +string title
        +Date start_time
        +Date? end_time
    }

    class Tag {
        +string target_id
        +string tag
    }

    class Text {
        +string target_id
        +string text
    }

    class ReKyou {
        +string target_id
    }

    class MiReKyou {
        +string target_id
        +boolean is_checked
        +string board_name
        +Date? limit_time
        +Date? estimate_start_time
        +Date? estimate_end_time
        +Kyou? attached_kyou
        +Array~MiReKyou~ attached_histories
    }

    class IDFKyou {
        +string target_rep_name
        +string target_file
        +boolean is_zip
    }

    class GkillAPI {
        <<singleton>>
        -static instance GkillAPI
        +static get_gkill_api() GkillAPI
        +login(req) Promise~LoginResponse~
        +add_kmemo(req) Promise~AddKmemoResponse~
        +update_kmemo(req) Promise~UpdateKmemoResponse~
        +get_kyous(req) Promise~GetKyousResponse~
        %% 残りメソッド省略（async メソッドは合計160）
    }

    InfoBase <|-- Kyou : extends
    InfoBase <|-- Kmemo : extends
    InfoBase <|-- KC : extends
    InfoBase <|-- Lantana : extends
    InfoBase <|-- Mi : extends
    InfoBase <|-- Nlog : extends
    InfoBase <|-- URLog : extends
    InfoBase <|-- TimeIs : extends
    InfoBase <|-- ReKyou : extends
    InfoBase <|-- MiReKyou : extends
    InfoBase <|-- IDFKyou : extends
    InfoBase <|-- GitCommitLog : extends

    InfoBase <|-- MetaInfoBase : extends
    MetaInfoBase <|-- Tag : extends
    MetaInfoBase <|-- Text : extends
    MetaInfoBase <|-- Notification : extends

    Kyou o-- Kmemo : typed_kmemo
    Kyou o-- KC : typed_kc
    Kyou o-- Lantana : typed_lantana
    Kyou o-- Mi : typed_mi
    Kyou o-- Nlog : typed_nlog
    Kyou o-- URLog : typed_urlog
    Kyou o-- TimeIs : typed_timeis
    Kyou o-- IDFKyou : typed_idf_kyou
    Kyou o-- ReKyou : typed_rekyou
    Kyou o-- MiReKyou : typed_mirekyou
    Kyou o-- GitCommitLog : typed_git_commit_log
    Kyou o-- PluginKyouRef : typed_plugin

    GkillAPI ..> Kyou : returns
    GkillAPI ..> Kmemo : returns

    note for Kyou "typed_xxx フィールドで\n具体的なデータ型を保持\nload_all() で遅延ロード\ntyped_plugin は既存型に該当しない\nプラグインKyouの場合にセットされる"
    note for MetaInfoBase "Kyou に付随するメタ情報の基底。\ntarget_id で対象 Kyou を指す。\nTag / Text / Notification が継承する\n（InfoBase ではない点に注意）"
    note for GkillAPI "シングルトン\n全APIエンドポイントのラッパー\n約4,400行"
```

### ZIP閲覧関連の構造体

| 構造体 (Go) | 説明 |
|-------------|------|
| `ZipEntry` | ZIP内のファイルエントリ情報。パス（`Path`）、サイズ（`Size`）、種別フラグ（`IsImage`/`IsText`/`IsVideo`/`IsAudio`/`IsPdf`）、配信URL（`FileURL`）等を含む |
| `BrowseZipContentsRequest` | `/api/browse_zip_contents` のリクエスト構造体。`SessionID`、対象IDFKyouのID等を含む |
| `BrowseZipContentsResponse` | `/api/browse_zip_contents` のレスポンス構造体。`ZipEntries []ZipEntry`、共通の `Messages`/`Errors` を含む |

### Go ↔ TypeScript の対応関係

| Go struct | TypeScript class | 備考 |
|-----------|-----------------|------|
| `reps.Kyou` | `Kyou` | TS 側は `typed_xxx` で型付きデータを保持 |
| `reps.Kmemo` | `Kmemo` | `content` ↔ `Content` |
| `reps.KC` | `KC` | `num_value` ↔ `NumValue` |
| `reps.IDFKyou` | `IDFKyou` | `is_zip` ↔ `IsZip` |
| `reps.Mi` | `Mi` | `is_checked` ↔ `IsChecked` |
| `reps.TimeIs` | `TimeIs` | `start_time` / `end_time` |
| `reps.Tag` | `Tag` | `target_id` ↔ `TargetID` |
| `find.FindQuery` | `FindKyouQuery` | 検索条件 |

命名規則: Go は PascalCase、TypeScript は snake_case。JSON シリアライズ時のキー名で対応。

## 6. Dnote 集計システム（TypeScript フロントエンド）

> **綴りについて:** かつては `Agregate*`（`DnoteAgregateTarget` 等）という誤綴りだったが、現在は `Aggregate*` に統一済み（`DnoteAggregateTarget`, `AggregateAverageKCNumValue` 等）。
> 型判別文字列は `ApplicationConfig.dnote_json_data` に保存されるため、リネーム時は保存済みデータの移行が必須
> （辞書に無い `type` は例外になり Dnote 画面が描画不能になる）。旧綴りのデータは移行済み。
> 詳細は [`src/client/classes/dnote/README.md`](../../src/client/classes/dnote/README.md)。

```mermaid
classDiagram
    class DnotePredicate {
        <<interface>>
        +is_match(loaded_kyou, target_kyou) Promise~boolean~
        +predicate_struct_to_json() any
    }

    class AndPredicate {
        +Array~DnotePredicate~ predicates
        +is_match(loaded_kyou, target_kyou) Promise~boolean~
    }
    class OrPredicate {
        +Array~DnotePredicate~ predicates
        +is_match(loaded_kyou, target_kyou) Promise~boolean~
    }
    class NotPredicate {
        +DnotePredicate predicate
        +is_match(loaded_kyou, target_kyou) Promise~boolean~
    }
    class TagEqualPredicate {
        +string tag_name
        +is_match(loaded_kyou, target_kyou) Promise~boolean~
    }
    class KmemoContentContainsPredicate {
        +string keyword
        +is_match(loaded_kyou, target_kyou) Promise~boolean~
    }
    class LantanaMoodEqualPredicate {
        +number mood
        +is_match(loaded_kyou, target_kyou) Promise~boolean~
    }
    class RelatedTimeAfterPredicate {
        +Date time
        +is_match(loaded_kyou, target_kyou) Promise~boolean~
    }

    DnotePredicate <|.. AndPredicate : implements
    DnotePredicate <|.. OrPredicate : implements
    DnotePredicate <|.. NotPredicate : implements
    DnotePredicate <|.. TagEqualPredicate : implements
    DnotePredicate <|.. KmemoContentContainsPredicate : implements
    DnotePredicate <|.. LantanaMoodEqualPredicate : implements
    DnotePredicate <|.. RelatedTimeAfterPredicate : implements

    class DnoteAggregateTarget {
        <<interface>>
        +append_aggregate_element_value(value, kyou, query) Promise~any~
        +result_to_string(value) Promise~string~
        +to_json() any
    }

    class AggregateAverageKCNumValue {
        +append_aggregate_element_value(value, kyou, query) Promise~any~
        +result_to_string(value) Promise~string~
    }
    class AggregateSumNlogAmount {
        +append_aggregate_element_value(value, kyou, query) Promise~any~
        +result_to_string(value) Promise~string~
    }
    class AggregateCountKyou {
        +append_aggregate_element_value(value, kyou, query) Promise~any~
        +result_to_string(value) Promise~string~
    }

    DnoteAggregateTarget <|.. AggregateAverageKCNumValue : implements
    DnoteAggregateTarget <|.. AggregateSumNlogAmount : implements
    DnoteAggregateTarget <|.. AggregateCountKyou : implements

    class DnoteKeyGetter {
        <<interface>>
        +get_keys(loaded_kyou) Array~string~
        +to_json() any
    }

    class RelatedDateGetter {
        +get_keys(loaded_kyou) Array~string~
    }
    class TagGetter {
        +get_keys(loaded_kyou) Array~string~
    }
    class DataTypeGetter {
        +get_keys(loaded_kyou) Array~string~
    }
    class RelatedWeekDayGetter {
        +get_keys(loaded_kyou) Array~string~
    }

    DnoteKeyGetter <|.. RelatedDateGetter : implements
    DnoteKeyGetter <|.. TagGetter : implements
    DnoteKeyGetter <|.. DataTypeGetter : implements
    DnoteKeyGetter <|.. RelatedWeekDayGetter : implements

    class DnoteAggregator {
        +DnotePredicate predicate
        +DnoteKeyGetter key_getter
        +DnoteAggregateTarget aggregate_target
        +aggregate(kyous) Map~string, any~
    }

    DnoteAggregator --> DnotePredicate : フィルタリング
    DnoteAggregator --> DnoteKeyGetter : グルーピング
    DnoteAggregator --> DnoteAggregateTarget : 集計

    note for DnotePredicate "AND/OR/NOT の論理演算で\n組み合わせ可能な述語パターン\n36種類の具象クラス（31+TargetKyou 5）"
    note for DnoteAggregateTarget "平均/合計/最大/最小/カウント\n19種類の集計対象"
    note for DnoteKeyGetter "日付/曜日/週/月/タグ/データ型等\n9種類のグルーピングキー"
```

### Dnote の処理フロー（クラス間の連携）

```
DnoteAggregator
  1. DnotePredicate.is_match() でフィルタリング
  2. DnoteKeyGetter.get_keys() でグルーピング
  3. DnoteAggregateTarget.append_aggregate_element_value() で集計
  4. DnoteAggregateTarget.result_to_string() で結果文字列化
```

### Dnote トレンドグラフ集計（DnoteTrendAggregator）

集計項目・集計リストに並ぶ第3の集計要素「トレンドグラフ」の集計クラス（`src/client/classes/dnote/dnote-trend-aggregator.ts`）。Kyou を集計粒度（日/週/月）ごとのバケットに振り分け、バケット単位で `DnoteAggregateTarget` を適用して時系列点列を生成する。`dnote-trend-graph-view.vue` がスパークライン（折れ線/棒）として描画する。サーバー API は使用しない。

```mermaid
classDiagram
    class DnoteTrendAggregator {
        -DnotePredicate dnote_predicate
        -DnoteAggregateTarget dnote_aggregate_target
        -DnoteTrendGranularity granularity
        +aggregate_trend(abort_controller, kyous, find_kyou_query, kyou_is_loaded) Promise~Array~DnoteTrendPoint~~
    }

    class DnoteTrendPoint {
        <<interface>>
        +string bucket_key
        +string label
        +number value
        +boolean has_value
        +string value_string
        +Array~Kyou~ match_kyous
    }

    class DnoteTrendGranularity {
        <<type>>
        'day' | 'week' | 'month'
    }

    class DnoteTrendChartType {
        <<type>>
        'line' | 'bar'
    }

    DnoteTrendAggregator --> DnotePredicate : フィルタリング
    DnoteTrendAggregator --> DnoteAggregateTarget : バケット単位で集計
    DnoteTrendAggregator --> DnoteTrendPoint : 生成
    DnoteTrendAggregator ..> DnoteTrendGranularity : 粒度指定
```

### Dnote 相関グラフ集計（DnoteCorrelationAggregator）

集計項目・集計リスト・トレンドグラフに並ぶ第4の集計要素「相関グラフ」の集計クラス
（`src/client/classes/dnote/dnote-correlation-aggregator.ts`）。指標（2〜10個）ごとに
`DnoteTrendAggregator` と同じ時系列集計を回し、全指標の総当たりで相関行列を作る。
統計量そのもの（相関係数・p値・95%信頼区間）は
`src/client/classes/dnote/dnote-correlation/correlation-statistics.ts` の純粋関数が持ち、
Kyou にも Vue にも依存しない。`dnote-correlation-graph-view.vue` がヒートマップと散布図として描画する。
トレンドグラフと同じくサーバー API は使用しない。

粒度と時間ずれ（lag）は全指標で共通。lag はバケットの添字差で表すため、
日・週・月のどの粒度でも「行の指標が lag だけ先」という同じ意味になる。
記録が1件も無いバケットの0は観測値ではないので、相関には混ぜない。
ただし指標が `missing_as_zero` を選んでいれば（件数・合計の集計対象のみ）、今日までのバケットに限って 0 の観測として残す。
購入や打刻のような疎なイベントを「あった日」と「無かった日」で比べるための例外的な設定で、デフォルトの除外だと「あった日どうし」しか比べられない。
`timeis_span_policy` は日をまたぐ TimeIs の計上先（分割／開始日／終了日）で、`DnoteTrendAggregator` のオプションとして渡す。
時刻平均（開始時刻・終了時刻）は `dnote-trend/time-of-day-deviation.ts` が系列全体の平均時刻からのずれに直すので、0 時をまたいでも値が跳ばない。

```mermaid
classDiagram
    class DnoteCorrelationAggregator {
        -DnoteCorrelationGraphQuery query
        +aggregate(abort_controller, kyous, find_kyou_query, kyou_is_loaded) Promise~DnoteCorrelationResult~
    }

    class DnoteCorrelationGraphQuery {
        +string id
        +string title
        +DnoteTrendGranularity granularity
        +DnoteCorrelationMethod method
        +number lag
        +Array~DnoteCorrelationMetric~ metrics
    }

    class DnoteCorrelationMetric {
        +string id
        +string title
        +DnotePredicate predicate
        +DnoteAggregateTarget aggregate_target
        +boolean missing_as_zero
        +DnoteTimeIsSpanPolicy timeis_span_policy
    }

    class DnoteCorrelationCell {
        <<interface>>
        +string row_metric_id
        +string column_metric_id
        +number coefficient
        +number p_value
        +number confidence_low
        +number confidence_high
        +number sample_size
        +Array~DnoteCorrelationPairPoint~ points
    }

    class DnoteCorrelationPairPoint {
        <<interface>>
        +string row_bucket_key
        +string column_bucket_key
        +number x
        +number y
        +Array~Kyou~ row_match_kyous
        +Array~Kyou~ column_match_kyous
    }

    class DnoteCorrelationResult {
        <<interface>>
        +DnoteCorrelationGraphQuery query
        +Map~string, Array~DnoteTrendPoint~~ series
        +Array~Array~DnoteCorrelationCell~~ cells
    }

    class DnoteCorrelationMethod {
        <<type>>
        'pearson' | 'spearman'
    }

    class correlation_statistics {
        <<module>>
        +pearson_correlation(xs, ys) number
        +correlation_statistics(xs, ys, method) DnoteCorrelationCell
    }

    DnoteCorrelationAggregator --> DnoteCorrelationGraphQuery : 設定
    DnoteCorrelationAggregator --> DnoteTrendAggregator : 指標ごとに時系列集計
    DnoteCorrelationAggregator --> DnoteCorrelationResult : 生成
    DnoteCorrelationGraphQuery *-- DnoteCorrelationMetric : 2〜10個
    DnoteCorrelationMetric --> DnotePredicate : フィルタリング
    DnoteCorrelationMetric --> DnoteAggregateTarget : 集計
    DnoteCorrelationResult *-- DnoteCorrelationCell : 指標数の二乗
    DnoteCorrelationCell *-- DnoteCorrelationPairPoint : 散布図の点
    DnoteCorrelationCell ..> correlation_statistics : 統計量を委譲
    DnoteCorrelationGraphQuery ..> DnoteCorrelationMethod : 手法指定
```

### Dnote 述語の全実装クラス

`src/client/classes/dnote/dnote-predicate/`（33クラス）と
`src/client/classes/dnote/dnote-predicate/target-kyou-predicate/`（5クラス）の計38クラス。

| カテゴリ | 実装クラス |
|---------|-----------|
| 論理演算 | AndPredicate, OrPredicate, NotPredicate |
| Kmemo | KmemoContentContainsPredicate, KmemoContentEqualPredicate |
| KC | KCTitleContainsPredicate, KCTitleEqualPredicate |
| Lantana | LantanaMoodEqualPredicate, LantanaMoodGreaterThanPredicate, LantanaMoodLessThanPredicate |
| Mi | MiTitleContainsPredicate, MiTitleEqualPredicate |
| Nlog | NlogAmountGreaterThanPredicate, NlogAmountLessThanPredicate, NlogShopContainsPredicate, NlogShopEqualPredicate, NlogTitleContainsPredicate, NlogTitleEqualPredicate |
| TimeIs | TimeIsTitleContainsPredicate, TimeIsTitleEqualPredicate |
| Text | TextContentContainsPredicate, TextContentEqualPredicate |
| GitCommitLog | GitCommitLogCodeAdditionGreaterThanPredicate, GitCommitLogCodeAdditionLessThanPredicate, GitCommitLogCodeDeletionGreaterThanPredicate, GitCommitLogCodeDeletionLessThanPredicate, GitCommitLogCodeGreaterThanPredicate, GitCommitLogCodeLessThanPredicate |
| 時刻 | RelatedTimeAfterPredicate, RelatedTimeBeforePredicate, RelatedTimeWeekPredicate |
| タグ | TagEqualPredicate |
| データ型 | DataTypePrefixPredicate |
| 対象Kyou | EqualDataTypeTargetKyouPredicate, EqualIdTargetKyouPredicate, EqualTagsAndTargetKyouPredicate, EqualTagsOrTargetKyouPredicate, EqualTitleTargetKyouPredicate |

> 「含む/含まない」の対ではなく、**Contains（部分一致）/ Equal（完全一致）** および
> **GreaterThan / LessThan（数値比較）** の対で構成されている点に注意。否定は `NotPredicate` で表現する。
