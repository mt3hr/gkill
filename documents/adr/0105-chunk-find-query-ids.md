# ADR-0105: FindQuery.IDs は分割して渡し、検索が失敗したのに GkillError が空のまま return しない

| | |
|---|---|
| Status | Accepted |
| Date | 2026-08-18 |
| Sources | `7c5f07f2` / `.claude/skills/gkill-go-backend/SKILL.md`「FindQuery.IDs は分割して渡す」節 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/reps/repositories.go` |

## Context

IDリストは各repのSQLへ `ID IN (?, ?, ...)` として展開される。ところが **Mi / MiReKyou は5つの SELECT の UNION**で、5本それぞれに同じリストを丸ごと展開する。バインド変数は `5N+5` になり、SQLite の上限（`SQLITE_MAX_VARIABLE_NUMBER` = 32766）を **N=6553** で超えて Prepare が失敗する（実測: 6552は成功、6553で `too many SQL variables`）。

**この失敗は表に出ず、気付けなかった。** 失敗が `GkillError` にならず、`/api/get_kyous` も `/api/get_kyous_mcp` も **HTTP 200 ＋ `errors: null` ＋ 0件**で返っていた（内部の `err` は Debug ログにしか出ない）。呼び出し側からは「成功・該当0件」と区別が付かない。

（2026-08 追記: [ADR-0706](0706-http-status-from-error-code.md) でステータスをエラーコードから決めるようにしたので、`ERR000410` が立つ今の実装では **HTTP 500** で返る。ただしそれは `message.EnsureNotEmpty` で `GkillError` を必ず立てているからで、**「失敗したのに `GkillError` が空」で return する分岐を作れば、やはり 200 ＋ 0件に戻る。** 防御線は今も EnsureNotEmpty 側にある。）

実データでは確認待ちの記録数千件のIDを一度に渡して発生した。

## Decision

2つを同時に決めた。片方だけでは足りない。

1. `reps` 側の入口に `findChunkedByIDs`（`repositories.go`）を置き、**4000件ずつに割って和を取る**。新しくIDリストを渡す検索を書くときは必ずこれを通す
2. 検索が失敗したのに `GkillError` が空のときは `message.EnsureNotEmpty` で **`ERR000410` を必ず立てる**

## Rejected alternatives

- **分割せず、上限に近づいたらエラーを返す** — 利用者から見れば「検索できない」になる。IDリストはORの羅列なので分割しても結果は変わらない（分けたまとまりどうしでIDが重ならないので重複も出ない）。できることをエラーにする理由がない。

- **`Mi` / `MiReKyou` の5つの SELECT の UNIONを1本にまとめてバインド変数を減らす** — UNION の5本はそれぞれ必要な仕事をしている（作成/確認/期限/開始/終了の5つの時刻でそれぞれ行を取り出す）。まとめると結果が変わる。→ ADR-0801 でも「Mi の UNION は必要な仕事をしている」として同じ結論に達している。

- **呼び出し側（ハンドラ）で分割する** — 入口が複数あり、新しい呼び出しを書く人が毎回気付く必要がある。`reps` 側の入口に置けば、通らない経路のほうが例外になる。

- **エラーを返す件だけ直す** — 上限を超える呼び出しは実在するので、エラーになるだけでは利用者は救われない。逆に分割だけ直すと、**次に同じ「気づかないうちに0件」を作ったときにまた気付けない**。この2つは両方そろって意味を持つ。

## Consequences

かかっているのは `Repositories.findKyous` / `MiRepositories.FindMi` / `MiReKyouRepositories.FindMiReKyou` と、`GkillRepositories.FindTags` / `FindTexts` の中で最新版アドレスからIDリストを作っている箇所。上限は `maxIDsPerFindQuery`（4000）。

**「失敗したのに `GkillError` が空」で return する分岐を新しく作らないこと。** この不具合の本体は上限そのものではなく、失敗が呼び出し側に届かなかったことのほうだった。

## Evidence

- 実測: 6552件は成功、6553件で `too many SQL variables`（Mi の 5N+5 = 32771 > 32766）
- 実データで確認待ち数千件のIDを渡して再現

## Related tests

- `src/server/gkill/dao/reps/repositories_id_chunk_test.go`
- `src/server/gkill/api/gkill_server_api/handle_get_kyous_mcp_test.go`（`TestHandleGetKyousMCP_ManyIDs`）
- `src/server/gkill/api/message/gkill_error_test.go`
