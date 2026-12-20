# ADR-0127: 「概念」の木と絞り込みをやめ、関わりのある記録だけを残す

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-20 |
| Sources | [ADR-0124](0124-concept-clusters.md) / [ADR-0126](0126-similar-records-are-a-search-condition.md) / `.claude/skills/gkill-go-backend/SKILL.md` / `.claude/skills/gkill-mcp/SKILL.md` |
| Supersedes | [ADR-0124](0124-concept-clusters.md) |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/semantic_search/related.go`（関わりのある記録）/ `src/server/gkill/mcp/semantic_tools.go`（MCP のツール） |

## Context

[ADR-0124](0124-concept-clusters.md) は、内容の近い記録を自動で分けた「概念」の木を作り、サイドバーで選んで絞り込めるようにした。
思いついていない話題を見つけるためのものだった。

利用者が開発用の検証環境で使ってみて、この画面は採用しないと決めた。一般公開したバージョンにはまだ入っていない。

その後、1つの記録から内容の近い記録をたどる「類似検索」（[ADR-0126](0126-similar-records-are-a-search-condition.md)）ができた。

## Decision

### 概念の木を作る・持つ・見せる処理を、全部消す

消したもの: サイドバーの「概念」、検索条件の `semantic_cluster_ids`・`semantic_clusters_and` と概念の並び順、概念の API（作成・一覧・名前）と
MCP のツール（`gkill_get_semantic_clusters`・`gkill_rename_semantic_cluster`）、作成コマンドの分類の手順と `--rebuild_concepts`、名前に使う言葉の表。

画面だけを外して中身を残すことはしない。使わない計算が毎日動き、直すたびに両方を見ることになる。

### 残すもの

- ファイルの中・画像・動画・録音の意味検索（[ADR-0123](0123-image-search-with-a-second-model.md)・[ADR-0125](0125-search-inside-files.md)）と、対象の指定・似た記録を減らす強さ（`semantic_targets`・`semantic_diversity`）
- 意味で絞った一覧は、1つの記録を1行にする。打刻の開始と終了は同じ文なので、両方出しても同じ内容が並ぶだけになる
- 関わりのある記録（`/api/get_related_kyous`・MCP の `gkill_get_related_kyous`）。「属する概念」の欄だけを無くす
- 「意味検索の状態」の表示。作った数・残り・読めなかったファイルは、概念が無くても要る

### 関わりのある記録は、根拠ごとに分けて返す

意味が近い・時間が近い・場所が近い・同じタグ・参照している、を別々の欄で返し、1つの点数にまとめない。
時間が近いだけのものを「関係がある」と読まれないようにするため。事実だけを返し、解釈は読む側に任せる。

返すのは、渡された検索条件に合う記録だけ。非表示のタグで隠した記録は、件数にも例にも出さない。

### 前に作った概念のファイルは、読まずにそのまま残す

`caches/semantic_cache/〈利用者〉/` に残る `clusters.bin`・`names.json`・`bridge_vectors.bin` は、どの処理も読まない。
公開したバージョンでは作られないので、消す処理は足さない。`clear_cache semantic` ではフォルダーごと消える。

## Rejected alternatives

- **画面だけを外し、MCP のツールは残す** — 作るのにも保存するのにも、画面と同じものが要る。使う人が決まっていないものを、直し続けることになる

- **設定で選べるようにして、標準では出さない** — 採用しないと決まったものに、設定項目と7言語の説明とテストが残る

- **関わりのある記録も一緒に消す** — 概念が無くても動き、AI が1つの記録の前後を読むときに使える

## Consequences

**話題の一覧から探し始めることはできない。** 手がかりになる記録が1つあれば、そこから「類似検索」でたどれる。

**概念を条件に持つ、開発中に保存した列は、その条件が無いものとして読まれる。** 公開したバージョンでは保存されていない。

## Evidence

なし。使ってみたうえでの判断による。

## Related tests

- `src/server/gkill/api/gkill_server_api/semantic_files_test.go` — 関わりのある記録・意味検索の状態・ファイルの中・画像・似た記録を減らす強さ、隠した記録が返らないこと
- `src/server/gkill/mcp/semantic_tools_test.go` — MCP のツールの引数と返し方
