package main

import (
	"encoding/json"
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

// コードが使うキーが訳にあること。無いキーは画面や記録にキーそのものが出る。
func TestUsedKeysExist(t *testing.T) {
	for _, key := range []string{
		"RECORD_MESSAGE_TOO_LARGE", "RECORD_ABORTED", "RECORD_ABORTED_WITH_REASON", "RECORD_CONTEXT_COMPACTED",
		"RECORD_IMAGE", "RECORD_LIST_SEPARATOR", "RECORD_QUESTION_OPTION", "RECORD_PATCH_FILES",
		"SENDER_YOU", "SENDER_YOU_QUESTION_REPLY", "IDE_CONTEXT", "IDE_CONTEXT_ACTIVE_AND_TABS",
		"IDE_CONTEXT_ACTIVE", "IDE_CONTEXT_TABS", "BROWSER_CONTEXT", "CONFIG_COMMENT", "CONFIG_TITLE",
		"PROGRESS_UNIT_FILES", "PROGRESS_FOLDING_NOTE", "STAT_TARGET_FILES", "STAT_INGESTED_FILES",
		"STAT_THREADS", "STAT_THREADS_VALUE", "STAT_KYOU_COUNT", "STAT_LAST_SCAN", "STAT_CACHE_DB",
		"NOTICE_BUILD_ERROR", "FORM_SOURCE_DIRS_LABEL", "NOTE_MATCHED", "NOTE_SUBAGENT_MODE",
		"NOTICE_DROPPED_TITLE", "NOTICE_DROPPED_TEXT", "NOTICE_UNKNOWN_KINDS_TITLE", "NOTICE_UNKNOWN_KINDS_TEXT",
		"NOTICE_REWRITE_TITLE", "NOTICE_REWRITE_TEXT", "NOTICE_CACHE_OPEN_ERROR", "REWRITE_REASON_SHRUNK",
		"REWRITE_REASON_FEWER_MESSAGES", "REWRITE_REASON_FIRST_MESSAGE_TIME", "STATUS_LOADED", "STATUS_NOT_LOADED",
		"STATUS_NOT_LOADED_HINT_SOURCE", "STATUS_NOT_LOADED_HINT_BACKGROUND",
	} {
		if !catalog.Has(key) {
			t.Errorf("訳に %s が無い", key)
		}
	}
}

// bodiesByID は Kyou の ID ごとの本文（body_json）。
func bodiesByID(t *testing.T, c *cache) map[string]string {
	t.Helper()
	rows, err := c.conn().Query(`SELECT kyou_id, body_json || '|' || search_text FROM kyou_cache`)
	if err != nil {
		t.Fatalf("select kyou_cache: %v", err)
	}
	defer func() { _ = rows.Close() }()
	result := map[string]string{}
	for rows.Next() {
		var id, body string
		if err := rows.Scan(&id, &body); err != nil {
			t.Fatalf("scan: %v", err)
		}
		result[id] = body
	}
	return result
}

// buildIn は言語を指定して構築する。
func buildIn(t *testing.T, c *cache, pluginDir, sourceDir, lang string) {
	t.Helper()
	config := testConfig(sourceDir)
	config.Language = lang
	if err := c.build(pluginDir, config); err != nil {
		t.Fatalf("build %s: %v", lang, err)
	}
}

// 言語を変えると、次の構築で要素（通知・パッチの件数など）と本文・search_text がその言語で作り直される。
// Kyou の ID は変わらない（ID が変わると、記録に付けたタグやテキストが外れる）。
func TestLanguageChangeRebuildsCacheWithSameIDs(t *testing.T) {
	c, pluginDir := newTestCache(t)
	sourceDir := stageSources(t, "parent", "sub", "index")

	buildIn(t, c, pluginDir, sourceDir, "ja")
	ja := bodiesByID(t, c)
	buildIn(t, c, pluginDir, sourceDir, "en")
	en := bodiesByID(t, c)

	if len(ja) == 0 || len(ja) != len(en) {
		t.Fatalf("Kyou の数が違う: ja=%d en=%d", len(ja), len(en))
	}
	for id := range ja {
		if _, ok := en[id]; !ok {
			t.Errorf("言語を変えたら ID %s が消えた", id)
		}
	}
	jaAll := strings.Join(mapValues(ja), "\n")
	enAll := strings.Join(mapValues(en), "\n")
	for _, want := range []string{"コンテキストを圧縮しました", "ファイル: "} {
		if !strings.Contains(jaAll, want) {
			t.Errorf("日本語のキャッシュに %q が無い", want)
		}
		if strings.Contains(enAll, want) {
			t.Errorf("英語にしたのに %q が残っている（作り直されていない）", want)
		}
	}
	for _, want := range []string{"Context compacted", "Files ("} {
		if !strings.Contains(enAll, want) {
			t.Errorf("英語のキャッシュに %q が無い", want)
		}
	}
	if got := c.getMeta("language"); got != "en" {
		t.Errorf("cache_meta の language = %q, want en", got)
	}
}

func mapValues(m map[string]string) []string {
	values := make([]string, 0, len(m))
	for _, v := range m {
		values = append(values, v)
	}
	return values
}

// language を記録していない古いキャッシュは日本語で作られているので、日本語のままなら作り直さない
// （多言語対応のバージョンへ上げただけで既存の利用者のキャッシュを全部読み直させない）。
func TestLegacyCacheIsNotRebuiltForJapanese(t *testing.T) {
	c, pluginDir := newTestCache(t)
	sourceDir := stageSources(t, "parent", "sub", "index")
	buildIn(t, c, pluginDir, sourceDir, "ja")
	if _, err := c.conn().Exec(`DELETE FROM cache_meta WHERE key = 'language'`); err != nil {
		t.Fatalf("delete language: %v", err)
	}

	buildIn(t, c, pluginDir, sourceDir, "ja")
	if got := c.getMeta("build_total_files"); got != "0" {
		t.Errorf("日本語のままなのにファイルを読み直した: build_total_files = %q", got)
	}
	if got := c.getMeta("language"); got != "ja" {
		t.Errorf("cache_meta の language = %q, want ja", got)
	}

	buildIn(t, c, pluginDir, sourceDir, "en")
	if got := c.getMeta("build_total_files"); got == "0" || got == "" {
		t.Errorf("言語を変えたのにファイルを読み直していない: build_total_files = %q", got)
	}
}

// 解析で埋め込む区切り・記号は言語に従い、日本語は今までの文字のまま。
func TestParsedMarkersFollowLanguage(t *testing.T) {
	answers := json.RawMessage(`["A","B"]`)
	if got := answerTextOf(answers, "ja"); got != "A、B" {
		t.Errorf("日本語の複数回答 = %q", got)
	}
	if got := answerTextOf(answers, "en"); got != "A, B" {
		t.Errorf("英語の複数回答 = %q", got)
	}

	question := `{"questions":[{"question":"Q","options":[{"label":"X"}]}]}`
	if got := formatQuestions(question, "ja"); got != "Q\n・X" {
		t.Errorf("日本語の選択肢 = %q", got)
	}
	if got := formatQuestions(question, "en"); got != "Q\n• X" {
		t.Errorf("英語の選択肢 = %q", got)
	}
}

// 本文 HTML の人間側のラベルと前置きの見出しは、読み出し時に表示の言語で出す。
func TestRenderMessageHTMLFollowsLanguage(t *testing.T) {
	human := message{Role: roleHuman, Text: "hello", QuestionReply: true, IDEContext: &ideContext{ActiveFile: "main.go"}}
	ja := renderMessageHTML(human, "ja")
	en := renderMessageHTML(human, "en")
	for _, want := range []string{"あなた（質問への回答）", "IDEのコンテキスト (Active: main.go)"} {
		if !strings.Contains(ja, want) {
			t.Errorf("日本語の本文に %q が無い", want)
		}
	}
	for _, want := range []string{"You (answering a question)", "IDE context (Active: main.go)"} {
		if !strings.Contains(en, want) {
			t.Errorf("英語の本文に %q が無い", want)
		}
	}
	if strings.Contains(en, "あなた") {
		t.Error("英語の本文に日本語の送り手が残っている")
	}
}
