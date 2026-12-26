# wear_os テスト仕様

## 概要

Wear OS (Pixel Watch) 記録アプリのテスト。スマホ側コンパニオンアプリ（10ファイル、150テスト）とウォッチ側アプリ（11ファイル、102テスト）の合計252テスト（21ファイル）で構成される。

## テストフレームワーク

JUnit 4 + MockK（Kotlin モッキングライブラリ）

## テストファイル一覧

### phone_companion（スマホ側コンパニオン）— 150テスト

| ファイル | テスト数 | テスト内容 |
|---------|---------|-----------|
| `phone_companion/src/test/java/.../GkillCredentialStoreTest.kt` | 24 | 認証情報ストアの保存・取得・削除。`GkillSecretCipher`（Android Keystore による暗号化）経由の保存と、ホスト別のピン留め証明書フィンガープリント保存も含む（MockK使用） |
| `phone_companion/src/test/java/.../MainActivityTest.kt` | 10 | コンパニオンアプリの Activity。パスワードの SHA-256 と、設定画面がステータスバー・ナビゲーションバー・切り欠き・キーボードを避ける処理（Android 15 以上の edge-to-edge。`enableEdgeToEdge` を `super.onCreate` より前に呼びバーのアイコンを暗くする・余白はマージンで取る）をソースの文字列で確かめる |
| `phone_companion/src/test/java/.../GkillApiClientTest.kt` | 34 | HTTP API クライアント（MockWebServer 使用、ログイン・KFTL送信・テンプレート取得・playing検索クエリの形状検証。okhttp-tls の自己署名証明書での TLS ピン留め一致/不一致/未保存/デフォルトモード/SAN欠落フォールバック検証を含む。`locale_name` が login を含む6種類の API 本文すべてに載ること、自前エラーが ASCII コードで返ること。`timeis_histories` が複数のバージョンを持つとき、実行中一覧と終了の書き戻しがサーバの並び（新しい順）の先頭＝最新版を使うこと。終了のバージョンは作成の欄を元のまま、更新の欄4つ（時刻・アプリ・利用者・端末）を今の値にし、利用者と端末は `get_application_config` から取ること。取れなければ書かずに `get_config_failed` を返すこと。終了した直後の実行中一覧を、終了時刻より後の秒で探すこと） |
| `phone_companion/src/test/java/.../GkillServerTrustTest.kt` | 13 | TOFU+ピン留めの TrustManager。フィンガープリント計算・整形・比較、ピン一致/不一致/未保存の可否、ホストキー導出（okhttp-tls の HeldCertificate 使用） |
| `phone_companion/src/test/java/.../GkillServerUrlPolicyTest.kt` | 4 | サーバーURLの受け入れ条件（平文HTTPはループバックのみ。LAN/公開ホスト・偽装ホスト名・不正形式の拒否、HTTPSの許可） |
| `phone_companion/src/test/java/.../GkillWearableListenerServiceTest.kt` | 19 | ウォッチ→スマホ間メッセージパスのハンドリング |
| `phone_companion/src/test/java/.../WearRequestHandlerTest.kt` | 18 | 時計要求ハンドラ（MockWebServer 使用、4ハンドラの成功/失敗/`ERROR:`プレフィックスの仕様と重複送信の `DUPLICATE`/force 上書き。打刻終了で更新者・更新端末が取れないときの `get_config_failed`） |
| `phone_companion/src/test/java/.../WearSubmitLedgerTest.kt` | 9 | KFTL 送信の重複判定用の送信履歴（成功時のみ記録・TTL・デフォルトの判定期間が30分であること・「それでも送信」で判定期間が最後の保存時刻から数え直されること・上限・保存・破損時の空扱い） |
| `phone_companion/src/test/java/.../GkillErrorTextTest.kt` | 12 | エラーコード→文言の対応付け。`WIRE_ERROR_CODES` 全件に訳があること（コードを足して訳を忘れると失敗する）、未知文字列・`HTTP 500` をそのまま通すこと、`ERROR:` 付き応答だけ訳して `OK`/`DUPLICATE`/JSON はバイト列のまま |
| `phone_companion/src/test/java/.../StringsParityTest.kt` | 7 | `res/values` と `values-{en,zh,ko,es,fr,de}` の `strings.xml` の整合（ロケール集合・キー集合の一致・`translatable="false"` の非重複・空値なし・`%1$s` プレースホルダの一致・未エスケープの `'` `"` と孤立 `%` の検出・`server_locale_name` がディレクトリ名と一致） |

### watch_app（ウォッチ側アプリ）— 102テスト

| ファイル | テスト数 | テスト内容 |
|---------|---------|-----------|
| `watch_app/src/test/java/.../MainActivityTest.kt` | 21 | ウォッチアプリの Activity テスト（画面状態の件数、タイルが渡す `EXTRA_MODE` の値） |
| `watch_app/src/test/java/.../data/LantanaKftlTest.kt` | 16 | 気分記録。星5個と気分値 1-10 の対応（Web 版の式との一致）、送信する KFTL テキストの完全一致、範囲外・未選択(0)の拒否 |
| `watch_app/src/test/java/.../presentation/screens/StarOutlineTest.kt` | 3 | 気分記録の星の形。描く枠の内側に収まること、上下左右の中央にあること、上の頂点が中央線にあること |
| `watch_app/src/test/java/.../TemplateCacheManagerTest.kt` | 9 | ウォッチ上のテンプレートキャッシュ管理と、スマホへ取りに行くかの判定（`shouldFetchFromPhone`） |
| `watch_app/src/test/java/.../tile/LocaleChangedReceiverTest.kt` | 2 | 端末の言語変更でタイルの再描画を要求すること（`TileService.getUpdater` を MockK で差し替え）と、`LOCALE_CHANGED` 以外のブロードキャストを無視すること。タイルのレイアウトは `onTileRequest` 時の文言で固定されるので、ここが無いと言語を切り替えてもタイルだけ古い言語のまま残る |
| `watch_app/src/test/java/.../GkillWearClientTest.kt` | 11 | Wearable Data Layer クライアント |
| `watch_app/src/test/java/.../data/model/TemplateNodeTest.kt` | 10 | テンプレートツリー構造のデータモデル |
| `watch_app/src/test/java/.../data/model/PlayingTimeIsNodeTest.kt` | 13 | Playing（実行中打刻）UIノードモデル |
| `watch_app/src/test/java/.../StringsParityTest.kt` | 6 | `res/values` と `values-{en,zh,ko,es,fr,de}` の `strings.xml` の整合（companion 側と同型。`server_locale_name` の検査だけ無い） |
| `watch_app/src/test/java/.../presentation/TemplateScrollMemoryTest.kt` | 9 | テンプレート一覧の階層ごとのスクロール位置の記憶。親→子は先頭から、子→親は親で見ていた位置へ戻る、復元は1回きり、読み込み直し（reset）や再入で未消費の復元位置も忘れる |
| `watch_app/src/test/java/.../presentation/screens/TemplateListScreenTest.kt` | 2 | その記憶が画面につながっていること（ソーススキャン）。`TemplateListScreen` が `state` を呼び出し側から受け取り自分で作らないこと、`MainActivity` が階層ごとに state を作り直し、フォルダを開くときに積み・戻るときに取り出し・読み込み直しで捨てること。この接続が外れると、エラーも警告も出ないまま前の階層の位置が残る。watch_app には Compose UI テストの依存が無いので、ここはソースの文字列でしか検査できない |

## テスト内容

- **認証情報管理**: SharedPreferences を通じた gkill サーバ接続情報の保存と、ホスト別のピン留め証明書フィンガープリント保存
- **TLS ピン留め**: 自己署名サーバー向けの TOFU（Trust On First Use）+ ピン留め。プラットフォームデフォルトで検証し、失敗時のみ保存済みフィンガープリントと一致すれば許可（okhttp-tls）
- **API 通信**: MockWebServer によるログイン、KFTL テキスト送信、テンプレート取得のテスト
- **Watch-Phone 連携**: Wearable Data Layer メッセージパス（`/gkill/submit`, `/gkill/templates` 等）の送受信。受信は WorkManager ワーカーへ委譲し、処理本体は Android 非依存の `WearRequestHandler` に抽出
- **重複送信対策**: 直近成功した KFTL テキストの完全一致で調べる送信履歴。一致時は `DUPLICATE` を返して時計側に確認（それでも送信）を出させる
- **データモデル**: テンプレートノードと PlayingTimeIs ノードの構造検証
- **テンプレート一覧のスクロール位置**: 子から親へ Back で戻ったときだけ親で見ていた位置へ戻り、フォルダを開いたときやそれ以外（読み込み直し・確認画面からの復帰）は先頭から出ること
- **気分記録**: 星の塗り分けと気分値の対応、送信する KFTL テキスト（`?<日時>` / `/mood` / 値の3行）の完全一致。サーバ側の対の検査は `src/server/gkill/api/kftl/kftl_statement_test.go` の `TestStatement_LantanaFromWearOS`
- **多言語化**: 両モジュールの `strings.xml` 7言語セットの整合（Android のリソース解決はキーが欠けても例外を出さず気づかないうちにデフォルト言語の文言になるので、ここでしか防げない）。スマホ側のエラーコード→文言の対応付けと、サーバへ送る `locale_name` が UI と同じ言語になること

## 実行方法

```bash
npm run test_wear_os
```

手動実行:
```bash
cd src/wear_os && ./gradlew test
```

> **注意**: Gradle ラッパー（`gradlew` / `gradlew.bat` / `gradle-wrapper.jar`）はコミット済みでコピー不要。破損した場合は `npm run setup_wear_os_gradle` で入れ直せる。
