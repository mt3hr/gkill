package main

import (
	"encoding/json"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// TestConfigFormKeepsSourceDirsAsWritten は、設定画面の取り込み元の欄に、config.json に書いたままの指定が出ることを見る。
// 保存は欄の値をそのまま書き戻すので、展開した値を出すと、触っていない指定まで絶対パスに変わる（ADR-0331）。
func TestConfigFormKeepsSourceDirsAsWritten(t *testing.T) {
	userData := filepath.ToSlash(t.TempDir())
	t.Setenv("GKILL_USER_DATA", userData)
	for name, written := range map[string][]string{
		"書いた指定": {"$GKILL_USER_DATA/Example", "~/Kyou/Example_*", "D:/logs"},
		"空":     {}, // 空は「デフォルトの場所を読む」の意味なので、デフォルトの場所も欄には出さない
	} {
		t.Run(name, func(t *testing.T) {
			pluginDir := t.TempDir()
			content, err := json.Marshal(map[string]any{"source_dirs": written})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(pluginDir, "config.json"), content, 0o600); err != nil {
				t.Fatal(err)
			}
			page := renderConfigHTML(pluginDir, configOf(pluginDir, nil), cacheStats{}, sdk.ExpandedSource{})
			field := regexp.MustCompile(`(?s)<textarea id="gkill_source_dirs"[^>]*>(.*?)</textarea>`).FindStringSubmatch(page)
			if field == nil {
				t.Fatal("取り込み元の欄が無い")
			}
			if saved := splitSourceDirsForm(html.UnescapeString(field[1])); !slices.Equal(saved, written) {
				t.Errorf("保存される取り込み元 = %q, want 書いたまま %q", saved, written)
			}
			// 実際に読む場所は、欄ではなく一覧で確かめられる
			if outside := strings.Replace(page, field[0], "", 1); !strings.Contains(outside, html.EscapeString(userData)) {
				t.Error("展開した取り込み元が一覧に無い")
			}
		})
	}
}
