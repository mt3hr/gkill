# 環境構築資料（開発者向け）

初めての方は、[2章](#2-リポジトリクローン最初の起動)の手順を上から実行すれば、開発を始められます。

## 1. 前提ソフトウェア

Ubuntu / WSL と Windows では、下の2つの表のものを `npm run setup_gkill_develop_env` でまとめて入れられます（[9章](#9-開発ツールの一括セットアップ)）。

### 普段の開発（ビルド・起動・テスト）

`npm run setup_gkill_develop_env -- --minimal` で入るもの。

| ソフトウェア | バージョン | 用途 |
|---|---|---|
| Go | 1.26.12以上 | バックエンドビルド（`src/server/go.mod` の `go` ディレクティブ） |
| Node.js | 20.19以上（24.x推奨） | フロントエンドビルド、ビルドスクリプト実行。`package.json` に `engines` は無いため強制はされない |
| npm | Node.js付属 | パッケージ管理、ビルドスクリプト実行 |
| Git | — | ソースコード管理、バージョン情報取得 |
| Playwright の Chromium | `package-lock.json` の Playwright に対応するもの | E2E テスト |
| ffmpeg・vips | — | サムネイルと動画のテスト。無いとそのテストはスキップされ、成功と表示される |
| gcc（Linux だけ） | — | CI と同じ `go test -race`。ビルドには使わない。Windows では入れないので、CI か WSL で確かめる |

> **Note:** SQLite3 ドライバは `modernc.org/sqlite`（pure Go）を使用しているため、ビルドに CGO およびCコンパイラは不要です。

> **CPU:** `npm run build_test_server` が作るテスト用の exe と、配布物の amd64 版は `GOAMD64=v3` でビルドするので、AVX2 の使える CPU
> （目安は Intel の Core i シリーズ第4世代以降・AMD の Ryzen 以降）が要ります。対応していない開発機では、環境変数 `GOAMD64=v1` を指定すると、
> テスト用の exe をその値でビルドします。`go install`（`install_server`・`go_install`）には付けていません（[ADR-0906](../adr/0906-build-amd64-with-goamd64-v3.md)）。

### Android とリリース

Android / Wear OS のアプリを触るときと、配布物を作るときに使うもの。サーバーと Web の画面だけを触るなら要りません。

| ソフトウェア | 用途 |
|---|---|
| Java JDK 17以上 | Gradleビルド（Android/Wear OS）。JDK 11 では動かない |
| Android SDK（Platform 37・Build-Tools・Platform-Tools） | Android / Wear OS の APK のビルドと署名の検査（`apksigner`）、端末への転送（`adb`） |
| Android NDK（r26、Linux 版） | Android 用 gkill_server のビルド（CGO の clang） |
| 7-Zip (7za) | リリースZIP作成（Linux / WSL） |
| rsrc | Windowsリソース埋め込み |
| Inno Setup 6（Windows 側） | Windows インストーラーの作成 |

`npm run release` は WSL で実行する前提なので、NDK と 7za は Windows には入れません。

## 2. リポジトリクローン〜最初の起動

### 手順

先に Git と Node.js を用意します。

- **Windows**: `winget install Git.Git --source winget` と `winget install OpenJS.NodeJS.24 --source winget` を実行し、終わったら **Git Bash** を開いて、下の手順を実行する
  （初期設定の PowerShell では `npm` が動かない。PowerShell を使うなら、`npm` の代わりに `npm.cmd` と打つ）
- **Ubuntu / WSL**: `sudo apt install git` だけでよい。Node.js も入っていなければ、下の `npm run setup_gkill_develop_env` の代わりに
  `bash src/tools/setup_gkill_develop_env.sh` を実行し、終わったら新しい端末を開く
- **macOS**: [9章の「macOS」](#macos手動)の手順で入れ、下の `npm run setup_gkill_develop_env` は飛ばす

**ホームフォルダの直下にはクローンしないでください。** フォルダの名前が、gkill が普段の記録を保存する `$HOME/gkill` と同じになり、
ソースコードと記録が同じフォルダに混ざります。

```bash
# 1. リポジトリのクローン（ホームの直下を避けて、開発用のフォルダの中に作る）
mkdir -p "$HOME/src"
cd "$HOME/src"
git clone https://github.com/mt3hr/gkill.git
cd gkill

# 2. 開発ツールと npm の依存パッケージを入れる（Android とリリースのものは要らなければ、最後に -- --minimal を付ける）
npm run setup_gkill_develop_env

# 3. ビルド（build/test_bin/ に gkill_server ができる）
npm run build_test_server

# 4. 開発用のホームとポートで起動
./build/test_bin/gkill_server --gkill_home_dir "$HOME/gkill_develop" --address 127.0.0.1:19999 --disable_tls
```

`http://127.0.0.1:19999` を開くと、アカウント登録の画面が出ます。ユーザーID とパスワードを決めて登録し、ログインすると使えます。

画面を直しながら確かめるときは、サーバーを動かしたまま、別の端末で次を実行します（保存するとすぐ画面に反映されます）。

```bash
npm run dev -- --api=19999
```

### 普段の記録と混ぜない

**`--gkill_home_dir` と `--address` を必ず付けてください。** 付けずに起動すると、普段使う gkill と同じ `$HOME/gkill` とポート 9999 を使います。
gkill を使っている PC では、開発中のコードが自分の記録を書き換えます。`npm run dev` も、`--api` を付けないと 9999 につながります。

`npm run install_server` と `npm run go_install` は、`go install` で PATH の `gkill_server` を上書きします。普段使っている gkill がある PC では、
代わりに上の `npm run build_test_server` を使ってください。

開発用の記録を消して最初からやり直すときは、サーバーを止めて `$HOME/gkill_develop` を消します。

### 記録が入った状態で試す

リポジトリのサンプルデータをコピーして使えます（元のファイルを変えないように、必ずコピーします）。

```bash
cp -r resources/gkill_sample_data "$HOME/gkill_develop_sample"
./build/test_bin/gkill_server --gkill_home_dir "$HOME/gkill_develop_sample" --address 127.0.0.1:18888 --disable_tls migrate
./build/test_bin/gkill_server --gkill_home_dir "$HOME/gkill_develop_sample" --address 127.0.0.1:18888 --disable_tls
```

`http://127.0.0.1:18888` を開くと、同じ PC からはパスワード無しでログインできます（ID とパスワードは `resources/gkill_sample_data/README.txt`）。
`migrate` は、サンプルデータの形をいまのコードに合わせるためのものです（合っていれば何もしません）。

### コミットの前に

`npm i` / `npm ci` が、コミットのたびに `npm run verify_docs` を実行するフックを設定します。テストの実行方法は [testing-guide.md](testing-guide.md) にあります。

## 3. npm scripts一覧

### 開発

| コマンド | 説明 |
|---|---|
| `npm run dev` | Vite開発サーバー起動（フロントエンドのみ、HMR対応）。`-- --api=<url>` で接続先gkill_serverを指定 |
| `npm run build` | フロントエンドビルド（`type_check` と `build_web` を並列実行） |
| `npm run build_web` | 型チェックを行わず `vite build` のみ実行（出力先は `build/web/`） |
| `npm run lint` | ESLintによるコード検査・自動修正（.vue/.ts/.js対象） |
| `npm run type_check` | TypeScript型チェックのみ実行（`vue-tsc --build`） |

### ビルド・インストール

| コマンド | 説明 |
|---|---|
| `npm run install_server` | フルビルド → `go install`（ヘッドレスHTTPサーバー）。PATH の `gkill_server` を上書きする |
| `npm run build_test_server` | フルビルド → `go build -o build/test_bin/gkill_server(.exe)`（テスト用。E2E とその記録はこれだけを使う。`go install` しないので、PATH にある本番の exe を上書きしない。`npm test` の先頭） |
| `npm run go_install` | Goのみインストール（フロントエンド再ビルドなし）。これも PATH の `gkill_server` を上書きする |

### ビルドパイプライン補助

| コマンド | 説明 |
|---|---|
| `npm run clean_app_embed` | embed用ディレクトリをクリーン |
| `npm run put_version_info_embed` | `version.json`（コミットハッシュ+ビルド日時+バージョン+作業ツリーの tree hash）を生成（`src/tools/put_version_info.mjs`） |
| `npm run copy_web_to_app_embed` | `build/web/`をembedディレクトリにコピー |
| `npm run copy_i18n_to_app_embed` | `src/locales/`をembedディレクトリにコピー |
| `npm run build_manuals` | `resources/manual_src/` の原稿から `build/manual/`（7言語HTMLマニュアル）を生成 |
| `npm run copy_manual_to_app_embed` | `build/manual/`（7言語HTMLマニュアル）をembedディレクトリにコピー |
| `npm run build_export_shell` / `npm run build_export_template` | `vite.export.config.ts` で HTML 出力用の画面部分をビルドし単一テンプレート（`build/export/template.html`）へまとめる |
| `npm run copy_export_template_to_app_embed` | `build/export/template.html` を embed ディレクトリ（`embed/export/`）にコピー |
| `npm run clean_web` | `build/web/`をクリーン |
| `npm run clean_export_shell` | `build/export_shell/`（HTML 出力用の画面部分のビルド結果）をクリーン |
| `npm run prepare_install` | 上記を順次実行（clean_web → clean_app_embed → version生成 → build → html のコピー → HTML 出力用テンプレートのビルドとコピー → i18n のコピー → マニュアルの生成とコピー） |

### リリース

| コマンド | 説明 |
|---|---|
| `npm run release` | リリースゲート → フロントエンドビルド → 全プラットフォーム向けクロスコンパイル → Windows インストーラー → zip 化（`src/tools/package_release.mjs`）→ サンプルデータ生成 → 成果物検証。公開はしない。リリース全体の順序は [gkill-release スキル](../../.claude/skills/gkill-release/SKILL.md) |
| `npm run verify_release_gate` | リリースゲート（`src/tools/verify_release_gate.mjs`）。作業ツリーがクリーン・必須10スイートの attestation が HEAD の tree と一致・E2E のテスト用 `gkill_server`（`build/test_bin/`）も同じ tree・GitHub の CI が HEAD で success・直近 Nightly が success（48時間以内・祖先・依存未変更）を fail-closed で検査し、通れば `release/RELEASE_ATTESTATION_<version>.json` を書く。`release` の先頭で実行される（抜け道フラグ無し。詳細は `operations-guide.md` 3.3） |
| `npm run build_x_compile` | 全ターゲットのクロスコンパイル |
| `npm run build_go_all` | Go ビルドの並列実行（Windows・Linux・Android の各 `gkill_server`） |
| `npm run build_windows_installer` | Windows インストーラー（Inno Setup）を `build/installer/out/` に作る（`src/tools/build_windows_installer.mjs`）。リリースゲートを通らないので配らない（配るのは `npm run release` が作るもの） |
| `npm run copy_android_release` | Android 向け `gkill_server` を APK の `jniLibs` へコピーする（`src/tools/build_mobile.mjs`。`build_android_apk` も先に行う） |
| `npm run prepare_gkill_sample_data` | サンプルデータ入り配布物の生成（`src/tools/package_release.mjs`） |
| `npm run clean_release_zip_src` | zip 化後の中間ディレクトリを削除 |
| `npm run verify_release_artifacts` | リリース成果物の検証 |
| `npm run test_ai_clients_vm` | リリースの前に、VM の中で AI 連携を確かめる（操作は人が行う）。`npm test` には入らないが、リリースゲートには要る |
| `npm run intro_video_vm` / `intro_video_capture` / `intro_video_tts` / `intro_video_compose` / `intro_video_youtube` | 導入動画を作る（VM の用意・撮影・読み上げ・合成・投稿用のファイルの作成）。詳細は `src/tools/intro_video/README.md` |

### ドキュメント・マニュアルのツール

ドキュメントとマニュアルの整合性を保つためのツール群（いずれも Node 標準のみ・依存なし）。

| コマンド / スクリプト | 説明 |
|---|---|
| `npm run vet_plugins` | `src/plugins/` の各 Go モジュールへ `go vet`（CI の `plugins` ジョブが `test_plugins` の前に回す。`npm test` には入っていない） |
| `npm run verify_docs` | ドキュメント検証（`src/tools/verify_docs.mjs`）。件数（handler/req_res/view/dialog/endpoint/i18nキー）をコードの実数と比較、reverse資料の相互リンク・参照パス・Mermaid、マニュアルの生成が最新か・アクセシビリティ（`<main>`/`<caption>`/`th scope`）・言語構成一致・リンクを検査。**`npm test` に組み込まれている**（`build_test_server` の直後） |
| `node src/tools/verify_docs.mjs --list` | 実測メトリクスを表示して終了（件数を更新するときの参照元） |
| `node src/tools/verify_docs.mjs --parity` | 構造パリティ・レポート（基準の日本語に対する各言語マニュアルの見出し/表構造のズレを表示） |
| `npm run build_manuals` | `resources/manual_src/{lang}/{page}.html`（原稿フラグメント）＋ `_layout.html`（共有レイアウト）から 189 マニュアル（7言語 × 27ページ）を生成。`<main>`/表 `<caption>`/`th scope` を自動付与 |
| `npm run manual_capture` / `npm run manual_capture_wear` | マニュアルの画像を撮り直す（`src/tools/manual_capture/`。Wear OS の画面は `_wear`） |
| `npm run build_pages` | GitHub Pages で公開するサイトを `build/pages/` に組み立てる（`src/tools/pages/`）。先に `npm run build_manuals` と `npm run build_test_server` が要る |
| `src/tools/manual_build.mjs` | マニュアル生成の実体。`build_manuals.mjs` と `verify_docs.mjs` の両方から import される |
| `node src/tools/manual_a11y.mjs` | マニュアルのアクセシビリティ検査 |
| `node src/tools/manual_ascii_fix.mjs` | fr/es マニュアルの ASCII 代替表記（アクセント欠落）を辞書ベースで是正（コード/pre/href は保護。要ネイティブレビューの初回パス） |
| `npm run verify_release_artifacts` | リリース成果物（zip/apk/インストーラー/RELEASE_ATTESTATION）の検証。`npm run release` の最後に実行され、ゲート通過後に HEAD が動いていないことも再検査する |
| `src/tools/run_test_suite.mjs` | `npm run test_*` / `verify_docs` の実体。スイートを 1 本実行し、成功したら `test_attestation.local.json` に作業ツリーの tree hash を記録する（`-- --workers=2` のような余剰引数はそのまま渡す。絞り込み引数のときは記録しない） |
| `src/tools/attestation.mjs` | attestation の共有ライブラリ（git ヘルパ・記録の読み書き・ゲートの評価関数・GitHub API）。`run_test_suite.mjs` / `verify_release_gate.mjs` / `put_version_info.mjs` / `verify_release_artifacts.mjs` から import される |
| `src/tools/put_version_info.mjs` | `npm run put_version_info_embed` の実体（`version.json` に `tree_hash` を含めて書く） |
| `src/tools/license_getter.mjs` | 依存パッケージのライセンス情報収集（`npm run license_getter` で `LICENSES_DEPENDENCE` を生成。Go 14モジュール（`src/server` + `src/plugins` の各プラグイン。自動発見）+ npm 本番依存 + Android / Wear OS の Gradle 依存。Gradle 環境が無ければ `--skip-gradle`） |

**マニュアルの編集方法:** マニュアルは手書きHTMLではなく `resources/manual_src/` の原稿（HTMLフラグメント）を編集し、`npm run build_manuals` で `build/manual/` を再生成する。`build/manual/` を直接編集しても `verify_docs` の「生成が最新か」のチェックで検出される。共通の head/style/テーマスクリプトは `_layout.html` に集約されている。

> **注意:** `src/tools/extract_manual_src.mjs` は「元の手書きマニュアル」から原稿を切り出す**一度きりの移行専用**ツール。生成済み（`<main>` を含む）マニュアルに対しては安全ガードで実行を拒否する。

### テスト

| コマンド | 説明 |
|---|---|
| `npm test` | 下のテストと `build_test_server`・`verify_docs` を全部実行する |
| `npm run test_server` | Go のテスト（`src/server`） |
| `npm run test_mcp` | MCP サーバーのテスト（`test_server` にも含まれる） |
| `npm run test_client` | `test_client_unit` と `test_client_e2e` を続けて実行する |
| `npm run test_client_unit` | Vitest のユニットテスト |
| `npm run test_client_e2e` | Playwright の E2E テスト |
| `npm run test_tools` | `src/tools/` のテスト |
| `npm run test_plugins` | `src/plugins/` の各 Go モジュールのテスト |
| `npm run test_android` / `npm run test_wear_os` | Android / Wear OS の Gradle テスト |

詳細は [testing-guide.md](testing-guide.md) を参照してください。

### 静的解析（CodeQL）

GitHub の Code scanning アラートをローカルで再現するためのコマンド（`src/tools/codeql.mjs`）。

| コマンド | 説明 |
|---|---|
| `npm run codeql` | `go` + `javascript-typescript` を解析し、ベースラインに無い指摘が出たら失敗する |
| `npm run codeql -- go` | 言語を指定（`go` / `javascript-typescript` / `java-kotlin`） |
| `npm run codeql -- --all` | `java-kotlin` も含める（Gradle ビルドを伴うためデフォルトの対象外） |
| `npm run codeql -- --update-baseline` | 既知の指摘一覧（`.github/codeql/local-baseline.json`）を今回の結果で作り直す |
| `npm run codeql -- --reuse-db` | データベースを作り直さず、クエリだけ回し直す |
| `npm run codeql -- --required` | CodeQL CLI が無いときスキップではなく失敗にする |

**CodeQL CLI が無い環境ではスキップして正常終了する**ので、`npm test` に入れても失敗しない
（現状 `npm test` には入れていない。CodeQL の解析は言語ごとに10〜30分かかるため）。

| 環境変数 | 説明 |
|---|---|
| `GKILL_CODEQL` | CodeQL CLI の実行ファイル、またはバンドルを展開したディレクトリ。未設定なら PATH とデフォルトの展開先を探す |
| `GKILL_CODEQL_WORK` | データベース・SARIF の保存先。デフォルトは OS のテンポラリ配下。言語ごとに数GBになる |

解析設定は CI（`.github/workflows/codeql.yml`）と同じ `.github/codeql/codeql-config.yml` を共用する。
ローカル専用の設定を別に置くと CI とドリフトするため。詳細な設計判断は `src/tools/README.md` を参照。

### クロスコンパイル

| コマンド | ターゲット |
|---|---|
| `npm run build_windows_amd64` | Windows x86_64（gkill_server.exe、CGO_ENABLED=0） |
| `npm run build_linux_amd64` | Linux x86_64（CGO_ENABLED=0） |
| `npm run build_linux_arm64` | Linux ARM64（CGO_ENABLED=0、クロスコンパイラ不要） |
| `npm run build_linux_arm` | Linux ARM（CGO_ENABLED=0、クロスコンパイラ不要） |
| `npm run build_android_arm` | Android ARM（NDK環境変数必須。`src/tools/build_mobile.mjs`） |
| `npm run build_android_arm64` | Android ARM64（NDK環境変数必須。`src/tools/build_mobile.mjs`） |
| `npm run build_android_apk` | Android APKビルド（Gradle。`src/tools/build_mobile.mjs`） |
| `npm run build_wear_os` | Wear OSビルド（companion + watch） |
| `npm run release` | 全プラットフォームのリリースビルド一括実行 |

### Wear OS

| コマンド | 説明 |
|---|---|
| `npm run setup_wear_os_gradle` | android/からgradlewをwear_os/にコピー（通常は不要。ラッパーはコミット済み） |
| `npm run build_wear_os_companion` | コンパニオンアプリAPKビルド |
| `npm run build_wear_os_watch` | ウォッチアプリAPKビルド |
| `npm run install_wear_os_companion` | adb経由でコンパニオンアプリをインストール |
| `npm run install_wear_os_watch` | adb経由でウォッチアプリをインストール |

### その他

| コマンド | 説明 |
|---|---|
| `npm run setup_gkill_develop_env` | 開発ツールの一括セットアップ（Ubuntu / WSL・Windows）。`-- --minimal` で普段の開発に使うものだけ、`-- --check` で何も入れずに足りないものだけを調べる（[9章](#9-開発ツールの一括セットアップ)） |
| `gkill_server mcp --kind read` | Read MCPサーバー起動 |
| `gkill_server mcp --kind read --transport http` | 同上（HTTPモード。`MCP_TRANSPORT=http MCP_PORT=8808`） |
| `gkill_server mcp --kind write` | Write MCPサーバー起動 |
| `gkill_server mcp --kind write --transport http` | 同上（HTTPモード。`MCP_TRANSPORT=http MCP_PORT=8809`） |
| `gkill_server mcp --kind readwrite` | Read/Write統合MCPサーバー起動 |
| `gkill_server mcp --kind readwrite --transport http` | 同上（HTTPモード。`MCP_TRANSPORT=http MCP_PORT=8810`） |
| `npm run mcp_schema_budget` | tools/list のバイト量が上限内かを確かめる（`gkill_server mcp schema-budget`） |

> `npm run mcp_*`（`mcp_read` / `mcp_write` / `mcp_readwrite`）は `gkill_server mcp --kind …` の別名（`gkill_server` が PATH に要る）。`_http` 付きは
> `--transport http` で起動し、ポートは種別のデフォルト（Read 8808 / Write 8809 / ReadWrite 8810）か `MCP_PORT`。
> 接続先や OAuth 発行者は下記の環境変数か `$GKILL_HOME/configs/gkill_mcp.json`（初回起動時に生成）で指定する。

### MCP HTTPモード開発用環境変数

```bash
export GKILL_BASE_URL=http://127.0.0.1:9999
export GKILL_USER=admin
export GKILL_PASSWORD_SHA256="<sha256 hex>"  # or GKILL_PASSWORD
export MCP_TRANSPORT=http
export MCP_PORT=8808   # Read: 8808, Write: 8809, ReadWrite: 8810
export MCP_OAUTH_ISSUER=http://localhost:8808  # リモート時は公開URL
# export MCP_LOG=access        # MCP のログレベル（デフォルト: access。指定できる値は gkill_server と同じ）
# export GKILL_INSECURE=true  # 自己署名証明書使用時
```

## 4. ビルドパイプライン詳細

`npm run install_server` / `npm run build_test_server`（内部で `prepare_install`）は以下のステップを順次実行します。埋め込みコピーは html / export / i18n / manual の4系統です。

```mermaid
graph TD
    Z["1. clean_web<br/>build/web/削除"] --> A["2. clean_app_embed<br/>embed用ディレクトリ削除"]
    A --> B["3. put_version_info_embed<br/>version.json生成"]
    B --> C["4. type_check<br/>vue-tscによる型チェック"]
    B --> D["4. build_web<br/>vite buildでbuild/web/へ出力"]
    C --> E["5. copy_web_to_app_embed<br/>build/web/をembed/html/にコピー"]
    D --> E
    E --> X["6. clean_export_shell + build_export_shell + build_export_template<br/>HTML出力用の画面部分を単一HTMLへまとめる"]
    X --> Y["7. copy_export_template_to_app_embed<br/>template.htmlをembed/export/にコピー"]
    Y --> F["8. copy_i18n_to_app_embed<br/>locales/をembed/i18n/locales/にコピー"]
    F --> M["9. build_manuals<br/>manual_src/からbuild/manual/を生成"]
    M --> H["10. copy_manual_to_app_embed<br/>build/manual/をembed/manual/にコピー"]
    H --> G["11. go install（build_test_server では go build）<br/>Goバイナリをビルド"]

    style Z fill:#fdd,stroke:#333
    style A fill:#fdd,stroke:#333
    style B fill:#ffd,stroke:#333
    style C fill:#ddf,stroke:#333
    style D fill:#ddf,stroke:#333
    style E fill:#dfd,stroke:#333
    style F fill:#dfd,stroke:#333
    style M fill:#dfd,stroke:#333
    style H fill:#dfd,stroke:#333
    style X fill:#ddf,stroke:#333
    style Y fill:#dfd,stroke:#333
    style G fill:#fdf,stroke:#333
```

**注記:**
- ステップ4の`type_check`と`build_web`は`npm-run-all2`により並列実行されます
- 生成物は `build/` の下へ集まります（`build/web/`・`build/export_shell/`・`build/export/`・`build/manual/`。ほかに Playwright の `build/playwright/` とインストーラーの `build/installer/`）。どれも gitignore 済みで、丸ごと消してよい
- `go install` / `go build` でフロントエンドの成果物が`//go:embed`によりバイナリに埋め込まれます

### version.json の構造

```json
{
  "commit_hash": "0c9fe181...",
  "build_time": "2026-03-19T10:30:00+09:00",
  "version": "1.0.0",
  "tree_hash": "78bf3de6..."
}
```

`tree_hash` はビルドした作業ツリーの tree hash（`src/tools/attestation.mjs` の `workingTree()`。クリーンなら `HEAD^{tree}`）。
`gkill_server version` が `tree:` 行として出力し、E2E の attestation が「E2E が起動したテスト用のバイナリ（`build/test_bin/`）が今のツリーから作られている」ことの
証拠に使う。git が無い環境では `commit_hash` と同じく `unknown` になり、ビルドは止めない。

## 5. クロスコンパイル設定

### 環境変数

SQLite3 ドライバは pure Go 実装（`modernc.org/sqlite`）のため、CGO およびクロスコンパイラ（CC）は不要です。

| ターゲット | GOOS | GOARCH |
|---|---|---|
| Windows x86_64 | windows | amd64（`GOAMD64=v3`） |
| Linux x86_64 | linux | amd64（`GOAMD64=v3`） |
| Linux ARM64 | linux | arm64 |
| Linux ARM | linux | arm |
| Android ARM | android | arm |
| Android ARM64 | android | arm64 |

> **Note:** `GOOS=android` の場合、CGO が有効（`CGO_ENABLED=1`）で NDK の clang をクロスコンパイラ（CC）として使用します。環境変数 `NDK` に Android NDK のパスを設定してください。

### Windows向けビルド時の追加処理

- `rsrc`ツールでアイコン（`public/favicon.ico`）をリソースとして埋め込み

バイナリサイズの削減は `strip` コマンドではなく、ビルド時の `-trimpath -ldflags "-s -w"` で行っている。

## 6. 開発サーバー起動

### フロントエンド開発サーバー

```bash
npm run dev
```

Viteの開発サーバーが起動し、HMR（Hot Module Replacement）が有効になります。フロントエンドのみの開発時に使用します。

接続先のgkill_serverは`--api`で指定できます（デフォルトは`http://localhost:9999`）。

```bash
npm run dev -- --api=http://127.0.0.1:19999
npm run dev -- --api=19999          # ポート番号だけなら 127.0.0.1 を補完
npm run dev -- --api=example.com:9999   # host:port 形式も可
npm run dev -- --api-target=19999   # --api のエイリアス
npm run dev -- --api=19999 --port 5180  # --api以外の引数はそのままviteへ渡る
```

> **PowerShell では、`npm run 〈名前〉 -- 〈引数〉` の `--` が npm に届きません。** `--api` と、`setup_gkill_develop_env` の `--minimal`・`--check` は、
> それでも読めるようにしてあります。ほかの引数（上の `--port` や、`npm run test_client_e2e -- login.spec.ts --headed` など）を渡すときは、
> `npm run dev '--' --api=19999 --port 5180` のように `--` を引用符で囲んでください。

`npm run dev`は`src/tools/dev.mjs`経由でViteを起動します（Viteは未知のCLIオプションをエラーにするため）。`--api`の値は環境変数`GKILL_API_PROXY_TARGET`としてViteに渡され、`vite.config.ts`のproxyが`/api`・`/files`・`/zip_cache`・`/resources/manual`をまとめてその宛先へ転送します。環境変数を直接指定しても同じです（`--api`のほうが優先）。

### バックエンド起動

Go のコードを直したら、サーバーを止めて次のように起動し直します。フロントエンドを作り直さないので、`npm run build_test_server` より速く確かめられます。

```bash
cd src/server/gkill/main/gkill_server
go run . --gkill_home_dir "$HOME/gkill_develop" --address 127.0.0.1:19999 --disable_tls
```

- **フラグを付けずに `go run .` を実行すると、普段使う `$HOME/gkill` とポート 9999 で起動します**（[2章](#普段の記録と混ぜない)）。
- 翻訳ファイルが埋め込み用のフォルダに無いと、起動直後に `open embed/i18n/locales: file does not exist` と出て終了します。`npm run build_test_server` を
  一度実行してあればそろっています。フロントエンドをビルドせずに Go だけを触るときは、先に次の2つを実行します。画面は `npm run dev` で開きます。

```bash
npm run copy_i18n_to_app_embed
npm run put_version_info_embed
```

起動オプションは以下の通りです。

| フラグ | デフォルト | 説明 |
|---|---|---|
| `--gkill_home_dir` | `$HOME/gkill` | ホームディレクトリ |
| `--address` | （なし） | リッスンアドレスを上書き（例: `:19999`, `127.0.0.1:19999`）。未指定なら設定DBの値 |
| `--disable_tls` | `false` | TLSを無効化 |
| `--disable_semantic` | `false` | 意味検索を使わない（サーバ設定より優先。ADR-0122） |
| `--cache_in_memory` | `true` | インメモリキャッシュ有効化 |
| `--cache_reps_local` | `false` | ローカルキャッシュ有効化 |
| `--goroutine_pool` | `runtime.NumCPU()` | ゴルーチンプール数 |
| `--cache_clear_count_limit` | `3000` | ブラウザに残した応答を1件ずつ消す上限（超えたらまとめて全部消す） |
| `--cache_update_duration` | `1m` | 「更新を監視」を有効にした記録保管場所（デフォルトは無効）のDBファイルが外から書き換わったときに、読み直す間隔 |
| `--pre_load_users` | （なし） | 起動時にリポジトリを先読みするユーザ（複数指定可） |
| `--log` | `error` | ログレベル: none/error/warn/info/access/debug/trace/trace_sql |
| `--log_rotate_max_bytes` | `33554432` | ログファイル1つの上限バイト数。超えたら新しいファイルに切り替える（0以下なら切り替えない） |
| `--log_rotate_keep` | `5` | 残しておく古いログファイルの数（0以下なら残さない） |

### フロント＋バック同時開発

フロントエンド開発サーバー（`npm run dev`）とバックエンド（`go run`）を同時に起動して開発できます。`npm run dev -- --api=<url>`で、起動したバックエンドのポートに向き先を合わせてください。プロキシ設定の実体は`vite.config.ts`の`server.proxy`です。

## 7. Android NDK/SDK設定

Android向けビルドには以下の環境変数が必要です。

| 環境変数 | 説明 |
|---|---|
| `NDK` | Android NDKのルートパス |
| `ANDROID_HOME` または `ANDROID_SDK_ROOT` | Android SDKのパス（APKビルド時） |

```bash
# 例（Linux）
export ANDROID_HOME=/path/to/android-sdk
export NDK=$ANDROID_HOME/ndk/26.3.11579264
```

`NDK` に渡すのは Linux 版の NDK です（`src/tools/build_mobile.mjs` が `linux-x86_64` の clang を使う）。
[9章](#9-開発ツールの一括セットアップ) のコマンドで入れた場合は、自動で設定されます（Windows では `ANDROID_HOME` だけ）。

## 8. Wear OSビルド前準備

Gradleラッパー（`gradlew` / `gradlew.bat` / `gradle/wrapper/gradle-wrapper.jar` /
`gradle/wrapper/gradle-wrapper.properties`）は`src/wear_os/`にコミット済みなので、
通常このステップは不要です。`src/android/`側とバージョンを揃え直したいときだけ実行してください。

```bash
npm run setup_wear_os_gradle
```

### Wear OSビルド

```bash
# コンパニオンアプリ + ウォッチアプリ一括ビルド
npm run build_wear_os

# 個別ビルド
npm run build_wear_os_companion
npm run build_wear_os_watch

# adb経由でインストール
npm run install_wear_os_companion
npm run install_wear_os_watch
```

## 9. 開発ツールの一括セットアップ

x86_64 の Ubuntu / WSL と Windows では、必要なものを1つのコマンドで入れられます。

```bash
npm run setup_gkill_develop_env                          # 全部（Android とリリースのものまで。Android SDK などで数 GB 使う）
npm run setup_gkill_develop_env -- --minimal             # 普段の開発（ビルド・起動・テスト）に使うものだけ
npm run setup_gkill_develop_env -- --check               # 何も入れずに、足りないものだけを調べる
npm run setup_gkill_develop_env -- --minimal --check     # 普段の開発に使うものだけを調べる

# Node.js が無い Ubuntu から始めるとき（--minimal も付けられる）
bash src/tools/setup_gkill_develop_env.sh
```

入れるもの:

| 入れるもの | Ubuntu / WSL | Windows |
|---|---|---|
| Go | 公式の配布物（`src/server/go.mod` の `go` の行のバージョン） | winget `GoLang.Go` |
| Node.js | 公式の配布物（CI と同じ 24 系の最新） | 先に自分で入れる（2章） |
| ffmpeg・vips | apt `ffmpeg`・`libvips-tools` | winget `Gyan.FFmpeg`・`libvips.libvips` |
| gcc | apt `gcc`・`libc6-dev` | 入れない |
| npm の依存パッケージ | `npm ci` | 同左 |
| Playwright の Chromium | `playwright install --with-deps chromium`（使うライブラリも apt で入れる） | `playwright install chromium` |
| **ここから下は `--minimal` では入れない** | | |
| JDK 17 | apt `openjdk-17-jdk` | winget `EclipseAdoptium.Temurin.17.JDK` |
| rsrc | `go install`（スクリプトに書いた固定のバージョン） | 同左 |
| Android SDK Platform・Build-Tools・Platform-Tools | 公式の `sdkmanager`。Platform は `build.gradle.kts` の `compileSdk` と同じ数（`npm run test_tools` が比べて検査する） | 同左 |
| Android NDK・7za | `sdkmanager`・apt | 入れない（配布物は WSL で作る） |
| Inno Setup 6 | 入れない（Windows 側で入れる） | winget `JRSoftware.InnoSetup` |

- **入っているものは入れ直しません。** 何度実行しても同じ結果になります。設定済みの `ANDROID_HOME`・`NDK`・`JAVA_HOME` も変えません。
- **`node_modules` があれば変えません。** `node_modules` には OS ごとに違う部品が入るので、Windows と WSL で同じフォルダを使っているときに入れ直すと、
  もう一方で動かなくなるためです。両方の OS で開発するなら、フォルダを分けてクローンしてください。
- **利用規約には自動で同意しません。** Android SDK は、入れる前に規約の URL を出すので、内容を確かめて `y` か `N` で答えます。
  `sdkmanager` に任せないのは、今のものは答えを待たずに同意済みとして入れるためです。答えられない所（CI など）では入れません。
  winget が同意を求めたときも、自分で答えてください。
- 1つ入れられなくても、残りを続けます。最後に検査し、項目ごとに OK / 不足 / 注意 と直し方を出します。必須のものが足りなければ終了コードは 1 です。
  環境変数やフォルダがあるかではなく、Chromium が起動するか、NDK の clang や `apksigner` の実物があるかを見ます。
- Ubuntu / WSL では、公式のチェックサムと比べてから `~/.local/share/gkill_develop/` に入れます。環境変数と PATH は `~/.config/gkill/develop_env.sh` に書き、
  `~/.bashrc` にはそれを読む1行だけを足します。
- Windows では、Android SDK を Android Studio と同じ `%LOCALAPPDATA%\Android\Sdk` に入れ、`ANDROID_HOME` を利用者の環境変数に設定します。
- Windows では、途中で「変更を許可しますか」が何度か出ます。**2分答えないと、入れずに次へ進みます。** 手前に出ず、タスクバーで盾のアイコンが
  点滅するだけのこともあります。入れ損ねたものは、もう一度実行すると、それだけを入れます。
- APK の署名鍵（と、Ubuntu / WSL では Windows 側の Inno Setup）は、配布物を作る人にだけ必要なので「注意」として出します。
  署名鍵は設定されていない項目の名前だけを出し、値は出しません。

本体は `src/tools/setup_gkill_develop_env.sh`（Ubuntu / WSL）と `src/tools/setup_gkill_develop_env_windows.mjs`（Windows）、npm からの入口と検査は
`src/tools/setup_gkill_develop_env.mjs` です。この形にした理由は [ADR-0907](../adr/0907-setup-command-installs-everything.md) にあります。

### macOS（手動）

macOS 用の導入コマンドはありません。Homebrew などで入れてください。

```bash
brew install go node@24 git ffmpeg vips
npm ci
npx playwright install chromium
npm run setup_gkill_develop_env -- --minimal --check   # 足りないものを調べる
```

**macOS は作者の環境に無く、動くことを確かめていません**（`gkill_server` のコンパイルが通ることだけ確かめています）。配布物もありません。

## 10. トラブルシューティング

### よくある問題

| 症状 | 原因 | 解決方法 |
|---|---|---|
| `vue-tsc`でメモリ不足 | Node.jsのヒープメモリ制限 | `npm run type_check`は`--max-old-space-size=8192`付きで実行されます |
| `go.mod` / `go.sum` のエラー | 依存の宣言とコードの不一致 | `cd src/server && go mod tidy`。`src/server` の依存を変えたら、それを参照する `src/plugins/` の各モジュールでも `go mod tidy` を実行する |
| `gkill_server` やサーバーの Go のテストが `open embed/i18n/locales: file does not exist` で終了する | クローンした直後で、埋め込み用のファイルがまだ無い | `npm run copy_i18n_to_app_embed` と `npm run put_version_info_embed` を実行してからビルドし直す（`npm run build_test_server` なら自動） |
| `verify_docs` が「build/manual が存在しない」で失敗する | マニュアルをまだ生成していない（追跡していない生成物） | `npm run build_manuals`（コミット前のフックは、無ければ自動で作る） |
| `gkill_server` が見つからない（`npm run mcp_*` など） | PATH に無い | `./build/test_bin/gkill_server` を直接実行するか、`$(go env GOPATH)/bin` を PATH に足して `npm run install_server` を実行する（普段使っている gkill を上書きすることに注意） |
| PowerShell で `npm` を実行すると「スクリプトの実行が無効になっている」と出る | Windows の初期設定では、PowerShell が `npm.ps1` を実行できない | コマンドプロンプトで実行するか、`npm` の代わりに `npm.cmd` と打つ |
| E2E テストが `Vite dev server failed to start within 60 seconds` で失敗する | 同じフォルダで `npm run dev` が動いている。Vite は同じプロジェクトの開発サーバーを2つ起動しない | `npm run dev` を止めてから実行する |
| `npm run` に付けた引数が使われない（PowerShell） | `--` が npm に届く前に消える | `'--'` と引用符で囲む（[6章](#6-開発サーバー起動)） |
| Vite や Vitest が「native binding が見つからない」で起動しない | `node_modules` を別の OS で入れた | 使う OS で `npm ci` を実行する。Windows と WSL ではフォルダを分ける |
| Wear OSビルドで`gradlew not found` | ラッパーが破損している/消えている（通常はコミット済み） | `npm run setup_wear_os_gradle`で`src/android/`から入れ直す |

## 関連資料

- [folder-structure.md](folder-structure.md) — プロジェクトのディレクトリ構成
- [operations-guide.md](operations-guide.md) — デプロイ・運用手順
- [program-spec.md](program-spec.md) — プログラム仕様（アーキテクチャ詳細）
