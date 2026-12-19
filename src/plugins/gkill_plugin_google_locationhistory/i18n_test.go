package main

import (
	"context"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// TestMain は OS の言語を日本語に固定してから走らせる。
// CI（Linux の LANG=C.UTF-8）では英語になり、デフォルトの言語の出力（config.json の説明など）が変わるため。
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

// trKeyPattern はソースの tr(lang, "KEY" …) からキーを集める。
var trKeyPattern = regexp.MustCompile(`\btr\([^,()]+,\s*"([A-Z0-9_]+)"`)

// コードが使うキー（tr の呼び出しと、形式の表の LabelKey）が訳にあること。無いキーは画面にキーそのものが出る。
func TestUsedKeysExist(t *testing.T) {
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	used := 0
	for _, file := range files {
		name := file.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range trKeyPattern.FindAllStringSubmatch(string(data), -1) {
			used++
			if !catalog.Has(match[1]) {
				t.Errorf("%s: 訳に %s が無い", name, match[1])
			}
		}
	}
	if used == 0 {
		t.Fatal("tr の呼び出しを1つも見つけられていない（検査の正規表現が古い）")
	}
	for _, format := range gpsFormats {
		if !catalog.Has(format.LabelKey) {
			t.Errorf("形式 %s の表示名 %s が訳に無い", format.ID, format.LabelKey)
		}
	}
}

// 設定画面は設定の言語で出し、言語の選択欄を持つ。形式の表示名も訳す。
// 日本語の画面は今までと同じ文言のまま。
func TestRenderConfigHTMLFollowsLanguage(t *testing.T) {
	sourceDir := copyTestData(t, "timeline_edits_small.json", "semantic_2024_JANUARY.json")
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)

	render := func(lang string) string {
		t.Helper()
		config := testConfig(sourceDir)
		config.Language = lang
		if err := c.refresh(pluginDir, config); err != nil {
			t.Fatalf("refresh %s: %v", lang, err)
		}
		return renderConfigHTML(pluginDir, config, c.Stats(pluginDir, config))
	}

	ja := render("ja")
	for _, want := range []string{
		"Google ロケーション履歴 プラグイン", "取り込んだ点", "タイムライン編集 (Timeline Edits.json)",
		"セマンティックロケーション履歴 (YYYY_MONTH.json)（未対応）", "取り込み元の書き出し", `<select id="gkill_language">`,
	} {
		if !strings.Contains(ja, want) {
			t.Errorf("日本語の設定画面に %q が無い", want)
		}
	}

	en := render("en")
	for _, want := range []string{
		"Google Location History plugin", "Imported points", "Timeline edits (Timeline Edits.json)",
		"Semantic Location History (YYYY_MONTH.json) (not supported)", `<select id="gkill_language">`,
	} {
		if !strings.Contains(en, want) {
			t.Errorf("英語の設定画面に %q が無い", want)
		}
	}
	for _, unwanted := range []string{"ロケーション履歴", "取り込んだ点", "タイムライン編集", "未対応", "精度の上限"} {
		if strings.Contains(en, unwanted) {
			t.Errorf("英語の設定画面に日本語 %q が残っている", unwanted)
		}
	}
}

// スキャンの警告の文はスキャンしたときの言語なので、画面の言語と違えば文を出さずパスだけを出す（言語が混ざらない）。
func TestSourceProblemsInAnotherLanguageShowOnlyPath(t *testing.T) {
	problems := []sourceProblemRow{{Kind: "broken_archive", Path: "D:/takeout/broken.zip", Message: "ZIPとして読めませんでした"}}

	same := sourceProblemsNotice("ja", problems, "ja")
	if len(same.Items) != 1 || same.Items[0].Text != "ZIPとして読めませんでした" {
		t.Errorf("同じ言語なら文を出すはず: %+v", same.Items)
	}
	other := sourceProblemsNotice("en", problems, "ja")
	if len(other.Items) != 1 || other.Items[0].Code != "D:/takeout/broken.zip" || other.Items[0].Text != "" {
		t.Errorf("言語が違えばパスだけを出すはず: %+v", other.Items)
	}
	if other.Title != "Problems found while scanning:" {
		t.Errorf("見出しが画面の言語になっていない: %q", other.Title)
	}
}

// 言語を変えても返す点（GPSLog）は変わらない。点には言葉が無いので、キャッシュを作り直さない。
func TestLanguageChangeKeepsGPSLogs(t *testing.T) {
	sourceDir := copyTestData(t, "timeline_edits_small.json", "gps_location_2024-01-15.csv")
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)

	jaConfig := testConfig(sourceDir)
	ja := readGPSLogs(t, c, pluginDir, jaConfig, sdk.GPSLogQuery{})
	enConfig := testConfig(sourceDir)
	enConfig.Language = "en"
	en := readGPSLogs(t, c, pluginDir, enConfig, sdk.GPSLogQuery{})

	if len(ja.GPSLogs) == 0 {
		t.Fatal("点が1つも読めていない")
	}
	if !reflect.DeepEqual(ja, en) {
		t.Errorf("言語で点が変わった: ja=%d点 en=%d点", len(ja.GPSLogs), len(en.GPSLogs))
	}
}

// 設定画面の言語の欄は config.json の language になる。空は「OS に合わせる」で項目を消す。
func TestPostConfigStoresLanguage(t *testing.T) {
	handler := newHandler(t.TempDir())
	cfg, err := handler.PostConfig(context.Background(), map[string]string{sdk.ConfigKeyLanguage: "en"}, sdk.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if cfg[sdk.ConfigKeyLanguage] != "en" {
		t.Errorf("language = %v, want en", cfg[sdk.ConfigKeyLanguage])
	}
	cfg, err = handler.PostConfig(context.Background(), map[string]string{sdk.ConfigKeyLanguage: ""}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := cfg[sdk.ConfigKeyLanguage]; exists {
		t.Errorf("空を選んだのに language が残っている: %v", cfg)
	}
	if got := configOf(t.TempDir(), sdk.Config{sdk.ConfigKeyLanguage: "fr"}); got.Language != "fr" || got.ConfiguredLanguage != "fr" {
		t.Errorf("configOf の言語 = %q / %q, want fr", got.Language, got.ConfiguredLanguage)
	}
}

// デフォルトの config.json の説明は OS の言語で書き、language の書き方も説明する。language キー自体は書かない。
func TestDefaultConfigCommentFollowsOSLanguage(t *testing.T) {
	if comment, _ := defaultConfig()[configKeyComment].(string); !strings.Contains(comment, "language には表示の言語") {
		t.Errorf("日本語の説明に language の説明が無い: %q", comment)
	}
	restore := sdk.SetOSLanguageForTesting("en")
	defer restore()
	cfg := defaultConfig()
	comment, _ := cfg[configKeyComment].(string)
	if !strings.HasPrefix(comment, "Write in source_dirs") || !strings.Contains(comment, "language") {
		t.Errorf("OS が英語なのに説明が英語でない: %q", comment)
	}
	if _, exists := cfg[sdk.ConfigKeyLanguage]; exists {
		t.Error("デフォルトの config.json に language が書かれている（OS に合わせる設定を固定してしまう）")
	}
}
