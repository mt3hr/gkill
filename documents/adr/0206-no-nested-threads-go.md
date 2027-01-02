# ADR-0206: threads.Go の入れ子は禁止。集約リポジトリには順番に実行する関数を用意する

| | |
|---|---|
| Status | Accepted |
| Date | 2026-08-05 |
| Sources | `530b7ec4` / `7f0d1710` / `c91a3456` / `d577bba7` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/main/common/threads/threads.go` |

## Context

`threads.Go` は `runtime.NumCPU()` 個の**有界セマフォを同期取得**してから goroutine を起動する。スロットを保持したまま子のスロットを待つと、全スロットが「子を待つ親」で埋まった瞬間に**誰も進めなくなる**。

これが実際に起きた。cached 実装のキャッシュビルド中フォールバックが `threads.Go` のスロットを保持したまま、集約の並列 `FindKyous` をネストしていた。実機で**数百件の検索が数十秒間1件も完了しなかった**。

デッドロックなので待っても解けない。しかも `-race` では出ず、CPU も使わないので「サーバが応答しなくなった」ようにしか見えない。

## Decision

`threads.Go` の入れ子を禁止する。集約リポジトリには**順番に実行する関数**（`FindKyousSequential` など）を用意し、既に `threads.Go` の中にいる呼び出し元はそちらを使う。

## Rejected alternatives

- **セマフォの上限を増やす（`NumCPU()` × 2 など）** — ネストの深さは構造で決まるので、上限をいくら上げても「その深さぶん同時に走れば」また埋まる。確率を下げるだけで、しかも下げた結果**再現しにくくなる**ぶん悪い。

- **スロットを一時的に解放してから子を呼ぶ** — 解放してから取り直すまでの間に別の仕事が入るので、プールの意味（同時実行数の上限）が保証できなくなる。取り直しで待つ点も変わらない。

- **セマフォを取らずにただの goroutine で起動する** — プールを置いた理由（repのファンアウトで数百のgoroutineがディスクへ同時にアクセスするのを防ぐ）が消える。

- **デッドロックを検出してタイムアウトで抜ける** — 保険として `inline` フォールバック（閾値30秒）は入れてあるが、これは**主たる対策にしない**。30秒待ってから進むのでは利用者から見て動いていないのと変わらず、しかも「たまに遅い」という症状に変わって、原因を追いにくくなる。

## Consequences

集約リポジトリの `Find` 系には並列に実行する関数と順番に実行する関数が並ぶ。**キャッシュ実装は必ず順番に実行する関数を通す。**

同種の罠がもう1つある: 共有 `RWMutex` の**再帰 RLock**。cached の複合メソッドが外側でロックを取ったまま内側の単体メソッドを呼ぶと、間に Writer が並んだ瞬間に恒久ハングする（`c91a3456`）。「cached 複合メソッドは外側ロックを取らない」「集約 ReKyou は cached `FindKyous` を呼ばない」も同じ理由で守る。

プラグイン rep は `Repositories` のファンアウトと `GetAllRepNames` でスロットを取らない（`goForRep`）。プラグインのロック待ちで検索全体が止まらないようにするため。

## Evidence

- 実機で数百件の検索が**数十秒間1件も完了しない**状態を再現・観測（`d577bba7` の調査。dlv の非対話ダンプでスタックを取り、全スロットが子待ちで埋まっていることを確認した）
- `-race` では検出されない（データ競合ではなく資源の循環待ちなので）

## 追記（2027-01-02）

**rep を閉じる処理（`Close`）も、`threads.Go` を使わない。** リポストとタスク化のキャッシュ rep の `Close` は、共有のロックを取ったまま
集約の `Close` を呼び、集約は `threads.Go` で枠を待っていた。検索は枠を持ってそのロックを待つので、互いに待ち合う。
「再読込」かサーバ設定の「適用」を検索中に押すと、`inline` フォールバックの30秒まで、全部の利用者の検索が止まった。

- 集約の `Close` は全部 `closeAllReps`（`repositories.go`）を通し、先頭から順に閉じる。1つ失敗しても、`ctx` が取り消されていても、残りを閉じる
- 止まるのは2つの集約だけだったが、15個（コード由来）を全部そろえた。「ロックを持って呼ばれるか」を型ごとに判断すると、キャッシュの作りを変えたときに見落とす
- 新しく足した `Close` が枠を使うと、`close_reps_test.go` がソースを調べて失敗させる
- **却下: 共有のロックを放してから下の rep を閉じる** — 閉じた rep を、ロックを待っていた検索が読む。順に閉じれば、そもそも待ち合わない
- **却下: 枠を使わない goroutine で並列に閉じる** — SQLite のハンドルを閉じるのは短く、並列にする効果が小さい

**閉じ終えるまで、同じ利用者の組み立てを待たせる。** `CloseUserRepositories` は `initializingMutex` を `GetRepositories` と同じ順番
（`initializingMutex` → `stateMutex`）で取る。以前は、閉じている途中に届いた要求が DB を組み立て直せた。メモリ上のキャッシュ DB は利用者ごとに
1つを共有するので、閉じる側が、新しく組み立てた側の表を消すおそれがあった。

**1つの rep の中でも、ロックを持ったまま、同じロックを取る自分のメソッドを呼ばない。** タスクの rep の読み取り7か所は、読み取りロックを持ったまま
`GetRepName` で、リポストの rep の2か所は `GetReKyousAllLatest` で、同じロックをもう一度取っていた（どちらもコード由来の件数）。その間に再読込の `Close` が
書き込みロックを待ち始めると、どちらも永久に進まない。`initializingMutex` を持ったまま止まるので、その利用者の API も全部返らなくなる。
`GetRepName` は作った後に変わらない名前を返すだけなので、ロックを取らない。同じ形を足すと、`nested_lock_scan_test.go` がソースを調べて失敗させる
（型をまたぐ呼び出しと、複数の rep で共有するロックは見ない）。

この変更の後も、閉じる前に始まった検索は、途中で DB が閉じるとエラー（ERR000410）になる。記録は消えない。検索し直せば出る。

## Related tests

- `src/server/gkill/dao/reps/close_reps_test.go`
- `src/server/gkill/dao/reps/nested_lock_scan_test.go`
- `src/server/gkill/dao/gkill_dao_manager_close_user_repositories_test.go`（`TestCloseUserRepositoriesDoesNotWaitForPoolSlot`）
- `src/server/gkill/dao/gkill_dao_manager_closed_test.go`（`TestGetRepositoriesWaitsForUserRepositoriesBeingClosed`）
- `src/server/gkill/main/common/threads/threads_test.go`
- `src/server/gkill/dao/reps/mi_re_kyou_cached_nested_pool_test.go`
- `src/server/gkill/dao/reps/git_commit_log_cached_nested_pool_test.go`
- `src/server/gkill/dao/reps/re_kyou_cached_deadlock_test.go`
- `src/server/gkill/dao/reps/idf_generate_cache_nested_pool_test.go`
