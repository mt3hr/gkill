package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// TestMain は OS の言語を日本語に固定してから走らせる。
// CI（Linux の LANG=C.UTF-8）では英語になり、デフォルトの言語の出力（config.json の説明・言語未指定の構築と表示）が変わるため。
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

// コードが使うキーが訳にあること。無いキーは画面や本文にキーそのものが出る。
func TestUsedKeysExist(t *testing.T) {
	for _, key := range []string{
		"CONFIG_COMMENT", "RECORD_SENDER_HUMAN", "RECORD_ATTACHMENTS_FOLD",
		"PROBLEM_HTML_FORMAT", "PROBLEM_EXTRACTED_FOLDER",
		"ERROR_NO_SOURCE", "ERROR_NO_ACTIVITY", "ERROR_READ_ENTRY", "ERROR_PARSE_ENTRY",
	} {
		if !catalog.Has(key) {
			t.Errorf("訳に %s が無い", key)
		}
	}
}

// 言語を変えても記録（msg_cache）は変わらない。訳した値を埋め込まず、ラベルは表示のときに訳すため。
// Kyou の ID も変わらない（ID が変わると、記録に付けたタグやテキストが外れる）。
// 表示は設定の言語に従い、設定画面に出すスキャンの問題は次の構築でその言語に書き直される。
func TestLanguageChangeKeepsRecordsAndIDs(t *testing.T) {
	c, pluginDir := newTestCache(t)
	dataDir := t.TempDir()
	writeActivityZip(t, dataDir, []testRecord{{
		conv: testConvA, at: testTimeA, title: jaPromptPrefix + "これは何ですか",
		replies: []string{"<p>テストです。</p>"}, attached: []string{"sample.png"},
	}})
	// 展開済みのフォルダも指して、スキャンの問題（言語で書く文）を立てる
	loose := filepath.Join(t.TempDir(), "Takeout", "My Activity", "Gemini Apps")
	if err := os.MkdirAll(loose, os.ModePerm); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(loose, enActivityCSV), []byte("[]"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	patterns := []string{dataDir, filepath.Dir(filepath.Dir(loose))}

	if err := c.build(pluginDir, pluginConfig{Patterns: patterns, Language: "ja"}); err != nil {
		t.Fatalf("build ja: %v", err)
	}
	ja := messagesByID(t, c, pluginDir)
	if !slices.Contains(problemMessages(c), extractedFolderMessage("ja")) {
		t.Fatalf("日本語のスキャンの問題が出ていない: %v", problemMessages(c))
	}

	if err := c.build(pluginDir, pluginConfig{Patterns: patterns, Language: "en"}); err != nil {
		t.Fatalf("build en: %v", err)
	}
	en := messagesByID(t, c, pluginDir)

	if len(ja) != 2 || len(ja) != len(en) {
		t.Fatalf("発言の数が違う: ja=%d en=%d", len(ja), len(en))
	}
	for id, msg := range ja {
		got, ok := en[id]
		if !ok {
			t.Errorf("言語を変えたら ID %s が消えた", id)
			continue
		}
		if got != msg {
			t.Errorf("言語を変えたら記録の値が変わった: %+v → %+v", msg, got)
		}
	}
	if !slices.Contains(problemMessages(c), extractedFolderMessage("en")) {
		t.Errorf("言語を変えた次の構築でスキャンの問題が英語になっていない: %v", problemMessages(c))
	}

	// 表示は設定の言語で訳す
	for _, msg := range en {
		if msg.Sender != senderUser {
			continue
		}
		html := renderMessageHTML("en", "", msg)
		for _, want := range []string{">You<", "Attachments and notes (1)"} {
			if !strings.Contains(html, want) {
				t.Errorf("英語の本文に %q が無い:\n%s", want, html)
			}
		}
		if strings.Contains(html, "あなた") || strings.Contains(html, "添付・注記") {
			t.Errorf("英語の本文に日本語のラベルが残っている:\n%s", html)
		}
	}
}

// 英語の設定画面には日本語が1文字も残らない（プラグインの文言の訳し漏れを見つける）。
// config.json の見本は OS の言語で書くので、この間だけ OS の言語も英語にする。
func TestRenderConfigHTMLInEnglishHasNoJapanese(t *testing.T) {
	restore := sdk.SetOSLanguageForTesting("en")
	defer restore()

	for _, stats := range []cacheStats{
		{
			BuildState:    "ingesting",
			BuildTotal:    2,
			BuildDone:     1,
			LastScanError: "sample scan error",
			SourceProblems: []sourceProblemRow{
				{Path: "/example/bad.html", Message: htmlFormatMessage("en")},
			},
		},
		{FileCount: 1, ConvCount: 2, MessageCount: 6, LastScanUnix: 1704067200},
	} {
		html := renderConfigHTML("/example/plugin", pluginConfig{Patterns: []string{"/example/takeout"}, Language: "en"},
			stats, sdk.ExpandedSource{Missing: []string{"/example/missing"}})
		if !strings.Contains(html, "Gemini conversation history plugin") {
			t.Error("英語の見出しが無い")
		}
		// 言語の選択肢はその言語自身の名前（日本語・中文）で出すので、見る対象から外す
		if match := japanesePattern.FindString(languageOptionPattern.ReplaceAllString(html, "")); match != "" {
			t.Errorf("英語の設定画面に日本語 %q が残っている", match)
		}
	}
}

// 構築のエラー（設定画面に出る）も設定の言語で書く。
func TestBuildErrorFollowsLanguage(t *testing.T) {
	c, pluginDir := newTestCache(t)
	empty := t.TempDir()
	err := c.build(pluginDir, pluginConfig{Patterns: []string{empty}, Language: "en"})
	if err == nil || err.Error() != tr("en", "ERROR_NO_SOURCE") {
		t.Errorf("error = %v, want 英語の ERROR_NO_SOURCE", err)
	}
	err = c.build(pluginDir, pluginConfig{Patterns: []string{empty}, Language: "ja"})
	if err == nil || !strings.HasPrefix(err.Error(), "Gemini アプリのマイアクティビティ（JSON）を含む ZIP が見つかりません。") {
		t.Errorf("error = %v, want 日本語の文（今までと同じ文）", err)
	}
}

// japanesePattern はひらがな・カタカナ・漢字。
var japanesePattern = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}]`)

// languageOptionPattern は設定画面の選択欄の選択肢。
var languageOptionPattern = regexp.MustCompile(`<option[^>]*>[^<]*</option>`)

// messagesByID はキャッシュの発言を ID ごとに返す（本文・添付・時刻まで込み）。
func messagesByID(t *testing.T, c *pluginCache, pluginDir string) map[string]cachedMessage {
	t.Helper()
	msgs, err := c.GetMessages(pluginDir, messageQuery{})
	if err != nil {
		t.Fatalf("GetMessages: %v", err)
	}
	result := map[string]cachedMessage{}
	for _, msg := range msgs {
		result[msg.MsgID] = msg
	}
	return result
}
