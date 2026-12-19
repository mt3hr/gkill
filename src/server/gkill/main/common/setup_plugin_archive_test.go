package common

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// fakePrintPluginConfig は --gkill-print-config の代わり。alpha だけが保管に対応している（デフォルトの config.json にキーがある）。
func fakePrintPluginConfig(calls *[]string) printPluginConfigFunc {
	return func(_ context.Context, execPath string) (sdk.Config, error) {
		name := filepath.Base(filepath.Dir(execPath))
		*calls = append(*calls, name)
		if name == "gkill_plugin_alpha" {
			return sdk.Config{"source_dirs": []any{}, sdk.ConfigKeyArchiveSources: true}, nil
		}
		return sdk.Config{"source_dirs": []any{}}, nil
	}
}

// インストーラーで選んだ値を、対応するプラグイン（デフォルトの config.json にキーがあるもの）にだけ上書きで書く
func TestRunSetupWritesPluginArchiveSourcesToSupportedPlugins(t *testing.T) {
	h := newSetupTestHome(t)
	userDir := pluginUserDirIn(h.homeDir, "testuser")
	alphaDir := filepath.Join(userDir, "gkill_plugin_alpha")

	for _, step := range []struct {
		value string
		want  bool
	}{{pluginArchiveSourcesOff, false}, {pluginArchiveSourcesOn, true}} {
		initCalls, printCalls := []string{}, []string{}
		opts := h.options(setupAccountQuick, "gkill_plugin_alpha,gkill_plugin_beta")
		opts.PluginArchive = step.value
		opts.InitPluginConf = fakeInitPluginConfig(&initCalls)
		opts.PrintPluginConf = fakePrintPluginConfig(&printCalls)
		var out bytes.Buffer
		if err := runSetup(context.Background(), opts, &out); err != nil {
			t.Fatalf("setup: %v", err)
		}
		alpha := readPluginConfig(t, alphaDir)
		if alpha[sdk.ConfigKeyArchiveSources] != step.want || alpha["_comment"] != "sample comment" {
			t.Fatalf("%s: alpha の config = %v（雛形に archive_sources が %v で書かれていない）", step.value, alpha, step.want)
		}
		if strings.Join(printCalls, ",") != "gkill_plugin_alpha,gkill_plugin_beta" {
			t.Errorf("%s: 対応を確かめたプラグイン = %v", step.value, printCalls)
		}
		if strings.Join(initCalls, ",") != "gkill_plugin_alpha:" {
			t.Errorf("%s: 対応していない beta にまで雛形を作らせた: %v", step.value, initCalls)
		}
		if beta := readPluginConfig(t, filepath.Join(userDir, "gkill_plugin_beta")); len(beta) != 0 {
			t.Errorf("%s: 対応していない beta の config.json を書いた: %v", step.value, beta)
		}
		for _, want := range []string{"archive_sources: gkill_plugin_alpha: " + step.value, "archive_sources: gkill_plugin_beta: not supported"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%s: 出力に %q が無い:\n%s", step.value, want, out.String())
			}
		}
	}
}

// 値を渡さなければ（サイレントのインストール・保守）config.json に触らず、プラグインも起動しない
func TestRunSetupWithoutPluginArchiveSourcesDoesNotTouchConfig(t *testing.T) {
	h := newSetupTestHome(t)
	initCalls, printCalls := []string{}, []string{}
	opts := h.options(setupAccountQuick, "gkill_plugin_alpha")
	opts.InitPluginConf = fakeInitPluginConfig(&initCalls)
	opts.PrintPluginConf = fakePrintPluginConfig(&printCalls)
	if err := runSetup(context.Background(), opts, io.Discard); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if len(initCalls) != 0 || len(printCalls) != 0 {
		t.Errorf("値を渡していないのにプラグインを起動した: init=%v print=%v", initCalls, printCalls)
	}
}

// デフォルトの config.json を読めない（古いバイナリ）ときは書かず、setup も止めない
func TestRunSetupPluginArchiveSourcesProbeFailureDoesNotStopSetup(t *testing.T) {
	h := newSetupTestHome(t)
	initCalls := []string{}
	opts := h.options(setupAccountQuick, "gkill_plugin_alpha")
	opts.PluginArchive = pluginArchiveSourcesOn
	opts.InitPluginConf = fakeInitPluginConfig(&initCalls)
	opts.PrintPluginConf = func(context.Context, string) (sdk.Config, error) { return nil, io.ErrUnexpectedEOF }
	var out bytes.Buffer
	if err := runSetup(context.Background(), opts, &out); err != nil {
		t.Fatalf("保管の設定を書けなかっただけで setup が止まった: %v", err)
	}
	if len(initCalls) != 0 {
		t.Errorf("対応が分からないのに雛形を作らせた: %v", initCalls)
	}
	if !strings.Contains(out.String(), "archive_sources: gkill_plugin_alpha: ") || strings.Contains(out.String(), ": on") {
		t.Errorf("失敗の理由が出力に無い、または書いたことになっている:\n%s", out.String())
	}
}

func TestParsePluginArchiveSources(t *testing.T) {
	for input, want := range map[string]string{"": "", "on": "on", " OFF ": "off"} {
		got, err := parsePluginArchiveSources(input)
		if err != nil || got != want {
			t.Errorf("parsePluginArchiveSources(%q) = %q, %v, want %q", input, got, err, want)
		}
	}
	for _, bad := range []string{"1", "true", "yes"} {
		if _, err := parsePluginArchiveSources(bad); err == nil {
			t.Errorf("%q が通った", bad)
		}
	}
}
