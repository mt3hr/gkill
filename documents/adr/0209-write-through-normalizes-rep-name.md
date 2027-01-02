# ADR-0209: キャッシュへ書き戻す rep 名はクライアントの値を信用せず書き込み側で正規化する

| | |
|---|---|
| Status | Accepted |
| Date | 2026-08-24 |
| Sources | `7e1f8023` / `.claude/skills/gkill-go-backend/SKILL.md`「`len(XxxReps) == 1` でキャッシュrepを判定してはいけない」節 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/reps/gkill_repositories.go`（`writeRepNameOrEmpty`） |

## Context

gkill の Kyou は2層に書かれる。実体は leaf rep（`XxxRepositorySQLite3Impl`）へ、
検索に使うデータはキャッシュ rep（`XxxRepositoryCachedSQLite3Impl`）へ入る。

この2層で `RepName` の扱いが非対称になっている。

- leaf rep のテーブルに **REP_NAME 列は無い**。読むときに Go 側が
  `kyou.RepName = repName` を設定するので、書き込み時に何が入っていようと結果は常に正しい
- キャッシュ rep は **REP_NAME 列を持ち**、`AddXxxInfo` に渡された `RepName` を
  そのまま INSERT し、SELECT でそのまま返す

`--cache_in_memory`（デフォルト true）では検索がキャッシュ rep しか見ないため、
キャッシュへ書いた値がそのまま利用者の目に触れる。

一方 `RepName` の値は呼び出し側から来る。MCP の追加経路は空文字を送り
（クライアントは書き込み先 rep を知りようがない）、MCP の更新経路は
`/api/get_kmemo` で読んだ現在値をそのままエコーするので **取得元 rep** の名前を送る。
端末ごとに rep を分けている環境では、取得元と書き込み先が食い違う。

この決定が無いと、追加した記録の `rep_name` が空のまま、あるいは別 rep の名前のまま
検索結果に出る。`filterKyousByRepName` は空を残すので記録自体は消えないが、
`query.reps` での絞り込みが働かず、`group_by:"rep_name"` は集計にならない。
更新の場合は「非空だが指定 rep に無い名前」になるので**更新直後だけ一覧から消える**。
いずれも次の `UpdateCache`（デフォルト1分）で直るため、再現しようとすると消えている。

## Decision

`GkillRepositories.WriteThroughXxxCache` の 13 メソッドが、キャッシュ rep へ渡す直前に
`RepName` を書き込み先 rep の実名（`g.WriteXxxRep.GetRepName`）で上書きする。
取得に失敗したときは空文字にする。`WriteThroughIDFKyouCache` だけは例外とする。

## Rejected alternatives

- **呼び出し側（usecase の `Add*` / `Update*`）へ同じ5行をコピーする** — `Update*` 側12ファイルには
  既にこの形があり、`Add*` 側だけが欠けていた。対称にコピーすれば直るが、
  60行の重複コメントが増えるうえ **`api/kftl/` の11箇所と bookmarklet の1箇所は依然として空のまま残る**。
  write-through 呼び出しは非テストだけで54箇所あり、そのすべてが必ず通る1点で直すほうが漏れない
- **MCP 側が正しい rep 名を送る** — クライアントは書き込み先 rep を推測できない
  （サーバの `USE_TO_WRITE` 設定で決まる）。推測を送らせると「実在しない rep 名が
  キャッシュへ入り、記録がエラーを出さずに消える」というより重い不具合に変わる。
  `find_filter.go` の `filterKyousByRepName` に「実在しない rep 名を書き込み側に入れさせるな」
  という明示的な禁止コメントがあるのはこのため
- **`filterKyousByRepName` に例外を足して食い違いを吸収する** — 検索側で辻褄を合わせると、
  今度は「本当に別 rep にある記録」まで結果に含めてしまう。間違っているのは書き込み側なので書き込み側で直す
- **`GetRepName` が失敗したらエラーにする** — キャッシュへの書き戻しは
  「失敗しても次の UpdateCache で直る」補助経路で、ここで追加そのものを失敗させる価値は無い。
  空文字は `filterKyousByRepName` が残すので記録が消えることはない

## Consequences

- **`WriteThroughIDFKyouCache` だけは上書きしてはいけない。** `handle_upload_files.go` が
  `request.TargetRepName` でリクエストごとに書き込み先 rep を選ぶため、
  `g.WriteIDFKyouRep` とは別の rep になりうる。呼び出し側が既に正しい値を入れている。
  doc コメントに理由を書き、スキャンテストの allowlist にも理由つきで載せてある
- `api/kftl/` の11箇所が `""` → 実 rep 名になる。正しい方向だが可視の挙動変化で、
  今日は「rep 絞り込みで外した rep に KFTL 保存しても一覧に出る」、以後は「出ない」。
  更新側は元からこの挙動なので整合する
- **間違ってもエラーが出ない。** 1型でも抜けると、その型だけが「追加直後の1分間だけ rep 絞り込みから漏れる」
  という時限付きの状態になり、他の12型のテストは成功したまま通る
- **キャッシュ OFF では再現しない。** leaf rep が読むときに自分の名前を設定するため、
  この回帰はキャッシュ ON でしか観測できない。テストをデフォルトの OFF だけで実行していると
  「rep_name は常時付与」というアサーションを持ちながら見逃す（実際に見逃していた）

## Evidence

readwrite MCP の点検（実測）:

- 8月の全記録で `group_by:"rep_name"` を実行すると、数十件のほぼすべてが `(unknown)` に集まり、
  rep 名が付いていたのは数件だけ。rep_name が入っていた唯一の Mi は、その点検中に update を通した1件だけ
- `gkill_get_kyous` の結果で kmemo / nlog / kc / lantana / urlog / timeis のすべてが `rep_name: ""`
- 同じ id を update 経由で読み直すと `rep_name: "Mi"` になる（Update 側には正規化があるため）

修正の検証（実測）: `TestHandleGetKyousMCP_IDAndRepNameAlwaysPresent` を
キャッシュ ON/OFF の両方で実行すると、修正前は `cacheInMemory=true` 側だけが
`data_type "kmemo" のrep_nameが空(常時付与のはず)` で失敗し、修正後は両方通る。

## 追記（2026-12-31）

上の「次の `UpdateCache`（デフォルト1分）で直る」「追加直後の1分間だけ」は、監視を有効にした rep のファイルが変わった場合の時間になる。
監視はデフォルトで無効なので、デフォルトの設定では、次に利用者がキャッシュを更新するまで直らない
（[ADR-0202](0202-rebuild-cache-only-on-db-change.md) の同じ日の追記）。不具合の影響は上に書いたより大きいが、決定は変わらない。
`GetRepName` に失敗したときに空文字を入れて続ける判断もそのまま（空文字の行は残るので、記録は消えない）。

## Related tests

- `src/server/gkill/api/gkill_server_api/handle_get_kyous_mcp_test.go`
- `src/server/gkill/api/gkill_server_api/semantic_files_test.go` の `TestFileRecordStaysReadableAfterTransaction`（下の追記）
- `src/server/gkill/usecase/source_conventions_scan_test.go`
- `src/server/gkill/usecase/write_through_cache_test.go`

## 追記（2027-01-02）

`WriteThroughIDFKyouCache` は rep 名を上書きしないが、空の `ContentPath` は補うことにした。`ContentPath` は `json:"-"` で、一時テーブルにも列が無い。
そのためトランザクションで確定したファイルの記録（編集の画面・連鎖削除）は、パスが空のままキャッシュへ入っていた。
キャッシュ ON では、次の `UpdateCache` までその記録が検索から消え、`FindIDFKyou` でファイルの記録をまとめて読む意味検索や共有ページはエラーになる。

- 同じ記録のほかのバージョンをキャッシュ rep から読み、パスを取る。同じファイル名のバージョンを優先し、その中で最も新しいものを使う
- 取れなければ Warn を残して書き込みを続ける（実 DB への確定は済んでいる）
- `usecase/idf_kyou.go` にあった同じ目的の処理は消した。トランザクションを使わない更新でしか働いていなかった（[ADR-0636](0636-cascade-delete-on-the-server.md)）

却下した案:

- **`commit_tx.go` の確定後の処理で補う** — 直るが、トランザクションを使わない更新の補完が別に残り、次に書き込みの経路を足した人がまた忘れる。
  ファイルの記録をキャッシュへ書く経路は3つとも `WriteThroughIDFKyouCache` を通る
- **一時テーブルにパスの列を足す** — 要求にパスが含まれないので、列があっても空のままになる

## 追記（2027-01-02、ファイルのある rep）

空の `ContentPath` は、同じ記録のほかのバージョンからではなく、ファイルのある rep（`TargetRepName`）のフォルダから組み立てるように変えた（`findIDFContentDir`）。
ほかのバージョンから取ると、記録とファイルの rep が違う記録で、`file_url` とパスが別のファイルを指すことがある。
`WriteThroughIDFKyouCache` が `RepName` を上書きしないことは変わらない。トランザクションを使わない更新では、`usecase/idf_kyou.go` が書き込み先 rep の名前を入れてから渡す
（以前は要求の値のままで、編集した記録が rep の絞り込みから次の `UpdateCache` まで漏れていた）。理由は [ADR-0238](0238-separate-record-rep-from-file-rep.md)。

## 追記（2027-01-02、空の `ContentPath`）

`ContentPath` が空の行を、キャッシュ rep の検索が読み飛ばす・エラーにする扱いはやめ、本文の無い記録として名前だけで判定するようにした
（[ADR-0728](0728-never-read-files-outside-the-rep-folder.md)）。補わないと検索から消えることは無くなったが、本文の検索・意味検索・ZIP の中身が
次の `UpdateCache` までそのファイルを読めないので、`WriteThroughIDFKyouCache` で補うことは変わらない。
