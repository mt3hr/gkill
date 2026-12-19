package main

import (
	"os"
	"path/filepath"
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
		"RECORD_QUESTION_ANSWERS", "SENDER_YOU", "SUBAGENT_LABEL", "CONFIG_COMMENT",
		"CONFIG_TITLE", "PROGRESS_UNIT_SESSIONS", "STAT_TARGET_FILES", "STAT_KYOU_COUNT", "STAT_LAST_SCAN",
		"STAT_CACHE_DB", "NOTICE_SCAN_ERROR", "FORM_SOURCE_DIRS_LABEL", "NOTE_MATCHED", "NOTE_DEFAULT_DIR",
		"STATUS_LOADED", "STATUS_NOT_LOADED", "STATUS_NOT_LOADED_HINT_SOURCE", "STATUS_NOT_LOADED_HINT_BACKGROUND",
	} {
		if !catalog.Has(key) {
			t.Errorf("訳に %s が無い", key)
		}
	}
}

// stageDesktopSession は AskUserQuestion の回答を含むデスクトップ形式のセッションを一時ディレクトリへ置く。
func stageDesktopSession(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	data, err := os.ReadFile(desktopFixture)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, filepath.Base(desktopFixture)), data, 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return dir
}

// searchTextsByID は発言の ID ごとの search_text。
func searchTextsByID(t *testing.T, c *pluginCache) map[string]string {
	t.Helper()
	rows, err := c.conn().Query(`SELECT message_id, search_text FROM message_cache`)
	if err != nil {
		t.Fatalf("select message_cache: %v", err)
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

// 言語を変えると、次の構築で注記（AskUserQuestion への回答の見出し）と search_text がその言語で作り直される。
// Kyou の ID は変わらない（ID が変わると、記録に付けたタグやテキストが外れる）。
func TestLanguageChangeRebuildsCacheWithSameIDs(t *testing.T) {
	c, pluginDir := newTestCache(t)
	sourceDir := stageDesktopSession(t)

	if err := c.build(pluginDir, testSource(sourceDir), "ja"); err != nil {
		t.Fatalf("build ja: %v", err)
	}
	ja := searchTextsByID(t, c)

	if err := c.build(pluginDir, testSource(sourceDir), "en"); err != nil {
		t.Fatalf("build en: %v", err)
	}
	en := searchTextsByID(t, c)

	if len(ja) == 0 || len(ja) != len(en) {
		t.Fatalf("発言の数が違う: ja=%d en=%d", len(ja), len(en))
	}
	for id := range ja {
		if _, ok := en[id]; !ok {
			t.Errorf("言語を変えたら ID %s が消えた", id)
		}
	}
	if !strings.Contains(ja["E1"], "あなたの回答: ") {
		t.Errorf("日本語の search_text に回答の注記が無い: %q", ja["E1"])
	}
	if !strings.Contains(en["E1"], "Your answers: ") || strings.Contains(en["E1"], "あなたの回答") {
		t.Errorf("英語にしたのに回答の注記が作り直されていない: %q", en["E1"])
	}
	if got := c.getMeta("language"); got != "en" {
		t.Errorf("cache_meta の language = %q, want en", got)
	}

	// 本文 HTML の注記もキャッシュから英語で出る
	m, err := c.GetMessage(pluginDir, "E1")
	if err != nil {
		t.Fatalf("GetMessage: %v", err)
	}
	if html := renderMessageHTML(m, "en"); !strings.Contains(html, "Your answers: ") {
		t.Errorf("本文 HTML に英語の注記が無い")
	}
}

// language を記録していない古いキャッシュは日本語で作られているので、日本語のままなら作り直さない
// （多言語対応のバージョンへ上げただけで既存の利用者のキャッシュを全部作り直させない）。
func TestLegacyCacheIsNotRebuiltForJapanese(t *testing.T) {
	c, pluginDir := newTestCache(t)
	sourceDir := stageDesktopSession(t)
	if err := c.build(pluginDir, testSource(sourceDir), "ja"); err != nil {
		t.Fatalf("build ja: %v", err)
	}
	if _, err := c.conn().Exec(`DELETE FROM cache_meta WHERE key = 'language'`); err != nil {
		t.Fatalf("delete language: %v", err)
	}

	ingested := 0
	ingestSessionHook = func(string) error { ingested++; return nil }
	t.Cleanup(func() { ingestSessionHook = nil })

	if err := c.build(pluginDir, testSource(sourceDir), "ja"); err != nil {
		t.Fatalf("rebuild ja: %v", err)
	}
	if ingested != 0 {
		t.Errorf("日本語のままなのにセッションを %d 件読み直した", ingested)
	}
	if got := c.getMeta("language"); got != "ja" {
		t.Errorf("cache_meta の language = %q, want ja", got)
	}

	if err := c.build(pluginDir, testSource(sourceDir), "en"); err != nil {
		t.Fatalf("build en: %v", err)
	}
	if ingested == 0 {
		t.Error("言語を変えたのにセッションを読み直していない")
	}
}

// 本文 HTML の人間側のラベルとサブエージェントの見出しは、読み出し時に表示の言語で出す。
func TestRenderMessageHTMLFollowsLanguage(t *testing.T) {
	messages := loadFixtureMessages(t)
	human := messages[1]
	if human.Role != roleHuman {
		t.Fatalf("messages[1] は人間の発言のはず: %s", human.Role)
	}
	ja := renderMessageHTML(human, "ja")
	en := renderMessageHTML(human, "en")
	if !strings.Contains(ja, "あなた") {
		t.Error("日本語の本文に「あなた」が無い")
	}
	if strings.Contains(en, "あなた") || !strings.Contains(en, "You") {
		t.Error("英語の本文の送り手が英語になっていない")
	}

	agent := toSubAgent(&subAgent{AgentType: "Explore", Description: "調べもの"}, "ja")
	if agent.Label != "Explore「調べもの」" {
		t.Errorf("日本語のサブエージェントの見出し = %q", agent.Label)
	}
	if got := toSubAgent(&subAgent{AgentType: "Explore", Description: "lookup"}, "en").Label; got != "Explore “lookup”" {
		t.Errorf("英語のサブエージェントの見出し = %q", got)
	}
}
