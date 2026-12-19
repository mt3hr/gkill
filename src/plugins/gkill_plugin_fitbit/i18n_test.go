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

// 訳が7言語そろっていること（キーの集合・空値・差し込み）。
func TestCatalogIsComplete(t *testing.T) {
	if err := sdk.CheckCatalog(localeFiles, "locales"); err != nil {
		t.Fatal(err)
	}
}

// trKeyPattern はソース中の tr(lang, "KEY", ...) の呼び出しのキー（同じ行の最初の大文字の文字列）。
var trKeyPattern = regexp.MustCompile(`\btr\([^"\n]*?"([A-Z][A-Z0-9_]+)"`)

// コードが使うキーが訳にあること。無いキーは画面や記録にキーそのものが出る。
// 指標の表示名（METRIC_<KEY>）と単位（unitXxx）は指標の一覧から、それ以外はソースの tr 呼び出しから集める。
func TestUsedKeysExist(t *testing.T) {
	keys := []string{}
	for _, def := range metricRegistry {
		keys = append(keys, def.titleKey())
		if def.Unit != "" {
			keys = append(keys, def.Unit)
		}
	}
	keys = append(keys, weekdayKeys[:]...)
	sources, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	for _, entry := range sources {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		body, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		for _, m := range trKeyPattern.FindAllStringSubmatch(string(body), -1) {
			keys = append(keys, m[1])
		}
	}
	if len(keys) < len(metricRegistry)+20 {
		t.Fatalf("見つかったキーが少なすぎる（%d 個）。trKeyPattern がソースと合っていない", len(keys))
	}
	for _, key := range keys {
		if !catalog.Has(key) {
			t.Errorf("訳に %s が無い", key)
		}
	}
}

// buildStepsForLanguageTest は歩数1日ぶん（合成値）を取り込んだキャッシュを作る。
func buildStepsForLanguageTest(t *testing.T) (*cache, string, pluginConfig) {
	t.Helper()
	sourceDir := stepsSourceDir(t, stepsCSV(
		[3]string{"2024-03-10T02:00:00Z", "4000", "Pixel Watch 2"},
		[3]string{"2024-03-10T03:00:00Z", "6000", "Pixel Watch 2"},
	))
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	config := testConfig(t, sourceDir)
	if err := c.build(pluginDir, config); err != nil {
		t.Fatalf("build: %v", err)
	}
	return c, pluginDir, config
}

// 言語を変えると記録の値（KC のタイトル・単位）がその言語になり、Kyou の ID とタグは変わらない
// （ID が変わると付けたタグやテキストが外れ、タグが変わると rykv の絞り込みが外れる）。
// 訳は読み出し時に訳すので、言語を変えても取り込み直しは起きない。
func TestLanguageChangeKeepsIDsAndTranslatesValues(t *testing.T) {
	c, pluginDir, config := buildStepsForLanguageTest(t)

	read := func(lang string) map[string]dailyMetric {
		t.Helper()
		config := config
		config.Language = lang
		metrics, err := c.QueryDailyMetrics(pluginDir, config, nil, nil, 0, nil)
		if err != nil {
			t.Fatalf("QueryDailyMetrics(%s): %v", lang, err)
		}
		byID := map[string]dailyMetric{}
		for _, metric := range metrics {
			byID[metric.KyouID] = metric
		}
		return byID
	}
	ja, en := read("ja"), read("en")
	if len(ja) == 0 || len(ja) != len(en) {
		t.Fatalf("記録の数が違う: ja=%d en=%d", len(ja), len(en))
	}
	for id, jaMetric := range ja {
		enMetric, ok := en[id]
		if !ok {
			t.Errorf("言語を変えたら ID %s が消えた", id)
			continue
		}
		jaKyou, enKyou := kyouOf(jaMetric), kyouOf(enMetric)
		if !slices.Equal(jaKyou.Tags, enKyou.Tags) {
			t.Errorf("言語でタグが変わった: ja=%v en=%v", jaKyou.Tags, enKyou.Tags)
		}
		if jaMetric.MetricKey == "steps_daily" {
			if jaKyou.Typed.KC.Title != "歩数(日計)" || jaMetric.Unit != "歩" {
				t.Errorf("日本語のタイトル・単位 = %q %q, want 歩数(日計) 歩（Dnote の集計キーなので変えない）", jaKyou.Typed.KC.Title, jaMetric.Unit)
			}
			if enKyou.Typed.KC.Title != "Steps (daily total)" || enMetric.Unit != "steps" {
				t.Errorf("英語のタイトル・単位 = %q %q", enKyou.Typed.KC.Title, enMetric.Unit)
			}
			if enMetric.NumValue != "10000" || enMetric.NumValue != jaMetric.NumValue {
				t.Errorf("値 = ja %q en %q, want 10000", jaMetric.NumValue, enMetric.NumValue)
			}
		}
	}

	// 言語を変えて構築し直しても、取り込み直し（ファイルの読み直し）は起きない
	config.Language = "en"
	if err := c.build(pluginDir, config); err != nil {
		t.Fatalf("build(en): %v", err)
	}
	if got := c.meta("build_total_files"); got != "0" {
		t.Errorf("言語を変えただけで %s ファイルを取り込み直した", got)
	}
	if again := read("en"); len(again) != len(en) {
		t.Errorf("言語を変えた構築で記録の数が変わった: %d → %d", len(en), len(again))
	}
}

// ワード検索はその言語の表示名で当たる（日本語なら「歩数」、英語なら「Steps」）。指標キーはどの言語でも当たる。
func TestWordSearchMatchesTitleOfLanguage(t *testing.T) {
	c, pluginDir, config := buildStepsForLanguageTest(t)
	count := func(lang string, word string) int {
		t.Helper()
		config := config
		config.Language = lang
		metrics, err := c.QueryDailyMetrics(pluginDir, config, nil, nil, 0, nil)
		if err != nil {
			t.Fatalf("QueryDailyMetrics: %v", err)
		}
		return len(kyousOfMetrics(metrics, sdk.Query{Words: []string{word}}))
	}
	for _, tc := range []struct {
		lang, word string
		want       int
	}{
		{"ja", "歩数", 1},
		{"ja", "Steps (daily", 0},
		{"en", "Steps (daily", 1},
		{"en", "歩数", 0},
		{"de", "Schritte", 1},
		{"en", "steps_daily", 1},
		{"ja", "steps_daily", 1},
	} {
		if got := count(tc.lang, tc.word); got != tc.want {
			t.Errorf("%s で %q = %d件, want %d件", tc.lang, tc.word, got, tc.want)
		}
	}
}

// kanaPattern はひらがな・カタカナ。英語の画面に日本語が残っていないことを見る
// （言語の選択肢の「日本語」は漢字だけなので当たらない）。
var kanaPattern = regexp.MustCompile(`[\x{3040}-\x{30FF}]`)

// 英語にすると、本文・見つからないページ・設定画面に日本語の文言が残らない。
func TestHTMLInEnglishHasNoJapanese(t *testing.T) {
	restore := sdk.SetOSLanguageForTesting("en") // 設定画面の config.json の例（defaultConfig）も OS の言語で書かれる
	t.Cleanup(restore)

	c, pluginDir, config := buildStepsForLanguageTest(t)
	config.Language = "en"
	metrics, err := c.QueryDailyMetrics(pluginDir, config, nil, nil, 0, nil)
	if err != nil || len(metrics) == 0 {
		t.Fatalf("QueryDailyMetrics: %v (%d件)", err, len(metrics))
	}
	metric := metrics[0]
	metric.SourcePaths = "/example/takeout.zip!/steps_2024-03-10.csv"
	body := renderMetricHTML(metric, "en")
	if !strings.Contains(body, "Steps (daily total)") || !strings.Contains(body, "By hour") {
		t.Errorf("英語の本文に英語の文言が無い: %s", body)
	}

	stats := cacheStats{
		BuildState: "ingesting", BuildDoneFiles: 1, BuildTotalFiles: 2,
		Exports:  []exportRow{{ExportID: "a", Dir: "/example/a", Rank: 0}, {ExportID: "b", Dir: "/example/b", Rank: 1}},
		Problems: []sourceProblemRow{{Kind: "broken_archive", Path: "/example/broken.zip", Message: "broken"}},
	}
	configHTML := renderConfigHTML(pluginDir, config, stats)
	for name, html := range map[string]string{
		"本文":        body,
		"見つからないページ": renderNotFoundHTML("en"),
		"設定画面":      configHTML,
	} {
		if m := kanaPattern.FindString(html); m != "" {
			i := strings.Index(html, m)
			t.Errorf("%s に日本語が残っている: …%s…", name, html[max(0, i-60):min(len(html), i+60)])
		}
	}
}

// 設定画面で言語を選んで保存すると config.json の language になり、空を選ぶと項目が消える（OS に合わせる）。
// 入力の誤りの文は、選んだ言語で返る。
func TestPostConfigLanguage(t *testing.T) {
	h := newHandler(t.TempDir())

	cfg, err := h.PostConfig(context.Background(), map[string]string{sdk.ConfigKeyLanguage: "en"}, sdk.Config{})
	if err != nil {
		t.Fatalf("PostConfig: %v", err)
	}
	if got := cfg[sdk.ConfigKeyLanguage]; got != "en" {
		t.Errorf("language = %#v, want en", got)
	}
	cfg, err = h.PostConfig(context.Background(), map[string]string{sdk.ConfigKeyLanguage: ""}, sdk.Config{sdk.ConfigKeyLanguage: "en"})
	if err != nil {
		t.Fatalf("PostConfig: %v", err)
	}
	if _, present := cfg[sdk.ConfigKeyLanguage]; present {
		t.Errorf("空を選んだのに language が残っている: %#v", cfg)
	}

	_, err = h.PostConfig(context.Background(), map[string]string{configKeyTimezone: "Nowhere/Zone", sdk.ConfigKeyLanguage: "en"}, sdk.Config{})
	if err == nil || !strings.Contains(err.Error(), "Cannot load the time zone") {
		t.Errorf("英語を選んだときの誤りの文 = %v", err)
	}
	_, err = h.PostConfig(context.Background(), map[string]string{configKeyMetrics: "unknown_metric"}, sdk.Config{})
	if err == nil || !strings.Contains(err.Error(), "未対応の指標キーです: unknown_metric") {
		t.Errorf("デフォルト（OS=日本語）の誤りの文 = %v", err)
	}
}

// デフォルトの config.json の説明は OS の言語で書き、language の項目は入れない（無ければ OS の言語に合わせる）。
func TestDefaultConfigCommentFollowsOSLanguage(t *testing.T) {
	restore := sdk.SetOSLanguageForTesting("de")
	t.Cleanup(restore)
	cfg := defaultConfig()
	if got := cfg[configKeyComment]; got != tr("de", "CONFIG_COMMENT") {
		t.Errorf("_comment = %v, want ドイツ語の説明", got)
	}
	if _, present := cfg[sdk.ConfigKeyLanguage]; present {
		t.Error("デフォルトの config.json に language が入っている")
	}
}
