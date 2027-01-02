---
name: gkill-go-backend
description: "gkill の Go バックエンド（src/server/gkill/）の禁止事項と取り決め。検索フィルタ（rep名の絞り込み・タグ絞り込みの2経路・FindQuery.IDs のチャンク分割）、キャッシュrepの判定と書き込みの即時反映（ライトスルー）、キャッシュの不要なフルリビルドの防止、リポジトリ4層と doc コメント網羅、意味検索（semantic/・semantic_engine/・api/semantic_search/）、safefetch・共有ファイル認可・型別 GetXxx の最新版取得などの HTTP セキュリティを扱う。src/server/gkill/api/・dao/・usecase/・req_res/・semantic/・semantic_engine/・kyou_cursor/ を編集・追加するとき必読。「検索がエラーを出さずに0件になる」「追加したタグが次のキャッシュ更新まで見えない」「全種類の検索が数分止まる」「タグの個数で検索結果が変わる」を調べるときも必読。"
---

# Go バックエンドで必ず守る条件

対象: `src/server/gkill/api/**` / `src/server/gkill/dao/**` / `src/server/gkill/usecase/**`

**このファイルは全文が、実際に起きた事故の再発防止である。該当作業では飛ばさずに読むこと。**
多くは、守らなくても例外やエラーが出ない種類のもので、その場では問題に気づけない。

### Backend (Go) — `src/server/`

Module: `github.com/mt3hr/gkill/src/server` (Go 1.26.12)

Key packages:

- `gkill/api/` — Shared infrastructure: `embed.go` (`//go:embed` serves Vue SPA at `/`), `version.go`, `gkill_version_data.go`, `find_filter.go`, `find_filter_helpers.go`, `tag_name_matcher.go`, `tag_collection_plan.go`, `find_kyou_context.go`
- `gkill/api/gkill_server_api/` — HTTP API handlers (145 files incl. tests, 1 handler per file). `GkillServerAPI` struct with `serve.go`, `close.go`, route definitions in `gkill_server_api_address.go`. Auth middleware (`auth.go`, `auth_context.go`, `auth_middleware.go`) extracts session→account→device→repositories via `AuthContext`, `authMiddleware`, `authWithReposMiddleware`. Handler registration uses wrapper functions: `wrapNoAuth` (no session), `wrapAuth` (session + account), `wrapAuthRepos` (session + account + device + repositories). Utility files: `filter_local_only.go`, `utils.go`, `web_push.go`. ZIP browsing: `handle_browse_zip_contents.go` (path traversal prevention, Shift_JIS→UTF-8, singleflight dedup).
- `gkill/api/req_res/` — Request/response structs for every endpoint (230 files)
- `gkill/usecase/` — HTTP-independent business logic (20 files). Extracted from handlers to enable reuse without HTTP context. Functions operate on DAO/repository types directly.
- `gkill/dao/` — Data access layer with `GkillDAOManager` managing SQLite3 databases
- `gkill/dao/reps/` — Repository interfaces and implementations for each data type.

**Key dependencies:** gorilla/mux, modernc.org/sqlite (pure Go), spf13/cobra+viper, SherClockHolmes/webpush-go, go-git/go-git, twpayne/go-gpx, nicksnyder/go-i18n/v2, google/uuid

**Doc comments:** `dao/reps/*_repository.go` のインターフェースメソッドは **462/462 documented**、`gkill_server_api` の HandleXxx は **114/114 handlers documented**。どちらも verify_docs が網羅率を自動チェックするので、メソッドやハンドラを追加したら doc コメントも書くこと。共通の仕様の全文は基底 `dao/reps/repository.go` に1回だけ書き、型別ファイルは「Xxx の仕様は Repository.Xxx を参照。」の1行参照＋差分のみにする（457箇所へ複製すると食い違いの原因になるため）。ハンドラは「1行説明 / 空行 / パス・HTTPメソッド・認証区分 / req_res 型」の形式。

**Repository pattern:** SQLite-backed data types have 4 implementation layers: `*_repository.go` (interface) → `*_repository_sqlite3_impl.go` → `*_repository_cached_sqlite3_impl.go` → `*_repository_temp_sqlite3_impl.go`. Exceptions: `git_commit_log` (`_local_dir_impl` + `_cached_sqlite3_impl`), `gps_log` (`_gpx_dir_impl`), and `plugin` (`plugin_repository_impl`) read external sources directly and do not have all 4 layers.

**スキル（`dao/skills`）は rep ではない。** `$GKILL_HOME/skills/<user_id>/<name>/` の SKILL.md と付属ファイルを読み書きする単純なファイルの保存領域で、4層の構成にも `*_repository.go` の命名にも含めない（doc 網羅の対象外）。書き込みは一時ファイル + rename、zip の置き換えは一時ディレクトリへ展開してから入れ替える。**「見つからない」は `fs.ErrNotExist` を包まずに判定用のエラー（`skills.ErrSkillNotFound` 等）で返す** —— 包むと reason が `storage_unavailable` になり 404 に誤った理由が付く。ハンドラは `skill_errors.go` の `skillStoreGkillError` 1つで判定用のエラーをエラーコードへ変換する（[ADR-0634](../../../documents/adr/0634-per-user-skills-for-mcp.md)）。アップロードは zip と md 単体の両方を中身で見分けて受け（`parseUpload`）、**md 単体を既存のスキルへ上げたときは `SKILL.md` だけを差し替えて付属ファイルを残す**（丸ごと置き換えると参考資料がエラーも出ずに消え、履歴が無いので戻せない）。`ParseFrontmatter` は全項目を書かれたまま返す（日付を時刻に直さない）—— MCP の Skills 拡張のクライアントが `SKILL.md` の実物と比べ、違えばスキルを捨てるため（[ADR-0640](../../../documents/adr/0640-serve-skills-over-mcp-skills-extension.md)）。

**SELECT の列順は `rows.Scan` の順に揃える（表の列順に合わせない。temp rep の `GetXxxByTXID` に限らない）。** 表の DDL は `CREATE_USER, CREATE_DEVICE` の順だが Scan は `(CreateDevice, CreateUser)` で受けており、SELECT を表の列順で書くと SQLite はエラーも警告も出さずに**利用者名を端末名として実 rep へ確定**する。Mi の temp rep が 2026-03-05〜2026-09-19 の間そうなっていて、temp rep → `CommitTx` を通る KFTL の `ーみ` だけ `create_device` に利用者IDが入っていた（Web の `add_mi` は temp rep を通らないので正常、同じ送信の kmemo も正常）。保存して読み戻すテスト `cached_and_temp_test.go` の `assertAuditFieldsRoundTrip` が全 temp rep で作成・更新の欄6つを確かめ、`handle_submit_kftl_text_test.go` の `TestHandleSubmitKFTLText_MiAuditFieldsAreNotSwapped` が end-to-end で同じ送信の kmemo と比べる。通知の実 rep とキャッシュ rep（読み取り処理5つずつ）と ReKyou の実 rep とキャッシュ rep（`GetReKyou` / `GetReKyouHistories` / `GetReKyousAllLatest` と、後者を通る `FindReKyou` / `FindKyous`）も同じ形で入れ替わっていて、編集・連鎖削除・MCP の更新/削除/復元が入れ替わった作成欄をそのまま新しいバージョンとして保存しえた（直したあとは、そうして保存されたバージョンは保存された向きのまま読める）。キャッシュの再構築（実 rep から読んでキャッシュへ入れ直す）経路だけは2回の入れ替わりが打ち消し合って正しく見えるので、**片方の層だけ直すと、かえって値が入れ替わる**。`notification_repository_sqlite3_impl_test.go` の `assertNotificationAuditFieldsRoundTripOnAllReads` と `re_kyou_repository_sqlite3_impl_test.go` の `assertReKyouAuditFieldsRoundTripOnAllReads` が実 rep・キャッシュ rep の読み取り処理を、`TestCachedNotification_AuditFieldsRoundTripThroughRebuild` / `TestCachedReKyou_AuditFieldsRoundTripThroughRebuild` が再構築経路を確かめる。**temp rep を足すとき・SELECT を書き直すときは保存して読み戻すテストも同じ形で足すこと。**

**INSERT の列リストと引数の順もそろえる（構築関数でプリペアして別の関数で実行するキャッシュ rep の `AddXxxInfo` も同じ）。** ファイルの記録の temp rep（`idf_kyou_temp_repository_sqlite3_impl.go` の `AddIDFKyouInfo`）は列が `CREATE_USER, CREATE_DEVICE`、引数が `CreateDevice, CreateUser` の順で、連鎖削除（必ず temp rep → `CommitTx` を通る）のたびに削除のバージョンの作成者と作成端末が入れ替わって実 rep へ確定していた（2026-10-19 に修正。読み取り側は正しく、保存して読み戻すテストの無い temp rep だった）。順の食い違いは `sql_column_order_scan_test.go` がソースを go/ast でスキャンして検出し（SELECT で取得する列と Scan、INSERT の列と引数。作成・更新の欄や ID などの決まった名前の位置だけを見る）、振る舞いは `audit_fields_all_layers_test.go` が11型の実 rep・キャッシュ rep（ライトスルー直後と再構築後）・temp rep → `CommitTx` のすべての読み取り処理で作成・更新の欄8つ（時刻を含む）を確かめる。**新しい型・新しい読み取り処理を足したら `audit_fields_all_layers_test.go` の表にも足し、フィクスチャは作成と更新・端末と利用者を全部違う値にする（`setDistinctMetaFields`）** —— 同じ値では入れ替わりが見えない。システムが書くバージョン（通知配信の `notifiedVersion`・ファイルの自動取り込みの `newAutoImportedIDFKyou`）はプロセス名をアプリの欄に入れ、利用者・端末の欄に入れない。

**`FindQuery.IDs` は分割して渡す（SQLのバインド変数には上限がある）:** **新しくIDリストを渡す検索を書くときは `findChunkedByIDs`（`repositories.go`）を通すこと**。Mi / MiReKyou は5つの SELECT の UNIONでバインド変数が `5N+5` になり、SQLite の上限を **N=6553 で超える**。今かかっているのは `Repositories.findKyous` / `MiRepositories.FindMi` / `MiReKyouRepositories.FindMiReKyou` と、`GkillRepositories.FindTags` / `FindTexts` の中で最新版アドレスからIDリストを作っている箇所。上限は `maxIDsPerFindQuery`（4000）。**この失敗は表に出ないので気付きにくい** ―― 失敗しても `GkillError` が設定されず HTTP 200 + `errors: null` + 0件で返る。最後の備えとして `message.EnsureNotEmpty` で `ERR000410` を必ず設定するようにしてある。**「失敗したのに GkillError が空」で return する分岐を新しく作らないこと。** 回帰は `repositories_id_chunk_test.go` / `handle_get_kyous_mcp_test.go` の `TestHandleGetKyousMCP_ManyIDs` / `message/gkill_error_test.go` が検出する。経緯と却下案は [ADR-0105](../../../documents/adr/0105-chunk-find-query-ids.md)。

**rep名の絞り込みは「検索するrep」ではなく「検索結果」でやる:** `find_filter.go` の `selectMatchRepsFromQuery` で **`UnWrap()` の戻り値を `MatchReps` に入れてはいけない**。`UnWrap()` はインメモリキャッシュrep（と `--cache_reps_local` のローカルコピー層）を取り除いて元のディスクrepに戻すので、**キャッシュを丸ごとバイパス**して端末別重複repの数だけディスク上のデータを読み直すことになる。`UnWrap()` を使ってよいのは「そのラッパに選ばれた実repが1つでもあるか」の**事前の絞り込みの判定だけ**（これは省けない）。実際の絞り込みは `findKyous` の `filterKyousByRepName` が `Kyou.RepName` で行う。注意点が5つある: **(1)** 本文ヒット由来の2本目の検索（`matchTextFindByIDQuery`）にも同じ絞り込みが要る、**(2)** 行が全部除外されたIDは**キーごと消す**（空スライスを残すと `kyous[0]` を見る `filterLocationKyous` / `filterMiForMi` / `overrideKyous` が panic する）、**(3)** `Reps == nil` は「未指定」で `len()` で判定すると全件消える、**(4)** **`RepName` が空の行は残す** ―― 追加直後の行は `REP_NAME` が空なので、除外すると**いま追加した記録が次の `UpdateCache` まで一覧から消える**（デフォルトでは自動で実行されないので、待っても戻らない）。**(5)** 書き込み側に**実在しないrep名を入れさせない** ―― 非空のrep名は「実在するが選ばれていないrep」として除外されるので、合成した名前を渡すと記録がエラーも出ずに消える。フィルタ側に `*Temp` の例外を足してはいけない（直すのは常に書き込み側）。**(6)** 同じ約束は `/api/get_kyou` の変更履歴（`Repositories.GetKyouHistoriesByRepName`）にも当てはまる ―― **rep名の指定が無いときは `UnWrap()` しない**。取り除くと数百本の leaf（USB上の元DB・git の全コミットスキャン・プラグインIPC）を取得し直すたびに読み、プラグインのキュー待ち超過で `/api/get_kyou` 全体が ERR000101 になる。取り除いてよいのは rep名で leaf を比べるときだけ（キャッシュrepの `GetRepName()` は集約名を返す）。手前の `GkillRepositories.GetKyouHistoriesByRepName` は最新版アドレス表に載っているIDでプラグインrepを外す（プラグインKyouのIDは表に載らない）。守るテストは `repositories_get_kyou_histories_cache_test.go`、経緯は [ADR-0218](../../../documents/adr/0218-get-kyou-histories-via-cached-reps.md)。`dao/reps` 側にも置いてはいけない（ReKyou/MiReKyou のワード委譲が利用者のクエリをそのまま `FindKyousSequential` へ渡すので、チェックしていないrepに参照先があるリポストが、エラーも出ずに語句検索に当たらなくなる）。**SQL の WHERE へ移すのも不可**（相関サブクエリに足すと最新版の判定を誤る → [ADR-0102](../../../documents/adr/0102-no-rep-name-in-sql.md)）。守るテストは `select_match_reps_cache_test.go` / `find_kyou_rep_name_filter_test.go` / `get_kyous_rep_filter_test.go` / `get_kyous_tx_rep_filter_test.go`（**すべてキャッシュON/OFFの両方**）。実測（十数rep→数百rep・十数秒）と事件の経緯は [ADR-0101](../../../documents/adr/0101-filter-rep-after-cache.md)。

**リポストのワード委譲は参照先 ID に絞って検索する。ReKyou → MiReKyou の委譲だけは絞らない:** ReKyou / MiReKyou はタイトルを持たないので、語があると実データrepへ委譲して「参照先が語に当たったか」を調べる（`target_resolution_memo.go`）。実データrepへの委譲は、利用者の条件のコピーに `IDs` = 候補行の参照先IDだけを足して検索する（`narrowWordQueryToTargetIDs`。利用者の `IDs` があれば共通部分。期間・語・除外語・`WordsSkipIDMatch` はそのまま）。参照先が0件なら委譲しない。以前は利用者の条件のまま実データrep全部（プラグインの stdio 込み）を順番にもう一度読んでいて、リポストが0件でも走っていた。**ReKyou → MiReKyou の委譲に参照先IDを足してはいけない** —— MiReKyou がさらに実データrepへ委譲するときにその `IDs` との共通部分が取られ、MiReKyou の参照先（実データのID）が全部除外されて、「タスク化した記録のリポスト」が**エラーも警告も出ずに**語に当たらなくなる。こちらは利用者の条件のまま、同じ検索の中で1回にまとめるメモ（ADR-0107）を使う。メモの map は共有なので、合わせた結果は新しい map に作る（書き足すと別の ReKyou rep に参照先が混ざる）。候補行は自分のロックの中で読み、委譲はロックの外で行う。守るテスト: `target_resolution_memo_test.go`（呼び出しを数えるスタブで「委譲の条件に参照先IDが載る」「参照先0件なら委譲しない」「MiReKyou への委譲は絞らない」）、`gkill_server_api_test.go` の `TestHandleGetKyous_WordFilter_ReKyouTargetingMiReKyou`（キャッシュON/OFF）。経緯と却下案は [ADR-0115](../../../documents/adr/0115-narrow-repost-word-delegation-to-target-ids.md)。

**付随テキストの ID での再検索は利用者の期間をコピーする。`PeriodOfTime`・ForMi・playing_time はコピーしない:** 語が付随テキスト（Text）に当たると、その ID で本検索をもう一度行う（`findKyous` の `matchTextFindByIDQuery`。除外語の (B) の `excludeQuery` も同じ）。以前は `IDs` と `OnlyLatestData` だけで検索していて、期間の外の記録まで `maxIDsPerFindQuery` 件ずつのチャンクごとに全 rep（プラグインの stdio 込み）を検索し直していた。利用者の `CalendarStartTime` / `CalendarEndTime` をコピーしても結果は変わらない —— SQL の期間判定は秒の切り捨て同士で、あとの Go の判定（`sortAndTrimKyousMap` → `newKyouTimeFilter`）の結果を必ず含む範囲になり、最新版の副問い合わせには期間の条件が付かないので古いバージョンに入れ替わらない。**`PeriodOfTime` はコピーしない**（SQL は SQLite の `'localtime'`、Go は `time.Local` で判定していて、Android でだけ食い違う）。**ForMi・playing_time の条件があるときは期間もコピーしない**（Mi の代表の選び方と期間の判定が本検索と別経路）。コピーするかどうかは `textIDSearchCalendar` の1か所で決める。打刻の検索（`findTimeIs`）の再検索は変えていない。守るテスト: `find_filter_text_id_calendar_test.go`（再検索の条件に期間が載り `PeriodOfTime` は載らない・ForMi ではコピーしない・秒未満の境界と1つの記録が複数の行になる場合でも結果が同じ）、`get_kyous_text_id_calendar_test.go`（キャッシュ ON/OFF）。経緯と却下案は [ADR-0117](../../../documents/adr/0117-narrow-reads-without-changing-results.md)。

**地図条件の GPS は本検索と並行に読む。GPX のパース結果は上限付きの表に持ち、LRU にしない:** `FindKyous` は rep を取った直後に `startGPSLogLoadForMapFilter` で GPS の読み込みを始め（地図条件があり半径が正のときだけ。バッファ付きのチャネルなので、検索が途中で失敗しても goroutine は詰まらない）、`filterLocationKyous` はその結果を受け取る。読む期間（開始だけ・開始と終了・それ以外は全日）は `mapFilterGPSWindow` の1か所で決める。`filterLocationKyous` の中に期間の決め方を書き戻さない（並行に読んだ点と食い違う）。段階ごとの時間を出す行には `gps_wait`（受け取りで待った時間）と `gps_load`（並行して読んだ時間）が出る。GPX フォルダの rep（`gps_log_repository_gpx_dir_impl.go`）は、ファイルのパス → {サイズ, 更新時刻, 点の列} の表を持つ。どちらかが変われば読み直し、`GetAllGPSLogs` で消えていたファイルの分は捨てる。上限 `maxCachedGPXPoints`（点の総数）を超える分は表に載せず、読むたびにパースする。**使っていないものから追い出す方式（LRU）にしない** —— 期間の無い地図条件は全ファイルを順に読むので、上限を超える量があると毎回全部が入れ替わって、1件もキャッシュを使えなくなる。表の列はそのまま返さない（呼び出し側が新しいスライスへ詰め直す）。守るテスト: `find_filter_location_parallel_test.go`（並行に走ることを合図の待ち合わせで確実に見る。順番に走っていれば時間切れで失敗する）、`get_kyous_map_filter_test.go`（地図条件の結果。キャッシュ ON/OFF）、`gps_log_repository_gpx_dir_cache_test.go`。経緯は [ADR-0117](../../../documents/adr/0117-narrow-reads-without-changing-results.md)。

**意味検索（`FindQuery.SemanticText`）は、ほかの条件で残った記録を最後に絞る。検索条件を内部で使い回すところでは必ず外す:** 絞り込みを行う場所は、Web の検索が `find_filter.go` の1か所（Mi の引き直しの後・集約の前）、MCP が `handle_get_kyous_mcp.go`（`create_apps` などの絞り込みを済ませた後）。選び方はどちらも `SearchBySemantic`（`api/kyou_sort.go`）で、近さが下限以上の記録を全部、**1つの記録につき1行**で残す（打刻の開始と終了は同じ文なので、両方残すと同じ内容が並ぶ。[ADR-0127](../../../documents/adr/0127-drop-concept-clusters.md)）（[ADR-0120](../../../documents/adr/0120-semantic-search-threshold-and-visibility.md)）。結果の近さと状態は `semantic_search.WithReport` / `ReportOf` で ctx から読む。守ること:
- **件数を指定した意味検索の結果は、一緒に検索した範囲で決まる**ので、別の範囲で検索し直す処理に条件をコピーすると、エラーも出ずに結果が変わる。外すのは、Mi の代表の選び直し・付随打刻の検索・KFTL の `/end`（近いだけの別の打刻を終わらせる）・未作成の文の収集・プラグインへ渡す条件。新しく `FindQuery` をコピーして検索する処理を足すときも、`ClearResultOptions()` を呼ぶ（検索文・絞り方・並び順をまとめて外す）。有効かどうかは `HasSemanticFilter()` で見る（空文字・空白だけは「条件なし」）
- **`add_tag` と共有（追加・更新）では拒否する。** 下限を越えても関係の無い記録が混ざるので、そこにタグが付く・公開される
- **記録のベクトルをサーバの中で作らない。** 検索のついでに数件だけ、も作らない。重い計算は `generate_semantic_cache` のプロセスで行い、サーバは `/api/get_semantic_pending_texts` で渡して `/api/add_semantic_vectors` で受け取るだけ。`vectors.bin` に書くのはサーバだけ（書き手を2つにしない）
- **画面からのデータ作成は、サーバが子プロセスを起動し、止めるのは報告の返事で頼む。強制終了しない。**（[ADR-0137](../../../documents/adr/0137-start-and-stop-semantic-cache-from-screen.md)）強制終了すると、計算し終えた分が無くなり、GPU を測っている途中だと「その方法は使えない」と記録される
  - 動いているかどうかは `semantic_search/runs.go`（報告が20秒無ければ終わったとみなす）だけで決める。一覧をハンドラやサーバの構造体に移さない（サーバ設定の「適用」で作り直され、動いているものを見失う）
  - 対象の利用者はセッションから決め、要求で受け取らない。画面から始めるものはサーバ全体で同時に1つ
- **ベクトルのキーは文のハッシュ値で、記録の ID ではない。** 付随テキストの編集では付いている先の記録の更新時刻が変わらず、リポストの元の編集でも同じなので、ID と更新時刻で「新しくなったか」を見ると古いままになる。メモリの対応表（`userState.texts`）に付随テキストを載せないのも同じ理由。付随テキストの文のキーは**文そのもの**で覚えて使い回す（`userState.attachedKeys`）。行の ID と更新時刻で覚えると、キャッシュの更新時刻が秒単位なので同じ秒の2回目の編集で古いキーを使う
- 対象の文の取り出し方（`record_texts.go`）を変えると、変わった文だけが未作成に戻る。モデルに渡す文の先頭に付ける言葉や int8 への縮め方を変えるときは、バージョンが同じままだと古いベクトルと混ざるので、ファイルの先頭の目印（`vectorsMagic`）を変える
- モデルが無い・読めないときは、検索を失敗にせず 0 件と警告（MSG000100）。モデルの探し方は `external_tools.LookupSemanticModel` だけ（使うたびに探す）
- **使うかどうかの判定は `semantic_search.IsEnabled`（`enabled.go`）だけ。** 起動オプション `--disable_semantic` → サーバ設定 `disable_semantic` の順に見る。意味検索に触る処理を足すときは、モデルやファイルを読む前に必ず通す。使わない設定は `model_unavailable` と分けて `disabled`（Web は MSG000101、作成用 API は ERR000476）で返し、データは消さない（[ADR-0122](../../../documents/adr/0122-semantic-search-can-be-turned-off.md)）
- **関わりのある記録（`related.go`）は、渡された記録だけから作る。** 非表示のタグで隠した記録が、件数や例から分かってしまう。根拠（意味・時間・場所・タグ・参照）は欄を分けて返し、1つの点数にまとめない（[ADR-0127](../../../documents/adr/0127-drop-concept-clusters.md)）
- **文のモデルと画像のモデルの近さを、足したり比べたりしない。** 目盛りが違う。2つ以上の対象を一緒に並べるときは対象の中の順位から作る（RRF）。下限も別に持つ（[ADR-0123](../../../documents/adr/0123-image-search-with-a-second-model.md)）
- **似た記録（`SimilarKyouID`）の起点は、検索条件を使わずに ID だけで探す**（`kyou_sort.go` の `findSimilarOrigin`）。探す範囲は、その利用者の保管場所だけ。結果の条件で起点まで絞ると「今年の記録から10年前を探す」ができない。無い・消した・ほかの利用者の記録は、どれも同じ「見つからない」で返し、区別を伝えない。比べるのは作成済みのベクトルだけで、モデルを読み込まない。守るテスト: `gkill_server_api/semantic_similar_test.go`（[ADR-0126](../../../documents/adr/0126-similar-records-are-a-search-condition.md)）
- **プラグインの本文は、どのプラグインでも同じ決まりで扱い、文は `text`、`data:` で埋め込まれた画像は `image` に入れる。** 画面で HTML として表示する記録（`find.IsBuiltinKyouDataType` が false）の、開いたときに見えている文字だけを使う。プラグイン名や class 名で処理を分けない。検索のときはプラグインと通信しない。画像は閉じた `<details>` の中も使い、`https://` などの画像は取りに行かない（[ADR-0135](../../../documents/adr/0135-search-images-embedded-in-plugin-contents.md)）。一覧を1つでも取れなかったら（`readPluginRecords` の `isComplete`）、`plugin_contents.bin` から何も消さない —— 応答しないだけの記録を「無くなった」と扱うと、全部受け取り直しになる。添付の写真は、作る側が `/plugin_attachments/` から1枚ずつ受け取って縮小する。**受け取れない理由を `AttachmentLoader` のエラーで分ける** —— 全部を「後で試す」にすると、読めない写真が1枚ある記録の文がいつまでも探せず、全部を「写真を外す」にすると、混んでいただけの写真が二度と入らない（[ADR-0329](../../../documents/adr/0329-plugin-attachments-use-idf-thumbnails.md)）。取り出し方を変えたら `PluginExtractorVersion` を上げる（[ADR-0133](../../../documents/adr/0133-search-plugin-contents-as-displayed.md)）
- **ファイルの場所（絶対パス）は、`isTrustedLocalRequest` の要求にだけ返す。** 中身を開くのは `generate_semantic_cache` の側で、サーバは開かない（[ADR-0125](../../../documents/adr/0125-search-inside-files.md)）
- **意味検索の利用者ごとのロック（`userState.mu`）を持ったまま、ファイルの `Stat`・DB の読み込み・全部の記録との比較をしない**（その利用者の検索が全部待つ）。ロックの外でベクトルを読むときは `vectorStore.snapshot()`。対応表を共有したまま読むと、書き込みと重なった瞬間にサーバごと終了する（`recover` で防げない）
- 守るテスト: `gkill_server_api/semantic_search_test.go`・`semantic_files_test.go`・`semantic_plugin_test.go`・`semantic_cache_run_test.go`・`semantic_search/runs_test.go`・`vector_store_test.go`・`select_matches_test.go`・`semantic/model_test.go`（PyTorch の出力と一致すること）。経緯は [ADR-0118](../../../documents/adr/0118-semantic-search-runs-in-process.md)

**条件の組み合わせ（`And` / `Or`）は、1条件ずつ順番に検索して合わせる**（`find_filter_combination.go`。[ADR-0134](../../../documents/adr/0134-combine-find-queries-with-and-or.md)）。守ること:
- **条件どうしを並列に検索しない**（1つの検索が中で並列に動くので、入れ子になって止まる。ADR-0206）
- 組み合わせの無い検索の処理（`findOneCondition`）を直せば、組み合わせにも効く。合わせる側に、同じ絞り込みを書かない
- `Not` の条件は、ほかの条件が済んでから、残った記録から除く（`exclude`）。先に検索すると、全部の記録を読む。除く側の意味検索は、件数の指定が範囲で変わるので ID で狭めない
- 打刻は行（開始・終了）ごと、ほかは記録ごとに合わせる。近さは条件ごとの高いほうで、近さの無い記録（`noSemanticScore`）は必ず後ろ
- **共有に付ける打刻は組み合わせを残したまま探し、本体は見つけた ID だけで引き（`FindTimeIs` はタグを見ない）、一覧の記録と時刻が重なるものだけを渡す。期間の前から続く打刻は `NewPlayingTimeIsFilter` で選ぶ（[ADR-0727](../../../documents/adr/0727-attached-timeis-only-what-the-page-shows.md)）。位置情報は必ず `NewPositionFilter` を通す。** 外側の期間だけを見ると「全期間」になり、共有した相手に条件の外のものまで渡る。HTML 出力に残す名前も、中の条件から集める（`exportNamesInCombination`）。列の条件は、使っていない検索語を空にしてから埋め込む（`removeExportUnusedKeywords`。画面はチェックを外しても文字を持ち続ける。[ADR-0422](../../../documents/adr/0422-exported-html-keeps-only-what-was-chosen.md)）。共有の条件を保存する入口は `ReleaseAllSelectedInNot` を通す（通さないと、後からタグや rep が増えたときに、Not で除いた位置が渡り始める）
- rep とプラグインへ渡す条件には `And` / `Or` を残さない
- 守るテスト: `get_kyous_combination_test.go`・`semantic_search/combine_test.go`・`export_config_struct_test.go`

**重い検索の順番待ちは `GetKyous` の外側だけに置く:** 画面から同時に届いた重い検索は、利用者ごとに、届いた順に1本ずつ実行する（`usecase/kyou_search_queue.go`、`findKyousInTurn`）。守ること:
- **`FindFilter.FindKyous` の中で待たない・検索の処理から `GetKyous` を呼ばない。** MCP・共有・HTML 出力・メモ帳の打刻の終了まで待たせる。検索の途中で重い検索をもう一度呼ぶと、順番を持ったまま自分の順番を待つ
- 1本がほかを待たせるのは `maxKyouSearchTurn`（1秒）まで、1本が待つのは合計で `maxKyouSearchWait`（2秒）まで。**外さない・長くしない** —— 全部の期間の検索や、応答しないプラグインを待つ検索が先に届くと、ほかの列が進まない
- `--cache_in_memory=false` では待たせない（元の DB のファイルは、同時に読んでも待ち合わない）
- 次へ渡すのは1回だけ（`sync.OnceFunc`）。上限が過ぎたときと終わったときの2回渡すと、次の検索の順番まで空く。終わった後に呼ぶ関数は `defer` で呼ぶ（panic しても次へ渡す）
- 軽い検索の見分け方（`needsKyouSearchTurn`）は速さにしか関わらない。結果を変える判定に使わない
- 守るテスト: `usecase/kyou_search_queue_test.go`・`gkill_server_api/get_kyous_in_turn_test.go`。理由・効果・却下案は [ADR-0139](../../../documents/adr/0139-run-heavy-searches-in-turn.md)

**タグ絞り込みの取得は2経路。切り替えは「タグ名の個数」で決める:** `find_filter.go` の `collectTagsForFilter` が `MatchTags`（クエリのタグ名に一致するタグ）・`RelatedTagIDs`（タグが1つでも付いているIDの集合）・`AllHideTagsWhenUnchecked`（強制非表示タグ）の3つを作る。切り替えの境目の数は `maxTagNamesForSQLFilter`（32。**クエリのタグ名と非表示タグ名の合計**で見る）。**「タグ無し」仮想タグ（`NoTags`）を使う検索では、名前の個数によらずGo側で比べる**（`RelatedTagIDs` のために結局は全タグを取るので、そこから名前を取り出す手間は増えない）。比較は**完全一致・大小無視**で、`filterTagsKyous` のAND分岐と同じ判定（SQLは TAG 列だけでなく ID 列とも比べていたので、そこもコピーしてある）。Go 側の比較は `tagNameMatcher`（`tag_name_matcher.go`）の map 引きで、結果は `strings.EqualFold` と同じ。キーを `strings.ToLower` に替えない（食い違う文字があり、当たるタグがエラーも出ずに変わる。`tag_name_matcher_test.go` が全部の文字で確かめる）。**2経路が同じ結果を出すことをテストで確かめている**（`find_filter_test.go`）—— ずれるとタグの個数によって検索結果が変わり、しかもエラーが出ない。`RelatedTagIDs` を読むのは `NoTags` 分岐しか無いので、`NoTags` を使わない検索では作らない（実行し忘れると**全件が「タグなし」扱い**になりタグの付いた記録まで返る。回帰は `get_kyous_tag_filter_test.go` と `get_kyous_regressions_test.go` の `TestHandleGetKyous_TimeIsTagsFilterWorksWithoutKyouTagFilter`）。強制非表示タグも2つの経路の一致を `TestHandleGetKyous_HideTagsBothPaths` が確かめる。実測表（2万タグでの交差点）と却下案は [ADR-0103](../../../documents/adr/0103-tag-filter-threshold-32.md)、実測表そのものは `dao/reps/tag_find_bench_test.go`。キャッシュのタグ表には SQL と同じ式の索引 `LOWER(TAG)`・`LOWER(ID)` があり（`tag_lower_index_test.go` が実行計画を確かめる）、**SQL の式を変えるときは索引の式も同じにする**（ずれるとエラーも出ずに全行の走査に戻る）。SQL 側（ASCII だけの小文字化）と Go 側（`strings.EqualFold`）は全角の英字などの大小違いで結果が違うので、**境目の 32 を動かす前に2経路の比べ方をそろえる**（ADR-0103 の追記）。

**タグをいつ読むかは `planTagCollection` だけで決める:** 全部のタグを読む検索（「タグなし」を含む・33個以上の名前）のうち、打刻の条件が無く、全部のタグの rep が付け先から引けるものは、本検索の**後**に、残った記録に付いたタグだけを読む（`tag_collection_plan.go`、`TagRepositories.FindLatestTagRefsOfTargets`）。残った記録の数の4倍がタグの行数を超えたら全部読む。守ること: **(1)** 本検索の前に読むか後に読むかの条件を、ほかの場所に書かない（食い違うとどちらも読まず、エラーも出ないままタグの付いた記録が「タグなし」に見える）、**(2)** 後に読んだときの `RelatedTagIDs` / `MatchTags` / `AllHideTagsWhenUnchecked` には残った記録のタグしか入っていないので、ほかの記録のタグを使う処理を足さない、**(3)** ほかの rep で見つかったタグは ID で聞き直す（省くと、プラグインのタグの付け先を gkill で変えたとき、変える前の記録に付いたままに見える）、**(4)** `latestTagRefsInSQL` が同じ秒の2つのバージョンから選ぶ行は、`findLatestTagRefs` の並びで先に来るほうと同じにする。逆に、名前で絞ってタグを先に読み終えた検索（「タグなし」・語・期間・時間帯の条件が無く、mi でないもの）では、本検索の `IDs` をタグの付け先だけに狭める（`narrowMainQuery`）。**付け先が無いときに nil を渡さない**（「指定なし」になり全部の記録を探す）、狭めるのはコピーした条件だけで `ParsedFindQuery` は書き換えない、狭めたことは `FindQuery.IsIDsNarrowedByTags` で rep に伝える（git を直接読む rep は `IDs` が1件だと、ブランチからたどれないコミットも返す）。守るテスト: `get_kyous_tags_of_remaining_kyous_test.go`（1件ずつ選んだ結果と比べる）・`tag_collection_plan_test.go`・`tag_ref_by_target_test.go`。理由と却下案は [ADR-0138](../../../documents/adr/0138-narrow-tags-and-main-search-by-each-other.md)。

**キャッシュのフルリビルドは「実DBが変わったときだけ」:** cached rep の `UpdateCache` は元の DB を全件読んで表と比べるので、変わっていない rep まで更新すると時間がかかり、全行を入れ直す回は共有の書き込みロックを持ったまま全種類の検索が止まる。不要な再構築を防ぐのは `dbFileChangeDetector`（mtime + サイズ）で、基準を進めるのは**再構築成功後の `CommitCacheRebuild` だけ**（失敗した回の変更を見落とさないため）。`--cache_reps_local=true` のときに挟まる `*_local_cached.go` も同じ約束を守ること ―― **「コピーが要るか」の判定は必ず `os.Remove` より前に置く**。消してから `os.Stat` すると常に「要コピー」になり、`LastUpdateCacheChanged()` が常に true を返して再構築を防ぐ仕組みが丸ごと働かなくなる。共通ヘルパは `local_rep_cache_copy.go`、回帰検出は `local_rep_cache_granular_test.go`。ReKyou / MiReKyou も同じ変更検知を使い、1回の `UpdateCache` で更新するのは1度だけ（[ADR-0236](../../../documents/adr/0236-reposts-use-the-same-change-detection.md)）。**この2つの再構築で入れるのは下層のデータそのまま（`GetReKyousAllLatest` / `GetMiReKyousAllLatest`。削除のバージョンも含む全バージョン）** で、削除の除外とターゲット解決は読み出し側が都度行う。**ほかの rep の状態で変わる値（ターゲット解決の結果など）を、この2つのキャッシュに入れてはいけない**（ターゲットだけが変わった回に、エラーも出ずに古いまま残る）。ReKyou は下層の `FindReKyou` で入れ直していて削除の情報をバージョンごと捨て、再構築のたびに削除したリポストが削除前のバージョンに戻って見えていた（`re_kyou_granular_cache_test.go` の `TestGkillRepositories_UpdateCacheKeepsDeletedReKyouVersions`）。実測（phase1 が1秒未満→数分）と却下案は [ADR-0202](../../../documents/adr/0202-rebuild-cache-only-on-db-change.md)。

**キャッシュ表の更新は `cacheTable.update`（`cache_table.go`）だけで書く。`UpdateCache` に DELETE や INSERT を書き戻さない:** 表の今の中身と元の DB の行を全部の列のハッシュ値で比べ、違う行だけを書く（git のコミットログを除く13種類で共通）。書いた後の中身が全行の入れ直しと同じだと言い切れないとき（空の表・違う行が多い・途中で保存があった・同じ ID と更新時刻の行が2つ以上あって並びが違いうる・行数が合わない）は、全行を入れ直す。守ること: **(1)** キャッシュ表に列を足したら `columns` と `argsOf` の両方に足す（足し忘れた列は更新で書かれない。NOT NULL なら更新が毎回失敗し、そうでなければ、エラーも出ずにその列が空になる）、**(2)** `afterCommit` で `countCacheRebuild` と `CommitCacheRebuild` を必ず呼ぶ（違う行が0件の回も呼ばれる）。ワード検索の索引は `isRowsRemoved` が true のときだけ `invalidate` する、**(3)** 複数の rep から読んだ行は `collectFromReps` で rep の並び順にまとめる（読み終わった順にすると、2つの DB に同じ ID・同じ更新時刻の行があるとき、残る行が毎回変わる）、**(4)** 型を足したら `write_through_during_rebuild_test.go` の `rebuildCases` にも足す。理由と却下案は [ADR-0237](../../../documents/adr/0237-write-only-different-rows-to-cache.md)。

**作り直しの途中で足された行は覚えておき、入れ直しに足す:** cached rep の `UpdateCache` は「元の DB を全件読む（ロックの外）→ 表と比べる → ロックを取って違う行（か全行）を書く」の順なので、読み終わってから書くまでに `AddXxxInfo` が足した行は、そのままだと消える（エラーは出ず、次の更新まで一覧に出ない。削除のバージョンなら消した記録が戻って見える）。キャッシュ rep を足す・直すときは `writeThroughDuringRebuild`（`write_through_during_rebuild.go`）の3つの呼び出しを必ずそろえる: 元の DB を読む**前**に `defer x.duringRebuild.begin()()`、`cacheTable.update` へ渡す行を `withAdded` に通す、`AddXxxInfo` の INSERT が成功した直後に `add`（足された行があると、違う行だけを書くのをやめて、ロックの中で足してから全行を入れ直す）。**ロックを先に取って読む形に変えない**（元の DB を読むあいだ全種類の検索が止まる。IDF は件数が多いので、`withAdded` ではなく `withUnreadAdded` で1つの rep ずつ読みながら比べ、全行を入れ直す回だけロックの中で読み直して、そこに無い行を足す。元の DB のローカルコピーを読む rep では、読み直しても途中で上げたファイルが入っていない）。守るテスト: `write_through_during_rebuild_test.go`。却下案は [ADR-0203](../../../documents/adr/0203-write-through-cache-not-reps-count.md) の追記。

**全部のタグを読む処理は要る列だけを読み、記録に付ける打刻は期間に重なるものだけを読む:** 「タグなし」を含む検索・33個以上の名前での検索は `reps.FindLatestTagRefs`（5列の `TagRef`。`tag_ref.go`）で、MCP の記録取得と関連する記録に付ける打刻は `TimeIsRepositories.FindLatestTimeIsOverlapping`（`time_is_overlap.go`）で読む。どちらもキャッシュ rep だけが任意インタフェースで SQL を減らし、ほかの rep は今までの関数で読む。返す結果は以前の読み方と同じで、守ること: **(1)** タグの SQL は WHERE も `ORDER BY` も `FindTags` と同じにする（更新時刻は秒までなので、同じ秒の2つのバージョンは先に来たほうが残る。並びが変わると名前が変わる）、**(2)** 打刻は、絞って読んだ rep が返さなかった ID を ID で聞き直す（省くと、プラグインの打刻を gkill 側で期間の外へ動かしたとき、編集前の打刻が記録に付く）、**(3)** 期間は返す記録の時刻の最小と最大で決める（並び順は `sort_type` で変わるので、先頭と末尾では決めない）、**(4)** 削除済みは両方とも返るので、最新版を決めた後に使う側で除外する、**(5)** 検索条件の「状況」（`findTimeIs`）へは期間を渡さず、最新版を決めた後に `TimeIs.Overlaps` で期間に重ならない打刻を外す（`FindTimeIs` の期間は始まりか終わりが入るものだけを返すので、渡すと期間の前から後まで続く打刻が抜け、「状況 X ではない」で除いたはずの記録と位置が共有の相手に渡る）。守るテスト: `tag_ref_test.go` / `time_is_overlap_test.go`（以前の読み方と結果を比べる）、`find_filter_tag_ref_test.go`、`find_filter_timeis_test.go`、`attached_timeis_overlap_test.go`。理由と却下案は [ADR-0131](../../../documents/adr/0131-read-only-needed-tag-columns-and-timeis-range.md)。

**Git コミットログのキャッシュは、構築済みなら、見つからない ID で元のリポジトリを探しに行かない:** `git_commit_log_repository_cached_sqlite3_impl.go` の `GetGitCommitLog` / `GetKyou` / `GetKyouHistories` は、SQL で 0 件のとき `shouldFallbackOnMiss`（`UpdateCache` が1回も最後まで終わっていない、またはバックグラウンド構築が失敗した後）が true のときだけ下層の集約へ順番にフォールバックする。**構築済みの 0 件は「native の rep に無い」の答えそのもの**で、集約 `GitCommitLogReps` の隣のプラグインアダプタが持っていれば集約側で見つける。2026-09-16 まで無条件に探しに行っていて、`provides: ["git_commit_log"]` の archived プラグインが載せた数千件のコミット行を rykv が行ごとに `/api/get_git_commit_log` で取得するたびに、下層の `gitCommitLogRepositoryLocalImpl` が `Log(From: hash)` の失敗を `Log(All: true)` の**全履歴スキャン**で切り分け（十数リポジトリ×数千コミット）、1 行約 1 秒×多コアでサーバ全体の CPU を使い切った（`get_tags_by_id` すら数秒）。元のリポジトリの実装側は `hasCommit`（`CommitObject` で packfile の索引を調べる。`ErrObjectNotFound` のときだけ nil 即返し、他の失敗は従来の `Log` 経路）で、アドレス表に無い ID を全 leaf へ配る `GkillRepositories.GetKyou` でも git の leaf は数 ms で外れる。**フォールバックを丸ごと消してはいけない**（初回のバックグラウンド構築中と失敗後は表が空か部分的。`TestGitCommitLogCachedBuildingFallbackReturnsUnderlyingData` が確かめる）し、**行数で「構築済み」を判定してもいけない**（ディスク上の DB は前回の実行時の内容で行数がある）。守るテストは `git_commit_log_cached_miss_test.go` と `git_commit_log_repository_local_dir_impl_test.go` の `TestGitCommitLogLocalDirMissingHashReturnsNil`。実測と却下案は [ADR-0221](../../../documents/adr/0221-git-cache-miss-does-not-fall-back-to-raw-walk.md)。**リポストタスク（MiReKyou）の履歴も同じ考え方**で、キャッシュ表に無い ID は下層へ聞かずに0件を返す（`isKnownToBeAbsent`）。元の DB ファイルが、キャッシュ表へ最後に取り込んだときから変わっていれば下層へ聞く（`isFileChangedSinceCacheRebuild`）。取り込んだ ID は rep ごとにメモリに持ち、**キャッシュ表に ID があるかでは決めない**（表は利用者ごとに1つで、端末名の違う rep が入れ替える）。ファイルの確認を省くと、保存した記録や同期で届いた記録の詳細が、エラーも出ずに開けなくなる。**この確認に `dbFileChangeDetector.refresh` を使わない** —— 次の `commit` が、取り込んでいない変更まで取り込み済みにする（`mi_re_kyou_absent_id_test.go`。[ADR-0218](../../../documents/adr/0218-get-kyou-histories-via-cached-reps.md) の追記）。

**最新版アドレス表の読み直しは書き込みの世代で省く:** 検索のたびの `RefreshLatestDataRepositoryAddresses` は、表への書き込みの世代（`latest_data_address_generation.go`）が前回と同じならロックも SQL も実行しない。世代を進めるのは `NewGkillRepositories` が包んだ DAO だけなので、**表へ書くときは必ず `GkillRepositories.LatestDataRepositoryAddressDAO` を通す**（DAO を別に作って書くと世代が進まない）。世代を数えるのはメモリ上のキャッシュ DB のときだけで、ファイルの DB（`--cache_in_memory=false`）は別のプロセスが書きうるので毎回読み直す。守るテストは `latest_data_address_generation_test.go`、理由は [ADR-0229](../../../documents/adr/0229-latest-data-address-refresh-skips-by-write-generation.md)。

**`UpdateCache` が最新版アドレスを集めるのは、中身が変わった rep だけ:** 前に集めて表へ書き終えたときから変わったかを、rep が持つ数（`latestDataAddressVersioner`）で判断する（`latest_data_address_collection.go`）。守ること: **(1)** キャッシュ rep の種類を足すときは `cacheRebuildCounter` を埋め込み、入れ直しのトランザクションが成功した**直後**に `countCacheRebuild` を呼ぶ（呼び忘れると、起動の後に増えた記録のアドレスが、エラーも出ずに表へ入らない）、**(2)** 集め終えたと記録するのは表への書き込みが成功した後だけ（失敗した回のぶんは次の回に集め直す）、**(3)** 最新版アドレス表の行を消す処理を足すときは `latestDataAddressCollection` も空に戻す、**(4)** メモリの最新版アドレスを表より先に更新する処理を足すときは `SetLatestDataRepositoryAddress` を通す（通さないと、表への書き込みだけが失敗したとき、`--cache_in_memory=false` では何度更新しても表に入らない）。数を持たない rep（キャッシュを使わない rep・プラグイン）からは毎回集める。守るテスト: `latest_data_address_collection_test.go`（毎回全部を集めたときと比べる）。理由と却下案は [ADR-0235](../../../documents/adr/0235-collect-latest-data-addresses-only-from-changed-reps.md)。

**検索の行の読み出しと後処理で、作って捨てるメモリを減らす:** キャッシュ rep の件数の多い検索（`Find*` と全件を引く4関数）の行ループは、読んだ直後に作成・更新の欄6つと rep 名を `rowStringInterner.internAuditFields` に通す（`row_string_interner.go`）。**新しく件数の多い検索を足したら同じ1行を入れる**（入れ忘れても結果は変わらないので、`row_string_interner_test.go` がソースで確かめる）。1件だけ引く Get 系・履歴には入れない。効果は検索結果を持っているあいだのメモリで、allocs/op・B/op には出ない（ベンチの `retained-B` で見る）。`sortAndTrimKyousMap`・`replaceLatestKyouInfos` は入力の `MatchKyousCurrent` をその場で書き換える（残さないキーは delete）。**`MatchKyousCurrent` を後で別の目的に使い回す処理を足すならコピーを取る**。後処理のベンチは入力を回ごとに `maps.Clone` して渡す（並列ベンチで同じ map を書き換えるとプロセスが止まる）。理由と数値は [ADR-0230](../../../documents/adr/0230-cut-search-memory-by-interning-and-in-place-maps.md)。

**ワード検索の索引（FTS5）は候補を足す条件だけで、元の WHERE を変えない:** キャッシュ rep 8種類（kmemo・urlog・nlog・timeis・kc・mi・text・notification）の検索は、`GenerateFindSQLCommon` の直後に `wordFTS.whereWithCandidates` を通し、`AND (rowid IN (索引の一致) OR rowid > 索引済みの上限)` を足す（`word_search_fts.go`）。LIKE・除外語・ID の前方一致・最新版の判定はそのまま残るので、候補が多めでも結果は変わらない。守ること:
- **索引はキャッシュ表の rowid で結ぶので、キャッシュ表の行を消す・入れ直す関数は、書き込みロックを持ったまま `wordFTS.invalidate()` を呼ぶ**（`UpdateCache` はコミットの直後の `afterCommit`。行を消さなかった回は、前からある行の rowid が変わらないので呼ばない）。呼ばないと rowid が使い回されて行を取りこぼす。**キャッシュ表を VACUUM しない・UPDATE で rowid を変えない**。行を足すだけの書き込み（`Add*Info`）は何もしなくてよい（新しい行は必ず上限より大きい rowid になる）
- **新しい検索関数で `GenerateFindSQLCommon` を呼んだら、直後に同じ1行を足す**。対象列は `wordSearchFTSSource` が返す列と同じにする（違うと索引を使わない）。3つは `word_search_fts_test.go` がソースを読んで確かめる
- 使わない（今の LIKE だけにする）のは、索引を作り終えていない・作り直し中・索引の DB が使えない・待ちが 200ms を超えた・使える語が無い（3文字未満・NUL 文字を含む・7文字以上で ID の前方一致に当たりうる）・OR に使えない語がある・一致が多すぎる（索引済みの行の4分の1かつ1000件を超える）とき。git のキャッシュは対象外（rep ごとの永続ファイルで、ID ごとに消して入れ直す作りのため）
- 7文字以上の語は、索引に入れた行の ID に無い文字を含むとき（日本語の語など。ID では一致しないと分かる）だけ索引で絞る。ID の文字の集まりと索引済みの上限は、**1回だけ読んだ同じ state から使う**（別々に読むと、後から索引に入った行が ID で一致するのに結果から消える）
- 置き場所はサーバ設定 `is_fts_cache_in_memory`（デフォルト true。最初に読んだ値だけを使う）。false ならキャッシュの保存先の `word_search_fts/<利用者>/<種類>.db` で、起動のたびに作り直す（壊れていたら消して作る）。`--cache_in_memory=false` ではキャッシュ rep が無いので使わない
- 索引の作り直しはキャッシュの読み取りロックを取るので、`GkillRepositories.Close` は rep を閉じる前に索引を止める
- 索引を空から作り終えると info のログに `word search index built` が出る（効いているかはこれで見る。作れなければ warn）
理由・効果・却下案は [ADR-0231](../../../documents/adr/0231-word-search-fts5-candidates-by-rowid.md)。

**最新版アドレス表へ書く rep 名は「行ごとの実rep名」。集約名を書いてはいけない:** キャッシュrepの `GetLatestDataRepositoryAddress` は `LATEST_DATA_REPOSITORY_NAME` に **`REP_NAME` 列の値を入れる**（`? AS ...` に `GetRepName()` をバインドしない）。キャッシュrepが包んでいるのは集約なので `GetRepName()` は `"KmemoReps"` / `"IDFKyouReps"` のような**どのrepにも一致しない固定文字列**を返す。`GkillRepositories.GetKyou` はこの名前を `Reps.UnWrap()` が返す leaf rep の実名と比べて問い合わせ先を1repへ絞るので、集約名を入れると比較が永遠に外れ、**エラーも出ず `(nil, nil)`** が返る。2026-08-24 に `usecase/tag.go` / `usecase/text.go` の実在検査でこの問題が起き、**実在する記録へのタグ/テキスト追加がどれも `ERR000092` で失敗**した。**`?` を1つ減らしたら `QueryContext` の引数も一緒に減らす**（残すとバインドがずれて気づかないうちに0件。2026-08-02 の `notification_repository_cached_sqlite3_impl.go` と同じ種類の不具合）。**MiReKyou だけは例外** —— `UnWrap()` が自分自身を返すので両辺が同じ `GetRepName()` を使っていて一致しており、`REP_NAME` へ変えるとかえって失敗する。失敗するのは条件つきで、APIの書き込み経路はアドレス表へ leaf 名を直接書くため**同じプロセスで追加した直後の記録には付けられる** —— 失敗するのは UpdateCache が索引した後（スキャン由来の全記録と再起動後の全記録）。キャッシュOFFでは再現しない。守るテストは `dao/reps/gkill_repositories_get_kyou_test.go` と `dao/reps/latest_data_address_rep_name_scan_test.go`（ソーススキャン）。経緯と実測は [ADR-0210](../../../documents/adr/0210-latest-data-address-uses-row-rep-name.md)。

**`GkillDAOManager.Close` を始めたら、利用者の DB を開き直さない（`ErrGkillDAOManagerClosed`）。** サーバ設定の「適用」は Close が終わってから要求を止めるので、閉じている途中にも要求が届く。そこで DB を組み立てると、誰にも閉じられずに残り、通知の定期更新が nil になった設定 DAO を参照して、サーバごと異常終了する（別の goroutine なので `recoverMiddleware` では止められない）。守ること:
- **利用者ごとの DB や goroutine を作ってマップに登録する処理を足すときは、作る前に `beginBuild` を呼び、登録か後始末が終わってから、返ってきた関数を呼ぶ。** Close は、途中のものに `buildCtx` で中止を伝え、終わるのを待ってから閉じる（最長 `maxBuildWaitOnClose`）。待たないと、後から終わった組み立ての後始末が、起動し直したサーバの使っているキャッシュの表を消す（メモリ上のキャッシュ DB は、利用者の ID で名前が決まり、プロセスの中で共有される）
- 組み立ての中に時間のかかる処理を足すときは `buildCtx` を渡す。**ただし rep を1本ずつ開く処理には渡さない**（中止のエラーが「読めない rep」として切り離される）
- 配信を始めた通知は、Close が待たない。配信の途中で `GkillDAOManager.ConfigDAOs` から DAO を取り出さない（nil になっている。`notificator` を作るときに取り出しておく）
- **利用者の DB を使い続けるもの（通知の定期更新など）は、`CloseUserRepositories` で一緒に閉じ、次の `GetRepositories` で作り直す。** 残すと、再読込の後も閉じた DB を使い、通知が送られず、通知を足す操作は保存した後でエラー（ERR000290）になる。作っている間に閉じられることもあるので、登録するときに、今の DB を使っているかを見る（`storeNotificator`）記録を保存した後の読み直しは `GkillDAOManager.UpdateNotificationTargets` を通す（閉じられていたら作り直した側で読み直す）。送る通知は、全部の rep の中の最新のバージョンで決める（rep ごとの最新で決めると、配信済み・削除済みの通知を送り直す）。
- 守るテスト: `dao/gkill_dao_manager_closed_test.go`、`api/gkill_server_api/close_user_repositories_test.go`

**rep を閉じる処理（`Close`）では `threads.Go`・`goForRep` を使わず、集約は `closeAllReps` で順に閉じる。** キャッシュ rep の `Close` は共有のロックを取ったまま下の rep を閉じるので、枠を待つと、枠を持ってそのロックを待つ検索と待ち合い、全部の利用者の検索が30秒ほど止まる（`close_reps_test.go` がソースを調べる）。**ロックを持ったまま、同じロックを取る自分のメソッドも呼ばない**（間に `Close` が待ち始めると永久に止まる。`nested_lock_scan_test.go` が調べる）。`CloseUserRepositories` は閉じ終えるまで `initializingMutex` を持つ（放すと、閉じる側が、組み立て直した側のメモリ上の表を消す）。理由は [ADR-0206](../../../documents/adr/0206-no-nested-threads-go.md) の追記。

**rep のファイルのパスを `UnWrap()` の結果から `GetPath(ctx, "")` で求め直さない。** 上の例外のとおりキャッシュONの MiReKyou は `UnWrap()` が集約を包むキャッシュrep自身を返し、その `GetPath(ctx, "")` は集約の ID 検索になって**必ず失敗する**（「自分のファイル」を返すのは leaf の `GetPath(ctx, "")` だけ）。`CloseUserRepositories` がこれでファイル監視を外そうとして、キャッシュON（本番のデフォルト）では `reload_repositories`（ERR000018）と `close_database` 付きのログアウトが毎回止まり、しかも rep をマップから外した後・閉じる前に戻っていた。ファイル監視は構築中に登録したパスの一覧（`registerWatchFileRep` / `unregisterWatchFileReps`）で外す。外し漏れた監視は閉じた rep を指したまま残り、登録は同じファイル・同じ利用者の重複を無視するので、**組み直した rep はファイルの変更でキャッシュが更新されなくなる**（エラーも出ない）。MiReKyou の `UnWrap()` を leaf を返すよう直す案は採用しない（上の一致が崩れ、rep 名の比較とアドレス表との比較まで変わる）。守るテストは `dao/gkill_dao_manager_close_user_repositories_test.go` と `api/gkill_server_api/close_user_repositories_test.go`（キャッシュ ON/OFF の両方）。

**`len(XxxReps) == 1` でキャッシュrepを判定してはいけない。** アダプタの append は「キャッシュrepで `XxxReps` を1個に差し替える」処理より後なので、`provides` を持つプラグインが1つ入るだけで長さが2になる。書き込み後のキャッシュ反映は構築時に記録した `GkillRepositories.CachedReps` を見る `repositories.WriteThroughXxxCache(ctx, ...)` を使うこと（28箇所）。読み取りはキャッシュrepしか見ず下層repへフォールバックしないので、反映を省くと追加したタグが次の `UpdateCache` まで見えず、その間にPWAが古い応答をキャッシュし直すと**ずっと古いまま残る**。**`UpdateCache` は定期的には実行されない。** 自動で実行されるのは、「更新を監視」（`IsWatchTargetForUpdateRep`。デフォルトは無効）を有効にした rep の DB ファイルが変わったときだけで（`--cache_update_duration` ごとの確認で、最大1分後。directory は `.gkill/gkill_id.db` だけを見るので、フォルダへ置いたファイルでは動かない。git_commit_log と gpslog は監視しない）、デフォルトの設定では「検索」の長押し（`update_cache` 付きの検索）・`/api/update_cache`・rep の組み直し（`/api/reload_repositories`・`close_database` 付きのログアウト・サーバの再起動）のどれかまで古いまま。「待てば直る」と考えて反映を省かない。再発は `usecase/write_through_cache_test.go` の `TestNoRepsCountCacheGuard` がソーススキャンで検出する。経緯と却下案は [ADR-0203](../../../documents/adr/0203-write-through-cache-not-reps-count.md)。ファイルの記録の `ContentPath` は要求にも一時テーブルにも無く、空のままキャッシュへ入ると、その記録が検索から消えて意味検索と共有ページがエラーになる。`WriteThroughIDFKyouCache` が補うので、キャッシュ rep の `AddIDFKyouInfo` を直接呼ばない（[ADR-0209](../../../documents/adr/0209-write-through-normalizes-rep-name.md) の追記）。

**ファイルの記録（IDF）の `RepName` からファイルの場所を組み立てない。** `RepName` は記録の入っている rep、`TargetRepName` はファイルのある rep。編集は書き込み先の rep へ足すので、2つは別になりえる。取り違えると、編集しただけでファイルが開けなくなるか、**書き込み先にある同じ名前の別のファイルがエラーも出ずに表示・共有される**（ふだんは同じ rep なので動いて見える）。`TARGET_REP_NAME` へ保存するのは `TargetRepName` だけ。rep を名前で探すときは `IDFKyouReps.UnWrapTyped()` で元の rep まで開く（キャッシュONの `IDFKyouReps` は名前の違う集約1個）。更新で保存するファイルの rep は、要求の値ではなく保存済みのバージョンから決める（`usecase/idf_kyou.go` の `findFileRepNameToStore`。読み込んでいない rep の名前は残す）。守るテストは `api/gkill_server_api/file_in_other_rep_test.go`。経緯は [ADR-0238](../../../documents/adr/0238-separate-record-rep-from-file-rep.md)。

**ファイルの記録（IDF）の場所は `idfContentPath` で組み立てる（`filepath.Join` しない）。** `TargetFile` は要求や同期で入ってくる値で、`../` があると rep のフォルダの外を指す。外を指すなら `ContentPath` は空になるので、使う側は空なら読まない。組み立てた後に `os.ExpandEnv` もしない（`.${無い変数}.` が `..` になる）（[ADR-0728](../../../documents/adr/0728-never-read-files-outside-the-rep-folder.md)）。

**読めない rep は切り離すが、警告なしに除外しない。`IsEnable` も書き換えない。** `GetRepositories` は rep を1本ずつ組み立てるが、どこか1本の失敗で `return nil, err` すると auth middleware が全リクエストで失敗し、**そのユーザの全APIが500**になる（設定画面も開けず `/api/reload_repositories` 自身も `GetRepositories` を呼ぶので、自力復旧の手段が残らない。USB接続ディスク上の `gkill_id.db` の破損で実際にそうなった）。読み取り専用の rep は `canDetachRepOnLoadFailure` で1本だけ切り離し、`AppendLoadFailure` へ記録して検索の応答に `MSG000090` の警告として返す。**書き込み先 rep は切り離さない** —— `WriteXxxRep` が nil のまま書き込み経路へ入ると nil ポインタ参照で panic する（`commit_tx` は書く前に `CommitTxWriteRepMissingError` で返すが、tx を使わない `add_*` 経路は panic する）。**失敗の理由で分岐しない**（SQLite のエラーコードを見て「破損しているときだけ」に絞ると、ドライバや OS の実装詳細が変わったときにだけ、気づかないうちに全 API が失敗する状態へ戻る。[ADR-0208](../../../documents/adr/0208-git-repo-detect-by-os-stat.md) と同じ問題）。**続行/中止の判定は `GetRepositories` の1箇所に集約する** —— 組み立て本体の `loadRepIntoRepositories` へ書き戻さないこと。警告に載せる名前は `repNameFromDefine` で作り、各 leaf の `GetRepName` と同じ規則を保つ（ずれると `query.reps` へ渡せない名前を案内することになる）。**`GkillMessage` には `GkillError` のようにパスを伏せる処理が無いので、パスを載せない**。構築に失敗したら部分構築済みの rep を必ず `Close` すること（失敗はキャッシュされないのでリクエストのたびに `*sql.DB` が積み上がり、Windows では破損した `.db` の差し替えすらできなくなる）。守るテストは `dao/gkill_dao_manager_broken_rep_test.go` と `api/gkill_server_api/broken_rep_warning_test.go`。却下案は [ADR-0216](../../../documents/adr/0216-detach-a-broken-rep-but-never-silently.md)。

**消えた rep のDBファイルを作り直さない。** `GetSQLiteDBConnection` は既にあるファイルだけを開き（stat + `mode=rw`。無ければ `os.ErrNotExist` を包んだエラー）、作ってよいのは `CreateSQLiteDBConnection` / `OpenRepositoryDBConnection(allowCreate=true)` だけ。rep のコンストラクタは `fullConnect`（= 書き込み rep）を `allowCreate` に渡す —— **書き込み rep を初めて置くときだけ作る**。読むだけの rep は呼ばれるたびに開き直すので、ここで作ると利用者が消したファイルが次の検索・キャッシュ更新で空のDBとして復活し、その「新しいファイル」が同期ですべての保存先にある中身の入ったファイルを上書きする（本番で実際にそうなった）。`commit_tx` の `ATTACH` も `mode=rw`。`loadRepIntoRepositories` が親ディレクトリを作るのは書き込み rep だけで、読むだけのディレクトリ rep は `.gkill/gkill_id.db` が無ければエラー（ID表を作り直すと ID が振り直されてタグやテキストの付け先が無くなる）。ローカルキャッシュ rep の `UpdateCache` は元の有無を `requireLocalRepCacheOriginal` で見てから閉じて消す。**読むだけの rep を `mode=ro` にしない**（コンストラクタが索引とスキーマのバージョンを書くので古いDBを開けなくなる。守るのは「作らない」）。守るテストは `dao/reps/missing_rep_db_test.go` と `dao/sqlite3impl/sqlite_connection_missing_test.go`。却下案は [ADR-0223](../../../documents/adr/0223-never-recreate-a-missing-rep-db.md)。

**SQLite の DSN は `sqlite3impl.SQLiteFileURI(パス)` で組む（`"file:" + パス` と連結しない）。** modernc は `file:` で始まる DSN を URI として開くので、パスに `#` があると SQLite はそこから先を捨て、**エラーも出さずに切り詰めた別のパスの DB を開く（無ければ作る）**。`%41` は文字にデコードされて開けず、メモリ DB の名前（`gkill_memory_db_<利用者ID>`）なら `#` から先だけが違う別の利用者と同じ DB を共有する。パスにはホーム（Windows では `C:\Users\〈ユーザー名〉`）と利用者 ID が入り、Windows のユーザー名には `#` と `%` が使える。エスケープするのは `%`・`#`・`?` だけ（規則の本文は `sqlite3impl/sqliteuri`。プラグインは同じものを `sdk.SQLiteFileURI` で使う）。キャッシュ rep の表名（`<利用者ID>_KMEMO`）も同じ理由で `QuoteIdent` を通して SQL へ埋める（`GenerateFindSQLCommon` には引用済みの名前を渡す）。守るテストは `dao/sqlite3impl/sqlite_file_uri_test.go`（本体とプラグインのソーススキャンを含む）・`dao/reps/table_name_quote_test.go`・`dao/gkill_dao_manager_quoted_user_id_test.go`・`dao/gkill_dao_manager_uri_special_home_test.go`。

**DAO は開いた瞬間に移行しない。データ形式の更新は `dao/migration` の手順として足し、`migrate` サブコマンドだけが実行する。** DAO のコンストラクタのバージョン確認（`checkAndResolveDataSchema*`）は、古いバージョンを見たら移行せず `sqlite3impl.ErrMigrationRequired` を包んで返す（行が無い新規の DB に現行バージョンを書くのは今までどおり）。移行の中身は DAO パッケージに公開関数（`MigrateXxxSchemaToCurrent` と、DB を書き換えない判定 `XxxSchemaMigrationNeeded`）として置き、`dao/migration` の手順（`Step`。`Needed` は読み取り専用・`Run` は何度実行しても同じ結果になる）から呼ぶ。手順を足したら `CurrentDataVersion` を上げる（`TestStepsAreContiguous` が番号の抜けを検出する）。**判定と移行は「あるバージョンから次のバージョンへ」の単位で分け、手順が書くのは次のバージョンにする**（現行バージョンを書くと途中を飛ばした形を現行と記録する）。判定は自分より新しい既知のバージョンを「やることなし」と答える（エラーにすると、バージョンの記録の無いホームで古い手順の判定が毎回呼ばれて起動できなくなる）。`inspect` は記録されたバージョンに関わらず全手順に聞く（例外は `stepHomeRelativePaths` だけで、自分で記録を見て 3 以上なら「やることなし」と答える。絶対パスのままでも動くので、移行後に利用者が設定画面で絶対パスを書いても起動を拒否しないため）。**記録の保存先は `$GKILL_HOME/...` のまま設定 DB に保存する** —— `os.ExpandEnv` した絶対パスを保存すると、バックアップを別の場所へ復元したときに元のデータを読み書きする（[ADR-0233](../../../documents/adr/0233-repository-paths-follow-home.md)）。**コンストラクタの `case "x.y.z":` に移行を書き戻してはいけない** —— バックアップの無いまま不可逆な変更（account 1.0.0→1.1.0 は全員のパスワードを無効化する）が、誰も見ていないところで走る。データのバージョンは `server_config.db` の `GKILL_META_INFO` の `DATA_VERSION`（整数）で、サーバは起動時に「やることのある手順が残っていないか」を確かめて、残っていれば起動を拒否する（`InitGkillServerAPI`。記録が無くてもやることが無ければ起動する）。rep の DB を変える手順は端末間の同期で古い端末に届くと切り離されるので、全端末を同時に更新する前提を ADR に書くこと。守るテストは `dao/migration/migration_test.go` と各 DAO の `*_schema_migration_test.go`。経緯と却下案は [ADR-0224](../../../documents/adr/0224-data-migration-runs-only-by-explicit-migrate.md)。

**DAO のコンストラクタが書くバージョンの行（`GKILL_META_INFO`）は `ON CONFLICT(KEY) DO NOTHING` で書く。** コンストラクタは「バージョンの行を読む → 無ければ書く」の順で排他制御が無いので、同じ新規の DB を別の接続が同時に開くと両方が書きに来る。単なる `INSERT` だと後から来た側が `UNIQUE constraint failed: GKILL_META_INFO.KEY` で失敗し、新規のホームで起動中のサーバが、起動を待つ setup と競合して終了し、起動しなかった（同時に開かない限り失敗しないので、単体のテストでは気付けない）。DO UPDATE にもしない（バージョンの違うバイナリが同時に開いたとき、先に書かれたバージョンを、エラーも出さずに書き換える）。コンストラクタは DAO ごとにコピーされているので、新しい DAO も同じ形にする。外から起動中のサーバの DB を読む経路は書き込みのコンストラクタを通さず、読み取り専用の関数（`server_config.OpenServerConfigDAOReadOnly`）を使う。守るテストは `dao/sqlite3impl/meta_info_insert_scan_test.go`（ソーススキャン）と `dao/server_config/server_config_dao_sqlite3_impl_test.go` の `TestNewServerConfigDAOToleratesSchemaVersionRowWrittenConcurrently`（トリガーで割り込みを確実に起こす）。[ADR-0225](../../../documents/adr/0225-schema-version-row-tolerates-concurrent-open.md)。

**認証の結果は DB が変わるまで覚えて使い回す（`auth_session_cache.go`）。** `getAccountFromSessionID` はセッションとアカウントを引いた結果を、このプロセスの書き込みの世代（`dao/auth_write_generation.go`）と `account_state.db`・`account.db` の更新時刻・サイズが変わらない限り、最長 30 秒使う。守ること: **(1)** このプロセスでセッションやアカウントを書くときは `ConfigDAOs` の DAO を通す（世代が進むのは `NewGkillDAOManager` が包んだ DAO だけ。別に開いた DAO で書くとファイルの状態でしか見分けられない）、**(2)** 世代とファイルの状態は DB を引く**前**に読む、**(3)** 期限・アプリ名・有効/無効の判定は覚えた結果にも毎回かける、**(4)** 見つからなかった結果は覚えない。設定 DB を `sql.Open` したら `sqlite3impl.KeepConfigDBConnections` を呼ぶ（`config_db_connections_scan_test.go` が数で確かめる）。守るテストは `auth_session_cache_test.go`、理由は [ADR-0718](../../../documents/adr/0718-remember-session-lookups-until-auth-dbs-change.md)。**「ローカルアクセスのみ許可」の値も同じ決め方で覚える**（`local_only_access_cache.go`。見るのは `server_config.db`）。`ServerConfigDAO` に書き込みのメソッドを足したら、包み（`dao/server_config_write_generation.go`）にも足す —— 忘れてもコンパイルは通り、ファイルの更新時刻もサイズも変わらなかったときは、「ローカルのみ」に変えた後も外からの要求を最長 30 秒通す。設定全体は覚えない（通知用の秘密鍵が入っている）。守るテストは `local_only_access_cache_test.go` と、包みへの足し忘れを検出する `dao/server_config_write_generation_test.go`。[ADR-0726](../../../documents/adr/0726-remember-local-only-setting-until-server-config-changes.md)。

**`account.Account{...}` を項目ごとに組み直すときは `AllowPasswordlessLocalLogin` を必ずコピーする。** パスワードの再発行・設定、有効・無効の切り替えは `Account{...}` を組み直して `UpdateAccount` するので、コピーし忘れると「同じ PC ならパスワード不要」のフラグが保存のたびに消える（コンパイルも通り、エラーも出ない）。フラグだけを変える経路（`HandleUpdateAccountPasswordlessLocalLogin`）は GetAccount で取った値をその場で書き換えて書き戻すので欄のコピー忘れが起きない —— 新しく書くならこちらの形にする。守るテストは `api/gkill_server_api/account_flag_preserved_test.go`（ソーススキャン）。[ADR-0715](../../../documents/adr/0715-passwordless-login-from-the-same-pc.md)。

**Mi の1件取得は、どの種別名を返すかを SQLite の UNION 出力順に決めさせない。** `MI` テーブルに `DATA_TYPE` 列は無く、5種類（`mi_create` / `mi_check` / `mi_limit` / `mi_start` / `mi_end`）は**同じ1行から SQL が合成するラベル**。5つとも `UPDATE_TIME` が同じなので、単なる `slices.MaxFunc` は「UNION が返した先頭」を返す。SELECT の列の並びが違うだけで選ばれる種別名が変わり、実際 `GetMi` は `mi_check`・`GetKyou` は `mi_create` を返して**1つの応答の中で種別名が食い違っていた**（2回目のレビューの指摘）。同じ時刻のときは `compareMiProjectionPreference` で、標準の種別名（`mi_create`＝検索のデフォルト `mi_sort_type=create_time` と同じ）を選ぶ。**単体取得は `&kyous[0]` を返さない**という既存の規則（指摘 H-07）から外れていた2箇所（`mi_repository_cached_sqlite3_impl.go` / `mi_re_kyou_repository_sqlite3_impl.go`）もそろえてある。

**索引を持つ rep は索引の更新時刻を出す。** rep ディレクトリへ置いただけのファイルは `UpdateCache` が `IDF()` を実行するまで検索に出ないが、**定期実行も監視も無く、警告も出ない**ので「0件」が「まだ取り込んでいない」なのか「本当に無い」なのか区別できなかった。`get_rep_infos` の `indexed_at`（任意インタフェース `IndexUpdatedAt` を実装した rep だけ）で判断させる。**検索のたびにディレクトリを全件スキャンしてID の付いていないファイルを数えてはいけない**（実データは数十万行規模）。

**派生キャッシュの「失敗のマーク」は、そのファイル固有の失敗にだけ付ける。** サムネイル（`markThumbFailed`）と互換動画（`markCompatFailed`）は、生成に失敗したファイルの横へ `.failed` を置いて二度と試さない —— デコードできないファイルが一括生成のたびに全件やり直しになるため。**付けてよいのは「何度やっても同じ結果になる失敗」だけ。** `ffmpeg` / `ffprobe` が無いのは「このファイルが変換できない」ではなく「今この環境ではどの動画も変換できない」なので、マークを付けると ffmpeg が使えるようになっても二度と生成されず、`clear_cache thumb` でキャッシュを丸ごと捨てるまで直らない（消したぶんの作り直しに数十分〜数時間かかる）。実際にそうなった —— 本番サービスは LocalSystem 起動でシステムのPATHしか見えず、ffmpeg は利用者のPATHにしか入っていなかったので、**ブラウザで一覧を開いた1回**で動画1repぶんのマークが付き、ffmpeg の見える CLI から `generate_thumb_cache` を何度回しても作られなくなった。判定は判定用のエラー `errFFToolsNotAvailable` を `errors.Is` で見る（メッセージ文字列で比べない）。`ctx` が切れているときに付けないのと同じ判断で、互換動画側は ffmpeg 不在なら手前で原本をそのまま使い、マークを残さない。**静止画も同じ**（2026-12-16 から。Go で読めない HEIC / BMP / TIFF は ffmpeg が要るので、無ければ `errFFToolsNotAvailable` を包んで返し、マークを付けない）。探した直後に実行ファイルが消えていたとき（`isToolMissingError`）も付けない。**マークには期限がある**: `install_tools` で ffmpeg を入れた日時より古いマークは無効になる（`isFailedMarkerInForce`。今の ffmpeg では試していないため。やり直して失敗すれば新しい日時で付き直す）。マークを見る所を足すときは `os.Stat` で有無だけを見ず、`hasFailedMarker` を通すこと —— 通さないと、ffmpeg を入れた後もそのファイルだけ作られない。守るテストは `idf_thumb_batch_test.go` の `TestMarkThumbFailedSkipsMissingFFTools` / `TestGenerateThumbCacheDoesNotMarkFailedWhenFFToolsMissing` と `idf_external_tools_test.go`。

**外部ツール（ffmpeg / ffprobe / vips）は `idf_external_tools.go` の `lookupFFMPEG` などで使うたびに探し、返ってきた `Tool.Path` を起動する。** `"ffmpeg"` という名前のまま `exec.Command` に渡さない・パッケージ変数や `init()` に有無を覚えない —— `install_tools` で入れたもの（`$GKILL_HOME/tools`）が使われず、入れてもサーバの再起動まで気付かない。エラーも警告も出ない。「このエンコーダは使えるか」などの結果を覚えておくときは `Tool.ID`（場所・大きさ・更新時刻）をキーに含める（入れ替わったのに古い結果を使わないため）。1回の変換の途中では、最初に取った `Tool` を引数で渡して最後まで使う。守るテストは `idf_external_tools_test.go` と、ソースをスキャンする `idf_ffmpeg_input_formats_test.go`。ffmpeg も vips も探す順は同じ（install_tools が入れたもの → PATH。ADR-1009）。経緯と却下案は [ADR-1006](../../../documents/adr/1006-install-tools-puts-ffmpeg-under-gkill-home.md)。

**互換動画の「変換不要」のマークは、判定の世代つきでディスクにも残す。** probe が成功して「原本のまま配信してよい」と判定したら、互換キャッシュと同じディレクトリに `<互換キャッシュ名>` + `noCompatMarkerSuffix`（いまは `.nocompat-g1`。中身は空）を置き、`ensureServePath` はメモリの判定の次にこのマークを見る。一括生成は `CachedCompatNames` の同じ列挙から `.failed` と一緒に取得して、マークのある対象を goroutine へ入れない。マークが無いと、毎回新しいプロセスで走る `generate_video_cache` は、実行のたびに再生できる動画すべてへ ffprobe を起動し直す（外付けストレージでは何も表示されない長い待ち時間になっていた）。守ること: **(1)** **判定（`videoNeedsCompat` と `browserPlayable*` の4つの表）を変えたら、サフィックスの世代を上げる。** 上げ忘れると古いマークのために新しい判定が行われず、とくに「変換する側」へ厳しくしたとき、再生できない動画が無音の黒枠のまま直らない。表の変更は `idf_video_nocompat_marker_test.go` のハッシュ値のテストが失敗して知らせるが、関数本体だけの変更には気付かない。**(2)** probe が失敗したときは書かない（そのとき `needCompat` は true のまま）。**(3)** キャッシュ名にファイルサイズが入るので、差し替えた原本はもう一度判定される。マークは `clear_cache video <利用者ID>` でキャッシュと一緒に消える。守るテストは `idf_video_nocompat_marker_test.go`、経緯と却下案は [ADR-0227](../../../documents/adr/0227-persist-no-compat-video-verdict-on-disk.md)。

**使われなくなったキャッシュを消す判定では、「無い」と「確かめられない」を分ける。** サムネイル・互換動画・ZIP・プラグイン・rep のローカルコピーは、元のデータが無くなって30日たつと自動で消える（規則は `dao/unused_cache`、参照元の確認は `dao/reps/unused_derived_cache.go` と `dao/unused_cache_remover.go`、定期実行は `api/gkill_server_api/unused_cache_schedule.go`）。守ること:
- **(1)** 見えない・読めない・切り離された rep があるときは `Indeterminate` にする（`State` のゼロ値）。`Unused` を返してよいのは、親を読めて、無いことを確かめられたときだけ。外付けドライブを外しただけで全部消えるのを防ぐのはここだけ
- **(2)** キャッシュの名前の決め方（`thumbCacheNameFor` / `CompatCacheName` / `ZipCacheFolderName`、付ける語尾）を変えたら、`derivedCacheKinds` の正規表現とキーも直す。ずれると、使っているキャッシュを消すか、いつまでも消えなくなる（`TestDerivedCacheKindParsesGeneratedNames`）
- **(3)** 元のファイル・記録の DB・`plugins/` 以下・`tools/` を `Target.Dir` にしない。作り直せないものが入るフォルダを対象に足さない
- **(4)** リクエストの処理から呼ばない
- **(5)** ZIP の展開先は、サイズと更新時刻まで名前に入れる。パスだけにすると、差し替えた ZIP の古い中身が表示され続ける

理由と却下案は [ADR-0232](../../../documents/adr/0232-remove-unused-caches-after-30-days.md)。

**静止画のサムネイルは vips があれば CLI で作り、無ければ Go → ffmpeg で作る。** `generateThumbJpeg`（`idf_thumb_file_server.go`）は3段階で、`vips thumbnail`（`install_tools vips` で入れたものか PATH にあるとき。JPEG の shrink-on-load で Go 経路より速い。`install_tools` が入れる Windows 用は HEVC の部品が無く、HEIC は読めないので ffmpeg で作る。ADR-1009）→ Go の `image.Decode` → ffmpeg の順に、前の方法が失敗したら次を試し、3つとも失敗したときだけ失敗のマークを付ける（vips のエラー文も包んで返す）。ただし **Go で読めて小さい画像は vips を使わずに Go から始める**（`preferNativeThumbDecode`。ヘッダだけ読んで形式別の画素数上限 `thumbNativeMaxPixels` / `thumbNativeMaxPixelsJPEG` と比べる）—— vips はプロセス起動に百ms 級かかるので、自動取得のスクリーンショット（WebP 1〜4MP。gkill の主な入力）は Go のほうが速く、12MP の写真は vips が速い（実測は ADR-0222）。**vips が無いのは失敗ではない**（`logThumbBackends` が最初の生成時に Info を1行残すだけ。失敗のマークも付けず、応答にも載せない）。守ること: **(1)** 外部ツールの内部並列は絞る —— `thumbSem` が NumCPU 個のプロセスを同時に動かすので、vips は `VIPS_CONCURRENCY=1`、静止画の ffmpeg は `-threads 1` + `-filter_threads 1`（動画サムネのデコードのスレッドだけは `-ss` の先読みがあるのでデフォルトのまま）。**`thumbSem` の内側に外部ツール用のセマフォを入れ子にしない**（ADR-0206 と同じ形でスロット待ちのまま止まる）。**(2)** vips の出力は絶対パス・末尾が `.jpg`・`[Q=<品質>,strip]`（相対パスだと入力の隣＝rep の中身へ書く、末尾が `.tmp` だと保存形式を選べず何も書かない、`strip` が無いと回転済みの画素に Orientation が残ってブラウザがもう一度回す）。**(3)** Go 経路の EXIF 回転は**縮小の後ろ**（`scaleThumbImage`。原寸で回すと 12MP で 48MB×2 の確保と汎用経路の画素変換が縮小より重い。軸が入れ替わる向き 5〜8 は切り抜きの縦横比を元画像の座標で入れ替える）。縮小の補間方式は `BiLinear` + `Src` —— `ApproxBiLinear` に替えないこと（支持幅を広げないので 7 倍縮小で縞が出る）。**(4)** 縮小方式やバックエンドを変えてもキャッシュ名に世代を入れない（400×400 では見分けがつかず、世代を分けると利用者ごとの数十万件を作り直す）。守るテストは `idf_thumb_vips_test.go` / `idf_thumb_orientation_test.go` / `idf_thumb_external_args_test.go`、比率は `idf_thumb_scale_bench_test.go`。経緯と却下案（cgo・`vipsthumbnail`・座標変換ラッパー・専用セマフォ）は [ADR-0222](../../../documents/adr/0222-thumbnail-prefers-vips-cli-then-native-then-ffmpeg.md)。
**サムネイルのデフォルトは中央切り抜きのままで、縦横比を保つのは `thumb_mode=fit` を付けたときだけ。** fit は指定の大きさに収めて拡大しない（3つの方法とも。動画のポスターも）。キャッシュ名は fit のときだけ `_fit.jpg` で終わり、**切り抜きの名前は変えない**（変えると既存のキャッシュが全部作り直しになる）。未定義の `thumb_mode` は形の崩れた `thumb` と同じく原本を返す。一括生成の `GenerateThumbCacheFor` は切り抜きだけを作る。MCP と周辺アプリは fit を明示して頼む（gkill のデフォルトに任せると、AI が端の欠けた写真を読む）。守るテストは `idf_thumb_fit_test.go`、理由と却下案は [ADR-0226](../../../documents/adr/0226-thumbnail-fit-mode-keeps-aspect-ratio.md)。

**commit_tx は1つの SQLite トランザクション**（2026-09-15、[ADR-0219](../../../documents/adr/0219-commit-tx-is-one-sqlite-transaction.md)）。`dao/reps/commit_tx.go` の `GkillRepositories.CommitTx` が、temp rep に積まれた全種別を「行がある種別の書き込み rep のファイルを1接続に ATTACH した1つのトランザクション」で追記する。途中で失敗したら ROLLBACK で**何も書かれない**（ERR000419。rep ファイルは journal_mode=DELETE + synchronous=FULL なので super-journal が働き、プロセスが途中で終了しても書きかけは残らない）。守ること: **(1)** 各 leaf の INSERT は `insertXxxRow(ctx, db sqlite3impl.Preparer, x)` にだけ置き、`AddXxxInfo` は接続を選んでそれを呼ぶだけにする。`AddXxxInfo` 側へ SQL や検査を複製すると tx 経由の追記だけが、気づかないうちに食い違う。IDF は自 rep 名を引数で受ける（`TARGET_REP_NAME` を空にする判定に使う。保存するのは `TargetRepName`）。**(2)** 13 型のテーブル名（KMEMO / TAG / ... / IDF）を重複させない —— ATTACH した接続では非修飾名が main → ATTACH 順に解決されるので、重複すると別のファイルへ書かれる（`commit_tx_test.go` の `TestCommitTx_LeafTableNamesAreUnique` がソーススキャンで確かめる）。**(3)** usecase の `Add*` / `Update*` は `txID != nil` のとき最新版アドレス表を進めない（commit が書く）。2026-09-15 まで進めていて、失敗 → `discard_tx` のあと表だけが新しい時刻のままになり、`find_filter.go` の「表より古いバージョンは除外」で**既存の TimeIs が検索から消えていた**（`handle_commit_tx_atomic_test.go` の `TestHandleUpdateTimeIsInTx_DiscardKeepsExistingTimeIsVisible`）。**(4)** commit は成功したら temp の行を消す（tx を消費する。残すと同じ txID の再 commit で丸ごと二重登録）。失敗時は残す（再 commit / discard できる）。**(5)** Go 側 KFTL（`api/kftl/`）は実 rep へ直接書かず `TempReps.XxxTempRep.AddXxxInfo(ctx, x, TXID, UserID, Device)` に積み、`GenerateAndExecuteRequests` の末尾で `CommitTx`、失敗したら `DiscardTx` して `created` は空で返す。**(6)** キャッシュへの即時反映と最新版アドレス表の更新はトランザクションの**外**（commit 後、`commitTxAfterRows`）で、書き込み rep 名を入れ直してから渡す（temp の合成名 "KmemoTemp" 等を持ち込むと `filterKyousRepName` で一覧から消える。`source_conventions_scan_test.go` が順序を確かめる）。ATTACH できる数は SQLite のコンパイル時上限（modernc は 10、main と合わせて 11 ファイル）に従い、超えれば ATTACH 自体が失敗して何も書かずに返る（既存の操作は KFTL 最大 10 種別）。

**SQLite の 'localtime' は Go の time.Local と独立に決まる**（2026-09-16、[ADR-0220](../../../documents/adr/0220-sqlite-localtime-follows-libc-zone.md)）。`'localtime'` 修飾子は libc の `localtime_r` の値で、gkill の SQLite（modernc、musl を Go に移植したもの）は **`TZ` 環境変数 → `/etc/localtime` → 無ければ UTC** で決める。Go の `time.Local` はこれと別に決まる（Android では `main/common/fix_timezone.go` が getprop から直す）ので、一致していない環境では時間帯フィルタの SQL での絞り込み（`GenerateFindSQLCommon` の `strftime(..., 'localtime')`）と Go での絞り込み（`find_filter.go` の `newKyouTimeFilter`）が異なるタイムゾーンの現地時刻で判定し、**9時間未満の時間帯の検索がエラーも警告も出ないまま常に0件**になる（Android で実際にそうなった。PC では再現しない）。`'localtime'` を使う SQL を新しく書くときはこの前提を知っておくこと（TimeIs の playing 判定は比較の両辺に同じだけ掛かるので相殺される）。**SQL での時間帯・曜日条件を外して Go だけにしてはいけない**（全履歴スキャンで全行が Go 側に読み込まれる）、**クエリ時点のオフセット1つをバインドする形にもしない**（DST 地域で時間帯の端の1時間が、エラーも出ずに抜ける）。起動時の `checkSQLiteLocaltime` が両者を同じ瞬間の時刻で比べ、食い違えば `gkill_error.log` に Error で1行残す。守るテストは `dao/sqlite3impl/localtime_check_test.go`（Linux で `TZ=:/nonexistent` の子プロセスに Android の食い違いを再現）。

**タグ名の一覧を作る関数は2つある。検証には「対象が削除済みかどうかを問わない」ほうを使う。** `GkillRepositories.GetAllTagNames` は**対象が削除済みのタグを除外する** —— 記録を消してもタグは消えない（消すと `gkill_restore_kyou` で復活したときにタグが失われる）ので、除外しないと「選んでも0件」の候補がたまり続ける。削除済みかどうかは最新版アドレス表を見るだけで**追加のI/Oは無い**。一覧は全部のタグを読まず、名前ごとに、生きているタグが1つ見つかるまでだけ読む（`liveTagNames`。`live_tag_names.go`）。**渡す判定の関数は、キャッシュのロックを持たずに呼ばれる形を保つ**（アドレス表やほかの rep のロックを取るので、持ったまま呼ぶと互いに待って止まりうる）。**アドレス表に載っていない対象は除外しないこと** —— プラグインの記録は表に載らないので（git のコミットは載る）、除外すると、エラーも出ずにタグの候補が減る。一方「そのタグ名は実在するか」の検証（`collectMCPUnknownValueWarnings`）は `GetAllTagNamesIncludingDeletedTargets` を使う。ただし先に `TagRepositories.HasLiveTagNamed` で名前ごとに索引を引き、全部確かめられたら一覧（全部の名前を1つずつ調べる）は読まない。**`HasLiveTagNamed` が true と答えた名前は、必ず一覧にもあること。** 一覧の決め方（最新のバージョンの選び方・削除の扱い）を変えるときは両方を直す（片方だけだと、警告がエラーも出ずに変わる。`get_kyous_mcp_unknown_tags_test.go` が比べる）。全部を読む `latestTagRefs`（キャッシュを使わない rep があるとき）とも同じにする（`live_tag_names_test.go` が比べる）。フィルタ済みの一覧で検証すると、`include_deleted_data:true` で削除済みを開いたタグ検索に**存在しないタグだという誤った警告**が出る。却下案（カスケード削除・SQL側での除外）は [ADR-0112](../../../documents/adr/0112-tag-vocabulary-drops-dead-targets.md)。

### HTTP ステータス（2026-08 導入）

**エラーコード → HTTP ステータスの表を基準にする。** `api/message/http_status.go` の
`errorCodeHTTPStatus`（377件、400/401/403/404/409/413/429/500）と `HTTPStatusForErrors`。
2026-08 まで `/api/*` の JSON ハンドラは**どれもステータスを指定せず200**で、セッション切れも権限不足も
内部エラーも「成功」に見えていた。ステータスを見る層（監視・プロキシ・アクセスログ・
単純なHTTPクライアント）から障害が完全に隠れていた。

守ること3つ。どれも、守らなくてもその場ではエラーにならない。

1. **エラーコードを足したら `http_status.go` の表にも1行足す。** 迷ったら 500。
   検出するのは `message/http_status_test.go`（`error_codes.go` をソーススキャンして未分類を検出。
   ステータスごとの件数も確かめているので「全部500にしておく」でも失敗する）。
2. **ハンドラを足したら `writeErrorStatus(w, response.Errors)` を
   `json.NewEncoder(w).Encode(response)` の直前に置く。** 順序が重要で、
   本文を1バイト書くと net/http が 200 を確定させ、あとから `WriteHeader` を呼んでも
   `superfluous response.WriteHeader` がログに出るだけで**ステータスは200のまま返る**。
   errors 配列は正しいので画面は普段どおり動き、気付けない。
   検出するのは `gkill_server_api/response_status_guard_test.go`（全 `handle_*.go` をスキャン。
   免除は `handle_file_serve.go` / `handle_urlog_bookmarklet_*.go` の3本だけ）。
3. **ハンドラより手前で打ち切る経路（`auth_middleware.go` / `filter_local_only.go`）は
   `writeGkillErrorResponse` を通す。** 直に `json.NewEncoder(w).Encode(...)` を書くと
   ステータスを書き忘れる。**本文を必ず JSON で返すのも要件** ——
   クライアント（`gkill-api.ts`）はステータスを見ずに `res.json()` するので、
   本文が空だとそこで例外になり、ログイン画面に「証明書が必要です」という
   無関係な文言が出る。

**名前から機械的に導けないので推論に置き換えないこと。** `error_codes.go` の名前には
`Forbidden` / `Unauthorized` / `Denied` / `Permission` が1件も無く、`Invalid*` が 400 と 500 に、
`NotFound*` が 401 と 404 にまたがる。取り違えると実害が出る割り当ては
`http_status_test.go` の `TestHTTPStatusOf_KnownAssignments` が個別に確かめている
（`AccountSessionNotFoundError` は404ではなく**401**、`NotFoundTLSCertFileError` は
サーバの設定不備なので404ではなく**500**、など）。

**`AccountNotFoundError`(ERR000002) は認証経路（`auth.go`）専用。** 操作対象のアカウントが
無いときは `TargetAccountNotFoundError`(ERR000413)。混ぜると、クライアントの `check_auth` が
ERR000002 でログアウトさせるので、**存在しないユーザIDにパスワードリセットを実行した
管理者がその場ログイン状態を失う**（2026-08 まで実際にそうなっていた）。

**embed した画面のファイルは `embedStaticServer`（`embed_static_server.go`）で返す。`http.FileServer` に戻さない。** embed のファイルは更新時刻がゼロなので、`http.FileServer` だと `Last-Modified`・`ETag`・`Cache-Control` が付かず、Service Worker が答えないときは毎回数 MB を全部送る。`/assets/`（名前にハッシュ）だけ `immutable`、ほかは `no-cache` + 内容の `ETag`、テキストは最初の要求で1回だけ gzip にして覚える（Range 付きは圧縮しない）。返す中身・リダイレクトは `http.FileServer` と同じで、`embed_static_server_test.go` が比べる（[ADR-0905](../../../documents/adr/0905-web-assets-lazy-pages-and-cache-headers.md)）。静的ファイルを `gzipMiddleware` の対象に広げない（下の panic の順序の問題が広がる）。`/manifest.webmanifest` だけは `withThemedWebManifest`（`web_manifest_theme.go`）が、Cookie `use_dark_theme` でライトとダークの中身を選ぶ。新しい Android Chrome が PWA の画面の一番下を manifest の `theme_color` で塗るため。テーマごとに URL を分けない（インストール済みの PWA が更新されなくなる恐れがある）。

**`recoverMiddleware` は `serve.go` で最外層と最内層の両方に登録してある。** 内側が要るのは、
`gzipMiddleware` の後始末（圧縮器の `Close`）が panic のスタック巻き戻しで先に走り、
空の gzip ストリームを書いて200を自動的に確定させるため。外側の recover が書く500は捨てられ、
**200 ＋ 展開すると空の本文**が返っていた（再現テストで確認）。順序を戻さないこと。
守るのは `response_status_test.go` の `TestResponseStatus_PanicReturns500WithGzip`。
圧縮器は `sync.Pool` で使い回す（1個作るたびに1MB級を確保するため。`BenchmarkGzipSmallResponse`）。
返す順は `finish` のとおり「`Close` → 応答から圧縮器への参照を外す → `Reset(io.Discard)` → `Put`」。
参照を外し忘れると、ハンドラが終わったあとの書き込みが、同じ圧縮器を使う**別の利用者の応答に混ざる**。
守るテストは `gzip_middleware_test.go` の `TestGzipMiddlewareRejectsWriteAfterFinish`（参照を外すこと）と
`TestGzipMiddlewareReusedWriterKeepsResponsesSeparate`（同時の要求・panic・切断の後でも本文が混ざらないこと）。
応答を別の goroutine から書く処理を足すなら、ハンドラから戻る前に必ず終わらせること（排他はしておらず、テストも検出しない）。

**外部への通信（gkill がHTTPクライアントのとき）も 2xx を見る。** `api/safefetch` の `GetCapped` は
2xx 以外をエラーにする。見ていなかったので404ページのHTMLが favicon として base64 で
保存されていた。favicon は加えて `LooksLikeSupportedImage`（gif/jpeg/png/webp。判定形式は
`use-ur-log-view.ts` の `base64_to_data_uri` とそろえる）と `CheckImageDimensions` を通す。
スキーム無しURLは `u.Hostname()` が空になり Google が汎用アイコンを**200**で返すので、
リクエスト前に除外する（`dao/reps/ur_log.go` の `getFavicon`）。

### エラーの種類と理由（2026-09 導入）

**`GkillError` は `error_code` + `error_message` に加えて、marshal 時に `error_kind`（誰の問題か）と `reason`（何が起きたか）を
プログラム用の短い文字列で載せる。** 文面（633箇所の `ErrorMessage`）は操作単位のまま変えない —— 「メモ追加に失敗しました」に
「書き込み先が未設定」「USB が外れた」「DB がロック中」を足すのは、文面ではなく別フィールドの仕事。
定義元は `api/message/error_kind.go`（`KindOf`。デフォルトは HTTP ステータス、500 のうち設定不備だけ `errorCodeKindOverride` で `config`）と
`error_reason.go`（`ReasonOf`。`errors.Is` / `errors.As` だけで分類、**文字列の比較はしない**）。
ヒント文は応答に載せず、使う側（Web の `error-hints.ts` + i18n）が選ぶ。経緯と却下案は [ADR-0710](../../../documents/adr/0710-error-kind-and-reason-on-the-wire.md)。

守ること4つ。

1. **`if err != nil` の中で `GkillError` を組み立てるときは `Cause: err` を付ける。** reason の分類と、
   `writeErrorStatus` が出す `request failed` の1行の `causes` の元になる。付け忘れても応答は返るので目の前では気付かない。
   `gkill_error_cause_scan_test.go` がソーススキャンで検出する。`EnsureNotEmpty` の第4引数も同じ（手元の `err` を渡す）。
   `err` 以外の名前（`decodeErr` 等）で受けているならその識別子を渡す。
2. **`errors` / `messages` は成功時も `[]`。** レスポンス構造体の型は `message.GkillErrors` / `message.GkillMessages`
   （`[]*message.GkillError` に戻すと成功時が `null` に戻る）。ハンドラより手前で書く経路（`writeGkillErrorResponse` /
   `recoverMiddleware`）も同じ形（`messages` も配列、`error_kind` 付き）。
3. **dao の判定用のエラー・型付きエラーは `message.Reasoner`（`ErrorReason() string`）を実装する**（`reps.ErrPluginBusy` /
   `ErrPluginReturnedErrors` / `CommitTxWriteRepMissingError`）。`errors.Is` の判定が変わらないようにする。新しい理由を足すときは
   Go の `reasonTokens`、Web の `error-hints.ts`、i18n 7言語の `ERROR_HINT_REASON_*` をそろえる（`error-hints.test.ts` が比べて検査する）。
4. **書き込み先 rep が nil なら `writeRepMissingError`（usecase/write_rep_missing.go）で返す。** 2026-09-15 まで tx を使わない
   `add_*` は nil ポインタ参照で panic し「内部エラーが発生しました」だけが出ていた。`WriteRepMissingError`（ERR000422）は
   500 だが kind `config` / reason `write_rep_missing` で、Web は「設定 → 保存先で書き込み先を選ぶ」と案内する。

`GkillMessage` には `Level`（`info` デフォルト / `warning`）がある。成功はしたが対処が要る通知（rep 読み込み失敗 MSG000090・
プラグイン警告 MSG000088）は `warning` で返す —— Web は閉じるまで残す（info は 2.5 秒で消える）。

### HTTP API のルート表（2026-09 導入）

**ルートの定義元は `gkill_server_api_address.go` の `apiRoutes()` の表1つ。`serve.go` にもテストハーネス
（`gkill_server_api_test.go` の `setupTestRouter`）にも `router.HandleFunc` を直に書かない。** 両方が
`registerAPIRoutes` で同じ表を登録する。表の1行は `{Path: "/api/xxx", Method: "POST", Auth: authXxx, Body: bodyXxx, Handler: g.HandleXxx},`
を**1行で**書く（`verify_docs` と `gkill-api.test.ts` が正規表現で読む。`Method` は `http.MethodPost` ではなく文字列リテラル）。
2026-09-14 まで同じ表が Go 定義・`serve.go`・テストハーネスの部分コピー・`gkill-api.ts` の4箇所に手書きされ、
「アドレス定義はあるがハンドラ未登録で実行時404」の使われない定義が2件、テストハーネスには本番と違うラッパーで登録された経路が
4本あった（アップロード2本が上限なし、MCP 2本が `wrapAuthRepos`）。

守ること3つ。

1. **エンドポイントを足したら、ハンドラ・表の1行・`api_routes_test.go` の golden の1行・Web から呼び出すなら
   `gkill-api.ts` の `xxx_address` / `xxx_method` の対、をそろえる。** 表へ足し忘れるとハンドラがあっても 404
   だが、`TestAPIRoutes_EveryHandlerIsRouted` が `HandleXxx` のリフレクションによる一覧と表を両方向で比べて検出する。
   境界対応表（`documents/reverse/cross-boundary-map.md` の Web → Go の表）にも同じ位置へ1行要る（`npm run verify_docs` が貼れる期待行を出す）。
2. **認証区分（`Auth`）は表と golden の2箇所を意図して直す。** `TestAPIRoutes_AuthKindGolden` が個別に
   確かめているので、`wrapAuthRepos → wrapNoAuth` のような退行があれば必ずテストが失敗する。
   無認証で POST を受ける経路は `Body` に `bodyAuth` / `bodyUpload` を付ける（`validateAPIRoutes` が起動時に拒否、
   `TestAPIRoutesNoAuthBodyRoutesAreCapped` が個別に確かめる）。
3. **doc コメントの `// POST /api/xxx（wrapXxx）` 行は表と一致させる**（`TestAPIRoutes_DocCommentMatchesTable`）。
   `（wrapNoAuth）` は capped 付きも含む区分名。

Web クライアント側は生成せず、`gkill-api.test.ts`「endpoint address parity with Go」が表とパス・メソッド・
`_address`↔`_method` の対・`gkill_fetch` の使い方を比べて検査する。OpenAPI の定義を仕様の基準にしてコードを生成する案を採用しなかった理由と却下案は
[ADR-0709](../../../documents/adr/0709-api-route-table-single-source.md)。

### HTTP セキュリティ（2026-08 の指摘由来）

**共有ページのファイル配信は共有クエリの結果に含まれるファイルだけ**（指摘 C-03）。`handle_file_serve.go` の `sharedID != ""` 経路は、rep名一致だけで IDF rep へ委譲せず、`shared_file_authz.go` の `collectSharedIDFFilePaths` で共有 `FindQuery` を再評価して許可パス集合を作り、要求パスが集合に無ければ403にする（rep は `RepName` ではなく `TargetRepName` で見る。`handle_get_shared_kyous.go` と同一手順を共有＝一覧を2箇所で維持しない）。**条件を読むのは両方とも `find.ParseClientFindQueryJSON`**（`json.Unmarshal` だとワードの条件がエラーも出ずに外れ、見えていなかった記録まで公開される。[gkill-find-query](../gkill-find-query/SKILL.md)）。パス正規化は `idf_file_url.go` の `cleanRelativeURLPath` と同一。セッション経路はフルアクセスのまま（`sharedKyouInfo != nil` のときだけ制限する）。守るテストは `shared_file_authz_test.go`。 却下案（許可パスを共有作成時に固定する等）は [ADR-0703](../../../documents/adr/0703-shared-file-authz-by-query.md)。

**時間のみの共有は、サーバでタスクの日時だけにする。** `/api/get_shared_kyous` は共有 ID だけで誰でも呼べるので、画面で隠しても読まれる。`shared_task_times.go` の `redactBundleToTaskTimes` は元の値から消さず、**返してよい欄だけを新しい値へ入れる**（消す書き方だと、Mi や Kyou に欄を足したときに気づかないうちに漏れる）。共有 ID で読める入口を足すときは `IsShareTimeOnly` も見る（ファイルの配信は `collectSharedIDFFilePaths` が空集合を返す）。却下案は [ADR-0719](../../../documents/adr/0719-time-only-share-is-redacted-on-server.md)。**位置情報を渡すときに `GetGPSLogs(nil, nil)` の結果をそのまま返さない** —— 「全期間」の意味になる。`findBundleGPSLogs` が記録の期間に絞る（[ADR-0720](../../../documents/adr/0720-shared-locations-follow-record-period.md)）。

**「HTML で出力」のハンドラ（`handle_export_kyou_html.go`）**: **収集の前にエラーにする**（列が0本・列に null・メディアを埋め込まないのに同名フォルダ・未定義の `screen`（`rykv`/`mi` 以外）・`media_mode` / `output_format` は `ERR000454`）。収集してからエラーにすると、数万件の収集とメディアの読み出しを済ませてから捨てることになる。**埋め込む `ApplicationConfig` は、Google Maps の API キーを空にし、チェックされていないタグ名・記録保管場所名（`screen=="mi"` のときは出力対象外のボード名 `mi_board_struct` も）をツリーから取り除いてから載せる**（`export_config_struct.go`）—— 設定ツリーは利用者が並べたもので、出力に含めなかった名前まで入っている。表示を止めるだけでは足りない（ファイルの中に残っていれば読まれる）。子が全部外れた親も消す。漏れても画面は普通に出るので、検査できるのは Go のテストだけ。**メディアのキー（`exportThumbQuery`）はクライアントの `build_media_url` と一字一句そろえる** —— 違うと、埋め込んだキーが画面の参照のしかたと食い違い、**出力したファイルがその画像を取りに通信する**（`cross-boundary-map.md` の対応表に文字列のまま載せてある）。**リポストの型別データは列に出た記録の ID で絞ってから加える**（`kyou_bundle_collector.go` の `keepByIDs`）—— `ReKyouRepositories.FindReKyou` は検索条件を見ずに利用者のリポストを全件返すので、そのまま加えると列に出ていないリポストと、その参照先の記録の本文まで埋め込まれる（共有ページも同じ収集を通る）。**出力しきれなかったものは埋め込まず、応答の `messages` へ warning の `MSG000096`（i18n キー、差し込みは `{count}`）で返す**。出力用テンプレート（`build/export/template.html` を embed へコピーしたもの）が埋め込まれていないビルドでは、この API だけが `ERR000455` で失敗する。決定と却下案は [ADR-0415](../../../documents/adr/0415-exported-view-is-a-separate-flag.md) / [ADR-0421](../../../documents/adr/0421-exported-page-picks-view-by-screen-mark.md) / [ADR-0422](../../../documents/adr/0422-exported-html-keeps-only-what-was-chosen.md) / [ADR-0712](../../../documents/adr/0712-export-delivery-is-base64-json.md) / [ADR-0713](../../../documents/adr/0713-sidecar-file-names-are-content-hashes.md)。

**利用者ファイル配信の CSP は拡張子で3通り。HTML だけ `allow-scripts` を足し、`allow-same-origin` は付けない**（2026-10-19）。`/files/` と `/zip_cache/` は `serve.go` で `withUserContentSecurityHeaders`（`utils.go`）を通り、判定は純関数 `userContentSecurityPolicy` の1箇所: `.html` / `.htm` / `.xhtml` は `sandbox allow-scripts allow-downloads allow-modals`、`.pdf` は CSP 無し（sandbox の opaque origin で Chrome の内蔵 PDF ビューワが止まる）、それ以外（`.svg` を含む）は `sandbox`、`nosniff` は全部。セッションクッキーは JS が `document.cookie` で書いていて HttpOnly ではないので、**`allow-same-origin` を足すと取り込んだ HTML のスクリプトが gkill のオリジンでセッションIDを読める**（画面は普段どおり動くので気付けない）。`allow-top-navigation` / `allow-popups-to-escape-sandbox` / `allow-forms` も足さない。拡張子は `r.URL.Path`（デコード済み）を小文字化して見る。**MCP の file-link 配信（`mcp/http_transport.go`）は HTML も `sandbox` のままで、意図して違えてある**（`// Mirrors:` コメント）。守るテストは `handle_file_serve_test.go` の `TestFileServeSetsSecurityHeaders` と `handle_zip_cache_file_serve_test.go` の `TestZipCacheFileServeSetsSecurityHeaders`（同じ表。期待値は定数を参照せず文字列で書く）、実ブラウザでの動作は `e2e/user-content-sandbox.spec.ts`。なぜ安全と言えるか・残るリスク・却下案（別ポート配信・ダウンロード強制・SPA 内 iframe）は [ADR-0711](../../../documents/adr/0711-user-html-runs-scripts-in-opaque-origin.md)。

**利用者入力URL・そのページが指す og:image / #landingImage の取得は必ず `api/safefetch` を通す**（指摘 H-04）。`safefetch.GetCapped`（scheme検査・`Dialer.Control` での接続先IP検証・サイズ上限）と `safefetch.CheckImageDimensions`（`image.DecodeConfig` でデコード前に総ピクセル数を検査）で SSRF・無制限read・展開すると巨大になる画像を防ぐ。`dao/reps/ur_log.go` の getBody/getFavicon/getImageOG/getAmazonImage と `gkill_server_api` の `httpGetBase64Data`（ブックマークレット）が利用。デフォルトは private 拒否（loopback/RFC1918/link-local(メタデータ)/multicast/unspecified）。`http.Get` を新しく直接書かないこと。守るテストは `api/safefetch/safefetch_test.go`。 文字列検査では守れない理由（DNSリバインディング）は [ADR-0704](../../../documents/adr/0704-safefetch-for-user-urls.md)。

`GetCapped` は 2xx 以外を `*safefetch.HTTPStatusError`（状態コード付き）で返す。ブックマークの追加・編集は、取得できなかった理由（時間切れ・状態コード・接続できない）を警告 MSG000106 の文に足す（`urlog_page_not_fetched.go`。`errors.As` だけで分け、エラーの文字列は見ない。分からなければ足さない）。

**型別 `GetXxx(id, nil)` は最新版を返す**（指摘 H-07）。`dao/reps` の各 `*_repository_sqlite3_impl.go` / `*_repository_cached_sqlite3_impl.go` の単体取得は `onlyLatestData := query.OnlyLatestData`（`false` 固定にしない。`GenerateFindSQLCommon` はこの引数しか見ない）と `slices.MaxFunc(UpdateTime)`（`&xxx[0]` を返さない）で最新版を選ぶ。`GkillRepositories.GetKyou` はアドレス表 nil でも panic しない（プラグインKyou・追加直後の記録）。守るテストは `get_typed_latest_version_test.go` / `gkill_repositories_get_kyou_test.go` / `rows_err_check_test.go`。

**外部URLを取る新規コードや子goroutine内の index 参照に注意**: `strings.SplitN(x, ",", 2)` は末尾要素 `parts[len(parts)-1]` を取る（`[1]` を長さ未確認で参照しない。子goroutine内 panic は `recoverMiddleware` で受け止められずプロセスが異常終了する＝指摘 H-01）。ファイル書き込みは tmp+rename で、途中の状態が残らないように行う（Override で原本を破損させない＝M-03）。ZIP展開は件数・総展開量・圧縮比の上限つき（`handle_browse_zip_contents.go` の `maxZip*`＝M-04）。`http.Server` は `ReadHeaderTimeout`/`IdleTimeout`/`MaxHeaderBytes` を設定し、認証前ボディは `maxAuthBodyBytes` でキャップ（H-03）。全レスポンスに `securityHeadersMiddleware`（nosniff / X-Frame-Options / Referrer-Policy）。CLIサブコマンドは `InitGkillServerAPI` 失敗で `return`（nil panic 回避＝M-8）、CLIの自己発行セッションは `IsLocalAppUser=false`（最小権限）。ログインは非存在ユーザとパスワード誤りを同じ error_code + 文言に統一し、非存在時もダミー Argon2id を実行（ユーザ列挙対策＝S3-login）。

**レスポンスへ載る文章は端末固有の情報を伏せてから出す**（2026-08-24）。`GkillError.MarshalJSON` が `ErrorMessage` を `message.RedactEnvironmentSpecific` へ通し、ホームディレクトリのユーザー名（`C:\Users\〈ユーザー名〉` / `/home/〈ユーザー名〉/`）とメールアドレスをプレースホルダにする。**伏せるのは生成側ではなく marshal 側**（`ErrorMessage:` の代入は684箇所あり、そのうち `err.Error()` を埋めているのは4箇所。生成側で1つずつ包む方式は必ず足し忘れるし、新しいハンドラが同じ書き方をしても自動で載るのはこちらだけ）。`GkillError` でない文章——プラグイン診断の `last_error` と `typed_index.last_build_error`——は `handle_get_plugin_list.go` で明示的に通す。パスの**形は残す**ので `C:\Windows\System32\config\systemprofile` はそのまま通り、LocalSystem 起動でホームの場所が変わってしまう問題の診断は従来どおりできる。**サーバのコンソールログには適用しない**（端末に閉じた人間の診断チャネルで、リポジトリへ入る経路が無い）。守るテストは `api/message/redact_test.go` / `handle_get_plugin_list_test.go`。 なぜ書き手側の約束ではなく応答を出すところで伏せるのかは [ADR-0707](../../../documents/adr/0707-redact-environment-specific-strings.md)。

**利用者・別のプログラム・外のページが決められる値は、受け取る側で確かめる**（2026-12-15）。
- 「この PC から直接の要求か」は `isTrustedLocalRequest`（ループバック かつ 転送ヘッダが1つも無い。値は見ない）だけで決める。ログインのセッションのフラグ `IsLocalAppUser` も「ローカルアクセスのみ許可」（`filterLocalOnly`）もこれを使う。`isLoopbackRemoteAddr` だけに戻すと、同じ PC の上のトンネル越しに外から来た人を通す。例外は `POST /api/login` だけ（`isRelayedLoginRequest`。HTTP の MCP の OAuth が 127.0.0.1 から `X-Forwarded-For` 付きで中継する。拒むとデフォルトの設定で HTTP の MCP にログインできない）。**PC の上の操作を許す API（`open_file` / `open_directory`）はセッションのフラグだけを見ず、`isLocalAppRequest` を通す** —— フラグはログインのときに1度付くだけなので、前のバージョンが付けたフラグやほかの経路の要求を見分けられない
- ブックマークの URL は `reps.IsAllowedURLogURL` を通す。保存の経路は usecase（Web・MCP）・`kftl_urlog.go`・ブックマークレットの3つで、URLog を保存する経路を足したら必ず呼ぶ。**更新は URL を変えるときだけ確かめる**（無条件に確かめると、前に保存された `javascript:` などの記録を編集も削除もできなくなる。実際にそうなった）。外へ取りに行く前の検査は `FillURLogFieldSkipping` の中の1か所。画面の側（`urlog-openable-url.ts`）も http / https の絶対 URL だけをリンクにする
- Web Push の送り先は `gkill_notification.ValidateEndpoint` を通し、送るときは `TargetsToSend`（重複を除き、上限まで）で選んだ行へ `NewPushClient`（safefetch・リダイレクトに従わない）で送る。登録は `notificationTargetMutex` の中で「数える → 足す → 古い行を消す」を行い、同じ送り先なら置き換え、異なる送り先は1人 `MaxTargetsPerUser` 件まで（今の公開鍵の行だけを数える）
- `GKILL_PPROF_ADDR` はループバックのときだけ待ち受ける（認証が無く、ヒープの中身を出すため）
- ffmpeg / ffprobe の入力には `-protocol_whitelist`（`ffmpegInputProtocols`）と `-format_whitelist`（`ffmpegInputFormats`）を必ず両方付ける。プロトコルだけだと、動画の名前を付けた DASH や concat の一覧で、記録保管場所の外の動画の絵を取り出せる。**動画・画像の拡張子を足したら `ffmpegInputFormats` も見直す**（漏れた形式はエラーが出ないままサムネイルが作れなくなる）。守るテストは `idf_ffmpeg_input_formats_test.go`
- vips は `vipsThumbEnv` の環境変数で起動する（`VIPS_BLOCK_UNTRUSTED=1`。ImageMagick・PPM・CSV など、libvips が信頼できない入力向けではないとする読み込みを使わない）。vips は拡張子ではなく中身で形式を決めるので、拡張子の確認では止まらない。HEIF（HEIC・AVIF）は信頼済みの読み込みなので止まらない（HEIC を読めるかは、vips に HEVC の部品が入っているかで決まる）。守るテストは `idf_thumb_vips_test.go`

却下案は [ADR-0716](../../../documents/adr/0716-close-local-trust-gaps-and-user-controlled-destinations.md) と [ADR-0717](../../../documents/adr/0717-local-only-rejects-relayed-requests-except-login.md)。

**待受のデフォルトはループバック限定。デフォルト値は `server_config` の定数1組から取る**（2026-09-14）。初回起動で自動生成されるサーバ設定は `Address = server_config.DefaultListenAddress`（`127.0.0.1:9999`）・`IsLocalOnlyAccess = server_config.DefaultIsLocalOnlyAccess`（true）で、初回起動ブロック（`gkill_server_api.go`）と DAO のデフォルトマップ（`serverConfigDefaultValue`）の両方がこの定数を使う。**デフォルト値をどちらかにリテラルで書かないこと** —— 2026-09-14 まで初回起動ブロックは `":9999"` + 許可なし、DAO 側は `IsLocalOnlyAccess=true` と食い違っており、実際のデフォルト（初回起動ブロック）が全インターフェース待受だった。人生記録を保存するアプリなので、起動しただけで LAN の第三者から届く状態にしない。LAN の他端末から使うのはサーバ設定画面で「アドレス」と「ローカルアクセスのみ許可」を開く明示操作。**既存の `server_config.db` は移行も拒否もしない**（旧デフォルトのまま LAN で使っている環境が接続できなくなる。設定を直す CLI が無いので自力復旧できない）。`--address` は設定 DB を書き換えない実行時上書きなので、E2E（空きポート）はデフォルトに依存しない（Android 同梱サーバは 2026-09-24 から上書きせず ServerConfig に従う。[ADR-1104](../../../documents/adr/1104-android-server-follows-server-config.md)）。TLS 無しで非ループバック待受のときの起動時警告（`close.go` の `printInsecureBindWarning`）はそのまま。守るテストは `close_bind_address_test.go` / `gkill_server_api_test.go` の `TestNewGkillServerAPI_FirstRunDefaultsAreLocalOnly` / `dao/server_config/server_config_dao_sqlite3_impl_test.go` の `TestGetDefaultServerConfigUsesListenDefaults`。却下案は [ADR-0708](../../../documents/adr/0708-local-only-listen-by-default.md)。

**初回登録の期限切れのトークンは、同じ端末から開いたときだけ出し直す**（2026-12-30、[ADR-0725](../../../documents/adr/0725-renew-expired-first-registration-token-on-open.md)）。`utils.go` の `ifRedirectResetAdminAccountIsNotFound` が、アカウントが `admin` だけでパスワードが未設定、かつトークンが期限切れのときに出し直して登録画面へ送る（スマートフォンでは `reset_password` を実行できず、登録できないままになっていた）。守ること: **(1)** 出し直しは `isTrustedLocalRequest` の判定の**後**に置く（前に置くと、画面には何も出ないまま、外からの要求で DB が書き換わる）、**(2)** 期限内のトークンは変えない（先に開いた登録画面と、標準出力に出した URL が使えなくなる）、**(3)** ロックを取ってから読み直す（並んで開くと、先に送った利用者のトークンが無効になる）、**(4)** ほかのアカウントがあるときは出し直さない、**(5)** トークンをログに出さない。守るテストは `first_registration_redirect_test.go`。

**IDFスキャンの一時停止は参照カウント**（指摘 M-02）。`SetSkipIDF(true/false)` は共有 `*bool` ではなく `*atomic.Int64` を増減し「カウント>0 で skip」。重なるアップロード（と UpdateCache）が互いのフラグを書き換え合って watcher が動き出す/変更を取りこぼすのを防ぐ。カウントが0へ戻ったときだけ catch-up スキャンを1回キックする（`UpdateCache` の Add(-1) では catch-up しない。監視を有効にした rep で catch-up すると、索引へ足した書き込みで次の更新が予約され、余分なリビルドがもう1回走るため。`SetSkipIDF` はアップロードハンドラからしか呼ばれず watcher から再入しない）。

### ログレベル（2026-08-30）

**デフォルトのログレベルは `error`。** `--log` を付けなくても `gkill_error.log` に出る。
以前のデフォルトは `none` で、本番サービスのログファイルは全部0バイトだった。
「`gkill_error.log` に出ていなければ起きていない」と言えることが前提になっている。

**レベルは事象の重さで決める。判断は次の2つの軸をこの順で見る**（基準は [ADR-1001](../../../documents/adr/1001-log-level-by-severity.md)）:

1. **そのエラーは呼び出し元へ返るか。** 返る（`return err` / `gkillErrors` に積んで `return`）なら
   応答の `errors` に載り、`writeErrorStatus` が出口で1行出すので奥の処理は **Debug でよい**
   （同じ失敗を2回 Error で書かない）。返らない（ログして継続・`defer` 内・goroutine 内）なら
   **そのログが唯一の記録なので Debug 禁止**。結果の一部が欠けるだけなら Warn、データが破損する・機能が止まるなら Error。
2. **原因が利用者側か、サーバ側か。** 入力・認証・認可・レート制限は Warn 以下（`gkill_error.log` を
   未ログインのアクセスで埋めない）。ディスク・DB・プロセス・設定は Error。

**失敗したリクエストの1行は `writeErrorStatus(ctx, w, response.Errors)` が出す。**
レベルはステータスから自動的に決まる（5xx=Error / 401・403・429=Warn / その他4xx=Debug。呼び出し側の中断
`reason=canceled` だけの 5xx は Debug）。行には `error_codes` に加えて `reasons` と `causes`（`GkillError.Cause` の文面）が載る
ので、奥の処理のログが Debug でも原因はここで追える。
新しいハンドラは `writeErrorStatus(r.Context(), w, response.Errors)` の形で書くこと
（`response_status_guard_test.go` がエンコード行の直前にあることを自動チェックする）。
アクセスログのミドルウェアは `Access` のまま触らない（レベルを可変にすると `gkill_access.log` の記録に漏れが出る）。

**メッセージに操作名を入れる。** `slog.Log(ctx, gkill_log.Debug, "error", "error", ...)` の形は禁止
（メッセージでの集計もアラートも作れない）。直前の `fmt.Errorf("error at XXX ...")` の操作名を
メッセージへ移す。値は `fmt.Sprintf("%q", ...)` で包む（CodeQL の log-injection バリアがこの形）。

**`log.Fatal` を使わない。** 標準ロガーの stderr へ書くだけで `gkill_error.log` に残らない。
`gkill_log.Fatal(msg, err)` を通すこと（例外は `gkill_log.Init` 自身のレベル不正だけ。ルータがまだ無い）。

守るテスト: `main/common/gkill_log/log_level_source_scan_test.go`（内容の無いメッセージ・defer Close の
対象別レベル・無視の検出）/ `gkill_server_api/response_status_log_test.go`（ステータス→レベル）。

**テストの rep 名・タグ名・時刻は架空の値で書く。** rep 名は `Box_TestPC_20240101` のような Test 系の名前と切りのよい日付、タグは `TagA`、利用者 ID は `testuser`、`time.Date(...)` は秒 0。実環境の rep 名や実データの時刻をコピーしない（線引きは gkill-docs「実データ由来の値の線引き」）。

## 関連スキル

- [gkill-find-query](../gkill-find-query/SKILL.md) — `FindQuery` の null の意味（Go/TS/MCP の3実装共通）
- [gkill-plugin](../gkill-plugin/SKILL.md) — プラグイン rep のアダプタ・プロセスの起動と終了（`dao/reps/plugin_*.go`）
- [gkill-cli-ops](../gkill-cli-ops/SKILL.md) — 派生キャッシュのユーザー別ディレクトリと CLI の自己発行セッション
- [gkill-mobile](../gkill-mobile/SKILL.md) — KFTL 送信の再送の重複を防ぐキー（`handle_submit_kftl_text.go`）

## 詳しい設計と却下案（ADR）

- [ADR-0101 rep名の絞り込みはキャッシュの後で](../../../documents/adr/0101-filter-rep-after-cache.md)
- [ADR-0102 rep名を SQL の WHERE へ降ろさない](../../../documents/adr/0102-no-rep-name-in-sql.md)
- [ADR-0103 タグ絞り込みの方式を切り替える数は32](../../../documents/adr/0103-tag-filter-threshold-32.md)
- [ADR-0104 RelatedTagIDs は NoTags のときだけ](../../../documents/adr/0104-related-tag-ids-only-for-no-tags.md)
- [ADR-0105 FindQuery.IDs のチャンク分割](../../../documents/adr/0105-chunk-find-query-ids.md)
- [ADR-0107 ReKyou ターゲット解決のメモ化](../../../documents/adr/0107-memoize-rekyou-target-resolution.md)
- [ADR-0115 リポストのワード委譲は参照先IDに絞る](../../../documents/adr/0115-narrow-repost-word-delegation-to-target-ids.md)
- [ADR-0117 検索の後半の処理とプラグインの読み取りを、返る記録を変えずに減らす](../../../documents/adr/0117-narrow-reads-without-changing-results.md)
- [ADR-0131 全タグの読み取りは要る列だけにし、記録に付ける打刻は期間に重なるものだけを読む](../../../documents/adr/0131-read-only-needed-tag-columns-and-timeis-range.md)
- [ADR-0133 プラグインの本文は、開いたときに見えている文字を意味検索の対象にする](../../../documents/adr/0133-search-plugin-contents-as-displayed.md)
- [ADR-0135 プラグインの本文に埋め込まれた画像も意味検索の対象にする](../../../documents/adr/0135-search-images-embedded-in-plugin-contents.md)
- [ADR-0138 タグの読み取りと本検索は、先に範囲が決まるほうの結果でもう一方を絞る](../../../documents/adr/0138-narrow-tags-and-main-search-by-each-other.md)
- [ADR-0139 画面から同時に届いた重い検索は、届いた順に1本ずつ実行する](../../../documents/adr/0139-run-heavy-searches-in-turn.md)
- [ADR-0801 性能判定は allocs で（ns/op ではなく）](../../../documents/adr/0801-perf-judge-by-allocs-not-ns-op.md)
- [ADR-1001 ログレベルは事象の重さで決める](../../../documents/adr/1001-log-level-by-severity.md)
- [ADR-0201 追記専用 DAO](../../../documents/adr/0201-append-only-dao.md)
- [ADR-0202 キャッシュ再構築は実DBが変わったときだけ](../../../documents/adr/0202-rebuild-cache-only-on-db-change.md)
- [ADR-0203 書き込み後のキャッシュ反映は要素数ではなく構築時の CachedReps で判定する](../../../documents/adr/0203-write-through-cache-not-reps-count.md)
- [ADR-0204 journal_mode は DELETE のまま](../../../documents/adr/0204-keep-journal-mode-delete.md)
- [ADR-0205 unixepoch 式インデックス](../../../documents/adr/0205-unixepoch-expression-index.md)
- [ADR-0206 threads.Go を入れ子にしない](../../../documents/adr/0206-no-nested-threads-go.md)
- [ADR-0207 URLog サムネイルをキャッシュから除外](../../../documents/adr/0207-exclude-urlog-thumbnail-from-cache.md)
- [ADR-0208 Git リポジトリ判定は os.Stat で](../../../documents/adr/0208-git-repo-detect-by-os-stat.md)
- [ADR-0210 最新版アドレス表の rep 名は行ごとの実rep名](../../../documents/adr/0210-latest-data-address-uses-row-rep-name.md)
- [ADR-0218 `/api/get_kyou` のバージョン履歴はキャッシュ rep を順に調べて集める](../../../documents/adr/0218-get-kyou-histories-via-cached-reps.md)
- [ADR-0219 commit_tx は1つの SQLite トランザクション](../../../documents/adr/0219-commit-tx-is-one-sqlite-transaction.md)
- [ADR-0220 SQLite の 'localtime' は libc のゾーンで決まる](../../../documents/adr/0220-sqlite-localtime-follows-libc-zone.md)
- [ADR-0221 Git コミットログのキャッシュは、構築済みなら、見つからない ID で元のリポジトリを探しに行かない](../../../documents/adr/0221-git-cache-miss-does-not-fall-back-to-raw-walk.md)
- [ADR-0222 静止画のサムネイルは vips があれば CLI で作り、無ければ Go → ffmpeg で作る](../../../documents/adr/0222-thumbnail-prefers-vips-cli-then-native-then-ffmpeg.md)
- [ADR-0226 サムネイルに縦横比を保つ fit を足し、デフォルトの中央切り抜きは変えない](../../../documents/adr/0226-thumbnail-fit-mode-keeps-aspect-ratio.md)
- [ADR-0227 互換動画の「変換不要」も判定の世代つきでディスクにマークを残す](../../../documents/adr/0227-persist-no-compat-video-verdict-on-disk.md)
- [ADR-0223 消えた rep のDBファイルを空のDBとして作り直さない](../../../documents/adr/0223-never-recreate-a-missing-rep-db.md)
- [ADR-0225 新規の DB のバージョンの行は、同時に開いた別の接続と競合しても失敗しないように書き、起動を待つ側は書かない](../../../documents/adr/0225-schema-version-row-tolerates-concurrent-open.md)
- [ADR-0229 最新版アドレス表の読み直しは、表への書き込みの世代が変わったときだけ行う](../../../documents/adr/0229-latest-data-address-refresh-skips-by-write-generation.md)
- [ADR-0230 検索の行の読み出しで同じ値の文字列を1つにまとめ、後処理は入力の map をその場で書き換える](../../../documents/adr/0230-cut-search-memory-by-interning-and-in-place-maps.md)
- [ADR-0231 ワード検索の候補をキャッシュ表の rowid で結んだ FTS5 の索引で絞る](../../../documents/adr/0231-word-search-fts5-candidates-by-rowid.md)
- [ADR-0235 UpdateCache が最新版アドレスを集めるのは、中身が変わった rep だけ](../../../documents/adr/0235-collect-latest-data-addresses-only-from-changed-reps.md)
- [ADR-0236 リポストとリポストタスクのキャッシュも、DB が変わった回に1度だけ作り直す](../../../documents/adr/0236-reposts-use-the-same-change-detection.md)
- [ADR-0237 キャッシュ表の更新では、元の DB と違う行だけを書く](../../../documents/adr/0237-write-only-different-rows-to-cache.md)
- [ADR-0232 元データが無くなったキャッシュを30日の猶予を置いて自動で消す](../../../documents/adr/0232-remove-unused-caches-after-30-days.md)
- [ADR-0701 パスワードは Argon2id](../../../documents/adr/0701-argon2id-password-storage.md)
- [ADR-0702 共有の所有者はセッションから](../../../documents/adr/0702-share-owner-from-session.md)
- [ADR-0703 共有ファイル認可はクエリ再評価で](../../../documents/adr/0703-shared-file-authz-by-query.md)
- [ADR-0704 利用者URLは safefetch 経由](../../../documents/adr/0704-safefetch-for-user-urls.md)
- [ADR-0705 派生キャッシュはユーザー別ディレクトリ](../../../documents/adr/0705-per-user-derived-cache-dir.md)
- [ADR-0707 端末固有の文字列は応答に載せる直前に伏せる](../../../documents/adr/0707-redact-environment-specific-strings.md)
- [ADR-0708 待受のデフォルトはループバック限定](../../../documents/adr/0708-local-only-listen-by-default.md)
- [ADR-0716 「この PC の利用者」のフラグと、利用者が決められる送り先・URL・待受](../../../documents/adr/0716-close-local-trust-gaps-and-user-controlled-destinations.md)
- [ADR-0717 「ローカルアクセスのみ許可」も転送ヘッダを見て拒み、例外はログインの中継だけ](../../../documents/adr/0717-local-only-rejects-relayed-requests-except-login.md)
- [ADR-0718 認証のセッションとアカウントの引き当ては、DB が変わるまで覚えて使い回す](../../../documents/adr/0718-remember-session-lookups-until-auth-dbs-change.md)
- [ADR-0725 初回登録のリセットトークンが期限切れなら、同じ端末からトップを開いたときに出し直す](../../../documents/adr/0725-renew-expired-first-registration-token-on-open.md)
- [ADR-0726 「ローカルアクセスのみ許可」の値は、サーバ設定の DB が変わるまで覚えて使い回す](../../../documents/adr/0726-remember-local-only-setting-until-server-config-changes.md)
- [ADR-0727 共有と HTML 出力に付ける打刻は、条件のタグに合い、一覧の記録と時刻が重なるものだけにする](../../../documents/adr/0727-attached-timeis-only-what-the-page-shows.md)
- [ADR-0728 ファイルの記録の名前が rep のフォルダの外を指していたら、そのファイルを読まない](../../../documents/adr/0728-never-read-files-outside-the-rep-folder.md)
- [ADR-0710 `errors` / `messages` は成功時も `[]`、`error_kind` と `reason` を載せる](../../../documents/adr/0710-error-kind-and-reason-on-the-wire.md)
- [ADR-0711 利用者の HTML ファイルは opaque origin のままスクリプトだけ許す](../../../documents/adr/0711-user-html-runs-scripts-in-opaque-origin.md)
