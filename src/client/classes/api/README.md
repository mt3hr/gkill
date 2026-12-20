# api - GkillAPI クライアント

## 概要

gkill サーバの全 HTTP API を呼び出す TypeScript クライアント層。
`GkillAPI` シングルトンクラス（約180KB・約3,600行）が全エンドポイントのラッパーメソッドを提供する。
サーバ側の対応実装: `src/server/gkill/api/`

## ディレクトリ構造

```
api/
├── gkill-api.ts                          # メイン API クラス（シングルトン、~180KB）
├── gkill-api-request.ts                  # 基底リクエスト型
├── gkill-api-response.ts                 # 基底レスポンス型
├── gkill-error.ts                        # エラー型
├── gkill-message.ts                      # メッセージ型
├── hydrate.ts                            # 生JSON→クラスインスタンスの詰め替え
├── drop-type-foldable-struct.ts          # ドロップ型折りたたみ構造体
├── file-data.ts                          # ファイルデータ型
├── generate-get-playing-timeis-kyous-query.ts  # Playing TimeIs クエリ生成
├── yield-to-main.ts                      # 大きな応答の詰め替え中にメインスレッドへ制御を返す
├── find_query/                           # 検索クエリ型
├── message/                              # エラー/メッセージ型
└── req_res/                              # 全 Request/Response 型
```

## ルートファイル（10ファイル）

| ファイル | 役割 |
|---------|------|
| `gkill-api.ts` | **GkillAPI シングルトン**。全エンドポイントの呼び出しメソッドを集約（~180KB） |
| `gkill-api-request.ts` | 基底リクエスト型（session_id 等の共通フィールド） |
| `gkill-api-response.ts` | 基底レスポンス型（errors, messages 等の共通フィールド） |
| `gkill-error.ts` | `GkillError` 型定義 |
| `gkill-message.ts` | `GkillMessage` 型定義 |
| `hydrate.ts` | `hydrate()` / `hydrate_all()` — API から返る生 JSON をクラスインスタンスへ詰め替えるヘルパー |
| `drop-type-foldable-struct.ts` | ドラッグ&ドロップ時のデータ型折りたたみ構造体 |
| `file-data.ts` | `FileData` 型（アップロードファイル情報） |
| `generate-get-playing-timeis-kyous-query.ts` | 稼働中 TimeIs の Kyou 取得クエリ生成ユーティリティ（実体は `find_query/generate-playing-timeis-query.ts` へ委譲） |
| `yield-to-main.ts` | 大きな応答の詰め替え中にメインスレッドへ制御を返す（数十万件応答の描画ブロック対策） |

## サブディレクトリ

### `find_query/`（7ファイル）— 検索クエリ型

サーバ側 `api/find/` と対応。

| ファイル | 説明 |
|---------|------|
| `find-kyou-query.ts` | `FindKyouQuery` — 検索条件（キーワード、日付範囲、タグ等） |
| `generate-playing-timeis-query.ts` | `generate_playing_timeis_query()` — playing検索クエリの共通の生成処理（カスタム検索条件の適用と未設定時のデフォルト動作。GkillAPI 非依存の純関数） |
| `mi-check-state.ts` | Mi チェック状態 enum |
| `mi-sort-type.ts` | Mi ソート順 enum |
| `kyou-sort-type.ts` | 記録の並び順 enum（画面で選べる4つ）と、次の並び順・実際に使う並び順を決める関数、並び順を条件に合わせて決める `normalize_result_options()`（ADR-0128）、並び順と意味検索の絞り方を引き継ぐ `inherit_result_options()`（ADR-0121） |
| `week-of-days.ts` | 曜日フィルタ enum |
| `collect-inited-tag-names.ts` | `collect_inited_tag_names()` — タグツリーから「初期チェックあり」のタグ名を集める（フォルダは除く。フォルダ名は実在するタグではなく、混ぜると AND 検索が必ず0件になる）。デフォルトクエリの生成と TimeIs タグツリーの null フォールバックが共用 |
| `normalize-legacy-find-kyou-query-json.ts` | 旧形式（`use_*` フラグ入り）の `FindKyouQuery` JSON を null 判定の新形式へ正規化。localStorage の保存クエリと Service Worker に残った古い `application_config` 応答はクライアント側にしか無いので、parse 境界で必ず通す。Go の `find_query_legacy_json.go`・MCP の `constants.go` と3実装で揃える（gkill-find-query スキル） |

### `message/`（3ファイル）— エラー/メッセージ型

| ファイル | 説明 |
|---------|------|
| `gkill_error.ts` | エラーコード定義 |
| `gkill_message.ts` | メッセージコード定義 |
| `error-hints.ts` | サーバの `error_kind` / `reason`（プログラム用の識別文字列）→ ヒント文（何をすれば直るか）の i18n キー。reason 優先。語彙は Go 側 `error_kind.go` / `error_reason.go` が定義元 |

### `req_res/`（196ファイル）— Request/Response 型

サーバ側 `api/req_res/` と1対1で対応する TypeScript 型定義。
各エンドポイントに `*-request.ts` + `*-response.ts` のペアが存在。

#### 認証系

- `login-request.ts` / `login-response.ts`
- `logout-request.ts` / `logout-response.ts`
- `reset-password-request.ts` / `reset-password-response.ts`
- `set-new-password-request.ts` / `set-new-password-response.ts`
- `add-account-request.ts` / `add-account-response.ts`

#### データ追加系（add-*）

- `add-kc-request.ts` / `add-kc-response.ts`
- `add-kmemo-request.ts` / `add-kmemo-response.ts`
- `add-lantana-request.ts` / `add-lantana-response.ts`
- `add-mi-request.ts` / `add-mi-response.ts`
- `add-nlog-request.ts` / `add-nlog-response.ts`
- `add-notification-request.ts` / `add-notification-response.ts`
- `add-re-kyou-request.ts` / `add-re-kyou-response.ts`
- `add-share-kyou-list-infos-request.ts` / `add-share-kyou-list-info-response.ts`
- `add-tag-request.ts` / `add-tag-response.ts`
- `add-text-request.ts` / `add-text-response.ts`
- `add-timeis-request.ts` / `add-timeis-response.ts`
- `add-ur-log-request.ts` / `add-ur-log-response.ts`

#### データ更新系（update-*）

- `update-idf-kyou-request.ts` / `update-idf-kyou-response.ts`
- `update-kc-request.ts` / `update-kc-response.ts`
- `update-kmemo-request.ts` / `update-kmemo-response.ts`
- `update-lantana-request.ts` / `update-lantana-response.ts`
- `update-mi-request.ts` / `update-mi-response.ts`
- `update-nlog-request.ts` / `update-nlog-response.ts`
- `update-notification-request.ts` / `update-notification-response.ts`
- `update-re-kyou-request.ts` / `update-re-kyou-response.ts`
- `update-tag-request.ts` / `update-tag-response.ts`
- `update-text-request.ts` / `update-text-response.ts`
- `update-timeis-request.ts` / `update-timeis-response.ts`
- `update-ur-log-request.ts` / `update-ur-log-response.ts`
- `update-account-status-request.ts` / `update-account-status-response.ts`
- `update-application-config-request.ts` / `update-application-config-response.ts`
- `update-server-configs-request.ts` / `update-server-configs-response.ts`
- `update-share-kyou-list-info-request.ts` / `update-share-kyou-list-info-response.ts`
- `update-user-reps-request.ts` / `update-user-reps-response.ts`

#### データ取得系（get-*）

- `get-kyou-request.ts` / `get-kyou-response.ts`
- `get-kyous-request.ts` / `get-kyous-response.ts`
- `get-kc-request.ts` / `get-kc-response.ts`
- `get-kmemo-request.ts` / `get-kmemo-response.ts`
- `get-lantana-request.ts` / `get-lantana-response.ts`
- `get-mi-request.ts` / `get-mi-response.ts`
- `get-nlog-request.ts` / `get-nlog-response.ts`
- `get-re-kyou-request.ts` / `get-re-kyou-response.ts`
- `get-timeis-request.ts` / `get-timeis-response.ts`
- `get-ur-log-request.ts` / `get-ur-log-response.ts`
- `get-idf-kyou-request.ts` / `get-idf-kyou-response.ts`
- `get-git-commit-log-request.ts` / `get-git-commit-log-response.ts`
- `get-gps-log-request.ts` / `get-gps-log-response.ts`
- `get-mi-board-request.ts` / `get-mi-board-response.ts`
- `get-all-tag-names-request.ts` / `get-all-tag-names-response.ts`
- `get-all-rep-names-request.ts` / `get-all-rep-names-response.ts`
- `get-tags-by-target-id-request.ts` / `get-tags-by-target-id-response.ts`
- `get-tag-history-by-tag-id-request.ts` / `get-tag-history-by-tag-id-response.ts`
- `get-texts-by-target-id-request.ts` / `get-texts-by-target-id-response.ts`
- `get-text-history-by-text-id-request.ts` / `get-text-history-by-text-id-response.ts`
- `get-notifications-by-target-id-request.ts` / `get-notifications-by-target-id-response.ts`
- `get-notification-history-by-notification-id-request.ts` / `get-notification-history-by-notification-id-response.ts`
- `get-application-config-request.ts` / `get-application-config-response.ts`
- `get-server-configs-request.ts` / `get-server-configs-response.ts`
- `get-repositories-request.ts` / `get-repositories-response.ts`
- `get-shared-kyous-request.ts` / `get-shared-kyous-response.ts`
- `get-share-kyou-list-infos-request.ts` / `get-share-kyou-list-infos-response.ts`
- `get-gkill-notification-public-key-request.ts` / `get-gkill-notification-public-key-response.ts`
- `get-updated-datas-by-time-request.ts` / `get-updated-datas-by-time-response.ts`

#### その他操作系

- `commit-tx-request.ts` / `commit-tx-response.ts`
- `discard-tx-request.ts` / `discard-tx-response.ts`
- `submit-kftl-text-request.ts` / `submit-kftl-text-response.ts`（メモ帳の送信。解釈と書き込みはサーバ。ADR-0507）
- `parse-kftl-text-request.ts` / `parse-kftl-text-response.ts`（メモ帳の解析だけ。誤りのある行・付くタグ・ボード名）
- `delete-share-kyou-list-infos-request.ts` / `delete-share-kyou-list-infos-response.ts`
- `generate-tls-file-request.ts` / `generate-tls-file-response.ts`
- `open-directory-request.ts` / `open-directory-response.ts`
- `open-file-request.ts` / `open-file-response.ts`
- `register-gkill-notification-request.ts` / `register-gkill-notification-response.ts`
- `reload-repositories-request.ts` / `reload-repositories-response.ts`
- `upload-files-request.ts` / `upload-files-response.ts`
- `upload-gps-log-files-request.ts` / `upload-gps-log-files-response.ts`

#### スキル（ADR-0634）

- `get-skill-list-request.ts` / `get-skill-list-response.ts`（`SkillInfo`）
- `get-skill-request.ts` / `get-skill-response.ts`（`SkillDetail` / `SkillFileInfo` / `SkillFileContent`）
- `download-skill-request.ts` / `download-skill-response.ts`
- `upload-skill-request.ts` / `upload-skill-response.ts`（`SkillReplacePlan`。`dry_run` なら確認のための1回目の要求。`zip_base64` には md 単体も入り、そのときは `manifest_only` が true になる）
- `delete-skill-request.ts` / `delete-skill-response.ts`
- `/api/write_skill_file` は MCP 専用なので TS 側の型を持たない
- `GkillAPI` 側のメソッドは `get_skill_list` / `get_skill` / `download_skill` / `upload_skill` / `delete_skill` の5つ。呼び出し元は `classes/use-manage-skill-list-dialog.ts`（一覧・ダウンロード・アップロード・削除）と `classes/use-browse-skill-files-dialog.ts`（中身の表示）。zip は `classes/file-base64.ts` で data URI にして JSON に載せ、ダウンロードは `zip_base64` を Blob に戻して保存する

> `update_cache` / `get_kyous_mcp` / `urlog_bookmarklet` は専用の req_res 型を持たない（サーバ側の構造体を直接JSONで扱うか、汎用型で送る）。

## 開発ガイドライン

### 新しいエンドポイントを追加する場合

1. `req_res/` に `xxx-request.ts` と `xxx-response.ts` を追加
2. `gkill-api.ts` の `GkillAPI` クラスに呼び出しメソッドを追加
3. サーバ側 `api/req_res/` にも対応する Go 構造体を追加

### 命名規則

- ファイル名: kebab-case（例: `add-kmemo-request.ts`）
- サーバ側の snake_case ファイル名と対応（`add_kmemo_request.go` ↔ `add-kmemo-request.ts`）
