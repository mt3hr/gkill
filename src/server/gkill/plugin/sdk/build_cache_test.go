package sdk

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// runBuildCache は `--gkill-build-cache` 付きで起動されたときの本体。
// gkill 側（generate_plugin_cache）は stdout の結果行だけで成否を判定するので、
// 「何を stdout に書くか」「nil のとき」「失敗のとき」をここで固定する。

func TestRunBuildCache_NilHandlerPrintsNoCache(t *testing.T) {
	var out bytes.Buffer
	ok := runBuildCache(context.Background(), Handler{}, Config{}, &out)
	if !ok {
		t.Fatal("BuildCache が nil のプラグインは成功扱い（all 指定で失敗にしない）")
	}
	if got := out.String(); got != BuildCacheResultNoCache+"\n" {
		t.Errorf("stdout = %q, want %q", got, BuildCacheResultNoCache+"\n")
	}
}

func TestRunBuildCache_SuccessPrintsBuilt(t *testing.T) {
	called := 0
	var gotCfg Config
	var gotUserID string
	h := Handler{
		BuildCache: func(ctx context.Context, cfg Config) error {
			called++
			gotCfg = cfg
			gotUserID, _ = ctx.Value(ctxKeyUserID{}).(string)
			return nil
		},
	}
	cfg := Config{"source_dirs": []string{"x"}}

	var out bytes.Buffer
	ok := runBuildCache(newCtx("testuser"), h, cfg, &out)
	if !ok {
		t.Fatal("成功なのに false")
	}
	if called != 1 {
		t.Errorf("BuildCache の呼び出し回数 = %d, want 1", called)
	}
	if gotUserID != "testuser" {
		t.Errorf("ctx の user id = %q, want testuser（stdio ループと同じ newCtx で渡す）", gotUserID)
	}
	if _, exist := gotCfg["source_dirs"]; !exist {
		t.Errorf("EnsureConfig の結果がそのまま渡っていない: %v", gotCfg)
	}
	if got := out.String(); got != BuildCacheResultBuilt+"\n" {
		t.Errorf("stdout = %q, want %q", got, BuildCacheResultBuilt+"\n")
	}
}

func TestRunBuildCache_ErrorGoesToStderrAndReturnsFalse(t *testing.T) {
	var logs bytes.Buffer
	SetLogWriter(&logs)
	t.Cleanup(func() { SetLogWriter(nil) })

	h := Handler{
		BuildCache: func(context.Context, Config) error { return errors.New("boom") },
	}
	var out bytes.Buffer
	ok := runBuildCache(context.Background(), h, Config{}, &out)
	if ok {
		t.Fatal("失敗なのに true")
	}
	// 失敗のときは結果行を出さない。出すと gkill 側が built と読んで成功にしてしまう。
	if out.Len() != 0 {
		t.Errorf("失敗時に stdout へ書いている: %q", out.String())
	}
	if !strings.Contains(logs.String(), "ERROR: build cache: boom") {
		t.Errorf("stderr にエラーが出ていない: %q", logs.String())
	}
}

// 結果行以外を stdout に書かないこと。gkill 側は stdout 全体の完全一致で判定するので、
// 1文字でも余計なものが混ざると「対応していない」扱いになる。
func TestRunBuildCache_WritesOnlyResultLineToStdout(t *testing.T) {
	var logs bytes.Buffer
	SetLogWriter(&logs)
	t.Cleanup(func() { SetLogWriter(nil) })

	h := Handler{
		BuildCache: func(context.Context, Config) error {
			LogWarn("skipped 1 file")
			return nil
		},
	}
	var out bytes.Buffer
	if !runBuildCache(context.Background(), h, Config{}, &out) {
		t.Fatal("成功なのに false")
	}
	if got := out.String(); got != BuildCacheResultBuilt+"\n" {
		t.Errorf("stdout に結果行以外が混ざっている: %q", got)
	}
	if !strings.Contains(logs.String(), "WARN: skipped 1 file") {
		t.Errorf("警告が stderr 側へ出ていない: %q", logs.String())
	}
}

// 同梱の配布対象プラグイン（src/plugins/gkill_plugin_*）が全部 Handler.BuildCache を設定していること。
// 1本でも欠けると、そのプラグインだけ generate_plugin_cache all で no_cache になり、
// キャッシュが作られないのにエラーも出ない。examples/ は雛形なので対象外。
func TestBundledPluginsWireBuildCache(t *testing.T) {
	// このファイルは src/server/gkill/plugin/sdk/ にあるので、4つ上が src/
	pluginsDir := filepath.Join("..", "..", "..", "..", "plugins")
	entries, err := os.ReadDir(pluginsDir)
	if err != nil {
		t.Fatalf("src/plugins が読めない（レイアウトが変わったならこのテストを直す）: %v", err)
	}
	wired := regexp.MustCompile(`(?m)^\s*BuildCache:\s`)
	checked := 0
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "gkill_plugin_") {
			continue
		}
		mainPath := filepath.Join(pluginsDir, entry.Name(), "main.go")
		content, err := os.ReadFile(mainPath)
		if err != nil {
			t.Errorf("%s: main.go が読めない: %v", entry.Name(), err)
			continue
		}
		checked++
		if !wired.Match(content) {
			t.Errorf("%s: sdk.Handler に BuildCache が設定されていない（generate_plugin_cache で no_cache になる）", entry.Name())
		}
	}
	if checked < 7 {
		t.Fatalf("スキャンしたプラグインが少なすぎる（スキャンが正しく動いていない）: %d", checked)
	}
}

// runInitConfig は `--gkill-init-config` の本体。gkill_server setup は stdout の結果行だけで成否を判定し、
// 成功してから config.json に language を書き足す（雛形より先に language だけを書かない）。
func TestRunInitConfig_PrintsReadyOnlyOnSuccess(t *testing.T) {
	var out bytes.Buffer
	if !runInitConfig(nil, &out) {
		t.Fatal("雛形を置けたのに失敗扱い")
	}
	if got := out.String(); got != InitConfigResultReady+"\n" {
		t.Errorf("stdout = %q, want %q", got, InitConfigResultReady+"\n")
	}

	out.Reset()
	if runInitConfig(errors.New("sample write error"), &out) {
		t.Fatal("雛形を置けなかったのに成功扱い")
	}
	if out.Len() != 0 {
		t.Errorf("失敗なのに stdout に %q を書いた", out.String())
	}
}

// --gkill-language は --gkill-init-config の雛形の言語だけを決める。設定画面は config.json をそのまま見せるので、
// 日本語の OS に英語で入れたとき、雛形の説明が OS の言語（日本語）のまま英語の画面に混ざらないようにする。
// ふだんの起動（init-config でない）では使わず、対応外の値なら OS の言語にする。
func TestSetTemplateLanguage_OnlyForInitConfig(t *testing.T) {
	restore := SetOSLanguageForTesting("ja")
	defer restore()
	defer func() { templateLanguage = "" }()

	setTemplateLanguage(true, "en")
	if got := TemplateLanguage(); got != "en" {
		t.Errorf("init-config で en を渡したのに雛形の言語 = %q", got)
	}
	setTemplateLanguage(true, "xx")
	if got := TemplateLanguage(); got != "ja" {
		t.Errorf("対応外の値なのに雛形の言語 = %q, want OS の ja", got)
	}
	setTemplateLanguage(true, "")
	if got := TemplateLanguage(); got != "ja" {
		t.Errorf("言語が無いのに雛形の言語 = %q, want OS の ja", got)
	}
	templateLanguage = ""
	setTemplateLanguage(false, "en")
	if got := TemplateLanguage(); got != "ja" {
		t.Errorf("init-config でないのに --gkill-language が使われた: %q", got)
	}
}

// 同梱プラグインは config.json の雛形を NewDefaultConfig（フラグを読んだ後に作る）で渡す。DefaultConfig: defaultConfig() のように
// 値で渡すと、Run が --gkill-language を読む前に OS の言語で説明が書かれ、日本語の Windows に英語で入れたとき
// 英語の設定画面に日本語の説明が混ざる（VM で入れて見つけた。ADR-0323）。
// 設定画面の記入例（configview.SampleJSON）も、画面の言語で作ったデフォルト設定（defaultConfigIn(lang)）から出す。
func TestBundledPluginsBuildDefaultConfigAfterFlags(t *testing.T) {
	pluginsDir := filepath.Join("..", "..", "..", "..", "plugins")
	entries, err := os.ReadDir(pluginsDir)
	if err != nil {
		t.Fatalf("src/plugins が読めない（レイアウトが変わったならこのテストを直す）: %v", err)
	}
	lazy := regexp.MustCompile(`(?m)^\s*NewDefaultConfig:\s`)
	eager := regexp.MustCompile(`(?m)^\s*DefaultConfig:\s`)
	osLanguageSample := regexp.MustCompile(`SampleJSON\(defaultConfig\(\)\)`)
	checked := 0
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "gkill_plugin_") {
			continue
		}
		content, err := os.ReadFile(filepath.Join(pluginsDir, entry.Name(), "main.go"))
		if err != nil {
			t.Errorf("%s: main.go が読めない: %v", entry.Name(), err)
			continue
		}
		checked++
		if !lazy.Match(content) || eager.Match(content) {
			t.Errorf("%s: 雛形を DefaultConfig（値）で渡している。NewDefaultConfig: defaultConfig にする（--gkill-language が説明に反映されない）", entry.Name())
		}
		if html, err := os.ReadFile(filepath.Join(pluginsDir, entry.Name(), "html.go")); err == nil && osLanguageSample.Match(html) {
			t.Errorf("%s: 設定画面の記入例を OS の言語のデフォルト設定から出している。configview.SampleJSON(defaultConfigIn(lang)) にする", entry.Name())
		}
	}
	if checked < 7 {
		t.Fatalf("スキャンしたプラグインが少なすぎる（スキャンが正しく動いていない）: %d", checked)
	}
}
