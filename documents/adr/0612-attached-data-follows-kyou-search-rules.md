# ADR-0612: 付随データの「その瞬間に走っていたか」は Kyou 検索と同じ規則で判定する

| | |
|---|---|
| Status | Accepted |
| Date | 2026-08-25 |
| Sources | 実利用レビュー（`is_include_timeis` が削除済みの打刻を添付する）と、本番アカウントでの実測 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/gkill_server_api/get_kyous_mcp_helpers.go`（`livePlayingTimeIsCandidates` / `timeIsCoversMoment`）/ `src/server/gkill/api/gkill_server_api/handle_get_kyous_mcp.go`（付随 TimeIs の取得と添付） |

## Context

`gkill_get_kyous` に `is_include_timeis:true` を付けると、1件の記録に**削除済みの打刻が混ざって**返っていた。

本番実測:

| | 件数 |
|---|---|
| `is_include_timeis:true` が付けた打刻 | **十数件** |
| 同じ瞬間を `playing_time` で引いた打刻 | **数件** |

差の十件余りはすべて削除済み。最古のものは**1年ほど前に開始し、終了記録ごと消された**打刻で、
それが「当日に書いたメモ」へ *実行中* として付いていた。

原因は、同じ「その瞬間に走っていた打刻」の判定が**3つ別々に実装されていた**こと。

| 経路 | 実装 | 削除済み |
|---|---|---|
| Web の列 | クライアントが `playing_time` 検索を投げる（`generate-playing-timeis-query.ts`） | 除外される |
| 共有ページ | Kyou 側は `FindFilter.FindKyous`、打刻の実体は `TimeIsReps.FindTimeIs` 直接呼び出し | **Kyou 側だけ除外される** |
| **MCP** | `TimeIsReps.FindTimeIs` を直接呼び出して Go 側で総当たり | **除外されない** |

gkill で削除済みを除外しているのは `find_filter.go` の Kyou をまとめる処理だけで、SQL にもリポジトリにも無い
（`GenerateFindSQLCommon` に `IS_DELETED` は一度も現れない）。MCP の独自スキャンはそこを通らない。
`reps.TimeIs.IsDeleted` は値としてその場にあり、ループが読んでいないだけだった。

終了していない打刻は「開始時刻より後をすべて覆う」という意味になるので、
**削除された未終了の打刻はいつまでも実行中のものとして残り続ける**。これが差の十件余りの原因。

## Decision

**付随データの判定は、Kyou 検索が使っているのと同じ規則を通す。**

- 削除済みの除外を `livePlayingTimeIsCandidates` に、覆っているかの判定を `timeIsCoversMoment` に切り出し、
  ハンドラのループから追い出す。どちらも純関数なので単体で固定できる
- 判定の仕方は `find_filter.go` の削除済み除外と同じ「ID ごとの最新バージョンの `IsDeleted`」。
  `FindTimeIs(OnlyLatestData:true)` が既に ID ごと1件へまとめているので、受け取った行の `IsDeleted` が最新バージョンのもの
- 付随打刻のタグは**打刻IDでメモ化**する（ADR-0107 と同じ、リクエスト単位のメモ化）

**`find_filter.go` の「IsDeleted は使わないこと」は、レコードの `.IsDeleted` を読むなという意味ではない。**
あれは *`FindQuery` のフラグとして* 使ってはいけないという話（`git_commit_log_repository_local_dir_impl.go` が
`IsDeleted=true` を「削除済みのみ検索」という**逆の意味**で読むため）で、
レコードの `.IsDeleted` を読むのは同ファイルの削除済み除外が現にやっている。この区別をコメントに残す。

## Rejected alternatives

- **`is_deleted` を付随打刻の DTO に足して、判別は呼び出し側に任せる** — 「記録時に何が走っていたか」を
  知る機能なので、削除済みが混じった時点で答えが間違っている。呼び出し側の全員が必ず見る保証も無い。
  実際レビューは十数件をそのまま「その時の状況」として読んでいた
- **`FindTimeIs` の側で削除済みを除外する** — `FindTimeIs` は削除済みの検索にも使われる共有経路で、
  ここで除外すると `include_deleted_data` 系の呼び出しが正しく動かなくなる。除外はいつも呼び出し側の責務
  （ADR-0110 が `find_filter.go` に置いたのと同じ理由）
- **付随打刻も `FindFilter.FindKyous` を通す（Web と同じ経路に合わせる）** — 1ページの Kyou それぞれの
  `related_time` について検索を投げることになり、20件のページで20回の全文検索になる。
  現在の「一度だけ引いて Go 側で比較」のほうが1桁以上速い。**合わせるのは規則であって経路ではない**
- **取得時に期間で絞って全件スキャンをやめる** — スキャン対象は本番で数万件あり、
  `Kyou数 × 数万` 回の比較になる。しかし絞るには「ページの時間範囲を覆う打刻」を SQL で表す必要があり、
  `FindQuery` にあるのは1時点を表す `PlayingTime` だけで範囲で指定する欄が無い。期間で素直に絞ると
  **期間より前に始まった打刻が除外される**（それこそが「実行中」の打刻）。SQL の新設が要るので今回は見送り、
  削除済みの除外（十数件→数件）とタグのメモ化で実害を消した
- **付随打刻を共有テーブル（`timeis_ids[]` + 応答末尾の表）にする** — 重複の解消としては正しいが、
  削除済みが除外されれば件数が十数件→数件になり重複の実害がほぼ消える。効果を測ってから判断する

## Consequences

- **付随打刻の件数が実測で十数件 → 数件に減る。** 応答サイズと `max_size_mb` の消費も同じだけ減る
- タグ引きの呼び出しが `Σ(Kyouごとの一致件数)` から「一致した打刻の種類数」になる
  （1ページ20件・1件10打刻なら200回 → 数回）
- `TimeIsMCPDTO` に `is_deleted` は**足さない**。削除済みは返さないので、あると実際と食い違う
- **共有ページの実体側（`handle_get_shared_kyous.go` の `AttachedTimeIss`）は、当初の調査で
  「除外される」と書いたが実際には除外されていなかった。** Kyou リストは `FindFilter` 経由なので除外される一方、
  打刻の実体は `TimeIsReps.FindTimeIs` を直接呼び出しており、MCP とまったく同じ欠落を持っていた。
  同日中に `livePlayingTimeIsCandidates` を通す形へ直した（同時に、先に無条件代入してから
  自分自身と `UpdateTime` を比べていたバージョン選択のデッドコードも除いた）
- 判定が純関数2つになったので、規則を戻すと必ずテストが失敗する（下記）

## Evidence

本番実測（記録数の多い実アカウント）:

- `is_include_timeis:true` で1件の kmemo に付いた打刻が十数件。`playing_time` に同じ瞬間を渡すと数件
- 混ざっていた打刻のひとつを `gkill_get_kyou_history` で引くと `latest_is_deleted: true`、
  `end_time: null`、開始は1年ほど前
- 生存する `timeis_start` の全期間件数は数万件。`is_include_timeis:true` は毎回この全行を読む

修正の検証: `livePlayingTimeIsCandidates` の `IsDeleted` スキップを外すと
`TestLivePlayingTimeIsCandidates_DropsDeleted` と `..._AllDeleted` が失敗する（実施済み）。

## Related tests

- `src/server/gkill/api/gkill_server_api/handle_get_kyous_mcp_v2_test.go`
  - `TestLivePlayingTimeIsCandidates_DropsDeleted`（除外しないと削除済みの打刻が今日の記録にも付くことも同時に固定）
  - `TestLivePlayingTimeIsCandidates_AllDeleted`
  - `TestTimeIsCoversMoment`（`playing_time` の SQL と同じ意味であること）
