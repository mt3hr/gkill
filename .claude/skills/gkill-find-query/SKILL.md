---
name: gkill-find-query
description: "検索条件 FindQuery の null の判定の決まりとワード検索の一致判定の規則。null=フィルタ未使用・非nullの空配列=0件指定、use_* フラグ全廃、ゲートヘルパ経由の判定、TypeScript 側の undefined 禁止、旧形式JSONの移行3実装（Go の find_query_legacy_json.go / client の normalize-legacy-find-kyou-query-json.ts / MCP の constants.go）、ワード検索の型別の対象列・ID は前方一致・除外語は ID を見ない・SQL と Go（find_word）とプラグイン SDK の3実装を揃えること、画面が保存した条件をサーバで読むときは ParseClientFindQueryJSON を通すことを扱う。src/server/gkill/api/find/・find_word/・find_filter.go・src/client/classes/api/find_query/・src/server/gkill/mcp/constants.go を触るとき、「条件を足したら0件になった」「フィルタが働かない」「無関係な記録がランダムに出る」を調べるとき必読。"
---

# FindQuery の null の判定の決まり（Go / TypeScript / MCP 共通）

対象: `src/server/gkill/api/find/**` / `src/server/gkill/api/find_word/**` / `src/server/gkill/api/find_filter.go` / `src/client/classes/api/find_query/**` / `src/server/gkill/mcp/constants.go`

**このファイルは全文が、実際に起きた事故の再発防止である。該当作業では飛ばさずに読むこと。**
多くは、守らなくても例外やエラーが出ない種類のもので、その場では問題に気づけない。

**検索条件（FindQuery）の null の判定の決まり:** かつて存在した `use_*` 有効化フラグ（14個）は**全廃**され、いまは **値フィールドが非null（Go では非nil）ならそのフィルタが有効**。`FindQuery` は今 53 フィールド（コード由来）。間違えると例外もエラーも出ずに 0 件になるので、以下は規約として守ること。
- `null` / `nil` = フィルタ未使用、**非nullの空配列 `[]` = フィルタ有効かつ0件指定**。唯一の例外は `timeis_words: []` で「任意の TimeIs に覆われた Kyou」を意味する
- 3値そろって初めて有効になるグループがある（地図の `map_latitude` / `map_longitude` / `map_radius`）。Go 側は `HasWordFilter()` / `HasTimeIsFilter()` / `HasCalendarFilter()` / `HasMapFilter()` / `HasPeriodOfTimeFilter()` の**ゲートヘルパ経由で判定する**（nil との比較をあちこちに直接書かない）
- `PeriodOfTimeWeekOfDays` は **nil を最初の判定で除外する**こと。`len==0` / `len!=7` の分岐へ進むと全件が消える（`find_filter.go` の `sortAndTrimKyousMap` と `sqlite3impl_util.go` の両方に同じ注意が要る）
- **Web のサイドバーは曜日を `[]` では送らない**（2026-09-16）。`use-period-of-time-query.ts` の `get_period_of_time_week_of_days()` は画面で1つも押していなければ全7曜日（=曜日制限なし）を返し、全7曜日が props で戻ってきてもローカルの未選択は保つ（全部選択した状態へ書き換えると、次に1つ押した瞬間に「その曜日だけ」ではなく「その曜日を外した6つ」になる）。時間帯にチェックを入れた直後に `[]`（0件指定）を送っていたころは、曜日を押すまでエラーも出ずに対象が0件だった。`[]`＝0件の API での意味はそのまま（MCP / `add_tag` は変えない）。守るテストは `__tests__/unit/composables/query-composables.test.ts` と `__tests__/e2e/rykv-period-of-time.spec.ts`
- TypeScript 側で `undefined` は禁止。`JSON.stringify` でキーが消え、localStorage に保存して読み戻すとコンストラクタのデフォルト値に戻り、`deep_equals` のキー数の比較が合わなくなって、サイドバーがイベントを自動で再送するのを防ぐ処理が働かなくなる。未使用は必ず `null` で表現する。**禁止の対象は「保存・比較される値」**（`FindQuery` のフィールド、localStorage へ入るオブジェクト、`deep_equals` で比較する値）。関数の省略可能引数（`show(query?: FindKyouQuery)`）や Vuetify の `:color="… ? 'error' : undefined"`（prop のデフォルト値を使わせる書き方）は対象外
- ただし `FindKyouQuery` のコンストラクタデフォルトは `tags` / `reps` だけ **`null` ではなく `[]`**（旧 `use_tags=true` + 空配列と厳密等価にするため）
- Mi のボード名は `mi_board_name: null` が「すべて」。判定用の特別な値は `classes/mi-board-names.ts` の **`MI_ALL_BOARD_KEY`（= ハードコードの `"すべて"`。ロケール非依存）** でサイドバー専用、null への変換は `use-mi-query-editor-sidebar.ts` の1か所に集約されている。**i18n の訳語（`MI_ALL_BOARD_NAME_TITLE`）と比較してはいけない** ―― ツリーが emit するのはノードの `key` で、それは `append_all_mi_board()` が入れた `"すべて"` 固定なので、訳語と比べると日本語以外のロケールで「すべて」が全件に戻らず 0 件になる（表示名だけが `ALL_MI_BOARD_NAME` / `MI_ALL_TITLE`）
- **削除済みを含めたいときは `IncludeDeletedData`（JSON `include_deleted_data`）を使う。** Kyou 検索の削除除外は `find_filter.go` の1箇所で、デフォルト（false）は従来どおり最新のバージョンが削除済みの ID を丸ごと除外する。かつて紛らわしい `IsDeleted` と `HideTimeIsTags` が定義だけ存在し（前者は git の実装が「削除済みのみ」という逆の意味で読んでいた）、どちらも Kyou 検索では一度も参照されなかったが、送っているクライアントが実在しなかったので 2026-08-24 に削除した。MCP で使えるキーからも外してあるので、送ると未定義のキーとしてエラーになる。なお rekyou / mirekyou は rep の内部で削除済みを除外しており、このフラグの対象外。**プラグインプロトコルの `sdk.Query.IsDeleted` だけは公開 API として残っており、gkill 本体からは常に false が渡る**
- 旧形式JSONの移行は3実装が**同じ16キー**を扱う: Go `api/find/find_query_legacy_json.go`、client `classes/api/find_query/normalize-legacy-find-kyou-query-json.ts`、MCP `mcp/constants.go` の `LEGACY_USE_FLAG_KEYS`。どれかが欠けると、そのフラグを送る古いクライアントの保存クエリが移行されない（MCP では未定義のキーとして throw する）。共有URL用の `share_kyou_info.db` は起動時にスキーマ 1.0.0→1.1.0 で**保存済みJSONそのものを書き換える**（共有URLは配布済みで再発行できないため） 却下案（フラグを残す／値が空ならフラグを無視する）は [ADR-0106](../../../documents/adr/0106-find-query-null-semantics.md)。
- **期間フィルタのフィールドは `CalendarStartTime` / `CalendarEndTime`（JSON `calendar_start_time` / `calendar_end_time`）。`*time.Time` / `Date` で秒以下まで持ち、SQL も `find_filter.go` も秒〜ナノ秒精度で両端 INCLUSIVE に比較する。**日付だけの値を 00:00:00 / 23:59:59 へ広げているのは UI（`use-calendar-query.ts`。時刻を入れなかったとき）と MCP の入力正規化（`NormalizeDateOnlyToRfc3339`）だけ。時刻を扱いたくなっても**別フィールドを足さない**（`PeriodOfTimeStartTimeSecond` は1日の中の時間帯を指定する別のフィルタ）。旧名 `calendar_start_date` / `calendar_end_date` からのリネームで、互換は残していない。保存済みの JSON は移行の3実装が読み込み時に一度だけ書き換えるが、**リネームは `use_*` 変換より先に実行すること**（逆にすると `use_calendar: false` が旧キー名の値を見つけられず、フィルタ未使用だったはずの期間が有効なまま復活する）。旧キーの再出現は `verify_docs` の `RETIRED_SPELLINGS` が止める。経緯と却下案は [ADR-0413](../../../documents/adr/0413-rename-calendar-date-to-time.md)。**時刻は UI から指定できる**（サイドバーの「期間」の開始・終了。丸めは `use-calendar-query.ts` の `to_start_moment` / `to_end_moment` の2つだけに集約してあり、`clicked_date` と getter の両方がそこを通る —— かつて同じ式が3箇所に手書きされており、片方だけ直すと「クリック直後は時刻が反映されるが再検索すると消える」という不具合が、気づかないうちに起きた）。**時刻未指定のデフォルトは 00:00:00.000 / 23:59:59.999。ここが変わると保存済みの全列の結果が、エラーも出ずに変わってしまう**（守るテストは `query-composables.test.ts` の「時刻を指定しなければ従来どおり」）。空欄が「未指定」を表す唯一の手段なので入力欄の `clearable` を外さないこと。却下案（別フィールドを足す・時間帯フィルタで代用する）は [ADR-0414](../../../documents/adr/0414-period-filter-time-of-day-in-sidebar.md)

**意味検索は `semantic_text`（null = 使わない。空文字・空白だけは「条件なし」）。** ほかの条件で残った記録を、近さが下限以上のものへ絞る最後の条件（[ADR-0118](../../../documents/adr/0118-semantic-search-runs-in-process.md)・[ADR-0120](../../../documents/adr/0120-semantic-search-threshold-and-visibility.md)）。
- 絞り方は `semantic_min_score`（-1〜1。null = 利用者の設定、それも無ければ標準の値）・`semantic_top_k`・`semantic_max_per_text`（null = 無制限）。**件数の上限を省略時に付けない**（下限以上なら全件、が利用者の決定）
- 対象は `semantic_targets`（`text` / `file` / `image`。null = 使えるもの全部。`[]` = 0件）、似た記録を減らす強さは `semantic_diversity`（0〜1。null = 使わない）、画像の下限は `semantic_image_min_score`（文の下限とは目盛りが違うので兼ねない。[ADR-0123](../../../documents/adr/0123-image-search-with-a-second-model.md)）
- 画面だけの項目 `is_sort_type_selected`（利用者が並び順を選んだか）は、サーバの `FindQuery` に無い。`add_tag` のルールの読み取り（`main/common/add_tag.go`）は未対応のキーを断るので、画面の条件に項目を足したら、そこにも足す（[ADR-0128](../../../documents/adr/0128-choose-sort-type-automatically.md)）
- **似た記録は `similar_kyou_id`**（起点の記録の ID。null = 使わない。[ADR-0126](../../../documents/adr/0126-similar-records-are-a-search-condition.md)）。**空文字は「条件なし」ではなく0件**（`semantic_text` と逆）—— 起点を決められないまま「条件なし」にすると、全部の記録が返る。`semantic_text` と同時には使えない。絞り方（`semantic_min_score` など）は共通で、省略したときの下限だけが違う（利用者の設定は使わない）。画面の ID の欄を `keywords` と兼ねない（切り替えたときに ID を文として探す）。共有・`add_tag` では拒否する
- `words` / `not_words` とは別の条件で、同時に指定すると両方が条件になる。画面は片方しか送らない（「意味」のとき `words` は null）。検索文は**入力のまま**送り、`-` を除外語として分けない
- 検索条件をコピーして別の範囲を検索し直す処理では `ClearResultOptions()` を呼び、`SemanticText` と一緒に絞り方と並び順も外す（[gkill-go-backend](../gkill-go-backend/SKILL.md)「意味検索」）
- クライアントの `semantic_text` には、入力欄の文字列（`keywords`）と同じ値を入れる。`words` のような仮の値（`[]`）を置くと、保存した条件を読み戻したときに操作していないのに再検索が起きる
- モデルが無い環境（`is_semantic_search_available` が false）では、画面は「意味」を出さず、残っている「意味」の条件をワード検索に読み替える。**保存した条件を画面の列へ入れる所では `replace_unusable_semantic_text()` を通す**（`semantic-text-fallback.ts`）。通さないと、条件を外せない0件の列になる。HTML 出力では読み替えない

**並び順は `sort_type`（省略 = 関連日時の新しい順。[ADR-0121](../../../documents/adr/0121-kyou-sort-type-in-find-query.md)）。** 値の一覧は Go が `api/find/kyou_sort_type.go`、TS が `find_query/kyou-sort-type.ts`（古い順は画面に無い）、MCP は `constants.go`。
- **実際の並び順は `EffectiveSortType()` / `effective_kyou_sort_type()` で読む。** 検索文が無いのに `semantic_score` が残っている条件は、関連日時順として扱う
- 比べ方は Go（`api/kyou_sort.go`）と TS（`classes/kyou-sort.ts`）の2か所。片方だけ変えると、アイコンで並べ替えた一覧と開き直した一覧の並びが変わる。`api/testdata/kyou_sort.json` を両方のテストが読む
- 画面で検索条件を組み立て直すときは `inherit_result_options()` を通す（サイドバーに欄が無いので、通さないと別の欄を変えただけで並び順が戻る）

**条件の組み合わせは `and` / `or`（`[]FindQuery`。null = 使わない。[ADR-0134](../../../documents/adr/0134-combine-find-queries-with-and-or.md)）。** 結果は「自分の欄の条件 かつ `and` の全部 かつ `or` のどれか」。中の条件も同じ形で、入れ子にできる。
- **`[]` はエラー（400）**で、「0件」でも「条件なし」でもない。上限は入れ子4段階・条件16個（`find_query_combination.go` の定数。画面の `find-query-tree.ts` も同じ値）
- 並び順・`for_mi`・`include_*`・`only_latest_data`・`include_deleted_data` のような検索全体の指定は、いちばん外側だけが有効（`ConditionInside` が中へ渡す）。検索全体の指定を足したら、`ConditionInside`・MCP の `KyousQueryOuterOnlyFields`・画面の `copy_overall_options` の3か所に足す
- **`q.Tags != nil` のような外側だけの判定では、組み合わせは「条件なし」に見える。** 意味検索・ID を使うかは `HasSemanticFilterInAny` / `HasIDsInAny`、全部の条件を見るときは `Walk`（画面は `list_conditions`）を使う。共有・HTML 出力・`add_tag` でこれを忘れると、見せるつもりのない記録まで出る
- `FindQuery` をコピーして別の検索に使う処理では、`And` / `Or` を残すか外すかを決める。外すと範囲が広がる
- **中の条件の `not: true` は、その条件に合わない記録にする**（いちばん外側では400）。期間も裏返るが、`hide_tags` は裏返さない（`PositiveCondition` で外し、残った記録に掛ける）。見つかった記録が合っている条件だけを見る処理は、`Walk` ではなく `WalkPositive` を使う
- **画面のグループは、`tags` / `reps` を `null`、`hide_tags` を空にする**（`find-query-tree.ts` の `new_group`）。コンストラクタのままだと `[]` で、エラーも出ずに0件になる。検索条件を書き換える処理（語の組み立て・非表示タグ・意味検索の読み替え）は、中の条件にも同じことをする
- 守るテスト: `get_kyous_combination_test.go` / `find_query_combination_test.go` / `find-query-tree.test.ts`

**画面が作った検索条件をサーバで読むときは、`json.Unmarshal` ではなく必ず `find.ParseClientFindQueryJSON` を通す。** 画面の条件では、入力した文字は `keywords` / `timeis_keywords` にだけ入っていて、`words` / `timeis_words` は「この条件を使う」ことを示すだけの `[]` である。そのまま読むと、**ワードの条件がエラーも出ずに外れる**（共有ページでは、見えていなかった記録まで公開された。[ADR-0119](../../../documents/adr/0119-split-keywords-when-reading-client-query.md)）。
- 画面の側で、保存した条件（列・設定・関連情報・ダッシュボード）を使って検索するときも同じ。検索を送る直前に `parse_words_and_not_words()` を呼ぶ
- 保存した条件から検索条件を組むときは、欄を1つずつコピーせず `clone()` してから、変える値だけを上書きする（コピーし忘れた欄は、エラーも出ずに条件から外れる）
- 分け方は Go（`splitKeywords`）と TypeScript（`parse_words_and_not_words`）の2実装。`src/server/gkill/api/find/testdata/keywords.json` の同じ表を両方のテストが読む。変えるときは表から変える
- 共有は、一覧（`handle_get_shared_kyous.go`）とファイルの許可（`shared_file_authz.go`）の両方が同じ読み方をすること。片方だけ直すと、一覧に無い記録のファイルが配れる

**ワード検索の一致判定の規則は SQL（`GenerateFindSQLCommon`）と Go（`find_word.MatchLoweredWords`。プラグイン SDK も同じ関数）でそろえる:** 片方だけを変えるとリポジトリ種別によって検索結果が食い違い、エラーにならない。規則は次のとおりで、変えるときは `dao/sqlite3impl/sqlite3impl_util_test.go` の実 SQLite 検査と `api/find_word/match_words_test.go` を同時に直すこと。
- 型別の対象列: kmemo=CONTENT / urlog=URL,TITLE,DESCRIPTION / nlog=TITLE,SHOP,**AMOUNT** / timeis=TITLE / kc=TITLE,**NUM_VALUE** / mi=TITLE,**BOARD_NAME** / lantana=**MOOD**（気分値を文字列として。テキスト列が無いからといって0件にしたり、全件をそのまま通したりしない）/ idf=ファイル名＋rep内相対パス＋`.md/.txt` 本文（名前と ID だけで答えが決まるときはファイルを開かない。`idfKyouMatchesWords`）/ git=コミットメッセージ / rekyou・mirekyou=参照先の判定に任せる。数値列は SQLite の暗黙変換で文字列として LIKE する（CAST 不要）
- **肯定語は「対象列に含む OR ID が語で始まる」（ID は前方一致だけ、しかも語が7文字以上のときだけ）。除外語は「対象列に含まない」で ID は見ない。** 語長のしきい値は `find_word.MinIDPrefixMatchLength` の1か所で、SQL も `find_word.IsIDPrefixMatchWord` で判定する（別々に書くと rep 種別で結果が食い違う）。前方一致でも短い語は先頭に当たり、気分の `8` で git のコミットが出ていた（[ADR-0114](../../../documents/adr/0114-word-filter-id-prefix-needs-seven-chars.md)）。完全一致（`ID = ?`）は長さを問わない。 部分一致だったころは `1` / `a` / `cafe` のような 16進数の文字だけの短い語が UUID に偶然含まれ、無関係な記録が「ランダムに」出て、`-1` が無関係な記録を消していた（1文字なら 約86% の UUID が当たる）。除外語を肯定語として再検索する内部クエリは `FindQuery.WordsSkipIDMatch`（JSON に出ない）を立て、Go 側は id に空文字を渡す
- **除外語は付随テキスト経由の一致にも適用する**（`find_filter.go` の `findKyous`）。語なし・除外語だけなら「絞り込まない全体から除外語のヒット（本体・付随テキスト・ReKyou の参照先）を引く」、語ありなら SQL の NOT LIKE に加えて付随テキストで一致して加わった記録の本体側を再検査し、付随テキストに除外語がある記録も除外する。語ありまで引き算に統一しないのは `foo -の` のような頻出除外語で除外集合が巨大になるため
- **SQL の `LIKE` に `LOWER()` を付けない**（完全一致の `=`・`<>` にだけ付ける）。SQLite の `LIKE` も `LOWER()` も ASCII だけを大小同一視するので結果は同じで、付けると行ごとに本文をコピーするぶん遅い。`PRAGMA case_sensitive_like` を設定しない・ICU 入りの SQLite に替えない（前提が崩れる。`dao/sqlite3impl/like_without_lower_test.go` が検査。[ADR-0129](../../../documents/adr/0129-word-search-like-without-lower.md)）
- **ワードの一致の判定を変えたら、FTS5 の索引（`dao/reps/word_search_fts.go`）が出す候補が、新しい判定で一致する行を全部含むかを確かめる。** 索引は候補を絞るだけで判定は LIKE がするが、索引が一致する行を落とすと結果から消える。今は、trigram の大小の同一視（ASCII 以外も含む）が LIKE（ASCII だけ）より広いので、候補は必ず多めになる。7文字以上の語は ID の前方一致でも見つかるが、ID は索引に入れていないので、「索引に入れた行の ID に出てくる文字」の外の文字が語にあるとき（ID では一致しないと分かるとき）だけ索引で絞る。**ID の当たり方を変えたら（部分一致にする・ID 以外の列も見るなど）、この判断（`wordSearchFTSIDChars`）も合わせて直す。** 3方式（索引なし・メモリ・ディスク）で結果を比べるテストは `word_search_fts_test.go`（[ADR-0231](../../../documents/adr/0231-word-search-fts5-candidates-by-rowid.md)）
- 空文字・空白だけの語は Kyou 検索の入口 `FindFilter.FindKyous` が `WithNormalizedWords` で取り除く（`[""]` は LIKE '%%' で全件、除外語なら0件になる）。rep の直接呼び出しやプラグイン SDK は入口を通らないので、SDK の `Query.MatchText` は自前でも取り除く
- プラグイン本体 rep はプラグインが唯一の判定者（gkill は本文を持たず再判定しない。[gkill-plugin](../gkill-plugin/SKILL.md)）。型別アダプタ経由（`rep_types` 指定・ForMi）は上の型別の列で判定するので、プラグインが独自に足した検索対象（fitbit の "Fitbit" 等）はそこでは当たらない

却下案（Lantana を全件通す／常に0件、タグ名へのヒット、数値列の完全一致、ID 部分一致の維持、語ありも引き算に統一、SDK への複製、索引へ検索用のテキストを持たせる）は [ADR-0113](../../../documents/adr/0113-word-filter-columns-and-id-prefix.md)。

## 関連スキル

- [gkill-go-backend](../gkill-go-backend/SKILL.md) — 検索フィルタの実装側（rep名・タグ・IDsチャンク）
- [gkill-plugin](../gkill-plugin/SKILL.md) — プラグイン側のワード判定（SDK の `Query.MatchText`）
- [gkill-client-columns](../gkill-client-columns/SKILL.md) — 一覧への差し込みの判定は `find_filter.go` と同じ判定をコピーしたもの
- [gkill-mcp](../gkill-mcp/SKILL.md) — MCP の旧形式キー移行（`LEGACY_USE_FLAG_KEYS`）

## 詳しい設計と却下案（ADR）

- [ADR-0106 FindQuery の null の意味](../../../documents/adr/0106-find-query-null-semantics.md)
- [ADR-0113 ワード検索の型別の対象列と ID の前方一致](../../../documents/adr/0113-word-filter-columns-and-id-prefix.md)
- [ADR-0114 ID の前方一致は7文字以上の語だけ](../../../documents/adr/0114-word-filter-id-prefix-needs-seven-chars.md)
- [ADR-0413 期間フィルタのフィールドは CalendarStartTime / CalendarEndTime へリネーム](../../../documents/adr/0413-rename-calendar-date-to-time.md)
- [ADR-0414 サイドバーの「期間」で開始時刻・終了時刻を指定する](../../../documents/adr/0414-period-filter-time-of-day-in-sidebar.md)
- [ADR-0120 意味検索は件数で切らず、近さの下限で切る](../../../documents/adr/0120-semantic-search-threshold-and-visibility.md)
- [ADR-0121 記録の並び順は検索条件に持つ](../../../documents/adr/0121-kyou-sort-type-in-find-query.md)
- [ADR-0118 意味検索は gkill の中で計算し、ベクトルは文ごとに持つ](../../../documents/adr/0118-semantic-search-runs-in-process.md)
- [ADR-0119 画面が作った検索条件は、サーバが読むときに語へ分ける](../../../documents/adr/0119-split-keywords-when-reading-client-query.md)
- [ADR-0129 ワード検索の LIKE に LOWER() を付けない](../../../documents/adr/0129-word-search-like-without-lower.md)
- [ADR-0134 検索条件は and / or の入れ子で組み合わせる](../../../documents/adr/0134-combine-find-queries-with-and-or.md)
- [ADR-0231 ワード検索の候補をキャッシュ表の rowid で結んだ FTS5 の索引で絞る](../../../documents/adr/0231-word-search-fts5-candidates-by-rowid.md)
