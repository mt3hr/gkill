# client - Vue 3 フロントエンド

## 概要

gkill のフロントエンド。Vue 3 + Vuetify 4 + TypeScript で構築された PWA（Progressive Web App）。
Vite でビルドし、Go バックエンドにバイナリ埋め込みされて配信される。

## 技術スタック

- **フレームワーク**: Vue 3（Composition API）
- **UI ライブラリ**: Vuetify 4
- **言語**: TypeScript
- **ビルドツール**: Vite
- **ルーティング**: Vue Router
- **国際化**: vue-i18n（7言語対応）
- **PWA**: Service Worker によるオフライン対応・通知・Android の共有の受け取り

## ディレクトリ構造

```
client/
├── App.vue                  # ルートコンポーネント
├── main.ts                  # アプリケーションエントリポイント
├── i18n.ts                  # vue-i18n 初期化
├── export-main.ts           # HTML 出力用単一ファイルアプリのエントリポイント
├── export-i18n.ts           # HTML 出力用の埋め込みロケール最小 i18n
├── export-router-stub.ts    # HTML 出力用のスタブルーター
├── serviceWorker.ts         # Service Worker の本体（登録は main.ts）
├── global.d.ts              # グローバル型定義
├── classes/                 # TS ユーティリティ → classes/README.md
│   ├── api/                 # GkillAPI クライアント → classes/api/README.md
│   ├── datas/               # データモデル → classes/datas/README.md
│   ├── dnote/               # Dynamic Note → classes/dnote/README.md
│   ├── kftl/                # KFTL の行の分類（行ラベルの表示用） → classes/kftl/README.md
│   ├── dto/                 # DTO（2ファイル）
│   └── lantana/             # Lantana ユーティリティ（1ファイル）
├── pages/                   # Vue ページ → pages/README.md
│   ├── views/               # View コンポーネント（224 .vue）
│   └── dialogs/             # Dialog コンポーネント（125 .vue）
├── plugins/
│   └── vuetify.ts           # Vuetify プラグイン設定
├── router/
│   └── index.ts             # Vue Router 設定
├── assets/                  # 画像（気分の星・画像が無いときの代わり）
├── styles/
│   └── gkill-global.css     # 全画面共通の CSS
└── __tests__/               # テスト（unit/ と e2e/）→ ABOUT_TEST.md
```

## エントリポイント

### `main.ts`

アプリケーションの初期化:
- Vue 3 アプリケーション作成
- Vuetify 4 プラグイン登録
- Vue Router 登録
- vue-i18n 登録
- カスタム `v-long-press` ディレクティブ登録
- Service Worker の登録（`virtual:pwa-register` の `registerSW()`）

### `App.vue`

ルートコンポーネント。`<router-view>` でページを切り替え。

### `i18n.ts`

vue-i18n の初期化。`src/locales/` の7言語 JSON ファイルを読み込む。

### `serviceWorker.ts`

Service Worker の本体。画面のファイルの事前キャッシュ、API の応答のキャッシュ、プッシュ通知の表示、
別の端末で更新された記録のキャッシュの削除、Android の共有（Web Share Target）の受け取りを行う。

## ルーティング（14ルート）

`router/index.ts` で定義:

| パス | 名前 | ページ | 説明 |
|-----|------|-------|------|
| `/` | login | `login-page.vue` | ログインページ |
| `/kftl` | kftl | `kftl-page.vue` | KFTL テキストエディタ |
| `/mi` | mi | `mi-page.vue` | Mi（タスク）管理 |
| `/rykv` | rykv | `rykv-page.vue` | Rykv（レビュー）— Kyou の閲覧・検索・編集 |
| `/kyou` | kyou | `kyou-page.vue` | 記録1件の詳細（`kyou_id` で指定した記録を開く） |
| `/mkfl` | mkfl | `mkfl-page.vue` | 打刻メモ帳（KFTL の入力欄と、実行中の打刻の一覧） |
| `/playing` | playing | `playing-time-is-page.vue` | 実行中の打刻の一覧 |
| `/dashboard` | dashboard | `dashboard-page.vue` | ダッシュボード（日次サマリー・集計・GPS・タスク） |
| `/rudbeckia` | rudbeckia | `rudbeckia-page.vue` | ポート。4画面をウィンドウとして並べる単一画面（開発コード rudbeckia） |
| `/simple_record_view` | simple_record_view | `simple-record-view-page.vue` | 記録ビュー。新しいアカウントのデフォルト画面（ADR-0423）。画面切り替えメニューには載せない |
| `/saihate` | saihate | `saihate-page.vue` | さいはて（記録の追加だけができる画面） |
| `/set_new_password` | set_new_password | `set-new-password-page.vue` | 新パスワード設定 |
| `/register_first_account` | register_first_account | `register-first-account-page.vue` | 初回アカウント登録（旧 `/regist_first_account` からリダイレクト） |
| `/shared_page` | shared_page | `shared-page.vue` | Kyou 共有ページ |

これに加えて、コンポーネントを持たない **リダイレクト専用ルートが2つ** ある:
`/regist_first_account` → `/register_first_account`、`/shared_mi` → `/shared_page`（どちらもクエリを引き継ぐ）。
**旧パスの転送はルータの `redirect` で行うこと** ―― `<script setup>` に top-level await のあるページの
setup から `router.replace` すると、初回ナビゲーションが完了しなくなる。

## 設計パターン

### Composable パターン

各コンポーネントのロジック（リアクティブ状態、メソッド、計算プロパティ）は
`classes/use-*.ts` の Composable 関数に分離:

```
xxx-view.vue          ← テンプレート + スタイル
  └── use-xxx-view.ts ← ロジック（Composable）
```

### Props / Emits 分離

多くのコンポーネントで Props と Emits を別ファイルに分離:
```
xxx-view.vue
xxx-view-props.ts
xxx-view-emits.ts
```

### Dialog / View 分離

操作は View（インライン表示）と Dialog（モーダル表示）の2つの形態で提供:
```
views/add-kc-view.vue      ← View 版
dialogs/add-kc-dialog.vue  ← Dialog 版（View をラップ）
```

### カスタムディレクティブ

- `v-long-press`: ロングプレスイベント。モバイル対応のコンテキストメニュー表示に使用

## plugins/

### `vuetify.ts`

Vuetify 4 のプラグイン設定:
- テーマ設定
- 表示言語の設定（コンポーネントとディレクティブは `vite-plugin-vuetify` が自動で import するので、ここでは登録しない）
- アイコン設定

## router/

### `index.ts`

Vue Router の設定。`createWebHistory` を使用した HTML5 History モード。
画面のルート14と、リダイレクト専用のルート2を定義。画面のファイルは、開いたときに読み込む。

## ビルド

```bash
# 開発サーバ起動（フロントエンドのみ）
npm run dev

# 本番ビルド（型チェック + Vite ビルド）
npm run build

# ESLint
npm run lint
```

ビルド結果は `build/web/` に出力され、`npm run install_server` で `src/server/gkill/api/embed/html/` にコピーされる。

## 関連ドキュメント

- [classes/README.md](classes/README.md) — TypeScript ユーティリティ
- [classes/api/README.md](classes/api/README.md) — GkillAPI クライアント
- [classes/datas/README.md](classes/datas/README.md) — データモデル
- [classes/dnote/README.md](classes/dnote/README.md) — Dynamic Note システム
- [classes/kftl/README.md](classes/kftl/README.md) — KFTL の行の分類
- [pages/README.md](pages/README.md) — ページ・ビュー・ダイアログ
