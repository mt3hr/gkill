package main

import (
	"context"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// TestMain は OS の言語を日本語に固定してから走らせる
// （CI の LANG=C.UTF-8 では英語になり、デフォルトの言語の出力が変わるため）。
func TestMain(m *testing.M) {
	sdk.SetOSLanguageForTesting("ja")
	os.Exit(m.Run())
}

// 訳が7言語そろっていること（キーの集合・空値・差し込み）。
func TestCatalogIsComplete(t *testing.T) {
	if err := sdk.CheckCatalog(localeFiles, "locales"); err != nil {
		t.Fatal(err)
	}
}

// コードが使うキーが訳にあること。無いキーは画面や記録の名前にキーそのものが出る。
func TestUsedKeysExist(t *testing.T) {
	keys := []string{
		"TITLE_FORMAT", "SESSION_SLEEP", "SEARCH_LABEL_EXERCISE", "EXERCISE_UNKNOWN",
		"HOW_MEASUREMENT", "HOW_SESSION", "KIND_DAILY", "KIND_MEASUREMENT", "KIND_SESSION",
		"HC_ZIP_NAME", "CONFIG_COMMENT", "CONFIG_TITLE", "CONFIG_INTRO", "PROGRESS_UNIT_EXPORTS", "PROGRESS_NOTE",
		"STAT_EXPORTS", "STAT_DAYS", "STAT_RECORDS", "STAT_KC", "STAT_TIMEIS", "STAT_LAST_SCAN", "STAT_CACHE_DB",
		"NOTICE_BUILD_ERROR", "NOTICE_SOURCE_PROBLEMS", "NOTICE_SNAPSHOT_ERRORS_TITLE", "NOTICE_SNAPSHOT_ERRORS_TEXT",
		"NOTICE_NOTES_TITLE", "NOTICE_NOTES_TEXT", "NOTE_MISSING_COLUMNS", "ERROR_NOT_SQLITE",
		"SECTION_SNAPSHOTS_TITLE", "SECTION_SNAPSHOTS_EMPTY", "SECTION_SNAPSHOTS_NOTE",
		"HEADER_RANK", "HEADER_EXPORTED_AT", "HEADER_STATE", "HEADER_DAYS", "RANK_LATEST", "RANK_NTH", "PATH_WITH_DUPLICATES",
		"STATE_PENDING", "STATE_ERROR", "STATE_INGESTED_PRUNED", "STATE_INGESTED",
		"SECTION_TITLES_TITLE", "SECTION_TITLES_NOTE", "HEADER_NAME", "HEADER_KIND", "HEADER_HOW", "FORM_SOURCE_DIRS_LABEL",
	}
	for _, def := range seriesRegistry {
		keys = append(keys, def.NameKey, def.HowKey)
	}
	for _, def := range measureRegistry {
		keys = append(keys, def.NameKey)
	}
	for _, key := range keys {
		if !catalog.Has(key) {
			t.Errorf("訳に %s が無い", key)
		}
	}
	// 運動の種類は platform の ExerciseSessionType の 0〜61 が全部訳にある
	if knownExerciseTypes != 62 {
		t.Errorf("運動の種類の訳 = %d 個, want 62（EXERCISE_0 から途切れずに）", knownExerciseTypes)
	}
}

// 日本語の名前は前のバージョンから1文字も変わっていないこと。
// KC の名前は推移グラフ（Dnote）の集計のキーで、利用者の設定がこの名前で絞っている。変わると集計がエラーを出さずに0になる。
// さらにキャッシュに入った名前を訳すキーでもあるので、変わると既存のキャッシュの記録が訳されなくなる。
func TestJapaneseNamesUnchanged(t *testing.T) {
	wantSeries := map[string]string{
		seriesSteps:             "歩数(ヘルスコネクト)",
		seriesDistance:          "距離[km](ヘルスコネクト)",
		seriesTotalCalories:     "総消費カロリー[kcal](ヘルスコネクト)",
		seriesActiveCalories:    "活動消費カロリー[kcal](ヘルスコネクト)",
		seriesFloors:            "上った階数(ヘルスコネクト)",
		seriesElevation:         "獲得標高[m](ヘルスコネクト)",
		seriesHeartRateAvg:      "心拍数の平均[bpm](ヘルスコネクト)",
		seriesHeartRateMin:      "心拍数の最小[bpm](ヘルスコネクト)",
		seriesHeartRateMax:      "心拍数の最大[bpm](ヘルスコネクト)",
		seriesRestingHeartRate:  "安静時心拍数[bpm](ヘルスコネクト)",
		seriesHRV:               "心拍変動RMSSD[ms](ヘルスコネクト)",
		seriesSleepMinutes:      "睡眠時間[分](ヘルスコネクト)",
		seriesSleepDeep:         "深い睡眠[分](ヘルスコネクト)",
		seriesSleepLight:        "浅い睡眠[分](ヘルスコネクト)",
		seriesSleepREM:          "レム睡眠[分](ヘルスコネクト)",
		seriesSleepAwake:        "睡眠中の覚醒[分](ヘルスコネクト)",
		seriesExerciseMinutes:   "運動時間[分](ヘルスコネクト)",
		seriesSkinTemperature:   "皮膚温の変化[℃](ヘルスコネクト)",
		seriesIntensityModerate: "中強度の活動時間[分](ヘルスコネクト)",
		seriesIntensityVigorous: "高強度の活動時間[分](ヘルスコネクト)",
	}
	if len(wantSeries) != len(seriesRegistry) {
		t.Errorf("系列の数 = %d, want %d", len(seriesRegistry), len(wantSeries))
	}
	for _, def := range seriesRegistry {
		if def.Title != wantSeries[def.Key] || def.titleIn("ja") != wantSeries[def.Key] {
			t.Errorf("%s の名前 = %q, want %q", def.Key, def.Title, wantSeries[def.Key])
		}
	}
	wantMeasures := map[string]string{
		measureWeight.Key:    "体重[kg](ヘルスコネクト)",
		measureBodyFat.Key:   "体脂肪率[%](ヘルスコネクト)",
		measureSystolic.Key:  "最高血圧[mmHg](ヘルスコネクト)",
		measureDiastolic.Key: "最低血圧[mmHg](ヘルスコネクト)",
	}
	for _, def := range measureRegistry {
		if def.Title != wantMeasures[def.Key] {
			t.Errorf("%s の名前 = %q, want %q", def.Key, def.Title, wantMeasures[def.Key])
		}
	}
	if sleepTimeIsTitle != "睡眠(ヘルスコネクト)" || titleSuffix != "(ヘルスコネクト)" {
		t.Errorf("睡眠 = %q, サフィックス = %q", sleepTimeIsTitle, titleSuffix)
	}
	wantExercises := []string{
		"運動", "バドミントン", "野球", "バスケットボール", "サイクリング", "室内サイクリング", "ブートキャンプ", "ボクシング",
		"自重トレーニング", "クリケット", "ダンス", "エクササイズクラス", "フェンシング", "アメリカンフットボール",
		"オーストラリアンフットボール", "フリスビー", "ゴルフ", "呼吸法", "体操", "ハンドボール", "HIIT", "ハイキング",
		"アイスホッケー", "アイススケート", "格闘技", "パドリング", "パラグライダー", "ピラティス", "ラケットボール",
		"ロッククライミング", "ローラーホッケー", "ボート", "ラグビー", "ランニング", "トレッドミル", "セーリング",
		"スキューバダイビング", "スケート", "スキー", "スノーボード", "スノーシュー", "サッカー", "ソフトボール", "スカッシュ",
		"階段昇降", "筋力トレーニング", "ストレッチ", "サーフィン", "水泳(屋外)", "水泳(プール)", "卓球", "テニス",
		"バレーボール", "ウォーキング", "水球", "ウェイトリフティング", "車いす", "ヨガ", "その他の運動", "ステアクライマー",
		"エリプティカル", "ローイングマシン",
	}
	for exerciseType, name := range wantExercises {
		if got := exerciseTimeIsTitle(exerciseType); got != name+"(ヘルスコネクト)" {
			t.Errorf("運動 %d = %q, want %q", exerciseType, got, name+"(ヘルスコネクト)")
		}
	}
	if got := exerciseTimeIsTitle(999); got != "運動(種類999)(ヘルスコネクト)" {
		t.Errorf("未対応の種類 = %q", got)
	}
	// 語の検索の見出し（キャッシュの search_text に入る）
	if sleepSearchLabel("ja") != "睡眠" || exerciseSearchLabel("ja", 53) != "運動 ウォーキング" {
		t.Errorf("見出し = %q / %q", sleepSearchLabel("ja"), exerciseSearchLabel("ja", 53))
	}
}

// allTitlesIn は lang での記録の名前を全部（運動は既知の種類全部と、未対応の種類1つ）。
func allTitlesIn(lang string) []string {
	titles := []string{}
	for _, def := range seriesRegistry {
		titles = append(titles, def.titleIn(lang))
	}
	for _, def := range measureRegistry {
		titles = append(titles, def.titleIn(lang))
	}
	titles = append(titles, sleepTitleIn(lang))
	for exerciseType := range knownExerciseTypes {
		titles = append(titles, exerciseTitleIn(lang, exerciseType))
	}
	return append(titles, exerciseTitleIn(lang, 999))
}

// どの言語でも、記録の名前は「(ヘルスコネクト)」にあたるサフィックスで終わり（Fitbit プラグインの同じ指標と混ざらない）、
// 言語の中で重ならない（推移グラフで別の指標が1本の線にまとまらない）。
func TestTitlesInEveryLanguageKeepSuffixAndAreUnique(t *testing.T) {
	for _, lang := range sdk.SupportedLanguages {
		suffix := titleSuffixOf(lang)
		if !strings.Contains(suffix, "Health Connect") && !strings.Contains(suffix, "헬스 커넥트") && !strings.Contains(suffix, "ヘルスコネクト") {
			t.Errorf("%s: サフィックス %q にヘルスコネクトの名前が無い", lang, suffix)
		}
		seen := map[string]bool{}
		for _, title := range allTitlesIn(lang) {
			if !strings.HasSuffix(title, suffix) || title == suffix {
				t.Errorf("%s: %q が %q で終わらない", lang, title, suffix)
			}
			if seen[title] {
				t.Errorf("%s: %q が重複している", lang, title)
			}
			seen[title] = true
		}
	}
}

// キャッシュに入った日本語の名前は、どの言語の名前にも訳せる（未対応の運動の種類も番号を読み取って訳す）。
func TestLocalizedTitleFromCanonical(t *testing.T) {
	for _, lang := range sdk.SupportedLanguages {
		canonical := allTitlesIn("ja")
		want := allTitlesIn(lang)
		for i, title := range canonical {
			if got := localizedTitle(lang, title); got != want[i] {
				t.Errorf("%s: %q → %q, want %q", lang, title, got, want[i])
			}
		}
	}
	if got := localizedTitle("en", exerciseTimeIsTitle(53)); got != "Walking (Health Connect)" {
		t.Errorf("ウォーキング(en) = %q", got)
	}
	if got := localizedTitle("en", exerciseTimeIsTitle(999)); got != "Exercise (type 999) (Health Connect)" {
		t.Errorf("未対応の種類(en) = %q", got)
	}
	// 未対応の名前はそのまま
	if got := localizedTitle("en", "unknown title"); got != "unknown title" {
		t.Errorf("未対応の名前 = %q", got)
	}
}

// languageTestCache は歩数・睡眠・運動（ウォーキング）・体重・血圧を取り込んだキャッシュを作り、globalCache を差し替える。
func languageTestCache(t *testing.T) (string, *cache) {
	t.Helper()
	f := newHCFixture(t)
	lm := millisAt(t, "2024-01-01 00:00")
	f.interval("steps_record_table", "count", "s1", "2024-01-01 10:00", "2024-01-01 11:00", offsetJST, 10000, appPhone, 1)
	f.interval("sleep_session_record_table", "", "z1", "2024-01-01 23:00", "2024-01-02 07:00", offsetJST, nil, appWatch, 1)
	walk := f.interval("exercise_session_record_table", "", "x1", "2024-01-02 18:00", "2024-01-02 18:30", offsetJST, nil, appWatch, 1)
	f.exec(`UPDATE exercise_session_record_table SET exercise_type = 53, notes = 'MemoText' WHERE row_id = ?`, walk)
	f.instant("weight_record_table", "w1", "2024-01-01 07:00", offsetJST, appScale, lm, "weight", 60000.0)
	f.instant("blood_pressure_record_table", "p1", "2024-01-01 07:10", offsetJST, appScale, lm, "systolic, diastolic", 120.0, 80.0)
	root := t.TempDir()
	writeExport(t, root, "HealthConnect_TestPhone_20240101", f.bytes(), testExportTime)
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	if err := buildFrom(t, c, pluginDir, root, false); err != nil {
		t.Fatalf("build: %v", err)
	}
	original := globalCache
	globalCache = c
	t.Cleanup(func() { globalCache = original })
	return pluginDir, c
}

// kyousIn はキャッシュの全行を lang の Kyou にする（ID → Kyou）。
func kyousIn(t *testing.T, pluginDir string, lang string, q sdk.Query) map[string]sdk.Kyou {
	t.Helper()
	rows, err := globalCache.QueryKyous(pluginDir, kyouQuery{hasWordFilter: q.Matcher().HasWords()})
	if err != nil {
		t.Fatalf("QueryKyous: %v", err)
	}
	result := map[string]sdk.Kyou{}
	for _, kyou := range kyousOfRows(lang, rows, q) {
		result[kyou.ID] = kyou
	}
	return result
}

// titleOfKyou は KC / TimeIs の名前。
func titleOfKyou(kyou sdk.Kyou) string {
	switch {
	case kyou.Typed != nil && kyou.Typed.KC != nil:
		return kyou.Typed.KC.Title
	case kyou.Typed != nil && kyou.Typed.TimeIs != nil:
		return kyou.Typed.TimeIs.Title
	}
	return ""
}

var japaneseKana = regexp.MustCompile(`\p{Hiragana}|\p{Katakana}`)

// 言語を en にすると記録の名前（KC / TimeIs のタイトル）が英語になり、Kyou の ID・タグ・値は変わらない
// （ID が変わると、記録に付けたタグやテキストが外れる。タグは訳さない）。キャッシュは作り直さない。
func TestLanguageChangeTranslatesTitlesWithSameIDs(t *testing.T) {
	pluginDir, _ := languageTestCache(t)
	ja := kyousIn(t, pluginDir, "ja", sdk.Query{})
	en := kyousIn(t, pluginDir, "en", sdk.Query{})
	if len(ja) == 0 || len(ja) != len(en) {
		t.Fatalf("記録の数が違う: ja=%d en=%d", len(ja), len(en))
	}
	for id, jaKyou := range ja {
		enKyou, ok := en[id]
		if !ok {
			t.Errorf("言語を変えたら ID %s が消えた", id)
			continue
		}
		jaTitle, enTitle := titleOfKyou(jaKyou), titleOfKyou(enKyou)
		if !strings.HasSuffix(jaTitle, "(ヘルスコネクト)") {
			t.Errorf("日本語の名前 = %q", jaTitle)
		}
		if !strings.HasSuffix(enTitle, " (Health Connect)") || japaneseKana.MatchString(enTitle) {
			t.Errorf("英語にしたのに名前が英語でない: %q", enTitle)
		}
		if !slices.Equal(jaKyou.Tags, enKyou.Tags) {
			t.Errorf("タグが言語で変わった: %v → %v", jaKyou.Tags, enKyou.Tags)
		}
		if jaKyou.Typed.KC != nil && jaKyou.Typed.KC.NumValue != enKyou.Typed.KC.NumValue {
			t.Errorf("値が言語で変わった: %v → %v", jaKyou.Typed.KC.NumValue, enKyou.Typed.KC.NumValue)
		}
	}
	for id, want := range map[string]string{
		dailyKyouIDOf(seriesSteps, "2024-01-01"):           "Steps (Health Connect)",
		sessionKyouIDOf(itemSleep, hexOf("z1")):            "Sleep (Health Connect)",
		sessionKyouIDOf(itemExercise, hexOf("x1")):         "Walking (Health Connect)",
		measureKyouIDOf(measureWeight, hexOf("w1")):        "Weight [kg] (Health Connect)",
		measureKyouIDOf(measureDiastolic, hexOf("p1")):     "Diastolic blood pressure [mmHg] (Health Connect)",
		dailyKyouIDOf(seriesSleepMinutes, "2024-01-02"):    "Sleep time [min] (Health Connect)",
		dailyKyouIDOf(seriesExerciseMinutes, "2024-01-02"): "Exercise time [min] (Health Connect)",
	} {
		if got := titleOfKyou(en[id]); got != want {
			t.Errorf("%s = %q, want %q", id, got, want)
		}
	}
	// タグは日本語の名前から作ったまま（Fitbit のタグとそろえるキーなので訳さない）
	if tags := en[sessionKyouIDOf(itemExercise, hexOf("x1"))].Tags; !slices.Equal(tags, []string{tagHealthConnect, "ウォーキング"}) {
		t.Errorf("運動のタグ = %v", tags)
	}
}

// 語の検索は表示の言語の名前で一致を判定する。日本語のときは今までどおり日本語の名前で引ける。
func TestWordSearchUsesLocalizedNames(t *testing.T) {
	pluginDir, _ := languageTestCache(t)
	steps := dailyKyouIDOf(seriesSteps, "2024-01-01")
	walk := sessionKyouIDOf(itemExercise, hexOf("x1"))
	sleep := sessionKyouIDOf(itemSleep, hexOf("z1"))

	if got := kyousIn(t, pluginDir, "en", sdk.Query{Words: []string{"Steps"}}); len(got) != 1 || got[steps].ID == "" {
		t.Errorf("en で「Steps」= %v", got)
	}
	if got := kyousIn(t, pluginDir, "en", sdk.Query{Words: []string{"歩数"}}); len(got) != 0 {
		t.Errorf("en で日本語の名前「歩数」が引けてしまう: %v", got)
	}
	if got := kyousIn(t, pluginDir, "ja", sdk.Query{Words: []string{"歩数"}}); len(got) != 1 || got[steps].ID == "" {
		t.Errorf("ja で「歩数」= %v", got)
	}
	// 運動は見出し（「Exercise Walking」）と自由入力のメモでも引ける
	if got := kyousIn(t, pluginDir, "en", sdk.Query{Words: []string{"Walking", "MemoText"}, WordsAnd: true}); len(got) != 1 || got[walk].ID == "" {
		t.Errorf("en で「Walking MemoText」= %v", got)
	}
	if got := kyousIn(t, pluginDir, "en", sdk.Query{Words: []string{"運動"}}); len(got) != 0 {
		t.Errorf("en で日本語の見出し「運動」が引けてしまう: %v", got)
	}
	// 睡眠の TimeIs は en の名前で引け、睡眠時間の KC（Sleep time）も一緒に出る
	if got := kyousIn(t, pluginDir, "en", sdk.Query{Words: []string{"Sleep"}}); got[sleep].ID == "" {
		t.Errorf("en で「Sleep」に睡眠の TimeIs が無い: %v", got)
	}
}

// 設定画面は設定の言語で出る。記録の名前の一覧もその言語の名前になり、フォームに言語の選択欄が付く。
func TestRenderConfigHTMLInEnglish(t *testing.T) {
	pluginDir, c := languageTestCache(t)
	config := pluginConfig{Patterns: []string{"~/Kyou/HealthConnect_*"}, Language: "en"}
	html := renderConfigHTML(pluginDir, config, c.Stats(pluginDir))
	for _, want := range []string{"Health Connect plugin", "Steps (Health Connect)", "Walking (Health Connect)", "Health Connect.zip", `id="gkill_language"`} {
		if !strings.Contains(html, want) {
			t.Errorf("英語の設定画面に %q が無い", want)
		}
	}
	// テストの書き出しの ZIP の名前（取り込み元のパス。画面の文言ではない）は除いて見る
	html = strings.ReplaceAll(html, "ヘルスコネクト.zip", "export.zip")
	if match := japaneseKana.FindString(html); match != "" {
		i := strings.Index(html, match)
		t.Errorf("英語の設定画面に日本語が残っている: %q", html[max(0, i-200):min(len(html), i+100)])
	}
}

// 書き出しの注記は列の一覧で保存し、表示の言語で出す。前のバージョンが日本語の文で保存した注記も訳せる。
// 読めなかった書き出しの errNotSQLite も表示の言語で出す。
func TestNotesAndErrorsAreLocalized(t *testing.T) {
	if got := localizedNote("ja", "floors_climbed_record_table.floors"); got != "列がありません: floors_climbed_record_table.floors" {
		t.Errorf("注記(ja) = %q", got)
	}
	if got := localizedNote("en", "列がありません: floors_climbed_record_table.floors"); got != "Missing columns: floors_climbed_record_table.floors" {
		t.Errorf("前のバージョンの注記(en) = %q", got)
	}
	if got := localizedSnapshotError("ja", errNotSQLite.Error()); got != "health_connect_export.db が SQLite のファイルではありません" {
		t.Errorf("エラー(ja) = %q", got)
	}
	if got := localizedSnapshotError("en", "error at x: "+errNotSQLite.Error()); got != "error at x: health_connect_export.db is not an SQLite file" {
		t.Errorf("エラー(en) = %q", got)
	}
}

// PostConfig は言語の欄を config.json の language にする。空は「OS に合わせる」で項目を消す。
func TestPostConfigSavesLanguage(t *testing.T) {
	t.Cleanup(func() { retryErrorsRequested.Store(false) })
	handler := newHandler(t.TempDir())
	cfg, err := handler.PostConfig(context.Background(), map[string]string{sdk.ConfigKeyLanguage: "en"}, sdk.Config{})
	if err != nil {
		t.Fatalf("PostConfig: %v", err)
	}
	if cfg[sdk.ConfigKeyLanguage] != "en" {
		t.Errorf("language = %#v, want en", cfg[sdk.ConfigKeyLanguage])
	}
	cfg, err = handler.PostConfig(context.Background(), map[string]string{sdk.ConfigKeyLanguage: ""}, sdk.Config{sdk.ConfigKeyLanguage: "en"})
	if err != nil {
		t.Fatalf("PostConfig: %v", err)
	}
	if _, ok := cfg[sdk.ConfigKeyLanguage]; ok {
		t.Errorf("空にしたのに language が残っている: %#v", cfg)
	}
}

// デフォルトの config.json の説明は OS の言語で書き、language の項目は書かない。
func TestDefaultConfigLanguage(t *testing.T) {
	cfg := defaultConfig()
	if _, ok := cfg[sdk.ConfigKeyLanguage]; ok {
		t.Errorf("デフォルトの config.json に language がある: %#v", cfg)
	}
	if comment, _ := cfg[configKeyComment].(string); !strings.Contains(comment, "language には表示の言語") {
		t.Errorf("説明に language の説明が無い: %q", comment)
	}
	if comment, _ := defaultConfigIn("en")[configKeyComment].(string); japaneseKana.MatchString(comment) || !strings.Contains(comment, "language") {
		t.Errorf("英語の説明 = %q", comment)
	}
}
