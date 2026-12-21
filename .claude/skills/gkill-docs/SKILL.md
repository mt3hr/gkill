---
name: gkill-docs
description: "gkill の資料の役割分担と保守手順。AGENTS.md / CLAUDE.md / .claude/skills/ / documents/adr/ / documents/reverse/ / resources/manual_src/ / ABOUT_TEST.md のどれが何の基準になるか、npm run verify_docs が自動チェックする内容（件数・リンク・ファイル名実在・ADR 構造・スキル索引網羅・サイズ上限・個人情報パターン・生成済みのマニュアルが最新かどうか・用語）、ADR の書き方と番号の範囲、マニュアルは manual_src だけを7言語セットで編集すること、スキルの追加・変更手順を扱う。資料・スキル・ADR・マニュアル原稿を編集するとき、verify_docs が失敗したとき必読。"
---

# 資料の役割分担と保守手順

対象: `AGENTS.md` / `CLAUDE.md` / `.claude/skills/**` / `documents/**` / `resources/manual_src/**` / 各 `README.md`・`ABOUT_TEST.md`

**資料の役割分担の規約（どの層が何を持つか）は [documents/adr/README.md](../../../documents/adr/README.md) の「資料ごとの分担の規約」を基準とする。** ここでは資料を触るときの手順だけを持つ。

## Documentation

- `resources/manual_src/` → `build/manual/` — HTML manuals (7 languages, 27 pages per language). Edit only `resources/manual_src/`; `npm run build_manuals` generates `build/manual/` (not tracked), which is embedded via `//go:embed` and served at `/resources/manual/`
- `resources/manual_images/{lang}/` → `build/manual/{lang}/images/` — マニュアルのキャプチャ（png / webp。名前は英小文字・数字・ハイフン）。本文からは `<figure><img src="images/<名前>.png" alt="…"></figure>` で指す（`alt` 必須・同じ言語の `images/` だけ。`verify_docs` が実在・コピーが最新か・参照されない画像を検査する）。**画像は手動で撮らず `npm run manual_capture` で撮り直す**（`--lang` を付けなければ全言語。場面は `src/tools/manual_capture/scenes/*.mjs`。サンプルデータとテスト用の exe で撮るので実データは写らないが、画像は個人情報の自動チェックの対象にならないので1枚ずつ開いて確かめる）。**画像は言語ごとにその言語の画面で撮る** —— 場面が押すボタンは `t('キー')` で言語ファイルから取得し、入力する例は `scenes/examples.mjs` に言語ごとに書く（日本語の文字で探す場面を足すと、ほかの言語で止まる）。サンプルデータの記録の中身は日本語のままなので、本文がそれを指すときは画像と同じ日本語の文字を残す。腕時計の画面は `npm run manual_capture_wear`（スマートフォンと腕時計のエミュレータを起動しておく）。**正式リリースのたびに、画面を変えていなくても、両方を全言語で撮り直す**（時期・撮った後の確かめ方は [gkill-release](../gkill-release/SKILL.md)）
- `documents/adr/` — Architecture Decision Record（現在 216 件）。**なぜそうなっているか**、とくに**採用しなかった案とその理由**を残す層。Reverse docs = What / ADR = Why。禁止事項の基準は `.claude/skills/*/SKILL.md`・`AGENTS.md` とコードコメントのままで、ADR が持つのは却下案・実測値・実際に起きた問題の経緯だけ。索引と運用ルールは [documents/adr/README.md](../../../documents/adr/README.md)
- `documents/reverse/` — Reverse-engineered design documents (25 files). See `documents/reverse/README.md` for index. Key files: glossary.md (104 terms), api-endpoints.md (108 endpoints), cross-boundary-map.md (every cross-language / cross-process hop — TS ↔ `/api` ↔ Go handler ↔ usecase, MCP, Android, Wear OS, CLI, plugin stdio, iframe postMessage — as hand-written tables that `checkCrossBoundaryDoc` compares with the code; when you add such a hop, add its row there)。**新しいエンドポイントで自動チェックされるのは cross-boundary-map の対応表だけ**で、api-endpoints.md と program-spec.md のカテゴリ表は手動で直す（実際にこの2本が「合計はルート表と一致する」と書いたまま2件ぶんずれていた）, usecase.md (95 use cases), sequence-diagrams.md (30 diagrams), scenario.md (cross-channel end-to-end usage scenarios with UML), testing-guide.md. `npm run verify_docs` (`src/tools/verify_docs.mjs`) machine-checks the counts, cross-links, referenced paths, Mermaid blocks, and manual freshness — it runs as part of `npm test`, so update the docs when a count changes.
- `src/ABOUT_TEST.md` — Test specification index, links to 25 subdirectory `ABOUT_TEST.md` files
- **What `verify_docs` covers** (extend it rather than hand-maintaining new numbers): file/test counts computed from the tree (`--list` prints them all), count assertions across `documents/reverse/*.md` + `CLAUDE.md` + `src/**/README.md` + `ABOUT_TEST.md`, markdown link resolution for that same set, `src/...` path references (warning; the backtick scan strips fenced blocks first — pairing across a ``` fence used to hide 65% of them), **a check that every filename mentioned in a doc actually exists** (this one alone caught 17 ghost entries left behind by deletions; `_`-prefixed suffix patterns and `xxx` placeholders are exempt), **ADR の番号の範囲**（`checkADRBands` — 範囲の重なり・どの範囲にも入らない番号・残りの空きが10未満の範囲があると失敗する。範囲の表は `documents/adr/README.md`「番号の付け方」を読み取る）, the **cross-boundary map** (`checkCrossBoundaryDoc`: the 14 marked tables in `documents/reverse/cross-boundary-map.md` against the route table, handlers, `GkillAPI`, the Service Worker, MCP, Wear OS, CLI, plugin host/SDK and postMessage keys; a missing Web → Go row is reported with a ready-to-paste expected row), **reverse doc index coverage** (`checkReverseDocIndex`: every reverse doc is in the README reading list, summary table and dependency graph, and in the folder-structure tree), **test file index coverage** (`checkTestFileCoverage`: the basename of every test file that `listTestFiles()` enumerates — `src/server` `*_test.go` including MCP, vitest `*.test.ts`, Playwright `*.spec.ts`, `src/tools/__tests__` `*.test.mjs|js|ts`, and Android / Wear OS `.kt` files containing `@Test`; the standalone plugin modules under `src/plugins/` are excluded — must appear in some `ABOUT_TEST.md`, so a new test file needs an index line in the same commit), **the category table sum in `src/server/ABOUT_TEST.md`** (`checkServerAboutTestCategorySum`: the rows of the `| カテゴリ | … |` table must add up to its `**合計 N ファイル**` line), Mermaid block types, manual generation freshness / language page-set parity / a11y invariants / intra-manual links, a **terminology lint** that rejects internal code names (`IDF`, `WAN`, `Kyou`, `MiReKyou`, `Dnote`, `rudbeckia`, … and their lower-case forms `idf` / `kyou` / `kftl` / `rykv` / `dnote` / `timeis` / …, matched as whole words; lower-case `playing` is left out because it is an English word) and internal identifiers (`/api/`, `ERR000`, `GKILL_HOME`, `FindQuery`, `tx_id`, matched as substrings) in `resources/manual_src/`. It looks only at what the reader sees: `<code>` / `<pre>` (with or without attributes), `<script>` / `<style>` and comments are dropped, and of the tag attributes only the `alt` / `title` / `aria-label` values are checked (`href` / `src` / `class` / `id` are not). The lists and the stripping are `USER_DOC_FORBIDDEN_TERMS` / `USER_DOC_FORBIDDEN_IDENTIFIERS` / `manualProseForTermCheck`（`documents/reverse/user-guide.md` も同じ語で検査する。コードフェンス・インラインコード・Markdown リンクのリンク先を除いた本文を見る）, and a check that every `screen_name` the app passes to `HelpDialog` has a matching manual page. `--parity` (opt-in) reports per-page h2/h3/table drift against the Japanese original.

## マニュアル本文の書き方（`resources/manual_src/`）

利用者が「？」を押すのは「この画面で何をすればいいか」「やりたいことのやり方」「このボタンは何か」が分からないとき。
機能の羅列ではなく、次の順に書く（お手本は `ja/simple-record-view.html`）。

1. 導入（2〜3文）: 何のための画面で、どんなときに使うか。メニューから来ない画面は、どこから開くか（通知から開く・設定から開く）も
2. 画面全体のキャプチャ（要るときだけ。番号のマーク `<span class="mark">1</span>` と「画面の見かた」の表を対応させる）
3. `<h2>こんなときは</h2>` — `<h3>〜したい</h3>` ごとに手順を3〜5ステップで書く。押すものは画面の文字どおりに「」で
4. `<h2>画面の見かた</h2>` — ボタン・欄の表（調べるためのものなので後ろ）
5. あれば `<h2>知っておくと便利</h2>`（長押し・Enter・Ctrl+V）、`<h2>うまくいかないとき</h2>`、`<h2>関連するページ</h2>`

- **画面に出る言葉だけを使う。** ボタン名・欄名は `src/locales/ja.json` の表示文字列どおり（「ユーザID」「ボード名」「タグ編集」「ファイルPath」）。ツールバーの並びも実際の順（ヘルプ→設定）
- **画面に出ない値・仕組みを書かない。** 気分は「星を5つまで、星の左半分で半分」。数値が画面に出る所（メモ帳構文の `ーら`・集計ビューの「平均気分値」）だけ「星1つ＝2、半分＝1」を添える。
  「クエリ」「セッション」「キャッシュ」「トランザクション」「-1で無制限」のような内部の言い方は、画面での見え方に言い換える。ただし「作り置き」「小さな窓」「知らせ」のような無理な言い換えはしない。キャッシュ・ダイアログ・ウィンドウ・通知のように広く使われる言葉はそのまま使う
- 支出の金額は、画面では符号なしで入れて「支出」「収入」を選ぶ。メモ帳（`ーん`）と集計では、使ったお金がマイナス（`-500`）、正の数は収入（一覧で ↑）
- 「＋」メニュー・記録の右クリック（長押し）メニュー・付いたタグ／テキスト／通知への操作は `records.html` に1か所だけ書き、各画面のページはリンクして、その画面での違い（無い項目など）だけを書く。同じ表を何ページにもコピーすると誤りも一緒に広がる
- 管理者しか開けない画面（サーバ設定・アカウント管理・保存先割当）は「管理者のアカウント（`admin`）でログインし、設定 → サーバ設定 → …」と道順で書く。記録ビュー（シンプル表示）の設定画面にはサーバ設定のボタンが無い
- 縦に長い画像は `<div class="figure-side">` で図の横に文章を回り込ませ、横に並べる項目の説明は表でなく `<ul class="terms">` にする（狭い幅でも横に並ぶ。CSS は `_layout.html`）。
  縦に長くない画像（ダイアログ・入力欄など）を横に並べるときは `figure-side figure-side--stack` にする（スマホ幅で 40% まで縮むと字が読めないので、狭い幅では画像を上に置く）
- 書いたら `npm run build_manuals` → `npm run verify_docs`。実際のヘルプのダイアログでの見え方は `npm run manual_capture -- --lang ja --check --out build/manual_capture/check` で撮って確かめる（先に exe へ埋め込み直す）
- 7言語は日本語版を基準に翻訳する（`npm run verify_docs -- --parity` が h2 / h3 / 表の数の差を出す）。画面の文字は `src/locales/<言語>.json` の同じキーの値、メモ帳の記号は日本語以外では半角の形（`/mood`・`#`・`,`）で書く

## 規約スキル（.claude/skills/）の保守手順

- スキルを足す/消す/リネームしたら、`AGENTS.md` のルーティング表を**同じコミットで**更新する（`checkSkills` が表とスキルの過不足を両方向から検査し、食い違えば失敗させる）
- 件数の入った文をスキルへ移した/書いたら、`src/tools/verify_docs.mjs` の `buildCountAssertions()` の該当 `add()` の第1引数を**同じコミットで**差し替える（単純な部分文字列の一致で調べるので、語句が移った時点で検査が失敗する）
- 必ず守る条件の節（太字の見出し文）の文言を変えない。ADR の `Sources` が節名の文字列で参照しており、`checkADRSources` が「そのファイルにその節名があるか」を検査する
- ADR を書くときの番号は、`documents/adr/README.md`「番号の付け方」の番号の範囲の表からサブシステムで選ぶ（100番幅。基準はその表だけ）。**範囲の空きが少なくても、空いている別の範囲の番号を使わない。** 使うと、番号は変えないという決まりのため、ずれたまま残り続ける（実例と経緯は [ADR-0805](../../../documents/adr/0805-adr-numbering-by-subsystem-hundreds.md)）。`checkADRBands` が残りの空きが10未満だと失敗させるので、失敗したら範囲を広げるか新しい範囲を設けること
- スキルからの Markdown リンクは `../../../documents/...`（必ず3階層）。バッククォートの `src/...` パス表記はリポジトリルート基準で検査されるので書き換え不要
- スキルに Mermaid を書かない（`checkMermaid` の対象は `documents/reverse/` だけ。検査されない図はコードとずれていく）
- 1スキル = SKILL.md 1ファイル。同ディレクトリに補助 `.md` を置かない（`checkSkills` が失敗させる）
- `AGENTS.md` / `CLAUDE.md` に領域別の規約本文を書き足さない。サイズ上限（`checkAgentEntrypoints`）に当たったら、上限を上げるのではなく内容をスキルへ移す
- 高リスクなソースの先頭にはアンカーコメント「編集前に読む: `.claude/skills/<name>/SKILL.md`」を置いてある。参照先の実在は `checkSkillAnchors` が検査するので、スキルをリネームしたらコメントも直す
- 個人情報（実在の利用者ID・人名・企業名・端末名・メールアドレス・端末のローカル絶対パス）をリポジトリへ書かない。`checkPersonalInfo` が資料に加えて `src/**`・`resources/**`・`documents/**`・`.github/**`・ルート直下の設定と資料・`.githooks/` のテキストをパターン検査する（依存の lock とライセンス一覧は第三者の文字列なので対象外）（対象は git 追跡分+未追跡の非ignore分。`resources/gkill_sample_data/` は実データ由来の内容を認めているので対象外）。作業ツリーから消しても `git rm` でステージしていないファイルは、コミットに入る index の内容を読んで検査する（`readPersonalInfoTarget`。飛ばすと、消したつもりの実データ入りファイルがステージ漏れのままコミットされる）。パターンで表せない固有の NG 語は、リポジトリ直下の `verify_docs_personal_ngwords.local.txt`（gitignore 済み・1行1語・大小無視の部分一致・コミットしない）に置くとローカル検査に加わる。3文字程度の短い語は、複合語や base64 に偶然一致するので、`_` などの区切りを含めた形で書く
- **コミット前の `npm run verify_docs` は絶対に飛ばさない。** 自動チェック（`.githooks/pre-commit`）に合格しないとコミットできない。`core.hooksPath` は `npm i` の postinstall が設定する。フックが未設定の環境（クローン直後に `npm i` を打っていない等）でも、コミット前に手動で実行すること。`--no-verify` の使用は何があっても禁止（AGENTS.md「AI エージェントへの約束」）

## 実データ由来の値の線引き

資料・コメント・テスト・コミットメッセージに、利用者の実環境や実記録から得た値を書かない。代わりの形で書く（理由と却下案は ADR-0807）。

| 書かない | 代わりに書く形 |
|---|---|
| 実データの件数・rep 数・容量・所要時間・割合、実測から逆算した値 | 数万件・数百 rep・数百 MB・GB 級・十数秒・9 割超 |
| 観測した日付（事故・実測・実利用報告・レビュー・監査・利用者報告の日） | 書かない。変更日（ADR の `Date`、「X 日にリネーム」）は書いてよい |
| 座標・端末 ID・場所 ID・歩数・時刻付きの書き出し名 | `351234000`・`35.1234`・`1000000001`・`10000` 歩・`takeout-20240101T000000Z` |
| 実在のリポジトリ名・rep 名・タグ名・端末名・画面解像度・プロセス起動時刻 | `repo-alpha`・`Box_TestPC_20240101`・`TagA`・`testuser` |
| テストの固定時刻で秒や小数秒が切りの悪いもの | 秒 00・小数秒 000（`2024-01-01T00:00:00Z`） |

書いてよい具体値は、コード・テスト由来の件数（verify_docs の件数検査に載せる）、ベンチとサンプルデータの値、仕様の定数、リポジトリ内ファイルの行数とサイズ。**同じ行に出所（コード由来・テスト由来・ベンチ・サンプルデータ・ファイル名）を書く。** ADR の Evidence も同じで、実環境で測った値は概数で書く。

自動チェック（この PC の利用者設定側にあり、無い環境では省略される）:

- AI が書く瞬間: 座標・端末 ID のように形がはっきり決まっているものは止め、精密な数値は警告する
- `.githooks/pre-commit`: staged の**追加行**を、値の形で検査する。verify_docs が要求する件数の語句（`node src/tools/verify_docs.mjs --count-phrases`）と、削除側にある同じ値（既存行の手直し）は通す。テスト系のパスでは精密な数値は注意だけになる
- `.githooks/commit-msg`: メッセージ全文に同じ検査をする。出所の記載は、同じ行にあるときだけ有効になる
- 誤検知で止まったら、利用者の了承を取ってから行に `shape-ok（理由）` を付ける。形では検出できない実在の名前は NG 語辞書の担当

## 関連スキル

- [gkill-build-test](../gkill-build-test/SKILL.md) — `npm test`（verify_docs を含む）の実行
- [gkill-release](../gkill-release/SKILL.md) — リリースのときに画像・原稿・リリースノートをいつ仕上げるか

## 詳しい設計と却下案（ADR）

- [ADR-0802 plaing 綴りの凍結（ADR-0806 が置き換え）](../../../documents/adr/0802-freeze-plaing-spelling.md)
- [ADR-0806 綴りは凍結せず直す（互換を残さず、旧綴りのデータは一度きりで復旧）](../../../documents/adr/0806-fix-spellings-instead-of-freezing.md)
- [ADR-0803 verify_docs はファイル名の実在も検査する](../../../documents/adr/0803-verify-docs-checks-filenames.md)
- [ADR-0804 CLAUDE.md を AGENTS.md とスキルへ分割](../../../documents/adr/0804-split-claude-md-into-skills.md)
- [ADR-0807 実データ由来の値は、書く瞬間とコミットの瞬間に形で止める](../../../documents/adr/0807-stop-real-data-values-at-write-and-commit.md)
- [ADR-0805 ADR の番号はサブシステムごとに100番ずつ割り当てる](../../../documents/adr/0805-adr-numbering-by-subsystem-hundreds.md)
