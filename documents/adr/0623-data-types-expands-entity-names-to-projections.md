# ADR-0623: data_types はエンティティ名を検索結果の data_type 名へ展開して受け付ける

| | |
|---|---|
| Status | Accepted |
| Date | 2026-09-18 |
| Sources | MCP 実利用報告（`data_types:["timeis"]` が警告なしで0件、`["timeis","mi","idf"]` が idf 単体と同じ件数）。`.claude/skills/gkill-mcp/SKILL.md`「`data_types` のエンティティ名は、日時の種類まで含む種別名へ展開して受け付ける。」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/gkill_server_api/get_kyous_mcp_helpers.go`（`mcpEntityDataTypeProjections` / `expandMCPDataTypes`）/ `src/server/gkill/api/gkill_server_api/handle_get_kyous_mcp.go`（`applyMCPDataTypesFilter` の呼び出し） |

## Context

`data_type` には語彙が2つある（ADR-0610 / 0611）。検索結果が返すのは「どの時刻の行か」まで含む名前（`timeis_start` / `mi_check` …）、
delete / restore / history が受け付けるのはエンティティ名（`timeis` / `mi`）。ADR-0611 で「応答の `mi_create` のような名前を
そのまま次のツールへ渡せる」向きの橋は架けたが、**逆向き**が空いていた。

`data_types` は検索結果の `DataType` との完全一致で、SQL が `mi_create` などの名前を入れるので、ただの `timeis` / `mi` / `mirekyou`
に一致する行は存在しない。一方 `knownMCPDataTypes` はその3名を既知として通していたので、未知値警告
（ADR-0604）の対象外だった。結果は「既知の値・警告ゼロ・必ず0件」——ADR-0610 が直した中で一番気づきにくい問題が
エンティティ名について残っていた。しかも `gkill_get_kyou_history` の enum ではこの3名が正しい値なので、
そこからコピーするのが自然な動線になっている。

## Decision

`data_types` のエンティティ名は、その記録が検索結果に出るときの`data_type` 名の全部へ展開して受け付ける
（`timeis` → `timeis_start` + `timeis_end`、`mi` → 5つの名前、`mirekyou` → 5つの名前）。表は Go の
`mcpEntityDataTypeProjections` 1つで、`knownMCPDataTypes` と `miProjectionDataTypes` もそこから引く。
警告側（`collectMCPUnknownValueWarnings`）には展開前の値を渡す——`mi` は全部の `data_type` を含むので、
1件にまとめた後も「タスク1件 = 1行」になり、`mi_create` だけを指定したときの警告（ADR-0610）は当てはまらない。

## Rejected alternatives

- **既知集合からエンティティ名の3つを外して未知値警告にする** — 呼び出し側は結局展開を手動で書く。「応答の語彙を次のツールへ
  そのまま渡せる」（ADR-0611）と逆向きの問題が残り、history の enum に載る値が検索では未知と言われる矛盾も出る。
- **Node（MCP サーバ）側で展開する** — API を直接呼び出す経路（Web 以外のクライアント、検証スクリプト）では直らない。
  表が Go と Node の2つになる（ADR-0611）。
- **エンティティ名に「`data_type` 名を使ってください」という警告だけ足す** — 0件のまま返すことに変わりがなく、AI は結局もう1回呼び出す。
  展開すれば1回で正しい件数が返る。

## Consequences

- `data_types:["mi"]` は `for_mi` 無しでも「タスクの数」を返す（まとめた後の代表1件ずつ）。`["mi_create"]` の
  ように`data_type` 名を明示したときの警告（ADR-0610）は今までどおり出る。
- 表を増やす（検索結果で新しい `data_type` 名を使う型を足す）ときは `mcpEntityDataTypeProjections` だけを直す。
  `knownMCPDataTypes` / `miProjectionDataTypes` へ別に書くと、表が2つになって片方だけ古くなる。

## Evidence

- 報告値（1週間の実データ）: `["timeis"]` 0件・警告なし / `["timeis_start"]` 千数百件 /
  `["mi"]` 0件・警告なし / `["zzz_bogus"]` 0件・警告あり / `["timeis","mi","idf"]` 千数百件 = idf 単体と同じ
- 修正後の回帰テスト: `["timeis"]` = `["timeis_start","timeis_end"]` の件数、`["mi"]` = タスク数、
  `["timeis","mi","kmemo"]` = 3種の合計、`["zzz_bogus"]` の警告は維持

## Related tests

- `src/server/gkill/api/gkill_server_api/handle_get_kyous_mcp_v2_test.go`（`TestExpandMCPDataTypes` / `TestHandleGetKyousMCP_DataTypesAcceptsEntityNames` / `TestHandleGetKyousMCP_DataTypesFilterAndUnknownWarns`）
