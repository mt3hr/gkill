# ADR-0220: SQLite の 'localtime' は libc のゾーンで決まるので、Android では libc にも端末のゾーンを教える

| | |
|---|---|
| Status | Accepted |
| Date | 2026-09-16 |
| Sources | `.claude/skills/gkill-go-backend/SKILL.md`「SQLite の 'localtime' は Go の time.Local と独立に決まる」 / `.claude/skills/gkill-mobile/SKILL.md`「同梱サーバのタイムゾーンは Go と libc の両方に設定する」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/main/common/fix_timezone.go` / `src/server/gkill/dao/sqlite3impl/localtime_check.go` |

## Context

時間帯フィルタ（開始/終了/曜日）は2段階で判定する。SQL での絞り込みは `GenerateFindSQLCommon` が
`strftime('%H:%M:%S', datetime(列, 'unixepoch', 'localtime'))` を `"11:45:00"` のような文字列と比較して行を除外し、
Go での再判定は `find_filter.go` の `newKyouTimeFilter` が `RelatedTime.In(time.Local)` で再判定する。

`'localtime'` 修飾子は SQLite が libc の `localtime_r` に聞く値で、gkill の SQLite（modernc、musl を Go に移植したもの）は
`TZ` 環境変数 → `/etc/localtime` → どちらも無ければ UTC で決める。一方 Go の `time.Local` は Android では常に UTC
（`time/zoneinfo_android.go` の `initLocal`）なので、`main/common` の `fixTimezone` が `getprop persist.sys.timezone` で
直していた。ただし直していたのは Go 側だけだった。Android には `/etc/localtime` が無く `TZ` も未設定なので、
**SQL での絞り込みは UTC・Go での再判定は JST** という状態で動いていた。

12:00 JST の記録は SQL では `03:00:00` として指定した時間の範囲から外れ、代わりに SQL の絞り込みを通る「UTC で 11:45〜12:45」
（JST 20:45〜21:45）の記録は Go の再判定で除外される。両方を同時に満たす記録は存在しないので、9時間より狭い範囲の検索は
**エラーも警告も出ないまま常に0件**だった。曜日だけの指定でも JST 0〜9 時の記録は SQL で前日扱いになって消える。
PC（Windows / tzdata のある Linux）では libc も同じゾーンを見るので再現せず、スマホで「11:45〜12:45
水曜で検索してもヒットしない」として見つかった。

## Decision

Android では、Go の `time.Local` を直すのと同じ `fixTimezone` の経路で libc にも同じゾーンを教える。端末の packed tzdata
（AOSP の索引形式）から TZif を切り出して `$GKILL_HOME/tz/localtime` に置き、`TZ=:<そのパス>` を最初の SQLite 接続より前に
環境変数へ入れる。tzdata が読めない端末では POSIX の固定オフセット文字列（例 `JST-9`）で妥協する。

加えて、起動時に SQLite の `'localtime'` と Go の `time.Local` を同じ瞬間で比較し（`CheckLocaltimeAgreesWithGo`）、
食い違っていれば `gkill_error.log` に両方の値を1行残す。Android に限らない（tzdata を入れ忘れた Docker 上の Linux でも同じ問題が起きる）。

## Rejected alternatives

- **SQL から時間帯・曜日の条件を外し、Go だけで判定する（`'localtime'` に依存しなくなる）** — SQL での絞り込みは行を Go へ渡す前に
  除外する事前の絞り込みで、全履歴をスキャンするときに効果がある。外すと数十万行規模のアカウントでは全行を Go の構造体に変換してから
  捨てることになり、いまでも全 rep で1分以上かかる検索が数分〜メモリ枯渇へ向かう。
- **`'localtime'` をやめ、Go で計算したオフセット秒を `datetime(列 + ?, 'unixepoch')` にバインドする** — オフセットは
  行ごとに違う（夏時間のある地域では半年ごとに変わる）。クエリ時点のオフセット1つで代用すると、DST の反対側にある行は
  SQL で1時間ずれて判定され、範囲の端の1時間ぶんがエラーも出ずに除外される。gkill は7言語で配布しており日本だけの前提を置けない。
- **POSIX の固定オフセット文字列だけで済ませる（TZif の切り出しをしない）** — 同じ理由で DST 地域では半年ずれる。
  fallback としてだけ残した。
- **Android の tzdata を読まず、Go に埋め込んである `time/tzdata` の TZif を書き出す** — 埋め込みデータは `time` パッケージの
  非公開領域にあり取り出せない。自前で `zoneinfo.zip` をもう一度埋め込むと 450KB がバイナリと更新作業に二重に載る。
- **Android アプリ（`MainActivity` の `ProcessBuilder`）側で `TZ` を渡す** — Termux 等で同じバイナリを手動で起動する経路には効果がない。
  サーバ自身が直せば起動経路によらず揃う。
- **食い違いを検出したら起動を止める** — 時間帯フィルタ以外は正しく動くので、止めるより原因を1行残して動かすほうが役に立つ。
  何も知らせないのは駄目だが、止めるのもやり過ぎ。

## Consequences

- SQLite の `'localtime'` を使う SQL は、libc のゾーンが Go と揃っている前提でしか正しくない。**揃っていなくても
  SQL はエラーにならず、結果が気づかないうちに変わるだけ**。新しい `'localtime'` の使い方を足すときは、この前提が要ることを知っておくこと
  （TimeIs の playing 判定は両辺に同じ修飾子が付くので打ち消し合って影響しない）。
- `TZ` を環境変数へ入れるのは最初の SQLite 接続より前でなければ反映されない。modernc の libc は最初の接続を開くときに
  `os.Environ()` を一度だけコピーし、以後 `os.Setenv` しても `getenv` には反映されない。`InitGkillOptions` の末尾で入れているのは
  そのため（`InitGkillServerAPI` が最初の接続を開く）。
- **`TZ=:<パス>` のパスは環境変数を展開した絶対パスでなければならない。** musl の `do_tzset` は `:` の後ろが `/` でも `.` でも
  始まらない名前を `/usr/share/zoneinfo/` `/share/zoneinfo/` `/etc/zoneinfo/` の相対名として探し、無ければエラーも警告も出さず
  UTC にする。デフォルトの `--gkill_home_dir` は `$HOME/gkill` の**未展開文字列**（`gkill_options/option.go`。他の利用箇所は使う側で
  `os.ExpandEnv` する書き方）で、この ADR の最初の実装はそれをそのまま `applyLibcTimezone` に渡していたため、`TZ=:$HOME/gkill/tz/localtime`
  （リテラル）になり、CWD 直下に文字どおり `$HOME` という名のディレクトリを掘って TZif を置いたうえで libc は UTC のままだった。
  APK 同梱サーバは `MainActivity` が絶対パスで `--gkill_home_dir` を渡すので影響を受けず、`--gkill_home_dir` を渡さない Termux だけが
  同日に「修正後も0件」として見つかった。いまは `InitGkillOptions` が展開済みの絶対パスを渡し、
  `applyLibcTimezoneFor` 側でも `os.ExpandEnv` + `filepath.Abs` して絶対パスにできなければ TZif 経路を使わず 代わりに POSIX 文字列を使う。
- `$GKILL_HOME/tz/localtime` は起動のたびに中身を比べ、同じなら書き直さない。端末のゾーンを変えれば次の起動で置き換わる。
- 自己検査は Android では起動ログで確認できる（一致なら Debug、不一致なら Error）。CI（Linux + tzdata）では
  `TZ=:/nonexistent` の子プロセスで Android と同じ食い違いを再現し、検出できることを固定している。

## Evidence

- 本番 PC（Windows サービス）: Web と同じ epoch 形式で `/api/get_kyous` を呼び出しても、rykv の実 UI（時間帯 11:45–12:45・水）でも
  対象の記録がヒット（数十件の先頭）。PC では libc も JST。
- WSL（linux/amd64。android/arm64 と同じ musl の移植コード）で modernc sqlite を使う確認用プログラム: ゾーンファイルが見つからない条件
  （`TZ=:/nonexistent`）では `datetime(…,'localtime')` が `03:00:00`（UTC）、`TZ=JST-9` では `12:00:00`、`TZ=:/usr/share/zoneinfo/Asia/Tokyo`
  でも `12:00:00`。Go の `time.Local` は `TZ=JST-9` を解釈できず UTC のまま（POSIX 文字列は libc 専用）。
- Go 本体 `time/zoneinfo_android.go`: `initLocal() { localLoc = *UTC }`（`// TODO: getprop persist.sys.timezone`）。
- 全 rep で日付範囲なしの時間帯検索は1分以上（数千件）。SQL での絞り込みを外す案を採らない根拠。
- musl の移植コード（modernc libc v1.74.3 の `_do_tzset`）: `TZ=:$HOME/gkill/tz/localtime` は `posix_form` 0 → 先頭が `/` でも `.` でもない →
  `search` の3ディレクトリで `__map_file` → 全て失敗 → `s = __utc`。WSL の子プロセスで、CWD に文字どおり `$HOME/gkill/tz/localtime`
  として本物の TZif を置いても `datetime(…,'localtime')` は `03:00:00`（UTC）、同じファイルを絶対パスで渡すと `12:00:00`
  （`TestCheckLocaltimeAgreesWithGo_RelativeTZPathFallsBackToUTC`）。
- 未展開のまま渡す旧実装に `$GKILL_TEST_HOME/gkill` を与えると `TZ=:$GKILL_TEST_HOME\gkill\tz\localtime` になる
  （`TestApplyLibcTimezoneForExpandsEnvAndUsesAbsolutePath` を旧実装で実行し、失敗することを確かめた）。

## Related tests

- `src/server/gkill/dao/sqlite3impl/localtime_check_test.go`（`TestCheckLocaltimeAgreesWithGo_RelativeTZPathFallsBackToUTC` を含む）
- `src/server/gkill/main/common/fix_timezone_test.go`（`TestApplyLibcTimezoneForExpandsEnvAndUsesAbsolutePath` を含む）
