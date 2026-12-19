# ADR-0301: プラグインの打ち切りは「待つのをやめる」と「プロセスを強制終了する」を分け、期限はスロットを取ってから計り始める

| | |
|---|---|
| Status | Accepted |
| Date | 2026-08-05 |
| Sources | `d2733c65` / `d577bba7` / `documents/reverse/plugin-system.md`「5. 並行制御」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/reps/plugin_repository_impl.go` |

## Context

`pluginRepositoryImpl.sendRequest` は `ctx.Done()` でプラグインプロセスを `Process.Kill()` していた。そして全HTTPパスが `r.Context()` をそのまま渡していたため、**HTTPクライアントが切断するとそのユーザのプラグインプロセスが終了していた**。

稀な事故ではなく通常操作で日常的に起きていた。フロントは全リクエストに `AbortController` を付けており（`gkill-api-request.ts`）、ダッシュボードは再取得のたびに前の `get_kyous` を abort する（`use-dashboard-page.ts`）。編集ビュー12ファイルも `get_kyou` を abort する。つまり**画面の絞り込みを変えるだけでプラグインが終了していた**。`post_plugin_config` に至っては設定書き込み中に SIGKILL されうる状態だった。

kill していたのには理由があった。リーダー goroutine が `scanner.Scan()` でブロックしていてプロセスを強制終了する以外に解除できず、かつ `resp.ID` と `req.ID` を確認していないため、放置すると**次のリクエストの応答を横取りしてしまう**。つまり kill は「IDの確認が無いこと」を補うためのものだった。

## Decision

トランスポートを作り直し、打ち切りの契機を2つに分ける。

- **呼び出し元のキャンセル** … 待つのをやめるだけ。プロセスには触らない
- **gkill 自身のデッドライン** … 詰まっているので回収する（デフォルト30秒 / `IsAlive` は5秒）

1件ずつの順番の処理は mutex ではなく容量1のチャネル（`callSlot`）で行い、**期限はスロットを取ってから計り始める**。順番待ちの上限は別枠（`maxPluginQueueWait` デフォルト10秒）で、待ちきれなければ `ErrPluginBusy` を返すだけでプロセスには何もしない。

## Rejected alternatives

- **`ctx.Done()` でプロセスを強制終了し続ける（改修前）** — 画面操作でプラグインが終了する。実サーバへの300回の中断リクエストで、旧バイナリはプラグインが6/24/10回再起動した。

- **`r.Context()` をハンドラ側で切り離す（`context.WithoutCancel` 相当）** — 症状は消えるが、本当に詰まったプラグインを回収する手段まで無くなる。「待つのをやめる」と「強制終了する」は別々に要る。

- **タイミングで判定する（先に Done になったほうを見る）** — 呼び出し元が Deadline 付きだと**両者がほぼ同時に Done になり、`select` がどちらを選ぶか決まらない**。判定はタイミングではなく**エラーの種類**で行う。

- **期限を排他ロックの前に計り始める（改修前）** — 行列に並んでいるだけで期限を使い切り、自分の番が来る前に**自分自身を強制終了していた**。MCP から同一プラグインへ並列に送ると必ず起きる（→ ADR-0602）。

- **`bufio.Scanner` を複数の goroutine から使う** — 並行安全ではない。プロセスごとに常駐リーダーを1本持たせ、`Scanner` に触れるのはリーダーだけにする。リクエスト側はバッファ1の `respCh` 経由で受け取る。

## Consequences

`sendRequest` は `resp.ID` を `req.ID` と比較し、不一致なら読み捨てる（IDが空のものは SDK のパースエラー応答なので自分宛てとして扱う）。**この確認が「強制終了しなくてよい」ことの根拠**なので、外すと kill に戻すしかなくなる。

`Close` は `readerDone` を待ってから `cmd.Wait()` する（stdout を読んでいる最中の `Wait` は `os/exec` が禁じている）。待つ間は `respCh` を読み捨てないとリーダーが送信でブロックしたままになる。

SDK・既存プラグイン・ハンドラは無変更で済んだ。SDK は元から全コマンドで `ID: req.ID` を返している。

## Evidence

- 実サーバに300回の中断リクエストを送る A/B: 旧バイナリはプラグインが **6 / 24 / 10 回再起動**、修正版は **0回**。中断後の応答も正しい（ストリームがずれない）

## Related tests

- `src/server/gkill/dao/reps/plugin_repository_impl_test.go`
