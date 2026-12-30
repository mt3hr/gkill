# フロントエンド設計ガイド

## 1. 技術スタック

| カテゴリ | 技術 | バージョン |
|---|---|---|
| フレームワーク | Vue 3 (Composition API) | ^3.5.48 |
| UIライブラリ | Vuetify 4 (Material Design) | ^4.4.2 |
| ルーティング | Vue Router 5 | ^5.7.7 |
| 国際化 | vue-i18n 11 | ^11.6.0 |
| ビルドツール | Vite 8 | ^8.4.6 |
| PWA | vite-plugin-pwa + Workbox | ^2.0.0 |
| TypeScript | TypeScript 6 | ~6.0.0 |
| アイコン | @mdi/font (Material Design Icons) | ^7.4.47 |
| 地図 | vue3-google-map + @googlemaps/js-api-loader | ^0.27.2 / ^2.1.3 |
| 日時 | moment | ^2.31.0 |
| Markdown描画 | marked + dompurify | ^18.4.4 / ^3.5.2 |
| 図表描画 | mermaid | ^13.0.0 |
| 型チェック | vue-tsc 3 | ^3.4.5 |
| リンター | ESLint 10 + eslint-plugin-vue 10 (flat config) | ^10.17.0 / ^10.14.0 |
| ユニットテスト | Vitest + jsdom | ^5.1.2 / ^31.3.0 |
| E2Eテスト | @playwright/test | ^1.66.1 |

> バージョンは `package.json` の値。表を更新するときは `package.json` を基準とすること。

## 2. ディレクトリ構成

```
src/client/
├── App.vue                          # ルートコンポーネント
├── main.ts                          # エントリポイント
├── i18n.ts                          # i18n設定
├── serviceWorker.ts                 # PWA Service Worker
├── env.d.ts                         # TypeScript環境型定義
├── classes/
│   ├── api/
│   │   ├── gkill-api.ts            # APIクライアント シングルトン (~4,400行)
│   │   ├── gkill-api-response.ts   # レスポンス型
│   │   ├── find_query/             # 検索クエリビルダー
│   │   └── req_res/                # リクエスト/レスポンス型 (198ファイル、サーバー側は224ファイル)
│   ├── datas/                       # TypeScriptデータモデル（Go構造体のミラー）
│   ├── dto/                         # データ転送オブジェクト
│   ├── kftl/                        # KFTLパーサー (53 ステートメント型、日本語/ASCII両プレフィックス対応。ASCII定数とヘルパーは kftl-prefixes.ts)。行ラベルの分類器だけで、解釈と書き込みはサーバ（ADR-0507）
│   ├── dnote/                       # Dnote集計ユーティリティ（トレンドグラフ集計 dnote-trend-aggregator.ts・dnote-trend/ 含む）
│   ├── lantana/                     # 気分値関連クラス
│   ├── cascade-delete-kyou.ts       # Kyou削除の連鎖削除（サーバの /api/delete_kyou_cascade を呼ぶ）
│   ├── component-ref.ts             # ComponentRef 型（any を使うのはここだけにする）
│   ├── kyou-content-text.ts         # Kyou の内容/IDのクリップボードコピー
│   ├── kyou-view-relay.ts           # Kyou系CRUDイベントの中継ハンドラ一式（crudRelayHandlers）
│   ├── markdown-to-html.ts          # marked + dompurify による Markdown 描画
│   ├── mermaid-render.ts            # Mermaid 図の描画
│   ├── tag-struct.ts                # タグ階層構造ユーティリティ
│   ├── long-press.ts                # v-long-press カスタムディレクティブ
│   ├── looks-like-url.ts            # URL判定ユーティリティ
│   └── use-*.ts                     # Composition関数群（コンテキストメニュー等、364ファイル）
├── assets/                          # 画像等の静的アセット
├── __tests__/                       # Vitest ユニットテスト + Playwright E2E
│   ├── e2e/                        # E2E spec（run-e2e.mjs / free-port.mjs / auth.setup.ts 等を含む）
│   ├── helpers/                    # テストヘルパー
│   └── unit/                       # ユニットテスト（api / classes / composables / datas / dnote / kftl。直下に i18n-completeness / router / service-worker）
├── pages/                           # ルートページコンポーネント (17ファイル)
│   ├── login-page.vue
│   ├── kftl-page.vue
│   ├── kyou-page.vue
│   ├── mi-page.vue
│   ├── rykv-page.vue
│   ├── simple-record-view-page.vue  # 記録ビュー（新しいアカウントが最初に開く画面）
│   ├── saihate-page.vue
│   ├── mkfl-page.vue
│   ├── playing-time-is-page.vue
│   ├── dashboard-page.vue
│   ├── rudbeckia-page.vue
│   ├── set-new-password-page.vue
│   ├── register-first-account-page.vue
│   ├── shared-page.vue
│   ├── shared-mi-page.vue
│   ├── shared-rykv-page.vue
│   ├── exported-kyou-page.vue       # HTML出力専用ページ（screenの値でrykv/mi切替）
│   ├── views/                       # Viewコンポーネント (224)
│   └── dialogs/                     # ダイアログコンポーネント (125, Esc閉じ対応)
├── plugins/
│   └── vuetify.ts                   # Vuetify設定・テーマ定義
└── router/
    └── index.ts                     # ルート定義
```

## 3. コンポーネント階層

### 3層構造: Page → View → Dialog

```
Page（ルートページ）
  └── View（表示・操作コンポーネント）
       └── Dialog（モーダルダイアログ）
```

| 層 | 配置 | 件数 | 責務 |
|---|---|---|---|
| **Page** | `pages/*.vue` | 17 | ルーティング先。ページ全体のレイアウト（14ルート＋共有用2ページ＋HTML出力用1ページ） |
| **View** | `pages/views/*.vue` | 224 | データ型ごとの追加/編集/一覧表示（Rykv / Mi は通常・HTML出力・共有のモード別にビューを分割。ADR-0418 / ADR-0420） |
| **Dialog** | `pages/dialogs/*.vue` | 125 | モーダル操作（確認、詳細編集等） |

### 命名規則

- Page: `{機能名}-page.vue`（例: `kftl-page.vue`, `mi-page.vue`）
- View: データ型 + 操作で命名（例: `add-dnote-item-view.vue`, `kyou-list-view.vue`）
- Dialog: 操作内容で命名（例: `confirm-delete-ryuu-item-dialog.vue`）

### プラグインビューコンポーネント

プラグインKyou（`typed_plugin` フィールドが非 null のKyou）の表示には専用コンポーネントを使用する:

| コンポーネント | 説明 |
|---|---|
| `plugin-html-view.vue` | `GetPluginContentHTMLResponse.html` を iframe srcdoc に展開して表示。postMessage でダークテーマ通知・高さ動的調整を行う |
| `plugin-html-context-menu.vue` | プラグインKyou用コンテキストメニュー（タグ追加・テキスト追加・リポスト等） |
| `manage-plugin-list-view.vue` / `manage-plugin-list-dialog.vue` | 対象アカウントのプラグイン一覧と稼働状態・設定ボタン（管理者専用の「アカウント管理」→「プラグイン設定」から開く。ADR-0714） |
| `plugin-config-dialog.vue` | `GetPluginConfigHTMLResponse.html` を iframe srcdoc に展開してプラグイン設定フォームを表示。`manage-plugin-list-dialog.vue` から `show(target_user_id, rep_name)` で開く（管理者専用）。保存は iframe からの postMessage を受けて親が `post_plugin_config` を呼ぶ |

**postMessage 通信パターン:**
- 親 → iframe: `{ gkill_theme: 'dark' | 'light' }` — テーマ変更通知（CSS変数切替用）
- iframe → 親: `{ gkill_iframe_size: { width, height } }` — コンテンツサイズ通知（iframe高さ自動調整用）

### MiReKyou コンポーネント

既存の Kyou をタスク化する MiReKyou（`typed_mirekyou`）の追加・編集・表示を担う。
タイトルを持たず、`target_id` で指す対象 Kyou を併せて描画するのが Mi との違い。

| コンポーネント | 説明 |
|---|---|
| `mi-re-kyou-view.vue` | MiReKyou 本体の表示。対象 Kyou を `attached_kyou` として読み込んで描画する |
| `mi-re-kyou-context-menu.vue` | MiReKyou 用コンテキストメニュー |
| `add-mi-re-kyou-view.vue` / `add-mi-re-kyou-dialog.vue` | タスク化（追加） |
| `edit-mi-re-kyou-view.vue` / `edit-mi-re-kyou-dialog.vue` | 編集 |

スケジュール項目（期限・見積開始・見積終了）の入力は `use-mi-re-kyou-schedule-fields.ts` に共通化されている。
データモデルは `classes/datas/mi-re-kyou.ts`、時刻フィールドはいずれも `Date | null`。

### Dnoteトレンドグラフ コンポーネント

Dnote（集計ビュー）の時系列トレンドグラフ機能を構成するコンポーネント群。バックエンドAPIを持たず、取得済みKyouをクライアント側で `DnoteTrendAggregator`（`classes/dnote/dnote-trend-aggregator.ts`）が日/週/月粒度で集計し、スパークライン（折れ線/棒）として描画する:

| コンポーネント | 説明 |
|---|---|
| `dnote-trend-graph-view.vue` | トレンドグラフ本体。スパークライン描画・ツールチップ表示 |
| `dnote-trend-graph-table-view.vue` | 集計値のテーブル表示 |
| `dnote-trend-graph-context-menu.vue` | 右クリックメニュー（編集/削除） |
| `add-dnote-trend-graph-view.vue` / `add-dnote-trend-graph-dialog.vue` | トレンドグラフ追加 |
| `edit-dnote-trend-graph-view.vue` / `edit-dnote-trend-graph-dialog.vue` | トレンドグラフ編集 |
| `confirm-delete-dnote-trend-graph-view.vue` / `confirm-delete-dnote-trend-graph-dialog.vue` | 削除確認 |

### Dnote相関グラフ コンポーネント

取得済みKyouと既存の `DnoteTrendAggregator` を再利用し、2～10指標の相関ヒートマップと選択セルの散布図をクライアント側で表示する。追加・編集・削除は共通の相関グラフダイアログを使い、設定は `dnote_json_data` 内へ保存する。指標ごとのオプションは「記録が無い期間を0とみなす」（`missing_as_zero`。件数・合計でだけ有効。編集画面 `use-dnote-correlation-graph-editor-view.ts` は集計対象を平均へ変えたあと残ったチェックを保存時に外す）と「日をまたぐ打刻の計上先」（`timeis_span_policy`）。

**iframe セキュリティ:** `sandbox="allow-scripts allow-forms"`（`allow-same-origin` なし）でセッションCookieを隔離する。

### 設定ツリー（構造要素）の編集画面

設定画面の6本のツリー（タグ `tag_struct` / 記録保管場所 `rep_struct` / 記録種別 `rep_type_struct` /
プロファイル `device_struct` / ボード `mi_board_struct` / メモ帳テンプレート `kftl_template_struct`）は、
`edit-*-struct-view.vue`（ツリー全体の並び替え・削除）と `add-new-*-struct-element-view.vue` /
`edit-*-struct-element-view.vue`（要素の追加・編集）の対で編集する。要素編集の `apply()` は
既知の欄を新しいノードへ詰め直して `requested_update_*_struct` で親へ渡し、親が id 一致で `splice` 差し替える
（`struct-element-description.test.ts` が6本を表駆動で固定）。

- **説明（`description`）:** 全ノードが持つ利用者の運用メモ。ツリーは `ApplicationConfig` の JSON に丸ごと入り、
  サーバは中身を見ずに保存するだけなので DB・API は無変更。MCP の `gkill_get_application_config` が `fields:["descriptions"]` で
  先に読む（ADR-0632）
- **ボード（`mi_board_struct`）だけの違い:** ボード名は実データ由来なので変えられず、要素編集で触れるのは説明だけ。
  編集は行のダブルクリックかコンテキストメニュー（`mi-board-struct-context-menu.vue`）の「編集」から開き、
  ルート行は `update_mi_board_struct` の walk が子しか差し替えないので開かない
  （`use-edit-mi-board-struct-element-dialog.ts` / `use-edit-mi-board-struct-view.ts`）

### スキル管理ダイアログ群

MCP 向けの利用者ごとのスキル（`SKILL.md` と付属ファイル。[ADR-0634](../adr/0634-per-user-skills-for-mcp.md)）を Web から扱う4本のダイアログ。設定画面の「スキル」ボタンから `manage-skill-list-dialog.vue` を開く。画面でできるのは一覧・中身の表示・zip のダウンロード・zip か md のアップロード（zip は丸ごと置き換え、md は `SKILL.md` だけ差し替え）・スキル丸ごとの削除だけで、ファイル単位の編集は持たない（記録アプリの本質ではないので gkill に責務を持たせない）。設定の「適用」とは独立したエンティティなので、`server-config-dialog.vue` と同じくダイアログ自身が API を呼ぶ（`use-manage-skill-list-dialog.ts`）。画面仕様は [screen-specs.md](screen-specs.md) §5「スキル管理」。

| コンポーネント | Composable | 役割 |
|---|---|---|
| `manage-skill-list-dialog.vue` / `manage-skill-list-view.vue` | `use-manage-skill-list-dialog.ts` | 一覧（名前・説明・更新日時・ファイル数。`SKILL.md` が正しく読めないスキルは説明欄に理由）。行に「表示」「ダウンロード」「削除」、上に「zip・mdをアップロード」。一覧の取得（`get_skill_list`）と書き込み系の API（`download_skill` / `upload_skill` / `delete_skill`）を呼ぶのはこの1本だけ。確認ダイアログ2本は結果を親へ emit で返す |
| `browse-skill-files-dialog.vue` | `use-browse-skill-files-dialog.ts` | 閲覧。左にファイル一覧（初期選択は `SKILL.md`）、右に中身。スキルを開いたとき（`path` 無し。`SKILL.md` の中身とファイル一覧）と、`SKILL.md` 以外のテキストファイルを選んだとき（`path` 付き）に、`get_skill` を自分で呼ぶ |
| `confirm-upload-skill-dialog.vue` / `confirm-upload-skill-view.vue` | `use-confirm-upload-skill-dialog.ts` | アップロードの確認（2段階の2段階目）。計画を見せて「適用」を親へ返す。文言は新規・丸ごと置き換え・`SKILL.md` だけの差し替え（`manifest_only`）の3通り。zip も API も持たない |
| `confirm-delete-skill-dialog.vue` / `confirm-delete-skill-view.vue` | `use-confirm-delete-skill-dialog.ts` | 削除の確認。スキルは履歴を持たないので消したら戻せない（削除は `path` を空にしてスキル丸ごと） |
| — | `file-base64.ts` | ファイル ⇔ base64 の相互変換（下記） |

**2段階アップロード（`dry_run` → 適用）:** サーバの `/api/upload_skill`（`handle_upload_skill.go`）は `dry_run=true` だと置き換えずに計画 `SkillReplacePlan`（`upload-skill-response.ts`: `name` / `is_new` / `added` / `removed` / `changed` / `ignored` / `manifest_only`。名前は `SKILL.md` の frontmatter で決まる）だけを返す。md を選んだときも同じ流れで、欄の名前（`zip_base64` / `pending_zip_base64`）もそのまま使う。zip か md かはサーバが中身で見分ける。

1. 1段階目 `onSelectedUploadFile`: 選んだ zip を `read_file_as_data_url` で読み、`dry_run=true` で送る。返った計画を確認ダイアログに出し、zip は `pending_zip_base64` に持つ。サーバが断った zip（`errors` あり、または `plan` が null）は確認へ進まず、適用もできない
2. 2段階目 `apply_upload_skill`: 「適用」で**1段階目と同じ zip** を `dry_run=false` で送り（既存のスキルは、zip なら丸ごと置き換え、md なら `SKILL.md` だけ差し替え）、一覧を読み直す。送る前に `pending_zip_base64` を空にするので、二度目の「適用」は何もしない

「zip・mdをアップロード」は `label` で包んだ隠し `input[type=file]` で、同じファイルを選び直しても `change` が起きるよう選択は毎回空に戻す。確かめるテスト: `manage-skill-list-dialog.test.ts`（1段階目は書き込まない・2段階目は同じ zip・断られた zip は適用できない）。

**中身は加工しないテキストで出す（`v-html` を使わない）:** 閲覧ダイアログはファイルの中身を `<pre>{{ text }}</pre>` に補間で出す。Markdown / HTML として描かない（`markdown-to-html.ts` も通さない）―― スキルは AI が書くので、本文に紛れた HTML のスクリプトがログイン中のセッションで gkill のオリジンで動く（保存型 XSS。ADR-0634 の却下案）。バイナリのファイルは読みに行かず「表示できません」を出す。

**base64 の相互変換（`file-base64.ts`）:** サーバとのファイルのやりとりは JSON の中の base64 で行う（`gkill_fetch` が JSON 以外の応答を受け付けず、セッションも本文の JSON で渡すため）。`read_file_as_data_url(file)` は `FileReader.readAsDataURL` の data URI をそのまま送る（サーバは `,` より前を捨ててデコードする。`/api/upload_files` と同じ）。`base64_to_blob(base64, type)` はダウンロードした zip の base64 を `Blob` に戻して `save-as.ts` の `save_as` に渡す（0x80 以上のバイトも正しく戻る）。

**閲覧の応答の順番が入れ替わったときの対策（`load_seq`）:** ファイルを続けて押すと、先に送った要求の応答が後から来て表示を上書きしうる。`load_skill` / `select_file` は呼ばれるたびに `load_seq` を進め、`await` のあとに自分の番号と違えば応答を捨てる（`is_loading` も最新の要求だけが消す）。`hide()` も進めるので、閉じたあとに届いた応答が空にした状態へ書き戻らない。確かめるテスト: `manage-skill-list-dialog.test.ts` の「応答が追い越しても最後に選んだファイルを出す」。

ヘッダのタイトル欄は空で、スキル名は本文の先頭に出す（次の「ダイアログ アクセシビリティ」）。

### ダイアログ アクセシビリティ

125ダイアログ中124件が `useFloatingDialog()` Composition関数（`src/client/classes/use-floating-dialog.ts`）を共有し、以下のアクセシビリティ機能を提供する（`plugin-config-dialog.vue` も `useFloatingDialog()` へ統一済み）:

| 機能 | 説明 |
|------|------|
| **Escape キー閉じ** | Escape キーで `onEscape` コールバックを呼び出しダイアログを閉じる |
| **ARIA属性** | `role="dialog"`, `aria-modal="true"`, `aria-labelledby`。参照先は**ダイアログ内の最初の見出し（`h1`～`h6`）**、見出し要素が1つも無ければ `.gkill-floating-dialog__title`（見出しがあれば、その中身が空でもタイトル欄へは戻らない）。選ばれた要素に文字が無ければ `aria-label`（保存キーのハイフンを空白にしたもの）にフォールバックする。タイトル欄は全ダイアログで空（下記）なので、実質「本文の最初の見出し」がダイアログの名前になる |
| **自動フォーカス** | 開いたときに本文の最初のテキスト入力欄へフォーカスする（`opts.autofocus`、デフォルト true） |

**自動フォーカスの選び方**（`src/client/classes/dialog-autofocus.ts`）: 探索は `.gkill-floating-dialog__body` の中だけ。ヘッダには透過トグルの `v-checkbox` と×ボタンが常に先頭にあるため、ルートから探すと必ずそれを選んでしまう。既に `autofocus` を書いた要素があるダイアログでは何もせず Vuetify に任せる。`readonly`（読み込み中・見せるだけの欄）・`disabled`・非表示・`v-selection-control` 配下のチェックボックス・`inputmode="none"` の `v-select` は候補から外す（日付欄・時刻欄はスマートフォンで `inputmode="none"` になるが候補に残す。外すと次のタグ欄へフォーカスが移り、画面のキーボードが出る）。入力欄は内側の `v-if` でデータ待ちのことが多いので、`MutationObserver` で後から表示されるのを2秒だけ監視して、一度だけフォーカスする。自前でフォーカス先を決めているダイアログ（`save-clipboard-to-file-dialog.vue` は保存ボタン）は `autofocus: false` で切る。

**ヘッダのタイトル欄は空、名前は本文の先頭に**（利用者の指定）: `.gkill-floating-dialog__title` は全ダイアログで空にそろえ、見せたい名前（スキル名・記録の種別など）は本文（`.gkill-floating-dialog__body`）の先頭に置く。新しいダイアログは既存のものをコピーして作るので、1本に中身を入れると以後のダイアログにも広がる（スキル閲覧ダイアログ `browse-skill-files-dialog.vue` だけがスキル名を出していた）。`convention-source-scan.test.ts` の「ダイアログのヘッダのタイトル欄を空にしている」が `pages/dialogs/*.vue` をスキャンして確かめる（タイトル欄を100本以上検出できたことも確かめる。1本も検出できないと「違反なし」で成功してしまうため）。上の `aria-labelledby` が本文の最初の見出しをダイアログの名前にするので、**ダイアログの中の節見出しを h タグにしない**（設定の「検索条件」ダイアログの3セクションは `div.text-subtitle-1`。§11）。

※ フォーカストラップ（Tab循環）とフォーカス復帰は v1.1.0 で削除されたまま。自動フォーカスのみ復活させた。

### ダイアログの重なり順

同じ種類のダイアログを複数枚同時に開ける（`rykv-dialog-host` 系、メモ帳ダイアログ）。
重なり順は `use-floating-dialog.ts` のモジュールレベルの `z_order`（末尾が最前面）から出す:

- z-index は `1100 + z_order 内の位置`。**単調増加のカウンタにしてはいけない** ―― Vuetify の
  overlay（メニュー / ツールチップ）が 2400 なので、上へ伸ばし続けるとダイアログの中の
  メニューがダイアログの下へ潜る。この方式なら伸びるのは同時に開いている枚数ぶんだけ
- 触った（`pointerdown` / `focusin`）ダイアログが最前面へ出る。**そのとき自分から開いた
  子孫のダイアログも一緒に上げる** ―― 確認ダイアログは `Teleport to="body"` で親の兄弟に
  なるので、連れていかないと親をクリックしただけで確認が後ろへ隠れる。親子は
  `provide`/`inject` で持つ（コンポーネント木は Teleport をまたいでも保たれる）
- ブラウザバックと Escape が閉じるのは**見た目の最前面**。`use-dialog-history-stack.ts` の
  `stack` は積んだ順なので、前面化のたびに `raise_dialog_history_entries()` で同じ順へ
  並べ替える。2つのコンポーザブルは同じコンポーネントの setup で呼ばれるので、
  `getCurrentInstance()` をキーにして結びつけている
- 同じ種類を複数枚出すときは、`useFloatingDialog` の保存キー（`${key}:pos` / `:size` /
  `:transparent`）をインスタンスごとに分け、`centerOffset` でずらすこと。全ダイアログが
  `centerMode: "always"` なので、分けないとピクセル単位で完全に重なって位置を奪い合う

### アラート アクセシビリティ

各ページの `v-alert` コンポーネントは `message.is_error` に応じてスクリーンリーダーへの通知方式を切り替える:

- **エラーメッセージ**: `role="alert"`（暗黙的に `aria-live="assertive"`）— 即座に読み上げ
- **通常メッセージ**: `role` なし — コンテナの `aria-live="polite"` に従い、現在の操作を中断せずに読み上げ

## 4. ルート一覧

定義: `src/client/router/index.ts`（Web History モード）。各ルートの詳細は [screen-transition.md](screen-transition.md) および [screen-specs.md](screen-specs.md) を参照。

| パス | 名前 | コンポーネント | 説明 |
|---|---|---|---|
| `/` | `login` | login-page.vue | ログイン画面 |
| `/kftl` | `kftl` | kftl-page.vue | KFTLテキスト入力 |
| `/mi` | `mi` | mi-page.vue | タスク管理 |
| `/rykv` | `rykv` | rykv-page.vue | ライフログビュー（Ryuu「関連情報」はこの画面内の機能） |
| `/kyou` | `kyou` | kyou-page.vue | 記録詳細 |
| `/mkfl` | `mkfl` | mkfl-page.vue | 打刻メモ帳（KFTL入力+TimeIs表示） |
| `/playing` | `playing` | playing-time-is-page.vue | アクティブ打刻一覧 |
| `/dashboard` | `dashboard` | dashboard-page.vue | 日次サマリー（Dnote・GPS・MI一覧） |
| `/rudbeckia` | `rudbeckia` | rudbeckia-page.vue | ポート（4画面をウィンドウとして並べる単一画面） |
| `/simple_record_view` | `simple_record_view` | simple-record-view-page.vue | 記録ビュー（項目を絞った1列の閲覧画面。新しいアカウントが最初に開く。ADR-0423） |
| `/saihate` | `saihate` | saihate-page.vue | 記録特化画面（他画面への遷移なし） |
| `/set_new_password` | `set_new_password` | set-new-password-page.vue | パスワード設定 |
| `/register_first_account` | `register_first_account` | register-first-account-page.vue | 初回アカウント登録（旧 `/regist_first_account` からリダイレクト） |
| `/shared_page` | `shared_page` | shared-page.vue | 共有ページ |
| `/shared_mi` | （名前なし） | （コンポーネント無し。`redirect` で `/shared_page` へ） | 旧URL |

## 5. 状態管理

### Pinia/Vuex は使用しない

gkill では **Props/Emit パターンのみ** で状態管理を行う。

| 方式 | 用途 |
|---|---|
| `props` / `emit` | 親子コンポーネント間のデータ受け渡し |
| `ref()` / `reactive()` | コンポーネントローカルの状態 |
| `GkillAPI` シングルトン | バックエンド通信（`GkillAPI.get_instance()`） |
| Vuetify `useTheme()` | テーマ状態（ライト/ダーク切替） |
| vue-i18n | ロケール状態 |
| `use-*.ts` Composition関数 | コンテキストメニュー等の共有ロジック（364ファイル） |

### ComponentRef 型

子コンポーネントへの `ref` は `ComponentRef` 型（`src/client/classes/component-ref.ts`）を使う。

```typescript
export type ComponentRef = Record<string, any>
```

`@typescript-eslint/no-explicit-any` を error にしているため、`any` をこの1ファイルだけで使うようにするための型。
テンプレート ref 経由で子の公開メソッドを呼ぶ箇所（約50のコンポーザブル）で使われる。

JSON からクラスインスタンスへの変換は `classes/api/hydrate.ts` の `hydrate()` / `hydrate_all()` に集約されており、
`gkill-api.ts` と `datas/kyou.ts` はこれを使うことでファイル全体の `eslint-disable` を解消している。

### Kyou系イベントの中継ハンドラ一式（crudRelayHandlers）

Props/Emit のみで状態を受け渡すため、Kyou の CRUD イベントは View → Dialog → Page と手動で中継する必要がある。この中継ハンドラ一式は `classes/kyou-view-relay.ts` に共通化されている。

| 関数 | 中継件数 | 用途 |
|---|---|---|
| `build_kyou_view_relay(emits, overrides?)` | 18 | ビュー層。`focused_kyou`/`clicked_kyou` は含めない（発火源なので二重発火する） |
| `build_kyou_dialog_relay(emits, overrides?)` | 20 | ダイアログ層。上の18件＋`focused_kyou`/`clicked_kyou` |

返り値はそのまま `v-on="crudRelayHandlers"` に渡せる。`requested_close_dialog` は中継対象外で、ダイアログが `@requested_close_dialog="hide()"` で自分に繋ぐ。中継イベントを増やすときは `KyouViewRelayArgs` と `kyou_view_relay_event_names` の両方に足すこと（片方だけだとコンパイルエラーになる）。

### GkillAPI シングルトン

`src/client/classes/api/gkill-api.ts` に定義。約4,400行。

- `GkillAPI.get_instance()` / `GkillAPI.get_gkill_api()` でインスタンス取得
- Web クライアントが呼び出す100エンドポイントのアドレスを持ち、そのうち98本にメソッドがある（`gkill-api.ts` が保持する `/api/` アドレスは100件。MCP / CLI 専用の8件を除いた全ルートで、Go のルート表との比較は `gkill-api.test.ts`。メソッドの無い2本はブックマークレット用で、Go が配る HTML とブックマークレットの URL が使う。`submit_kftl_text` は 2026-09-15 から Web も呼び出す）。どのメソッドがどのパス・Go ハンドラにつながるかは [cross-boundary-map.md](cross-boundary-map.md)
- `GkillAPIForSharedKyou` サブクラス（共有データ用）
- 各メソッドは `fetch()` → JSONパース → エラーチェック → データ返却

## 6. PWA構成

### Service Worker

定義: `src/client/serviceWorker.ts`

**Workbox設定:**
- `registerType: 'autoUpdate'`（自動更新）
- `strategies: 'injectManifest'`（カスタムService Worker）
- 最大キャッシュファイルサイズ: 10MB

**キャッシュ戦略:**

| キャッシュ名 | 対象 | 説明 |
|---|---|---|
| `gkill-post-kyou-cache` | データ系エンドポイント | get_kyou, get_kmemo, get_plugin_content_html 等のPOSTレスポンスをキャッシュ |
| `gkill-post-config-cache` | 設定系エンドポイント | get_application_config, get_all_tag_names 等 |
| `gkill-lazy-chunk-cache` | 遅延ロードされる JS チャンク | `CacheFirst`。動的 import されたチャンクをキャッシュする |

**キャッシュ有効性検証:**
- `_histories` フィールドの存在チェック
- `errors` 配列が空であること
- `force_reget` パラメータでキャッシュバイパス可能

**キャッシュキー識別子:**
- 通常の Kyou データ: `body.id` または `body.target_id` をキャッシュキーの識別子として使用
- プラグインコンテンツ HTML（`/api/get_plugin_content_html`）: `body.kyou_id` を使用（命名が異なる点に注意）
  - キャッシュキー: `/cache/api/plugin_content_html/{kyou_id}`

**SPAフォールバック:**
- `/`、`/api/*`、`/files/*`、`/zip_cache/*`、`/resources/manual/*`、`/share-target` 以外の全パスを `index.html` にフォールバック（`/resources/manual/*` はヘルプHTMLの実体なので除外、`/share-target` は専用ハンドラが `respondWith` する）
- `/zip_cache/.*` パターンは Service Worker の denylist に追加されており、キャッシュされない

### Web Share Target

Service Worker が `/share-target` POSTを処理：
1. 重複確認用の記録（後述）に同じ内容が期間内に残っていれば保存せず `/saihate?share_result=duplicate&share_entry_id=...` にリダイレクト
2. 共有されたテキストからURLを検出（`decide_share_save_target`）
3. URL → URLog（ブックマーク）として保存
4. テキストのみ → Kmemo（メモ）として保存
5. 保存に成功したときだけ重複確認用の記録へ追記
6. 保存結果に応じて `/saihate?is_saved=true/false` にリダイレクト

**重複確認用の記録（`src/client/classes/share-target-dedup.ts`）**

Android はタスク（アプリ履歴）から復帰すると同じ共有インテントを再配送するため、初回とまったく同じ
multipart POST がもう一度届く。届く内容が同一なので、再配送と「利用者が意図的にもう一度共有した」を
区別する手段は「保存済みの内容を覚えておく」以外に無い。

- 保管先: Cache Storage の `gkill-share-dedup-cache` / キー `/__gkill_share_dedup/ledger`（JSON配列1件）
- 同一判定: `title` / `text` / `url` の3つが完全一致、かつ保存から24時間以内。この記録は直近100件まで
- この記録へ載せるのは保存が成功したときだけ（HTTP ok かつ `errors` 空を `is_successful_gkill_response` で確認）
- 重複と判定された共有は保存されず、最果てが `confirm-save-duplicated-shared-data-dialog.vue` で
  「それでも保存する」かを訊く。押されるとフォームに `gkill_force` を付けて同じ `/share-target` へ送り直し
  （保存の実装を2つに割らないため）、応答は 303 ではなく `{ "is_saved": boolean }` の JSON で返る
- 最果ては `is_saved` / `share_result` を読んだ直後にクエリを取り除く。残すとアプリ履歴からの復帰で
  「保存しました」が再表示され、保存していないのに二重保存に見える

### Push通知

- `is_notification` / `is_updated_data_notify` イベントを受信
- ブラウザ通知を表示（タイムスタンプ、カスタムアクション付き）

## 7. テーマ

定義: `src/client/plugins/vuetify.ts`

### ライトテーマ (`gkill_theme`)

| 色名 | 値 | 用途 |
|---|---|---|
| primary | `#2672ed` | メインカラー（青） |
| app-bar | `#2672ed` | 画面の上のバー・ダイアログの見出し・塗りつぶしのボタン（primary と同じ） |
| secondary | `#999999` | 補助カラー（グレー） |
| background | `#ffffff` | 背景（白） |
| success | `#4CAF50` | 成功 |
| warning | `#FB8C00` | 警告 |
| error | `#B00020` | エラー |
| highlight | `#8cffbe` | ハイライト |

### ダークテーマ (`gkill_dark_theme`)

| 色名 | 値 | 用途 |
|---|---|---|
| primary | `#2672ed` | メインカラー（青、同一）。塗りつぶしのボタンと丸い「＋」ボタンだけは app-bar の色で塗る（`gkill-global.css`） |
| app-bar | `#1d3b66` | 画面の上のバー・ダイアログの見出し・塗りつぶしのボタン（暗い青） |
| secondary | `#999999` | 補助カラー（グレー、同一） |
| background | `#212121` | 背景（ダークグレー） |
| success | `#218025` | 成功 |
| warning | `#9e5800` | 警告 |
| error | `#ff8a9b` | エラー（暗い背景で読める明るさ） |
| highlight | `#60ab80` | ハイライト |

### テーマ切替

- `App.vue` でテーマを管理
- ライトテーマ時: `SaihateStarsOverlay` 非表示
- ダークテーマ時: `SaihateStarsOverlay` 表示（星空効果）
- ライトテーマ時: `SnowFallOverlay` 表示（雪効果）

## 8. 国際化 (i18n)

定義: `src/client/i18n.ts`

| 設定 | 値 |
|---|---|
| デフォルトロケール | `ja`（日本語） |
| フォールバック | `ja` |
| モード | `legacy: true`, `globalInjection: true` |

### 対応言語（7言語）

| コード | 言語 | キー数 |
|---|---|---|
| `ja` | 日本語 | 1067 |
| `en` | 英語 | 1067 |
| `zh` | 中国語 | 1067 |
| `ko` | 韓国語 | 1067 |
| `es` | スペイン語 | 1067 |
| `fr` | フランス語 | 1067 |
| `de` | ドイツ語 | 1067 |

> キー数は全ロケールで一致している必要がある（`npm run verify_docs` が検査する）。

### ロケールファイル

- 配置: `src/locales/*.json`
- 形式: フラットなキー・バリュー（ネストなし）
- キー例: `LOGIN_TITLE`, `RESET_PASSWORD_TITLE`, `SAIHATE_PAGE_TITLE`
- **フロント・バックエンド共有:** ビルド時に `src/locales/` → `src/server/gkill/api/embed/i18n/locales/` にコピー

### 読み込み方式（ja のみ静的バンドル）

`src/client/i18n.ts` はメインチャンクに **`ja` だけを静的 import** し、残り6言語は
`locale_loaders` 経由で**動的 import** する。`set_locale()` が呼ばれた時点で該当ロケールを取得する。

メインチャンクを約 352KB 削減するための意図的な最適化なので、
「全ロケールを最初に読む」形に戻さないこと。

> i18n キーを追加したら `src/locales/` を Go の embed 先へコピーする必要がある。
> 忘れるとバックエンドの `MustLocalizeMessage` が panic する。
> 通常は `npm run install_server`（`prepare_install`）が自動で行う。

## 9. ビルド設定

### Vite設定 (`vite.config.ts`)

| 項目 | 値 |
|---|---|
| パスエイリアス | `@/` → `./src/client/` |
| minify | `true`（デフォルト）。デバッグで読めるJSが欲しいときだけ環境変数 `MINIFY=false` で無効化する（デフォルトoffにすると `install_server` が未minifyの約5MBのJSをGoバイナリに埋め込んでしまう） |
| Vue devtools | プロダクションでも有効（`__VUE_PROD_DEVTOOLS__: true`） |
| propsDestructure | 有効 |

### 出力シェルのビルド設定 (`vite.export.config.ts`)

「HTML で出力」の入れ物になる画面部分を作る**第2のビルド**。本体と同じ設定では作れないので分けてある。

| 項目 | 値 | 理由 |
|---|---|---|
| エントリ | `src/client/export-main.ts` | ルータを持たない別のエントリ。本体の `@/router` は module 評価時に `history.replaceState` を URL 付きで呼び、`file://` で開くと `file:///C:/C:/…` に変わって画面が出る前に開けなくなる |
| `@/i18n` の alias | `src/client/export-i18n.ts` | 本体は ja を静的・他6言語を動的 import する。まとめると7言語ぶんが画面部分に必ず入る |
| `@/router` の alias | `src/client/export-router-stub.ts` | 上記の理由で「何もしない実装」へ差し替える |
| `assetsInlineLimit` | 上限なし | 画像・フォントを data URI へまとめる。別ファイルのまま残ると `file://` ではドライブ直下を指して読めず、**`<img>` の失敗は例外にならないので気づけない** |
| PWA プラグイン | 入れない | Service Worker の登録が入ると、出力したファイルが通信しようとする |

成果物は `build/export_shell/` に出て、`build_export_template.mjs` が1枚の `build/export/template.html` へまとめる。
その際に**外部参照がゼロであることを自動で検査する**（`<script src>` / `<link href>` / JS の中の `/assets/` の文字列）。
検査を外すと「開いた本人の手元では動くが、渡した相手の手元でだけ白紙になる」ファイルができる。
決定と却下案は [ADR-0903](../adr/0903-export-shell-is-a-second-vite-build.md)。

### TypeScript設定

- `tsconfig.json`: ソリューション構成。**`"files": []` なので `compilerOptions` を書いても何にも適用されない**。
  設定は下の2つへ置くこと。`vue-tsc --noEmit` はこのファイルを見るため1ファイルも検査せずに成功するので、
  型検査は必ず `npm run type_check`（= `vue-tsc --build`）で行う
- `tsconfig.app.json`: フロントエンド用（`env.d.ts` + `src/client/**/*`。`__tests__` は除外）
- `tsconfig.node.json`: ビルドツール用（`@tsconfig/node20` 継承。`vite.config.*` / `vitest.config.*` / `playwright.config.*`）
- lib: `ESNext`, `DOM`, `DOM.Iterable`, `WebWorker`（Service Worker 用。実体は `src/client/serviceWorker.ts` で、
  vite-plugin-pwa が injectManifest 戦略でこれを SW としてビルドする）
- types: `google.maps`, `vite-plugin-pwa/client`

### ESLint設定 (`eslint.config.js`)

- flat config 形式（ESLint 10+）
- `pluginVue.configs['flat/essential']` + `vueTsEslintConfig()` を使用
- `@typescript-eslint/no-unused-vars`: warn（`_` プレフィックスは無視）
- `@typescript-eslint/no-explicit-any`: error
- `@typescript-eslint/no-empty-object-type`: error
- `@typescript-eslint/naming-convention`: error（対象は `src/client` 本体のみ。`__tests__` / `*.d.ts` は書き方が違うので対象外）
- 実行: `npm run lint`

## 10. プラグイン HTML ビュー

### コンポーネント構成

| ファイル | 役割 |
|---|---|
| `pages/views/plugin-html-view.vue` | メイン View（iframe srcdoc でプラグイン HTML を表示） |
| `pages/views/plugin-html-view-props.ts` | `PluginHtmlViewProps`（`KyouViewPropsBase` を拡張） |
| `pages/views/plugin-html-context-menu.vue` | コンテキストメニュー（GitCommitLog と同項目） |
| `pages/views/plugin-html-context-menu-props.ts` | `PluginHtmlContextMenuProps`（`= KyouViewPropsBase`） |
| `classes/use-plugin-html-view.ts` | View レベル Composable（コンテキストメニュー表示・crudRelayHandlers） |
| `classes/use-plugin-html-context-menu.ts` | コンテキストメニュー Composable |

### iframe テーマ連携

- `application_config.use_dark_theme` を `watch` し、変更時に iframe へ postMessage で通知
  - メッセージ形式: `{ gkill_theme: 'dark' | 'light' }`
  - 送信タイミング: iframe の `onload` イベント + `use_dark_theme` 変更時
- `sandbox="allow-scripts allow-forms"`（`allow-same-origin` を付けないことでセッション Cookie アクセスを禁止）
- iframe は `scrolling="no"` で自身のスクロールバーを非表示にし、スクロールを親コンポーネントに委譲

### iframe 高さ自動調整

- iframe 内コンテンツが `{ gkill_iframe_size: { width, height } }` を postMessage で送信
- 親は `e.source === iframe_ref.value.contentWindow` を検証してから `iframe_content_height` を更新
- `iframe height = iframe_content_height + 'px'`（コンテンツ高さ確定前は `80px` フォールバック）

---

## 11. ダッシュボード機能

### DashboardConfig クラス

定義: `src/client/classes/datas/config/dashboard-config.ts`

ダッシュボード画面の表示設定を保持する設定クラス。`ApplicationConfig.dashboard_json_data` にJSON文字列として格納され、デバイス非依存（DEVICE='ALL'）で保存される。

| フィールド | 型 | 説明 |
|---|---|---|
| `dashboard_mi_find_kyou_query` | `FindKyouQuery \| null` | ダッシュボード下部のMI一覧に適用する検索クエリ |
| `dashboard_dnote_find_kyou_query` | `FindKyouQuery \| null` | ダッシュボード上半分左のDnoteビューに適用する検索クエリ |

**静的メソッド:**

| メソッド | 説明 |
|---|---|
| `static parse(json: unknown): DashboardConfig` | JSONオブジェクトからDashboardConfigインスタンスを生成。旧フィールド `dashboard_default_find_kyou_query` を `dashboard_mi_find_kyou_query` へ後方互換マイグレーションする |
| `to_json(): Record<string, unknown>` | JSONシリアライズ用オブジェクトを返す |

**後方互換性:** 旧バージョンで保存された `dashboard_default_find_kyou_query` フィールドは、`parse()` 実行時に `dashboard_mi_find_kyou_query` として読み込まれる。

### ダッシュボードページ

定義: `src/client/pages/dashboard-page.vue` / `src/client/classes/use-dashboard-page.ts`

特定日のライフログを俯瞰する日次サマリー画面。`/dashboard` ルートに対応する。

**画面レイアウト:**

```
┌──────────────────────────────────────┐
│  ツールバー（日付ナビ・設定・ヘルプ）            │
├─────────────────┬────────────────────┤
│  DnoteView      │  GPSLogMap         │
│  （30vh、左半分） │  （30vh、右半分）     │
├─────────────────┴────────────────────┤
│  KyouListView（MI一覧、残り全高さ）           │
│  ※ dashboard_mi_find_kyou_query で絞込    │
└──────────────────────────────────────┘
                              [FABメニュー]
```

**主要機能:**
- 表示日の切替（前日・翌日・カレンダーピッカー）
- MI検索条件・Dnote検索条件は設定画面の「検索条件」ダイアログ（`edit-saved-find-query-dialog.vue`）の「ダッシュボード」セクションで設定
- FABメニューから全データ型の記録追加が可能
- Enter → KFTLダイアログ、Ctrl+V → クリップボード保存ダイアログ

### MiFindQueryEditorView / MiFindQueryEditorDialog

定義:
- `src/client/pages/views/mi-find-query-editor-view.vue` / `mi-find-query-editor-view-props.ts` / `mi-find-query-editor-view-emits.ts`
- `src/client/pages/dialogs/mi-find-query-editor-dialog.vue` / `mi-find-query-editor-dialog-props.ts` / `mi-find-query-editor-dialog-emits.ts`
- `src/client/classes/use-mi-find-query-editor-view.ts`
- `src/client/classes/use-mi-find-query-editor-dialog.ts`

既存の `find-query-editor-view.vue` が汎用Kyou向けであるのに対し、`mi-find-query-editor-view.vue` はMI（タスク）専用の検索条件エディタ。設定画面の「検索条件」ダイアログ（ダッシュボードのタスク検索条件）と保存済み検索条件の一覧管理ダイアログ（タスク検索条件）から呼び出される。

**対応フィルタ条件:**

| フィルタ | 説明 |
|---|---|
| チェック状態（`mi-extract-check-state-query`） | 完了/未完了/全件での絞り込み |
| ソート順（`mi-sort-type-query`） | 並び順の選択 |
| キーワード | 全文検索 |
| タグ | タグでの絞り込み |

打刻期間（TimeIs）・GPS位置（map-query）・時間帯の3節は、Mi のサイドバー（`mi-query-editor-sidebar.vue`）と揃えて画面から外してある。`generate_query()` は毎回 `new FindKyouQuery()` から組み直すため、該当フィールドは常にデフォルト値（すべてOFF）になる。

**クエリ反映タイミング:** 「保存」ボタン押下時のみ `emits('requested_apply', query)` を発行し、クエリを親コンポーネントに反映する（リアルタイム反映なし）。

### 設定の「検索条件」ダイアログ（EditSavedFindQueryDialog）

定義: `src/client/pages/dialogs/edit-saved-find-query-dialog.vue` / `edit-saved-find-query-dialog-props.ts` / `edit-saved-find-query-dialog-emits.ts` / `src/client/classes/use-edit-saved-find-query-dialog.ts`

検索条件にかかわる設定を1か所に集めたダイアログ（2026-09 までは「検索条件」「実行中」「ダッシュボード」の3つの別々のダイアログだった）。
見出し付きの3セクションを縦に並べ、適用・キャンセルは1組。見出しは h タグにしない（`useFloatingDialog` が本文の最初の見出しをダイアログの名前にするため）。

| セクション | 設定項目 | 編集先 |
|---|---|---|
| 検索ショートカット | ライフログ検索条件・タスク検索条件（保存済みの検索条件の一覧） | `saved_find_query_json_data`（下の SavedFindQueryConfig） |
| 実行中 | 「検索条件をカスタマイズする」チェック＋条件編集 | `playing_timeis_json_data`（下の PlayingTimeIsConfig） |
| ダッシュボード | 集計検索条件（`FindQueryEditorView`）・タスク検索条件（`MiFindQueryEditorView`） | `dashboard_json_data`（`DashboardConfig`） |

適用は他の設定の子ダイアログと同じく `cloned_application_config` へ組み立てるだけで、API は設定画面の「適用」が呼ぶ。
**渡すのは、このダイアログで触ったセクションだけ**（セクションごとに「編集した」フラグを持つ）。旧ダッシュボードダイアログは開いて適用しただけで
未設定（null）の条件を空の `FindKyouQuery` で上書きし、ダッシュボードのデフォルトの条件が使われなくなっていた。ダッシュボードの2つの条件も、
片方だけ触ったときはもう片方を元の値（null を含む）のまま渡す。

### PlayingTimeIsConfig クラスと実行中検索条件（ダッシュボード設定と同型）

定義:
- `src/client/classes/datas/config/playing-time-is-config.ts`（設定クラス。`playing_timeis_find_kyou_query: FindKyouQuery | null` を1本保持し、`parse()` / `to_json()` を持つ。null は「未設定＝従来どおり全リポジトリ対象」）
- `src/client/classes/api/find_query/generate-playing-timeis-query.ts`（適用の実体 `generate_playing_timeis_query()`。GkillAPI 非依存の同期純関数）
- 設定の「検索条件」ダイアログの「実行中」セクション（`use-edit-saved-find-query-dialog.ts`。Ryuu の関連情報アイテムと同じ「☑検索条件をカスタマイズする ＋ [検索条件]」形式で、チェックを外すと null＝未設定に戻る。`is_use_custom_find_kyou_query` は `current_playing_timeis_query !== null` の computed get/set。emit はダイアログの適用時のみでキャンセルで破棄される）
- `src/client/pages/views/find-time-is-query-editor-view.vue` + `src/client/pages/dialogs/find-time-is-query-editor-dialog.vue`（+ 各 props/emits / use-*。Mi 版と同型の専用エディタ。編集面はキーワード・タグ絞り込みトグル・タグの3ブロック。記録保管場所と記録タイプは選ばせず、`generate_query()` が `rep_types=["timeis"]` を設定する）

playing検索（Kyou付随の実行中表示 `info-base.ts` の `load_attached_timeis()`・実行中画面・KFTLの/end系終了候補検索 `generate-get-playing-timeis-kyous-query.ts`）の検索条件を `ApplicationConfig.playing_timeis_json_data`（EAVキー `PLAYING_TIMEIS_JSON_DATA`、DEVICE='ALL'）でカスタマイズできる。3経路すべてが `generate_playing_timeis_query()` を通る。

**適用の動作:** 保存クエリからコピーされるのは明示リストの6フィールドだけ（`keywords` / `words_and` / `words` / `not_words` / `tags` / `tags_and`。エディタの編集面と1:1。nullable値はnullガード付きコピー）。`playing_time`（非null）と `rep_types=["timeis"]` は呼び出し元が常に強制上書きする（記録タイプはカスタム条件の有無によらずTimeIs固定。サーバのタイプ系フィルタは和集合で、`playing_time` 非nullが既にTimeIsのrepへ絞っているため結果は変わらず、明示しているだけ）。**rep名での絞り込みは常に切る**（`reps=null`）―― 記録保管場所はエディタから外したので保存JSONの `reps` は無視するが、`new FindKyouQuery()` のデフォルトが `reps=[]`（有効・0件指定）なので明示的にnullにしないとサーバのrep名絞り込み（`find_filter.go` Step4）で常に0件になる。カスタム条件適用時のみ `apply_hide_tags` で非表示タグを反映する（未設定時は従来どおり適用しない）。カスタム条件で候補を絞ると、条件外の実行中TimeIsはKFTLの/endで終了できない（仕様）。Wear OS とサーバ内 KFTL の playing 検索は別系統のため、この設定は Web クライアントにだけ適用される。

### SavedFindQueryConfig クラスと保存済み検索条件（ダッシュボード設定と同型）

定義:
- `src/client/classes/datas/config/saved-find-query-config.ts`（設定クラス。`saved_rykv_find_kyou_querys` / `saved_mi_find_kyou_querys` の2リストを保持し、`parse()` / `to_json()` / `clone()` / `clone_items()` を持つ。各アイテムは `SavedFindQueryItem { id, title, find_kyou_query }`（Ryuu の関連情報クエリと同形式）。`parse()` は null・非オブジェクト・不正アイテムを空/除外にフォールバックする＝初回起動考慮）
- 設定の「検索条件」ダイアログの「検索ショートカット」セクション（`edit-saved-find-query-dialog.vue` + `use-edit-saved-find-query-dialog.ts`。「ライフログ検索条件」「タスク検索条件」の2ボタン）
- `src/client/pages/dialogs/edit-saved-find-query-list-dialog.vue` + `src/client/classes/use-edit-saved-find-query-list-dialog.ts`（一覧管理ダイアログ。**1コンポーネントを `query_type: 'rykv' | 'mi'` prop で2インスタンス化**。`useFloatingDialog` の storage_key に query_type を含めて位置/サイズ保存を分離。行UIは名前 text-field＋「検索条件を編集」＋上へ/下へ/削除、追加は他画面と揃えた右下FAB（`.position-fixed-saved-find-query`＝`position: absolute`。内側に positioned な祖先を作らないので包含ブロックがスクロール領域の外側 `.gkill-floating-dialog` になり、一覧をスクロールしても右下に固定される）でデフォルトクエリ `generate_default_query_for_rykv/for_mi` ＋デフォルト名の行を足す。クエリ編集は既存 `find-query-editor-dialog.vue`（rykv用）/ `mi-find-query-editor-dialog.vue`（mi用）を再利用）

ユーザ定義の検索条件に名前を付けて何個でも保存し、rykv/mi のサイドバーから呼び出せる機能。`ApplicationConfig.saved_find_query_json_data`（EAVキー `SAVED_FIND_QUERY_JSON_DATA`、DEVICE='ALL'＝全端末共有）に保存される。

**適用の入れ子（キャンセルが全階層で働く）:** クエリエディタの適用→一覧ダイアログのローカル行→一覧の適用→「検索条件」ダイアログのローカル `current_saved_find_query_config`→「検索条件」ダイアログの適用→`requested_apply_saved_find_query_struct` で `use-application-config-view.ts` の `cloned_application_config` へ→設定画面全体の「適用」で `update_application_config()` が一括送信（`location.reload()` で確定）。各段階で `clone()` を挟み、どの段階のキャンセルでも下位の編集が破棄される。

**サイドバーからの呼び出し:** `use-rykv-query-editor-side-bar.ts` / `use-mi-query-editor-sidebar.ts` の computed `saved_find_querys`（0件なら FAB ごと v-if 非表示）と `apply_saved_query(item)`。適用は `emits_default_query()` と同経路で、`item.find_kyou_query.clone()` に**列側の `query_id` を設定して** `query.value` を差し替え、`updated_query` を emit する（＝手編集と同じ扱い。ホットリロードONなら親が自動検索、OFFなら検索ボタンで実行）。保存条件由来の query_id を列へ持ち込むと「列×検索」で必ず守る条件が崩れるため、必ず列側を維持する。mi 側は全クリアと違い**ボード名も保存された条件が優先される**。FAB はサイドバー下端の sticky 検索バー（`.sidebar_header_wrap`、`overflow: visible` 化）に絶対配置で載せている（position:fixed ではないのでドロワー閉時に一緒に隠れる）。

**制約:** ライフログ用エディタ（`find-query-editor-view.vue`）にはカレンダー節が無いため、保存条件はカレンダー未使用（`calendar_start_time`/`calendar_end_time`=null）で保存される（期間指定はエディタにあるので保存可能）。サイドバーへ反映されるのは「サイドバーに表示される条件」がすべてで、保存された条件がそのまま優先される。タスク用は打刻期間・GPS位置・時間帯の3節がエディタにもサイドバーにも無いので、それらの絞り込みは保存も復元もされない（過去の保存条件に残っていても、サイドバーを次に触った時点の `generate_query()` でデフォルト値へ戻る）。

---

## 12. UX改善

### オフラインバナー

`App.vue` に `navigator.onLine` と `online`/`offline` イベントを監視するバナーを追加。ネットワーク切断時に `v-banner` でユーザーに通知する。

### ダイアログ＋ブラウザ履歴

`use-dialog-history-stack.ts` でダイアログの開閉をブラウザ履歴と連動：
- ダイアログ表示時に `history.pushState` で depth 付きエントリを追加
- ブラウザバックで最上位ダイアログを閉じる（depth比較でback/forwardを判別）
- ブラウザフォワードではダイアログを閉じない
- プログラマティック閉じ（Escape含む）時は履歴を巻き戻し
- 開閉のための戻る・進む（popstate）は vue-router に見せない。見せると、列の読み込み中表示（Vuetify のオーバーレイ）が
  出ている間に1枚閉じたとき、vue-router が戻るを取り消そうとしてもう1回戻り、残りのダイアログまで閉じる。
  ブラウザは `window` のリスナーを登録した順に呼ぶので、`router/index.ts` が `createWebHistory()` より前に
  `install_dialog_history_pop_listener()` を呼ぶ。URL が変わる戻る（履歴の長押しで別の画面まで戻る）は vue-router に渡す

公開API:

| 関数 | 用途 |
|---|---|
| `useDialogHistoryStack(show, { onClosed, onBack })` | ダイアログの `show` ref を履歴スタックに登録する。`onBack` は、ダイアログの中で1つ前の表示へ戻れるときだけ渡す。true を返すと、ダイアログを閉じずに履歴を元の位置へ戻す（「類似検索」のダイアログ。[ADR-0126](../adr/0126-similar-records-are-a-search-condition.md)） |
| `close_dialogs_above(show)` | そのダイアログより手前に開いたダイアログを、手前から順に全部閉じる |
| `close_dialog_via_history()` | **プログラムからダイアログを閉じるときの唯一の正しい手段**。約44のコンポーザブルが使う。`show.value = false` を直接書くと履歴とずれる |
| `close_top_dialog()` | 最上位のダイアログだけを閉じる |
| `install_dialog_history_pop_listener()` | popstate のリスナーを登録する。`router/index.ts` だけが、`createWebHistory()` より前に呼ぶ |
| `reset_dialog_history()` | 履歴スタックを初期化する。ページ遷移時に使う（`navigate_to_page`）。**ポートでホストしたビューからは呼ばない** —— モジュール共有なので、並べて開いている他のウィンドウまで一斉に閉じてしまう |

### 日付・数値のロケール対応

- `format_time()`: `Intl.DateTimeFormat` ベースでロケール別フォーマット + 曜日表示
- `format_number()`: `Intl.NumberFormat` ベースでロケール別桁区切り

### 空状態メッセージ

リスト表示（kyou-list-view, dnote-list-view 等）でデータ0件時に「表示できるデータがありません」メッセージを表示。

### フォームバリデーション

各追加ビュー（add-nlog, add-mi, add-ur-log, add-time-is, add-kc, add-tag, add-text, add-notification 等）の必須フィールドに `:rules` バリデーションを追加。Vuetify の `v-text-field` / `v-textarea` の `:rules` prop で空チェックを実装。

### レスポンシブデザイン

- `rykv-columns-view.vue` / `mi-columns-view.vue`: ナビゲーションドロワーの幅を `$vuetify.display.smAndDown` で画面幅に応じて切替（スマートフォンでは `100vw`）
- `rykv-view.vue`: 詳細ビュー（`.kyou_detail_view`）の `min-width` を `0` に変更し `max-width: 100vw` を追加。600px以下でフルワイド表示
- `kyou-list-view.vue`: `v-virtual-scroll` に `max-width: 100vw` を追加し、画像リスト幅が画面を超えないように制限

### スコープ付きキーボードショートカット Composable

各 View に対してスコープを限定したキーボードイベントリスナーを登録する Composable 群を `src/client/classes/` に定義している。

| Composable | ファイル | 説明 |
|---|---|---|
| `useScopedEnterForKFTL` | `use-scoped-enter-for-kftl.ts` | 対象 View にフォーカスがある状態で Enter キーを押すとメモ帳ダイアログを開く（文字を入れる欄とリンクの上を除く） |
| `useScopedCtrlVForClipboard` | `use-scoped-ctrl-v-for-clipboard.ts` | 対象 View 内が最後にクリックされた状態で Ctrl+V を押すとクリップボード保存ダイアログを開く |

これらは `onMounted` / `onBeforeUnmount` でドキュメントレベルのイベントリスナーを管理し、`rykv-columns-view.vue`・`mi-columns-view.vue`・`playing-time-is-view.vue` の各 composable から呼び出される。

### クリップボード保存ダイアログ（`save-clipboard-to-file-dialog.vue`）

`use-save-clipboard-to-file-dialog.ts` に主要ロジックを実装するフローティングダイアログ。既存の `POST /api/upload_files` を再利用し、ブラウザ Clipboard API で取得したデータを base64 変換してアップロードする。

| 機能 | 説明 |
|---|---|
| Clipboard API 読み取り | `navigator.clipboard.read()` で画像・テキスト・PDF 等を取得。優先度順（PNG > JPEG > ... > text/plain）で型を自動選択 |
| プレビュー | 画像は `URL.createObjectURL` でプレビュー表示、テキストは先頭5行を表示 |
| 保存済み判定 | SHA-256 ハッシュで前回保存と一致する場合は確認を促す。同一 Blob の二重保存を防止 |
| 連続保存 | 保存後もダイアログを閉じず、`save_btn` にフォーカスを戻して Enter で継続保存可能 |
| Ctrl+V ペースト | ダイアログが最後にクリックされた状態なら `paste` イベントを受け取り、クリップボードデータを自動更新して保存 |
| Enter キー保存 | テキスト入力フィールド外で Enter を押すと `save_or_confirm` を実行 |
| ファイル名自動生成 | `clipboard_YYYYMMDD_HHmmss.ext` 形式。折りたたみ UI で変更可能 |
| 保存先記憶 | 最後に選択した IDF リポジトリ名を `localStorage`（キー: `gkill_clipboard_save_last_rep_name`）に保存 |
| 「最後クリック」判定 | `mousedown` キャプチャリスナーで `.gkill-floating-dialog` を追跡し、ペースト・Enter 保存を自ダイアログのみに限定する |

### 未保存データ警告

KFTL テキストエリアに内容がある状態でページ離脱しようとすると `beforeunload` イベントで警告を表示。加えて、各ページ composable（use-rykv-page, use-mi-page, use-mkfl-page, use-playing-time-is-page, use-kyou-page, use-saihate-page）にも `beforeunload` ガードを追加し、ダイアログ表示中やロード中のページ離脱を防止。

### 二重送信ガード

確認ビュー・編集ビュー・コンテキストメニュー（タグ履歴からのクイック付与など）の送信系ハンドラは `is_requested_submit` ref を持ち、処理中の再入を先頭で弾く。連打やEnter長押しで同じ登録・削除が二重に走るのを防ぐ。`classes/use-*.ts` の45ファイルが実装している。

### 確認ダイアログのクローズは finally で行う

削除・更新の確認ダイアログは、リクエスト送出後に例外が出てもクローズまで必ず到達させる。クローズ（`emits('requested_close_dialog')`）と `is_requested_submit` の解除は `try` の中ではなく `finally` に置く。`try` の末尾に置くと「サーバには届いていて実際は消えているのに、例外でダイアログが閉じない」状態になる。

### コンテキストメニューの位置決め（`use-context-menu-position.ts`）

27個の `*-context-menu.vue` は位置を自前で計算しない。共通 composable が返す `menu_target`（`[clientX, clientY]`）を `<v-menu v-model="is_show" :target="menu_target" location="bottom start">` に渡し、Vuetify の connected location strategy に任せる。メニューの実寸を測ったうえで、はみ出す方向へ flip / shift される。

以前は各 composable が `left: min(innerWidth - 130, x)` / `top: min(max(50, innerHeight - (8 + 48 * 項目数)), y)` を25箇所にコピペしていた。幅130px は実際のリスト幅（実測79px）と無関係で、高さの項目数はテンプレートと手動で同期する不文律だったため、構成ツリー系（`*-struct-context-menu`）は実項目5個に対して `48 * 2` のまま下端ではみ出していた。またこのスタイル文字列は `{ }` で囲まれていたため Vue の `parseStringStyle` が `position: absolute` を捨てており、`.v-overlay`（`position: fixed`）の `left` / `top` だけが有効な状態だった。

`.gkill_context_menu_list { max-height: 70vh; overflow-y: scroll }`（`App.vue`）は残す。極端に項目が多いメニューの高さ上限として機能し、Vuetify はその上限込みの実高さに対して配置する。

### 並べ替え D&D の挿入線（`drag-drop-indicator.ts`）

並べ替えのドラッグ＆ドロップ（設定の構造ツリー6種 `use-foldable-struct.ts`、集計ビューの項目 `use-dnote-item-view.ts` / `use-dnote-item-list-view.ts` / `use-dnote-item-table-view.ts`、関連情報の編集画面 `use-ryuu-item-view.ts`）は、`classes/drag-drop-indicator.ts` で「どこに入るか」の線を出す。以前はドラッグ中の見た目がブラウザ標準の半透明の像だけで、どこに入るのか分からなかった（利用者報告）。

| 関数 | 役割 |
|---|---|
| `decide_drop_position(rect, client_y, accepts_inside)` | 対象の矩形とポインタの縦位置から `before` / `inside` / `after` を決める純関数。フォルダ（`accepts_inside`）は上1/3・中1/3・下1/3、それ以外は上下半分。境界は上側に含め、矩形の外は近いほうとして扱う |
| `show_drop_indicator(el, position)` / `hide_drop_indicator(el?)` | 線の付け外し。`el` を渡した `hide` はその要素の線だけを消す（子の行へ移ったあとに親の `dragleave` が届いても子の線を消さない） |
| `begin_drag_source(el)` / `end_drag()` | ドラッグを始めた要素を覚えて半透明にする／線と半透明を両方消す |
| `is_inside_drag_source(el)` | 自分自身とその子孫には線を出さない（フォルダを自分の子孫へは入れられない） |
| `is_leaving_element(e)` / `has_drag_type(e, type)` | `dragleave` が本当に外へ出たか／ドラッグ中の物がこの並べ替えのものか（`dragover` では `dataTransfer` の中身を読めないので種類 `gkill_struct_obj_json` / `gkill_dnote_item_id` / `gkill_ryuu_query_id` だけを見る） |

- **`dragover` の線と `drop` の挿入先を同じ判定で決める。** 両方が `decide_drop_position` を通る。構造ツリーは `resolve_drop_position` が行の見出し `.foldable_struct_header` の矩形で測る（開いたフォルダの `tr` は子孫の行まで含んだ高さなので、`tr` 全体で測ると3分割の境界が下へずれる）。以前は `drop` だけが `offsetY`（ポインタの下の一番内側の要素からの距離）と固定の行の高さ 24px で判定していて、線は下なのに上に入ることがあった
- **線は常に1本。** 「いま線を出している要素1つ」をモジュール変数に持ち、`show_drop_indicator` は前の線を消してからクラスを付ける。構造ツリーは数百ノードを再帰で描くので、リアクティブな状態を全ノードへ配らない。見た目は `App.vue` の `.gkill-drop-before` / `.gkill-drop-after`（inset の `box-shadow` で上辺・下辺に線。行の高さを動かさない）と `.gkill-drop-inside`（見出しを塗って枠で囲む）。`tr` の `box-shadow` / `opacity` を描かないブラウザがあるので、`tr` に付いたときは直下の `td` に描く
- **ドラッグを始めた要素は次のタスクで半透明にする。** `begin_drag_source` は `gkill-drag-source`（`opacity: 0.45`）を `setTimeout(…, 0)` で付ける。ドラッグ中に表示される画像は `dragstart` の時点の見た目から作られるので、同期で付けるとその画像まで薄くなる
- **後始末は window の capture で。** 初回に `window` の `drop` / `dragend` を capture で1回だけ登録し、`end_drag()` で線と半透明を消す。ドロップ先がこの仕組みの外でも、Escape やウィンドウの外で取り消しても線が残らない。各行の `@dragleave` / `@dragend` の登録も要る（無いと行の外へ出ても線が残る／取り消しで半透明が残る）
- D&D は `useDeviceKind().is_pc` のときだけ有効（`effective_draggable`）。タッチ端末はコンテキストメニューの「上へ / 下へ / フォルダへ移動」（`foldable-struct-move.ts`）で代替する

確かめるテスト: `drag-drop-indicator.test.ts`（判定・線の付け外し・イベントの判定）、`foldable-struct-drop-position.test.ts`（構造ツリーのフォルダ / 項目へのドロップ位置と、線を出さない場所）、`drag-drop-source-scan.test.ts`（テンプレートの形: 集計ビューの列を並べる `v-for` は `:key="listIndex"` のまま、構造ツリーの行は `.foldable_struct_header` と `@dragleave` / `@dragend` を持つ。どれも型チェックでもビルドでも検出できない）。

### 列の検索条件と新しいタグ（`use-registered-tag-column-filter.ts`）

利用者がその場で作ったタグを、開いているすべての列の検索条件へ足す。rykv とタスクの共通処理。

なぜ要るか。ライフログビューとタスクの列は「絞らない」という状態を持たない。デフォルトクエリは
`tags = null`（=未指定）ではなく、そのときの `check_when_inited` なタグ名の列挙として
**具体的な一覧として保存**され、列ごと localStorage に入る。したがって**タグが1つも無い時期に作られた列は
`tags = ["no tags"]` の1件に固定され、以後どれだけタグを作ってもその列だけは新しいタグが
加わらない**。その列で新しいタグを付けた記録を追加すると、サーバ検索でもその列だけへの追加でも
1件も通らず、記録が保存されているのに一覧から消える（エラーも警告も出ない）。

判断に使ってよいのは「そのタグがタグツリーに無かった」という決定可能な事実だけ。
既知のタグは利用者が意図的に外したのかもしれないので触らない。

| 決まりごと | 理由 |
|---|---|
| `tags === null` の列は触らない | もともと絞っていない |
| `tags_and === true` の列は触らない | 積が必ず空になる（`["no tags", "新タグ"]` を両方満たす記録は無い） |
| 既知判定は `emit` より**前に、同期で**行う | emit 先がタグツリーを更新してしまうと、届く頃には必ず「既知」になっていて検出できない |
| 1tick に複数のタグが来ても、列の書き換えと保存は1回 | メモ帳構文で複数行を一度に保存すると `registered_tag` が連続で飛ぶ |
| 書き込みは `run_with_sidebar_search_suppressed` の中で行う | サイドバーの自動で発生する `updated_query` を検索にしないため |
| 条件を足した列は再検索しない。同じ「再検索しない」処理の中で、フォーカス列なら `focused_query` を差し替え、列の条件を保存する（`onColumnsPatched`） | 目当ての記録は、このあと届く `registered_kyou` を受けた列への追加処理で表示される。保存しないと次回起動時だけ条件が古く戻り、`focused_query` が古いと次の検索で足したタグが消える（ADR-0424） |
| 親への `registered_tag` 中継は止めない | タグツリーの同期がこの emit に乗っている |

ポート画面で並べた他のウィンドウへは、変更バス（`classes/kyou-change-bus.ts`）で配る。

### 記録の追加で一覧を再検索しない（`reload-needed-notice.ts`）

rykv・タスクの列、記録ビュー、ダッシュボードは、記録を追加しても再検索しない。追加した記録はその場で列へ加え（`kyou-local-insert.ts` が判定）、
追加できない（列の条件を判定できない・記録が何行で出るか判定できない・再取得できない）ときは、
「追加した記録を画面に出すには、再読込してください」の通知（`MSG9000029`、info なので 2.5 秒で消える）を出す。
以前はその列（ダッシュボードは画面全体）をエラーを出さずに再検索していて、記録を1件足すたびに一覧が空になって待たされた（ADR-0424）。

| 決まりごと | 理由 |
|---|---|
| 通知は同時に1枚だけにする（モジュールに状態を1つ置く） | 列が複数・ポートで並べた画面・メモ帳構文の複数行で、同じ通知が同時に届く。フィードは info をまとめない |
| ダッシュボードは Mi リストと Dnote の記録の両方へ追加し、Dnote は手元の記録で集計し直す（300ms まとめる） | 以前は追加のたびにその日の記録を取り直していた |
| Mi リストのフッタの再読込ボタンを全体の取り直しにつなぐ | 通知が案内している操作。以前は処理がつながっておらず押しても何も起きなかった |
| 変更バスへの `reload_list` の発行は残す | 実行中（playing）と打刻メモ帳は今までどおり自分で取り直す |

### 読み込み中表示の遅延（`use-delayed-loading.ts`）

Kyou は種別を問わず表示のたびに API を1回呼び出すため、一覧では数十行が同時に読み込み中になる。ローカルサーバでは数十msで返るので、`useDelayedLoading(is_loading, delay_ms = 200)` を通し、読み込みが200msを超えたときだけインジケータを出す（`use-kyou-view.ts` の `show_loading_indicator`）。タイマーは `onScopeDispose` で片付けるので、仮想スクロールで行が使い回されても漏れない。

また KyouView は `kyou.id` が空の間（ReKyou / MiReKyou が参照先を取得している最中など）は日時を表示しない。`related_time` の初期値 `new Date(0)` がそのまま出ると 1970/01/01 が一瞬見えるため。参照先が見つからないときだけ終端メッセージ（`NOT_FOUND_REKYOU_TARGET_ERROR_MESSAGE`）を出す。
