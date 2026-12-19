package common

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// fakeInitPluginConfig は --gkill-init-config の代わり。config.json が無ければ雛形（説明つき）を置く。
func fakeInitPluginConfig(calls *[]string) initPluginConfigFunc {
	return func(_ context.Context, execPath string, pluginDir string, _ string, lang string) error {
		*calls = append(*calls, filepath.Base(pluginDir)+":"+lang)
		if _, err := os.Stat(execPath); err != nil {
			return err
		}
		_, err := sdk.EnsureConfig(pluginDir, sdk.Config{"_comment": "sample comment", "source_dirs": []any{}})
		return err
	}
}

func readPluginConfig(t *testing.T, pluginDir string) sdk.Config {
	t.Helper()
	cfg, err := sdk.LoadConfig(pluginDir)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// インストーラーの言語は、雛形を作らせてから書き足す（雛形の説明とデフォルト値が残る）。
// 再インストールでは、利用者が選んだ言語（空 = OS に合わせる、も含む）を戻さない。
func TestRunSetupWritesPluginLanguageOnlyWhenAbsent(t *testing.T) {
	h := newSetupTestHome(t)
	calls := []string{}
	opts := h.options(setupAccountQuick, "gkill_plugin_alpha,gkill_plugin_beta")
	opts.PluginLanguage = "fr"
	opts.InitPluginConf = fakeInitPluginConfig(&calls)
	if err := runSetup(context.Background(), opts, io.Discard); err != nil {
		t.Fatalf("setup: %v", err)
	}
	userDir := pluginUserDirIn(h.homeDir, "testuser")
	alpha := readPluginConfig(t, filepath.Join(userDir, "gkill_plugin_alpha"))
	if alpha[sdk.ConfigKeyLanguage] != "fr" || alpha["_comment"] != "sample comment" {
		t.Errorf("alpha の config = %v（雛形に language が書き足されていない）", alpha)
	}
	// 雛形の説明もインストーラーの言語で書かせる（OS の言語で書かせると、設定画面に別の言語の説明が混ざる）
	if strings.Join(calls, ",") != "gkill_plugin_alpha:fr,gkill_plugin_beta:fr" {
		t.Errorf("雛形を作らせた呼び出し = %v, want 2本とも fr", calls)
	}

	// 利用者が設定画面で選び直した（alpha は en、beta は OS に合わせる）あとの再インストール
	if err := sdk.SaveConfig(filepath.Join(userDir, "gkill_plugin_alpha"), sdk.ApplyLanguage(alpha, "en")); err != nil {
		t.Fatal(err)
	}
	beta := readPluginConfig(t, filepath.Join(userDir, "gkill_plugin_beta"))
	beta[sdk.ConfigKeyLanguage] = ""
	if err := sdk.SaveConfig(filepath.Join(userDir, "gkill_plugin_beta"), beta); err != nil {
		t.Fatal(err)
	}
	opts = h.options(setupAccountKeep, pluginSelectionKeep)
	opts.PluginLanguage = "ja"
	opts.InitPluginConf = fakeInitPluginConfig(&calls)
	var out bytes.Buffer
	if err := runSetup(context.Background(), opts, &out); err != nil {
		t.Fatalf("setup again: %v", err)
	}
	if got := readPluginConfig(t, filepath.Join(userDir, "gkill_plugin_alpha"))[sdk.ConfigKeyLanguage]; got != "en" {
		t.Errorf("再インストールで alpha の言語が %v に戻された", got)
	}
	if got := readPluginConfig(t, filepath.Join(userDir, "gkill_plugin_beta"))[sdk.ConfigKeyLanguage]; got != "" {
		t.Errorf("再インストールで beta の「OS に合わせる」が %v に変えられた", got)
	}
	if !strings.Contains(out.String(), "language: gkill_plugin_alpha: kept") {
		t.Errorf("残したことが出力に無い:\n%s", out.String())
	}
}

// 言語を渡さなければ config.json に触らず、プラグインも起動しない。
func TestRunSetupWithoutPluginLanguageDoesNotTouchConfig(t *testing.T) {
	h := newSetupTestHome(t)
	calls := []string{}
	opts := h.options(setupAccountQuick, "gkill_plugin_alpha")
	opts.InitPluginConf = fakeInitPluginConfig(&calls)
	if err := runSetup(context.Background(), opts, io.Discard); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if len(calls) != 0 {
		t.Errorf("言語を渡していないのにプラグインを起動した: %v", calls)
	}
	if _, err := os.Stat(filepath.Join(pluginUserDirIn(h.homeDir, "testuser"), "gkill_plugin_alpha", "config.json")); !os.IsNotExist(err) {
		t.Errorf("config.json が作られた: %v", err)
	}
}

// 雛形を作れなかった（古いバイナリなど）ときは language だけの config.json を書かず、setup も止めない。
func TestRunSetupPluginLanguageFailureDoesNotStopSetup(t *testing.T) {
	h := newSetupTestHome(t)
	opts := h.options(setupAccountQuick, "gkill_plugin_alpha")
	opts.PluginLanguage = "de"
	opts.InitPluginConf = func(context.Context, string, string, string, string) error {
		return io.ErrUnexpectedEOF
	}
	var out bytes.Buffer
	if err := runSetup(context.Background(), opts, &out); err != nil {
		t.Fatalf("言語を書けなかっただけで setup が止まった: %v", err)
	}
	if _, err := os.Stat(filepath.Join(pluginUserDirIn(h.homeDir, "testuser"), "gkill_plugin_alpha", "config.json")); !os.IsNotExist(err) {
		t.Errorf("雛形の無いまま config.json を書いた: %v", err)
	}
	if !strings.Contains(out.String(), "language: gkill_plugin_alpha:") {
		t.Errorf("失敗の理由が出力に無い:\n%s", out.String())
	}
}
