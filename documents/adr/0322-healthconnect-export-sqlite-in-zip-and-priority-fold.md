# ADR-0322: ヘルスコネクトの書き出しは、ZIP の中の SQLite を一時ファイルへ展開して読み、アプリの重なりは優先順位で時間区間ごとにまとめる

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-04 |
| Sources | `.claude/skills/gkill-plugin/SKILL.md`「プラグイン一覧と実測仕様」 / `documents/reverse/plugin-system.md`「取り込み元の ZIP — sdk.OpenSources」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/plugins/gkill_plugin_healthconnect/extract.go`（`extractSnapshot` / `cleanupExtractDirs`） / `src/plugins/gkill_plugin_healthconnect/priority.go`（`foldByPriority` / `strictRank` / `looseRank`） / `src/plugins/gkill_plugin_healthconnect/cache.go`（`syncSnapshots` / `foldSeries` / `prune`） / `src/plugins/gkill_plugin_healthconnect/builder.go`（`build` の `allowRemoval`） |

## Context

Android のヘルスコネクトに溜まる歩数・睡眠・心拍・体重などを gkill のタイムラインと推移グラフ（Dnote）で見たい。
ヘルスコネクトの設定の「データの書き出し」は、**SQLite の DB（`health_connect_export.db`）1本を ZIP に包んだもの**を作る。
書き出しは毎回データ全体を含み、週ごとに別のフォルダ（`HealthConnect_<端末>_<日付>/`）へ並べて置く運用になる。

既存のプラグインと違う点が3つある。

- **ZIP の中身が SQLite。** これまでの ZIP 直読み（ADR-0303 / ADR-0310）は中身が CSV や JSON で、先頭から順に読めた。SQLite は ZIP の中を直接開けない
- **同じ時間帯に複数のアプリが同じ値を書いている。** 実物の書き出しでは、歩数・距離をスマホ本体の歩数計・Fitbit・Google Fit の最大3系統が重ねて書いており、単純に足すとヘルスコネクト自身の集計の2〜3倍になる日があった。総消費カロリーも2倍前後になる
- **ヘルスコネクト自身が重なりの解き方を持っている。** アプリごとの「データの優先順位」（`health_data_category_priority_table`）があり、ヘルスコネクトの集計（AOSP の `PriorityRecordsAggregator`）は、全記録の境界で時間を区切り、区間ごとに優先順位の最も高い記録を1つだけ採って、重なった長さで按分して足す

時刻はすべてゾーンオフセット付きで入っているので、`time.Local` や tzdata に頼らずに現地の日を決められる。

## Decision

- **DB はキャッシュフォルダの `extract/<pid>/` へ少しずつ書き出して展開し、読み終えたらすぐ消す。**
  - 展開の前に先頭16バイトで SQLite のヘッダを確かめる。ZIP の CRC32 は読み切ったときに `archive/zip` が確かめ、合わなければ途中のファイルを消してエラーにする
  - 開くときは `mode=ro&immutable=1` と `query_only` で、ジャーナルや WAL を作らせない。消すときは `-journal` / `-wal` / `-shm` も消し、Windows でほかのプロセスが使用中のときに備えて数回やり直す
  - 構築を始めるとき、自分の pid のフォルダは無条件に消し、他の pid のフォルダは6時間を超えたものだけ消す（常駐ビルダと `generate_plugin_cache` が同時に動きうるため）
- **累積する値（歩数・距離・消費カロリー・階数・標高・活動の強さ）は、ヘルスコネクトと同じ方法（時刻順にたどる方法）でまとめる。**
  - 採る順はヘルスコネクトと同じ: カテゴリの優先順位 → `last_modified_time` が新しい → 開始が遅い → 終了が遅い →（最後に uuid）
  - 区間は採った記録の開始時のオフセットで見た現地の0時でさらに切り、日に振る
  - 長さ0の記録は、その時点で開いている記録のどれにも負けなければ値をそのまま足す
  - **優先順位の表に載っていないアプリの記録は数えない**（`strictRank`）。カテゴリの行そのものが無い（または空の）ときだけ、全アプリを同じ順位で扱う
- **心拍・安静時心拍・心拍変動・皮膚温は優先順位を使わず、全アプリの測定から日平均・最小・最大を出す。** 累積値ではないので、重なっても二重にはならない
- **睡眠・運動のセッションと、体重・体脂肪率・血圧の測定は、重複だけを除く。** 表に無いアプリは最下位として扱い（`looseRank`）、捨てはしない
  - セッション: 優先順位の高い順に採り、下位のセッションは長さの半分以上が採用済みと重なれば捨てる。睡眠は目覚めた日の記録にする
  - 測定: 違うアプリどうしで ±60 秒以内・値の差が許容幅以内のものを1件にまとめる。同じアプリの記録はまとめない（手動で直したものの可能性があり、どちらが正しいか決められないため）
- **書き出しの中身の識別子は DB エントリの `CRC32:Size`。** 同じ ZIP が何か所にあっても1つの書き出しとして1回だけ読む
- **(系列, 日) ごと・(測定やセッションの種類, 日) ごとに、一番新しい書き出しの値だけを使う。** 新しさは、ZIP の中の DB の時刻 → 書き出しの中の最新の `last_modified_time` → 識別子の順。新しい書き出しに無い日だけ古い書き出しの値を使う
  - まとめたあと、採用されなかった行を消して書き出しを `pruned=1` にする。毎週全量が増えるので、消さないと行数が書き出しの数の2乗で増える
  - 書き出しが1つでも消えたら、`pruned` の書き出しを全部読み直す（勝っていた書き出しが消えたときに値を戻すため）
- **取り込み元が丸ごと見つからない回は、取り込んだ書き出しを消さない**（`allowRemoval`）。スキャンがエラーで終わったとき、または書き出しが1つも見つからず指定のどれかが何にも当たらなかったときは、ファイルが消えたとみなさない
- **読めなかった書き出しは、設定を保存したときと `generate_plugin_cache` のときだけ読み直す。** 5分ごとの定期確認で、破損した ZIP を毎回展開し直さない
- **Kyou の ID は値・オフセット・書き出しを種に入れない UUIDv5。** 日別は `<系列キー>|<日付>`、測定とセッションは `<種類>|<ヘルスコネクトの uuid>`。優先順位や書き出しが変わっても ID が動かない
- **日別の記録の時刻は、その日の記録で最も多いオフセットで見た現地の正午。** バージョン（UpdateTime）は寄与した記録の `last_modified_time` の最大で、書き出しの時刻は使わない（値が同じでも毎週バージョンが変わってしまうため）
- **記録の名前はすべて「(ヘルスコネクト)」で終える。** Fitbit プラグインの「歩数」と推移グラフで混ざらないようにするため
- キャッシュのバージョンは3種類に分ける: `cacheSchemaVersion`（表の形。作り直す）・`ingestVersion`（読み方。全書き出しを読み直す）・`registryVersion`（名前・換算・桁。まとめ直すだけ）

## Rejected alternatives

- **全アプリの値を単純に足す** — 2〜3倍になる日がある
- **ADR-0312 の「1日1系統だけ採る」**（fitbit） — 時計を外していた時間や、そのアプリが書いていない時間帯のぶんが抜けて、足りない日が多くなる。ヘルスコネクトの書き出しには区間ごとの記録と優先順位がそろっているので、ヘルスコネクト自身と同じまとめ方ができる
- **表に無いアプリを「最下位」として累積値にも数える**（計画の段階ではこの案だった） — ヘルスコネクトの集計と合わなくなる。表に無いアプリは、利用者がヘルスコネクトの画面で「使わない」側に置いたものなので、ヘルスコネクトと同じく数えない。セッションと測定は「同じものが2つあるときにどちらを残すか」を決めるだけなので、表に無くても捨てない
- **`sqlite3_deserialize` でメモリに載せる** — 書き出し1つは数百 MB あり、スマホ（Termux）でそれをメモリに、しかも ZIP の展開バッファと二重に載せることになる
- **書き出しをずっと展開しておく** — 週ごとに数百 MB ずつ増え、元の ZIP と二重に容量を使う。中身の識別子が同じなら二度と読まないので、展開を残す意味が無い
- **展開を SDK の共通機能にする** — ZIP の中の SQLite を読むプラグインはまだこれ1本。2本目が出たら移す
- **`SourceSet.Exports()` / `ExportIDOf` で書き出しを決める** — Takeout 以外の名前の ZIP はフォルダ単位で世代を決めるので、同じ ZIP を2か所に置くと2つの書き出しになり、中身が同じかどうかを見られない
- **書き出しをまたいで足す・新しい書き出しで全部置き換える** — 前者は毎週の全量で値が書き出しの数だけ倍になる。後者は、新しい書き出しで端末を替えて古い日が消えたときにその日が無くなる
- **ID の種に値や書き出しを入れる** — 優先順位の変更や新しい書き出しのたびに ID が総入れ替えになり、利用者が付けたタグやテキストが全部外れる
- **本文 HTML（GetContentHTML）を作る** — `data_type` が kc / timeis の記録では、クライアントも MCP も本文を使わないので、作っても表示されない

## Consequences

- 総消費カロリーは、ヘルスコネクトのアプリの表示より小さい日がありうる。アプリは記録の無い時間を基礎代謝で埋めている可能性があるが、このプラグインは書かれた記録だけを足す
- 端末が2台あると、同じアプリの記録が1つの区間で競合し、片方の値が隠れることがある（ヘルスコネクトの集計と同じ振る舞い）
- 旅行した日は、日別の記録の正午がずれうる
- uuid を書き直すアプリでは、測定やセッションに付けたタグが外れうる
- 2GiB を超える DB は SDK のスキャンが読まない
- 取り込みは書き出し1つあたり数十秒〜数分かかり、常駐ビルダが裏で行う。取り込み中に別の書き出しの読み取りは止まらない
- 優先順位をヘルスコネクトの画面で変えても、新しい書き出しを置くまで gkill には反映されない（優先順位は書き出しの DB から読む）

## Evidence

- 実物の書き出しで、歩数・距離の記録はスマホ本体の歩数計・Fitbit・Google Fit の最大3系統が同じ時間帯に重なっていた。単純に足した値はヘルスコネクトの集計の2〜3倍の日があり、総消費カロリーは2倍前後だった
- 記録の時刻はゾーンオフセット付きで入っていた（念のため、欠けた記録はその書き出しで最も多いオフセットで補う）
- 運動の種類コードは platform の定数（Jetpack の定数とは値が違う）で、ウォーキングが 53 として入っていた
- 単位はエネルギーが cal、距離が m、体重が g、血圧が mmHg、体脂肪率が % だった
- 実物の書き出しを取り込んだ歩数・距離・総消費カロリー・活動消費カロリーの日別の値が、同じ規則を別実装（使い捨ての Python）で計算した値と全日で一致した

## Related tests

- `src/plugins/gkill_plugin_healthconnect/priority_test.go`（`TestFoldByPriorityTakesOneAppPerInterval` / `TestFoldByPriorityWithoutPriorityRowUsesAllAppsAndNewest` / `TestFoldByPrioritySplitsAtLocalMidnight` / `TestFoldByPriorityZeroLengthRecords` / `TestIngestPrioritySeriesUnits`）
- `src/plugins/gkill_plugin_healthconnect/snapshot_test.go`（`TestSnapshotsNewestWinsPruneAndRestore` / `TestSameExportInTwoPlacesIsReadOnce` / `TestErrorSnapshotIsRetriedOnlyOnRequest` / `TestMissingSourceKeepsIngestedSnapshots`）
- `src/plugins/gkill_plugin_healthconnect/extract_test.go`（`TestIngestSnapshotLeavesNoExtractedFiles` / `TestExtractSnapshotRejectsNonSQLite` / `TestExtractSnapshotRemovesPartialFileOnChecksumError` / `TestCleanupExtractDirs`）
- `src/plugins/gkill_plugin_healthconnect/sessions_test.go`（`TestDedupeSessionsByOverlapRatio` / `TestIngestSleepBreakdownOnWakeDay`）
- `src/plugins/gkill_plugin_healthconnect/measurements_test.go`（`TestDedupeMeasurementsAcrossAppsOnly`）
- `src/plugins/gkill_plugin_healthconnect/id_test.go`（`TestKyouIDsAreStable` / `TestDailyRecordAtNoonOfMostFrequentOffset`）
