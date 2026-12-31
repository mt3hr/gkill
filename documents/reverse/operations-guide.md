# 運用ガイド

## 1. ディレクトリ構成

gkill は `$HOME/gkill/`（デフォルト、`--gkill_home_dir` で変更可能）配下にデータ・設定・ログを保存する。

```
$HOME/gkill/
├── configs/                         # 設定データベース群（SQLite3）
│   ├── server_config.db            # サーバー設定
│   ├── account.db                  # アカウント情報
│   ├── account_state.db            # ログインセッション・ファイルアップロード履歴
│   ├── user_config.db              # アプリケーション設定・リポジトリ定義
│   ├── share_kyou_info.db          # 共有設定
│   └── gkill_notification_target.db # プッシュ通知ターゲット
├── datas/                           # ユーザーデータ（デフォルトデータディレクトリ）
├── skills/{user_id}/{name}/         # 利用者ごとの AI 向けスキル（SKILL.md と付属ファイル。gkill_server だけが読み書きし、履歴を持たない。ADR-0634）
├── caches/                          # キャッシュファイル
│   ├── thumb_cache/{user_id}/{rep_name}/ # サムネイル画像キャッシュ（利用者＋リポジトリ単位）
│   ├── video_cache/{user_id}/{rep_name}/ # 互換動画キャッシュ（利用者＋リポジトリ単位）
│   ├── zip_cache/{user_id}/{rep_name}/{sha1}_{size}_{mtime}/ # ZIP展開キャッシュ（利用者＋リポジトリ＋ZIPのパス・サイズ・更新時刻の単位）
│   ├── local_rep_cache/            # ローカルリポジトリキャッシュDB
│   ├── git_commit_log_cache/       # Gitコミットログキャッシュ DB
│   ├── plugin_cache/{userID}/{pluginName}/ # プラグインのキャッシュDB（ユーザー＋プラグイン単位）
│   ├── semantic_cache/{user_id}/   # 意味検索用のデータ（vectors.bin = 文・文書、image_vectors.bin = 画像・動画・録音、files.bin = ファイルを調べた結果、plugin_contents.bin = プラグインの本文を調べた結果。generate_semantic_cache が作る。ADR-0118）
│   ├── word_search_fts/{user_id}/  # ワード検索の索引（KMEMO.db など種類ごと。サーバ設定で索引をディスクに置くときだけ。起動のたびに作り直す。ADR-0231）
│   ├── temp_cache/                 # 一時キャッシュDB（非メモリモード時のみ）
│   ├── latest_data_repository_address_cache/ # 最新データリポジトリアドレスキャッシュDB（非メモリモード時のみ）
│   └── unused_cache.lock           # 使われなくなったキャッシュの整理を同時に1つだけにするロック（中身は無い。各キャッシュのフォルダの .gkill_unused_cache は、未使用になった日の記録。ADR-0232）
├── logs/                            # ログファイル（JSON形式）
│   ├── gkill_error.log
│   ├── gkill_warn.log
│   ├── gkill_info.log
│   ├── gkill_access.log            # HTTPアクセスログ（--log access 以上で出力）
│   ├── gkill_debug.log
│   ├── gkill_trace.log
│   ├── gkill_trace_sql.log
│   ├── gkill.log                   # 全レベル統合
│   ├── gkill.log.1 ... .5          # サイズ上限で回転した統合ログ（レベル別ログも同様）
│   ├── gkill_mcp_read.log             # Read MCPサーバの統合ログ（レベル別の gkill_mcp_read_<level>.log も同じプレフィックス。ローテーションも本体と同じ）
│   ├── gkill_mcp_write.log            # Write MCPサーバ（同上）
│   ├── gkill_mcp_readwrite.log        # Read/Write MCPサーバ（同上）
│   └── gkill_plugin_<name>.log        # プラグイン <name> の統合ログ（レベル別の gkill_plugin_<name>_<level>.log も同じプレフィックス。プラグイン1本につき8ファイル）
├── backups/                         # migrate が移行の前に取る設定 DB のコピー（migrate_<元のバージョン>_to_<新しいバージョン>_<日時>/。自動では消さない）
├── tools/                           # install_tools が入れた外部ツール（ffmpeg/<バージョン>-<乱数>/ と、使うバージョンを記録する ffmpeg/installed.json。消しても install_tools で入れ直せる。ADR-1006）。vips は vips/、意味検索のモデルは semantic/ と semantic_image/ に同じ形で置く
└── tls/                             # TLS証明書（オプション）
    ├── cert.cer
    └── key.pem
```

### IDF（Indexed Directory File）

監視対象ディレクトリには `.gkill/gkill_id.db` が作成され、ファイルのIDとメタデータを管理する。

---

## 2. 設定データベース一覧

全設定は SQLite3 データベースに保存される（`$HOME/gkill/configs/`）。初回起動時に自動作成。

| DB名 | 内容 | 主なテーブル |
|---|---|---|
| `server_config.db` | サーバー設定 | アドレス、TLS設定、デバイス名、VAPID鍵、URLogタイムアウト、ファイル操作コマンド |
| `account.db` | アカウント | ユーザーID、パスワードハッシュ（Argon2id）、パスワードリセットトークンとその有効期限 |
| `account_state.db` | セッション管理 | ログインセッション（SessionID, UserID, 有効期限等）、ファイルアップロード履歴 |
| `user_config.db` | ユーザー設定 | アプリケーション設定、リポジトリ定義、KFTLテンプレート |
| `share_kyou_info.db` | 共有設定 | 共有リスト設定 |
| `gkill_notification_target.db` | 通知ターゲット | Web Push通知の購読情報 |

### 主要サーバー設定項目

| 設定 | デフォルト値 | 説明 |
|---|---|---|
| Address | `127.0.0.1:9999` | リッスンアドレス（**ループバック限定**、ポート9999。`:9999` のようにホスト部を空にすると全インターフェース） |
| EnableTLS | `false` | TLS有効化 |
| IsLocalOnlyAccess | `true` | ローカルアクセスのみ許可（ループバック以外からのリクエストを 403 にする） |
| URLogTimeout | 1分 | URLog取得時のタイムアウト |
| URLogUserAgent | Chromeユーザーエージェント | URLog取得時のUA |
| UploadSizeLimitMonth | `-1` | 月間アップロード制限の予約欄。**現在はどこからも判定に使われていない**（アップロード履歴も記録していない）。1回の送信の上限は 1GB（`auth_middleware.go` の `maxUploadBodyBytes`。32MB を超える分はログインを確かめてから読む。ADR-0722）で、それより大きいファイルは rep のディレクトリへ直接置いてキャッシュ更新で取り込む |
| OpenDirectoryCommand | `explorer /select,$filename` | フォルダを開くコマンド。初期値は OS ごとに違う（左は Windows。macOS は `open -R $filename`、Linux は `xdg-open $dirname`）。Windows 以外で Windows の初期値のまま残っているときは、その OS の初期値を使う（`open_command.go`） |
| OpenFileCommand | `rundll32 url.dll,FileProtocolHandler $filename` | ファイルを開くコマンド。初期値は OS ごとに違う（左は Windows。macOS は `open $filename`、Linux は `xdg-open $filename`） |
| IsFTSCacheInMemory | `true` | ワード検索の索引（FTS5）をメモリに置く。`false` ならキャッシュの保存先の `word_search_fts/` に置く（メモリは減るが、少し遅い）。変更はサーバの再起動後に反映。`--cache_in_memory=false` では索引を使わない（[ADR-0231](../adr/0231-word-search-fts5-candidates-by-rowid.md)） |

デフォルトの2値（Address / IsLocalOnlyAccess）の定義元は `src/server/gkill/dao/server_config/server_config.go` の
`DefaultListenAddress` / `DefaultIsLocalOnlyAccess` で、初回起動ブロックと DAO のデフォルトマップが両方これを参照する
（[ADR-0708](../adr/0708-local-only-listen-by-default.md)）。**既存の `server_config.db` はこのデフォルトへ移行されない。**
2026-09-14 より前に作られた設定は `:9999` / `false` のままなので、LAN 公開をやめたい場合は設定画面で変える。

---

## 3. デプロイ手順

**動作環境（CPU）:** 配布している amd64 の実行ファイル（Windows 版・Linux の x86-64 版・Windows インストーラーと同梱プラグイン）は、AVX2 の使える CPU でだけ動く
（`GOAMD64=v3` でビルドしている。[ADR-0906](../adr/0906-build-amd64-with-goamd64-v3.md)）。目安は Intel の Core i シリーズ第4世代以降と AMD の Ryzen 以降。
Celeron・Pentium・Atom は新しいものでも対応していないことがある。対応していない CPU では、起動した直後に
`This program can only be run on AMD64 processors with v3 microarchitecture support.` と出て終了する。インストーラーで入れた gkill はウィンドウを出さないので、
起動しないときはインストール先の `gkill_server.exe` をコマンドプロンプトから実行して、この文が出るかを確かめる。ARM 版と、手元で `go install` したものは対象外。

### 3.1 Windows（デスクトップアプリ。廃止）

Windows では次のインストーラーか、`gkill_server.exe` を使う。専用のウィンドウで開きたいときは、ブラウザの「アプリとしてインストール」を使う。
以前のデスクトップアプリ版 `gkill.exe`（[ADR-1008](../adr/1008-remove-desktop-app-gkill-exe.md)）から移る人は、次の手順で移る。

1. メモ帳の書きかけを保存してから gkill.exe を閉じる（書きかけと列の検索条件はブラウザの保存領域に入っていて、引き継がれない）
2. インストーラーなら「クイックインストール」を選ぶ（今のアカウントをそのまま使う。「カスタム」で違うユーザ ID を入れると、空のアカウントができる）。zip の `gkill_server.exe` なら、起動する前に `gkill_server migrate` を実行する（gkill.exe は起動のたびに自動で実行していた）
3. 古い `gkill.exe` と `$GKILL_HOME/lib/base_directory`（gkill.exe が Electron を置いていたフォルダ）は手動で消す

### 3.1a Windows（インストーラー）

友人など、ソースからビルドしない人に配る形（[ADR-1004](../adr/1004-windows-installer-is-inno-setup-over-subcommands.md)）。

1. ビルド: `npm run release` が `release/gkill_setup_<バージョン>.exe` と、同じビルド物の同梱プラグイン `release/windows_amd64_gkill_plugins_<バージョン>.zip` を作る（[ADR-0904](../adr/0904-release-builds-plugins-and-installer.md)。リリースする PC の Windows 側に Inno Setup 6 が要る）。
   試しに作るだけなら `npm run build_windows_installer`（`build/installer/out/` にできる。テスト済みゲートを通らないので配らない）
2. インストーラーが行うこと
   - 保存先: `%LOCALAPPDATA%\Programs\gkill`（利用者単位。UAC なし）
   - 自動起動: ログオン時タスク `gkill`（ログイン中の Windows 利用者で、ウィンドウを出さない `gkill_launcher.exe` が `gkill_server.exe` を起動する）
   - ファイルをコピーしたあとに、`gkill_server setup` が「止める → migrate → タスクの登録 → プラグイン → 起動 → アカウント → AI 連携」を行う
   - アカウント: 「クイックインストール」は、有効な一般の利用者がもういれば作らずにそのまま使い、パスワードなしの設定も変えない。いなければ Windows の利用者名で作る。今のアカウントは `gkill_server setup detect` で見られる
   - AI 連携: 入っている AI アプリ（Claude Desktop・Claude Code・ChatGPT/Codex・Antigravity）を選ぶと、その設定に gkill の MCP サーバを登録する（[ADR-1005](../adr/1005-installer-registers-gkill-to-ai-clients.md)）
   - 追加ツール: ffmpeg・vips・意味検索のモデル・画像検索のモデルのうち選んだものを、`setup` の後に `install_tools <名前> --ignore_path` で入れる（[ADR-1006](../adr/1006-install-tools-puts-ffmpeg-under-gkill-home.md)。どれも最初はチェックなし）。この PC で使える ffmpeg や vips がもうあれば、新規のインストールでは並べない。失敗しても gkill は使える状態で終わる
   - 意味検索用のデータを毎日作る: モデルを選んだときだけ選べて、最初からオン。`autostart register_semantic_cache` で毎日のタスクを登録する（[ADR-1007](../adr/1007-daily-task-prepares-semantic-cache.md)。§9.5）
3. 2回目以降の実行で、修復・更新・プラグインの追加と削除・AI 連携の設定の変更・追加ツールを入れる／外す・アンインストールを選べる。更新でも `setup` が `migrate` を実行する。追加ツールは、それを選んだときだけ触る
4. 起動に失敗したときの理由は `$GKILL_HOME/logs/gkill_server_console.log`（サーバの標準出力と標準エラー）に残る
5. タスクの手動操作: `gkill_server autostart stop|start|register|unregister`（インストール先の exe で）。意味検索用のデータを毎日作るタスクは `register_semantic_cache|unregister_semantic_cache`、2つの登録の状態は `status`。`stop` と `unregister` は両方のタスクに働く
6. AI 連携の手動操作: `gkill_server ai_clients detect` / `add --clients <列>|detected --kind read|readwrite` / `remove --clients <列>|--managed`・`stop [--exe <exe>]`（AI アプリが起動した gkill の MCP サーバを止める。インストーラーが上書き・削除の前に呼ぶ）（`--name` で設定項目の名前を変えられる。デフォルトは `gkill`）

### 3.2 Windows/Linux（サーバーモード）

1. ビルド:
   ```bash
   npm run install_server
   ```
2. `$GOPATH/bin/gkill_server(.exe)` が生成される
3. 実行:
   ```bash
   gkill_server
   ```
4. ブラウザで `http://localhost:9999` にアクセス

### 3.3 配布物の一括ビルド（`npm run release`）

`npm run release` が行うのは、一般公開用リリースのうち「配布物を作って検証する」ところだけ。前後の工程は人が進める。
順序・チェックリスト・できないときの扱いの基準になる資料は [gkill-release スキル](../../.claude/skills/gkill-release/SKILL.md)。

| 工程 | 誰が動かすか |
|---|---|
| バージョン・資料・マニュアルの画像の撮り直し（`npm run manual_capture` / `npm run manual_capture_wear`）・テスト・VM での AI 連携の検証 | 手動（公開前に必須） |
| リリースゲート → ビルド → インストーラー → zip 化 → サンプルデータ → 成果物の検証と `SHA256SUMS` | `npm run release` |
| タグ・GitHub Releases への公開・ダウンロードし直しての確認 | 手動 |
| GitHub Pages（紹介・マニュアル・サンプル）の更新 | リリースの公開で自動（`.github/workflows/pages.yml`。最初の設定はその冒頭のコメント） |
| 導入動画の撮り直し（`src/tools/intro_video/`） | 手動（公開の直後に必須） |

WSL2（Linux）で実行する。

```bash
npm run release
```

> **リリースゲート（指摘 F-009 の運用規約を自動チェックに置き換え）**:
> `npm run release` は先頭で `npm run verify_release_gate`（`src/tools/verify_release_gate.mjs`）を
> 通し、次が全部そろわないと止まる。**抜け道のフラグは無い。**
>
> 1. 作業ツリーがクリーン（untracked も不可）
> 2. 必須10スイート（`verify_docs` / `test_server` / `test_client_unit` / `test_client_e2e` /
>    `test_mcp` / `test_tools` / `test_plugins` / `test_android` / `test_wear_os` と、`npm test` に入らない
>    `test_ai_clients_vm`。定義元は `src/tools/attestation.mjs` の `REQUIRED_SUITES`）が **今の HEAD の tree** に
>    対して `test_attestation.local.json` に記録済み。記録は `npm run test_*` の実体
>    `src/tools/run_test_suite.mjs` が成功時にだけ書く（`npm test` 一発でも、段階ごとに回しても同じ）
> 3. E2E が起動したテスト用の `gkill_server`（`build/test_bin/`。`npm run build_test_server` が作る）も同じ tree から作られている（`gkill_server version` の `tree:`）
> 4. GitHub Actions の CI がこの HEAD で success、直近の Nightly が success かつ 48 時間以内・HEAD の祖先・
>    以後に依存の宣言（`package.json` / `package-lock.json` / `go.mod` / `go.sum` / npm audit の例外リスト）が変わっていない
>
> 通ると `release/RELEASE_ATTESTATION_<version>.json` が書かれ、`verify_release_artifacts` が SHA256SUMS に
> 載せて、ビルド後にも HEAD が動いていないことを再検査する。
>
> **実際の流れ**: バージョンを上げ、マニュアルの画像を撮り直してコミット → push → CI の完了を待つ → その最終ツリーで
> `npm run test_*` を全部通す（`npm test` と `npm run test_ai_clients_vm`。バージョンも画像も tree を変えるので、その後に回す）
> → WSL で `npm run release`。段階ごとに回すときの並列度指定は `npm run test_client_e2e -- --workers=2` の
> ように渡せる（並列度・レポータは記録される。`-run` / `--grep` / ファイル名の絞り込みは記録されない）。
>
> NG の読み方: 「記録なし / tree 不一致」→ そのスイートを今のツリーで回す。「gkill_server が別のツリー」→
> `npm run put_version_info_embed` からビルドし直して E2E を回す。「CI run が無い」→ push していない。
> 「Nightly 以後に依存の宣言が変わっている」→ GitHub Actions 画面で Nightly を手動実行して待つ
> （`package.json` も対象なので、バージョンを上げたときは必ずこうなる。push したらすぐ実行しておく）。
> ネットワーク不通・API エラーもそのまま NG（fail-closed）。
>
> Nightly の run 単位の success が保証するのは govulncheck / npm audit（E2E と Android/Wear は
> continue-on-error）。E2E・Android/Wear の実証はローカルの attestation（2.）が担う。
>
> Nightly の npm audit は high 以上で失敗する。修正されたバージョンの無い開発用依存の advisory だけは
> `src/tools/npm_audit_allowlist.json` に名前を書けば通せるが、本番依存に入った・対象範囲が変わった・見直し期限を
> 過ぎたときは失敗する。そのときは修正されたバージョンの有無を確かめ、依存を上げるか例外を消す・期限を延ばす
> （条件の詳細は `src/tools/README.md`「npm_audit_gate.mjs」）。
>
> リポジトリ外の配置スクリプトは
> `npm run release` を経由せずビルドスクリプトを直接呼ぶため**このゲートを通らない**。そちらからも
> 先頭で `npm run verify_release_gate` を呼ぶこと。

> MCP のツール説明を変えたら `gkill_server mcp schema-budget` で tools/list のバイト量が上限内かを見る。
> 意図した変更なら `gkill_server mcp schema-budget --update` で上限を書いたファイル（`src/server/gkill/mcp/tool_schema_budget.json`）を
> 書き直してから同じコミットに入れる（`test_mcp` の上限のテストが比較する）。応答の形を変えたら
> `GKILL_MCP_UPDATE_GOLDEN=1 go test ./gkill/mcp/ -run Golden` でゴールデンを書き直し、差分を読んでからコミットする
> （手動で当該行を直さない）。MCP は gkill_server の一部なので、配置先へは本体と同じ exe を配り直す（その間は停止する時間が要る）。
>
> APK 3本はリリース署名でビルドされる。署名鍵の受け渡しと未設定時の挙動は
> `.claude/skills/gkill-build-test/SKILL.md` の「APK リリース署名」を参照。

`release/` にできるもの（一覧の定義元は `src/tools/verify_release_artifacts.mjs` の `expectedArtifacts`。前のバージョンのファイルも残る）:
- Windows: `gkill_setup_*.exe`（インストーラー）・`windows_amd64_gkill_server_*.zip`・`windows_amd64_gkill_plugins_*.zip`
- Linux: `linux_amd64_gkill_server_*.zip`・`linux_arm64_gkill_server_*.zip`・`linux_arm_gkill_server_*.zip`
- Android / Wear OS: `gkill_*.apk`・`gkill_wear_companion_*.apk`・`gkill_wear_watch_*.apk`・`android_arm64_gkill_server_*.zip`・`android_arm_gkill_server_*.zip`
- `gkill_sample_data_*.zip`（サンプルデータ）・`RELEASE_ATTESTATION_*.json`（ゲートの記録）・`SHA256SUMS_*.txt`（上の全部のハッシュ。検証が全部通ったときだけ書かれる）

### 3.4 Android

1. gkill_server をクロスコンパイル（環境変数 `NDK` が必要）:
   ```bash
   npm run build_android_arm64
   ```
2. バイナリを `src/android/app/src/main/jniLibs/arm64-v8a/libgkill_server.so` に配置
   （`npm run copy_android_release`。targetSdk 29以降はアプリのデータディレクトリ配下を
   実行できないため、nativeLibraryDir から実行できるよう `lib*.so` 名で jniLibs に置く）
3. APKビルド:
   ```bash
   cd src/android
   ./gradlew assembleDebug
   ```
4. APKをインストール。起動時の流れは次のとおり（`MainActivity.kt`）
   - **権限の起動ゲート:** データの保存先が共有ストレージなので、共有ストレージへ書ける権限（Android 11 以上は
     「すべてのファイルへのアクセス」、10 以下は `WRITE_EXTERNAL_STORAGE`）が許可されるまで同梱サーバを起動しない
     （`decideStorageGate`）。権限の要求画面を自動で出すのは Activity ごとに1回だけで、以後は権限待ち画面のボタンから出し直す
     （onResume のたびに出すと設定画面から抜けられなくなる。[ADR-1105](../adr/1105-android-home-back-to-sdcard-and-gate-on-storage-access.md)）
   - **データの保存先（`--gkill_home_dir`）は `/sdcard/gkill`。** アプリ専用領域にデータを置いていたバージョンから更新した端末では、
     `/sdcard/gkill` が無いか空のときだけ `copyAppPrivateHomeIfNeeded` が専用領域の中身を一時ディレクトリへコピーしてからリネームする
     （中身があれば `/sdcard/gkill` を正とし、専用領域は消さない）。複製に失敗したらサーバを起動しない
     （[ADR-1105](../adr/1105-android-home-back-to-sdcard-and-gate-on-storage-access.md)）
   - **WebView が開く URL は、同梱サーバが標準出力に出す起動行から取る。** 行は `close.go` の `PrintStartedMessage` が
     ServerConfig（ENABLE_THIS_DEVICE の行の ADDRESS / ENABLE_TLS）から `Access your record space at : <http|https>://localhost:<ポート>`
     の形で組み立てる（デフォルトは `127.0.0.1:9999`・TLS なしなので `http://localhost:9999`）。Kotlin 側にポートもスキームも持たず、
     `--address` / `--disable_tls` も渡さない。サーバ設定を保存すると行が出直し、オリジンが変わったときだけ開き直す
     （[ADR-1104](../adr/1104-android-server-follows-server-config.md)）
   - **パスワードが未設定の利用者がいれば、選ぶダイアログを出す。** v1.1.6 以前のデータを移行した後など。`close.go` の `printInitialSetupURLs` が
     標準出力に出す一覧を読み取り、選んだ利用者のパスワードを決める画面を開く。期限切れなら同梱の `gkill_server reset_password` で出し直す
     （[ADR-1106](../adr/1106-android-password-setup-dialog-from-server-output.md)）

### 3.5 Wear OS

**前提:** Gradle Wrapper は `src/wear_os/` にコミット済みなので、事前のコピーは不要。
`src/android/` 側と揃え直したいときだけ `npm run setup_wear_os_gradle` を実行する。

ビルド:
```bash
cd src/wear_os
./gradlew :phone_companion:assembleDebug   # スマホ側コンパニオンアプリ
./gradlew :watch_app:assembleDebug          # ウォッチアプリ
```

**動作要件:**
- スマホ側: phone_companion APK + Android版gkillアプリ（gkill_serverが稼働していること）
- ウォッチ側: watch_app APK
- 同一Googleアカウントでペアリング済みであること
- 通信: Wearable Data Layer API経由

---

## 4. 初期セットアップ

### 4.1 初回起動

1. gkill_server を起動
2. 自動的に以下が作成される:
   - `$HOME/gkill/` ディレクトリ構造
   - 全設定データベース（configs/配下）
   - `admin` アカウント（`PasswordHash = nil` かつ `PasswordResetToken` が設定された状態）
   - VAPID鍵ペア（Web Push用）
   - デフォルトデバイス `"gkill"`
3. ブラウザで `http://localhost:9999` にアクセス

### 4.2 初回アカウント登録とパスワード設定

初回起動時の `admin` アカウントには `PasswordResetToken` が設定されているため、**パスワードを設定するまでログインできない**（「同じPCならパスワード不要」の自動ログインの対象にもならない）。`PasswordResetToken` が非nilのアカウントは、ログイン処理でパスワード検証より前に `ERR000004`（`AccountPasswordResetTokenIsNotNilError`）で拒否される（`handle_login.go`）。

**正しい初期導線：**
1. **サーバーと同じマシンの**ブラウザで `http://localhost:9999` にアクセスすると初回アカウント登録画面（`/register_first_account`）に誘導される
2. ここで、自分が使うアカウントの ID・パスワードと、管理者 `admin` のパスワードを設定して初回登録を完了する
3. 以降は自分のアカウントでログインする。画面は SHA256(パスワード) を送って認証する（サーバ側はその値をArgon2idで保存・検証する）

**デフォルトではそもそも LAN の別マシンから届かない**（待受が `127.0.0.1:9999` で、届いても
「ローカルアクセスのみ許可」が 403 にする）。他の端末から使うには、同じ端末で初回登録を済ませてから
下の 4.3 の手順でサーバ設定を開く。

**LAN の別マシンやスマートフォンからは自動誘導されない。** この 307 リダイレクトには
`admin` を丸ごと取れてしまうリセットトークンが載るため、**接続元がループバックで、かつ
プロキシやトンネルが付ける転送ヘッダが1つも付いていない場合にだけ**返す（`utils.go` の `ifRedirectResetAdminAccountIsNotFound`）。
見るヘッダは `X-Forwarded-For` / `Forwarded` / `CF-Connecting-IP` / `Via` など15種（`gkill_server_api_rate_limit.go` の `forwardingHeaders`。説明は
[error-handling-and-security.md](error-handling-and-security.md) の「2.1.1 同じ PC からのパスワードなしログイン」）。
それ以外からアクセスすると通常のログイン画面が出る。

その場合は、**サーバー起動時に標準出力へ出るセットアップURL**を使う。

```
----------------------------------------------------------------
初回の登録は、このPCのブラウザで http://localhost:9999/ を開くと始められます。
別の端末のブラウザから始めるときは、下記のURLの localhost を、このPCのIPアドレスに変えて開いてください
（別の端末からの接続を許しているときだけ開けます）。
期限が切れた場合は `gkill_server reset_password <user_id>` で再発行できます。
  初回の登録 : http://localhost:9999/register_first_account?reset_token=...
----------------------------------------------------------------
```

`localhost` の部分を実際のホスト名やIPに読み替えてアクセスする。
上は、アカウントが `admin` だけのとき（初回起動）の表示。登録画面で最初のアカウントまで作れる。
アカウントがほかにもあるときは、パスワードが未設定の利用者ごとに `/set_new_password?...` の URL が出る。
Windows サービスなどで標準出力が見えない場合は、
`gkill_server reset_password admin` を実行すればURLを取り直せる。
リセットの URL の期限は72時間（`account.PasswordResetTokenTTL`）で、切れたら同じコマンドで出し直す。
初回登録がまだのときは、期限が切れていても、サーバーと同じマシンのブラウザで `/` を開けば出し直して登録画面へ進む（[ADR-0725](../adr/0725-renew-expired-first-registration-token-on-open.md)）。

パスワードは8文字以上（登録と設定しなおしの画面で確かめる。`register-first-account-password.ts` の `MIN_PASSWORD_LENGTH`。ログインのときは見ない）。

**同じPCならパスワード不要:** 初回登録の画面のチェック、または管理者の「アカウント管理」の画面で、利用者ごとに決められる。
有効にした利用者は、gkill を動かしている PC のブラウザからなら、パスワードを入れずにログインできる。そういう一般の利用者がちょうど1人なら、
gkill を開くだけで自動でログインする（[ADR-0715](../adr/0715-passwordless-login-from-the-same-pc.md)）。ほかの端末からは、今までどおりパスワードが要る。
Windows インストーラーの「クイックインストール」は、新しく作ったアカウントでこれを有効にする。このとき管理者 `admin` のパスワードには乱数を設定し、どこにも残さない。
`admin` で入る必要が出たら、`gkill_server reset_password admin` で URL を出して設定しなおす。

### 4.3 LAN の他端末から使う（LAN 公開）

デフォルトではサーバと同じ端末からしか使えない。スマートフォンや別の PC から使うには、
管理者がサーバ設定画面（設定 → サーバ設定）で次の2つを**明示的に**開く。

1. **アドレス** を `:9999`（全インターフェース）または LAN 側の IP（例: `192.168.0.10:9999`）にする
2. **ローカルアクセスのみ許可** をオフにする
3. 適用するとサーバが再起動する（`HandleUpdateServerConfigs` → `LaunchGkillServerAPI` のループが待ち受けをやり直す）

TLS を有効にすることを推奨する（「オレオレTLSファイル生成」→「TLS有効」→ 証明書・鍵のパスを確認）。
TLS 無しで非ループバック待受にすると、起動時に標準出力へ警告が出る（`printInsecureBindWarning`）が、
起動は妨げない。TLS を使うかは利用者の判断で、gkill は強制しない。

`--address` フラグは設定 DB を書き換えない実行時上書きなので、設定画面の値と実際の待受がずれる。
Android 同梱サーバはこのフラグも `--disable_tls` も付けずに起動するので、待受アドレス・TLS・アプリの画面が開くアドレスは
この端末の設定行（ADDRESS / ENABLE_TLS）に従う（[ADR-1104](../adr/1104-android-server-follows-server-config.md)）。

### 4.4 データの移行（更新時の `migrate`）

**gkill を新しいバージョンへ差し替えたら、起動する前に `migrate` を実行する。** 移行が済んでいないデータでは、サーバは起動を拒否し、
打つコマンドを標準エラーへ出す（[ADR-0224](../adr/0224-data-migration-runs-only-by-explicit-migrate.md)）。

```bash
gkill_server --gkill_home_dir <ホーム> migrate --dry_run   # やることを並べるだけ
gkill_server --gkill_home_dir <ホーム> migrate             # サーバを止めてから実行する
```

- サーバが動いていると何もせずに止まる。`--dry_run` は読むだけなので動いていても使える
- 移行の前に、触る設定 DB を `$GKILL_HOME/backups/migrate_<元のバージョン>_to_<新しいバージョン>_<日時>/` へコピーする。戻すときはここから書き戻す
- データのバージョン 3 では、記録の保存先・ユーザーデータのフォルダ・TLS の証明書のうち、ホームの中を絶対パスで指しているものを `$GKILL_HOME/...` に書き直す。
  指しているファイルは変わらない（[ADR-0233](../adr/0233-repository-paths-follow-home.md)）
- やることが無ければ何もしない（何度実行してもよい）。データのバージョンの記録が無い古いホームでも、やることが無ければそのまま起動できる
- Android の APK は起動のたびに自分で `migrate` を実行する（失敗したらサーバを起動せず、その旨を表示する）。配布サンプルの `LAUNCH_GKILL_SAMPLE_DATA.bat` も起動前に実行する
- Windows インストーラーの更新は `setup` が実行する
- 手動でサーバを起動している環境（サービス・Termux・Raspberry Pi など）は、起動の手順に `migrate` を足すこと。足していないと更新後に起動しなくなる
  （Termux のセットアップスクリプト `src/installer/termux/gkill_termux_setup.sh` が置く `gkill-start` は、起動のたびに `migrate` を実行する）

#### スキーマ 1.1.0 への移行（account.db が 1.0.0 のとき）

`account.db` のスキーマが `1.0.0` の状態で新しいバイナリを起動すると、起動を拒否する。`migrate` を実行すると移行される。

移行の内容は次のとおり（単一トランザクション）。

1. `PASSWORD_SHA256` を `PASSWORD_HASH` にリネーム
2. `PASSWORD_RESET_TOKEN_EXPIRATION` を追加
3. **全アカウントのパスワードを無効化し、リセットトークンを発行しなおす**
4. スキーマのバージョンを `1.1.0` に更新

旧方式では保存値（無塩SHA-256）がそのままログインに使えたため、Argon2id で包み直すだけでは
「DBを読めた者がログインできる」状態が続いてしまう。そのため包み直しではなく全員に再設定してもらう。

発行したリセットURLは、移行のあとサーバを起動したときに標準出力へ出るので、**全アカウントぶんをメモしてからパスワードを設定しなおす**。
設定しなおすパスワードは、前と同じものでもよい。URL の期限は72時間で、切れたら `gkill_server reset_password ユーザーID` で出し直す。
Android のアプリでは、URL の代わりに利用者を選ぶダイアログが出る。Windows のインストーラーで入れたときは、URL が
`$GKILL_HOME/logs/gkill_server_console.log` に残る。`%LOCALAPPDATA%\Programs\gkill\gkill_server.exe reset_password ユーザーID` で出し直してもよい。

`migrate` は続けて、スキーマを `1.2.0`（「同じPCならパスワード不要」の列を足す。値は全員オフ）まで進める。この手順ではパスワードは無効にならない。

| 注意点 | 内容 |
|---|---|
| **ダウングレード不可** | `1.1.0` の `account.db` を旧バイナリで開くと `invalid db schema version` で**起動を拒否する**。戻す場合は移行前の `account.db` をバックアップから書き戻す |
| **バックアップ** | `migrate` が移行の前に `$GKILL_HOME/backups/` へコピーする。戻すときはそこから書き戻す |
| **設定ディレクトリを端末間で同期している場合** | 移行済みの `account.db` が旧バイナリの端末へ届くと、その端末が起動できなくなる。**同期を止めて全端末のバイナリを入れ替えてから**移行を実行する |
| **セッションが全部切れる** | パスワード設定のたびにそのユーザの全セッションが失効する。ブラウザ・Wear OS・MCP は再ログインが必要（Wear OS は保存済みパスワードで自動復帰する） |
| **URLog ブックマークレット** | ブックマークレットにはセッションIDが埋め込まれているため、再ログイン後に設定画面から取り直す |

### 4.5 リポジトリ設定

ライフログデータの保存先ディレクトリを設定画面から登録:
1. アプリケーション設定 → リポジトリ管理
2. データディレクトリのパスを追加
3. IDF（ファイル監視）対象ディレクトリの設定

---

## 5. バックアップ・リストア

### 5.1 バックアップ対象

gkill のデータは全て **ファイルベース**（SQLite3 + 通常ファイル）である。ただし SQLite3 は `journal_mode=DELETE`（ロールバックジャーナル方式）で動作するため、**サーバー稼働中に単純ファイルコピーすると書き込み途中の不整合な状態のままコピーされる**。しかも設定・データが複数の DB ファイルと外部リポジトリに分かれているため、稼働中コピーでは各ファイルの「時点」が揃わず、**復元して起動するまで不整合に気づけない**。整合したバックアップを取るには「サーバー停止」か「スナップショット」のどちらかで時点を揃える必要がある（→ 5.2）。

| 対象 | パス | 優先度 |
|---|---|---|
| 設定データベース群 | `$HOME/gkill/configs/*.db` | 必須 |
| ユーザーデータ | `$HOME/gkill/datas/` | 必須 |
| スキル（AI 向け手順書） | `$HOME/gkill/skills/` | 必須（履歴を持たないので、AI や画面から消した・上書きしたものはバックアップからしか戻せない） |
| ユーザー登録リポジトリ | ユーザー設定で指定したディレクトリ群（`$HOME/gkill/` の外に置ける） | 必須 |
| TLS証明書 | `$HOME/gkill/tls/` | TLS使用時のみ |
| キャッシュ | `$HOME/gkill/caches/`（`zip_cache/` 含む） | 任意（再生成可能） |
| ログ | `$HOME/gkill/logs/` | 任意 |
| 外部ツール・意味検索のモデル | `$HOME/gkill/tools/` | 不要（`install_tools` で入れ直せる。ffmpeg・vips・画像検索のモデルを動かすプログラムは、OS が違う端末へコピーしても動かない） |

### 5.2 バックアップ手順（時点整合の取り方）

**時点整合は必ず次のどちらかの方法で確保すること。** 稼働中の単純コピーは公式手順としない。

#### 方法A（推奨）: サーバーを停止してからコピー

最も確実。全 DB と外部リポジトリを同一時点でコピーできる。

```bash
# 1. gkill_server を停止（Ctrl+C など）してから実行

# 2. 設定・データ・TLS をコピー
cp -r $HOME/gkill/configs/ /backup/gkill_configs_$(date +%Y%m%d)/
cp -r $HOME/gkill/datas/   /backup/gkill_datas_$(date +%Y%m%d)/
cp -r $HOME/gkill/skills/  /backup/gkill_skills_$(date +%Y%m%d)/  # スキルを使っていれば
cp -r $HOME/gkill/tls/     /backup/gkill_tls_$(date +%Y%m%d)/   # TLS使用時のみ
```

#### 方法B: ファイルシステムのスナップショット（無停止）

サーバーを止められない場合は、全ファイルを一瞬でコピーするファイルシステムスナップショット（LVM / ZFS / btrfs / Windows VSS 等）を使う。スナップショットは複数 DB と外部リポジトリを**同一時点**の状態でコピーするため、稼働中でも整合したバックアップになる。スナップショットを取ってから、そのスナップショットに対して 5.1 の対象をコピーする。

> **SQLite online backup（`.backup` / バックアップAPI）について:** `sqlite3 src.db ".backup dst.db"` は稼働中の**単一 DB** を安全にコピーできるが、gkill は複数 DB と外部リポジトリにまたがるため、**各ファイルを個別に online backup しても相互の時点は揃わない**。全体整合が要るバックアップでは方法A（停止）か方法B（スナップショット）を用いること。online backup は「特定の1 DB だけを稼働中に取り出したい」用途に限る。

#### 外部リポジトリを取りこぼさないこと

上記の `configs/` `datas/` `skills/` `tls/` コピーだけでは**完全バックアップにならない**。ユーザーがリポジトリ設定で `$HOME/gkill/` の外（任意の外部ディレクトリ）を指定している場合、そのデータは含まれない。まず登録済みリポジトリのパス一覧を確認し、外部ディレクトリも**本体と同じ時点で**コピーする（停止中、または同一スナップショット内で）。

```bash
# 1. 登録済みリポジトリのパス一覧を設定DBから確認
#    リポジトリ定義は configs/user_config.db の REPOSITORY 表にあり、FILE 列がパス。
#    パスは $GKILL_HOME/... の形や、* の入った形（条件に合うファイルをまとめて指す）でも入っている。
#    管理者の「アカウント管理」→「保存先割当」の画面でも確認できる。
sqlite3 $HOME/gkill/configs/user_config.db "SELECT DISTINCT USER_ID, TYPE, FILE FROM REPOSITORY ORDER BY USER_ID, TYPE;"

# 2. $HOME/gkill/ の外にあるリポジトリを個別にコピー（例）
cp -r /path/to/external/repo/ /backup/gkill_external_repo_$(date +%Y%m%d)/
```

#### バックアップ後の検証（integrity_check + ハッシュマニフェスト）

バックアップは**取っただけでは検証にならない**。次の2つを毎回実施する。

```bash
# (1) SQLite3 ファイルの内部整合性を確認（各 DB が ok を返すこと）
find /backup/gkill_configs_$(date +%Y%m%d) /backup/gkill_datas_$(date +%Y%m%d) \
  -name '*.db' -print0 \
| while IFS= read -r -d '' db; do
    echo "$db: $(sqlite3 "$db" 'PRAGMA integrity_check;')"
  done

# (2) ハッシュマニフェストを作成（後日の破損検知・復元前の確認に使う）
( cd /backup && find gkill_configs_$(date +%Y%m%d) gkill_datas_$(date +%Y%m%d) \
    -type f -exec sha256sum {} + ) > /backup/manifest_$(date +%Y%m%d).sha256
```

- `PRAGMA integrity_check` が全 DB で `ok` を返すこと（`ok` 以外は破損。稼働中コピーで時点がずれると出やすい）。
- 外部リポジトリを含む全リポジトリパスがバックアップに含まれているか、上のパス一覧と比べる。
- ハッシュマニフェストは復元前の確認（`sha256sum -c manifest_YYYYMMDD.sha256`）に使う。

### 5.3 リストア手順と復元訓練

**リストア:**

1. gkill_server を停止
2. 復元前にハッシュマニフェストで破損がないか確認（`( cd /backup && sha256sum -c manifest_YYYYMMDD.sha256 )`）
3. バックアップファイルを元のパスに上書きコピー（**外部リポジトリのパスも忘れずに**）
4. gkill_server を再起動し、ログにエラーが無いこと・記録が検索できることを確認

`caches/` は起動したあとに作り直されるので、復元に含めなくてよい（意味検索のデータだけは `generate_semantic_cache` で作り直す）。

**別のフォルダへ復元しても、設定に書かれた保存先はそのまま使われる。** 記録の保存先が `$GKILL_HOME/...` の形なら復元した先を読み書きするが、
絶対パス（`/home/〈ユーザー名〉/gkill/datas/...` など）で入っていると、**復元した先で書いた記録が元のデータへ入る**。
元のデータがある PC で試すときは、起動する前に次の2つを確かめる（[ADR-0233](../adr/0233-repository-paths-follow-home.md)）。

- 元の gkill を更新して `migrate` を実行してから取ったバックアップを使う。ホームの中を指す保存先が `$GKILL_HOME/...` に書き直される。
  古いバックアップを別の場所で `migrate` しても、元のホームを指す絶対パスは直らない（復元先から見るとホームの外なので触らない）
- 復元した先で `gkill_server migrate --dry_run --gkill_home_dir 〈復元先〉` を実行する。書き込み先がホームの外を指していると、
  「記録の書き込み先のうち N 件が、このホームの外を指しています」と、そのパスが出る（「データは最新です」のときも出る。`migrate` は書き換えない）。
  下の `sqlite3` でも確かめられる。残っていたら、復元した側の `user_config.db` を直すか、元のデータが無い PC で試す

起動したとき、書き込み先がホームの外にあれば標準エラーに「記録の書き込み先が、このホームの外にあります」と出る。わざと外に置いている人もいるので起動は止まらない。
**復元を試しているときにこの注意が出たら、何も書かずに止める。**

**復元訓練（restore drill）を定期的に行うこと:** バックアップは「復元できて初めて成功」である。本番とは別のホームへ実際に復元して gkill_server を起動し、記録が読めるかを定期的に確認する。これにより、外部リポジトリの取りこぼしや時点不整合を**復元が必要になる前に**発見できる。

```bash
# 別ホームへ復元して起動確認
mkdir -p /tmp/gkill_restore_test/gkill
cp -r /backup/gkill_configs_YYYYMMDD/ /tmp/gkill_restore_test/gkill/configs/
cp -r /backup/gkill_datas_YYYYMMDD/   /tmp/gkill_restore_test/gkill/datas/
# 書き込み先（USE_TO_WRITE が 1）がどれも $GKILL_HOME で始まることを確かめる。違うものがあれば起動しない
sqlite3 /tmp/gkill_restore_test/gkill/configs/user_config.db "SELECT USER_ID, TYPE, FILE FROM REPOSITORY WHERE USE_TO_WRITE = 1 AND FILE NOT LIKE '\$GKILL_HOME/%'"
gkill_server --gkill_home_dir /tmp/gkill_restore_test/gkill --address 127.0.0.1:19999
# 起動後、ログイン・検索が正常なら訓練成功。確認後は破棄してよい。
```

---

## 6. ログ確認方法

### 6.1 ログレベル

起動時に `--log` フラグでログレベルを指定:

```bash
gkill_server --log debug    # DEBUG以上を出力
gkill_server --log trace    # TRACE以上を出力
gkill_server --log trace_sql # SQL文も含め全出力
```

| レベル | 内容 | ファイル |
|---|---|---|
| `error` | エラーのみ（**デフォルト値**） | `gkill_error.log` |
| `warn` | 警告以上 | `gkill_warn.log` |
| `info` | 情報以上 | `gkill_info.log` |
| `access` | アクセスログ以上（INFO含む） | `gkill_access.log` |
| `debug` | デバッグ以上 | `gkill_debug.log` |
| `trace` | トレース以上 | `gkill_trace.log` |
| `trace_sql` | SQL文含む全て | `gkill_trace_sql.log` |
| `none` | ログ出力なし | — |

`--log access` を指定すると、全HTTPリクエストのアクセスログ（リモートIP、メソッド、パス、ステータスコード、所要時間、ユーザID）が `gkill_access.log` に記録されます。

**デフォルトが `error` なのは、「`gkill_error.log` に出ていなければ起きていない」と言えるようにするためです。**
どの事象をどのレベルで出すかの判断基準は [ADR-1001](../adr/1001-log-level-by-severity.md) にあります。
要点は「呼び出し元へ返らないエラーは Debug に置かない」「利用者の入力・認証・認可の失敗は Warn 以下」の2つです。
失敗したリクエストは応答を書く1箇所（`writeErrorStatus`）が、ステータスから決まるレベルで1行残します
（5xx は Error、401・403・429 は Warn、その他の4xx は Debug）。エラーコード・メソッド・パス・ユーザIDが載ります。

**プラグインのログ**は、プラグインの子プロセス自身が同じ基盤で `logs/gkill_plugin_<name>.log`（統合）と
`gkill_plugin_<name>_{error,warn,info,access,debug,trace,trace_sql}.log` へ書きます（`<name>` は manifest の `name`。
静的フィールドは `app=gkill_plugin` / `plugin` / `user_id` / `pid`）。レベルと回転は本体の `--log` / `--log_rotate_*` を
環境変数 `GKILL_LOG_LEVEL` / `GKILL_LOG_ROTATE_MAX_BYTES` / `GKILL_LOG_ROTATE_KEEP` で継ぎます（本体が起動時に書き出し、
子プロセスは環境継承で受ける。`GKILL_HOME` と同じ経路）。`WARN:` / `ERROR:` の行は従来どおり stderr にも出るので、
`get_plugin_list` の `last_error`（stderr 末尾 4KB）はこれまでどおり読めます。`--log access` にすると1コマンド1行
（コマンド名・所要ミリ秒・件数・エラー）が `gkill_plugin_<name>_access.log` に残り、「プロセスが強制終了され続ける」（期限超過）の
調査に使えます（[ADR-0313](../adr/0313-plugin-logs-through-gkill-log.md)）。

### 6.2 ログフォーマット

JSON形式。各行に以下のフィールド:
- タイムスタンプ
- ログレベル
- ソース位置（ファイル:行番号）
- メッセージ
- `{"app": "gkill"}`（静的フィールド）

### 6.3 統合ログ

`gkill.log` には全レベルのログが統合出力される。レベル別ファイルと統合ファイルの両方が同時に書き込まれる。

### 6.4 ログローテーション

統合ログと各レベル別ログは、1ファイルがデフォルトの 32 MiB を超える直前にローテーションする。
現在のファイルを `.1`、それ以前を `.2` 以降へ送り、デフォルトでは5世代まで保持する。

| フラグ | デフォルト値 | 意味 |
|---|---:|---|
| `--log_rotate_max_bytes` | `33554432` | 1ファイルの上限バイト数。0以下は回転を無効化する |
| `--log_rotate_keep` | `5` | 保持する旧世代数。0以下は旧ファイルを保持せず破棄する |

回転に失敗しても本体処理は止めず、現在のログへの書き込みを続ける。容量監視では現行ファイルだけでなく
`.1` 以降も含めること。障害調査中に世代数を減らすと必要な時刻のログが消えるため、先に退避してから変更する。

---

## 7. トラブルシューティング

### 7.1 ポート競合

**症状:** `bind: address already in use`

**対処:**
1. ポート9999を使用中のプロセスを確認:
   ```bash
   # Linux/macOS
   lsof -i :9999
   # Windows
   netstat -ano | findstr :9999
   ```
2. 該当プロセスを停止、または `server_config.db` でポートを変更

### 7.2 TLS証明書問題

**症状:** HTTPS接続エラー、証明書関連エラー

**対処:**
1. 証明書ファイルの存在確認: `$HOME/gkill/tls/cert.cer` と `key.pem`
2. `/api/generate_tls_file` で自己署名証明書を再生成
3. ブラウザで自己署名証明書の例外を許可
4. `--disable_tls` フラグでHTTPにフォールバック

### 7.3 Wear OS接続問題

**症状:** ウォッチからテンプレート取得やKFTL送信ができない

**チェックリスト:**
1. スマホ側で phone_companion APK がインストール・稼働しているか
2. スマホ側で gkill_server（Android版）が起動しているか
3. スマホとウォッチが同一Googleアカウントでペアリングされているか
4. Wearable Data Layer の接続状態を確認（Wear OS設定）
5. phone_companion のログイン情報（URL, ユーザーID, パスワード）が正しいか

### 7.4 キャッシュ問題

**症状:** 古いデータが表示される、メモリ使用量が大きい

**対処:**
- キャッシュ無効化: `--cache_in_memory=false` で起動
- gkill の外でDBファイルが書き換わったとき（ほかの端末との同期など）は、デフォルトでは自動で反映されない。画面の「検索」を長押しするか、下の `update_cache` を実行する。
  記録保管場所の設定で「更新を監視」を有効にすると自動で反映される。反映までの間隔は `--cache_update_duration` で変更（デフォルト: 1分）
- ブラウザ側のキャッシュ: `--cache_clear_count_limit`（デフォルト: 3000）より多くの記録が更新されていたら、1件ずつではなくまとめて消す
- API経由でキャッシュ更新: `POST /api/update_cache`
- CLI: `gkill_server update_cache ユーザーID...` サブコマンド（他サブコマンドと同様に対象ユーザーIDの文字列配列を受け取る。**認証情報の指定は不要**。サーバーと同一マシンで実行する前提で、ローカルの `configs/account.db` から有効な管理者アカウントを自動選択し、その名義で有効期限5分のログインセッションを `configs/account_state.db` へ直接発行して使う）

### 7.5 フロントエンドが表示されない

**症状:** `http://localhost:9999` にアクセスしても空白

**対処:**
1. ビルド確認: `npm run build` が成功しているか
2. embed確認: `src/server/gkill/api/embed/html/` にビルド成果物があるか
3. Go再ビルド: `npm run go_install` でembedを含めて再コンパイル
4. フルリビルド: `npm run install_server` で全工程をやり直す

### 7.6 SQLite3データベース破損

**症状:** 起動時やデータアクセス時に `database disk image is malformed`

**対処:**
1. 画面に「記録保管場所を読み込めない」旨が出ても、まず他の場所の記録が表示されているか確認する。書き込み先でない1本だけが読めない場合、利用可能な場所で処理は継続する
2. 外部ストレージやネットワーク共有の接続、読み取り権限を確認し、再接続後に画面の再読み込みまたは記録保管場所の再読み込みを行う
3. 継続する場合は `gkill_error.log` を確認する。`detach broken repository` が個別の場所、`repositories loaded with detached reps` が同一構築処理の集約を示す。正常な構築では集約行は出ない
4. 書き込み先が読めない場合や設定データベース自体が破損した場合は処理を継続せず HTTP 500 になる。サーバーを停止し、ログから対象DBを特定する
5. バックアップからリストアする。バックアップがない場合は、元のファイルを退避したうえで `sqlite3 broken.db ".recover" | sqlite3 repaired.db` による救出を別ファイルへ試す
6. 復旧後に `PRAGMA integrity_check;` が `ok` を返すこと、記録保管場所を再読み込みして警告が消えること、読み書きできることを確認する

`optimize` は健全なDBの最適化であり、破損DBの修復手段ではない。破損した元のファイルへ直接書き込まず、
バックアップまたはコピーに対して復旧作業を行うこと。

---

### 7.7 時間帯で絞ると常に0件になる（Android / Termux）

SQLite の `'localtime'` は libc（Android の同梱サーバと Termux では musl）が `TZ` 環境変数 → `/etc/localtime` の順で決め、
どちらも無ければ UTC になる。Go の `time.Local` はそれとは別に決まるので、両者が食い違う環境では
SQL 側と Go 側が別の壁時計で判定し、時間帯フィルタ（9時間より狭い範囲）だけがエラーも警告も出ずに常に0件になる
（[ADR-0220](../adr/0220-sqlite-localtime-follows-libc-zone.md)）。

- **見分け方:** 起動直後の `gkill_error.log` に `sqlite localtime differs from go time.Local: period-of-time search returns nothing` の1行が出る
  （両方の壁時計の値と `hint` を載せる）。一致していれば `gkill_debug.log` に `agrees` の行が出る
- **Android の APK:** 同梱サーバが端末のゾーンを libc にも教える（`TZ=:<絶対パス>` の TZif）ので通常は起きない。`--gkill_home_dir` を未展開の
  `$HOME/...` のまま渡すと相対名になり、musl が zoneinfo ディレクトリで探して無ければエラーを出さずに UTC にする（Termux で発生）
- **Termux などで手起動するとき:** 起動前に `TZ=:/絶対パス/の/TZif` か POSIX 文字列（例: `TZ=JST-9`）を環境変数で渡す。`$HOME/gkill` を指定するなら展開してから渡す。
  Termux のセットアップスクリプトの `gkill-start` は展開済みの絶対パスを `--gkill_home_dir` に渡すので、サーバが自分で TZif を置いて直す

## 8. Web Push通知設定

### 8.1 自動セットアップ

VAPID鍵ペアは初回サーバー起動時に自動生成され、`server_config.db` に永続保存される。手動設定は不要。

### 8.2 ブラウザ側の許可

1. gkill にログイン
2. 通知設定画面で「通知を有効にする」
3. ブラウザの通知許可ダイアログで「許可」
4. Service Worker が `/api/register_gkill_notification` で購読情報を登録

### 8.3 通知が届かない場合

- ブラウザの通知権限を確認（サイト設定 → 通知 → 許可）
- Service Worker が登録されているか確認（DevTools → Application → Service Workers）
- サーバーのVAPID鍵が有効か確認（`server_config.db` の `GkillNotificationPrivateKey` / `GkillNotificationPublicKey`）

---

## 9. パフォーマンスチューニング

### 9.1 CLIフラグ

| フラグ | デフォルト | 説明 | チューニング指針 |
|---|---|---|---|
| `--cache_in_memory` | `true` | 記録をメモリ上のDBにまとめて検索する | メモリ不足時は `false` に |
| `--cache_reps_local` | `false` | 記録のDBを `caches/local_rep_cache/` へコピーして読む | 記録がNASなど遅い場所にあるとき `true` に |
| `--cache_clear_count_limit` | `3000` | ブラウザに残した応答を1件ずつ消す上限。更新された記録がこれより多ければ、まとめて全部消す | 通常は変えない |
| `--cache_update_duration` | `1m` | 「更新を監視」を有効にした記録保管場所（デフォルトは無効）のDBファイルが外から書き換わったときに、読み直す間隔 | 早く反映したいなら短く、負荷軽減なら長く。監視が無効なら変えても何も変わらない |
| `--goroutine_pool` | `NumCPU()` | goroutineプールサイズ | CPU数に応じて自動調整。手動設定も可 |
| `--pre_load_users` | (なし) | 起動時にプリロードするユーザー | 頻繁にアクセスするユーザーを指定で起動後の初回アクセスが高速化 |

### 9.2 SQLite3の制約

- **同時書き込み:** SQLite3はライターロックを使用するため、高頻度の同時書き込みには不向き
- **データ量:** 単一テーブルに大量レコードがある場合、Append-Only設計のため履歴蓄積でサイズが増加
- **最適化:** `gkill_server optimize ユーザーID` でVACUUM実行

### 9.3 サムネイル・動画キャッシュ

大量のファイル（idf_kyou）がある場合、サムネイル/動画キャッシュの事前生成で表示速度を改善:

```bash
gkill_server generate_thumb_cache ユーザーID
gkill_server generate_video_cache ユーザーID
```

どちらも生成済みのものは作り直さない。判定は、生成対象の親ディレクトリとキャッシュディレクトリをそれぞれ1回ずつ列挙して行う（1件ずつ `os.Stat` はしない。[ADR-0212](../adr/0212-derived-cache-scan-lists-directories.md)）。

互換動画は「そのまま再生できる」と判定した動画にも、キャッシュと同じ場所へ空のファイル（`.nocompat-g1`）を変換不要のマークとして残すので、2回目以降は新しい動画にしか ffprobe を起動しない（[ADR-0227](../adr/0227-persist-no-compat-video-verdict-on-disk.md)）。どちらのコマンドも索引（取り込み済みファイルの一覧）を新しくしないので、置いたばかりのファイルを対象にするには先に `gkill_server update_cache ユーザーID` を実行する（[ADR-0228](../adr/0228-idf-only-cli-skips-update-cache.md)）。

**任意の外部ツール（あれば使う）:**

| ツール | 使われ方 | 無いとき |
|---|---|---|
| `ffmpeg` / `ffprobe` | 動画のサムネイル・互換動画の変換、Go で読めない静止画（HEIC / BMP / TIFF …）のサムネイル | 動画のサムネイルと互換動画は作られない（失敗のマークは残らず、入れれば作られる）。静止画は Go で読める形式（JPEG / PNG / GIF / WebP）だけ |
| `vips`（libvips 8.5 以降の CLI） | 静止画のサムネイル。12MP 級の JPEG で Go より数倍速い（縮小しながらデコードする）。HEIC は、HEVC の部品が入った vips でだけ速い（`install_tools` が入れる Windows 用には入っていないので、ffmpeg で作る）。Go で読めて小さい画像（スクリーンショット級）は vips があっても Go で作る | Go → ffmpeg の経路で作られる（遅くなるだけ） |

**ffmpeg / ffprobe は `gkill_server install_tools ffmpeg` で入れる**（[ADR-1006](../adr/1006-install-tools-puts-ffmpeg-under-gkill-home.md)）。配布元から取って `$HOME/gkill/tools/ffmpeg/` に置くので、PATH を通す必要も、サーバを再起動する必要も無い。

| 環境 | 入れ方 |
|---|---|
| Windows（64 ビット） | `install_tools` が GyanD/codexffmpeg のバージョンを固定した zip を取る（約 119 MB。`catalog.go` の値） |
| Linux（64 ビットの Intel・ARM。glibc 2.35 以降 = Ubuntu 22.04・Debian 12 以降） | `install_tools` が ffmpeg.martin-riedl.de のバージョンを固定した zip を取る（約 58〜67 MB。`catalog.go` の値） |
| Termux | `install_tools` が `pkg install -y ffmpeg` を実行する |
| macOS・32 ビット ARM の Linux・それより古い Linux | 自動では入れられない。`brew install ffmpeg` / `sudo apt install ffmpeg` で PATH に入れる |

- ホームを変えて動かしているときは、サーバと同じ `--gkill_home_dir` を付ける
- すでに PATH にあれば、それを使うので何も取らない。サーバを別の利用者（Windows の LocalSystem のサービスなど）で動かしていて、その PATH がサーバから見えないときは `--ignore_path` を付けて gkill 専用に入れる
- ffmpeg が無い間に付いた「作れない」のマーク（`.failed`）は、入れた日時より古ければ無視される。`clear_cache` は要らない（PATH に手動で置いた場合は入れた日時が分からないので、`clear_cache thumb ユーザーID` が要る）
- 入れると、それまで作られていなかった互換動画が作られ始め、`caches/video_cache/` の容量が増える

**`vips` は `gkill_server install_tools vips` で入れる**（[ADR-1009](../adr/1009-install-tools-all-installs-everything.md)）。探す順と `--ignore_path` の意味は ffmpeg と同じ。

| 環境 | 入れ方 |
|---|---|
| Windows（64 ビットの Intel・ARM） | `install_tools` が libvips/build-win64-mxe の web 版（バージョンを固定した zip）を取る（約 11 MB。`catalog.go` の値） |
| Termux | `install_tools` が `pkg install -y libvips` を実行する |
| Linux | 公式の実行ファイルが無いので自動では入れられない。`sudo apt install libvips-tools` で PATH に入れる |
| macOS | `brew install vips` で PATH に入れる |

自分で PATH に入れるときは、**サービスから見える PATH** に入れること。Windows で LocalSystem 起動のサービスは利用者の PATH を見ない（`install_tools vips --ignore_path` で入れれば、PATH に関係なく使われる）。

見えているかどうかは最初のサムネイル生成時に `gkill_info.log` へ1行出る `thumbnail backends detected`（`vips=true ffmpeg=true ffprobe=true ffmpeg_source=gkill vips_source=gkill`。`ffmpeg_source` と `vips_source` は install_tools のものなら `gkill`、PATH のものなら `system`）で確かめる。使えるツールが変わると、もう1行出る。
経緯と実測は [ADR-0222](../adr/0222-thumbnail-prefers-vips-cli-then-native-then-ffmpeg.md)。

互換動画は全件を変換するわけではない。ffprobe でコンテナ・映像コーデック・画素形式・プロファイル・音声コーデックを見て、**元のファイルのままブラウザで再生できると言い切れるものは変換せずそのまま配信する**（[ADR-0213](../adr/0213-transcode-only-what-the-browser-cannot-play.md)）。変換に失敗した動画には `<キャッシュ名>.failed` というマークのファイルが残り、次回以降はやり直さずに元のファイルをそのまま配信する。マークを消すには `gkill_server clear_cache video ユーザーID` でキャッシュごと削除する。

### 9.4 キャッシュアーキテクチャ詳細

gkillは複数層のキャッシュを組み合わせてパフォーマンスを確保している。

#### インメモリキャッシュ（CachedSQLite3Impl）

`--cache_in_memory=true`（デフォルト）の場合、データ型ごとに全部のリポジトリを1つの`CachedSQLite3Impl`へまとめる。

- **実体は、利用者ごとに1つあるメモリ上のSQLite3のDB**（`gkill_repositories.go`の`CacheMemoryDB`）。データ型ごとに1つの表を作り、
  全リポジトリの全行を入れる。行ごとにリポジトリ名（`REP_NAME`）を持つ。検索はこの表へのSQLで行い、元のDBファイルは読まない
- **書き込みはその場で反映する。** 記録を追加・更新すると、元のDBに書いたあと、同じ内容をキャッシュの表にも足す
  （`GkillRepositories`の`WriteThroughXxxCache`。[ADR-0203](../adr/0203-write-through-cache-not-reps-count.md)）。作り直しを待たずに検索に出る
- **gkill の外でDBファイルが書き換わったとき**（ほかの端末との同期など）の読み直しは、その記録保管場所の「更新を監視」（`IsWatchTargetForUpdateRep`。デフォルトは無効）で変わる。
  - 無効（デフォルト）: 自動では読み直さない。画面の「検索」の長押し・`update_cache`・「再読込」・「ログアウト」の長押し・サーバーの再起動のどれかまで、古い内容のまま
  - 有効: ファイルの監視が検出し、`--cache_update_duration`（デフォルト: 1分）ごとの確認で読み直す。監視しているファイルに変更が無ければ、確認のときに何もしない
- 読み直すときも、変わったリポジトリの無いデータ型は作り直さない（`LastUpdateCacheChanged`）
- `--cache_in_memory=false`にすると、この表を使わず毎回元のDBに直接クエリする（メモリ不足時の代替手段）

#### ローカルキャッシュ（SQLite3ImplLocalCached）

`--cache_reps_local=true`の場合、リモートリポジトリのデータを`caches/local_rep_cache/{user_id}/`配下のSQLite3 DBにコピーしてローカルから高速検索する。ネットワーク遅延が大きい環境（NAS等）で有効。

**コピーするかどうかは元DBとキャッシュDBの mtime + サイズ で決める**（`localRepCacheNeedsCopy`）。判定は必ず「閉じる・消す」より**前**に行うこと。`os.Remove`のあとに`os.Stat`すると、消した直後なので必ず「要コピー」と判定され、

- 変更のないrepまで毎回まるごとコピーし直す
- `LastUpdateCacheChanged()`が常に`true`になり、上位のキャッシュrep（`CachedSQLite3Impl`）のフルリビルド抑止がまったく働かなくなる

の2つが同時に起きる。実データ（rep 数百・数十万行・外付けディスク上の DB 数百本・GB 級）では、これで`update_cache`1回のphase1が **1秒未満から数分** へ悪化する。回帰は`local_rep_cache_granular_test.go`が検出する。

再構築成功の通知（`CommitCacheRebuild`）を受けるまで基準を進めない点も他repと同じ。途中で失敗した回のぶんは次回も再構築される。

ただし**ReKyou / MiReKyouのローカルキャッシュrepは常に「変更あり」を返す**。この2つのキャッシュ内容は自分のDBファイルだけでなく他repのターゲット解決結果にも依存し、`GkillRepositories.UpdateCache`がアドレス確定後にもう一度更新するため、mtimeで判定するとその2回目が飛んでターゲット未解決の中身が残る（`db_file_change_detector.go`の説明と同じ理由）。コピーの省略だけは行う。

**上の判定が働いていれば、この層の定常コストはほぼゼロ**（実データの反復`update_cache`で、有効・無効の差は1割程度で、むしろ有効なほうが速い。再構築の読み出し元が外付けディスクではなく内蔵ディスクになるため）。逆に**元ファイルのmtimeがまとめて動く運用（同期直後など）では毎回GB級のコピーが上乗せされる**ので、その場合だけは`--cache_reps_local`を外したほうが速くなる。判定を働かせたいなら同期側でmtimeを保存させるのが本筋。

#### サムネイル・動画キャッシュ（ファイルキャッシュ）

`caches/thumb_cache/{user_id}/{rep_name}/`（サムネイル）と `caches/video_cache/{user_id}/{rep_name}/`（互換動画）の配下にファイルを保存する。ファイル名は `{sha1(リポジトリ内相対パス)}_{ファイルサイズ}_{幅}x{高さ}.jpg`（サムネイル）／`{sha1(相対パス)}_{ファイルサイズ}_compat_{高さ}p.mp4`（互換動画）。キャッシュキーは**ファイル内容ではなく相対パス**のSHA1なので、同一内容の別ファイルはキャッシュを共有しない。ファイルサイズをキーに含めることで、同じパスのファイルが差し替わったときに自動で別エントリになる。rep名は利用者間で一意でないため、利用者IDを1階層挟んで混ざらないようにしている（`derivedCacheDirForUser`）。

| キャッシュ種別 | パス形式 | 生成タイミング |
|---|---|---|
| サムネイル | `caches/thumb_cache/{user_id}/{rep_name}/{sha1}_{size}_{W}x{H}.jpg` | 初回ブラウザアクセス時 or `generate_thumb_cache` 事前生成 |
| 互換動画 | `caches/video_cache/{user_id}/{rep_name}/{sha1}_{size}_compat_{H}p.mp4` | 初回ブラウザアクセス時 or `generate_video_cache` 事前生成 |

#### ZIPキャッシュ（アトミック展開）

`/api/browse_zip_contents`リクエスト時、以下の手順でアトミックにZIPを展開する：

1. 一時ディレクトリ（`caches/zip_cache/{user_id}/{rep_name}/{キー}.tmp/`。キーは ZIP の絶対パスの SHA1・サイズ・更新時刻）に展開
2. 展開完了後、`{キー}.tmp` → `{キー}` にアトミックリネーム
3. リネーム済みディレクトリが存在する場合は展開をスキップ（何度実行しても同じ結果になる）

この方式により、複数の同時リクエストがあっても競合状態を回避する（singleflightでさらに同時展開を抑制）。

#### キャッシュ更新API

`POST /api/update_cache`（または`gkill_server update_cache ユーザーID...` CLIコマンド）を呼び出すと、指定ユーザーのインメモリキャッシュを即時再構築する。サーバー再起動なしにリポジトリ変更を反映する際に使用する。**このエンドポイントは管理者セッション（`session_id`）を必須とする**（`wrapAuth` + `IsAdmin` 判定）。CLIサブコマンドは対象ユーザーIDの文字列配列を受け取り、**認証情報の指定は不要**（サーバーと同一マシンで実行する前提で、ローカルの `configs/account.db` から `IsAdmin && IsEnable` の管理者アカウントを自動選択し、その名義で有効期限5分のログインセッションを `configs/account_state.db` へ直接 INSERT して使い、終了時に削除する。`main/common/password_admin.go` の `issueLocalAdminSession`）。パスワードはArgon2idで保存されており DB から復元できないため、`/api/login` は経由しない。

#### キャッシュ削除

ディスク上の派生キャッシュ（サムネイル・互換動画・ZIP展開・プラグイン・意味検索）を削除する手段は2つある：

- **CLI**: `gkill_server clear_cache <thumb|video|zip|plugin|semantic|all> <all|user_id...>` — 対象は必須指定（他サブコマンドと同様）。`all` を渡すとユーザーコンテキスト不要で `caches/thumb_cache` / `caches/video_cache` / `caches/zip_cache` / `caches/plugin_cache` / `caches/semantic_cache` ディレクトリを丸ごと削除する（全ユーザー対象。管理者メンテ向け）。user_id を1つ以上指定すると、各ユーザーのリポジトリを読み込み（`LoadIDFRepOnly`）、そのユーザーのIDFリポジトリ分のキャッシュのみ `IDFKyouReps.Clear{Thumb,Video,Zip}Cache(userID)` で削除する（3種とも `caches/{種別}/{user_id}/{rep_name}` を消す）。例: `clear_cache all 〈ユーザーID〉`（そのユーザーの全種）、`clear_cache zip all`（全ユーザーのZIP）。`plugin` はディレクトリ（`caches/plugin_cache/{userID}`）を消すだけなのでリポジトリの読み込みを行わない。プラグインは次回起動時にキャッシュを作り直す。`semantic`（`caches/semantic_cache/{user_id}`）も同じくディレクトリを消すだけで、サーバを動かしたままでよい。
- **画面のリロード（再読込）ボタン長押し**: `POST /api/reload_repositories` に `clear_thumb_cache` / `clear_video_cache` / `clear_zip_cache` フラグを立てて送信し、**ログイン中ユーザーのリポジトリ分のみ** サムネ・動画・ZIPキャッシュを削除してからリポジトリを再構築する（クリックはこれらフラグを立てず、キャッシュ削除は行わない）。

消したキャッシュは次回アクセス時に遅延再生成される。**意味検索のデータだけは自動では作られない** —— `generate_semantic_cache` で作り直す（数万件なら PC で1時間前後かかる）。

#### 使われなくなったキャッシュの自動削除

元のファイルが消えた・動いた・差し替わったキャッシュは、30日たつと自動で消える（[ADR-0232](../adr/0232-remove-unused-caches-after-30-days.md)）。上の「キャッシュ削除」と違い、使っているキャッシュは消さない。

| 対象 | 使われなくなったとみなすとき |
|---|---|
| `thumb_cache` / `video_cache`（失敗と変換不要のマーク、途中で止まった一時ファイルを含む） | 同じ名前とサイズの元のファイルが、記録先のどこにも無い |
| `zip_cache` | 元の ZIP が無い、または差し替わった |
| `plugin_cache` | プラグインを外した、またはフォルダの名前を変えた（`plugins/{user_id}/` にそのフォルダか `manifest.json` が無い） |
| `local_rep_cache` | 元の DB が無くなった、または記録先の設定から外した（`--cache_reps_local` を外しただけでは消えない） |
| `semantic_cache` | どの記録の文でもなくなった（`generate_semantic_cache` が整理する。§9.5） |

- **初めて未使用と分かった日は記録するだけで、消さない。** その日から30日以上たった後の確認でも未使用なら消す。元のファイルが戻れば日付も消える
- **確かめられないときは何もしない。** 外付けドライブや NAS が見えない、フォルダや索引を読めない、読み込めていない記録先があるときは、日付も付けない。ログには「判定できない」件数が出る
- 元のファイル・記録の DB・設定・`plugins/` 以下（取り込み元の保管 `source_archive/` を含む）は対象にならない
- **いつ動くか**: サーバの起動から10分後と、その後24時間ごと。サムネイル・動画・ZIP は、起動してから一度でも使われた（または `--pre_load_users` で読み込んだ）利用者の分だけ。`generate_thumb_cache` / `generate_video_cache` が終わった後にも、その種類を整理する
- **手動で動かす**: `gkill_server remove_unused_cache <thumb|video|zip|plugin|local_rep|all> <all|user_id...> [--dry_run]`。サーバは動いたままでよい。`--dry_run` は件数を数えるだけで、日付も書かない
- 結果は `gkill_info.log` の `unused cache checked`（種類・件数・消した容量）に残る。ファイル名は出さない
- 使われていない日の記録は、各キャッシュのフォルダの中の `.gkill_unused_cache`。消してもよい（猶予が最初からになる）

---

### 9.5 意味検索

キーワード欄の「意味」は、言葉が一致しなくても意味の近い記録を探す（[ADR-0118](../adr/0118-semantic-search-runs-in-process.md)）。計算は全部この端末の中で行い、記録を外へ送らない。

- **モデルが要る。** `$HOME/gkill/tools/semantic/` に置いてあるときだけ、画面に「意味」が出る。使うたびに探すので、入れた後の再起動は要らない
  - `gkill_server install_tools semantic` で入れる（Hugging Face の `cl-nagoya/ruri-v3-70m` を、バージョンを固定して取る。約 282 MB。`catalog.go` の値）。Windows のインストーラーの「追加ツール」のページでも選べる。どの環境でも同じものを使い、Termux・32 ビット ARM の Linux でも入る
  - 日本語向けのモデルなので、ほかの言語の記録では当たりにくい
  - GPU で計算するためのプログラム（`llama-server`。約 20〜31 MB。`catalog.go` の値）も `tools/llama_server/` に入れる。画像用のモデルがあれば、そちらに付いているものを使うので入れない。入れられない環境では、理由を出して CPU だけで計算する。前からモデルを入れてある環境では、もう一度実行すると足される
  - 外すのは `install_tools semantic --remove`。動いている gkill が読み込んでいる間は消せないことがある（10 分使わなければ解放するので、その後でもう一度）。作ったデータは残る
- **データは自分で作る。** `gkill_server generate_semantic_cache <all|ユーザーID...>` が、まだ作っていない文だけを計算する。サーバは勝手に作り始めない
  - サーバが動いている必要がある。計算はコマンドの側で行い、CPU をいくつ使うかは、端末ごとに測って決める（下の「一番速い計算のしかた」）
  - 途中で止めても（`Ctrl+C` でもよい）、次は続きから作る。`--max_minutes 120` のように時間を区切れる
  - `--rules_file` に `add_tag` と同じ形の検索条件（`tag` は無くてよい）を渡すと、一致する記録だけを対象にする
  - ホームを変えて動かしているときは、サーバと同じ `--gkill_home_dir` と `--address` を付ける
- **ファイルの中・プラグインの本文・画像・動画・録音も同じコマンドで作る。** 順番は、記録の文 → 最近30日の文書 → 最近30日のプラグインの本文 → 最近30日の画像 → 古い文書 → 古いプラグインの本文 → 古い画像 → 録音。1つの種類が15分で終わらなければ次の種類へ移り、一回りしたら最初へ戻る
  - 画像・動画・録音には、別のモデルが要る（`gkill_server install_tools semantic_image`。約 890 MB。`catalog.go` の値。引数なしの `install_tools` でも入る）。作る間は約 1 GB のメモリを使い、CPU では1枚に数秒かかる（ベンチ）
  - **プラグインの本文**（AI との会話など）は、記録を開いたときに見えている文字を探せるようにする（[ADR-0133](../adr/0133-search-plugin-contents-as-displayed.md)）。折りたたまれて見えない部分は対象外。文のモデルだけで作れる。記録が数万件あると、初めは数時間かかる
    - 本文はプラグインから受け取るので、プラグインが動いている必要がある。同じ記録先で3回続けて受け取れなければ、その回は残りを飛ばし、理由を出す。次の実行でまた試す
    - プラグインの記録だけを探すときは、記録先で絞る
  - 一部だけ作るには `--kinds text,document` のように書く（`text` / `document` / `plugin` / `image` / `audio`）。読めなかったファイルをもう一度調べるには `--retry_failed`
  - Termux では、先に `pkg upgrade` をする。古い部品が混ざっていると、画像のモデルを動かすプログラムが起動しない
  - 64 ビットの Linux で必要な glibc は、Intel が 2.34、ARM が 2.38 以降（`catalog.go` の値）。それより古い Linux と 32 ビット ARM には、画像・動画・録音を探すためのプログラムの配布物が無い
    - 自分で用意した `llama-server`（[llama.cpp](https://github.com/ggml-org/llama.cpp)）を PATH に置いてから `install_tools semantic_image` を実行すると、それを使い、モデルだけを取る。モデルを取る前に起動するかを、取った後に計算できるかを確かめ、だめなら何も変えずに終わる。配布物が動く環境では、PATH にあっても配布物を使う
  - Linux では `libgomp.so.1` が要る（Ubuntu / Debian では `sudo apt install libgomp1`）
  - **一番速く計算できる方法を、自動で探して使う**（画像・動画・録音は [ADR-0130](../adr/0130-compute-images-on-the-fastest-device.md)、文は [ADR-0136](../adr/0136-compute-texts-on-the-fastest-device.md)）。初めてのときに、CPU と、GPU のいろいろな設定を数分かけて試し（スマホでは10分ほどかかることがある）、CPU と同じ結果になる中で一番速いものを保存する。試した結果と使う方法は出力に出る
    - GPU が起動しない・途中で止まったときは、その回の残りを CPU で続ける。CPU で作ったデータと GPU で作ったデータは混ざってよく、作り直しは要らない
    - 計算する間は、GPU のメモリを約 1.2 GB 使う（ベンチ）。毎日のタスクでも同じ。使いたくなければ `--image_device cpu` を付ける
    - **文（記録の文・文書・プラグインの本文）は、大量に作るときだけ GPU を使う。** 1回の実行で CPU での計算が合計30秒（コードの定数）を超えると、GPU を試すか、前に選んだ方法に切り替える。毎日の少しの追加分は CPU だけで終わる。使いたくなければ `--text_device cpu` を付ける
    - GPU で文を計算するには、`llama-server` 用に変換したモデル（約 143 MB。ベンチ）を、初めてのときに文用のモデルのフォルダーに作る。ダウンロードはしない。CPU のほうが速ければ消す
    - 種類が替わるときに、使わないほうのプログラムを止めて、GPU のメモリーを空ける
    - GPU で計算している間は、次のファイルの準備（コマの取り出しや縮小）を同時に進める。速い GPU では CPU の数の半分（多くて8件）、遅い GPU では1件。CPU で計算するときは同時には進めない（[ADR-0132](../adr/0132-prepare-media-while-computing.md)）。同時だと失敗することが続けば、残りは1件ずつにする
  - **一番速い計算のしかたは保存し、次からは測らずに使う。** 保存するのは、画像を計算する装置と方法（`image_device.json`）、文を計算する装置と方法（`text_device.json`）、使う CPU の数（`compute_threads.json`）。どれもモデルのフォルダーに置く
    - 自動で測り直すのは、GPU・CPU の数・プログラムかモデルのバージョンが変わったときだけ（文の計算は、gkill のバージョンが変わったときも。数秒）。途中で止めても、次は続きから試す
    - 自分で測り直すには `--remeasure` を付ける。GPU のドライバーを新しくしたときや、別の端末からモデルのフォルダーをコピーしたときに使う
    - Termux では、`install_tools semantic_image` が GPU 用のパッケージ（`llama-cpp-backend-vulkan`）も入れ、見つかった GPU の名前を出す。前からモデルを入れてある端末でも、もう一度実行するか、Termux のセットアップの1行で更新すると足される。`vulkan-loader-android` は入れなくてよい（入れると `vulkan-loader-generic` と、それを必要とするパッケージが消える）
    - 測っている途中で2回止まると（スマホでメモリが足りないときなど）、残りの方法は試さず、それまでに測れた中から選ぶ。もう一度試すには `--remeasure` を付ける
    - `install_tools semantic_image` は、いつも GPU に対応したプログラムを入れ、使える GPU の名前を出す。見つからなければ次にすることを出す。GPU は計算するたびに探すので、後からドライバーなどを入れても、入れ直さずに使われる
    - Linux では Vulkan のライブラリ（`libvulkan.so.1`。Ubuntu / Debian では `sudo apt install libvulkan1 mesa-vulkan-drivers`）と GPU のドライバーが要る。無ければ CPU で動く
- **出力に「件数を数えています」や「サーバに問い合わせています」と何度も出るのは、止まって再開したのではない。** 1つの種類が多いときは15分ごとに区切り、新しい記録の文を調べ、ほかの種類を作ってから、続きに戻る。残り時間の目安には、この問い合わせを待つ時間も入っている
- **進み具合は、サーバ設定と設定画面の「意味検索の状態」で見る。** 作った数・種類ごとの全部の数と残り・読めなかったファイル・データの大きさが出る。記録を調べて数え直している間は「件数を数えています」と出て、数え終わるまでは前に数えたときの数のまま
  - 右のアイコンで、最新の状態の取得・自分の分の作成の開始・停止ができる（[ADR-0137](../adr/0137-start-and-stop-semantic-cache-from-screen.md)）。自動では変わらないので、進み具合は再取得のアイコンで見る
  - 停止は、どこから始めたもの（画面・毎日のタスク・端末）にも効く。作り終えた分は残り、次は続きから作る。止まるまで少し時間がかかり、その間は「止めています」と出る。ほかのプログラムが CPU を全部使っていると、空くまで終わらない（優先度を下げて動かしているため）
  - 画面から始めるものは、サーバ全体で同時に1つだけ。ほかの利用者の分を作っていれば、終わってから始める
  - 「前回は途中で失敗しました」と出たら、`logs/gkill_semantic_cache_screen_console.log`（前回の分は `.prev.log`）を見る。サーバ設定の「適用」と重なったときも失敗することがあり、もう一度始めれば続きから作る
  - 画面から始めた作成は、gkill を終わらせると一緒に終わる
- **毎日作るには、Windows では `gkill_server autostart register_semantic_cache` でタスクを登録する**（インストーラーの「追加ツール」のページでも選べる。[ADR-1007](../adr/1007-daily-task-prepares-semantic-cache.md)）
  - 毎日午前3時に作り始め、未作成の分が無くなるまで続ける（時間の上限は無い）。PC が動いていなかった日は、次に使い始めたときに動く。電池では動かず、電池に切り替わると止まる。止まったら、次の日に続きから作る
  - gkill が動いていない日は何もせず終わる（ウィンドウは出ない）。結果と理由は `logs/gkill_semantic_cache_console.log`（前回の分は `.prev.log`）
  - やめるのは `autostart unregister_semantic_cache`。`autostart stop` と `unregister` は、ログオン時のタスクと一緒にこれも止める・消す
  - gkill の更新・修復では、登録したかどうかは変わらない
  - Linux・Termux では、cron などから `generate_semantic_cache all` を呼ぶ（gkill には登録のしくみが無い）
- **記録を足したら、もう一度動かす。** 作っていない文のある記録の数は、「意味」で検索したときにキーワード欄の下に出る
- データは端末ごとに `caches/semantic_cache/` に持つ。端末の間では同期しない。モデルのバージョンが変わると全部作り直しになる
  - 作り直しが要るのは、そのときだけ。計算する装置や、同時に進める数が変わっても、前に作ったデータはそのまま使える
- **近さの下限は、利用者ごとに設定画面の「意味検索で表示する近さの下限」で変えられる。** 出る記録が多すぎるときは上げ、出てほしいものが出ないときは下げる。空欄なら標準の値（0.80）。モデルがある環境でだけ出る（[ADR-0120](../adr/0120-semantic-search-threshold-and-visibility.md)）
- モデルとデータは使ったときにメモリへ読み、10 分使わなければ解放する（合わせて数百 MB）
- **使わないようにするには、サーバ設定の「意味検索を使わない」を付ける**か、`--disable_semantic` を付けて起動する（起動オプションが優先）。画面から「意味」が消え、モデルもデータも読まない。作ったデータは残るので、戻せばそのまま使える。毎日のタスクは何も作らずに終わる（[ADR-0122](../adr/0122-semantic-search-can-be-turned-off.md)）

**「意味」が出ない:** モデルが入っていない（`install_tools --list` の `tool=semantic` の行で分かる）。サービスなど別の利用者で動かしているなら、同じホームへ入れたかを確かめる。このとき、前に「意味」で保存した列や検索条件は、同じ文のワード検索として開く。**「意味検索のモデルを読み込めないため、意味で探せませんでした」と出る:** 画面を開いたままモデルを消した（再読込すれば直る）か、モデルのファイルを読めない（理由は `gkill_error.log` の `error at load or run semantic model`）。**0件になる:** データをまだ作っていない（未作成の件数が出る）か、近さが下限に届く記録が無いか、ほかの条件で記録が残っていない。MCP では応答の `semantic_search.status` で見分けられる。

---

## 10. サーバー管理

### 10.1 グレースフルシャットダウン

- `Ctrl+C`（SIGINT）または `SIGTERM` で30秒のグレースフルシャットダウン
- 処理中のリクエストは完了まで待機

### 10.2 サーバー再起動

設定変更（ServerConfig更新）時、サーバーは `RebootServerCh` チャネル経由で自動再起動する。手動再起動は不要。

### 10.3 CLIサブコマンド

| コマンド | 説明 |
|---|---|
| `gkill_server version` | バージョン・ビルド情報表示 |
| `gkill_server idf` | ディレクトリファイルのインデックス作成。`-i`/`--ignore` で除外指定 |
| `gkill_server migrate [--dry_run]` | データの形を今のバージョンへ更新する。更新したバージョンを初めて起動する前に実行する（`main/common/migrate.go`。詳細は §4.4） |
| `gkill_server setup` | Windows インストーラーが呼ぶ。サーバを止める → `migrate` → ログオン時タスクの登録 → プラグイン → 起動 → アカウント → AI 連携をまとめて行う（`main/common/setup.go`）。`--account quick\|custom\|keep`・`--plugins keep\|none\|<名前,...>`・`--ai_clients <列>` など。`setup detect` は、今ある有効な一般の利用者を出すだけで何も変えない |
| `gkill_server plugin <install\|uninstall> <ユーザーID> <プラグイン名...>` / `plugin list <ユーザーID>` | 同梱プラグインを利用者のフォルダ（`plugins/<ユーザーID>/`）へ入れる・外す・一覧を出す（`main/common/plugin_install.go`）。入れ直しでは実行ファイルと `manifest.json` だけを入れ替え、設定は残す。`uninstall` は設定ごと消すが、保管したログ（`source_archive/`）は残す。コピー元は実行ファイルの隣の `plugins/`（`--from` で変えられる） |
| `gkill_server ai_clients <detect\|add\|remove\|stop>` | AI アプリ（Claude Desktop・Claude Code・ChatGPT/Codex・Antigravity）の設定に gkill の MCP サーバを登録する・外す（`main/common/ai_clients.go`）。使い方は §3.1a の 6 と [mcp-setup-guide.md](mcp-setup-guide.md) |
| `gkill_server dvnf` | DVNF処理（`get [dvnfPath]` / `copy src target` / `move src target`）。共通フラグ `--new`/`-n`、`--auto_create`、`--device`。この端末に有効な ServerConfig が無い場合は `--device` が必須。詳細は [dvnf-rep-type-spec.md](dvnf-rep-type-spec.md) |
| `gkill_server generate_thumb_cache ユーザーID` | サムネイルキャッシュ生成 |
| `gkill_server generate_video_cache ユーザーID` | 動画キャッシュ生成 |
| `gkill_server optimize ユーザーID` | データベース最適化（VACUUM） |
| `gkill_server update_cache ユーザーID...` | HTTP API経由でキャッシュ更新（対象ユーザーIDの文字列配列。認証情報の指定は不要。管理者名義の短命セッションをローカルDBへ自己発行して使う） |
| `gkill_server clear_cache <thumb\|video\|zip\|plugin\|semantic\|all> <all\|user_id...>` | ディスク上の派生キャッシュを削除。対象は必須で、`all`で全体、user_id指定で該当ユーザーのリポジトリ分のみ |
| `gkill_server remove_unused_cache <thumb\|video\|zip\|plugin\|local_rep\|all> <all\|user_id...> [--dry_run]` | 元のデータが無くなって30日たったキャッシュだけを消す。サーバが1日に1回する整理を、今すぐ行う（`main/common/remove_unused_cache.go`）。詳細は §9.4 の「使われなくなったキャッシュの自動削除」 |
| `gkill_server generate_plugin_cache <plugin_name\|all> ユーザーID...` | プラグインのキャッシュ（`caches/plugin_cache/`）を同期構築する。稼働中サーバは不要で、各プラグインバイナリを `--gkill-build-cache` 付きで単独起動して終わるまで待つ（逐次・タイムアウト無し）。`plugin_name` は manifest.json の `name`（＝フォルダ名）。同期スクリプトでは新しいデータを置いた直後・`update_cache` の前に置く |
| `gkill_server generate_semantic_cache <all\|ユーザーID...> [--rules_file <path>] [--max_minutes <分>] [--kinds <種類,...>] [--retry_failed] [--image_device <auto\|cpu>] [--text_device <auto\|cpu>] [--remeasure]` | 意味検索用のデータ（`caches/semantic_cache/`）を作る（稼働中サーバの HTTP クライアント。`main/common/generate_semantic_cache.go`）。詳細は §9.5 |
| `gkill_server add_tag ユーザーID... --rules_file <path>` | 検索条件 JSON に一致する記録へタグを付ける（稼働中サーバの HTTP クライアント。`main/common/add_tag.go`） |
| `gkill_server reset_password ユーザーID...` | 指定アカウントのパスワードを無効化し、リセットトークンを再発行してURLを表示する。account.db を直接開くのでサーバー稼働中でも実行できる。パスワードはArgon2idで保存されておりDBから復元できないため、**管理者がパスワードを忘れたときやトークンが期限切れになったときの唯一の復帰経路**（`main/common/password_admin.go`） |
| `gkill_server mcp --kind <read\|write\|readwrite> [--transport stdio\|http] [--config <path>]` | MCP サーバを起動する（起動中の gkill_server への HTTP クライアント）。設定は `$HOME/gkill/configs/gkill_mcp.json`、ログは `logs/gkill_mcp_<kind>*.log`。詳細は §11 |
| `gkill_server mcp schema-budget [--update]` | tools/list のバイト量を上限のファイル `src/server/gkill/mcp/tool_schema_budget.json` と比べる。`--update` で上限を書き直す（ソースツリー上でだけ意味を持つ） |
| `gkill_server install_tools [all\|ffmpeg\|vips\|semantic\|semantic_image] [--list\|--remove\|--ignore_path]` | ffmpeg / ffprobe・vips・文用と画像用の意味検索のモデルを `$HOME/gkill/tools/` へ入れる（`main/common/install_tools.go`。引数なしは `all` と同じで全部。Windows で約 1.3 GB。`catalog.go` の値）。`all` では、その環境で使えないものを理由を出して飛ばす（終了コード 0）。名前を指定したときは exit 1。何度実行してもよく、入っていれば通信しない。サーバは動いていてもよい。`--list` は1行1件で状態を出す（`tool=ffmpeg installed=1 source=gkill version=… path=…`）。失敗したら今までの状態のまま exit 1。詳細は §9.3・§9.5 |
| `gkill_server autostart <register\|unregister\|start\|stop\|register_semantic_cache\|unregister_semantic_cache\|status>` | Windows のタスク（ログオン時に gkill を起動する・意味検索用のデータを毎日作る）を扱う（`main/common/autostart.go`）。`stop` と `unregister` は両方のタスクに働く。`status` は何も変えない。詳細は §3.1a・§9.5 |

## 11. MCP HTTPサーバーのデプロイ

gkill MCP サーバーは3種類提供されている。どれも、AI アプリが子プロセスとして起動する stdio（デフォルト）と、OAuth 2.1 認証で保護された HTTP の2つの動かし方がある。
この章は HTTP の説明。同じ PC の AI アプリから使うだけなら stdio でよく、登録は `gkill_server ai_clients add` か Windows インストーラーが行う（[mcp-setup-guide.md](mcp-setup-guide.md)）。
stdio で同じ PC の gkill につなぐとき、「同じPCならパスワード不要」の利用者ならパスワードの指定も要らない（[ADR-0638](../adr/0638-stdio-mcp-self-issues-a-session-for-passwordless-accounts.md)）。

| サーバー | ファイル | ツール数 | デフォルトポート | 用途 |
|---|---|---|---|---|
| Read専用 | `gkill_server mcp --kind read` | 16 (15 read + 1 plugin) | 8808 | 読み取りのみ |
| Write専用 | `gkill_server mcp --kind write` | 41 (31 write + 9 read convenience + 1 plugin) | 8809 | 書き込み中心 |
| Read/Write統合 | `gkill_server mcp --kind readwrite` | 47 (15 read + 31 write + 1 plugin) | 8810 | 全機能 |

プラグインツール `gkill_get_plugin_list` は `src/server/gkill/mcp/plugin_tools.go` の `PluginTools` を
各サーバの `composeTools(...)` に連結したもので、3サーバ共通・読み取り専用（`post_plugin_config` は公開しない）。
MCP は `gkill_server mcp` サブコマンド（stdio / http）で、起動中の gkill_server への HTTP クライアント。設定は
`$GKILL_HOME/configs/gkill_mcp.json`（初回起動時に生成）と環境変数（フラグ > 環境変数 > ファイル > デフォルト値）。
プラグインKyouの本文は `gkill_get_kyous` に `include_plugin_content:true` を渡すと
レスポンスへ直接埋め込まれる（Write専用サーバには `gkill_get_kyous` が無いため本文は読めない）。

### 11.1 起動

```bash
# Read専用
MCP_TRANSPORT=http MCP_PORT=8808 MCP_OAUTH_ISSUER="https://<公開ホスト名>" \
  gkill_server mcp --kind read

# Write専用
MCP_TRANSPORT=http MCP_PORT=8809 MCP_OAUTH_ISSUER="https://<公開ホスト名>" \
  gkill_server mcp --kind write

# Read/Write統合
MCP_TRANSPORT=http MCP_PORT=8810 MCP_OAUTH_ISSUER="https://<公開ホスト名>" \
  gkill_server mcp --kind readwrite
```

gkill_server が別の場所で動いているときは `GKILL_BASE_URL` も指定する。`GKILL_USER` と `GKILL_PASSWORD_SHA256` は HTTP では要らない
（ツールは OAuth でログインした利用者のセッションで動く。切れてもこの2つでは入り直さない）。

### 11.2 環境変数

| 変数 | デフォルト | 説明 |
|---|---|---|
| `GKILL_BASE_URL` | `http://127.0.0.1:9999` | gkillバックエンドURL |
| `GKILL_USER` | — | gkillログインユーザーID |
| `GKILL_PASSWORD_SHA256` | — | パスワードのSHA-256ハッシュ（`GKILL_PASSWORD`でも可） |
| `MCP_TRANSPORT` | `stdio` | `http` でHTTPモード起動 |
| `MCP_PORT` | `8808`/`8809`/`8810` | HTTPサーバーポート（サーバーごとにデフォルト異なる） |
| `MCP_OAUTH_ISSUER` | `http://localhost:<port>` | OAuthメタデータのissuer URL。**リモートアクセス時は必須**（公開URL）|
| `GKILL_INSECURE` | `false` | `true` でgkillバックエンドへのTLS証明書検証をスキップ |
| `MCP_BIND_ADDR` | `127.0.0.1` | 待ち受けアドレス。LAN の他の端末から直に使うときだけ `0.0.0.0` などを明示する |
| `GKILL_HOME` | `$HOME/gkill` | MCPサーバがログ（`logs/`）・設定（`configs/gkill_mcp.json`）・トークンの保存ファイル（`configs/`）を置く場所の解決に使う（`--gkill_home_dir` が明示されていないときだけ） |
| `MCP_LOG` | `access` | MCP のログレベル（`none`/`error`/`warn`/`info`/`access`/`debug`/`trace`/`trace_sql`。gkill_server の `--log` と同じ値。未知の値は起動を止める） |

#### ログファイルとトークンの保存ファイル

ログは gkill_log の別名ファイル群（`logs/gkill_mcp_<kind>.log` = 全レベル統合、`gkill_mcp_<kind>_{error,warn,info,access,debug,trace,trace_sql}.log` = レベル別。形式・回転は本体と同じで、静的フィールドは `app=gkill_mcp` と `kind`）。

| サーバー | 統合ログ | トークンの保存ファイル |
|---|---|---|
| Read | `gkill_mcp_read.log` | `mcp_oauth_read_state.json` |
| Write | `gkill_mcp_write.log` | `mcp_oauth_write_state.json` |
| ReadWrite | `gkill_mcp_readwrite.log` | `mcp_oauth_readwrite_state.json` |

#### MCPログのイベント一覧

全サーバー共通で以下のイベントが記録される:

| msg | レベル | 記録内容 | 発生タイミング |
|---|---|---|---|
| `http_request` | ACCESS/WARN | remote_addr, method, path（クエリは除く）, status, reason, response_bytes | 全HTTPリクエスト（400以上はWARN） |
| `tool_call` | ACCESS | tool, user_id, remote_addr, duration | MCP ツールコール成功 |
| `tool_call_error` | WARN/ERROR | tool, user_id, remote_addr, duration, error | MCP ツールコール失敗（引数の誤り = 呼び出し側の問題は WARN、内部エラーは ERROR） |
| `auth_success` | INFO | user_id | OAuth 認証成功 |
| `auth_failure` | WARN | user_id, reason | OAuth 認証失敗 |
| `token_rejected` | WARN | remote_addr, method, path | Bearer トークン検証失敗 |
| `token_scope_rejected` | WARN | remote_addr, method, path, token_scope, required_scope | scope の不一致（403） |
| `server_start` | INFO | transport, log_level, port, pid, schema_revision, tool_count | サーバ起動 |
| `http_listening` | INFO | port, issuer | HTTP の待ち受け開始 |
| `config_created` | INFO | path | 設定ファイルの初回生成 |
| `status_gkill_unreachable` | WARN | error | `gkill_status` が gkill へ届かなかった |
| `file_fetch_error` / `http_handler_error` / `oauth_state_save_error` | ERROR | error ほか | 内部障害 |

どのサーバーからの出力かはファイル名（プレフィックス `gkill_mcp_<kind>`）と静的フィールド `kind` で識別できる。

> **注:** `POST /mcp` でツールが呼ばれた場合、`http_request`（HTTPレベル）と `tool_call`（ツールレベル）の2行が出力されます。

### 11.3 リモートアクセス（Cloudflare Tunnel等）

MCPサーバーをリモートから利用するには、外部からアクセス可能にする必要がある。各サーバーごとに個別のトンネルを設定する。

```yaml
# .cloudflared/<tunnel-name>.yml 例
ingress:
  - hostname: <公開ホスト名>
    service: http://localhost:<ポート>
    originRequest:
      noTLSVerify: true
      httpHostHeader: localhost
  - service: http_status:404
```

**重要**: `MCP_OAUTH_ISSUER` を公開URL（例: `https://example.com`）に設定すること。未設定だと OAuthメタデータ内のURLが `http://localhost` になり、Claude.ai/ChatGPT から認可エンドポイントに到達できない。

**重要**: Claude.ai等からのMCP接続URLは末尾に `/mcp` を付けること（例: `https://example.com/mcp`）。

### 11.4 トークンの保存

リフレッシュトークン（30日TTL）とDCRクライアント登録は `$GKILL_HOME/configs/` 配下の各サーバーのOAuth状態ファイルに自動保存される。サーバー再起動後も再認証不要。

### 11.4.1 ファイルURL配信ルート（HTTPモード）

HTTPモードのMCPサーバは `GET /files/{token}` を公開し、`gkill_get_kyous` のIDFペイロードに入る `file_url` / `file_url_full`（画像はサムネ＋原寸）のバイトを配信する。リモートのAIクライアント（ChatGPT等）が実パスを読めない代わりに、base64を経由せず任意サイズのファイルを取得できる。

- URLは `MCP_OAUTH_ISSUER`（公開URL）を基点に組み立てられる。Cloudflare Tunnelは hostname 単位で全パスをプロキシするため、`/mcp` と同じトンネルで `/files/…` も到達する。**追加のトンネル設定は不要**。
- トークンは特定1ファイル専用・期限付き（`GKILL_MCP_FILE_LINK_TTL_MS`、デフォルト1時間）・推測不能で、メモリ保持（サーバ再起動で失効）。URLにセッションは載らない。gkill本体を公開する必要はない。
- 配信ルートはBearer不要（画像取得は認証ヘッダを付けられないため）。防御はトークン自体が担う。

### 11.5 既知の制限

- **ChatGPT**: OAuth認証・初回データ取得は成功するが、cursorベースのページング継続時にChatGPTプラットフォーム側で「Resource not found」が発生する（ベータ版の制限）
- **Claude.ai**: 正常動作。OAuth自動検出・DCR・データ取得すべて安定
