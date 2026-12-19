# ADR-0115: リポストのワード委譲は参照先IDに絞って引く（ReKyou → MiReKyou の委譲は絞らない）

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-03 |
| Sources | `.claude/skills/gkill-go-backend/SKILL.md`「リポストのワード委譲は参照先 ID に絞って検索する。ReKyou → MiReKyou の委譲だけは絞らない:」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/reps/target_resolution_memo.go` |

## Context

ReKyou / MiReKyou はタイトルを持たないので、語のある検索では実データrepへ委譲して
「参照先の記録が語に当たったか」を引く（[ADR-0107](0107-memoize-rekyou-target-resolution.md)）。
委譲の結果は `wordMatchTargetIDs[rekyou.TargetID]` の判定にしか使わないのに、委譲は**利用者の条件のまま
実データrep全部**（プラグインの型別アダプタと stdio 込み）を `FindKyousSequential` で1件ずつもう一度スキャンしていた。
リポストが0件でも走る。

MCP をグラスの音声アシスタントから引くようになり、語の検索の待ち時間がそのまま話し終わりから最初の文字までの
待ち時間になった。処理ごとの計測（`find_kyous done` の行）を足して見ると、語のある検索の本検索では
ReKyou と MiReKyou がそれぞれ数秒を使い、プラグインと並んで遅い rep の上位に居た。

## Decision

実データrepへの委譲は、利用者の条件のコピーに `IDs` = 委譲元の候補行が指す参照先IDだけを足して引く
（利用者の `IDs` があれば積）。期間・語・除外語・`WordsSkipIDMatch` はそのまま渡す。参照先が0件なら委譲しない。
ReKyou → MiReKyou の委譲は今までどおり利用者の条件のまま引き、ADR-0107 のメモで1回にまとめる。

ADR-0107 の「実データrepぶんは MiReKyou 側と共有する」はやめた。絞った条件は呼び出し元ごとに参照先が違うので、
共有する同じ条件がもう無い。

## Rejected alternatives

- **ReKyou → MiReKyou の委譲も参照先IDで絞る** — **結果が変わる。** MiReKyou は受け取った条件のまま、さらに実データrepへ
  委譲する。`IDs` を MiReKyou のIDに絞って渡すと、その `IDs` が実データrepへの委譲でも積で掛かり、MiReKyou の参照先
  （実データのID）が全部除外される。「タスク化した記録のリポスト」が語に当たらなくなり、エラーも警告も出ない。
  コードをわざと変えるテストで、実際にこの結果になることを確かめてある。MiReKyou 用の参照先を別の引数で渡す案も、MiReKyou の委譲が
  同じ `FindQuery` を受け取る作りを変えることになるので採らない（MiReKyou は件数が少なく、メモで1回にまとめられている）。

- **委譲を期間で絞る** — 参照先の時刻はリポストの時刻と無関係（今日リポストした2020年の記録）。ADR-0107 の
  「委譲クエリを正規化する」と同じ理由で結果が変わる。

- **委譲をやめ、リポスト側に参照先の本文をコピーして持つ** — ADR-0107 で否決済み（追記専用 DAO では参照先を編集しても
  リポストのバージョンが増えず、コピーが古いまま残る）。

- **実データrepぶんのメモ共有を残す（ADR-0107 のまま）** — 共有するには参照先の和集合で引くことになり、
  ReKyou と MiReKyou のどちらか一方しか語に当たらない検索でも両方の参照先を引く。絞った後の量は参照先の件数ぶんで、
  共有で省ける量より、条件を呼び出し元ごとに分ける単純さのほうが大きい。

## Consequences

- 絞った条件は `IDs` を持つので、参照先が `maxIDsPerFindQuery`（4000）を超えると `Repositories.findKyous` が
  チャンクに分けて引く（[ADR-0105](0105-chunk-find-query-ids.md)）。新しい分割を書く必要は無い。
- プラグインには `IDs` が届く（[ADR-0318](0318-pass-find-query-to-plugins.md)）。それを見ない古いプラグインは全件を返すが、
  gkill 側が `IDs` で絞り直すので結果は変わらない（速くならないだけ）。
- **ReKyou → MiReKyou の委譲に `IDs` を足すと、気づかないうちに結果が欠ける**（上の却下案）。`TestHandleGetKyous_WordFilter_ReKyouTargetingMiReKyou`
  がキャッシュ ON/OFF の両方で止める。
- メモが持つ map は共有なので、ReKyou の和（実データぶん ∪ MiReKyou ぶん）は新しい map に作る。メモの map に書き足すと、
  同じ検索の別の ReKyou rep に別の参照先が混ざる（`TestReKyouTargetResolutionDoesNotMutateMemoizedSet`）。
- 候補行は自分のロックの中で読み、委譲はロックの外で行う（委譲先は別の rep のロックを取る）。

## Evidence

- 開発用の検証環境（実データのコピー、数十 rep・プラグイン十本ほど）で、語のある検索の本検索に占める ReKyou / MiReKyou は
  それぞれ**数秒 → 1秒未満**（遅い rep の上位から消えた）。測り方は処理ごとの時間の行（`find_kyous done`）。
- 同じ環境で、測定用の質問セット（8問・各2回。問数はスクリプト由来）の返す ID 列・`total_count`・`remaining_count` は
  変更の前後で全部一致した（data_types による絞り込み・型別詳細の取り方・git の期間索引の変更と合わせて測った）。

## Related tests

- `src/server/gkill/dao/reps/target_resolution_memo_test.go`
- `src/server/gkill/api/gkill_server_api/gkill_server_api_test.go`
