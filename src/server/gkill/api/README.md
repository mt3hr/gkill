# api - HTTP API 層

## 概要

HTTP API の共通基盤とハンドラ層。エンドポイントは `/api/` パス配下に配置され、メソッドは POST（ブックマークレットの導入ページだけ GET）。
コンパイル済み Vue 3 SPA を `//go:embed` ディレクティブでバイナリに埋め込み、ルート `/` で配信する。
ハンドラの実装は `gkill_server_api/` サブパッケージに集約されている。

## ディレクトリ構造

```
api/
├── embed.go                     # //go:embed ディレクティブ（Vue SPA 配信）
├── find_filter.go               # 検索フィルタロジック
├── find_filter_helpers.go       # 検索フィルタヘルパー
├── find_filter_position.go      # 位置情報の点を検索条件で絞る（地図・共有・HTML 出力）
├── find_filter_playing_timeis.go # 期間の前から続く打刻を、共有・HTML 出力で付けてよいかの判定
├── share_find_query.go          # 共有の条件を保存する前の書き換え（Not の中の「全部」を外す）
├── find_kyou_context.go         # Kyou 検索コンテキスト
├── tag_name_matcher.go          # タグ名の比較（名前の数によらない手間で判定する）
├── tag_collection_plan.go       # タグをいつ・どう読むかの判断
├── find_filter_data_types.go    # data_types で、検索する rep を減らす
├── find_kyous_stat.go           # 検索の処理ごとの所要時間のログ
├── kyou_sort.go                 # 記録の並べ替えと、意味検索の選び方
├── gkill_version_data.go        # バージョンデータ構造体
├── version.go                   # バージョン情報
├── *_test.go                    # 検索フィルタ・rep名絞り込みなどのテスト（23ファイル）
├── gkill_server_api/            # HTTP ハンドラ（264ファイル）
│   ├── gkill_server_api.go      # GkillServerAPI 構造体定義
│   ├── gkill_server_api_address.go # エンドポイントアドレス定義
│   ├── serve.go                 # gorilla/mux ルーター設定・ルート表 apiRoutes() の全108ルートを登録
│   ├── close.go                 # サーバ終了処理
│   ├── auth.go                  # 認証処理
│   ├── auth_context.go          # 認証コンテキスト
│   ├── auth_middleware.go       # 認証ミドルウェア
│   ├── filter_local_only.go     # ローカル限定フィルタ
│   ├── utils.go                 # ユーティリティ関数
│   ├── web_push.go              # Web Push 通知
│   ├── gkill_server_api_access_log.go # アクセスログ
│   ├── gkill_server_api_rate_limit.go # レートリミット
│   └── handle_*.go              # 各エンドポイントのハンドラ（145ファイル。うちテスト33）
├── find/                        # 検索クエリ型定義
├── find_word/                   # ワード検索の Go 側判定（本体とプラグイン SDK が共用。標準ライブラリのみ）
├── gkill_plugin/                # プラグイン通信プロトコル型
├── gpslogs/                     # GPS ログパーサ
├── kftl/                        # KFTL パーサ → kftl/README.md 参照
├── message/                     # エラー/メッセージコード
├── req_res/                     # Request/Response 構造体 → req_res/README.md 参照
├── safefetch/                   # SSRF 対策付き HTTP 取得ヘルパ
├── testdata/                    # テスト用のデータ（並び順の表。画面側のテストと共用）
├── semantic_search/             # 意味検索（対象の文の取り出し・近い記録への絞り込み・ベクトルの保存。ADR-0118）
└── embed/                       # ビルド生成物（.gitignore 対象）
```

## api/ ルートレベルファイル（38ファイル）

| ファイル | 役割 |
|---------|------|
| `embed.go` | `//go:embed embed` ディレクティブ。ビルド時にフロントエンドのビルド結果（`build/web/` を `embed/html/` へコピーしたもの）をバイナリに埋め込む |
| `find_filter.go` | Kyou の検索フィルタロジック。FindQuery に基づいたデータ絞り込み |
| `find_filter_helpers.go` | 検索フィルタのヘルパー関数群 |
| `find_filter_data_types.go` | MCP の data_types を1件も出しえない rep を検索の前に外す（`pruneMatchRepsByDataTypes`。ADR-0116） |
| `find_kyous_stat.go` | 検索の処理ごとの所要時間を1行で出す `SearchPhaseTimer`（合計が1秒以上で Info、未満は Debug） |
| `find_kyou_context.go` | Kyou 検索時のコンテキスト構造体 |
| `tag_name_matcher.go` | タグ名の比較（`tagNameMatcher`）。`strings.EqualFold` と同じ結果を、指定した名前の数によらない手間で出す |
| `tag_collection_plan.go` | 1回の検索でタグをいつ・どう読むかの判断（`planTagCollection`。ADR-0138） |
| `kyou_sort.go` | 記録の並べ替え（`SortKyous`）と、意味検索の選び方（`SearchBySemantic`。Web と MCP の両方が使う。ADR-0120・0121） |
| `gkill_version_data.go` | バージョンデータ構造体定義 |
| `version.go` | ビルド時に埋め込まれるバージョン情報 |
| `*_test.go`（23ファイル） | 検索フィルタ（タグ・位置・Mi・TimeIs・ソート等）・rep名絞り込み・rep選択キャッシュ・rep種別網羅・data_types で検索する rep を絞り込むこと・処理ごとの所要時間・サンプルデータのテスト |

## サブディレクトリ

### `gkill_server_api/`（264ファイル）— HTTP ハンドラ

詳細は [gkill_server_api/README.md](gkill_server_api/README.md) を参照。

`GkillServerAPI` 構造体に全ハンドラメソッドを集約。gorilla/mux で全111エンドポイントを登録する。
handle_*.go は145ファイル（実装112 + テスト33）で、1ハンドラ1ファイルとして分割されている。
ビジネスロジックは `usecase/` 層に委譲し、ハンドラは HTTP リクエスト/レスポンスの変換に専念する。

### `find/`（16ファイル）— 検索クエリ型定義

詳細は [find/README.md](find/README.md) を参照。

| ファイル | 説明 |
|---------|------|
| `find_query.go` | `FindQuery` 構造体 — 検索条件（54フィールド: キーワード、日付範囲、タグ、データ型等。値がnullなら未使用）と、検索語の正規化 `WithNormalizedWords` |
| `find_query_combination.go` | 条件の組み合わせ（`And` / `Or` / `Not`）の検査と、中の条件をたどる関数（ADR-0134） |
| `find_query_legacy_json.go` | 旧形式（`use_*` フラグ入り）JSON を新形式へ書き換える移行ウォーカー |
| `client_find_query_json.go` | `ParseClientFindQueryJSON` — 画面が保存した検索条件を読む（ADR-0119） |
| `period_of_time.go` | 時間帯フィルタの秒値正規化ヘルパー |
| `rep_types.go` | `KyouRepTypes` — `RepTypes` が受け付ける値の一覧 |
| `data_types.go` | `EntityDataTypeProjections` — エンティティ名 → 検索結果での data_type 名の対応表（定義はここだけ） |
| `mi_check_state.go` | Mi（タスク）のチェック状態 enum |
| `mi_sort_type.go` | Mi のソート順 enum |
| `kyou_sort_type.go` | 記録の並び順 enum（`sort_type`。ADR-0121） |
| `week_of_days.go` | 曜日フィルタ enum |
| `find_query_test.go` | JSON シリアライズ・デシリアライズテスト |
| `find_query_combination_test.go` | 条件の組み合わせのテスト |
| `find_query_legacy_json_test.go` | 旧形式 JSON 移行のテスト |
| `client_find_query_json_test.go` | 画面が保存した検索条件の読み取りのテスト |
| `period_of_time_test.go` | 時間帯フィルタの秒値正規化のテスト |

### `find_word/`（2ファイル）— ワード検索の Go 側判定

| ファイル | 説明 |
|---------|------|
| `match_words.go` | `MatchLoweredWords`（肯定語は「対象テキストに含む OR ID が語で始まる」。ID を見るのは7文字以上の語だけで、それより短い語は本文にしか当たらない（`MinIDPrefixMatchLength`。ADR-0114）。除外語は対象テキストだけ）/ `LowerWords` / `NormalizeWords`。SQL 側の `sqlite3impl.GenerateFindSQLCommon` と同じ規則で、本体（IDF / git / プラグイン型別アダプタ）とプラグイン SDK（`sdk.Query.MatchText`）が共用する。SDK が引き込めるよう標準ライブラリ以外に依存しない |
| `match_words_test.go` | 判定規則（AND/OR・除外語・ID 前方一致は7文字以上の語だけで6文字以下は当たらない・ID を見ない指定）、`IsIDPrefixMatchWord` が rune 数で数えること、正規化のテスト |

### `gkill_plugin/`（3ファイル）— プラグイン通信プロトコル型

| ファイル | 説明 |
|---------|------|
| `plugin_manifest.go` | `PluginManifest` 構造体 — manifest.json の型 |
| `plugin_manifest_test.go` | manifest 解釈のテスト（`emits_kyou` 未指定時のデフォルト値など） |
| `plugin_protocol.go` | `PluginRequest` / `PluginResponse` / `PluginKyou` — stdio 改行区切り JSON のメッセージ型 |

### `gpslogs/`（4ファイル）— GPS ログパーサ

| ファイル | 説明 |
|---------|------|
| `google_location_history_data.go` | Google Location History の JSON/GPX データ構造体 |
| `gpslogs_test.go` | GPS データパーステスト |
| `thin_gps_logs.go` | 地図の経路のために、近い点を省いて個数を上限以下にする（ADR-0433） |
| `thin_gps_logs_test.go` | 点を減らす処理のテスト |

### `message/`（14ファイル）— エラー/メッセージコード

詳細は [message/README.md](message/README.md) を参照。

| ファイル | 説明 |
|---------|------|
| `gkill_error.go` | `GkillError` 構造体 — API エラーレスポンス用。`EnsureNotEmpty`（失敗なのにエラーが空の応答を補う）もここ |
| `gkill_error_test.go` | `EnsureNotEmpty` のテスト |
| `gkill_message.go` | `GkillMessage` 構造体 — API メッセージレスポンス用 |
| `error_codes.go` | エラーコード定数（443定数、ERR000001〜ERR000484・欠番41。うち37は存在しないエンドポイントのコードを削除したもの。ADR-0709） |
| `message_codes.go` | メッセージコード定数（99定数、MSG000001〜MSG000106・欠番7） |
| `http_status.go` | エラーコード → HTTP ステータス対応表（`HTTPStatusOf` / `HTTPStatusForErrors`） |
| `http_status_test.go` | 全エラーコードが対応表に載っていることのソーススキャンテスト |
| `message_test.go` | コード形式テスト |
| `error_kind.go` | `KindOf(code)` — エラーコード → `error_kind`（誰の問題か。9種）。デフォルトは HTTP ステータスから決め、設定不備の 500 だけ `config` に上書き |
| `error_kind_test.go` | 全コードに kind が決まること、上書き表の実在、個別に決めた割り当てのテスト |
| `error_reason.go` | `ReasonOf(err)` — Go の error → `reason`（何が起きたか。14種）。SQLite 結果コード・context・OS・net の分類と、Cause 無しでコードから決まる理由 |
| `error_reason_test.go` | 分類の表駆動テスト（実際の SQLite エラーを発生させて確かめる）、コードからのデフォルト、値の一覧 |
| `redact.go` | `RedactEnvironmentSpecific` — 応答へ載る自由文からホームのユーザー名・メールアドレスを伏せる（ADR-0707） |
| `redact_test.go` | 伏せ方の表駆動テスト（形は残す・二重適用しない） |

### `kftl/`（34ファイル）— KFTL パーサ

詳細は [kftl/README.md](kftl/README.md) を参照。

### `req_res/`（230ファイル）— Request/Response 構造体

詳細は [req_res/README.md](req_res/README.md) を参照。

### `safefetch/`（2ファイル）— SSRF 対策付き HTTP 取得

| ファイル | 説明 |
|---------|------|
| `safefetch.go` | `GetCapped`（scheme 検査・接続先 IP 検証・サイズ上限）、`LooksLikeSupportedImage` / `CheckImageDimensions`。利用者入力由来の URL 取得はここを通す |
| `safefetch_test.go` | SSRF 防御・サイズ上限・画像判定のテスト |

### `semantic_search/`（20ファイル）— 意味検索

| ファイル | 説明 |
|---------|------|
| `semantic_search.go` | 残った記録を近さが下限以上のものへ絞る処理（呼ぶのは `api/kyou_sort.go` の `SearchBySemantic`。ADR-0120）、`PendingTexts` / `AddVectors`（作成コマンド用の API の中身）、使わないときにメモリを解放する処理 |
| `record_texts.go` | 記録ごとの対象の文（型ごとの欄・付随テキスト・リポストの元）。ベクトルのキーは文のハッシュ |
| `matched_text.go` | 一致した欄と文を、返す記録の分だけ読む（MCP の `semantic_matched_*`） |
| `similar.go` | 起点の記録に似た記録を探すときの比べ方（作成済みのベクトルどうしを比べ、モデルは読み込まない）、標準の下限、探せるデータがあるかの判定（ADR-0126） |
| `related.go` | 1つの記録と関わりのある記録（意味・時間・場所・同じタグ・参照を分けて返す。ADR-0127） |
| `vector_math.go` | int8 のベクトルどうしの近さの計算と、並行に計算する数 |
| `files.go` / `file_index.go` | ファイルの中身を調べた結果の受け取りと保存（`files.bin`。ADR-0125）と、プラグインの本文を調べた結果（`plugin_contents.bin`。ADR-0133） |
| `image_model.go` | 画像を探す2つめのモデルの起動と、使い終わったときの停止（ADR-0123） |
| `enabled.go` | 意味検索を使う設定かの判定（ADR-0122） |
| `cache_status.go` | 「意味検索の状態」に出す値（モデル・作った数・残り・大きさ） |
| `runs.go` | いま動いているデータ作成の一覧（メモリーだけ）。報告が来ているか・止めるように頼まれたか・二重に始めないか（ADR-0137） |
| `shared_model.go` | モデルを使うときに読み込み、10 分使わなければ解放する |
| `report.go` | 検索1回ぶんの報告（状態・未作成の記録の数・記録ごとの近さ・モデルを使えなかったか）を context で応答まで渡す |
| `vector_store.go` | `caches/semantic_cache/{user_id}/vectors.bin` の読み書き（追記・不要なデータの削除・破損したときの作り直し） |
| `*_test.go`（6ファイル） | テスト。`semantic_scale_bench_test.go` は件数を変えて時間を測るベンチ |

モデルの計算は [`gkill/semantic/`](../semantic/)、モデルの場所は `gkill/external_tools`。設計は [ADR-0118](../../../../documents/adr/0118-semantic-search-runs-in-process.md)。

## 全エンドポイント一覧（111エンドポイント）

全エンドポイントは `/api/` 配下に配置（POST 中心、一部 GET）。定義元は `gkill_server_api/gkill_server_api_address.go` のルート表 `apiRoutes()` で、`serve.go` の `registerAPIRoutes` が gorilla/mux へそのまま登録する（テストハーネスも同じ表を使う。ADR-0709）。Service Worker（`/serviceWorker.js`、GET）だけは API ではなく、`router.PathPrefix` で別途配信している。

### 認証系（6エンドポイント）

| エンドポイント | 説明 |
|---------------|------|
| `Login` | ログイン（user_id + password_sha256 → session_id） |
| `Logout` | ログアウト |
| `ResetPassword` | パスワードリセット |
| `SetNewPassword` | 新パスワード設定 |
| `AddAccount` | アカウント追加 |
| `LocalAutoLogin` | 同じ PC のブラウザでログイン画面を開いたときの自動ログイン（ADR-0715） |

### データ追加系（12エンドポイント）

| エンドポイント | データ型 |
|---------------|---------|
| `AddTag` | Tag |
| `AddText` | Text |
| `AddNotification` | Notification |
| `AddKmemo` | Kmemo（テキストメモ） |
| `AddKC` | KC（数値記録） |
| `AddURLog` | URLog（ブックマーク） |
| `AddNlog` | Nlog（支出記録） |
| `AddTimeis` | TimeIs（タイムスタンプ） |
| `AddMi` | Mi（タスク） |
| `AddLantana` | Lantana（気分値） |
| `AddRekyou` | ReKyou（リポスト） |
| `AddMiReKyou` | MiReKyou（既存記録のタスク化。タイトルを持たず target_id で元の Kyou を指す） |

### データ更新系（15エンドポイント）

| エンドポイント | データ型 |
|---------------|---------|
| `UpdateTag` | Tag |
| `UpdateText` | Text |
| `UpdateNotification` | Notification |
| `UpdateKmemo` | Kmemo |
| `UpdateKC` | KC |
| `UpdateURLog` | URLog |
| `UpdateNlog` | Nlog |
| `UpdateTimeis` | TimeIs |
| `UpdateLantana` | Lantana |
| `UpdateIDFKyou` | IDFKyou（ファイル） |
| `UpdateMi` | Mi |
| `UpdateRekyou` | ReKyou |
| `UpdateMiReKyou` | MiReKyou |
| `UpdateAccountStatus` | アカウントステータス |
| `UpdateAccountPasswordlessLocalLogin` | アカウントの「同じ PC ならパスワード不要」のフラグ（ADR-0715） |

### データ取得系（16エンドポイント）

| エンドポイント | 説明 |
|---------------|------|
| `GetKyous` | Kyou 一覧取得（検索クエリ付き） |
| `GetKyou` | 単一 Kyou 取得 |
| `GetKmemo` | Kmemo 取得 |
| `GetKC` | KC 取得 |
| `GetURLog` | URLog 取得 |
| `GetNlog` | Nlog 取得 |
| `GetTimeis` | TimeIs 取得 |
| `GetMi` | Mi 取得 |
| `GetLantana` | Lantana 取得 |
| `GetRekyou` | ReKyou 取得 |
| `GetMiReKyou` | MiReKyou 取得 |
| `GetGitCommitLog` | Git コミットログ取得 |
| `GetIDFKyou` | IDFKyou 取得 |
| `GetGPSLog` | GPS ログ取得 |
| `GetUpdatedDatasByTime` | 時刻指定で更新データ取得 |
| `GetRelatedKyous` | 1つの記録と関わりのある記録を、関わり方（意味・時間・場所・同じタグ・参照）ごとに分けて取得（MCP が使う。ADR-0127） |

### メタ情報取得系（11エンドポイント）

| エンドポイント | 説明 |
|---------------|------|
| `GetMiBoardList` | Mi ボード一覧 |
| `GetAllTagNames` | 全タグ名一覧 |
| `GetAllRepNames` | 全リポジトリ名一覧 |
| `GetTagsByTargetID` | 対象 ID に紐づくタグ一覧 |
| `GetTagHistoriesByTagID` | タグの変更履歴 |
| `GetTextsByTargetID` | 対象 ID に紐づくテキスト一覧 |
| `GetTextHistoriesByTextID` | テキストの変更履歴 |
| `GetNotificationsByTargetID` | 対象 ID に紐づく通知一覧 |
| `GetNotificationHistoriesByNotificationID` | 通知の変更履歴 |
| `GetReKyousByTargetID` | 対象 ID を参照している ReKyou 一覧（Kyou 連鎖削除の逆引きに使う） |
| `GetMiReKyousByTargetID` | 対象 ID を参照している MiReKyou 一覧（同上） |

### 設定系（8エンドポイント）

| エンドポイント | 説明 |
|---------------|------|
| `GetApplicationConfig` | アプリケーション設定取得 |
| `UpdateApplicationConfig` | アプリケーション設定更新 |
| `GetServerConfigs` | サーバ設定取得 |
| `UpdateServerConfigs` | サーバ設定更新 |
| `UpdateUserReps` | ユーザリポジトリ更新 |
| `GetRepositories` | リポジトリ一覧取得 |
| `ReloadRepositories` | リポジトリ再読み込み |
| `UpdateCache` | キャッシュ更新 |

### 意味検索系（5エンドポイント）

| エンドポイント | 説明 |
|---------------|------|
| `GetSemanticPendingTexts` | 意味検索用のデータが未作成の文の一覧（CLI の `generate_semantic_cache` 専用。ADR-0118） |
| `AddSemanticVectors` | 計算したベクトルの登録（同上） |
| `GetSemanticPendingFiles` | 意味検索のために中身を調べる必要のあるファイルの一覧（同上。ADR-0125） |
| `AddSemanticFiles` | ファイルの中身を調べた結果の登録（同上） |
| `GetSemanticStatus` | 意味検索の状態（モデル・作ったデータの数・残り・失敗したファイル） |
| `StartSemanticCache` / `StopSemanticCache` | ログイン中の利用者の分のデータ作成を、画面から始める・止める（ADR-0137） |
| `ReportSemanticCacheRun` | 作成中のプロセスからの「動いている」の報告（CLI の `generate_semantic_cache` 専用。ADR-0137） |

### ファイル操作系（6エンドポイント）

| エンドポイント | 説明 |
|---------------|------|
| `UploadFiles` | ファイルアップロード |
| `UploadGPSLogFiles` | GPS ログファイルアップロード |
| `OpenDirectory` | ディレクトリを OS で開く |
| `OpenFile` | ファイルを OS で開く |
| `BrowseZipContents` | IDFKyou の ZIP ファイル内容閲覧（展開・キャッシュ・パストラバーサル防止） |
| `GetIDFKyouByRelativePath` | 基準 IDFKyou からの相対パスで同一 Rep 内のファイル記録を解決（Markdown 内相対リンク用） |

### 共有系（5エンドポイント）

| エンドポイント | 説明 |
|---------------|------|
| `GetShareKyouListInfos` | 共有リスト情報取得 |
| `AddShareKyouListInfo` | 共有リスト情報追加 |
| `UpdateShareKyouListInfo` | 共有リスト情報更新 |
| `DeleteShareKyouListInfos` | 共有リスト情報削除 |
| `GetSharedKyous` | 共有 Kyou 取得 |

### プラグイン系（4エンドポイント）

| エンドポイント | 説明 |
|---------------|------|
| `GetPluginList` | インストール済みプラグイン一覧取得（名前・バージョン・説明・rep_name・is_alive） |
| `GetPluginContentHTML` | プラグイン Kyou のコンテンツ HTML 取得 |
| `GetPluginConfigHTML` | プラグイン設定画面 HTML 取得 |
| `PostPluginConfig` | プラグイン設定フォームのデータ保存 |

### スキル系（6エンドポイント）

`$GKILL_HOME/skills/<user_id>/<name>/` に置く利用者ごとのスキル（ADR-0634）。ファイルなので rep は要らず `wrapAuth`。`UploadSkill` だけ `wrapNoAuth` + `bodyUpload`（アップロードの枠）で登録し、ハンドラ内でセッションを検証する。失敗は `skill_errors.go` で dao/skills の判定用のエラーを 4xx / 500 のコードへ変換する。

| エンドポイント | 説明 |
|---------------|------|
| `GetSkillList` | スキル一覧（名前・説明・更新時刻・ファイル数・読み込めない理由） |
| `GetSkill` | 1つのスキルの中身（`path` 省略で SKILL.md 全文とファイル一覧、指定でそのファイル。テキストは `content`、バイナリは `content_base64`、`max_bytes` 超えは省く） |
| `DownloadSkill` | zip を base64 で返す |
| `UploadSkill` | zip で丸ごと置き換え（新規なら作成）。`dry_run` なら書かずに追加・削除・変更・無視の計画だけ返す。画面のアップロード |
| `WriteSkillFile` | ファイル1つの書き込み（`revision` で上書きを守る）。MCP 専用（画面は `UploadSkill` の丸ごと置き換えだけ） |
| `DeleteSkill` | ファイル1つ（`path` + `revision`）またはスキル丸ごとの削除。SKILL.md 単独は消せない |

### 連鎖削除・HTML 出力（3エンドポイント）

| エンドポイント | 説明 |
|---------------|------|
| `GetDeleteKyouCascadeTargets` | 記録を削除すると一緒に消えるもの（タグ・テキスト・通知・リポスト・リポストタスク）の一覧。何も書かない（ADR-0721） |
| `DeleteKyouCascade` | 記録1件を、付いているものと参照しているものごと削除（ADR-0636） |
| `ExportKyouHTML` | ライフログビュー・タスクの画面を1枚の HTML にして返す |

### 通知・TLS・トランザクション・その他（11エンドポイント）

| エンドポイント | 説明 |
|---------------|------|
| `GetGkillNotificationPublicKey` | Web Push 通知公開鍵取得 |
| `RegisterGkillNotification` | Web Push 通知登録 |
| `GenerateTLSFile` | TLS 証明書ファイル生成 |
| `CommitTx` | トランザクションコミット |
| `DiscardTX` | トランザクション破棄 |
| `URLogBookmarkletAddress` | ブックマークレットから送られたページをブックマークとして保存 |
| `URLogBookmarkletPage` | URLog ブックマークレット導入ページ配信（GET） |
| `SubmitKFTLText` | KFTL テキスト送信・実行 |
| `ParseKFTLText` | KFTL テキストの解析だけ（書かない）。誤りのある行・付くタグ（記録ごとの組 `tag_groups` も）・ボード名・件数を返す。Web のメモ帳のピンク表示と未知タグ・ボード名の確認が使う |
| `GetKyousMCP` | MCP 用 Kyou 取得 |
| `GetRepInfosMCP` | MCP 用 rep 一覧取得（Kyou を供給する rep の rep_name と rep_type、rep_types に指定できる値の一覧。ファイルパスは返さない） |

## 開発ガイドライン

### ハンドラの追加方法

1. `req_res/` に Request/Response 構造体を追加
2. `gkill_server_api/handle_xxx.go` にハンドラメソッドを実装（1ハンドラ1ファイル。doc コメントは「1行説明 / 空行 / `POST /api/xxx（wrapXxx）` / req_res 型」）
3. ビジネスロジックは `usecase/` 層に実装し、ハンドラから呼び出す
4. `gkill_server_api/gkill_server_api_address.go` のルート表 `apiRoutes()` に1行足す（パス・メソッド・認証区分・無認証ならボディ上限・ハンドラ）。`serve.go` に `HandleFunc` を直に書かない
5. `api_routes_test.go` の golden（認証区分の固定）にも1行足す。Web クライアントから呼び出すなら `gkill-api.ts` に `xxx_address` / `xxx_method` とメソッドを足す（`gkill-api.test.ts` が表と比較する）

### 命名規則

- ハンドラメソッド: `HandleXxx(w, r)` パターン
- ルート表の行: `{Path: "/api/xxx", Method: "POST", Auth: authXxx, Body: bodyXxx, Handler: g.HandleXxx},`（1行で書く。verify_docs と TS のテストが正規表現で読む）
- 全ハンドラは `GkillServerAPI` 構造体のメソッドとして実装
