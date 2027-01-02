# plugin/sdk テスト仕様

## 概要

プラグイン作者向け Go SDK のテスト。**171テスト（25ファイル）**（サブパッケージ `chatview/` の4ファイルと `configview/` の4ファイルを含む。`i18n_testmain_test.go` の3ファイルは `TestMain` だけでテスト数に入らない）。

`sdk.Run()` の stdin/stdout ループ、`--gkill-build-cache` の単独モード、`sdk.EnsureConfig()` の `config.json` 自動生成、
`sdk.OpenSources()` の ZIP スキャン、`sdk.CacheDBPath()` のキャッシュDBの保存先、`sdk.Query.MatchText()` のワード判定、
`chatview` の本文 HTML（AI チャット系6本と Twitter が共有する描画）、`configview` の設定画面 HTML（同梱12本が共有する描画）を検証する。
SDK は gkill 本体と別プロセスで動くプラグイン側のライブラリなので、ここでの回帰は
全プラグイン（antigravity / archived_git_commit_log / chatgpt / claudeai / claudecode / codex / fitbit / gemini / healthconnect / locationhistory / twitter / vrchat / example）に同時に波及する。

## テストファイル

| ファイル | テスト数 | 対象 |
|---------|---------|------|
| `sdk_test.go` | 23 | `Run()` のメッセージループ（`TestRunLoop_*`）と型別データの受け渡し |
| `build_cache_test.go` | 8 | `--gkill-build-cache` / `--gkill-init-config` の単独モード（`TestRunBuildCache_*` / `TestRunInitConfig_*` / `TestSetTemplateLanguage_*`）と、同梱プラグインが `Handler.BuildCache` を設定していることのソーススキャン（`TestBundledPluginsWireBuildCache`） |
| `i18n_test.go` | 7 | 多言語（ADR-0323）。SDK の訳7言語のキー・空値・差し込む値の名前が揃うこと、言語コードの正規化（`ja-JP` / `ja_JP.UTF-8` / `zh-Hans-CN`）、OS の言語の判定（Windows の API → Android の getprop → 環境変数。`C` / `POSIX` は飛ばし、7言語以外は英語）、config の `language` が OS より優先されること、設定画面の入力の読み取りと `ApplyLanguage`、`lang → en → ja → キー` の順に探すこと、`CheckCatalog` が欠け・空値・差し込む値の名前の食い違いを見つけること |
| `sdk/i18n_testmain_test.go`・`chatview/i18n_testmain_test.go`・`configview/i18n_testmain_test.go` | 0 | `TestMain` で OS の言語を日本語に固定する（CI の `LANG=C.UTF-8` でデフォルトの出力が英語に変わり、日本語の文言を見るテストが失敗しないように） |
| `config_test.go` | 4 | `EnsureConfig()`（`TestEnsureConfig_*`） |
| `source_test.go` | 21 | `OpenSources()` の ZIP スキャン（`TestOpenSources_*` ほか）、設定画面に出す書かれたままの取り込み元 `ConfiguredSourceDirs()`（ADR-0331） |
| `source_glob_test.go` | 4 | 取り込み元のワイルドカードの展開 `expandGlob`（ADR-0211）。多数の指定で go-zglob と結果が同じこと、`*` が最後の区切りだけにあれば親フォルダ1つしか読まないこと、ドライブ直下の指定で全部をたどらないこと、親フォルダが読めないときは0件ではなく「見つからない指定」になること |
| `background_builder_test.go` | 4 | 裏の取り込み `BackgroundBuilder`（ADR-0330。下の「background_builder_test.go」節） |
| `source_archive_test.go` | 9 | 取り込み元のログの保管 `PrepareSources()`（ADR-0324。下の「source_archive_test.go」節） |
| `source_presence_test.go` | 10 | 見つからない取り込み元が「消えた」か「今は確かめられない」かの判定 `SplitMissing()`（ADR-0325。下の「source_presence_test.go」節） |
| `user_data_test.go` | 6 | 取り込み元のデフォルトの場所（ADR-0327）。`$GKILL_USER_DATA` の展開（分からなければ書いたままにし、ドライブの直下を読まない）、フォルダを作るのはデフォルトの場所を使うときだけであること、`〈名前〉_*` が無いだけでは警告しないこと、`--gkill-prepare-data-folder` の出力と説明の言語、同梱プラグインが全部 `data_folder.go` を持ち `main.go` がつないでいること、設定画面の欄が `ConfiguredSourceDirs` から作られていること（ADR-0331） |
| `cache_path_test.go` | 5 | `CacheDBPath()` / `IsSafePathElement()`（`TestCacheDBPath_*`） |
| `attachment_test.go` | 4 | 写真・動画の添付（ADR-0328）。本文と一覧を一緒に返すこと、頼まれた範囲だけを返して必ず閉じること（途中から読めるものと読めないもの）、1応答の上限、一覧に無いキー・対応していないプラグイン・申告より短い中身 |
| `plugin_log_test.go` | 8 | `Run()` が開く `$GKILL_HOME/logs/gkill_plugin_<name>*.log`（`initLogging` / `LogWarn` / `LogInfo` / `LogDebug` がファイルだけへ出ること / `closeLogging` を何度呼んでも安全なこと / `runLoop` の Access 行） |
| `match_words_test.go` | 3 | `Query.MatchText()` / `Query.Matcher()`（`TestQueryMatchText` / `TestQueryMatchTextIDPrefixLengthBoundary` / `TestQueryMatcherDoesNotMutateQuery`）。gkill 本体と同じ規則（大小無視の部分一致、ID は 7 文字以上の語だけ前方一致（`find_word.MinIDPrefixMatchLength`。長さは rune 数で数え、かな 6 文字は 18 バイトでも対象外。[ADR-0114](../../../../../documents/adr/0114-word-filter-id-prefix-needs-seven-chars.md)）、除外語は ID を見ない、空語は無視）で、元の Query を書き換えないこと。プラグインが返す Kyou はこの判定だけで絞られる（本体は再判定しない）ので、境界を SDK 側でも固定する |
| `timezone_test.go` | 2 | Android のときだけ端末のゾーン名（getprop。末尾の改行は取り除く）を読んで `time.Local` を差し替え、差し替えたあとはゾーンの無い時刻がそのゾーンの時刻として読めること、読めない・空・未対応のゾーン名なら UTC のまま続けること（[ADR-0319](../../../../../documents/adr/0319-plugin-sdk-fixes-android-local-timezone.md)） |
| `find_query_test.go` | 5 | gkill の検索条件の全体（`find_query`）と `words_skip_id_match` が `Query.FindQuery` とコピーの欄（`IDs` / `Reps` / `IncludeEndTimeIs` / `WordsSkipIDMatch`）に入ること（本体側の型 `gkill_plugin.PluginQuery` から JSON を作るので、欄の名前が両側で食い違ったら失敗する）、古い gkill（`find_query` なし）ではゼロ値になること、`MatchID` / `IDMatcher` / `MatchRep` の nil（指定なし）と `[]`（0件）、`Matcher` が WordsSkipIDMatch で ID の前方一致を見ないこと、GetKyou のデフォルト実装が IDs で1件を頼むこと（[ADR-0318](../../../../../documents/adr/0318-pass-find-query-to-plugins.md)） |
| `chatview/chatview_test.go` | 12 | AI チャット系6本が共有する本文 HTML `chatview.Render`（下の「chatview/」節） |
| `chatview/text_test.go` | 3 | `chatview.RenderText` — コードフェンスとインラインコードだけを描き、それ以外は `html.EscapeString` と一致 |
| `chatview/images_test.go` | 4 | 画像と動画。添付はキーだけを書くこと、埋め込む画像は`data:image/` の JPEG・PNG・GIF・WebP 以外を描かないこと、折りたたみ、代替文字のエスケープ |
| `configview/configview_test.go` | 13 | 同梱プラグイン12本が共有する設定画面 HTML `configview.Render`（下の「configview/」節） |
| `configview/form_test.go` | 7 | 編集フォームと保存スクリプト（欄の id・postMessage のキー・var 名を同じ Key から生成する）、言語の選択欄 `LanguageField`（先頭は「OS の言語に合わせる」、選んでいる言語に selected）、ログの保管のチェックと統計の行（`ArchiveSourcesField` / `ArchiveRows`） |
| `configview/text_test.go` | 6 | `configview.Prose`（`code` と **強調** だけ描く）/ `Count` / `FormatUnix` / `FormatTime` / `SampleJSON` / `SourceDirsNote` |

## sdk_test.go — stdio ループ

`Run()` は「1行 = 1 JSON メッセージ」のループ本体。プラグインが gkill 本体と話す唯一の経路なので、
コマンド分岐・未実装時のフォールバック・異常入力での継続を個別に固定している。

| テスト | 検証内容 |
|-------|---------|
| `TestRunLoop_Ping` | `ping` に応答する |
| `TestRunLoop_GetRepName` | `get_rep_name` がマニフェストの `rep_name` を返す。`Handler.RepNames` 未設定なら `rep_names` は出ない |
| `TestRunLoop_GetRepName_OmitsRepNamesWhenNotImplemented` | 未実装のプラグインの応答に `rep_names` 欄そのものが無い（欄があると gkill は「複数 rep 名に対応」と読む） |
| `TestRunLoop_GetRepName_ReturnsRepNames` | `Handler.RepNames` の名前がそのまま `rep_names` に載り、`rep_name` と併存する |
| `TestRunLoop_GetRepName_EmptyRepNamesIsEmptyArrayNotOmitted` | 実装済みで0個（nil / 空スライス）なら `"rep_names": []` を出す。欄を省くと manifest 名にフォールバックされ「未対応」と読まれる |
| `TestRunLoop_GetRepName_ErrorGoesToErrors` | `RepNames` のエラーは `errors` に載り、名前は返さない |
| `TestRunLoop_FindKyous` | `find_kyous` が Handler の結果を返す |
| `TestRunLoop_FindKyousNotImplemented` | `FindKyous` 未設定時にエラー応答になる |
| `TestRunLoop_FindKyousError` | Handler がエラーを返したとき、エラーとして中継される |
| `TestRunLoop_GetKyouFallsBackToFindKyous` | `GetKyou` 未実装なら `FindKyous` で代替する |
| `TestRunLoop_GetContentHTMLDefault` | `GetContentHTML` 未実装時のデフォルト HTML |
| `TestRunLoop_PostConfigDefaultSavesForm` | `PostConfig` 未実装時、送られたフォームをデフォルト処理で保存する |
| `TestRunLoop_ConfigSavedRunsAfterWrite` | `ConfigSaved` は `config.json` を書き終えた後に1回呼ばれる（`PostConfig` の有無によらず）。保存に失敗したら呼ばれない。先に呼ぶと、裏の取り込みが保存前の設定で1周する |
| `TestRunLoop_UnknownCommand` | 未知のコマンドでエラー応答を返す |
| `TestRunLoop_InvalidJSONContinues` | 不正な JSON を受け取ってもループを止めない |
| `TestRunLoop_CloseStopsLoop` | `close` でループを終了する |
| `TestRunLoop_StdinCloseReturnsFalse` | stdin が閉じたらループを抜ける |
| `TestRunLoop_PassesUserIDToHandler` | `user_id` が Handler へ渡る |
| `TestRunLoop_PassesConfigToHandler` | `config.json` の内容が Handler へ渡る |
| `TestRunLoop_GetGPSLogs` | `get_gps_logs` が Handler の結果を返す |
| `TestRunLoop_GetGPSLogsNotImplemented` | `GetGPSLogs` 未設定時にエラー応答になる |
| `TestRunLoop_GetGPSLogsNilQuery` | クエリが nil でも異常終了しない |
| `TestKyouTypedDataRoundTrip` | 型別データ（`PluginTypedData`）を JSON に書いて読み直しても変わらないこと |

## build_cache_test.go — 単独モード

`--gkill-build-cache` 付きで起動されたとき `Run()` は stdio ループに入らず `runBuildCache` を1回だけ呼ぶ。
gkill 側（`gkill_server generate_plugin_cache`）は stdout の結果行だけで成否を判定するので、
「何を stdout に書くか」を固定している。

| テスト | 検証内容 |
|-------|---------|
| `TestRunBuildCache_NilHandlerPrintsNoCache` | `BuildCache` が nil なら `no_cache` を出して成功扱い（`all` 指定でキャッシュ無しプラグインを失敗にしない） |
| `TestRunBuildCache_SuccessPrintsBuilt` | 1回だけ呼ばれ、`EnsureConfig` の結果と `newCtx` の user id がそのまま渡り、`built` を出す |
| `TestRunBuildCache_ErrorGoesToStderrAndReturnsFalse` | 失敗は stderr（`ERROR: build cache: …`）に出て false。stdout には何も書かない（書くと gkill が成功と読む） |
| `TestRunBuildCache_WritesOnlyResultLineToStdout` | `LogWarn` を呼んでも stdout は結果行1行だけ（gkill 側は完全一致で判定する）。stderr の `WARN: ` 行の形は gkill_log 導入後も変えない（`last_error` が読む） |
| `TestRunInitConfig_PrintsReadyOnlyOnSuccess` | `--gkill-init-config` は雛形を置けたときだけ `config_ready` を出す。失敗なら stdout に何も書かない（gkill_server setup が成功と読んで language を書き足さないように。ADR-0323） |
| `TestSetTemplateLanguage_OnlyForInitConfig` | `--gkill-language` は `--gkill-init-config` のときだけ雛形の言語（`TemplateLanguage`）にし、対応外・空なら OS の言語、ふだんの起動では使わない（設定画面は config.json をそのまま見せるので、日本語の OS に英語で入れたとき英語の画面に日本語の説明が混ざらないように。ADR-0323） |
| `TestBundledPluginsBuildDefaultConfigAfterFlags` | `src/plugins/gkill_plugin_*/main.go` をスキャンし、全部が雛形を `NewDefaultConfig`（フラグを読んだ後に作る）で渡し、`DefaultConfig`（値）で渡していないこと。値だと `Run` が `--gkill-language` を読む前に OS の言語で説明が書かれ、日本語の Windows に英語で入れたとき英語の設定画面に日本語の説明が混ざる（VM で入れて見つけた）。設定画面の記入例（`configview.SampleJSON`）も `defaultConfigIn(lang)`（画面の言語）から出し、OS の言語の `defaultConfig()` から出さないこと |
| `TestBundledPluginsWireBuildCache` | `src/plugins/gkill_plugin_*/main.go` をスキャンし、全部 `BuildCache:` を設定していること。欠けると `generate_plugin_cache all` でそのプラグインだけ `no_cache` になりエラーも出ない |

## background_builder_test.go — 裏の取り込み

検索のたびに元データを見に行かないための間隔（ADR-0330）。時刻は `testing/synctest` で進めるので、実際には待たない。

| テスト | 検証内容 |
|-------|---------|
| `TestBackgroundBuilder_KicksAreSpacedFromTheEndOfTheLastRun` | 起動直後の1周は待たない。続けて100回頼んでも、前の1周の終わりから `builderRescanInterval` がたってから1回だけ動く。1周の途中で頼まれた分も失われない。しばらく頼まれていなければすぐに動く。2回目の `EnsureStarted` は何もしない |
| `TestBackgroundBuilder_RunsWithoutKick` | 頼まれなくても `builderIdleInterval` ごとに1周する |
| `TestBackgroundBuilder_RunNowDoesNotWait` | 設定の保存は間隔を待たない。1周の途中なら、終わってすぐにもう1周する |
| `TestBundledPluginsRescanAfterConfigSaved` | `src/plugins/gkill_plugin_*/` をスキャンし、`builder.go` のある全部のプラグインが `sdk.NewBackgroundBuilder()` を使い、`ConfigSaved` に `RunNow` を渡し、ほかでは `RunNow` を呼ばず、`PostConfig` の中では取り込みを始めていないこと。検索で `Kick` しないのは fitbit とヘルスコネクトだけであること |

## plugin_log_test.go — gkill_log へのログ

`Run()` は flag の解析直後に `$GKILL_HOME/logs/gkill_plugin_<name>*.log` を開く（`initLogging`）。レベルと回転は本体が
環境変数 `GKILL_LOG_LEVEL` / `GKILL_LOG_ROTATE_MAX_BYTES` / `GKILL_LOG_ROTATE_KEEP` で継ぐ。
**ログの都合でプラグインを止めない**（home が分からない・dir を作れない・不正な値 → stderr だけで続行）ことと、
**stdout に1バイトも書かない**ことを固定している（[ADR-0313](../../../../../documents/adr/0313-plugin-logs-through-gkill-log.md)）。

| テスト | 検証内容 |
|-------|---------|
| `TestInitLoggingWritesUnderGkillHome` | 統合 + レベル別ファイルが `logs/` に開き、静的フィールド `app=gkill_plugin` / `plugin` / `user_id` / `pid` が付く。`LogWarn` は stderr（`WARN: ` 行）とファイルの両方、`LogInfo` はファイルだけ。`source` は log.go ではなく呼び出し元 |
| `TestInitLoggingPrefixDoesNotDouble` | 名前が `gkill_plugin_` で始まるならプレフィックスを二重にしない（`gkill_plugin_uguisu*.log`）、そうでなければ付ける（`gkill_plugin_gkill_example*.log`） |
| `TestInitLoggingWithoutHomeIsStderrOnly` | `GKILL_HOME` が無く `plugins/{user}/{name}` の形でもなければファイルを作らず、stderr に1行断って続行する |
| `TestInitLoggingInfersHomeFromPluginDir` | `GKILL_HOME` が無くても `plugins/{user}/{name}` から home を推定する（`PluginCacheDir` と同じ解決） |
| `TestInitLoggingBadLevelFallsBackToError` | `GKILL_LOG_LEVEL=bogus` で止まらず、stderr に警告して error レベルで続行する |
| `TestRunLoopWritesAccessLineAndKeepsStdoutClean` | access レベルで1コマンド1行（command / count / error）が `_access.log` に残り、`plugin stop` が Info に残り、stdout は JSON 応答だけ |

## config_test.go — EnsureConfig

初回起動時に `manifest.json` と同じフォルダへ `config.json` をデフォルト値で自動生成する処理。
**既存ファイルを上書きしないこと**がこの機能の要件なので、そこを固定している。

| テスト | 検証内容 |
|-------|---------|
| `TestEnsureConfig_CreatesWhenMissing` | 無ければデフォルト値で作る |
| `TestEnsureConfig_KeepsExisting` | 既にあれば何もしない（ユーザの設定を書き換えない） |
| `TestEnsureConfig_NoDefaults` | `DefaultConfig` を持たない Handler では何も作らない |
| `TestEnsureConfig_EmptyPluginDir` | プラグインディレクトリが空文字なら何もしない |

## source_test.go — ZIP スキャン

Google Takeout の ZIP を展開せずに読むためのスキャン。fitbit / 位置情報 / gemini / archived_git_commit_log / chatgpt / claudeai の6本が使う。
テスト用の ZIP は `archive/zip` で実行時に組み立てる（バイナリをコミットしない）。

| テスト | 検証内容 |
|-------|---------|
| `TestOpenSources_ReadsZipEntries` | ZIP 内のエントリを列挙し、中身を読める。日本語のエントリ名も解決する |
| `TestOpenSources_IgnoresLooseFiles` | 展開済みのファイルは読まず、`extracted_folder` として報告する |
| `TestOpenSources_AcceptFiltersEntries` | `accept` で要らないエントリを漏れなく除外する |
| `TestOpenSources_SplitPartsAreOneExport` | 分割された `-001` `-002` が1つの取り込み世代にまとまる |
| `TestOpenSources_ExportsAreSortedNewestFirst` | 世代が新しい順に並ぶ（同着はIDの降順） |
| `TestOpenSources_MixedExportsInOneDirIsReported` | 1フォルダに時期の違う書き出しが混ざっていたら報告する |
| `TestOpenSources_SpannedArchiveIsReportedNotFatal` | `.z01` 形式の分割アーカイブを検出して報告し、他のZIPは読み続ける |
| `TestOpenSources_NestedZipIsReported` | ZIP の中の ZIP には潜らず報告する |
| `TestOpenSources_BrokenArchiveIsReportedNotFatal` | 破損したZIP 1本でスキャン全体を止めない |
| `TestExportIDOf_SplitPartsShareOneExport` | 分割パートの世代IDが一致する |
| `TestExportIDOf_DifferentExportsInOneDirAreDistinct` | **同じフォルダの別の書き出しは別の世代になる**（フォルダだけを単位にすると合算されて値が2倍になる） |
| `TestTakeoutStamp` | ZIP名から書き出し時刻を取り出す。Takeout でない名前は空 |
| `TestSourceEntry_ReadHead` | 先頭 n バイトだけを伸長する（形式判定用） |
| `TestSourceEntry_ConcurrentOpen` | 同じ ZIP のエントリを並行に開いても正しく読める |
| `TestReadAllLimited` | 上限を超えるエントリはエラーにする |
| `TestSplitZipEntryPath` | `<ZIP>!/<エントリ>` を分解する |
| `TestExpandSourcePatterns` | ワイルドカード・`~`・環境変数を展開する |
| `TestExpandSourcePatterns_BracketInName` | `[ ]` を含む名前のフォルダが実在すれば、文字の範囲として展開せずにそのまま使う。無ければ展開し、どちらでも当たらなければ Missing に出す |
| `TestHasGlobMeta` | ワイルドカード（`*` `?` `[`）を含むかの判定 |
| `TestParseSourcePatterns` | 配列でも改行区切りでも読める。空ならデフォルト値 |
| `TestConfiguredSourceDirs` | 書いたままの値を返す。展開せず、空でもデフォルト値を補わない |

## source_archive_test.go — 取り込み元のログの保管

ログを読む4本（claudecode・codex・antigravity・vrchat）が構築の先頭で呼ぶ `PrepareSources()`。取り込み元のログを
`<プラグインのフォルダ>/source_archive/` へコピーし、元が消えたものだけを `src.Files` へ足す（[ADR-0324](../../../../../documents/adr/0324-plugins-keep-source-logs-in-plugin-folder.md)）。
元のアプリが消したログの唯一のコピーになりうるので、**コピーを縮めない・消さない**ことと、**オフでもコピー済みの分を読む**ことを固定している。

| テスト | 検証内容 |
|-------|---------|
| `TestPrepareSources_AppendOnlyCopiesNewAndGrownFilesOnly` | 追記だけのログは新しいファイルと大きくなったファイルだけをコピーし、元が縮んでもコピーを縮めない。2回目は何もコピーしない |
| `TestPrepareSources_ReplaceFollowsRewrites` | 書き換えられるファイルは、更新時刻か大きさが違えばコピーし直す |
| `TestPrepareSources_SubstitutesOnlyMissingOriginals` | コピーを読ませるのは元が消えたものだけ（元と一緒には読ませない）。保管をオフにしてもコピー済みの分は読ませる |
| `TestPrepareSources_DoesNotArchiveTheArchive` | 取り込み元の指定が保管先を含んでも、保管先をコピーし直さず、`ShouldSkipDir` が保管先をたどらせない |
| `TestPrepareSources_FailedCopyIsRetriedNextTime` | コピーできなかったファイルは理由を報告して構築を続け、次の構築でコピーし直す |
| `TestArchivedSubstitutes_SkipsAndCleansTempFiles` | 書きかけの一時ファイルと SQLite の付随ファイル（`-journal` など）を読ませず、古い一時ファイルは消す |
| `TestArchivePathOf_RoundTrip` | 元の絶対パス（ドライブ・UNC・unix）とコピーのパスを相互に変換できること |
| `TestArchiveSourcesEnabledAndForm` | config の `archive_sources` の読み方（キーが無ければオフ）と設定画面のチェックの読み取り |
| `TestPrepareSources_MergeAlwaysReadsArchivedCopy` | 統合（元から行が消えることのある索引）は毎回呼び、元があってもコピーを読ませ、コピーが元より先に並ぶ |

## source_presence_test.go — 消えたのか、確かめられないのか

差分キャッシュを持つ7本が、行を消す前に呼ぶ `SplitMissing()`（[ADR-0325](../../../../../documents/adr/0325-plugins-keep-rows-of-unreachable-sources.md)）。
間違えると、ドライブを外しただけで記録が一覧から消えるか、消した記録が残り続ける。プラグインのテストで使う抜き差しできるドライブの代わりは `sdktest/drive.go`。

| テスト | 検証内容 |
|-------|---------|
| `TestSplitMissing_DeletedSourcesAreGone` | つながっている場所から消えたファイル・フォルダは「消えた」になる（フォルダ・ワイルドカード・ファイルのどの指定でも） |
| `TestSplitMissing_UnpluggedDriveIsKeptUnlessRemovedFromConfig` | 外れているドライブの中は残す。設定から外した場所は、外れていても消す。つなぐフォルダが空なら残し、中身があれば消えたと分かる |
| `TestSplitMissing_MissingDriveLetterIsKept` | 無いドライブ文字の中のファイルと ZIP のエントリを残す（Windows だけ） |
| `TestSplitMissing_UnreadableFoldersAreKept` | スキャンで読めなかったフォルダの中だけを残し、ほかの場所の削除は続ける。親の一覧を読めなければ残す |
| `TestSplitMissing_ExistingFileOutsideScanIsKept` | 展開した後につながったファイルは残し、スキャンしたのにプラグインが採らなかったファイルは消す |
| `TestSplitMissing_ArchivedCopies` | 保管先のコピーは、元が戻った・読ませたのに採られなかった・コピーが消えたときに消し、読ませられなかったときは残す |
| `TestSourceSetSplitMissing` | 開けた ZIP の中に無いエントリと消えた ZIP は消し、開けない ZIP のエントリは残す |
| `TestSourceFileOf` | `<ZIP>!/<エントリ>` から ZIP のパスを取り出す（名前に `!/` が入っていても） |
| `TestIsMountParentPath` | ドライブをつなぐ決まった場所の表 |
| `TestArchiveReadFailed` | 開いた後に ZIP を読めなくなったことが、エントリから分かる |

## chatview/ — AI チャット系プラグインの本文 HTML

antigravity / chatgpt / claudeai / claudecode / codex / gemini の `GetContentHTML` は、自分のログの形を `chatview.Message` へ変換し、
描画はここが1か所で行う（[ADR-0315](../../../../../documents/adr/0315-chat-plugins-render-through-sdk-chatview.md)）。
ここでの回帰は6本の表示に同時に出る。plugin-html-view.vue との取り決め（テーマ追従・サイズ通知・dblclick はクライアントが足す）も固定している。

| テスト | 検証内容 |
|-------|---------|
| `TestRenderHeadContract` | `<!DOCTYPE html>`・`[data-theme="dark"]`・`gkill_iframe_size`・`gkill_theme`・`ResizeObserver`・`toggle` が入り、`</body></html>` で閉じる。出力中の `gkill_*` キーの集合がちょうど `{gkill_iframe_size, gkill_theme}`（キーを足すとクライアントと cross-boundary-map §9 も要る）。`dblclick` を書かない |
| `TestRenderEscapesEveryField` | 題・チップ・ラベル・本文・前置き・質問・ツール名と要約・サブエージェント・パス・計画・注記・thinking の全欄がエスケープされる |
| `TestRenderChipsSpaceSeparatedDedupedSkipEmpty` | チップは空白1つで区切り、重複を除き、空を飛ばす。1つも無ければ外枠を出さない |
| `TestRenderRoleClassAndSender` | `class="msg human"` / `class="msg assistant"` と `.sender` のラベル |
| `TestRenderTimestampLocalOrEmpty` | `.ts` はローカル時刻 `2006-01-02 15:04`、ゼロなら空 |
| `TestRenderOrderTitleChipsTextContextBodyProcessTimestamp` | 題 → チップ → 本文 → 前置き → Body → `<details class="process">`（見出しに「途中報告 ×n · ツール ×n · thinking ×n · 変更 nファイル」）→ 時刻の順。Process が空なら折りたたみを出さない |
| `TestRenderProcessKinds` | thinking / tools（ツール名空は `(不明)`）/ サブエージェント（中のツール・変更ファイル・入れ子は1行の注記、thinking は出さない）/ 変更ファイル（`patch-add` / `patch-del`）/ 計画 / 注記 / 質問（`❓ {Sender} からの質問`）/ 汎用の折りたたみの markup。要約はこの階層だけを数え、同数は名前順 |
| `TestRenderCodeOnlyInProse` | `RenderText` は本文にだけ掛かり、ツールの要約のバッククォートは文字のまま |
| `TestRenderRespectsSizeCap` | 4MiB（`MaxHTMLBytes`）で打ち切り、断りを出し、HTML は閉じる |
| `TestRenderNotFound` | 「見つかりません」のページも head を共有してテーマに追従する |
| `TestFormatDuration` | 1秒未満は空、`所要 59秒`、`所要 1分0秒`、`所要 3分12秒` |
| `TestSummaryLine` | 数えるものが無ければ空。回数の多い順→名前順、thinking と変更ファイルは後ろ |
| `TestRenderTextCodeFences` | 3つ以上続くバッククォート / `~~~` のフェンス、言語名の `class="lang-…"`（不正な info は class 無し）、長い閉じ、中の短い列は本文、閉じが無ければ末尾まで、先頭空白は3つまで、CRLF、エスケープ、前後の改行を1つずつ取り除く、行の途中の列はフェンスでない、連続するフェンス |
| `TestRenderTextInlineCode` | N 個のバッククォートで開き同じ行の「ちょうど N 個」で閉じる、対が無ければ文字のまま、行をまたがない、前後1つずつの空白を取り除く、エスケープ |
| `TestRenderTextPlainEqualsEscapeString` | バッククォートもチルダも無い文字列では `html.EscapeString` とバイト一致 |

## configview/ — 同梱プラグインの設定画面 HTML

12本の `GetConfigHTML` は、自分の文言と統計を `configview.Page` へ入れ、描画はここが1か所で行う（[ADR-0316](../../../../../documents/adr/0316-plugin-config-screens-render-through-sdk-configview.md)）。
ここでの回帰は12本の設定画面に同時に出る。use-plugin-config-dialog.ts との取り決め（`gkill_theme` の受信・`gkill_plugin_config` の送信・`gkill_plugin_config_result` の受信）も固定している。

| テスト | 検証内容 |
|-------|---------|
| `TestRenderHeadContract` | `<!DOCTYPE html>`・`prefers-color-scheme`・`:root:not([data-theme="light"])`・`:root[data-theme="dark"]`・`gkill_theme` の受信・textarea / button の規則が入り、`</body></html>` で閉じる。`gkill_iframe_size` と `dblclick` を書かない |
| `TestRenderEveryCSSVariableIsDefined` | 参照している `var(--x)` が全部定義され、明暗で定義している変数の集合が一致する（Claude.ai 版の未定義変数の再発防止） |
| `TestRenderPostMessageKeys` | 出力中の postMessage のキーがちょうど `{gkill_theme, gkill_plugin_config, gkill_plugin_config_result}`（キーを足すとクライアントと cross-boundary-map §9 も要る） |
| `TestRenderEscapesEveryField` | 題・補足・状態のバー・進捗・統計・警告・指定・展開結果・節・表・フォームの値とラベル・config.json のパスと記入例の全欄がエスケープされる |
| `TestRenderStatusLoadedOrNot` | 読み込み済みは `.ok` に ✓、未読み込みは `.warn` に太字の見出しと `<ol>` の手順。nil なら出さない |
| `TestRenderProgressStates` | `""` / idle / error は出さない。scanning / ingesting（件数・割合・棒）/ folding / 未知の状態の文言。Done が Total を超えても 100% |
| `TestRenderStatsRows` | 空の値は `—`、`Code` は `<code>`。行が無ければ表を出さない |
| `TestRenderNoticesSkipEmpty` | 欄が全部空の Notice（`MissingPatterns(nil)` / `ErrorNotice(_, "")`）を飛ばし、残りの形 |
| `TestRenderPatternsTagOnlyForGlob` | ワイルドカードを含む指定だけに「パターン」のラベル。指定が無ければ節を出さない |
| `TestRenderExpandedCapsAtDefault` | フォルダは「(再帰的にスキャン)」付き、合計 20 件で「ほか N 件」 |
| `TestRenderSections` | 箇条書き（名前 → パス → 説明の順）/ 表（見出し行・Max で打ち切り・補足）/ 折りたたみ / `Empty` の文 / 0件で `Empty` も無ければ節ごと出さない |
| `TestRenderConfigFileCollapsed` | 折りたたみに共通の案内・編集するファイル・記入例・補足。nil なら出さない |
| `TestRenderOrder` | 題 → 補足 → 状態のバー → 進捗 → 統計 → 警告 → 指定 → 展開結果 → 節 → フォーム → config.json の順 |
| `TestRenderFormFieldsAndSaveScript` | textarea / text / checkbox の markup、`gkill_<Key>` の id、保存スクリプトの var 名（`secondary_data_sources` → `secondaryDataSources`。fitbit の `html_test.go` が見る形）、チェックボックスは `'1'` / `''`、末尾カンマ無し |
| `TestRenderFormNilOrEmptyIsSkipped` | 欄が無ければフォームも保存スクリプトも出さない |
| `TestRenderFormInvalidKeyIsReportedNotDropped` | Key の形式が正しくない欄は画面に警告を出して除外し、正しい欄は残す。出せる欄が無ければ保存ボタンも出さない |
| `TestJSVar` | camelCase と、JS の予約語・スクリプト内の名前（`btn` / `out` / `e` / `r` …）との衝突回避（衝突するとスクリプト全体が構文エラーで動かなくなる） |
| `TestFieldKindZeroIsTextarea` | `FieldKind` のゼロ値は Textarea |
| `TestArchiveSourcesFieldAndRows` | ログの保管のチェック（キーは `archive_sources`、保管先のパスがラベルに入る）と、保管先・コピーの数・コピーから読んでいる数の統計の行 |
| `TestProse` | `code` と **強調** だけを描き、コードの中の `**` は強調にしない。対が無い記号と空の ```` `` ```` は文字のまま |
| `TestProsePlainEqualsEscapeString` | 記号を含まない文字列では `html.EscapeString` とバイト一致 |
| `TestCount` | 3桁区切り（負数も） |
| `TestFormatUnixAndTime` | 0 以下・ゼロ値は `-`、それ以外は `2006-01-02 15:04:05` |
| `TestSampleJSON` | 2スペースの整形、整形できなければ `{}` |
| `TestSourceDirsNote` | 共通の説明文に matched と extra が入り、ワイルドカード `**` が Prose でコードとして描かれる |

## 実行方法

```bash
cd src/server && go test ./gkill/plugin/sdk/...
```

`npm run test_server`（`cd src/server && go test ./...`）にも含まれる。

## 関連ドキュメント

- [../README.md](../README.md) — SDK の使い方
- [../../../../plugins/ABOUT_TEST.md](../../../../plugins/ABOUT_TEST.md) — SDK を使う各プラグインのテスト（独立モジュールのため `npm run test_plugins` で実行。`npm test` にも含まれる）
- [../../../../../documents/reverse/plugin-system.md](../../../../../documents/reverse/plugin-system.md) — プラグインシステム仕様
