---
name: gkill-plugin
description: "gkill プラグイン（src/plugins/ の独立バイナリ・plugin/sdk/・本体側 dao/reps/plugin_*.go）の約束。manifest.json の provides と型別/付随データ、PluginTypedIndex から即答してプラグインへ往復しない読み取り、stdio のスロット直列化とプロセス回収条件、常駐ビルダ+WAL、Google Takeout の zip 直読みと CRC32+Size 差分、本文表示 plugin-html-view.vue の iframe 注入手順を扱う。src/plugins/・src/server/gkill/plugin/・api/gkill_plugin/・dao/reps/plugin_*.go・plugin-html-view.vue を触るとき必読。「プラグインの本文がときどき空白」「プロセスが殺され続ける」「歩数が2倍になる」の調査でも必読。"
---

# プラグインの不変条件

対象: `src/plugins/**` / `src/server/gkill/plugin/**` / `src/server/gkill/api/gkill_plugin/**` / `src/server/gkill/dao/reps/plugin_*.go` / `src/client/pages/views/plugin-html-view.vue`

**このファイルは全文が、実際に起きた事故の再発防止である。該当作業では飛ばさずに読むこと。**
多くは「例外もエラーも出さずに静かに壊れる」種類で、破っても目の前ではエラーにならない。

## プラグイン一覧と実測仕様

```
  plugins/    # Standalone plugin binaries (each has its own go.mod, manifest.json, executable)
              #   examples/gkill_example/  — sample plugin (fixed Kyou response)
              #   gkill_plugin_antigravity/ — Google Antigravity chat logs. Reads ONLY
              #                              brain/<conversation id>/.system_generated/logs/
              #                              transcript_full.jsonl (1 line = 1 step). The truncated
              #                              transcript.jsonl and the logs/chunks/ copies hold the
              #                              same conversation, so reading them doubles it — the kind
              #                              is decided by FILE NAME only. The records carry NO
              #                              conversation id, so it comes from the nearest UUID-shaped
              #                              ANCESTOR DIRECTORY: one rule for both the live layout and
              #                              the synced one (Kyou/Antigravity_<device>_<date>/<id>/).
              #                              A transcript with no UUID ancestor is reported on the
              #                              config screen, never read under a substitute id. Same id
              #                              in two places = the LARGEST file wins (append-only, like
              #                              vrchat). Kyou IDs are UUIDv5 of (conversation id, role,
              #                              step_index of the unit's first record) — step_index is
              #                              append-stable. Tool results (GENERIC / VIEW_FILE / …) are
              #                              NOT kept (they pair 1:1 with tool_calls and are KB-level
              #                              each); only their `error` becomes a notice. Title and
              #                              project come from conversation_summaries.db, read EVERY
              #                              build without an (mtime, size) diff (SQLite writes by
              #                              page, so neither moves when a title changes) and kept in
              #                              a kyou_cache column, not baked into search_text.
              #                              Body HTML comes from sdk/chatview (ADR-0315); sender
              #                              label 「Antigravity」; chips project / model / duration.
              #                              Same background builder + WAL as codex (ADR-0320).
              #                              A HUMAN utterance's body is the inside of
              #                              <USER_REQUEST> ONLY (splitUserRequest): Antigravity
              #                              wraps every input, so taking the wrapper as the body
              #                              starts every list row with `<USER_REQUEST>`, makes the
              #                              fallback title that literal string, and makes the
              #                              boilerplate's words match nearly every record.
              #                              <ADDITIONAL_METADATA> is DROPPED (it holds only the
              #                              local time, which created_at already has);
              #                              <USER_SETTINGS_CHANGE> goes to the folded preamble and
              #                              NOT into search_text (auto boilerplate). An unknown
              #                              shape (no / unclosed <USER_REQUEST>, text outside the
              #                              blocks, empty body) is kept VERBATIM — same safety
              #                              valve as codex's IDE preamble. cacheSchemaVersion 2
              #   gkill_plugin_archived_git_commit_log/ — Git repositories archived as zip
              #                              (`name/.git/…`, root `.git/…`, several per zip, nested).
              #                              Reads the zip's central directory only (sdk.OpenSources),
              #                              streams the `.git/**` entries into a go-billy memfs and
              #                              opens it with go-git — never extracts. One Kyou per
              #                              commit with the native shape (ID = hash, rep name =
              #                              repository dir name, times = committer, user = author,
              #                              app = "git"), `provides: ["git_commit_log"]` and
              #                              `data_type: git_commit_log` so the native
              #                              GitCommitLogView draws it and commits that also live
              #                              in a working repo collapse to one row. Declares one
              #                              rep name per repository through `rep_names`.
              #                              Same hash in two zips = one row named after the repo
              #                              whose newest commit is latest (renames follow the new
              #                              name; recomputed every build); fingerprint per repo
              #                              is sha256 of (entry name, CRC32, size). Real data:
              #                              tens of zips → thousands of commits / dozens of rep names in about a minute
              #   gkill_plugin_chatgpt/    — ChatGPT conversation history plugin. Reads the export
              #                              ZIP as-is via sdk.OpenSources, never the extracted JSON
              #                              (a loose conversations*.json folder/file is reported as
              #                              `source_problems` on the config screen, not silently 0).
              #                              Per archive `conversations-NNN.json` is preferred, else
              #                              `conversations.json`. Signature = Path:CRC32:Size of the
              #                              entries → whole rebuild on change; the same conversation
              #                              id across zips → the newest update_time wins and the
              #                              other version's messages are dropped (ADR-0310).
              #                              Body HTML comes from sdk/chatview (ADR-0315); the reply's
              #                              message.metadata.model_slug is cached for the chip
              #                              (cacheSchemaVersion 3)
              #   gkill_plugin_claudeai/   — Claude.ai conversation history plugin. Same zip rules as
              #                              chatgpt: `conversations-000.zip` holds one
              #                              `conversations.json` (hundreds of MB in a real export) whose entry mtime is
              #                              fixed at 1980-01-01, so only CRC32/Size can detect change.
              #                              Body HTML comes from sdk/chatview (ADR-0315); the export
              #                              carries no model name, so no chip
              #   gkill_plugin_claudecode/ — Claude Code chat log plugin (one Kyou per human
              #                              message + one per its whole response run,
              #                              source folder configurable, SQLite differential cache).
              #                              A human message is `promptSource` typed / queued (CLI), or
              #                              `sdk` WITH `origin.kind: "human"` (desktop app / Agent SDK,
              #                              where automated inputs are also `sdk` but carry no origin).
              #                              `sdk` without origin, `system` and AskUserQuestion answers
              #                              (`toolUseResult.answers`) fold into the reply as notices.
              #                              Changing the split rule means bumping cacheSchemaVersion.
              #                              Body HTML comes from sdk/chatview (ADR-0315): the LAST text
              #                              of a reply is the body and earlier texts / thinking / tools /
              #                              notices fold into 作業の経過 (same shape as codex); sender
              #                              label 「Claude Code」; chips project / branch / model
              #                              (message.model, cacheSchemaVersion 5) / duration first→last record
              #   gkill_plugin_codex/      — OpenAI Codex CLI rollout logs, same Kyou granularity as
              #                              claudecode. Thread id is the FILENAME uuid, never
              #                              `session_meta.session_id` (absent in nearly half of real files and,
              #                              on a sub-agent, holds the PARENT's id). `session_meta`
              #                              repeats once to a dozen-plus times per file: take identity from the FIRST
              #                              occurrence only (a sub-agent file carries the parent's
              #                              meta as its second) but merge cwd/git/originator across
              #                              all. Conversation comes from `event_msg` only: before
              #                              0.151 `user_message`/`agent_message`, from 0.151 on ONLY
              #                              `item_completed` (`UserMessage`/`AgentMessage`/`Reasoning`;
              #                              reading just the old lane silently folds a whole session
              #                              into one tool-only reply). A turn holding the old lane
              #                              drops the item lane (no doubles). Never
              #                              `response_item/message` (injected preambles). The reply
              #                              Kyou shows the final answer, folds the rest (ADR-0314);
              #                              tool *calls* come from `response_item`, tool *results*
              #                              are never stored — they are over 90% of the bytes. Kyou IDs
              #                              are UUIDv5 of (thread id, role, ordinal) since event_msg
              #                              records have no id; append-only logs keep them stable.
              #                              A single real line can be tens of MB, so `reader.go` classifies from
              #                              the first 512 bytes and drains unwanted lines without
              #                              buffering. Background builder + WAL (a few seconds first build /
              #                              <1s incremental on hundreds of MB, dozens of files → hundreds of Kyou).
              #                              Body HTML comes from sdk/chatview (ADR-0315); the body / 経過
              #                              split and the question dedupe stay in render.go
              #   gkill_plugin_fitbit/     — Google Takeout Fitbit/Google Health, aggregated to
              #                              one KC per (day, metric). 34 metrics, background
              #                              build (a few minutes first / <1s incremental on a zip of hundreds of MB).
              #                              Partials are per (file, day, data source): from
              #                              some day on the steps CSV carries the phone's
              #                              `Phone Health Connect` rows beside the watch's on
              #                              the same day, and the Fitbit app's own daily total
              #                              is the watch alone. The fold takes every tracker
              #                              source when one exists, else the first listed
              #                              `secondary_data_sources` (ADR-0312); summing them
              #                              doubled hundreds of days of steps
              #   gkill_plugin_gemini/     — Gemini conversation history from Google Takeout's
              #                              **My Activity** export (Takeout's top-level "Gemini"
              #                              holds only Gems / scheduled actions — measured empty).
              #                              **Entries are picked by POSITION, not by name**: Takeout
              #                              translates the folder AND the file name (`マイ アクティビティ/
              #                              Gemini アプリ/マイアクティビティ.json` vs `My Activity/Gemini
              #                              Apps/MyActivity.json`), so looking for `MyActivity.json`
              #                              silently yields 0 on a Japanese account. Accepts
              #                              `.json`/`.html` whose PARENT folder name starts with
              #                              `Gemini`, then confirms by content (`Gemini` substring in
              #                              header/products/activityControls, or a conversation URL);
              #                              another product's activity is skipped silently. JSON only —
              #                              an HTML activity file becomes a `source_problems` notice,
              #                              never a silent 0. One record = one exchange → up to 2 Kyou
              #                              (prompt from `title` minus a localized prefix, reply from
              #                              `safeHtmlItem[].html`); a record with neither makes none.
              #                              **The export has no message id**, so Kyou IDs are UUIDv5 of
              #                              (conversation id from `details[].url` — there is no
              #                              `titleUrl` —, time, role, ordinal counted PER EXPORT).
              #                              One time per exchange, so the reply's related time is the
              #                              prompt's **+1 s** (gkill sorts by related-time SECONDS then
              #                              ID; same second = random up/down per pair). IDs keep the
              #                              original time key, so tags survive.
              #                              Reply HTML becomes markdown-ish text at ingest (chatview
              #                              escapes raw HTML), so changing the converter means bumping
              #                              cacheSchemaVersion. `nested_zip` is dropped from the
              #                              problems (Gemini attachments are zips inside the Takeout
              #                              zip, many per folder) but `mixed_exports` is kept (ADR-0321)
              #   gkill_plugin_google_locationhistory/ — Google Takeout location history as
              #                              GPSLog (no Kyou, `emits_kyou: false` so it stays out
              #                              of the rep list). Format detected by content, not path
              #   gkill_plugin_healthconnect/ — Android Health Connect export (the settings' "export"
              #                              zip holding ONE SQLite `health_connect_export.db`; zip name
              #                              is localized, so entries are picked by that basename). Daily
              #                              KC per series, KC per weight / body-fat / BP measurement,
              #                              TimeIs per sleep / exercise session; every title ends with
              #                              「(ヘルスコネクト)」 so Dnote never merges it with fitbit's.
              #                              **SQLite cannot be opened inside a zip**: the DB is streamed
              #                              to `<cache dir>/extract/<pid>/` (16-byte header checked, CRC
              #                              checked by archive/zip, opened `immutable=1` read-only) and
              #                              deleted right after; own pid dir wiped at build start, other
              #                              pids' only after 6 h (resident builder + generate_plugin_cache).
              #                              **Several apps write the same steps/distance/calories**
              #                              (phone pedometer + Fitbit + Google Fit — summing gave 2-3x):
              #                              folded like Health Connect itself (AOSP
              #                              PriorityRecordsAggregator) — cut time at every record bound,
              #                              take ONE record per slice by category priority → newer
              #                              last_modified → later start/end → uuid, prorate by overlap,
              #                              split at the winner's local midnight. **Apps missing from
              #                              the category priority list are NOT counted** (strictRank);
              #                              all apps count only when the category row is absent/empty.
              #                              Sessions / measurements only dedupe (looseRank: unlisted =
              #                              lowest, never dropped). Snapshot id = DB entry `CRC32:Size`
              #                              (same export in 2 places = read once); per (series, day) only
              #                              the newest snapshot wins and losing rows are pruned (else
              #                              rows grow with the square of exports); losing any snapshot
              #                              re-reads every pruned one. `allowRemoval` keeps ingested
              #                              snapshots when the source is wholly missing (unplugged drive).
              #                              IDs are UUIDv5 without value/offset/snapshot in the seed;
              #                              daily KC sits at local noon of the day's most frequent
              #                              offset. No GetContentHTML (ADR-0322)
              #   gkill_plugin_vrchat/     — VRChat output logs (`output_log_*.txt`). The FIRST plugin that
              #                              returns several typed kinds from one binary (ADR-0317, gkill
              #                              1.1.12+): world stays as TimeIs + one URLog per stay (launch page
              #                              `vrchat.com/home/launch?worldId=…`), people in the same room as
              #                              TimeIs, own avatar switches as Kmemo, video-player URLs as URLog; tags
              #                              VRChat_world / VRChat_room / VRChat_event. No GetContentHTML —
              #                              typed views draw natively. One file = one launch; the launch key
              #                              is the time of the file's first timestamped line, so a synced copy
              #                              and the original count once and the LARGEST file of a launch wins
              #                              (logs are append-only). Kyou IDs are UUIDv5 of (launch key, kind,
              #                              append-stable ordinals): the kind is in the seed so IDs never
              #                              collide across TimeIs / URLog / Kmemo. Every TimeIs is closed (quit
              #                              line, else the last timestamped line) — an open plugin TimeIs
              #                              would get a native version written by the 終了 button.
              #                              Same background builder + WAL + `(mtime, size)` diff as codex
              # The three Takeout plugins (fitbit / locationhistory / gemini), archived_git_commit_log, chatgpt and claudeai read their
              # zips **as a zip, never extracted** — scan lives in `plugin/sdk/source.go`
              # (`sdk.OpenSources`), shared by all six. Differential test is
              # `(CRC32, Size)`, NOT mtime: Takeout stamps every entry with the same export time, so
              # mtime never moves when content changes. One export = "dir + the takeout timestamp in
              # the zip name", so split `-1-001`/`-1-002` parts merge but a second export dropped in
              # the same folder does not (folder alone would double every summed metric). fitbit
              # keeps an `export` table and folds only the lowest-rank export per (metric, day);
              # locationhistory needs no ranking because its read-time `SELECT DISTINCT (time, lat,
              # lng)` already collapses points across exports. healthconnect also scans through
              # `sdk.OpenSources` but is the one exception that extracts (its zip holds SQLite).
              # The eleven shippable plugins (antigravity / archived_git_commit_log / chatgpt /
              # claudeai / claudecode / codex / fitbit / gemini / healthconnect / locationhistory / vrchat —
              # gkill_example is excluded) take `source_dirs` in config.json (folders/globs), auto-create
              # that config.json next to manifest.json on first start (existing files are never
              # overwritten, via sdk.EnsureConfig + Handler.DefaultConfig), and can print their
              # embedded manifest.json / default config.json via --gkill-print-manifest /
              # --gkill-print-config, and build their cache synchronously without the stdio loop
              # via --gkill-build-cache (SDK-level; `gkill_server generate_plugin_cache` drives it,
              # see gkill-cli-ops). Their SQLite caches live under gkill's own cache dir
              # ($GKILL_HOME/caches/plugin_cache/{userID}/{pluginName}/cache.db — resolved in
              # plugin/sdk/cache_path.go (sdk.CacheDBPath) from the inherited GKILL_HOME env
              # var, falling back to the plugin folder), so `clear_cache plugin` can wipe them.
              # The 6 older plugins had a byte-identical cache_path.go each; it now lives in the SDK
```

- `gkill/api/gkill_plugin/` — Plugin protocol types: `PluginManifest`, `PluginRequest`, `PluginResponse`, `PluginKyou`, `PluginTypedData`, `PluginGPSLog` (stdio newline-delimited JSON)
- `gkill/plugin/sdk/` — Plugin author SDK. `sdk.Run(sdk.Handler{...})` starts the stdio JSON message loop. Logging goes through `sdk.LogWarn` / `LogError`（stderr + file）and `sdk.LogInfo` / `LogDebug`（file only）— never `os.Stdout`. `Handler` has 10 fields: `FindKyous` (required), `GetKyou`, `GetContentHTML`, `GetConfigHTML`, `PostConfig`, `GetGPSLogs`, `RepName`, `RepNames`, `DefaultConfig`, `BuildCache` (called once, synchronously, outside the stdio loop when the binary is started with `--gkill-build-cache`; nil = "no cache", reported as `no_cache`). Plugins are standalone binaries in `src/plugins/`
- `gkill/plugin/sdk/chatview/` — Kyou body HTML for conversation-shaped plugins (the six AI-chat plugins use it): `chatview.Message` → `chatview.Render` / `RenderNotFound`; head, chips, folds, size cap and code fences live here once (ADR-0315)
- `gkill/plugin/sdk/configview/` — Config-screen HTML for all eleven bundled plugins: `configview.Page` → `configview.Render`; head (OS colour scheme + `gkill_theme`), save script (`gkill_plugin_config` / `gkill_plugin_config_result`), progress bar, stats table, notices, pattern / expansion lists, form fields and the config.json notes live here once (ADR-0316)

**1本のプラグインが複数の rep 名を名乗れる（`rep_names`）。** `get_rep_name` の応答に `rep_names[]` を載せると（SDK は `Handler.RepNames`）、gkill はその名前を `get_all_rep_names`・rep 名の絞り込み（`find_filter.go` Step4）・本文取得の引き当て（`PluginManager.GetPluginByRepName`）・MCP の `get_rep_infos.plugins[]` / `get_plugin_list.rep_names` に使う。**null（欄なし）と `[]` は別**: null は「未対応」で manifest の `rep_name` 1つ、`[]` は「いまは0個」。名前を列挙する側は `GetRepName` を直接見ず **`reps.RepNamesOf`** を通すこと（`GetRepName` は代表名で、MatchReps のキーとログ用）。本体側は `pluginRepositoryImpl.GetRepNames` が **TTL 60秒**でキャッシュし、失敗しても前回値か manifest 名にフォールバックしてエラーにしない（Step4 は fan-out の外で逐次に走るので、失敗を返すと全検索が落ち、毎回取りに行くと全検索が期限ぶん止まる）。申告済みの名前は `warnPluginRepNameMismatchOnce` の対象外。zip の Git リポジトリを束ねる `gkill_plugin_archived_git_commit_log` が最初の利用者（[ADR-0308](../../../documents/adr/0308-plugin-multiple-rep-names.md)）。

**プラグインの型別/付随データ:** `manifest.json` の `provides`（既定は空＝従来どおり）に種別を書くと、そのプラグインの記録が **native と同じ型別リポジトリに載る**。`kc` を宣言して `data_type: "kc"` を返せば `typed_kc` が埋まり Dnote の推移グラフで集計できる。`git_commit_log` を宣言して `data_type: "git_commit_log"` で `typed.git_commit_log{commit_message, addition, deletion}` を返せば `GitCommitLogReps` に載り、クライアントは native の `GitCommitLogView` で描き、MCP は `git_commit_log` payload を組み、**稼働中リポジトリと同じハッシュのコミットは `(ID, data_type, related_time)` の重複除去で1件に畳まれる**（別 data_type にすると2件並ぶ。[ADR-0309](../../../documents/adr/0309-plugin-provides-git-commit-log.md)）。型別アダプタは全部読み取り専用で、`AddXxxInfo` はエラー、`WriteXxxRep` には決して入らない。`tag` を宣言すればタグ一覧（`get_all_tag_names`）に載るので、rykv の既定の絞り込み「タグ無し」から漏れる問題が起きない。`gpslog` は Kyou ではないので専用コマンド `get_gps_logs`（ページング必須）で受け渡す。**`provides` が `gpslog` だけのプラグインには型別索引を作らない**（`PluginManifest.NeedsTypedIndex()`）—— 索引の材料が1件も無いので、作ると `state:"never_built"` / `record_count:0` で永久に固定され「索引が壊れている」と誤読される。GPSの取り込み状況は `get_plugin_list` の別枠 `gps_index`。また `emits_kyou:false` のプラグインの `rep_name` / `data_type` は**どの検索値でもない**ので、「渡せる値」を並べる一覧（`get_all_rep_names` / `get_rep_infos` の `plugins[]` / 既知 data_type 集合）には載せないこと（[ADR-0608](../../../documents/adr/0608-plugin-role-is-emits-kyou-and-provides.md)）。

**1本のプラグインが複数の型別の種類を返してよい。** 振り分けは Kyou ごとの `data_type` と `typed.*` で行われ（索引の `applyTypedData`・クライアントの `kyou.ts`・MCP の payload）、manifest の `data_type` は見ない。各 Kyou にはその種類の値（`timeis_start` / `urlog` / `kmemo` 等）を正確に付け、manifest の `data_type` には返す種類のうち**代表の1つ**を書く（`plugin_manager.go` は「manifest の `data_type` が provides のどの種類の接頭辞とも合わない」ときだけ1回警告する）。**種類をまたいで ID を重ねない**（索引は同じ ID の Kyou を1レコードにまとめるので、TimeIs と Kmemo が同じ ID だと両方の型別データが1レコードに入る。ID の材料に種類を混ぜる）。型別アダプタの `findKyous` と `FindTimeIs` は `query.PlayingTime` があるとき、プラグインの TimeIs も「その時刻に実行中」（両端を含む・終了なしは開始以降ずっと）だけに絞る（`pluginTimeIsPlayingAt`。native の SQL と同じ条件）。**`FindTimeIs` を忘れないこと** —— メモ帳の打刻終了（`kftl_timeis.go`）・共有・HTML 出力は Kyou の検索ではなく `TimeIsReps.FindTimeIs` を直に呼ぶので、そこで絞らないと終了済みのプラグインの打刻が「実行中」として終了の対象に選ばれ、プラグインの ID へ native の版が書かれる（1.1.12 の見直しまで `findKyous` だけが絞っていた）。`timeis_end` の Kyou は IncludeEndTimeIs のときだけ返す（`pluginKyouMatchesQuery`。ADR-0318）。絞らないと全件が実行中に見え、どの Kyou にもその時刻の TimeIs として付く。同梱では `gkill_plugin_vrchat` が TimeIs・URLog・Kmemo を返す。守るテストは `plugin_typed_adapters_test.go` の `TestPluginTypedAdapters_MixedKindsAreRoutedPerKyou` / `TestPluginTimeIsAdapter_FindKyousFiltersByPlayingTime`（`FindTimeIs` も同じ表で見る）（[ADR-0317](../../../documents/adr/0317-plugin-mixed-typed-kinds-and-playing-time.md)）。

アダプタ（`dao/reps/plugin_typed_adapters.go` / `plugin_attached_adapters.go` / `gps_log_repository_plugin_impl.go`）の**読み取りは決してプラグインへ往復しない**。`PluginTypedIndex`（`plugin_typed_index.go`）が `find_kyous` 1回ぶんの不変スナップショットを持ち、そこから即答する。プラグイン呼び出しは容量1のスロットで直列化されるので、1件ずつ聞きに行くと一覧の行数ぶんの直列 stdio 呼び出しになりプロセスが殺され続ける。`GetLatestDataRepositoryAddress` は**型別は空・付随は実データ**（型別が返すと `UpdateTime` の揺れでレコードごと消え、付随が返さないと `--cache_in_memory=false` でタグが全部落ちる）。アダプタの `Close` は no-op（プロセスを閉じるのは本体と `PluginManager.CloseAll` だけ）。登録は `gkill_dao_manager.go` の `KCReps`→`Reps` コピーループより**後**（先だと二重検索になる）。詳細は `documents/reverse/plugin-system.md` の14章、却下案は [ADR-0302](../../../documents/adr/0302-plugin-provides-typed-index.md)。

本体側の受け口（`gkill/dao/reps/`）のプロセス管理:

`plugin_repository_impl.go` manages plugin subprocess lifecycle (start, slot-guarded stdio, one persistent reader goroutine per process, response-ID matching, auto-restart on crash). **呼び出し元のキャンセル（HTTPクライアントの切断）ではプロセスを回収しない**（フロントは全リクエストに `AbortController` を張っているため）。回収するのは gkill 自身のデッドライン超過時だけ。直列化は mutex ではなく容量1のチャネル（`callSlot`）で行い、**期限はスロットを取ってから張る**。順番待ちの上限は別枠（`maxPluginQueueWait` 既定10秒）で、待ちきれなければ `ErrPluginBusy` を返すだけでプロセスには手を出さない。プラグイン rep は `Repositories` の fan-out でスレッドプールのスロットを取らない（`goForRep`）ので、プラグインのロック待ちで検索全体が止まることはない

**プラグインの重い構築は常駐ビルダ + WAL + バッチcommit**（指摘 M-6）。claudecode も codex/fitbit と同じく `builder.go`（`EnsureStarted`/`Kick`/`loop`、mu(DB初期化)/buildMu(構築)分離で読み取り無待機、WAL 自前DSN、`cache_meta` に進捗）へ移行済み。`GetMessages`/`GetMessage`/`GetStats` は refresh を呼ばず現キャッシュ即答+Kick。同期・単一tx構築（デッドラインkill→進捗ゼロループ）を新規に書かないこと。 却下案（同期構築／ロック共有／デッドライン延長）と実測は [ADR-0305](../../../documents/adr/0305-plugin-background-builder-wal.md)。**同期構築を書いてよい唯一の場所は `Handler.BuildCache`**（`--gkill-build-cache` の単独モードで、stdio ループの外。ハンドラ期限が無い）。同梱11本は常駐ビルダが呼ぶのと同じ構築関数（`buildOnce` / `build` / `refresh`）をそこから呼ぶだけで、`EnsureStarted` / `Kick` は起こさない。配線の欠落は `plugin/sdk/build_cache_test.go` のソース走査が落とす（欠けると `generate_plugin_cache all` でそのプラグインだけ `no_cache` になり、エラーも出ない）。

**プラグインのログは `sdk.LogXxx` を通す。** `sdk.Run` が起動時（flag 解析の直後）に `$GKILL_HOME/logs/gkill_plugin_<name>.log`（統合）と `gkill_plugin_<name>_{error,warn,info,access,debug,trace,trace_sql}.log` を開く（`<name>` は `--gkill-plugin-dir` の末尾＝manifest の `name`。既に `gkill_plugin_` で始まる名前は二重にしない。静的フィールドは `app=gkill_plugin` / `plugin` / `user_id` / `pid`。`plugin/sdk/plugin_log.go`）。レベルと回転は本体の `--log` / `--log_rotate_*` を **環境変数 `GKILL_LOG_LEVEL` / `GKILL_LOG_ROTATE_MAX_BYTES` / `GKILL_LOG_ROTATE_KEEP`** で継ぐ（`gkill_log.Init()` が書き出し、子は環境継承で受ける。`GKILL_HOME` と同じ経路なので起動側の `cmd.Env` は nil のまま。フラグにしないのは、SDK を使わない第三者バイナリが未知フラグで exit 2 になるため）。`LogWarn` / `LogError` は **stderr の `WARN: ` / `ERROR: ` 行をこれまでどおり出した上で**ファイルにも書き、`LogInfo` / `LogDebug` はファイルにだけ書く（stderr のリングは 4KB しか無いので節目で肝心のエラーを押し出さない）。SDK 自身は `plugin start` / `plugin stop` / `build cache` を Info、**1コマンド1行**（command / id / duration_ms / count / error）を Access で残す——「プロセスが殺され続ける」の調査で、どのコマンドが何ミリ秒かかったかはここにしか出ない。壊れた環境変数は既定（error / 32MiB / 5）へ倒して stderr に1行、ログ dir が作れない・home が分からない手起動は stderr だけで続行し、**ログの都合でプラグインを止めない**（panic も exit もしない）。同じプラグインを2プロセス（別利用者、常駐 + `generate_plugin_cache`）が同じファイルへ書きうるので、32MiB の回転は Windows では他方が閉じるまで失敗してファイルが育つ（承知の上。`pid` で出所は分かる）。`LogDebug` の定義は1行関数のままにする（`log_level_source_scan_test` の握り潰し検査が複数行の定義を誤検知する）。設計と却下案は [ADR-0313](../../../documents/adr/0313-plugin-logs-through-gkill-log.md)。

**SQLite を開く DSN は `sdk.SQLiteFileURI(パス)` で組む（`"file:" + パス` と連結しない）。** キャッシュ DB のパス（`sdk.CacheDBPath`）にはホームと利用者 ID が入り、Windows のユーザー名には `#` と `%` が使える。連結のままだと `#` から先が捨てられて**エラーを出さずに別のパスの DB を開き（無ければ作り）**、`%41` は復号されて開けない。本体と同じ規則（`sqlite3impl/sqliteuri`。標準ライブラリだけに依存するので、SQLite を使わないプラグインに driver を持ち込まない）。`dao/sqlite3impl/sqlite_file_uri_test.go` が `src/plugins` もソース走査する。**SDK の変更は各プラグインのバイナリを作り直して配り直すまで効かない。**

**stderr の診断は人間が読む前提で書く。** gkill はプラグインプロセスの stderr 末尾4KBをリングに保持し、`get_plugin_list` の `last_error` に載せる（`plugin_stderr_ring.go`。「is_alive=true なのに0件」の最初の手がかり。全文はログファイル側）。**プラグイン側に「実パスを書くな」の制約は課さない** —— 読み取り元やホームは診断に要る（ホームが `systemprofile` へ化ける事故はそれでしか分からない）。代わりに出口で伏せる: リングには生のまま入れ、`handle_get_plugin_list.go` が `message.RedactEnvironmentSpecific` を通してユーザー名を伏せ、MCP は中身自体を返さず `has_last_error` だけを返す（[ADR-0707](../../../documents/adr/0707-redact-environment-specific-strings.md)）。**stdout はプロトコルのチャネルなので、診断を書くのは必ず stderr かログファイル側**（`os.Stdout` に1バイトでも書くと NDJSON が壊れる）。

**プラグイン本文（`plugin-html-view.vue`）の iframe 越しの受け渡し**（2026-08-15 に「Ryuu の PluginKyou がときどき空白」「本文をダブルクリックしても KyouDialog が開かない」を潰して確立）。本文の入れ方は `is_list_view = typeof props.height === 'number'` で分岐し、一覧は `srcdoc` 直書き、Ryuu(`'fit-content'`)・rykv 詳細ペイン(`'auto'`)・KyouDialog(`'unset'`) は定数ローダーへの postMessage 注入（ダイアログの `pushState` より後に iframe がナビゲートするとブラウザバックが2回要るため、ローダー方式は外せない）。注入は**ローダーが `gkill_plugin_loader_ready` を名乗ってから**行う ―― `iframe.contentWindow` は about:blank の時点から真なので、それを見て先に送るとリスナー未登録の iframe に届いて黙って消え、`sent_html` のせいで送り直さないぶん本文が二度と入らない（ServiceWorker が `get_plugin_content_html` をキャッシュ優先で返すので、2回目以降の表示ほど負けやすい＝「ときどき」）。ready のたびに `sent_html` を落として送り直し、Kyou が変わったら iframe ごと作り直す（`:key`。`document.open()` はローダーが `window` に張ったリスナーごと捨てるので使い回すと2件目が入らない）。**`@load` で `sent_html` を落としてはいけない**（`document.close()` でも `load` は発火しうるので注入ループになる）。iframe 内のダブルクリックは親のDOMへ伝播しないので、本文HTMLの末尾に転送スクリプトを足して `gkill_iframe_dblclick` を受け、**親が本物の `dblclick` を撃ち直す**（新しい emit 経路を作らないので `kyou-view.vue` と `ryuu-item-view.vue` の既存の `@dblclick` がそのまま拾う）。テーマ通知を最初のサイズ通知だけに限るのは、本文側がテーマ受信で測り直して送り返すため（毎回返すと10ms周期のピンポンになる）。`plugin-html-view.test.ts` が守る。

**ワード検索の判定はプラグインが唯一の判定者。SDK の `Query.MatchText` を使い、自前のループを書かない。** gkill 本体はプラグインが返した Kyou の本文を持たないので、`words` / `not_words` を再判定しない（`plugin_repository_impl.go` の `pluginKyouMatchesQuery` は Calendar・IDs・IncludeEndTimeIs だけ）。判定規則は本体の各 rep と同じで、正本は `api/find_word`（大小無視の部分一致、肯定語は「text に含む OR ID が語で始まる」—— ただし ID の前方一致を見るのは**語が7文字以上のときだけ**で、しきい値は `find_word.MinIDPrefixMatchLength` の1か所、判定は `find_word.IsIDPrefixMatchWord`。短い語は text にしか当たらない。前方一致でも気分の `8` で git のコミットが混ざっていた（[ADR-0114](../../../documents/adr/0114-word-filter-id-prefix-needs-seven-chars.md)）。除外語は text だけ、空語は無視）。プラグインは SDK 経由で同じ関数を使うので規則は自動で揃うが、**各プラグインのバイナリを作り直して配り直すまでは旧規則のまま動く**（本体だけ更新しても、プラグイン rep の結果だけ食い違い、エラーは出ない）。2026-09-12 まで SDK に判定が無く、4プラグインが同じループをコピペし、fitbit は空文字の語で結果が変わり、雛形の `gkill_example` はワードを完全に無視していた（雛形を写した第三者プラグインも無視する）。**照合に掛けるテキストはプラグインが決める**（chatgpt / claudeai は本文＋会話タイトル、claudecode / codex は `search_text`＋セッション名、fitbit は指標名・キー・単位・数値・デバイス・日付）。一覧をループで判定するときは `q.Matcher()` を1回作って回す。**単語で絞るときは SQL の LIMIT を押し込まない**（`matcher.HasWords()` で切り替える。絞る前に切ると後段で落ちたぶん取りこぼす。codex / fitbit の `QueryKyous` / `FindKyous`）。**型別アダプタ（`plugin_typed_adapters.go`）は索引の型別データを native と同じ列で判定する**（KC=TITLE+NUM_VALUE、Mi=TITLE+BOARD_NAME、Lantana=MOOD 等）ので、`rep_types` 指定や Mi 画面ではプラグインが独自に照合対象へ足した語（fitbit の "Fitbit"）は当たらない。索引にプラグインの照合テキストを持たせる案は却下（[ADR-0113](../../../documents/adr/0113-word-filter-columns-and-id-prefix.md)）。守るテストは `plugin/sdk/match_words_test.go`、各プラグインの `find_kyous_test.go`、`dao/reps/plugin_typed_adapters_test.go` の `TestPluginTypedAdapter_FindKyousFiltersByWord`。

**AI 会話プラグインの FindKyous は、期間と ID を SQL に渡し、語が無ければ本文を読まない。Go の判定は残す:** chatgpt / claudeai / gemini / claudecode の `GetMessages` は `messageQuery`（各プラグインの `message_query.go`）を受け取り、期間（`related_time_unix` を秒の整数で比べる）と `IDs`（nil は指定なし、`[]` は SQL を投げずに0件、`maxSQLIDs` を超える指定は SQL に載せない）で絞り、`q.Matcher().HasWords()` が偽なら本文・タイトル・添付名・`search_text` を読まない（会話の表とも結合しない）。以前は検索のたびに全メッセージを本文込みで読んでから Go で絞っていて、語の無い検索（地図・期間だけ）でも本文を全部読んでいた。**SQL は読む量を減らすだけで、判定の正本は `kyousOfMessages`（Go）のまま**。SQL の条件は Go の判定が残すものを落とさない上位集合に作る: 開始は秒未満を切り捨てるので境界では多めに読むだけ、関連時刻 0 の行を Go は西暦1年として扱うので終了が1970年より前なら終了の条件を SQL に載せない。除外語だけの検索は本文が要るので読む。Kyou を作るのに本文を使い始めたら `skipText` の分岐を見直すこと。手本は前から同じことをしている codex の `QueryKyous`。守るテスト: 各プラグインの `find_kyous_sql_test.go`（以前の経路＝全件を本文込みで読んで Go で絞ったものと、期間・ID・語の組み合わせで結果が一致すること、読む量が本当に減っていること）。**プラグインのバイナリを作り直して配り直すまでは旧経路のまま動く**（結果は同じで遅いだけ）。経緯は [ADR-0117](../../../documents/adr/0117-narrow-reads-without-changing-results.md)。

**プラグインには検索条件の全体（`find.FindQuery`）が `query.find_query` で届く（1.1.12 から）。** SDK では `q.FindQuery`（古い gkill からは nil）と、写しの `q.IDs` / `q.Reps` / `q.IncludeEndTimeIs` / `q.WordsSkipIDMatch`。2026-11-17 まで `findQueryToPluginQuery` が単語・タグ・期間・`only_latest_data` しか写さず、画面が送る `include_end_timeis` や ID の指定は**途中で抜け落ちていた**。旧来の欄（words〜limit）は古い SDK のプラグインのために埋め続ける（ただし期間の欄だけは 1.1.12 で `calendar_start_time` / `calendar_end_time` へ改名し、旧キーは送らない。古い SDK のバイナリは期間で絞れずに全件を返すが、本体が絞り直すので結果は変わらない。ADR-0413）。本体は返ってきた Kyou を**期間・IDs・IncludeEndTimeIs で必ず絞り直す**ので、プラグインが見なくても結果は変わらない（見れば読む量が減る。同梱は IDs で SQL / ループを絞り、archived_git_commit_log は Reps でも絞る。一覧は `q.IDMatcher()`）。**TimeIs を返すプラグインは `q.IncludeEndTimeIs` のとき終了の Kyou（`data_type` `timeis_end`、`RelatedTime` は終了時刻）も返す**。ID・型別データ・タグ・**版（UpdateTime）は開始と同じ**にすること（版が違うと索引は新しいほうだけを残し、開始の Kyou が消える）。1件から2つ返るので LIMIT は両方を合わせて掛ける（`gkill_plugin_vrchat`）。**型別索引を作る問い合わせ（`indexFetchAll`）には IDs や Reps を入れない**（尊重するプラグインが部分集合しか返さず索引が欠ける）。`IsDeleted`（削除済み**だけ**）と `FindQuery.IncludeDeletedData`（削除済みも含める）は意味が違うので写さない。`json:"-"` の `WordsSkipIDMatch` は明示の欄 `words_skip_id_match` で運び、SDK の `Matcher` が効かせる（運ばれていなかったころは、除外語の引き直しで ID が除外語で始まる記録まで落ちていた）。`protocol_version` は `"1"` のまま（上げると古いプラグインが読み込まれない）。SDK のリクエスト上限は 16MB。設計と却下案は [ADR-0318](../../../documents/adr/0318-pass-find-query-to-plugins.md)。

**ゾーンの無い時刻は `time.Local` を呼ぶ時点で読む（パッケージ変数に写さない）。** Android の Go は `time.Local` が常に UTC で、gkill 本体の直し（`main/common/fix_timezone.go`）は別プロセスのプラグインに届かない。SDK の `Run` がハンドラを呼ぶ前に `getprop persist.sys.timezone` で直す（Android のときだけ）が、`var loc = time.Local` と写した値は直す前の UTC のまま残る。ゾーン付きの時刻（RFC 3339・UNIX 秒）なら関係ない。読んだゾーンで UNIX 秒にしてキャッシュするなら、ゾーンが変わったら作り直す（`gkill_plugin_vrchat` の `cache_meta.log_location`）。[ADR-0319](../../../documents/adr/0319-plugin-sdk-fixes-android-local-timezone.md)。

**`get_plugin_list` の `rep_names` は Kyou を出すプラグインでは常に載せ、値は「`query.reps` に渡せる rep 名」にする。** 申告があればその値（索引未構築なら `[]`）、申告しない・取得に失敗したプラグインは `[manifest の rep_name]`、`emits_kyou:false` は `null`。2026-09-19 まで申告があるときだけ載せる `omitempty` で、zip の Git リポジトリを束ねるプラグインの索引が未構築だとキーごと消え、応答には検索に使えない名札 `"ArchivedGit"` しか見えなかった（実利用報告）。manifest の `rep_name` を `query.reps` に渡すと Go の `pluginManifestRepNameHint` が「名札であって検索値ではない。`rep_names[]` を使え」と名指しする（[ADR-0311](../../../documents/adr/0311-plugin-list-rep-names-are-always-the-query-values.md)）。**manifest の `description` は実装の粒度と合わせること** —— `gkill_plugin_claudecode` は「1ターン=1Kyou」と書いたまま実装は「1発言=1Kyou（人間の発言と応答で2件）」になっていた（2026-09-19 に文言を直した。`data_type` の `claude_code_turn` は改名しない）。

**stdio のコマンド・起動フラグ・postMessage のキーを足したら境界対応表にも載せる。** SDK は本体の型を import しないので、両側は JSON のキーと文字列だけでつながる。[cross-boundary-map.md](../../../documents/reverse/cross-boundary-map.md) の §8・§9 を `npm run verify_docs` が本体・SDK・画面のコードと3者で突き合わせる。

**AI チャット系プラグイン6本（antigravity / chatgpt / claudeai / claudecode / codex / gemini）の本文 HTML は SDK の `plugin/sdk/chatview` が描く。** プラグイン側の `render.go` は自分のログの形を `chatview.Message` へ写すだけで、head（CSS 変数・テーマ追従・`gkill_iframe_size` のサイズ通知）・吹き出し・チップ・折りたたみ・「見つかりません」ページ・4MiB の打ち切りをプラグインごとに複製しない。返事は最終回答（Codex は `phase=final_answer`、Claude Code は印が無いので最後のテキスト）と質問を `Body`、残りを `Process` に入れて「🛠 作業の経過」1つに時系列で畳む（ADR-0314 の組み方を6本に広げた。一覧の行で会話が途中報告に埋もれないため）。応答側のラベルは製品名（ChatGPT / Claude / Claude Code / Codex / Antigravity / Gemini）、人間側は「あなた」。Markdown はコードフェンスとインラインコードだけ（`chatview.RenderText`）。チップは空白1つで区切る（MCP の HTML→テキスト変換は `<span>` を改行にしないので、詰めると project 名と branch 名が1語に連結される。直す前は codex だけが詰めていた）。postMessage のキーは `gkill_iframe_size` / `gkill_theme` の2つだけで、`chatview_test.go` が出力中のキー集合を固定している —— 足すならクライアント（`plugin-html-view.vue`）と cross-boundary-map §9 も同時に。dblclick の転送はクライアントが本文の末尾に足すので書かない。解析を変えてモデル名などを拾い始めたら `cacheSchemaVersion` を上げる（差分更新は変わっていないファイルを二度と読まない。claudecode は 5、chatgpt は 3、antigravity と gemini は 1）。SDK の変更は6本のバイナリを作り直して配り直すまで効かない（[ADR-0315](../../../documents/adr/0315-chat-plugins-render-through-sdk-chatview.md)）。

**同梱プラグイン11本の設定画面 HTML（`GetConfigHTML`）は SDK の `plugin/sdk/configview` が描く。** プラグイン側の `html.go` は自分の文言と統計を `configview.Page` へ写すだけで、head・保存スクリプト・進捗・統計表・警告・指定一覧・展開結果・編集フォーム・config.json の案内をプラグインごとに複製しない（直す前は Claude.ai 版が未定義の CSS 変数 `--field-bg` / `--btn-bg` を参照して入力欄が透明になり、ChatGPT 版は textarea / button の規則を持たなかった）。文言の欄は全部 `configview.Prose` を通し、描くのは `` `code` `` と `**強調**` だけ（HTML を直接受け取る欄は無い。データが同じ欄に流れたときにエスケープされないため）。編集フォームは `configview.Field{Key, Kind, Label, Value}` で宣言し、要素 id `gkill_<Key>`・postMessage のキー・保存スクリプトの var 名を同じ Key から生成する（チェックボックスは `'1'` / `''` で送る。PostConfig が `value == "1"` で読む）。明暗は OS の配色に追従し、親（use-plugin-config-dialog.ts が iframe の load で送る）の `gkill_theme` が届けばそちらが勝つ。postMessage のキーは `gkill_theme` / `gkill_plugin_config` / `gkill_plugin_config_result` の3つだけで、`configview_test.go` が出力中のキー集合と「参照している CSS 変数が明暗の両方で定義されていること」を固定している。GetConfigHTML は IsAlive（5秒）と同じスロットに並ぶので、Page に渡す統計はキャッシュから即答した値だけ（ここでファイルを走査しない）。SDK の変更は11本のバイナリを作り直して配り直すまで効かない（[ADR-0316](../../../documents/adr/0316-plugin-config-screens-render-through-sdk-configview.md)）。

**同梱プラグインは config.json の `language` で7言語（ja・en・zh・ko・es・fr・de）に訳す。記録の値（タイトル・説明・本文）も訳す。**無い・対応外なら OS の言語、それも7言語の外なら英語（`sdk.LanguageOf`）。訳は各プラグインの `locales/<言語>.json`（本体の `src/locales/` と同じ形）を `go:embed` し、SDK の固定文言は `plugin/sdk/locales/`。各プラグインのテストが `sdk.CheckCatalog` で7言語のキー・空値・差し込みを揃える（`TestMain` で `sdk.SetOSLanguageForTesting("ja")` を呼び、CI の `LANG=C.UTF-8` で出力が英語に変わらないようにする）。**日本語の出力は1文字も変えない**（KC のタイトルは利用者の Dnote の集計キー。変わると集計が黙って0になる）。**Kyou の ID の材料に訳した文字列を混ぜない**（言語を変えると ID が変わり、付けたタグ・テキストが外れる）。タグ名・`data_type`・rep 名・manifest・config のキーは訳さない。訳をキャッシュに焼き込むプラグインは、構築の先頭で `cache_meta` の `language` と比べて違えば作り直す（`gkill_plugin_vrchat` の `resetIfLanguageChanged`）。読み出し時に訳すプラグインは作り直さない。設定画面は `configview.Page.Lang` と `configview.LanguageField`、PostConfig は `sdk.LanguageFromForm` → `sdk.ApplyLanguage`。文言を返す SDK の関数（`OpenSources` / `configview.MissingPatterns` / `SourceDirsNote` / `chatview.RenderNotFound` / `FormatDuration` / `SummaryLine`）は言語を引数に取る。インストーラーは `setup --plugin_language` で、config.json に `language` が無いときだけ書く（雛形は `--gkill-init-config --gkill-language <言語>` でプラグイン自身に作らせてから。雛形は値の `DefaultConfig` ではなく `NewDefaultConfig: defaultConfig`（フラグを読んだ後に呼ばれる）で渡し、説明は `sdk.OSLanguage()` ではなく `sdk.TemplateLanguage()` で書く。設定画面は config.json をそのまま見せるので、OS の言語で書くと英語の画面に日本語の説明が混ざる。[gkill-cli-ops](../gkill-cli-ops/SKILL.md)）。[ADR-0323](../../../documents/adr/0323-plugins-translate-by-config-language.md)

**プラグイン設定の読み書きは管理者だけ。入口はアカウント管理画面の利用者の行。** `get_plugin_config_html` と `post_plugin_config` は `target_user_id` が空（自分自身）でも管理者でなければ `AccountNotHasAdminError`（403）で弾く —— 設定の中身は `source_dirs`＝**gkill のプロセスが読めるフォルダの指定**なので、一般利用者に開放すると自分のデータの外へ手が届く。画面（`manage-account-view.vue` の行の「プラグイン設定」→ `manage-plugin-list-dialog.vue` → `plugin-config-dialog.vue`）を管理者だけに見せるだけでは、API を直接叩けば通る。判定は3ハンドラ共通の `resolvePluginTargetUser`（`plugin_target_user.go`）1か所で、**対象アカウントの実在を `AccountDAO.GetAccount` で必ず確かめる** —— 飛ばすと `GetPluginManager` が存在しない利用者名でマネージャを作って居座る。**`get_plugin_list` は一緒に塞いではいけない**（`target_user_id` が空なら誰でも通す）―— `use-plugin-rep-names.ts` が全利用者向けに呼んでプラグイン記録の編集・削除メニューを抑止しており、塞ぐとエラーも出ないまま一般利用者のコンテキストメニューが壊れる。MCP は `post_plugin_config` を公開していない。2026-11-24 まではプラグイン Kyou のコンテキストメニューが唯一の入口で、**そのプラグインの記録が1件も検索に出ていないと開けなかった**（取り込み元の指定を間違えて0件になったときこそ直したいのに、そのときだけ入口が消える）。守るテストは `handle_plugin_config_target_user_test.go` / `manage-plugin-list-dialog.test.ts` / `plugin-config-dialog.test.ts`（[ADR-0714](../../../documents/adr/0714-plugin-config-is-admin-only.md)）。

**ログを読むプラグイン（claudecode・codex・antigravity・vrchat）は、構築の先頭で `sdk.PrepareSources` を呼び、取り込み元のログを `<プラグインのフォルダ>/source_archive/` へ写す。写しは元が消えたものだけを `src.Files` で受け取り、走査は `src.ShouldSkipDir` で保管先を辿らない。**写しを元と並べて読むと同じ会話が2つになり、片方を消すと記録ごと消える作りのプラグインがある（Codex は同じスレッドの2か所を大きいほうだけ読む `pickLargestPerThread` に直した）。写し先は元の絶対パスをそのまま階層にする（祖先の UUID フォルダから会話 ID を採る Antigravity が写しからも同じ ID を採れる）。写し方は `ArchiveRule`: 追記だけのログは `ArchiveAppendOnly`（写しを縮めない）、行が消える索引（Codex の `session_index.jsonl`・Antigravity の `conversation_summaries.db`）は `ArchiveMerge`（行を写しへ合わせ込み、元があっても写しを読ませる。**写しを先に、元を後に読む**。`InArchive` で並べ替える）。設定は config.json の `archive_sources`: 新しい雛形はオン・**キーの無い既存の config.json はオフ**・**オフでも写し済みの分は読む**。結果は `cache_meta` の `archive_files` / `archive_substituted` / `archive_error`（`ArchiveReport.MetaValues`）に残し、設定画面は `configview.ArchiveSourcesField` / `ArchiveRows` / `ArchiveErrorNotice` で出す。キャッシュ（`caches/plugin_cache/`）とは別の場所なので `clear_cache` では消えず、`plugin uninstall` も `source_archive/` だけは残す（[gkill-cli-ops](../gkill-cli-ops/SKILL.md)）。新しくログを読むプラグインを足すときも同じ形にする（インストーラーのチェックはソースの `sdk.ConfigKeyArchiveSources` で対応を判定する）。[ADR-0324](../../../documents/adr/0324-plugins-keep-source-logs-in-plugin-folder.md)

**testdata・テストの固定値は合成値で書く。** 座標は `351234000`（E7）や `35.1234`、端末 ID は `1000000001`、歩数は `10000`、書き出し名は `takeout-20240101T000000Z`、時刻は秒 00。実データの書き出しから切り出した値を置かない（書く瞬間とコミットの検査が座標・端末 ID・時刻付きの名前を止める。線引きは gkill-docs「実データ由来の値の線引き」）。

## 関連スキル

- [gkill-go-backend](../gkill-go-backend/SKILL.md) — `len(XxxReps) == 1` 判定禁止（provides プラグイン1つで長さが2になる）と検索フィルタ
- [gkill-find-query](../gkill-find-query/SKILL.md) — ワード検索の照合規則（SQL / Go / SDK の3実装を揃える）
- [gkill-mcp](../gkill-mcp/SKILL.md) — MCP からのプラグイン本文取得（`include_plugin_content`、同一プラグインへ並列に投げない）
- [gkill-client-foundation](../gkill-client-foundation/SKILL.md) — クライアント全域の規約（plugin-html-view の周辺）

## 詳しい設計と却下案（ADR）

- [ADR-0301 キャンセルとプロセス回収の切り分け](../../../documents/adr/0301-plugin-cancel-vs-kill.md)
- [ADR-0302 provides と PluginTypedIndex](../../../documents/adr/0302-plugin-provides-typed-index.md)
- [ADR-0303 差分判定は CRC32 と Size](../../../documents/adr/0303-plugin-cache-use-crc32-and-size.md)
- [ADR-0304 GPSLog 専用プラグインは Rep に出さない](../../../documents/adr/0304-plugin-emits-kyou-false.md)
- [ADR-0305 常駐ビルダと WAL](../../../documents/adr/0305-plugin-background-builder-wal.md)
- [ADR-0306 Codex のスレッドIDはファイル名から](../../../documents/adr/0306-codex-thread-id-from-filename.md)
- [ADR-0314 Codex 0.151 以降の会話は item_completed から読み、返事は最終回答を本文にする](../../../documents/adr/0314-codex-conversation-from-item-completed.md)
- [ADR-0315 AI チャット系プラグインの本文 HTML は SDK の chatview が1か所で描く](../../../documents/adr/0315-chat-plugins-render-through-sdk-chatview.md)
- [ADR-0316 同梱プラグインの設定画面 HTML は SDK の configview が1か所で描く](../../../documents/adr/0316-plugin-config-screens-render-through-sdk-configview.md)
- [ADR-0317 1本のプラグインが複数の型別の種類を返してよく、プラグインの TimeIs も playing_time で絞る](../../../documents/adr/0317-plugin-mixed-typed-kinds-and-playing-time.md)
- [ADR-0320 Antigravity は brain の transcript_full.jsonl を読み、会話IDは直近の UUID フォルダ名から採る](../../../documents/adr/0320-antigravity-read-brain-transcript-and-id-from-uuid-dir.md)
- [ADR-0308 プラグインが複数の rep 名を名乗る](../../../documents/adr/0308-plugin-multiple-rep-names.md)
- [ADR-0309 provides に git_commit_log](../../../documents/adr/0309-plugin-provides-git-commit-log.md)
- [ADR-0310 ChatGPT / Claude.ai はエクスポート ZIP のまま読み、展開済み JSON は読まない](../../../documents/adr/0310-chat-export-plugins-read-zip.md)
- [ADR-0321 Gemini の会話は Takeout のマイ アクティビティから JSON だけを読み、エントリはロケール非依存に選ぶ](../../../documents/adr/0321-gemini-activity-from-my-activity.md)
- [ADR-0312 fitbit は同じ日に並ぶデータソースを合算せず、時計を優先して1系統だけ採る](../../../documents/adr/0312-fitbit-one-data-source-per-day.md)
- [ADR-0322 ヘルスコネクトの書き出しは ZIP の中の SQLite を一時ファイルへ展開して読み、アプリの重なりは優先順位で時間区間ごとに畳む](../../../documents/adr/0322-healthconnect-export-sqlite-in-zip-and-priority-fold.md)
- [ADR-0323 プラグインは config.json の language で7言語に訳し、記録の値も訳す](../../../documents/adr/0323-plugins-translate-by-config-language.md)
- [ADR-0324 ログを読むプラグインは、取り込み元のログを自分のフォルダへ写して残し、元が消えたら写しを読む](../../../documents/adr/0324-plugins-keep-source-logs-in-plugin-folder.md)
- [ADR-0313 プラグインのログは gkill_log の別名ファイルへ出し、stderr には WARN / ERROR の接頭辞行だけを残す](../../../documents/adr/0313-plugin-logs-through-gkill-log.md)
- [ADR-0113 ワード検索の型別の対象列と ID の前方一致（プラグインは SDK の判定を使う）](../../../documents/adr/0113-word-filter-columns-and-id-prefix.md)
- [ADR-0114 ID の前方一致は7文字以上の語だけ（プラグインは配り直すまで旧規則）](../../../documents/adr/0114-word-filter-id-prefix-needs-seven-chars.md)
- [ADR-0117 AI 会話プラグインは期間と ID を SQL に渡し、語が無ければ本文を読まない](../../../documents/adr/0117-narrow-reads-without-changing-results.md)
- [ADR-0707 端末固有の文字列は出口で伏せる](../../../documents/adr/0707-redact-environment-specific-strings.md)
- [ADR-0714 プラグイン設定は管理者だけが開け、入口はアカウント管理画面の利用者の行](../../../documents/adr/0714-plugin-config-is-admin-only.md)
