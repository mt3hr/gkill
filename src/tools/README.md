# tools

gkill プロジェクト用のユーティリティスクリプト。

## ファイル一覧

| ファイル | 内容 |
|---|---|
| `dev.mjs` | `npm run dev` の実体。`--api=<url>` で接続先gkill_serverを指定してViteを起動する |
| `license_getter.mjs` | `npm run license_getter` の実体。依存ライブラリのライセンス一覧を `LICENSES_DEPENDENCE` に出力する |
| `verify_docs.mjs` | `npm run verify_docs` の実体。資料の件数・リンク・Mermaid・マニュアルが最新か・境界対応表（`documents/reverse/cross-boundary-map.md` の表とコードが一致するかの確認）・ADR の番号の範囲・reverse 資料の索引の漏れ・個人情報パターン・ユーザー向け資料の用語（開発コード名の大文字形・小文字形と内部識別子。`<code>` / `<pre>` の中は除く）・テストファイルの索引の漏れ（`src/plugins/` の独立モジュールを除く全テストファイルについて、それを指す記述がいずれかの `ABOUT_TEST.md` にあること。名前は前後の区切り付きで調べ、同名のテストが複数あるときはパス付きの記述か、そのファイルだけを配下に持つ `ABOUT_TEST.md` の記述だけを数える）・`src/server/ABOUT_TEST.md` の分類表の和と合計行の一致 等の自動チェック |
| `build_manuals.mjs` | `resources/manual_src/` から `build/manual/` を生成し、`resources/manual_images/{lang}/` の画像を `build/manual/{lang}/images/` へコピーする |
| `build_export_template.mjs` | `vite.export.config.ts` が出した `build/export_shell/` を、外部参照のない1枚の `build/export/template.html` へまとめる（`embed/export/` へは `copy_export_template_to_app_embed` がコピーする） |
| `manual_build.mjs` | マニュアル生成の共通ロジック（`build_manuals.mjs` / `verify_docs.mjs` から利用） |
| `manual_a11y.mjs` | マニュアルのアクセシビリティ検査ヘルパー |
| `manual_ascii_fix.mjs` | マニュアル内の文字化け・ASCII 修正ユーティリティ |
| `extract_manual_src.mjs` | 手書きだったころのマニュアル（当時の保存先は resources/manual。いまは無い）から `manual_src/` を抽出した一度きりの移行ツール |
| `verify_release_artifacts.mjs` | `npm run release` 成果物の検証（存在・SHA-256・同梱プラグインの zip の中身・APK 署名・リリースゲート記録との一致） |
| `verify_release_gate.mjs` | `npm run verify_release_gate` の実体。`npm run release` の先頭で、テスト済み attestation・GitHub の CI / Nightly を検査して通らなければ止める |
| `run_test_suite.mjs` | `npm run test_*` / `npm run verify_docs` の実体。スイートを 1 本実行し、成功時に `test_attestation.local.json` へ作業ツリーの tree hash を記録する。スイートへは環境変数 `GKILL_HOME` を消して渡す（テストが本物のホームを読み書きしないように） |
| `test_server_bin.mjs` | テスト用の `gkill_server` の場所（`build/test_bin/`）。`build` で `go build -o` する（`npm run build_test_server` が `prepare_install` のあとに呼ぶ。`go install` しない）。E2E と E2E の記録はここの exe だけを使う |
| `attestation.mjs` | 上 2 つと `put_version_info.mjs` / `verify_release_artifacts.mjs` の共有ライブラリ（git ヘルパ・記録の読み書き・評価関数・GitHub API） |
| `put_version_info.mjs` | `npm run put_version_info_embed` の実体。`embed/version.json`（commit / build_time / version / tree_hash）を書く |
| `__tests__/attestation.test.mjs` | 上記のうち attestation / run_test_suite（引数許可リスト）/ verify_release_gate のテスト（`npm run test_tools`、`vitest.config.tools.ts`） |
| `build_windows_installer.mjs` | Windows インストーラー（Inno Setup）を `build/installer/` に作る（`npm run build_windows_installer`。ADR-1004）。`--release` で `release/` へインストーラーと同梱プラグインの zip を置く（`npm run release` が使う。ADR-0904） |
| `__tests__/windows_installer.test.mjs` | `gkill.iss` が呼ぶサブコマンドと `[Code]` の中身、プラグインの一覧の生成のテスト |
| `__tests__/release_scripts.test.mjs` | run_test_suite の記録条件・put_version_info・verify_release_artifacts の判定関数、package_release の配布名・build_mobile の versionCode・gradle_wrapper の呼び方のテスト |
| `npm_audit_gate.mjs` | Nightly の npm audit の判定。high 以上を失敗とし、`npm_audit_allowlist.json` に名指しした開発用依存の advisory だけ条件付きで通す |
| `npm_audit_allowlist.json` | 上の例外リスト（修正版の無い開発用依存の advisory だけ。GHSA ID・パッケージ名・対象範囲・理由・見直し期限） |
| `__tests__/npm_audit_gate.test.mjs` | npm_audit_gate の出力の読み方・例外リストの検証・判定条件のテスト |
| `__tests__/verify_docs.test.mjs` | `verify_docs.mjs` のルール判定・件数の一致確認・用語検査のテスト |
| `test_plugins.mjs` | `npm run test_plugins` / `npm run vet_plugins` の実体。`src/plugins/` 配下の各 Go モジュールに `go test` / `go vet` を実行する |
| `gradle_test.mjs` | `npm run test_android` / `npm run test_wear_os` の実体。gradlew は `gradle_wrapper.mjs` 経由で呼ぶ |
| `gradle_wrapper.mjs` | gradlew を絶対パスで呼ぶ共有部品。Windows では `cmd /d /s /c <絶対パス>gradlew.bat`、それ以外は `<絶対パス>gradlew`。パスなしの `gradlew.bat` は `NoDefaultCurrentDirectoryInExePath` が設定された環境で見つからない |
| `build_mobile.mjs` | Android 向け `gkill_server`（`server arm` / `server arm64`。環境変数 `NDK` と embed 済みのフロントエンドが要る）、APK への同梱（`copy_server`）、APK のビルド（`apk android` / `apk wear_companion` / `apk wear_watch`。`versionCode` は package.json のバージョンから計算し、未署名の出力なら止める）。`npm run build_android_*` / `build_wear_os_*` / `copy_android_release` の実体 |
| `package_release.mjs` | `release/` の zip 化（`binaries`）とサンプルデータの zip（`sample_data`）。7za を使う。作る名前は `verify_release_artifacts.mjs` の一覧と同じ（一致をテストで確かめる）。`npm run release` / `prepare_gkill_sample_data` の実体 |
| `setup_gkill_develop_env.mjs` | `npm run setup_gkill_develop_env` の入口と検査。Ubuntu / WSL では下の `.sh`、Windows では `setup_gkill_develop_env_windows.mjs` を実行する。`-- --minimal` で普段の開発に使うものだけ、`-- --check` で何も入れずに検査だけ。使う実物（Go・Chromium の起動・JDK 17・NDK の clang・`apksigner` など）があるかを調べ、必須のものが足りなければ終了コード 1 を返す |
| `setup_gkill_develop_env.sh` | Ubuntu / WSL への導入。Node.js の無い状態からも始められるように bash だけで書いてある。入れるものは `documents/reverse/dev-setup.md` の9章 |
| `setup_gkill_develop_env_windows.mjs` | Windows への導入（winget と公式のコマンド）。npm の依存パッケージを入れる前に動くので、Node.js の標準の機能だけで書いてある |
| `check_develop_packages.mjs` | npm の依存パッケージ（`packages`）と Playwright の Chromium（`chromium`）が、この OS で実際に動くかを確かめる。上の3つが別のプロセスで呼ぶ |
| `__tests__/setup_gkill_develop_env.test.mjs` | 引数の読み方・不足の判定・終了コード・署名鍵の値を出さないこと・自動で同意しないこと・今ある `node_modules` を変えないこと・入れるバージョンがビルド設定と一致することのテスト |
| `codeql.mjs` | `npm run codeql` の実体。CI と同じ設定で CodeQL をローカル実行し、ベースラインに無い指摘が出たら失敗する。CodeQL CLI が無ければスキップして正常終了する |
| `__tests__/codeql.test.mjs` | codeql の結果の読み取りと、ベースラインとの比較のテスト |
| `__tests__/dev.test.mjs` | dev の接続先の指定（Vite へ渡す前に取り除く・短い書き方を補う）のテスト |
| `__tests__/termux_setup.test.mjs` | `src/installer/termux/gkill_termux_setup.sh` の静的検査 |
| `__tests__/vite_precache.test.mjs` | `vite.config.ts` の、mermaid だけが使うチャンクを PWA の precache から外す判定のテスト |
| `ai_clients_vm/` | リリース前に、VM でインストーラーの AI 連携とサンプルデータが動くことを確かめる（`npm run test_ai_clients_vm`。利用者が VM のウィンドウで操作する）。本体は `verify_ai_clients_vm.mjs`、サンプルデータの確認は `sample_data_vm.mjs`（単独で実行する入口は `verify_sample_data_vm.mjs`。ゲートの記録は付かない）、VM の中を操作する部品は `vm_guest.mjs`、文字列の組み立てと判定は `checks.mjs` |
| `__tests__/ai_clients_vm.test.mjs` | 上の `checks.mjs` のテスト |
| `intro_video/` | 導入動画の撮影パイプライン（`npm run intro_video_vm` / `intro_video_tts` / `intro_video_capture` / `intro_video_compose` / `intro_video_youtube`）。説明文を VOICEVOX / Piper で読み上げ、VirtualBox の VM の中で Edge と Windows を本物のマウスとキーボードで操作して読み上げの長さに合わせて録画し、カーソルと字幕と読み上げを重ねて mp4 にする。`npm test` には入れない。詳細は [intro_video/README.md](intro_video/README.md) |
| `__tests__/intro_video.test.mjs` | 上の純粋関数（VM の設定と VBoxManage の引数・マウスの軌跡と座標の換算・場面の時刻・字幕・重ねるカーソル・WAV の連結と配置・読みの辞書と読み上げの準備・合成の引数）のテスト |
| `manual_capture/` | マニュアルのキャプチャを撮る（`npm run manual_capture -- [--lang ja,en] [--page <ページ>] [--out <フォルダ>] [--check]`。`--lang` を付けなければマニュアルにある全言語を撮る）。言語ごとにサンプルデータを `build/manual_capture/home/` へコピーし直し、テスト用の gkill_server（`build/test_bin/`）を空きポートで起動し直して（場面が足した記録が次の言語の画面に写り込まないように）、Playwright の Chromium で `scenes/*.mjs` に書いた場面を、その言語の画面で撮る（場面が押すボタンは `src/locales/<言語>.json` の表示文字列で探し、入力する例は `scenes/examples.mjs` の言語ごとの文字列を使う）。デフォルトの保存先は `resources/manual_images/{lang}/`（マニュアルの画像の1次格納先）。`--check` は書いたマニュアルを実際のヘルプ・チュートリアルのダイアログで確かめる用の場面（`--out build/manual_capture/check` などへ）。ブラウザの時計とタイムゾーンを固定するので撮り直しても同じ画像になる（時計を止めているので、ライフログビュー・タスクの列を足したあとの検索は始まるまで数十秒近くかかる（サンプルデータで測った値））。場面が止まったときの画面は `build/manual_capture/failed/<言語>/` に残る。`npm test` には入れない |
| `manual_capture/wear_capture.mjs` | 腕時計（Wear OS）とスマートフォンの連携アプリの画面を、エミュレータで撮る（`npm run manual_capture_wear -- [--lang ja,en] [--out <フォルダ>]`。`--lang` を付けなければ全言語）。起動済みのスマートフォンと腕時計のエミュレータが1台ずつ要り、`src/wear_os/` のリリース版 APK を入れてアプリの言語を切り替え、連携アプリの設定画面（ロック画面が外れたことを確かめてから撮る）・時計の最初の画面・気分の星を押した確認画面を撮る。押す場所は uiautomator の部品の並びから `wear_lib.mjs` が出す。`npm test` には入れない |
| `pages/` | GitHub Pages で公開するサイトを `build/pages/` に組み立てる（`npm run build_pages`。先に `npm run build_manuals`）。入口ページと読みもの2ページ（`resources/pages/`。日本語の本文は HTML、ほか6言語は `texts/` にあり、組み立てるときに言語ごとのページにして `/en/` などのフォルダに置く）・英語版の導入動画（`documents/video/`）・7言語のマニュアル・サンプルデータを画面の操作で「HTML エクスポート」した2ページ。サンプルはコミットせず毎回出力し、記録が出ること・通信しないこと・画像が読めることを確かめる。別の言語のページへのリンク・説明文・共有用の画像の指定・`sitemap.xml` も付ける。マニュアルに付けるのはサイトに載せる分だけで、アプリの中のヘルプは変わらない。サンプルは検索結果に出さない。公開は `.github/workflows/pages.yml`。`capture_screens.mjs` は、読みものに載せる gkill の画面をサンプルデータから撮って `build/pages_screens/` に出す（公開のたびには使わない）。`render_share_images.mjs` は、サイトのリンクを SNS に貼ったときに出る画像（日本語用と英語用）を同じ場所に出す（見出しか画面の見た目が変わったときだけ使う） |
| `__tests__/pages.test.mjs` | 上の `pages_lib.mjs` と各言語のページのリンク先・画像・6言語の文章の過不足・検索と共有のための情報、`pages.yml` のきっかけと権限のテスト |
| `__tests__/manual_capture.test.mjs` | 上の純粋な部品（`capture_lib.mjs` の引数・場面の定義の検査・出力先・番号マークと切り抜きの位置・サーバへ渡す環境と引数・表示文字列の取得のしかた、`wear_lib.mjs` の端末の見分けと押す場所）と、リポジトリの場面の定義が全言語で検査を通ることのテスト |

## リリースゲート（run_test_suite.mjs / attestation.mjs / verify_release_gate.mjs）

「Nightly とローカルの `npm test` が成功したコミットだけリリースする」を人の記憶に頼らず自動チェックで守らせる
（指摘 F-006 はリリース工程に検証ギャップがあった実例）。
リリース全体の順序（マニュアルの画像の撮り直し・公開・導入動画の撮り直しを含む）は `.claude/skills/gkill-release/SKILL.md`、
ゲートの規約の基準は `.claude/skills/gkill-build-test/SKILL.md`「リリースゲート（テスト済み attestation）」、経緯と却下案は
`documents/adr/0901-release-requires-tested-attestation.md`。

```bash
npm run test_server                       # 通れば test_attestation.local.json に test_server を記録
npm run test_client_e2e -- --workers=2    # 余剰引数はそのまま渡す。並列度は記録される
npm run test_client_unit -- xxx.test.ts   # 絞り込みなので記録されない（警告だけ出る）
npm run verify_release_gate               # release の先頭で自動実行。単体でも使える
```

### なぜ commit SHA ではなく tree hash に結び付けるか

attestation は「作業ツリーの tree hash」に結び付ける。dirty なツリーでテストを通し、そのまま全部コミットすれば
`HEAD^{tree}` が一致するので再テスト無しでリリースできる。ゲート側は「作業ツリーがクリーン」を別に要求するので、
結局「`HEAD^{tree}` == attested tree」＝テスト済みコミット、と同値になる。commit SHA に結び付けると
「テスト → コミット」の順序が全部再テストになる。

### なぜ git を `-c core.autocrlf=true` で呼び、クリーン判定に `git status` を使わないか

release は WSL で動くが、WSL 側の git は autocrlf 未設定で、Windows が CRLF で checkout した追跡ファイル
百数十件が誤って dirty と判定される（実測）。さらに `git status` は index の stat cache と**サイズが違うだけ**で
内容を読まずに modified と言う（`ie_modified` の `DATA_CHANGED` 短絡）ので、`-c core.autocrlf=true` を付けても
CRLF でサイズが変わったファイルは誤って dirty と判定されたまま。`git diff --name-only HEAD` は内容を改行変換のうえで比べる
（`diffcore_skip_stat_unmatch`）ので、クリーン判定はこれと `git ls-files --others --exclude-standard` で行う。

### 記録しない引数

余剰引数はスイートへそのまま渡す。並列度・レポータ形式（go `-p` / `-count` / `-v` / `-timeout`、vitest `--pool` /
`--maxWorkers` / `--no-file-parallelism` / `--reporter`、playwright `--workers` / `--retries` / `--reporter`）は
網羅性を変えないので記録する。それ以外（`-run`、`--grep`、ファイル名）は「全件通った」と言えないので記録しない。
`verify_docs` / `test_plugins` / `test_android` / `test_wear_os` は引数が検査内容そのものを置き換える
（`--list` は検査せず exit 0、`vet` はテストでない、Gradle は引数が `test` タスクを置き換える）ので、
引数が 1 つでもあれば記録しない。記録しない場合も exit は 0（スイート自体は通っている）。

### E2E はテスト用の gkill_server（build/test_bin/）の tree も記録する

E2E は `build/test_bin/` の `gkill_server`（`npm run build_test_server` が `test_server_bin.mjs` で作る）を起動するので、
古いバイナリで通しても現在のツリーを検証したことにならない。PATH の `gkill_server` は見ない（開発機では本番サービスの実体であることがある）。
`put_version_info.mjs` が `version.json` に `tree_hash` を埋め込み、`gkill_server version` が `tree:` 行で出す。
ランナーはそれを `server_tree` として記録し、ゲートは attested tree との一致を要求する。
`version` サブコマンドも `PersistentPreRun` でログを初期化するので、run-e2e.mjs と同じ
`--gkill_home_dir <home>/gkill_test --log none` を付けて呼ぶ（本番の `~/gkill/logs` を触らない）。

### 記録ファイルは .gitignore の明示行で無視する

`test_attestation.local.json` は `*.local`（`.local` で終わる名前にしか一致しない）では無視されない。
無視されていないと自分自身が作業ツリーを汚し、tree hash も clean 判定も正しくなくなるので、
`assertAttestationIgnored` が `git check-ignore` で確かめてから記録・検査する。

### gradle_test.mjs — ラッパーは絶対パスで呼ぶ

Windows で `gradlew.bat` と**パスなしの名前**を cmd へ渡してはいけない。
`NoDefaultCurrentDirectoryInExePath=1` が設定された環境ではカレントディレクトリを探索しないので、
`cwd` を渡していても「gradlew.bat は、内部コマンドまたは外部コマンド… として認識されていません」で失敗する。
探索順の問題であって作業ディレクトリの問題ではないため、`cwd` を直しても解決しない。

`shell: true` も使わない。引数がエスケープされずに連結されるだけで（Node が DEP0190 で警告する）、
`.\gradlew.bat` のようなパスはバックスラッシュが消えて `.gradlew.bat` になってしまう。
`cmd.exe /d /s /c <絶対パス> <タスク>` を `shell: false` で起動するのが一番素直で、エスケープの余地も無い。

## npm_audit_gate.mjs

Nightly の `npm_audit` ジョブの実体（`node src/tools/npm_audit_gate.mjs`）。`npm audit --json` を全依存と `--omit=dev` の
2回回し、`npm audit --audit-level=high` と同じく high 以上の advisory があれば非 0 で終わる。
例外は `npm_audit_allowlist.json` に GHSA ID で名指しした advisory だけで、次をすべて満たす間に限って通す。

| 条件 | 外れたら |
|---|---|
| 本番依存（`--omit=dev`）の監査に出てこない | 例外リストに関係なく NG（本番依存は例外にできない） |
| `package` と `range` が advisory の今の内容と一致する | NG。対象範囲の変化は修正版が出たしるしなので、上げられるか確かめる |
| `review_by`（UTC の日付）を過ぎていない | NG。修正版の有無を確かめ、例外を消すか期限を延ばす |

例外の書き方（`range` は `npm audit --json` の `via[].range` の文字列をコピーする。GitHub の advisory ページの表記とは空白が違う）:

```json
{
  "exceptions": [
    {
      "id": "GHSA-xxxx-xxxx-xxxx",
      "package": "〈パッケージ名〉",
      "range": "<=1.2.3",
      "reason": "修正版が無い理由・開発用依存である経路・攻撃の入口が無い理由",
      "review_by": "YYYY-MM-DD"
    }
  ]
}
```

- **例外に入れてよいのは「修正版が公開されていない・開発用依存だけ」の advisory に限る。** 修正版があるなら依存を上げるか
  `package.json` の `overrides` で下限を指定する
- どの advisory にも該当しない例外は警告だけ出す（失敗にはしない）。不要になったら消す
- `npm audit` の出力が読めない・例外リストの形が違うときも NG（fail-closed）
- 例外リストは `attestation.mjs` の `DEPENDENCY_MANIFESTS` に入っているので、触ったら Nightly を実行し直すまでリリースゲートは通らない
- `npm run` 経由でなく直接呼び出したときは、Windows では `cmd.exe /d /s /c npm` で npm を呼ぶ（`npm.cmd` を `shell: true` 無しで解決するため。
  `gradle_test.mjs` と同じ理由）

経緯と却下案は `documents/adr/0902-npm-audit-allowlist-for-unfixed-dev-dependencies.md`。

## dev.mjs

Vite開発サーバーを起動するラッパー。Viteは未知のCLIオプションをエラーにするため、`--api` / `--api-target` をここで取り除き、`GKILL_API_PROXY_TARGET` 環境変数に変換してViteへ渡す（`vite.config.ts` の `server.proxy` がこれを読む）。`--api` 以外の引数はそのままViteへ渡す。

```bash
npm run dev                                  # http://localhost:9999 (デフォルト)
npm run dev -- --api=http://127.0.0.1:19999
npm run dev -- --api=19999                   # ポート番号だけなら 127.0.0.1 を補完
npm run dev -- --api=19999 --port 5180
```

優先順位は `--api` > 環境変数 `GKILL_API_PROXY_TARGET` > デフォルト値。

PowerShell では `--` が npm に届かず、`--api` は引数ではなく環境変数 `npm_config_api` に入るので、それも読む（読み落とすと、指定したつもりでもデフォルトの 9999 につながる）。

## license_getter.mjs

依存パッケージのライセンス一覧をリポジトリルートの `LICENSES_DEPENDENCE` に生成する。4セクション構成:

| セクション | ソース | 内容 |
|---|---|---|
| Go Modules | `src/server` + `src/plugins` 配下の全 go.mod（14モジュール自動発見） | 推移依存含む本文全文。`path@version` でモジュール横断の重複排除。リポジトリ内 replace（自プロジェクト）は除外。モジュールの中に入っている別のソフト（go-pdfium の PDFium）は、LICENSE に書かれていないので `EMBEDDED_IN_GO_MODULES` に手動で足す |
| Node.js Modules | ルート `package-lock.json` (v3) | ルート package.json の dependencies から到達可能な本番依存のみ（devDependencies はビルドツールチェーンであり配布物に含まれないため対象外）。本文全文 |
| Android (Gradle) | `src/android` の `releaseRuntimeClasspath` | 推移依存のライセンス名+URL（POM から抽出、無ければ親 POM を追跡）。テスト専用依存は配布物に入らないため対象外 |
| Wear OS (Gradle) | `src/wear_os` の phone_companion + watch_app（同上） | 同上（2プロジェクトを GAV で重複排除して統合） |

```bash
npm run license_getter                 # 全セクション収集
npm run license_getter -- --skip-gradle  # Gradle 環境が無い環境用（該当セクションは未収集の注記のみ）
```

**前提:**
- `go` が PATH にあること（`go mod tidy` は実行しない。go.mod / go.sum への副作用なし）
- `npm ci`（または `npm i`）済み
- Gradle 部のみ JDK + Android SDK（無ければ `--skip-gradle`）

出力は全セクション成功後に一括書き出し（途中失敗で既存ファイルを中途半端に書き換えない）、エントリはソート済みで2回実行しても diff が出ない。

## codeql.mjs

GitHub の Code scanning アラートを push する前に手元で再現する。

```bash
npm run codeql                       # go + javascript-typescript
npm run codeql -- go                 # 言語を指定
npm run codeql -- --all              # java-kotlin も含める（Gradle ビルドを伴う）
npm run codeql -- --update-baseline  # 既知の指摘一覧を今回の結果で作り直す
npm run codeql -- --reuse-db         # データベースを作り直さず、クエリだけ回し直す
npm run codeql -- --required         # CodeQL CLI が無いとき失敗にする
```

**CodeQL CLI が無ければスキップして正常終了する。** 環境が揃っている開発機だけで検査が働き、
揃っていない環境（CI の他ジョブや他の開発機）では検査せずに通るので、`npm test` に混ぜても失敗しない。
無いことを失敗として扱いたいときだけ `--required` を付ける。

### 設定ファイルは新しく作らない

解析対象パス（`paths-ignore`）は `.github/codeql/codeql-config.yml` を **CI と共用**する。
ローカル専用の設定を別に置くと CI とドリフトして、
「ローカルでは消えたのに CI では出る」という一番タチの悪い状態になる。

クエリスイートだけは CLI 側で明示的に渡している（`<lang>-security-and-quality.qls`）。
config の `queries:` を解決するのは codeql-action であって CLI ではないため。

### 成果物はリポジトリの外に置く

データベースと SARIF は `GKILL_CODEQL_WORK`（デフォルトは OS のテンポラリ配下）へ書く。
言語ごとに数GBになるので、空きのあるドライブを指定すること。
リポジトリ配下に置くと `.gitignore` の管理対象が増えるうえ、数GBが居座る。

CodeQL CLI 自体の場所は `GKILL_CODEQL`（実行ファイルでもバンドルの展開先でもよい）か PATH。
`GKILL_CODEQL` を指定していて外れているときは PATH のものを**代わりに使わない** —— 指定したつもりのバージョンと
違うものを気づかずに使うのを防ぐため。

### 合否はベースライン差分で決める

いま open なアラートには「修正しない」と判断したものが含まれるので、
「指摘が1件でもあれば失敗」では永久に失敗したままになり、テストとして機能しない。
`.github/codeql/local-baseline.json` に既知の指摘を記録し、**そこに無い指摘が出たときだけ失敗**する。

指標には CodeQL が出す `partialFingerprints.primaryLocationLineHash` を使う。
行番号だと無関係な編集で全件が「新しい指摘」になってしまう。
ベースラインは指標順に並べて書き出すので、同じ結果なら2回実行しても diff が出ない。

ベースラインが存在しない間は全件を表示して合否を判定しない（正常終了する）。
最初の1回だけ `--update-baseline` で作る。

**`--update-baseline` は「今回実行した言語ぶん」だけを差し替える。** 各エントリは `lang` を持つ。
`npm run codeql -- go --update-baseline` で全体を書き直すと、実行していない
javascript-typescript / java-kotlin の記録が気づかないうちに消え、次に全言語で実行したとき
**それらが一斉に「新しい指摘」として失敗になる**（しかも消えたことに気付く手がかりが無い）。
同じ理由で「ベースラインにあって今回出なかった指摘」の集計も実行した言語だけを数える。
全言語を回したときは全面的に作り直す。

### ローカルは「汚れた作業ツリー」を見る

CI はクリーンチェックアウトなので `build/` が存在しないが、ローカルの作業ツリーには全部ある。
CodeQL の JS/TS 解析はビルドを伴わず**そこにあるファイルを読む**ので、
外さないと生成物由来の指摘が本物を埋めてしまう。

実測（除外を入れる前）:

| 出所 | 件数 | 正体 |
|---|---|---|
| `src/wear_os/**/build/`, `src/android/build/` | 2812 | Gradle の configuration-cache レポート HTML（インライン JS） |
| `playwright-report/index.html` | 81 | Playwright のレポート |
| `dist/assets/*.js`, `embed/html/assets/*.js` | 22 | Vite の minified バンドル（mermaid 等） |
| **本物** | **5** | `src/client/classes/api/gkill-api.ts` / MCP ライブラリ（測ったときは Node 実装） |

（Playwright のレポートと Vite のバンドルは、いまは `build/playwright/report/`・`build/web/assets/` に出る。どちらも `**/build/**` で外れる）

2919件中2914件がノイズで、しかも `js/use-before-declaration` のような minified コードなら必ず出る規則が
上位を占めるため、本物が埋もれて見えなくなる。

除外は `.github/codeql/codeql-config.yml` の `paths-ignore` に入れてある。
**ローカル専用の設定を作らずに共有 config へ入れるのが正しい** —— これらは CI にも存在しないので
CI 側の意味は変わらず（実質 no-op）、設定を2箇所に分けずに済む。
`git ls-files` で確認したとおり `build/` 配下に追跡ファイルは1つも無い。

なお `paths-ignore` が有効なのは js-ts のようにビルドせず解析する言語だけで、
autobuild の go / manual build の java-kotlin では無視される（config のコメントにも書いてある）。

### java-kotlin はデフォルトの対象に入れない

重い Gradle ビルド（Android / Wear OS）を伴うので、`java-kotlin` か `--all` で明示したときだけ実行する。
手元に前回のビルド結果が残っているとコンパイルが `UP-TO-DATE` で省略され、CodeQL が何も観測できずに失敗するので、
Kotlin のコンパイルだけは `--rerun` を付けて必ず実行する（CI は毎回まっさらなので付けていない）。

Kotlin は CI もローカルも `libs.versions.toml` のバージョンをそのまま使う。Kotlin を上げて
`KotlinVersionTooRecentError` で失敗するときは、CodeQL がまだそのバージョンに対応していない
（ローカルだけ失敗するなら CodeQL CLI が古いので、新しいバンドルに入れ替える）。
CI で解析用に別のバージョンへ書き換えると、Nightly と共用の Gradle キャッシュに無い依存を
毎回 Maven Central へ取りに行くことになり、429（Too Many Requests）で失敗しやすくなる。
