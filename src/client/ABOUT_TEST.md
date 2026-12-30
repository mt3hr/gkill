# client テスト仕様

## 概要

Vue 3 フロントエンドのテスト。ユニットテスト（3051テスト宣言、273ファイル）と E2E テスト（242テスト宣言、61ファイル）の合計3293テスト宣言で、API クライアント、データモデル、パーサ、Composable、ルーター、i18n、Service Worker、全14ルート + CRUD操作フロー + 設定機能テスト + 回帰テスト + クリップボード保存機能テスト + ダッシュボード機能テスト + Markdown/Mermaid表示 + トレンドグラフ集計 + 相関グラフの統計計算をカバーする。

## テストフレームワーク

- **ユニットテスト**: Vitest（jsdom 環境）
- **E2E テスト**: Playwright（baseURL は `GKILL_E2E_BASE_URL`＝**gkill_server** のURL。デフォルト `http://localhost:9999`、タイムアウト60秒）。
  Vite は `/api` プロキシ用に起動するだけで、画面は `go:embed` された `embed/html` から gkill_server が配信する。
  ポートは `run-e2e.mjs` が空きポートを自動で取得するので固定値ではない

## ディレクトリ構成

```
src/client/__tests__/
├── unit/                    # ユニットテスト (3051テスト宣言, 273ファイル)
│   ├── api/                 #   GkillAPI クライアント
│   ├── classes/             #   ユーティリティクラス (94ファイル, router-pop-listener-order / click-default-action / task-check-version / settings-views-source-scan / kyou-view-relay / gkill-tx / cascade-delete-kyou / confirm-dialog-close / edit-view-no-update-check / markdown-to-html / mermaid-render / use-dialog-history-stack / delayed-loading / foldable-struct-move / foldable-struct-check / kyou-content-text / use-context-menu-position / use-device-kind / linkify-text / application-config-update-fields-scan / dialog-autofocus / kyou-view-height-source-scan / mi-board-column-layout / mi-board-names / use-application-config-view / share-target-dedup 含む)
│   ├── datas/               #   データモデル (36ファイル, dashboard-config / saved-find-query-config / playing-time-is-config / mi-re-kyou / append-not-found-tags 含む)
│   ├── dnote/               #   D-note モジュール (14ファイル, trend-aggregator.test.ts 含む)
│   ├── kftl/                #   KFTL 行分類器と送信経路 (8ファイル)
│   ├── composables/         #   Vue Composable (106ファイル, mi-kyou-view / edit-mi-board-struct-element-dialog / struct-element-description / kyou-view / idf-kyou-view / re-kyou-view / mi-re-kyou-view / save-clipboard-to-file-dialog / rykv-view-search-routing / mi-view-search-routing / rykv-sidebar-saved-query-apply / mi-sidebar-saved-query-apply / mi-board-query / foldable-struct-selected-items / foldable-struct-update-check / kyou-list-view-loading / sidebar-child-query-sync-emission / kyou-list-view-scroll-to / rep-query-summary-detail / find-query-editor-dialog-default-signal / plugin-html-view / ryuu-relay-chain / export-and-share-dialogs / mi-columns-export-guards 含む)
│   ├── router.test.ts       #   ルーター (14ルート, dashboard・記録ビュー含む)
│   ├── i18n-completeness.test.ts  #  i18n 完全性 (7ロケール)
│   └── service-worker.test.ts     #  Service Worker
├── e2e/                     # E2E テスト (242テスト宣言, 61 specファイル + auth.setup.ts / global-setup.ts / global-teardown.ts / e2e-credentials.ts / check-server.ts / free-port.mjs)
│   ├── helpers.ts           #   初回登録 + ログイン
│   ├── crud-helpers.ts      #   KFTL送信、ナビゲーション、コンテキストメニュー、FAB
│   ├── check-server.ts      #   サーバヘルスチェック
│   └── run-e2e.mjs          #   テストランナー（gkill_server 自動起動・停止）
└── helpers/                 # テストヘルパー
    ├── factory.ts           #   テストデータファクトリ
    ├── mock-api.ts          #   API モック
    └── setup-i18n.ts        #   i18n セットアップ
```

## テスト内容

### ユニットテスト（3051テスト宣言、273ファイル）

| カテゴリ | テスト数（概算） | 内容 |
|---------|----------------|------|
| GkillAPI | 多数 | 全11データ型の CRUD、設定、共有、セッション管理 |
| データモデル | 36ファイル | 各データ型の生成・代入・シリアライゼーション（DashboardConfig / MiReKyou 含む）+ タグ付与の横断検証 |
| D-note | 14ファイル | 述語関数、キー取得、集計ターゲット（TimeIs の合計・平均滞在時間の表示文字列が、HTML タグではなく本物の改行で2行に割れること）、アグリゲータ、集計リストの並べ替え（dnote-list-sort）、トレンドグラフ集計（trend-aggregator）、相関グラフの統計・ペア対応付け（correlation-aggregator）、集計の設定画面の選択肢が表示言語の切り替えに追随すること（pulldown-menu-locale） |
| KFTL 行分類器・送信経路 | 8ファイル | 行の分類と行ラベル、型判定、サーバ解析→送信→再取得の経路（解釈と書き込みはサーバ。ADR-0507） |
| Composable | 106ファイル | 追加/編集ビュー、構造要素の編集（6本の apply() が説明を渡し直すこと・ボードの要素編集ダイアログの show / hide / Escape・ボードのダブルクリックと存在しない id）、コンテキストメニュー、削除確認、クリップボード保存、ページ/クエリ Composable、Kyouビュー（未取得時の日時非表示・読み込み中表示）、IDFKyouビュー（Markdown表示）、ReKyou / MiReKyou ビュー（参照先なしの終端状態、参照先の更新通知での再取得）、Dnote 中継チェーン（`requested_reload_kyou` が親まで届くこと）、Dnote 推移グラフの空の点でのホバー防止と編集画面で集計しないこと、Ryuu 中継チェーン（中継18件が親まで届き、フォーカス2件は通さないこと）、プラグイン本文の iframe 受け渡し（ローダーの合図を待ってから本文を挿入すること・iframe 内のダブルクリックを親で発火し直すこと）、rykv/mi の列×検索ルーティング（検索結果が検索した列に届き最後の条件が優先されること、フォーカス切替のflush中に届く自動発生のupdated_queryを検索にしないこと）、mi ボード選択のフォーカス列追随、KyouListView のローディング表示と `scroll_to` リトライの古い世代の破棄・上限打ち切り、サイドバー子クエリビュー（TimeIs/Map/Calendar）の「props同期ではemitしない」原則、RepQuery のプロファイル×記録分類→記録先詳細算出（例外後も loading が復帰して算出が動き続けること）、検索条件エディタダイアログの初期値規則（query_id空=未セットの状態を上書きしないこと）、mi サイドバー/検索条件エディタの `inited` 集約（画面から外した節のフラグを残すと読み込み中の表示のまま止まるため、フラグ集合を固定する）、パスワードリセットリンク表示（URLにuser_idを載せること・有効期限の表示と期限切れ判定・リンク再発行）と自分自身のアカウント判定、新しく作ったタグを開いている列の検索条件へ足す経路（既知のタグは触らない・`tags_and` の列は対象外・1tickに複数来ても再取得は1回）、ZIPの中をたどるダイアログ（フォルダのエントリが無いZIPでも階層を導出する・画像/テキスト/メディアの巡回が両端で止まる）、プラグイン設定ダイアログ（iframe からの保存依頼を親が代わりに行う経路。`e.source` を緩めると無関係なウィンドウから設定を書き換えられる）、HTML 出力ダイアログ・共有入口ダイアログ・詳細ペイン寸法・出力用 i18n、出力 Mi のボード追加・D&D 抑止ガード |
| ルーター | 1ファイル | 14ルートの定義と遷移（dashboard・記録ビュー含む） |
| i18n | 1ファイル | 7ロケールのキー完全性 |
| Service Worker | 1ファイル | Workbox プリキャッシュ、POST キャッシュ、プッシュ通知、`/zip_cache/.*` denylist |
| ユーティリティ | 94ファイル | deep-equals, settings-views-source-scan（設定画面の接続処理をソーススキャンで固定: ボードのコンテキストメニュー「編集」の emit と受け取る側、曜日ボタンの variant / aria-pressed、記録保管場所の「最初からチェックを入れる」のラベル）, format-date-time, looks-like-url, long-press, save-as, delete-gkill-cache, markdown-to-html, mermaid-render, use-dialog-history-stack, delayed-loading, foldable-struct-move, foldable-struct-check（チェックツリーへの単一パス適用が旧実装＝項目ごと全件スキャンと等価であること。O(項目数×ノード数)化するとrep数百の環境で列フォーカス切替が数秒止まる）, kyou-content-text, kyou-view-relay（イベント中継ハンドラの網羅）, gkill-tx（複数書き込みを tx_id でまとめて commit_tx で確定する共通ヘルパ。work の失敗・throw・commit の失敗のどれでも discard_tx すること）, cascade-delete-kyou（Kyou削除の連鎖削除。全件を同じ tx_id で送り commit_tx を1回だけ呼ぶこと、1本でも失敗したら discard して deleted_ids が空になること）, use-confirm-delete-kyou-view, nlog-amount（支出の金額と「支出 / 収入」）, kc-num-value（数値記録の数値欄の読み取り）, notification-service-state（通知サービスがオフのとき、知らせることと登録しないこと）, confirm-dialog-close（確認ダイアログが例外時も閉じる）, edit-view-no-update-check（更新なし判定に関連日時を含める）, use-context-menu-position（コンテキストメニューの座標ターゲット）, kyou-reload（再取得の手順と同時リクエストを1つにまとめること）, use-kyou-list-view-dialog（DNote から開く一覧ダイアログの伝播）, relay-bundle-source-scan（`v-on` の中継ハンドラと `@` の二重登録をソーススキャンで検出）, use-device-kind（PC / タブレット / スマートフォンの判定とシングルトン性）, linkify-text（本文中URLのセグメント分割）, application-config-update-fields-scan（設定保存で渡し漏れている項目をソーススキャンで検出。漏れると保存のたびにゼロ値へ戻る）, dialog-autofocus（ダイアログを開いたときのフォーカス先選び。ヘッダのチェックボックスや readonly の日付欄を選ばないこと）, kyou-view-height-source-scan（行ではない場所にパーセントの高さを渡していないこと。渡すと MiReKyou の参照先が消える）, mi-board-column-layout（Miボードの列見出しの高さが定数とCSSで一致していること）, mi-board-names（ボード名プルダウンの並びを ApplicationConfig のボードツリー順に揃えること・ツリーのルート行のクリックでボードを開かないこと。サーバのボード一覧はマップ反復順で返るので順序を持っているのは設定だけ）, use-application-config-view（子ダイアログの適用が props を書き換えないこと・ロケール/テーマがキャンセルで戻ること）, share-target-dedup（Android共有の重複確認用の記録。再配送と意図的な再共有は内容から区別できないので、内容の完全一致と24時間で確認する）, explicit-logout-mark（「明示的にログアウトした」ことを示すフラグ。clear_browser_datas でもフラグだけは残ること、ログアウトを呼ぶ経路がすべてフラグを書くことのソーススキャン、フラグが無ければ同じ PC の自動ログインを問い合わせてセッションが返れば成功として渡し、フラグがあれば問い合わせないこと、問い合わせ中は is_logging_in が true になり、成功したら画面を移るまで true のままで、対象なし・拒否・通信失敗で false に戻ること、問い合わせ中は手動のログインを重ねて送らないこと。ADR-0715）, register-first-account-password（初回登録画面で「同じPCならパスワード不要」にチェックを付けたら、パスワード欄を両方空欄で進められること・片方だけ空欄やチェックなしの空欄は止めること・チェック欄はこの PC を指すアドレスで開いたときだけ使えること・許可のフラグはパスワードの設定（リセットトークンを使い切る）より前に付けること。ADR-0715）, check-auth-login-page（ログイン画面ではセッション無効によるログイン画面への移動を止めること。ログイン失敗も同じエラーコードを通るので、移動すると出したばかりのエラー表示がページごと作り直されて消える）, use-gkill-message-feed（画面右上のエラー / メッセージのフィード。エラーと warning は閉じるまで残り info だけ自動で消えること・同じエラーの連打が ×N にまとまること・reason / kind からヒントが付くこと・null と中断は出さないこと・どこでも処理されなかった例外がコード付きで出ること・コピー用テキスト）, error-hints（`error_kind` / `reason` → ヒントの i18n キー。使う値が Go 側の `error_kind.go` / `error_reason.go` と一致し、全キーが ja / en に実在すること）, convention-source-scan（**661ファイルの保守のための一斉点検の結果が崩れないことの確認**。`autofocus` をあちこちの view に書いていない・`:draggable` が `is_pc` 由来である・`.reload(true)` を手書きしていない・中継ハンドラを `@` で展開していない・ダイアログの `<script setup>` にロジックを残していない・中断判定を手書きしていない・表示文字列に HTML タグのリテラルを埋めていない（`format_duration` の `<br>` が Dnote の集計リストと相関グラフでタグのまま見えていた。区切りは本物の改行にして、改行として見せたい集計リストだけが `white-space: pre-line` で opt-in する）、をソーススキャンで検出。検出用の正規表現自体もインラインの見本で確かめてあるので、スキャンが何も検出できないまま成功することがない）, abort-error（中断判定の実体。20箇所の手書きを集約した先なので、ここが間違うと全箇所が同時に正しく動かなくなる。Chrome/Firefox で文言が違うのでメッセージで見るしかない）, web-push-key（VAPID公開鍵の base64url → バイト列。6ページ分の重複を集約した先）, service-worker-webmanifest-route-source-scan（PWA の manifest 専用ルートが precacheAndRoute より先に登録され、ネットワークを先に見る戦略になっていること。後ろにあると precache の古い manifest が返り続け、theme_color やアイコンを変えても端末へ永久に届かず、ホーム画面から入れ直しても直らない）, use-gkill-message-feed-view（フィード表示の role / 色 / コピーの prompt フォールバック）, global-exception-feed（`main.ts` の例外処理の登録。中断と ResizeObserver の通知は出さず、それ以外はフィードへ）, tx-bundle-source-scan（複数書き込みの保存経路が `run_in_tx` と `tx_id` を通ることをソーススキャンで固定。単発書き込みは許可リスト）, choose-ui-locale（画面の表示言語の決め方。設定で選んだ言語が無ければ `en-US` のような地域付きのブラウザの言語から主言語を取り、7言語のどれでも Windows の言語に合う言語で開くこと・繁体字の中国語も zh で開くこと・どれにも当てはまらなければ英語。以前は Cookie が無いと ja を書き込んでいて、英語の PC でも必ず日本語で開いた） |

### E2E テスト (242テスト宣言, 61 specファイル)

全14ルートを Playwright で検証。CRUD操作フロー（KFTL記録→追加→編集→削除→閲覧）、認証フロー（ログイン/ログアウト/初回登録）、KFTL TimeIs終了全バリエーション、履歴・リポスト表示、Mi操作（ボード間移動/完了状態/共有）、サーバ設定/ユーザ設定の機能テスト、修正済みバグの回帰テスト、ダッシュボード画面（日付ナビゲーション、FAB、設定ボタン）、ポート画面（ウィンドウとして開く4画面）をカバー。

> **ZIPの中をたどるダイアログは E2E では見ていない。** テスト用のZIPをサーバ側に用意する必要があるため、
> フォルダ階層の導出とビューワーの巡回はユニットテスト
> （`unit/composables/browse-zip-contents-dialog.test.ts`）でカバーしている。
> ファイル一覧はここには置かない（[pages/ABOUT_TEST.md](pages/ABOUT_TEST.md) が spec 単位で持つ）。

## 設定ファイル

- `vitest.config.ts` — ユニットテスト設定（jsdom, Vue 3 対応）
- `playwright.config.ts` — E2E テスト設定

## 実行方法

```bash
# 全フロントエンドテスト
npm run test_client

# ユニットテストのみ
npm run test_client_unit

# E2E テストのみ
npm run test_client_e2e
```

## 関連ドキュメント

| サブディレクトリ | テスト仕様 |
|----------------|-----------|
| `classes/` | [classes/ABOUT_TEST.md](classes/ABOUT_TEST.md) |
| `classes/api/` | [classes/api/ABOUT_TEST.md](classes/api/ABOUT_TEST.md) |
| `classes/datas/` | [classes/datas/ABOUT_TEST.md](classes/datas/ABOUT_TEST.md) |
| `classes/dnote/` | [classes/dnote/ABOUT_TEST.md](classes/dnote/ABOUT_TEST.md) |
| `classes/kftl/` | [classes/kftl/ABOUT_TEST.md](classes/kftl/ABOUT_TEST.md) |
| `pages/` | [pages/ABOUT_TEST.md](pages/ABOUT_TEST.md) |
