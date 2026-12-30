package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// setPluginLogWriterForTest は stderr 側のログをバッファへ向け、終了時に戻す。
func setPluginLogWriterForTest(t *testing.T, w io.Writer) {
	t.Helper()
	sdk.SetLogWriter(w)
	t.Cleanup(func() { sdk.SetLogWriter(nil) })
}

// 単独モード（gkill_server generate_plugin_cache）の BuildCache は、常駐ビルダを起動せず同期で1周し、
// 戻った時点でキャッシュが引けること。
func TestBuildCacheBuildsSynchronously(t *testing.T) {
	root := t.TempDir()
	writeExport(t, root, "HealthConnect_TestPhone_20240101", stepsExport(t, map[string]int{"2024-01-01": 10000}), testExportTime)
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	original := globalCache
	globalCache = c
	t.Cleanup(func() { globalCache = original })

	cfg := sdk.Config{configKeySourceDirs: []string{filepath.ToSlash(filepath.Join(root, "HealthConnect_*"))}}
	if err := newHandler(pluginDir).BuildCache(context.Background(), cfg); err != nil {
		t.Fatalf("BuildCache: %v", err)
	}
	if got := dailyValue(recordsOf(t, c, pluginDir), seriesSteps, "2024-01-01"); got != "10000" {
		t.Errorf("歩数 = %q, want 10000", got)
	}
}

// PostConfig は source_dirs を行ごとの配列で保存し、読めなかった書き出しの読み直しを頼む。
func TestPostConfigSavesSourceDirsAndRequestsRetry(t *testing.T) {
	retryErrorsRequested.Store(false)
	t.Cleanup(func() { retryErrorsRequested.Store(false) })
	cfg, err := newHandler(t.TempDir()).PostConfig(context.Background(),
		map[string]string{configKeySourceDirs: "~/Kyou/HealthConnect_*\r\n\nD:/backup/HealthConnect_*\n"}, sdk.Config{})
	if err != nil {
		t.Fatalf("PostConfig: %v", err)
	}
	if got := cfg[configKeySourceDirs]; !reflect.DeepEqual(got, []string{"~/Kyou/HealthConnect_*", "D:/backup/HealthConnect_*"}) {
		t.Errorf("source_dirs = %#v", got)
	}
	if !retryErrorsRequested.Load() {
		t.Error("読めなかった書き出しの読み直しを頼んでいない")
	}
}

// manifest.json の rep_name・data_type・provides がコードの定数と食い違っていないこと。
func TestManifestMatchesConstants(t *testing.T) {
	var manifest struct {
		Name            string   `json:"name"`
		RepName         string   `json:"rep_name"`
		DataType        string   `json:"data_type"`
		Executable      string   `json:"executable"`
		Provides        []string `json:"provides"`
		MinGkillVersion string   `json:"min_gkill_version"`
	}
	if err := json.Unmarshal(manifestJSON, &manifest); err != nil {
		t.Fatalf("manifest.json: %v", err)
	}
	if manifest.Name != appName || manifest.Executable != appName || manifest.RepName != repName || manifest.DataType != dataTypeKC {
		t.Errorf("manifest = %+v", manifest)
	}
	if !reflect.DeepEqual(manifest.Provides, []string{"kc", "timeis", "tag"}) {
		t.Errorf("provides = %v", manifest.Provides)
	}
}

// 記録の名前は全部「(ヘルスコネクト)」で終わり、重複しない（推移グラフで同じ系列にまとめるキー）。
func TestTitlesEndWithSuffixAndAreUnique(t *testing.T) {
	titles := []string{}
	for _, def := range seriesRegistry {
		titles = append(titles, def.Title)
	}
	for _, def := range measureRegistry {
		titles = append(titles, def.Title)
	}
	titles = append(titles, sleepTimeIsTitle)
	for exerciseType := range 62 {
		titles = append(titles, exerciseTimeIsTitle(exerciseType))
	}
	seen := map[string]bool{}
	for _, title := range titles {
		if !strings.HasSuffix(title, titleSuffix) {
			t.Errorf("%q が「%s」で終わらない", title, titleSuffix)
		}
		if seen[title] {
			t.Errorf("%q が重複している", title)
		}
		seen[title] = true
	}
	if exerciseTimeIsTitle(53) != "ウォーキング(ヘルスコネクト)" {
		t.Errorf("53 = %q", exerciseTimeIsTitle(53))
	}
	// 日別の系列のキーと測定・セッションの種類は、どちらも record.group_key に入るので被らない
	for _, def := range seriesRegistry {
		if slices.Contains(itemKinds, def.Key) {
			t.Errorf("系列のキー %q が測定・セッションの種類と被る", def.Key)
		}
	}
}

// デフォルトの config.json は利用者のデータのフォルダの HealthConnect と HealthConnect_* を読む。
func TestDefaultConfigSourceDirs(t *testing.T) {
	if got := defaultConfig()[configKeySourceDirs]; !reflect.DeepEqual(got, []string{"$GKILL_USER_DATA/HealthConnect", "$GKILL_USER_DATA/HealthConnect_*"}) {
		t.Errorf("source_dirs = %#v", got)
	}
}

// runOnce は構築が失敗したら ERROR 行を stderr（last_error）へ出して戻り、完了の Info は出さない。
// 成功したら ERROR 行は出ない。
func TestRunOnceLogsBuildFailureAndSkipsDoneOnError(t *testing.T) {
	original := buildCacheFn
	t.Cleanup(func() { buildCacheFn = original })
	var logs bytes.Buffer
	setPluginLogWriterForTest(t, &logs)

	buildCacheFn = func(string, pluginConfig) error { return errors.New("boom") }
	globalBuilder.runOnce(t.TempDir(), pluginConfig{})
	if !strings.Contains(logs.String(), "ERROR: gkill_plugin_healthconnect: build error: boom") {
		t.Errorf("失敗の ERROR 行が無い: %q", logs.String())
	}

	logs.Reset()
	buildCacheFn = func(string, pluginConfig) error { return nil }
	globalBuilder.runOnce(t.TempDir(), pluginConfig{})
	if strings.Contains(logs.String(), "ERROR:") {
		t.Errorf("成功なのに ERROR 行が出ている: %q", logs.String())
	}
}

// 設定画面は書き出しの一覧と注記を出す。ZIP を開き直さずキャッシュの統計だけで描く。
func TestRenderConfigHTML(t *testing.T) {
	root := t.TempDir()
	writeExport(t, root, "HealthConnect_TestPhone_20240101", stepsExport(t, map[string]int{"2024-01-01": 10000}), testExportTime)
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	if err := buildFrom(t, c, pluginDir, root, false); err != nil {
		t.Fatalf("build: %v", err)
	}
	html := renderConfigHTML(pluginDir, configOf(pluginDir, sdk.Config{configKeySourceDirs: []string{root}}), c.Stats(pluginDir))
	for _, want := range []string{"ヘルスコネクト プラグイン", "HealthConnect_TestPhone_20240101", "取り込み済み", "歩数(ヘルスコネクト)", "gkill_source_dirs"} {
		if !strings.Contains(html, want) {
			t.Errorf("設定画面に %q が無い", want)
		}
	}
}

// 構築の失敗は設定画面に出るように残し、次に成功したら消す。
func TestBuildErrorIsKeptUntilNextSuccess(t *testing.T) {
	root := t.TempDir()
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	dir := filepath.Join(root, "HealthConnect_TestPhone_20240101")
	writeExportZip(t, dir, "export.zip", exportDBName, []byte("not a database but long enough"), testExportTime)
	err := buildFrom(t, c, pluginDir, root, false)
	if err == nil {
		t.Fatal("読めない書き出しがあるのにエラーにならない")
	}
	// 1つ読めないだけなら最後まで進んでいるので、進み具合は「取り込み中」のままにしない
	if stats := c.Stats(pluginDir); stats.BuildError != err.Error() || stats.BuildState != "idle" {
		t.Errorf("失敗の後 = %q・%q, want %q・idle", stats.BuildError, stats.BuildState, err)
	}

	writeExportZip(t, dir, "export.zip", exportDBName, stepsExport(t, map[string]int{"2024-01-01": 10000}), testExportTime)
	if err := buildFrom(t, c, pluginDir, root, false); err != nil {
		t.Fatalf("build: %v", err)
	}
	if stats := c.Stats(pluginDir); stats.BuildError != "" || stats.BuildState != "idle" {
		t.Errorf("成功の後 = %q・%q, want エラーなし・idle", stats.BuildError, stats.BuildState)
	}

	// 途中で止まったときは、進み具合もエラーにする
	if _, err := c.conn().Exec(`DROP TABLE dirty_key`); err != nil {
		t.Fatal(err)
	}
	if err := buildFrom(t, c, pluginDir, root, false); err == nil {
		t.Fatal("表が無いのにエラーにならない")
	}
	if stats := c.Stats(pluginDir); stats.BuildError == "" || stats.BuildState != "error" {
		t.Errorf("途中で止まった後 = %q・%q, want エラーの文・error", stats.BuildError, stats.BuildState)
	}
}
