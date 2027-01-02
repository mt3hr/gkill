---
name: gkill-plugin
description: "gkill プラグイン（src/plugins/ の独立バイナリ・plugin/sdk/・本体側 dao/reps/plugin_*.go）の約束。manifest.json の provides と型別/付随データ、PluginTypedIndex からすぐ返してプラグインと通信しない読み取り、stdio を1件ずつ処理するスロットとプロセスを終了させる条件、常駐ビルダ+WAL、Google Takeout の zip 直読みと CRC32+Size 差分、本文表示 plugin-html-view.vue の iframe への受け渡し手順を扱う。src/plugins/・src/server/gkill/plugin/・api/gkill_plugin/・dao/reps/plugin_*.go・plugin-html-view.vue を触るとき必読。「プラグインの本文がときどき空白」「プロセスが殺され続ける」「歩数が2倍になる」の調査でも必読。"
---

# プラグインで必ず守る条件

対象: `src/plugins/**` / `src/server/gkill/plugin/**` / `src/server/gkill/api/gkill_plugin/**` / `src/server/gkill/dao/reps/plugin_*.go` / `src/client/pages/views/plugin-html-view.vue`

**このファイルは全文が、実際に起きた事故の再発防止である。該当作業では飛ばさずに読むこと。**
多くは、守らなくても例外やエラーが出ない種類のもので、その場では問題に気づけない。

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
              #   gkill_plugin_twitter/    — X (Twitter) "data archive" zip. data/*.js is JS
              #                              (`window.YTD.<kind>.part0 = [...]`); only the listed file
              #                              names are opened (the zip also holds e-mail, phone, IP and ad
              #                              data). Tweets / Grok / DMs draw via chatview, likes are URLog.
              #                              **The export has no liked-at time**: likes sit at the tweet's
              #                              own time (from its snowflake id) and are OFF by default
              #                              (`include_likes`). Photos are embedded from the zip, never
              #                              fetched; sensitive tweets, Grok and DM photos are folded.
              #                              Oldest likes are dropped when a find_kyous reply would pass
              #                              28 MiB (gkill reads 32 MiB per line; over it = 0 rows)
              #                              (ADR-0326)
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
              # The twelve shippable plugins (antigravity / archived_git_commit_log / chatgpt /
              # claudeai / claudecode / codex / fitbit / gemini / healthconnect / locationhistory / twitter / vrchat —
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
- `gkill/plugin/sdk/` — Plugin author SDK. `sdk.Run(sdk.Handler{...})` starts the stdio JSON message loop. Logging goes through `sdk.LogWarn` / `LogError`（stderr + file）and `sdk.LogInfo` / `LogDebug`（file only）— never `os.Stdout`. `Handler` has these main fields: `FindKyous` (required), `GetKyou`, `GetContentHTML` (or `GetContent` + `OpenAttachment` when the body has photos/videos), `GetConfigHTML`, `PostConfig`, `GetGPSLogs`, `RepName`, `RepNames`, `DefaultConfig`, `BuildCache` (called once, synchronously, outside the stdio loop when the binary is started with `--gkill-build-cache`; nil = "no cache", reported as `no_cache`), `DataFolder` / `DataGuide` (default data folder and how to fill it; ADR-0327). Plugins are standalone binaries in `src/plugins/`
- `gkill/plugin/sdk/chatview/` — Kyou body HTML for conversation-shaped plugins (the six AI-chat plugins use it): `chatview.Message` → `chatview.Render` / `RenderNotFound`; head, chips, folds, size cap and code fences live here once (ADR-0315)
- `gkill/plugin/sdk/configview/` — Config-screen HTML for all twelve bundled plugins: `configview.Page` → `configview.Render`; head (OS colour scheme + `gkill_theme`), save script (`gkill_plugin_config` / `gkill_plugin_config_result`), progress bar, stats table, notices, pattern / expansion lists, form fields and the config.json notes live here once (ADR-0316)

**1本のプラグインが複数の rep 名を使える（`rep_names`）。** `get_rep_name` の応答に `rep_names[]` を載せると（SDK は `Handler.RepNames`）、gkill はその名前を `get_all_rep_names`・rep 名の絞り込み（`find_filter.go` Step4）・本文取得先の決定（`PluginManager.GetPluginByRepName`）・MCP の `get_rep_infos.plugins[]` / `get_plugin_list.rep_names` に使う。**null（欄なし）と `[]` は別**: null は「未対応」で manifest の `rep_name` 1つ、`[]` は「いまは0個」。名前を一覧にする側は `GetRepName` を直接見ず **`reps.RepNamesOf`** を通すこと（`GetRepName` は代表名で、MatchReps のキーとログ用）。本体側は `pluginRepositoryImpl.GetRepNames` が **TTL 60秒**でキャッシュし、失敗しても前回値か manifest 名にフォールバックしてエラーにしない（Step4 は fan-out の外で1つずつ順番に動くので、失敗を返すと全検索が失敗し、毎回取りに行くと全検索が期限まで止まる）。プラグインが返した名前は `warnPluginRepNameMismatchOnce` の対象外。zip の Git リポジトリをまとめる `gkill_plugin_archived_git_commit_log` が最初の利用者（[ADR-0308](../../../documents/adr/0308-plugin-multiple-rep-names.md)）。

**プラグインの型別/付随データ:** `manifest.json` の `provides`（デフォルトは空＝従来どおり）に種別を書くと、そのプラグインの記録が **native と同じ型別リポジトリに載る**。`kc` を宣言して `data_type: "kc"` を返せば `typed_kc` に値が入り Dnote の推移グラフで集計できる。`git_commit_log` を宣言して `data_type: "git_commit_log"` で `typed.git_commit_log{commit_message, addition, deletion}` を返せば `GitCommitLogReps` に載り、クライアントは native の `GitCommitLogView` で表示し、MCP は `git_commit_log` payload を組み、**稼働中リポジトリと同じハッシュのコミットは `(ID, data_type, related_time)` の重複除去で1件にまとめられる**（別 data_type にすると2件並ぶ。[ADR-0309](../../../documents/adr/0309-plugin-provides-git-commit-log.md)）。型別アダプタは全部読み取り専用で、`AddXxxInfo` はエラー、`WriteXxxRep` には絶対に入らない。`tag` を宣言すればタグ一覧（`get_all_tag_names`）に載るので、rykv のデフォルトの絞り込み「タグ無し」から漏れる問題が起きない。`gpslog` は Kyou ではないので専用コマンド `get_gps_logs`（ページング必須）で受け渡す。**`provides` が `gpslog` だけのプラグインには型別索引を作らない**（`PluginManifest.NeedsTypedIndex()`）—— 索引の元になるデータが1件も無いので、作ると `state:"never_built"` / `record_count:0` のまま変わらず「索引が正しく作られていない」と誤解される。GPSの取り込み状況は `get_plugin_list` の別の項目 `gps_index`。また `emits_kyou:false` のプラグインの `rep_name` / `data_type` は**どの検索値でもない**ので、「渡せる値」を並べる一覧（`get_all_rep_names` / `get_rep_infos` の `plugins[]` / 既知 data_type 集合）には載せないこと（[ADR-0608](../../../documents/adr/0608-plugin-role-is-emits-kyou-and-provides.md)）。

**1本のプラグインが複数の型別の種類を返してよい。** 振り分けは Kyou ごとの `data_type` と `typed.*` で行われ（索引の `applyTypedData`・クライアントの `kyou.ts`・MCP の payload）、manifest の `data_type` は見ない。各 Kyou にはその種類の値（`timeis_start` / `urlog` / `kmemo` 等）を正確に付け、manifest の `data_type` には返す種類のうち**代表の1つ**を書く（`plugin_manager.go` は「manifest の `data_type` が provides のどの種類のプレフィックスとも合わない」ときだけ1回警告する）。**種類をまたいで ID を重ねない**（索引は同じ ID の Kyou を1レコードにまとめるので、TimeIs と Kmemo が同じ ID だと両方の型別データが1レコードに入る。ID の材料に種類を混ぜる）。型別アダプタの `findKyous` と `FindTimeIs` は `query.PlayingTime` があるとき、プラグインの TimeIs も「その時刻に実行中」（両端を含む・終了なしは開始以降ずっと）だけに絞る（`pluginTimeIsPlayingAt`。native の SQL と同じ条件）。**`FindTimeIs` を忘れないこと** —— メモ帳の打刻終了（`kftl_timeis.go`）・共有・HTML 出力は Kyou の検索ではなく `TimeIsReps.FindTimeIs` を直に呼ぶので、そこで絞らないと終了済みのプラグインの打刻が「実行中」として終了の対象に選ばれ、プラグインの ID へ native のバージョンが書かれる（1.1.12 の見直しまで `findKyous` だけが絞っていた）。`timeis_end` の Kyou は IncludeEndTimeIs のときだけ返す（`pluginKyouMatchesQuery`。ADR-0318）。絞らないと全件が実行中に見え、どの Kyou にもその時刻の TimeIs として付く。同梱では `gkill_plugin_vrchat` が TimeIs・URLog・Kmemo を返す。守るテストは `plugin_typed_adapters_test.go` の `TestPluginTypedAdapters_MixedKindsAreRoutedPerKyou` / `TestPluginTimeIsAdapter_FindKyousFiltersByPlayingTime`（`FindTimeIs` も同じ表で見る）（[ADR-0317](../../../documents/adr/0317-plugin-mixed-typed-kinds-and-playing-time.md)）。

アダプタ（`dao/reps/plugin_typed_adapters.go` / `plugin_attached_adapters.go` / `gps_log_repository_plugin_impl.go`）の**読み取りは絶対にプラグインと通信しない**。`PluginTypedIndex`（`plugin_typed_index.go`）が `find_kyous` 1回分の、作成後に変更しないスナップショットを持ち、そこからすぐ返す。プラグイン呼び出しは容量1のスロットで1件ずつ処理されるので、1件ずつ聞きに行くと一覧の行数分の stdio 呼び出しが1件ずつ続きプロセスが殺され続ける。`GetLatestDataRepositoryAddress` は**型別は空・付随は実データ**（型別が返すと `UpdateTime` の食い違いでレコードごと消え、付随が返さないと `--cache_in_memory=false` でタグが全部消える）。アダプタの `Close` は no-op（プロセスを閉じるのは本体と `PluginManager.CloseAll` だけ）。索引の記録を絞るときは、本文を小文字にする語の判定（`pluginWordMatcher`）を最後にし、`IDs` は `queryIDFilter`（`query_id_filter.go`。nil は全部・空の集合は0件）で調べる。**`FindMi` に期間の条件を足さない**（期間つきの共有ページで、期間の外に作ったタスクの中身が空になる）。守るテストは `plugin_adapter_matching_test.go`。登録は `gkill_dao_manager.go` の `KCReps`→`Reps` コピーループより**後**（先だと二重検索になる）。詳細は `documents/reverse/plugin-system.md` の14章、却下案は [ADR-0302](../../../documents/adr/0302-plugin-provides-typed-index.md)。

本体側でプラグインを扱う部分（`gkill/dao/reps/`）のプロセス管理:

`plugin_repository_impl.go` manages plugin subprocess lifecycle (start, slot-guarded stdio, one persistent reader goroutine per process, response-ID matching, auto-restart on crash). **呼び出し元のキャンセル（HTTPクライアントの切断）ではプロセスを終了させない**（フロントは全リクエストに `AbortController` を設定しているため）。終了させるのは gkill 自身のデッドライン超過時だけ。1件ずつの処理は mutex ではなく容量1のチャネル（`callSlot`）で行い、**期限はスロットを取ってから設定する**。順番待ちの上限は別に持ち（`maxPluginQueueWait` デフォルト10秒）で、待ちきれなければ `ErrPluginBusy` を返すだけでプロセスには何もしない。プラグイン rep は `Repositories` の fan-out でスレッドプールのスロットを取らない（`goForRep`）ので、プラグインのロック待ちで検索全体が止まることはない

**プラグインの重い構築は常駐ビルダ + WAL + バッチcommit**（指摘 M-6）。裏で動かす部分は SDK の `BackgroundBuilder`（`EnsureStarted`/`Kick`/`RunNow`）が1か所で持ち、各プラグインの `builder.go` は1周の中身だけを書く（mu(DB初期化)/buildMu(構築)分離で読み取りは待たない、WAL 独自のDSN、`cache_meta` に進捗）。`GetMessages`/`GetMessage`/`GetStats` は refresh を呼ばず、今のキャッシュをすぐ返して Kick する。同期・単一tx構築（デッドラインで kill され、進まないまま繰り返す）を新規に書かないこと。 却下案（同期構築／ロック共有／デッドライン延長）と測定結果は [ADR-0305](../../../documents/adr/0305-plugin-background-builder-wal.md)。**同期構築を書いてよい唯一の場所は `Handler.BuildCache`**（`--gkill-build-cache` の単独モードで、stdio ループの外。ハンドラ期限が無い）。同梱12本は常駐ビルダが呼ぶのと同じ構築関数（`buildOnce` / `build` / `refresh`）をそこから呼ぶだけで、`EnsureStarted` / `Kick` は呼ばない。呼び出しの書き忘れは `plugin/sdk/build_cache_test.go` のソーススキャンがエラーにする（書き忘れると `generate_plugin_cache all` でそのプラグインだけ `no_cache` になり、エラーも出ない）。

**検索のたびに元データを見に行かない。** `Kick` は、前の1周の終わりから10秒（`builderRescanInterval`）たつまで始まらない。何も変わっていなくても、1周はフォルダと ZIP の目次を全部読むので、検索のたびに動かすと、何本ものプラグインの CPU の取り合いで検索そのものが遅くなる。守ること: ①**設定を保存した後の取り込みは `Handler.ConfigSaved: globalBuilder.RunNow` で始める。**`PostConfig` の中で始めない（`config.json` を書く前なので、古い設定で1周することがある）②**要求のたびに呼ぶ `configOf` で `sdk.ExpandSourcePatterns` を呼ばない**（フォルダを読む。展開した結果が要るのは取り込みと設定画面だけ）③1周は、見つけたものを全部取り込んでから返る（一部だけ取り込んで続きを次の `Kick` に任せると、続きが10秒ずつ遅れる）④fitbit とヘルスコネクトは検索で `Kick` しない（1周が重い）。増やさない。①と④は `plugin/sdk/background_builder_test.go` のソーススキャンが検査する。**②と③は検査が無い**（守らなくてもエラーは出ず、検索か取り込みが遅くなるだけ）。[ADR-0330](../../../documents/adr/0330-plugins-rescan-sources-at-intervals.md)

**取り込み元のワイルドカードは `sdk.ExpandSourcePatterns` で展開し、go-zglob を直接呼ばない。** go-zglob は `〈名前〉_*` でも親フォルダの下を全部たどる。SDK は `*` が最後の区切りの中にだけあれば親フォルダだけを読む（結果は go-zglob と同じ。比較テストは `source_glob_test.go`）。親フォルダが読めないときは0件ではなく「見つからない指定」にする（0件にすると、警告が出ず読めないことに気づけない。**取り込み済みの行が残るかどうかは別の話**で、下の `SplitMissing` を必ず通す）。本体の `dao/rep_file_glob.go` とは `[` の扱いが違うので、共通にしない。[ADR-0211](../../../documents/adr/0211-expand-rep-patterns-without-walking.md)

**プラグインのログは `sdk.LogXxx` を通す。** `sdk.Run` が起動時（flag 解析の直後）に `$GKILL_HOME/logs/gkill_plugin_<name>.log`（統合）と `gkill_plugin_<name>_{error,warn,info,access,debug,trace,trace_sql}.log` を開く（`<name>` は `--gkill-plugin-dir` の末尾＝manifest の `name`。既に `gkill_plugin_` で始まる名前は二重にしない。静的フィールドは `app=gkill_plugin` / `plugin` / `user_id` / `pid`。`plugin/sdk/plugin_log.go`）。レベルとローテーションは本体の `--log` / `--log_rotate_*` を **環境変数 `GKILL_LOG_LEVEL` / `GKILL_LOG_ROTATE_MAX_BYTES` / `GKILL_LOG_ROTATE_KEEP`** で引き継ぐ（`gkill_log.Init()` が書き出し、子は環境変数の引き継ぎで受け取る。`GKILL_HOME` と同じ経路なので起動側の `cmd.Env` は nil のまま。フラグにしないのは、SDK を使わない第三者バイナリが未定義のフラグで exit 2 になるため）。`LogWarn` / `LogError` は **stderr の `WARN: ` / `ERROR: ` 行をこれまでどおり出した上で**ファイルにも書き、`LogInfo` / `LogDebug` はファイルにだけ書く（stderr のリングバッファは 4KB しか無いので、区切りのログで大事なエラーを押し出さないようにする）。SDK 自身は `plugin start` / `plugin stop` / `build cache` を Info、**1コマンド1行**（command / id / duration_ms / count / error）を Access で残す——「プロセスが殺され続ける」の調査で、どのコマンドが何ミリ秒かかったかはここにしか出ない。不正な値の環境変数はデフォルト（error / 32MiB / 5）を使って stderr に1行、ログ dir が作れない・home が分からない手起動は stderr だけで続行し、**ログの問題でプラグインを止めない**（panic も exit もしない）。同じプラグインを2プロセス（別利用者、常駐 + `generate_plugin_cache`）が同じファイルへ書きうるので、32MiB でのローテーションは Windows では他方が閉じるまで失敗してファイルが大きくなる（承知の上での設計。`pid` でどのプロセスの行か分かる）。`LogDebug` の定義は1行関数のままにする（`log_level_source_scan_test` の無視検査が複数行の定義を誤検知する）。設計と却下案は [ADR-0313](../../../documents/adr/0313-plugin-logs-through-gkill-log.md)。

**SQLite を開く DSN は `sdk.SQLiteFileURI(パス)` で組む（`"file:" + パス` と連結しない）。** キャッシュ DB のパス（`sdk.CacheDBPath`）にはホームと利用者 ID が入り、Windows のユーザー名には `#` と `%` が使える。連結のままだと `#` から先が無視されて**エラーも出ずに別のパスの DB を開き（無ければ作り）**、`%41` はデコードされて開けない。本体と同じ規則（`sqlite3impl/sqliteuri`。標準ライブラリだけに依存するので、SQLite を使わないプラグインに driver への依存を増やさない）。`dao/sqlite3impl/sqlite_file_uri_test.go` が `src/plugins` もソーススキャンする。**SDK の変更は各プラグインのバイナリを作り直して配り直すまで反映されない。**

**stderr の診断は人間が読む前提で書く。** gkill はプラグインプロセスの stderr 末尾4KBをリングバッファに保持し、`get_plugin_list` の `last_error` に載せる（`plugin_stderr_ring.go`。「is_alive=true なのに0件」の最初の手がかり。全文はログファイル側）。**プラグイン側に「実パスを書くな」の制約は課さない** —— 読み取り元やホームは診断に要る（ホームが `systemprofile` に変わってしまう問題はそれでしか分からない）。代わりに応答を返すところで隠す: リングバッファにはそのまま入れ、`handle_get_plugin_list.go` が `message.RedactEnvironmentSpecific` を通してユーザー名を隠し、MCP は中身自体を返さず `has_last_error` だけを返す（[ADR-0707](../../../documents/adr/0707-redact-environment-specific-strings.md)）。**stdout はプロトコルのチャネルなので、診断を書くのは必ず stderr かログファイル側**（`os.Stdout` に1バイトでも書くと NDJSON として読めなくなる）。

**プラグイン本文（`plugin-html-view.vue`）の iframe を通した受け渡し**（2026-08-15 に「Ryuu の PluginKyou がときどき空白」「本文をダブルクリックしても KyouDialog が開かない」を直したときに決めた）。本文の入れ方は `is_list_view = typeof props.height === 'number'` で分岐し、一覧は `srcdoc` へ直接入れ、Ryuu(`'fit-content'`)・rykv 詳細ペイン(`'auto'`)・KyouDialog(`'unset'`) は定数ローダーへ postMessage で渡す（ダイアログの `pushState` より後に iframe がナビゲートするとブラウザバックが2回要るため、ローダー方式はやめられない）。渡すのは**ローダーが `gkill_plugin_loader_ready` を送ってきてから**にする ―― `iframe.contentWindow` は about:blank の時点から値があるので、それを見て先に送るとリスナー未登録の iframe に届いて、エラーも出ずに消え、`sent_html` のせいで送り直さないため本文が二度と入らない（ServiceWorker が `get_plugin_content_html` をキャッシュ優先で返すので、2回目以降の表示ほど間に合わないことが多い＝「ときどき」）。ready のたびに `sent_html` を消して送り直し、Kyou が変わったら iframe ごと作り直す（`:key`。`document.open()` はローダーが `window` に登録したリスナーごと消すので使い回すと2件目が入らない）。**`@load` で `sent_html` を消してはいけない**（`document.close()` でも `load` は発火しうるので送信が無限に繰り返される）。iframe 内のダブルクリックは親のDOMへ伝播しないので、本文HTMLの末尾に転送スクリプトを足して `gkill_iframe_dblclick` を受け、**親が本物の `dblclick` をもう一度発生させる**（新しい emit 経路を作らないので `kyou-view.vue` と `ryuu-item-view.vue` の既存の `@dblclick` がそのまま受け取る）。テーマ通知を最初のサイズ通知だけに限るのは、本文側がテーマ受信で測り直して送り返すため（毎回返すと10ms周期で送り合いが続く）。`plugin-html-view.test.ts` が確かめる。

**本文 HTML の、開いたときに見えている文字は、意味検索の対象になる（プラグインの側の対応は要らない）。** 閉じた `<details>` の中・`hidden`・JavaScript で後から出す文字は対象外。`data:` で埋め込んだ画像も対象で、こちらは閉じた `<details>` の中も探す（`https://` の画像は取りに行かない。[ADR-0135](../../../documents/adr/0135-search-images-embedded-in-plugin-contents.md)）。作り直すのは `UpdateTime` が変わった記録だけなので、本文を変えたのに `UpdateTime` が同じだと、エラーも出ずに前の本文で探し続ける。本文は意味検索の都合で変えない（[ADR-0133](../../../documents/adr/0133-search-plugin-contents-as-displayed.md)）。

**写真・動画は `data:` で埋め込まず、添付にする**（`Handler.GetContent` + `OpenAttachment`。`chatview.Image.AttachmentKey`。[ADR-0328](../../../documents/adr/0328-plugin-attachments-over-stdio.md)）。埋め込むと AI から見えず、大きなものは出せない。守ること:
- **`key` は、その記録の添付の一覧から探すだけに使う。** ZIP やファイルのパスとして使うと、同じ ZIP の連絡先などまで読める（守るテスト: `gkill_plugin_twitter/render_test.go` の `TestOpenAttachment`）
- **iframe に `allow-same-origin` を足さない。親は iframe からキーだけを受け取る。** 記録の ID や URL を受け取ると、プラグインの本文が利用者のほかの記録を読める
- 中身は 4MiB ずつの別々の呼び出しで取る（コードの定数）。1回で全部取ると、その間、同じプラグインへの検索が待たされる
- 本文だけを使う処理を足すときは、写真を別に受け取らないと抜ける。HTML 出力は `inlinePluginAttachments`（サーバが `data:` に置き換える）、意味検索は `/plugin_attachments/` から1枚ずつ受け取る
- **縮小は IDF と同じ処理（`reps.ThumbRequest` / `WriteFittedJPEG`）を使い、添付専用の縮小を書かない。** 外部ツールが無いときの動き（写真は元のまま、動画は 500）も `/files/` とそろえてある（[ADR-0329](../../../documents/adr/0329-plugin-attachments-use-idf-thumbnails.md)）

**ワード検索の判定をするのはプラグインだけ。SDK の `Query.MatchText` を使い、独自のループを書かない。** gkill 本体はプラグインが返した Kyou の本文を持たないので、`words` / `not_words` を再判定しない（`plugin_repository_impl.go` の `pluginKyouMatchesQuery` は Calendar・IDs・IncludeEndTimeIs だけ）。判定規則は本体の各 rep と同じで、定義元は `api/find_word`（大小無視の部分一致、肯定語は「text に含む OR ID が語で始まる」—— ただし ID の前方一致を見るのは**語が7文字以上のときだけ**で、この文字数は `find_word.MinIDPrefixMatchLength` の1か所、判定は `find_word.IsIDPrefixMatchWord`。短い語は text としか一致しない。前方一致でも気分の `8` で git のコミットが混ざっていた（[ADR-0114](../../../documents/adr/0114-word-filter-id-prefix-needs-seven-chars.md)）。除外語は text だけ、空語は無視）。プラグインは SDK 経由で同じ関数を使うので規則は自動でそろうが、**各プラグインのバイナリを作り直して配り直すまでは旧規則のまま動く**（本体だけ更新しても、プラグイン rep の結果だけ食い違い、エラーは出ない）。2026-09-12 まで SDK に判定が無く、4プラグインが同じループをコピーして使い、fitbit は空文字の語で結果が変わり、ひな形の `gkill_example` はワードを完全に無視していた（ひな形をコピーした第三者プラグインも無視する）。**検索対象にするテキストはプラグインが決める**（chatgpt / claudeai は本文＋会話タイトル、claudecode / codex は `search_text`＋セッション名、fitbit は指標名・キー・単位・数値・デバイス・日付）。一覧をループで判定するときは `q.Matcher()` を1回作って回す。**単語で絞るときは SQL の段階では LIMIT を適用しない**（`matcher.HasWords()` で切り替える。絞る前に切ると後の処理で除外された分だけ結果が足りなくなる。codex / fitbit の `QueryKyous` / `FindKyous`）。**型別アダプタ（`plugin_typed_adapters.go`）は索引の型別データを native と同じ列で判定する**（KC=TITLE+NUM_VALUE、Mi=TITLE+BOARD_NAME、Lantana=MOOD 等）ので、`rep_types` 指定や Mi 画面ではプラグインが独自に検索対象へ足した語（fitbit の "Fitbit"）は一致しない。索引にプラグインの検索用テキストを持たせる案は却下（[ADR-0113](../../../documents/adr/0113-word-filter-columns-and-id-prefix.md)）。守るテストは `plugin/sdk/match_words_test.go`、各プラグインの `find_kyous_test.go`、`dao/reps/plugin_typed_adapters_test.go` の `TestPluginTypedAdapter_FindKyousFiltersByWord`。

**AI 会話プラグインの FindKyous は、期間と ID を SQL に渡し、語が無ければ本文を読まない。Go の判定は残す:** chatgpt / claudeai / gemini / claudecode の `GetMessages` は `messageQuery`（各プラグインの `message_query.go`）を受け取り、期間（`related_time_unix` を秒の整数で比べる）と `IDs`（nil は指定なし、`[]` は SQL を実行せずに0件、`maxSQLIDs` を超える指定は SQL に載せない）で絞り、`q.Matcher().HasWords()` が false なら本文・タイトル・添付名・`search_text` を読まない（会話の表とも結合しない）。以前は検索のたびに全メッセージを本文も含めて読んでから Go で絞っていて、語の無い検索（地図・期間だけ）でも本文を全部読んでいた。**SQL は読む量を減らすだけで、最終的な判定は `kyousOfMessages`（Go）のまま**。SQL の条件は Go の判定が残すものを必ず全部含むように作る: 開始は秒未満を切り捨てるので境界では多めに読むだけ、関連時刻 0 の行を Go は西暦1年として扱うので終了が1970年より前なら終了の条件を SQL に載せない。除外語だけの検索は本文が要るので読む。Kyou を作るのに本文を使い始めたら `skipText` の分岐を見直すこと。手本は前から同じことをしている codex の `QueryKyous`。守るテスト: 各プラグインの `find_kyous_sql_test.go`（以前の経路＝全件を本文も含めて読んで Go で絞ったものと、期間・ID・語の組み合わせで結果が一致すること、読む量が本当に減っていること）。**プラグインのバイナリを作り直して配り直すまでは旧経路のまま動く**（結果は同じで遅いだけ）。経緯は [ADR-0117](../../../documents/adr/0117-narrow-reads-without-changing-results.md)。

**プラグインには検索条件の全体（`find.FindQuery`）が `query.find_query` で届く（1.1.12 から）。** SDK では `q.FindQuery`（古い gkill からは nil）と、コピーの `q.IDs` / `q.Reps` / `q.IncludeEndTimeIs` / `q.WordsSkipIDMatch`。2026-11-17 まで `findQueryToPluginQuery` が単語・タグ・期間・`only_latest_data` しかコピーせず、画面が送る `include_end_timeis` や ID の指定は**途中で失われていた**。旧来の欄（words〜limit）は古い SDK のプラグインのために値を入れ続ける（ただし期間の欄だけは 1.1.12 で `calendar_start_time` / `calendar_end_time` へリネームし、旧キーは送らない。古い SDK のバイナリは期間で絞れずに全件を返すが、本体が絞り直すので結果は変わらない。ADR-0413）。本体は返ってきた Kyou を**期間・IDs・IncludeEndTimeIs で必ず絞り直す**ので、プラグインが見なくても結果は変わらない（見れば読む量が減る。同梱は IDs で SQL / ループを絞り、archived_git_commit_log は Reps でも絞る。一覧は `q.IDMatcher()`）。**TimeIs を返すプラグインは `q.IncludeEndTimeIs` のとき終了の Kyou（`data_type` `timeis_end`、`RelatedTime` は終了時刻）も返す**。ID・型別データ・タグ・**バージョン（UpdateTime）は開始と同じ**にすること（バージョンが違うと索引は新しいほうだけを残し、開始の Kyou が消える）。1件から2つ返るので LIMIT は両方を合わせた件数に適用する（`gkill_plugin_vrchat`）。**型別索引を作る問い合わせ（`indexFetchAll`）には IDs や Reps を入れない**（その条件で絞るプラグインが一部しか返さず、索引に抜けが出る）。`IsDeleted`（削除済み**だけ**）と `FindQuery.IncludeDeletedData`（削除済みも含める）は意味が違うのでコピーしない。`json:"-"` の `WordsSkipIDMatch` は明示の欄 `words_skip_id_match` で渡し、SDK の `Matcher` が適用する（渡していなかったころは、除外語で検索し直すときに、ID が除外語で始まる記録まで除外されていた）。`protocol_version` は `"1"` のまま（上げると古いプラグインが読み込まれない）。SDK のリクエスト上限は 16MB。設計と却下案は [ADR-0318](../../../documents/adr/0318-pass-find-query-to-plugins.md)。

**ゾーンの無い時刻は `time.Local` を呼ぶ時点で読む（パッケージ変数にコピーしない）。** Android の Go は `time.Local` が常に UTC で、gkill 本体の対処（`main/common/fix_timezone.go`）は別プロセスのプラグインに届かない。SDK の `Run` がハンドラを呼ぶ前に `getprop persist.sys.timezone` で直す（Android のときだけ）が、`var loc = time.Local` とコピーした値は直す前の UTC のまま残る。ゾーン付きの時刻（RFC 3339・UNIX 秒）なら関係ない。読んだゾーンで UNIX 秒にしてキャッシュするなら、ゾーンが変わったら作り直す（`gkill_plugin_vrchat` の `cache_meta.log_location`）。[ADR-0319](../../../documents/adr/0319-plugin-sdk-fixes-android-local-timezone.md)。

**`get_plugin_list` の `rep_names` は Kyou を出すプラグインでは常に載せ、値は「`query.reps` に渡せる rep 名」にする。** プラグインが rep 名を返せばその値（索引未構築なら `[]`）、返さない・取得に失敗したプラグインは `[manifest の rep_name]`、`emits_kyou:false` は `null`。2026-09-19 まで返したときだけ載せる `omitempty` で、zip の Git リポジトリをまとめるプラグインの索引が未構築だとキーごと消え、応答には検索に使えない表示名 `"ArchivedGit"` しか見えなかった（実利用報告）。manifest の `rep_name` を `query.reps` に渡すと Go の `pluginManifestRepNameHint` が「表示名であって検索値ではない。`rep_names[]` を使え」と具体的に伝える（[ADR-0311](../../../documents/adr/0311-plugin-list-rep-names-are-always-the-query-values.md)）。**manifest の `description` は実装の単位と合わせること** —— `gkill_plugin_claudecode` は「1ターン=1Kyou」と書いたまま実装は「1発言=1Kyou（人間の発言と応答で2件）」になっていた（2026-09-19 に文言を直した。`data_type` の `claude_code_turn` はリネームしない）。

**stdio のコマンド・起動フラグ・postMessage のキーを足したら境界対応表にも載せる。** SDK は本体の型を import しないので、両側は JSON のキーと文字列だけでつながる。[cross-boundary-map.md](../../../documents/reverse/cross-boundary-map.md) の §8・§9 を `npm run verify_docs` が本体・SDK・画面のコードと3者で比べて検査する。

**AI チャット系プラグイン6本（antigravity / chatgpt / claudeai / claudecode / codex / gemini）の本文 HTML は SDK の `plugin/sdk/chatview` が作る。** プラグイン側の `render.go` は自分のログのデータを `chatview.Message` へコピーするだけで、head（CSS 変数・テーマ追従・`gkill_iframe_size` のサイズ通知）・吹き出し・チップ・折りたたみ・「見つかりません」ページ・4MiB の打ち切りをプラグインごとに複製しない。返事は最終回答（Codex は `phase=final_answer`、Claude Code は目印が無いので最後のテキスト）と質問を `Body`、残りを `Process` に入れて「🛠 作業の経過」1つに時系列でまとめる（ADR-0314 の構成を6本に広げた。一覧の行で会話が途中報告に埋もれないため）。応答側のラベルは製品名（ChatGPT / Claude / Claude Code / Codex / Antigravity / Gemini）、人間側は「あなた」。Markdown はコードフェンスとインラインコードだけ（`chatview.RenderText`）。チップは空白1つで区切る（MCP の HTML→テキスト変換は `<span>` を改行にしないので、空白を入れないと project 名と branch 名が1語に連結される。直す前は codex だけが空白を入れていなかった）。postMessage のキーは `gkill_iframe_size` / `gkill_theme` の2つだけで、`chatview_test.go` が出力中のキーの一覧を確かめている —— 足すならクライアント（`plugin-html-view.vue`）と cross-boundary-map §9 も同時に。dblclick の転送はクライアントが本文の末尾に足すので書かない。解析を変えてモデル名などを取り出すようにしたら `cacheSchemaVersion` を上げる（差分更新は変わっていないファイルを二度と読まない。claudecode は 5、chatgpt は 3、antigravity と gemini は 1）。SDK の変更は6本のバイナリを作り直して配り直すまで反映されない（[ADR-0315](../../../documents/adr/0315-chat-plugins-render-through-sdk-chatview.md)）。

**同梱プラグイン12本の設定画面 HTML（`GetConfigHTML`）は SDK の `plugin/sdk/configview` が作る。** プラグイン側の `html.go` は自分の文言と統計を `configview.Page` へコピーするだけで、head・保存スクリプト・進捗・統計表・警告・指定一覧・展開結果・編集フォーム・config.json の案内をプラグインごとに複製しない（直す前は Claude.ai 版が未定義の CSS 変数 `--field-bg` / `--btn-bg` を参照して入力欄が透明になり、ChatGPT 版は textarea / button の規則を持たなかった）。文言の欄は全部 `configview.Prose` を通し、書式として扱うのは `` `code` `` と `**強調**` だけ（HTML を直接受け取る欄は無い。データが同じ欄に流れたときにエスケープされないため）。編集フォームは `configview.Field{Key, Kind, Label, Value}` で宣言し、要素 id `gkill_<Key>`・postMessage のキー・保存スクリプトの var 名を同じ Key から生成する（チェックボックスは `'1'` / `''` で送る。PostConfig が `value == "1"` で読む）。ライト・ダークは OS の配色に従い、親（use-plugin-config-dialog.ts が iframe の load で送る）の `gkill_theme` が届けばそちらを優先する。postMessage のキーは `gkill_theme` / `gkill_plugin_config` / `gkill_plugin_config_result` の3つだけで、`configview_test.go` が出力中のキーの一覧と「参照している CSS 変数がライト・ダークの両方で定義されていること」を確かめている。GetConfigHTML は IsAlive（5秒）と同じスロットに並ぶので、Page に渡す統計はキャッシュからすぐ返せる値だけ（ここでファイルをスキャンしない）。SDK の変更は12本のバイナリを作り直して配り直すまで反映されない（[ADR-0316](../../../documents/adr/0316-plugin-config-screens-render-through-sdk-configview.md)）。

**同梱プラグインは config.json の `language` で7言語（ja・en・zh・ko・es・fr・de）に訳す。記録の値（タイトル・説明・本文）も訳す。**無い・対応外なら OS の言語、それも7言語の外なら英語（`sdk.LanguageOf`）。訳は各プラグインの `locales/<言語>.json`（本体の `src/locales/` と同じ形）を `go:embed` し、SDK の固定文言は `plugin/sdk/locales/`。各プラグインのテストが `sdk.CheckCatalog` で7言語のキー・空の値・差し込みがそろっていることを確かめる（`TestMain` で `sdk.SetOSLanguageForTesting("ja")` を呼び、CI の `LANG=C.UTF-8` で出力が英語に変わらないようにする）。**日本語の出力は1文字も変えない**（KC のタイトルは利用者の Dnote の集計キー。変わると集計が、エラーも出ずに0になる）。**Kyou の ID の材料に訳した文字列を混ぜない**（言語を変えると ID が変わり、付けたタグ・テキストとのつながりが切れる）。タグ名・`data_type`・rep 名・manifest・config のキーは訳さない。訳をキャッシュに埋め込むプラグインは、構築の先頭で `cache_meta` の `language` と比べて違えば作り直す（`gkill_plugin_vrchat` の `resetIfLanguageChanged`）。読み出し時に訳すプラグインは作り直さない。設定画面は `configview.Page.Lang` と `configview.LanguageField`、PostConfig は `sdk.LanguageFromForm` → `sdk.ApplyLanguage`。文言を返す SDK の関数（`OpenSources` / `configview.MissingPatterns` / `SourceDirsNote` / `chatview.RenderNotFound` / `FormatDuration` / `SummaryLine`）は言語を引数に取る。インストーラーは `setup --plugin_language` で、config.json に `language` が無いときだけ書く（ひな形は `--gkill-init-config --gkill-language <言語>` でプラグイン自身に作らせてから。ひな形は値の `DefaultConfig` ではなく `NewDefaultConfig: defaultConfig`（フラグを読んだ後に呼ばれる）で渡し、説明は `sdk.OSLanguage()` ではなく `sdk.TemplateLanguage()` で書く。設定画面は config.json をそのまま見せるので、OS の言語で書くと英語の画面に日本語の説明が混ざる。[gkill-cli-ops](../gkill-cli-ops/SKILL.md)）。[ADR-0323](../../../documents/adr/0323-plugins-translate-by-config-language.md)

**プラグイン設定の読み書きは管理者だけ。開く場所はアカウント管理画面の利用者の行。** `get_plugin_config_html` と `post_plugin_config` は `target_user_id` が空（自分自身）でも管理者でなければ `AccountNotHasAdminError`（403）のエラーにする —— 設定の中身は `source_dirs`＝**gkill のプロセスが読めるフォルダの指定**なので、一般利用者に開放すると自分のデータ以外も読めてしまう。画面（`manage-account-view.vue` の行の「プラグイン設定」→ `manage-plugin-list-dialog.vue` → `plugin-config-dialog.vue`）を管理者だけに見せるだけでは、API を直接呼び出せば通る。判定は3ハンドラ共通の `resolvePluginTargetUser`（`plugin_target_user.go`）1か所で、**対象アカウントの実在を `AccountDAO.GetAccount` で必ず確かめる** —— 飛ばすと `GetPluginManager` が存在しない利用者名でマネージャを作り、そのまま残る。**`get_plugin_list` は一緒に禁止してはいけない**（`target_user_id` が空なら誰でも通す）―— `use-plugin-rep-names.ts` が全利用者向けに呼んでプラグイン記録の編集・削除メニューを出さないようにしており、禁止するとエラーも出ないまま一般利用者のコンテキストメニューが正しく動かなくなる。MCP は `post_plugin_config` を公開していない。2026-11-24 まではプラグイン Kyou のコンテキストメニューからしか開けず、**そのプラグインの記録が1件も検索に出ていないと開けなかった**（取り込み元の指定を間違えて0件になったときこそ直したいのに、そのときだけ開けなくなる）。守るテストは `handle_plugin_config_target_user_test.go` / `manage-plugin-list-dialog.test.ts` / `plugin-config-dialog.test.ts`（[ADR-0714](../../../documents/adr/0714-plugin-config-is-admin-only.md)）。

**ログを読むプラグイン（claudecode・codex・antigravity・vrchat）は、構築の先頭で `sdk.PrepareSources` を呼び、取り込み元のログを `<プラグインのフォルダ>/source_archive/` へコピーする。コピーは元が消えたものだけを `src.Files` で受け取り、スキャンは `src.ShouldSkipDir` で保管先をたどらない。**コピーを元と一緒に読むと同じ会話が2つになり、片方を消すと記録ごと消える作りのプラグインがある（Codex は同じスレッドの2か所を大きいほうだけ読む `pickLargestPerThread` に直した）。コピー先は元の絶対パスをそのまま階層にする（祖先の UUID フォルダから会話 ID を取る Antigravity がコピーからも同じ ID を取れる）。コピーのしかたは `ArchiveRule`: 追記だけのログは `ArchiveAppendOnly`（コピーを縮めない）、行が消える索引（Codex の `session_index.jsonl`・Antigravity の `conversation_summaries.db`）は `ArchiveMerge`（行をコピーへ追加・統合し、元があってもコピーを読ませる。**コピーを先に、元を後に読む**。`InArchive` で並べ替える）。設定は config.json の `archive_sources`: 新しいひな形はオン・**キーの無い既存の config.json はオフ**・**オフでもコピー済みの分は読む**。結果は `cache_meta` の `archive_files` / `archive_substituted` / `archive_error`（`ArchiveReport.MetaValues`）に残し、設定画面は `configview.ArchiveSourcesField` / `ArchiveRows` / `ArchiveErrorNotice` で出す。キャッシュ（`caches/plugin_cache/`）とは別の場所なので `clear_cache` では消えず、`plugin uninstall` も `source_archive/` だけは残す（[gkill-cli-ops](../gkill-cli-ops/SKILL.md)）。新しくログを読むプラグインを足すときも同じ形にする（インストーラーのチェックはソースの `sdk.ConfigKeyArchiveSources` で対応を判定する）。[ADR-0324](../../../documents/adr/0324-plugins-keep-source-logs-in-plugin-folder.md)

**スキャンで見つからなくなったファイルの行は、`SplitMissing` を通してから消す。**外付けのドライブを外しているときも「見つからない」ので、そのまま消すと、記録がまだある取り込み元の行まで数分で一覧から消える。`src.SplitMissing(missing)`（ZIP は `sources.SplitMissing`）が「消えた」と「今は確かめられない」に分ける。守ること: ①`filepath.WalkDir` やファイルを開くエラーを捨てる前に `src.MarkUnreadable(パス)` を呼ぶ（呼ばないと、読めないフォルダの中が「消えた」になる）②残すファイルを**重複の判定に加える**（同じ会話の大きいほうを採る処理・fitbit の世代の並び。別に扱うと、保管先や別の場所のコピーと二重になる）③読んでいる途中で失敗したファイル・ZIP（`entry.ArchiveReadFailed()`）は行を消さず、読み終えたことにもしない ④言語の変更で行を先に全部消さず、`mtime_unix` を `sdk.StaleMtimeUnix` にして読み直させる ⑤**猶予の日数を付けない**（消した記録が検索に出続ける）。設定から外した場所の行は、つながっていなくても消える。テストでは `sdk/sdktest` の `NewDrive` で抜き差しを作る（空のドライブは外れているのと見分けられないので、「本当に消えた」を試すときは別のフォルダを1つ残す）。対象は差分キャッシュの7本。chatgpt・claudeai・gemini は全部を作り直す方式、healthconnect は `allowRemoval`。[ADR-0325](../../../documents/adr/0325-plugins-keep-rows-of-unreachable-sources.md)

**取り込み元のデフォルトは `$GKILL_USER_DATA/〈名前〉` と `$GKILL_USER_DATA/〈名前〉_*`。`~/Kyou` やプラグインのフォルダを新しいデフォルトにしない**（`~` は全利用者で同じ場所になる）。各プラグインの `data_folder.go` に `dataFolder`・`defaultSourceDirs()`（`sdk.UserDataSourceDirs`）・`dataGuide` を置き、`main.go` で `Handler.DataFolder` / `DataGuide` につなぐ。守ること: ①`$GKILL_USER_DATA` は `reps.PluginProcessEnv` が `cmd.Env` で渡す。`os.Setenv` で本体に入れない（ほかの利用者のプラグインが別の人のフォルダを読む）②`〈名前〉` のフォルダは SDK が起動時に作る。**`--gkill-init-config` では作らない**（setup がアカウントを作る前に実行するので、先にフォルダができると新しい利用者の用意がエラーで止まる）③既存の config.json は書き換えない ④データの入れ方の説明（`locales/` の `DATA_GUIDE`。7言語）はプラグインが持ち、インストーラーには書かない。`TestBundledPluginsHaveDataFolder` が全部の同梱プラグインを検査するので、足したら表にも足す。[ADR-0327](../../../documents/adr/0327-plugin-data-folder-per-user.md)

**設定画面の取り込み元の欄には、`sdk.ConfiguredSourceDirs`（書かれたままの値）を出す。`sdk.ParseSourcePatterns` の結果を出さない。** 保存は全部の欄をそのまま書き戻すので、展開した値を出すと、言語を変えて保存しただけで `$GKILL_USER_DATA/…` や `~/…` が絶対パスに変わり、データを別の場所へ移したあとの新しいファイルを取り込まなくなる。空の欄も空のまま出す（空は「デフォルトの場所を読む」の意味）。実際に読む場所は `Page.Patterns` の一覧に出す。`TestBundledPluginsHaveDataFolder` と各プラグインの `source_dirs_form_test.go` が検査する。[ADR-0331](../../../documents/adr/0331-plugin-config-form-shows-source-dirs-as-written.md)

**プラグインを外すと、`caches/plugin_cache/{利用者}/{プラグイン}/` は30日後に本体が丸ごと消す。** 見分けるのは `plugins/{利用者}/{プラグイン}/manifest.json` があるかだけで、起動の失敗や取り込み元が無いことは理由にしない（[ADR-0232](../../../documents/adr/0232-remove-unused-caches-after-30-days.md)）。作り直せないもの（取り込み元の保管・設定）をキャッシュのフォルダに置かないこと。

**testdata・テストの固定値は合成値で書く。** 座標は `351234000`（E7）や `35.1234`、端末 ID は `1000000001`、歩数は `10000`、書き出し名は `takeout-20240101T000000Z`、時刻は秒 00。実データの書き出しから切り出した値を置かない（書く瞬間とコミットの検査が座標・端末 ID・時刻付きの名前を止める。線引きは gkill-docs「実データ由来の値の線引き」）。

## 関連スキル

- [gkill-go-backend](../gkill-go-backend/SKILL.md) — `len(XxxReps) == 1` 判定禁止（provides プラグイン1つで長さが2になる）と検索フィルタ
- [gkill-find-query](../gkill-find-query/SKILL.md) — ワード検索の一致判定の規則（SQL / Go / SDK の3実装をそろえる）
- [gkill-mcp](../gkill-mcp/SKILL.md) — MCP からのプラグイン本文取得（`include_plugin_content`、同一プラグインへ並列に送らない）
- [gkill-client-foundation](../gkill-client-foundation/SKILL.md) — クライアント全域の規約（plugin-html-view の周辺）

## 詳しい設計と却下案（ADR）

- [ADR-0301 打ち切りは「待つのをやめる」と「プロセスを強制終了する」を分ける](../../../documents/adr/0301-plugin-cancel-vs-kill.md)
- [ADR-0302 provides と PluginTypedIndex](../../../documents/adr/0302-plugin-provides-typed-index.md)
- [ADR-0303 差分判定は CRC32 と Size](../../../documents/adr/0303-plugin-cache-use-crc32-and-size.md)
- [ADR-0304 GPSLog 専用プラグインは Rep に出さない](../../../documents/adr/0304-plugin-emits-kyou-false.md)
- [ADR-0305 常駐ビルダと WAL](../../../documents/adr/0305-plugin-background-builder-wal.md)
- [ADR-0306 Codex のスレッドIDはファイル名から](../../../documents/adr/0306-codex-thread-id-from-filename.md)
- [ADR-0314 Codex 0.151 以降の会話は item_completed から読み、返事は最終回答を本文にする](../../../documents/adr/0314-codex-conversation-from-item-completed.md)
- [ADR-0315 AI チャット系プラグインの本文 HTML は SDK の chatview が1か所で描く](../../../documents/adr/0315-chat-plugins-render-through-sdk-chatview.md)
- [ADR-0316 同梱プラグインの設定画面 HTML は SDK の configview が1か所で描く](../../../documents/adr/0316-plugin-config-screens-render-through-sdk-configview.md)
- [ADR-0317 1本のプラグインが複数の型別の種類を返してよく、プラグインの TimeIs も playing_time で絞る](../../../documents/adr/0317-plugin-mixed-typed-kinds-and-playing-time.md)
- [ADR-0320 Antigravity は brain の transcript_full.jsonl を読み、会話IDは直近の UUID フォルダ名から取る](../../../documents/adr/0320-antigravity-read-brain-transcript-and-id-from-uuid-dir.md)
- [ADR-0308 プラグインが複数の rep 名を使う](../../../documents/adr/0308-plugin-multiple-rep-names.md)
- [ADR-0309 provides に git_commit_log](../../../documents/adr/0309-plugin-provides-git-commit-log.md)
- [ADR-0310 ChatGPT / Claude.ai はエクスポート ZIP のまま読み、展開済み JSON は読まない](../../../documents/adr/0310-chat-export-plugins-read-zip.md)
- [ADR-0321 Gemini の会話は Takeout のマイ アクティビティから JSON だけを読み、エントリはロケール非依存に選ぶ](../../../documents/adr/0321-gemini-activity-from-my-activity.md)
- [ADR-0312 fitbit は同じ日に並ぶデータソースを合算せず、時計を優先して1系統だけ使う](../../../documents/adr/0312-fitbit-one-data-source-per-day.md)
- [ADR-0322 ヘルスコネクトの書き出しは ZIP の中の SQLite を一時ファイルへ展開して読み、アプリの重なりは優先順位で時間区間ごとにまとめる](../../../documents/adr/0322-healthconnect-export-sqlite-in-zip-and-priority-fold.md)
- [ADR-0323 プラグインは config.json の language で7言語に訳し、記録の値も訳す](../../../documents/adr/0323-plugins-translate-by-config-language.md)
- [ADR-0324 ログを読むプラグインは、取り込み元のログを自分のフォルダへコピーして残し、元が消えたらコピーを読む](../../../documents/adr/0324-plugins-keep-source-logs-in-plugin-folder.md)
- [ADR-0325 取り込み元が今は確かめられないとき、その取り込み元の行をキャッシュから消さない](../../../documents/adr/0325-plugins-keep-rows-of-unreachable-sources.md)
- [ADR-0326 Twitter の「いいね」は投稿の日時に置き、デフォルトでは取り込まない](../../../documents/adr/0326-twitter-likes-have-no-liked-time.md)
- [ADR-0327 同梱プラグインのデフォルトの取り込み元は利用者ごとのデータのフォルダの下](../../../documents/adr/0327-plugin-data-folder-per-user.md)
- [ADR-0328 プラグインの写真・動画は「添付」として渡す](../../../documents/adr/0328-plugin-attachments-over-stdio.md)
- [ADR-0329 プラグインの大きな写真は IDF と同じ処理で縮小して渡す](../../../documents/adr/0329-plugin-attachments-use-idf-thumbnails.md)
- [ADR-0330 プラグインは、検索のたびではなく、前の取り込みから間隔を空けて元データを見に行く](../../../documents/adr/0330-plugins-rescan-sources-at-intervals.md)
- [ADR-0331 プラグインの設定画面には、取り込み元を書かれたまま出す](../../../documents/adr/0331-plugin-config-form-shows-source-dirs-as-written.md)
- [ADR-0313 プラグインのログは gkill_log の別名ファイルへ出し、stderr には WARN / ERROR のプレフィックス行だけを残す](../../../documents/adr/0313-plugin-logs-through-gkill-log.md)
- [ADR-0113 ワード検索の型別の対象列と ID の前方一致（プラグインは SDK の判定を使う）](../../../documents/adr/0113-word-filter-columns-and-id-prefix.md)
- [ADR-0114 ID の前方一致は7文字以上の語だけ（プラグインは配り直すまで旧規則）](../../../documents/adr/0114-word-filter-id-prefix-needs-seven-chars.md)
- [ADR-0117 AI 会話プラグインは期間と ID を SQL に渡し、語が無ければ本文を読まない](../../../documents/adr/0117-narrow-reads-without-changing-results.md)
- [ADR-0133 プラグインの本文は、開いたときに見えている文字を意味検索の対象にする](../../../documents/adr/0133-search-plugin-contents-as-displayed.md)
- [ADR-0135 プラグインの本文に埋め込まれた画像も意味検索の対象にする](../../../documents/adr/0135-search-images-embedded-in-plugin-contents.md)
- [ADR-0707 端末固有の文字列は応答に載せる直前に伏せる](../../../documents/adr/0707-redact-environment-specific-strings.md)
- [ADR-0714 プラグイン設定は管理者だけが開け、開く場所はアカウント管理画面の利用者の行](../../../documents/adr/0714-plugin-config-is-admin-only.md)
