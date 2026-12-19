package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// jaConfig は日本語で動かす設定（既存のテストは日本語の文言を見ている）。
func jaConfig(patterns []string) pluginConfig {
	return pluginConfig{Patterns: patterns, Language: "ja"}
}

// 訳が7言語そろっていること（キーの集合・空値・差し込み）。
func TestCatalogIsComplete(t *testing.T) {
	if err := sdk.CheckCatalog(localeFiles, "locales"); err != nil {
		t.Fatal(err)
	}
}

// trKeyPattern はソースの tr(lang, "KEY" ...) のキー。
var trKeyPattern = regexp.MustCompile(`tr\([^,()]+(?:\(\))?, "([A-Z0-9_]+)"`)

// コードが使うキーが訳にあること。無いキーは画面にキーそのものが出る。
// キーの一覧を手動で管理せず、ソースの tr 呼び出しから集める（足したのに訳を書き忘れたものをテストの失敗にする）。
func TestUsedKeysExist(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range trKeyPattern.FindAllStringSubmatch(string(data), -1) {
			found++
			if !catalog.Has(match[1]) {
				t.Errorf("%s: 訳に %s が無い", file, match[1])
			}
		}
	}
	if found == 0 {
		t.Fatal("tr の呼び出しを1つも見つけられない（正規表現が古い）")
	}
}

// 言語を変えても記録（Kyou）の ID と中身は変わらず、キャッシュも作り直さない
// （記録の本文・会話タイトルは書き出しのままで、訳は表示のときに当てるため）。
// 表示（送り手のラベル）は言語に従う。ID が変わると、記録に付けたタグやテキストが外れる。
func TestLanguageChangeKeepsIDsAndTranslatesOnRead(t *testing.T) {
	c, pluginDir := newTestCache(t)
	dir := t.TempDir()
	writeConversations(t, dir, []testConv{
		{uuid: "c1", name: "synthetic title", createdAt: "2021-01-01T00:00:00Z", msgs: []testMsg{
			{id: "m1", sender: "human", text: "hello", createdAt: "2021-01-01T00:00:00Z"},
			{id: "m2", sender: "assistant", text: "hi", createdAt: "2021-01-01T00:00:01Z"},
		}},
	})

	if err := c.build(pluginDir, jaConfig([]string{dir})); err != nil {
		t.Fatalf("build ja: %v", err)
	}
	jaIDs := messageIDs(t, c, pluginDir)
	jaGen := c.getMeta("build_gen")

	if err := c.build(pluginDir, pluginConfig{Patterns: []string{dir}, Language: "en"}); err != nil {
		t.Fatalf("build en: %v", err)
	}
	enIDs := messageIDs(t, c, pluginDir)
	if len(jaIDs) != 2 || len(enIDs) != len(jaIDs) {
		t.Fatalf("記録の数が違う: ja=%v en=%v", jaIDs, enIDs)
	}
	for id := range jaIDs {
		if !enIDs[id] {
			t.Errorf("言語を変えたら ID %s が消えた", id)
		}
	}
	if got := c.getMeta("build_gen"); got != jaGen {
		t.Errorf("言語を変えただけで作り直した: build_gen %s → %s", jaGen, got)
	}

	convTitle, msg, err := c.GetMsgByID(pluginDir, "m1")
	if err != nil {
		t.Fatalf("GetMsgByID: %v", err)
	}
	ja := renderMessageHTML("ja", convTitle, msg)
	en := renderMessageHTML("en", convTitle, msg)
	if !strings.Contains(ja, `<div class="sender">あなた</div>`) {
		t.Errorf("日本語の送り手のラベルが「あなた」でない:\n%s", ja)
	}
	if !strings.Contains(en, `<div class="sender">You</div>`) || strings.Contains(en, "あなた") {
		t.Errorf("英語の送り手のラベルが You でない:\n%s", en)
	}
	// 会話タイトルと本文は訳さない
	for _, want := range []string{"synthetic title", "hello"} {
		if !strings.Contains(en, want) {
			t.Errorf("英語の表示に記録の値 %q が無い", want)
		}
	}
}

// スキャンの問題と構築のエラー（設定画面に出す文）は、言語を変えた次の構築でその言語に書き直る。
func TestLanguageChangeRewritesSourceProblems(t *testing.T) {
	c, pluginDir := newTestCache(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "conversations.json"), []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := c.build(pluginDir, jaConfig([]string{dir}))
	if err == nil || !strings.Contains(err.Error(), "見つかりません") {
		t.Fatalf("日本語の構築エラー = %v", err)
	}
	if problems := c.loadSourceProblems(); len(problems) != 1 || !strings.Contains(problems[0].Message, "解凍せず") {
		t.Fatalf("日本語のスキャンの問題 = %+v", problems)
	}

	err = c.build(pluginDir, pluginConfig{Patterns: []string{dir}, Language: "en"})
	if err == nil || !strings.Contains(err.Error(), "No ZIP") {
		t.Fatalf("英語の構築エラー = %v", err)
	}
	problems := c.loadSourceProblems()
	if len(problems) != 1 || !strings.Contains(problems[0].Message, "without extracting") {
		t.Fatalf("英語のスキャンの問題 = %+v", problems)
	}
}

// 設定画面は言語に従い、言語の選択欄を持つ。日本語の画面は前と同じ文言。
func TestConfigHTMLFollowsLanguage(t *testing.T) {
	stats := cacheStats{MessageCount: 3, ConvCount: 1}
	src := sdk.ExpandedSource{}
	ja := renderConfigHTML("plugin", pluginConfig{Language: "ja"}, stats, src)
	en := renderConfigHTML("plugin", pluginConfig{Language: "en", ConfiguredLanguage: "en"}, stats, src)
	for _, want := range []string{"Claude.ai チャット履歴プラグイン", "のメッセージ(会話 1 件)を読み込んでいます"} {
		if !strings.Contains(ja, want) {
			t.Errorf("日本語の設定画面に %q が無い", want)
		}
	}
	for _, want := range []string{"Claude.ai chat history plugin", "(1 conversations)", `<option value="en" selected>English</option>`} {
		if !strings.Contains(en, want) {
			t.Errorf("英語の設定画面に %q が無い", want)
		}
	}
	if strings.Contains(en, "チャット履歴プラグイン") {
		t.Error("英語の設定画面に日本語の題が残っている")
	}
}
