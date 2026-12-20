# AGENTS.md

このリポジトリで作業する AI エージェント共通の入口（Codex CLI / Cursor / Claude Code / Gemini CLI / Copilot 等）。
Claude Code は `CLAUDE.md` の import 経由でこのファイルを読み込む。**規約の編集は必ずこのファイル側で行うこと。**

## Project Overview

gkill is a lifelogging application that records and reviews life events (memos, bookmarks, tasks, mood values, expenses, timestamps, files, git commits, etc.). Standalone client-server app: Go backend + Vue 3 frontend, compiled into a single binary with the frontend embedded via `//go:embed`. Licensed under MIT.

## 触る場所ごとの必読資料（ルーティング表）

下の表で**触るファイルに一致する行があれば、編集を始める前に「先に読む」のスキルファイルを Read すること**。
gkill で必ず守る条件の多くは、破っても例外やエラーが出ない。読まずに書くと3列目の問題が起きる。
パスに応じてスキルを読む機能の無いエージェントも、ただの Markdown なので同じパスを Read すればよい。

<!-- ROUTING-TABLE:BEGIN 手書きの表。スキルの増減時は必ずここも更新する（verify_docs の checkSkills が過不足を検査） -->

| 触るファイル | 先に読む | 読み落とすと |
|---|---|---|
| `src/server/gkill/api/**`・`src/server/gkill/dao/**`・`src/server/gkill/usecase/**`・`req_res/**` | [gkill-go-backend](.claude/skills/gkill-go-backend/SKILL.md) | rep名絞り込みがキャッシュを丸ごとバイパスし検索が十数rep→数百rep・十数秒かかる／`FindQuery.IDs` が6553件でエラーも出ず0件になる／追加したタグが最大1分消え、PWA のキャッシュに古いまま残る |
| `src/server/gkill/api/find/**`・`find_word/**`・`find_filter.go`・`src/client/classes/api/find_query/**`・`src/server/gkill/mcp/constants.go` | [gkill-find-query](.claude/skills/gkill-find-query/SKILL.md) | null と `[]` の意味を取り違えて例外もエラーも出ずに全件か0件になる／TS 側の `undefined` が localStorage への保存と読み込みでデフォルト値に戻る／ワードの判定を SQL と Go の片方だけ変えて rep 種別ごとに結果が食い違う |
| `src/server/gkill/main/**`・`gkill_options/**`・`external_tools/**`・`local_rep_cache_path.go` | [gkill-cli-ops](.claude/skills/gkill-cli-ops/SKILL.md) | update_cache / add_tag をオフライン操作と誤解する（実体は起動中サーバの HTTP クライアント）／派生キャッシュの削除で他ユーザーの分まで消す |
| `package.json`・`src/tools/**`・`src/installer/**`・`vite.config.ts`・`vite.export.config.ts`・`playwright.config.ts`・`src/client/__tests__/e2e/**` | [gkill-build-test](.claude/skills/gkill-build-test/SKILL.md) | embed 無しの `go build` だけだと「コンパイルは通るのに起動直後に終了する」バイナリを作る／E2E がポート固定で本番サーバと衝突する／リリースゲートを外してテスト未実施のコミットが配布される |
| `src/plugins/**`・`src/server/gkill/plugin/**`・`api/gkill_plugin/**`・`dao/reps/plugin_*.go`・`plugin-html-view.vue` | [gkill-plugin](.claude/skills/gkill-plugin/SKILL.md) | 1件ずつプラグインへ聞きに行き、一覧の行数分の stdio 呼び出しが1件ずつ続きプロセスが殺され続ける／Takeout の歩数が2倍になる |
| `src/client/**`（どのファイルでも） | [gkill-client-foundation](.claude/skills/gkill-client-foundation/SKILL.md) | 中継ハンドラや再読込を手書きして「タグを足しても表示が変わらない」が再発する／成功時 `errors` は null なので、展開すると TypeError |
| `use-rykv-columns.ts`・`use-mi-columns.ts`（**対称実装。修正は必ず両方へ**）・`use-dashboard-page.ts`・`kyou-local-insert.ts`・`kyou-change-bus.ts` ほか列まわり | [gkill-client-columns](.claude/skills/gkill-client-columns/SKILL.md) | 検索結果が別の列に出る／初期化が終わらずスピナーが出続ける／追加した記録がエラーも警告も出ないまま一覧から消える |
| `src/client/classes/kftl/**`・`kftl-tabs.ts`・`use-kftl-*.ts`・`kftl-view.vue`・`mkfl-view.vue`・`kftl-dialog.vue`・`src/server/gkill/api/kftl/**` | [gkill-client-kftl](.claude/skills/gkill-client-kftl/SKILL.md) | メモ帳が二重登録される／別のタブへ保存される／行ラベルが NaN で丸ごと消える |
| `edit-kyou-tags-view.vue`・`kyou-tags.ts`・`use-add-*.ts`・`use-edit-*.ts` | [gkill-client-tags](.claude/skills/gkill-client-tags/SKILL.md) | `add_tag` 完了前に `registered_kyou` を emit すると、タグ付きで追加した記録がエラーも警告も出ないまま一覧に現れない（防ぐのはこの順序だけ） |
| `rudbeckia-page.vue`・`use-rudbeckia-page.ts`・ホストされる `rykv-view.vue` / `mi-view.vue` / `dashboard-view.vue` / `playing-time-is-view.vue`・列の子 `rykv-columns-view.vue` / `mi-columns-view.vue` | [gkill-client-rudbeckia](.claude/skills/gkill-client-rudbeckia/SKILL.md) | バーが画面最上部へ飛ぶ／4枚のウィンドウが完全に重なって1枚に見える／2枚目が1枚目の保存条件を上書きする |
| `src/server/gkill/mcp/**` | [gkill-mcp](.claude/skills/gkill-mcp/SKILL.md) | 並行リクエストで別ユーザーの session/user が混線し、他人のセッションに紐づく file-link URL を発行する |
| `src/android/**`・`src/wear_os/**`・`handle_submit_kftl_text.go` | [gkill-mobile](.claude/skills/gkill-mobile/SKILL.md) | 起動引数や Kotlin に待受アドレスをまた書くと、設定画面の待受アドレス・TLS が Android でだけエラーも出ずに使われなくなる／打刻が二重登録される |
| `AGENTS.md`・`CLAUDE.md`・`.claude/skills/**`・`documents/**`・`resources/manual_src/**`・各 `ABOUT_TEST.md` | [gkill-docs](.claude/skills/gkill-docs/SKILL.md) | 件数・リンク・生成物の新しさの検査（verify_docs）が失敗する／マニュアルの7言語セットが崩れる |
| **リリースを頼まれたとき**（準備・実行・公開・公開後）・`documents/releasenote/**` | [gkill-release](.claude/skills/gkill-release/SKILL.md) | 公開前のマニュアル画像と、公開直後の導入動画の撮り直しが抜ける |

<!-- ROUTING-TABLE:END -->

### 症状から引く

| 症状 | 読む |
|---|---|
| 検索がエラーも出ずに0件になる／HTTP 200 で `errors` が null なのに結果が空 | gkill-go-backend, gkill-find-query |
| タグの個数で検索結果が変わる | gkill-go-backend |
| `8` のような7文字未満の語で ID や git のハッシュが前方一致し無関係な記録が出る／7文字以上の語で UUID・短縮ハッシュを検索できない／除外語で消える／気分記録が検索に出ない | gkill-find-query |
| 実在する記録にタグ/テキストを付けると ERR000092（対象が見つからない） | gkill-go-backend |
| 追加したタグ・記録が最大1分見えない／PWA に古い内容が残り続ける | gkill-go-backend |
| 全種類の検索が数分止まる | gkill-go-backend |
| 障害の原因がログに残らない／`gkill_error.log` が利用者由来の403で埋まる | gkill-go-backend |
| 検索結果が別の列に出る／列クリックで検索がやり直しになる | gkill-client-columns |
| 追加した記録が一覧に出ない・直後に消える | gkill-client-columns, gkill-client-tags |
| 画面が読み込み中のまま固まる／スピナーが消えない | gkill-client-columns |
| タグを足しても表示が変わらない | gkill-client-foundation（Kyou の再読込） |
| メモ帳が二重登録される／別のタブへ保存された | gkill-client-kftl |
| ダイアログが後ろに隠れる／FAB が押せない／集計リストだけ消える | gkill-client-rudbeckia |
| Android 共有が2件保存される／ログイン失敗でエラー表示が消える | gkill-client-foundation |
| プラグインの本文がときどき空白／プロセスが殺され続ける／歩数が2倍 | gkill-plugin |
| MCP で他人のセッションの URL が発行される／`ErrPluginBusy` | gkill-mcp |
| ffmpeg を入れたのに動画のサムネイルが出ない・HEIC だけ出ないまま | gkill-cli-ops, gkill-go-backend |
| 利用者のスキル（`$GKILL_HOME/skills`）が読めない・一覧に `invalid_reason` が付く／スキルの更新が 409（ERR000437、`revision` が古い） | gkill-mcp, gkill-go-backend |
| 設定画面の待受アドレスや TLS が Android だけ使われない／打刻が二重登録される | gkill-mobile |
| `npm run verify_docs` が失敗した | gkill-docs |
| 公開したのにマニュアルの画像・導入動画が古い | gkill-release |

## Build & Development Commands

All commands are npm scripts defined in `package.json`. No CGO required (pure Go SQLite driver).

| Command | Purpose |
|---|---|
| `npm run dev` | Start Vite dev server (frontend only). `-- --api=<url>` selects the backend |
| `npm run build` | Build frontend (`vue-tsc --build` + `vite build` in parallel) |
| `npm run lint` | ESLint with auto-fix (flat config, `eslint.config.js`) |
| `npm run install_server` | Full build: frontend → embed → `go install` (headless HTTP server) |
| `npm run build_test_server` | Full build → `go build -o build/test_bin/`（テスト用。`go install` しない。E2E はこれだけを起動する） |
| `npm run install_app` | Full build: frontend → embed → `go install` (desktop app with go-astilectron window) |
| `npm run go_install` | Go install only (skip frontend rebuild) |
| `npm run go_mod` | Regenerate `go.mod` and `go.sum` from scratch |
| `npm test` | Run all tests (`build_test_server` + docs verification + server + client + MCP + tools + plugins + Android + Wear OS)。各 `test_*` は `src/tools/run_test_suite.mjs` 経由で、成功時に `test_attestation.local.json` へ記録する |
| `npm run test_plugins` | Go tests for each standalone plugin module under `src/plugins/` |
| `npm run vet_plugins` | `go vet` for the same plugin modules (CI runs it before `test_plugins`; `npm test` does not) |
| `npm run verify_docs` | Docs CI: checks doc counts against code, cross-links, referenced paths, Mermaid blocks, manual freshness. `--list` prints the measured metrics |
| `npm run test_server` | Go tests (`go test ./...` in `src/server`) |
| `npm run test_client_unit` | Vitest unit tests |
| `npm run test_client_e2e` | Playwright E2E tests (`build/test_bin` の gkill_server + Vite を空きポートで自動起動・停止、`$HOME/gkill_test`使用) |
| `npm run test_mcp` | MCP server tests (Go, `go test ./gkill/mcp/...` in `src/server`。`test_server` にも含まれる) |
| `npm run test_tools` | `src/tools/` のリリースゲート・attestation ランナーのテスト (Vitest) |
| `npm run test_ai_clients_vm` | リリース前に VM で AI 連携を確かめる（利用者が VM のウィンドウで操作する）。`npm test` には入らないがリリースゲートに必要。VM の用意は `npm run intro_video_vm -- ai_apps` |
| `npm run verify_release_gate` | リリースゲート。クリーン・全スイートの attestation が HEAD の tree と一致・CI / Nightly が成功でなければ止める（例外なし） |
| `npm run release` | `verify_release_gate` → Cross-compile release for all platforms（公開はしない。全体の順序は gkill-release） |
| `npm run build_windows_installer` | Windows インストーラー（Inno Setup）を `build/installer/` に作る。単独ではゲートを通らないので配らない（配るのは `release` が作るもの。ADR-0904） |

**Prerequisites:** Go 1.26.12+ (`src/server/go.mod` declares `go 1.26.12`), Node.js 20.19+ (24.x recommended — `package.json` has no `engines` field, so this is not enforced), `npm i`

ビルドパイプラインの内訳・`go build` の注意点・dev プロキシ・E2E 環境・リリースゲートの詳細は [gkill-build-test](.claude/skills/gkill-build-test/SKILL.md)。

## Architecture

### Source Directory Structure

```
src/
  client/     # Vue 3 + TypeScript frontend (App.vue, main.ts, classes/, pages/)
  server/     # Go backend (go.mod at src/server/, packages under gkill/)。gkill/mcp/ が MCP server (read/write/readwrite, stdio + HTTP OAuth 2.1。`gkill_server mcp` サブコマンド)
  android/    # Android APK wrapper (WebView + bundled gkill_server binary)
  wear_os/    # Wear OS project (phone_companion/ + watch_app/)
  locales/    # i18n JSON files (ja, en, zh, ko, es, fr, de) — shared by frontend & backend
  tools/      # Utility scripts
  plugins/    # 独立プラグインバイナリ群（1プラグイン=1 go.mod。測定で確かめた仕様と約束は gkill-plugin スキル）
```

**Core entity — "Kyou"** (record). Data types: kmemo (text), timeis (timestamps), lantana (mood 0-10), kc (numeric), nlog (expense), urlog (bookmark), mi (task), idf_kyou (file, with `is_zip` flag for .zip/.cbz), re_kyou (repost), mi_re_kyou (an existing Kyou turned into a task: `target_id` + Mi scheduling fields, no title; `data_type` is `mirekyou_create` / `_check` / `_limit` / `_start` / `_end`, so prefix checks must test `mirekyou` **before** `mi`; the client's `load_typed_datas` guarantees this structurally by sorting its prefix table longest-first rather than relying on the order the branches are written in — `kyou-typed-data-dispatch.test.ts`), tag, text, notification, git_commit_log, gps_log (GPS tracks), plugin_kyou (external plugin data — `typed_plugin` field non-null in TypeScript `Kyou` class; `data_type` is plugin-defined e.g. `claude_conversation`).

**Response structure:** All API responses include `messages` and `errors` arrays (`message.GkillMessages` / `message.GkillErrors`). Each error carries `error_code` + `error_message` + `error_kind`（誰の問題か。9種）and, when classifiable, `reason`（何が起きたか。14種）; each message carries `level`（`info` / `warning`）. 定義元は `api/message/error_kind.go` / `error_reason.go`、Web のヒント文は `src/client/classes/api/message/error-hints.ts`（[ADR-0710](documents/adr/0710-error-kind-and-reason-on-the-wire.md)）。**`if err != nil` の中で `GkillError` を組み立てるときは `Cause: err` を付ける**（ソーススキャンテストが検査。reason とログの cause の元になる）。 **ステータスはエラーコードから決まる**（400/401/403/404/409/413/429/500）。定義元は `src/server/gkill/api/message/http_status.go` の表で、新しいコード・ハンドラは1行ずつ足す（自動チェックあり。詳細は [gkill-go-backend](.claude/skills/gkill-go-backend/SKILL.md)）。**ステータスが変わっても本文は変わらない** ので、判定は `errors` 配列で行ってよい。 **成功時も `messages` / `errors` は `[]` で返る**（2026-09-15 まで `null` だった。名前付きスライス型の `MarshalJSON` がそろえる）。クライアントの `res.errors ?? []` / `if (res.errors && res.errors.length !== 0)` のガード（約180箇所）は**そのまま残す** —— SW キャッシュに残った古い応答や古いサーバからは今も `null` が来うる。「null のまま展開しない」を守り、新しく書くときも省かない。

## Cross-cutting conventions

**Naming convention (files):** `{action}-{feature}-{entity}-{component}` (e.g., `add-dnote-item-view.vue`, `confirm-delete-ryuu-item-dialog.vue`), kebab-case. Dnote and Ryuu follow the same pattern.

**Frozen spellings:** **現在、凍結している綴りは無い。** かつて `plaing` / `Plaing` を「保存データと外部仕様に含まれるから直さない」として凍結していたが（[ADR-0802](documents/adr/0802-freeze-plaing-spelling.md)）、2026-09-08 に `playing` へ全面リネームし、**互換は一切残していない**（ルート `/playing`、`FindQuery` の `playing_time`、MCP ツールスキーマ、Wear OS データレイヤーパス、マニュアルのページ名、`default_page` の保存値）。旧綴りが Git 管理のファイルにまた現れると `npm run verify_docs` が失敗する。綴り誤りを見つけたら互換を気にせず直してよく、保存データに含まれていた場合は、旧綴りのデータを直す手順を `migrate` に足すこと（[ADR-0224](documents/adr/0224-data-migration-runs-only-by-explicit-migrate.md)。以前は一度きりの変換スクリプトだった）。経緯と却下案は [ADR-0806](documents/adr/0806-fix-spellings-instead-of-freezing.md)。詳細は `documents/reverse/glossary.md` の「凍結された綴り」節。

**Naming convention (identifiers):** データクラスのプロパティ/メソッド・ローカル変数・通常関数は snake_case（Go 側 JSON タグに対応）。コンポーザブルは `useXxx`、イベントコールバックは `onXxx`、CRUD の中継ハンドラは `xxxHandlers`（生成は `kyou-view-relay.ts` だけ。いずれも camelCase）。型は PascalCase、enum メンバーは snake_case。`@typescript-eslint/naming-convention` で自動チェックする（`eslint.config.js` の `app/naming-convention` ブロック。対象は `src/client` 本体のみで、`__tests__`・`src/server/gkill/mcp`・`src/tools`・`*.d.ts` は規約が別なので対象外）。

**i18n:** 7 languages (ja, en, zh, ko, es, fr, de) in `src/locales/`. 1175 keys per locale. Flat key-value JSON. Shared between frontend (import) and backend (Go embed).

## Lint & Code Quality

ESLint 10 flat config (`eslint.config.js`). Zero violations policy (levels per rule as listed below).

| Rule | Level | Note |
|---|---|---|
| `@typescript-eslint/no-explicit-any` | error | `any` 使用禁止。`unknown` or 具体的型を使うこと |
| `@typescript-eslint/no-empty-object-type` | error | 空の `{}` 型禁止。`type X = ParentType` を使うこと |
| `@typescript-eslint/no-unused-vars` | warn | `_` プレフィックスで無視 (`argsIgnorePattern: '^_'`) |
| `@typescript-eslint/naming-convention` | error | 識別子の命名規約（上記 Naming convention 節）。対象は `src/client` 本体のみ |
| `playwright/no-conditional-in-test` / `no-wait-for-timeout` | error（全 spec） | 「気づかないうちに成功するテスト」の防止。免除リストは撤去済み。CI は `npx eslint --max-warnings 0` |

Go: `slices.SortFunc` (not `sort.Slice`), `for range n` (not `for i := 0; i < n; i++`), `any` (not `interface{}`), `errors.Join` for multi-error collection.

## Language

The codebase (variable names, comments, commit messages) is primarily in Japanese. README and documentation are in Japanese.

**Comment language policy** (現状に合わせて 2026-08 に明文化): Go 本体（`src/server/gkill/`、kftl を除く）と `src/plugins/` は日本語。`src/client/` は「区切りの見出しコメント（`// ── Template refs ──` 等）は英語、処理説明は日本語」を併用。`src/wear_os/`・`src/server/gkill/api/kftl/`（TS 版からの移植、`// Mirrors:` 注記付き）は英語でもよい（`src/server/gkill/mcp/` は 2026-09-20 の Go 移植で日本語）。新規コメントは各領域の既存スタイルに合わせること。

## Documentation

- 領域別の禁止事項・必ず守る条件: `.claude/skills/gkill-*/SKILL.md`（上のルーティング表から引く）
- なぜそうなっているか（却下案・測定値・過去の不具合）: `documents/adr/`（索引: [documents/adr/README.md](documents/adr/README.md)）
- 現在どうなっているか（リバース資料）: `documents/reverse/`（索引: [documents/reverse/README.md](documents/reverse/README.md)）。
  言語・プロセスをまたぐつながり（TS → `/api` → Go、MCP・Android・Wear OS・CLI・プラグイン）は呼び出しグラフ系の道具ではたどれないので、
  [cross-boundary-map.md](documents/reverse/cross-boundary-map.md) の対応表を引く
- テスト仕様の目次: `src/ABOUT_TEST.md`。利用者向けマニュアル原稿: `resources/manual_src/`（7言語セット、`npm run build_manuals` で生成）
- 資料の件数・リンク・ファイル名実在・スキル索引は `npm run verify_docs` が自動チェックする。
  保守手順は [gkill-docs](.claude/skills/gkill-docs/SKILL.md) にある
- **ローカル専用の資料（あれば）**: リポジトリ直下に `local/`（gitignore 済みの独立リポジトリ）があれば、作業を始める前に
  `local/CLAUDE.md` とそこから案内されるスキル（`local/.claude/skills/*/SKILL.md`）も読むこと。実環境だけの情報
  （検証用 dev 環境の使い方、本番運用スクリプトへの参照、本番環境へ接続しない約束）はそこにあり、Git 管理のファイルには書かない。
  Claude Code は `CLAUDE.local.md`（同じく gitignore 済み）経由で自動的に読む

## AI エージェントへの約束

- **個人情報・実環境の情報をリポジトリへ入れない（最重要）。** 実在の利用者ID・人名・メールアドレス・
  端末のローカル絶対パス（`C:\Users\〈名前〉` など）・実データの中身を、コード・資料・テストデータ・
  コミットメッセージのどこにも書かない。テストの利用者IDは `testuser` 系、例のパスは `$HOME` や
  `〈ユーザー名〉` で書く。`npm run verify_docs` が混入をパターン検査し、
  リポジトリ直下の `verify_docs_personal_ngwords.local.txt`（gitignore 済み・1行1語・大小無視の部分一致）が
  あれば NG 語も検査するが、検査では防ぎきれない。書く前に止めること。
- **実データ由来の値は代わりの形で書く。** 件数・容量・所要時間・割合は概数（数万件・数百 MB・十数秒）、日付は変更日だけ（観測した日は書かない）、
  testdata の座標・端末 ID・時刻は切りのよい架空の値、実在のリポジトリ名・rep 名・タグ名は一般名。コード・テスト・ベンチ由来の具体値は同じ行に出所を書く。
  基準の表と検査の仕組みは [gkill-docs](.claude/skills/gkill-docs/SKILL.md)、理由は [ADR-0807](documents/adr/0807-stop-real-data-values-at-write-and-commit.md)。
- **コミット前に必ず `npm run verify_docs` を通す（例外なし）。** pre-commit フック
  （`.githooks/pre-commit`。`npm i` の postinstall が `core.hooksPath` を設定）が検査する。
  `--no-verify` でフックを飛ばすのは禁止。
- **このファイルと `CLAUDE.md` に領域別の規約本文を書き足さない。** 書く場所は `.claude/skills/*/SKILL.md`。
  長いと全タスクでコンテキストを消費する。サイズ上限（verify_docs が検査）に当たったら、
  上限を上げるのではなく内容をスキルへ移すこと。
- `npm run verify_docs` は `npm test` にも含まれる。
  数字を書いたら `src/tools/verify_docs.mjs` の検査にも載せること。
- 作業報告・コミットメッセージ・新規コメントは日本語で書く（コメント言語の詳細は Language 節）。
- 画面の文言・資料・コメントは一般的な言葉で書く。縮めた言い方やたとえ（写し→コピー、版→バージョン、段→段階・ステップ、偽→false・モック、窓→ウィンドウ・期間、既定→デフォルト）を使わない。
