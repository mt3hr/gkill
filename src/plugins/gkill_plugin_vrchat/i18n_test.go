package main

import (
	"strings"
	"testing"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// renderConfigHTMLInJapanese は日本語の設定画面を描く（文言を見るテスト用）。
func renderConfigHTMLInJapanese(pluginDir string, stats cacheStats, patterns []string, src sdk.ExpandedSource) string {
	return renderConfigHTML(pluginDir, pluginConfig{Patterns: patterns, Language: "ja"}, stats, src)
}

// 訳が7言語そろっていること（キーの集合・空値・差し込み）。
func TestCatalogIsComplete(t *testing.T) {
	if err := sdk.CheckCatalog(localeFiles, "locales"); err != nil {
		t.Fatal(err)
	}
}

// コードが使うキーが訳にあること。無いキーは画面にキーそのものが出る。
func TestUsedKeysExist(t *testing.T) {
	for _, key := range []string{
		"RECORD_AVATAR_CHANGED", "RECORD_UNKNOWN_WORLD", "RECORD_WORLD_ID", "RECORD_WORLD_INSTANCE",
		"RECORD_PLAYER_TITLE", "RECORD_VIDEO", "RECORD_VIDEO_IN_WORLD", "RECORD_VIDEO_DESCRIPTION",
		"CONFIG_COMMENT",
	} {
		if !catalog.Has(key) {
			t.Errorf("訳に %s が無い", key)
		}
	}
}

// 言語を変えると、次の構築で記録の値がその言語で作り直される。ID は変わらない
// （ID が変わると、記録に付けたタグやテキストが外れる）。
func TestLanguageChangeRebuildsRecordsWithSameIDs(t *testing.T) {
	c, pluginDir := newTestCache(t)
	source := t.TempDir()
	stageLog(t, source, normalFixture(), "")

	if err := c.build(pluginDir, pluginConfig{Patterns: []string{source}, Language: "ja"}); err != nil {
		t.Fatalf("build ja: %v", err)
	}
	ja := recordTitlesByID(t, c)

	if err := c.build(pluginDir, pluginConfig{Patterns: []string{source}, Language: "en"}); err != nil {
		t.Fatalf("build en: %v", err)
	}
	en := recordTitlesByID(t, c)

	if len(ja) == 0 || len(ja) != len(en) {
		t.Fatalf("記録の数が違う: ja=%d en=%d", len(ja), len(en))
	}
	changed := false
	for id, jaText := range ja {
		enText, ok := en[id]
		if !ok {
			t.Errorf("言語を変えたら ID %s が消えた", id)
			continue
		}
		if jaText != enText {
			changed = true
		}
		if strings.Contains(enText, "アバター変更") || strings.Contains(enText, "動画") {
			t.Errorf("英語にしたのに日本語の値が残っている: %q", enText)
		}
	}
	if !changed {
		t.Error("言語を変えても記録の値が変わらない（作り直されていない）")
	}
	if got := c.getMeta("language"); got != "en" {
		t.Errorf("cache_meta の language = %q, want en", got)
	}
}

// recordTitlesByID は記録の ID ごとのタイトル・説明・本文。
func recordTitlesByID(t *testing.T, c *cache) map[string]string {
	t.Helper()
	rows, err := c.conn().Query(`SELECT kyou_id, title || '|' || description || '|' || content FROM record`)
	if err != nil {
		t.Fatalf("select record: %v", err)
	}
	defer rows.Close()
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

// language を記録していない古いキャッシュ（多言語対応より前）は日本語とみなし、日本語のままなら読み直さない。
func TestLegacyCacheIsNotRebuiltForJapanese(t *testing.T) {
	c, pluginDir := newTestCache(t)
	source := t.TempDir()
	stageLog(t, source, normalFixture(), "")
	config := pluginConfig{Patterns: []string{source}, Language: "ja"}
	if err := c.build(pluginDir, config); err != nil {
		t.Fatalf("build: %v", err)
	}
	c.setMeta("language", "") // 古いキャッシュの状態

	if err := c.build(pluginDir, config); err != nil {
		t.Fatalf("build again: %v", err)
	}
	if got := c.getMeta("build_total_files"); got != "0" {
		t.Errorf("日本語のままなのに読み直した: build_total_files = %s", got)
	}
	if got := c.getMeta("language"); got != "ja" {
		t.Errorf("cache_meta の language = %q, want ja", got)
	}

	c.setMeta("language", "")
	config.Language = "en"
	if err := c.build(pluginDir, config); err != nil {
		t.Fatalf("build en: %v", err)
	}
	if got := c.getMeta("build_total_files"); got != "1" {
		t.Errorf("英語にしたのに読み直していない: build_total_files = %s", got)
	}
}
