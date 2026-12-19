# ADR-0117: 検索の後半の処理とプラグインの読み取りを、返る記録を変えずに減らす

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-04 |
| Sources | `.claude/skills/gkill-go-backend/SKILL.md`「付随テキストの ID での再検索は利用者の期間をコピーする。`PeriodOfTime`・ForMi・playing_time はコピーしない:」 / `.claude/skills/gkill-go-backend/SKILL.md`「地図条件の GPS は本検索と並行に読む。GPX のパース結果は上限付きの表に持ち、LRU にしない:」 / `.claude/skills/gkill-plugin/SKILL.md`「AI 会話プラグインの FindKyous は、期間と ID を SQL に渡し、語が無ければ本文を読まない。Go の判定は残す:」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/find_filter.go` / `src/server/gkill/dao/reps/gps_log_repository_gpx_dir_impl.go` |

## Context

ADR-0115・ADR-0116 で、グラスの音声アシスタントの主な使い方（語 + `data_types` + 期間）は1秒未満になった。
遅いまま残ったのは次の2つで、どちらも「結果に残らないものを読んでいる」時間だった。

- **`data_types` の無い語だけの検索。** 本検索の大半は AI 会話プラグイン（chatgpt・claude.ai・gemini・claudecode）で、
  検索のたびに全メッセージの本文を SQLite から読んで Go で期間・ID・語を判定していた。加えて、語が付随テキストに当たった
  記録の ID での引き直し（`text_id_search`）が**期間なし**で全 rep を引き、チャンクごとに AI 会話プラグインがまた全本文を読んでいた。
- **地図条件の検索**（「ここに来たとき」。グラスは位置を取って `map_*` で引く）。位置の絞り込みは本検索の後に続けて行うので、
  GPS の読み込み（GPX を毎回パース。期間が無いと全ファイル）が後処理の半分ほどを占めた。語の無い検索なのに、
  本検索では AI 会話プラグインが全本文を読んでいた。

## Decision

方針は ADR-0115・ADR-0116 と同じ: **返る記録を1件も変えずに、読まなくてよいものを読まない。** 次の4つを入れる。

1. **付随テキストの ID 引き直しに、利用者の期間（`CalendarStartTime` / `CalendarEndTime`）をコピーする**
   （`findKyous` の `matchTextFindByIDQuery` と除外語 (B) の `excludeQuery`。判定は `textIDSearchCalendar`）。
   SQL の期間判定は秒の切り捨て同士で、その後の Go の判定（`sortAndTrimKyousMap` → `newKyouTimeFilter`）の結果をすべて含む。
   最新版の副問い合わせには期間が掛からないので、古いバージョンに入れ替わることもない。
   `PeriodOfTime` と、ForMi・playing_time の条件があるときの期間はコピーしない（却下案を参照）。
2. **地図条件の GPS の読み込みを本検索と並行に実行する**（`startGPSLogLoadForMapFilter`。結果はバッファ付きのチャネルで
   `filterLocationKyous` へ渡す）。読む期間は同じ `FindQuery` から同じ規則（`mapFilterGPSWindow`）で決めるので、点の集合は変わらない。
3. **GPX のパース結果を、ファイルのサイズと更新時刻をキーにメモリへ持つ**（`gps_log_repository_gpx_dir_impl.go` の `readGPXFile`）。
   どちらかが変われば読み直し、消えたファイルの分は捨てる。点の総数に上限 `maxCachedGPXPoints` を設け、超える分は表に載せずに
   毎回パースする（`GPSLog` は1点 40 バイト。コード由来: `time.Time` 24 ＋ `float64`×2。上限いっぱいで約 80 MB）。
4. **AI 会話プラグイン4本の `GetMessages` に期間と ID を渡し、語（肯定語・除外語）が無ければ本文を読まない**
   （各プラグインの `message_query.go`）。**Go の判定（`kyousOfMessages`）は残す**。SQL は読む量を減らすだけ。
   関連時刻 0 の行を Go は西暦1年として扱うので、終了が1970年より前なら終了の条件を SQL に載せない。
   ID が多すぎる指定（`maxSQLIDs` 超。gkill は `maxIDsPerFindQuery` 件ずつ送る）も SQL に載せない。

## Rejected alternatives

- **付随テキストの引き直しに `PeriodOfTime`（時間帯）もコピーする** — SQL は SQLite の `'localtime'`、Go は `time.Local` で
  判定していて、Android でだけ両者が食い違う。SQL で先に除外すると、Go なら残る記録が消える。

- **ForMi・playing_time の条件があるときも期間をコピーする** — Mi の代表の選び方（5つの SELECT の行のどれを残すか）と期間の判定が
  本検索とは別の経路で、引き直しに期間を掛けると代表が入れ替わりうる。今までどおり何もコピーしない。

- **地図条件を時間帯に直して本検索の条件にする** — 同じ ID に複数の行を持つ型（TimeIs の終了、Mi の5つの SELECT、playing_time・ForMi の
  代表選び）では、`kyous[0]` が変わって結果が変わる。後処理の判定を残したまま並行に読むだけにした。

- **GPX の表を LRU（使っていないものから追い出す）にする** — 期間の無い地図条件は全ファイルを順に読むので、上限を超える量が
  あると毎回すべてが入れ替わり、1件も当たらなくなる。上限に達したら新しいファイルを載せないだけにした（遅くなるのは上限を超えた分だけで、結果は同じ）。

- **プラグインの判定を SQL だけにする（Go の判定を消す）** — SQL の期間比較は秒の整数で、秒未満の境界や関連時刻 0 の扱いが
  Go と違う。上位集合で読み、最終の判定は今と同じ式で行うほうが、等価であることをテストで言い切れる。

- **プラグインが本文をメモリに常駐させる** — `data_types` の無い語だけの検索で、期間の無い本検索が本文を読む分はこれで消えるが、
  プラグインのプロセスが本文の量だけメモリを持ち続ける。今回は見送った。

- **起動時の事前読み込み・常駐ビルダーを起動しすぎないようにすること** — 初回の遅さは減るが、結果を変えない読み取りの削減とは別の変更。今回は見送った。

## Consequences

- 付随テキストの引き直しは、利用者の期間の外の記録を引かなくなる。語だけの検索（期間なし）では効果がない。
- 地図条件の検索で、GPS の読み込みが本検索と同時に進み、待ち時間に表れにくくなる。処理ごとの時間の行に `gps_wait`（受け取りで待った時間）と
  `gps_load`（裏で読んだ時間）が出る。地図条件のある検索では、本検索と GPS の読み込みが同時に rep を読む。
- GPX フォルダの rep は、パースした点を上限までメモリに持ち続ける。rep の作り直し（`reload_repositories`）で表も捨てられる。
  書き換えたファイルは、次に読むときサイズか更新時刻が変わっていれば読み直す（同じサイズで更新時刻も同じに書き戻した場合は古い点を返す）。
- **AI 会話プラグインは、バイナリを作り直して配り直すまで旧経路のまま動く**（結果は同じで、遅いだけ）。
  Kyou を作るのに本文を使い始めたら、語が無いときに本文を読まない分岐（`skipText`）を見直すこと。
- `pluginKyouMatchesQuery` が返った Kyou 1件ごとに ID の集合を作り直していたのを、呼び出しごとに1回にした（`newPluginKyouMatcher`。結果は同じ）。

## Evidence

- 開発用の検証環境（実データのコピー）で、ADR-0116 と同じ質問セット（8問・各2回。問数はスクリプト由来）の返す ID 列・
  `total_count`・`remaining_count` は変更の前後で全部一致した。サーバ側の処理ごとの時間の行では:
  - 地図条件・期間なしの検索は3秒前後 → 2秒弱（2回目は GPX の表から取れて、GPS の読み込みはほぼ0になった。検索の後の絞り込みも数分の1）。
    地図条件・期間ありは1秒前後 → 1秒未満
  - 語だけの検索（期間なし）の付随テキストの引き直しは、半秒ほど → その数分の1（ID を SQL に渡した AI 会話プラグインが全本文を読まなくなった）
  - **本検索の時間はほとんど変わらなかった。** 語の無い検索で AI 会話プラグインが本文を読まなくなっても、期間の無い本検索は1〜2秒のまま
    （内訳は未調査。本文の常駐を見送った理由は Rejected alternatives）
- テスト: 付随テキストの引き直しで期間をコピーした結果とコピーしない結果が、秒未満の境界・同じ記録の複数バージョン・削除済みを含めて一致すること、
  地図条件の結果（期間あり・開始だけ・期間なし・半径0）がキャッシュ ON/OFF で期待どおりなこと、GPX の表で上限を超えても・
  ファイルを書き換えても、破損させても、消しても返る点が変わらないこと、AI 会話プラグイン4本で以前の経路（全件を本文込みで読んで Go で絞る）と
  期間・ID・語の組み合わせの結果が一致すること。
- 並行に走ることは、GPS の rep と本検索の rep が互いの合図を待ち合うスタブで毎回同じ結果になるように確かめる（順番に実行していれば時間切れで失敗する）。

## Related tests

- `src/server/gkill/api/find_filter_text_id_calendar_test.go`
- `src/server/gkill/api/gkill_server_api/get_kyous_text_id_calendar_test.go`
- `src/server/gkill/api/find_filter_location_parallel_test.go`
- `src/server/gkill/api/gkill_server_api/get_kyous_map_filter_test.go`
- `src/server/gkill/dao/reps/gps_log_repository_gpx_dir_cache_test.go`
- `src/plugins/gkill_plugin_chatgpt/find_kyous_sql_test.go`
- `src/plugins/gkill_plugin_claudeai/find_kyous_sql_test.go`
- `src/plugins/gkill_plugin_gemini/find_kyous_sql_test.go`
- `src/plugins/gkill_plugin_claudecode/find_kyous_sql_test.go`
