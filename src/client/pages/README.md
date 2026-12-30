# pages - Vue ページ・ビュー・ダイアログ

## 概要

Vue Router のルートページ、データ操作用 View コンポーネント、ダイアログコンポーネントを格納するディレクトリ。
全コンポーネントは Vuetify 4 を使用し、ロジックは `classes/` の Composable に委譲する設計。

## ディレクトリ構造

```
pages/
├── (ルートページ 17 .vue + 2 .ts)  # Vue Router ルートページ
├── views/                          # View コンポーネント（226 .vue）
└── dialogs/                        # Dialog コンポーネント（125 .vue）
```

## 設計パターン

### Page → View → Dialog 階層

```
Page（ルートページ）
  └── View（メインコンテンツ）
       └── Dialog（モーダル操作）
```

### コンポーネント構成パターン

多くのコンポーネントは以下の3ファイルで構成:
```
xxx-view.vue          # テンプレート + スタイル
xxx-view-props.ts     # Props 定義
xxx-view-emits.ts     # Emits 定義
```

ロジックは `classes/use-xxx-view.ts` Composable に分離。

### イベント中継は `v-on="crudRelayHandlers"` に統一

Kyou 系の CRUD イベント（`deleted_kyou` / `registered_tag` / `requested_open_rykv_dialog` など）は、子から親へそのまま渡すだけの中継が大半を占める。以前は各 View / Dialog が `@deleted_kyou="..."` を手書きで羅列しており、約63箇所で取りこぼしが起きていた（大半が `requested_open_rykv_dialog`）。

現在は `classes/kyou-view-relay.ts` の `build_kyou_view_relay(emits)` / `build_kyou_dialog_relay(emits)` でハンドラ一式を1箇所で生成し、テンプレート側は

```vue
<KyouView … v-on="crudRelayHandlers" />
```

の1行で登録する。動作を変えたいイベントだけ第2引数の `overrides` で差し替える。ビュー層は18件、ダイアログ層はそれにフォーカス系2件（`focused_kyou` / `clicked_kyou`）を足した20件を中継する。

## ルートページ（17 .vue + 2 .ts）

| ファイル | ルートパス | 説明 |
|---------|----------|------|
| `login-page.vue` | `/` | ログインページ |
| `kftl-page.vue` | `/kftl` | KFTL テキストエディタ |
| `mi-page.vue` | `/mi` | Mi（タスク）管理ページ |
| `rykv-page.vue` | `/rykv` | Rykv（レビュー）ページ |
| `kyou-page.vue` | `/kyou` | 記録1件の詳細ページ（URL の `kyou_id` の記録を開く） |
| `mkfl-page.vue` | `/mkfl` | 打刻メモ帳（KFTL の入力欄と、実行中の打刻の一覧） |
| `playing-time-is-page.vue` | `/playing` | 実行中の打刻の一覧ページ |
| `saihate-page.vue` | `/saihate` | さいはて（記録の追加だけができる画面） |
| `simple-record-view-page.vue` | `/simple_record_view` | 記録ビュー。新しいアカウントのデフォルト画面（ADR-0423） |
| `dashboard-page.vue` | `/dashboard` | ダッシュボード（日次サマリー）ページ |
| `rudbeckia-page.vue` | `/rudbeckia` | ポート。4画面をウィンドウとして開ける単一画面（開発コード rudbeckia） |
| `set-new-password-page.vue` | `/set_new_password` | 新パスワード設定ページ |
| `register-first-account-page.vue` | `/register_first_account` | 初回アカウント登録（旧 `/regist_first_account` からリダイレクト） |
| `shared-page.vue` | `/shared_page` | 共有ページ |
| `shared-mi-page.vue` | — | 共有 Mi ページ（`shared-page.vue` が `view_type` で内部振り分けする。旧URL `/shared_mi` はルータの redirect で `/shared_page` へ吸収する） |
| `shared-rykv-page.vue` | — | 共有 Rykv ページ |
| `exported-kyou-page.vue` | — | HTML 出力ページ（単一ファイルビルド専用。埋め込みデータの `screen` フラグで `exported-rykv-view` / `exported-mi-view` を振り分ける。ADR-0421） |
| `shared-mi-page-props.ts` | — | 共有 Mi Props |
| `shared-rykv-page-props.ts` | — | 共有 Rykv Props |

## views/ — 全 View コンポーネント一覧（226 .vue）

### データ追加系（24コンポーネント）

| コンポーネント | 説明 |
|--------------|------|
| `add-kc-view.vue` | KC 追加 |
| `add-lantana-view.vue` | Lantana 追加 |
| `add-mi-view.vue` | Mi 追加 |
| `add-nlog-view.vue` | Nlog 追加 |
| `add-time-is-view.vue` | TimeIs 追加 |
| `add-ur-log-view.vue` | URLog 追加 |
| `add-tag-view.vue` | Tag 追加 |
| `add-text-view.vue` | Text 追加 |
| `add-notification-view.vue` | Notification 追加 |
| `add-notification-for-add-mi-view.vue` | Mi 追加時の Notification |
| `add-mi-re-kyou-view.vue` | MiReKyou 追加（既存記録のタスク化） |
| `add-rep-view.vue` | リポジトリ追加 |
| `add-ryuu-item-view.vue` | Ryuu アイテム追加 |
| `add-dnote-item-view.vue` | DNote アイテム追加 |
| `add-dnote-list-view.vue` | DNote リスト追加 |
| `add-dnote-trend-graph-view.vue` | DNote トレンドグラフ追加 |
| `add-dnote-correlation-graph-view.vue` | DNote 相関グラフ追加 |
| `add-new-device-struct-element-view.vue` | デバイス構造要素追加 |
| `add-new-folder-view.vue` | フォルダ追加 |
| `add-new-kftl-template-struct-element-view.vue` | KFTL テンプレート要素追加 |
| `add-new-mi-board-struct-element-view.vue` | ボード構造要素追加 |
| `add-new-rep-struct-element-view.vue` | リポジトリ構造要素追加 |
| `add-new-rep-type-struct-element-view.vue` | リポジトリ型要素追加 |
| `add-new-tag-struct-element-view.vue` | タグ構造要素追加 |

### データ編集系（33コンポーネント）

| コンポーネント | 説明 |
|--------------|------|
| `edit-kc-view.vue` | KC 編集 |
| `edit-kmemo-view.vue` | Kmemo 編集 |
| `edit-lantana-view.vue` | Lantana 編集 |
| `edit-mi-view.vue` | Mi 編集 |
| `edit-nlog-view.vue` | Nlog 編集 |
| `edit-time-is-view.vue` | TimeIs 編集 |
| `edit-ur-log-view.vue` | URLog 編集 |
| `edit-idf-kyou-view.vue` | IDFKyou 編集 |
| `edit-re-kyou-view.vue` | ReKyou 編集 |
| `edit-mi-re-kyou-view.vue` | MiReKyou 編集 |
| `edit-tag-view.vue` | Tag 編集 |
| `edit-text-view.vue` | Text 編集 |
| `edit-notification-view.vue` | Notification 編集 |
| `edit-ryuu-item-view.vue` | Ryuu アイテム編集 |
| `edit-dnote-card.vue` / `edit-dnote-item-view.vue` / `edit-dnote-list-view.vue` | DNote 編集 |
| `edit-dnote-trend-graph-view.vue` | DNote トレンドグラフ編集 |
| `edit-dnote-correlation-graph-view.vue` | DNote 相関グラフ編集 |
| `edit-kyou-tags-view.vue` | Kyou の追加・編集画面に共通のタグ欄 |
| `edit-dnote-predicate-group.vue` | DNote 述語グループ編集 |
| `edit-device-struct-view.vue` / `edit-device-struct-element-view.vue` | デバイス構造編集 |
| `edit-kftl-template-struct-view.vue` / `edit-kftl-template-struct-element-view.vue` | KFTL テンプレート編集 |
| `edit-rep-struct-view.vue` / `edit-rep-struct-element-view.vue` | リポジトリ構造編集 |
| `edit-rep-type-struct-view.vue` / `edit-rep-type-struct-element-view.vue` | リポジトリ型構造編集 |
| `edit-tag-struct-view.vue` / `edit-tag-struct-element-view.vue` | タグ構造編集 |
| `edit-mi-board-struct-view.vue` / `edit-mi-board-struct-element-view.vue` | ボード構造編集（フラットな一覧の並べ替え・削除と、ボードごとの説明の編集。ボード名も表示名も編集しない） |

### データ表示系

| コンポーネント | 説明 |
|--------------|------|
| `kyou-view.vue` / `kyou-list-view.vue` | Kyou 表示 / 一覧 |
| `kc-view.vue` / `kmemo-view.vue` | KC / Kmemo 表示 |
| `lantana-view.vue` / `mi-kyou-view.vue` | Lantana / Mi の記録表示 |
| `nlog-view.vue` / `ur-log-view.vue` | Nlog / URLog 表示 |
| `time-is-view.vue` / `idf-kyou-view.vue` | TimeIs / IDFKyou 表示 |
| `re-kyou-view.vue` / `mi-re-kyou-view.vue` / `git-commit-log-view.vue` | ReKyou / MiReKyou / GitCommitLog 表示 |
| `tag-view.vue` / `text-view.vue` / `notification-view.vue` | Tag / Text / Notification 表示 |
| `lantana-flower.vue` / `lantana-flowers-view.vue` | Lantana 花表示 |
| `kyou-histories-view.vue` | Kyou 変更履歴 |
| `tag-histories-view.vue` / `text-histories-view.vue` / `notification-histories-view.vue` | 履歴表示 |
| `gps-log-map.vue` | GPS ログ地図表示 |
| `google-map-api-key-blank-icon.vue` | 地図の API キーが無いときの警告アイコン。設定する場所をツールチップで案内する |
| `kyou-count-calendar.vue` | 件数カレンダー（日ごとの件数）。rykv の列と記録ビューでは「カレンダー表示」に切り替えられる |
| `kyou-calendar-view.vue` | 件数カレンダーの「カレンダー表示」。検索結果を月・週・日で並べる |

### 削除確認系（23コンポーネント）

見出しの数は `confirm-*` 全部の数。削除とスキル以外の確認は、次の「確認・操作系」に載せる。

| コンポーネント | 説明 |
|--------------|------|
| `confirm-delete-kyou-view.vue` | Kyou 削除確認 |
| `confirm-delete-tag-view.vue` / `confirm-delete-text-view.vue` | Tag / Text 削除確認 |
| `confirm-delete-notification-view.vue` | Notification 削除確認 |
| `confirm-delete-share-task-list-view.vue` | 共有タスクリスト削除確認 |
| `confirm-delete-device-struct-view.vue` | デバイス構造削除確認 |
| `confirm-delete-kftl-template-struct-view.vue` | KFTL テンプレート削除確認 |
| `confirm-delete-rep-struct-view.vue` / `confirm-delete-rep-type-struct-view.vue` | リポジトリ構造削除確認 |
| `confirm-delete-rep-view.vue` | リポジトリ削除確認 |
| `confirm-delete-tag-struct-view.vue` | タグ構造削除確認 |
| `confirm-delete-mi-board-struct-view.vue` | ボード構造削除確認 |
| `confirm-delete-dnote-item-list-view.vue` / `confirm-delete-dnote-list-query-view.vue` | DNote 削除確認 |
| `confirm-delete-dnote-trend-graph-view.vue` | DNote トレンドグラフ削除確認 |
| `confirm-delete-dnote-correlation-graph-view.vue` | DNote 相関グラフ削除確認 |
| `confirm-delete-related-kyou-query-view.vue` | 関連 Kyou クエリ削除確認 |
| `confirm-delete-skill-view.vue` | スキル削除確認（丸ごと。ADR-0634） |
| `confirm-upload-skill-view.vue` | スキルのアップロード確認（追加・削除・変更・無視されるファイル。md 単体なら `SKILL.md` だけの差し替え） |

### 確認・操作系

| コンポーネント | 説明 |
|--------------|------|
| `confirm-generate-tls-files-view.vue` | TLS ファイル生成確認 |
| `confirm-logout-view.vue` | ログアウト確認 |
| `confirm-re-kyou-view.vue` | ReKyou 確認 |
| `confirm-reset-password-view.vue` | パスワードリセット確認 |

### 設定系

| コンポーネント | 説明 |
|--------------|------|
| `application-config-view.vue` | アプリケーション設定 |
| `simple-application-config-view.vue` | シンプル表示のときのアプリケーション設定（ADR-0423） |
| `semantic-status-view.vue` | 意味検索の状態（モデル・作ったデータの数・残り・失敗したファイル）。設定画面とサーバ設定に出す |
| `server-config-view.vue` | サーバ設定 |
| `manage-skill-list-view.vue` | スキル一覧（表示・ダウンロード・削除・zip か md のアップロード。ロジックは親ダイアログ） |
| `manage-plugin-list-view.vue` | プラグイン一覧（名前・バージョン・説明・状態と、行ごとの「設定」。ロジックは親ダイアログ。ADR-0714） |
| `allocate-rep-view.vue` | リポジトリ割り当て |
| `login-view.vue` / `create-account-view.vue` / `manage-account-view.vue` | 認証・アカウント管理 |
| `set-new-password-view.vue` / `show-password-reset-link-view.vue` | パスワード管理 |
| `register-first-account-view.vue` | 初回アカウント登録 |

### DNote 系

| コンポーネント | 説明 |
|--------------|------|
| `dnote-view.vue` | DNote メインビュー |
| `dnote-item-view.vue` / `dnote-item-list-view.vue` | DNote アイテム |
| `dnote-item-table-view.vue` / `dnote-list-table-view.vue` | DNote テーブル |
| `dnote-list-view.vue` | DNote リスト |
| `dnote-item-list-context-menu.vue` / `dnote-list-query-context-menu.vue` | DNote コンテキストメニュー |
| `dnote-trend-graph-view.vue` / `dnote-trend-graph-table-view.vue` | DNote トレンドグラフ（スパークライン表示 / テーブル表示） |
| `dnote-trend-graph-context-menu.vue` / `dnote-correlation-graph-context-menu.vue` | DNote トレンドグラフ / 相関グラフ コンテキストメニュー |
| `dnote-correlation-graph-view.vue` / `dnote-correlation-graph-table-view.vue` | DNote 相関ヒートマップ・散布図 / 一覧管理 |
| `dnote-correlation-graph-editor-view.vue` | DNote 相関グラフ設定（既存Predicate・AggregateTargetを再利用） |
| `aggregated-list-item.vue` | 集計アイテム |

### コンテキストメニュー系

| コンポーネント | 説明 |
|--------------|------|
| `kc-context-menu.vue` / `kmemo-context-menu.vue` | KC / Kmemo |
| `lantana-context-menu.vue` / `mi-context-menu.vue` | Lantana / Mi |
| `nlog-context-menu.vue` / `ur-log-context-menu.vue` | Nlog / URLog |
| `time-is-context-menu.vue` / `idf-kyou-context-menu.vue` | TimeIs / IDFKyou |
| `re-kyou-context-menu.vue` / `mi-re-kyou-context-menu.vue` / `git-commit-log-context-menu.vue` | ReKyou / MiReKyou / GitCommitLog |
| `attached-tag-context-menu.vue` / `attached-text-context-menu.vue` | 添付タグ/テキスト |
| `attached-notification-context-menu.vue` / `attached-time-is-playing-context-menu.vue` | 添付した通知 / 実行中の打刻 |
| `device-struct-context-menu.vue` / `kftl-template-struct-context-menu.vue` | 構造コンテキストメニュー |
| `rep-struct-context-menu.vue` / `rep-type-struct-context-menu.vue` | リポジトリ構造 |
| `tag-struct-context-menu.vue` / `mi-board-struct-context-menu.vue` / `ryuu-item-context-menu.vue` | タグ構造/ボード構造/Ryuu |

### クエリ系

| コンポーネント | 説明 |
|--------------|------|
| `find-query-editor-view.vue` | 検索クエリエディタ |
| `mi-find-query-editor-view.vue` | Mi 検索クエリエディタ |
| `find-time-is-query-editor-view.vue` | 実行中検索条件エディタ（playing検索カスタム条件用。キーワードとタグのみ。記録タイプはTimeIs固定） |
| `keyword-query.vue` / `period-of-time-query.vue` | キーワード/期間 |
| `search-logic-toggle.vue` | And / Or（/ 意味）の切り替え。キーワード・タグ・状況のワード・状況タグ・条件の組み合わせが使う |
| `query-combination.vue` | 組み合わせた検索条件の一覧（ADR-0434） |
| `tag-query.vue` / `rep-query.vue` | タグ/リポジトリ |
| `time-is-query.vue` / `calendar-query.vue` / `map-query.vue` | TimeIs/カレンダー/地図 |
| `mi-board-query.vue` / `mi-sort-type-query.vue` / `mi-extract-check-state-query.vue` | Mi クエリ |
| `mi-query-editor-sidebar.vue` / `rykv-query-editor-side-bar.vue` / `simple-record-view-query-sidebar.vue` | サイドバー（Mi / Rykv / 記録ビュー） |
| `search-button.vue` / `clear-query-button.vue` | 検索/クリアボタン |

### その他

| コンポーネント | 説明 |
|--------------|------|
| `kftl-view.vue` / `kftl-line-label.vue` / `kftl-template-view.vue` | KFTL エディタ。`kftl-view.vue` はタブのホストも兼ね、**アクティブなタブ1枚だけ**を描画する（`v-window` で全タブを同時マウントすると、非表示の textarea の `clientWidth` が0になって行ラベルの行数が NaN になる）。タブ列はタイトル行に同居させ、テキストエリアの縦幅を削らない |
| `date-text-field.vue` | 日付欄の共通部品（21画面）。カレンダーから選ぶほか、キーボードで `2026-01-31`・`1/31`・`0131` と打てる（`classes/typed-date.ts`）。空にできるのは × を付けた欄だけ。スマートフォンでの動きは `time-text-field.vue` と同じ |
| `time-text-field.vue` | 時刻欄の共通部品（23画面）。時計から選ぶほか、キーボードで `9:30`・`930`・`9` と打てる。読めない文字は値を変えずに理由を出し、× で空にする（`classes/typed-time.ts`）。スマートフォンではピッカーだけを開き、画面のキーボードは「キーボードで入力」を押したときだけ出す（`classes/use-picker-text-field.ts`） |
| `kftl-dialog-host.vue` | メモ帳ダイアログの複数枚化。`show()` を呼ぶたびに1枚増える（配列に push して開くのは `rykv-dialog-host` と同じ形）。5画面はこれを1個置くだけでよい |
| `mkfl-view.vue` | 打刻メモ帳（KFTL の入力欄と、実行中の打刻の一覧） |
| `simple-record-view.vue` | 記録ビュー（ADR-0423） |
| `dashboard-view.vue` | ダッシュボード |
| `rudbeckia-page-dialog-host.vue` | ポートが開いている画面ウィンドウの一覧。`kftl-dialog-host.vue` と同じ形 |
| `mi-kyou-count-calendar.vue` | Mi 件数カレンダー（検索条件に合致する日毎の件数表示） |
| `playing-time-is-view.vue` / `end-time-is-playing-view.vue` | 実行中の打刻の一覧 / 打刻の終了 |
| `attached-tag.vue` / `attached-text.vue` / `attached-notification.vue` | 添付情報 |
| `linkified-text.vue` | テキスト中の URL をリンク化して表示（Kmemo / 付随テキスト / IDF テキスト / ZIP 内テキスト / URLog 説明文で使用） |
| `attached-time-is-playing.vue` | その記録の時刻に実行中だった打刻 |
| `upload-file-view.vue` / `decide-related-time-uploaded-file-view.vue` | ファイルアップロード |
| `share-kyou-view.vue` / `share-kyou-link-view.vue` / `share-kyou-footer.vue` | 共有 |
| `export-kyou-html-view.vue` | HTML 出力の設定フォーム（対象・含める情報・メディア・形式・容量上限） |
| `shared-mi-view.vue` / `manage-share-task-list-view.vue` | 共有 Mi 管理 |
| `manage-share-button.vue` / `share-button.vue` | 共有ボタン |
| `rykv-view.vue` / `exported-rykv-view.vue` / `shared-rykv-view.vue` | Rykv の3つの画面（普段使う / HTML 出力 / 共有）。どれもモードのフラグを持たない |
| `rykv-columns-view.vue` | Rykv の列。普段使う画面と HTML 出力の画面が共有する子（共有ページは使わない） |
| `mi-view.vue` / `exported-mi-view.vue` / `shared-mi-view.vue` | Mi の3つの画面（普段使う / HTML 出力 / 共有）。どれもモードのフラグを持たない |
| `mi-columns-view.vue` | Mi のボードの列。普段使う画面と HTML 出力の画面が共有する子（共有ページは使わない） |
| `rykv-dialog-host.vue` / `rykv-dialog-host-item.vue` | Rykv のダイアログホスト |
| `ryuu-view.vue` / `ryuu-item-view.vue` | Ryuu |
| `page-switch-title.vue` | 上のバーの題名と ▾。押すと画面切替のメニューを出す（8画面の共通部品） |
| `sidebar-header.vue` | サイドバーヘッダー |
| `gkill-message-feed-view.vue` | 画面右上のエラー / メッセージ表示（全ページ共通。本文・ヒント・`コード · reason`・詳細をコピー） |
| `foldable-struct.vue` / `rep-struct-element.vue` / `tag-struct-element.vue` | 構造要素 |
| `saihate-stars-overlay.vue` / `snow-fall-overlay.vue` | オーバーレイ効果 |
| `plugin-html-view.vue` | プラグイン HTML コンテンツ表示 |
| `plugin-html-context-menu.vue` | プラグイン HTML コンテキストメニュー |

## dialogs/ — 全 Dialog コンポーネント一覧（125 .vue）

### データ追加ダイアログ（23コンポーネント）

`add-kc-dialog.vue`, `add-lantana-dialog.vue`, `add-mi-dialog.vue`, `add-mi-re-kyou-dialog.vue`, `add-nlog-dialog.vue`, `add-time-is-dialog.vue`, `add-ur-log-dialog.vue`, `add-tag-dialog.vue`, `add-text-dialog.vue`, `add-notification-dialog.vue`, `add-rep-dialog.vue`, `add-ryuu-item-dialog.vue`, `add-dnote-item-dialog.vue`, `add-dnote-list-dialog.vue`, `add-dnote-trend-graph-dialog.vue`, `add-new-device-struct-element-dialog.vue`, `add-new-folder-dialog.vue`, `add-new-kftl-template-struct-element-dialog.vue`, `add-new-mi-board-struct-element-dialog.vue`, `add-new-rep-struct-element-dialog.vue`, `add-new-rep-type-struct-element-dialog.vue`, `add-new-tag-struct-element-dialog.vue`（+ 相関グラフの追加は「その他ダイアログ」に載せる）

### データ編集ダイアログ（34コンポーネント）

`edit-kc-dialog.vue`, `edit-kmemo-dialog.vue`, `edit-lantana-dialog.vue`, `edit-mi-dialog.vue`, `edit-mi-re-kyou-dialog.vue`, `edit-nlog-dialog.vue`, `edit-time-is-dialog.vue`, `edit-ur-log-dialog.vue`, `edit-idf-kyou-dialog.vue`, `edit-re-kyou-dialog.vue`, `edit-tag-dialog.vue`, `edit-text-dialog.vue`, `edit-notification-dialog.vue`, `edit-ryuu-dialog.vue`, `edit-ryuu-item-dialog.vue`, `edit-dnote-dialog.vue`, `edit-dnote-item-dialog.vue`, `edit-dnote-list-dialog.vue`, `edit-dnote-trend-graph-dialog.vue`, `edit-device-struct-dialog.vue`, `edit-device-struct-element-dialog.vue`, `edit-kftl-template-struct-dialog.vue`, `edit-kftl-template-struct-element-dialog.vue`, `edit-rep-struct-dialog.vue`, `edit-rep-struct-element-dialog.vue`, `edit-rep-type-struct-dialog.vue`, `edit-rep-type-struct-element-dialog.vue`, `edit-tag-struct-dialog.vue`, `edit-tag-struct-element-dialog.vue`, `edit-mi-board-struct-dialog.vue`, `edit-mi-board-struct-element-dialog.vue`（+ 相関グラフと保存済み検索条件の編集は「その他ダイアログ」に載せる）

### 削除確認ダイアログ（28コンポーネント）

`confirm-delete-idf-kyou-dialog.vue`, `confirm-delete-tag-dialog.vue`, `confirm-delete-text-dialog.vue`, `confirm-delete-notification-dialog.vue`, `confirm-delete-share-kyou-list-dialog.vue`, `confirm-delete-device-struct-dialog.vue`, `confirm-delete-kftl-template-struct-dialog.vue`, `confirm-delete-rep-dialog.vue`, `confirm-delete-rep-struct-dialog.vue`, `confirm-delete-rep-type-struct-dialog.vue`, `confirm-delete-tag-struct-dialog.vue`, `confirm-delete-mi-board-struct-dialog.vue`, `confirm-delete-dnote-item-list-dialog.vue`, `confirm-delete-dnote-list-query-dialog.vue`, `confirm-delete-dnote-trend-graph-dialog.vue`, `confirm-delete-ryuu-item-dialog.vue`, `confirm-delete-skill-dialog.vue`（+ `confirm-upload-skill-dialog.vue` はスキルの zip で丸ごと置き換える前の確認、+ `select-move-target-folder-dialog.vue` は移動先フォルダ選択、+ `confirm-unknown-mi-board-dialog.vue` は「まだ実在しないボード名で保存してよいか」の確認、+ `confirm-unknown-tag-dialog.vue` は「新しいタグ名で保存してよいか」の確認、+ `confirm-close-kftl-tab-dialog.vue` は「内容が残っているメモ帳のタブを閉じてよいか」の確認、+ `confirm-save-duplicated-shared-data-dialog.vue` は「同じ内容の共有をもう一度受け取ったときに保存し直すか」の確認）

### その他ダイアログ

| コンポーネント | 説明 |
|--------------|------|
| `confirm-discard-changes-dialog.vue` | 入力した内容があるまま閉じるときの確認（「保存せずに閉じる」）。追加・編集の23ダイアログが `useDiscardChangesGuard` から開く（ADR-0429） |
| `confirm-generate-tls-files-dialog.vue` | TLS 生成確認 |
| `confirm-logout-dialog.vue` | ログアウト確認 |
| `confirm-re-kyou-dialog.vue` | ReKyou 確認 |
| `confirm-reset-password-dialog.vue` | パスワードリセット確認 |
| `add-dnote-correlation-graph-dialog.vue` / `edit-dnote-correlation-graph-dialog.vue` / `confirm-delete-dnote-correlation-graph-dialog.vue` | DNote 相関グラフの追加・編集・削除（トレンドグラフと同じ3点セットに揃えてある） |
| `edit-saved-find-query-dialog.vue` | 設定の「検索条件」ダイアログ。検索ショートカット（ライフログ検索条件・タスク検索条件）・実行中（「検索条件をカスタマイズする」チェックボックス＋条件編集ボタン。チェックOFFで未設定＝デフォルト動作に戻る）・ダッシュボード（集計検索条件・タスク検索条件）の3セクション。適用では触ったセクションだけを設定画面へ渡す |
| `edit-saved-find-query-list-dialog.vue` | 保存済み検索条件の一覧管理（名前・条件編集・並べ替え・削除。追加は右下FAB。`query_type` prop で rykv/mi の2インスタンス） |
| `end-time-is-playing-dialog.vue` | TimeIs 終了 |
| `find-query-editor-dialog.vue` | 検索クエリエディタ |
| `mi-find-query-editor-dialog.vue` | Mi 検索クエリエディタ |
| `find-time-is-query-editor-dialog.vue` | 実行中検索条件エディタ |
| `kftl-dialog.vue` / `kftl-template-dialog.vue` | KFTL |
| `kyou-dialog.vue` / `kyou-histories-dialog.vue` / `kyou-list-view-dialog.vue` | Kyou |
| `lantana-dialog.vue` | Lantana |
| `manage-account-dialog.vue` | アカウント管理 |
| `manage-share-task-list-dialog.vue` | 共有タスクリスト管理 |
| `mkfl-dialog.vue` | 打刻メモ帳 |
| `rudbeckia-page-dialog.vue` | ポートの画面ウィンドウ1枚（ライフログビュー・タスク・実行中・ダッシュボードを中に出す） |
| `similar-kyous-dialog.vue` | 類似検索の結果（列を持たない画面で使う。ADR-0126） |
| `new-board-name-dialog.vue` / `new-device-name-dialog.vue` | 新規名前入力 |
| `notification-histories-dialog.vue` / `tag-histories-dialog.vue` / `text-histories-dialog.vue` | 履歴 |
| `server-config-dialog.vue` / `application-config-dialog.vue` / `simple-application-config-dialog.vue` | サーバ設定 / 設定 / シンプル表示のときの設定 |
| `allocate-rep-dialog.vue` | リポジトリ割り当て |
| `create-account-dialog.vue` | アカウント作成 |
| `decide-related-time-uploaded-file-dialog.vue` | アップロードファイル時刻設定 |
| `show-password-reset-link-dialog.vue` | パスワードリセットリンク |
| `share-kyou-list-dialog.vue` / `share-kyou-list-link-dialog.vue` | 共有リスト |
| `export-kyou-html-dialog.vue` | HTML 出力ダイアログ（rykv / mi の現在表示を単一 HTML または HTML＋同名フォルダとして出力） |
| `upload-file-dialog.vue` | ファイルアップロード |
| `browse-zip-contents-dialog.vue` | ZIP コンテンツブラウザ |
| `manage-skill-list-dialog.vue` / `browse-skill-files-dialog.vue` | スキルの管理（設定画面の「スキル」）/ スキルの中身の表示（加工しないテキスト。ADR-0634） |
| `manage-plugin-list-dialog.vue` | 対象アカウントのプラグイン一覧（アカウント管理の行の「プラグイン設定」。管理者だけ。ADR-0714） |
| `help-dialog.vue` | ヘルプダイアログ |
| `plugin-config-dialog.vue` | プラグイン1件の設定（プラグインが組み立てた HTML を iframe で出す。開く対象は `show(target_user_id, rep_name)` の引数） |
| `save-clipboard-to-file-dialog.vue` | クリップボード内容ファイル保存 |
| `tutorial-dialog.vue` | チュートリアル |

## 開発ガイドライン

### 新しいコンポーネントの追加

1. View: `views/xxx-view.vue` を作成、ロジックは `classes/use-xxx-view.ts` に分離
2. Dialog: `dialogs/xxx-dialog.vue` を作成、ロジックは `classes/use-xxx-dialog.ts` に分離
3. 必要に応じて `xxx-view-props.ts`, `xxx-view-emits.ts` を作成
4. Vuetify 4 のコンポーネントを使用してUI構築
