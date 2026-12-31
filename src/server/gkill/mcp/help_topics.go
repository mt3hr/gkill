package mcp

// gkill_get_mcp_help が返す詳しい案内。3サーバ共通（旧 help-topics.mjs）。
//
// ツール一覧（tools/list）の説明文はクライアントのセッション開始時に丸ごとコンテキストへ載り、
// 事故対策を足すたびに大きくなっていった（一時は readwrite 約 94KB、gkill_get_kyous 単体 27KB、
// gkill_submit_kftl の説明文だけで 7.5KB）。AI がタスクに要る説明だけを読めるよう、
// 説明文は「何をするか・まず使う引数・必ず確認すること・詳細のある場所」の要約にとどめ、
// 本文はここへ移した（ADR-0622）。**説明文へ事故対策を書き足したくなったら、まずここへ足すこと。**
// tools/list のバイト量は tool_schema_budget.json が固定し、増加は上限のテストが止める。
//
// 本文は英語（説明文と同じ）。ここに書けるツール名は、その topic を読むサーバに載っていなくてもよい
// （本文は「今これを呼べ」ではなく参照情報。tool_handlers_test.go のスキャン対象は説明文だけ）が、
// 実在しないツール名は help_topics_test.go が見つけて失敗する。

import (
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/mcp/jsonobj"
)

const searchTopic = "gkill_get_kyous searches life-log entries (kyou) and returns enriched results: each entry carries id, rep_name, " +
	"data_type, related_time, update_time, create_app / update_app (the app that wrote / last updated it), tags[], texts[], " +
	"notifications[], timeis[] (attached TimeIs when is_include_timeis is set), is_deleted (present ONLY on " +
	"soft-deleted entries, i.e. with query.include_deleted_data; absent means the entry is live) and payload " +
	"(type-specific fields). Pass include_attached_ids:true to also get tag_entities[] / text_entities[] " +
	"({id, value}: the annotation's OWN id, which is what gkill_update_text and gkill_delete_kyou(data_type:\"tag\"/\"text\") " +
	"require — the plain tags[] / texts[] strings carry no id and cannot be edited or deleted); they are off by default " +
	"because they duplicate tags[] / texts[] on every entry.\n\n" +
	"Response fields: kyous[], total_count (only on cursor-less responses), returned_count, remaining_count, has_more, " +
	"next_cursor, buckets (group_by only), semantic_search (searches by meaning only), partial, warnings, plugins, plugin_content.\n\n" +
	"ALWAYS inspect warnings[], even when partial is false. partial only says that some attached data (tags / texts / " +
	"notifications / TimeIs) could not be fetched. A repository that failed to load is reported in warnings[] instead, " +
	"and its records are simply absent — do not put a repository named by that warning back into query.reps, it would " +
	"narrow the search to the repositories that ARE available and look like zero results. Unknown filter values " +
	"(rep_types / tags / reps / data_types typos, ids that match nothing) are also reported in warnings[] rather than " +
	"silently matching nothing.\n\n" +
	"Query semantics: a filter activates simply by being present and non-null; omit (or pass null for) filters you " +
	"don't use. [] means 'filter enabled but matches nothing' for tags / hide_tags / reps / rep_types / ids / " +
	"timeis_tags / period_of_time_week_of_days. Two exceptions: words / not_words: [] apply NO keyword condition — " +
	"everything passes and the result is NOT narrowed (so an empty keyword list returns the same count as no keyword " +
	"at all; pass at least one word to filter) — and timeis_words: [] means 'only kyous covered by any TimeIs'. " +
	"Most used fields: calendar_start_time / calendar_end_time (both INCLUSIVE; a date-only calendar_start_time " +
	"expands to 00:00:00 local and a date-only calendar_end_time to 23:59:59 local), words, tags, for_mi. Advanced: " +
	"map_latitude / map_longitude / map_radius (all three required, radius in METERS; a partial set is rejected " +
	"because gkill would otherwise silently drop the location condition), playing_time, period_of_time_*, update_time. " +
	"The server always applies only_latest_data=true.\n\n" +
	"Order: query.sort_type is related_time_desc (default), related_time_asc, create_time_desc / _asc, update_time_desc / " +
	"_asc, or semantic_score (closest first, only with query.semantic_text or query.similar_kyou_id). Ties are broken by related_time descending, " +
	"then id, then data_type, so pages never overlap. It changes the order only, not which records match (mi_sort_type is " +
	"different: it does change which tasks match). create_time_* also adds create_time to each entry.\n\n" +
	"Searching by meaning instead of by keyword: query.semantic_text, or query.similar_kyou_id to start from a record. See topic semantic.\n\n" +
	"Either of two conditions, a different period for each, or everything except a condition: query.or / query.and. See topic combine.\n\n" +
	"Common query patterns: date range {calendar_start_time:\"2026-03-01\", calendar_end_time:\"2026-03-07\"}; " +
	"keyword {words:[\"keyword\"]}; tag {tags:[\"tagname\"]}; records without any tag {tags:[\"no tags\"]} (a reserved name; it can be " +
	"listed next to ordinary tag names, and an allowlist that leaves it out drops every untagged record); tasks {for_mi:true, mi_check_state:\"uncheck\", " +
	"include_create_mi:true} (for_mi needs at least one include_*_mi flag or it returns nothing — see topic mi).\n\n" +
	"Recommended filtering strategy: fetch ApplicationConfig and all tag names first, then build a visible-tag " +
	"allowlist — a tag is visible when is_force_hide=false AND check_when_inited=true in ApplicationConfig tag_struct. " +
	"Hidden tags can still be searched intentionally by passing them directly in query.tags or query.timeis_tags. " +
	"rep_types values are backend-specific and case-sensitive: ApplicationConfig display labels do not map 1:1 to " +
	"accepted values (files/images live under \"directory\", not \"idf\"), so take them from gkill_get_rep_infos " +
	"canonical_rep_types[] instead of guessing (see topic rep). The trees also carry the user's own description " +
	"notes on tags, repositories, boards and templates — read them first (see topic config).\n\n" +
	"If a query fails, first retry with fewer query fields, a smaller limit and is_include_timeis=false; then add " +
	"rep_types or TimeIs expansion back step by step. is_include_timeis costs extra time: it reads the TimeIs that overlap the time " +
	"span of the returned page (a page whose entries are years apart reads more), and the attachment ignores query.reps / rep_types / " +
	"the calendar range, so leave it off unless you need to know which stamp was running when each record was created. A stamp " +
	"with no end_time is still running by definition, so it covers every record after its start — an old stamp " +
	"someone forgot to close attaches to everything since, and that is data to clean up, not a bug.\n\n" +
	"Payload shapes (payload.kind is coarser than data_type: Mi, MiReKyou and TimeIs each surface under several " +
	"data_type values that share one kind): kmemo -> 'kmemo' (content; texts[] is a separate list of annotations, " +
	"not the body); kc -> 'kc' (title, num_value); lantana -> 'lantana' (mood 0-10); nlog -> 'nlog' (title, shop, " +
	"amount); urlog -> 'urlog' (title, url, description); git_commit_log -> 'git_commit_log' (commit_message, " +
	"addition, deletion; the entry's id IS the full commit hash); idf -> 'idf' (file_name, is_image, is_video, is_audio, is_zip, rep_name, mime_type — see " +
	"topic idf); timeis_start / timeis_end -> 'timeis' (title, start_time, end_time); mi_* -> 'mi' (title, is_checked, " +
	"board_name, create_time, limit_time, estimate_start_time, estimate_end_time); mirekyou_* -> 'mirekyou' (an " +
	"existing entry turned into a task: target_id plus the same scheduling fields, no title of its own — pass " +
	"target_id to query.ids to read the entry it points at); rekyou -> 'rekyou' (a repost: target_id only). " +
	"Plugin-provided entries have payload.kind='plugin' (see topic plugin).\n\n" +
	"plugins[] at the top level lists {rep_name, plugin_name, description} once per plugin that appears in the " +
	"response (the per-entry payload carries only plugin_name). Note gkill_get_rep_infos also returns a " +
	"field called plugins[] with a different shape."

const semanticTopic = "query.semantic_text finds records by MEANING: give it a short phrase or sentence in the user's language and it " +
	"finds records close to it even when they share no word. Use query.words for proper nouns, exact wording and very short " +
	"terms, where this is weak; combining both means a record must satisfy both.\n\n" +
	"What is searched: memos, attached texts, task / TimeIs / numeric titles, expense title and shop, bookmark titles and " +
	"descriptions, git commit messages, and the target record's text for reposts. When the user has prepared them, also the names and contents of documents (PDF, Office, text, ZIP) and " +
	"images, videos and sound recordings, and the body of plugin entries as it looks when opened (text inside a closed fold is left out). NOT mood values. " +
	"semantic_targets limits this to text (plugin entries belong here; narrow query.reps to search only them), file (documents, and the name of any file) or " +
	"image (pictures, videos and sound recordings: one model handles all three); [] searches nothing and returns nothing (status no_candidates).\n\n" +
	"How records are chosen: (1) all other conditions are applied first — query fields AND the top-level data_types / " +
	"create_apps / update_apps / num_min / num_max / idf_kinds; (2) every remaining record whose score reaches " +
	"semantic_min_score is kept, with no limit on the number; (3) semantic_top_k keeps only that many closest DIFFERENT texts " +
	"and semantic_max_per_text only the newest N records sharing one text, when given; (4) sort_type orders them and limit / " +
	"max_size_mb cut pages. Nothing close enough means an empty result: gkill never falls back to another kind of search.\n\n" +
	"Score: semantic_score is the cosine similarity between semantic_text and the closest text of the record, rounded to 4 " +
	"decimals. Range -1 to 1, larger is closer. It is NOT a probability or a percentage, and the useful range is narrow: with " +
	"the current model even unrelated texts often score above 0.7. Compare scores only within one search — they " +
	"shift from one semantic_text to another and between models. semantic_min_score is inclusive; when omitted, the value in the " +
	"user's settings is used, and 0.80 when that is not set either (images: 0.66). semantic_search.min_score shows the one actually applied.\n\n" +
	"Per entry: semantic_score; semantic_rank (1 = closest; counted over different texts in the whole result, so records with " +
	"the same text share a rank and it does not restart on the next page); semantic_matched_field (content, title, " +
	"\"title,shop\", \"title,description\", commit_message, plugin_content, or texts = an attached text; file_content, file_name or image for a file; prefixed with target. when it is the " +
	"reposted record's); semantic_matched_text (the first 120 characters of the text that matched). These fields are absent " +
	"when neither semantic_text nor similar_kyou_id is used.\n\n" +
	"semantic_search (also returned with count_only and group_by) describes the whole search, not the page: status, model, " +
	"candidate_records (after step 1), prepared_records, pending_records (some text not prepared yet, so not fully searched), " +
	"no_text_records, matched_texts, matched_records, best_score (the highest score even when it missed the threshold), " +
	"min_score, top_k, max_per_text. status: ok; no_candidates (the other conditions matched nothing); no_searchable_text (what " +
	"they matched has no text); not_indexed (no data prepared yet — the user runs the generate_semantic_cache command of the gkill server); " +
	"below_min_score (nothing was close enough); model_unavailable (the model is missing — the user runs install_tools semantic of the gkill server; for the image target the model is a separate one, install_tools semantic_image); disabled (searching by meaning is turned off on this server — use query.words).\n\n" +
	"More than one target: text and file share one model, image uses another, and their scores must not be compared. When results " +
	"mix them, records are ordered by rank within each target (semantic_search.is_fused, semantic_fused_rank), and each entry says where it was found " +
	"(semantic_target; semantic_locator = page, sheet, slide, time or the name inside a ZIP). semantic_search.targets[] gives the status of " +
	"each target: image can be unavailable while text works. To survey one kind, pass semantic_targets with one value.\n\n" +
	"Starting from a record instead of a phrase: query.similar_kyou_id finds records similar to one you already have, however old. All the " +
	"other conditions, semantic_* settings and fields above work the same way, and they apply to the records found, not to the starting one. " +
	"Text is compared with text and documents, pictures with pictures; a text does not find a picture (use semantic_text for that). " +
	"semantic_min_score has its own default here (0.88, images 0.76; the user's setting is not used) because records score differently from phrases. The starting record is excluded, but another record with the " +
	"very same text is returned (semantic_max_per_text limits those). When nothing was searched, status says why: similar_kyou_not_found, " +
	"similar_kyou_not_indexed (not prepared yet) or similar_kyou_not_searchable (nothing to compare, for example a mood value); only below_min_score means that nothing is similar.\n\n" +
	"Which one to use: semantic_text for a subject you can put into words; similar_kyou_id for more records like one at hand; " +
	"gkill_get_related_kyous for what surrounds one record in other ways too (time, place, links).\n\n" +
	"Reading gkill_get_related_kyous: kyou is the record you asked about, and the four groups explicit, nearby_in_time, nearby_in_place and " +
	"similar_in_meaning each hold {total_count, kyous[]}; limit applies to each group, and total_count also counts what did not fit. Only explicit is a " +
	"fact; its relation says which: repost_of (the asked record reposts it or is a task made from it), reposted_by (it reposts the asked record or is a task made from it) or timeis " +
	"(a TimeIs that was running then). Being close in time, close in place or similar in meaning is a hint — say so when you report it. " +
	"seconds_apart is its distance in time from the asked record (positive = later). nearby_in_place comes from the GPS log and leaves out what is already in the " +
	"nearby_in_time window; has_position:false means the position is unknown (or radius_meters:0 was passed), not elsewhere. similar_in_meaning uses the same fixed thresholds as " +
	"similar_kyou_id; same_text_count (present from 2) says how many records share that text, of which one is shown. semantic_status says whether meaning could be compared at all " +
	"(ok / not_indexed / no_searchable_text / model_unavailable / disabled). Only records that match query are " +
	"returned and counted, so pass the same tags / hide_tags you would pass to gkill_get_kyous.\n\n" +
	"Near-duplicates: semantic_diversity with semantic_top_k picks results that differ from each other.\n\n" +
	"Reading results: a high score does not prove a match. Read semantic_matched_text, then the record. For \"find the best " +
	"matches\" use sort_type:\"semantic_score\" with a small limit; to summarize a period, page through everything in date order. " +
	"If there are too many, narrow the period or data_types, or raise semantic_min_score a little (0.01 - 0.03 already matters).\n\n" +
	"Automatic and repeated records: gkill does not record whether a person or a program thought of a text. create_app is the " +
	"app that WROTE the record, not its author — gkill_kftl is used both by a person's notepad and by an AI calling " +
	"gkill_submit_kftl. To keep only the user's own words: look at the values that exist with group_by:\"create_app\" " +
	"(also \"data_type\" and \"rep_name\"), then allow the suitable ones with create_apps, query.reps or data_types. " +
	"semantic_max_per_text:1 collapses a notice that repeats with the same wording. When you cannot tell who wrote a record, " +
	"say that it is unknown instead of guessing.\n\n" +
	"Example: {\"query\": {\"semantic_text\": \"a day I felt good after exercise\", \"calendar_start_time\": \"2026-01-01\", " +
	"\"sort_type\": \"semantic_score\", \"semantic_max_per_text\": 1}, \"data_types\": [\"kmemo\"], \"limit\": 20}"

const combineTopic = "query.or and query.and combine whole conditions. Each is an array of query objects with the same fields as query itself, and " +
	"those may contain and / or again. A record is returned when it matches the outer fields AND every item of and AND at least one item of or. " +
	"Fields inside one object are always ANDed, so you need this only for \"this OR that\", or to use the same field twice.\n\n" +
	"Examples:\n" +
	"- A keyword or a tag, in one period: {\"calendar_start_time\":\"2026-01-01\", \"calendar_end_time\":\"2026-12-31\", " +
	"\"or\":[{\"words\":[\"trip\"]}, {\"tags\":[\"photo\"]}]}\n" +
	"- A different period for each condition: {\"or\":[{\"words\":[\"trip\"], \"calendar_start_time\":\"2026-01-01\", \"calendar_end_time\":\"2026-03-31\"}, " +
	"{\"tags\":[\"photo\"], \"calendar_start_time\":\"2026-08-01\", \"calendar_end_time\":\"2026-08-31\"}]}\n" +
	"- (A or B) and (C or D): {\"and\":[{\"or\":[{\"words\":[\"trip\"]}, {\"tags\":[\"photo\"]}]}, {\"or\":[{\"words\":[\"Tokyo\"]}, {\"words\":[\"Kyoto\"]}]}]}\n" +
	"- Close in meaning, or tagged: {\"sort_type\":\"semantic_score\", \"or\":[{\"semantic_text\":\"a day out with the family\"}, {\"tags\":[\"family\"]}]}\n" +
	"- A but not B: {\"words\":[\"trip\"], \"and\":[{\"tags\":[\"photo\"], \"not\":true}]}\n\n" +
	"\"not\":true on an item of and / or keeps the records that do NOT match the rest of that item, its own and / or included " +
	"(so {\"not\":true, \"or\":[A, B]} means neither A nor B). It is rejected on the outermost query. hide_tags is not reversed: it always hides. " +
	"Next to another condition it only removes records from what that condition found, so it is cheap; on its own, or as an item of or, " +
	"it reads every record of the period, so give the outer query a calendar range. A record without semantic data counts as not matching a semantic_text item.\n\n" +
	"Rules: these belong to the whole search and are accepted only on the outer query: sort_type, for_mi, mi_sort_type, include_*_mi, include_end_timeis, " +
	"include_deleted_data, update_cache. [] is rejected for and / or: omit the key instead. {} as an item matches everything. Up to 4 levels and 16 conditions. " +
	"limit, cursor, count_only, group_by, data_types and the other top-level " +
	"arguments apply to the combined result.\n\n" +
	"What counts as the same record: a TimeIs start and a TimeIs end are separate entries, and and keeps an entry only when that very entry matches " +
	"every condition. Everything else is compared by id, and a task (without for_mi) comes back once.\n\n" +
	"Cost: each condition is searched one after another, so the time grows with their number. Put a shared calendar range on the outer query; it narrows " +
	"every condition. Several words or tags of one kind need no or at all: words / tags already match any of them unless words_and / tags_and is set.\n\n" +
	"With semantic_text or similar_kyou_id in the conditions: semantic_score is the highest among the conditions the record matched, and records found only by " +
	"other conditions have no semantic_* fields and come last under sort_type semantic_score. When conditions mix image scores with text scores, everything is " +
	"ordered by rank instead (semantic_search.is_fused). semantic_search describes the combined result (a record is counted once), and " +
	"semantic_search.conditions[] describes each condition: path (such as query.or[0]), the status and min_score of that condition on its own, and matched_records that are " +
	"still in the combined result (always 0 for an item with not). Check it when a condition may not have been searched at all.\n\n" +
	"Errors and warnings[] name the place, for example query.or[1].tags."

const paginationTopic = "Pagination: pass next_cursor from the previous response verbatim as cursor — do not construct or edit it " +
	"(they are opaque tokens). Send the same query on every page: a cursor is rejected when sort_type has changed, and with " +
	"sort_type other than the default also when similar_kyou_id or the semantic_* settings have; start again without a cursor then. The first page carries total_count; responses with a cursor omit " +
	"total_count, so read the remaining volume from remaining_count, which decreases by exactly returned_count " +
	"from page to page. Every entry appears exactly once across the pages, including tasks (Mi), which the server " +
	"re-validates against the full query window on every cursor page so that a task already returned under one " +
	"projection cannot come back under another.\n\n" +
	"limit and max_size_mb are strict caps on what is RETURNED, not on what is SEARCHED: the backend still scans " +
	"every matching repository, so on a large account a broad query with limit:3 takes about as long as one with " +
	"limit:100. To make a query faster, narrow calendar_start_time / calendar_end_time, data_types or reps instead " +
	"of shrinking limit. The one exception to the cap: when the first entry of a page alone exceeds max_size_mb it " +
	"is returned anyway (with a warning) so that paging keeps progressing. With include_plugin_content the cap is " +
	"enforced again AFTER the plugin bodies are inlined (they are not stored in gkill, so the backend cannot measure " +
	"them): entries pushed over the budget are held back, remaining_count / has_more / next_cursor are adjusted and " +
	"warnings[] says how many were held back — they come with the next cursor page.\n\n" +
	"Counting and histograms: count_only:true returns only total_count and skips all payload construction — the " +
	"cheapest way to size a query before fetching. group_by:\"month\"|\"day\"|\"week_of_day\"|\"hour\"|\"data_type\"|" +
	"\"rep_name\"|\"create_app\"|\"update_app\"|\"url_domain\"|\"file_extension\" returns buckets:[{key,count}] plus " +
	"total_count instead of kyous[] (time keys use the server's local timezone; url_domain covers only urlog and " +
	"file_extension only idf entries; at most 1000 buckets, overflow folds into \"(other)\"). week_of_day keys are " +
	"the English day names sunday..saturday in that order and hour keys are \"00\"..\"23\"; both list every bucket, " +
	"zero counts included (the query filter period_of_time_week_of_days uses integers instead: 0=sunday..6=saturday). " +
	"Prefer group_by over hand-made windows: calendar bounds are inclusive, so adjacent windows double-count the " +
	"boundary day.\n\n" +
	"Combination rules: count_only and group_by cannot be combined with cursor (they count everything the query " +
	"matches, while a cursor resumes partway through), and count_only cannot be combined with group_by (group_by " +
	"already returns only counts). All three combinations are rejected with an explanation instead of silently " +
	"dropping one side."

const miTopic = "Mi (task) entries surface under FIVE projections, one per timestamp: mi_create (create_time), mi_check " +
	"(the time the record was last updated, which is when it was checked for a checked task), mi_limit " +
	"(limit_time, only tasks with a deadline), mi_start (estimate_start_time) and mi_end (estimate_end_time). " +
	"MiReKyou (an existing entry turned into a task) has the same five as mirekyou_*. related_time follows the " +
	"projection, so take create_time from the payload when you need the creation time.\n\n" +
	"Which projection you see depends on query.for_mi. WITHOUT it, the five collapse to one representative per " +
	"record (mi_start wins, then mi_check), so a plain date search mostly shows mi_check / mi_start; mi_create " +
	"still survives for tasks whose create_time falls in the window while their update_time does not, so it is rare " +
	"but NOT absent — never read its low count as proof that no task was created. WITH for_mi:true the search is " +
	"restricted to Mi and MiReKyou, the data_type follows query.mi_sort_type (mi_create when unset) and the five " +
	"include_*_mi flags select which projections supply rows: they do not narrow an existing result set, and with " +
	"all five false a for_mi search would return ZERO entries — so when for_mi is set without any of them this " +
	"server assumes include_create_mi:true and says so in warnings[]. Set include_check_mi / include_limit_mi / " +
	"include_start_mi / include_end_mi explicitly to look at other timestamps. mi_check_state (\"all\" / " +
	"\"checked\" / \"uncheck\") and mi_board_name narrow further; discover board names with gkill_get_mi_board_list " +
	"(an unknown mi_board_name is reported in warnings[]).\n\n" +
	"mi_sort_type is NOT only a sort order: it decides the timestamp that calendar_start_time / calendar_end_time, " +
	"the time-of-day window and the weekday filter are matched against, and it sets the data_type of the results. " +
	"It only takes effect through the matching include_*_mi projection (limit_time needs include_limit_mi, and so " +
	"on) — otherwise the projection you did enable decides the axis and the value is ignored (the response says so " +
	"in warnings).\n\n" +
	"data_types:[\"mi_create\"] without for_mi returns far fewer rows than the number of tasks actually created " +
	"(the collapse above); the response warns about it. data_types:[\"mi\"] (the entity name) expands to all five " +
	"projections and counts each task once — see topic data_types.\n\n" +
	"Typical task workflow: gkill_get_kyous({query:{for_mi:true, mi_check_state:\"uncheck\", include_create_mi:true}}) " +
	"→ find the task → gkill_update_mi({id, is_checked:true}). Fields like limit_time are ordinary datetime strings."

const dataTypesTopic = "data_type has TWO vocabularies. Search results, and the added_* and updated_kyou objects in the responses of the add and update tools, carry PROJECTION names: kmemo, " +
	"kc, nlog, lantana, urlog, idf, git_commit_log, rekyou, timeis_start / timeis_end, mi_create / mi_check / " +
	"mi_limit / mi_start / mi_end, mirekyou_create / mirekyou_check / mirekyou_limit / mirekyou_start / " +
	"mirekyou_end, plus whatever data_type each plugin defines (e.g. claude_conversation — list them with " +
	"gkill_get_plugin_list). gkill_delete_kyou / gkill_restore_kyou / gkill_get_kyou_history take ENTITY names " +
	"(kmemo, kc, nlog, lantana, urlog, idf, timeis, mi, mirekyou, rekyou, tag, text, notification); they also accept " +
	"projection names and fold them, so a data_type copied out of a response works there. The responses of " +
	"gkill_get_kyou_history, gkill_delete_kyou and gkill_restore_kyou, and the updated_<type> object of the update tools (updated_mi and the " +
	"rest), carry the ENTITY name (a task is \"mi\" there, whichever projection a search showed it under).\n\n" +
	"The data_types filter of gkill_get_kyous is an allowlist matched against the projection names in results. " +
	"Entity names timeis / mi / mirekyou are accepted too and expand to all their projections (timeis → " +
	"timeis_start + timeis_end; mi → the five mi_*), so [\"timeis\",\"mi\",\"idf\"] counts all three kinds. " +
	"Unknown values produce warnings, not errors. This filter is how you separate Mi from MiReKyou projections and " +
	"how you filter plain plugin records (plain plugins do not respond to rep_types, though plugins whose provides " +
	"declares a built-in kind such as kc, git_commit_log or timeis also match that rep_types value). Plugins may reuse a built-in data_type: [\"kc\"] can return " +
	"step counts, account balances and hand-entered measurements at once, because they are different repositories " +
	"wearing the same type — add query.reps to separate them.\n\n" +
	"Numeric bounds: num_min / num_max (inclusive) apply to the numeric payload value — nlog amount, kc num_value, " +
	"lantana mood — and exclude every other kind from the result. The comparison ignores units: yen, step counts " +
	"and a 0-10 mood are measured on one axis, so num_min:7 mixes them. When the result contains more than one " +
	"of those kinds the response warns; pair the bound with data_types (and query.reps for plugin-supplied kc) " +
	"whenever the number means something specific.\n\n" +
	"idf_kinds:[\"image\"|\"video\"|\"audio\"|\"zip\"|\"other\"] narrows idf (file) entries by kind and excludes " +
	"non-idf entries; include_file_size:true adds file_size (bytes) to idf payloads. create_apps / update_apps " +
	"filter on the app that wrote / last updated an entry: known values are \"gkill\" (web UI, including its Upload screen), " +
	"\"gkill_kftl\" (the notepad AND gkill_submit_kftl, which the server stamps with the same value), " +
	"\"gkill_wear\", \"gkill_mcp_readwrite\" / \"gkill_mcp_write\" (the MCP servers, gkill_upload_files included), \"urlog_bookmarklet\", " +
	"\"git\", \"idf\" (files indexed from the filesystem), \"gkill_autolog\" (the automatic activity logger) and " +
	"whatever a plugin sets; the values actually present in your data are listed by group_by:\"create_app\". " +
	"Records written through gkill_submit_kftl carry create_app \"gkill_kftl\" (not \"gkill_mcp_readwrite\" / \"gkill_mcp_write\"), " +
	"so create_apps:[\"gkill_mcp_readwrite\"] does NOT find them (they are distinguished by create_device:\"mcp\" in history; see topic kftl)."

const pluginTopic = "Plugin-provided entries (any data_type that is not one of the built-ins) have payload.kind='plugin' carrying " +
	"plugin_name only — the entry's own id / rep_name / data_type identify it. Their body is NOT stored in gkill, so set " +
	"include_plugin_content:true on the same gkill_get_kyous call to get it inline: each plugin payload then " +
	"gains content_status ('ok' | 'truncated' | 'skipped' | 'error'), content_text (and content_html when " +
	"plugin_content_format includes html), content_skipped_reason ('max_kyous' | 'budget' | 'deadline' | " +
	"'rep_error') when it was skipped, and content_error when the fetch failed. Only content_status='ok' means the " +
	"body is complete.\n\n" +
	"Attachments: content_text cannot carry photos or videos, so an entry that has them also gains content_attachment_count " +
	"(all of them) and content_attachments[] (the first 20: key, name, mime_type, size_bytes, and folded:true when it " +
	"sits in a collapsed section the user has to open, e.g. a post marked sensitive). To look at a photo, call " +
	"gkill_get_plugin_attachment with the entry's rep_name and id and that key; it returns one per call as an MCP image " +
	"content block, capped by GKILL_MCP_MAX_FILE_BYTES (default 8MB). For a larger photo pass thumb:\"1024x1024\" (at " +
	"most 1024 per side) to get a downscaled JPEG, and for a video pass is_video:true alongside thumb to get one still " +
	"frame; thumb and thumb_mode work as in gkill_get_idf_file. The response echoes thumb only when the picture was " +
	"really downscaled: without it you got the original. A still frame needs ffmpeg on the gkill server " +
	"(install_tools); photos are downscaled without it. " +
	"An entry whose body was fetched and has no content_attachment_count has no attachments the plugin can hand over; " +
	"a plugin may instead embed small pictures in its own HTML, which are not listed.\n\n" +
	"Budget: at most 20 plugin kyous per call are inlined and 200000 characters in total; the per-entry cap is " +
	"plugin_content_max_text_length (default 4000, max 200000 — raising it reduces how many entries fit the shared " +
	"total, so raise it only when fetching a small number of long records; to read one long body in full, narrow " +
	"the query to that single entry with query.ids). plugin_content_format is 'text' (default: the plugin's HTML " +
	"converted to plain text), 'html' or 'both'; prefer 'text', the HTML is mostly presentation CSS/JS. Enable " +
	"inlining only when you actually intend to read plugin bodies: it costs one extra request per plugin kyou, and " +
	"requests to the same plugin are serialized, so more entries mean a longer wait, not more parallelism.\n\n" +
	"Which plugins exist, whether each one is alive and whether its index has ever been built: gkill_get_plugin_list " +
	"(emits_kyou / provides / typed_index). A plugin that emits no kyou (a GPS-only plugin, say) never matches " +
	"query.reps or data_types — read its data with gkill_get_gps_log instead. Plain plugins (without typed provides) " +
	"are matched via query.reps or data_types, never rep_types. Plugins whose provides declares built-in kinds " +
	"(e.g. kc, git_commit_log, or multiple kinds like timeis + urlog + kmemo) emit native data_types and native payloads " +
	"(not payload.kind='plugin', so include_plugin_content does not apply) and also respond to those rep_types; " +
	"when a plugin emits multiple kinds its manifest data_type is only one representative, so filter all of its records " +
	"via query.reps (rep_names[]). Plugin TimeIs entries also honor playing_time and include_end_timeis. " +
	"The rep names that query.reps accepts are gkill_get_plugin_list rep_names[] " +
	"(always present; [] until the plugin's index is built) or gkill_get_rep_infos plugins[] — NOT the plugin's " +
	"rep_name, which is its manifest label (a plugin wrapping several archived Git repositories names each repository " +
	"in rep_names while its rep_name matches nothing; the response warns when you pass it). gkill_get_plugin_list " +
	"does not count entries per plugin (that would round-trip to every plugin in " +
	"series); count with count_only:true plus query.reps or data_types instead. Plugin configuration (such as import " +
	"folders) is admin-only in the web UI (Server Config -> Manage Accounts -> Plugin Config), and full plugin logs " +
	"are written under $GKILL_HOME/logs/. The write-only server has no " +
	"gkill_get_kyous, so plugin bodies can only be read from the read or readwrite server."

const idfTopic = "IDF entries (data_type 'idf') are files: images, videos, audio, zip/cbz and others. The payload carries " +
	"file_name, rep_name, mime_type, is_image / is_video / is_audio / is_zip, plus one of three ways to reach the " +
	"bytes, chosen by transport:\n\n" +
	"1. file_path (stdio clients only): the absolute path on the machine the MCP server runs on. Read it from the " +
	"filesystem directly — no base64, no size cap. Never shown to HTTP clients.\n" +
	"2. gkill_get_idf_file(rep_name, file_name): the file body as base64 (structuredContent.file_content_base64). " +
	"For images the bytes are delivered ONLY as an MCP image content block, and structuredContent carries " +
	"image_content_attached:true instead of the base64 — that block is what puts the picture in front of the model " +
	"and lets it be used as a reference image for image generation (photos attached to plugin entries: gkill_get_plugin_attachment, see topic plugin). The tool is " +
	"capped by GKILL_MCP_MAX_FILE_BYTES (default 8MB); pass thumb:\"<width>x<height>\" (at most 1024 per side, e.g. " +
	"\"1024x1024\") to get a downscaled JPEG instead of the original, and is_video:true alongside thumb to grab a " +
	"frame out of a video (a video fetched whole normally blows the cap). The downscale keeps the aspect ratio and " +
	"the whole picture (it fits inside the box and is never enlarged); pass thumb_mode:\"crop\" only when you want " +
	"the box filled exactly with the edges cut off. The response echoes thumb and thumb_mode only when a downscaled " +
	"version was returned — their absence means you got the original.\n" +
	"3. file_url / file_url_full (HTTP clients only, and only when the gkill_get_kyous call passed " +
	"include_file_urls:true): expiring public links minted by the MCP server (images: file_url is a downscaled " +
	"thumbnail with the aspect ratio kept, file_url_full the original, no size cap), with file_url_expires_at saying when they stop working " +
	"(default one hour). These are links to hand a human — paste them in a reply, open them in a browser, embed them " +
	"in HTML. MCP never fetches them for you, and a client that can fetch URLs on its own still ends up with bytes " +
	"outside the conversation rather than a picture it can look at. Leave include_file_urls off unless you intend to " +
	"hand a link to a human: every link is a minted token.\n\n" +
	"Files dropped into a repository directory do not appear in searches until the index is refreshed, and nothing " +
	"warns you: gkill_get_rep_infos rep_infos[].indexed_at tells you when that last happened; pass " +
	"query.update_cache:true (an operational side effect, not free) or run the update_cache CLI to refresh. Narrow " +
	"file searches with idf_kinds and add file_size with include_file_size (see topic data_types).\n\n" +
	"Uploading (write / readwrite servers): gkill_upload_files does what gkill's Upload screen (File tab) does — it " +
	"stores files in a file repository (rep_type directory) and registers each as an idf entry right away, no index " +
	"refresh needed. Each file is one of two shapes, chosen by transport like the reading paths above:\n" +
	"- {file_name, data_base64}: any transport. Standard base64 with padding; a data: URL prefix and line breaks " +
	"are accepted. Over HTTP the whole request is capped by the MCP server's body limit (10MB, so roughly 7MB of " +
	"file), and a bigger request is refused with HTTP 413 before the tool runs.\n" +
	"- {file_path}: stdio connections only. An absolute path on the machine the MCP server runs on; the server reads " +
	"the file itself, so nothing goes through the conversation. file_name defaults to the path's base name and " +
	"related_time to the file's modification time (the screen does the same with the browser's lastModified). Over " +
	"HTTP the path would name a file on the MCP server's machine rather than yours, so it is refused.\n" +
	"target_rep_name defaults to the account's writable file repository (the one the screen preselects); a name " +
	"that is not a file repository is refused with the names you can pass. conflict_behavior is the screen's " +
	"\"file name collision\" choice: rename (default) stores \"name (1).ext\" next to the existing file, override " +
	"replaces the file on disk and adds a new entry while the existing entry stays and now shows the new bytes " +
	"(the screen does the same; delete the old entry with gkill_delete_kyou data_type idf if one is enough). merge is a GPS-log option and is not offered. Names must be unique within one call " +
	"(gkill decides collisions per call, so two same-named files in one call would land on the same path); " +
	"related_time defaults to now for data_base64. gkill's own per-request limit is about 1GB of base64 — split " +
	"bigger batches across calls; a single file beyond that has to be placed in the repository directory by the " +
	"user and picked up by an index refresh. A large file can also outlast the MCP server's request timeout to " +
	"gkill (GKILL_FETCH_TIMEOUT_MS, default 120 seconds).\n" +
	"It is NOT a transaction, exactly like the screen: if any file fails, gkill returns only the error and " +
	"registers nothing, but files already written stay in the directory and turn up as idf entries after the next " +
	"index refresh. Check with gkill_get_kyous before retrying, because retrying with rename stores second copies. " +
	"The response's uploaded_kyous[] carries each new entry's id: pass it to gkill_add_tag / gkill_add_text (the " +
	"screen does not tag uploads either). Uploaded entries carry create_app \"gkill_mcp_write\" or " +
	"\"gkill_mcp_readwrite\", so create_apps finds them."

const referenceTypesTopic = "Three kinds of data point at another entry through target_id (write / readwrite servers):\n\n" +
	"- rekyou (repost): the target shows up again in timelines at the repost's related_time. gkill_add_rekyou / " +
	"gkill_update_rekyou (only related_time can change). A repost of a repost is allowed.\n" +
	"- mirekyou (an entry turned into a task): the target appears on a Mi board as a task with no title of its own — " +
	"the target IS the content. It carries the Mi scheduling fields (board_name, is_checked, limit_time, " +
	"estimate_start_time, estimate_end_time) with the same board handling as gkill_add_mi. Its data_type in search " +
	"results is one of the mirekyou_* projections (see topic mi); pass mirekyou to the delete / restore / history tools.\n" +
	"- notification: gkill pushes content to the user's browsers at notification_time. It is attached data like tags " +
	"and texts (no Kyou of its own, so no added_kyou). gkill's UI attaches notifications to tasks; any entry works.\n\n" +
	"All three creating tools check that target_id is an existing, not-deleted entry before writing (gkill itself does " +
	"not check, so without it a repost / task / notification pointing nowhere would be stored silently). " +
	"Deleting the target with the default cascade deletes these too (topic deleted).\n\n" +
	"gkill_update_idf changes a file entry's related_time — what gkill's UI asks right after an upload. The file is " +
	"not touched; to replace the bytes upload again with conflict_behavior override (topic idf)."

const deletedTopic = "gkill is append-only: an update adds a new version of an entry and a delete adds a version with " +
	"is_deleted=true. An update that would change nothing is refused (\"No effective change\") instead of adding an identical version. Ordinary searches (gkill_get_kyous) only ever return the LATEST version of each entry, and by " +
	"default only entries that are not deleted.\n\n" +
	"query.include_deleted_data:true also returns soft-deleted entries (they carry is_deleted:true; live entries " +
	"carry no is_deleted field at all), but still only " +
	"their latest version. Note that a deleted entry is indexed by the time it was DELETED, not by its original " +
	"related_time, so a calendar range with this flag on also surfaces entries created on other days that merely " +
	"happened to be deleted inside the range. rekyou / mirekyou entries stay hidden even with this flag (their " +
	"repositories filter deleted rows internally), and git_commit_log has no concept of deletion.\n\n" +
	"gkill_get_kyou_history(id, data_type) reads every stored version of ONE entry, newest first, including deleted " +
	"versions — the only way to see what an entry used to say or to read back something deleted by mistake. " +
	"latest_is_deleted tells you first whether the newest version is a deletion; data_type must match the entry's " +
	"actual type (the lookup is per-type, so a wrong data_type looks exactly like a wrong id), and every version in " +
	"the response carries that entity name as its data_type. limit (default 20, max 200) caps one call; when " +
	"has_more is true pass next_offset as offset to read the older versions, however many there are. update_time " +
	"is stored at one-second resolution, so two versions written within the same second collapse into one.\n\n" +
	"gkill_delete_kyou soft-deletes (it refuses an already-deleted entry instead of stacking another version, so a " +
	"retry after an uncertain response is safe; a speculative call on an active entry WILL delete it); " +
	"gkill_restore_kyou undoes a soft delete (and refuses an already-active entry). Both live on servers that " +
	"expose write tools. idf (file) entries can be deleted and restored like any other entry — only the entry; the " +
	"file itself stays in the repository directory. git_commit_log entries cannot be deleted (they come from git).\n\n" +
	"Deleting an entry CASCADES by default, exactly like deleting it in gkill's UI (gkill runs one implementation for " +
	"both): the tags, texts and notifications attached to it and the reposts (rekyou) and task-ifications (mirekyou) " +
	"that reference it — recursively, including what is attached to those — are deleted together in ONE transaction, " +
	"so either everything goes or nothing does. The response's deleted[] lists every {id, data_type} that went (the " +
	"entry itself first); pass it unchanged as gkill_restore_kyou targets[] to bring everything back — restore itself " +
	"does not cascade. cascade:false deletes the entry alone and leaves its tags, texts, notifications and references " +
	"in place (they keep pointing at a deleted entry). Tags, texts and notifications are attached data and are always " +
	"deleted alone. In a batch (targets[]), an id an earlier cascade in the same call already deleted is reported as " +
	"ok with deleted_by_cascade_of instead of being deleted twice.\n\n" +
	"To undo a gkill_submit_kftl submission, delete only what it CREATED: " +
	"created.filter(c => !c.updated).map(({id, data_type}) => ({id, data_type})) — entries with updated:true are " +
	"pre-existing records it merely updated."

const repTopic = "Two different names describe where an entry lives. rep_type is the KIND of repository and is the vocabulary " +
	"query.rep_types accepts: the exact strings come from gkill_get_rep_infos canonical_rep_types[] (files/images " +
	"live under \"directory\", not \"idf\"; values are case-sensitive; ApplicationConfig display labels do not map " +
	"1:1). canonical_rep_types[] is the vocabulary, not an inventory: every value is listed whether or not this " +
	"account has such a repository, so zero hits after filtering by one is not an anomaly — check rep_infos[] for " +
	"what exists here. rep_name is one concrete repository (one device's kmemo store, one archived git repository) " +
	"and is the value query.reps accepts; gkill_get_all_rep_names lists them (contains / limit narrow the list).\n\n" +
	"gkill_get_rep_infos returns four lists: rep_infos[] ({rep_name, rep_type, use_to_write, indexed_at for " +
	"repositories that keep an index}; a repository appears once per rep_type it supplies, so this list can run to " +
	"several hundred entries), canonical_rep_types[], plugins[] ({rep_name, data_type, plugin_name} — each rep_name " +
	"is a valid query.reps value; plugins that emit no kyou are absent by design) and attached_data_reps[] " +
	"({rep_name, data_kind, use_to_write} — where tags, texts, notifications and GPS logs are stored). " +
	"IMPORTANT: attached_data_reps[] are NOT query.reps values; passing one to query.reps matches no kyou and " +
	"silently returns zero results.\n\n" +
	"use_to_write says whether a repository is the write target for its type. A repository can be listed and " +
	"searchable yet not writable, and then every write of that type fails with a message that does not say why " +
	"(the KFTL ~~ task-from-record line is the usual victim) — check it before writing, not after. To answer " +
	"\"where does gkill_add_tag write?\" call gkill_get_rep_infos with writable_only:true and " +
	"data_kinds:[\"tag\"]; the row filters (writable_only / rep_types / rep_names / contains / data_kinds) and " +
	"the column filter (fields) keep the response small on accounts with a long device history."

const kftlTopic = "KFTL is gkill's line-based text format that creates multiple records from a single text block, submitted " +
	"through gkill_submit_kftl.\n\n" +
	"CRITICAL parsing rules: (1) Text is split by newlines (\\n) and each line is processed independently. " +
	"(2) Prefixes MUST be on their own line with NOTHING else on that line; the prefix line and the data value MUST " +
	"be on SEPARATE lines. For example, '/mood' must be alone on one line and '8' on the next line. Writing " +
	"'/mood 8' on one line is rejected per-line, and so is a prefix with no value line after it. (3) Lines without a " +
	"recognized prefix are treated as kmemo (text memo) content; adjacent non-prefixed lines are merged into a " +
	"single kmemo. (4) To create SEPARATE records, insert a separator line (、 or ,) between them; without separators, " +
	"consecutive lines merge into one kmemo. 、、 or ,, separates AND increments the time by 1 second.\n\n" +
	"Prefix lines (each must be the ENTIRE line):\n" +
	"/mi or ーみ → task in up to five positional lines: title, then board name, estimated start, estimated end, " +
	"deadline (same order as the ~~ block). Write the three datetimes BARE — a leading ? on those lines is rejected " +
	"per-line.\n" +
	"~~ or ～～ → turn the record written just ABOVE into a task (repost task). Opens AND closes with the same ~~ " +
	"marker, and is meaningless on its own — the record it tasks must come first. There is NO title line (the " +
	"original record is shown as-is). Inside the block: board name, estimated start, estimated end, deadline (all " +
	"optional; write the datetimes BARE — a leading ? on one of those lines is rejected per-line, because ?? there " +
	"would silently parse as a broken date). Lines starting with # inside the block become tags on the TASK itself " +
	"and may appear before or after the board name. Use /mi for a brand new task. ~~ can ONLY task a record created " +
	"earlier in THIS SAME submission (its target is the id the previous line just minted) — it cannot reference a " +
	"record that already exists in gkill, and there is no syntax that can. It also needs a mirekyou repository " +
	"configured for the account; without one the whole submission fails and nothing is written.\n" +
	"/mood or ーら → next line is the mood value (0-10).\n" +
	"/expense or ーん → next lines: shop name, then (title/description, amount) pairs repeating — one expense record " +
	"per pair. A #tag line or a -- text block written after an amount line attaches to that one payment only; write " +
	"them after the amount, never before /expense. (IMPORTANT: the prefix is /expense, NOT /nlog.)\n" +
	"/url or ーう → next line is the URL, and the line AFTER that is its title.\n" +
	"/num or ーか → next line is the title, then the line after that is the numeric value.\n" +
	"/start or ーた → next line is the timeis start label.\n" +
	"/end or ーえ → end a running timeis. The NEXT LINE IS REQUIRED and must be the exact title of the running " +
	"timeis to close; omitting it fails with \"打刻終了タイトルを指定してください\".\n" +
	"/timeis or ーち → timeis in three fixed lines: title, then start datetime, then end datetime.\n" +
	"/end? or ーいえ → same as /end but tolerates \"no such running timeis\". The title line is STILL REQUIRED — " +
	"the if-exists part only forgives a missing target, not a missing title.\n" +
	"/endt or ーたえ → end a running timeis by tag. The NEXT LINE IS REQUIRED and holds the tag name(s), separated " +
	"by 、 or , and written WITHOUT the # / 。 prefix.\n" +
	"/endt? or ーいたえ → same as /endt but tolerates \"no such running timeis\"; the tag line is still required.\n" +
	"# or 。 → tag (attach to the previous record). Matched by PREFIX, so a Markdown heading line like \"# Title\" " +
	"becomes a tag.\n" +
	"? or ？ → related time. Also matched by prefix, so any line starting with ? is parsed as a datetime and fails " +
	"if it is not one. A line that is exactly ?? is the repeat block below, not a related time.\n" +
	"?? or ？？ → repeat block: make the record written just above it repeat. Opens AND closes with the same ?? " +
	"marker, and the marker must be the WHOLE line (\"?? fri 3\" is rejected). Inside, up to four positional lines: " +
	"(1) the rule — daily / a weekday such as fri or mon,wed,fri / 6w fri (every 6th Friday) / monthly 15 / 2nd fri / " +
	"last fri, (2) how many times, OR an end date, (3) whether to add even when an equivalent record already exists: " +
	"yes or no, DEFAULT NO, (4) the start point, in any datetime format ? accepts, default now. Lines 3 and 4 can be " +
	"omitted by closing early. Every datetime field of the repeated record is shifted by the SAME number of days, so " +
	"the gaps between estimated start / end / deadline are preserved; the time of day comes from the record's first " +
	"filled datetime field. A task with NO datetime field is rejected — there is nowhere to put the repeated dates. " +
	"Candidates are strictly AFTER the start point, and days that do not exist are SKIPPED rather than rounded " +
	"(monthly 31 skips February, 2nd fri is fine but 5th fri skips months without one). Because line 3 defaults to " +
	"no, submitting the SAME text twice does not create duplicates. Repeating is refused for /start (it would leave " +
	"N never-closed running stamps that then cover every later record) and for /end, /end?, /endt, /endt? (they only " +
	"ever look at the ONE timeis running right now). Inside an /expense block the repeat covers the WHOLE block, so " +
	"2 payments x 3 times = 6 records. At most 1000 records per submission; over that the whole submission is " +
	"rejected rather than truncated.\n" +
	"-- or ーー → text block start/end.\n" +
	"! or ！ → stop processing. On the FIRST line it does nothing (processing continues). The marker line itself " +
	"is NOT a value line: a prefix followed only by ! (e.g. \"/timeis\\n!\") is a per-line error, not an empty record.\n" +
	"(no prefix) → kmemo text content.\n\n" +
	"Example (creates 3 records: kmemo + mood + expense): " +
	"\"今日はいい天気だった\\n、\\n/mood\\n8\\n、\\n/expense\\nカフェ\\nアイスコーヒー\\n-500\\n!\"\n\n" +
	"Response fields: messages[] (server processing messages), created[] ({id, data_type, updated, related_time}) " +
	"— one entry per record actually written, in the order they were written; related_time is stored at one-second " +
	"resolution — and replayed (see idempotency below). Ending a timeis reports the existing record with updated:true " +
	"rather than a new id. Use created[].id as target_id for gkill_add_tag / gkill_add_text. created[] is NOT the " +
	"targets[] shape of gkill_delete_kyou: to undo a submission pass " +
	"created.filter(c => !c.updated).map(({id, data_type}) => ({id, data_type})) — the two extra fields are rejected " +
	"there, and entries with updated:true are pre-existing records the submission merely updated (a timeis it ended), " +
	"so deleting them is not an undo.\n\n" +
	"Failures: a record with no content (a blank kmemo, a task or bookmark with no title, an expense with only a shop " +
	"name, a numeric record with no value), a tag / related time with nothing to attach to, or an unreadable " +
	"schedule date is a per-line INPUT ERROR that rejects the whole submission — it is never silently skipped. " +
	"The whole submission is one database transaction: errors are reported one per bad line (errors[]) and NOTHING is " +
	"written, so the response carries created:[] (an empty array) whether the failure was a bad VALUE caught while " +
	"parsing (a mood outside 0-10, a prefix with no argument) or a failure while writing (a missing write repository, " +
	"a database error — the error names the line it stopped at). Simply fix the text and submit again.\n\n" +
	"Idempotency: pass the same idempotency_key on a retry of an ALREADY SUCCESSFUL submission (e.g. the response was " +
	"lost). The same key with the SAME kftl_text writes nothing and returns the ORIGINAL created[] with replayed:true, " +
	"so the ids of the first submission can be recovered without searching. The same key with DIFFERENT text is " +
	"rejected with 409 (ERR000423) and writes nothing — a key is not a session, use a fresh one for new content. Keys " +
	"are remembered for 10 minutes; a failed submission is never remembered, so retrying it always writes afresh.\n\n" +
	"Provenance: records written through this tool carry create_app=\"gkill_kftl\" (the same value the web notepad " +
	"writes) and create_device=\"mcp\" (the same device every MCP write records). create_apps:[\"gkill_mcp_readwrite\"] " +
	"does NOT find them; the create_device value is what tells them apart from hand-typed notepad KFTL."

const configTopic = "gkill_get_application_config returns the settings trees the user maintains in the web settings screen, " +
	"plus user_id / device (which account this server is connected to), mi_default_board and show_tags_in_list. There are " +
	"six trees, each a single root object {name, children[], is_dir:true} whose nodes are folders (is_dir:true, name only) " +
	"or leaves with one identity field: tag_struct -> tag_name, rep_struct -> rep_name, rep_type_struct -> rep_type_name, " +
	"device_struct -> device_name, mi_board_struct -> board_name (flat, no folders), kftl_template_struct -> title plus " +
	"template (the KFTL text itself). name is the display label and usually equals the identity field; with compact:true " +
	"(default) it is omitted when equal, as are children:null / [], is_dir:false, ignore_check_rep_rykv:false and an empty " +
	"description. check_when_inited (checked by default in the web sidebar, i.e. part of the user's everyday view) and " +
	"is_force_hide (tag hidden from lists) are never omitted: a tag is visible when is_force_hide=false AND " +
	"check_when_inited=true.\n\n" +
	"description: every node, folder or leaf, may carry a free-text note the user wrote in that tree's edit dialog: what " +
	"the tag / repository / repository type / device (profile) / board / template is for and how they actually use it — " +
	"naming conventions, which board holds what, which template to use when, which repository is the phone's memo store. " +
	"It is the user's operating manual for their own data. Read it BEFORE composing queries and prefer it over guesses " +
	"from names. A node without a description simply has none written; do not infer one. Descriptions are written only in " +
	"the web settings screen — there is no MCP tool that writes them.\n\n" +
	"Reading them cheaply: fields:[\"descriptions\"] returns ONLY the nodes that have a description, as a flat list " +
	"{struct, name, path, is_dir (true for folders only), description} in tree order, without the trees themselves " +
	"(rep_struct alone can run to tens of thousands of tokens). path is the folder path from the tree root such as \"生活/日記\" " +
	"(root excluded). contains filters that list by name / path / description. descriptions is a virtual field: it is " +
	"included only when named in fields, never in the default full response. The trees themselves show the same " +
	"description on each node, so fields:[\"tag_struct\"] with contains narrows to one family with its notes.\n\n" +
	"Mapping trees to queries: tag_struct leaves are query.tags / hide_tags / timeis_tags values (folders are not tags); " +
	"rep_struct leaves are query.reps values (rep_name) — this tree is null until the user pressed Apply in the settings " +
	"screen, use gkill_get_rep_infos for the actual inventory; rep_type_struct labels are NOT query.rep_types values " +
	"(take those from gkill_get_rep_infos canonical_rep_types[]); device_struct names are the device part of repository " +
	"names such as Kmemo_<device> and of create_device; mi_board_struct leaves are query.mi_board_name values and the " +
	"board_name for gkill_add_mi / gkill_update_mi; kftl_template_struct leaves are ready-made KFTL texts the user " +
	"submits from the notepad — their description says when the user uses each one, and the template body can be " +
	"passed to gkill_submit_kftl as-is (see topic kftl)."

// HelpTopic は topic 名と本文。
type HelpTopic struct {
	Name  string
	Title string
	Text  string
}

// skillsTopic はスキル（ADR-0634）。削除ツールは公開していないので、その名前はここに書かない（help_topics_test）。
const skillsTopic = "A skill is a procedure the user wrote for AI assistants — how to build their weekly summary, how to tag a kind " +
	"of record, which boards mean what — stored per gkill account as a folder named after the skill: SKILL.md plus any " +
	"reference documents, scripts and assets. It is the same shape as an Agent Skill, so the user can move skills between " +
	"assistants. gkill_status and gkill_get_skill_list list name and description; when a description matches the task, " +
	"read that skill with gkill_get_skill BEFORE acting and follow it, then read the files it points to with path.\n\n" +
	"SKILL.md starts with a YAML header between two \"---\" lines holding name (the folder name: lowercase letters, digits " +
	"and hyphens, 1-64 characters, starting and ending with a letter or digit) and description (what the skill does and " +
	"when to use it — this is what the list shows), followed by the instructions in markdown. invalid_reason in the list " +
	"is non-empty when SKILL.md is missing or its header is broken; tell the user rather than guessing.\n\n" +
	"Files: paths are '/'-separated and each part starts with a letter or digit and uses only letters, digits, '.', '_' " +
	"and '-' (no spaces, no non-ASCII, no leading dot). Folders exist only as parts of file paths. Text (valid UTF-8 " +
	"without NUL bytes, judged by content, not extension) comes back as content; anything else as file_content_base64, " +
	"images also as an image block. A file larger than this server's max_file_bytes (default 8 MiB) is listed but its " +
	"content is not returned (content_omitted:true); the user can download the whole skill as a zip from gkill's " +
	"settings screen. gkill never executes scripts: run them in your own sandbox if you have one, and remember that a " +
	"sandbox cannot reach gkill — fetch data with the gkill tools and hand it to the script.\n\n" +
	"Writing (write / readwrite servers): gkill_add_skill creates a skill (fails if the skill's SKILL.md already exists). gkill_update_skill " +
	"writes one text file: omit path for SKILL.md (write the whole file, header included, name unchanged). To overwrite " +
	"pass the revision gkill_get_skill returned for that file; omit revision only to create a new file. A revision that " +
	"no longer matches is rejected (ERR000437, kind=conflict) with the current revision in the message: somebody (the user, or another " +
	"assistant) changed the file after you read it — read it again, merge, retry. Changes take effect immediately and " +
	"gkill keeps NO history of skills, so agree on every change with the user before writing. Deleting files or whole " +
	"skills and adding binary files are done by the user from gkill's settings screen (upload of a zip that replaces " +
	"the skill, or the delete button); no tool here deletes anything.\n\n" +
	"What gkill rejects (the error message carries the error code and its kind, as in \"ERR000432: ... [kind=input]\"; " +
	"there is no HTTP status in it): name not matching " +
	"^[a-z0-9](?:[a-z0-9-]{0,62}[a-z0-9])?$ (ERR000432, kind=input). A path whose part ends with '.', or whose part is a " +
	"Windows reserved name with or without extension (CON, PRN, AUX, NUL, COM1-COM9, LPT1-LPT9), or that differs only " +
	"in case from an existing file of the skill, or that clashes file-vs-folder with an existing path (a/b when a is " +
	"a file, or a when a/b exists) (ERR000433, kind=input); the manifest is spelled exactly SKILL.md — skill.md is rejected " +
	"(ERR000433, kind=input). SKILL.md whose header is not YAML between two \"---\" lines, has no name, a name different from " +
	"the folder, or an empty description (ERR000434, kind=input); gkill_add_skill rejects an empty description before sending " +
	"anything. Writing any file other than SKILL.md, or passing a revision, to a skill that does not exist (ERR000430, " +
	"kind=not_found). A revision for a path that does not exist in the skill (ERR000431, kind=not_found). gkill_add_skill when the " +
	"skill's SKILL.md already exists, or gkill_update_skill without revision for a file that already exists (ERR000436, " +
	"kind=conflict) — read the file with gkill_get_skill and pass its revision instead. A folder without SKILL.md (listed " +
	"with invalid_reason \"SKILL.md is missing\") does not block gkill_add_skill: it writes SKILL.md into that folder. Note that " +
	"gkill_status carries skills[] (name and description only); when the list could not be fetched, gkill_status still " +
	"succeeds and carries skills_error instead of skills[] — call gkill_get_skill_list to see the reason, do not conclude " +
	"there are no skills. When gkill itself could not be reached (the reachable flag of gkill_status is false), neither " +
	"skills[] nor skills_error is present: the skills are unknown, not absent."

// HelpTopics は topic の順序つき一覧（index は BuildHelpIndexText が組み立てる）。
var HelpTopics = []HelpTopic{
	{Name: "search", Title: "gkill_get_kyous: query semantics, response fields, warnings, payload shapes", Text: searchTopic},
	{Name: "semantic", Title: "Search by meaning: query.semantic_text and query.similar_kyou_id, scores and threshold, status, repeated and automatic records, records related to one record", Text: semanticTopic},
	{Name: "combine", Title: "Combining conditions with query.and / query.or: examples, rules, how scores are combined", Text: combineTopic},
	{Name: "pagination", Title: "Paging (cursor / remaining_count), limit is not speed, count_only and group_by", Text: paginationTopic},
	{Name: "mi", Title: "Mi tasks: the five projections, for_mi, include_*_mi, mi_sort_type", Text: miTopic},
	{Name: "data_types", Title: "data_type vocabularies, the data_types filter, num_min / num_max, idf_kinds, create_apps", Text: dataTypesTopic},
	{Name: "plugin", Title: "Plugin entries and include_plugin_content (budget, format, content_status)", Text: pluginTopic},
	{Name: "idf", Title: "Files and images: file_path / gkill_get_idf_file / file_url, thumbnails, index freshness, uploading with gkill_upload_files", Text: idfTopic},
	{Name: "deleted", Title: "Deleted entries and version history: include_deleted_data, gkill_get_kyou_history, cascade delete, restore", Text: deletedTopic},
	{Name: "reference_types", Title: "Reposts (rekyou), entries turned into tasks (mirekyou), notifications, file entry times", Text: referenceTypesTopic},
	{Name: "rep", Title: "rep_types vs rep names, gkill_get_rep_infos, attached_data_reps, use_to_write", Text: repTopic},
	{Name: "kftl", Title: "KFTL text format for gkill_submit_kftl: every prefix, ~~ and ?? blocks, failures, provenance", Text: kftlTopic},
	{Name: "config", Title: "Settings trees (tag / rep / rep_type / device / board / template), the user's description notes, fields:[\"descriptions\"]", Text: configTopic},
	{Name: "skills", Title: "The user's skills: SKILL.md format, files and revisions, what gkill does and does not do", Text: skillsTopic},
}

// HelpIndexTopic は topic を省略したときの応答。topic 名は inputSchema の enum にもなる。
const HelpIndexTopic = "index"

// HelpTopicNames は index + 全 topic 名（enum の順序）。
var HelpTopicNames = func() []string {
	out := []string{HelpIndexTopic}
	for _, topic := range HelpTopics {
		out = append(out, topic.Name)
	}
	return out
}()

// HelpTopicByName は topic 名で引く。
func HelpTopicByName(name string) (HelpTopic, bool) {
	for _, topic := range HelpTopics {
		if topic.Name == name {
			return topic, true
		}
	}
	return HelpTopic{}, false
}

// ListHelpTopics は {topic, title} の一覧（index の本体）。
func ListHelpTopics() []any {
	out := make([]any, 0, len(HelpTopics))
	for _, topic := range HelpTopics {
		out = append(out, jsonobj.Obj("topic", topic.Name, "title", topic.Title))
	}
	return out
}

func buildHelpIndexText() string {
	lines := []string{
		"The tool descriptions in this list are summaries. Read the topic you need before a first search, a first " +
			"KFTL submission, or when a response carries warnings you do not understand. Topics:",
	}
	for _, topic := range HelpTopics {
		lines = append(lines, "- "+topic.Name+": "+topic.Title)
	}
	lines = append(lines, "Call gkill_get_mcp_help with topic:<name> to read one. gkill_status reports the account and the "+
		"generation of the tool list you hold (schema_revision).")
	return strings.Join(lines, "\n")
}

// BuildHelpPayload は gkill_get_mcp_help の応答。topic 省略・"index" は一覧。
// 未知の topic は正規化処理（NormalizeMcpHelpArgs）が先に拒否するので、ここでは index を返すだけ。
func BuildHelpPayload(topic string) *jsonobj.Object {
	name := topic
	if name == "" {
		name = HelpIndexTopic
	}
	entry, ok := HelpTopicByName(name)
	if name == HelpIndexTopic || !ok {
		return jsonobj.Obj(
			"topic", HelpIndexTopic,
			"title", "Help index",
			"text", buildHelpIndexText(),
			"topics", ListHelpTopics(),
		)
	}
	return jsonobj.Obj("topic", name, "title", entry.Title, "text", entry.Text)
}
