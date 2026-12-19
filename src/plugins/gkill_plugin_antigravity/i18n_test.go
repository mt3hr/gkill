package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// TestMain は OS の言語を日本語に固定してから走らせる。
// CI（Linux の LANG=C.UTF-8）では英語になり、デフォルトの言語の出力（config.json の説明・言語未指定の構築）が変わるため。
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

// コードが使うキーが訳にあること。無いキーは画面や記録にキーそのものが出る。
func TestUsedKeysExist(t *testing.T) {
	for _, key := range []string{
		"CONFIG_COMMENT", "RECORD_SENDER_HUMAN", "RECORD_PREAMBLE_FOLD",
		"RECORD_NOTICE_SYSTEM", "RECORD_NOTICE_CHECKPOINT", "RECORD_NOTICE_CONVERSATION_HISTORY",
		"RECORD_NOTICE_EPHEMERAL", "RECORD_NOTICE_ERROR", "RECORD_NOTICE_TOOL_ERROR",
	} {
		if !catalog.Has(key) {
			t.Errorf("訳に %s が無い", key)
		}
	}
}

// 注記の見出しはどの言語でも種別ごとに違うこと。注記の重複判定は見出し込みの行で行うので、
// 2つの種別が同じ見出しになると、本文が同じ別種の注記が1件にまとめられてしまう。
func TestNoticeLabelsAreDistinctPerLanguage(t *testing.T) {
	stepTypes := []string{"SYSTEM_MESSAGE", "CHECKPOINT", "CONVERSATION_HISTORY", "EPHEMERAL_MESSAGE", "ERROR_MESSAGE", "GENERIC"}
	for _, lang := range sdk.SupportedLanguages {
		seen := map[string]string{}
		for _, stepType := range stepTypes {
			label := noticeLabelOf(lang, stepType)
			if previous, exist := seen[label]; exist {
				t.Errorf("%s: %s と %s の見出しが同じ %q", lang, previous, stepType, label)
			}
			seen[label] = stepType
		}
	}
}

// 言語を変えると、次の構築で記録（注記の見出し）がその言語で作り直される。Kyou の ID は変わらない
// （ID が変わると、記録に付けたタグやテキストが外れる）。
func TestLanguageChangeRebuildsRecordsWithSameIDs(t *testing.T) {
	c, pluginDir := newTestCache(t)
	dir := stageConversations(t, conversationA, conversationB)

	if err := c.build(pluginDir, pluginConfig{Patterns: []string{dir}, Language: "ja"}); err != nil {
		t.Fatalf("build ja: %v", err)
	}
	ja := kyouBodiesByID(t, c)

	if err := c.build(pluginDir, pluginConfig{Patterns: []string{dir}, Language: "en"}); err != nil {
		t.Fatalf("build en: %v", err)
	}
	en := kyouBodiesByID(t, c)

	if len(ja) == 0 || len(ja) != len(en) {
		t.Fatalf("Kyou の数が違う: ja=%d en=%d", len(ja), len(en))
	}
	for id := range ja {
		if _, ok := en[id]; !ok {
			t.Errorf("言語を変えたら ID %s が消えた", id)
		}
	}
	joinedJa := strings.Join(mapValues(ja), "\n")
	joinedEn := strings.Join(mapValues(en), "\n")
	for _, want := range []string{"システム: ", "エラー: "} {
		if !strings.Contains(joinedJa, want) {
			t.Errorf("日本語の記録に %q が無い", want)
		}
	}
	for _, want := range []string{"System: ", "Error: "} {
		if !strings.Contains(joinedEn, want) {
			t.Errorf("英語にしたのに記録に %q が無い（作り直されていない）", want)
		}
	}
	for _, unwanted := range []string{"システム: ", "エラー: ", "一時メッセージ: "} {
		if strings.Contains(joinedEn, unwanted) {
			t.Errorf("英語にしたのに日本語の見出し %q が残っている", unwanted)
		}
	}
	if got := c.getMeta("language"); got != "en" {
		t.Errorf("cache_meta の language = %q, want en", got)
	}

	// 同じ言語のままなら作り直さない（取り込み済みのファイルを読み直さない）
	zeroIngestedAt(t, c)
	if err := c.build(pluginDir, pluginConfig{Patterns: []string{dir}, Language: "en"}); err != nil {
		t.Fatalf("build en again: %v", err)
	}
	if n := countRows(t, c, `SELECT COUNT(*) FROM file_cache WHERE ingested_unix != 0`); n != 0 {
		t.Errorf("言語が同じなのに %d ファイルを取り込み直した", n)
	}
}

// 英語の本文 HTML では、ラベルと折りたたみの見出しが英語になる。製品名は訳さない。
func TestRenderMessageHTMLInEnglish(t *testing.T) {
	related := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	human := renderMessageHTML("en", message{
		Role: roleHuman, Text: "request", Preamble: []string{"settings notice"},
		RelatedTime: related, UpdateTime: related,
	})
	if !strings.Contains(human, ">You<") {
		t.Errorf("人間側のラベルが英語になっていない: %s", human)
	}
	if !strings.Contains(human, "Settings changes") {
		t.Errorf("前置きの折りたたみの見出しが英語になっていない: %s", human)
	}
	reply := renderMessageHTML("en", message{
		Role: roleAssistant, RelatedTime: related, UpdateTime: related.Add(90 * time.Second),
		Items: []turnItem{{Kind: itemText, Text: "reply"}},
	})
	if !strings.Contains(reply, "Antigravity") {
		t.Error("応答側のラベル（製品名）が無い")
	}
	if japanesePattern.MatchString(human + reply) {
		t.Errorf("英語の本文に日本語が残っている:\n%s\n%s", human, reply)
	}
}

// 英語の設定画面には日本語が1文字も残らない（プラグインの文言の訳し漏れを見つける）。
// config.json の見本は OS の言語で書くので、この間だけ OS の言語も英語にする。
func TestRenderConfigHTMLInEnglishHasNoJapanese(t *testing.T) {
	restore := sdk.SetOSLanguageForTesting("en")
	defer restore()

	for _, stats := range []cacheStats{
		{
			BuildState:     "ingesting",
			BuildTotal:     2,
			BuildDone:      1,
			CacheDBPath:    "/example/cache.db",
			MissingIDFiles: []string{"/example/no-uuid/transcript_full.jsonl"},
			ShadowedCount:  2,
			DroppedLines:   3,
			BuildError:     "sample build error",
		},
		{KyouCount: 4, CacheDBPath: "/example/cache.db"},
	} {
		html := renderConfigHTML("/example/plugin", pluginConfig{Patterns: []string{"/example/brain"}, Language: "en"},
			stats, sdk.ExpandedSource{Missing: []string{"/example/missing"}})
		if !strings.Contains(html, "Antigravity chat log plugin") {
			t.Error("英語の見出しが無い")
		}
		// 言語の選択肢はその言語自身の名前（日本語・中文）で出すので、見る対象から外す
		if match := japanesePattern.FindString(languageOptionPattern.ReplaceAllString(html, "")); match != "" {
			t.Errorf("英語の設定画面に日本語 %q が残っている", match)
		}
	}
}

// japanesePattern はひらがな・カタカナ・漢字。
var japanesePattern = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}]`)

// languageOptionPattern は設定画面の選択欄の選択肢。
var languageOptionPattern = regexp.MustCompile(`<option[^>]*>[^<]*</option>`)

// kyouBodiesByID は Kyou の ID ごとの本文（body_json と search_text）。
func kyouBodiesByID(t *testing.T, c *cache) map[string]string {
	t.Helper()
	rows, err := c.conn().Query(`SELECT kyou_id, body_json || '|' || search_text FROM kyou_cache`)
	if err != nil {
		t.Fatalf("select kyou_cache: %v", err)
	}
	defer func() { _ = rows.Close() }()
	result := map[string]string{}
	for rows.Next() {
		var id, text string
		if err := rows.Scan(&id, &text); err != nil {
			t.Fatalf("scan: %v", err)
		}
		result[id] = text
	}
	return result
}

func mapValues(m map[string]string) []string {
	values := make([]string, 0, len(m))
	for _, v := range m {
		values = append(values, v)
	}
	return values
}
