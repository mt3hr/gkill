# req_res - API リクエスト/レスポンス構造体

## 概要

全 HTTP API エンドポイントの Request / Response 構造体を定義するパッケージ。
各エンドポイントに対して `*_request.go` と `*_response.go` のペアが存在する。
フロントエンド側の対応実装: `src/client/classes/api/req_res/`

## 設計パターン

### ファイル命名規則

```
<操作>_<対象>_request.go   — リクエスト構造体
<操作>_<対象>_response.go  — レスポンス構造体
```

操作: `add_`, `update_`, `get_`, `delete_`, `export_`, `login_`, `local_auto_`, `logout_`, `upload_`, `download_`, `write_`, `commit_`, `discard_`, `submit_`, `parse_`, `open_`, `browse_`, `post_`, `generate_`, `register_`, `reload_`, `reset_`, `set_new_`, `urlog_`

### 共通フィールド

**Request 共通:**
- `SessionID string` — 認証セッション（login 以外）

**Response 共通:**
- `Errors message.GkillErrors` — エラー情報（json タグは `errors`）
- `Messages message.GkillMessages` — メッセージ情報（json タグは `messages`）

> どちらも名前付きスライス型で、**成功時（nil）でも `"errors": []` / `"messages": []` として出る**（`message.GkillErrors` / `GkillMessages` の `MarshalJSON`）。TypeScript 側の `res.errors ?? []` のガードは古い応答のために残してある。

## 全ファイル一覧（230ファイル: 型定義228 + テスト 2）

### 認証系（12ファイル）

| ファイル | 説明 |
|---------|------|
| `login_request.go` / `login_response.go` | ログイン |
| `logout_request.go` / `logout_response.go` | ログアウト |
| `reset_password_request.go` / `reset_password_response.go` | パスワードリセット |
| `set_new_password_request.go` / `set_new_password_response.go` | 新パスワード設定 |
| `add_account_request.go` / `add_account_response.go` | アカウント追加 |
| `local_auto_login_request.go` / `local_auto_login_response.go` | 同じ PC のブラウザの自動ログイン（ADR-0715） |

### データ追加系（28ファイル）

| ファイル | データ型 |
|---------|---------|
| `add_kc_request.go` / `add_kc_response.go` | KC（数値記録） |
| `add_kmemo_request.go` / `add_kmemo_response.go` | Kmemo（テキストメモ） |
| `add_kyou_info_request.go` / `add_kyou_info_response.go` | Kyou 情報 |
| `add_lantana_request.go` / `add_lantana_response.go` | Lantana（気分値） |
| `add_mi_request.go` / `add_mi_response.go` | Mi（タスク） |
| `add_nlog_request.go` / `add_nlog_response.go` | Nlog（支出記録） |
| `add_notification_request.go` / `add_notification_response.go` | Notification |
| `add_re_kyou_request.go` / `add_re_kyou_response.go` | ReKyou（リポスト） |
| `add_mi_re_kyou_request.go` / `add_mi_re_kyou_response.go` | MiReKyou（既存記録のタスク化） |
| `add_share_kyou_list_info_request.go` / `add_share_kyou_list_info_response.go` | 共有リスト情報 |
| `add_tag_request.go` / `add_tag_response.go` | Tag |
| `add_text_request.go` / `add_text_response.go` | Text |
| `add_time_is_request.go` / `add_time_is_response.go` | TimeIs（タイムスタンプ） |
| `add_ur_log_request.go` / `add_ur_log_response.go` | URLog（ブックマーク） |

### データ更新系（33ファイル）

| ファイル | データ型 |
|---------|---------|
| `update_idf_kyou_request.go` / `update_idf_kyou_response.go` | IDFKyou（ファイル） |
| `update_kc_request.go` / `update_kc_response.go` | KC |
| `update_kmemo_request.go` / `update_kmemo_response.go` | Kmemo |
| `update_lantana_request.go` / `update_lantana_response.go` | Lantana |
| `update_mi_request.go` / `update_mi_response.go` | Mi |
| `update_nlog_request.go` / `update_nlog_response.go` | Nlog |
| `update_notification_request.go` / `update_notification_response.go` | Notification |
| `update_re_kyou_request.go` / `update_re_kyou_response.go` | ReKyou |
| `update_mi_re_kyou_request.go` / `update_mi_re_kyou_response.go` | MiReKyou |
| `update_share_kyou_list_info_request.go` / `update_share_kyou_list_info_response.go` | 共有リスト情報 |
| `update_tag_request.go` / `update_tag_response.go` | Tag |
| `update_text_request.go` / `update_text_response.go` | Text |
| `update_timeis_request.go` / `update_timeis_response.go` | TimeIs |
| `update_ur_log_request.go` / `update_ur_log_response.go` | URLog |
| `update_account_status_request.go` / `update_account_status_response.go` | アカウントステータス |
| `update_account_passwordless_local_login_request.go` / `update_account_passwordless_local_login_response.go` | アカウントの「同じ PC ならパスワード不要」のフラグ（ADR-0715） |
| `update_share_kyou_list_infos_response.go` | 共有リスト情報（複数） |

### データ取得系（66ファイル）

#### 個別データ取得

| ファイル | データ型 |
|---------|---------|
| `get_kyou_request.go` / `get_kyou_response.go` | 単一 Kyou |
| `get_kyous_request.go` / `get_kyous_response.go` | Kyou 一覧 |
| `get_kc_request.go` / `get_kc_response.go` | KC |
| `get_kmemo_request.go` / `get_kmemo_response.go` | Kmemo |
| `get_lantana_request.go` / `get_lantana_response.go` | Lantana |
| `get_mi_request.go` / `get_mi_response.go` | Mi |
| `get_nlog_request.go` / `get_nlog_response.go` | Nlog |
| `get_re_kyou_request.go` / `get_re_kyou_response.go` | ReKyou |
| `get_mi_re_kyou_request.go` / `get_mi_re_kyou_response.go` | MiReKyou |
| `get_timeis_request.go` / `get_timeis_response.go` | TimeIs |
| `get_ur_log_request.go` / `get_ur_log_response.go` | URLog |
| `get_idf_kyou_request.go` / `get_idf_kyou_response.go` | IDFKyou |
| `get_git_commit_log_request.go` / `get_git_commit_log_response.go` | Git コミットログ |
| `get_gps_log_request.go` / `get_gps_log_response.go` | GPS ログ |
| `get_mi_board_request.go` / `get_mi_board_response.go` | Mi ボード |

#### メタ情報取得

| ファイル | 説明 |
|---------|------|
| `get_tags_by_target_id_request.go` / `get_tags_by_target_id_response.go` | 対象 ID に紐づくタグ一覧 |
| `get_tag_history_by_tag_id_request.go` / `get_tag_history_by_tag_id_response.go` | タグの履歴 |
| `get_texts_by_target_id_request.go` / `get_texts_by_target_id_response.go` | 対象 ID に紐づくテキスト一覧 |
| `get_text_history_by_text_id_request.go` / `get_text_history_by_text_id_response.go` | テキストの履歴 |
| `get_notifications_by_target_id_request.go` / `get_notifications_by_target_id_response.go` | 対象 ID に紐づく通知一覧 |
| `get_notifications_history_by_text_id_request.go` / `get_notification_history_by_text_id_response.go` | 通知の履歴 |
| `get_re_kyous_by_target_id_request.go` / `get_re_kyous_by_target_id_response.go` | 対象 ID を参照している ReKyou 一覧（Kyou 連鎖削除の逆引き用） |
| `get_mi_re_kyous_by_target_id_request.go` / `get_mi_re_kyous_by_target_id_response.go` | 対象 ID を参照している MiReKyou 一覧（同上） |
| `get_all_tag_names_request.go` / `get_all_tag_names_response.go` | 全タグ名一覧 |
| `get_all_rep_names_request.go` / `get_all_rep_names_response.go` | 全リポジトリ名一覧 |

#### 設定・構成取得

| ファイル | 説明 |
|---------|------|
| `get_application_config_request.go` / `get_application_config_response.go` | アプリケーション設定 |
| `get_server_configs_request.go` / `get_server_configs_response.go` | サーバ設定 |
| `get_repositories_request.go` / `get_repositories_response.go` | リポジトリ一覧 |

#### 共有・通知・その他取得

| ファイル | 説明 |
|---------|------|
| `get_shared_kyous_request.go` / `get_shared_kyous_response.go` | 共有 Kyou |
| `get_share_kyou_list_infos_request.go` / `get_share_kyou_list_infos_response.go` | 共有リスト情報 |
| `get_gkill_notification_public_key_request.go` / `get_gkill_notification_public_key_response.go` | Web Push 公開鍵 |
| `get_updated_datas_by_time_request.go` / `get_updated_datas_by_time_response.go` | 時刻指定更新データ |
| `get_related_kyous_request.go` / `get_related_kyous_response.go` | 1つの記録と関わりのある記録（MCP が使う。ADR-0127） |

### 設定更新系（8ファイル）

| ファイル | 説明 |
|---------|------|
| `update_application_config_request.go` / `update_application_config_response.go` | アプリケーション設定更新 |
| `update_server_config_request.go` / `update_server_config_response.go` | サーバ設定更新 |
| `update_user_reps_request.go` / `update_user_reps_response.go` | ユーザリポジトリ更新 |
| `update_cache_request.go` / `update_cache_response.go` | キャッシュ更新 |

### ファイル操作系（12ファイル）

| ファイル | 説明 |
|---------|------|
| `upload_files_request.go` / `upload_files_response.go` | ファイルアップロード |
| `upload_gps_log_files_request.go` / `upload_gps_log_files_response.go` | GPS ログファイルアップロード |
| `open_directory_request.go` / `open_directory_response.go` | ディレクトリを開く |
| `open_file_request.go` / `open_file_response.go` | ファイルを開く |
| `browse_zip_contents_request.go` / `browse_zip_contents_response.go` | ZIP ファイル内容閲覧 |
| `get_idf_kyou_by_relative_path_request.go` / `get_idf_kyou_by_relative_path_response.go` | 相対パスによる IDFKyou 解決（Markdown 内相対リンク用） |

### 意味検索系（16ファイル）

`get_semantic_status_*`・`start_semantic_cache_*`・`stop_semantic_cache_*` は画面、ほかは CLI の `generate_semantic_cache` だけが使う（ADR-0118・0125・0137）。

| ファイル | 説明 |
|---------|------|
| `get_semantic_pending_texts_request.go` / `get_semantic_pending_texts_response.go` | ベクトルが未作成の文の一覧 |
| `add_semantic_vectors_request.go` / `add_semantic_vectors_response.go` | 計算したベクトルの登録 |
| `get_semantic_pending_files_request.go` / `get_semantic_pending_files_response.go` | 中身を調べる必要のあるファイルとプラグインの記録の一覧 |
| `add_semantic_files_request.go` / `add_semantic_files_response.go` | ファイルの中身・プラグインの本文を調べた結果の登録 |
| `get_semantic_status_request.go` / `get_semantic_status_response.go` | 意味検索の状態 |
| `start_semantic_cache_request.go` / `start_semantic_cache_response.go` | データ作成の開始 |
| `stop_semantic_cache_request.go` / `stop_semantic_cache_response.go` | データ作成の停止 |
| `report_semantic_cache_run_request.go` / `report_semantic_cache_run_response.go` | 作成中のプロセスからの報告と、「止める」の返事 |

### プラグイン系（8ファイル）

| ファイル | 説明 |
|---------|------|
| `get_plugin_list_request.go` / `get_plugin_list_response.go` | プラグイン一覧取得 |
| `get_plugin_content_html_request.go` / `get_plugin_content_html_response.go` | プラグイン Kyou コンテンツ HTML 取得 |
| `get_plugin_config_html_request.go` / `get_plugin_config_html_response.go` | プラグイン設定画面 HTML 取得 |
| `post_plugin_config_request.go` / `post_plugin_config_response.go` | プラグイン設定保存 |

### スキル系（13ファイル）

`$GKILL_HOME/skills/<user_id>/<name>/` に置く利用者ごとのスキル（ADR-0634）。`write_skill_file_*` は **MCP 専用**（画面は `upload_skill` だけ）。

| ファイル | 説明 |
|---------|------|
| `skill_types.go` | 応答で共用する型。`SkillInfo`（一覧の1行）/ `SkillFileInfo`（`revision` = 中身の SHA-256 の hex 先頭16桁。楽観ロックに渡す。`digest` は全桁で、`include_manifest` のときだけ載る）/ `SkillDetail`（SKILL.md 全文とファイル一覧）/ `SkillFileContent`（テキストは `content`、バイナリは `content_base64`、`max_bytes` 超えは `content_omitted`）/ `SkillReplacePlan`（置き換えで何が起きるか。`manifest_only` は md 単体かどうか） |
| `get_skill_list_request.go` / `get_skill_list_response.go` | スキル一覧。`include_manifest` なら frontmatter の全項目と全ファイルの digest も載せる（MCP の Skills 拡張用。ADR-0640） |
| `get_skill_request.go` / `get_skill_response.go` | 1つのスキルの中身（`path` を省くと SKILL.md とファイル一覧、指定すればそのファイル。`max_bytes` で本文の上限。`include_manifest` は一覧と同じ） |
| `download_skill_request.go` / `download_skill_response.go` | zip を base64 で返す（クライアントは JSON 以外の応答を受け付けない） |
| `upload_skill_request.go` / `upload_skill_response.go` | zip（`zip_base64`。data URI のプレフィックス付きでもよい）で丸ごと置き換え。md 単体も同じ欄で受け、既存なら `SKILL.md` だけ差し替える。`dry_run` なら `plan` だけ返し `applied` は false |
| `write_skill_file_request.go` / `write_skill_file_response.go` | ファイル1つの書き込み（`revision` で上書きを守る）。MCP 専用 |
| `delete_skill_request.go` / `delete_skill_response.go` | ファイル1つ（`path` + `revision`）またはスキル丸ごとの削除 |

### トランザクション系（4ファイル）

| ファイル | 説明 |
|---------|------|
| `commit_tx_request.go` / `commit_tx_response.go` | トランザクションコミット |
| `discard_tx_request.go` / `discard_tx_response.go` | トランザクション破棄 |

### 連鎖削除系（4ファイル）

| ファイル | 説明 |
|---------|------|
| `get_delete_kyou_cascade_targets_request.go` / `get_delete_kyou_cascade_targets_response.go` | 記録を削除すると一緒に消えるものの一覧（ADR-0721） |
| `delete_kyou_cascade_request.go` / `delete_kyou_cascade_response.go` | 記録と、一緒に消えるものの削除（ADR-0636） |

### 共有削除系（2ファイル）

| ファイル | 説明 |
|---------|------|
| `delete_share_kyou_list_info_request.go` / `delete_share_kyou_list_infos_response.go` | 共有リスト情報削除 |

### その他操作系（17ファイル）

| ファイル | 説明 |
|---------|------|
| `generate_tls_file_request.go` / `generate_tls_file_response.go` | TLS 証明書生成 |
| `register_gkill_notification_request.go` / `register_gkill_notification_response.go` | Web Push 通知登録 |
| `reload_repositoriers_request.go` / `reload_repositories_response.go` | リポジトリ再読み込み |
| `submit_kftl_text_request.go` / `submit_kftl_text_response.go` | KFTL テキスト送信 |
| `parse_kftl_text_request.go` / `parse_kftl_text_response.go` | KFTL テキストの解析だけ（`invalid_lines` / `tags` / `tag_groups`（記録ごとのタグの組）/ `mi_board_names` / `record_count`。空は `[]`） |
| `export_kyou_html_request.go` / `export_kyou_html_response.go` | 画面の HTML 出力 |
| `urlog_bookmarklet_request.go` | ブックマークレットから送られたページの保存 |
| `get_kyous_mcp_request.go` / `get_kyous_mcp_response.go` | MCP 用 Kyou 取得 |
| `get_rep_infos_mcp_request.go` / `get_rep_infos_mcp_response.go` | MCP 用の rep 情報（rep_types に指定できる値・付随データ rep・索引がいつのものか） |

### ユーティリティ型（5ファイル）

| ファイル | 説明 |
|---------|------|
| `account.go` | Account 構造体定義 |
| `file_data.go` | FileData 構造体（アップロードファイル情報） |
| `file_upload_conflict_behavior.go` | ファイルアップロード競合時の振る舞い定義 |
| `share_kyou_list_info.go` | ShareKyouListInfo 構造体 |
| `kyou_mcp_dto.go` | MCP 向け Kyou DTO 定義 |

### テスト（2ファイル）

`*_test.go`。内容は [ABOUT_TEST.md](ABOUT_TEST.md) にある。

## 開発ガイドライン

### 新しいエンドポイントを追加する場合

1. `<操作>_<対象>_request.go` を作成し、Request 構造体を定義
2. `<操作>_<対象>_response.go` を作成し、Response 構造体を定義
3. Request に `SessionID` フィールドを含める（認証不要の場合を除く）
4. Response に `Errors` と `Messages` フィールドを含める
5. `gkill_server_api/handle_xxx.go` にハンドラを追加
6. ビジネスロジックは `usecase/` 層に実装
7. 画面から呼ぶなら、TypeScript 側 `src/client/classes/api/req_res/` にも対応する型を追加
