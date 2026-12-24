# classes - TypeScript ユーティリティクラス

## 概要

フロントエンドのビジネスロジック、Vue Composable 関数、データモデル、API クライアントを集約するディレクトリ。
Vue コンポーネント（`pages/`）から使用されるロジック層。

## ディレクトリ構造

```
classes/
├── (ルートファイル 439個)        # use-*.ts Composable + ユーティリティ
├── api/                        # GkillAPI クライアント → api/README.md
├── datas/                      # データモデル → datas/README.md
├── dnote/                      # Dynamic Note システム → dnote/README.md
├── kftl/                       # KFTL パーサ → kftl/README.md
├── dto/                        # DTO（2ファイル）
└── lantana/                    # Lantana ユーティリティ（1ファイル）
```

## ルートファイル: Composable 関数群

Vue 3 の Composable パターン（`use-*.ts`）でコンポーネントのロジックを分離。
各 `use-*.ts` ファイルは対応する Vue コンポーネントのロジック（リアクティブ状態、メソッド、ライフサイクル）を提供する。

### データ追加系 Composable

| ファイル | 対応コンポーネント |
|---------|------------------|
| `use-add-kc-view.ts` / `use-add-kc-dialog.ts` | KC 追加 |
| `use-add-lantana-view.ts` / `use-add-lantana-dialog.ts` | Lantana 追加 |
| `use-add-mi-view.ts` / `use-add-mi-dialog.ts` | Mi 追加 |
| `use-add-nlog-view.ts` / `use-add-nlog-dialog.ts` | Nlog 追加 |
| `use-add-time-is-view.ts` / `use-add-time-is-dialog.ts` | TimeIs 追加 |
| `use-add-ur-log-view.ts` / `use-add-ur-log-dialog.ts` | URLog 追加 |
| `use-add-tag-view.ts` / `use-add-tag-dialog.ts` | Tag 追加 |
| `use-add-text-view.ts` / `use-add-text-dialog.ts` | Text 追加 |
| `use-add-notification-view.ts` / `use-add-notification-dialog.ts` | Notification 追加 |
| `use-add-notification-for-add-mi-view.ts` | Mi 追加時の Notification |
| `use-add-rep-view.ts` | リポジトリ追加 |
| `use-add-ryuu-item-view.ts` | Ryuu アイテム追加 |

### データ編集系 Composable

| ファイル | 対応コンポーネント |
|---------|------------------|
| `use-edit-kc-view.ts` / `use-edit-kc-dialog.ts` | KC 編集 |
| `use-edit-kmemo-view.ts` / `use-edit-kmemo-dialog.ts` | Kmemo 編集 |
| `use-edit-lantana-view.ts` / `use-edit-lantana-dialog.ts` | Lantana 編集 |
| `use-edit-mi-view.ts` / `use-edit-mi-dialog.ts` | Mi 編集 |
| `use-edit-nlog-view.ts` / `use-edit-nlog-dialog.ts` | Nlog 編集 |
| `use-edit-time-is-view.ts` / `use-edit-time-is-dialog.ts` | TimeIs 編集 |
| `use-edit-ur-log-view.ts` / `use-edit-ur-log-dialog.ts` | URLog 編集 |
| `use-edit-idf-kyou-view.ts` / `use-edit-idf-kyou-dialog.ts` | IDFKyou 編集 |
| `use-edit-re-kyou-view.ts` / `use-edit-re-kyou-dialog.ts` | ReKyou 編集 |
| `use-edit-tag-view.ts` / `use-edit-tag-dialog.ts` | Tag 編集 |
| `use-edit-text-view.ts` / `use-edit-text-dialog.ts` | Text 編集 |
| `use-edit-notification-view.ts` / `use-edit-notification-dialog.ts` | Notification 編集 |
| `use-edit-ryuu-item-view.ts` / `use-edit-ryuu-dialog.ts` | Ryuu 編集 |

### 削除確認系 Composable

| ファイル | 対応コンポーネント |
|---------|------------------|
| `use-confirm-delete-kyou-view.ts` | Kyou 削除確認（`cascade-delete-kyou.ts` 経由で連鎖削除） |
| `use-confirm-unknown-mi-board.ts` | まだ実在しないボード名を保存する前の確認処理（Mi/MiReKyou の追加・編集、KFTL、ボード間D&D の6経路で共有） |
| `use-confirm-delete-idf-kyou-dialog.ts` | IDFKyou 削除確認 |
| `use-confirm-delete-tag-view.ts` / `use-confirm-delete-tag-dialog.ts` | Tag 削除確認 |
| `use-confirm-delete-text-view.ts` / `use-confirm-delete-text-dialog.ts` | Text 削除確認 |
| `use-confirm-delete-notification-view.ts` / `use-confirm-delete-notification-dialog.ts` | Notification 削除確認 |
| `use-confirm-re-kyou-view.ts` / `use-confirm-re-kyou-dialog.ts` | ReKyou 確認 |

### 表示系 Composable

| ファイル | 対応コンポーネント |
|---------|------------------|
| `use-kyou-view.ts` / `use-kyou-list-view.ts` | Kyou 表示 / 一覧 |
| `use-kyou-list-view-dialog.ts` | Kyou 一覧ダイアログ（DNote から開く）。保持しているリストを自分で取り直し、rykv ダイアログも自分でホストする |
| `use-kc-view.ts` / `use-kmemo-view.ts` | KC / Kmemo 表示 |
| `use-lantana-view.ts` / `use-mi-kyou-view.ts` | Lantana / Mi の記録表示 |
| `use-mi-view.ts` / `use-mi-columns.ts` | 普段使う mi の外側のビュー（アプリバー・編集ダイアログ群・FAB・ヘルプ）／ mi のボードの列の処理。`use-rykv-view.ts` / `use-rykv-columns.ts` と対称 |
| `use-nlog-view.ts` / `use-ur-log-view.ts` | Nlog / URLog 表示 |
| `use-time-is-view.ts` / `use-idf-kyou-view.ts` | TimeIs / IDFKyou 表示 |
| `use-re-kyou-view.ts` / `use-git-commit-log-view.ts` | ReKyou / GitCommitLog 表示 |
| `use-tag-view.ts` / `use-text-view.ts` / `use-notification-view.ts` | Tag / Text / Notification 表示 |
| `use-mi-kyou-view.ts` | Mi の Kyou 表示 |

### ページ系 Composable

| ファイル | 対応ページ |
|---------|-----------|
| `use-login-page.ts` / `use-login-view.ts` | ログインページ |
| `enter-after-login.ts` | ログインで受け取ったセッションを保存し、設定を1回取得してからデフォルト画面へ移る `enter_after_login`。ログイン画面と初回登録画面の共通 |
| `use-kftl-page.ts` / `use-kftl-view.ts` | KFTL エディタ。`use-kftl-view.ts` はタブのホストも兼ねる（送信対象タブは `do_submit()` の引数で渡す。確認ダイアログを開いている間にタブを切り替えても、別のタブの内容を送らないため）。保存マーカーの自動送信の入口は textarea の `@input` とテンプレート貼り付けの2つで、テンプレートは watch のフラグを使わず直接判定を呼ぶ |
| `use-kftl-dialog-host.ts` | メモ帳ダイアログの一覧（開いているウィンドウ）。スロット番号は空いている最小のものを払い出す ―― `useFloatingDialog` の保存キーとカスケード量がこれで決まる。上限8枚 |
| `use-kftl-tabs.ts` | KFTL のタブを持つ**共有シングルトン**ストア。`/mkfl` ではインラインの KFTLView と playing 側のメモ帳ダイアログが同時にマウントされるので、インスタンスごとに配列を持つと片方の古い配列でもう片方のタブが消える。独立した `effectScope(true)` で作る（setup 直下に watch を登録すると最初のコンポーネントの unmount で保存が止まる）。送信中のタブ id の排他（`try_begin_submit` / `end_submit`）もここが持つ ―― 送信中フラグはビューごとなので、ウィンドウをまたいだ二重送信を止められるのはここだけ |
| `use-mi-page.ts` | Mi ページ |
| `use-kyou-page.ts` | Kyou ページ |
| `use-rykv-page.ts` / `use-rykv-view.ts` / `use-rykv-columns.ts` | Rykv ページ（ビューは外側のビューと列の子に分かれている） |
| `use-mkfl-page.ts` / `use-mkfl-view.ts` | Mkfl ページ |
| `use-playing-time-is-page.ts` / `use-playing-time-is-view.ts` | 稼働中 TimeIs |
| `use-saihate-page.ts` | Saihate ページ |
| `use-shared-page.ts` / `use-shared-mi-page.ts` | 共有ページ |
| `use-set-new-password-page.ts` / `use-set-new-password-view.ts` | パスワード設定 |
| `use-register-first-account-page.ts` / `use-register-first-account-view.ts` | 初回アカウント登録 |

### DNote 系 Composable

| ファイル | 説明 |
|---------|------|
| `use-dnote-view.ts` | DNote メインビュー |
| `use-dnote-item-view.ts` / `use-dnote-item-list-view.ts` | DNote アイテム |
| `use-dnote-item-table-view.ts` / `use-dnote-list-table-view.ts` | DNote テーブル |
| `use-dnote-list-view.ts` | DNote リスト |
| `use-add-dnote-item-view.ts` / `use-add-dnote-list-view.ts` | DNote 追加 |
| `use-edit-dnote-item-view.ts` / `use-edit-dnote-list-view.ts` | DNote 編集 |
| `use-edit-dnote-card.ts` / `use-edit-dnote-dialog.ts` | DNote カード/ダイアログ |
| `use-edit-dnote-predicate-group.ts` | DNote 述語グループ |
| `use-aggregated-list-item.ts` | 集計リストアイテム |

### 設定系 Composable

| ファイル | 説明 |
|---------|------|
| `use-application-config-view.ts` | アプリケーション設定 |
| `use-server-config-view.ts` / `use-server-config-dialog.ts` | サーバ設定 |
| `use-edit-device-struct-*.ts` | デバイス構造編集 |
| `use-edit-kftl-template-struct-*.ts` | KFTL テンプレート編集 |
| `use-edit-rep-struct-*.ts` / `use-edit-rep-type-struct-*.ts` | リポジトリ構造編集 |
| `use-edit-tag-struct-*.ts` | タグ構造編集 |
| `use-edit-mi-board-struct-view.ts` / `use-mi-board-struct-context-menu.ts` / `use-edit-mi-board-struct-element-dialog.ts` / `use-edit-mi-board-struct-element-view.ts` | ボード構造編集（Mi のボードの並び順の変更と削除、ボードごとの説明の編集） |
| `use-manage-account-view.ts` | アカウント管理 |

### スキル系 Composable（ADR-0634）

設定画面の「スキル」（`$GKILL_HOME/skills/<user_id>/<name>/` の `SKILL.md` と付属ファイル。MCP が読む）を扱う4本。画面でできるのは一覧・中身の表示・zip のダウンロード・zip のアップロード（丸ごと置き換え）・スキル丸ごとの削除だけで、ファイル単位の編集は持たない。設定の「適用」とは独立したエンティティなので、`ServerConfigDialog` と同じく自分で API を呼ぶ。

| ファイル | 説明 |
|---------|------|
| `use-manage-skill-list-dialog.ts` | 一覧・ダウンロード・アップロード・削除の API 呼び出しを1箇所で持つ親。アップロードは2段階 ―― 選んだ zip か md を `file-base64.ts` で data URI にして `dry_run` で送り、返った計画を確認ダイアログに出してから、「適用」で同じ zip を本番で送る。削除は `path` を空にしてスキル丸ごと |
| `use-manage-plugin-list-dialog.ts` | 対象アカウントのプラグイン一覧。`target_user_id` に開いた行の利用者を入れて `get_plugin_list` を呼び、行の「設定」では `target_user_id` と rep 名の両方を設定ダイアログへ渡す。閉じたら一覧と対象アカウントを空に戻す（ADR-0714） |
| `use-browse-skill-files-dialog.ts` | スキルの中身の表示（編集はしない。直すなら zip をダウンロードして、アップロードし直す）。テキストはただの文字として `<pre>` に出し、Markdown / HTML として描かない（AI が書いた HTML の中のスクリプトがログイン中のセッションで動く脆弱性になる）。ファイルを続けて押したときの応答の順序の入れ替わりは、連番を比べて古い応答を捨てる |
| `use-confirm-upload-skill-dialog.ts` | アップロードの2回目の要求の前に出す確認。1回目の `dry_run` が返した計画（新規か、丸ごと置き換えか、`SKILL.md` だけの差し替えか、追加・削除・変更・無視されるファイル）を見せ、「適用」を親へ返す。API 呼び出しも zip の中身も親が持つ |
| `use-confirm-delete-skill-dialog.ts` | スキルを丸ごと消す確認。削除の API は親が呼ぶ。スキルは履歴を持たないので消したら戻せない |

### コンテキストメニュー系 Composable

| ファイル | 対象 |
|---------|------|
| `use-kc-context-menu.ts` | KC |
| `use-kmemo-context-menu.ts` | Kmemo |
| `use-lantana-context-menu.ts` | Lantana |
| `use-mi-context-menu.ts` | Mi |
| `use-nlog-context-menu.ts` | Nlog |
| `use-ur-log-context-menu.ts` | URLog |
| `use-time-is-context-menu.ts` | TimeIs |
| `use-idf-kyou-context-menu.ts` | IDFKyou |
| `use-re-kyou-context-menu.ts` | ReKyou |
| `use-git-commit-log-context-menu.ts` | GitCommitLog |
| `use-attached-tag-context-menu.ts` | 添付タグ |
| `use-attached-text-context-menu.ts` | 添付テキスト |
| `use-attached-notification-context-menu.ts` | 添付通知 |

### クエリ系 Composable

| ファイル | 説明 |
|---------|------|
| `use-find-query-editor-view.ts` / `use-find-query-editor-dialog.ts` | 検索クエリエディタ |
| `use-find-time-is-query-editor-view.ts` / `use-find-time-is-query-editor-dialog.ts` | 実行中検索条件エディタ（playing検索カスタム条件用。編集面はキーワードとタグのみで、記録タイプはTimeIs固定） |
| `use-edit-saved-find-query-dialog.ts` | 設定の「検索条件」ダイアログ（検索ショートカット・実行中・ダッシュボードの3セクション。実行中は `is_use_custom_find_kyou_query` のON/OFFで未設定へ戻せる。適用は触ったセクションだけ） |
| `use-keyword-query.ts` | キーワードクエリ |
| `use-period-of-time-query.ts` | 期間クエリ |
| `use-tag-query.ts` | タグクエリ |
| `use-rep-query.ts` | リポジトリクエリ |
| `use-time-is-query.ts` | TimeIs クエリ |
| `use-calendar-query.ts` / `use-map-query.ts` | カレンダー/地図クエリ |
| `use-mi-board-query.ts` / `use-mi-sort-type-query.ts` | Mi ボード/ソートクエリ |
| `use-mi-extract-check-state-query.ts` | Mi チェック状態抽出 |

### プラグイン系 Composable

| ファイル | 説明 |
|---------|------|
| `use-plugin-html-view.ts` | プラグイン HTML コンテンツ表示ロジック |
| `use-plugin-html-context-menu.ts` | プラグイン HTML コンテキストメニューロジック |

### その他 Composable

| ファイル | 説明 |
|---------|------|
| `use-save-clipboard-to-file-dialog.ts` | クリップボード内容ファイル保存ダイアログロジック |
| `use-scoped-ctrl-v-for-clipboard.ts` | Ctrl+V キーボードショートカットハンドラ（rykv/mi/playing 画面でクリップボード保存） |
| `use-scoped-enter-for-kftl.ts` | Enter キーショートカットハンドラ（KFTL ダイアログ起動）。リンクの上ではブラウザに任せる |
| `use-dialog-history-stack.ts` | ダイアログ履歴スタック管理（バック操作・Escape キー対応） |
| `use-delayed-loading.ts` | 読み込み中表示の遅延（速く終わった読み込みでインジケータを明滅させない） |
| `use-device-kind.ts` | 端末種別（PC / タブレット / スマートフォン）とタッチの有無。ドラッグ&ドロップの可否は `is_pc` で判断する。モジュールレベルのシングルトン |
| `use-gkill-message-feed.ts` | 画面右上のエラー / メッセージのフィード（モジュールレベルのシングルトン）。エラーと warning は閉じるまで残し、info だけ 2.5 秒で消す。同じエラーの連打は ×N にまとめる。`main.ts` の処理されなかった例外もここへ出す（ADR-0411） |
| `use-gkill-message-feed-view.ts` | フィード表示（`gkill-message-feed-view.vue`）のロジック。色・role・「詳細をコピー」 |
| `global-exception-feed.ts` | `main.ts` が window / Vue に登録する例外ハンドラ。中断（`abort-error.ts` で判定）と ResizeObserver の通知は出さず、地図の読み込みの失敗は地図の側のフラグ（`google-map-load-failure.ts`）へ回し、それ以外の処理されなかった例外をフィードへ出す（`main.ts` は mount の副作用があるので、ここへ切り出してテストする） |
| `google-map-load-failure.ts` | 地図（Google Maps の JavaScript）を読み込めなかったことの判定とフラグ。地図の場所に案内を出すために `gps-log-map.vue` と `map-query.vue` が見る |
| `use-gps-heatmap.ts` | 地図のヒートマップ（訪問・記録）のための位置情報の取得と集計。1か月ずつ `get_gps_log` で取り、集計したら捨てる。モード・期間・列が変わったら中断する（ADR-0426） |
| `gps-heatmap.ts` | ヒートマップの数え方だけの関数（訪問は同じ場所に5分以上、記録は前後15分以内の位置）。画面にも通信にも依存しない |
| `google-map-heatmap-overlay.ts` | ヒートマップの描画。`google.maps.OverlayView` に canvas を1枚置いて自分で描く |

### ユーティリティファイル

| ファイル | 説明 |
|---------|------|
| `deep-equals.ts` | ディープイコール比較 |
| `delete-gkill-cache.ts` | gkill キャッシュ削除 |
| `format-date-time.ts` | 日時フォーマット |
| `long-press.ts` | ロングプレスディレクティブ |
| `looks-like-url.ts` | URL 判定ユーティリティ |
| `linkify-text.ts` | テキストを URL / 非 URL のセグメント列に分割（`linkified-text.vue` の本文中 URL リンク化用） |
| `save-as.ts` | ファイル保存ユーティリティ |
| `markdown-to-html.ts` | Markdown → HTML 変換（IDFKyou の .md/.markdown リッチ表示用。DOMPurify サニタイズ付き） |
| `mermaid-render.ts` | Markdown 内 ```mermaid コードブロックの図描画 |
| `decode-text.ts` | テキストファイルの文字コード判定・デコード |
| `kftl-tabs.ts` | KFTL のタブの純関数（`derive_kftl_tab_label` / `add_kftl_tab` / `close_kftl_tab` / `load_kftl_tabs` / `save_kftl_tabs`）。タブは常に1枚以上。旧形式の単一キー `kftl_content` からの移行もここ。`parse_kftl_tabs` は不正な JSONでも throw しない |
| `kyou-view-relay.ts` | Kyou 系イベントの中継ハンドラ一式（`build_kyou_view_relay` / `build_kyou_dialog_relay` / ページ最上位の `RykvDialogHost` 用 `build_kyou_dialog_host_handlers`）。`v-on="crudRelayHandlers"` にそのまま渡す |
| `kyou-sort.ts` | 記録の並べ替え（`compare_kyous` / `to_sorted_kyous` / `sort_kyous_in_place`）。比べ方はサーバの `api/kyou_sort.go` と同じ（ADR-0121） |
| `similar-kyous-query.ts` | 「類似検索」の列とダイアログの条件を作る、貼り付けた URL から ID を取り出す（ADR-0126） |
| `similar-kyous-column.ts` | ライフログビューの中かどうかを伝える。中なら「類似検索」を右端の列で、ほかの画面ならダイアログで開く |
| `kyou-reload.ts` | Kyou を最新化する唯一の関数群（`refresh_kyou` / `refresh_kyou_in_list`）。一覧の行の作り直しは `kyou-local-insert.ts` の `replace_kyou_rows`。同じ更新から発生した再取得は `new_reload_batch()` の値を共有して1回にまとめる。再取得中は `is_kyou_reloading(id)` が true |
| `cascade-delete-kyou.ts` | Kyou 削除時の連鎖削除。付随する Tag / Text / Notification と、その Kyou を参照している ReKyou / MiReKyou も論理削除する。処理はサーバの `/api/delete_kyou_cascade`（MCP と同じ1実装）で、ここは呼んで結果を画面へ反映するだけ。`find_cascade_delete_targets` は確認画面に出す「一緒に消えるもの」を調べる |
| `drag-drop-indicator.ts` | ドラッグ&ドロップの並べ替えで「どこに入るか」を見せる挿入線。**dragover の線と drop の挿入先を同じ `decide_drop_position()` で決める**（横断規約。drop だけに別の判定を書くと「線は下なのに上に入る」）。線の状態は「いま出している要素1つ」をモジュールで持ってクラスを直接付け外しする（数百ノードの構造ツリーに reactive 状態を配らない）。構造ツリー（`use-foldable-struct.ts`）・集計ビュー（`use-dnote-item-view.ts` / `use-dnote-item-list-view.ts` / `use-dnote-item-table-view.ts`）・関連情報の編集（`use-ryuu-item-view.ts`）が共用。守るテスト: `drag-drop-indicator.test.ts` / `drag-drop-source-scan.test.ts` |
| `file-base64.ts` | ファイルと base64 の相互変換（`read_file_as_data_url` / `base64_to_blob`）。サーバとのファイルのやりとりは JSON の中の base64 で行う（`gkill_fetch` が JSON 以外の応答を受け付けず、セッションも本文の JSON で渡すため）。ファイルアップロード（`use-upload-file-view.ts`）とスキルの zip の送受信で共用 |
| `nlog-amount.ts` | 支出の金額欄の値と「支出 / 収入」を、送る金額（符号つきの整数）へ直す `parse_nlog_amount` と、その逆の `split_nlog_amount`。追加画面と編集画面の共通。空・読めない値は `nlog_amount_is_blank`、小数は `nlog_amount_is_not_integer` で止める。符号は種類だけで決まり、欄に負の数を打っても二重に反転しない（ADR-0427） |
| `kc-num-value.ts` | 数値記録の数値欄の値を、送る数値へ直す `parse_kc_num_value`。追加画面と編集画面の共通。空・読めない値は null |
| `kyou-kind-name.ts` | 記録の種類の表示名と、カードの右上に出す名前。git・ファイルのフォルダ・プラグインは保管場所の名前のまま出す |
| `kyou-count.ts` | 一覧の件数の表示。終わった打刻は2行で出るので、行の数と記録の件数が違うときだけ両方を出す |
| `use-clamp-text-to-row.ts` | 高さが固定の一覧の行に収まる行数を数え、はみ出す本文の最後に続きの記号を出す |
| `use-notification-service-state.ts` | サーバ設定の通知サービスがオフかどうかと、このブラウザが通知を拒否しているか。通知を付ける画面が「保存しても届かない」と知らせるのに使う |
| `cookie-store.d.ts` | Cookie Store API 型定義 |

`KyouViewEmits` の21イベントのうち、ビュー層は18件を中継する。`requested_close_dialog` はダイアログが自分で `hide()` に繋ぐため中継しない。`focused_kyou` / `clicked_kyou` はビュー層が発火源で、入れ子の KyouView で2回発火するためダイアログ層（`build_kyou_dialog_relay`、18+2＝20件）だけが中継する。イベント名はマップ型 + `satisfies` + `Exclude` で漏れがないかを型検査で確かめており、型に足して配列に足し忘れるとビルドが失敗する。

連鎖削除の探索と書き込みはサーバの `usecase.DeleteKyouCascade`（`/api/delete_kyou_cascade`）が1つのトランザクションで行う（ADR-0636。以前はこのディレクトリの TypeScript が探索と tx の組み立てを持ち、MCP は対象1件だけを消していた）。全部消えるか何も消えないかのどちらかで、応答の `deleted` に消した全件の `{id, data_type}` が返る。`cascade_delete_kyou` は成功時にその全 id の Service Worker キャッシュを消し、行になる種別（起点・ReKyou・MiReKyou）の id だけを `deleted_ids` で返す。失敗時はサーバのエラー（深さ超過は `ERR000451`）をそのまま返し、想定外の例外は呼び出し元が `ERR900094 cascade_delete_failed`（i18n: `FAILED_DELETE_KYOU_NOTHING_DELETED_MESSAGE`）にする。

## `dto/` サブディレクトリ（2ファイル）

データエクスポート機能の DTO 定義。

| ファイル | 説明 |
|---------|------|
| `export_dto.ts` | エクスポート DTO 型 |
| `export_prune.ts` | エクスポートデータの剪定 |

## `lantana/` サブディレクトリ（1ファイル）

Lantana（気分値）表示用のユーティリティ。

| ファイル | 説明 |
|---------|------|
| `lantana-flower-state.ts` | 花の状態定義（気分値に応じた表示） |

## 開発ガイドライン

### Composable パターン

- 各 Vue コンポーネントのロジックは対応する `use-*.ts` に分離
- View 用: `use-xxx-view.ts`、Dialog 用: `use-xxx-dialog.ts`
- コンポーネントの `.vue` ファイルはテンプレートとスタイルのみ、ロジックは Composable に委譲

### 識別子の命名規約（eslint で自動チェック）

- データクラスのプロパティ/メソッド・ローカル変数・通常関数: snake_case（Go 側 JSON タグとの対応付け）
- コンポーザブル: `useXxx` / イベントコールバック: `onXxx` / CRUD リレーハンドラ一式: `xxxHandlers`（camelCase）
- 型・インタフェース: PascalCase（Props/Emits 型も `MiViewProps` のように PascalCase）
- enum メンバー: snake_case

`eslint.config.js` の `app/naming-convention` ブロックが **error** で検査する。
対象は `src/client` 本体のみ（`__tests__` / `*.d.ts` は命名の決まりが違うため対象外）。

### 命名規則

- Composable: `use-` プレフィックス + kebab-case
- 対応するコンポーネント名と一致させる（`use-add-kc-view.ts` → `add-kc-view.vue`）
