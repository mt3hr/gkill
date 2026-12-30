package common

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// TestRunSetupPreparesPluginDataFoldersAfterAccount は、取り込み元のフォルダを、利用者を作り終えてから用意することを確かめる。
// 先に作ると、サーバが新しい利用者の初期化を「利用者のフォルダが既にある」で止める。
func TestRunSetupPreparesPluginDataFoldersAfterAccount(t *testing.T) {
	h := newSetupTestHome(t)
	h.endpoint.UserDataDirectory = h.homeDir + "/datas"
	opts := h.options(setupAccountQuick, "gkill_plugin_alpha,gkill_plugin_beta")
	opts.PluginGuideFile = filepath.Join(h.homeDir, "guide.txt")
	opts.PluginLanguage = "fr"
	wantDir := filepath.Join(h.homeDir, "datas", "testuser")
	opts.PreparePluginData = func(_ context.Context, _ string, pluginDir string, userID string, userDataDir string, lang string) (sdk.DataFolderResult, error) {
		h.server.record("prepare")
		if userID != "testuser" || userDataDir != wantDir || lang != opts.PluginLanguage {
			t.Errorf("userID = %q, userDataDir = %q, want %q, lang = %q", userID, userDataDir, wantDir, lang)
		}
		if filepath.Base(pluginDir) == "gkill_plugin_beta" {
			return sdk.DataFolderResult{}, errors.New("古いプラグイン")
		}
		return sdk.DataFolderResult{Name: "Alpha", Folder: filepath.Join(userDataDir, "Alpha"), Guide: "1. 書き出す\n2. 置く"}, nil
	}
	var out strings.Builder
	if err := runSetup(context.Background(), opts, &out); err != nil {
		t.Fatalf("1本が失敗しても setup は止めない: %v\n%s", err, out.String())
	}
	if first := slices.Index(h.events, "prepare"); first < slices.Index(h.events, "set_new_password:testuser") {
		t.Errorf("利用者を作り終える前にフォルダを用意した: %v", h.events)
	}
	if !strings.Contains(out.String(), "gkill_plugin_beta: 古いプラグイン") {
		t.Errorf("失敗の理由が出ていない:\n%s", out.String())
	}
	guide, err := os.ReadFile(opts.PluginGuideFile)
	if err != nil {
		t.Fatal(err)
	}
	want := "■ Alpha\r\n" + filepath.Join(wantDir, "Alpha") + "\r\n1. 書き出す\r\n2. 置く\r\n"
	if string(guide) != want {
		t.Errorf("guide = %q, want %q", guide, want)
	}

	// 修復・更新（keep）でもフォルダは用意するが、説明は出さない
	if err := os.Remove(opts.PluginGuideFile); err != nil {
		t.Fatal(err)
	}
	h.events = nil
	keep := h.options(setupAccountKeep, pluginSelectionKeep)
	keep.PreparePluginData, keep.PluginGuideFile, keep.PluginLanguage = opts.PreparePluginData, opts.PluginGuideFile, opts.PluginLanguage
	if err := runSetup(context.Background(), keep, &out); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(h.events, "prepare") {
		t.Errorf("更新のときにフォルダを用意していない: %v", h.events)
	}
	if _, err := os.Stat(opts.PluginGuideFile); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("更新のときに説明を書いた: %v", err)
	}
}
