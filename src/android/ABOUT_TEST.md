# android テスト仕様

## 概要

Android APK ラッパーのテスト。JVM 上で動作するユニットテストと、Android デバイス/エミュレータが必要なインストルメンテーションテストの2種類がある。

## テストフレームワーク

JUnit 4 + Kotlin

## テスト統計

合計74テスト（6ファイル）

## テストファイル一覧

| ファイル | テスト種別 | テスト数 | テスト内容 |
|---------|-----------|---------|-----------|
| `app/src/test/java/.../MainActivityUnitTest.kt` | ユニットテスト（JVM） | 33 | データの保存先 `/sdcard/gkill`、アプリ専用領域からの複製（保存先が無い・空なら複製して複製元を残す／中身があれば何もしない／複製元が無ければ何もしない／中断後の一時ディレクトリから完了する／同名ファイルは消さずに例外）、起動引数（`--address` と `--disable_tls` を含まないこと・ホームとログのフラグ）、起動前の `migrate`（引数・旧データの複製の後でサーバの前・失敗したら起動しない・移行中は既存プロセスを kill しない。ADR-0224）、サーバの起動行からの URL 取り出し（http / https・起動行でない行や使えない URL は無視する）、URL のポート（明示・スキームデフォルト）、同じオリジンの判定、ループバックのホスト判定、WebView の SSL エラーを進めるのはループバックのサーバだけ（それ以外と解釈できない URL は取り消す）、共有ストレージの権限の確認（権限があれば起動・無ければ要求は最初の1回だけ・二重起動しない）、ソケットタイムアウト、リトライ間隔、`ps` 行の PID の列、プロセス行フィルタ、ステータスバーの最初の色（Web のライトテーマの上のバーと同じ・昼夜のテーマと2つのレイアウトにそろっている）、マニフェストが対応する全バージョンの共有ストレージ権限を宣言していること、レイアウトが MainActivity の参照する id をすべて定義していること、`reset_password` の引数（利用者 ID は `--` の後）、リセットトークンを含む行をログ用に残さないこと、パスワードが未設定の利用者がいたサーバを使い回さないこと（ADR-1106）の検証 |
| `app/src/test/java/.../WebFileTransferUnitTest.kt` | ユニットテスト（JVM） | 15 | WebView とのファイルのやり取り。ファイル選択の結果の渡し方（取り消しと選択なしは null・複数選択を優先）、保存の画面へ渡す MIME 型（引数を取り除く・形が崩れていればデフォルト値）とデフォルトのファイル名（ページの名前を優先・パスの区切りを取り除く）、注入するスクリプト（トークンをクロージャにだけ置く・16進以外のトークンを拒む・fetch を最初の await より前に始める・`a[download]` のクリックを capture で受け取ってデフォルト動作を止める）、ページに公開した4つのメソッドがどれも先頭でトークンを確かめること、ファイル選択のコールバックを必ず呼ぶこと、MainActivity での接続処理（WebChromeClient・addJavascriptInterface・DownloadListener・読み込みごとのフック注入） |
| `app/src/test/java/.../WebThemeColorUnitTest.kt` | ユニットテスト（JVM） | 5 | ページのテーマの色を通知バーとナビゲーションバーの部分へ伝える処理。`#rrggbb` だけを色として読むこと、注入するスクリプト（トークンをクロージャにだけ置く・`<meta name="theme-color">` の後からの変更も伝える）、公開したメソッドが先頭でトークンを確かめること、MainActivity での接続処理（API 35 以上の裏の View と 34 以下のウィンドウの色の両方を塗る・次の起動のために保存する） |
| `app/src/test/java/.../PasswordSetupLinesUnitTest.kt` | ユニットテスト（JVM） | 8 | 同梱サーバの標準出力から、パスワードが未設定の利用者を読み取る処理（ADR-1106）。一覧の終わりで利用者をまとめて返す（期限切れは URL なし）、ほかの罫線の区間と初回起動の一覧は読まない、最後に出た起動行のサーバの URL を使う、起動したサーバ以外の URL を受け付けない、利用者 ID の復号、`reset_password` の出力にサーバの URL を付ける、リセットトークンを文字列にして出さない |
| `app/src/test/java/.../StringsParityTest.kt` | ユニットテスト（JVM） | 8 | 画面の文字（起動待ちの画面とトースト）の7言語セット。`res/values`（デフォルト = 日本語）と `values-{en,zh,ko,es,fr,de}` の `strings.xml` の整合（ロケール集合・キー集合の一致・`translatable="false"` の非重複・空値なし・訳に日本語が残っていない・`%1$s` プレースホルダの一致・未エスケープの `'` `"` と孤立 `%` の検出）と、2つのレイアウトと `MainActivity` のトーストが日本語を直書きしていないこと |
| `app/src/androidTest/java/.../MainActivityInstrumentedTest.kt` | インストルメンテーションテスト | 5 | Android コンテキスト検証（パッケージ名、appContext非null、filesDir、assets、cacheDirの存在確認） |

## テスト内容

- **ユニットテスト**: データの保存先の定数（`/sdcard/gkill`）、`copyAppPrivateHomeIfNeeded` によるアプリ専用領域からの複製（一時ディレクトリ経由でリネームするので、途中で止まっても中途半端な保存先が正しいデータとして使われない）、`buildGkillServerArgs` が組み立てる起動引数（待受アドレスと TLS を上書きしない）、画面のアドレスを決める `parseServerUrlLine` / `serverPortOf` / `isSameServerOrigin` / `isLoopbackHost`、WebView の SSL エラーの判断 `shouldProceedOnSslError`（ループバックのサーバだけ進める）、共有ストレージの権限の確認（権限があれば起動・要求は最初の1回だけ・二重起動しない）、ソケットタイムアウト値、リトライ間隔、`ps` 行の PID の列、プロセス行フィルタなど純粋ロジックの検証。マニフェストの共有ストレージ権限の宣言とレイアウトの id の網羅はリソースの文字列で検査する。ステータスバーの色は、`gkill_indigo` と `src/client/plugins/vuetify.ts` のライトテーマの `app-bar` の一致と、昼夜のテーマ（`android:statusBarColor`）・2つのレイアウト（色を塗る領域 `status_bar_background`）にそろっていることをリソースの文字列で検査する
- **インストルメンテーションテスト**: Android デバイス上でのコンテキスト検証（パッケージ名の正確性、appContext の存在、filesDir・assets・cacheDir の利用可能性確認）

## 実行方法

```bash
npm run test_android
```

手動実行:
```bash
cd src/android && ./gradlew test          # ユニットテスト
cd src/android && ./gradlew connectedTest  # インストルメンテーションテスト
```

x86_64 のエミュレータでは同梱の gkill_server が起動しない。APK が同梱するのは arm64 版だけで、ARM 翻訳の下では SIGSEGV（終了コード 139）で異常終了する。x86_64 版を作って入れても、アプリに適用される seccomp が modernc.org/sqlite の `lstat`（amd64 の syscall 6。arm64 には無い）を SIGSYS で止める。WebView の画面を確かめるときは、サーバを `adb shell` 側（seccomp が適用されない）で動かし、アプリには起動行 `Access your record space at : ...` だけを出すスタブを入れる。
