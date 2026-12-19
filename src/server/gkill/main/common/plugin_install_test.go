package common

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// writeBundledPlugin は同梱プラグインのフォルダの形（<名前>/manifest.json と実行ファイル）を作る。中身はダミー。
func writeBundledPlugin(t *testing.T, fromDir string, name string) {
	t.Helper()
	dir := filepath.Join(fromDir, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"protocol_version":"1","name":"` + name + `","executable":"` + name + `"}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reps.PluginExecutablePath(dir, name), []byte("new binary of "+name), 0o755); err != nil {
		t.Fatal(err)
	}
}

func readFileString(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestInstallBundledPluginKeepsUserConfig は、入れ替えで exe と manifest だけを書き換え、利用者の設定（config.json）を残すことを固定する。
// 設定はプラグインのフォルダの中にしか無いので、フォルダごと置き換えると読み込み元の指定などがエラーも出ずに消える。
func TestInstallBundledPluginKeepsUserConfig(t *testing.T) {
	fromDir := t.TempDir()
	writeBundledPlugin(t, fromDir, "gkill_plugin_alpha")
	userDir := t.TempDir()
	destDir := filepath.Join(userDir, "gkill_plugin_alpha")
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		t.Fatal(err)
	}
	execPath := reps.PluginExecutablePath(destDir, "gkill_plugin_alpha")
	if err := os.WriteFile(execPath, []byte("old binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(destDir, "config.json"), []byte(`{"source":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	bundled, err := listBundledPlugins(fromDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := installBundledPlugin(userDir, bundled[0]); err != nil {
		t.Fatal(err)
	}
	if got := readFileString(t, execPath); got != "new binary of gkill_plugin_alpha" {
		t.Errorf("exe が入れ替わっていない: %q", got)
	}
	if got := readFileString(t, filepath.Join(destDir, "config.json")); got != `{"source":"x"}` {
		t.Errorf("利用者の設定が変わった: %q", got)
	}
	if _, err := os.Stat(execPath + ".installing"); err == nil {
		t.Error("一時ファイルが残っている")
	}
}

// TestSyncBundledPluginsMatchesSelection は、挙げた同梱プラグインを入れ、挙げなかった同梱プラグインを外し、
// 利用者が自分で置いたプラグインには触らないことを固定する。
func TestSyncBundledPluginsMatchesSelection(t *testing.T) {
	fromDir := t.TempDir()
	writeBundledPlugin(t, fromDir, "gkill_plugin_alpha")
	writeBundledPlugin(t, fromDir, "gkill_plugin_beta")
	bundled, err := listBundledPlugins(fromDir)
	if err != nil {
		t.Fatal(err)
	}
	userDir := t.TempDir()
	writeBundledPlugin(t, userDir, "gkill_plugin_beta")
	writeBundledPlugin(t, userDir, "my_own_plugin")

	installed, removed, err := syncBundledPlugins(userDir, bundled, parsePluginSelection("gkill_plugin_alpha"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(installed, ",") != "gkill_plugin_alpha" || strings.Join(removed, ",") != "gkill_plugin_beta" {
		t.Errorf("installed=%v removed=%v", installed, removed)
	}
	if !pluginInstalled(userDir, "gkill_plugin_alpha") || pluginInstalled(userDir, "gkill_plugin_beta") {
		t.Error("選んだとおりになっていない")
	}
	if !pluginInstalled(userDir, "my_own_plugin") {
		t.Error("同梱でないプラグインを消した")
	}
}

// TestSyncBundledPluginsKeepOnlyRefreshesInstalled は、keep（修復・更新）が入っている同梱プラグインだけを入れ替え、
// 入っていないものを勝手に足さないことを固定する。
func TestSyncBundledPluginsKeepOnlyRefreshesInstalled(t *testing.T) {
	fromDir := t.TempDir()
	writeBundledPlugin(t, fromDir, "gkill_plugin_alpha")
	writeBundledPlugin(t, fromDir, "gkill_plugin_beta")
	bundled, err := listBundledPlugins(fromDir)
	if err != nil {
		t.Fatal(err)
	}
	userDir := t.TempDir()
	alphaDir := filepath.Join(userDir, "gkill_plugin_alpha")
	writeBundledPlugin(t, userDir, "gkill_plugin_alpha")
	if err := os.WriteFile(reps.PluginExecutablePath(alphaDir, "gkill_plugin_alpha"), []byte("old binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	installed, removed, err := syncBundledPlugins(userDir, bundled, parsePluginSelection(pluginSelectionKeep))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(installed, ",") != "gkill_plugin_alpha" || len(removed) != 0 {
		t.Errorf("installed=%v removed=%v", installed, removed)
	}
	if pluginInstalled(userDir, "gkill_plugin_beta") {
		t.Error("keep で入っていないプラグインを足した")
	}
	if got := readFileString(t, reps.PluginExecutablePath(alphaDir, "gkill_plugin_alpha")); got != "new binary of gkill_plugin_alpha" {
		t.Errorf("keep で入れ替わっていない: %q", got)
	}
}

// TestSelectBundledPluginsUnknownNameInstallsNothing は、同梱に無い名前が1つでもあれば何も入れず、使える名前を並べることを固定する。
func TestSelectBundledPluginsUnknownNameInstallsNothing(t *testing.T) {
	fromDir := t.TempDir()
	writeBundledPlugin(t, fromDir, "gkill_plugin_alpha")
	bundled, err := listBundledPlugins(fromDir)
	if err != nil {
		t.Fatal(err)
	}
	userDir := t.TempDir()
	_, _, err = syncBundledPlugins(userDir, bundled, parsePluginSelection("gkill_plugin_alpha,gkill_plugin_typo"))
	if err == nil || !strings.Contains(err.Error(), "gkill_plugin_typo") || !strings.Contains(err.Error(), "gkill_plugin_alpha") {
		t.Errorf("err = %v", err)
	}
	if pluginInstalled(userDir, "gkill_plugin_alpha") {
		t.Error("名前の誤りがあるのに一部を入れた")
	}
}

func TestListBundledPluginsRejectsBrokenLayout(t *testing.T) {
	fromDir := t.TempDir()
	writeBundledPlugin(t, fromDir, "gkill_plugin_alpha")
	if err := os.Rename(filepath.Join(fromDir, "gkill_plugin_alpha"), filepath.Join(fromDir, "renamed")); err != nil {
		t.Fatal(err)
	}
	if _, err := listBundledPlugins(fromDir); err == nil {
		t.Error("manifest の name とフォルダ名が違うのにエラーにならなかった")
	}

	fromDir2 := t.TempDir()
	writeBundledPlugin(t, fromDir2, "gkill_plugin_alpha")
	dir := filepath.Join(fromDir2, "gkill_plugin_alpha")
	if err := os.Remove(reps.PluginExecutablePath(dir, "gkill_plugin_alpha")); err != nil {
		t.Fatal(err)
	}
	if _, err := listBundledPlugins(fromDir2); err == nil {
		t.Error("実行ファイルが無いのにエラーにならなかった")
	}
}

func TestUninstallPlugin(t *testing.T) {
	userDir := t.TempDir()
	removed, err := uninstallPlugin(userDir, "gkill_plugin_alpha")
	if err != nil || removed {
		t.Errorf("無いプラグインの解除: removed=%v err=%v", removed, err)
	}
	for _, bad := range []string{"", ".", "..", "a/b", `a\b`} {
		if _, err := uninstallPlugin(userDir, bad); err == nil {
			t.Errorf("名前 %q が通った", bad)
		}
	}
	writeBundledPlugin(t, userDir, "gkill_plugin_alpha")
	removed, err = uninstallPlugin(userDir, "gkill_plugin_alpha")
	if err != nil || !removed || pluginInstalled(userDir, "gkill_plugin_alpha") {
		t.Errorf("解除できていない: removed=%v err=%v", removed, err)
	}
	if _, err := os.Stat(filepath.Join(userDir, "gkill_plugin_alpha")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("保管先の無いプラグインのフォルダが残っている: %v", err)
	}
}

// 外しても、取り込み元のログの保管先（source_archive。ADR-0324）だけは残す。2回目は「入っていない」
func TestUninstallPluginKeepsSourceArchive(t *testing.T) {
	userDir := t.TempDir()
	writeBundledPlugin(t, userDir, "gkill_plugin_alpha")
	pluginDir := filepath.Join(userDir, "gkill_plugin_alpha")
	archived := filepath.Join(pluginDir, sdk.SourceArchiveDirName, "C", "logs", "a.jsonl")
	if err := os.MkdirAll(filepath.Dir(archived), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(archived, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "config.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}

	removed, err := uninstallPlugin(userDir, "gkill_plugin_alpha")
	if err != nil || !removed || pluginInstalled(userDir, "gkill_plugin_alpha") {
		t.Fatalf("解除できていない: removed=%v err=%v", removed, err)
	}
	if _, err := os.Stat(archived); err != nil {
		t.Fatalf("保管したログが消えた: %v", err)
	}
	entries, err := os.ReadDir(pluginDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("保管先のほかに残っている: %v %v", entries, err)
	}
	if removed, err := uninstallPlugin(userDir, "gkill_plugin_alpha"); err != nil || removed {
		t.Errorf("保管先だけのフォルダを「外した」と数えた: removed=%v err=%v", removed, err)
	}
}

// TestPluginSelectionFromComponents は、インストーラーの選択の一覧から plugins\<名前> だけを取り出すことを固定する。
// 何も選ばれていない（main だけ）なら、同梱のものを全部外す（keep にしない）。
func TestPluginSelectionFromComponents(t *testing.T) {
	s := pluginSelectionFromComponents(`main,plugins,plugins\gkill_plugin_codex,plugins\gkill_plugin_vrchat,plugins\gkill_plugin_codex`)
	if s.Keep || strings.Join(s.Names, ",") != "gkill_plugin_codex,gkill_plugin_vrchat" {
		t.Errorf("got %+v", s)
	}
	if s := pluginSelectionFromComponents("main"); s.Keep || s.Names == nil || len(s.Names) != 0 {
		t.Errorf("main だけ = %+v", s)
	}
}

func TestParsePluginSelection(t *testing.T) {
	if s := parsePluginSelection(""); !s.Keep {
		t.Error("空は keep（触らない側）")
	}
	if s := parsePluginSelection("keep"); !s.Keep {
		t.Error("keep")
	}
	if s := parsePluginSelection("none"); s.Keep || s.Names == nil || len(s.Names) != 0 {
		t.Errorf("none = %+v", s)
	}
	if s := parsePluginSelection(" a, b ,a,,"); s.Keep || strings.Join(s.Names, ",") != "a,b" {
		t.Errorf("list = %+v", s)
	}
}
