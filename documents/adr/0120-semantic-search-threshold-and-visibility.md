# ADR-0120: 意味検索は件数で切らず、近さの下限で切る。近さと検索の状態を応答に出す

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-19 |
| Sources | [ADR-0118](0118-semantic-search-runs-in-process.md) / [ADR-0121](0121-kyou-sort-type-in-find-query.md) / [ADR-0116](0116-prune-reps-by-mcp-data-types.md) / `.claude/skills/gkill-go-backend/SKILL.md` / `.claude/skills/gkill-mcp/SKILL.md` / `.claude/skills/gkill-find-query/SKILL.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/semantic_search/semantic_search.go`（選び方）/ `src/server/gkill/api/kyou_sort.go`（`SearchBySemantic`。しきい値の決め方）/ `src/server/gkill/api/gkill_server_api/handle_get_kyous_mcp.go`（絞り込みの順番）/ `src/server/gkill/dao/user_config/application_config.go`（利用者の設定） |

## Context

意味検索は、近いほうから違う文で 30 件、同じ文の記録は 5 件までを、日時順で返していた（ADR-0118）。AI に MCP で使わせると、次のことで困った。

- 近さも順位も返らないので、あり得ない検索文でも返る 30 件を、当たりと見分けられない
- 31 件目より後ろに当たりがあっても出ない
- `create_apps` などは 30 件を選んだ**後**に掛かるので、条件に合う記録があっても 0 件になりうる
- 0 件のとき、モデルが無い・データが未作成・近いものが無い、のどれなのか分からない

## Decision

[ADR-0118](0118-semantic-search-runs-in-process.md) のうち、残す件数・近さの下限・MCP の絞り込みの順番を、次のように置き換える。ほかの決定はそのまま。

### 件数では切らず、近さの下限（しきい値）で切る

- しきい値以上の記録は全部返す。件数で切るのは、検索条件で `semantic_top_k`（違う文の数）・`semantic_max_per_text`（同じ文の記録の数）を指定したときだけ
- しきい値は、検索条件の `semantic_min_score` → 利用者の設定 → gkill の標準の値（0.80。コードの定数 `DefaultMinScore`）の順に決める。`-1` を指定すると下限が無くなる
- 設定は「未設定」と「値あり」を分けて保存する。未設定の人には、後で標準の値を見直したときに新しい値が使われる
- 近さは cosine 類似度を小数4桁に丸めた値。しきい値との比較も並べ替えも応答も、この丸めた値を使う（見えている値と結果が食い違わない）

### MCP では、ほかの絞り込みを全部済ませてから選ぶ

`FindKyous`（意味検索を外した条件）→ `data_types` / `create_apps` / `update_apps` / `num_min` / `num_max` / `idf_kinds` → 意味検索 → 並べ替え → ページ分け、の順にする。Web の検索は今までどおり `find_filter.go` の最後で選ぶ。選び方は `SearchBySemantic` の1つを両方が使う。

### 近さ・一致した文・検索の状態を返す

- MCP の記録ごとに `semantic_score` / `semantic_rank` / `semantic_matched_field` / `semantic_matched_text`（先頭 120 文字）。順位は違う文の順位で、ページが変わっても振り直さない
- MCP の応答全体に `semantic_search`（状態・モデル・比べた記録の数・未作成の数・いちばん高かった近さ・実際に使った条件）。状態は `ok` / `no_candidates` / `no_searchable_text` / `not_indexed` / `below_min_score` / `model_unavailable`
- Web の `/api/get_kyous` には `semantic_scores`（記録の ID → 近さ）。画面が検索し直さずに近い順へ並べ替えるために使う
- 意味検索ができないときに、キーワード検索へ切り替えて結果を返すことはしない

どれも計算済みの値を返すだけで、ベクトルの計算し直しも、保存したデータの作り直しも要らない。

### 自動で付いた記録を、書いた人の推測で分けない

`create_app` は書いたアプリで、文章を考えた人ではない（`gkill_kftl` は、人のメモ帳と AI の書き込みの両方で付く）。MCP のヘルプに、`group_by` で実際の値を見てから `create_apps` / `reps` / `data_types` で絞る手順を載せるだけにし、記録へのタグ付けや分類はしない。

## Rejected alternatives

- **件数の上限を 30 から増やすだけにする** — いくつにしても、上限の先に当たりが残る。あり得ない検索文で必ず何件か返るのも変わらない

- **しきい値を設けず、近い順に全件返す** — ほかの条件に合う記録が全部返るので、一覧としては検索していないのと同じになる。必要なら `semantic_min_score: -1` でできる

- **検索文ごとにしきい値を自動で決める**（いちばん近いものとの差・散らばりから計算する） — 同じ記録が、一緒に検索した範囲によって出たり消えたりする。期間を狭めただけで別の記録が現れ、理由を説明できない

- **しきい値を固定の値だけにする** — どの検索文にもちょうどよい値は無い。利用者の記録の書き方でも変わるので、設定で変えられるようにした

- **近さを確率や百分率で見せる** — cosine 類似度は「当たっている確率」ではない。このモデルでは関係の無い文どうしでも 0.7 台になりうるので、百分率にすると誤解される

- **記録が無い・モデルが無いときに、キーワード検索の結果を返す** — 意味で探した結果だと思って読まれる

- **並び替えのためだけの引数 `semantic_sort` を作る** — 並び順は意味検索をしないときにも要るので、`sort_type` にまとめた（ADR-0121）

## Consequences

**標準のしきい値は完全ではない。** 検索文によっては数千件が残り、別の検索文では当たりがしきい値に届かない。届かなかったときは、応答の `best_score` でどれくらい離れていたか分かる。画面では設定の値を変えるか、近い順に並べて上から見る。

**件数が今までより大きく増えることがある。** MCP は今までどおり `limit` と `max_size_mb` でページに分かれる。

**しきい値に届く記録が無ければ 0 件になる。** 前は必ず何件か返っていた。

**意味検索をする MCP の検索は、ページをめくるたびに全体を検索し直す。** カーソルを期間の条件に変えると、2ページ目で結果の集まりが変わりうるため（ADR-0118 と同じ）。ベクトルはメモリにあるので、2ページ目も計算し直すのは近さの比較だけ。

## Evidence

標準の値は、開発用の検証環境の記録で、言葉で当たりを確かめられる検索文と、あり得ない検索文の近さの分布を比べて決めた（どちらもリポジトリには入れない）。

- 0.80 では、検索文の語を含む記録の8割ほどが残り、あり得ない検索文で残るのは、違う文で数えて多くて 100 件ほどだった。同じ文の記録が多いと、記録の数では数百件になることがある（期間を区切ると数件〜数十件）
- 同じ手順（起動 → 検索）で変更の前後を比べると、検索の時間は初回・2回目・期間限定・4つ同時・キーワード検索のどれもほぼ同じ、メモリは 100 MB ほど増えた
- 0.79 以下では、あり得ない検索文でも数千件が残りやすい。0.81 以上では取りこぼしが増える
- 検索文によっては 0.80 でも数千件が残る。1つの値で両方を満たすことはできなかった（ADR-0118 の「1つの下限は見つからなかった」は今も正しい。届かない分は設定と並べ替えで補う）

## Related tests

- `src/server/gkill/api/gkill_server_api/semantic_search_test.go` — 件数で切らないこと、しきい値の境界と優先順位、`top_k`・`max_per_text`、ほかの絞り込みとの併用で漏れないこと、状態の各値、ページをつないでも重複も抜けも無いこと
- `src/client/__tests__/unit/classes/use-application-config-view.test.ts` — 空欄と 0 を区別して保存すること、範囲外を断ること
- `src/client/__tests__/e2e/semantic-search.spec.ts` — 設定画面の下限が検索に反映されること
