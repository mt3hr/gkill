# ADR-0125: ファイルの中身は、場所の分かる小さな単位に分けて探す

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-20 |
| Sources | [ADR-0118](0118-semantic-search-runs-in-process.md) / [ADR-0123](0123-image-search-with-a-second-model.md) / [ADR-0124](0124-concept-clusters.md) / `.claude/skills/gkill-go-backend/SKILL.md` / `.claude/skills/gkill-cli-ops/SKILL.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/content_extractor/content_extractor.go`（取り出し）/ `src/server/gkill/api/semantic_search/files.go`・`file_index.go`（覚え方）/ `src/server/gkill/main/common/generate_semantic_files.go`（作る順）/ `src/server/gkill/api/semantic_search/semantic_search.go`（1ファイル1件へのまとめ方） |

## Context

記録に付けたファイル（PDF・Word・表計算・スライド・圧縮ファイル・テキスト・動画・録音）は、中に何が書いてあっても、ファイル名でしか探せなかった。
1つのファイルを1つのベクトルにすると、長い文書では何の話か分からない値になり、見つかってもどのページかが分からない。

## Decision

### 場所の分かる部分に分け、部分ごとに計算する

| 形式 | 分け方 | 場所の形 |
|---|---|---|
| テキスト・コード・JSON・XML・CSV | 行のまとまり | `line:12` |
| DOCX / XLSX / PPTX | 段落 / 表の範囲 / スライドとノート | `paragraph:5` / `sheet:表1!A1:F40` / `slide:2` / `notes:2` |
| PDF | ページ。文字の無いページは画像としても見る | `page:3` |
| ZIP | 中のファイルごと（中の ZIP は2階層まで） | `entry:a/b.txt/line:12` |
| 動画 | 30秒に1コマを目安に2〜12コマと、音を最大2区切り | `time:12.5` / `time:0-30` |
| 録音 | 30秒ずつ、等間隔に最大6区切り。無音は飛ばす | `time:0-30` |

検索の結果では1ファイルを1件にまとめ、いちばん近かった部分の場所と短い抜粋を付けて返す。
部分が多いファイルほど偶然近いものが見つかりやすいので、部分の数の自然対数に比例する小さな値を、近さから差し引く。

### 取り出しと計算はコマンドの側、保存はサーバ

壊れたファイルの読み込みで止まっても、サーバは動き続ける。ファイルの場所（パス）は、同じ PC からの要求にだけ返す。

1つのファイルには、大きさ・部分の数・圧縮ファイルの中の数と深さと展開後の合計・時間の上限がある。上限に達したら、そこまでの分を「途中まで」として使う。
暗号化・破損・未対応は、その理由を覚えて次へ進む。ファイルの大きさと更新日時が変わらなければ開き直さない。中身が同じファイルは計算し直さない。

**ファイルのせいではない失敗（ディスクがいっぱいで一時ファイルを書けない、メモリが足りず PDF を読む部品を用意できない等）は、結果を残さない。** `ErrTemporary` で返し、次の実行で試し直す。「壊れている」と覚えると、ファイルが変わるまで二度と試されない。

### 重い仕事の間、利用者のロックを持たない

ファイルの大きさと更新日時を見る・データベースを読む・長い文書と全部の記録を比べる処理は、利用者ごとのロックの外で行う。持ったままだと、その間その利用者の検索が全部待つ。
**ロックの外でベクトルを読むときは `vectorStore.snapshot()` を使う。** 対応表（map）を共有したまま読むと、別の要求がベクトルを足した瞬間に、Go がサーバごと終了させる（`recover` では防げない）。

### PDF は PDFium を WebAssembly で動かす

`go-pdfium` と `wazero` を使う。CGO も外部のプログラムも要らず、gkill の1つの exe のまま全部の環境で同じように動く。
**`wazero` は、WebAssembly の例外処理を明示して有効にしないと PDFium を読み込めない**（コードにコメントがある）。

## Rejected alternatives

- **1ファイルを1つのベクトルにする** — 長い文書ではどの話題にも少しずつ近い値になり、場所も分からない

- **部分をそのまま結果の1件にする** — 長い PDF が1つあるだけで、上位がそのファイルで埋まる

- **記録の ID ではなく、部分に ID を付けて公開する** — 作り直すたびに変わるので、外に出すと壊れた参照になる

- **LibreOffice や Tesseract を必須にする** — 取得量が大きく、Termux や Windows で入れ方が違う

- **取り出した文を記録（Text）に書き戻す** — AI や機械の作った文が、本人の記録と混ざる。消しても作り直せるキャッシュにだけ置く

## Consequences

**取り出せない形式がある。** 古い Office（`.doc` / `.xls` / `.ppt`）や、専用のアプリの形式は「未対応」になる。

**スキャンした PDF の文字は、文としては探せない。** 画像のモデルが入っていれば、ページの見た目で探せる。

**PDF を読む部品の準備に、最初の1回だけ数秒と数百 MB のメモリを使う**（ベンチ）。PDF が無ければ使わない。

## Evidence

- 2000万文字を超える1段落だけの文書でも、長さに比例した時間で切り分けられる（テスト由来。切り分けるたびに残りを数え直すと、長さの2乗の時間がかかる）
- 抽出のテストは、同じ内容を各形式で作ったファイルと、壊したファイル・暗号化したファイル・展開すると巨大になる圧縮ファイルで行う（テスト由来）

## Related tests

- `src/server/gkill/content_extractor/content_extractor_test.go` — 形式ごとの取り出しと場所、上限、壊れたファイル、巨大な段落、一時的な失敗
- `src/server/gkill/api/semantic_search/vector_store_test.go` — 足している最中に読んでも止まらないこと
- `src/server/gkill/main/common/generate_semantic_files_test.go` — 中断と再開、失敗の記録、作る順
