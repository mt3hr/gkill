package main

import (
	"os"
	"regexp"
	"slices"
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

// コードが使うキーが訳にあること。無いキーは画面にキーそのものが出る。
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
}

// 言語を変えても、記録（Kyou）の ID・rep 名・型別データは変わらない。
// 本文 HTML と設定画面の文言だけがその言語になる。
// ID や rep 名が変わると、記録に付けたタグやテキストが外れ、rep の絞り込みも働かなくなる。
func TestLanguageChangeKeepsKyouAndTranslatesHTML(t *testing.T) {
	c, pluginDir := newTestCache(t)
	zipPath, hashes := makeRepoZip(t, t.TempDir(), "repo-beta", twoCommits())

	kyousIn := func(lang string) []sdk.Kyou {
		t.Helper()
		config := testConfig(zipPath)
		config.Language = lang
		if err := c.build(t.Context(), pluginDir, config); err != nil {
			t.Fatalf("build %s: %v", lang, err)
		}
		rows, err := c.QueryCommits(pluginDir, nil, nil, 0, false, nil, nil)
		if err != nil {
			t.Fatalf("QueryCommits: %v", err)
		}
		return kyousOfRows(rows, sdk.Query{})
	}
	ja := kyousIn("ja")
	en := kyousIn("en")
	if len(ja) != len(hashes) || len(en) != len(hashes) {
		t.Fatalf("記録の数が違う: ja=%d en=%d want %d", len(ja), len(en), len(hashes))
	}
	for i := range ja {
		if ja[i].ID != en[i].ID || ja[i].RepName != en[i].RepName || ja[i].DataType != en[i].DataType ||
			ja[i].Typed.GitCommitLog.CommitMessage != en[i].Typed.GitCommitLog.CommitMessage {
			t.Errorf("言語で記録が変わった: ja=%+v en=%+v", ja[i], en[i])
		}
		if !slices.Contains(hashes, en[i].ID) || en[i].RepName != "repo-beta" {
			t.Errorf("ID はハッシュ・rep 名はリポジトリ名のはず: %s / %s", en[i].ID, en[i].RepName)
		}
	}

	body, err := c.QueryBody(pluginDir, hashes[1])
	if err != nil {
		t.Fatalf("QueryBody: %v", err)
	}
	enHTML := renderCommitHTML("en", body)
	jaHTML := renderCommitHTML("ja", body)
	if !strings.Contains(enHTML, "Changed files 2") || !strings.Contains(enHTML, "Sources 1") {
		t.Errorf("英語の本文に英語の見出しが無い: %s", enHTML)
	}
	if strings.Contains(enHTML, "変更したファイル") || strings.Contains(enHTML, "出どころ") {
		t.Error("英語にしたのに本文に日本語の見出しが残っている")
	}
	if !strings.Contains(jaHTML, "変更したファイル 2") || !strings.Contains(jaHTML, "出どころ 1") {
		t.Errorf("日本語の本文の見出しが変わった: %s", jaHTML)
	}
	for _, html := range []string{enHTML, jaHTML} {
		// メッセージ・rep 名・author はデータなので訳さない
		for _, data := range []string{"publish to remote", "repo-beta", "Test Author"} {
			if !strings.Contains(html, data) {
				t.Errorf("本文にデータ %q が無い", data)
			}
		}
	}
	if got := renderNotFoundHTML("en"); !strings.Contains(got, "not in the cache") {
		t.Errorf("英語の not found になっていない: %s", got)
	}
}

// 設定画面は設定の言語で出し、言語の選択欄を持つ。
// スキャンの警告の文はスキャンしたときの言語なので、画面の言語と違えば文を出さずパスだけを出す（言語が混ざらない）。
func TestRenderConfigHTMLFollowsLanguage(t *testing.T) {
	stats := cacheStats{
		CommitCount: 3, RepNameCount: 2, RepoCount: 2, TargetRepoCount: 2, BuildState: "idle",
		Repos: []repoRow{{ArchivePath: "D:/repos/a.zip", GitDir: "a/.git", RepName: "a", CommitCount: 3}},
		SourceProblems: []sourceProblemRow{
			{Kind: "missing_pattern", Path: "D:/nowhere/*.zip", Message: "この指定は何にもマッチしませんでした。"},
		},
		SourceProblemsLanguage: "ja",
	}
	html := renderConfigHTML("C:/plugins/x", pluginConfig{Patterns: []string{"D:/repos/*.zip"}, Language: "en", ConfiguredLanguage: "en"}, stats)
	for _, want := range []string{"Archived Git commit log plugin", "3 commits", "Loaded", "D:/nowhere/*.zip", `<select id="gkill_language">`} {
		if !strings.Contains(html, want) {
			t.Errorf("英語の設定画面に %q が無い", want)
		}
	}
	for _, unwanted := range []string{"アーカイブ Git", "コミット数", "何にもマッチしませんでした", "読み込んでいます"} {
		if strings.Contains(html, unwanted) {
			t.Errorf("英語の設定画面に日本語 %q が残っている", unwanted)
		}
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
