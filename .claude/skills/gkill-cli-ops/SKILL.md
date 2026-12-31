---
name: gkill-cli-ops
description: "gkill の CLI サブコマンドと運用（src/server/gkill/main/）の約束。配布する実行ファイルは gkill_server（デスクトップ版 gkill は廃止）、Windows インストーラーが呼ぶ setup / autostart / plugin とウィンドウを出さない起動用 exe gkill_launcher（手順の順序・DB を書かない・作ったアカウントにだけフラグを付ける・config.json を残す・ジョブオブジェクト）、AI アプリへ MCP を登録する ai_clients（gkill が書いたままの項目だけ消す・起動中の Claude Desktop には書かない）、update_cache と add_tag が起動中サーバの HTTP クライアントであること、configs に直接書く自己発行セッションとその権限、add_tag のルール JSON（FindKyouQuery）と rep_types_in_sidebar の展開・拒否する指定・消したタグは付け直すこと、clear_cache のユーザー別派生キャッシュ（thumb/video/zip/plugin）、generate_plugin_cache がプラグインを --gkill-build-cache で単独起動して同期構築すること（結果行 built / no_cache の完全一致・旧バイナリの exit 2 と空 stdout は失敗・稼働中サーバの常駐ビルダと同じ cache.db に2つのプロセスが書く）、ffmpeg・vips・意味検索のモデルを $GKILL_HOME/tools へ入れる install_tools（探すのは使うたび・PATH より先・失敗のマークの期限・--ignore_path）、意味検索用のデータを毎日作るタスク、CLI フラグ一覧、RunE + SilenceUsage/SilenceErrors と errors.Join を扱う。src/server/gkill/main/・gkill_options/・external_tools/・local_rep_cache_path.go を編集するとき、サブコマンドを足すとき必読。「削除したタグが復活する」「キャッシュがディスクを埋める」「ffmpeg を入れたのに使われない」の調査でも必読。"
---

# CLI サブコマンドと運用の約束

対象: `src/server/gkill/main/**` / `src/server/gkill/main/common/gkill_options/**` / `src/server/gkill/external_tools/**` / `src/server/gkill/dao/reps/local_rep_cache_path.go`

**このファイルは全文が、実際に起きた事故の再発防止である。該当作業では飛ばさずに読むこと。**
多くは、守らなくても例外やエラーが出ない種類のもので、その場では問題に気づけない。

### Two Deployment Modes

- **`gkill_server`** (`src/server/gkill/main/gkill_server/main.go`): Headless HTTP server (browser/PWA)
- The desktop app `gkill` (go-astilectron window) was removed ([ADR-1008](../../../documents/adr/1008-remove-desktop-app-gkill-exe.md)). Do not add a second entry point that runs the server in its own window; users install the PWA from the browser instead.

It uses cobra for CLI with subcommands: `version`, `dvnf`, `generate_thumb_cache`, `generate_video_cache`, `optimize`, `update_cache`, `clear_cache`, `remove_unused_cache`, `generate_plugin_cache`, `generate_semantic_cache`, `reset_password`, `add_tag`, `migrate`, `install_tools`. Also `idf`, `mcp` and the Windows installer's `setup` / `plugin` / `autostart` / `ai_clients`. `mcp --kind read|write|readwrite [--transport stdio|http] [--config <path>]` is the MCP server (an HTTP client of the running gkill_server, like `update_cache` / `add_tag`; `main/common/mcp.go` is wiring only, the implementation is package `gkill/mcp` — see [gkill-mcp](../gkill-mcp/SKILL.md)). It replaces the parent's `PersistentPreRun` with its own so that `gkill_log.InitNamed("gkill_mcp_<kind>", "gkill_mcp", ...)` opens `logs/gkill_mcp_<kind>*.log` instead of `gkill*.log`, and never mirrors to stdout (stdout is the JSON-RPC channel in stdio mode). Default listen address: `127.0.0.1:9999` with "local access only" on (loopback-only; the constants live in `dao/server_config/server_config.go`, see [gkill-go-backend](../gkill-go-backend/SKILL.md)), TLS disabled, initial user `admin` with no password. Serving other machines on the LAN is an explicit change in the server settings screen (address + local-only), not a default.

`update_cache` and `add_tag` are **HTTP clients of the running server**, not offline operations — they need gkill_server to be up. Neither can log in with a password (Argon2id), so they mint a short-lived session by writing a row into `configs/account_state.db` directly (`main/common/password_admin.go`: `issueLocalSession` / `issueLocalAdminSession`); the trust basis is being able to write the config dir on the same machine. `update_cache` uses an admin session; `add_tag` uses **the target user's own session**, because `/api/get_kyous` and `/api/add_tag` act as the session's user and an admin session would see admin's repositories. Both resolve the endpoint through `common.ResolveLocalServerEndpoint` (reads `server_config.db`, skips TLS verification for the localhost self-signed cert).

**`add_tag` のルールは検索条件 JSON そのもの。**`add_tag <user_id...> --rules_file <path> | --rule '<json>' [--dry_run]`（2026-09 に `auto_tag` からリネーム。旧 `--tag_by_rep_prefix` / `--tag_by_rep_name` は撤去）。ルール1件は `{"tag": "<タグ名>", "query": {<FindKyouQuery JSON>}}` で、`--rules_file` はその配列（単一オブジェクトも可）、`--rule` は繰り返し可。`query` はクライアントの `FindKyouQuery` の JSON をそのまま受ける（`main/common/add_tag.go` の `addTagQueryJSON` = `find.FindQuery` の埋め込み + クライアント専用7キー）。**`rep_types_in_sidebar`（画面の「記録種別」= rep 名 `<種別>_<端末>_<日付>` の先頭要素。サーバの `rep_types` とは別物）を書くと、CLI が `/api/get_all_rep_names` の一覧を `rep_to_struct` と同じ規則（`_` で3要素に分かれれば先頭が種別・2つ目が端末、それ以外は名前全体が種別）で分解し、`reps` を上書きしてから送る。**`devices_in_sidebar` 省略＝全端末。実環境の rep は `AutoScreenshot_<端末>_<日付>` の形で増え続けるので、`reps` を列挙する JSON は新しい rep を**気づかないうちに対象から漏らす**。運用のルールは `rep_types_in_sidebar` で書くこと。端末名に `_` が入る rep は分類されない（UI と同じ）。 **期間を書くキーは `calendar_start_time` / `calendar_end_time`**（旧名 `calendar_start_date` / `calendar_end_date` からリネーム。互換なし。ルール JSON は gkill が保存場所を知らないので自動変換されず、旧キーのまま渡すと未定義のキーとして拒否される。[ADR-0413](../../../documents/adr/0413-rename-calendar-date-to-time.md)）。

JSON の読み込みは厳格で、次の指定は**サーバに触る前に exit 1** にする（理由はどれも「エラーにならず気づかないうちに意図と違う範囲へタグが付く」から）: 未定義のキー（`"rep"` の綴り誤りは `reps` 未使用＝全件になる）／絞り込みが1つも無い `query`（`{}`＝全件）／常に0件になる非 null 空配列（`tags: []` `reps: []` `rep_types: []` `ids: []` `period_of_time_week_of_days: []`）／非空の `keywords`・`timeis_keywords`（入力欄の未加工の文字列。`words` / `not_words` を書く）／`update_cache: true`（検索のたびにフルリビルド）／`devices_in_sidebar` 単独／地図3値の一部だけ／`timeis_words` 無しの `timeis_tags`。先頭 BOM は取り除き、旧 `use_*` 形式は `find.MigrateLegacyFindQueryJSON` で受け付ける。各ルールは展開後の有効な FindQuery を1行 JSON で出力するので、`--dry_run` でそれと `kyous = N` を見てから本番で実行する。**UI から貼った JSON は `tags`（チェック済み一覧）・`hide_tags`・`calendar_*` で範囲が狭い**——差分計算は正しいのでエラーにはならず「target = 0」と出るだけになる。Windows の運用スクリプトは `--rule` を使わない（PowerShell 5.1 はネイティブコマンドへ渡す引数の二重引用符を消してしまう）。経緯と却下案は [ADR-1002](../../../documents/adr/1002-add-tag-rules-are-find-queries.md)。

「付いているか」の判定は `/api/get_kyous` を2回送ったときの差（条件そのまま vs. `tags: [<tag>]` + **`tags_and: true`** を上書き。タグ以外の条件は残るので差分がそのまま未付与分）。`filterTagsKyous` は OR/AND どちらの分岐もタグ名を完全一致（大小無視）で比べる——`gkill` が `gkill_autolog` に当たることはない——ので単一タグの「付いているものだけ」は AND が直接の表現。応答の `messages` のうち rep 読み込み失敗・プラグイン失敗の警告は出力する（何も出さずに捨てるとその rep の記録が対象から消えたことに気付けない）。タグ行の ID は画面から付けるときと同じランダムな UUID で、判定はタグ名の差分だけ。だから**画面から消したタグは次回付け直される**（要件は「付いていなければ付ける」。2026-09-11 の判断）。かつては (対象ID, タグ名) の UUIDv5 にして「消したタグは復活しない」を実現していたが、その考慮が不要になったのでやめた——同じ入力から同じ値になる ID へ戻すと消したタグが二度と付かなくなる（`TestNewAddTagRowUsesFreshUUIDAndAppName` が確かめている）。その代わりの欠点として、付与済み判定を誤って「付いていない」としたとき（キャッシュが古いまま実行した等）の同名2行を防ぐ仕組みは無い。運用スクリプトが直前に `update_cache` を実行するのはそのため。`CREATE_APP` は `gkill_add_tag`（出所の表示用。判定には使わない。旧 auto_tag 分は `gkill_auto_tag` のまま残る）。

`clear_cache <thumb|video|zip|plugin|semantic|all> <all|user_id...>` deletes the on-disk derived caches (`thumb_cache` / `video_cache` / `zip_cache` / `plugin_cache` / `semantic_cache`). The target is required (matching `generate_thumb_cache`/`optimize` etc. which require positional user args): pass the literal `all` to remove the whole cache dirs under `$HOME/gkill/caches/` globally (no user context needed), or one or more user_ids to load each user's repositories (`LoadIDFRepOnly`) and clear only that user's IDF-rep caches via `IDFKyouReps.Clear{Thumb,Video,Zip}Cache(userID)`. `plugin` and `semantic` modes are plain directory removals (`ClearPluginCache` / `ClearSemanticCache`) and skip the repository load entirely. Unlike the others, `semantic` is not regenerated on access — `generate_semantic_cache` has to run again (hours for tens of thousands of records). Missing target or unknown mode prints usage. All three derived caches are keyed per user — `caches/zip_cache/{userID}/{repName}/{sha1(zipPath)}_{size}_{mtime}/` and `caches/{thumb,video}_cache/{userID}/{repName}/` — built by `derivedCacheDirForUser` in `dao/reps/local_rep_cache_path.go`. Rep names are NOT unique across users (`filepath.Base(contentDir)`, no UNIQUE constraint), so name matching alone cannot isolate them; that's why all three `Clear*Cache(userID)` take the user id. Thumb/video have no dedicated route — they are only reachable via `/files/{repName}/...?thumb=`. rep名の比較では原理的に防げない理由は [ADR-0705](../../../documents/adr/0705-per-user-derived-cache-dir.md)。

**`remove_unused_cache` は、サーバが1日に1回する整理を今すぐ行うだけのもの。`clear_cache` の代わりにしない。**（`main/common/remove_unused_cache.go`）元のデータが無くなって30日たったキャッシュだけを消し、初めて未使用と分かった回は日付を付けるだけ。種類は `thumb|video|zip|plugin|local_rep|all` で、`semantic` は無い（`generate_semantic_cache` が整理する）。`--dry_run` は日付も書かない。ほかのプロセスが整理中なら `ErrLocked` で exit 1。`generate_thumb_cache` / `generate_video_cache` は、最後まで終わった後にその種類を整理する（整理の失敗はログだけで、終了コードを変えない）。`clear_cache` は `unused_cache.LockForClear` で整理の終わりを少しだけ待ち、待ちきれなければそのまま消す。守る条件は [gkill-go-backend](../gkill-go-backend/SKILL.md)「使われなくなったキャッシュを消す判定では、「無い」と「確かめられない」を分ける。」、理由は [ADR-0232](../../../documents/adr/0232-remove-unused-caches-after-30-days.md)。

**`generate_plugin_cache <plugin_name|all> <user_id...>` はプラグインを単独モードで直接起動して同期構築する。稼働中サーバには頼らず、stdio プロトコルにもコマンドを足さない。**（`main/common/generate_plugin_cache.go`、2026-09-16）プラグインのキャッシュ（`caches/plugin_cache/{user}/{plugin}/cache.db`）は常駐ビルダが stdio の初回呼び出しの後に非同期で作るので、同期で新しいデータを置いても誰かが画面を開くまで取り込まれず、`update_cache` が作る型別索引も古い cache.db を読む。そこで各プラグインバイナリを `--gkill-plugin-dir <dir> --gkill-user-id <user> --gkill-protocol-version <v> --gkill-build-cache` で起動し（`--gkill-print-manifest` と同じ「stdio ループに入らない起動」と同じ方式。SDK 側は `sdk.Run` が `Handler.BuildCache` を同期で1回呼んで終わる）、終わるまで待つ。`plugin_name` は manifest.json の `name`（＝フォルダ名）の完全一致で、無い名前は何も起動せず利用可能な名前を stderr に列挙して exit 1。**利用者の実在確認（account.db）はプラグインのスキャンより前に置く** —— スキャン（`PluginManager.DiscoverPlugins`）は `plugins/{user}/` を MkdirAll するので、打ち間違えた user_id のたびにディレクトリが増える。実行ファイルの解決は `reps.PluginExecutablePath`（Windows の `.exe` 付与）を常駐起動と共有し、CLI 側で再実装しない。**成否は子プロセスの stdout 全体（前後の空白を除く）が `built` か `no_cache` に完全一致するときだけ成功**: exit 0 で stdout が空なのは「フラグを無視して stdio ループに入り stdin EOF で終わった」旧 SDK・古い独自実装のバイナリ、exit 2 は Go の `flag` が未定義のフラグで終了した旧 SDK のバイナリで、どちらも失敗として報告する（気づかないうちに成功にしない）。SDK を使わないプラグインは自前で結果行を返す必要がある（`gkill_plugin_uguisu` は 2026-09-16 から `no_cache` を返す。配布前の古いバイナリが混ざっている間はその1本だけ失敗行が出る）。子プロセスの stdin は接続しない（nil。旧バイナリが EOF で自然に終わりハングしない）、stderr はそのまま通し、stdout だけ受け取る、タイムアウト無し（fitbit の初回構築は実測で数分かかり環境により数倍変わる）、プラグインは**1つずつ順番**（並列は stderr が混ざり、fitbit の並列パーサが数 GB の ZIP を同時に開く）、1本失敗しても残りを続けて `errors.Join`。`BuildCache` が nil のプラグイン（ひな形の `gkill_example`）は `no_cache` で成功扱い（`all` で毎回失敗にしない）。**分かったうえで受け入れている制約**: サーバ稼働中に同じプラグインの常駐ビルダが走っていれば同じ WAL の cache.db に2プロセスが書く（`busy_timeout` 6秒で破損はしないが、衝突した側はその回だけ失敗して次回やり直す。CLI なら exit 1 → 再実行）。サーバ側の型別索引は次の `update_cache`（か TTL 5分）まで新しい cache.db を読まないので、同期スクリプトでは `generate_plugin_cache all <user>` を `update_cache` の**前**に置く。経緯と却下案（HTTP API 追加／stdio に build_cache コマンド／ポーリング／並列／タイムアウト）は [ADR-1003](../../../documents/adr/1003-generate-plugin-cache-runs-plugin-standalone.md)。守るテストは `main/common/generate_plugin_cache_test.go`（テスト用のプラグインとしてテストバイナリ自身を起動）、`plugin/sdk/build_cache_test.go`（同梱11本が `BuildCache` を設定していることをソーススキャンで確かめる）。

**`generate_semantic_cache <all|user_id...> [--rules_file <path>] [--max_minutes <n>] [--kinds <text,document,plugin,image,audio>] [--retry_failed] [--image_device <auto|cpu>] [--text_device <auto|cpu>] [--remeasure]` は、起動中サーバの HTTP クライアントで、計算だけをこのプロセスで行う。**（`main/common/generate_semantic_cache.go`。[ADR-0118](../../../documents/adr/0118-semantic-search-runs-in-process.md)）`/api/get_semantic_pending_texts` で「まだベクトルの無い文」を新しい順に受け取り、計算して `/api/add_semantic_vectors` へ少しずつ分けて返す。
- **キャッシュのファイルに自分で書かない。** 書き手がサーバと2つになると、書いている途中の読み取りを防ぐ仕組みが要る
- セッションは `add_tag` と同じく**対象の利用者本人**のもの（`issueLocalSession`）。数時間かかるので、動いている間は期限を延ばす
- **途中で止めても、計算し終えた分は送ってから終わる**（Ctrl+C・時間切れ・途中の失敗）。次は残りから始まる。時間切れは失敗ではなく exit 0
- **ファイルの中・画像・録音も同じコマンドで作る**（`generate_semantic_files.go`。[ADR-0123](../../../documents/adr/0123-image-search-with-a-second-model.md)・[ADR-0125](../../../documents/adr/0125-search-inside-files.md)）。ファイルを開くのも、画像の部品を読むのもこのプロセスだけで、サーバには読ませない（破損したファイルのせいでサーバを止めない・メモリを二重に使わない）。順番は、最近のものが先に探せる並び（文 → 最近30日の文書 → 最近30日のプラグインの本文 → 最近30日の画像 → 古いもの → 録音）を崩さない
- **プラグインの本文は、1件ずつ、`no_cache` を付けて受け取る**（`fetchPluginContent`。[ADR-0133](../../../documents/adr/0133-search-plugin-contents-as-displayed.md)）。プラグインは1件ずつしか答えないので、並べて頼むと画面で開いた人が待つ。付けないと、古い本文を最新として登録し、画面用のキャッシュも追い出す。受け取れなかった記録は「開けなかった」と登録しない（登録すると、更新されるまで二度と試さない）
- **まだ作っていないファイルの一覧は、まとめて受け取って使い回す。500件ごとなど、小分けに聞き直さない。** サーバは1件返すだけでも全部のファイルの大きさと更新日時を見るので、ファイルが多いと、計算より待ち時間のほうが長くなる。全期間の一覧は `semanticFileListTime`（1時間）使い、最初に数えたときのものもそのまま使う。最近30日の一覧だけは、新しい記録を見つけるために、番が来るたびに聞き直す
  - 表示する残り時間には、計算のほかに、一覧を受け取り直す時間と、種類を切り替えるたびに調べる時間も入れる（`remainingTime`）。一覧を待つ前には、問い合わせていることを出す（何も出ないと、止まったように見える）
- 1つのファイルの失敗は理由を送って次へ進む。`semantic_engine.ErrRejected`（渡したものが悪い）とエンジンの停止を混ぜない —— 混ぜると、エンジンが止まっただけで残りの全部が「読めないファイル」として記録される
- **計算している間に、次のファイルを準備する。CPU で計算するときはしない。**（`generate_semantic_prepare.go`。[ADR-0132](../../../documents/adr/0132-prepare-media-while-computing.md)）数は `imageEmbedder.prepareWorkers` が装置の速さで決める。文書とプラグインの本文は、文を GPU で計算するときも先に準備しない（試したが速くならなかった。ADR-0136）
  - 計算・登録・送信は1つの goroutine が元の順番で行う。準備の側から `g.files` の数や `done` を書き換えない
  - 同時に動かしたときの失敗と、欠けた結果（`Result.IsIncomplete`）は、1件だけでもう一度試すまで「開けなかった」と記録しない（メモリー不足や時間切れのこともあり、記録すると `--retry_failed` まで作られない）
  - 途中で抜けるときは `filePreparation.close` と `imageLoader.stop` を必ず通す（一時フォルダーと `ffmpeg` が残る）
- **文も、大量に作るときは GPU で計算する。**（`generate_semantic_text.go` の `textEmbedder`。[ADR-0136](../../../documents/adr/0136-compute-texts-on-the-fastest-device.md)）CPU（gkill の中の Go）での計算が合計30秒（`semanticTextGPUAfter`。コードの定数）を超えたら装置を選ぶ。毎日の少しの追加分で GPU を起動しない
  - 文を区切るのは Go の側だけ。`llama-server` には文ではなく番号の列を渡す（区切り方が違うと、エラーも出ずに値がずれる）
  - GPU の失敗を文のせいにしない。失敗したまとまりは CPU で計算し、「計算できない」と記録しない
  - 種類が替わるときに、使わないほうの `llama-server` を止める（`releaseTexts`・`releaseOther`）。両方を動かし続けると、GPU のメモリーが足りなくなる
  - 変換済みのモデル（`gpu_model_v*.gguf`）の書き方を変えたら `GGUFVersion` を上げる。上げないと、前に書いたファイルを使い続ける
- **一番速い計算のしかたは、端末ごとに測って保存し、環境かバージョンが変わるまで使う。**（`semantic_image_device.go`・`semantic_text_device.go`・`compute_threads.go`）毎回測らない。コアの数や OS の名前だけで決めない。測り直すのは、GPU・CPU の数・プログラムかモデルのバージョンが変わったときと `--remeasure` だけ
- `--rules_file` の読み込みと検証は `add_tag` と共有する（`loadQueryRules`）。違うのは、`tag` が要らないことと、絞り込みの無い条件（全部の記録）を許すことだけ。片方だけに検証を足さない
- 送ったのに未作成のままの文があれば、同じものを計算し続けずに止まる
- モデルが無ければ、サーバに触る前に exit 1
- 毎日動かすのは Windows のタスクだけ（下の `autostart`。ADR-1007）。サーバの中に定期実行を足さない（「自動では作らない」は利用者の判断）
- **動いている間は約5秒ごとに `/api/report_semantic_cache_run` で知らせ、返事の「止める」で、その利用者だけをやめる**（`generate_semantic_report.go`。[ADR-0137](../../../documents/adr/0137-start-and-stop-semantic-cache-from-screen.md)）。Ctrl+C と同じ処理で終わり、失敗にしない。報告に失敗しても計算は続ける。利用者ごとの処理を足すときは、`runReported` の中に入れる（外で動かすと、画面に「止まっています」と出たまま動き、止めることもできない）
- **`--screen_run_id` は、サーバが画面からの開始で付ける隠しフラグ。** 付いていれば `all` も利用者 ID として読む。`autostart stop` の待つ相手（`isSemanticCacheCommandLine`）には入れない —— サーバと一緒に終わるので、先に待つと必ず時間切れになり、gkill を更新できない

**`migrate [--dry_run]` はサーバを止めて実行する、データ形式の移行。** 起動中サーバの HTTP クライアントではなく、設定 DB を直接扱う唯一のサブコマンド（`main/common/migrate.go` → `dao/migration`）。このホームの待受アドレス（`--address` があればそちら。全インターフェースならループバック）へ TCP で接続できれば、何もせずに止まる。`--dry_run` と「やることなし」は読むだけなので稼働中でも動く。移行の前に、手順が触る設定 DB を `VACUUM INTO` で `$GKILL_HOME/backups/migrate_<元>_to_<新>_<日時>/` へコピー、終わったら `server_config.db` に `DATA_VERSION` を記録する。やることが無ければ何もしないで成功する（Android や配置手順が毎回呼べるように）。終わったら、書き込み先がホームの外を指していれば件数とパスを標準出力に出す（「最新です」と `--dry_run` のときも。`MigrateCmd` 側にだけ置き、`setup` も呼ぶ `runMigrate` には入れない。ADR-0233）。**新規のホーム（`server_config.db` が無い）では何も作らない** —— 作ると以後「新規」と判定できず、新規作成時のバージョンの記録が抜ける。サーバ側は `InitGkillServerAPI` が DAO を開く前にバージョンを確かめ、移行が済んでいなければ理由と実行するコマンドを **stderr へ直接**出してから止まる（`gkill_log.Fatal` はログファイルにしか書かないので、それだけだと Android・E2E・コンソールのウィンドウのどれにも理由が見えない）。この確認は `PersistentPreRun` に置かない（`version` はツールが常用するので止めてはいけない）。サーバは起動時に自分では移行しない（Android の APK ラッパは、サーバを起動する前に `migrate` を呼ぶ）。[ADR-0224](../../../documents/adr/0224-data-migration-runs-only-by-explicit-migrate.md)。

**Windows インストーラー（Inno Setup）が呼ぶ `setup` / `autostart` / `plugin` と、起動用 exe `gkill_launcher`。**（ADR-1004、2026-11-30）
インストーラーの Pascal は画面と呼び出し（今あるアカウントを調べる `setup detect`・コピーする前の `autostart stop`・コピーした後の `setup` 1回・アンインストール時の `autostart unregister`。AI 連携の `ai_clients detect` / `stop` / `remove --managed` は ADR-1005、追加ツールの `install_tools` は ADR-1006、毎日のタスクの `autostart status` / `register_semantic_cache` / `unregister_semantic_cache` は ADR-1007）だけを持ち、処理はここに置く。
- **`setup` は「止める → `migrate` → タスクの登録 → 同梱プラグインをそろえる → 起動 → 応答を待つ → アカウント」をこの順で行う**（`main/common/setup.go`。順序は `setup_test.go` が固定）。
  - 移行より先に起動すると移行が拒否され、起動より先にプラグインをコピーしないと Windows では exe を上書きできない
  - どれも何度実行しても同じ結果になり、修復・更新はインストールと同じ手順をもう一度通す
  - 応答を待つ間（`waitLocalServer`）は server_config.db を**読み取り専用で**開く（`resolveLocalServerEndpointReadOnly` → `server_config.OpenServerConfigDAOReadOnly`）。書き込みのコンストラクタ（`ResolveLocalServerEndpoint`）を通すと、作られた直後の DB をサーバと同時に初期化することになり、新規のホームでサーバが UNIQUE 違反で終了しているのに2分待ち続けた（ADR-0225。`setup_test.go` が「待機中に1バイトも書かない」を確かめる）
- **アカウントは起動中のサーバの既存 API で作り、DB は直接書かない**（`/api/set_new_password` → `/api/add_user` → フラグ → `/api/get_server_configs` でトークン → `/api/set_new_password`）。
  - **パスワードは最後に設定する。** 「パスワードが未設定」を「まだ用意が終わっていない」と見なすため。途中で失敗しても、もう一度 `setup` を実行すれば、足りないところから続ける。先にパスワードを設定すると、フラグだけ付かずに誰も入れないアカウントが残る
  - 例外は、初期状態の admin のリセットトークンを account.db から**読む**ところだけ（`reset_password` と同じ扱い）
  - 管理者のセッションは `issueLocalAdminSession`。クイックは admin のパスワードを乱数にして捨てるので、修復で入り直す手段はこれしかない
  - **管理者のセッションは、admin のパスワードを設定した後に作り直す。** `/api/set_new_password` はその利用者のセッションを全部消すので、前に作ったものを使い続けると次の `/api/add_user` が ERR000013 になり、新規のインストールが必ず止まる（`setup_test.go` が本物のサーバを相手に確かめる）
  - **フラグ（ADR-0715）は、その実行で用意したアカウント（作ったもの・パスワードが未設定だったもの）にだけ付ける**（修復で、管理者が外したフラグを戻さない）
  - **クイックは、有効な一般の利用者がもういれば、アカウントを作らず、パスワードもフラグも管理者も変えない**（`runSetup`）。作るとフラグが付くのは新しいほうだけなので、zip 版などから移った人が、以後は記録の無いアカウントへ自動でログインしてしまう
    - 今いる利用者は、**移行の前に**読み取り専用の `account.ListEnabledGeneralUserIDs` で読む。DAO は古い `account.db` を開かない（ADR-0224）。読めなければ何も変えずに止まる
    - 相手が今いる利用者のとき（quick・custom とも）、選ばれなかったプラグインを外さない（`pluginSelectionForExistingUser`）。初めてのインストールの選択の画面は何が入っているかを知らないので、外すと config.json ごと消える。外すのは保守の「プラグインを追加・削除する」だけ
    - インストーラーは `setup detect`（`user_id=<ID>` を1行ずつ。何も作らない）の結果を見せるだけ。使うか作るかを Pascal で決めない
  - カスタムのパスワードは `--account_file`（`key=value`）で受け、読んだら消す。コマンドラインに載せない
  - カスタムでもパスワードなしのフラグ（`passwordless_local_login=true`）を付けるなら `password` は空でよく、クイックと同じく乱数を設定して捨てる。フラグを付けないのに空なら止める（未設定のまま作ると、リセット待ちとしてログインを拒否される。ADR-0715）
- **`plugin install|uninstall|list <user> ...` は exe と manifest.json だけをコピーし、`config.json`（利用者のプラグイン設定はここにしか無い）を残す。**
  - フォルダごと置き換えると、読み込み元の指定が、警告もなく消える
  - **外す（`uninstall`・setup の選択外し）ときも `source_archive/`（ログを読むプラグインがコピーした取り込み元のログ）だけは残す**（`uninstallPlugin`。ADR-0324）。元のアプリが消したログの唯一のコピーになっていることがある。残ったフォルダには manifest.json が無いので、gkill はプラグインとして扱わない
  - `setup --components` は Inno の選択の並び（`main,plugins\<名前>`）から名前を取り出す。Inno がコンポーネント名を小文字で返すので、同梱プラグインの名前は小文字に限る（ビルドが止める）
- **`setup --plugin_language <言語>` は、置いた同梱プラグインの config.json に `language` が無いときだけ書く**（`main/common/setup_plugin_language.go`。インストーラーは `ActiveLanguage` を渡す。ADR-0323）。
  - 再インストール・修復で、利用者が設定画面で選んだ言語（空文字＝OS に合わせる、も含む）を戻さない
  - config.json が無ければ、先にプラグインを `--gkill-init-config` で単独起動してひな形を作らせる（stdout の全文が `config_ready` のときだけ成功）。language だけの config.json を先に書くと、説明とデフォルト値の入ったひな形が二度と作られない
  - 書けなくても setup は止めない（そのプラグインは OS の言語で出るだけ）。理由は出力に出す
- **setup は、アカウントを作った後に、置いた同梱プラグインの取り込み元のフォルダを作る**（`main/common/setup_plugin_data_folder.go`。プラグインを `--gkill-prepare-data-folder` で単独起動する。ADR-0327）。
  - **アカウントを作る前に呼ばない。** 利用者のフォルダが先にあると、新しい利用者の用意（`initializeNewUserReps`）がエラーで止まる
  - `--plugin_guide_file <ファイル>` を渡すと、プラグインが返したデータの入れ方の説明を1つにつなげて書く。インストーラーは最後のページにそのまま出す。**説明の文を setup や `gkill.iss` に書かない**（プラグインの `DATA_GUIDE` が持つ）。言語は `--plugin_language`（インストーラーの画面の言語）
  - プラグインを置かなかったとき（更新・修復の `--plugins keep`）は書かないので、ページも出ない。1本失敗しても setup は止めず、理由を出力に出す
- **`setup --plugin_archive_sources on|off` は、置いたプラグインのうちデフォルトの config.json（`--gkill-print-config`）に `archive_sources` があるものだけ、その値を上書きする**（`main/common/setup_plugin_archive.go`。ADR-0324）。
  - インストーラーは「ログを保管する」のチェックを画面で見せたときだけ渡す（無人実行と、保守で「プラグインを足す・外す」以外を選んだときは渡さない）。渡さなければ setup は config.json の `archive_sources` に触らない
  - 書けなくても setup は止めない。理由は `archive_sources: <名前>: …` の行で出力に出す
- **`autostart` はログオン時タスクを `schtasks /Create /XML`（UTF-16）で登録する。** 中身は、その利用者の対話トークン・最小権限、実行時間の上限なし（デフォルトの72時間で止められない）、バッテリー駆動の条件なし。
  - デフォルトと違う `--gkill_home_dir` / `--address` だけをタスクの引数へコピーする（試験用のホームとポートが、タスクから起動したサーバにも届くように）
  - `stop` は `/End` のあと、待ち受けが閉じるまで待つ。新規のホームでは server_config.db を開かない（開くと作ってしまう）
- **意味検索用のデータを毎日作るタスクも `autostart` が持つ**（`register_semantic_cache` / `unregister_semantic_cache` / `status`。名前はログオン時タスクの名前 + `_semantic_cache`。ADR-1007）。
  - **`stop` と `unregister` は必ず2つのタスクの両方を対象にする。** 片方だけにすると、残ったほうが gkill_server.exe を使ったままになり、更新が「使用中」で止まる（計算中の時間帯だけ起きるので気付きにくい）。順番はデータを作る側 → サーバ
  - `register` と `setup` は毎日のタスクに触らない（外した人のところで、更新のたびに登録し直さない）
  - 時間の上限は付けない（`--max_minutes` もタスクスケジューラ側の上限も。利用者の決定）。未作成の分が無くなるまで続ける
  - 最初の日時は、登録した時刻より後にする（過ぎた日時だと、登録した直後に計算が始まりうる）
  - `status` の1行（`task=semantic_cache registered=0|1 name=…`）はインストーラーが読む。名前を変えると、登録済みなのに外れて見え、そのまま進むと消される
- **`gkill_launcher.exe`（`main/gkill_launcher/`、`-H windowsgui`）は、同じフォルダの `gkill_server.exe` をウィンドウなし（`CREATE_NO_WINDOW`）で起動する。**
  - 標準出力と標準エラーは `<home>/logs/gkill_server_console.log` へ書く。起動直後に失敗で終わったら、ログの末尾をメッセージボックスで見せる（ウィンドウが無いので、ほかに伝える手段が無い）
  - **サーバの起動以外に使うときは、先頭に `--background_job <名前>` を付ける**（英小文字と `_`）。ログを `logs/gkill_<名前>_console.log` に分け、失敗してもメッセージボックスを出さない。付けずに動かすと、動いているサーバのログを前回分のファイルへ移して上書きし、gkill を止めている日に毎日メッセージボックスが出る
  - サーバはジョブオブジェクト（`KILL_ON_JOB_CLOSE`）に入れる。`schtasks /End` でランチャが止まると、サーバとプラグインもまとめて止まる。外すと、タスクを止めてもサーバが残り、更新で exe を上書きできない
- **`ai_clients detect|add|remove` は AI アプリ（Claude Desktop・Claude Code・ChatGPT/Codex・Antigravity）の設定に MCP の項目を足す・外す**（`main/common/ai_clients*.go`、ADR-1005）。`setup --ai_clients <一覧> --ai_kind read|readwrite` はアカウントの後にこれを呼ぶ（渡さなければ触らない）。`ai_clients stop [--exe <exe>]` は AI アプリが起動した gkill（同じ exe の `mcp`）だけを止める。インストーラーが上書き・アンインストールの前に呼ぶ（AI アプリを開いたままだと exe が使われていて「使用中」で止まる）。待ち受けるサーバは止めない
  - 項目の中身は exe のフルパス + `--gkill_home_dir <絶対パス> mcp --kind <種別>`。資格情報は書かない（ADR-0638 の自己発行セッションで入る）。接続先はデフォルトと違うときだけ `GKILL_BASE_URL`
  - **消すのは gkill が書いたままの項目だけ。** 書いた項目のハッシュ値を `$GKILL_HOME/configs/ai_clients.json` に残し、今のハッシュ値と一致するときだけ消す。利用者が書き換えた項目・gkill 以外が書いた同じ名前の項目には、足すときも消すときも触らない（ChatGPT・Codex がそのブロックの中に書き足すツールの許可 `tools` はハッシュ値の計算に入れない。入れると一度許可した利用者の項目を消せなくなる）
  - **起動中の Claude Desktop には書かない**（設定を書き戻される）。`claude.exe` は Claude Code にもあるので、実行ファイルの場所で見分ける
  - Claude Code は公式 CLI（`claude mcp add <名前> --scope user -e … -- …`。名前を `-e` より前に置く）。ほかはバックアップ → 一時ファイルから差し替え → 読み直し。JSON はキーの並びを保ち、TOML は目印のコメントで囲んだブロックを足すだけで、書く前に全体を解析し、正しい TOML にならないなら書かない
  - `detect` はホームに何も作らない（親の `PersistentPreRun` のログ初期化を通さない）。インストーラーはインストールの前に呼ぶ

**`install_tools [all|ffmpeg|vips|semantic|semantic_image] [--list|--remove|--ignore_path]` は、ffmpeg / ffprobe・vips・意味検索のモデル（文用と画像用）を `$GKILL_HOME/tools/<名前>/` へ入れる。**（ADR-1006・ADR-1009。`main/common/install_tools.go` は引数だけで、中身はパッケージ `external_tools`）サーバには触らず、DB もログも開かない。
- **`all`（引数なしも同じ）は扱うものの全部。入れる・見る・消すで同じ一覧（`PackageNames`）を使う。**（ADR-1009、2026-12-22）消す側だけ別の一覧にすると、対象を足したときに消し残しが出る（画像用のモデル 約 890 MB が残っていた。`catalog.go` の値）
  - `all` から来たもののうち、その環境向けの配布物が無い・glibc が古いものは、理由を出して飛ばし、終了コードは 0。**名前で指定したときは失敗にする。** 配布スクリプトが毎回 `all` を呼ぶので、直しようのない理由で失敗させない
  - 画像用のモデルだけは、配布物が無い環境（32 ビット ARM・glibc の古い Linux）でも、利用者が用意した `llama-server` が PATH にあれば、モデルだけを取って使う（`distribution.UsesProgramInPath`）。大きいモデルを取る前に、起動するかを確かめる。配布物が動く環境では PATH のものを使わない（バージョンが合うか分からない）
  - ダウンロードの失敗・ハッシュの不一致・入れたのに動かない場合は、`all` でも失敗にする（残りは続ける）。飛ばす扱いを広げると、もう一度実行すれば直る失敗に気付けなくなる
  - `--remove` は、その環境で入れられるかを調べない。PATH や `pkg` のものは消さない
- **探す・入れるは `external_tools` の1か所だけ。** 探す順は「install_tools が入れたもの → PATH」で、使うたびに探す（結果は2秒だけ使い回す）。`exec.Command("ffmpeg", …)` のように名前で起動したり、起動時に1回だけ探して覚えたりしないこと —— 入れたのに使われない、がエラーも警告も出ずに起きる（`dao/reps/idf_ffmpeg_input_formats_test.go` がソースをスキャンし、見つけたら失敗する）
- **配布物の表（`catalog.go`）はバージョンを固定した https の URL・大きさ・SHA-256 の組。** 「最新版」の URL にしない（ハッシュ値で確かめられない）。バージョンを上げるときは3つ（Linux は必要な glibc のバージョン `MinGlibc` も）を揃えて直し、実際に入れて**サムネイルと動画の変換の両方**を確かめる（ffmpeg 9 で `-vsync` が無くなり、変換だけが全部失敗した。手元の古い ffmpeg で実行するテストでは気付けない）。GPL の ffmpeg なので gkill の配布物には入れない
- **vips は Windows なら libvips の公式ビルドの web 版、Termux なら `pkg` の `libvips`。** Linux と macOS は、入れるコマンドを案内するだけにする（`sudo` は gkill から実行しない）。動作確認は `vips --version`（出力が `vips-` で始まる。ffmpeg の `-version` とは形が違うので `toolVersionChecks` で分ける）。バージョンを上げるときは、サムネイルを作る引数のまま各形式を作れるかを確かめる
- **取り出すファイル名は環境で違う。** Windows の ARM64 だけ、CPU の部品が `ggml-cpu.dll` の1つ。llama.cpp のバージョンを上げるときは4つの環境の中身の名前を見て、`install_all_test.go` の表も直す（取り出し忘れは、約 890 MB をダウンロードした後の確認で初めて分かる。`catalog.go` の値）
- **モデルのファイルは使い回す。** 今入っているバージョンに大きさと SHA-256 が同じファイルがあれば、取らずにハードリンクする（`reuseInstalledFile`）。動かすプログラムだけを新しくするときは `semanticImageEngineVersion` だけを変え、`SemanticImageModelVersion` は変えない（変えると画像のデータが全部作り直しになる）
- **`llama-server` は Vulkan 版。GPU を使うのは `generate_semantic_cache` だけ。**（[ADR-0130](../../../documents/adr/0130-compute-images-on-the-fastest-device.md)）`semantic_image_device.go` が CPU と、GPU のいろいろな計算のしかた（`gpuMethods`）を測り、CPU と同じ値になる中で一番速いものを保存して使う。検索文の計算と、入れた後の確認は CPU のまま
  - **文用のモデルだけを入れる環境にも `llama-server` を入れる**（`installLlamaServer`。`tools/llama_server/`。ADR-0136）。画像用のモデルがあればそちらのものを使い、二重に入れない。入れられなくても失敗にしない。利用者が選ぶもの（`PackageNames`）と `--list` には足さない（インストーラーが `--list` の行をそのまま選択肢にする）
  - **GPU があるかを見て配布物を選び分けない。** いつも Vulkan 版を入れ、入れた `llama-server` に GPU を聞いて知らせる（`printGPUs`。全部の環境で呼ぶ）。GPU やドライバーは後から入ることがあり、CPU 版を入れると、そのとき使われない
  - **Termux では、GPU の部品も `pkg` で入れる**（`installGPUPartByTermuxPkg`）。入れられなくても失敗にしない
    - 端末のドライバーには、`LD_LIBRARY_PATH` でつなぐ（`gpuLibraryDir`）。リンクは `$PREFIX` の中に作る（共有ストレージには作れない）。`vulkan-loader-android` は入れない（`ffmpeg` と一緒に入る `vulkan-loader-generic` が消える）
    - 渡すのは GPU を使うときだけ。CPU のときにも渡すと、ドライバーの不具合で CPU でも計算できなくなる
    - **Termux の動きは、`ffmpeg` も入れた状態で確かめる。** 入れずに確かめて、ふつうの端末で GPU が見えないことを見落とした
  - **ある機種で GPU が使えない・遅いときは、機種の名前で分けず、`gpuMethods` に方法を足す。** 全端末が測り直しになるだけで、合わない端末では選ばれない。方法の中身を変えるときは `id` も変える
  - 測る前に「測っている途中」（`trying`）を書き、測り終えたら消す順を崩さない。崩すと、測定中に Android に止められるスマホで、毎回同じところで止まる
  - 正しいかどうかは、計算した回数ぶん全部を CPU と比べる。計算するたびに違う値になる GPU があった
  - CPU だけで動かすときは `--device none` を必ず渡す。`-ngl 0` だけでは画像の部品が GPU に載り、約 1.1 GB の GPU のメモリを使う（ベンチ）
  - CPU と GPU のデータは混ざってよい（検索の当たり方が変わらないことを測った）。装置を理由に `SemanticImageModelVersion` を変えたり、作り直させたりしない
  - **GPU の失敗を、ファイルのせいにしない。** GPU のメモリが足りないときも `ErrRejected`（渡したものが悪い）と同じ形で返る。計算できるはずの画像で確かめずに記録すると、正常な写真が「開けなかった」になり、`--retry_failed` を付けるまで作られない
- **意味検索のモデルは、どの環境でも同じもの**（Hugging Face のコミットを固定した URL。zip ではなくファイル3つ）。ffmpeg と違うのは、Termux でも `pkg` を使わないこと、`-version` の代わりに読み込んで1文を計算して確かめること、`--ignore_path` が関係しないこと
  - **`SemanticModelVersion` を変えない。** 作ったデータと一緒に保存していて、変えると利用者のデータが全部作り直しになる。モデルを本当に替えるときだけ変える
  - 画像検索のモデル（`semantic_image`）は約 890 MB（`catalog.go` の値）。Termux だけは `pkg` の `llama-cpp` を使い、先に `pkg upgrade` が要る（古い部品が混ざると起動しない）。入れた後に、違う2枚の画像から違うベクトルができることを確かめる
  - 引数なし（`all`）は Windows で約 1.3 GB を取る（`catalog.go` の値）。1つだけを案内する文では `install_tools ffmpeg` のように名前を書く
- **新しいバージョンのフォルダーへ置く → `-version` が動くことを確かめる → `installed.json` を差し替える**の順を崩さない。逆にすると、途中で失敗したときに今まで使えていた ffmpeg まで失う。前のバージョンのフォルダーはその場で消さない（動いている ffmpeg が使用中のことがある。次の実行で24時間より古ければ消す）
- **何度呼んでも成功する**（入っていれば通信しない）。配布スクリプトが毎回呼ぶので、何度実行しても同じ結果になる性質を崩さない。`--list` はホームに何も作らない（1行1件。空白を含みうる `path=` は必ず最後）
- **インストーラーが出力を読んでいる。** `--list` の項目の名前、進み具合が改行つきの1行であること、失敗の理由が `install_tools` で始まる1行であることを変えない（`windows_installer.test.mjs` が両側を比べて検査する）。`setup` の中からは呼ばない（ダウンロードの間 gkill が止まったままになる）
- **`--ignore_path`**: サーバをサービス（LocalSystem）で動かしていると、実行した人の PATH の ffmpeg がサーバから見えない。PATH のものを「入っている」と数えず、gkill 専用に入れる
- **環境変数 `GKILL_HOME` は使わない**（`ai_clients` と違う）。サーバが使わないので、使うとサーバの見ない場所へ入れる
- Termux では、ffmpeg は `pkg install -y ffmpeg` を代わりに実行し、日時だけ残す。ffmpeg の表に無い環境（macOS・32 ビット ARM の Linux・glibc が 2.35 より古い Linux）は、何も取らずに手動で入れる方法を出して exit 1
- ffmpeg が無い間の失敗のマークの扱いは [gkill-go-backend](../gkill-go-backend/SKILL.md)「派生キャッシュの「失敗のマーク」は」

### CLI Flags

| Flag | Default | Description |
|---|---|---|
| `--gkill_home_dir` | `$HOME/gkill` | Home directory for all data/config/logs |
| `--address` | (none) | Override listen address (e.g. `:19999`, `127.0.0.1:19999`). Runtime-only override — the config DB `ADDRESS` value is left untouched, so the settings UI may show a different address than the one actually bound. Resolved via `gkill_options.ResolveServerAddress` / `ServerAddressPortSuffix` |
| `--disable_tls` | `false` | Disable TLS enforcement |
| `--disable_semantic` | `false` | Do not search by meaning. Takes precedence over `disable_semantic` in the server config (ADR-0122) |
| `--cache_in_memory` | `true` | Cache repository data in memory |
| `--cache_reps_local` | `false` | Cache repositories locally |
| `--goroutine_pool` | `runtime.NumCPU()` | Goroutine pool size |
| `--cache_clear_count_limit` | `3000` | Cache item limit before clearing |
| `--cache_update_duration` | `1m` | How often to check whether a watched repository (`IsWatchTargetForUpdateRep`, off by default) has changed and needs a cache update. Not a periodic refresh |
| `--pre_load_users` | (none) | Pre-load specified users' repositories on startup |
| `--log` | `error` | Log level: `none`, `error`, `warn`, `info`, `access`, `debug`, `trace`, `trace_sql`。プラグインの子プロセスへも環境変数 `GKILL_LOG_LEVEL` で引き継がれる |
| `--log_rotate_max_bytes` | `33554432` (32 MiB) | 1ログファイルの上限。0以下はローテーションを無効にする |
| `--log_rotate_keep` | `5` | 保持する旧世代数。0以下は旧ファイルを退避せず破棄する |

- `gkill/main/common/` — Shared CLI commands, server initialization, logging
- `gkill/main/common/gkill_options/` — CLI flag definitions and directory structure

**CLIサブコマンドは `RunE` + `SilenceUsage/SilenceErrors`**（指摘 M-8）。失敗で exit 1（main の `log.Fatal` が唯一のエラー出力）。ユーザごとのループは `errors.Join` で集約し、途中失敗でも成功分の結果（reset_password の URL 等）はその場で出力してから続行する（`os.Exit` を足すと defer のセッションの後片付けが実行されないので RunE 経由で返す）。**互換注意**: リポジトリ外の運用スクリプト（同期・配置）が update_cache の失敗を初めて exit code で観測する。`add_tag` は長時間実行向けに `issueLocalSession` の `refresh` でセッション期限を延長する（ルールごとの収集前と、付与の500件ごと。TTL は5分）。ルールの書式誤りは RunE のエラーに加えて stderr にも出す——`log.Fatal` はログファイルにしか書かず、端末には usage と exit 1 しか見えないため。

**利用者が端末で読む文言は `cli_lang.Text(ja, en)` で日英の両方を書く**（`gkill/cli_lang`。いま対応しているのは `ai_clients`・`install_tools`・`generate_semantic_cache`・`migrate` とデータ移行の表示。サンプルデータのバッチやインストーラーのウィンドウに出るため）。OS の表示言語が日本語なら日本語、それ以外は英語。判定用のエラーは `cli_lang.Error(ja, en)`（`errors.Is` で比べられる）、移行の手順は `Step.DescriptionEn` も書く（テストが空と非 ASCII を検出して失敗する）。文言を使うパッケージのテストは `TestMain` で `cli_lang.SetJapaneseForTest(true)` を呼んで日本語に固定する（テストを実行する PC の言語で結果が変わらないように）。cobra の `Short` とフラグの説明、ログ（slog）は日本語のまま。画面の i18n（`src/locales/` の7言語）は使わない —— CLI の文言は `%w` やパスを含み画面と共有せず、クライアント側のバンドルにも入ってしまうため。

**ログは統合ファイルとレベル別ファイルへ同時に出し、両方へ同じローテーション設定を適用する。**
デフォルトは32 MiB・5世代で、現在のファイルを `.1`、古いものを `.2` 以降へ送る。
Windows は開いたファイルを rename できないため、ローテーション時の Close → rename → reopen の順序を変えないこと。
ローテーションに失敗しても、本体を止めずに書き込みを続ける。**プラグインの子プロセスへはレベルとローテーション設定を環境変数で引き継ぐ**（`GKILL_LOG_LEVEL` / `GKILL_LOG_ROTATE_MAX_BYTES` / `GKILL_LOG_ROTATE_KEEP`。`gkill_log.Init()` の `ExportEnvForChildProcesses` が書き出し、SDK の `sdk.Run` が `logs/gkill_plugin_<name>*.log` を同じレベル名・同じローテーションで開く。`GKILL_HOME` と同じ環境継承なので起動側の `cmd.Env` は触らない。[ADR-0313](../../../documents/adr/0313-plugin-logs-through-gkill-log.md)）。`gkill_log_test.go` が統合・分割の二重出力、静的フィールド、
Windowsでの世代ごとのローテーション、無効にしたときにローテーションしないことを確かめる。

**`generate_thumb_cache` / `generate_video_cache` は1件ずつ stat しない。** 生成対象を親ディレクトリごとに `os.ReadDir` して、その列挙結果からキャッシュ名に要るファイルサイズを取る。キャッシュ側もrepごとに1回列挙して名前の集合と比べる（生成済みと `.failed` のマークを同じ列挙から2つの集合として取り、マークのある対象は goroutine へ渡さない）。**「キャッシュ名のプレフィックス（パスのSHA1）だけ見てサイズを無視する」近似を入れてはいけない** —— 差し替わったファイルのサムネイルが古いまま出続け、しかも画面で見ているぶんには正しいので原因にたどり着けない（[ADR-0212](../../../documents/adr/0212-derived-cache-scan-lists-directories.md)）。ファイル単位の並列化に `threads.Go` を使わないこと（rep単位の並列処理がすでにスロットを使っているので入れ子になる。[ADR-0206](../../../documents/adr/0206-no-nested-threads-go.md)）。

**互換動画へ変換するのは、原本のまま再生できると言い切れないものだけ。** 判定は `videoNeedsCompat`（コンテナ×映像コーデック×画素形式×プロファイル×音声）で、**分からないもの・probe失敗はすべて変換する**。クライアントには再生に失敗したときの処理が無く、再生できなければエラーも出ずに無音の黒枠になる。変換の条件を緩めるなら、再生に失敗したときの処理を先に作ること。変換に失敗したら `<キャッシュ名>.failed` を残して次回以降やり直さない（**ctx が切れているときはマークを残さない** —— ブラウザが待ちきれずに切っただけのものをずっと続く失敗として記録すると、変換できる動画が二度と変換されなくなる）。マークを消すのは `clear_cache video <利用者ID>`（[ADR-0213](../../../documents/adr/0213-transcode-only-what-the-browser-cannot-play.md)）。

**rep 定義のパターン展開は対象ツリー全体をたどらない。** `GetRepositories` は `**` を含まないパターンを親ディレクトリ1回の列挙で展開する（[ADR-0211](../../../documents/adr/0211-expand-rep-patterns-without-walking.md)）。

**`LoadIDFRepOnly` のときはプラグインを探索しない。** 探索は1プラグインにつき1サブプロセスを起動するので、IDF のrepしか使わない CLI では丸ごと無駄になる。**この分岐は「プラグインのアダプタが `IDFKyouReps` へ入らない」ことに依存している** —— アダプタの登録先を増やすときは必ずここも見ること。破ると、そのプラグインぶんのサムネイルと互換動画がエラーも警告も出ないまま作られなくなる（[ADR-0307](../../../documents/adr/0307-skip-plugin-discovery-when-only-idf-is-needed.md)）。

**`LoadIDFRepOnly` のときは、構築の最後の UpdateCache も実行しない。** `GetRepositories` の終わりの `repositories.UpdateCache` は、自動 IDF の全フォルダスキャンとメモリ上のキャッシュの全件作り直しをする。`generate_thumb_cache` / `generate_video_cache` / `clear_cache` は `UnWrapTyped()` で leaf の索引 DB を直接読むので、作り直したキャッシュは使われず、外付けストレージの rep ではスキャンだけで実行のたびに長く待たされていた。**その代わり、一括生成は索引を新しくしない** —— まだ索引に入っていないファイルは、起動中サーバの `update_cache` の後で対象になる。同期スクリプトでは `update_cache` を一括生成より前に置くこと（今の呼び出し元はどれもそうなっている）。CLI がサーバと同じ `gkill_id.db` へ別々に IDF を実行すると、DUID でないファイルに ID を二重に発行しうるので、CLI 側でスキャンを戻さないこと。**`LoadIDFRepOnly` の CLI で、メモリ上のキャッシュ rep を通して読む処理を書かない**（空のまま）。守るテストは `dao/gkill_dao_manager_load_idf_rep_only_test.go` の `TestGetRepositoriesLoadIDFRepOnlySkipsUpdateCache`、経緯と却下案は [ADR-0228](../../../documents/adr/0228-idf-only-cli-skips-update-cache.md)。

## 関連スキル

- [gkill-go-backend](../gkill-go-backend/SKILL.md) — 派生キャッシュの構造・rep名で利用者を分離できない理由
- [gkill-build-test](../gkill-build-test/SKILL.md) — ビルドと E2E の実行手順

## 詳しい設計と却下案（ADR）

- [ADR-0705 派生キャッシュはユーザー別ディレクトリ](../../../documents/adr/0705-per-user-derived-cache-dir.md)
- [ADR-0211 パターン展開は対象ツリー全体をたどらない](../../../documents/adr/0211-expand-rep-patterns-without-walking.md)
- [ADR-0212 派生キャッシュのスキャンはディレクトリ列挙](../../../documents/adr/0212-derived-cache-scan-lists-directories.md)
- [ADR-0213 変換するのは再生できないものだけ](../../../documents/adr/0213-transcode-only-what-the-browser-cannot-play.md)
- [ADR-0307 IDFだけ要る経路ではプラグインを探索しない](../../../documents/adr/0307-skip-plugin-discovery-when-only-idf-is-needed.md)
- [ADR-0227 互換動画の「変換不要」も判定の世代つきでディスクにマークを残す](../../../documents/adr/0227-persist-no-compat-video-verdict-on-disk.md)
- [ADR-0228 IDFだけの CLI では構築時の UpdateCache を実行しない](../../../documents/adr/0228-idf-only-cli-skips-update-cache.md)
- [ADR-0232 元データが無くなったキャッシュを30日の猶予を置いて自動で消す](../../../documents/adr/0232-remove-unused-caches-after-30-days.md)
- [ADR-1004 Windows インストーラーは Inno Setup の画面だけを持ち、処理はサブコマンドに置く](../../../documents/adr/1004-windows-installer-is-inno-setup-over-subcommands.md)
- [ADR-0323 プラグインは config.json の language で7言語に訳し、記録の値も訳す](../../../documents/adr/0323-plugins-translate-by-config-language.md)
- [ADR-1005 AI アプリへの MCP 登録は ai_clients が行い、gkill が書いたままの項目だけを外す](../../../documents/adr/1005-installer-registers-gkill-to-ai-clients.md)
- [ADR-1006 ffmpeg は install_tools が $GKILL_HOME/tools に置き、使うたびに探す](../../../documents/adr/1006-install-tools-puts-ffmpeg-under-gkill-home.md)
- [ADR-1009 install_tools all は全部入れ、入れられないものだけを飛ばす](../../../documents/adr/1009-install-tools-all-installs-everything.md)
- [ADR-1007 意味検索用のデータを毎日作るタスク](../../../documents/adr/1007-daily-task-prepares-semantic-cache.md)
- [ADR-0132 画像のデータ作りは、計算している間に次のファイルを準備し、一番速い計算のしかたを保存する](../../../documents/adr/0132-prepare-media-while-computing.md)
- [ADR-0136 文の検索用データも、その端末で一番速い装置で作る](../../../documents/adr/0136-compute-texts-on-the-fastest-device.md)
- [ADR-0137 意味検索用のデータの作成を画面から始める・止める](../../../documents/adr/0137-start-and-stop-semantic-cache-from-screen.md)
- [ADR-0327 同梱プラグインのデフォルトの取り込み元は利用者ごとのデータのフォルダの下](../../../documents/adr/0327-plugin-data-folder-per-user.md)
- [ADR-0133 プラグインの本文は、開いたときに見えている文字を意味検索の対象にする](../../../documents/adr/0133-search-plugin-contents-as-displayed.md)
- [ADR-0118 意味検索は gkill の中で計算し、データは generate_semantic_cache だけが作る](../../../documents/adr/0118-semantic-search-runs-in-process.md)
