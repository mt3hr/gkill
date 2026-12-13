---
name: gkill-mobile
description: "Android APK ラッパ（src/android/）と Wear OS（src/wear_os/）の約束。同梱 gkill_server の待受・TLS・WebView のアドレスは ServerConfig に従う（--address / --disable_tls を渡さない・URL は標準出力の起動行から取る）、jniLibs からの実行と useLegacyPackaging、configChanges、共有ストレージの権限が許可されるまで起動しないゲートと requestLegacyExternalStorage、Wear companion の TLS TOFU/ピン留め、companion が get_timeis の履歴の先頭（最新版）を使うこと（last() にすると編集が巻き戻る）、KFTL 送信の冪等キー（handle_submit_kftl_text.go と対。内容ハッシュにしない・markDone 配線を落とさない）、ウォッチの気分記録が送る KFTL テキストの3行（ASCII接頭辞・関連時刻行）、Wear OS の UI 文字列の7言語 strings.xml（既定 ja・locale_name はリソース由来・ワイヤコードは訳さない）を扱う。src/android/・src/wear_os/・handle_submit_kftl_text.go を編集するとき、SDK やビルド設定を上げるとき、文言を足す・直すとき必読。「打刻が二重登録される」「時計から終了すると打刻の編集が巻き戻る」「時計にエラーコードがそのまま出る」「設定画面の待受アドレスや TLS が Android だけ効かない」「Android 10 でだけデータ置き場に書けない」の調査でも必読。"
---

# Android / Wear OS の不変条件

対象: `src/android/**` / `src/wear_os/**` / `src/server/gkill/api/gkill_server_api/handle_submit_kftl_text.go`

**このファイルは全文が、実際に起きた事故の再発防止である。該当作業では飛ばさずに読むこと。**
多くは「例外もエラーも出さずに静かに壊れる」種類で、破っても目の前ではエラーにならない。

**Android同梱サーバの待受・TLS・画面のアドレスは ServerConfig に従う**（2026-09-24、[ADR-1104](../../../documents/adr/1104-android-server-follows-server-config.md)）。`MainActivity` は `--address` / `--disable_tls` を渡さず、Kotlin にポートもスキームも持たない。WebView の URL は、サーバが標準出力に出す `Access your record space at : ` 行（`close.go` の `PrintStartedMessage`。`ENABLE_THIS_DEVICE` 行の ADDRESS のポートと ENABLE_TLS から `localhost` で組む。**文言を変えないこと**）だけから取る。サーバ設定を保存すると行が出直すので、オリジンが変わったときだけ開き直す。**上書きのフラグや 9999 を Kotlin に書き戻さないこと** ―― 設定画面の待受アドレスと TLS が Android でだけ黙って効かなくなる（2026-09-24 まで `--address 127.0.0.1:9999 --disable_tls` で実際にそうだった）。新規の置き場の既定は `127.0.0.1:9999` ＋「ローカルアクセスのみ許可」なので既定では LAN に出ないが、古い設定 DB や PC から写した設定 DB は ADDRESS 次第で LAN に開く。ADDRESS に特定の LAN IP だけを書くとループバックで待ち受けず、WebView（`localhost`）から届かない。TLS 有効時の自己署名証明書は `onReceivedSslError` がループバックに限って通す。既存サーバの再利用（先行プローブ）は前回拾った URL のポートで行う。activity に `configChanges`（回転で Activity を再生成させず、SQLite書き込み中の `kill -9` を防ぐ）と `onBackPressedDispatcher`（WebView goBack）。cleartext は `network_security_config.xml` で localhost 限定、外部ストレージ権限は `maxSdkVersion` 付き。データ置き場（`--gkill_home_dir`）は `/sdcard/gkill`（2026-09-24 にアプリ専用領域から戻した。却下案は [ADR-1105](../../../documents/adr/1105-android-home-back-to-sdcard-and-gate-on-storage-access.md)）なので、**起動ゲートは共有ストレージへの権限が許可されるまでサーバを起動しない**（M-15 の非ブロッキング化はデータが専用領域にあることが前提だった）。権限の要求画面を自動で出すのは Activity ごとに1回だけで、以後は画面のボタンから出す（onResume のたびに出すと設定画面から抜けられない）。**`AndroidManifest.xml` の `application` から `requestLegacyExternalStorage="true"` を消さないこと** ―― Android 10 は Scoped Storage のため、これが無いと `WRITE_EXTERNAL_STORAGE` を許可されても `/sdcard/gkill` へ実パスで書けず、gkill_server が置き場を作れずに落ちる。11 以上では無視されるので、11 以上の端末で試している限り消しても何も起きず気づけない（守るテストは `MainActivityUnitTest.kt` の `manifest_declaresSharedStorageAccessForAllSupportedVersions`）。専用領域にデータを置いていた版からの複製 `copyAppPrivateHomeIfNeeded` は `/sdcard/gkill` が無いか空のときだけ行い（中身があれば `/sdcard/gkill` を正とし、専用領域は消さない）、一時ディレクトリへ複製してから改名する。**複製に失敗したらサーバを起動しないこと** ―― 起動すると gkill_server が空の置き場を作り、次回から「中身あり」と見なされて専用領域のデータへ二度と戻れない。`MainActivityUnitTest.kt` の `migration_*` が守るのは複製の判定と失敗時に例外を投げるところまでで、`startGkillServer` が `migrateAppPrivateHome` の false を受けて `return@Thread` で止める配線を守るテストは無い（消してもビルドもテストも通る）。**Wear companion の TLS は TOFU/ピン留め**（H-05）: `GkillServerTrust.kt` がプラットフォーム既定で検証し、失敗時のみ保存済み SHA-256 フィンガープリント一致で許可（trust-all は全廃）。ピン学習は companion の「保存&接続テスト」で利用者承認時のみ。ウォッチ→電話の送信は `WearRequestWorker`（WorkManager）で Service 破棄を跨ぎ、`WearSubmitLedger` で重複再配送を確認へ回す（S3-wear）。KFTL送信にはサーバ側冪等キーも付く: `GkillWearableListenerService` がメッセージ1件ごとに UUID を採番して WorkRequest の不変入力に載せるので、同じ要求のワーカー再送では同じキーになり `handle_submit_kftl_text.go` の `kftlIdempotencyStore`（TTL 10分・成功時のみ記録。本文の指紋と `created[]` も控え、同じ本文なら元の `created[]` を `replayed:true` で返し、別の本文なら `ERR000423`（409）で何も書かない。ADR-0510）が二重登録を畳む。意図的な再送は別メッセージ＝別キーなので畳まれない。**冪等キーを内容ハッシュにしないこと**（意図的な同一内容の再送が畳まれて記録できなくなる）。**ハンドラでの `markDone` 配線を落とさないこと** ―― ストア単体テストは `markDone` を直接呼ぶので配線漏れを見逃す（ビルドも vet も素通しする＝`idempotencyKey` は `alreadyDone` 分岐で使われ未使用にならない）。守るテストは `kftl_idempotency_test.go`（ストア単体）/ `handle_submit_kftl_text_test.go`（2回叩いて2回目が畳まれる end-to-end。同一キー=1件・別キー=2件・キー無し=2件）/ `WearRequestHandlerTest.kt`。

**同梱サーバを起動する前に `gkill_server migrate` を走らせ、失敗したら起動しない**（2026-11-30、[ADR-0224](../../../documents/adr/0224-data-migration-runs-only-by-explicit-migrate.md)）。サーバは移行が済んでいないデータでは起動を拒否するので、APK を更新した端末は migrate を挟まないとスピナーのまま止まる（拒否の理由は stderr にしか出ず、画面には何も出ない）。引数は `buildGkillMigrateArgs`（`--address` / `--disable_tls` を渡さないのはサーバと同じ）。**置き場所は旧データの複製の後・サーバの起動の前**（先に置くと migrate が置き場にファイルを作り、複製が「中身あり」と見なして旧データを二度と運ばない）。移行中は companion の `migrateRunning` が立ち、`killExistingGkillServer` は終わるまで待つ（ps の行では migrate とサーバを見分けられず、Activity の作り直しで移行を kill -9 する）。移行のあいだに Activity が作り直されていたら、古いスレッドはサーバを起動せずに抜けて新しい Activity に任せる。出力は全行を logcat へ中継しない（F-008。失敗したときだけ直近の行）。やることが無ければ migrate は何もせずに成功するので、毎回呼んでよい。守るテストは `MainActivityUnitTest.kt` の `migrateArgs_runMigrateWithoutOverridingServerConfig` / `startGkillServer_migratesAfterCopyAndBeforeServer` / `killExistingGkillServer_waitsForMigrate`。

**同梱サーバのタイムゾーンは Go と libc の両方へ教える**（2026-09-16、[ADR-0220](../../../documents/adr/0220-sqlite-localtime-follows-libc-zone.md)）。Go の `time.Local` は Android では常に UTC で、`main/common/fix_timezone.go` の `fixTimezone` が `getprop persist.sys.timezone` で直す。SQLite の `'localtime'` は Go ではなく libc（musl 転写）が `TZ` / `/etc/localtime` から決め、Android にはどちらも無いので UTC のままになる。`applyLibcTimezone` が端末の packed tzdata（`/apex/com.android.tzdata/etc/tz/tzdata` 等）から TZif を切り出して `$GKILL_HOME/tz/localtime` に置き、`TZ=:<パス>` を**最初の SQLite 接続より前**（`InitGkillOptions` の末尾）に入れる。tzdata が読めなければ POSIX 固定オフセット（`JST-9`）へ落ちる。**Go 側だけ直して libc 側を放置してはいけない** —— 時間帯フィルタが黙って0件になる。**`applyLibcTimezone` へ渡すパスは環境変数を展開した絶対パス** —— `gkill_options.GkillHomeDir` の既定値は `$HOME/gkill` の未展開文字列で、そのまま渡すと `TZ=:$HOME/...` のリテラルになり、musl は相対名を zoneinfo ディレクトリで探して無ければエラーなしで UTC にする（Termux は `--gkill_home_dir` 無しで起動するので踏む。APK は `MainActivity` が絶対パスを渡すので踏まない。実際に発覚した）。`InitGkillOptions` が展開済みを渡し、`applyLibcTimezoneFor` 側でも `filepath.Abs` して絶対パスにできなければ POSIX 文字列へ落ちる。**`TZ` を `InitGkillServerAPI` より後で入れてはいけない** —— modernc の libc は最初の接続で `os.Environ()` を写し取り、以後の `os.Setenv` を見ない。Android アプリ側（`MainActivity` の `ProcessBuilder`）で `TZ` を渡す案は Termux 等の手動起動に効かないので採らない。守るテストは `main/common/fix_timezone_test.go`（packed tzdata の切り出し・`TZ` の組み立て・fallback）と `dao/sqlite3impl/localtime_check_test.go`。

**ステータスバーは gkill のテーマ色で塗り、API 34 以下と 35 以上の2経路をそろえる**（2026-09-24）。色は `colors.xml` の `gkill_indigo`（Web の primary と同じ値）。API 34 以下はテーマの `android:statusBarColor` と `android:windowLightStatusBar=false` が塗る ―― **`values` と `values-night` の両方に書くこと**（夜間用の `Base.Theme.Gkill` は丸ごと差し替わり、昼の項目を継がない）。API 35 以上は edge-to-edge が強制されて `statusBarColor` が黙って無視されるので、`activity_main.xml` のステータスバーの裏の帯 `status_bar_background` を `MainActivity` の insets リスナがステータスバーの高さに合わせる ―― **`layout` と `layout-sw600dp` の両方に置くこと**。システムバーぶんの余白は `content_container` のマージンで取る（`android.R.id.content` にパディングを付けると帯ごと押し下がって塗れない）。守るテストは `MainActivityUnitTest.kt` の `statusBarColor_matchesWebPrimary`（`vuetify.ts` の primary との突き合わせ）/ `statusBar_isPaintedWithGkillIndigoInAllThemesAndLayouts`。
Wear companion の設定画面（`phone_companion` の `MainActivity`）は、`super.onCreate` より前に `enableEdgeToEdge` を呼んで
どの版でも edge-to-edge にし（テーマが Light 固定なのでバーのアイコンは `SystemBarStyle.light` で暗い色）、ステータスバー・
ナビゲーションバー・切り欠き・キーボードの分を insets リスナが ScrollView の**マージン**で避ける（2026-12-13。それまでは
Android 15 以上で題名がステータスバーに重なっていた。パディングだと ScrollView の大きさが変わらず、キーボードが出ても
フォーカスのある欄へスクロールしない）。守るテストは `phone_companion` の `MainActivityTest.kt`（配線をソースの文字列で確かめる）。

**WebView のファイル選択とダウンロードは `WebFileTransfer.kt` が受け持つ。どちらも外すとエラーも出ずに何も起きない**（2026-12-12）。ファイル選択は `onShowFileChooser` のコールバックを取り消しでも必ず1回呼ぶ（呼ばないと以後その WebView のファイル選択が二度と反応しない）。ダウンロードを DownloadListener と端末の DownloadManager だけで済ませないこと —— クライアントの `save_as` は blob: の URL を click() の直後に破棄し、同梱サーバのファイルはログインのクッキー（TLS 有効時は自己署名の証明書）が要るので、ページの外からは取れない。ページ読み込みごとに注入するスクリプトが `<a download>` のクリックを capture で拾い、**最初の await より前に** fetch を始めてから中身を `addJavascriptInterface` の口へ渡す。口は全フレーム（プラグイン本文の iframe を含む）から見えるので、4つの口はどれも先頭で起動ごとのトークンを確かめ、トークンはスクリプトのクロージャにだけ置く（window へ出さない）。守るテストは `WebFileTransferUnitTest.kt`。

**Android**: APK wrapper (WebView) bundling the gkill_server binary as `jniLibs/arm64-v8a/libgkill_server.so` and exec'ing it from `nativeLibraryDir` — required because targetSdk 29+ forbids executing files under the app's data dir (W^X). Needs `packaging { jniLibs { useLegacyPackaging = true } }` so the `.so` is extracted as a real file. compileSdk 37 (androidx 1.19.x requires it), targetSdk 36, minSdk 26. **Wear OS**: Gradle multi-module project (phone_companion + watch_app), communicates via Wearable Data Layer. The Gradle wrapper is committed under `src/wear_os/`, so no copying is needed; `npm run setup_wear_os_gradle` re-syncs it from `src/android/` if it ever breaks.

**ウォッチの気分記録は KFTL テキストで送り、ASCII接頭辞と関連時刻行を省かない**（2026-09-10）。
星5個の UI が作る文字列は `?yyyy-MM-dd HH:mm:ss` / `/mood` / 値 の3行で、組み立ては
`LantanaKftl.kt` の `buildLantanaKftlText` に集約する（送信そのものは `/gkill/submit` の使い回しで、
companion もサーバも無改修）。**全角の `ーら` / `？` を使わないこと** ―― 接頭辞の判定は完全一致なので、
長音符(U+30FC)を漢数字の一や全角ハイフンと取り違えると行が本文へ落ち、エラーも警告も出ないまま
Kmemo が2件書かれる。**関連時刻の行を落とさないこと** ―― `WearSubmitLedger` はテキスト完全一致・TTL30分で
重複を判定するので（2026-09-21 まで24時間。同じ打刻テンプレートを半日後に押し直すだけで毎回確認が出ていた。
窓は最後に保存した時刻から数える）、時刻が無いと「30分内の2回目の同じ気分値」が `DUPLICATE` になる。
送信が WorkManager で後回しになったときにタップ時刻ではなくサーバ受信時刻が残る問題も同時に防いでいる。
**日時にオフセット付き ISO8601 を使わないこと** ―― `kftl_related_time_statement_line.go` の `dateFormats` に
その形は無く、パースに失敗して送信全体が行エラーになる。**気分値 0 を送らないこと**（0 は「未入力」の意味で、
KFTL パーサは 0 を受理してしまうため最低値の記録が黙って1件書かれる）。星と値の対応（左半分=2N-1 / 右半分=2N）は
Web 版 `use-lantana-flowers-view.ts` と同じ式にする。画面状態を足したら `MainActivityTest.kt` の状態数も直す
（`Screen` が file-private なので件数の突き合わせでしか守れない）。守るテストは `LantanaKftlTest.kt`（星と値の対応・
文字列の完全一致・範囲外の拒否）/ `kftl_statement_test.go` の `TestStatement_LantanaFromWearOS`（サーバ側で
同じ文字列から Lantana 1件・mood・related_time が出ること）。却下案は
[ADR-1101](../../../documents/adr/1101-wear-mood-goes-through-kftl-text.md)。

**ウォッチから書いた記録は `create_app="gkill_wear"` で、Kotlin の `create_app` に既定値を付けない**（2026-09-11）。
`/api/submit_kftl_text` はサーバが `gkill_kftl` を固定で書いていたが、`SubmitKFTLTextRequest` の任意項目 `create_app`
で申告できるようにし、companion は `GkillApiClient.APP_NAME`（`gkill_wear`。打刻終了の `update_app` と同じ定数）を送る。
**データクラス側の `create_app` に既定値を書かないこと** ―― kotlinx.serialization は encodeDefaults=false なので、
既定値のままだとキーごと落ち、サーバはエラーも警告も出さずに `gkill_kftl`（メモ帳と同じ値）へ戻す
（`locale_name` で 2026-09-10 まで実際に起きていた壊れ方と同型。既定値を付けると
`GkillApiClientTest.submitKFTLText_success_returnsNull` が落ちることを実測済み）。**サーバ側の既定値 `gkill_kftl` を変えないこと**
―― MCP と旧 companion は `create_app` を送らないので、既定値が動くと既存の記録と値が割れる。
2026-09-11 より前にウォッチから書いた記録は `create_device` もサーバ名で Web と同じなので識別できず、遡って直せない。
守るテストは `handle_submit_kftl_text_test.go` の `TestHandleSubmitKFTLText_CreateApp`（指定値が書かれる・無指定と空白は
`gkill_kftl`）/ `GkillApiClientTest.submitKFTLText_success_returnsNull`（本文に `create_app` が載る）。

**Wear companion は `/api/get_timeis` の `timeis_histories` の先頭を最新版として使い、`last()` にしない**（2026-09-26）。
サーバ（`time_is_repositories.go` の `GetTimeIsHistories`）は `update_time` の新しい順に並べて返すので、先頭が最新版で
末尾が最古の版。Web の `datas/kyou.ts` も `get_kyou` の履歴は `kyou_histories[0]` を最新版として使い（打刻の本体は
`timeis_histories` の並びに頼らず `update_time` の一致で版を選ぶ）、MCP の更新系（`write_handlers.go`）も `histories[0]` を書き戻しの元にする。
`GkillApiClient.kt` の `endTimeis` は get_timeis で取った最新版に `end_time` を付けて `update_timeis` で書き戻すので、
**末尾を書き戻すと、作成後に入れた編集（タイトル変更など）がエラーも警告も出ないまま巻き戻る**（2026-09-26 まで
`histories.last()` で実際にそうなっていた。`getPlayingTimeis` も同じ取り方で、時計の実行中一覧に元のタイトルが出ていた）。
履歴が1件だけの fixture では先頭と末尾が同じで見逃すので、守るテストは `GkillApiClientTest.kt` の
`getPlayingTimeis_multipleHistories_usesNewestFirstEntry` / `endTimeis_multipleHistories_writesBackNewestVersion`
（新しい順で2版ある fixture で、実行中一覧のタイトルと終了の書き戻し本文を見る）。

**打刻終了の書き戻しでは更新の欄4つ（`update_time` / `update_app` / `update_user` / `update_device`）を全部今の値にし、作成の欄には触らない。**
サーバの `update_timeis` は更新の欄を送られた値のまま保存するので、写した最新版の `update_user` / `update_device` を残すと、
前の版を書いた利用者・端末（MCP の `mcp` や別の画面）が「時計で終了した版」の更新者・更新端末になる（2026-10-19 まで実際にそうなっていた）。
利用者 ID と端末名は Web の画面と同じく `/api/get_application_config` の `user_id` / `device`（サーバがセッションから入れる値）から取り、
**取れなければ書かずに `get_config_failed` を返す**（前の版の値で黙って書かない）。守るテストは `GkillApiClientTest.kt` の
`endTimeis_stampsUpdateUserAndDeviceFromApplicationConfig` / `endTimeis_applicationConfigFails_doesNotWrite` と
`WearRequestHandlerTest.kt` の `handleEndTimeis_applicationConfigFails_returnsGetConfigFailed`。

**Wear OS の UI 文字列は `strings.xml` の7言語セットで持ち、ワイヤコードと KFTL テキストは訳さない**（2026-09-10）。
両モジュールの `res/values/strings.xml`（既定 = 日本語。Web の `fallbackLocale: 'ja'` とサーバの `GetLocalizer` の
フォールバックと同じ）と `values-{en,zh,ko,es,fr,de}/strings.xml` が正本で、Kotlin に文言を直書きしない
（Compose は `stringResource`、Activity / Service / Worker は `getString`）。**キーを足したら7ファイル同時に足すこと** ――
Android のリソース解決はキーが欠けても例外を出さず既定言語へ静かに落ちるので、混在した画面が出るまで気づけない。
守るのは両モジュールの `StringsParityTest.kt`（キー集合・`%1$s` の個数・`\'` `\"` `&amp;` `%%` のエスケープ。
aapt2 のエスケープ検査は `assemble` でしか走らず `test` では黙っている）。**サーバへ送る `locale_name` を
`Locale.getDefault()` から自前で判定しないこと** ―― API 24+ の言語優先リスト（例 `[ar, en]`）では UI は `values-en` に
解決されるのに `getDefault()` は `ar` を返し、UI 英語・サーバ文言日本語に割れる。`GkillLocale.serverLocaleName(context)` =
`R.string.server_locale_name`（各 `values-xx` に `xx`）から引く。`GkillApiClient` の既定値は定数 `ja`（環境依存にすると
JVM テストが実行機の OS 言語で変わる）で、`LoginRequest` を含む全リクエストが `locale_name` を明示して送る
（kotlinx.serialization は encodeDefaults=false なので既定値のままだとキーごと落ちてサーバ側フォールバックになる。
2026-09-10 まで実際にそうなっていた）。**`WearRequestHandler` と `GkillApiClient` に日本語を戻さないこと** ――
時計へ返す失敗は `ERROR:` + `WIRE_ERR_*` の ASCII コード（`WearRequestHandler.kt` 先頭に一元定義）で持ち、
時計に見せる文言へは `WearRequestWorker` が送信直前に `GkillErrorText.localizeWireResponse` で訳す（時計側では訳さない。
サーバの `error_message` もスマホの `locale_name` で訳されて届くので、時計に出る文言はすべてスマホのロケールで一貫する）。
コードを足したら `strings.xml` の `error_*` と `GkillErrorText.stringResOf` にも足す（`GkillErrorTextTest` が
`WIRE_ERROR_CODES` を全件なめて訳漏れを落とす。忘れると時計に `login_failed` のような生コードが出る）。
`OK` / `DUPLICATE` / JSON 本文と KFTL テキストは訳さない。依存ライブラリの80言語超のリソースは
`androidResources.localeFilters` で7言語に絞る（`"ja"` を含めるのは依存側の `values-ja` を残すため）。companion は
`generateLocaleConfig = true` + `res/resources.properties`（`unqualifiedResLocale=ja`）で Android 13+ のアプリ別言語設定に出る
―― **手書きの `locales_config.xml` と併用しないこと**（ビルドエラー）。タイルは `onTileRequest` 時の文言で固定されるので
`LocaleChangedReceiver` が `LOCALE_CHANGED` で再描画を要求する。却下案は
[ADR-1102](../../../documents/adr/1102-wear-ui-strings-in-android-resources-with-ja-default.md)。

**Android アプリ（`src/android/app`）の画面の文字も同じ7言語の `strings.xml` で持つ**（2026-12-13）。起動待ちの画面
（`activity_main.xml` の `layout` と `layout-sw600dp`）は `@string/`、トーストは `getString` で引き、直書きに戻さない
（それまでは日本語の直書きで、どの言語の端末でも日本語が出ていた）。ログ（`Log.x`）は訳さない。守るのは
`src/android/app` の `StringsParityTest.kt`（Wear と同型の検査に加えて、訳に日本語が残っていないこと・
2つのレイアウトとトーストが日本語を直書きしていないこと）。

**ウォッチアプリのチップはタイルと同じ見た目にし、確認画面は ScalingLazyColumn で収める**（2026-09-13）。
見た目の基準はタイル（`GkillTileService.kt`。protolayout-material の `Chip` 既定 = 140dp × 52dp・primary 色・
文字中央揃え・副ラベル無しなら2行/有りなら1行で末尾省略・隙間なく縦積み・画面中央）で、アプリ側は
`presentation/components/MenuChip.kt` を使う。幅の定数 `MENU_CHIP_WIDTH_DP` はタイルと共有しているので
**片方だけ変えないこと**、タイトルや隙間を片側だけ足さないこと。**トップメニューを `ScalingLazyColumn` に
しないこと** ―― 端の項目が縮小・減光されてタイルと見た目が割れる（3チップ 156dp が丸画面に収まるのは、タイルが
同じ配置で収まっているのが根拠）。**本文＋操作チップ2つの確認画面を固定 `Column` にしないこと** ―― 192dp の
丸画面から余白を引くと 160dp しか無く、3行本文＋全幅チップ2つ（約190dp）では下の「キャンセル」が
エラーも警告も出さずに画面外へ落ちる（重複確認で実際に起きた）。`ScalingLazyColumn` に
`initialCenterItemIndex = 0` / `AutoCenteringParams(itemIndex = 0)` で本文を最初に中央へ置く（既定の item 1 中央だと
本文の1行目が上端で欠ける）。却下案は [ADR-1103](../../../documents/adr/1103-wear-app-chips-match-tile.md)。

**テンプレート一覧のスクロール位置は、子→親で戻ったときだけ復元し、それ以外は先頭から出す**（2026-11-22）。
`TemplateListScreen.kt` は `state` を引数で受け取るだけで、**自分で state を作らないこと** ——
`ScalingLazyColumn` の `state` を省くと既定の `rememberScalingLazyListState()` が使われ、それは
`MainActivity` の `is Screen.TemplateList ->` という**1つの呼び出し位置**に remember される。
フォルダを掘るのも Back で親へ戻るのも `screenState` へ別の `Screen.TemplateList` を代入するだけで
`when` のブランチは変わらないため、コンポジションのスロットが再利用され、`nodes` だけ入れ替わって
**どの移動でもエラーも警告も出ないまま前の階層のスクロール位置が引き継がれる**（掘った先の一覧が
途中から始まる）。どの移動で引き継ぐかを決めるのは `presentation/TemplateScrollMemory.kt` で、
`MainActivity` が掘るときに `enterFolder`（親の位置を積む）・戻るときに `backToParent`（積んだ位置を
1回だけ復元）・一覧を作り直すときに `reset`（`requestTemplates` と `navigateBackToTopOrFinish` の2箇所）を
呼び、`remember(s.breadcrumb.size, s.title, s.nodes)` で階層ごとに state を作り直して
`takeInitialPosition()` を初期位置にする。**この4つの呼び出しのどれを落としてもビルドは通る**ので、
守るテストは `TemplateScrollMemoryTest.kt`（方針そのもの）と `TemplateListScreenTest.kt`
（画面への配線。watch_app に Compose UI テストの依存が無いのでソースの字面で見る）。
初期位置の既定 `TemplateScrollPosition.TOP` は index 1（`ScalingLazyColumn` の既定）で、
**0 にしないこと** —— 重複確認画面が 0 なのは本文1行目が欠けるためで、一覧で 0 にすると
タイトル行が中央へ来て見た目が変わる。

**Data Layer のパス・companion が叩く `/api`・起動行の字面を足したり変えたりしたら境界対応表も直す。** 時計とスマホは同じパスの定数を別々に持ち、companion と Android はサーバと文字列だけでつながる。[cross-boundary-map.md](../../../documents/reverse/cross-boundary-map.md) の §5・§6・§11 を `npm run verify_docs` が時計・スマホ・サーバのコードと突き合わせる。

## 関連スキル

- [gkill-go-backend](../gkill-go-backend/SKILL.md) — サーバ側の冪等ストアと HTTP セキュリティ、SQLite の 'localtime' と Go の time.Local の関係
- [gkill-build-test](../gkill-build-test/SKILL.md) — ビルドパイプライン（embed 4コピー）
- [gkill-client-kftl](../gkill-client-kftl/SKILL.md) — KFTL の接頭辞と行の解釈（ウォッチが組み立てるテキストの受け手）

## 詳しい設計と却下案（ADR）

- [ADR-0220 SQLite の 'localtime' は libc のゾーンに従う（同梱サーバのタイムゾーンを Go と libc の両方へ教える）](../../../documents/adr/0220-sqlite-localtime-follows-libc-zone.md)
- [ADR-0510 メモ帳の再送キーは本文の指紋と結果を控え、同じ本文は再生し、別の本文は 409 で断る](../../../documents/adr/0510-kftl-idempotency-key-carries-fingerprint-and-result.md)
- [ADR-1101 ウォッチの気分記録は KFTL テキストで送る](../../../documents/adr/1101-wear-mood-goes-through-kftl-text.md)
- [ADR-1102 Wear OS の UI 文字列は Android リソースで持ち既定は ja](../../../documents/adr/1102-wear-ui-strings-in-android-resources-with-ja-default.md)
- [ADR-1103 ウォッチアプリのチップはタイルと同じ見た目にする](../../../documents/adr/1103-wear-app-chips-match-tile.md)
- [ADR-1104 Android 同梱サーバの待受・TLS・画面のアドレスは ServerConfig に従う](../../../documents/adr/1104-android-server-follows-server-config.md)
- [ADR-1105 Android の $GKILL_HOME を /sdcard/gkill に戻し、共有ストレージの権限が許可されるまでサーバを起動しない](../../../documents/adr/1105-android-home-back-to-sdcard-and-gate-on-storage-access.md)
