---
name: gkill-cli-ops
description: "gkill の CLI サブコマンドと運用（src/server/gkill/main/）の約束。gkill_server / gkill の2配布形態、Windows インストーラーが呼ぶ setup / autostart / plugin と窓なしの起動用 exe gkill_launcher（手順の順序・DB を書かない・作ったアカウントにだけ印・config.json を残す・ジョブオブジェクト）、AI アプリへ MCP を登録する ai_clients（gkill が書いたままの項だけ消す・起動中の Claude Desktop には書かない）、update_cache と add_tag が起動中サーバの HTTP クライアントであること、configs 直書きの自己発行セッションとその権限、add_tag のルール JSON（FindKyouQuery）と rep_types_in_sidebar の展開・拒否する指定・消したタグは付け直すこと、clear_cache のユーザー別派生キャッシュ（thumb/video/zip/plugin）、generate_plugin_cache がプラグインを --gkill-build-cache で単独起動して同期構築すること（結果行 built / no_cache の完全一致・旧バイナリの exit 2 と空 stdout は失敗・稼働中サーバの常駐ビルダと同じ cache.db に2つの書き手）、ffmpeg と意味検索のモデルを $GKILL_HOME/tools へ入れる install_tools（探すのは使うたび・PATH より先・失敗の印の期限・--ignore_path）、意味検索用のデータを毎日作るタスク、CLI フラグ一覧、RunE + SilenceUsage/SilenceErrors と errors.Join を扱う。src/server/gkill/main/・gkill_options/・external_tools/・local_rep_cache_path.go を編集するとき、サブコマンドを足すとき必読。「削除したタグが復活する」「キャッシュがディスクを埋める」「ffmpeg を入れたのに使われない」の調査でも必読。"
---

# CLI サブコマンドと運用の約束

対象: `src/server/gkill/main/**` / `src/server/gkill/main/common/gkill_options/**` / `src/server/gkill/external_tools/**` / `src/server/gkill/dao/reps/local_rep_cache_path.go`

**このファイルは全文が、実際に起きた事故の再発防止である。該当作業では飛ばさずに読むこと。**
多くは「例外もエラーも出さずに静かに壊れる」種類で、破っても目の前ではエラーにならない。

### Two Deployment Modes

- **`gkill_server`** (`src/server/gkill/main/gkill_server/main.go`): Headless HTTP server (browser/PWA)
- **`gkill`** (`src/server/gkill/main/gkill/main.go`): Desktop app wrapping server with go-astilectron

Both use cobra for CLI with shared subcommands: `version`, `dvnf`, `generate_thumb_cache`, `generate_video_cache`, `optimize`, `update_cache`, `clear_cache`, `generate_plugin_cache`, `generate_semantic_cache`, `reset_password`, `add_tag`, `migrate`, `install_tools`. `idf`, `mcp` and the Windows installer's `setup` / `plugin` / `autostart` / `ai_clients` are registered by `gkill_server` only (`main/gkill/main.go` does not register them). `mcp --kind read|write|readwrite [--transport stdio|http] [--config <path>]` is the MCP server (an HTTP client of the running gkill_server, like `update_cache` / `add_tag`; `main/common/mcp.go` is wiring only, the implementation is package `gkill/mcp` — see [gkill-mcp](../gkill-mcp/SKILL.md)). It replaces the parent's `PersistentPreRun` with its own so that `gkill_log.InitNamed("gkill_mcp_<kind>", "gkill_mcp", ...)` opens `logs/gkill_mcp_<kind>*.log` instead of `gkill*.log`, and never mirrors to stdout (stdout is the JSON-RPC channel in stdio mode). Default listen address: `127.0.0.1:9999` with "local access only" on (loopback-only; the constants live in `dao/server_config/server_config.go`, see [gkill-go-backend](../gkill-go-backend/SKILL.md)), TLS disabled, initial user `admin` with no password. Serving other machines on the LAN is an explicit change in the server settings screen (address + local-only), not a default.

`update_cache` and `add_tag` are **HTTP clients of the running server**, not offline operations — they need gkill_server to be up. Neither can log in with a password (Argon2id), so they mint a short-lived session by writing a row into `configs/account_state.db` directly (`main/common/password_admin.go`: `issueLocalSession` / `issueLocalAdminSession`); the trust basis is being able to write the config dir on the same machine. `update_cache` uses an admin session; `add_tag` uses **the target user's own session**, because `/api/get_kyous` and `/api/add_tag` act as the session's user and an admin session would see admin's repositories. Both resolve the endpoint through `common.ResolveLocalServerEndpoint` (reads `server_config.db`, skips TLS verification for the localhost self-signed cert).

**`add_tag` のルールは検索条件 JSON そのもの。**`add_tag <user_id...> --rules_file <path> | --rule '<json>' [--dry_run]`（2026-09 に `auto_tag` から改名。旧 `--tag_by_rep_prefix` / `--tag_by_rep_name` は撤去）。ルール1件は `{"tag": "<タグ名>", "query": {<FindKyouQuery JSON>}}` で、`--rules_file` はその配列（単一オブジェクトも可）、`--rule` は繰り返し可。`query` はクライアントの `FindKyouQuery` の JSON をそのまま受ける（`main/common/add_tag.go` の `addTagQueryJSON` = `find.FindQuery` の埋め込み + クライアント専用7キー）。**`rep_types_in_sidebar`（画面の「記録種別」= rep 名 `<種別>_<端末>_<日付>` の先頭要素。サーバの `rep_types` とは別物）を書くと、CLI が `/api/get_all_rep_names` の一覧を `rep_to_struct` と同じ規則（`_` で3要素に分かれれば先頭が種別・2つ目が端末、それ以外は名前全体が種別）で分解し、`reps` を上書きしてから送る。**`devices_in_sidebar` 省略＝全端末。実環境の rep は `AutoScreenshot_<端末>_<日付>` の形で増え続けるので、`reps` を列挙する JSON は新しい rep を**静かに取りこぼす**。運用のルールは `rep_types_in_sidebar` で書くこと。端末名に `_` が入る rep は分類されない（UI と同じ）。 **期間を書くキーは `calendar_start_time` / `calendar_end_time`**（旧名 `calendar_start_date` / `calendar_end_date` から改名。互換なし。ルール JSON は gkill が保存場所を知らないので自動変換されず、旧キーのまま渡すと未知キーとして弾かれる。[ADR-0413](../../../documents/adr/0413-rename-calendar-date-to-time.md)）。

復号は厳格で、次の指定は**サーバに触る前に exit 1** にする（理由はどれも「エラーにならず意図と違う範囲に静かに当たる」から）: 未知のキー（`"rep"` の綴り誤りは `reps` 未使用＝全件になる）／絞り込みが1つも無い `query`（`{}`＝全件）／常に0件になる非 null 空配列（`tags: []` `reps: []` `rep_types: []` `ids: []` `period_of_time_week_of_days: []`）／非空の `keywords`・`timeis_keywords`（入力欄の生文字列。`words` / `not_words` を書く）／`update_cache: true`（検索のたびにフルリビルド）／`devices_in_sidebar` 単独／地図3値の一部だけ／`timeis_words` 無しの `timeis_tags`。先頭 BOM は剥がし、旧 `use_*` 形式は `find.MigrateLegacyFindQueryJSON` で受理する。各ルールは展開後の有効な FindQuery を1行 JSON で印字するので、`--dry_run` でそれと `kyous = N` を見てから本番に流す。**UI から貼った JSON は `tags`（チェック済み一覧）・`hide_tags`・`calendar_*` で範囲が狭い**——差分計算は正しいので「target = 0」が静かに出るだけになる。Windows の運用スクリプトは `--rule` を使わない（PowerShell 5.1 はネイティブコマンドへ渡す引数の二重引用符を落とす）。経緯と却下案は [ADR-1002](../../../documents/adr/1002-add-tag-rules-are-find-queries.md)。

「付いているか」の判定は `/api/get_kyous` を2回投げた差分（条件そのまま vs. `tags: [<tag>]` + **`tags_and: true`** を上書き。タグ以外の条件は残るので差分がそのまま未付与分）。`filterTagsKyous` は OR/AND どちらの分岐もタグ名を完全一致（大小無視）で照合する——`gkill` が `gkill_autolog` に当たることはない——ので単一タグの「付いているものだけ」は AND が直接表現。応答の `messages` のうち rep 読み込み失敗・プラグイン失敗の警告は印字する（黙って捨てるとその rep の記録が対象から消えたことに気付けない）。タグ行の ID は画面から付けるときと同じランダムな UUID で、判定はタグ名の差分だけ。だから**画面から消したタグは次回付け直される**（要件は「付いていなければ付ける」。2026-09-11 の判断）。かつては (対象ID, タグ名) の UUIDv5 にして「消したタグは復活しない」を実現していたが、その考慮が不要になったのでやめた——決定的 ID へ戻すと消したタグが二度と付かなくなる（`TestNewAddTagRowUsesFreshUUIDAndAppName` が固定）。裏返しの trade-off として、付与済み判定を取りこぼしたとき（キャッシュが古いまま実行した等）の同名2行を防ぐ保険は無い。運用スクリプトが直前に `update_cache` を回すのはそのため。`CREATE_APP` は `gkill_add_tag`（出所の表示用。判定には使わない。旧 auto_tag 分は `gkill_auto_tag` のまま残る）。

`clear_cache <thumb|video|zip|plugin|semantic|all> <all|user_id...>` deletes the on-disk derived caches (`thumb_cache` / `video_cache` / `zip_cache` / `plugin_cache` / `semantic_cache`). The target is required (matching `generate_thumb_cache`/`optimize` etc. which require positional user args): pass the literal `all` to remove the whole cache dirs under `$HOME/gkill/caches/` globally (no user context needed), or one or more user_ids to load each user's repositories (`LoadIDFRepOnly`) and clear only that user's IDF-rep caches via `IDFKyouReps.Clear{Thumb,Video,Zip}Cache(userID)`. `plugin` and `semantic` modes are plain directory removals (`ClearPluginCache` / `ClearSemanticCache`) and skip the repository load entirely. Unlike the others, `semantic` is not regenerated on access — `generate_semantic_cache` has to run again (hours for tens of thousands of records). Missing target or unknown mode prints usage. All three derived caches are keyed per user — `caches/zip_cache/{userID}/{repName}/{sha1(zipPath)}/` and `caches/{thumb,video}_cache/{userID}/{repName}/` — built by `derivedCacheDirForUser` in `dao/reps/local_rep_cache_path.go`. Rep names are NOT unique across users (`filepath.Base(contentDir)`, no UNIQUE constraint), so name matching alone cannot isolate them; that's why all three `Clear*Cache(userID)` take the user id. Thumb/video have no dedicated route — they are only reachable via `/files/{repName}/...?thumb=`. rep名の照合では原理的に守れない理由は [ADR-0705](../../../documents/adr/0705-per-user-derived-cache-dir.md)。

**`generate_plugin_cache <plugin_name|all> <user_id...>` はプラグインを単独モードで直接起動して同期構築する。稼働中サーバには頼らず、stdio プロトコルにもコマンドを足さない。**（`main/common/generate_plugin_cache.go`、2026-09-16）プラグインのキャッシュ（`caches/plugin_cache/{user}/{plugin}/cache.db`）は常駐ビルダが stdio の初回呼び出しの後に非同期で作るので、同期で新しいデータを置いても誰かが画面を開くまで取り込まれず、`update_cache` が作る型別索引も古い cache.db を読む。そこで各プラグインバイナリを `--gkill-plugin-dir <dir> --gkill-user-id <user> --gkill-protocol-version <v> --gkill-build-cache` で起動し（`--gkill-print-manifest` と同じ「stdio ループに入らない起動」の型。SDK 側は `sdk.Run` が `Handler.BuildCache` を同期で1回呼んで終わる）、終わるまで待つ。`plugin_name` は manifest.json の `name`（＝フォルダ名）の完全一致で、無い名前は何も起動せず利用可能な名前を stderr に列挙して exit 1。**利用者の実在確認（account.db）はプラグインの走査より前に置く** —— 走査（`PluginManager.DiscoverPlugins`）は `plugins/{user}/` を MkdirAll するので、打ち間違えた user_id のたびにディレクトリが増える。実行ファイルの解決は `reps.PluginExecutablePath`（Windows の `.exe` 付与）を常駐起動と共有し、CLI 側で再実装しない。**成否は子プロセスの stdout 全体（前後の空白を除く）が `built` か `no_cache` に完全一致するときだけ成功**: exit 0 で stdout が空なのは「フラグを無視して stdio ループに入り stdin EOF で終わった」旧 SDK・古い独自実装のバイナリ、exit 2 は Go の `flag` が未知フラグで落ちた旧 SDK のバイナリで、どちらも失敗として報告する（静かに成功にしない）。SDK を使わないプラグインは自前で結果行を返す必要がある（`gkill_plugin_uguisu` は 2026-09-16 から `no_cache` を返す。配布前の古いバイナリが混ざっている間はその1本だけ失敗行が出る）。子の stdin は繋がない（nil。旧バイナリが EOF で自然に終わりハングしない）、stderr は素通し、stdout だけ捕捉、タイムアウト無し（fitbit の初回構築は実測で数分かかり環境により数倍ぶれる）、プラグインは**逐次**（並列は stderr が混ざり、fitbit の並列パーサが数 GB の ZIP を同時に開く）、1本失敗しても残りを続けて `errors.Join`。`BuildCache` が nil のプラグイン（雛形の `gkill_example`）は `no_cache` で成功扱い（`all` で毎回赤くしない）。**承知の上の制約**: サーバ稼働中に同じプラグインの常駐ビルダが走っていれば同じ WAL の cache.db に2プロセスが書く（`busy_timeout` 6秒で破損はしないが、衝突した側はその周回だけ失敗して次回やり直す。CLI なら exit 1 → 再実行）。サーバ側の型別索引は次の `update_cache`（か TTL 5分）まで新しい cache.db を読まないので、同期スクリプトでは `generate_plugin_cache all <user>` を `update_cache` の**前**に置く。経緯と却下案（HTTP API 追加／stdio に build_cache コマンド／ポーリング／並列／タイムアウト）は [ADR-1003](../../../documents/adr/1003-generate-plugin-cache-runs-plugin-standalone.md)。守るテストは `main/common/generate_plugin_cache_test.go`（偽プラグインをテストバイナリ自身で起動）、`plugin/sdk/build_cache_test.go`（同梱11本の `BuildCache` 配線をソース走査で固定）。

**`generate_semantic_cache <all|user_id...> [--rules_file <path>] [--max_minutes <n>] [--kinds <text,document,image,audio>] [--retry_failed] [--rebuild_concepts]` は、起動中サーバの HTTP クライアントで、計算だけをこのプロセスで行う。**（`main/common/generate_semantic_cache.go`。[ADR-0118](../../../documents/adr/0118-semantic-search-runs-in-process.md)）`/api/get_semantic_pending_texts` で「まだベクトルの無い文」を新しい順に受け取り、CPU の半分で計算して `/api/add_semantic_vectors` へ小分けに返す。
- **キャッシュのファイルに自分で書かない。** 書き手がサーバと2つになると、書いている途中の読み取りを防ぐ仕組みが要る
- セッションは `add_tag` と同じく**対象の利用者本人**のもの（`issueLocalSession`）。数時間かかるので、動いている間は期限を延ばす
- **途中で止めても、計算し終えた分は送ってから終わる**（Ctrl+C・時間切れ・途中の失敗）。次は残りから始まる。時間切れは失敗ではなく exit 0
- **ファイルの中・画像・録音も同じコマンドで作る**（`generate_semantic_files.go`。[ADR-0123](../../../documents/adr/0123-image-search-with-a-second-model.md)・[ADR-0125](../../../documents/adr/0125-search-inside-files.md)）。ファイルを開くのも、画像の部品を読むのもこのプロセスだけで、サーバには読ませない（壊れたファイルでサーバを止めない・メモリを二重に使わない）。順番は、最近のものが先に探せる並び（文 → 最近30日の文書 → 最近30日の画像 → 古いもの → 録音）を崩さない
- 1つのファイルの失敗は理由を送って次へ進む。`semantic_engine.ErrRejected`（渡したものが悪い）とエンジンの停止を混ぜない —— 混ぜると、エンジンが止まっただけで残りの全部が「読めないファイル」として記録される
- `--rules_file` の復号と検証は `add_tag` と共有する（`loadQueryRules`）。違うのは、`tag` が要らないことと、絞り込みの無い条件（全部の記録）を許すことだけ。片方だけに検証を足さない
- 送ったのに未作成のままの文があれば、同じものを計算し続けずに止まる
- モデルが無ければ、サーバに触る前に exit 1
- 毎日動かすのは Windows のタスクだけ（下の `autostart`。ADR-1007）。サーバの中に定期実行を足さない（「自動では作らない」は利用者の判断）

**`migrate [--dry_run]` はサーバを止めて実行する、データの形の移行。** 起動中サーバの HTTP クライアントではなく、設定 DB を直接扱う唯一のサブコマンド（`main/common/migrate.go` → `dao/migration`）。このホームの待受アドレス（`--address` があればそちら。全インターフェースならループバック）へ TCP で繋がれば、何もせずに止まる。`--dry_run` と「やることなし」は読むだけなので稼働中でも動く。移行の前に、手順が触る設定 DB を `VACUUM INTO` で `$GKILL_HOME/backups/migrate_<元>_to_<新>_<日時>/` へ写し、終わったら `server_config.db` に `DATA_VERSION` を記録する。やることが無ければ何もしないで成功する（Android や配置手順が毎回呼べるように）。**新規のホーム（`server_config.db` が無い）では何も作らない** —— 作ると以後「新規」と判定できず、新規作成時の版の記録が飛ぶ。サーバ側は `InitGkillServerAPI` が DAO を開く前に照合し、移行が済んでいなければ理由と打つコマンドを **stderr へ直接**出してから止まる（`gkill_log.Fatal` はログファイルにしか書かないので、それだけだと Android・E2E・黒い窓のどれにも理由が見えない）。照合は `PersistentPreRun` に置かない（`version` はツールが常用するので止めてはいけない）。**デスクトップアプリ版（`main/gkill/main.go`）だけは、Android の APK ラッパと同じく `InitGkillServerAPI` の前に自分で移行する**（`MigrateBeforeAppStart`。中身は `migrate` と同じ入力 `migrateRunOptionsForHome`）。gkill.exe は `-H windowsgui` のコンソールを持たないアプリで、stderr の案内が誰にも見えず、Windows 向け zip には gkill_server.exe も入っていないため。同じ理由で、デスクトップ版の `Run` の中で起動を止めるときは `gkill_log.Fatal` を直接呼ばず `exitWithStartupError`（Windows ではメッセージボックス）を通す（`main/gkill/main_test.go` がソース走査で固定）。サーバ版は起動時に移行しない。[ADR-0224](../../../documents/adr/0224-data-migration-runs-only-by-explicit-migrate.md)。

**Windows インストーラー（Inno Setup）が呼ぶ `setup` / `autostart` / `plugin` と、起動用 exe `gkill_launcher`。**（ADR-1004、2026-11-30）
インストーラーの Pascal は画面と呼び出し（写す前の `autostart stop`・写した後の `setup` 1回・アンインストール時の `autostart unregister`。AI 連携の `ai_clients detect` / `stop` / `remove --managed` は ADR-1005、追加ツールの `install_tools` は ADR-1006、毎日のタスクの `autostart status` / `register_semantic_cache` / `unregister_semantic_cache` は ADR-1007）だけを持ち、処理はここに置く。
- **`setup` は「止める → `migrate` → タスクの登録 → 同梱プラグインを揃える → 起動 → 応答を待つ → アカウント」をこの順で行う**（`main/common/setup.go`。順序は `setup_test.go` が固定）。
  - 移行より先に起動すると移行が止まり、起動より先にプラグインを写さないと Windows では exe を上書きできない
  - どれも冪等で、修復・更新はインストールと同じ手順をもう一度通す
  - 応答を待つ間（`waitLocalServer`）は server_config.db を**読み取り専用で**開く（`resolveLocalServerEndpointReadOnly` → `server_config.OpenServerConfigDAOReadOnly`）。書き込みのコンストラクタ（`ResolveLocalServerEndpoint`）を通すと、作られた直後の DB をサーバと同時に初期化することになり、新規のホームでサーバが UNIQUE 違反で落ちたまま2分待ち続けた（ADR-0225。`setup_test.go` が「待機中に1バイトも書かない」を固定する）
- **アカウントは起動中のサーバの既存 API で作り、DB は直接書かない**（`/api/set_new_password` → `/api/add_user` → `/api/get_server_configs` でトークン → `/api/set_new_password` → 印）。
  - 例外は、初期状態の admin のリセットトークンを account.db から**読む**ところだけ（`reset_password` と同じ扱い）
  - 管理者のセッションは `issueLocalAdminSession`。クイックは admin のパスワードを乱数にして捨てるので、修復で入り直す手段はこれしかない
  - **印（ADR-0715）は、その実行で作ったアカウントにだけ付ける**（修復で、管理者が外した印を戻さない）
  - カスタムのパスワードは `--account_file`（`key=value`）で受け、読んだら消す。コマンドラインに載せない
  - カスタムでもパスワードなしの印（`passwordless_local_login=true`）を付けるなら `password` は空でよく、クイックと同じく乱数を設定して捨てる。印を付けないのに空なら止める（未設定のまま作ると、リセット待ちとしてログインから弾かれる。ADR-0715）
- **`plugin install|uninstall|list <user> ...` は exe と manifest.json だけを写し、`config.json`（利用者のプラグイン設定はここにしか無い）を残す。**
  - フォルダごと置き換えると、読み込み元の指定が黙って消える
  - **外す（`uninstall`・setup の選択外し）ときも `source_archive/`（ログを読むプラグインが写した取り込み元のログ）だけは残す**（`uninstallPlugin`。ADR-0324）。元のアプリが消したログの唯一の写しになっていることがある。残ったフォルダには manifest.json が無いので、gkill はプラグインとして扱わない
  - `setup --components` は Inno の選択の並び（`main,plugins\<名前>`）から名前を拾う。Inno がコンポーネント名を小文字で返すので、同梱プラグインの名前は小文字に限る（ビルドが止める）
- **`setup --plugin_language <言語>` は、置いた同梱プラグインの config.json に `language` が無いときだけ書く**（`main/common/setup_plugin_language.go`。インストーラーは `ActiveLanguage` を渡す。ADR-0323）。
  - 再インストール・修復で、利用者が設定画面で選んだ言語（空文字＝OS に合わせる、も含む）を戻さない
  - config.json が無ければ、先にプラグインを `--gkill-init-config` で単独起動して雛形を作らせる（stdout の全文が `config_ready` のときだけ成功）。language だけの config.json を先に書くと、説明と既定値の入った雛形が二度と作られない
  - 書けなくても setup は止めない（そのプラグインは OS の言語で出るだけ）。理由は出力に出す
- **`setup --plugin_archive_sources on|off` は、置いたプラグインのうち既定の config.json（`--gkill-print-config`）に `archive_sources` があるものだけ、その値を上書きする**（`main/common/setup_plugin_archive.go`。ADR-0324）。
  - インストーラーは「ログを保管する」のチェックを画面で見せたときだけ渡す（無人実行と、保守で「プラグインを足す・外す」以外を選んだときは渡さない）。渡さなければ setup は config.json の `archive_sources` に触らない
  - 書けなくても setup は止めない。理由は `archive_sources: <名前>: …` の行で出力に出す
- **`autostart` はログオン時タスクを `schtasks /Create /XML`（UTF-16）で登録する。** 中身は、その利用者の対話トークン・最小権限、実行時間の上限なし（既定の72時間で止められない）、電池の条件なし。
  - 既定と違う `--gkill_home_dir` / `--address` だけをタスクの引数へ写す（試験用のホームとポートが、タスクから起動したサーバにも届くように）
  - `stop` は `/End` のあと、待ち受けが閉じるまで待つ。新規のホームでは server_config.db を開かない（開くと作ってしまう）
- **意味検索用のデータを毎日作るタスクも `autostart` が持つ**（`register_semantic_cache` / `unregister_semantic_cache` / `status`。名前はログオン時タスクの名前 + `_semantic_cache`。ADR-1007）。
  - **`stop` と `unregister` は必ず2つのタスクの両方に効かせる。** 片方だけにすると、残ったほうが gkill_server.exe を掴んでいて、更新が「使用中」で止まる（計算中の時間帯だけ起きるので気付きにくい）。順番はデータを作る側 → サーバ
  - `register` と `setup` は毎日のタスクに触らない（外した人のところで、更新のたびに復活させない）
  - 時間の上限は付けない（`--max_minutes` もタスクスケジューラ側の上限も。利用者の決定）。未作成の分が無くなるまで続ける
  - 最初の日時は、登録した時刻より後にする（過ぎた日時だと、登録した直後に計算が始まりうる）
  - `status` の1行（`task=semantic_cache registered=0|1 name=…`）はインストーラーが読む。名前を変えると、登録済みなのに外れて見え、そのまま進むと消される
- **`gkill_launcher.exe`（`main/gkill_launcher/`、`-H windowsgui`）は、同じフォルダの `gkill_server.exe` を窓なし（`CREATE_NO_WINDOW`）で起動する。**
  - 標準出力と標準エラーは `<home>/logs/gkill_server_console.log` へ書く。起動直後に失敗で終わったら、ログの末尾をメッセージボックスで見せる（窓が無いので、ほかに知らせる手段が無い）
  - **サーバの起動以外に使うときは、先頭に `--background_job <名前>` を付ける**（英小文字と `_`）。ログを `logs/gkill_<名前>_console.log` に分け、失敗しても窓を出さない。付けずに動かすと、動いているサーバのログを前回の分へ回して消し、gkill を止めている日に毎日窓が出る
  - サーバはジョブオブジェクト（`KILL_ON_JOB_CLOSE`）に入れる。`schtasks /End` でランチャが止まると、サーバとプラグインもまとめて止まる。外すと、タスクを止めてもサーバが残り、更新で exe を上書きできない
- **`ai_clients detect|add|remove` は AI アプリ（Claude Desktop・Claude Code・ChatGPT/Codex・Antigravity）の設定に MCP の項を足す・外す**（`main/common/ai_clients*.go`、ADR-1005）。`setup --ai_clients <列> --ai_kind read|readwrite` はアカウントの後にこれを呼ぶ（渡さなければ触らない）。`ai_clients stop [--exe <exe>]` は AI アプリが起こした gkill（同じ exe の `mcp`）だけを止める。インストーラーが上書き・アンインストールの前に呼ぶ（AI アプリを開いたままだと exe を掴まれて「使用中」で止まる）。待ち受けるサーバは止めない
  - 項は exe のフルパス + `--gkill_home_dir <絶対パス> mcp --kind <種別>`。資格情報は書かない（ADR-0638 の自己発行セッションで入る）。接続先は既定と違うときだけ `GKILL_BASE_URL`
  - **消すのは gkill が書いたままの項だけ。** 書いた項の指紋を `$GKILL_HOME/configs/ai_clients.json` に残し、今の指紋と一致するときだけ消す。利用者が書き換えた項・gkill 以外が書いた同じ名前の項には、足すときも消すときも触らない（ChatGPT・Codex が塊の中に書き足すツールの許可 `tools` は指紋に入れない。入れると一度許可した利用者の項を消せなくなる）
  - **起動中の Claude Desktop には書かない**（設定を書き戻される）。`claude.exe` は Claude Code にもあるので、実行ファイルの場所で見分ける
  - Claude Code は公式 CLI（`claude mcp add <名前> --scope user -e … -- …`。名前を `-e` より前に置く）。ほかはバックアップ → 一時ファイルから差し替え → 読み直し。JSON はキーの並びを保ち、TOML は目印で囲んだ塊を足すだけで、書く前に全体を解析して壊すなら書かない
  - `detect` はホームに何も作らない（親の `PersistentPreRun` のログ初期化を通さない）。インストーラーはインストールの前に呼ぶ

**`install_tools [all|ffmpeg|semantic|semantic_image] [--list|--remove|--ignore_path]` は ffmpeg / ffprobe を `$GKILL_HOME/tools/ffmpeg/` へ、意味検索のモデルを `tools/semantic/` へ入れる。**（ADR-1006、2026-12-16。`main/common/install_tools.go` は引数だけで、中身はパッケージ `external_tools`）サーバには触らず、DB もログも開かない。
- **探す・入れるは `external_tools` の1か所だけ。** 探す順は「install_tools が入れたもの → PATH」で、使うたびに探す（2秒だけ使い回す）。`exec.Command("ffmpeg", …)` のように名前で起動したり、起動時に1回だけ探して覚えたりしないこと —— 入れたのに使われない、がエラーも警告も出ずに起きる（`dao/reps/idf_ffmpeg_input_formats_test.go` がソースを走査して落とす）
- **配布物の表（`catalog.go`）は版を固定した https の URL・大きさ・SHA-256 の組。** 「最新版」の URL にしない（照合できない）。版を上げるときは3つ（Linux は要る glibc の版 `MinGlibc` も）を揃えて直し、実際に入れて**サムネイルと動画の変換の両方**を確かめる（ffmpeg 9 で `-vsync` が無くなり、変換だけが全部失敗した。手元の古い ffmpeg で回すテストでは気付けない）。GPL の ffmpeg なので gkill の配布物には入れない
- **意味検索のモデルは、どの環境でも同じもの**（Hugging Face のコミットを固定した URL。zip ではなくファイル3つ）。ffmpeg と違うのは、Termux でも `pkg` を使わないこと、`-version` の代わりに読み込んで1文を計算して確かめること、`--ignore_path` が関係しないこと
  - **`SemanticModelVersion` を変えない。** 作ったデータと一緒に保存していて、変えると利用者のデータが全部作り直しになる。モデルを本当に替えるときだけ変える
  - **画像検索のモデル（`semantic_image`。約 890 MB。`catalog.go` の値）は `all` に入れない。** 使わない人に取らせない。Termux だけは `pkg` の `llama-cpp` を使い、先に `pkg upgrade` が要る（古い部品が混ざると起動しない）。入れた後に、違う2枚の画像から違うベクトルができることを確かめる
  - 引数なし（`all`）は文のモデルの約 280 MB も取る。ffmpeg だけを案内する文では `install_tools ffmpeg` と書く
- **新しい版のフォルダーへ置く → `-version` が動くことを確かめる → `installed.json` を差し替える**の順を崩さない。逆にすると、途中で失敗したときに今まで使えていた ffmpeg まで失う。前の版のフォルダーはその場で消さない（動いている ffmpeg が掴んでいる。次の実行で24時間より古ければ消す）
- **何度呼んでも成功する**（入っていれば通信しない）。配布スクリプトが毎回呼ぶので、冪等を崩さない。`--list` はホームに何も作らない（1行1件。空白を含みうる `path=` は必ず最後）
- **インストーラーが出力を読んでいる。** `--list` の項目の名前、進み具合が改行つきの1行であること、失敗の理由が `install_tools` で始まる1行であることを変えない（`windows_installer.test.mjs` が両側を突き合わせる）。`setup` の中からは呼ばない（ダウンロードの間 gkill が止まったままになる）
- **`--ignore_path`**: サーバをサービス（LocalSystem）で動かしていると、実行した人の PATH の ffmpeg がサーバから見えない。PATH のものを「入っている」と数えず、gkill 専用に入れる
- **環境変数 `GKILL_HOME` は採らない**（`ai_clients` と違う）。サーバが採らないので、採るとサーバの見ない場所へ入れる
- Termux では、ffmpeg は `pkg install -y ffmpeg` を代わりに実行し、日時だけ残す。ffmpeg の表に無い環境（macOS・32 ビット ARM の Linux・glibc が 2.35 より古い Linux）は、何も取らずに手で入れる方法を出して exit 1
- ffmpeg が無い間の失敗の印の扱いは [gkill-go-backend](../gkill-go-backend/SKILL.md)「派生キャッシュの「失敗の印」は」

### CLI Flags

| Flag | Default | Description |
|---|---|---|
| `--gkill_home_dir` | `$HOME/gkill` | Home directory for all data/config/logs |
| `--address` | (none) | Override listen address (e.g. `:19999`, `127.0.0.1:19999`). Runtime-only override — the config DB `ADDRESS` value is left untouched, so the settings UI may show a different address than the one actually bound. Resolved via `gkill_options.ResolveServerAddress` / `ServerAddressPortSuffix` |
| `--disable_tls` | `false` | Disable TLS enforcement |
| `--disable_semantic` | `false` | Do not search by meaning. Takes precedence over `disable_semantic` in the server config (ADR-0122) |
| `--semantic_gpu_layers` | `0` | Layers of the image search model to run on a GPU, using `llama-server` on PATH. Falls back to the CPU (ADR-0123) |
| `--cache_in_memory` | `true` | Cache repository data in memory |
| `--cache_reps_local` | `false` | Cache repositories locally |
| `--goroutine_pool` | `runtime.NumCPU()` | Goroutine pool size |
| `--cache_clear_count_limit` | `3000` | Cache item limit before clearing |
| `--cache_update_duration` | `1m` | Cache refresh interval |
| `--pre_load_users` | (none) | Pre-load specified users' repositories on startup |
| `--log` | `error` | Log level: `none`, `error`, `warn`, `info`, `access`, `debug`, `trace`, `trace_sql`。プラグインの子プロセスへも環境変数 `GKILL_LOG_LEVEL` で継がれる |
| `--log_rotate_max_bytes` | `33554432` (32 MiB) | 1ログファイルの上限。0以下は回転を無効化する |
| `--log_rotate_keep` | `5` | 保持する旧世代数。0以下は旧ファイルを退避せず破棄する |

- `gkill/main/common/` — Shared CLI commands, server initialization, logging
- `gkill/main/common/gkill_options/` — CLI flag definitions and directory structure

**CLIサブコマンドは `RunE` + `SilenceUsage/SilenceErrors`**（指摘 M-8）。失敗で exit 1（main の `log.Fatal` が唯一のエラー出力）。ユーザごとのループは `errors.Join` で集約し、途中失敗でも成功分の結果（reset_password の URL 等）はその場で即出力してから続行する（`os.Exit` を足すと defer のセッション後始末が飛ぶので RunE 経由で返す）。**互換注意**: リポジトリ外の運用スクリプト（同期・配置）が update_cache の失敗を初めて exit code で観測する。`add_tag` は長時間実行向けに `issueLocalSession` の `refresh` でセッション期限を延長する（ルールごとの収集前と、付与の500件ごと。TTL は5分）。ルールの書式誤りは RunE のエラーに加えて stderr にも出す——`log.Fatal` はログファイルにしか書かず、端末には usage と exit 1 しか見えないため。

**利用者が端末で読む文言は `cli_lang.Text(ja, en)` で日英の両方を書く**（`gkill/cli_lang`。いま対応しているのは `ai_clients`・`install_tools`・`generate_semantic_cache`・`migrate` とデータ移行の表示。サンプルデータのバッチやインストーラーの窓に出るため）。OS の表示言語が日本語なら日本語、それ以外は英語。番兵エラーは `cli_lang.Error(ja, en)`（`errors.Is` で比べられる）、移行の手順は `Step.DescriptionEn` も書く（テストが空と非 ASCII を落とす）。文言を使うパッケージのテストは `TestMain` で `cli_lang.SetJapaneseForTest(true)` を呼んで日本語に固定する（テストを回す PC の言語で結果が変わらないように）。cobra の `Short` とフラグの説明、ログ（slog）は日本語のまま。画面の i18n（`src/locales/` の7言語）は使わない —— CLI の文言は `%w` やパスを含み画面と共有せず、クライアントの束にも載ってしまうため。

**ログは統合ファイルとレベル別ファイルへ同時に出し、両方へ同じ回転設定を適用する。**
既定は32 MiB・5世代で、現在のファイルを `.1`、古いものを `.2` 以降へ送る。
Windows は開いたファイルを rename できないため、回転時の Close → rename → reopen の順序を変えないこと。
回転失敗は本体を止めず書き込みを続ける。**プラグインの子プロセスへはレベルと回転設定を環境変数で継ぐ**（`GKILL_LOG_LEVEL` / `GKILL_LOG_ROTATE_MAX_BYTES` / `GKILL_LOG_ROTATE_KEEP`。`gkill_log.Init()` の `ExportEnvForChildProcesses` が書き出し、SDK の `sdk.Run` が `logs/gkill_plugin_<name>*.log` を同じ語彙・同じ回転で開く。`GKILL_HOME` と同じ環境継承なので起動側の `cmd.Env` は触らない。[ADR-0313](../../../documents/adr/0313-plugin-logs-through-gkill-log.md)）。`gkill_log_test.go` が統合・分割の二重出力、静的フィールド、
Windowsでの世代回転、無効化時の非回転を固定する。

**`generate_thumb_cache` / `generate_video_cache` は1件ずつ stat しない。** 生成対象を親ディレクトリごとに `os.ReadDir` して、その列挙結果からキャッシュ名に要るファイルサイズを取る。キャッシュ側もrepごとに1回列挙して名前の集合と突き合わせる（生成済みと `.failed` の印を同じ列挙から2集合で取り、印のある対象は goroutine へ投入しない）。**「キャッシュ名の接頭辞（パスのSHA1）だけ見てサイズを無視する」近似を入れてはいけない** —— 差し替わったファイルのサムネイルが古いまま出続け、しかも画面で見ているぶんには正しいので原因に辿り着けない（[ADR-0212](../../../documents/adr/0212-derived-cache-scan-lists-directories.md)）。ファイル単位の並列化に `threads.Go` を使わないこと（rep単位のファンアウトが既にスロットを持っているので入れ子になる。[ADR-0206](../../../documents/adr/0206-no-nested-threads-go.md)）。

**互換動画へ変換するのは、原本のまま再生できると言い切れないものだけ。** 判定は `videoNeedsCompat`（コンテナ×映像コーデック×画素形式×プロファイル×音声）で、**分からないもの・probe失敗はすべて変換する側に倒す**。クライアントには再生失敗の受け皿が無く、再生できなければエラーも出ずに無音の黒枠になる。緩める向きの変更をするなら受け皿を先に作ること。変換に失敗したら `<キャッシュ名>.failed` を残して次回以降やり直さない（**ctx が切れているときは印を残さない** —— ブラウザが待ちきれずに切っただけのものを恒久的な失敗として焼くと、変換できる動画が二度と変換されなくなる）。印を消すのは `clear_cache video <利用者ID>`（[ADR-0213](../../../documents/adr/0213-transcode-only-what-the-browser-cannot-play.md)）。

**rep 定義のパターン展開は対象ツリーを歩かない。** `GetRepositories` は `**` を含まないパターンを親ディレクトリ1回の列挙で展開する（[ADR-0211](../../../documents/adr/0211-expand-rep-patterns-without-walking.md)）。

**`LoadIDFRepOnly` のときはプラグインを探索しない。** 探索は1プラグインにつき1サブプロセスを起動するので、IDF のrepしか使わない CLI では丸ごと無駄になる。**この分岐は「プラグインのアダプタが `IDFKyouReps` へ入らない」ことに依存している** —— アダプタの登録先を増やすときは必ずここも見ること。破ると、そのプラグインぶんのサムネイルと互換動画がエラーも警告も出ないまま作られなくなる（[ADR-0307](../../../documents/adr/0307-skip-plugin-discovery-when-only-idf-is-needed.md)）。

**`LoadIDFRepOnly` のときは、構築の最後の UpdateCache も走らせない。** `GetRepositories` の終わりの `repositories.UpdateCache` は、自動 IDF の全フォルダ走査とメモリ上のキャッシュの全件作り直しをする。`generate_thumb_cache` / `generate_video_cache` / `clear_cache` は `UnWrapTyped()` で leaf の索引 DB を直接読むので、作り直したキャッシュは使われず、外付けストレージの rep では走査だけで実行のたびに長く待たされていた。**引き換えに、一括生成は索引を新しくしない** —— まだ索引に入っていないファイルは、起動中サーバの `update_cache` の後で対象になる。同期スクリプトでは `update_cache` を一括生成より前に置くこと（今の呼び出し元はどれもそうなっている）。CLI がサーバと同じ `gkill_id.db` へ別々に IDF をかけると、DUID でないファイルを二重に採番しうるので、CLI 側で走査を戻さないこと。**`LoadIDFRepOnly` の CLI で、メモリ上のキャッシュ rep を通して読む処理を書かない**（空のまま）。守るテストは `dao/gkill_dao_manager_load_idf_rep_only_test.go` の `TestGetRepositoriesLoadIDFRepOnlySkipsUpdateCache`、経緯と却下案は [ADR-0228](../../../documents/adr/0228-idf-only-cli-skips-update-cache.md)。

## 関連スキル

- [gkill-go-backend](../gkill-go-backend/SKILL.md) — 派生キャッシュの構造・rep名で利用者を分離できない理由
- [gkill-build-test](../gkill-build-test/SKILL.md) — ビルドと E2E の実行手順

## 詳しい設計と却下案（ADR）

- [ADR-0705 派生キャッシュはユーザー別ディレクトリ](../../../documents/adr/0705-per-user-derived-cache-dir.md)
- [ADR-0211 パターン展開は木を歩かない](../../../documents/adr/0211-expand-rep-patterns-without-walking.md)
- [ADR-0212 派生キャッシュの走査はディレクトリ列挙](../../../documents/adr/0212-derived-cache-scan-lists-directories.md)
- [ADR-0213 変換するのは再生できないものだけ](../../../documents/adr/0213-transcode-only-what-the-browser-cannot-play.md)
- [ADR-0307 IDFだけ要る経路ではプラグインを探索しない](../../../documents/adr/0307-skip-plugin-discovery-when-only-idf-is-needed.md)
- [ADR-0227 互換動画の「変換不要」も判定の世代つきでディスクに印を残す](../../../documents/adr/0227-persist-no-compat-video-verdict-on-disk.md)
- [ADR-0228 IDFだけの CLI では構築時の UpdateCache を走らせない](../../../documents/adr/0228-idf-only-cli-skips-update-cache.md)
- [ADR-1004 Windows インストーラーは Inno Setup の画面だけを持ち、処理はサブコマンドに置く](../../../documents/adr/1004-windows-installer-is-inno-setup-over-subcommands.md)
- [ADR-0323 プラグインは config.json の language で7言語に訳し、記録の値も訳す](../../../documents/adr/0323-plugins-translate-by-config-language.md)
- [ADR-1005 AI アプリへの MCP 登録は ai_clients が行い、gkill が書いたままの項だけを外す](../../../documents/adr/1005-installer-registers-gkill-to-ai-clients.md)
- [ADR-1006 ffmpeg は install_tools が $GKILL_HOME/tools に置き、使うたびに探す](../../../documents/adr/1006-install-tools-puts-ffmpeg-under-gkill-home.md)
- [ADR-1007 意味検索用のデータを毎日作るタスク](../../../documents/adr/1007-daily-task-prepares-semantic-cache.md)
- [ADR-0118 意味検索は gkill の中で計算し、データは generate_semantic_cache だけが作る](../../../documents/adr/0118-semantic-search-runs-in-process.md)
